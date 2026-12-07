import { h, modal } from './ui.js';

const STEPS = [
  ['👋', '¡Bienvenido a Yomikaze!', 'Tu biblioteca personal de manga, manhwa y manhua. Lee en el navegador o encuentra la app de Android en Mi cuenta → App de Android (APK).'],
  ['📱', 'App de Android', 'Después de iniciar sesión puedes abrir la descarga desde el aviso flotante o desde Mi cuenta. En la página de descarga encontrarás la versión y los pasos para instalarla.', '/get'],
  ['🔎', 'Explora y encuentra', 'En «Explorar» elige «Servidor» (lo ya descargado, primero), «Todos» o una fuente concreta. La búsqueda perdona tildes y errores: «onepiece» encuentra «One Piece». Usa los filtros de género, estado y zona.'],
  ['⭐', 'Arma tu biblioteca', 'Abre una obra y pulsa «Añadir a biblioteca». Organízala en estantes (Leyendo, Por leer, En pausa…) y colecciones propias. Los capítulos nuevos te llegan como aviso.'],
  ['📖', 'Lee a tu manera', 'Modo vertical continuo (el siguiente capítulo se carga solo, sin cortes) o página a página. Toca el centro para ver los controles, pellizca para hacer zoom y ajusta brillo y dirección por obra. En la app, desliza por el borde izquierdo para el brillo.'],
  ['⬇️', 'Descarga y lee sin conexión', 'Descarga capítulos al teléfono y sigue leyendo sin internet. Las «descargas inteligentes» mantienen los próximos capítulos listos y borran los ya leídos.'],
  ['🔒', 'Tu cuenta y tu espacio', 'Tu progreso, estantes y ajustes son solo tuyos y se sincronizan entre web y app. El contenido +18 está oculto hasta que lo actives en Ajustes → Idioma y contenido.'],
];

/** Guía de bienvenida (se muestra una vez; se puede reabrir desde el menú de la cuenta → «Guía de uso»). */
export async function showGuide() {
  let i = 0;
  const box = h('div', { class: 'stack guide', style: 'min-width:min(86vw,380px);text-align:center' });
  const draw = () => {
    const [ic, t, d, link] = STEPS[i];
    box.replaceChildren(
      h('div', { style: 'font-size:3rem;line-height:1' }, ic), h('h3', { style: 'margin:6px 0' }, t), h('p', { class: 'muted', style: 'margin:0' }, d),
      ...(link ? [h('a', { class: 'btn primary sm', href: link }, 'Ver descarga de Android')] : []),
      h('div', { style: 'display:flex;gap:6px;justify-content:center;margin-top:10px' }, STEPS.map((_, k) => h('span', { style: `width:8px;height:8px;border-radius:50%;background:${k === i ? 'var(--accent)' : 'var(--border)'}` }))));
  };
  draw();
  for (;;) {
    const last = i === STEPS.length - 1;
    const actions = [{ label: 'Saltar', value: 'skip', class: 'ghost' }];
    if (i > 0) actions.push({ label: 'Atrás', value: 'back' });
    actions.push({ label: last ? '¡Empezar!' : 'Siguiente', value: 'next', class: 'primary' });
    const r = await modal({ title: `Guía rápida · ${i + 1}/${STEPS.length}`, body: box, actions });
    if (r === 'next') { if (last) break; i++; draw(); } else if (r === 'back') { i--; draw(); } else break;
  }
  localStorage.setItem('ykGuideSeen', '1');
}

export function maybeShowGuide() {
  if (!localStorage.getItem('ykGuideSeen')) setTimeout(() => showGuide(), 800);
}
