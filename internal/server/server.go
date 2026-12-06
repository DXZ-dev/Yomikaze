// Package server exposes the HTTP API and serves the embedded web app.
package server

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"mangaku/internal/app"
)

const cookieName = "mangaku_session"

type Server struct {
	app         *app.App
	log         *slog.Logger
	version     string
	static      http.Handler
	login       *limiter
	captcha     *captchaBook
	shield      *shield
	userFail    *limiter
	regGlobal   *limiter
	supportLim  *limiter
	updMu       sync.Mutex
	extensionMu sync.Mutex
	listings    listingCache
	updBusy     bool
}

func New(a *app.App, web fs.FS, version string) *Server {
	go func() { // limpia registros sin confirmar cada hora
		for range time.Tick(time.Hour) {
			a.PurgeUnverified()
		}
	}()
	return &Server{
		app: a, log: a.Log, version: version,
		static:  newStatic(web, version),
		login:   newLimiter(10, 5*time.Minute),
		captcha: newCaptcha(), shield: newShield(), userFail: newLimiter(8, 15*time.Minute), regGlobal: newLimiter(30, time.Hour), supportLim: newLimiter(3, time.Hour),
	}
}

type userHandler func(w http.ResponseWriter, r *http.Request, u *app.User)

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	open := func(h http.HandlerFunc) http.HandlerFunc { return s.csrf(h) }
	user := func(h userHandler) http.HandlerFunc { return s.csrf(s.authed(h)) }
	admin := func(h userHandler) http.HandlerFunc {
		return user(func(w http.ResponseWriter, r *http.Request, u *app.User) {
			if u.Role != "admin" {
				s.fail(w, http.StatusForbidden, "requiere administrador")
				return
			}
			h(w, r, u)
		})
	}

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") })
	mux.HandleFunc("GET /api/status", open(s.status))
	mux.HandleFunc("GET /api/bootstrap", open(s.bootstrap))
	mux.HandleFunc("POST /api/setup", open(s.setup))
	mux.HandleFunc("POST /api/login", open(s.doLogin))
	mux.HandleFunc("POST /api/register", open(s.requestAccount))
	mux.HandleFunc("POST /api/register/resend", open(s.resendVerification))
	mux.HandleFunc("GET /api/captcha", open(s.captchaIssue))
	mux.HandleFunc("GET /verify", s.verifyPage)
	mux.HandleFunc("POST /api/password/forgot", open(s.forgotPassword))
	mux.HandleFunc("GET /reset", s.resetPageGet)
	mux.HandleFunc("POST /reset", s.resetPagePost)
	mux.HandleFunc("GET /robots.txt", s.robots)
	mux.HandleFunc("GET /privacy", s.privacy)
	mux.HandleFunc("POST /api/support", s.support)
	mux.HandleFunc("GET /m/{id}", s.sharePage)
	mux.HandleFunc("GET /m/{id}/cover", s.shareCover)
	mux.HandleFunc("GET /sitemap.xml", s.sitemap)
	mux.HandleFunc("POST /api/logout", open(s.logout))

	mux.HandleFunc("GET /api/me", user(s.me))
	mux.HandleFunc("PUT /api/prefs", user(s.putPrefs))
	mux.HandleFunc("PUT /api/me/password", user(s.changePassword))
	mux.HandleFunc("POST /api/me/visit", user(s.visit))
	mux.HandleFunc("GET /api/me/xp", user(s.myXP))
	mux.HandleFunc("POST /api/me/email", user(s.changeEmail))
	mux.HandleFunc("POST /api/me/email/resend", user(s.resendMyEmail))

	mux.HandleFunc("GET /api/stats", user(s.stats))
	mux.HandleFunc("GET /api/collections", user(s.collections))
	mux.HandleFunc("POST /api/collections", user(s.collectionCreate))
	mux.HandleFunc("PUT /api/collections/{id}", user(s.collectionRename))
	mux.HandleFunc("DELETE /api/collections/{id}", user(s.collectionDelete))
	mux.HandleFunc("PUT /api/collections/{id}/items/{manga}", user(s.collectionItem(true)))
	mux.HandleFunc("DELETE /api/collections/{id}/items/{manga}", user(s.collectionItem(false)))
	mux.HandleFunc("GET /api/backups", admin(s.backupsList))
	mux.HandleFunc("POST /api/backups", admin(s.backupsCreate))
	mux.HandleFunc("GET /opds", s.opds(s.opdsRoot))
	mux.HandleFunc("GET /opds/library", s.opds(s.opdsLibrary))
	mux.HandleFunc("GET /opds/downloads", s.opds(s.opdsDownloads))
	mux.HandleFunc("GET /opds/manga/{id}", s.opds(s.opdsManga))
	mux.HandleFunc("GET /opds/manga/{id}/cover", s.opds(s.cover))
	mux.HandleFunc("GET /opds/chapters/{id}/cbz", s.opds(s.chapterCBZ))

	mux.HandleFunc("GET /api/sources", user(s.sources))
	mux.HandleFunc("GET /api/sources/{id}/icon", user(s.sourceIcon))
	mux.HandleFunc("GET /api/sources/{id}/{kind}", user(s.explore))
	mux.HandleFunc("GET /api/explore/{kind}", user(s.exploreAll))

	mux.HandleFunc("GET /api/manga/{id}", user(s.getManga))
	mux.HandleFunc("GET /api/manga/{id}/chapters", user(s.mangaChapters))
	mux.HandleFunc("GET /api/manga/{id}/cover", user(s.cover))
	mux.HandleFunc("GET /api/manga/{id}/server-copies", user(s.serverCopies))
	mux.HandleFunc("GET /api/manga/{id}/alternatives", user(s.mangaAlternatives))

	mux.HandleFunc("GET /api/library", user(s.library))
	mux.HandleFunc("PUT /api/library/{id}", user(s.libraryAdd))
	mux.HandleFunc("DELETE /api/library/{id}", user(s.libraryRemove))
	mux.HandleFunc("PUT /api/library/{id}/zone", user(s.libraryZone))
	mux.HandleFunc("POST /api/library/refresh", user(s.libraryRefresh))
	mux.HandleFunc("GET /api/updates", user(s.updatesStatus))
	mux.HandleFunc("GET /api/export", user(s.exportData))
	mux.HandleFunc("POST /api/import", user(s.importData))
	mux.HandleFunc("GET /api/notifications", user(s.notifList))
	mux.HandleFunc("GET /api/notifications/count", user(s.notifCount))
	mux.HandleFunc("POST /api/notifications/bulk", user(s.notifBulk))
	mux.HandleFunc("PUT /api/notifications/{id}", user(s.notifSet))
	mux.HandleFunc("DELETE /api/notifications/{id}", user(s.notifDelete))
	mux.HandleFunc("GET /api/library/{id}/settings", user(s.libSettingsGet))
	mux.HandleFunc("PUT /api/library/{id}/settings", user(s.libSettingsPut))
	mux.HandleFunc("GET /api/history", user(s.history))

	mux.HandleFunc("GET /api/chapters/{id}", user(s.chapterInfo))
	mux.HandleFunc("GET /api/chapters/{id}/pages/{n}", user(s.chapterPage))
	mux.HandleFunc("GET /api/chapters/{id}/alternatives", user(s.chapterAlternatives))
	mux.HandleFunc("GET /api/chapters/{id}/cbz", user(s.chapterCBZ))
	mux.HandleFunc("PUT /api/chapters/{id}/progress", user(s.putProgress))
	mux.HandleFunc("POST /api/chapters/read", user(s.markRead))

	mux.HandleFunc("GET /api/downloads", user(s.listDownloads))
	mux.HandleFunc("POST /api/downloads", user(s.queueDownloads))
	mux.HandleFunc("DELETE /api/downloads/{id}", user(s.deleteDownload))

	mux.HandleFunc("GET /api/users", admin(s.listUsers))
	mux.HandleFunc("POST /api/users", admin(s.createUser))
	mux.HandleFunc("POST /api/users/{id}/approve", admin(s.approveAccount))
	mux.HandleFunc("POST /api/users/{id}/verify", admin(s.verifyUserManually))
	mux.HandleFunc("DELETE /api/users/{id}", admin(s.deleteUser))
	mux.HandleFunc("GET /api/admin/info", admin(s.adminInfo))
	mux.HandleFunc("GET /api/admin/stats", admin(s.adminStats))
	mux.HandleFunc("GET /api/admin/log", admin(s.adminLog))
	mux.HandleFunc("POST /api/users/{id}/logout", admin(s.userLogout))
	mux.HandleFunc("POST /api/admin/sources/{id}/retry", admin(s.sourceRetry))
	mux.HandleFunc("GET /api/admin/crashes", admin(s.adminCrashes))
	mux.HandleFunc("DELETE /api/admin/crashes", admin(s.clearCrashes))
	mux.HandleFunc("POST /api/users/{id}/role", admin(s.setUserRole))
	mux.HandleFunc("GET /api/admin/extensions", admin(s.listExtensions))
	mux.HandleFunc("POST /api/admin/extensions/{pkg}", admin(s.changeExtension))
	mux.HandleFunc("DELETE /api/admin/extensions/{pkg}", admin(s.changeExtension))

	// APK nativa (si el administrador la dejó en el directorio de datos)
	apkHandler := func(w http.ResponseWriter, r *http.Request) {
		f := filepath.Join(s.app.Cfg.DataDir, "megumikun.apk")
		if _, err := os.Stat(f); err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.android.package-archive")
		w.Header().Set("Content-Disposition", `attachment; filename="yomikaze.apk"`)
		w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		w.Header().Set("CDN-Cache-Control", "no-store")
		w.Header().Set("Cloudflare-CDN-Cache-Control", "no-store")
		http.ServeFile(w, r, f)
	}
	mux.HandleFunc("GET /yomikaze.apk", apkHandler)
	mux.HandleFunc("GET /megumikun.apk", apkHandler) // enlaces antiguos
	mux.HandleFunc("GET /megumiya.apk", apkHandler)
	mux.HandleFunc("GET /api/app/version", s.appVersion)
	mux.HandleFunc("GET /api/app/sync", user(s.appSync))
	mux.HandleFunc("POST /api/app/crash", user(s.appCrash))
	// La raíz ofrece la APK. El panel web (PWA) queda en /web para administrar el servidor.
	// "/": móvil → página de descarga de la APK; ordenador → página principal. /get siempre es la descarga.
	mux.HandleFunc("GET /get", s.landing)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Vary", "User-Agent")
		if isMobileUA(r.UserAgent()) {
			s.landing(w, r)
			return
		}
		s.static.ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /web", func(w http.ResponseWriter, r *http.Request) {
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/index.html"
		s.static.ServeHTTP(w, r2)
	})
	mux.HandleFunc("GET /sw.js", func(w http.ResponseWriter, r *http.Request) { // desinstala el service worker de la PWA antigua
		w.Header().Set("Content-Type", "text/javascript")
		w.Header().Set("Cache-Control", "no-store")
		w.Write([]byte("self.addEventListener('install',()=>self.skipWaiting());self.addEventListener('activate',e=>e.waitUntil(caches.keys().then(k=>Promise.all(k.map(x=>caches.delete(x)))).then(()=>self.registration.unregister())));"))
	})
	mux.Handle("/", s.static)
	return s.recoverer(s.secure(s.shield.wrap(s.logged(gzipJSON(mux)))))
}

// ---------- middleware ----------

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(c int) { w.code = c; w.ResponseWriter.WriteHeader(c) }

// Unwrap lets http.ResponseController reach the underlying writer.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (s *Server) logged(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, code: 200}
		next.ServeHTTP(sw, r)
		if sw.code >= 500 || (len(r.URL.Path) > 4 && r.URL.Path[:5] == "/api/" && time.Since(start) > 2*time.Second) {
			s.log.Warn("request", "method", r.Method, "path", r.URL.Path, "status", sw.code, "ms", time.Since(start).Milliseconds())
		}
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				s.log.Error("panic", "err", v, "stack", string(debug.Stack()))
				s.fail(w, http.StatusInternalServerError, "error interno")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		if host := s.app.Cfg.HTTPSHost; host != "" && strings.EqualFold(r.Host, host) {
			if !secureRequest(r, false) {
				w.Header().Set("Cache-Control", "no-store")
				http.Redirect(w, r, "https://"+host+r.URL.RequestURI(), http.StatusPermanentRedirect)
				return
			}
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; manifest-src 'self'; worker-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
		next.ServeHTTP(w, r)
	})
}

// csrf requires a custom header on state-changing requests. Browsers cannot
// add it cross-site without a CORS preflight, which this server never allows.
func (s *Server) csrf(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			if r.Header.Get("X-Mangaku") != "1" {
				s.fail(w, http.StatusForbidden, "petición rechazada (CSRF)")
				return
			}
		}
		next(w, r)
	}
}

func (s *Server) authed(h userHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(cookieName)
		if err != nil {
			s.fail(w, http.StatusUnauthorized, "no autenticado")
			return
		}
		u, err := s.app.UserBySession(c.Value)
		if err != nil {
			s.clearCookie(w, r)
			s.fail(w, http.StatusUnauthorized, "sesión caducada")
			return
		}
		// Con correo configurado, las cuentas sin correo verificado solo pueden gestionar su correo.
		if s.app.MailEnabled() && !u.Verified && !emailGateAllowed(r) {
			s.json(w, http.StatusForbidden, map[string]any{"error": "verifica tu correo para continuar", "code": "email_required"})
			return
		}
		h(w, r, u)
	}
}

func emailGateAllowed(r *http.Request) bool {
	switch r.URL.Path {
	case "/api/me", "/api/me/email", "/api/me/email/resend", "/api/logout":
		return true
	}
	return false
}

// ---------- helpers ----------

func (s *Server) json(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) listingJSON(w http.ResponseWriter, r *http.Request, v any) {
	if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		s.json(w, 200, v)
		return
	}
	data, err := json.Marshal(v)
	if err != nil {
		s.fail(w, 500, "error interno")
		return
	}
	if len(data) < 2048 {
		s.json(w, 200, v)
		return
	}
	var compressed bytes.Buffer
	writer, _ := gzip.NewWriterLevel(&compressed, gzip.BestSpeed)
	_, _ = writer.Write(data)
	_ = writer.Close()
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Cache-Control", "private, no-store")
	h.Set("Vary", "Accept-Encoding")
	h.Set("Content-Encoding", "gzip")
	_, _ = w.Write(compressed.Bytes())
}

func (s *Server) fail(w http.ResponseWriter, code int, msg string) {
	s.json(w, code, map[string]any{"error": msg})
}

func (s *Server) readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		s.fail(w, http.StatusBadRequest, "JSON inválido")
		return false
	}
	return true
}

func (s *Server) pathID(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id <= 0 {
		s.fail(w, http.StatusBadRequest, "id inválido")
		return 0, false
	}
	return id, true
}

func secureRequest(r *http.Request, forced bool) bool {
	return forced || r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

func (s *Server) setCookie(w http.ResponseWriter, r *http.Request, tok string) {
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: tok, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: secureRequest(r, s.app.Cfg.SecureCookie), MaxAge: int(app.SessionTTL.Seconds()),
	})
}

func (s *Server) clearCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", HttpOnly: true, MaxAge: -1,
		SameSite: http.SameSiteLaxMode, Secure: secureRequest(r, s.app.Cfg.SecureCookie)})
}

// limiter is a tiny sliding-window rate limiter keyed by string.
type limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	hits   map[string][]time.Time
}

func newLimiter(max int, window time.Duration) *limiter {
	return &limiter{max: max, window: window, hits: map[string][]time.Time{}}
}

// allow records an attempt and reports whether it is within the limit.
func (l *limiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	kept := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if now.Sub(t) < l.window {
			kept = append(kept, t)
		}
	}
	if len(kept) >= l.max {
		l.hits[key] = kept
		return false
	}
	l.hits[key] = append(kept, now)
	return true
}

func (l *limiter) reset(key string) {
	l.mu.Lock()
	delete(l.hits, key)
	l.mu.Unlock()
}

var errAdultOff = errors.New("el contenido +18 está desactivado en tus ajustes")
