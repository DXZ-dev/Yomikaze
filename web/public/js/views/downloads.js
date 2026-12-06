import { state } from '../state.js';
import { get, del } from '../api.js';
import { h, icon, toast, spinner, emptyState, errorState, chapterLabel, fmtBytes, cover, confirmDialog } from '../ui.js';
import { listDevice, removeChapter, deviceUsage } from '../offline.js';

const ACTIVE = new Set(['queued', 'downloading']);

export async function view(box) {
  const serverOk = !state.offlineMode && !state.serverDown;
  let tab = serverOk ? localStorage.getItem('mangaku.dltab') || 'server' : 'device';
  if (tab === 'server' && !serverOk) tab = 'device';
  let timer = null, disposed = false;

  const content = h('div');
  const tabs = h('div', { class: 'tabs' });

  function drawTabs() {
    tabs.replaceChildren(
      h('button', { class: tab === 'server' ? 'active' : '', disabled: !serverOk, title: serverOk ? '' : 'Sin conexión con el servidor', onClick: () => setTab('server') }, icon('server'), ' Servidor'),
      h('button', { class: tab === 'device' ? 'active' : '', onClick: () => setTab('device') }, icon('device'), ' Dispositivo'));
  }
  function setTab(t) { tab = t; localStorage.setItem('mangaku.dltab', t); clearTimeout(timer); drawTabs(); load(); }

  const statusText = (c) => {
    if (c.download === 'done') return h('span', { class: 'badge ok' }, 'listo');
    if (c.download === 'error') return h('span', { class: 'badge adult', title: c.error }, 'error');
    if (c.download === 'queued') return h('span', { class: 'badge dim' }, 'en cola');
    const pct = c.dlTotal ? Math.round((c.dlPages / c.dlTotal) * 100) : 0;
    return h('span', { class: 'badge dim' }, `${pct}% · ${c.dlPages}/${c.dlTotal}`);
  };

  // ----- compact, collapsible groups -----
  const openSet = new Set(JSON.parse(sessionStorage.getItem('mangaku.dlopen') || '[]'));
  const saveOpen = () => sessionStorage.setItem('mangaku.dlopen', JSON.stringify([...openSet]));
  let groupEls = [];

  /** Share of a chapter that is done: 1 = ready, 0..1 = in progress. */
  const share = (c) => (c.download === 'done' ? 1 : c.download === 'downloading' && c.dlTotal ? c.dlPages / c.dlTotal : 0);

  function group(key, manga, chapters, { progress, onDelete, rows }) {
    const open = openSet.has(key);
    const total = chapters.length;
    const done = chapters.filter((c) => c.download === 'done' || c.download === undefined).length;
    const pct = progress ? Math.round((chapters.reduce((n, c) => n + share(c), 0) / Math.max(1, total)) * 100) : 100;
    const active = progress ? chapters.filter((c) => ACTIVE.has(c.download)).length : 0;
    const failed = progress ? chapters.filter((c) => c.download === 'error').length : 0;
    const el = h('div', { class: 'dgroup' + (open ? ' open' : ''), dataset: { key } });
    const body = h('div', { class: 'dbody' }, rows());
    const toggle = () => {
      const o = !el.classList.contains('open');
      el.classList.toggle('open', o); o ? openSet.add(key) : openSet.delete(key); saveOpen();
      head.setAttribute('aria-expanded', String(o));
    };
    const head = h('div', { class: 'dhead', role: 'button', tabindex: '0', 'aria-expanded': String(open), onClick: toggle,
      onKeydown: (e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); toggle(); } } },
      h('span', { class: 'chev' }, icon('next')),
      h('div', { class: 'dthumb' }, cover(manga)),
      h('div', { class: 'dinfo' },
        h('div', { class: 'row', style: { gap: '6px', flexWrap: 'nowrap' } },
          h('span', { class: 'dtitle' }, manga.title),
          manga.adult && h('span', { class: 'badge adult' }, '+18')),
        h('div', { class: 'dsub' },
          h('span', { class: 'muted small dmeta' },
            `${total} cap.` + (manga.sourceName && !progress ? ' · ' + manga.sourceName : ''),
            failed > 0 && h('span', { class: 'badge adult', style: { marginLeft: '6px' } }, `${failed} error`)),
          progress && h('div', { class: 'dprog', title: pct + '%' }, h('div', { class: 'pbar static' + (active ? ' live' : '') }, h('i', { style: { width: pct + '%' } })), h('span', { class: 'small' }, pct + '%')))),
      h('a', { class: 'btn sm ghost icon-only', href: '#/manga/' + manga.id, title: 'Abrir la serie', 'aria-label': 'Abrir la serie', onClick: (e) => e.stopPropagation() }, icon('book')),
      state.user.role === 'admin' && h('button', { class: 'btn sm ghost icon-only', title: 'Eliminar todo', 'aria-label': 'Eliminar todo', onClick: (e) => { e.stopPropagation(); onDelete(); } }, icon('trash')));
    el.append(head, body);
    groupEls.push(el);
    return el;
  }

  function toolbar(summary, progressPct) {
    const all = (open) => { groupEls.forEach((g) => { g.classList.toggle('open', open); open ? openSet.add(g.dataset.key) : openSet.delete(g.dataset.key); g.querySelector('.dhead').setAttribute('aria-expanded', String(open)); }); saveOpen(); };
    return h('div', { class: 'dtools card' },
      h('div', { class: 'dsum' }, h('div', { class: 'small' }, summary),
        progressPct !== null && h('div', { class: 'dprog' }, h('div', { class: 'pbar static live' }, h('i', { style: { width: progressPct + '%' } })), h('span', { class: 'small' }, progressPct + '%'))),
      h('div', { class: 'row', style: { gap: '6px', flexWrap: 'nowrap' } },
        h('button', { class: 'btn sm', onClick: () => all(true) }, 'Expandir'),
        h('button', { class: 'btn sm', onClick: () => all(false) }, 'Contraer')));
  }

  async function loadServer() {
    clearTimeout(timer);
    let res;
    try { res = await get('/downloads'); } catch (e) { content.replaceChildren(errorState(e, load)); return; }
    if (disposed || tab !== 'server') return;
    if (!res.items.length) {
      content.replaceChildren(h('div', { class: 'card small muted' }, `Ocupan ${fmtBytes(res.bytes)} en el servidor.`),
        emptyState('⬇️', 'No hay descargas en el servidor', state.user.role === 'admin' ? 'En la ficha de un manga elige capítulos y pulsa "Servidor" para guardarlos.' : 'Aquí aparecen los capítulos que el administrador guardó en el servidor. Tú puedes guardar los tuyos en la pestaña Dispositivo.'));
      return;
    }
    groupEls = [];
    const all = res.items.flatMap((i) => i.chapters);
    const activeN = all.filter((c) => ACTIVE.has(c.download)).length;
    const overall = Math.round((all.reduce((n, c) => n + share(c), 0) / Math.max(1, all.length)) * 100);
    const summary = `${all.length} capítulo(s) · ${fmtBytes(res.bytes)} en el servidor` + (activeN ? ` · descargando ${activeN}` : ' · todo listo');
    const list = h('div', { class: 'dlist' }, res.items.map(({ manga, chapters }) => group('s' + manga.id, manga, chapters, {
      progress: true,
      onDelete: async () => {
        if (!await confirmDialog(`¿Eliminar del servidor las descargas de "${manga.title}"?`, { ok: 'Eliminar', danger: true })) return;
        for (const c of chapters) await del('/downloads/' + c.id).catch(() => {});
        loadServer();
      },
      rows: () => chapters.map((c) => {
        const pct = Math.round(share(c) * 100);
        return h('div', { class: 'drow', onClick: () => { if (c.download === 'done') location.hash = '#/read/' + c.id; } },
          h('div', { class: 'grow' }, h('div', { class: 'name' }, chapterLabel(c)), c.download === 'error' && h('div', { class: 'sub error' }, c.error || 'Error')),
          c.download === 'downloading' ? h('div', { class: 'dprog mini' }, h('div', { class: 'pbar static live' }, h('i', { style: { width: pct + '%' } })), h('span', { class: 'small' }, pct + '%')) : statusText(c),
          state.user.role === 'admin' && h('button', { class: 'btn sm ghost icon-only', title: 'Eliminar', onClick: async (e) => { e.stopPropagation(); await del('/downloads/' + c.id).catch((x) => toast(x.message, 'error')); loadServer(); } }, icon('trash')));
      }),
    })));
    content.replaceChildren(toolbar(summary, activeN ? overall : null), list);
    if (activeN) timer = setTimeout(loadServer, 3000);
  }

  async function loadDevice() {
    let items, usage;
    try { [items, usage] = await Promise.all([listDevice(), deviceUsage()]); } catch (e) { content.replaceChildren(errorState(e, load)); return; }
    const adultOn = !!state.prefs.adultEnabled;
    items = items.filter((x) => adultOn || !x.manga.adult);
    if (!items.length) {
      content.replaceChildren(h('div', { class: 'card small muted' }, 'Lo que guardes aquí se lee sin conexión con el servidor.'),
        emptyState('📱', 'Nada guardado en este dispositivo', 'En la ficha de un manga elige capítulos y pulsa "Dispositivo" para leerlos aunque el servidor no esté disponible.'));
      return;
    }
    groupEls = [];
    const summary = `${usage.chapters} capítulo(s) · ${fmtBytes(usage.bytes)}${usage.quota ? ' de ' + fmtBytes(usage.quota) : ''} en este dispositivo`;
    const list = h('div', { class: 'dlist' }, items.map(({ manga, chapters }) => group('d' + manga.id, manga, chapters, {
      progress: false,
      onDelete: async () => {
        if (!await confirmDialog(`¿Quitar "${manga.title}" de este dispositivo?`, { ok: 'Quitar', danger: true })) return;
        for (const c of chapters) await removeChapter(c.id);
        loadDevice();
      },
      rows: () => chapters.map((c) => h('div', { class: 'drow' + (c.read ? ' read' : ''), onClick: () => { location.hash = '#/read/' + c.id; } },
        h('div', { class: 'grow' }, h('div', { class: 'name' }, chapterLabel(c)), h('div', { class: 'sub' }, `${c.count} págs · ${fmtBytes(c.bytes)}`)),
        h('button', { class: 'btn sm ghost icon-only', title: 'Quitar', onClick: async (e) => { e.stopPropagation(); await removeChapter(c.id); loadDevice(); } }, icon('trash')))),
    })));
    content.replaceChildren(toolbar(summary, null), list);
  }

  function load() { content.replaceChildren(spinner()); return tab === 'server' ? loadServer() : loadDevice(); }

  drawTabs();
  box.append(h('div', { class: 'row between wrap', style: { marginBottom: '14px' } }, h('h1', { style: { margin: 0 } }, 'Descargas'), tabs), content);
  await load();
  return () => { disposed = true; clearTimeout(timer); };
}
