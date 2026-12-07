package source

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEngineBridge(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/sources", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"id":"42","name":"Demo","lang":"es","nsfw":true,"latest":true}]`))
	})
	mux.HandleFunc("/source/42/list", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"hasNext":true,"mangas":[{"url":"/m/1","title":"Uno","thumbnail":"https://x/c.jpg","genre":["a"],"status":1}]}`))
	})
	mux.HandleFunc("/source/42/chapters", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"url":"/c/2","name":"Cap 2","number":-1,"date":5000},{"url":"/c/1","name":"Cap 1","number":1}]`))
	})
	mux.HandleFunc("/image/42", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write([]byte("PNG"))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	srcs, err := DiscoverEngine(context.Background(), srv.URL)
	if err != nil || len(srcs) != 1 {
		t.Fatalf("discover: %v %d", err, len(srcs))
	}
	s := srcs[0]
	if i := s.Info(); i.ID != "sw-42" || !i.Adult || !i.Latest {
		t.Fatalf("info: %+v", i)
	}
	l, err := s.Popular(context.Background(), 1)
	if err != nil || len(l.Items) != 1 || l.Items[0].Ref != "/m/1" || l.Items[0].Status != "ongoing" || !l.HasNext {
		t.Fatalf("popular: %+v %v", l, err)
	}
	if !strings.HasPrefix(l.Items[0].Cover, "c:") {
		t.Fatalf("cover: %q", l.Items[0].Cover)
	}
	if b, _ := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(l.Items[0].Cover, "c:")); string(b) != "cover\nhttps://x/c.jpg" {
		t.Fatalf("cover payload %q", b)
	}
	ch, err := s.Chapters(context.Background(), "/m/1", nil)
	if err != nil || len(ch) != 2 || ch[0].Number != 2 || ch[0].PublishedAt != 5 || ch[1].Number != 1 {
		t.Fatalf("chapters: %+v %v", ch, err)
	}
	img, err := s.Image(context.Background(), l.Items[0].Cover)
	if err != nil || img.ContentType != "image/png" {
		t.Fatalf("image: %+v %v", img, err)
	}
}
