package server

import (
	"encoding/xml"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"mangaku/internal/app"
)

func (s *Server) stats(w http.ResponseWriter, r *http.Request, u *app.User) {
	st, err := s.app.ReadingStats(u.ID, s.app.GetPrefs(u.ID).Adult())
	if err != nil {
		s.fail(w, 500, "error interno")
		return
	}
	s.json(w, 200, st)
}

// ---- collections ----

func (s *Server) collections(w http.ResponseWriter, r *http.Request, u *app.User) {
	l, err := s.app.Collections(u.ID)
	if err != nil {
		s.fail(w, 500, "error interno")
		return
	}
	s.json(w, 200, map[string]any{"collections": l})
}

func (s *Server) collectionCreate(w http.ResponseWriter, r *http.Request, u *app.User) {
	var b struct {
		Name string `json:"name"`
	}
	if !s.readJSON(w, r, &b) {
		return
	}
	id, err := s.app.CreateCollection(u.ID, b.Name)
	if err != nil {
		s.fail(w, 400, err.Error())
		return
	}
	s.json(w, 200, map[string]any{"id": id})
}

func (s *Server) collectionRename(w http.ResponseWriter, r *http.Request, u *app.User) {
	var b struct {
		Name string `json:"name"`
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if !s.readJSON(w, r, &b) {
		return
	}
	if err := s.app.RenameCollection(u.ID, id, b.Name); err != nil {
		s.fail(w, 400, err.Error())
		return
	}
	s.json(w, 200, map[string]any{"ok": true})
}

func (s *Server) collectionDelete(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err := s.app.DeleteCollection(u.ID, id); err != nil {
		s.fail(w, 500, "error interno")
		return
	}
	s.json(w, 200, map[string]any{"ok": true})
}

func (s *Server) collectionItem(add bool) userHandler {
	return func(w http.ResponseWriter, r *http.Request, u *app.User) {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		mid, _ := strconv.ParseInt(r.PathValue("manga"), 10, 64)
		if err := s.app.SetCollectionItem(u.ID, id, mid, add); err != nil {
			s.fail(w, 400, err.Error())
			return
		}
		s.json(w, 200, map[string]any{"ok": true})
	}
}

// ---- database backups (admin) ----

func (s *Server) backupsList(w http.ResponseWriter, r *http.Request, u *app.User) {
	s.json(w, 200, map[string]any{"backups": s.app.ListBackups()})
}

func (s *Server) backupsCreate(w http.ResponseWriter, r *http.Request, u *app.User) {
	name, err := s.app.BackupNow()
	if err != nil {
		s.fail(w, 500, "no se pudo crear la copia: "+err.Error())
		return
	}
	s.json(w, 200, map[string]any{"ok": true, "name": name, "backups": s.app.ListBackups()})
}

// ---- OPDS 1.2 catalog (HTTP basic auth, for e-reader apps) ----

type atomLink struct {
	Rel   string `xml:"rel,attr,omitempty"`
	Href  string `xml:"href,attr"`
	Type  string `xml:"type,attr,omitempty"`
	Title string `xml:"title,attr,omitempty"`
}

type atomEntry struct {
	Title   string     `xml:"title"`
	ID      string     `xml:"id"`
	Updated string     `xml:"updated"`
	Content string     `xml:"content,omitempty"`
	Links   []atomLink `xml:"link"`
}

type atomFeed struct {
	XMLName xml.Name    `xml:"http://www.w3.org/2005/Atom feed"`
	Title   string      `xml:"title"`
	ID      string      `xml:"id"`
	Updated string      `xml:"updated"`
	Links   []atomLink  `xml:"link"`
	Entries []atomEntry `xml:"entry"`
}

const opdsNav = "application/atom+xml;profile=opds-catalog;kind=navigation"
const opdsAcq = "application/atom+xml;profile=opds-catalog;kind=acquisition"

func (s *Server) opds(h userHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name, pass, ok := r.BasicAuth()
		if ok {
			if !s.login.allow("opds:" + clientIP(r)) {
				s.fail(w, http.StatusTooManyRequests, "demasiados intentos")
				return
			}
		}
		var u *app.User
		var err error
		if ok {
			u, err = s.app.Authenticate(name, pass)
		}
		if !ok || err != nil || u == nil {
			w.Header().Set("WWW-Authenticate", `Basic realm="Yomikaze OPDS"`)
			http.Error(w, "autenticación requerida", http.StatusUnauthorized)
			return
		}
		h(w, r, u)
	}
}

func (s *Server) writeFeed(w http.ResponseWriter, f atomFeed, kind string) {
	f.Updated = time.Now().UTC().Format(time.RFC3339)
	w.Header().Set("Content-Type", kind+"; charset=utf-8")
	_, _ = w.Write([]byte(xml.Header))
	enc := xml.NewEncoder(w)
	_ = enc.Encode(f)
}

func (s *Server) opdsRoot(w http.ResponseWriter, r *http.Request, u *app.User) {
	now := time.Now().UTC().Format(time.RFC3339)
	f := atomFeed{Title: "Yomikaze", ID: "urn:mangaku:root", Links: []atomLink{{Rel: "self", Href: "/opds", Type: opdsNav}, {Rel: "start", Href: "/opds", Type: opdsNav}}}
	f.Entries = []atomEntry{
		{Title: "Biblioteca", ID: "urn:mangaku:library", Updated: now, Content: "Tus mangas guardados", Links: []atomLink{{Rel: "subsection", Href: "/opds/library", Type: opdsNav}}},
		{Title: "Descargados", ID: "urn:mangaku:downloads", Updated: now, Content: "Disponibles sin conexión en el servidor", Links: []atomLink{{Rel: "subsection", Href: "/opds/downloads", Type: opdsNav}}},
	}
	s.writeFeed(w, f, opdsNav)
}

func (s *Server) opdsLibrary(w http.ResponseWriter, r *http.Request, u *app.User) {
	p := s.app.GetPrefs(u.ID)
	f := atomFeed{Title: "Biblioteca", ID: "urn:mangaku:library", Links: []atomLink{{Rel: "self", Href: "/opds/library", Type: opdsNav}, {Rel: "start", Href: "/opds", Type: opdsNav}}}
	now := time.Now().UTC().Format(time.RFC3339)
	zones := []string{"normal"}
	if p.Adult() {
		zones = append(zones, "adult")
	}
	for _, z := range zones {
		list, err := s.app.ListLibrary(u.ID, z, s.langs(p))
		if err != nil {
			continue
		}
		for _, m := range list {
			f.Entries = append(f.Entries, atomEntry{Title: m.Title, ID: fmt.Sprintf("urn:mangaku:manga:%d", m.ID), Updated: now, Content: m.Description,
				Links: []atomLink{{Rel: "subsection", Href: fmt.Sprintf("/opds/manga/%d", m.ID), Type: opdsAcq},
					{Rel: "http://opds-spec.org/image/thumbnail", Href: fmt.Sprintf("/opds/manga/%d/cover", m.ID), Type: "image/jpeg"}}})
		}
	}
	s.writeFeed(w, f, opdsNav)
}

func (s *Server) opdsDownloads(w http.ResponseWriter, r *http.Request, u *app.User) {
	p := s.app.GetPrefs(u.ID)
	f := atomFeed{Title: "Descargados", ID: "urn:mangaku:downloads", Links: []atomLink{{Rel: "self", Href: "/opds/downloads", Type: opdsNav}, {Rel: "start", Href: "/opds", Type: opdsNav}}}
	now := time.Now().UTC().Format(time.RFC3339)
	list, err := s.app.ListDownloads(u.ID, p.Adult(), s.langs(p))
	if err == nil {
		for _, d := range list {
			f.Entries = append(f.Entries, atomEntry{Title: d.Manga.Title, ID: fmt.Sprintf("urn:mangaku:manga:%d", d.Manga.ID), Updated: now,
				Links: []atomLink{{Rel: "subsection", Href: fmt.Sprintf("/opds/manga/%d", d.Manga.ID), Type: opdsAcq}}})
		}
	}
	s.writeFeed(w, f, opdsNav)
}

func (s *Server) opdsManga(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	p := s.app.GetPrefs(u.ID)
	m, err := s.app.GetManga(u.ID, id, s.langs(p))
	if err != nil || (m.Adult && !p.Adult()) {
		http.NotFound(w, r)
		return
	}
	chs, err := s.app.ListChapters(u.ID, id, s.langs(p))
	if err != nil {
		s.fail(w, 500, "error interno")
		return
	}
	f := atomFeed{Title: m.Title, ID: fmt.Sprintf("urn:mangaku:manga:%d", id), Links: []atomLink{{Rel: "self", Href: r.URL.Path, Type: opdsAcq}, {Rel: "start", Href: "/opds", Type: opdsNav}}}
	for _, c := range chs {
		t := c.Title
		if t == "" {
			t = fmt.Sprintf("Capítulo %g", c.Number)
		} else {
			t = fmt.Sprintf("%g · %s", c.Number, t)
		}
		upd := time.Now().UTC().Format(time.RFC3339)
		if c.PublishedAt > 0 {
			upd = time.Unix(c.PublishedAt, 0).UTC().Format(time.RFC3339)
		}
		f.Entries = append(f.Entries, atomEntry{Title: t, ID: fmt.Sprintf("urn:mangaku:chapter:%d", c.ID), Updated: upd,
			Links: []atomLink{{Rel: "http://opds-spec.org/acquisition", Href: fmt.Sprintf("/opds/chapters/%d/cbz", c.ID), Type: "application/vnd.comicbook+zip"}}})
	}
	s.writeFeed(w, f, opdsAcq)
}

func (s *Server) serverCopies(w http.ResponseWriter, r *http.Request, u *app.User) {
	m, p, ok := s.loadManga(w, r, u)
	if !ok {
		return
	}
	s.json(w, 200, map[string]any{"copies": s.app.ServerCopies(m.ID, p.Adult())})
}
