package app

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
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
		"\r\nDate: " + time.Now().Format(time.RFC1123Z) + "\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n" + body + "\r\n"
	if _, err := w.Write([]byte(msg)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return cl.Quit()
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
		body := "Confirma este correo para activar tu cuenta de administrador de Yomikaze (vale 24 horas):\n\n" + base + "/verify?token=" + tok + "\n"
		if err := a.SendMail(e, "Confirma tu cuenta de Yomikaze", body); err != nil {
			return notes, fmt.Errorf("enviar a %s: %w", e, err)
		}
		notes = append(notes, "enviado a "+e+" "+created)
	}
	return notes, nil
}
