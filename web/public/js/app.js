import { showGuide, maybeShowGuide } from './guide.js';
import { renderLanding } from './views/landing.js';
import { state, emit, onState, applyTheme } from './state.js';
import { get, post } from './api.js';
import { h, icon, clear, toast, spinner, errorState, LANGS, flag } from './ui.js';
import { savePrefs } from './prefs.js';
import { getMeta, setMeta, delMeta, flushProgress } from './offline.js';
import { renderAuth, offlineGate, LOGO } from './views/auth.js';
import { renderEmailGate } from './views/emailgate.js';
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
  const apkNotice = root.querySelector("[data-apk-notice]");
  if (apkNotice) apkNotice.hidden = !!r.full;
  if (!r.full) refreshXP();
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
    // Tras una actualización del servidor, una pestaña vieja pide módulos con un hash que ya no existe: recarga sola una vez.
    if (/dynamically imported module|Importing a module script failed/i.test(String(e && e.message))) {
      const last = Number(sessionStorage.getItem('mangaku.staleReload') || 0);
      if (Date.now() - last > 60000) { sessionStorage.setItem('mangaku.staleReload', String(Date.now())); location.reload(); return; }
    }
    if (seq === routeSeq) main.replaceChildren(errorState(e, () => location.reload()));
  }
}

// Language of the content shown (explorar, biblioteca...) and chapters to read.
const LANG_CHAPTERS = { es: ['es', 'es-la'], pt: ['pt-br', 'pt'] };
const TOP_LANGS = LANGS.filter(([c]) => !['es-la', 'pt-br'].includes(c)).map(([c, n]) => [c, n.replace(/ \(.*\)$/, '')]);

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

// ---- racha de días: cuántos días seguidos ha entrado la persona ----
const MILESTONES = [3, 7, 14, 30, 60, 100, 200, 365, 500, 1000];
const localDay = () => { const d = new Date(); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`; };
function streakTier(n) { return n >= 100 ? 'legend' : n >= 30 ? 'epic' : n >= 7 ? 'hot' : 'warm'; }
function streakMessage(v, name) {
  const n = v.streak;
  if (n === 1) return `¡Hola${v.best > 1 ? ' de nuevo' : ''}, ${name}! Empezamos una racha nueva 🌱`;
  if (MILESTONES.includes(n)) return `¡${n} días seguidos, ${name}! Esto ya es un hábito 🎉`;
  const hello = ['¡Qué bueno verte', '¡Bienvenido de vuelta', '¡Tu casa te esperaba', '¡Un día más juntos'];
  return `${hello[n % hello.length]}, ${name}! Llevas ${n} días seguidos 🔥`;
}
function streakChip() {
  const v = state.visit, n = v.streak;
  const next = MILESTONES.find((m) => m > n) || n + 1, prev = [...MILESTONES].reverse().find((m) => m <= n) || 0;
  const pct = Math.min(100, Math.round(((n - prev) / (next - prev)) * 100));
  const btn = h('button', { class: `btn ghost sm streak ${streakTier(n)}${v.new && !state.streakShown ? ' pop' : ''}`, 'aria-haspopup': 'true', 'aria-expanded': 'false',
    title: `Racha: ${n} ${n === 1 ? 'día' : 'días'} seguidos`, 'aria-label': `Racha de ${n} días seguidos` },
    h('span', { class: 'flame', 'aria-hidden': 'true' }, '🔥'), h('b', null, String(n)));
  const panel = h('div', { class: 'dd-panel streak-panel' },
    h('div', { class: 'streak-big' }, h('span', { class: 'flame', 'aria-hidden': 'true' }, '🔥'), h('b', null, String(n)), h('span', { class: 'muted' }, n === 1 ? 'día' : 'días seguidos')),
    h('div', { class: 'xpbar' }, h('i', { style: { width: pct + '%' } })),
    h('p', { class: 'muted small', style: { margin: '6px 0 0' } }, `Faltan ${next - n} ${next - n === 1 ? 'día' : 'días'} para los ${next}. Tu récord: ${v.best}.`),
    h('p', { class: 'small', style: { margin: '8px 0 0' } }, 'Cada día que entras suma. Esta es tu casa 🏠'));
  state.streakShown = true;
  return dropdown(btn, panel);
}
// ---- nivel y XP (estilo juego): 10 XP por capítulo leído y 100 XP por serie completa ----
function xpChip() {
  const x = state.xp;
  const btn = h('button', { class: `btn ghost sm xpchip${state.xpPop ? ' pop' : ''}`, 'aria-haspopup': 'true', 'aria-expanded': 'false',
    title: `Nivel ${x.level} · ${x.title} · ${x.xp}/${x.need} XP`, 'aria-label': `Nivel ${x.level}, ${x.title}, ${x.xp} de ${x.need} XP` },
    h('span', { class: 'xpring', style: { '--p': x.pct + '%' }, 'aria-hidden': 'true' }, h('span', null, x.icon)),
    h('span', { class: 'xplv' }, 'Nv ', h('b', null, String(x.level))));
  const row = (label, n, per, xp) => h('div', { class: 'xprow' }, h('span', null, `${label} `, h('b', null, String(n)), h('span', { class: 'muted small' }, ` × ${per}`)), h('b', { class: 'xpval' }, '+' + xp));
  const panel = h('div', { class: 'dd-panel xp-panel' },
    h('div', { class: 'xp-head' }, h('span', { class: 'xp-icon', 'aria-hidden': 'true' }, x.icon),
      h('div', null, h('div', { class: 'xp-title' }, x.title), h('div', { class: 'muted small' }, `Nivel ${x.level} de 1000 · ${x.total} XP en total`))),
    h('div', { class: 'xpbar' }, h('i', { style: { width: x.pct + '%' } })),
    h('div', { class: 'muted small', style: { margin: '4px 0 8px' } }, x.max ? '¡Nivel máximo alcanzado! 👑' : `${x.xp} / ${x.need} XP para el nivel ${x.level + 1}`),
    row('Capítulos leídos', x.chapters, 10, x.chapterXp),
    row('Series completas', x.series, 100, x.seriesXp),
    x.nextTitle && h('p', { class: 'small', style: { margin: '10px 0 0' } }, `Próximo rango: ${x.nextTitle} en el nivel ${x.nextTitleAt}.`),
    h('p', { class: 'muted small', style: { margin: '6px 0 0' } }, 'Lee capítulos (+10 XP) y termina series enteras (+100 XP) para subir de nivel.'));
  state.xpPop = false;
  return dropdown(btn, panel);
}
let xpAt = 0;
async function refreshXP(force = false) {
  if (state.offlineMode || !state.user || (!force && Date.now() - xpAt < 15000)) return;
  xpAt = Date.now();
  try {
    const x = await get('/me/xp');
    const key = 'mangaku.xp.' + state.user.id;
    let last = null; try { last = JSON.parse(localStorage.getItem(key) || 'null'); } catch { /* sin datos */ }
    state.xp = x;
    localStorage.setItem(key, JSON.stringify({ level: x.level, total: x.total }));
    const old = document.querySelector('.topright'); if (old) old.replaceWith(topRight());
    if (last && x.level > last.level) { state.xpPop = true; toast(`🎉 ¡Subiste al nivel ${x.level}! Ahora eres ${x.title} ${x.icon}`, 'ok'); const el = document.querySelector('.xpchip'); el && el.classList.add('pop'); }
    else if (last && x.total > last.total) toast(`+${x.total - last.total} XP ✨`, 'ok');
  } catch { /* el XP es un extra: nunca estorba */ }
}

async function registerVisit() {
  try {
    const v = await post('/me/visit', { date: localDay() });
    state.visit = v;
    const old = document.querySelector('.topright'); if (old) old.replaceWith(topRight());
    if (v.new) toast(streakMessage(v, state.user.username), 'ok');
  } catch { /* la racha es un extra: nunca estorba */ }
}

function topRight() {
  const items = [];
  if (!state.offlineMode) {
    const cur = state.prefs.contentLang || '';
    const label = cur ? cur.toUpperCase() : 'TODOS';
    const btn = h('button', { class: 'btn ghost sm', 'aria-haspopup': 'true', 'aria-expanded': 'false', title: 'Idioma del contenido' }, icon('globe'), h('span', null, label));
    const opt = (code, name) => h('button', {
      class: 'dd-item' + (code === cur ? ' on' : ''), 'data-close': '1', onClick: () => setContentLang(code),
    }, flag(code), h('span', { style: { flex: '1' } }, name), code === cur && icon('check'));
    const panel = h('div', { class: 'dd-panel lang' },
      h('div', { class: 'dd-title' }, 'Idioma del contenido'),
      opt('', 'Todos los idiomas'), ...TOP_LANGS.map(([c, n]) => opt(c, n)));
    items.push(dropdown(btn, panel));
  }
  if (!state.offlineMode && state.xp) items.unshift(xpChip());
  if (!state.offlineMode && state.visit) items.unshift(streakChip());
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
    link('/get', 'download', 'App de Android (APK)'),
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
  const apkNotice = h('div', { 'data-apk-notice': '' });
  root.replaceChildren(banner, h('header', { class: 'topbar' }, h('div', { class: 'inner' },
    h('a', { class: 'brand', href: '#/library' }, LOGO(), 'Yomikaze'), nav, topRight())), main, apkNotice);
  if (!state.offlineMode) initApkBubble(apkNotice);
  updateBanner();
}

onState(() => { if (banner) updateBanner(); });

function startApp(me, offline = false) {
  if (me.emailRequired && !offline) { state.user = me.user; renderEmailGate(root, me.user, logout); return; }
  state.user = me.user; state.mailNotify = !!me.mailNotify;
  state.prefs = me.prefs || state.prefs;
  state.version = me.version || state.version;
  state.offlineMode = offline;
  applyTheme();
  if (!offline) {
    setMeta('user', { user: me.user, prefs: state.prefs }).catch(() => {});
    flushProgress().catch(() => {});
  }
  renderShell();
  if (!offline) { maybeShowGuide(); registerVisit().then(() => refreshXP(true)); }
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
