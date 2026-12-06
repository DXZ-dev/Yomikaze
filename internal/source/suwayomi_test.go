package source

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func fakeSuwayomi(t *testing.T) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/graphql", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(req.Query, "sources {"):
			w.Write([]byte(`{"data":{"sources":{"nodes":[
			 {"id":"0","name":"Local source","lang":"localsourcelang","isNsfw":false,"supportsLatest":true},
			 {"id":"11","name":"Fuente ES","lang":"es","isNsfw":false,"supportsLatest":true},
			 {"id":"22","name":"Fuente 18","lang":"es","isNsfw":true,"supportsLatest":false}]}}}`))
		case strings.Contains(req.Query, "fetchSourceManga"):
			in := req.Variables["i"].(map[string]any)
			if in["source"] != "11" || in["type"] != "SEARCH" || in["query"] != "hero" {
				w.Write([]byte(`{"errors":[{"message":"unexpected input"}]}`))
				return
			}
			w.Write([]byte(`{"data":{"fetchSourceManga":{"hasNextPage":true,"mangas":[{"id":7,"title":"Hero","thumbnailUrl":"/api/v1/manga/7/thumbnail","genre":["Acción"],"status":"ONGOING"}]}}}`))
		case strings.Contains(req.Query, "fetchChapters"):
			w.Write([]byte(`{"data":{"fetchChapters":{"chapters":[
			 {"id":70,"name":"Capítulo 2","chapterNumber":2,"scanlator":"Grupo","uploadDate":"1700000000000","sourceOrder":0},
			 {"id":71,"name":"Extra","chapterNumber":-1,"scanlator":null,"uploadDate":"0","sourceOrder":5}]}}}`))
		case strings.Contains(req.Query, "fetchChapterPages"):
			w.Write([]byte(`{"data":{"fetchChapterPages":{"pages":["/api/v1/manga/7/chapter/2/page/0","/api/v1/manga/7/chapter/2/page/1"]}}}`))
		default:
			w.Write([]byte(`{"errors":[{"message":"unknown"}]}`))
		}
	})
	mux.HandleFunc("/api/v1/manga/7/chapter/2/page/0", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(tinyPNG())
	})
	return httptest.NewServer(mux)
}

func TestSuwayomiBridge(t *testing.T) {
	ts := fakeSuwayomi(t)
	defer ts.Close()
	ctx := context.Background()
	srcs, err := DiscoverSuwayomi(ctx, ts.URL, "")
	if err != nil || len(srcs) != 2 {
		t.Fatalf("discover: %d sources, %v (Suwayomi's local source must be skipped)", len(srcs), err)
	}
	es, adult := srcs[0], srcs[1]
	if es.Info().ID != "sw-11" || es.Info().Kind != "bridge" || es.Info().Adult || !adult.Info().Adult {
		t.Fatalf("info wrong: %+v / %+v", es.Info(), adult.Info())
	}
	l, err := es.Search(ctx, "hero", 1)
	if err != nil || len(l.Items) != 1 || !l.HasNext || l.Items[0].Ref != "7" || l.Items[0].Status != "ongoing" {
		t.Fatalf("search: %+v %v", l, err)
	}
	if _, err := adult.Latest(ctx, 1); err != ErrUnsupported {
		t.Fatalf("Latest on a source without it: %v", err)
	}
	chs, err := es.Chapters(ctx, "7", nil)
	if err != nil || len(chs) != 2 || chs[0].Number != 2 || chs[0].PublishedAt != 1700000000 || chs[0].Scanlator != "Grupo" || chs[1].Number != 5 || chs[0].Lang != "" {
		t.Fatalf("chapters: %+v %v", chs, err)
	}
	pages, err := es.Pages(ctx, "70")
	if err != nil || len(pages) != 2 {
		t.Fatalf("pages: %v %v", pages, err)
	}
	img, err := es.Image(ctx, pages[0])
	if err != nil {
		t.Fatal(err)
	}
	img.Body.Close()
	for _, bad := range []string{"http://evil.example/x", "/etc/passwd", "/api/../secret"} {
		if _, err := es.Image(ctx, bad); err == nil {
			t.Errorf("image ref %q must be rejected", bad)
		}
	}
	// GraphQL errors surface as Go errors
	if _, err := es.Search(ctx, "other", 1); err == nil {
		t.Fatal("graphql error was swallowed")
	}
}
