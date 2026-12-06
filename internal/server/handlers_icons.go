package server

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"mangaku/internal/app"
)

var (
	linkIconRe = regexp.MustCompile(`(?is)<link[^>]+rel=["'][^"']*icon[^"']*["'][^>]*>`)
	hrefRe     = regexp.MustCompile(`(?is)href=["']([^"']+)["']`)
	safeIDRe   = regexp.MustCompile(`[^a-z0-9_-]`)
)

const iconMax = 512 << 10

// sourceIcon serves the site's own favicon for a source, cached on disk.
// Sources without a web site (or whose icon can't be fetched) answer 404 and
// the UI draws a coloured initial instead.
func (s *Server) sourceIcon(w http.ResponseWriter, r *http.Request, _ *app.User) {
	src, ok := s.app.Sources.Get(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	info := src.Info()
	base, err := url.Parse(info.BaseURL)
	if err != nil || base.Host == "" || (base.Scheme != "http" && base.Scheme != "https") {
		http.NotFound(w, r)
		return
	}
	dir := filepath.Join(s.app.Cfg.DataDir, "cache", "icons")
	_ = os.MkdirAll(dir, 0o755)
	name := filepath.Join(dir, safeIDRe.ReplaceAllString(strings.ToLower(info.ID), "_"))
	if st, err := os.Stat(name + ".none"); err == nil && time.Since(st.ModTime()) < 24*time.Hour {
		http.NotFound(w, r)
		return
	}
	if b, err := os.ReadFile(name + ".img"); err == nil && len(b) > 0 {
		ct, _ := os.ReadFile(name + ".ct")
		serveIcon(w, b, string(ct))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	b, ct := fetchFavicon(ctx, base)
	if len(b) == 0 {
		_ = os.WriteFile(name+".none", nil, 0o644)
		http.NotFound(w, r)
		return
	}
	_ = os.WriteFile(name+".img", b, 0o644)
	_ = os.WriteFile(name+".ct", []byte(ct), 0o644)
	serveIcon(w, b, ct)
}

func serveIcon(w http.ResponseWriter, b []byte, ct string) {
	if ct == "" {
		ct = http.DetectContentType(b)
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "private, max-age=604800")
	_, _ = w.Write(b)
}

func httpGetLimited(ctx context.Context, u string, max int64) ([]byte, string) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, ""
	}
	req.Header.Set("User-Agent", "Mangaku/1.0 (self-hosted manga server)")
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return nil, ""
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return nil, ""
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, max))
	return b, resp.Header.Get("Content-Type")
}

func fetchFavicon(ctx context.Context, base *url.URL) ([]byte, string) {
	root := &url.URL{Scheme: base.Scheme, Host: base.Host}
	var cands []string
	if page, _ := httpGetLimited(ctx, root.String()+"/", 1<<20); len(page) > 0 {
		best := ""
		for _, tag := range linkIconRe.FindAllString(string(page), 6) {
			if m := hrefRe.FindStringSubmatch(tag); m != nil {
				if ref, err := root.Parse(strings.TrimSpace(m[1])); err == nil {
					if strings.Contains(strings.ToLower(tag), "apple-touch") || best == "" {
						best = ref.String()
					}
				}
			}
		}
		if best != "" {
			cands = append(cands, best)
		}
	}
	cands = append(cands, root.String()+"/favicon.ico")
	for _, c := range cands {
		b, ct := httpGetLimited(ctx, c, iconMax)
		if len(b) == 0 {
			continue
		}
		det := http.DetectContentType(b)
		switch {
		case strings.HasPrefix(det, "image/"):
			return b, det
		case strings.Contains(string(b[:min(len(b), 300)]), "<svg"):
			return b, "image/svg+xml"
		case strings.HasPrefix(ct, "image/") && det == "application/octet-stream": // .ico variants
			return b, ct
		}
	}
	return nil, ""
}
