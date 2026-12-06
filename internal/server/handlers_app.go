package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"mangaku/internal/app"
)

// AppRelease describe la APK publicada. Se lee de <datos>/megumikun.json (lo escribe el script de publicación).
type AppRelease struct {
	Available   bool   `json:"available"`
	VersionCode int    `json:"versionCode"`
	VersionName string `json:"versionName"`
	Notes       string `json:"notes"`
	MinCode     int    `json:"minSupported"`
	SHA256      string `json:"sha256"`
	Size        int64  `json:"size"`
	URL         string `json:"url"`
}

var relCache struct {
	sync.Mutex
	mod time.Time
	val AppRelease
}

func (s *Server) release() AppRelease {
	dir := s.app.Cfg.DataDir
	apk := filepath.Join(dir, "megumikun.apk")
	st, err := os.Stat(apk)
	if err != nil {
		return AppRelease{}
	}
	relCache.Lock()
	defer relCache.Unlock()
	if relCache.mod.Equal(st.ModTime()) && relCache.val.Available {
		return relCache.val
	}
	r := AppRelease{Available: true, URL: "/yomikaze.apk", Size: st.Size()}
	if b, err := os.ReadFile(filepath.Join(dir, "megumikun.json")); err == nil {
		_ = json.Unmarshal(b, &r)
		r.Available, r.URL, r.Size = true, "/yomikaze.apk", st.Size()
	}
	if f, err := os.ReadFile(apk); err == nil {
		sum := sha256.Sum256(f)
		r.SHA256 = hex.EncodeToString(sum[:])
	}
	// Cloudflare cachea por extensión (.apk): la URL lleva el hash para que cada versión sea una URL nueva
	if len(r.SHA256) >= 12 {
		r.URL = "/yomikaze.apk?v=" + r.SHA256[:12]
	}
	relCache.mod, relCache.val = st.ModTime(), r
	return r
}

// GET /api/app/version — público: la app lo consulta para saber si hay una versión nueva.
func (s *Server) appVersion(w http.ResponseWriter, r *http.Request) {
	s.json(w, 200, s.release())
}

// GET /api/app/sync — autenticado: una sola llamada barata con todo lo que la app necesita para estar al día.
func (s *Server) appSync(w http.ResponseWriter, r *http.Request, u *app.User) {
	p := s.app.GetPrefs(u.ID)
	dl, _ := s.app.ListDownloads(u.ID, p.Adult(), s.langs(p))
	chapters := 0
	for _, d := range dl {
		chapters += len(d.Chapters)
	}
	s.json(w, 200, map[string]any{
		"now":           time.Now().Unix(),
		"serverVersion": s.version,
		"notifications": s.app.NotificationCounts(u.ID, p.Adult()),
		"update":        s.app.UpdateStatus(),
		"serverLibrary": map[string]any{"manga": len(dl), "chapters": chapters, "bytes": s.app.DownloadsSize()},
		"apk":           s.release(),
		"user":          u,
	})
}

var mobileUA = regexp.MustCompile(`(?i)Android|iPhone|iPad|iPod|Mobile`)

func isMobileUA(ua string) bool { return mobileUA.MatchString(ua) }

// landing: la raíz del sitio ofrece la APK; el panel web antiguo sigue en /web para administración.
func (s *Server) landing(w http.ResponseWriter, r *http.Request) {
	rel := s.release()
	btn := `<p class="muted">La APK todavía no está publicada en este servidor.</p>`
	meta := ""
	if rel.Available {
		btn = `<a class="dl" href="` + rel.URL + `" download>Descargar Yomikaze para Android</a>`
		meta = fmt.Sprintf(`<p class="muted">Versión %s · %.1f MB<br><span class="sha">SHA-256 %s</span></p>`, html.EscapeString(rel.VersionName), float64(rel.Size)/1048576, rel.SHA256[:16]+"…")
		if rel.Notes != "" {
			meta += `<p class="notes">` + html.EscapeString(rel.Notes) + `</p>`
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	fmt.Fprintf(w, landingHTML, btn, meta)
}

const landingHTML = `<!doctype html><html lang="es"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Yomikaze · App para Android</title><meta name="theme-color" content="#0b0b12">
<style>
*{box-sizing:border-box}body{margin:0;min-height:100vh;display:grid;place-items:center;background:radial-gradient(1200px 600px at 20%% -10%%,#2a1f55 0,transparent 60%%),radial-gradient(900px 500px at 100%% 100%%,#4a1a3a 0,transparent 55%%),#0b0b12;color:#e9e7f2;font:16px/1.5 system-ui,-apple-system,Segoe UI,Roboto,sans-serif;padding:24px}
main{max-width:520px;width:100%%;text-align:center}
.logo{width:92px;height:92px;margin:0 auto 18px;filter:drop-shadow(0 12px 28px #b69cff44)}.logo img{border-radius:26px;display:block}
h1{margin:0;font-size:2.2rem;letter-spacing:-.5px}h1 b{color:#b69cff}
.sub{color:#b0aec0;margin:6px 0 28px}
.dl{display:block;background:linear-gradient(135deg,#b69cff,#ff7ab6);color:#1b0f3a;font-weight:800;text-decoration:none;padding:16px 22px;border-radius:18px;font-size:1.05rem;box-shadow:0 10px 30px #b69cff44}
.dl:active{transform:scale(.98)}
.muted{color:#b0aec0;font-size:.9rem;margin-top:14px}.sha{font-family:ui-monospace,monospace;font-size:.75rem;opacity:.7}.notes{background:#161622;border-radius:14px;padding:10px 14px;font-size:.9rem;color:#cfcde0}
ol{text-align:left;background:#12121c;border:1px solid #232338;border-radius:18px;padding:16px 16px 16px 38px;color:#cfcde0;margin:26px 0 14px}li{margin:6px 0}
.feat{display:flex;gap:8px;flex-wrap:wrap;justify-content:center;margin:0 0 24px}.feat span{background:#1b1b29;border-radius:99px;padding:4px 12px;font-size:.8rem;color:#cfcde0}
a.web{color:#7d7a92;font-size:.8rem}a.cont{display:block;margin:0 0 18px;border:1px solid #3a3a58;color:#e9e7f2;text-decoration:none;padding:13px 22px;border-radius:18px;font-weight:700;background:#161622}
</style><script>if(location.pathname==='/'&&!/Android|iPhone|iPad|iPod|Mobile/i.test(navigator.userAgent))location.replace('/web')</script></head><body><main>
<div class="logo"><img src="/icons/yk-icon.svg" alt="" width="92" height="92"></div>
<h1>Yomi<b>kaze</b></h1><p class="sub">Tu biblioteca de manga, ahora como app nativa.</p>
<div class="feat"><span>Lector vertical y paginado</span><span>Descargas al teléfono</span><span>Avisos de capítulos nuevos</span><span>Servidor primero</span></div>
%s%s
<a class="cont" href="/web">Continuar en el navegador</a>
<ol><li>Pulsa el botón y abre el archivo descargado.</li><li>Si Android lo pide, permite «instalar apps de este origen».</li><li>Si Play Protect avisa «Se recomienda analizar la app», pulsa <b>Instalar sin analizar</b> (o «Analizar app» una vez: Google la revisa y no vuelve a avisar).</li><li>Abre Yomikaze e inicia sesión con tu usuario.</li></ol>
<a class="web" href="/web">Usar la versión web</a>
<script>/* si un CDN guardó esta página, el enlace y la versión se refrescan solos desde la API (que no se cachea) */
fetch('/api/app/version',{cache:'no-store'}).then(r=>r.json()).then(v=>{if(!v.available)return;const a=document.querySelector('a.dl');if(a)a.href=v.url;const m=document.querySelector('.muted');if(m)m.innerHTML='Versión '+v.versionName+' · '+(v.size/1048576).toFixed(1)+' MB<br><span class="sha">SHA-256 '+v.sha256.slice(0,16)+'…</span>'}).catch(()=>{});</script>
</main></body></html>`

// POST /api/app/crash — la app envía el informe de un cierre inesperado (se guarda en data/crashes, máx. 50).
func (s *Server) appCrash(w http.ResponseWriter, r *http.Request, u *app.User) {
	var in struct {
		Version string `json:"version"`
		Device  string `json:"device"`
		Trace   string `json:"trace"`
	}
	if !s.readJSON(w, r, &in) {
		return
	}
	if len(in.Trace) > 32<<10 {
		in.Trace = in.Trace[:32<<10]
	}
	dir := filepath.Join(s.app.Cfg.DataDir, "crashes")
	_ = os.MkdirAll(dir, 0o755)
	name := filepath.Join(dir, fmt.Sprintf("%s-u%d.txt", time.Now().UTC().Format("20060102-150405"), u.ID))
	body := fmt.Sprintf("app %s\ndevice %s\n\n%s\n", in.Version, in.Device, in.Trace)
	if err := os.WriteFile(name, []byte(body), 0o644); err != nil {
		s.fail(w, 500, "error interno")
		return
	}
	if ents, err := os.ReadDir(dir); err == nil && len(ents) > 50 {
		for _, e := range ents[:len(ents)-50] { // los nombres empiezan por la fecha: los primeros son los más viejos
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
	s.log.Warn("app crash report", "file", filepath.Base(name))
	s.json(w, 200, map[string]any{"ok": true})
}

// GET /robots.txt — permite indexar la portada y la página de la app; la biblioteca y la API son privadas.
func (s *Server) robots(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprintf(w, "User-agent: *\nAllow: /$\nAllow: /get\nAllow: /web\nDisallow: /api/\nDisallow: /opds\n\nSitemap: %s/sitemap.xml\n", s.publicBase(r))
}

// GET /sitemap.xml
func (s *Server) sitemap(w http.ResponseWriter, r *http.Request) {
	b := s.publicBase(r)
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?><urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9"><url><loc>%s/</loc><priority>1.0</priority></url><url><loc>%s/get</loc><priority>0.8</priority></url><url><loc>%s/web</loc><priority>0.6</priority></url></urlset>`, b, b, b)
}

// GET /privacy — política de privacidad (requisito de Google Play).
func (s *Server) privacy(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, `<!doctype html><html lang="es"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Política de privacidad · Yomikaze</title><style>body{max-width:720px;margin:auto;padding:24px;background:#0b0b12;color:#e9e7f2;font:16px/1.6 system-ui,sans-serif}a{color:#b69cff}h1,h2{letter-spacing:-.3px}</style></head><body><h1>Política de privacidad de Yomikaze</h1>
<p>Yomikaze es un cliente para servidores de manga autoalojados. Esta política describe qué datos trata la aplicación.</p>
<h2>Datos que se tratan</h2><ul><li><b>Cuenta:</b> nombre de usuario, contraseña (guardada cifrada con bcrypt) y, si el servidor lo activa, tu correo electrónico para verificar la cuenta.</li><li><b>Uso:</b> tu biblioteca, progreso de lectura y preferencias, para sincronizarlos entre dispositivos.</li><li><b>Informes de errores:</b> si la app se cierra de forma inesperada, envía al servidor el detalle técnico, la versión y el modelo del teléfono.</li></ul>
<h2>Dónde se guardan</h2><p>Todo se guarda únicamente en el servidor al que te conectas, administrado por quien lo opera. La app no incluye publicidad, ni analíticas, ni comparte datos con terceros. Las conexiones usan HTTPS cuando el servidor lo ofrece.</p>
<h2>Descargas y permisos</h2><p>Los capítulos descargados se guardan en el almacenamiento privado de la app. Pide permiso de notificaciones para avisarte de capítulos nuevos y de instalación de paquetes solo para actualizarse.</p>
<h2>Tus derechos</h2><p>Puedes pedir al administrador de tu servidor que borre tu cuenta y tus datos. Al cerrar sesión o cambiar de servidor, la app borra su caché local.</p>
<h2>Contacto</h2><p>Para consultas escribe al administrador del servidor desde el que usas Yomikaze.</p></body></html>`)
}
