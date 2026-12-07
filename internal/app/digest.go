package app

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Aviso por correo de capítulos nuevos: un único resumen cada vez, solo a quien lo activó y tiene el correo verificado.

// SetMailNotify activa o desactiva el resumen por correo. Al activarlo no se envía lo anterior.
func (a *App) SetMailNotify(uid int64, on bool) error {
	v := 0
	if on {
		v = 1
	}
	_, err := a.DB.Exec(`UPDATE users SET mail_notify=?, digest_at=? WHERE id=?`, v, time.Now().Unix(), uid)
	return err
}

func (a *App) MailNotify(uid int64) bool {
	var v int
	_ = a.DB.QueryRow(`SELECT mail_notify FROM users WHERE id=?`, uid).Scan(&v)
	return v == 1
}

// SendDigests envía a cada usuario sus capítulos nuevos desde el último resumen. Devuelve cuántos correos salieron.
func (a *App) SendDigests(baseURL string) int {
	if !a.MailEnabled() {
		return 0
	}
	type usr struct {
		id   int64
		name string
		mail string
		at   int64
	}
	var us []usr
	rows, err := a.DB.Query(`SELECT id, username, email, digest_at FROM users WHERE mail_notify=1 AND email_verified=1 AND email<>''`)
	if err != nil {
		return 0
	}
	for rows.Next() {
		var u usr
		if rows.Scan(&u.id, &u.name, &u.mail, &u.at) == nil {
			us = append(us, u)
		}
	}
	rows.Close()
	sent := 0
	for _, u := range us {
		nr, err := a.DB.Query(`SELECT m.title, n.count, n.first_num, n.last_num, n.updated_at FROM notifications n JOIN manga m ON m.id=n.manga_id
WHERE n.user_id=? AND n.state='new' AND n.updated_at>? AND m.adult=0 ORDER BY n.updated_at DESC LIMIT 30`, u.id, u.at)
		if err != nil {
			continue
		}
		var lines []string
		var newest int64
		for nr.Next() {
			var title string
			var n int
			var first, last float64
			var at int64
			if nr.Scan(&title, &n, &first, &last, &at) != nil {
				continue
			}
			if at > newest {
				newest = at
			}
			if n == 1 {
				lines = append(lines, fmt.Sprintf("• %s — capítulo %g", title, last))
			} else {
				lines = append(lines, fmt.Sprintf("• %s — %d capítulos nuevos (%g a %g)", title, n, first, last))
			}
		}
		nr.Close()
		if len(lines) == 0 {
			continue
		}
		body := fmt.Sprintf("Hola %s,\n\nHay novedades en tu biblioteca de Yomikaze:\n\n%s\n\nÁbrelo aquí: %s\n\nPuedes desactivar estos avisos en Ajustes.\n", u.name, strings.Join(lines, "\n"), baseURL)
		if err := a.SendMail(u.mail, "Capítulos nuevos en Yomikaze", body); err != nil {
			a.Log.Warn("resumen por correo fallido", "user", u.name, "err", err)
			continue
		}
		_, _ = a.DB.Exec(`UPDATE users SET digest_at=? WHERE id=?`, newest, u.id)
		sent++
	}
	return sent
}

func (a *App) digestLoop(ctx context.Context) {
	base := a.Cfg.PublicURL
	if base == "" && a.Cfg.HTTPSHost != "" {
		base = "https://" + a.Cfg.HTTPSHost
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(30 * time.Minute):
		}
		if n := a.SendDigests(base); n > 0 {
			a.Log.Info("resúmenes de capítulos nuevos enviados", "n", n)
		}
	}
}
