// Yomikaze service worker: makes the app open and read saved chapters even
// when the server is unreachable.
//  - app shell: precached, served cache-first (versioned per release)
//  - chapter pages saved on the device: served from Cache Storage first
//  - covers: stale-while-revalidate
const VERSION = '__VERSION__';
const SHELL = 'mangaku-shell-' + VERSION;
const DEVICE = 'mangaku-device-v1';
const RUNTIME = 'mangaku-runtime-v1';
// The server replaces __SHELL_FILES__ with every embedded asset, so a new file can never be forgotten.
let SHELL_FILES;
try { SHELL_FILES = JSON.parse('__SHELL_FILES__'); } catch { SHELL_FILES = ['/', '/index.html']; }

self.addEventListener('install', (e) => {
  e.waitUntil(
    caches.open(SHELL)
      .then((c) => Promise.all(SHELL_FILES.map((f) => c.add(new Request(f, { cache: f.startsWith('/assets/') ? 'default' : 'reload' })).catch(() => {}))))
      .then(() => self.skipWaiting()),
  );
});

self.addEventListener('activate', (e) => {
  e.waitUntil(
    caches.keys()
      .then((keys) => Promise.all(keys.filter((k) => k.startsWith('mangaku-shell-') && k !== SHELL).map((k) => caches.delete(k))))
      .then(() => self.clients.claim()),
  );
});

const PAGE_RE = /^\/api\/chapters\/\d+\/pages\/\d+$/;
const COVER_RE = /^\/api\/manga\/\d+\/cover$/;

async function trim(cacheName, max) {
  const c = await caches.open(cacheName);
  const keys = await c.keys();
  for (let i = 0; i < keys.length - max; i++) await c.delete(keys[i]);
}

self.addEventListener('fetch', (e) => {
  const req = e.request;
  if (req.method !== 'GET') return;
  const url = new URL(req.url);
  if (url.origin !== location.origin) return;

  if (PAGE_RE.test(url.pathname) || COVER_RE.test(url.pathname)) {
    e.respondWith((async () => {
      const saved = await caches.match(url.pathname, { cacheName: DEVICE });
      if (saved) return saved;
      if (COVER_RE.test(url.pathname)) {
        const rt = await caches.open(RUNTIME);
        const cached = await rt.match(url.pathname);
        const servedAt = Date.parse(cached?.headers.get('date') || '');
        if (cached && Date.now() - servedAt < 24 * 60 * 60 * 1000) return cached;
        const net = fetch(req).then((r) => {
          if (r.ok) { rt.put(url.pathname, r.clone()).then(() => trim(RUNTIME, 400)); }
          return r;
        }).catch(() => null);
        return cached || (await net) || Response.error();
      }
      return fetch(req);
    })());
    return;
  }
  if (url.pathname.startsWith('/api/')) return; // everything else: network only

  if (req.mode === 'navigate') {
    e.respondWith((async () => {
      try {
        const ctrl = new AbortController();
        const t = setTimeout(() => ctrl.abort(), 4000);
        const r = await fetch(req, { signal: ctrl.signal });
        clearTimeout(t);
        return r;
      } catch {
        return (await caches.match('/index.html')) || (await caches.match('/')) || Response.error();
      }
    })());
    return;
  }

  e.respondWith((async () => {
    const hit = await caches.match(req, { cacheName: SHELL });
    if (hit) return hit;
    try {
      const r = await fetch(req);
      if (r.ok && /\.(js|css|svg|png|webmanifest)$/.test(url.pathname)) (await caches.open(SHELL)).put(req, r.clone());
      return r;
    } catch {
      return Response.error();
    }
  })());
});
