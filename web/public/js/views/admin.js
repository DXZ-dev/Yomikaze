import { state } from '../state.js';
import { get, post, del } from '../api.js';
import { h, icon, toast, confirmDialog, modal, fmtBytes } from '../ui.js';

/** Panel de administración: bloques plegables con resumen, usuarios, fuentes, errores de la app y copias. */
export async function view(box) {
  if (state.user?.role !== 'admin') { box.append(h('p', { class: 'error' }, 'Solo para administradores.')); return; }
  const wrap = h('div', { class: 'stack settings-page' });
  box.append(h('h1', null, 'Panel de administración'), wrap);
  const open = JSON.parse(localStorage.getItem('ykAdmOpen') || '{"resumen":true,"usuarios":true}');
  const sec = (id, title, body, badge) => {
    const d = h('details', { class: 'card acc' }, h('summary', null, title, badge ? h('span', { class: 'chip', style: 'margin-left:6px' }, String(badge)) : null), h('div', { class: 'acc-body' }, body));
    if (open[id]) d.open = true;
    d.addEventListener('toggle', () => { open[id] = d.open; localStorage.setItem('ykAdmOpen', JSON.stringify(open)); });
    return d;
  };
  const refresh = () => { wrap.replaceChildren(); load(); };
  const load = async () => {
    let info, users, bk, crashes;
    try {
      [info, users] = await Promise.all([get('/admin/info'), get('/users')]);
      bk = await get('/backups').catch(() => ({ backups: [] }));
      crashes = await get('/admin/crashes').catch(() => ({ items: [] }));
    } catch (e) { wrap.append(h('p', { class: 'error' }, e.message)); return; }

    // ---- resumen ----
    const tile = (k, v, sub) => h('div', { class: 'card', style: 'padding:12px;flex:1;min-width:140px' }, h('div', { class: 'muted small' }, k), h('b', { style: 'font-size:1.3rem' }, v), sub ? h('div', { class: 'muted small' }, sub) : null);
    const down = info.sources.filter((s) => s.status === 'down').length;
    const last = bk.backups[0];
    wrap.append(sec('resumen', 'Resumen', h('div', { class: 'stack' }, h('div', { class: 'row wrap', style: 'gap:10px' },
      tile('Versión', info.version), tile('Usuarios', String(users.users.length), users.users.filter((u) => u.role === 'pending').length + ' pendientes'),
      tile('Disco libre', fmtBytes(info.diskFree), 'de ' + fmtBytes(info.diskTotal)), tile('Descargas', fmtBytes(info.downloadBytes), 'caché ' + fmtBytes(info.cacheBytes)),
      tile('Fuentes', `${info.sources.length - down}/${info.sources.length}`, down ? down + ' caídas' : 'todas activas'),
      tile('Última copia', last ? new Date(last.at * 1000).toLocaleDateString() : '—', last ? fmtBytes(last.size) : 'sin copias')),
      h('div', { class: 'row wrap' },
        h('button', { class: 'btn', onClick: async () => { try { await post('/library/refresh'); toast('Buscando capítulos nuevos…', 'ok'); } catch (e) { toast(e.message, 'error'); } } }, icon('refresh'), 'Buscar capítulos nuevos ahora')))));

    // ---- usuarios ----
    const q = h('input', { type: 'search', placeholder: 'Buscar usuario o correo…' });
    const tbl = h('table', { class: 'users' });
    const draw = () => {
      const f = q.value.trim().toLowerCase();
      tbl.replaceChildren(h('tr', null, ['Usuario', 'Correo', 'Rol', ''].map((t) => h('th', null, t))),
        ...users.users.filter((u) => !f || u.username.toLowerCase().includes(f) || (u.email || '').toLowerCase().includes(f)).map((u) => {
          const me = u.id === state.user.id;
          const act = [];
          if (u.role === 'pending') act.push(h('button', { class: 'btn sm', onClick: async () => { try { await post('/users/' + u.id + '/approve', {}); toast('Cuenta aprobada', 'ok'); refresh(); } catch (e) { toast(e.message, 'error'); } } }, 'Aprobar'));
          if (!u.verified && (u.email || u.protected)) act.push(h('button', { class: 'btn sm', title: 'Marcar el correo como verificado sin esperar el enlace', onClick: async () => { try { await post('/users/' + u.id + '/verify', {}); toast('Correo verificado', 'ok'); refresh(); } catch (e) { toast(e.message, 'error'); } } }, 'Verificar'));
          if (!me && !u.protected && u.role !== 'pending') act.push(h('button', { class: 'btn sm', onClick: async () => { const r = u.role === 'admin' ? 'user' : 'admin'; try { await post('/users/' + u.id + '/role', { role: r }); toast(r === 'admin' ? 'Ahora es administrador' : 'Ahora es usuario', 'ok'); refresh(); } catch (e) { toast(e.message, 'error'); } } }, u.role === 'admin' ? 'Quitar admin' : 'Hacer admin'));
          if (!me && !u.protected) act.push(h('button', { class: 'btn sm danger icon-only', title: 'Eliminar', onClick: async () => { if (!await confirmDialog(`¿Eliminar a "${u.username}" y sus datos de lectura?`, { ok: 'Eliminar', danger: true })) return; try { await del('/users/' + u.id); refresh(); } catch (e) { toast(e.message, 'error'); } } }, icon('trash')));
          return h('tr', null, h('td', null, u.username + (me ? ' (tú)' : '')),
            h('td', { class: 'muted small' }, u.email ? u.email + (u.verified ? ' ✓' : ' ✗') : '—'),
            h('td', null, u.role === 'pending' ? 'Pendiente' : u.role === 'admin' ? (u.protected ? 'Admin 🔒' : 'Admin') : 'Usuario'),
            h('td', null, h('div', { style: 'display:flex;gap:6px;justify-content:flex-end' }, ...act)));
        }));
    };
    q.addEventListener('input', draw); draw();
    const add = h('button', { class: 'btn', onClick: async () => {
      const u = h('input', { type: 'text', placeholder: 'Usuario' }); const p = h('input', { type: 'password', placeholder: 'Contraseña (mín. 8)' });
      const role = h('select', null, h('option', { value: 'user' }, 'Usuario'), h('option', { value: 'admin' }, 'Administrador'));
      const r = await modal({ title: 'Añadir usuario', body: h('div', { class: 'stack' }, u, p, role), ok: 'Crear' });
      if (!r) return;
      try { await post('/users', { username: u.value, password: p.value, role: role.value }); toast('Usuario creado', 'ok'); refresh(); } catch (e) { toast(e.message, 'error'); }
    } }, icon('plus'), 'Añadir usuario');
    wrap.append(sec('usuarios', 'Usuarios', h('div', { class: 'stack' }, q, tbl, add), users.users.length));

    // ---- fuentes ----
    const dot = (s) => ({ ok: '🟢', slow: '🟡', down: '🔴' }[s] || '⚪');
    wrap.append(sec('fuentes', 'Fuentes', h('table', { class: 'users' }, h('tr', null, ['Fuente', 'Tipo', 'Estado', 'Latencia'].map((t) => h('th', null, t))),
      ...info.sources.map((s) => h('tr', null, h('td', null, s.name + (s.adult ? ' +18' : '')), h('td', { class: 'muted small' }, s.kind), h('td', null, dot(s.status) + ' ' + (s.status || '—')), h('td', { class: 'muted small' }, s.ms ? s.ms + ' ms' : '—')))), info.sources.length));

    // ---- errores de la app ----
    const items = crashes.items || [];
    wrap.append(sec('errores', 'Errores de la app', items.length ? h('div', { class: 'stack' },
      ...items.map((c) => h('details', null, h('summary', { class: 'small' }, c.name), h('pre', { class: 'small', style: 'white-space:pre-wrap;overflow:auto;max-height:240px' }, c.text))),
      h('button', { class: 'btn danger', onClick: async () => { if (await confirmDialog('¿Borrar todos los informes?', { ok: 'Borrar', danger: true })) { try { await del('/admin/crashes'); refresh(); } catch (e) { toast(e.message, 'error'); } } } }, icon('trash'), 'Borrar informes'))
      : h('p', { class: 'muted' }, 'Sin errores reportados 🎉'), items.length));

    // ---- copias ----
    wrap.append(sec('copias', 'Copias de seguridad', h('div', { class: 'stack' },
      h('p', { class: 'muted small' }, 'Copia diaria automática (14 días) en /root/backups/auto, más las de la base de datos en data/backups.'),
      ...bk.backups.slice(0, 8).map((b) => h('div', { class: 'small' }, `${new Date(b.at * 1000).toLocaleString()} · ${fmtBytes(b.size)} · ${b.name || ''}`)),
      h('button', { class: 'btn', onClick: async () => { try { await post('/backups'); toast('Copia creada', 'ok'); refresh(); } catch (e) { toast(e.message, 'error'); } } }, icon('download'), 'Crear copia ahora')), bk.backups.length));
    wrap.append(h('div', { class: 'row wrap' },
      h('button', { class: 'chip', onClick: () => wrap.querySelectorAll('details.acc').forEach((d) => { d.open = true; }) }, 'Abrir todo'),
      h('button', { class: 'chip', onClick: () => wrap.querySelectorAll('details.acc').forEach((d) => { d.open = false; }) }, 'Cerrar todo')));
  };
  await load();
}
