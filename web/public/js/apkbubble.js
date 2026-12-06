// Burbuja flotante (solo en ordenador): avisa de que la app de Android ya está disponible.
const KEY = 'yomikaze.apkBubble';
const mobile = /Android|iPhone|iPad|iPod|Mobile/i.test(navigator.userAgent);

export async function initApkBubble() {
  if (mobile) return;
  let until = 0;
  try { until = Number(localStorage.getItem(KEY) || 0); } catch { /* sin almacenamiento */ }
  if (until > Date.now()) return;
  let v;
  try { v = await (await fetch('/api/app/version', { cache: 'no-store' })).json(); } catch { return; }
  if (!v || !v.available) return;
  const el = document.createElement('aside');
  el.className = 'apk-bubble';
  el.setAttribute('role', 'complementary');
  el.setAttribute('aria-label', 'App de Android disponible');
  el.innerHTML = '<img src="/icons/yk-icon.svg" alt="" width="40" height="40"><div><b>Yomikaze para Android</b><span>Ya está disponible la app · v' + String(v.versionName).replace(/[<>&]/g, '') + '</span></div>' +
    '<a class="apk-go" href="/get">Descargar</a><button type="button" class="apk-x" aria-label="Cerrar aviso">×</button>';
  el.querySelector('.apk-x').addEventListener('click', () => {
    try { localStorage.setItem(KEY, String(Date.now() + 7 * 864e5)); } catch { /* ignorar */ }
    el.classList.add('out'); setTimeout(() => el.remove(), 250);
  });
  setTimeout(() => document.body.append(el), 1200);
}
