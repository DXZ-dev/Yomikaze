package server

import (
	"fmt"
	"html"
	"net/http"
	"net/mail"
	"strings"

	"mangaku/internal/app"
)

// POST /api/password/forgot — {identifier: correo o usuario, captcha, website}. Responde siempre igual para no revelar qué cuentas existen.
func (s *Server) forgotPassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Identifier string `json:"identifier"`
		Website    string `json:"website"`
		Captcha    struct {
			Token string `json:"token"`
			Nonce string `json:"nonce"`
		} `json:"captcha"`
	}
	if !s.readJSON(w, r, &in) {
		return
	}
	ip := clientIP(r)
	if in.Website != "" || !s.captcha.verify(in.Captcha.Token, in.Captcha.Nonce) {
		s.fail(w, 400, "no se pudo completar la verificación de seguridad; recarga e inténtalo de nuevo")
		return
	}
	if !s.login.allow("forgot:"+ip) || !s.userFail.allow("forgot:"+strings.ToLower(strings.TrimSpace(in.Identifier))) {
		s.fail(w, 429, "demasiados intentos, espera unos minutos")
		return
	}
	if s.app.MailEnabled() {
		if email, user, tok, ok := s.app.RequestPasswordReset(in.Identifier); ok {
			link := s.publicBase(r) + "/reset?token=" + tok
			go func() {
				if err := s.app.SendResetMail(email, user, link); err != nil {
					s.log.Warn("reset mail failed", "err", err)
				}
			}()
		}
	}
	s.json(w, 200, map[string]any{"ok": true})
}

const resetCSS = `body{margin:0;min-height:100vh;display:grid;place-items:center;background:#0b0b12;color:#e9e7f2;font:16px/1.5 system-ui,sans-serif;padding:24px}main{max-width:380px;width:100%;background:#161622;border:1px solid #232338;border-radius:18px;padding:26px}h1{margin:0 0 6px;font-size:1.6rem}h1 b{color:#b69cff}label{display:block;margin:14px 0 4px;color:#b0aec0;font-size:.85rem}input{width:100%;box-sizing:border-box;padding:12px;border-radius:10px;border:1px solid #2c2c44;background:#0f0f19;color:#fff;font-size:1rem}button,a.btn{display:inline-block;margin-top:18px;width:100%;box-sizing:border-box;text-align:center;background:linear-gradient(135deg,#b69cff,#ff7ab6);color:#1b0f3a;font-weight:800;text-decoration:none;padding:13px;border:0;border-radius:12px;font-size:1rem;cursor:pointer}.err{color:#ff7a7a;margin-top:12px}.muted{color:#9a98ae;font-size:.85rem}`

func resetPage(w http.ResponseWriter, code int, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(code)
	fmt.Fprintf(w, `<!doctype html><html lang="es"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex"><title>Yomikaze · Contraseña</title><style>%s</style></head><body><main><h1>Yomi<b>kaze</b></h1>%s</main></body></html>`, resetCSS, body)
}

func resetForm(token, msg string) string {
	e := ""
	if msg != "" {
		e = `<p class="err">` + html.EscapeString(msg) + `</p>`
	}
	return `<p class="muted">Elige tu nueva contraseña (mínimo 8 caracteres).</p><form method="post" action="/reset"><input type="hidden" name="token" value="` + html.EscapeString(token) + `">` +
		`<label>Nueva contraseña</label><input type="password" name="password" minlength="8" required autocomplete="new-password" autofocus>` +
		`<label>Repite la contraseña</label><input type="password" name="password2" minlength="8" required autocomplete="new-password">` + e + `<button type="submit">Guardar contraseña</button></form>`
}

// GET /reset?token=… muestra el formulario; POST /reset lo procesa. El token (secreto, un solo uso, 1 h) hace de protección CSRF.
func (s *Server) resetPageGet(w http.ResponseWriter, r *http.Request) {
	tok := r.URL.Query().Get("token")
	if len(tok) < 32 {
		resetPage(w, 400, `<p class="err">El enlace no es válido o ya caducó.</p><a class="btn" href="/web#/forgot">Pedir uno nuevo</a>`)
		return
	}
	resetPage(w, 200, resetForm(tok, ""))
}

func (s *Server) resetPagePost(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<14)
	if err := r.ParseForm(); err != nil {
		resetPage(w, 400, resetForm("", "Solicitud inválida"))
		return
	}
	tok, p1, p2 := r.PostFormValue("token"), r.PostFormValue("password"), r.PostFormValue("password2")
	if !s.login.allow("reset:" + clientIP(r)) {
		resetPage(w, 429, resetForm(tok, "Demasiados intentos, espera unos minutos."))
		return
	}
	if p1 != p2 {
		resetPage(w, 400, resetForm(tok, "Las contraseñas no coinciden."))
		return
	}
	if err := s.app.ResetPassword(tok, p1); err != nil {
		if err == app.ErrBadToken {
			resetPage(w, 400, `<p class="err">El enlace no es válido o ya caducó.</p><a class="btn" href="/web#/forgot">Pedir uno nuevo</a>`)
		} else {
			resetPage(w, 400, resetForm(tok, err.Error()))
		}
		return
	}
	resetPage(w, 200, `<p>✅ <b>Contraseña actualizada.</b> Se cerró tu sesión en todos los dispositivos; entra con la nueva.</p><a class="btn" href="/web#/login">Iniciar sesión</a>`)
}

// support recibe una petición de ayuda (con o sin sesión) y la envía por correo a los administradores.
func (s *Server) support(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Username string `json:"username"`
		Message  string `json:"message"`
		Website  string `json:"website"`
		Captcha  struct {
			Token string `json:"token"`
			Nonce string `json:"nonce"`
		} `json:"captcha"`
	}
	if !s.readJSON(w, r, &in) {
		return
	}
	if in.Website != "" || !s.captcha.verify(in.Captcha.Token, in.Captcha.Nonce) {
		s.fail(w, 400, "no se pudo completar la verificación de seguridad; recarga e inténtalo de nuevo")
		return
	}
	in.Email, in.Message, in.Name = strings.TrimSpace(in.Email), strings.TrimSpace(in.Message), strings.TrimSpace(in.Name)
	if _, err := mail.ParseAddress(in.Email); err != nil || strings.ContainsAny(in.Email, "\r\n<>,") || len(in.Email) > 200 {
		s.fail(w, 400, "escribe un correo válido para poder responderte")
		return
	}
	if n := len([]rune(in.Message)); n < 10 || n > 3000 {
		s.fail(w, 400, "cuéntanos tu problema con al menos 10 y como máximo 3000 caracteres")
		return
	}
	if !s.app.MailEnabled() {
		s.fail(w, 503, "el servidor no tiene el correo configurado; avisa al administrador directamente")
		return
	}
	if !s.supportLim.allow("support:" + clientIP(r)) {
		s.fail(w, 429, "ya enviaste varias peticiones; espera un rato o revisa tu correo")
		return
	}
	if in.Name == "" {
		in.Name = "Sin nombre"
	}
	if r := []rune(in.Name); len(r) > 60 {
		in.Name = string(r[:60])
	}
	if r := []rune(in.Username); len(r) > 40 {
		in.Username = string(r[:40])
	}
	go func() {
		if err := s.app.SendSupport(in.Name, in.Email, in.Username, in.Message); err != nil {
			s.app.Log.Warn("support mail failed", "err", err)
		}
	}()
	s.json(w, 200, map[string]any{"ok": true})
}
