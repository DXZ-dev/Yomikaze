import { get } from './api.js';
import { state } from './state.js';
import { h } from './ui.js';

const KEY = 'mangaku.notifyBrowser';
let badgeEl = null;
let last = null; // last known number of unread notifications
let timer = 0;

export const browserNotifyEnabled = () => localStorage.getItem(KEY) === '1' && 'Notification' in window && Notification.permission === 'granted';

export async function setBrowserNotify(on) {
  if (!on) { localStorage.setItem(KEY, '0'); return false; }
  if (!('Notification' in window)) { alert('Este navegador no admite avisos del sistema.'); return false; }
  let perm = Notification.permission;
  if (perm === 'default') perm = await Notification.requestPermission();
  if (perm !== 'granted') { alert('Los avisos están bloqueados. Actívalos en los permisos del sitio de tu navegador.'); return false; }
  localStorage.setItem(KEY, '1');
  return true;
}

export function bellBadge() {
  badgeEl = h('span', { class: 'bell-badge hidden', 'aria-live': 'polite' });
  return badgeEl;
}

function paint(n) {
  if (badgeEl) { badgeEl.textContent = n > 99 ? '99+' : String(n); badgeEl.classList.toggle('hidden', !n); }
  document.title = (n ? `(${n}) ` : '') + 'Yomikaze';
}

export async function refreshBadge() {
  if (state.offlineMode || state.serverDown || !state.user) return;
  try {
    const r = await get('/notifications/count');
    const n = r.counts.new;
    paint(n);
    if (last !== null && n > last && browserNotifyEnabled()) {
      try {
        const d = await get('/notifications?state=new&limit=3');
        const top = d.items[0];
        if (top) {
          const x = new Notification(n - last > 1 ? `${n - last} novedades en tu biblioteca` : 'Capítulo nuevo', {
            body: top.title + ' — ' + (top.count > 1 ? top.count + ' capítulos nuevos' : 'capítulo ' + top.lastNumber), icon: '/icons/yk-icon-192.png', tag: 'mangaku-new',
          });
          x.onclick = () => { window.focus(); location.hash = '#/notifications'; x.close(); };
        }
      } catch { /* ignore */ }
    }
    last = n;
  } catch { /* offline or logged out */ }
}

export function startBadgePolling() {
  clearInterval(timer);
  last = null;
  refreshBadge();
  timer = setInterval(() => { if (!document.hidden) refreshBadge(); }, 60000);
  document.addEventListener('visibilitychange', () => { if (!document.hidden) refreshBadge(); });
}
