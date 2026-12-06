package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestShieldBansScanners(t *testing.T) {
	sh := newShield()
	h := sh.wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	do := func(path string) int {
		req := httptest.NewRequest("GET", path, nil)
		req.RemoteAddr = "203.0.113.9:5555"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	for i := 0; i < 4; i++ {
		if c := do("/wp-login.php"); c != 404 {
			t.Fatalf("escaneo %d -> %d", i, c)
		}
	}
	if c := do("/"); c != 403 {
		t.Fatalf("la IP debe quedar baneada, got %d", c)
	}
	// IP privada nunca se bloquea
	req := httptest.NewRequest("GET", "/wp-login.php", nil)
	req.RemoteAddr = "192.168.1.5:1"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("LAN bloqueada: %d", rec.Code)
	}
}

func TestClientIPBehindProxy(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "127.0.0.1:1"
	r.Header.Set("CF-Connecting-IP", "198.51.100.7")
	if ip := clientIP(r); ip != "198.51.100.7" {
		t.Fatal(ip)
	}
	r.RemoteAddr = "203.0.113.9:1" // conexión directa: la cabecera no vale
	if ip := clientIP(r); ip != "203.0.113.9" {
		t.Fatal(ip)
	}
}
