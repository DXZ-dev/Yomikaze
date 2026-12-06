package server

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mangaku/web"
)

// The offline app shell must list EVERY embedded asset; a missing module makes
// the app blank when the server is unreachable.
func TestServiceWorkerListsAllAssets(t *testing.T) {
	h := newStatic(web.FS(), "vtest")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/sw.js", nil))
	body := rec.Body.String()
	if strings.Contains(body, "__SHELL_FILES__") || strings.Contains(body, "__VERSION__") {
		t.Fatal("placeholders not replaced in sw.js")
	}
	n := 0
	_ = fs.WalkDir(web.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && p != "sw.js" {
			n++
			if !strings.Contains(body, "/"+p+`"`) {
				t.Errorf("sw.js shell list is missing /%s", p)
			}
		}
		return nil
	})
	if n < 15 {
		t.Fatalf("suspiciously few assets embedded: %d", n)
	}
}

func TestStaticFallbackAndAPI404(t *testing.T) {
	h := newStatic(web.FS(), "vtest")
	for path, want := range map[string]int{"/": 200, "/library/foo": 200, "/missing.js": 404, "/api/nope": 404} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != want {
			t.Errorf("%s -> %d, want %d", path, rec.Code, want)
		}
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	h.ServeHTTP(rec, req)
	etag := rec.Header().Get("ETag")
	rec = httptest.NewRecorder()
	req.Header.Set("If-None-Match", etag)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotModified {
		t.Errorf("ETag revalidation -> %d", rec.Code)
	}
}

func TestStaleAssetVersionServesCurrent(t *testing.T) {
	h := newStatic(web.FS(), "vtest")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/59639f6bc2a08a32d553395d/js/views/admin.js", nil))
	if rec.Code != 200 || rec.Header().Get("Cache-Control") == "public, max-age=31536000, immutable" {
		t.Fatalf("code=%d cache=%q", rec.Code, rec.Header().Get("Cache-Control"))
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/59639f6bc2a08a32d553395d/js/nope.js", nil))
	if rec.Code != 404 {
		t.Fatalf("un archivo inexistente debe dar 404, dio %d", rec.Code)
	}
}
