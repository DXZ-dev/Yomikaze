import { showGuide, maybeShowGuide } from './guide.js';
import { renderLanding } from './views/landing.js';
import { state, emit, onState, applyTheme } from './state.js';
import { get, post } from './api.js';
import { h, icon, clear, toast, spinner, errorState, LANGS } from './ui.js';
import { savePrefs } from './prefs.js';
import { getMeta, setMeta, delMeta, flushProgress } from './offline.js';
import { renderAuth, offlineGate, LOGO } from './views/auth.js';
import { bellBadge, startBadgePolling, refreshBadge } from './notify.js';
import { maybeAskPermissions, suggestInstall } from './permissions.js';
import { initApkBubble } from './apkbubble.js';

const root = document.getElementById('app');
let main, banner, nav;
let cleanup = null;
let routeSeq = 0;
let chapterRequest;

const ROUTES = [
  { re: /^\/library$/, load: () => import('./views/library.js'), nav: 'library' },
  { re: /^\/explore(?:\/([^/]+))?$/, load: () => import('./views/explore.js'), nav: 'explore' },
  { re: /^\/manga\/(\d+)$/, load: () => import('./views/manga.js'), nav: 'library' },
  { re: /^\/read\/(\d+)$/, load: () => import('./views/reader.js'), nav: 'library', full: true },
  { re: /^\/history$/, load: () => import('./views/history.js'), nav: 'history' },
  { re: /^\/downloads$/, load: () => import('./views/downloads.js'), nav: 'downloads' },
  { re: /^\/settings$/, load: () => import('./views/settings.js'), nav: 'settings' },
  { re: /^\/admin$/, load: () => import('./views/admin.js'), nav: 'settings' },
  { re: /^\/stats$/, load: () => import('./views/stats.js'), nav: 'history' },
  { re: /^\/support$/, load: () => import('./views/support.js'), nav: '' },
  { re: /^\/notifications$/, load: () => import('./views/notifications.js'), nav: 'notifications' },
];
// Routes that still work when the Yomikaze server cannot be reached.
const OFFLINE_OK = new Set(['downloads', 'settings']);

const NAV = [
  ['library', 'Biblioteca', 'library'], ['explore', 'Explorar', 'compass'], ['history', 'Historial', 'clock'],
  ['downloads', 'Descargas', 'download'],
];

function parseHash() {
  const raw = location.hash.replace(/^#/, '') || '/library';
  const [path, q = ''] = raw.split('?');
  return { path, query: new URLSearchParams(q) };
}

async function route() {
  const seq = ++routeSeq;
  chapterRequest?.abort();
  chapterRequest = null;
  if (cleanup) { try { cleanup(); } catch (e) { console.error(e); } cleanup = null; }
  if (!main) return;
  const { path, query } = parseHash();
  let r = null, params = [];
  for (const cand of ROUTES) {
    const m = cand.re.exec(path);
    if (m) { r = cand; params = m.slice(1); break; }
  }
  if (!r) { location.replace('#/library'); return; }
  if (state.offlineMode && !OFFLINE_OK.has(r.nav) && !r.full) { location.replace('#/downloads'); return; }
  nav.querySelectorAll('a').forEach((a) => a.classList.toggle('active', a.dataset.nav === r.nav));
  clear(main).append(spinner());
  window.scrollTo(0, 0);
  try {
    const box = h('div');
    const module = r.load();
    let initialChapter;
    if (r.full && !state.offlineMode) {
      chapterRequest = new AbortController();
      initialChapter = get('/chapters/' + params[0], { signal: chapterRequest.signal })
        .then((info) => ({ info }), (error) => ({ error }));
    }
    const { view } = await module;
    if (seq !== routeSeq) return;
    const c = await view(box, params, { query, initialChapter });
    if (seq !== routeSeq) { if (typeof c === 'function') c(); return; }
    if (!r.full) main.replaceChildren(box);
    else clear(main);
    cleanup = typeof c === 'function' ? c : null;
  } catch (e) {
    console.error(e);
    if (seq === routeSeq) main.replaceChildren(errorState(e, route));
  }
}

// Language of the content shown (explorar, biblioteca...) and chapters to read.
const LANG_CHAPTERS = { es: ['es', 'es-la'], pt: ['pt-br', 'pt'], zh: ['zh', 'zh-hk'] };
const TOP_LANGS = LANGS.filter(([c]) => !['es-la', 'pt-br', 'zh-hk'].includes(c)).map(([c, n]) => [c, n.replace(/ \(.*\)$/, '')]);

async function setContentLang(code) {
  const languages = code ? (LANG_CHAPTERS[code] || [code]) : LANGS.map(([c]) => c);
  try { await savePrefs({ contentLang: code, languages }); } catch (e) { toast(e.message, 'error'); return; }
  const old = document.querySelector('.topright'); if (old) old.replaceWith(topRight());
  refreshBadge();
  toast(code ? 'Idioma: ' + (TOP_LANGS.find(([c]) => c === code) || [0, code])[1] : 'Todos los idiomas', 'ok');
  route();
}

function dropdown(btn, panel) {
  const wrap = h('div', { class: 'dd' }, btn, panel);
  const close = () => { panel.classList.remove('open'); btn.setAttribute('aria-expanded', 'false'); };
  btn.addEventListener('click', (e) => {
    e.stopPropagation();
    const open = !panel.classList.contains('open');
    document.dispatchEvent(new Event('mangaku:closemenus'));
    panel.classList.toggle('open', open); btn.setAttribute('aria-expanded', String(open));
  });
  panel.addEventListener('click', (e) => { if (e.target.closest('[data-close]')) close(); });
  document.addEventListener('mangaku:closemenus', close);
  document.addEventListener('click', (e) => { if (!wrap.contains(e.target)) close(); });
  document.addEventListener('keydown', (e) => { if (e.key === 'Escape') close(); });
  return wrap;
}

function topRight() {
  const items = [];
  if (!state.offlineMode) {
    const cur = state.prefs.contentLang || '';
    const label = cur ? cur.toUpperCase() : 'TODOS';
    const btn = h('button', { class: 'btn ghost sm', 'aria-haspopup': 'true', 'aria-expanded': 'false', title: 'Idioma del contenido' }, icon('globe'), h('span', null, label));
    const opt = (code, name) => h('button', {
      class: 'dd-item' + (code === cur ? ' on' : ''), 'data-close': '1', onClick: () => setContentLang(code),
    }, h('span', null, name), code === cur && icon('check'));
    const panel = h('div', { class: 'dd-panel lang' },
      h('div', { class: 'dd-title' }, 'Idioma del contenido'),
      opt('', 'Todos los idiomas'), ...TOP_LANGS.map(([c, n]) => opt(c, n)));
    items.push(dropdown(btn, panel));
  }
  if (!state.offlineMode) {
    items.unshift(h('a', { class: 'btn ghost sm bell', href: '#/notifications', title: 'Notificaciones', 'aria-label': 'Notificaciones' }, icon('bell'), bellBadge()));
  }
  const u = state.user || { username: '?', role: 'user' };
  const btn = h('button', { class: 'btn ghost sm acct', 'aria-haspopup': 'true', 'aria-expanded': 'false', title: 'Mi cuenta' },
    h('span', { class: 'avatar' }, u.username.slice(0, 1).toUpperCase()), h('span', { class: 'uname' }, u.username));
  const link = (href, ic, text) => h('a', { class: 'dd-item', href, 'data-close': '1' }, icon(ic), h('span', null, text));
  const panel = h('div', { class: 'dd-panel acct' },
    h('div', { class: 'dd-head' }, h('b', null, u.username), h('span', { class: 'muted small' }, u.role === 'admin' ? 'Administrador' : 'Usuario')),
    link('#/notifications', 'bell', 'Notificaciones'),
    u.role === 'admin' && link('#/admin', 'settings', 'Panel de administración'),
    link('#/settings', 'settings', 'Ajustes y cuenta'),
    h('a', { class: 'dd-item', href: '#/support' }, icon('bell'), h('span', null, 'Ayuda y soporte')),
    h('button', { class: 'dd-item', 'data-close': '1', onClick: () => showGuide() }, icon('bell'), h('span', null, 'Guía de uso')),
    link('#/downloads', 'download', 'Mis descargas'),
    link('#/history', 'clock', 'Historial'),
    link('#/stats', 'chart', 'Mis estadísticas'),
    h('div', { class: 'dd-sep' }),
    h('button', { class: 'dd-item danger', 'data-close': '1', onClick: logout }, icon('logout'), h('span', null, 'Cerrar sesión')));
  items.push(dropdown(btn, panel));
  return h('div', { class: 'topright' }, ...items);
}

function updateBanner() {
  let msg = '';
  if (state.offlineMode) msg = 'Sin conexión con el servidor. Solo puedes leer lo guardado en este dispositivo.';
  else if (state.serverDown) msg = 'Se perdió la conexión con el servidor. Puedes leer lo guardado en Descargas › Dispositivo.';
  banner.textContent = msg;
  banner.classList.toggle('hidden', !msg);
}

function renderShell() {
  banner = h('div', { class: 'banner hidden', role: 'status' });
  nav = h('nav', { class: 'nav', 'aria-label': 'Principal' }, NAV.map(([key, label, ic]) =>
    h('a', { href: '#/' + key, 'data-nav': key }, icon(ic), h('span', null, label))));
  main = h('main');
  root.replaceChildren(banner, h('header', { class: 'topbar' }, h('div', { class: 'inner' },
    h('a', { class: 'brand', href: '#/library' }, LOGO(), 'Yomikaze'), nav, topRight())), main);
  updateBanner();
}

onState(() => { if (banner) updateBanner(); });

function startApp(me, offline = false) {
  state.user = me.user;
  state.prefs = me.prefs || state.prefs;
  state.version = me.version || state.version;
  state.offlineMode = offline;
  applyTheme();
  if (!offline) {
    setMeta('user', { user: me.user, prefs: state.prefs }).catch(() => {});
    flushProgress().catch(() => {});
  }
  renderShell();
  if (!offline) maybeShowGuide();
  if (!offline) {
    startBadgePolling();
    if (!suggestInstall(me.user.id)) maybeAskPermissions();
  }
  if (offline && !location.hash.startsWith('#/read')) location.hash = '#/downloads';
  route();
}

async function enterOffline() {
  let meta = null;
  try { meta = await getMeta('user'); } catch { /* no IndexedDB */ }
  if (!meta) { offlineGate(root, () => location.reload()); return; }
  startApp(meta, true);
}

let publicPage = false;

function renderPublic() {
  const { path } = parseHash();
  if (path === '/login' || path === '/register' || path === '/forgot' || path === '/support') {
    renderAuth(root, path.slice(1), (me) => {
      publicPage = false;
      location.hash = '#/library';
      startApp(me);
    });
  } else {
    renderLanding(root);
  }
}

async function boot() {
  applyTheme();
  if (document.readyState === 'complete') registerSW();
  else window.addEventListener('load', registerSW, { once: true });
  try {
    const session = await get('/bootstrap');
    if (session.needsSetup) { renderAuth(root, 'setup', (me) => startApp(me)); return; }
    if (session.user) { startApp(session); return; }
    publicPage = true;
    renderPublic();
  } catch (e) {
    if (e.network) return enterOffline();
    root.replaceChildren(errorState(e, () => location.reload()));
  }
}

document.addEventListener('mangaku:unauth', () => {
  if (!state.user) return;
  state.user = null;
  main = null;
  publicPage = true;
  location.hash = '#/login';
});

window.addEventListener('hashchange', () => publicPage ? renderPublic() : route());

// Recover automatically when the server comes back.
setInterval(async () => {
  if (!state.serverDown && !state.offlineMode) return;
  try {
    await get('/status');
    if (state.offlineMode) { location.reload(); return; }
    toast('Conexión con el servidor recuperada', 'ok');
    flushProgress().catch(() => {});
  } catch { /* still down */ }
}, 15000);
window.addEventListener('online', () => { if (state.serverDown || state.offlineMode) get('/status').then(() => state.offlineMode ? location.reload() : emit()).catch(() => {}); });

export async function logout() {
  try { await post('/logout'); } catch { /* ignore */ }
  await delMeta('user').catch(() => {});
  location.hash = '';
  location.reload();
}

function registerSW() {
  if (!('serviceWorker' in navigator)) return;
  navigator.serviceWorker.register('/sw.js').then((reg) => {
    reg.addEventListener('updatefound', () => {
      const w = reg.installing;
      w && w.addEventListener('statechange', () => {
        if (w.state === 'installed' && navigator.serviceWorker.controller) {
          const t = toast('Hay una versión nueva de Yomikaze.', '', 60000);
          t.append(h('button', { class: 'btn sm primary', onClick: () => location.reload() }, 'Actualizar'));
        }
      });
    });
  }).catch((e) => console.warn('service worker', e));
}

boot();
initApkBubble();
