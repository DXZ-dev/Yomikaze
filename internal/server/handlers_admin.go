package server

import (
	"net/http"
	"strings"

	"mangaku/internal/app"
)

// GET /api/admin/stats — cifras globales del servidor.
func (s *Server) adminStats(w http.ResponseWriter, r *http.Request, u *app.User) {
	s.json(w, 200, s.app.AdminStats())
}

// GET /api/admin/log — últimas acciones del panel.
func (s *Server) adminLog(w http.ResponseWriter, r *http.Request, u *app.User) {
	s.json(w, 200, map[string]any{"items": s.app.AdminLog(100)})
}

// POST /api/users/{id}/logout — cierra todas las sesiones de un usuario.
func (s *Server) userLogout(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := s.pathID(w, r, "id")
	if !ok {
		return
	}
	n, err := s.app.RevokeSessions(id)
	if err != nil {
		s.fail(w, 500, "error interno")
		return
	}
	s.app.LogAdmin(u.Username, "cerró las sesiones de", s.app.UsernameByID(id))
	s.json(w, 200, map[string]any{"ok": true, "sessions": n})
}

// POST /api/admin/sources/{id}/retry — vuelve a probar una fuente ahora mismo.
func (s *Server) sourceRetry(w http.ResponseWriter, r *http.Request, u *app.User) {
	id := r.PathValue("id")
	if strings.TrimSpace(id) == "" {
		s.fail(w, 400, "falta la fuente")
		return
	}
	h, ok := s.app.RetrySource(id)
	if !ok {
		s.fail(w, 404, "fuente no encontrada")
		return
	}
	s.app.LogAdmin(u.Username, "reconectó la fuente", id+" → "+h.Status)
	s.json(w, 200, h)
}

// POST /api/me/visit — cuenta el día de hoy en la racha de visitas y devuelve la racha.
func (s *Server) visit(w http.ResponseWriter, r *http.Request, u *app.User) {
	var body struct {
		Date string `json:"date"`
	}
	if !s.readJSON(w, r, &body) {
		return
	}
	v, err := s.app.TouchVisit(u.ID, body.Date)
	if err != nil {
		s.fail(w, 400, err.Error())
		return
	}
	s.json(w, 200, v)
}

// GET /api/me/xp — nivel, XP y rango del usuario.
func (s *Server) myXP(w http.ResponseWriter, r *http.Request, u *app.User) {
	x := s.app.UserXP(u.ID)
	s.json(w, 200, struct {
		app.XP
		Achievements []app.Achievement `json:"achievements"`
	}{x, s.app.Achievements(u.ID, x)})
}

// PUT /api/me/mailnotify — activa o desactiva el resumen por correo de capítulos nuevos.
func (s *Server) putMailNotify(w http.ResponseWriter, r *http.Request, u *app.User) {
	var body struct {
		On bool `json:"on"`
	}
	if !s.readJSON(w, r, &body) {
		return
	}
	if body.On && !u.Verified {
		s.fail(w, 400, "verifica tu correo para recibir avisos")
		return
	}
	if err := s.app.SetMailNotify(u.ID, body.On); err != nil {
		s.fail(w, 500, "error interno")
		return
	}
	s.json(w, 200, map[string]any{"ok": true, "mailNotify": body.On})
}
