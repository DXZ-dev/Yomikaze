package server

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"mangaku/internal/app"
)

type creds struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	n, err := s.app.CountUsers()
	if err != nil {
		s.fail(w, 500, "error de base de datos")
		return
	}
	s.json(w, 200, map[string]any{"needsSetup": n == 0, "version": s.version, "emailVerification": s.app.MailEnabled()})
}

func (s *Server) bootstrap(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(cookieName); err == nil {
		user, err := s.app.UserBySession(cookie.Value)
		if err == nil {
			s.json(w, 200, s.meBody(user))
			return
		}
		if !errors.Is(err, app.ErrNotFound) {
			s.fail(w, 500, "error de base de datos")
			return
		}
		s.clearCookie(w, r)
	}
	s.status(w, r)
}

// setup creates the first administrator; it only works while no user exists.
func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	if !s.login.allow("setup:" + clientIP(r)) {
		s.fail(w, http.StatusTooManyRequests, "demasiados intentos, espera unos minutos")
		return
	}
	n, err := s.app.CountUsers()
	if err != nil {
		s.fail(w, 500, "error de base de datos")
		return
	}
	if n > 0 {
		s.fail(w, http.StatusConflict, "el servidor ya está configurado")
		return
	}
	var c creds
	if !s.readJSON(w, r, &c) {
		return
	}
	u, err := s.app.CreateUser(c.Username, c.Password, "admin")
	if err != nil {
		s.fail(w, http.StatusBadRequest, err.Error())
		return
	}
	s.startSession(w, r, u)
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, u *app.User) {
	tok, err := s.app.CreateSession(u.ID)
	if err != nil {
		s.fail(w, 500, "no se pudo crear la sesión")
		return
	}
	s.setCookie(w, r, tok)
	s.json(w, 200, s.meBody(u))
}

func (s *Server) requestAccount(w http.ResponseWriter, r *http.Request) {
	if !s.login.allow("register:" + clientIP(r)) {
		s.fail(w, 429, "demasiados intentos, espera unos minutos")
		return
	}
	var c struct {
		creds
		Language string `json:"language"`
		Email    string `json:"email"`
		Website  string `json:"website"` // señuelo: las personas no lo ven, los bots lo rellenan
		Captcha  struct {
			Token string `json:"token"`
			Nonce string `json:"nonce"`
		} `json:"captcha"`
	}
	if !s.readJSON(w, r, &c) {
		return
	}
	if c.Website != "" || !s.captcha.verify(c.Captcha.Token, c.Captcha.Nonce) {
		s.fail(w, 400, "no se pudo verificar que eres una persona; recarga e inténtalo de nuevo")
		return
	}
	if disposableEmail(strings.TrimSpace(c.Email)) {
		s.fail(w, 400, "usa un correo real (los correos temporales no se admiten)")
		return
	}
	if !s.regGlobal.allow("all") {
		s.fail(w, 429, "hay demasiados registros ahora mismo; inténtalo más tarde")
		return
	}
	n, err := s.app.CountUsers()
	if err != nil {
		s.fail(w, 500, "error interno")
		return
	}
	if n == 0 {
		s.fail(w, 409, "primero se debe configurar el servidor")
		return
	}
	if s.app.MailEnabled() { // con correo configurado: verificación por e-mail y aprobación automática
		tok, err := s.app.RequestVerifiedAccount(c.Username, c.Password, c.Language, c.Email)
		if err != nil {
			if errors.Is(err, app.ErrExists) {
				s.fail(w, 409, "ese nombre de usuario no está disponible")
			} else {
				s.fail(w, 400, err.Error())
			}
			return
		}
		if err := s.sendVerification(r, strings.ToLower(strings.TrimSpace(c.Email)), c.Username, tok); err != nil {
			s.log.Warn("verification mail failed", "err", err)
			s.fail(w, 502, "no se pudo enviar el correo de verificación; pulsa «Reenviar» en unos minutos")
			return
		}
		s.json(w, 201, map[string]bool{"pending": true, "verify": true})
		return
	}
	if _, err := s.app.RequestAccount(c.Username, c.Password, c.Language); err != nil {
		if errors.Is(err, app.ErrExists) {
			s.fail(w, 409, "ese nombre de usuario no está disponible")
		} else {
			s.fail(w, 400, err.Error())
		}
		return
	}
	s.json(w, 201, map[string]bool{"pending": true})
}

func (s *Server) approveAccount(w http.ResponseWriter, r *http.Request, adm *app.User) {
	id, ok := s.pathID(w, r, "id")
	if !ok {
		return
	}
	if err := s.app.ApproveAccount(id); err != nil {
		if errors.Is(err, app.ErrNotFound) {
			s.fail(w, 404, "no hay una solicitud pendiente para ese usuario")
		} else {
			s.fail(w, 500, "error interno")
		}
		return
	}
	s.app.LogAdmin(adm.Username, "aprobó la cuenta de", s.app.UsernameByID(id))
	s.json(w, 200, map[string]bool{"ok": true})
}

func (s *Server) verifyUserManually(w http.ResponseWriter, r *http.Request, adm *app.User) {
	id, ok := s.pathID(w, r, "id")
	if !ok {
		return
	}
	if err := s.app.ManualVerify(id); err != nil {
		if errors.Is(err, app.ErrNotFound) {
			s.fail(w, 404, "esa cuenta no tiene correo que verificar")
		} else {
			s.fail(w, 500, "error interno")
		}
		return
	}
	s.app.LogAdmin(adm.Username, "verificó el correo de", s.app.UsernameByID(id))
	s.json(w, 200, map[string]bool{"ok": true})
}

func (s *Server) doLogin(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if !s.login.allow("login:" + ip) {
		s.fail(w, http.StatusTooManyRequests, "demasiados intentos, espera unos minutos")
		return
	}
	var c creds
	if !s.readJSON(w, r, &c) {
		return
	}
	ukey := "u:" + strings.ToLower(strings.TrimSpace(c.Username))
	if !s.userFail.allow(ukey) {
		s.fail(w, 429, "demasiados intentos con este usuario, espera unos minutos")
		return
	}
	u, err := s.app.Authenticate(c.Username, c.Password)
	if err != nil {
		if errors.Is(err, app.ErrBadCredentials) {
			s.fail(w, http.StatusUnauthorized, err.Error())
		} else if errors.Is(err, app.ErrPending) {
			msg := err.Error()
			if s.app.MailEnabled() {
				msg = "confirma tu correo: abre el enlace que te enviamos para activar la cuenta"
			}
			s.fail(w, http.StatusForbidden, msg)
		} else {
			s.fail(w, 500, "error interno")
		}
		return
	}
	s.login.reset("login:" + ip)
	s.userFail.reset(ukey)
	s.startSession(w, r, u)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		s.app.DeleteSession(c.Value)
	}
	s.clearCookie(w, r)
	s.json(w, 200, map[string]any{"ok": true})
}

func (s *Server) meBody(u *app.User) map[string]any {
	return map[string]any{"user": u, "prefs": s.app.GetPrefs(u.ID), "version": s.version, "emailRequired": s.app.MailEnabled() && !u.Verified, "mailNotify": s.app.MailNotify(u.ID), "mailEnabled": s.app.MailEnabled()}
}

func (s *Server) me(w http.ResponseWriter, r *http.Request, u *app.User) {
	s.json(w, 200, s.meBody(u))
}

func (s *Server) putPrefs(w http.ResponseWriter, r *http.Request, u *app.User) {
	var p app.Prefs
	if !s.readJSON(w, r, &p) {
		return
	}
	if arr, ok := p["languages"].([]any); ok && len(arr) > 12 {
		s.fail(w, 400, "demasiados idiomas")
		return
	}
	if err := s.app.SetPrefs(u.ID, p); err != nil {
		s.fail(w, 400, err.Error())
		return
	}
	s.json(w, 200, s.app.GetPrefs(u.ID))
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request, u *app.User) {
	var body struct {
		Current string `json:"current"`
		Next    string `json:"next"`
	}
	if !s.readJSON(w, r, &body) {
		return
	}
	if !s.login.allow("pw:" + clientIP(r)) {
		s.fail(w, http.StatusTooManyRequests, "demasiados intentos, espera unos minutos")
		return
	}
	if err := s.app.ChangePassword(u.ID, body.Current, body.Next); err != nil {
		s.fail(w, http.StatusBadRequest, err.Error())
		return
	}
	s.json(w, 200, map[string]any{"ok": true})
}

// ---------- admin ----------

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request, u *app.User) {
	users, err := s.app.ListUsers()
	if err != nil {
		s.fail(w, 500, "error interno")
		return
	}
	s.json(w, 200, map[string]any{"users": users})
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request, u *app.User) {
	var c struct {
		creds
		Role string `json:"role"`
	}
	if !s.readJSON(w, r, &c) {
		return
	}
	nu, err := s.app.CreateUser(c.Username, c.Password, c.Role)
	if err != nil {
		code := 400
		if errors.Is(err, app.ErrExists) {
			code = http.StatusConflict
		}
		s.fail(w, code, err.Error())
		return
	}
	s.app.LogAdmin(u.Username, "creó el usuario", nu.Username+" ("+nu.Role+")")
	s.json(w, 201, nu)
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := s.pathID(w, r, "id")
	if !ok {
		return
	}
	if id == u.ID {
		s.fail(w, 400, "no puedes eliminar tu propio usuario")
		return
	}
	name := s.app.UsernameByID(id)
	if err := s.app.DeleteUser(id); err != nil {
		s.fail(w, 400, err.Error())
		return
	}
	s.app.LogAdmin(u.Username, "eliminó al usuario", name)
	s.json(w, 200, map[string]any{"ok": true})
}

func (s *Server) adminInfo(w http.ResponseWriter, r *http.Request, u *app.User) {
	var srcs []map[string]any
	for _, src := range s.app.Sources.List() {
		i := src.Info()
		h := s.app.Health(i.ID)
		srcs = append(srcs, map[string]any{"id": i.ID, "name": i.Name, "kind": i.Kind, "adult": i.Adult, "status": h.Status, "ms": h.Ms, "fails": h.Fails})
	}
	crashes, lastBackup, lastBackupAt := 0, "", int64(0)
	if ents, err := os.ReadDir(filepath.Join(s.app.Cfg.DataDir, "crashes")); err == nil {
		crashes = len(ents)
	}
	if m, _ := filepath.Glob("/root/backups/auto/yomikaze-*.tar.gz"); len(m) > 0 {
		sort.Strings(m)
		lastBackup = filepath.Base(m[len(m)-1])
		if st, err := os.Stat(m[len(m)-1]); err == nil {
			lastBackupAt = st.ModTime().Unix()
		}
	}
	var fs syscall.Statfs_t
	var diskFree, diskTotal uint64
	if syscall.Statfs(s.app.Cfg.DataDir, &fs) == nil {
		diskFree, diskTotal = fs.Bavail*uint64(fs.Bsize), fs.Blocks*uint64(fs.Bsize)
	}
	s.json(w, 200, map[string]any{
		"version":       s.version,
		"downloadBytes": s.app.DownloadsSize(),
		"cacheBytes":    app.DirSize(s.app.Cfg.DataDir + "/cache"),
		"cacheMaxMB":    s.app.Cfg.CacheMaxMB,
		"libraryDir":    s.app.Cfg.LibraryDir,
		"sources":       srcs,
		"crashes":       crashes,
		"lastBackup":    lastBackup,
		"lastBackupAt":  lastBackupAt,
		"diskFree":      diskFree,
		"diskTotal":     diskTotal,
	})
}

// GET /api/admin/crashes — últimos informes de cierres inesperados enviados por la app.
func (s *Server) adminCrashes(w http.ResponseWriter, r *http.Request, u *app.User) {
	dir := filepath.Join(s.app.Cfg.DataDir, "crashes")
	ents, _ := os.ReadDir(dir)
	out := []map[string]any{}
	for i := len(ents) - 1; i >= 0 && len(out) < 20; i-- {
		b, err := os.ReadFile(filepath.Join(dir, ents[i].Name()))
		if err != nil {
			continue
		}
		if len(b) > 4000 {
			b = b[:4000]
		}
		out = append(out, map[string]any{"name": ents[i].Name(), "text": string(b)})
	}
	s.json(w, 200, map[string]any{"items": out})
}

func (s *Server) publicBase(r *http.Request) string {
	if s.app.Cfg.PublicURL != "" {
		return s.app.Cfg.PublicURL
	}
	if h := s.app.Cfg.HTTPSHost; h != "" {
		return "https://" + h
	}
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func (s *Server) sendVerification(r *http.Request, email, user, token string) error {
	link := s.publicBase(r) + "/verify?token=" + token
	return s.app.SendVerifyMail(email, user, link)
}

// POST /api/register/resend — reenvía el correo de verificación a una cuenta aún pendiente.
func (s *Server) resendVerification(w http.ResponseWriter, r *http.Request) {
	if !s.login.allow("resend:" + clientIP(r)) {
		s.fail(w, 429, "demasiados intentos, espera unos minutos")
		return
	}
	var c creds
	if !s.readJSON(w, r, &c) {
		return
	}
	if !s.app.MailEnabled() {
		s.fail(w, 400, "el servidor no tiene correo configurado")
		return
	}
	email, tok, err := s.app.ResendToken(c.Username, c.Password)
	if err != nil {
		s.fail(w, 400, "no hay una cuenta pendiente con esos datos")
		return
	}
	if err := s.sendVerification(r, email, c.Username, tok); err != nil {
		s.log.Warn("verification mail failed", "err", err)
		s.fail(w, 502, "no se pudo enviar el correo")
		return
	}
	s.json(w, 200, map[string]bool{"ok": true})
}

// GET /verify?token=… — el enlace del correo: activa la cuenta y muestra una página sencilla.
func (s *Server) verifyPage(w http.ResponseWriter, r *http.Request) {
	msg, ok := "¡Cuenta verificada! Ya puedes iniciar sesión en la app o en la web.", true
	if err := s.app.VerifyEmail(r.URL.Query().Get("token")); err != nil {
		msg, ok = "El enlace no es válido o ya caducó. Vuelve a registrarte o pide un nuevo correo desde la pantalla de inicio de sesión.", false
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	icon := "✅"
	if !ok {
		icon = "⚠️"
		w.WriteHeader(400)
	}
	fmt.Fprintf(w, `<!doctype html><html lang="es"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Yomikaze</title><style>body{margin:0;min-height:100vh;display:grid;place-items:center;background:#0b0b12;color:#e9e7f2;font:16px/1.5 system-ui,sans-serif;padding:24px;text-align:center}main{max-width:420px}.i{font-size:3rem}a{display:inline-block;margin-top:18px;background:linear-gradient(135deg,#b69cff,#ff7ab6);color:#1b0f3a;font-weight:800;text-decoration:none;padding:12px 22px;border-radius:14px}</style></head><body><main><div class="i">%s</div><h1>Yomi<span style="color:#b69cff">kaze</span></h1><p>%s</p><a href="/web">Ir a iniciar sesión</a></main></body></html>`, icon, msg)
}

// POST /api/users/{id}/role — {role:"user"|"admin"}
func (s *Server) setUserRole(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := s.pathID(w, r, "id")
	if !ok {
		return
	}
	var in struct {
		Role string `json:"role"`
	}
	if !s.readJSON(w, r, &in) {
		return
	}
	if id == u.ID {
		s.fail(w, 400, "no puedes cambiar tu propio rol")
		return
	}
	if err := s.app.SetRole(id, in.Role); err != nil {
		s.fail(w, 400, err.Error())
		return
	}
	s.app.LogAdmin(u.Username, "cambió el rol a "+in.Role+" de", s.app.UsernameByID(id))
	s.json(w, 200, map[string]any{"ok": true})
}

// DELETE /api/admin/crashes — borra los informes de errores de la app.
func (s *Server) clearCrashes(w http.ResponseWriter, r *http.Request, u *app.User) {
	_ = os.RemoveAll(filepath.Join(s.app.Cfg.DataDir, "crashes"))
	s.json(w, 200, map[string]any{"ok": true})
}

// POST /api/me/email — añade o cambia el correo de la cuenta; se activa al abrir el enlace enviado a la dirección nueva.
func (s *Server) changeEmail(w http.ResponseWriter, r *http.Request, u *app.User) {
	if !s.app.MailEnabled() {
		s.fail(w, 400, "el servidor no tiene correo configurado")
		return
	}
	if !s.login.allow("email:" + clientIP(r)) {
		s.fail(w, 429, "demasiados intentos, espera unos minutos")
		return
	}
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !s.readJSON(w, r, &body) {
		return
	}
	if _, err := s.app.Authenticate(u.Username, body.Password); err != nil {
		s.fail(w, 403, "la contraseña no es correcta")
		return
	}
	email := strings.ToLower(strings.TrimSpace(body.Email))
	if disposableEmail(email) {
		s.fail(w, 400, "usa un correo real (los correos temporales no se admiten)")
		return
	}
	tok, err := s.app.StartEmailChange(u.ID, email)
	if err != nil {
		s.fail(w, 400, err.Error())
		return
	}
	if u.Verified && u.Email != "" && !strings.EqualFold(u.Email, email) { // aviso al correo anterior, por seguridad
		go func(old, user, nw string) {
			_ = s.app.SendMail(old, "Solicitud de cambio de correo en Yomikaze",
				"Hola "+user+",\r\n\r\nSe pidió cambiar el correo de tu cuenta a "+nw+". El cambio solo se aplica si se abre el enlace enviado a esa dirección.\r\n\r\nSi no fuiste tú, cambia tu contraseña desde Ajustes.\r\n\r\n— Yomikaze\r\n")
		}(u.Email, u.Username, email)
	}
	if err := s.sendVerification(r, email, u.Username, tok); err != nil {
		s.log.Warn("verification mail failed", "err", err)
		s.fail(w, 502, "no se pudo enviar el correo; inténtalo de nuevo en unos minutos")
		return
	}
	s.json(w, 200, map[string]any{"ok": true, "sentTo": email})
}

// POST /api/me/email/resend — reenvía el enlace al correo aún sin verificar.
func (s *Server) resendMyEmail(w http.ResponseWriter, r *http.Request, u *app.User) {
	if !s.app.MailEnabled() {
		s.fail(w, 400, "el servidor no tiene correo configurado")
		return
	}
	if !s.login.allow("email:" + clientIP(r)) {
		s.fail(w, 429, "demasiados intentos, espera unos minutos")
		return
	}
	email, tok, err := s.app.ResendEmail(u.ID)
	if err != nil {
		s.fail(w, 400, "primero escribe tu correo")
		return
	}
	if err := s.sendVerification(r, email, u.Username, tok); err != nil {
		s.log.Warn("verification mail failed", "err", err)
		s.fail(w, 502, "no se pudo enviar el correo")
		return
	}
	s.json(w, 200, map[string]any{"ok": true, "sentTo": email})
}
