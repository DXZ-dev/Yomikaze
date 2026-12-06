package server

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/bits"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Anti-bot sin servicios externos: el cliente resuelve una prueba de trabajo (SHA-256 con ceros iniciales),
// cada desafío caduca, solo sirve una vez y no puede resolverse al instante. Los bots básicos y los
// registros en masa se encarecen sin molestar a las personas ("No soy un robot").
const captchaBits = 16

type captchaBook struct {
	secret []byte
	mu     sync.Mutex
	used   map[string]int64
}

func newCaptcha() *captchaBook {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return &captchaBook{secret: b, used: map[string]int64{}}
}

func (c *captchaBook) sign(s string) string {
	m := hmac.New(sha256.New, c.secret)
	m.Write([]byte(s))
	return hex.EncodeToString(m.Sum(nil))[:32]
}

func (c *captchaBook) issue() map[string]any {
	salt := make([]byte, 12)
	_, _ = rand.Read(salt)
	body := hex.EncodeToString(salt) + "." + strconv.FormatInt(time.Now().Unix(), 10)
	return map[string]any{"token": body + "." + c.sign(body), "bits": captchaBits}
}

// verify checks signature, age (2 s – 10 min), single use and the proof of work.
func (c *captchaBook) verify(token, nonce string) bool {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || len(nonce) == 0 || len(nonce) > 20 {
		return false
	}
	body := parts[0] + "." + parts[1]
	if !hmac.Equal([]byte(c.sign(body)), []byte(parts[2])) {
		return false
	}
	iat, err := strconv.ParseInt(parts[1], 10, 64)
	age := time.Now().Unix() - iat
	if err != nil || age < 2 || age > 600 {
		return false
	}
	h := sha256.Sum256([]byte(token + ":" + nonce))
	zeros := 0
	for _, b := range h {
		if b == 0 {
			zeros += 8
			continue
		}
		zeros += bits.LeadingZeros8(b)
		break
	}
	if zeros < captchaBits {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now().Unix()
	for k, t := range c.used {
		if now-t > 700 {
			delete(c.used, k)
		}
	}
	if _, dup := c.used[token]; dup {
		return false
	}
	c.used[token] = now
	return true
}

func (s *Server) captchaIssue(w http.ResponseWriter, r *http.Request) {
	if !s.login.allow("captcha:" + clientIP(r)) {
		s.fail(w, 429, "demasiados intentos, espera unos minutos")
		return
	}
	s.json(w, 200, s.captcha.issue())
}

var _ = fmt.Sprint
