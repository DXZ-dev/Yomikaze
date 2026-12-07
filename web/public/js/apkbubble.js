import { h } from './ui.js';

const KEY = 'yomikaze.apkBubble';

export async function initApkBubble(host) {
  let until = 0;
  try { until = Number(localStorage.getItem(KEY) || 0); } catch { /* sin almacenamiento */ }
  if (until > Date.now()) return;
  let release;
  try {
    const response = await fetch('/api/app/version', { cache: 'no-store' });
    if (!response.ok) return;
    release = await response.json();
  } catch { return; }
  if (!release.available || !host.isConnected) return;
  const bubble = h('aside', { class: 'apk-bubble', 'aria-label': 'App de Android disponible' },
    h('img', { src: '/icons/yk-icon.svg', alt: '', width: '40', height: '40' }),
    h('div', null, h('b', null, 'Yomikaze para Android'), h('span', null, 'APK disponible · v' + release.versionName)),
    h('a', { class: 'apk-go', href: '/get' }, 'Descargar'),
    h('button', { type: 'button', class: 'apk-x', 'aria-label': 'Cerrar aviso', onClick: () => {
      try { localStorage.setItem(KEY, String(Date.now() + 7 * 864e5)); } catch { /* sin almacenamiento */ }
      bubble.classList.add('out');
      setTimeout(() => bubble.remove(), 250);
    } }, '×'));
  host.replaceChildren(bubble);
}
