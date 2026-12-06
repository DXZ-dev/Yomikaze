package server

import (
	"errors"
	"net/http"

	"mangaku/internal/app"
)

func (s *Server) updatesStatus(w http.ResponseWriter, r *http.Request, u *app.User) {
	s.json(w, 200, s.app.UpdateStatus())
}

func (s *Server) notifList(w http.ResponseWriter, r *http.Request, u *app.User) {
	p := s.app.GetPrefs(u.ID)
	st := r.URL.Query().Get("state")
	if st != "" && st != app.NotifNew && st != app.NotifRead && st != app.NotifArchived {
		s.fail(w, 400, "estado no válido")
		return
	}
	limit := atoiDef(r.URL.Query().Get("limit"), 40)
	if limit > 100 {
		limit = 100
	}
	offset := atoiDef(r.URL.Query().Get("offset"), 0)
	items, err := s.app.Notifications(u.ID, st, p.Adult(), limit+1, offset)
	if err != nil {
		s.fail(w, 500, "error interno")
		return
	}
	more := len(items) > limit
	if more {
		items = items[:limit]
	}
	s.json(w, 200, map[string]any{"items": items, "hasMore": more, "counts": s.app.NotificationCounts(u.ID, p.Adult())})
}

func (s *Server) notifCount(w http.ResponseWriter, r *http.Request, u *app.User) {
	p := s.app.GetPrefs(u.ID)
	c := s.app.NotificationCounts(u.ID, p.Adult())
	s.json(w, 200, map[string]any{"counts": c, "update": s.app.UpdateStatus()})
}

func (s *Server) notifBulk(w http.ResponseWriter, r *http.Request, u *app.User) {
	var body struct {
		Action string `json:"action"`
	}
	if !s.readJSON(w, r, &body) {
		return
	}
	n, err := s.app.BulkNotifications(u.ID, body.Action)
	if err != nil {
		s.fail(w, 400, err.Error())
		return
	}
	p := s.app.GetPrefs(u.ID)
	s.json(w, 200, map[string]any{"changed": n, "counts": s.app.NotificationCounts(u.ID, p.Adult())})
}

func (s *Server) notifSet(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := s.pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		State string `json:"state"`
	}
	if !s.readJSON(w, r, &body) {
		return
	}
	if err := s.app.SetNotificationState(u.ID, id, body.State); err != nil {
		if errors.Is(err, app.ErrNotFound) {
			s.fail(w, 404, "notificación no encontrada")
		} else {
			s.fail(w, 400, err.Error())
		}
		return
	}
	p := s.app.GetPrefs(u.ID)
	s.json(w, 200, map[string]any{"counts": s.app.NotificationCounts(u.ID, p.Adult())})
}

func (s *Server) notifDelete(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := s.pathID(w, r, "id")
	if !ok {
		return
	}
	_ = s.app.DeleteNotification(u.ID, id)
	p := s.app.GetPrefs(u.ID)
	s.json(w, 200, map[string]any{"counts": s.app.NotificationCounts(u.ID, p.Adult())})
}

func (s *Server) libSettingsGet(w http.ResponseWriter, r *http.Request, u *app.User) {
	m, _, ok := s.loadManga(w, r, u)
	if !ok {
		return
	}
	set, in := s.app.GetLibrarySettings(u.ID, m.ID)
	s.json(w, 200, map[string]any{"inLibrary": in, "notify": set.Notify, "autoDownload": set.AutoDownload, "status": set.Status})
}

func (s *Server) libSettingsPut(w http.ResponseWriter, r *http.Request, u *app.User) {
	m, _, ok := s.loadManga(w, r, u)
	if !ok {
		return
	}
	var body app.LibrarySettings
	if !s.readJSON(w, r, &body) {
		return
	}
	if u.Role != "admin" {
		body.AutoDownload = false
	}
	if err := s.app.SetLibrarySettings(u.ID, m.ID, body); err != nil {
		if errors.Is(err, app.ErrNotFound) {
			s.fail(w, 404, "el manga no está en tu biblioteca")
		} else {
			s.fail(w, 400, err.Error())
		}
		return
	}
	set, _ := s.app.GetLibrarySettings(u.ID, m.ID)
	s.json(w, 200, map[string]any{"inLibrary": true, "notify": set.Notify, "autoDownload": set.AutoDownload, "status": set.Status})
}
