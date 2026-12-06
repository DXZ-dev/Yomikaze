package server

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
)

type asset struct {
	data, gz    []byte
	etag, ctype string
}

// newStatic serves the embedded web app from memory with ETags and gzip.
// Unknown non-API paths fall back to index.html (single page app).
func newStatic(web fs.FS, version string) http.Handler {
	assets := map[string]*asset{}
	digest := sha256.New()
	shell := []string{"/", "/index.html"}
	var versioned []string
	_ = fs.WalkDir(web, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if data, err := fs.ReadFile(web, p); err == nil {
			_, _ = digest.Write([]byte(p))
			_, _ = digest.Write(data)
		}
		switch {
		case strings.HasPrefix(p, "js/"), strings.HasPrefix(p, "css/"):
			versioned = append(versioned, p)
		case p != "sw.js" && p != "index.html":
			shell = append(shell, "/"+p)
		}
		return nil
	})
	fingerprint := hex.EncodeToString(digest.Sum(nil)[:12])
	prefix := "assets/" + fingerprint + "/"
	for _, p := range versioned {
		shell = append(shell, "/"+prefix+p)
	}
	shellJSON, _ := json.Marshal(shell)
	_ = fs.WalkDir(web, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		data, err := fs.ReadFile(web, p)
		if err != nil {
			return nil
		}
		if p == "sw.js" {
			// a new release must invalidate the offline app shell, and the shell
			// must contain every asset or the app breaks when the server is down
			data = bytes.ReplaceAll(data, []byte("__VERSION__"), []byte(version+"-"+fingerprint))
			data = bytes.ReplaceAll(data, []byte("__SHELL_FILES__"), shellJSON)
		}
		if p == "index.html" {
			data = bytes.ReplaceAll(data, []byte("__ASSET_ROOT__/"), []byte("/"+prefix))
			_, template, found := bytes.Cut(data, []byte(`<template id="landing-template">`))
			landing, _, closed := bytes.Cut(template, []byte(`</template>`))
			if found && closed {
				public := bytes.Replace(data, []byte("<!--INITIAL_VIEW-->"), landing, 1)
				assets["public-index.html"] = newAsset(public, "text/html; charset=utf-8")
			}
			data = bytes.Replace(data, []byte("<!--INITIAL_VIEW-->"), []byte(`<div class="boot"><div class="spinner"></div></div>`), 1)
		}
		ct := mime.TypeByExtension(path.Ext(p))
		if p == "manifest.webmanifest" {
			ct = "application/manifest+json"
		}
		if ct == "" {
			ct = "application/octet-stream"
		}
		a := newAsset(data, ct)
		assets[p] = a
		return nil
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"error":"no encontrado"}`))
			return
		}
		p := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if p == "" {
			p = "index.html"
		}
		versionedPath := strings.HasPrefix(p, prefix)
		staleVersion := false
		// Una pestaña abierta antes de una actualización pide /assets/<hash viejo>/…: se le sirve la versión actual
		// (sin caché larga) en vez de un 404, y el cliente se recarga solo.
		if rest, found := strings.CutPrefix(p, "assets/"); found && !versionedPath {
			if i := strings.IndexByte(rest, '/'); i == 24 {
				if inner := rest[i+1:]; strings.HasPrefix(inner, "js/") || strings.HasPrefix(inner, "css/") {
					p, versionedPath, staleVersion = inner, true, true
				}
			}
		}
		if versionedPath && !staleVersion {
			p = strings.TrimPrefix(p, prefix)
			if !strings.HasPrefix(p, "js/") && !strings.HasPrefix(p, "css/") {
				http.NotFound(w, r)
				return
			}
		}
		a, ok := assets[p]
		if p == "public-index.html" {
			http.NotFound(w, r)
			return
		}
		if !ok {
			if path.Ext(p) != "" { // missing asset: real 404
				http.NotFound(w, r)
				return
			}
			a = assets["index.html"]
			if a == nil {
				http.NotFound(w, r)
				return
			}
		}
		_, sessionErr := r.Cookie(cookieName)
		publicIndex := p == "index.html" && sessionErr != nil && assets["public-index.html"] != nil
		if publicIndex {
			a = assets["public-index.html"]
		}
		h := w.Header()
		if p == "index.html" {
			h.Add("Link", "</"+prefix+"css/app.css>; rel=preload; as=style")
			h.Add("Link", "</"+prefix+"js/app.js>; rel=modulepreload")
		}
		h.Set("Content-Type", a.ctype)
		h.Set("ETag", a.etag)
		h.Set("Cache-Control", "no-cache")
		if p == "index.html" && sessionErr == nil {
			h.Set("Cache-Control", "private, no-store")
		}
		if publicIndex {
			h.Add("Link", "</icons/landing-art.svg>; rel=preload; as=image")
		}
		if versionedPath && !staleVersion {
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		h.Set("Vary", "Accept-Encoding")
		if p == "sw.js" {
			h.Set("Service-Worker-Allowed", "/")
			h.Set("Cache-Control", "no-store")
			h.Set("CDN-Cache-Control", "no-store")
		}
		if r.Header.Get("If-None-Match") == a.etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		body := a.data
		if a.gz != nil && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			h.Set("Content-Encoding", "gzip")
			body = a.gz
		}
		if r.Method == http.MethodHead {
			return
		}
		w.Write(body)
	})
}

func newAsset(data []byte, contentType string) *asset {
	sum := sha256.Sum256(data)
	a := &asset{data: data, etag: `"` + hex.EncodeToString(sum[:8]) + `"`, ctype: contentType}
	if strings.HasPrefix(contentType, "text/") || strings.Contains(contentType, "javascript") ||
		strings.Contains(contentType, "json") || strings.Contains(contentType, "svg") {
		var buf bytes.Buffer
		writer, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		_, _ = writer.Write(data)
		_ = writer.Close()
		if buf.Len() < len(data) {
			a.gz = buf.Bytes()
		}
	}
	return a
}
