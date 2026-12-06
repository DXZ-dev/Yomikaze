package server

import (
	"net/http"
	"time"

	"mangaku/internal/app"
	"mangaku/internal/source"
)

type exportEntry struct {
	Source       string `json:"source"`
	Ref          string `json:"ref"`
	Title        string `json:"title"`
	Zone         string `json:"zone"`
	Status       string `json:"status"`
	Notify       bool   `json:"notify"`
	AutoDownload bool   `json:"autoDownload"`
}

type exportProgress struct {
	Source     string  `json:"source"`
	Ref        string  `json:"ref"`
	ChapterRef string  `json:"chapterRef"`
	Number     float64 `json:"number"`
	Page       int     `json:"page"`
	Read       bool    `json:"read"`
}

// exportData lets a reader keep a backup of their library and reading progress.
func (s *Server) exportData(w http.ResponseWriter, r *http.Request, u *app.User) {
	out := map[string]any{"app": "mangaku", "format": 1, "exportedAt": time.Now().Unix(), "user": u.Username}
	lib := []exportEntry{}
	rows, err := s.app.DB.Query(`SELECT m.source,m.ref,m.title,l.zone,l.status,l.notify,l.auto_dl FROM library l JOIN manga m ON m.id=l.manga_id WHERE l.user_id=? ORDER BY m.title`, u.ID)
	if err != nil {
		s.fail(w, 500, "error interno")
		return
	}
	for rows.Next() {
		var e exportEntry
		var n, d int
		if rows.Scan(&e.Source, &e.Ref, &e.Title, &e.Zone, &e.Status, &n, &d) == nil {
			e.Notify, e.AutoDownload = n == 1, d == 1
			lib = append(lib, e)
		}
	}
	rows.Close()
	prog := []exportProgress{}
	prows, err := s.app.DB.Query(`SELECT m.source,m.ref,c.ref,c.number,p.page,p.read FROM progress p JOIN chapters c ON c.id=p.chapter_id JOIN manga m ON m.id=c.manga_id WHERE p.user_id=?`, u.ID)
	if err == nil {
		for prows.Next() {
			var e exportProgress
			var rd int
			if prows.Scan(&e.Source, &e.Ref, &e.ChapterRef, &e.Number, &e.Page, &rd) == nil {
				e.Read = rd == 1
				prog = append(prog, e)
			}
		}
		prows.Close()
	}
	out["library"], out["progress"] = lib, prog
	w.Header().Set("Content-Disposition", `attachment; filename="mangaku-backup.json"`)
	s.json(w, 200, out)
}

// importData restores a backup made by exportData (entries of unknown sources are skipped).
func (s *Server) importData(w http.ResponseWriter, r *http.Request, u *app.User) {
	var in struct {
		App      string           `json:"app"`
		Library  []exportEntry    `json:"library"`
		Progress []exportProgress `json:"progress"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<20)
	if !s.readJSON(w, r, &in) {
		return
	}
	if in.App != "mangaku" {
		s.fail(w, 400, "el archivo no es una copia de Mangaku")
		return
	}
	p := s.app.GetPrefs(u.ID)
	added, skipped, restored := 0, 0, 0
	for _, e := range in.Library {
		if _, ok := s.app.Sources.Get(e.Source); !ok || e.Ref == "" {
			skipped++
			continue
		}
		id, err := s.app.UpsertManga(e.Source, source.Manga{Ref: e.Ref, Title: e.Title, Adult: e.Zone == "adult"})
		if err != nil {
			skipped++
			continue
		}
		if e.Zone == "adult" && !p.Adult() {
			skipped++
			continue
		}
		if _, err := s.app.AddToLibrary(u.ID, id); err == nil {
			_ = s.app.SetLibrarySettings(u.ID, id, app.LibrarySettings{Notify: e.Notify, AutoDownload: e.AutoDownload, Status: e.Status})
			added++
		}
	}
	for _, e := range in.Progress {
		var cid int64
		err := s.app.DB.QueryRow(`SELECT c.id FROM chapters c JOIN manga m ON m.id=c.manga_id WHERE m.source=? AND m.ref=? AND c.ref=?`, e.Source, e.Ref, e.ChapterRef).Scan(&cid)
		if err == nil && s.app.SetProgress(u.ID, cid, e.Page, e.Read) == nil {
			restored++
		}
	}
	s.json(w, 200, map[string]any{"added": added, "skipped": skipped, "progressRestored": restored,
		"note": "El progreso solo se recupera de los capítulos que el servidor ya conoce; vuelve a abrir cada manga para sincronizar el resto."})
}
