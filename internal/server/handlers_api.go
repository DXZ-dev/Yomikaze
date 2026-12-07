package server

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"mangaku/internal/app"
	"mangaku/internal/source"
)

var errServerDl = errors.New("solo el administrador puede descargar en el servidor; guarda los capítulos en tu dispositivo")

func (s *Server) langs(p app.Prefs) []string { return p.Langs(s.app.Cfg.DefaultLangs) }

// loadManga fetches a manga and enforces the +18 switch.
func (s *Server) loadManga(w http.ResponseWriter, r *http.Request, u *app.User) (*app.Manga, app.Prefs, bool) {
	id, ok := s.pathID(w, r, "id")
	if !ok {
		return nil, nil, false
	}
	p := s.app.GetPrefs(u.ID)
	m, err := s.app.GetManga(u.ID, id, s.langs(p))
	if err != nil {
		s.fail(w, http.StatusNotFound, "manga no encontrado")
		return nil, nil, false
	}
	if m.Adult && !p.Adult() {
		s.fail(w, http.StatusForbidden, errAdultOff.Error())
		return nil, nil, false
	}
	return m, p, true
}

func (s *Server) loadChapter(w http.ResponseWriter, r *http.Request, u *app.User) (*app.Chapter, *app.Manga, app.Prefs, bool) {
	id, ok := s.pathID(w, r, "id")
	if !ok {
		return nil, nil, nil, false
	}
	c, err := s.app.GetChapter(u.ID, id)
	if err != nil {
		s.fail(w, http.StatusNotFound, "capítulo no encontrado")
		return nil, nil, nil, false
	}
	p := s.app.GetPrefs(u.ID)
	m, err := s.app.GetManga(u.ID, c.MangaID, s.langs(p))
	if err != nil {
		s.fail(w, http.StatusNotFound, "manga no encontrado")
		return nil, nil, nil, false
	}
	if m.Adult && !p.Adult() {
		s.fail(w, http.StatusForbidden, errAdultOff.Error())
		return nil, nil, nil, false
	}
	return c, m, p, true
}

func atoiDef(s string, def int) int {
	if n, err := strconv.Atoi(s); err == nil && n > 0 {
		return n
	}
	return def
}

// ---------- sources & explore ----------

type sourceCatalogBody struct {
	plain, compressed []byte
	expires           time.Time
}

type sourceCatalogCache struct {
	mu      sync.Mutex
	byAdult [2]sourceCatalogBody
}

func (s *Server) cachedSourceCatalog(adult bool, render func() any) sourceCatalogBody {
	slot := 0
	if adult {
		slot = 1
	}
	cache := &s.sourcesSnapshot
	cache.mu.Lock()
	defer cache.mu.Unlock()
	entry := cache.byAdult[slot]
	if time.Now().Before(entry.expires) {
		return entry
	}
	plain, err := json.Marshal(render())
	if err != nil {
		return sourceCatalogBody{}
	}
	var compressed bytes.Buffer
	writer, _ := gzip.NewWriterLevel(&compressed, gzip.BestSpeed)
	_, _ = writer.Write(plain)
	_ = writer.Close()
	entry = sourceCatalogBody{plain, compressed.Bytes(), time.Now().Add(5 * time.Second)}
	cache.byAdult[slot] = entry
	return entry
}

func (s *Server) sources(w http.ResponseWriter, r *http.Request, u *app.User) {
	p := s.app.GetPrefs(u.ID)
	type srcOut struct {
		source.Info
		Health string `json:"health"`
		Ms     int64  `json:"ms,omitempty"`
	}
	all := r.URL.Query().Get("catalog") == "all"
	build := func() any {
		out := []srcOut{}
		for _, src := range s.app.Sources.List() {
			info := src.Info()
			if info.Adult && !p.Adult() {
				continue
			}
			if !all && (s.app.IsDown(info.ID) || !source.LangMatchesInfo(info, p.ContentLang())) {
				continue
			}
			h := s.app.Health(info.ID)
			out = append(out, srcOut{Info: info, Health: h.Status, Ms: h.Ms})
		}
		return map[string]any{"sources": out}
	}
	if !all {
		s.listingJSON(w, r, build())
		return
	}
	catalog := s.cachedSourceCatalog(p.Adult(), build)
	if catalog.plain == nil {
		s.fail(w, 500, "no se pudo preparar el catálogo")
		return
	}
	headers := w.Header()
	headers.Set("Content-Type", "application/json; charset=utf-8")
	headers.Set("Cache-Control", "private, no-store")
	headers.Set("Vary", "Accept-Encoding")
	body := catalog.plain
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		headers.Set("Content-Encoding", "gzip")
		body = catalog.compressed
	}
	_, _ = w.Write(body)
}

func (s *Server) explore(w http.ResponseWriter, r *http.Request, u *app.User) {
	src, ok := s.app.Sources.Get(r.PathValue("id"))
	if !ok {
		s.fail(w, http.StatusNotFound, "fuente no encontrada")
		return
	}
	p := s.app.GetPrefs(u.ID)
	info := src.Info()
	if info.Adult && !p.Adult() {
		s.fail(w, http.StatusForbidden, errAdultOff.Error())
		return
	}
	page := atoiDef(r.URL.Query().Get("page"), 1)
	ctx, cancel := context.WithTimeout(source.WithLangs(source.WithAdult(r.Context(), p.Adult()), s.langs(p)), 35*time.Second)
	defer cancel()
	kind := r.PathValue("kind")
	q := ""
	switch kind {
	case "popular", "latest":
	case "search":
		q = strings.TrimSpace(r.URL.Query().Get("q"))
		if q == "" {
			s.fail(w, 400, "falta el texto de búsqueda")
			return
		}
	default:
		s.fail(w, 404, "listado desconocido")
		return
	}
	started := time.Now()
	res, err := s.sourceListing(ctx, src, kind, q, page, s.langs(p), p.Adult())

	if errors.Is(err, source.ErrUnsupported) {
		s.fail(w, 400, "esta fuente no soporta esa operación")
		return
	}
	stale := false
	if err != nil {
		s.log.Warn("explore failed", "source", info.ID, "err", err)
		res, stale = s.staleSourceListing(info, kind, q, page, s.langs(p), p.Adult())
		if !stale {
			w.Header().Set("Retry-After", "2")
			s.json(w, http.StatusServiceUnavailable, map[string]any{"error": info.Name + " no est disponible por el momento.", "offline": true})
			return
		}
	} else if kind == "popular" {
		s.app.RecordSourceSuccess(info.ID, time.Since(started))
	}
	items, _ := s.app.StoreListing(u.ID, info.ID, res.Items, s.langs(p))
	out := items[:0]
	for _, m := range items {
		if !m.Adult || p.Adult() {
			out = append(out, m)
		}
	}
	s.listingJSON(w, r, map[string]any{"items": out, "hasNext": res.HasNext, "source": info, "stale": stale})
}

// ---------- manga ----------

func (s *Server) getManga(w http.ResponseWriter, r *http.Request, u *app.User) {
	m, p, ok := s.loadManga(w, r, u)
	if !ok {
		return
	}
	if r.URL.Query().Get("summary") == "1" {
		s.json(w, 200, map[string]any{"manga": m})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	err := s.app.EnsureDetails(ctx, m, r.URL.Query().Get("refresh") == "1")
	if err == nil {
		if m2, e := s.app.GetManga(u.ID, m.ID, s.langs(p)); e == nil {
			m = m2
		}
	}
	resp := map[string]any{"manga": m}
	if err != nil {
		resp["warning"] = err.Error()
	}
	s.json(w, 200, resp)
}

func (s *Server) mangaChapters(w http.ResponseWriter, r *http.Request, u *app.User) {
	m, p, ok := s.loadManga(w, r, u)
	if !ok {
		return
	}
	langs := s.langs(p)
	force := r.URL.Query().Get("refresh") == "1"
	if !force && m.ChaptersAt > 0 {
		cached, err := s.app.ListChapters(u.ID, m.ID, langs)
		if err == nil && len(cached) > 0 {
			_, sourceAvailable := s.app.Sources.Get(m.Source)
			if sourceAvailable && time.Since(time.Unix(m.ChaptersAt, 0)) >= app.ChapterListMaxAge {
				s.app.RefreshChapterList(m.ID, langs)
			}
			s.listingJSON(w, r, map[string]any{"chapters": cached, "stale": !sourceAvailable})
			return
		}
	}
	wait := 14 * time.Second
	if force {
		wait = 25 * time.Second
	}
	ctx, cancel := context.WithTimeout(r.Context(), wait)
	defer cancel()
	stale, err := s.app.EnsureChapters(ctx, m.ID, langs, force)
	if err != nil {
		s.json(w, 502, map[string]any{"error": "no se pudieron cargar los capítulos: " + err.Error(), "offline": true})
		return
	}
	chapters, err := s.app.ListChapters(u.ID, m.ID, langs)
	if err != nil {
		s.fail(w, 500, "error interno")
		return
	}
	s.listingJSON(w, r, map[string]any{"chapters": chapters, "stale": stale})
}

func (s *Server) cover(w http.ResponseWriter, r *http.Request, u *app.User) {
	m, _, ok := s.loadManga(w, r, u)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	p, err := s.app.CoverFile(ctx, m)
	if err != nil {
		w.Header().Set("Cache-Control", "private, no-store")
		if errors.Is(err, app.ErrNotFound) {
			http.NotFound(w, r)
		} else {
			w.Header().Set("Retry-After", "2")
			http.Error(w, "portada temporalmente no disponible", http.StatusServiceUnavailable)
		}
		return
	}
	if r.URL.Query().Get("thumb") == "1" {
		p = s.app.CoverThumbnail(p)
	}
	w.Header().Set("Cache-Control", "private, max-age=604800")
	http.ServeFile(w, r, p)
}

func (s *Server) mangaAlternatives(w http.ResponseWriter, r *http.Request, u *app.User) {
	m, p, ok := s.loadManga(w, r, u)
	if !ok {
		return
	}
	alts, err := s.app.Alternatives(r.Context(), m.ID, s.langs(p), nil, p.Adult())
	if err != nil {
		s.fail(w, 500, "error interno")
		return
	}
	s.json(w, 200, map[string]any{"alternatives": alts})
}

// ---------- library ----------

func (s *Server) library(w http.ResponseWriter, r *http.Request, u *app.User) {
	zone := r.URL.Query().Get("zone")
	if zone == "" {
		zone = "normal"
	}
	if zone != "normal" && zone != "adult" {
		s.fail(w, 400, "zona inválida")
		return
	}
	p := s.app.GetPrefs(u.ID)
	if zone == "adult" && !p.Adult() {
		s.fail(w, http.StatusForbidden, errAdultOff.Error())
		return
	}
	items, err := s.app.ListLibrary(u.ID, zone, s.langs(p))
	if err != nil {
		s.fail(w, 500, "error interno")
		return
	}
	s.listingJSON(w, r, map[string]any{"items": items, "zone": zone})
}

func (s *Server) libraryAdd(w http.ResponseWriter, r *http.Request, u *app.User) {
	m, p, ok := s.loadManga(w, r, u)
	if !ok {
		return
	}
	zone, err := s.app.AddToLibrary(u.ID, m.ID)
	if err != nil {
		s.fail(w, 500, "error interno")
		return
	}
	// Defaults chosen in Ajustes for newly added titles.
	notify := true
	if v, ok := p["defaultNotify"].(bool); ok {
		notify = v
	}
	auto, _ := p["defaultAutoDownload"].(bool)
	auto = auto && u.Role == "admin"
	if !notify || auto {
		_ = s.app.SetLibrarySettings(u.ID, m.ID, app.LibrarySettings{Notify: notify, AutoDownload: auto})
	}
	// Fetch chapters in the background so unread badges appear.
	langs := s.langs(p)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		_, _ = s.app.SyncChapters(ctx, m.ID, langs, false)
	}()
	s.json(w, 200, map[string]any{"zone": zone})
}

func (s *Server) libraryRemove(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := s.pathID(w, r, "id")
	if !ok {
		return
	}
	if err := s.app.RemoveFromLibrary(u.ID, id); err != nil {
		s.fail(w, 500, "error interno")
		return
	}
	s.json(w, 200, map[string]any{"ok": true})
}

func (s *Server) libraryZone(w http.ResponseWriter, r *http.Request, u *app.User) {
	m, p, ok := s.loadManga(w, r, u)
	if !ok {
		return
	}
	var body struct {
		Zone string `json:"zone"`
	}
	if !s.readJSON(w, r, &body) {
		return
	}
	if body.Zone == "adult" && !p.Adult() {
		s.fail(w, http.StatusForbidden, errAdultOff.Error())
		return
	}
	if err := s.app.MoveZone(u.ID, m.ID, body.Zone); err != nil {
		s.fail(w, 400, err.Error())
		return
	}
	s.json(w, 200, map[string]any{"zone": body.Zone})
}

func (s *Server) libraryRefresh(w http.ResponseWriter, r *http.Request, u *app.User) {
	s.updMu.Lock()
	if s.updBusy {
		s.updMu.Unlock()
		s.json(w, http.StatusAccepted, map[string]any{"running": true})
		return
	}
	s.updBusy = true
	s.updMu.Unlock()
	go func() {
		defer func() { s.updMu.Lock(); s.updBusy = false; s.updMu.Unlock() }()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		s.app.UpdateLibrary(ctx)
	}()
	s.json(w, http.StatusAccepted, map[string]any{"running": true})
}

func (s *Server) history(w http.ResponseWriter, r *http.Request, u *app.User) {
	p := s.app.GetPrefs(u.ID)
	items, err := s.app.History(u.ID, p.Adult(), 60)
	if err != nil {
		s.fail(w, 500, "error interno")
		return
	}
	s.json(w, 200, map[string]any{"items": items})
}

// ---------- chapters / reader ----------

// chapterInfo returns everything the reader needs. When the pages cannot be
// loaded it still answers 200 with `error` + `fallback` so the UI can offer
// the same chapter in another source.
func (s *Server) chapterInfo(w http.ResponseWriter, r *http.Request, u *app.User) {
	c, m, p, ok := s.loadChapter(w, r, u)
	if !ok {
		return
	}
	prev, next := s.app.Neighbors(c, s.langs(p))
	resp := map[string]any{
		"chapter": c,
		"manga": map[string]any{"id": m.ID, "title": m.Title, "cover": m.Cover, "adult": m.Adult,
			"source": m.Source, "sourceName": m.SourceName},
		"prev": prev, "next": next, "count": 0,
	}
	if c.IsPlaceholder() && c.Download != "done" {
		resp["placeholder"] = true
		resp["error"] = "Temple Scan devolvió un capítulo sin un número real."
		resp["fallback"] = true
		s.json(w, 200, resp)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	n, err := s.app.PageCount(ctx, c, m)
	if err != nil || n == 0 {
		if err == nil {
			err = errors.New("el capítulo no tiene páginas")
		}
		s.log.Warn("chapter pages failed", "chapter", c.ID, "source", m.Source, "err", err)
		resp["error"] = "No se pudo cargar este capítulo desde " + m.SourceName + "."
		resp["fallback"] = c.Download != "done"
	} else {
		resp["count"] = n
	}
	s.json(w, 200, resp)
}

func (s *Server) chapterPage(w http.ResponseWriter, r *http.Request, u *app.User) {
	c, m, _, ok := s.loadChapter(w, r, u)
	if !ok {
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 0 {
		s.fail(w, 400, "página inválida")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 70*time.Second)
	defer cancel()
	started := time.Now()
	path, err := s.app.PageFile(ctx, c, m, n)
	fetchedIn := time.Since(started)
	if err != nil {
		code := http.StatusBadGateway
		if errors.Is(err, app.ErrPageRange) {
			code = http.StatusNotFound
		}
		s.fail(w, code, err.Error())
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=604800, immutable")
	if r.URL.Query().Get("reader") == "1" {
		path = s.app.ReaderImage(path)
	}
	w.Header().Set("Server-Timing", fmt.Sprintf("page_source;dur=%d, page_prepare;dur=%d", fetchedIn.Milliseconds(), (time.Since(started)-fetchedIn).Milliseconds()))
	http.ServeFile(w, r, path)
}

func (s *Server) chapterAlternatives(w http.ResponseWriter, r *http.Request, u *app.User) {
	c, m, p, ok := s.loadChapter(w, r, u)
	if !ok {
		return
	}
	var number *float64
	var alts []app.Alt
	var err error
	if c.IsPlaceholder() {
		alts, err = s.app.PlaceholderAlternatives(r.Context(), u.ID, m.ID, s.langs(p), p.Adult())
		if err == nil {
			alts = s.app.VerifyReaderAlternatives(r.Context(), u.ID, alts, p.Adult())
		}
	} else {
		n := c.Number
		if r.URL.Query().Get("next") == "1" {
			n++
		}
		number = &n
		alts, err = s.app.ChapterBackups(r.Context(), u.ID, m, s.langs(p), n, p.Adult())
	}
	if err != nil {
		s.fail(w, 500, "no se pudieron comprobar las fuentes de respaldo")
		return
	}
	s.json(w, 200, map[string]any{"alternatives": alts, "chapterNumber": number})
}

var unsafeName = regexp.MustCompile(`[^\p{L}\p{N} ._-]+`)

func (s *Server) chapterCBZ(w http.ResponseWriter, r *http.Request, u *app.User) {
	c, m, _, ok := s.loadChapter(w, r, u)
	if !ok {
		return
	}
	name := unsafeName.ReplaceAllString(fmt.Sprintf("%s - Ch %g", m.Title, c.Number), "_")
	w.Header().Set("Content-Type", "application/vnd.comicbook+zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.cbz"`, name))
	if err := s.app.WriteCBZ(r.Context(), w, c, m); err != nil {
		s.log.Warn("cbz failed", "chapter", c.ID, "err", err)
	}
}

func (s *Server) putProgress(w http.ResponseWriter, r *http.Request, u *app.User) {
	c, _, _, ok := s.loadChapter(w, r, u)
	if !ok {
		return
	}
	var body struct {
		Page         int   `json:"page"`
		FallbackFrom int64 `json:"fallbackFrom"`
		Read         bool  `json:"read"`
	}
	if !s.readJSON(w, r, &body) {
		return
	}
	if err := s.app.SetProgress(u.ID, c.ID, body.Page, body.Read); err != nil {
		s.fail(w, 500, "error interno")
		return
	}
	if body.FallbackFrom > 0 && body.FallbackFrom != c.ID {
		if err := s.app.RememberReaderFallback(u.ID, body.FallbackFrom, c.ID); err != nil {
			s.log.Warn("reader fallback history", "err", err)
			s.fail(w, 500, "no se pudo guardar la continuidad")
			return
		}
	}
	s.json(w, 200, map[string]any{"ok": true})
}

func (s *Server) markRead(w http.ResponseWriter, r *http.Request, u *app.User) {
	var body struct {
		IDs  []int64 `json:"ids"`
		Read bool    `json:"read"`
	}
	if !s.readJSON(w, r, &body) {
		return
	}
	if len(body.IDs) == 0 || len(body.IDs) > 5000 {
		s.fail(w, 400, "lista de capítulos inválida")
		return
	}
	if err := s.app.SetRead(u.ID, body.IDs, body.Read); err != nil {
		s.fail(w, 400, "no se pudo actualizar")
		return
	}
	s.json(w, 200, map[string]any{"ok": true})
}

// ---------- downloads ----------

func (s *Server) listDownloads(w http.ResponseWriter, r *http.Request, u *app.User) {
	p := s.app.GetPrefs(u.ID)
	items, err := s.app.ListDownloads(u.ID, p.Adult(), s.langs(p))
	if err != nil {
		s.fail(w, 500, "error interno")
		return
	}
	s.json(w, 200, map[string]any{"items": items, "bytes": s.app.DownloadsSize()})
}

func (s *Server) queueDownloads(w http.ResponseWriter, r *http.Request, u *app.User) {
	if u.Role != "admin" {
		s.fail(w, http.StatusForbidden, errServerDl.Error())
		return
	}
	var body struct {
		ChapterIDs []int64 `json:"chapterIds"`
	}
	if !s.readJSON(w, r, &body) {
		return
	}
	if len(body.ChapterIDs) == 0 || len(body.ChapterIDs) > 1000 {
		s.fail(w, 400, "lista de capítulos inválida")
		return
	}
	p := s.app.GetPrefs(u.ID)
	var allowed []int64
	for _, id := range body.ChapterIDs {
		c, err := s.app.GetChapter(u.ID, id)
		if err != nil {
			continue
		}
		if m, err := s.app.GetManga(u.ID, c.MangaID, nil); err != nil || (m.Adult && !p.Adult()) {
			continue
		}
		allowed = append(allowed, id)
	}
	n, err := s.app.EnqueueDownload(allowed)
	if err != nil {
		s.fail(w, 500, "error interno")
		return
	}
	s.json(w, http.StatusAccepted, map[string]any{"queued": n})
}

func (s *Server) deleteDownload(w http.ResponseWriter, r *http.Request, u *app.User) {
	if u.Role != "admin" {
		s.fail(w, http.StatusForbidden, errServerDl.Error())
		return
	}
	id, ok := s.pathID(w, r, "id")
	if !ok {
		return
	}
	if err := s.app.DeleteDownload(id); err != nil {
		s.fail(w, 500, "error interno")
		return
	}
	s.json(w, 200, map[string]any{"ok": true})
}
