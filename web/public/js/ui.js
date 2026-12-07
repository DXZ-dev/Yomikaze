// Small DOM helpers and shared UI pieces (no framework).

export const $ = (sel, root = document) => root.querySelector(sel);

export function h(tag, props, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(props || {})) {
    if (v == null || v === false) continue;
    if (k === 'class') el.className = v;
    else if (k === 'style' && typeof v === 'object') Object.assign(el.style, v);
    else if (k === 'dataset') Object.assign(el.dataset, v);
    else if (k.startsWith('on') && typeof v === 'function') el.addEventListener(k.slice(2).toLowerCase(), v);
    else if (k === 'for') el.htmlFor = v;
    else if (k in el && k !== 'list') el[k] = v;
    else el.setAttribute(k, v === true ? '' : v);
  }
  for (const k of kids.flat(Infinity)) {
    if (k == null || k === false) continue;
    el.append(k.nodeType ? k : document.createTextNode(String(k)));
  }
  return el;
}

export function clear(el) { while (el.firstChild) el.firstChild.remove(); return el; }

// Constant, trusted SVG paths (24x24 stroke icons).
const ICONS = {
  chart: '<path d="M4 20V10m6 10V4m6 16v-7m4 7H3"/>',
  folder: '<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>',
  star: '<path d="m12 3.5 2.7 5.6 6.1.8-4.5 4.2 1.1 6-5.4-3-5.4 3 1.1-6L3.2 9.9l6.1-.8z"/>',
  chevron: '<path d="m6 9 6 6 6-6"/>',
  library: '<path d="M4 4h5v16H4zM11 4h5v16h-5zM18 6l3 .8-3.4 13.2-3-.8z"/>',
  compass: '<circle cx="12" cy="12" r="9"/><path d="m15.5 8.5-2 5-5 2 2-5z"/>',
  clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
  download: '<path d="M12 4v11m0 0-4-4m4 4 4-4M5 20h14"/>',
  settings: '<circle cx="12" cy="12" r="3"/><path d="M19 12a7 7 0 0 0-.1-1.2l2-1.5-2-3.4-2.3.9a7 7 0 0 0-2-1.2L14.2 3h-4l-.4 2.6a7 7 0 0 0-2 1.2l-2.3-.9-2 3.4 2 1.5A7 7 0 0 0 5 12c0 .4 0 .8.1 1.2l-2 1.5 2 3.4 2.3-.9a7 7 0 0 0 2 1.2l.4 2.6h4l.4-2.6a7 7 0 0 0 2-1.2l2.3.9 2-3.4-2-1.5c.1-.4.1-.8.1-1.2z"/>',
  search: '<circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/>',
  plus: '<path d="M12 5v14M5 12h14"/>', check: '<path d="m5 12.5 4.5 4.5L19 7.5"/>',
  trash: '<path d="M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3"/>',
  refresh: '<path d="M20 11a8 8 0 0 0-14.5-4M4 4v4h4M4 13a8 8 0 0 0 14.5 4M20 20v-4h-4"/>',
  back: '<path d="m15 18-6-6 6-6"/>', next: '<path d="m9 18 6-6-6-6"/>', x: '<path d="M6 6l12 12M18 6 6 18"/>',
  device: '<rect x="7" y="2.5" width="10" height="19" rx="2"/><path d="M11 18.5h2"/>',
  server: '<rect x="3" y="4" width="18" height="6" rx="1.5"/><rect x="3" y="14" width="18" height="6" rx="1.5"/><path d="M7 7h.01M7 17h.01"/>',
  swap: '<path d="M7 7h12l-3-3M17 17H5l3 3"/>', lock: '<rect x="5" y="11" width="14" height="9" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/>',
  sliders: '<path d="M4 7h10M18 7h2M4 17h2M10 17h10"/><circle cx="16" cy="7" r="2"/><circle cx="8" cy="17" r="2"/>',
  book: '<path d="M4 5.5A2.5 2.5 0 0 1 6.5 3H20v16H6.5A2.5 2.5 0 0 0 4 21.5zM4 19V5.5"/>',
  eye: '<path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12z"/><circle cx="12" cy="12" r="3"/>',
  share: '<circle cx="18" cy="5" r="3"/><circle cx="6" cy="12" r="3"/><circle cx="18" cy="19" r="3"/><path d="M8.6 13.5l6.8 4M15.4 6.5l-6.8 4"/>',
  bell: '<path d="M6 17V11a6 6 0 0 1 12 0v6l2 2H4zM10 21h4"/>',
  archive: '<path d="M3 5h18v4H3zM5 9v10h14V9M10 13h4"/>',
  undo: '<path d="M9 14 4 9l5-5M4 9h10a6 6 0 0 1 0 12h-3"/>',
  minus: '<path d="M5 12h14"/>',
  globe: '<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c3 3.2 3 14.8 0 18M12 3c-3 3.2-3 14.8 0 18"/>',
  user: '<circle cx="12" cy="8" r="4"/><path d="M4 21c0-4.4 3.6-7 8-7s8 2.6 8 7"/>',
  logout: '<path d="M9 4H5v16h4M16 8l4 4-4 4M20 12H9"/>',
  filter: '<path d="M4 5h16l-6 8v6l-4-2v-4z"/>',
  list: '<path d="M8 6h12M8 12h12M8 18h12M4 6h.01M4 12h.01M4 18h.01"/>',
};

export function icon(name, cls = '') {
  const s = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  s.setAttribute('viewBox', '0 0 24 24');
  s.setAttribute('class', 'icon ' + cls);
  s.setAttribute('aria-hidden', 'true');
  s.innerHTML = ICONS[name] || '';
  return s;
}

export function toast(msg, kind = '', ms = 3500) {
  const box = document.getElementById('toasts');
  const t = h('div', { class: 'toast ' + kind }, msg);
  box.append(t);
  setTimeout(() => t.remove(), ms);
  return t;
}

export function modal({ title, body, actions }) {
  return new Promise((resolve) => {
    const close = (v) => { bg.remove(); document.removeEventListener('keydown', onKey); resolve(v); };
    const onKey = (e) => { if (e.key === 'Escape') close(undefined); };
    const bg = h('div', { class: 'modal-bg', onClick: (e) => e.target === bg && close(undefined) },
      h('div', { class: 'modal', role: 'dialog', 'aria-modal': 'true' },
        title && h('h2', null, title), body,
        h('div', { class: 'actions' }, (actions || [{ label: 'Cerrar', value: true }]).map((a) =>
          h('button', { class: 'btn ' + (a.class || ''), onClick: () => close(a.value) }, a.label)))));
    document.addEventListener('keydown', onKey);
    document.body.append(bg);
    bg.querySelector('.btn.primary, .btn')?.focus();
  });
}

export async function confirmDialog(message, { ok = 'Aceptar', danger = false, title } = {}) {
  const r = await modal({
    title, body: h('p', null, message),
    actions: [{ label: 'Cancelar', value: false, class: 'ghost' }, { label: ok, value: true, class: danger ? 'danger' : 'primary' }],
  });
  return r === true;
}

export function spinner(text) {
  return h('div', { class: 'center' }, h('div', { class: 'spinner' }), text && h('div', { class: 'muted' }, text));
}

export function emptyState(emoji, title, text, action) {
  return h('div', { class: 'empty' }, h('div', { class: 'big' }, emoji), h('h3', null, title), text && h('p', null, text), action);
}

export function errorState(err, retry) {
  const offline = err && (err.network || (err.data && err.data.offline));
  return h('div', { class: 'empty' },
    h('div', { class: 'big' }, offline ? '📡' : '⚠️'),
    h('h3', null, offline ? 'Sin conexión' : 'Algo salió mal'),
    h('p', null, (err && err.message) || String(err)),
    retry && h('button', { class: 'btn primary', onClick: retry }, icon('refresh'), 'Reintentar'));
}

export function fmtBytes(n) {
  if (!n) return '0 B';
  const u = ['B', 'KB', 'MB', 'GB', 'TB'];
  const i = Math.min(u.length - 1, Math.floor(Math.log(n) / Math.log(1024)));
  return (n / 1024 ** i).toFixed(i ? 1 : 0) + ' ' + u[i];
}

export function fmtDate(ts) {
  if (!ts) return '';
  return new Date(ts * 1000).toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' });
}

export function numStr(n) { return Number.isInteger(n) ? String(n) : String(Math.round(n * 100) / 100); }

export function chapterLabel(c) {
  const parts = [];
  if (c.volume) parts.push('Vol. ' + c.volume);
  if (c.number > 0 || !c.title) parts.push('Cap. ' + numStr(c.number));
  const base = parts.join(' ');
  return c.title && c.title !== base ? (base ? base + ' — ' : '') + c.title : base || 'Capítulo';
}

export function cover(m, cls = '', { thumbnail = false, eager = false } = {}) {
  const placeholder = () => h('div', { class: 'ph cover-placeholder', 'aria-hidden': 'true' });
  if (!m.cover) return placeholder();
  const imageURL = new URL(m.cover, location.href);
  if (thumbnail && imageURL.origin === location.origin && imageURL.pathname.startsWith('/api/')) {
    imageURL.searchParams.set('thumb', '1');
  }
  const img = h('img', { src: imageURL.href, alt: m.title, loading: eager ? 'eager' : 'lazy',
    decoding: 'async', fetchPriority: eager ? 'high' : 'auto', class: cls });
  let retried = false;
  img.addEventListener('error', () => {
    if (retried || !navigator.onLine) {
      img.replaceWith(placeholder());
      return;
    }
    retried = true;
    img.alt = '';
    const url = new URL(imageURL);
    url.searchParams.set('retry', '1');
    setTimeout(() => { if (img.isConnected) img.src = url.href; }, 2000);
  });
  return img;
}

export function mangaCard(m, { href, eager } = {}) {
  return h('a', { class: 'mcard' + (m.inLibrary ? ' in-lib' : ''), href: href || `#/manga/${m.id}`, title: m.title },
    cover(m, "", { thumbnail: true, eager }),
    h('div', { class: 'tl' }, m.unread > 0 && m.inLibrary && h('span', { class: 'badge' }, m.unread)),
    h('div', { class: 'tr' },
      m.adult && h('span', { class: 'badge adult' }, '+18'),
      m.downloaded > 0 && h('span', { class: 'badge ok' }, '↓' + m.downloaded)),
    h('div', { class: 'title' }, m.title));
}

export const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

export function debounce(fn, ms) {
  let t;
  return (...a) => { clearTimeout(t); t = setTimeout(() => fn(...a), ms); };
}

export const LANGS = [
  ['es', 'Español (España)'], ['es-la', 'Español (Latam)'], ['en', 'English'], ['pt-br', 'Português (BR)'], ['pt', 'Português'],
  ['fr', 'Français'], ['it', 'Italiano'], ['ja', '日本語'],
];

// Banderas como SVG embebidos: los emoji de bandera no se ven en Windows.
const FLAG_SVG = {
  es: '<rect width="30" height="20" fill="#c60b1e"/><rect y="5" width="30" height="10" fill="#ffc400"/>',
  'es-la': '<rect width="10" height="20" fill="#006847"/><rect x="10" width="10" height="20" fill="#fff"/><rect x="20" width="10" height="20" fill="#ce1126"/><circle cx="15" cy="10" r="2.6" fill="#8a6d1d"/>',
  en: '<rect width="30" height="20" fill="#012169"/><path d="M0 0L30 20M30 0L0 20" stroke="#fff" stroke-width="4"/><path d="M0 0L30 20M30 0L0 20" stroke="#c8102e" stroke-width="1.6"/><path d="M15 0V20M0 10H30" stroke="#fff" stroke-width="6"/><path d="M15 0V20M0 10H30" stroke="#c8102e" stroke-width="3.4"/>',
  'pt-br': '<rect width="30" height="20" fill="#009b3a"/><path d="M15 2L28 10 15 18 2 10z" fill="#fedf00"/><circle cx="15" cy="10" r="4.4" fill="#002776"/>',
  pt: '<rect width="30" height="20" fill="#ff0000"/><rect width="12" height="20" fill="#006600"/><circle cx="12" cy="10" r="3.6" fill="#ffcc00"/>',
  fr: '<rect width="10" height="20" fill="#0055a4"/><rect x="10" width="10" height="20" fill="#fff"/><rect x="20" width="10" height="20" fill="#ef4135"/>',
  it: '<rect width="10" height="20" fill="#009246"/><rect x="10" width="10" height="20" fill="#fff"/><rect x="20" width="10" height="20" fill="#ce2b37"/>',
  ja: '<rect width="30" height="20" fill="#fff"/><circle cx="15" cy="10" r="6" fill="#bc002d"/>',
};
export function flag(code) {
  const body = FLAG_SVG[code];
  if (!body) return h('span', { class: 'flag flag-all', 'aria-hidden': 'true' }, '🌐');
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 30 20">${body}</svg>`;
  return h('img', { class: 'flag', src: 'data:image/svg+xml,' + encodeURIComponent(svg), width: 22, height: 15, alt: '', 'aria-hidden': 'true' });
}

// Selector de idioma con banderas (un <select> nativo no puede mostrar imágenes).
export function langPicker(onPick) {
  const box = h('div', { class: 'lang-picker', role: 'radiogroup', 'aria-label': 'Idioma de lectura' });
  box.value = '';
  LANGS.forEach(([code, name]) => {
    const b = h('button', { type: 'button', class: 'lang-opt', role: 'radio', 'aria-checked': 'false', onClick: () => {
      box.value = code;
      box.querySelectorAll('.lang-opt').forEach((x) => { const on = x === b; x.classList.toggle('on', on); x.setAttribute('aria-checked', String(on)); });
      if (onPick) onPick(code);
    } }, flag(code), h('span', null, name));
    box.append(b);
  });
  return box;
}

export function timeAgo(ts) {
  if (!ts) return '';
  const s = Math.max(0, Date.now() / 1000 - ts);
  if (s < 60) return 'ahora mismo';
  const m = Math.floor(s / 60); if (m < 60) return `hace ${m} min`;
  const hr = Math.floor(m / 60); if (hr < 24) return `hace ${hr} h`;
  const d = Math.floor(hr / 24); if (d < 30) return `hace ${d} ${d === 1 ? 'día' : 'días'}`;
  return fmtDate(ts);
}

const MATCH = { exact: ['Mismo título', ''], related: ['Título parecido', 'warn'], description: ['Sinopsis parecida', 'warn'] };
/** Small badge telling how a series in another source was matched. */
export function matchBadge(kind) {
  const m = MATCH[kind];
  return m ? h('span', { class: 'badge dim', title: kind === 'exact' ? 'Tiene exactamente el mismo título' : 'Coincidencia aproximada: comprueba que sea la misma obra' }, m[0]) : null;
}

const AV = ['#6c5ce7', '#e17055', '#00b894', '#0984e3', '#d63031', '#e84393', '#f39c12', '#16a085'];
/** Source icon: the site's own favicon, or a coloured initial when it has none. */
export function srcIcon(s, size = 20) {
  if (!s) return h('span');
  const id = s.id || '';
  let n = 0;
  for (const c of id) n = (n * 31 + c.charCodeAt(0)) >>> 0;
  const ini = h('span', { class: 'src-ini', style: { background: id === 'all' ? 'var(--accent)' : AV[n % AV.length], width: size + 'px', height: size + 'px', fontSize: Math.round(size * 0.55) + 'px' } },
    id === 'all' ? '★' : (s.name || '?').trim().charAt(0).toUpperCase());
  if (id === 'all' || !(s.baseUrl)) return ini;
  const img = h('img', { class: 'src-ico', src: '/api/sources/' + encodeURIComponent(id) + '/icon', alt: '', loading: 'lazy', width: size, height: size, style: { width: size + 'px', height: size + 'px' } });
  img.addEventListener('error', () => img.replaceWith(ini));
  return img;
}
