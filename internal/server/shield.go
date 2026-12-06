package server

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// ---- IP real del cliente ----
// Detrás de Cloudflare/un proxy local todas las conexiones llegan desde una IP privada: solo en ese caso se
// confía en CF-Connecting-IP / X-Forwarded-For. Una conexión directa desde Internet no puede falsearla.
func isPrivateIP(ip string) bool {
	p := net.ParseIP(ip)
	return p != nil && (p.IsLoopback() || p.IsPrivate() || p.IsLinkLocalUnicast())
}

func clientIP(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		h = r.RemoteAddr
	}
	if isPrivateIP(h) {
		if v := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); net.ParseIP(v) != nil {
			return v
		}
		if v := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-For"), ",")[0]); net.ParseIP(v) != nil {
			return v
		}
	}
	return h
}

// ---- escudo: baneo automático de escáneres y límite global por IP ----
type shield struct {
	mu     sync.Mutex
	strike map[string][]time.Time
	banned map[string]time.Time
	rate   *limiter
}

func newShield() *shield {
	sh := &shield{strike: map[string][]time.Time{}, banned: map[string]time.Time{}, rate: newLimiter(1500, time.Minute)}
	go func() { // limpieza periódica
		for range time.Tick(10 * time.Minute) {
			sh.mu.Lock()
			now := time.Now()
			for ip, t := range sh.banned {
				if now.After(t) {
					delete(sh.banned, ip)
				}
			}
			for ip, ts := range sh.strike {
				if len(ts) == 0 || now.Sub(ts[len(ts)-1]) > time.Hour {
					delete(sh.strike, ip)
				}
			}
			sh.mu.Unlock()
		}
	}()
	return sh
}

var scannerHints = []string{".php", "/wp-", "/.env", "/.git", "phpmyadmin", "/cgi-bin", "/etc/passwd", "../", "%2e%2e", "/vendor/phpunit", "/actuator", "/.aws", "/xmlrpc", "/boaform", "/jmx-console", "/solr/", "/console/"}

func looksLikeScan(r *http.Request) bool {
	p := strings.ToLower(r.URL.Path + "?" + r.URL.RawQuery)
	for _, h := range scannerHints {
		if strings.Contains(p, h) {
			return true
		}
	}
	ua := strings.ToLower(r.UserAgent())
	for _, bad := range []string{"sqlmap", "nikto", "masscan", "nmap", "zgrab", "gobuster", "dirbuster", "wpscan", "nuclei", "acunetix"} {
		if strings.Contains(ua, bad) {
			return true
		}
	}
	return false
}

func (sh *shield) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := clientIP(r)
		if isPrivateIP(ip) { // la red local nunca se bloquea
			next.ServeHTTP(w, r)
			return
		}
		sh.mu.Lock()
		until, banned := sh.banned[ip]
		if banned && time.Now().After(until) {
			delete(sh.banned, ip)
			banned = false
		}
		sh.mu.Unlock()
		if banned {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if looksLikeScan(r) {
			sh.mu.Lock()
			now := time.Now()
			kept := sh.strike[ip][:0]
			for _, t := range sh.strike[ip] {
				if now.Sub(t) < 10*time.Minute {
					kept = append(kept, t)
				}
			}
			kept = append(kept, now)
			sh.strike[ip] = kept
			if len(kept) >= 4 {
				sh.banned[ip] = now.Add(time.Hour)
			}
			sh.mu.Unlock()
			http.NotFound(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") && !sh.rate.allow("g:"+ip) {
			w.Header().Set("Retry-After", "30")
			http.Error(w, "demasiadas peticiones", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ---- correos desechables ----
var disposableDomains = map[string]bool{
	"dcodesign.com": true, "mailinator.com": true, "guerrillamail.com": true, "10minutemail.com": true, "tempmail.com": true,
	"temp-mail.org": true, "yopmail.com": true, "trashmail.com": true, "sharklasers.com": true, "getnada.com": true,
	"maildrop.cc": true, "throwawaymail.com": true, "fakeinbox.com": true, "mintemail.com": true, "dispostable.com": true,
	"emailondeck.com": true, "mohmal.com": true, "tempail.com": true, "burnermail.io": true, "moakt.com": true,
}

func disposableEmail(email string) bool {
	i := strings.LastIndex(email, "@")
	return i >= 0 && disposableDomains[strings.ToLower(email[i+1:])]
}
