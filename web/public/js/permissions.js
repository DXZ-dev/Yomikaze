// Browser permissions Yomikaze can use, with a friendly one-time prompt.
import { h, icon, modal, toast } from './ui.js';
import { setBrowserNotify } from './notify.js';

const DISMISS = 'mangaku.permAsked';
let installEvt = null;
let installedHere = false;
window.addEventListener('beforeinstallprompt', (e) => { e.preventDefault(); installEvt = e; window.dispatchEvent(new Event('mangaku-perm')); });
window.addEventListener('appinstalled', () => { installedHere = true; installEvt = null; window.dispatchEvent(new Event('mangaku-perm')); });

const standalone = () => installedHere || matchMedia('(display-mode: standalone)').matches || navigator.standalone;

/** Current state of each permission: granted | default | denied | unsupported. */
export async function permStatus() {
  const out = {};
  out.notifications = 'Notification' in window ? (Notification.permission === 'default' ? 'default' : Notification.permission) : 'unsupported';
  if (navigator.storage && navigator.storage.persisted) out.storage = (await navigator.storage.persisted()) ? 'granted' : 'default';
  else out.storage = 'unsupported';
  out.install = standalone() ? 'granted' : installEvt ? 'default' : 'unsupported';
  return out;
}

export async function askNotifications() {
  const ok = await setBrowserNotify(true);
  window.dispatchEvent(new Event('mangaku-perm'));
  return ok;
}

export async function askStorage() {
  if (!navigator.storage || !navigator.storage.persist) return false;
  const ok = await navigator.storage.persist();
  window.dispatchEvent(new Event('mangaku-perm'));
  if (!ok) toast('El navegador decidió no proteger el almacenamiento (suele aprobarse al instalar la app o usarla a menudo).');
  return ok;
}

export async function askInstall() {
  if (!installEvt) return false;
  const request = installEvt;
  installEvt = null;
  try {
    await request.prompt();
    const result = await request.userChoice;
    installedHere = result.outcome === 'accepted';
    return installedHere;
  } finally {
    window.dispatchEvent(new Event('mangaku-perm'));
  }
}

export async function installYomikaze() {
  if (standalone()) return true;
  if (installEvt) {
    try { return await askInstall(); } catch { /* Show the browser steps if the prompt fails. */ }
  }
  const ios = /iPad|iPhone|iPod/.test(navigator.userAgent) ||
    (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);
  const text = ios
    ? 'En Safari, abre Compartir y toca «Añadir a pantalla de inicio». Si aparece «Abrir como app web», actívalo y toca «Añadir».'
    : window.isSecureContext
      ? 'Abre el menú del navegador y busca «Instalar Yomikaze» o «Añadir a pantalla de inicio».'
      : 'Con esta dirección HTTP, el navegador puede ofrecer un acceso directo. Abre el menú y busca «Añadir a pantalla de inicio» o «Crear acceso directo». La instalación completa requiere una dirección HTTPS.';
  await modal({ title: 'Yomikaze en tu dispositivo', body: h('p', null, text),
    actions: [{ label: 'Entendido', value: true, class: 'primary' }] });
  return false;
}

export function suggestInstall(userID) {
  const key = 'megumikun.installSeen.' + userID;
  if (standalone() || localStorage.getItem(key) || document.querySelector('.install-suggestion')) return false;
  document.querySelector('.permbar')?.remove();
  const events = new AbortController();
  const install = h('button', { class: 'btn primary', onClick: async () => {
    install.disabled = true;
    try {
      if (await installYomikaze()) close(true);
    } finally {
      install.disabled = false;
    }
  } }, installEvt ? 'Instalar' : 'Cómo instalar');
  const card = h('aside', { class: 'permbar install-suggestion', 'aria-label': 'Instalar Yomikaze' },
    h('div', { class: 'permhead' }, h('img', { src: '/icons/yk-icon.svg', width: 28, height: 28, alt: '' }),
      h('strong', null, 'Instala Yomikaze')),
    h('div', { class: 'muted' }, 'Abre tu biblioteca desde el icono de Yomikaze en tu dispositivo.'),
    h('div', { class: 'row wrap' }, install,
      h('button', { class: 'btn ghost', onClick: () => close(true) }, 'Ahora no')));
  function close(remember) {
    if (remember) localStorage.setItem(key, '1');
    events.abort();
    if (!card.isConnected) return;
    card.remove();
    if (remember) maybeAskPermissions();
  }
  window.addEventListener('mangaku-perm', () => {
    if (standalone()) close(true);
    else install.textContent = installEvt ? 'Instalar' : 'Cómo instalar';
  }, { signal: events.signal });
  document.addEventListener('mangaku:unauth', () => close(false), { signal: events.signal });
  document.body.append(card);
  return true;
}

export const PERMS = [
  { key: 'notifications', icon: 'bell', title: 'Avisos de capítulos nuevos', why: 'Te avisa cuando sale un capítulo de tu biblioteca.', ask: askNotifications },
  { key: 'storage', icon: 'download', title: 'Almacenamiento protegido', why: 'Evita que el navegador borre tus capítulos descargados en el dispositivo.', ask: askStorage },
  { key: 'install', icon: 'plus', title: 'Instalar como aplicación', why: 'Abre tu biblioteca desde el icono de Yomikaze.', ask: installYomikaze },
];

export const BLOCKED_HELP = 'Está bloqueado: pulsa el candado junto a la dirección del navegador → Permisos del sitio → permite el permiso y recarga.';

/** Shows a one-time card offering the permissions that are still undecided. */
export async function maybeAskPermissions() {
  if (localStorage.getItem(DISMISS)) return;
  setTimeout(async () => {
    const st = await permStatus();
    const todo = PERMS.filter((p) => p.key !== 'install' && st[p.key] === 'default');
    if (!todo.length || document.querySelector('.permbar')) return;
    const bar = h('div', { class: 'permbar', role: 'dialog', 'aria-label': 'Permisos recomendados' },
      h('div', { class: 'permhead' }, icon('bell'), h('b', null, 'Mejora tu experiencia')),
      h('ul', null, todo.map((p) => h('li', null, h('b', null, p.title), h('span', { class: 'muted small' }, ' — ' + p.why)))),
      h('div', { class: 'row wrap' },
        h('button', { class: 'btn primary', onClick: async () => {
          localStorage.setItem(DISMISS, '1');
          for (const p of todo) { try { await p.ask(); } catch { /* ignore */ } }
          bar.remove();
        } }, 'Permitir'),
        h('button', { class: 'btn ghost', onClick: () => { localStorage.setItem(DISMISS, '1'); bar.remove(); } }, 'Ahora no')));
    document.body.append(bar);
  }, 2500);
}
