package app

import (
	"bufio"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"strconv"
	"strings"
	"testing"
)

func TestEmailVerificationApprovesAccount(t *testing.T) {
	a, _ := newTestApp(t)
	tok, err := a.RequestVerifiedAccount("lector1", "password123", "es", "Lector@Example.com")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Authenticate("lector1", "password123"); !errors.Is(err, ErrPending) {
		t.Fatalf("antes de verificar debe estar pendiente, got %v", err)
	}
	if _, err := a.RequestVerifiedAccount("lector2", "password123", "es", "lector@example.com"); err == nil {
		t.Fatal("el mismo correo no debe registrarse dos veces")
	}
	if _, err := a.RequestVerifiedAccount("lector3", "password123", "es", "no-es-correo"); !errors.Is(err, ErrBadEmail) {
		t.Fatalf("correo inválido: %v", err)
	}
	if err := a.VerifyEmail("token-falso"); !errors.Is(err, ErrBadToken) {
		t.Fatalf("token falso: %v", err)
	}
	if err := a.VerifyEmail(tok); err != nil {
		t.Fatal(err)
	}
	if u, err := a.Authenticate("lector1", "password123"); err != nil || u.Role != "user" {
		t.Fatalf("tras verificar debe poder entrar: %v", err)
	}
	if err := a.VerifyEmail(tok); !errors.Is(err, ErrBadToken) {
		t.Fatal("el token no debe poder reutilizarse")
	}
}

func TestProtectedAdminEmail(t *testing.T) {
	a, _ := newTestApp(t)
	a.Cfg.AdminEmails = []string{"jefe@example.com"}
	tok, err := a.RequestVerifiedAccount("jefe", "password123", "es", "Jefe@Example.com")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.VerifyEmail(tok); err != nil {
		t.Fatal(err)
	}
	u, err := a.Authenticate("jefe", "password123")
	if err != nil || u.Role != "admin" {
		t.Fatalf("debe ser administrador: %v %v", u, err)
	}
	if err := a.DeleteUser(u.ID); err == nil {
		t.Fatal("la cuenta protegida no debe poder eliminarse")
	}
}

func TestVerifyMailIsMultipart(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	got := make(chan string, 1)
	go func() {
		c, _ := ln.Accept()
		defer c.Close()
		r := bufio.NewReader(c)
		w := func(s string) { c.Write([]byte(s + "\r\n")) }
		w("220 fake")
		var data strings.Builder
		in := false
		for {
			l, err := r.ReadString('\n')
			if err != nil {
				return
			}
			l = strings.TrimRight(l, "\r\n")
			if in {
				if l == "." {
					in = false
					got <- data.String()
					w("250 ok")
				} else {
					data.WriteString(l + "\n")
				}
				continue
			}
			switch u := strings.ToUpper(l); {
			case strings.HasPrefix(u, "EHLO"):
				w("250-fake")
				w("250 AUTH PLAIN")
			case strings.HasPrefix(u, "AUTH"):
				w("235 ok")
			case u == "DATA":
				in = true
				w("354 go")
			case u == "QUIT":
				w("221 bye")
				return
			default:
				w("250 ok")
			}
		}
	}()
	a, _ := newTestApp(t)
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	a.Cfg.SMTPHost, a.Cfg.SMTPUser, a.Cfg.SMTPPass, a.Cfg.SMTPFrom = "127.0.0.1", "u@x.com", "p", "Yomikaze <u@x.com>"
	a.Cfg.SMTPPort, _ = strconv.Atoi(port)
	if err := a.SendVerifyMail("a@b.com", "ana", "https://mg.test/verify?token=abc"); err != nil {
		t.Fatal(err)
	}
	m, err := mail.ReadMessage(strings.NewReader(<-got))
	if err != nil {
		t.Fatal(err)
	}
	mt, params, err := mime.ParseMediaType(m.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/alternative" {
		t.Fatalf("content-type %q %v", mt, err)
	}
	mr := multipart.NewReader(m.Body, params["boundary"])
	kinds := ""
	for {
		p, err := mr.NextPart()
		if err != nil {
			break
		}
		b, _ := io.ReadAll(p)
		if !strings.Contains(string(b), "https://mg.test/verify?token=abc") {
			t.Fatalf("falta el enlace en %s", p.Header.Get("Content-Type"))
		}
		kinds += p.Header.Get("Content-Type")[:9]
	}
	if !strings.Contains(kinds, "text/plai") || !strings.Contains(kinds, "text/html") || m.Header.Get("Message-Id") == "" {
		t.Fatalf("partes: %s", kinds)
	}
}

func TestPasswordReset(t *testing.T) {
	a, _ := newTestApp(t)
	tok, _ := a.RequestVerifiedAccount("ana", "password123", "es", "ana@example.com")
	if _, _, _, ok := a.RequestPasswordReset("ana@example.com"); ok {
		t.Fatal("una cuenta sin verificar no debe poder restablecer")
	}
	if err := a.VerifyEmail(tok); err != nil {
		t.Fatal(err)
	}
	if _, _, _, ok := a.RequestPasswordReset("nadie@example.com"); ok {
		t.Fatal("cuenta inexistente")
	}
	_, user, rt, ok := a.RequestPasswordReset("ANA@example.com")
	if !ok || user != "ana" {
		t.Fatalf("debe emitir token: %v %q", ok, user)
	}
	if err := a.ResetPassword(rt, "corto"); err == nil {
		t.Fatal("contraseña corta aceptada")
	}
	if err := a.ResetPassword(rt, "nuevaClave123"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Authenticate("ana", "password123"); err == nil {
		t.Fatal("la contraseña vieja no debe servir")
	}
	if _, err := a.Authenticate("ana", "nuevaClave123"); err != nil {
		t.Fatal(err)
	}
	if err := a.ResetPassword(rt, "otraClave12345"); !errors.Is(err, ErrBadToken) {
		t.Fatal("el token no debe reutilizarse")
	}
}
