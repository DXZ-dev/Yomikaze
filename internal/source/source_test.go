package source

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func tinyPNG() []byte {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2, 2)))
	return b.Bytes()
}

func writeCBZ(t *testing.T, path string, pages int) {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for i := 1; i <= pages; i++ {
		w, _ := zw.Create(fmt.Sprintf("%03d.png", i))
		w.Write(tinyPNG())
	}
	w, _ := zw.Create("notes.txt")
	w.Write([]byte("ignored"))
	zw.Close()
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLocalLibrary(t *testing.T) {
	root := t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(root, "Alpha"), 0o755))
	writeCBZ(t, filepath.Join(root, "Alpha", "Chapter 10.cbz"), 3)
	writeCBZ(t, filepath.Join(root, "Alpha", "Chapter 2.cbz"), 2)
	must(os.MkdirAll(filepath.Join(root, "Beta", "ch 1"), 0o755))
	must(os.WriteFile(filepath.Join(root, "Beta", "ch 1", "b.png"), tinyPNG(), 0o644))
	must(os.WriteFile(filepath.Join(root, "Beta", "ch 1", "a.png"), tinyPNG(), 0o644))
	must(os.MkdirAll(filepath.Join(root, "adult", "Secret"), 0o755))
	writeCBZ(t, filepath.Join(root, "adult", "Secret", "1.cbz"), 1)

	l, err := NewLocal(root)
	must(err)
	ctx := context.Background()

	lst, err := l.Popular(ctx, 1)
	must(err)
	if len(lst.Items) != 2 {
		t.Fatalf("adult folder must be hidden by default, got %d items", len(lst.Items))
	}
	lst, _ = l.Popular(WithAdult(ctx, true), 1)
	if len(lst.Items) != 3 {
		t.Fatalf("with adult allowed expected 3, got %d", len(lst.Items))
	}
	var secret Manga
	for _, m := range lst.Items {
		if m.Title == "Secret" {
			secret = m
		}
	}
	if !secret.Adult {
		t.Fatal("series in adult/ must be flagged +18")
	}
	if res, _ := l.Search(ctx, "alp", 1); len(res.Items) != 1 {
		t.Fatal("search failed")
	}

	chs, err := l.Chapters(ctx, "Alpha", nil)
	must(err)
	if len(chs) != 2 || chs[0].Number != 2 || chs[1].Number != 10 {
		t.Fatalf("natural order/numbers wrong: %+v", chs)
	}
	pages, err := l.Pages(ctx, chs[1].Ref)
	must(err)
	if len(pages) != 3 {
		t.Fatalf("pages = %d, want 3 (txt ignored)", len(pages))
	}
	img, err := l.Image(ctx, pages[0])
	must(err)
	data, _ := io.ReadAll(img.Body)
	if !bytes.HasPrefix(data, []byte("\x89PNG")) {
		t.Fatal("image is not a PNG")
	}
	if cov, err := l.Image(ctx, "cover|Alpha"); err != nil {
		t.Fatalf("cover: %v", err)
	} else {
		cov.Body.Close()
	}
	bp, err := l.Pages(ctx, "Beta|ch 1")
	must(err)
	if !strings.HasSuffix(bp[0], "a.png") {
		t.Fatalf("folder pages not sorted: %v", bp)
	}

	// path traversal must never escape the library root
	for _, ref := range []string{"file|../../etc/passwd", "file|/etc/passwd", "zip|../x.cbz|a.png", "cover|../.."} {
		if im, err := l.Image(ctx, ref); err == nil {
			im.Body.Close()
			t.Fatalf("traversal accepted: %s", ref)
		}
	}
	if _, err := l.Chapters(ctx, "../..", nil); err == nil {
		t.Fatal("chapters traversal accepted")
	}
	if _, err := l.Pages(ctx, "Alpha|../../x"); err == nil {
		t.Fatal("pages traversal accepted")
	}
}

func TestNaturalLessAndNumbers(t *testing.T) {
	if !naturalLess("ch2", "ch10") || naturalLess("ch10", "ch2") || !naturalLess("a", "b") {
		t.Fatal("naturalLess wrong")
	}
	for name, want := range map[string]float64{"Chapter 12.5": 12.5, "Cap 7 - Title": 7, "Vol 3 Ch 45": 45, "045": 45, "Capítulo 3": 3} {
		if got := chapterNumber(name, 99); got != want {
			t.Errorf("chapterNumber(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestGenericScraper(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/popular", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<div class="item"><a class="t" href="/m/1">Cool Manga</a><img src="/c/1.jpg"></div>
<div class="item"><a class="t" href="/m/2">Other</a><img data-src="/c/2.jpg"></div><a class="next" href="?page=2">next</a>`)
	})
	mux.HandleFunc("/m/1", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<h1>Cool Manga</h1><p class="d">Great story</p><span class="a">Author A</span><div class="g"><a>Action</a><a>Drama</a></div>
<ul><li><a href="/r/1-5">Chapter 5</a><span class="dt">2024-03-01</span></li><li><a href="/r/1-4">Chapter 4.5</a><span class="dt">2024-02-01</span></li></ul>`)
	})
	mux.HandleFunc("/r/1-5", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<div class="rd"><img data-src=" /i/1.png "><img src="/i/2.png"><img src="data:image/gif;base64,AAAA"></div>`)
	})
	mux.HandleFunc("/i/1.png", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Referer") == "" {
			http.Error(w, "no referer", 403)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write(tinyPNG())
	})
	ts := httptest.NewServer(mux)
	defer ts.Close()

	g, err := NewGeneric(GenericConfig{
		ID: "test", Name: "Test", BaseURL: ts.URL, RateMs: 1,
		Popular: &ListCfg{URL: "/popular", Item: ".item", Title: "a.t", Link: "a.t@href", Cover: "img@data-src|src", Next: "a.next"},
		Details: DetailsCfg{Title: "h1", Description: "p.d", Author: "span.a", Genres: "div.g a"},
		Chaps:   ChaptersCfg{Item: "ul li", Title: "a", Link: "a@href", Date: "span.dt"},
		PagesC:  PagesCfg{Item: ".rd img", Attr: "data-src|src"},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	lst, err := g.Popular(ctx, 1)
	if err != nil || len(lst.Items) != 2 || !lst.HasNext {
		t.Fatalf("popular: %+v %v", lst, err)
	}
	if lst.Items[1].Cover != ts.URL+"/c/2.jpg" {
		t.Fatalf("cover resolution: %s", lst.Items[1].Cover)
	}
	d, err := g.Details(ctx, lst.Items[0].Ref)
	if err != nil || d.Title != "Cool Manga" || d.Author != "Author A" || len(d.Genres) != 2 {
		t.Fatalf("details: %+v %v", d, err)
	}
	chs, err := g.Chapters(ctx, lst.Items[0].Ref, nil)
	if err != nil || len(chs) != 2 || chs[0].Number != 5 || chs[1].Number != 4.5 || chs[0].PublishedAt == 0 {
		t.Fatalf("chapters: %+v %v", chs, err)
	}
	pages, err := g.Pages(ctx, chs[0].Ref)
	if err != nil || len(pages) != 2 {
		t.Fatalf("pages (data: uri must be skipped): %v %v", pages, err)
	}
	img, err := g.Image(ctx, pages[0])
	if err != nil {
		t.Fatalf("image (Referer must be sent): %v", err)
	}
	img.Body.Close()
	if _, err := g.Search(ctx, "x", 1); err != ErrUnsupported {
		t.Fatalf("search without config should be unsupported, got %v", err)
	}
	for _, bad := range []GenericConfig{{ID: "mangadex", BaseURL: ts.URL}, {ID: "ok", BaseURL: "ftp://x"}, {ID: "Bad ID", BaseURL: ts.URL}} {
		bad.Chaps.Item, bad.PagesC.Item = "a", "a"
		if _, err := NewGeneric(bad); err == nil {
			t.Errorf("config %q should be rejected", bad.ID)
		}
	}
}
