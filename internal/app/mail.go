package app

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"
)

var ErrBadEmail = errors.New("escribe un correo electrónico válido")
var ErrBadToken = errors.New("el enlace no es válido o ya caducó")

// MailEnabled reports whether outgoing mail is configured (then new accounts must verify their e-mail).
func (a *App) MailEnabled() bool { return a.Cfg.SMTPHost != "" && a.Cfg.SMTPUser != "" }

func normEmail(e string) (string, error) {
	e = strings.TrimSpace(e)
	addr, err := mail.ParseAddress(e)
	if err != nil || addr.Address != e || !strings.Contains(e, ".") || len(e) > 200 {
		return "", ErrBadEmail
	}
	return strings.ToLower(e), nil
}

// RequestVerifiedAccount creates a pending account bound to an e-mail and returns the verification token.
func (a *App) RequestVerifiedAccount(username, password, language, email string) (token string, err error) {
	email, err = normEmail(email)
	if err != nil {
		return "", err
	}
	u, err := a.RequestAccount(username, password, language)
	if err != nil {
		return "", err
	}
	if _, err := a.DB.Exec(`UPDATE users SET email=? WHERE id=?`, email, u.ID); err != nil {
		_ = a.DeleteUser(u.ID)
		if strings.Contains(err.Error(), "UNIQUE") {
			return "", errors.New("ese correo ya está registrado")
		}
		return "", err
	}
	return a.newEmailToken(u.ID)
}

func (a *App) newEmailToken(uid int64) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	tok := hex.EncodeToString(b)
	h := sha256.Sum256([]byte(tok))
	_, _ = a.DB.Exec(`DELETE FROM email_tokens WHERE user_id=?`, uid)
	_, err := a.DB.Exec(`INSERT INTO email_tokens(token_hash,user_id,expires_at) VALUES(?,?,?)`, hex.EncodeToString(h[:]), uid, time.Now().Add(24*time.Hour).Unix())
	return tok, err
}

// ResendToken issues a new token for a still-pending account after checking its credentials.
func (a *App) ResendToken(username, password string) (email, token string, err error) {
	var id int64
	var hash, role string
	var em *string
	row := a.DB.QueryRow(`SELECT id,pass_hash,role,email FROM users WHERE username=?`, strings.TrimSpace(username))
	if err = row.Scan(&id, &hash, &role, &em); err != nil || em == nil || role != "pending" {
		return "", "", ErrNotFound
	}
	if _, e := a.Authenticate(username, password); !errors.Is(e, ErrPending) {
		return "", "", ErrBadCredentials
	}
	token, err = a.newEmailToken(id)
	return *em, token, err
}

// VerifyEmail activates the account that owns the token (automatic approval).
func (a *App) VerifyEmail(token string) error {
	h := sha256.Sum256([]byte(token))
	var uid, exp int64
	if err := a.DB.QueryRow(`SELECT user_id,expires_at FROM email_tokens WHERE token_hash=?`, hex.EncodeToString(h[:])).Scan(&uid, &exp); err != nil || exp < time.Now().Unix() {
		return ErrBadToken
	}
	if _, err := a.DB.Exec(`UPDATE users SET email_verified=1 WHERE id=?`, uid); err != nil {
		return err
	}
	if _, err := a.DB.Exec(`UPDATE users SET role='user' WHERE id=? AND role='pending'`, uid); err != nil {
		return err
	}
	_, _ = a.DB.Exec(`DELETE FROM email_tokens WHERE user_id=?`, uid)
	a.EnsureAdmins()
	return nil
}

// IsProtectedEmail reports whether the e-mail belongs to the permanent administrators (MANGAKU_ADMIN_EMAILS).
func (a *App) IsProtectedEmail(email string) bool {
	email = strings.ToLower(strings.TrimSpace(email))
	for _, e := range a.Cfg.AdminEmails {
		if e == email {
			return true
		}
	}
	return false
}

// EnsureAdmins promotes every verified account that owns a permanent-admin e-mail. Runs at start-up and after each verification.
func (a *App) EnsureAdmins() {
	for _, e := range a.Cfg.AdminEmails {
		_, _ = a.DB.Exec(`UPDATE users SET role='admin' WHERE lower(email)=? AND email_verified=1 AND role<>'admin'`, e)
	}
}

// SendMail sends a plain-text UTF-8 message through the configured SMTP server (STARTTLS on 587, TLS on 465).
func (a *App) SendMail(to, subject, body string) error {
	return a.sendRaw(to, subject, "text/plain; charset=utf-8", body)
}

// SendVerifyMail sends the confirmation e-mail as text + HTML (multipart), which filters trust far more than a bare link.
func (a *App) SendVerifyMail(to, user, link string) error {
	text := "Hola " + user + ",\r\n\r\nGracias por registrarte en Yomikaze. Para activar tu cuenta abre este enlace (vale 24 horas):\r\n\r\n" + link +
		"\r\n\r\nSi tú no creaste esta cuenta, puedes ignorar este mensaje; no se hará nada.\r\n\r\n— Yomikaze\r\n"
	esc := html.EscapeString
	page := `<!doctype html><html lang="es"><body style="margin:0;background:#f4f3f8;font-family:Arial,Helvetica,sans-serif;color:#1d1b2b"><table role="presentation" width="100%" cellpadding="0" cellspacing="0"><tr><td align="center" style="padding:28px 12px"><table role="presentation" width="480" cellpadding="0" cellspacing="0" style="max-width:480px;background:#ffffff;border-radius:14px;padding:28px"><tr><td>` +
		`<h2 style="margin:0 0 12px">Yomi<span style="color:#7b5cff">kaze</span></h2><p style="margin:0 0 14px">Hola <b>` + esc(user) + `</b>,</p><p style="margin:0 0 18px">Gracias por registrarte. Confirma tu correo para activar tu cuenta:</p>` +
		`<p style="margin:0 0 22px"><a href="` + esc(link) + `" style="background:#7b5cff;color:#ffffff;text-decoration:none;padding:12px 22px;border-radius:10px;font-weight:bold;display:inline-block">Activar mi cuenta</a></p>` +
		`<p style="font-size:13px;color:#666;margin:0 0 8px">O copia este enlace en tu navegador (vale 24 horas):<br>` + esc(link) + `</p><p style="font-size:13px;color:#666;margin:0">Si no creaste esta cuenta, ignora este mensaje.</p></td></tr></table></td></tr></table></body></html>`
	b := "yk" + hex.EncodeToString(msgID())
	body := "--" + b + "\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n" + text +
		"\r\n--" + b + "\r\nContent-Type: text/html; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n" + page + "\r\n--" + b + "--"
	return a.sendRaw(to, "Activa tu cuenta de Yomikaze", `multipart/alternative; boundary="`+b+`"`, body)
}

func (a *App) sendRaw(to, subject, contentType, body string) error {
	c := a.Cfg
	from := c.SMTPFrom
	if from == "" {
		from = c.SMTPUser
	}
	fromAddr := from
	if p, err := mail.ParseAddress(from); err == nil {
		fromAddr = p.Address
	}
	addr := net.JoinHostPort(c.SMTPHost, fmt.Sprint(c.SMTPPort))
	d := &net.Dialer{Timeout: 15 * time.Second}
	var conn net.Conn
	var err error
	tlsCfg := &tls.Config{ServerName: c.SMTPHost}
	if c.SMTPPort == 465 {
		conn, err = tls.DialWithDialer(d, "tcp", addr, tlsCfg)
	} else {
		conn, err = d.Dial("tcp", addr)
	}
	if err != nil {
		return err
	}
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	cl, err := smtp.NewClient(conn, c.SMTPHost)
	if err != nil {
		return err
	}
	defer cl.Close()
	if c.SMTPPort != 465 {
		if ok, _ := cl.Extension("STARTTLS"); ok {
			if err := cl.StartTLS(tlsCfg); err != nil {
				return err
			}
		}
	}
	if err := cl.Auth(smtp.PlainAuth("", c.SMTPUser, c.SMTPPass, c.SMTPHost)); err != nil {
		return err
	}
	if err := cl.Mail(fromAddr); err != nil {
		return err
	}
	if err := cl.Rcpt(to); err != nil {
		return err
	}
	w, err := cl.Data()
	if err != nil {
		return err
	}
	msg := "From: " + from + "\r\nTo: " + to + "\r\nSubject: " + mime.QEncoding.Encode("utf-8", subject) +
		"\r\nMessage-ID: <" + hex.EncodeToString(msgID()) + "@" + domainOf(fromAddr) + ">\r\nDate: " + time.Now().Format(time.RFC1123Z) + "\r\nMIME-Version: 1.0\r\nContent-Type: " + contentType + "\r\nContent-Transfer-Encoding: 8bit\r\nReply-To: " + fromAddr + "\r\nAuto-Submitted: auto-generated\r\nX-Auto-Response-Suppress: All\r\n\r\n" + body + "\r\n"
	if _, err := w.Write([]byte(msg)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	err = cl.Quit()
	a.Log.Info("verification mail accepted by SMTP server", "to", to)
	return err
}

func msgID() []byte { b := make([]byte, 12); _, _ = rand.Read(b); return b }

func domainOf(addr string) string {
	if i := strings.LastIndex(addr, "@"); i >= 0 {
		return addr[i+1:]
	}
	return "localhost"
}

// PurgeUnverified borra las cuentas con correo que nunca lo confirmaron (más de 48 h), para que no ocupen nombres de usuario.
func (a *App) PurgeUnverified() {
	_, _ = a.DB.Exec(`DELETE FROM users WHERE role='pending' AND email IS NOT NULL AND email_verified=0 AND created_at < ?`, time.Now().Add(-48*time.Hour).Unix())
}

// SendAdminVerifications emails a confirmation link to every permanent-admin address (creating a pending account,
// with a random password, for any address that has none). It returns a note per address.
func (a *App) SendAdminVerifications(base string) ([]string, error) {
	var notes []string
	for _, e := range a.Cfg.AdminEmails {
		var id int64
		err := a.DB.QueryRow(`SELECT id FROM users WHERE lower(email)=?`, e).Scan(&id)
		created := ""
		if err != nil {
			local := strings.Split(e, "@")[0]
			b := make([]byte, 12)
			_, _ = rand.Read(b)
			pw := hex.EncodeToString(b)
			u, err := a.createUser(local, pw, "pending", Prefs{"languages": a.Cfg.DefaultLangs})
			if err != nil {
				return notes, fmt.Errorf("crear cuenta para %s: %w", e, err)
			}
			if _, err := a.DB.Exec(`UPDATE users SET email=? WHERE id=?`, e, u.ID); err != nil {
				return notes, err
			}
			id, created = u.ID, fmt.Sprintf("cuenta nueva «%s» con contraseña temporal %s", local, pw)
		} else {
			_, _ = a.DB.Exec(`UPDATE users SET email_verified=0 WHERE id=?`, id)
		}
		tok, err := a.newEmailToken(id)
		if err != nil {
			return notes, err
		}
		if err := a.SendVerifyMail(e, strings.Split(e, "@")[0], base+"/verify?token="+tok); err != nil {
			return notes, fmt.Errorf("enviar a %s: %w", e, err)
		}
		notes = append(notes, "enviado a "+e+" "+created)
	}
	return notes, nil
}
