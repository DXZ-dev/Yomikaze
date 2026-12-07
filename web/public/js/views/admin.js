import { state } from '../state.js';
import { get, post, del } from '../api.js';
import { h, icon, toast, confirmDialog, modal, fmtBytes } from '../ui.js';

/** Panel de administración: pestañas de resumen, usuarios, fuentes, actividad y sistema. */
export async function view(box) {
  if (state.user?.role !== 'admin') { box.append(h('p', { class: 'error' }, 'Solo para administradores.')); return; }
  const TABS = [['resumen', 'Resumen'], ['usuarios', 'Usuarios'], ['fuentes', 'Fuentes'], ['actividad', 'Actividad'], ['sistema', 'Sistema']];
  let tab = TABS.some(([k]) => k === sessionStorage.getItem('ykAdmTab')) ? sessionStorage.getItem('ykAdmTab') : 'resumen';
  const nav = h('div', { class: 'pills adm-tabs', role: 'tablist' });
  const body = h('div', { class: 'stack' });
  box.append(h('h1', null, 'Panel de administración'), nav, body);
  const data = {};
  const when = (ts) => new Date(ts * 1000).toLocaleString();
  const fail = (e) => toast(e.message || String(e), 'error');
  const act = async (fn, okMsg) => { try { await fn(); if (okMsg) toast(okMsg, 'ok'); await reload(); } catch (e) { fail(e); } };

  async function reload() {
    try {
      const [info, users, stats, log, bk, crashes] = await Promise.all([
        get('/admin/info'), get('/users'), get('/admin/stats'), get('/admin/log').catch(() => ({ items: [] })),
        get('/backups').catch(() => ({ backups: [] })), get('/admin/crashes').catch(() => ({ items: [] })),
      ]);
      Object.assign(data, { info, users: users.users, stats, log: log.items, bk: bk.backups, crashes: crashes.items || [] });
    } catch (e) { body.replaceChildren(h('p', { class: 'error' }, e.message)); return; }
    draw();
  }

  function drawNav() {
    nav.replaceChildren(...TABS.map(([k, l]) => h('button', { class: 'chip' + (tab === k ? ' active' : ''), role: 'tab', 'aria-selected': String(tab === k), onClick: () => { tab = k; sessionStorage.setItem('ykAdmTab', k); draw(); } }, l)));
  }
  function draw() { drawNav(); body.replaceChildren(({ resumen, usuarios, fuentes, actividad, sistema })[tab]()); }

  const tile = (k, v, sub, tone) => h('div', { class: 'card adm-tile' + (tone ? ' ' + tone : '') }, h('div', { class: 'muted small' }, k), h('b', null, String(v)), sub ? h('div', { class: 'muted small' }, sub) : null);

  // ---------------- resumen ----------------
  function resumen() {
    const { info, stats: st, users, bk } = data;
    const down = info.sources.filter((s) => s.status === 'down').length;
    const unverified = users.filter((u) => u.role !== 'pending' && !u.verified).length;
    const pending = users.filter((u) => u.role === 'pending').length;
    const lastBk = bk[0];
    const stale = !lastBk || Date.now() / 1000 - lastBk.at > 36 * 3600;
    const alerts = [
      pending && ['Solicitudes pendientes', `${pending} cuenta(s) esperan aprobación`, 'usuarios'],
      unverified && ['Correos sin verificar', `${unverified} usuario(s) no han verificado su correo`, 'usuarios'],
      down && ['Fuentes caídas', `${down} fuente(s) ocultas de Explorar mientras se reintenta la conexión`, 'fuentes'],
      stale && ['Copias de seguridad', 'No hay una copia de las últimas 36 horas', 'sistema'],
      info.diskFree < 5 * 1024 ** 3 && ['Disco casi lleno', `Quedan ${fmtBytes(info.diskFree)} libres`, 'sistema'],
    ].filter(Boolean);
    const max = Math.max(1, ...st.signupsPerDay.map((d) => d.n));
    const rank = (list) => list.length ? list.map((g) => h('div', { class: 'rank' }, h('span', { class: 'nm' }, g.name), h('span', { class: 'rbar' }, h('i', { style: { width: (g.n / (list[0].n || 1)) * 100 + '%' } })), h('b', null, g.n))) : h('p', { class: 'muted small' }, 'Sin datos todavía.');
    return h('div', { class: 'stack' },
      alerts.length ? h('section', { class: 'card stack adm-alerts' }, h('h2', { style: { margin: 0 } }, 'Requiere atención'),
        ...alerts.map(([t, d, go]) => h('div', { class: 'row between wrap' }, h('div', null, h('b', null, t), h('div', { class: 'muted small' }, d)), h('button', { class: 'btn sm', onClick: () => { tab = go; sessionStorage.setItem('ykAdmTab', go); draw(); } }, 'Ver'))))
        : h('section', { class: 'card' }, h('b', null, '✅ Todo en orden'), h('div', { class: 'muted small' }, 'Sin pendientes ni fuentes caídas.')),
      h('div', { class: 'adm-tiles' },
        tile('Usuarios', users.length, `${st.users.admin || 0} admin · ${st.users.user || 0} usuarios · ${st.users.pending || 0} pend.`),
        tile('Activos 7 días', st.active7d, `${st.sessions} con sesión abierta`),
        tile('Nuevos 7 días', st.newUsers7d),
        tile('Correo verificado', st.verified, `${st.unverified} sin verificar · ${st.noEmail} sin correo`, st.unverified + st.noEmail ? 'warn' : ''),
        tile('Obras', st.titles, `${st.titlesAdult} +18`),
        tile('Capítulos', st.chapters, `${st.readChapters} leídos`),
        tile('En bibliotecas', st.libraryItems),
        tile('Fuentes activas', `${info.sources.length - down}/${info.sources.length}`, down ? down + ' caídas' : 'todas responden', down ? 'warn' : ''),
        tile('Disco libre', fmtBytes(info.diskFree), 'de ' + fmtBytes(info.diskTotal)),
        tile('Descargas', fmtBytes(info.downloadBytes), 'caché ' + fmtBytes(info.cacheBytes)),
        tile('Versión', info.version)),
      h('div', { class: 'grid2' },
        h('section', { class: 'card stack' }, h('h2', { style: { margin: 0 } }, 'Altas (30 días)'),
          st.signupsPerDay.length ? h('div', { class: 'sbars', role: 'img', 'aria-label': 'Altas de usuarios por día' }, st.signupsPerDay.map((d) => h('div', { class: 'sbar', title: `${d.name}: ${d.n}` }, h('i', { class: 'on', style: { height: Math.max(8, (d.n / max) * 100) + '%' } })))) : h('p', { class: 'muted small' }, 'Sin altas en 30 días.')),
        h('section', { class: 'card stack' }, h('h2', { style: { margin: 0 } }, 'Fuentes con más obras'), rank(st.topSources))),
      h('div', { class: 'grid2' },
        h('section', { class: 'card stack' }, h('h2', { style: { margin: 0 } }, 'Series más leídas (30 días)'), rank(st.topSeries || [])),
        h('section', { class: 'card stack' }, h('h2', { style: { margin: 0 } }, 'Capítulos leídos por día'),
          (st.readsPerDay || []).length ? h('div', { class: 'sbars', role: 'img', 'aria-label': 'Capítulos leídos por día' }, st.readsPerDay.map((d) => h('div', { class: 'sbar', title: `${d.name}: ${d.n}` }, h('i', { class: 'on', style: { height: Math.max(6, (d.n / Math.max(1, ...st.readsPerDay.map((x) => x.n))) * 100) + '%' } })))) : h('p', { class: 'muted small' }, 'Sin lecturas recientes.'))),
      h('section', { class: 'card stack' }, h('h2', { style: { margin: 0 } }, 'Salud de las fuentes' + (st.crashes ? ` · ${st.crashes} cierre(s) inesperado(s)` : '')),
        (st.sourceHealth || []).length ? h('table', { class: 'users' }, h('tr', null, ['Fuente', 'Estado', 'Latencia', 'Fallos', 'Obras'].map((t) => h('th', null, t))),
          ...st.sourceHealth.map((f) => h('tr', null, h('td', null, f.name), h('td', null, ({ ok: '🟢 bien', slow: '🟡 lenta', down: '🔴 caída', unknown: '⚪ sin probar' })[f.status] || f.status), h('td', null, f.ms ? f.ms + ' ms' : '—'), h('td', null, String(f.fails || 0)), h('td', null, String(f.titles))))) : h('p', { class: 'muted small' }, 'Sin datos de fuentes.')),
      h('div', { class: 'row wrap' },
        h('button', { class: 'btn', onClick: () => act(() => post('/library/refresh'), 'Buscando capítulos nuevos…') }, icon('refresh'), 'Buscar capítulos nuevos'),
        h('button', { class: 'btn', onClick: reload }, 'Actualizar datos')));
  }

  // ---------------- usuarios ----------------
  const uf = { q: '', role: '', ver: '' };
  function usuarios() {
    const q = h('input', { type: 'search', placeholder: 'Buscar usuario o correo…', value: uf.q, onInput: (e) => { uf.q = e.target.value; drawRows(); } });
    const selF = (key, opts) => h('select', { onChange: (e) => { uf[key] = e.target.value; drawRows(); } }, opts.map(([v, l]) => h('option', { value: v, selected: uf[key] === v }, l)));
    const tbl = h('table', { class: 'users' });
    const count = h('span', { class: 'muted small' });
    function drawRows() {
      const f = uf.q.trim().toLowerCase();
      const list = data.users.filter((u) => (!f || u.username.toLowerCase().includes(f) || (u.email || '').toLowerCase().includes(f))
        && (!uf.role || u.role === uf.role) && (!uf.ver || (uf.ver === 'yes' ? u.verified : !u.verified)));
      count.textContent = `${list.length} de ${data.users.length}`;
      tbl.replaceChildren(h('tr', null, ['Usuario', 'Correo', 'Rol', ''].map((t) => h('th', null, t))), ...list.map(row));
    }
    function row(u) {
      const me = u.id === state.user.id;
      const a = [];
      const btn = (label, fn, cls = '', title) => h('button', { class: 'btn sm ' + cls, title, onClick: fn }, label);
      if (u.role === 'pending') a.push(btn('Aprobar', () => act(() => post('/users/' + u.id + '/approve', {}), 'Cuenta aprobada')));
      if (!u.verified && (u.email || u.protected)) a.push(btn('Verificar', () => act(() => post('/users/' + u.id + '/verify', {}), 'Correo verificado'), '', 'Marcar el correo como verificado sin esperar el enlace'));
      if (!me && !u.protected && u.role !== 'pending') a.push(btn(u.role === 'admin' ? 'Quitar admin' : 'Hacer admin', async () => {
        if (u.role !== 'admin' && !await confirmDialog(`¿Dar permisos de administrador a "${u.username}"?`, { ok: 'Hacer admin' })) return;
        act(() => post('/users/' + u.id + '/role', { role: u.role === 'admin' ? 'user' : 'admin' }), 'Rol actualizado');
      }));
      if (!me && u.role !== 'pending') a.push(btn('Cerrar sesiones', async () => {
        if (await confirmDialog(`¿Cerrar todas las sesiones de "${u.username}"?`, { ok: 'Cerrar sesiones' })) act(() => post('/users/' + u.id + '/logout', {}), 'Sesiones cerradas');
      }, '', 'Obliga a iniciar sesión de nuevo en todos sus dispositivos'));
      if (!me && !u.protected) {
        const isAdmin = u.role === 'admin';
        a.push(h('button', { class: 'btn sm danger' + (isAdmin ? '' : ' icon-only'), title: isAdmin ? 'Eliminar administrador' : 'Eliminar', onClick: async () => {
          const msg = isAdmin ? `¿Eliminar al ADMINISTRADOR "${u.username}"? Perderá el acceso al panel y se borrarán su biblioteca y sus datos de lectura. No se puede deshacer.` : `¿Eliminar a "${u.username}" y sus datos de lectura?`;
          if (await confirmDialog(msg, { ok: isAdmin ? 'Eliminar administrador' : 'Eliminar', danger: true, title: isAdmin ? 'Eliminar administrador' : undefined })) act(() => del('/users/' + u.id), 'Usuario eliminado');
        } }, icon('trash'), isAdmin ? ' Eliminar admin' : null));
      }
      return h('tr', null, h('td', null, u.username + (me ? ' (tú)' : '')),
        h('td', { class: 'muted small' }, u.email ? u.email + (u.verified ? ' ✓' : ' ✗') : '—'),
        h('td', null, u.role === 'pending' ? 'Pendiente' : u.role === 'admin' ? (u.protected ? 'Admin 🔒' : 'Admin') : 'Usuario'),
        h('td', null, h('div', { style: 'display:flex;gap:6px;justify-content:flex-end;flex-wrap:wrap' }, ...a)));
    }
    const add = h('button', { class: 'btn', onClick: async () => {
      const u = h('input', { type: 'text', placeholder: 'Usuario' }); const p = h('input', { type: 'password', placeholder: 'Contraseña (mín. 8)' });
      const role = h('select', null, h('option', { value: 'user' }, 'Usuario'), h('option', { value: 'admin' }, 'Administrador'));
      if (!await modal({ title: 'Añadir usuario', body: h('div', { class: 'stack' }, u, p, role), ok: 'Crear' })) return;
      act(() => post('/users', { username: u.value, password: p.value, role: role.value }), 'Usuario creado');
    } }, icon('plus'), 'Añadir usuario');
    const wrap = h('div', { class: 'stack' }, h('div', { class: 'row wrap' }, q, selF('role', [['', 'Todos los roles'], ['admin', 'Administradores'], ['user', 'Usuarios'], ['pending', 'Pendientes']]),
      selF('ver', [['', 'Correo: todos'], ['yes', 'Verificados'], ['no', 'Sin verificar']]), count), tbl, add);
    drawRows();
    return wrap;
  }

  // ---------------- fuentes ----------------
  const sf = { q: '', st: 'problem', kind: '', limit: 150 };
  function fuentes() {
    const dot = (s) => ({ ok: '🟢', slow: '🟡', down: '🔴' }[s] || '⚪');
    const q = h('input', { type: 'search', placeholder: 'Buscar fuente…', value: sf.q, onInput: (e) => { sf.q = e.target.value; sf.limit = 150; drawRows(); } });
    const selF = (key, opts) => h('select', { onChange: (e) => { sf[key] = e.target.value; sf.limit = 150; drawRows(); } }, opts.map(([v, l]) => h('option', { value: v, selected: sf[key] === v }, l)));
    const tbl = h('table', { class: 'users' }); const count = h('span', { class: 'muted small' }); const more = h('div');
    const rank = { down: 0, slow: 1 };
    function drawRows() {
      const f = sf.q.trim().toLowerCase();
      const all = data.info.sources.filter((s) => (!f || s.name.toLowerCase().includes(f))
        && (sf.st === '' || (sf.st === 'problem' ? s.status === 'down' || s.status === 'slow' : s.status === sf.st)) && (!sf.kind || s.kind === sf.kind))
        .sort((a, b) => (rank[a.status] ?? 2) - (rank[b.status] ?? 2) || a.name.localeCompare(b.name));
      count.textContent = `${all.length} de ${data.info.sources.length}`;
      tbl.replaceChildren(h('tr', null, ['Fuente', 'Tipo', 'Estado', 'Latencia', ''].map((t) => h('th', null, t))), ...all.slice(0, sf.limit).map((s) => h('tr', null,
        h('td', null, s.name + (s.adult ? ' +18' : '')), h('td', { class: 'muted small' }, s.kind),
        h('td', null, dot(s.status) + ' ' + (s.status || '—') + (s.status === 'down' ? ` · oculta, ${s.fails || 1} fallo(s)` : '')),
        h('td', { class: 'muted small' }, s.ms ? s.ms + ' ms' : '—'),
        h('td', null, h('button', { class: 'btn sm', onClick: async (e) => {
          e.target.disabled = true;
          try { const r = await post('/admin/sources/' + encodeURIComponent(s.id) + '/retry', {}); toast(`${s.name}: ${r.status}`, r.status === 'down' ? 'error' : 'ok'); await reload(); } catch (x) { fail(x); e.target.disabled = false; }
        } }, 'Reconectar')))));
      more.replaceChildren(...(all.length > sf.limit ? [h('button', { class: 'btn', onClick: () => { sf.limit += 150; drawRows(); } }, `Mostrar más (${all.length - sf.limit})`)] : []));
    }
    const sources = data.info.sources, down = sources.filter((s) => s.status === 'down').length;
    const wrap = h('div', { class: 'stack' },
      h('p', { class: 'muted small' }, `${sources.length - down} de ${sources.length} responden. Las fuentes caídas se ocultan de Explorar y se reintentan solas (1, 2, 5, 10 y 30 min).`),
      h('div', { class: 'row wrap' }, q, selF('st', [['problem', 'Con problemas'], ['', 'Todas'], ['ok', 'Activas'], ['slow', 'Lentas'], ['down', 'Caídas']]),
        selF('kind', [['', 'Todos los tipos'], ['bridge', 'Extensión'], ['api', 'API'], ['scraper', 'Scraper'], ['local', 'Local']]), count), tbl, more);
    drawRows();
    return wrap;
  }

  // ---------------- actividad ----------------
  function actividad() {
    const l = data.log;
    return h('section', { class: 'card stack' }, h('h2', { style: { margin: 0 } }, 'Acciones de administración'),
      l.length ? h('table', { class: 'users' }, h('tr', null, ['Cuándo', 'Quién', 'Acción'].map((t) => h('th', null, t))),
        ...l.map((e) => h('tr', null, h('td', { class: 'muted small' }, when(e.at)), h('td', null, e.admin), h('td', null, `${e.action} `, h('b', null, e.target)))))
        : h('p', { class: 'muted' }, 'Aún no hay acciones registradas. Aquí aparecerán altas, bajas, cambios de rol y reconexiones de fuentes.'));
  }

  // ---------------- sistema ----------------
  function sistema() {
    const { bk, crashes, info } = data;
    return h('div', { class: 'stack' },
      h('section', { class: 'card stack' }, h('h2', { style: { margin: 0 } }, 'Copias de seguridad'),
        h('p', { class: 'muted small' }, 'Copia automática diaria de la base de datos en data/backups (se conservan las últimas).'),
        bk.length ? bk.slice(0, 10).map((b) => h('div', { class: 'small' }, `${when(b.at)} · ${fmtBytes(b.size)} · ${b.name || ''}`)) : h('p', { class: 'muted' }, 'Sin copias.'),
        h('button', { class: 'btn', onClick: () => act(() => post('/backups'), 'Copia creada') }, icon('download'), 'Crear copia ahora')),
      h('section', { class: 'card stack' }, h('h2', { style: { margin: 0 } }, 'Servidor'),
        h('div', { class: 'small' }, `Versión ${info.version} · disco libre ${fmtBytes(info.diskFree)} de ${fmtBytes(info.diskTotal)}`),
        h('div', { class: 'small' }, `Descargas ${fmtBytes(info.downloadBytes)} · caché de imágenes ${fmtBytes(info.cacheBytes)}`)),
      h('section', { class: 'card stack' }, h('h2', { style: { margin: 0 } }, 'Errores de la app' + (crashes.length ? ` (${crashes.length})` : '')),
        crashes.length ? [...crashes.map((c) => h('details', null, h('summary', { class: 'small' }, c.name), h('pre', { class: 'small', style: 'white-space:pre-wrap;overflow:auto;max-height:240px' }, c.text))),
          h('button', { class: 'btn danger', onClick: async () => { if (await confirmDialog('¿Borrar todos los informes?', { ok: 'Borrar', danger: true })) act(() => del('/admin/crashes'), 'Informes borrados'); } }, icon('trash'), 'Borrar informes')]
          : h('p', { class: 'muted' }, 'Sin errores reportados 🎉')));
  }

  await reload();
}
