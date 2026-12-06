package server

import (
	"crypto/sha256"
	"strconv"
	"strings"
	"testing"
	"time"
)

func solve(tok string) string {
	for n := 0; ; n++ {
		nonce := strconv.Itoa(n)
		h := sha256.Sum256([]byte(tok + ":" + nonce))
		z := 0
		for _, b := range h {
			if b == 0 {
				z += 8
				continue
			}
			for m := byte(0x80); m != 0 && b&m == 0; m >>= 1 {
				z++
			}
			break
		}
		if z >= captchaBits {
			return nonce
		}
	}
}

func TestCaptcha(t *testing.T) {
	c := newCaptcha()
	tok := c.issue()["token"].(string)
	nonce := solve(tok)
	if c.verify(tok, nonce) {
		t.Fatal("no debe aceptarse al instante")
	}
	// envejecer el desafío 3 s: se vuelve a firmar con otra marca de tiempo
	parts := strings.Split(tok, ".")
	body := parts[0] + "." + strconv.FormatInt(time.Now().Unix()-3, 10)
	old := body + "." + c.sign(body)
	n2 := solve(old)
	if !c.verify(old, n2) {
		t.Fatal("desafío válido rechazado")
	}
	if c.verify(old, n2) {
		t.Fatal("no debe poder reutilizarse")
	}
	if c.verify(old, "0") || c.verify("x.y.z", "1") {
		t.Fatal("basura aceptada")
	}
}
