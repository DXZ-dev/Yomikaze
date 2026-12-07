import { extensionPanel } from './extensions.js';
import { state, readerPrefs, saveReaderPrefs, applyTheme } from '../state.js';
import { get, put, post, del } from '../api.js';
import { h, icon, toast, confirmDialog, modal, LANGS, flag, fmtBytes, spinner } from '../ui.js';
import { savePrefs } from '../prefs.js';
import { deviceUsage, listDevice, removeChapter } from '../offline.js';
import { browserNotifyEnabled, setBrowserNotify } from '../notify.js';
import { logout } from '../app.js';
import { PERMS, permStatus, BLOCKED_HELP } from '../permissions.js';

const section = (title, ...kids) => h('section', { class: 'card stack' }, h('h2', { style: { margin: 0 } }, title), ...kids);

const row = (label, hint, ctl) => h('div', { class: 'srow' },
  h('div', { class: 'slabel' }, h('b', null, label), hint && h('div', { class: 'muted small' }, hint)), h('div', { class: 'sctl' }, ctl));
const sel = (opts, cur, onChange) => h('select', { onChange: (e) => onChange(e.target.value) }, opts.map(([v, l]) => h('option', { value: String(v), selected: String(cur) === String(v) }, l)));
const toggle = (checked, onChange) => h('label', { class: 'switch' }, h('input', { type: 'checkbox', checked: !!checked, onChange: (e) => onChange(e.target.checked, e.target) }));

export async function view(box) {
  const offline = state.offlineMode || state.serverDown;
  const wrap = h('div', { class: 'stack settings-page' });
  const secs = [];
  const section = (id, title, ...kids) => {
    secs.push([id, title]);
    // cada bloque es plegable; se recuerda cuáles dejaste abiertos (por defecto solo «Cuenta»)
    const saved = JSON.parse(localStorage.getItem('ykSetOpen') || '{"cuenta":true}');
    const d = h('details', { class: 'card acc', id: 'set-' + id }, h('summary', null, title), h('div', { class: 'acc-body' }, ...kids));
    if (saved[id]) d.open = true;
    d.addEventListener('toggle', () => { const o = JSON.parse(localStorage.getItem('ykSetOpen') || '{"cuenta":true}'); o[id] = d.open; localStorage.setItem('ykSetOpen', JSON.stringify(o)); });
    return d;
  };
  const nav = h('div', { class: 'pills setnav' });
  box.append(h('h1', null, 'Ajustes'), nav, wrap);
  const rp = readerPrefs();
  const saveRp = (k, v) => { rp[k] = v; saveReaderPrefs(rp); };

  // ----- account -----
  wrap.append(section('cuenta', 'Cuenta',
    h('div', { class: 'row between wrap' },
      h('div', null, h('b', null, state.user.username), h('span', { class: 'badge dim', style: { marginLeft: '8px' } }, state.user.role === 'admin' ? 'administrador' : 'usuario')),
      h('div', { class: 'row' },
        !offline && h('button', { class: 'btn', onClick: changePassword }, icon('lock'), 'Cambiar contraseña'),
        h('button', { class: 'btn danger', onClick: logout }, 'Cerrar sesión'))),
    !offline && h('div', { class: 'row between wrap' },
      h('div', null, h('b', null, 'Correo: '), state.user.email || 'sin correo', ' ',
        state.user.email && h('span', { class: 'badge ' + (state.user.verified ? 'ok' : 'adult') }, state.user.verified ? 'verificado' : 'sin verificar')),
      h('button', { class: 'btn', onClick: changeEmail }, state.user.email ? 'Cambiar correo' : 'Añadir correo')),
    h('p', { class: 'muted small', style: { margin: 0 } }, 'Tu progreso, biblioteca, estados de lectura y avisos pertenecen a tu cuenta: los conservas en cualquier dispositivo.')));

  // ----- appearance -----
  const ACCENTS = [['', 'Violeta'], ['#2dd4bf', 'Turquesa'], ['#f472b6', 'Rosa'], ['#fb923c', 'Naranja'], ['#60a5fa', 'Azul'], ['#4ade80', 'Verde']];
  const swatches = h('div', { class: 'swatches' });
  const drawSw = () => swatches.replaceChildren(...ACCENTS.map(([c, n]) => h('button', {
    class: 'swatch' + ((localStorage.getItem('mangaku.accent') || '') === c ? ' on' : ''), title: n, 'aria-label': n,
    style: { background: c || '#8b7cff' }, onClick: () => { c ? localStorage.setItem('mangaku.accent', c) : localStorage.removeItem('mangaku.accent'); applyTheme(); drawSw(); },
  })));
  drawSw();
  wrap.append(section('apariencia', 'Apariencia',
    row('Tema', null, sel([['system', 'Del sistema'], ['dark', 'Oscuro'], ['light', 'Claro']], state.prefs.theme || 'system', (v) => {
      localStorage.setItem('mangaku.theme', v); state.prefs = { ...state.prefs, theme: v }; applyTheme(); if (!offline) savePrefs({ theme: v }).catch(() => {});
    })),
    row('Color de acento', null, swatches),
    row('Tamaño de las portadas', 'En biblioteca y explorar.', sel([['compact', 'Compactas'], ['normal', 'Normales'], ['large', 'Grandes']], localStorage.getItem('mangaku.grid') || 'normal', (v) => { localStorage.setItem('mangaku.grid', v); applyTheme(); }))));

  // ----- reader -----
  const zoomVal = h('span', { class: 'muted small' }, Math.round((rp.zoom || 1) * 100) + '%');
  const slider = (key, min, max, step, unit, scale = 1) => {
    const out = h('span', { class: 'muted small', style: { minWidth: '44px', textAlign: 'right' } }, Math.round(rp[key] * scale) + unit);
    return h('div', { class: 'row', style: { gap: '10px', minWidth: '200px' } },
      h('input', { type: 'range', min, max, step, value: rp[key] * scale, style: { flex: 1 }, onInput: (e) => { const v = Number(e.target.value) / scale; saveRp(key, v); out.textContent = Math.round(v * scale) + unit; } }), out);
  };
  wrap.append(section('lector', 'Lector',
    h('p', { class: 'muted small', style: { margin: 0 } }, 'Estos ajustes se guardan en este dispositivo y se pueden cambiar también dentro del lector.'),
    row('Modo de lectura', 'Webtoon vertical: desliza con la rueda o el dedo; las páginas se centran solas.', sel([['webtoon', 'Webtoon vertical'], ['paged', 'Página a página']], rp.mode, (v) => saveRp('mode', v))),
    row('Dirección (página a página)', null, sel([['rtl', 'Derecha → izquierda (manga)'], ['ltr', 'Izquierda → derecha']], rp.dir, (v) => saveRp('dir', v))),
    row('Ajuste de imagen (página a página)', null, sel([['screen', 'Pantalla'], ['width', 'Ancho'], ['orig', 'Original']], rp.fit, (v) => saveRp('fit', v))),
    row('Ancho de columna (webtoon)', null, sel([['600', 'Estrecho'], ['900', 'Medio'], ['1400', 'Ancho'], ['100%', 'Completo']], rp.wide, (v) => saveRp('wide', v))),
    row('Zoom inicial del manga', 'Los botones + y − del lector lo cambian al vuelo.', slider('zoom', 50, 300, 5, '%', 100)),
    row('Autodesplazamiento', 'Velocidad al activarlo con la tecla A.', sel([[1, 'Lento'], [2, 'Normal'], [3, 'Rápido']], rp.scroll || 2, (v) => saveRp('scrollSpeed', Number(v)))),
    row('Fondo', null, sel([['#000000', 'Negro'], ['#1a1b22', 'Gris oscuro'], ['#f4f1ea', 'Papel'], ['#ffffff', 'Blanco']], rp.bg, (v) => saveRp('bg', v))),
    row('Brillo', null, slider('bright', 30, 100, 5, '%')),
    row('Filtro cálido (luz nocturna)', null, slider('warm', 0, 100, 5, '%')),
    row('Pasar al siguiente capítulo solo', 'Al terminar, cuenta atrás de 5 s; cancelas desplazándote.', toggle(rp.autoNext, (v) => saveRp('autoNext', v))),
    row('Mantener la pantalla encendida', 'Mientras lees.', toggle(rp.wake, (v) => saveRp('wake', v)))));

  // ----- language & adult (server-side prefs) -----
  if (!offline) {
    const langs = new Set(state.prefs.languages || ['en']);
    const chips = h('div', { class: 'row wrap' });
    const drawLangs = () => chips.replaceChildren(...LANGS.map(([code, name]) =>
      h('button', {
        class: 'chip ' + (langs.has(code) ? 'active' : ''),
        onClick: async () => {
          if (langs.has(code)) { if (langs.size === 1) { toast('Debe quedar al menos un idioma'); return; } langs.delete(code); } else langs.add(code);
          drawLangs();
          try { await savePrefs({ languages: [...langs] }); } catch (e) { toast(e.message, 'error'); }
        },
      }, flag(code), ' ', name)));
    drawLangs();
    const adult = toggle(state.prefs.adultEnabled, async (on, el) => {
      if (on && !await confirmDialog('Confirmo que tengo 18 años o más y quiero ver contenido para adultos.', { ok: 'Soy mayor de edad', title: 'Contenido +18' })) { el.checked = false; return; }
      try { await savePrefs({ adultEnabled: on }); toast(on ? 'Zona +18 activada' : 'Zona +18 oculta', 'ok'); } catch (x) { toast(x.message, 'error'); el.checked = !on; }
    });
    wrap.append(section('idioma', 'Idioma y contenido',
      row('Idioma del contenido', 'Filtra las fuentes de Explorar. También está en la barra superior.', sel([['', 'Todos los idiomas'], ...LANGS.filter(([c]) => !['es-la', 'pt-br', 'zh-hk'].includes(c)).map(([c, n]) => [c, n.replace(/ \(.*\)$/, '')])], state.prefs.contentLang || '', async (v) => {
        const map = { es: ['es', 'es-la'], pt: ['pt-br', 'pt'], zh: ['zh', 'zh-hk'] };
        try { await savePrefs({ contentLang: v, languages: v ? (map[v] || [v]) : LANGS.map(([c]) => c) }); toast('Idioma actualizado', 'ok'); } catch (e) { toast(e.message, 'error'); }
      })),
      h('div', null, h('b', null, 'Idiomas de los capítulos'), h('p', { class: 'muted small', style: { margin: '2px 0 8px' } }, 'Se aplican a fuentes con varios idiomas, como MangaDex.'), chips),
      row('Mostrar contenido +18', 'Aparece en una zona separada y no se mezcla con el resto. Desactivado, queda oculto en todas partes.', adult)));

    // ----- library defaults -----
    wrap.append(section('biblioteca', 'Biblioteca y avisos',
      row('Ordenar la biblioteca por', null, sel([['recent', 'Última lectura'], ['title', 'Título'], ['unread', 'Sin leer'], ['progress', 'Progreso'], ['source', 'Fuente']], localStorage.getItem('mangaku.sort') || 'recent', (v) => localStorage.setItem('mangaku.sort', v))),
      row('Avisar de capítulos nuevos', 'Valor inicial al añadir un manga. Se cambia por título en su ficha.', toggle(state.prefs.defaultNotify !== false, (v) => savePrefs({ defaultNotify: v }).catch((e) => toast(e.message, 'error')))),
      state.user.role === 'admin' && row('Descargar capítulos nuevos automáticamente', 'Se guardan en el servidor para leer sin conexión.', toggle(!!state.prefs.defaultAutoDownload, (v) => savePrefs({ defaultAutoDownload: v }).catch((e) => toast(e.message, 'error')))),
      state.user.role === 'admin' && row('Descarga inteligente: capítulos por delante', 'Al terminar un capítulo, el servidor baja los siguientes para que siempre tengas lectura lista.',
        sel([[0, 'Desactivada'], [1, '1 capítulo'], [2, '2 capítulos'], [3, '3 capítulos'], [5, '5 capítulos'], [10, '10 capítulos']], state.prefs.smartAhead || 0, (v) => savePrefs({ smartAhead: Number(v) }).catch((e) => toast(e.message, 'error')))),
      state.user.role === 'admin' && row('Descarga inteligente: limpiar lo leído', 'Borra del servidor los capítulos ya leídos (se conserva el último) para ahorrar espacio.', toggle(!!state.prefs.smartClean, (v) => savePrefs({ smartClean: v }).catch((e) => toast(e.message, 'error')))),
      row('Avisos del navegador', 'Un aviso del sistema cuando llegan capítulos nuevos con Yomikaze abierto.', toggle(browserNotifyEnabled(), async (v, el) => { el.checked = await setBrowserNotify(v); })),
      state.user.verified && row('Avisos por correo', 'Un solo resumen por correo cuando haya capítulos nuevos en tu biblioteca (no incluye +18).', toggle(!!state.mailNotify, async (v, el) => { try { await put('/me/mailnotify', { on: v }); state.mailNotify = v; toast(v ? 'Te avisaremos por correo' : 'Avisos por correo desactivados', 'ok'); } catch (e) { el.checked = !v; toast(e.message, 'error'); } })),
      h('div', { class: 'row wrap' },
        h('a', { class: 'btn', href: '#/notifications' }, icon('bell'), 'Ver notificaciones'),
        h('button', { class: 'btn', onClick: async () => { try { await post('/library/refresh'); toast('Buscando capítulos nuevos en tu biblioteca…'); } catch (e) { toast(e.message, 'error'); } } }, icon('refresh'), 'Buscar capítulos nuevos ahora'))));
  }

  // ----- permissions -----
  const permBox = h('div', { class: 'stack' });
  const paintPerms = async () => {
    const st = await permStatus();
    const label = { granted: 'Concedido', default: 'Sin decidir', denied: 'Bloqueado', unsupported: 'No disponible' };
    permBox.replaceChildren(...PERMS.map((p) => {
      const v = st[p.key];
      return row(p.title, p.why + (v === 'denied' ? ' ' + BLOCKED_HELP : ''), h('div', { class: 'row', style: { gap: '8px' } },
        h('span', { class: 'badge ' + (v === 'granted' ? 'ok' : v === 'denied' ? 'adult' : 'dim') }, p.key === 'install' && v === 'unsupported' ? 'Desde el navegador' : label[v]),
        (v === 'default' || p.key === 'install' && v === 'unsupported') && h('button', { class: 'btn sm primary', onClick: async () => { try { await p.ask(); } catch (e) { toast(e.message, 'error'); } paintPerms(); } }, p.key === 'install' ? (v === 'default' ? 'Instalar' : 'Ver pasos') : 'Permitir')));
    }));
  };
  paintPerms();
  window.addEventListener('mangaku-perm', paintPerms);
  wrap.append(section('permisos', 'Permisos del navegador', permBox));

  // ----- data -----
  const devBox = h('div', { class: 'muted small' }, 'Calculando…');
  const paintUsage = () => deviceUsage().then((u) => { devBox.textContent = `${u.chapters} capítulo(s) guardados en este dispositivo · ${fmtBytes(u.bytes)}${u.quota ? ' (cuota del navegador: ' + fmtBytes(u.quota) + ')' : ''}`; }).catch(() => { devBox.textContent = 'No disponible'; });
  paintUsage();
  const fileIn = h('input', { type: 'file', accept: 'application/json,.json', hidden: true, onChange: async (e) => {
    const f = e.target.files[0]; if (!f) return;
    try { const r = await post('/import', JSON.parse(await f.text())); toast(`Importado: ${r.added} manga(s), ${r.progressRestored} capítulo(s) de progreso${r.skipped ? ', ' + r.skipped + ' omitido(s)' : ''}`, 'ok', 6000); } catch (x) { toast(x.message || 'Archivo no válido', 'error'); }
    e.target.value = '';
  } });
  wrap.append(section('datos', 'Datos y almacenamiento',
    devBox,
    h('div', { class: 'row wrap' },
      h('button', { class: 'btn danger', onClick: async () => {
        if (!await confirmDialog('Se borrarán los capítulos guardados en este dispositivo (no los del servidor).', { ok: 'Borrar', danger: true, title: 'Liberar espacio' })) return;
        try { for (const g of await listDevice()) for (const c of g.chapters) await removeChapter(c.id); toast('Almacenamiento del dispositivo liberado', 'ok'); paintUsage(); } catch (e) { toast(e.message, 'error'); }
      } }, icon('trash'), 'Borrar descargas del dispositivo'),
      !offline && h('a', { class: 'btn', href: '/api/export', download: 'mangaku-backup.json' }, icon('download'), 'Exportar mi biblioteca y progreso'),
      !offline && h('button', { class: 'btn', onClick: () => fileIn.click() }, 'Importar copia'), fileIn),
    !offline && h('div', { class: 'muted small' }, 'Catálogo OPDS para apps lectoras (Mihon, KOReader, Moon+…): ', h('code', null, location.origin + '/opds'), ' con tu usuario y contraseña.')));

  // ----- shortcuts -----
  const keys = [['+ / − / 0', 'Zoom del manga: acercar, alejar, tamaño original'], ['Rueda · ↑ ↓', 'Desplazarse suavemente'], ['Espacio · Re Pág', 'Bajar una pantalla'], ['← →', 'Página anterior / siguiente'],
    ['F', 'Pantalla completa'], ['A', 'Autodesplazamiento (webtoon)'], ['Esc', 'Cerrar paneles o volver']];
  wrap.append(section('atajos', 'Atajos del lector', h('div', { class: 'keys' }, keys.map(([k, d]) => h('div', { class: 'krow' }, h('kbd', null, k), h('span', { class: 'muted' }, d))))));

  // ----- admin -----
  if (!offline && state.user.role === 'admin') {
    const adminBox = h('div', { class: 'stack' }, spinner());
    wrap.append(section('servidor', 'Servidor (administrador)', adminBox));
    loadAdmin(adminBox);
  }
  wrap.append(h('p', { class: 'muted small' }, 'Yomikaze ' + (state.version || '')));
  nav.replaceChildren(...secs.map(([id, t]) => h('button', { class: 'chip', onClick: () => { const d = document.getElementById('set-' + id); if (d) { d.open = true; d.scrollIntoView({ behavior: 'smooth', block: 'start' }); } } }, t)),
    h('span', { class: 'acc-tools' },
      h('button', { class: 'chip', onClick: () => wrap.querySelectorAll('details.acc').forEach((d) => { d.open = true; }) }, 'Abrir todo'),
      h('button', { class: 'chip', onClick: () => wrap.querySelectorAll('details.acc').forEach((d) => { d.open = false; }) }, 'Cerrar todo')));
}

async function changeEmail() {
  const em = h('input', { type: 'email', autocomplete: 'email', maxLength: 200, placeholder: 'nuevo@correo.com' });
  const pw = h('input', { type: 'password', autocomplete: 'current-password' });
  const r = await modal({
    title: 'Cambiar correo',
    body: h('div', { class: 'stack' }, h('p', { class: 'muted small' }, 'Te enviaremos un enlace al correo nuevo; el cambio se aplica al abrirlo.'),
      h('label', { class: 'field' }, h('span', null, 'Correo nuevo'), em), h('label', { class: 'field' }, h('span', null, 'Contraseña actual'), pw)),
    actions: [{ label: 'Cancelar', value: false, class: 'ghost' }, { label: 'Enviar enlace', value: true, class: 'primary' }],
  });
  if (!r) return;
  try { const res = await post('/me/email', { email: em.value, password: pw.value }); toast('Enlace enviado a ' + (res.sentTo || em.value) + '. Ábrelo para confirmar.', 'ok'); } catch (e) { toast(e.message, 'error'); }
}

async function changePassword() {
  const cur = h('input', { type: 'password', autocomplete: 'current-password' });
  const nw = h('input', { type: 'password', autocomplete: 'new-password', minLength: 8 });
  const r = await modal({
    title: 'Cambiar contraseña',
    body: h('div', { class: 'stack' }, h('label', { class: 'field' }, h('span', null, 'Contraseña actual'), cur), h('label', { class: 'field' }, h('span', null, 'Nueva contraseña (mín. 8)'), nw)),
    actions: [{ label: 'Cancelar', value: false, class: 'ghost' }, { label: 'Guardar', value: true, class: 'primary' }],
  });
  if (!r) return;
  try { await put('/me/password', { current: cur.value, next: nw.value }); toast('Contraseña actualizada', 'ok'); } catch (e) { toast(e.message, 'error'); }
}

async function loadAdmin(box) {
  try {
    const [info, users] = await Promise.all([get('/admin/info'), get('/users')]);
    const usersTbl = h('table', { class: 'users' },
      h('tr', null, h('th', null, 'Usuario'), h('th', null, 'Rol'), h('th')),
      users.users.map((u) => h('tr', null, h('td', null, u.username), h('td', null, u.role === 'pending' ? 'Pendiente' : u.role),
        h('td', null, u.role === 'pending' && h('button', {
          class: 'btn sm', onClick: async (event) => {
            const button = event.currentTarget;
            button.disabled = true;
            try {
              await post('/users/' + u.id + '/approve', {});
              toast('Cuenta aprobada', 'ok');
              loadAdmin(box);
            } catch (e) {
              toast(e.message, 'error');
              button.disabled = false;
            }
          },
        }, 'Aprobar'), u.id !== state.user.id && h('button', {
          class: 'btn sm danger icon-only', onClick: async () => {
            if (!await confirmDialog(`¿Eliminar al usuario "${u.username}" y sus datos de lectura?`, { ok: 'Eliminar', danger: true })) return;
            try { await del('/users/' + u.id); loadAdmin(box); } catch (e) { toast(e.message, 'error'); }
          },
        }, icon('trash'))))));
    const bk = await get('/backups').catch(() => ({ backups: [] }));
    const backupBox = h('div', { class: 'stack' }, h('b', null, 'Copias de la base de datos'),
      h('div', { class: 'muted small' }, bk.backups.length ? `Automáticas cada día (se guardan ${7}). Última: ${new Date(bk.backups[0].at * 1000).toLocaleString()} · ${fmtBytes(bk.backups[0].size)} · carpeta data/backups` : 'Todavía no hay copias; se crean solas cada día.'),
      h('button', { class: 'btn', onClick: async () => { try { await post('/backups'); toast('Copia creada', 'ok'); loadAdmin(box); } catch (e) { toast(e.message, 'error'); } } }, icon('download'), 'Crear copia ahora'));
    box.replaceChildren(
      h('div', { class: 'small muted' },
        `Versión ${info.version} · Descargas: ${fmtBytes(info.downloadBytes)} · Caché de imágenes: ${fmtBytes(info.cacheBytes)} / ${info.cacheMaxMB} MB`,
        info.libraryDir && h('div', null, 'Biblioteca local: ', h('code', null, info.libraryDir))),
      extensionPanel(info.sources),
      h('div', null, h('b', null, 'Usuarios'), usersTbl),
      backupBox,
      h('button', { class: 'btn', onClick: addUser }, icon('plus'), 'Añadir usuario'),
      h('button', { class: 'btn', onClick: async () => { try { await post('/library/refresh'); toast('Buscando capítulos nuevos…'); } catch (e) { toast(e.message, 'error'); } } }, icon('refresh'), 'Buscar capítulos nuevos ahora'));
    async function addUser() {
      const u = h('input', { type: 'text', autocomplete: 'off' });
      const p = h('input', { type: 'password', autocomplete: 'new-password' });
      const role = h('select', null, h('option', { value: 'user' }, 'Usuario'), h('option', { value: 'admin' }, 'Administrador'));
      const r = await modal({
        title: 'Nuevo usuario',
        body: h('div', { class: 'stack' }, h('label', { class: 'field' }, h('span', null, 'Usuario'), u), h('label', { class: 'field' }, h('span', null, 'Contraseña (mín. 8)'), p), h('label', { class: 'field' }, h('span', null, 'Rol'), role)),
        actions: [{ label: 'Cancelar', value: false, class: 'ghost' }, { label: 'Crear', value: true, class: 'primary' }],
      });
      if (!r) return;
      try { await post('/users', { username: u.value, password: p.value, role: role.value }); toast('Usuario creado', 'ok'); loadAdmin(box); } catch (e) { toast(e.message, 'error'); }
    }
  } catch (e) { box.replaceChildren(h('p', { class: 'error' }, e.message)); }
}
