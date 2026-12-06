package app

import (
	"errors"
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
