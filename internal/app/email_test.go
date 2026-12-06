package app

import "testing"

func TestEmailAddAndChangeFlow(t *testing.T) {
	a, uid := newTestApp(t)
	// 1) cuenta sin correo: se añade y queda sin verificar hasta abrir el enlace
	tok, err := a.StartEmailChange(uid, "uno@example.com")
	if err != nil {
		t.Fatal(err)
	}
	var em string
	var ver bool
	row := func() { _ = a.DB.QueryRow(`SELECT email,email_verified FROM users WHERE id=?`, uid).Scan(&em, &ver) }
	row()
	if em != "uno@example.com" || ver {
		t.Fatalf("antes de verificar: %q %v", em, ver)
	}
	if err := a.VerifyEmail(tok); err != nil {
		t.Fatal(err)
	}
	row()
	if !ver {
		t.Fatal("debería quedar verificado")
	}
	// 2) cambio: el correo antiguo sigue vigente hasta abrir el enlace nuevo
	tok2, err := a.StartEmailChange(uid, "dos@example.com")
	if err != nil {
		t.Fatal(err)
	}
	row()
	if em != "uno@example.com" || !ver {
		t.Fatalf("durante el cambio: %q %v", em, ver)
	}
	if err := a.VerifyEmail(tok2); err != nil {
		t.Fatal(err)
	}
	row()
	if em != "dos@example.com" || !ver {
		t.Fatalf("tras el cambio: %q %v", em, ver)
	}
	if err := a.VerifyEmail(tok2); err == nil {
		t.Fatal("el enlace no debe poder reutilizarse")
	}
	// 3) un correo ya usado por otra cuenta se rechaza
	other, _ := a.CreateUser("otro", "password123", "user")
	if _, err := a.StartEmailChange(other.ID, "dos@example.com"); err == nil {
		t.Fatal("debería rechazar un correo repetido")
	}
}

func TestResendOnlyForUnverified(t *testing.T) {
	a, uid := newTestApp(t)
	if _, _, err := a.ResendEmail(uid); err == nil {
		t.Fatal("sin correo no hay nada que reenviar")
	}
	tok, _ := a.StartEmailChange(uid, "tres@example.com")
	if em, tk, err := a.ResendEmail(uid); err != nil || em != "tres@example.com" || tk == "" || tk == tok {
		t.Fatalf("reenvío: %q %q %v", em, tk, err)
	}
}
