package app

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type pageEntry struct {
	refs []string
	exp  time.Time
}

type pageMemo struct {
	mu sync.Mutex
	m  map[int64]pageEntry
}

func (p *pageMemo) get(id int64) ([]string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	e, ok := p.m[id]
	if !ok || time.Now().After(e.exp) {
		return nil, false
	}
	return e.refs, true
}

func (p *pageMemo) put(id int64, refs []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.m == nil {
		p.m = map[int64]pageEntry{}
	}
	if len(p.m) > 500 { // keep memory bounded
		for k, e := range p.m {
			if time.Now().After(e.exp) {
				delete(p.m, k)
			}
		}
	}
	p.m[id] = pageEntry{refs: refs, exp: time.Now().Add(10 * time.Minute)}
}

func (p *pageMemo) drop(id int64) {
	p.mu.Lock()
	delete(p.m, id)
	p.mu.Unlock()
}

func (a *App) chapterDir(chapterID int64) string {
	return filepath.Join(a.dlDir, fmt.Sprint(chapterID))
}

func globOne(pattern string) string {
	m, _ := filepath.Glob(pattern)
	if len(m) == 0 {
		return ""
	}
	return m[0]
}

// downloadedPages returns the files of a downloaded chapter in order.
func (a *App) downloadedPages(chapterID int64) []string {
	files, _ := filepath.Glob(filepath.Join(a.chapterDir(chapterID), "*"))
	sort.Strings(files)
	return files
}

// PageCount returns the number of pages. Downloaded chapters are answered from
// disk only, so they keep working with no internet connection.
func (a *App) PageCount(ctx context.Context, c *Chapter, m *Manga) (int, error) {
	if c.Download == "done" {
		if files := a.downloadedPages(c.ID); len(files) > 0 {
			return len(files), nil
		}
	}
	refs, err := a.pageRefs(ctx, c, m)
	return len(refs), err
}

func (a *App) pageRefs(ctx context.Context, c *Chapter, m *Manga) ([]string, error) {
	if refs, ok := a.pages.get(c.ID); ok {
		return refs, nil
	}
	src, err := a.source(m.Source)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	refs, err := src.Pages(ctx, c.Ref)
	if err != nil {
		return nil, err
	}
	a.pages.put(c.ID, refs)
	if len(refs) != c.PageCount {
		_, _ = a.DB.Exec(`UPDATE chapters SET page_count=? WHERE id=?`, len(refs), c.ID)
	}
	return refs, nil
}

var ErrPageRange = errors.New("page out of range")

// PageFile returns a local file with page n (0-based): downloaded copy first,
// then the on-disk cache, then the source.
func (a *App) PageFile(ctx context.Context, c *Chapter, m *Manga, n int) (string, error) {
	if c.Download == "done" {
		if files := a.downloadedPages(c.ID); n >= 0 && n < len(files) {
			return files[n], nil
		}
	}
	refs, err := a.pageRefs(ctx, c, m)
	if err != nil {
		return "", err
	}
	if n < 0 || n >= len(refs) {
		return "", ErrPageRange
	}
	p, err := a.cachedImage(ctx, m.Source, refs[n])
	if err != nil && ctx.Err() == nil && m.Source != "local" {
		// page URLs can expire (MangaDex picks a server per request): refresh once
		a.pages.drop(c.ID)
		if refs2, err2 := a.pageRefs(ctx, c, m); err2 == nil && n < len(refs2) {
			p, err = a.cachedImage(ctx, m.Source, refs2[n])
		}
	}
	return p, err
}

func cacheKey(srcID, ref string) string {
	h := sha256.Sum256([]byte(srcID + "\x00" + ref))
	return hex.EncodeToString(h[:])
}

func (a *App) cachedImage(ctx context.Context, srcID, ref string) (string, error) {
	return a.cachedMedia(ctx, srcID, ref, false)
}

func (a *App) cachedMedia(ctx context.Context, srcID, ref string, cover bool) (string, error) {
	key := cacheKey(srcID, ref)
	base := filepath.Join(a.cacheDir, key[:2], key)
	if p := globOne(base + ".*"); p != "" {
		now := time.Now()
		_ = os.Chtimes(p, now, now)
		return p, nil
	}
	result := a.flight.DoChan(key, func() (any, error) {
		timeout := 60 * time.Second
		if cover {
			timeout = 18 * time.Second
		}
		fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
		defer cancel()
		if cover {
			select {
			case a.coverSlots <- struct{}{}:
				defer func() { <-a.coverSlots }()
			case <-fctx.Done():
				return "", fctx.Err()
			}
		}
		if p := globOne(base + ".*"); p != "" {
			return p, nil
		}
		return a.fetchTo(fctx, srcID, ref, base)
	})
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case value := <-result:
		if value.Err != nil {
			return "", value.Err
		}
		return value.Val.(string), nil
	}
}

var extByType = map[string]string{
	"image/jpeg": ".jpg", "image/png": ".png", "image/gif": ".gif",
	"image/webp": ".webp", "image/avif": ".avif", "image/bmp": ".bmp",
}

// hasAVIFBrand identifies AVIF when the server omits the image Content-Type.
func hasAVIFBrand(head []byte) bool {
	if len(head) < 16 || string(head[4:8]) != "ftyp" {
		return false
	}
	size := int64(binary.BigEndian.Uint32(head[:4]))
	if size < 16 || size > int64(len(head)) || size%4 != 0 {
		return false
	}
	if brand := string(head[8:12]); brand == "avif" || brand == "avis" {
		return true
	}
	for i := 16; i+4 <= int(size); i += 4 {
		if brand := string(head[i : i+4]); brand == "avif" || brand == "avis" {
			return true
		}
	}
	return false
}

// fetchTo downloads an image from a source to dstBase+ext (atomic rename).
func (a *App) fetchTo(ctx context.Context, srcID, ref, dstBase string) (string, error) {
	src, err := a.source(srcID)
	if err != nil {
		return "", err
	}
	img, err := src.Image(ctx, ref)
	if err != nil {
		return "", err
	}
	defer img.Body.Close()
	head := make([]byte, 512)
	n, _ := io.ReadFull(img.Body, head)
	head = head[:n]
	ct := http.DetectContentType(head)
	if ct == "application/octet-stream" && hasAVIFBrand(head) {
		ct = "image/avif"
	}
	if !strings.HasPrefix(ct, "image/") {
		// sniffing cannot identify some formats (avif); trust the header then
		if h := strings.ToLower(strings.TrimSpace(strings.Split(img.ContentType, ";")[0])); strings.HasPrefix(h, "image/") && ct == "application/octet-stream" {
			ct = h
		} else {
			return "", fmt.Errorf("la fuente no devolvió una imagen (%s)", ct)
		}
	}
	ext := extByType[ct]
	if ext == "" {
		ext = ".img"
	}
	if err := os.MkdirAll(filepath.Dir(dstBase), 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dstBase), ".tmp-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(head); err != nil {
		tmp.Close()
		return "", err
	}
	if _, err := io.Copy(tmp, io.LimitReader(img.Body, 64<<20)); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	final := dstBase + ext
	if err := os.Rename(tmp.Name(), final); err != nil {
		return "", err
	}
	_ = os.Chmod(final, 0o644)
	return final, nil
}

// CoverFile returns a local cover file: persistent copy for downloaded manga,
// otherwise the cache, otherwise fetched from the source.
func (a *App) CoverFile(ctx context.Context, m *Manga) (string, error) {
	p, err := a.primaryCoverFile(ctx, m)
	if err == nil || ctx.Err() != nil {
		return p, err
	}
	if cached := a.alternateCachedCover(ctx, m); cached != "" {
		return cached, nil
	}
	return "", err
}

func (a *App) primaryCoverFile(ctx context.Context, m *Manga) (string, error) {
	if p := globOne(filepath.Join(a.dlDir, "covers", fmt.Sprint(m.ID)+".*")); p != "" {
		return p, nil
	}
	if m.CoverRef == "" || m.CoverRef == "-" {
		if m.Source == "local" || a.EnsureDetails(ctx, m, false) != nil || m.CoverRef == "" || m.CoverRef == "-" {
			return "", ErrNotFound
		}
	}
	ref := m.CoverRef
	p, err := a.cachedMedia(ctx, m.Source, ref, true)
	if err == nil || ctx.Err() != nil || m.Source == "local" {
		return p, err
	}
	if a.EnsureDetails(ctx, m, false) == nil && m.CoverRef != "" && m.CoverRef != "-" && m.CoverRef != ref {
		return a.cachedMedia(ctx, m.Source, m.CoverRef, true)
	}
	return "", err
}

// saveCover keeps a permanent copy of the cover next to the downloads.
func (a *App) saveCover(ctx context.Context, m *Manga) {
	dst := filepath.Join(a.dlDir, "covers", fmt.Sprint(m.ID))
	if globOne(dst+".*") != "" || m.CoverRef == "" {
		return
	}
	p, err := a.cachedImage(ctx, m.Source, m.CoverRef)
	if err != nil {
		return
	}
	in, err := os.Open(p)
	if err != nil {
		return
	}
	defer in.Close()
	out, err := os.Create(dst + filepath.Ext(p))
	if err != nil {
		return
	}
	defer out.Close()
	_, _ = io.Copy(out, in)
}

// pruneCache removes least-recently-used cache files above the size limit.
func (a *App) pruneCache() {
	limit := a.Cfg.CacheMaxMB << 20
	if limit <= 0 {
		return
	}
	type f struct {
		path string
		size int64
		mod  time.Time
	}
	var files []f
	var total int64
	_ = filepath.WalkDir(a.cacheDir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			files = append(files, f{p, info.Size(), info.ModTime()})
			total += info.Size()
		}
		return nil
	})
	if total <= limit {
		return
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.Before(files[j].mod) })
	target := limit * 8 / 10
	for _, x := range files {
		if total <= target {
			break
		}
		if os.Remove(x.path) == nil {
			total -= x.size
		}
	}
	a.Log.Info("image cache pruned", "bytes", total)
}

// DirSize returns the total size in bytes of a directory tree.
func DirSize(dir string) int64 {
	var n int64
	_ = filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if info, err := d.Info(); err == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n
}

func (a *App) DownloadsSize() int64 { return DirSize(a.dlDir) }
