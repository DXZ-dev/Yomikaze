package server

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Página pública para compartir una obra con un amigo: muestra portada, título y sinopsis
// (nunca capítulos) y le invita a abrirla o a instalar la app. Las obras +18 no se previsualizan.
func (s *Server) sharePage(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	m, err := s.app.GetManga(0, id, nil)
	base := s.publicBase(r)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	if err != nil || m.Adult {
		title, desc, img := "Una obra en Yomikaze", "Alguien compartió una lectura contigo. Entra a Yomikaze para verla.", ""
		s.writeShare(w, base, id, title, desc, img, nil, err == nil)
		return
	}
	desc := strings.TrimSpace(m.Description)
	if r := []rune(desc); len(r) > 280 {
		desc = string(r[:280]) + "…"
	}
	if desc == "" {
		desc = "Léelo en Yomikaze, tu biblioteca de manga, manhwa y manhua."
	}
	s.writeShare(w, base, id, m.Title, desc, base+"/m/"+strconv.FormatInt(id, 10)+"/cover", m.Genres, true)
}

func (s *Server) writeShare(w http.ResponseWriter, base string, id int64, title, desc, img string, genres []string, open bool) {
	e := html.EscapeString
	meta := `<meta property="og:type" content="website"><meta property="og:site_name" content="Yomikaze"><meta property="og:title" content="` + e(title) + `"><meta property="og:description" content="` + e(desc) + `"><meta property="og:url" content="` + e(fmt.Sprintf("%s/m/%d", base, id)) + `"><meta name="twitter:card" content="summary_large_image">`
	pic := ""
	if img != "" {
		meta += `<meta property="og:image" content="` + e(img) + `">`
		pic = `<img class="cv" src="` + e(img) + `" alt="">`
	}
	chips := ""
	for i, g := range genres {
		if i >= 5 {
			break
		}
		chips += `<span>` + e(g) + `</span>`
	}
	rel := s.release()
	apk := ""
	if rel.Available {
		apk = `<a class="b2" href="` + e(rel.URL) + `" download>Descargar la app para Android</a>`
	}
	link := ""
	if open {
		link = `<a class="b1" href="/web/#/manga/` + strconv.FormatInt(id, 10) + `">Abrir en Yomikaze</a>`
	}
	fmt.Fprintf(w, `<!doctype html><html lang="es"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>%s · Yomikaze</title><meta name="description" content="%s">%s<style>
body{margin:0;min-height:100vh;display:grid;place-items:center;background:radial-gradient(circle at 20%% 0%%,#2a1b57,#0b0b12 60%%);color:#eeeaff;font:16px/1.55 system-ui,sans-serif;padding:20px;box-sizing:border-box}
.c{max-width:420px;width:100%%;background:#15152299;border:1px solid #ffffff1f;border-radius:24px;padding:22px;text-align:center;backdrop-filter:blur(8px)}
.cv{width:200px;max-width:60%%;aspect-ratio:2/3;object-fit:cover;border-radius:16px;box-shadow:0 12px 40px #000a}
h1{font-size:1.4rem;margin:16px 0 6px;letter-spacing:-.3px}p{color:#bdb8d8;margin:0 0 14px;font-size:.95rem}
.g span{display:inline-block;margin:2px;padding:3px 10px;border-radius:99px;background:#7c5cff33;color:#cdbfff;font-size:.78rem}
a{display:block;margin:10px 0 0;padding:13px;border-radius:14px;text-decoration:none;font-weight:700}.b1{background:linear-gradient(135deg,#7c5cff,#ff5c9d);color:#fff}.b2{border:1px solid #ffffff33;color:#eeeaff}
small{display:block;margin-top:16px;color:#8d88aa}</style></head><body><main class="c">%s<h1>%s</h1><div class="g">%s</div><p>%s</p>%s%s<small>Yomikaze · manga, manhwa y manhua</small></main></body></html>`,
		e(title), e(desc), meta, pic, e(title), chips, e(desc), link, apk)
}

func (s *Server) shareCover(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	m, err := s.app.GetManga(0, id, nil)
	if err != nil || m.Adult {
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	p, err := s.app.CoverFile(ctx, m)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeFile(w, r, p)
}
