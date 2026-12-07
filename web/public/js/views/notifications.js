import { get, post, put, del } from '../api.js';
import { h, icon, spinner, emptyState, errorState, toast, confirmDialog, timeAgo, numStr, cover, debounce } from '../ui.js';
import { state } from '../state.js';
import { refreshBadge, browserNotifyEnabled, setBrowserNotify } from '../notify.js';

const TABS = [['new', 'Nuevas'], ['read', 'Leídas'], ['archived', 'Archivadas']];
const PAGE = 30;

function label(n) {
  const range = n.firstNumber === n.lastNumber ? 'Cap. ' + numStr(n.lastNumber) : `Cap. ${numStr(n.firstNumber)} – ${numStr(n.lastNumber)}`;
  return n.count > 1 ? `${n.count} capítulos nuevos · ${range}` : `Capítulo nuevo · ${range}`;
}

export async function view(box) {
  let tab = sessionStorage.getItem('mangaku.notifTab') || 'new';
  let counts = { new: 0, read: 0, archived: 0 };
  let items = [];
  let hasMore = false;
  let q = '';
  let token = 0;

  const tabsEl = h('div', { class: 'tabs notif-tabs', role: 'tablist' });
  const bulk = h('div', { class: 'row wrap' });
  const list = h('div', { class: 'notif-list' });
  const more = h('div', { class: 'row', style: { justifyContent: 'center', margin: '16px 0' } });
  const updInfo = h('span', { class: 'muted small' });
  const checkBtn = h('button', { class: 'btn', onClick: checkNow }, icon('refresh'), 'Buscar capítulos nuevos');
  const search = h('input', { class: 'search', type: 'search', placeholder: 'Filtrar por título…', onInput: debounce((e) => { q = e.target.value.trim().toLowerCase(); draw(); }, 150) });

  function drawTabs() {
    tabsEl.replaceChildren(...TABS.map(([k, l]) => h('button', {
      class: tab === k ? 'active' : '', role: 'tab', 'aria-selected': String(tab === k),
      onClick: () => { tab = k; sessionStorage.setItem('mangaku.notifTab', k); load(true); },
    }, l, h('span', { class: 'cnt' + (k === 'new' && counts.new ? ' hot' : '') }, counts[k]))));
  }

  const act = (text, action, opts = {}) => h('button', { class: 'btn sm ' + (opts.cls || ''), onClick: () => bulkDo(action, opts.confirm) }, opts.ic && icon(opts.ic), text);
  function drawBulk() {
    const defs = {
      new: [act('Marcar todas como leídas', 'read_all', { ic: 'check' }), act('Archivar todas', 'archive_all', { ic: 'archive' })],
      read: [act('Archivar leídas', 'archive_read', { ic: 'archive' })],
      archived: [act('Restaurar todas', 'restore_all', { ic: 'undo' }), act('Vaciar archivo', 'clear_archived', { ic: 'trash', cls: 'danger', confirm: '¿Eliminar definitivamente todas las notificaciones archivadas?' })],
    };
    bulk.replaceChildren(...(counts[tab] ? defs[tab] : []));
  }

  async function bulkDo(action, confirmMsg) {
    if (confirmMsg && !await confirmDialog(confirmMsg, { ok: 'Eliminar', title: 'Vaciar archivo' })) return;
    try { const r = await post('/notifications/bulk', { action }); counts = r.counts; refreshBadge(); await load(true); } catch (e) { toast(e.message, 'error'); }
  }

  async function setState(n, st) {
    try {
      const r = await put('/notifications/' + n.id, { state: st });
      counts = r.counts; refreshBadge();
      items = items.filter((x) => x.id !== n.id);
      drawTabs(); drawBulk(); draw();
    } catch (e) { toast(e.message, 'error'); }
  }
  async function remove(n) {
    try { const r = await del('/notifications/' + n.id); counts = r.counts; refreshBadge(); items = items.filter((x) => x.id !== n.id); drawTabs(); drawBulk(); draw(); } catch (e) { toast(e.message, 'error'); }
  }

  function card(n) {
    const read = () => { if (n.state === 'new') put('/notifications/' + n.id, { state: 'read' }).then(() => refreshBadge()).catch(() => {}); };
    const btns = [];
    if (n.state === 'new') btns.push(h('button', { class: 'btn sm ghost', title: 'Marcar como leída', onClick: () => setState(n, 'read') }, icon('check'), h('span', { class: 'lbl' }, 'Leída')));
    if (n.state === 'read') btns.push(h('button', { class: 'btn sm ghost', title: 'Marcar como nueva', onClick: () => setState(n, 'new') }, icon('undo'), h('span', { class: 'lbl' }, 'Nueva')));
    if (n.state !== 'archived') btns.push(h('button', { class: 'btn sm ghost', title: 'Archivar', onClick: () => setState(n, 'archived') }, icon('archive'), h('span', { class: 'lbl' }, 'Archivar')));
    else btns.push(h('button', { class: 'btn sm ghost', title: 'Restaurar', onClick: () => setState(n, 'read') }, icon('undo'), h('span', { class: 'lbl' }, 'Restaurar')));
    btns.push(h('button', { class: 'btn sm ghost danger', title: 'Eliminar', 'aria-label': 'Eliminar', onClick: () => remove(n) }, icon('trash')));
    return h('article', { class: 'notif ' + n.state },
      h('a', { class: 'nthumb', href: '#/manga/' + n.mangaId, onClick: read }, cover({ cover: n.cover, title: n.title })),
      h('div', { class: 'nbody' },
        h('div', { class: 'row wrap', style: { gap: '6px' } },
          n.state === 'new' && h('span', { class: 'dot', title: 'Sin leer' }),
          h('a', { class: 'ntitle', href: '#/manga/' + n.mangaId, onClick: read }, n.title),
          n.adult && h('span', { class: 'badge adult' }, '+18'),
          n.downloaded && h('span', { class: 'badge ok' }, '↓ guardado')),
        h('div', { class: 'nline' }, label(n)),
        h('div', { class: 'muted small' }, n.source + ' · ' + timeAgo(n.updatedAt)),
        h('div', { class: 'row wrap nactions' },
          n.chapterId > 0 && h('a', { class: 'btn sm primary', href: '#/read/' + n.chapterId, onClick: read }, icon('book'), n.count > 1 ? 'Leer desde el ' + numStr(n.firstNumber) : 'Leer ahora'),
          h('a', { class: 'btn sm', href: '#/manga/' + n.mangaId, onClick: read }, 'Ver manga'),
          h('span', { class: 'grow' }), ...btns)));
  }

  function draw() {
    const shown = q ? items.filter((n) => n.title.toLowerCase().includes(q)) : items;
    if (!shown.length) {
      const msgs = {
        new: ['🔔', 'Todo al día', 'Cuando salgan capítulos nuevos de tu biblioteca, aparecerán aquí.'],
        read: ['📭', 'Nada en leídas', 'Las notificaciones que marques como leídas se guardan aquí.'],
        archived: ['🗄️', 'Archivo vacío', 'Archiva las notificaciones para quitarlas de en medio sin perderlas.'],
      };
      list.replaceChildren(q ? emptyState('🔍', 'Sin coincidencias', 'Prueba con otro título.') : emptyState(...msgs[tab]));
    } else list.replaceChildren(...shown.map(card));
    more.replaceChildren(...(hasMore ? [h('button', { class: 'btn', onClick: () => load(false) }, 'Cargar más')] : []));
  }

  async function load(reset) {
    const my = ++token;
    if (reset) { items = []; list.replaceChildren(spinner()); more.replaceChildren(); }
    try {
      const r = await get(`/notifications?state=${tab}&limit=${PAGE}&offset=${reset ? 0 : items.length}`);
      if (my !== token) return;
      items = reset ? r.items : items.concat(r.items);
      hasMore = r.hasMore; counts = r.counts;
      drawTabs(); drawBulk(); draw();
    } catch (e) { if (my === token) list.replaceChildren(errorState(e, () => load(true))); }
  }

  async function loadUpdate() {
    try {
      const u = await get('/updates');
      updInfo.textContent = (u.running ? 'Comprobando ahora… ' : u.lastCheck ? 'Última comprobación ' + timeAgo(u.lastCheck) + '. ' : 'Aún sin comprobar. ') +
        (u.everyMinutes ? "Automática cada " + u.everyMinutes + " min." : u.everyHours ? `Automática cada ${u.everyHours} h.` : 'La comprobación automática está desactivada en el servidor.');
      checkBtn.disabled = u.running;
      return u;
    } catch { return null; }
  }

  async function checkNow() {
    checkBtn.disabled = true;
    try { await post('/library/refresh'); } catch (e) { toast(e.message, 'error'); checkBtn.disabled = false; return; }
    toast('Buscando capítulos nuevos en tu biblioteca…');
    for (let i = 0; i < 120 && !disposed; i++) {
      await new Promise((r) => setTimeout(r, 2500));
      const u = await loadUpdate();
      if (u && !u.running) break;
    }
    if (disposed) return;
    await load(true); refreshBadge();
    toast('Comprobación terminada', 'ok');
  }

  // ----- page -----
  let disposed = false;
  const notifBtn = h('label', { class: 'switch' },
    h('span', null, 'Avisos del navegador', h('div', { class: 'muted small' }, 'Muestra un aviso del sistema cuando llegan capítulos nuevos mientras Yomikaze está abierto.')),
    h('input', {
      type: 'checkbox', checked: browserNotifyEnabled(),
      onChange: async (e) => { e.target.checked = await setBrowserNotify(e.target.checked); },
    }));

  box.append(
    h('div', { class: 'row between wrap', style: { marginBottom: '6px' } }, h('h1', { style: { margin: 0 } }, 'Notificaciones'), checkBtn),
    updInfo,
    h('div', { style: { height: '14px' } }),
    h('div', { class: 'row between wrap' }, tabsEl, bulk),
    h('div', { style: { height: '12px' } }), search, h('div', { style: { height: '12px' } }),
    list, more,
    h('section', { class: 'card', style: { marginTop: '24px' } }, notifBtn,
      h('p', { class: 'muted small', style: { marginBottom: 0 } }, 'Elige por título si quieres aviso y descarga automática desde la ficha de cada manga de tu biblioteca.')));
  drawTabs();
  loadUpdate();
  await load(true);
  return () => { disposed = true; token++; };
}
