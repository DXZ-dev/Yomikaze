import { state } from '../state.js';
import { get, post } from '../api.js';
import { h, icon, toast, spinner, emptyState, errorState, mangaCard, confirmDialog, debounce, numStr, timeAgo, cover } from '../ui.js';
import { savePrefs } from '../prefs.js';

const ZK = 'mangaku.zone';

export async function view(box) {
  let zone = localStorage.getItem(ZK) === 'adult' ? 'adult' : 'normal';
  let items = [];
  let filter = '';
  let sort = localStorage.getItem('mangaku.sort') || 'recent';
  const SHELVES = [['all', 'Todos'], ['reading', 'Leyendo'], ['plan', 'Por leer'], ['paused', 'En pausa'], ['completed', 'Leídos'], ['dropped', 'Abandonados']];
  let shelf = localStorage.getItem('mangaku.shelf') || 'all';
  const shelfBar = h('div', { class: 'pills shelves', role: 'tablist' });
  const rail = h('div');
  let cols = [];
  let col = Number(sessionStorage.getItem('mangaku.col') || 0);
  const content = h('div');
  const tabs = h('div', { class: 'tabs', role: 'tablist' });

  const search = h('input', {
    class: 'search', type: 'search', placeholder: 'Filtrar biblioteca…',
    onInput: debounce((e) => { filter = e.target.value.trim().toLowerCase(); paint(); }, 120),
  });
  const sortSel = h('select', { 'aria-label': 'Ordenar', onChange: (e) => { sort = e.target.value; localStorage.setItem('mangaku.sort', sort); paint(); } },
    [['recent', 'Última lectura'], ['title', 'Título'], ['unread', 'Sin leer'], ['progress', 'Progreso'], ['source', 'Fuente']].map(([v, l]) => h('option', { value: v, selected: v === sort }, l)));
  const refresh = h('button', {
    class: 'btn icon-only', title: 'Buscar capítulos nuevos',
    onClick: async () => {
      try { await post('/library/refresh'); toast('Buscando capítulos nuevos en segundo plano…'); } catch (e) { toast(e.message, 'error'); }
    },
  }, icon('refresh'));

  function drawTabs() {
    tabs.replaceChildren(
      h('button', { class: zone === 'normal' ? 'active' : '', role: 'tab', onClick: () => setZone('normal') }, 'Normal'),
      h('button', { class: 'adult ' + (zone === 'adult' ? 'active' : ''), role: 'tab', onClick: () => setZone('adult') },
        !state.prefs.adultEnabled && icon('lock'), '+18'));
  }

  function setZone(z) { zone = z; localStorage.setItem(ZK, z); drawTabs(); load(); }

  const pct = (m) => (m.total ? Math.round((m.readCount / m.total) * 100) : 0);
  const resumeText = (m) => !m.resume ? (m.shelf === 'completed' ? 'Al día' : '') :
    (m.resume.started ? 'Cap. ' + numStr(m.resume.number) + (m.resume.page > 0 ? ' · pág. ' + (m.resume.page + 1) : '') : 'Empezar · Cap. ' + numStr(m.resume.number));

  function card(m) {
    const c = mangaCard(m);
    if (m.total > 0 && m.readCount > 0) c.append(h('div', { class: 'pbar', title: `${m.readCount} de ${m.total} leídos` }, h('i', { style: { width: pct(m) + '%' } })));
    return c;
  }

  function drawShelves() {
    const count = (k) => (k === 'all' ? items.length : items.filter((m) => m.shelf === k).length);
    shelfBar.replaceChildren(...SHELVES.filter(([k]) => k === 'all' || count(k) > 0 || shelf === k).map(([k, l]) =>
      h('button', { class: 'chip ' + (shelf === k ? 'active' : ''), role: 'tab', onClick: () => { shelf = k; localStorage.setItem('mangaku.shelf', k); paint(); } },
        l, h('span', { class: 'cnt' }, count(k)))),
      ...cols.map((c) => h('button', { class: 'chip ' + (col === c.id ? 'active' : ''), title: 'Colección', onClick: () => { col = col === c.id ? 0 : c.id; sessionStorage.setItem('mangaku.col', col); paint(); } },
        icon('folder'), c.name, h('span', { class: 'cnt' }, c.count))));
  }

  function drawRail() {
    const list = items.filter((m) => m.shelf === 'reading' && m.resume).sort((a, b) => b.lastReadAt - a.lastReadAt).slice(0, 12);
    if (!list.length || shelf !== 'all' || filter) { rail.replaceChildren(); return; }
    rail.replaceChildren(h('section', { class: 'continue' },
      h('h2', null, 'Continuar leyendo'),
      h('div', { class: 'rail' }, list.map((m) => h('a', { class: 'ccard', href: '#/read/' + m.resume.chapterId },
        h('div', { class: 'cthumb' }, cover(m)),
        h('div', { class: 'cinfo' },
          h('b', null, m.title),
          h('span', { class: 'muted small' }, resumeText(m)),
          h('div', { class: 'pbar static' }, h('i', { style: { width: pct(m) + '%' } })),
          h('span', { class: 'muted small' }, timeAgo(m.lastReadAt))))))));
  }

  function paint() {
    drawShelves(); drawRail();
    let list = items.filter((m) => (!filter || m.title.toLowerCase().includes(filter)) && (shelf === 'all' || m.shelf === shelf) && (!col || (cols.find((c) => c.id === col)?.mangaIds || []).includes(m.id)));
    list = [...list].sort((a, b) => {
      if (sort === 'recent') return b.lastReadAt - a.lastReadAt || a.title.localeCompare(b.title);
      if (sort === 'unread') return b.unread - a.unread || a.title.localeCompare(b.title);
      if (sort === 'progress') return pct(b) - pct(a) || a.title.localeCompare(b.title);
      if (sort === 'source') return a.sourceName.localeCompare(b.sourceName) || a.title.localeCompare(b.title);
      return a.title.localeCompare(b.title);
    });
    if (!items.length) {
      content.replaceChildren(emptyState(zone === 'adult' ? '🔞' : h('img', { src: '/icons/yk-icon.svg', width: 52, height: 52, alt: '' }),
        zone === 'adult' ? 'Tu zona +18 está vacía' : 'Tu biblioteca está vacía',
        zone === 'adult' ? 'Los mangas +18 que guardes aparecerán aquí, separados del resto.' : 'Explora las fuentes y añade mangas para seguirlos.',
        h('a', { class: 'btn primary', href: '#/explore' }, icon('compass'), 'Explorar')));
    } else if (!list.length) {
      content.replaceChildren(emptyState('🔍', 'Sin resultados', shelf !== 'all' && !filter ? 'No hay mangas en este estado.' : 'Ningún manga coincide con el filtro.'));
    } else {
      content.replaceChildren(h('div', { class: 'grid' }, list.map(card)));
    }
  }

  function lock() {
    shelfBar.replaceChildren(); rail.replaceChildren();
    content.replaceChildren(h('div', { class: 'card lockcard stack' },
      h('div', { class: 'big' }, '🔞'),
      h('h2', null, 'Zona +18 desactivada'),
      h('p', { class: 'muted' }, 'El contenido para adultos está oculto y separado del resto. Actívalo solo si eres mayor de edad.'),
      h('button', {
        class: 'btn primary',
        onClick: async () => {
          if (!await confirmDialog('Confirmo que tengo 18 años o más y quiero ver contenido para adultos.', { ok: 'Soy mayor de edad', title: 'Contenido +18' })) return;
          try { await savePrefs({ adultEnabled: true }); drawTabs(); load(); } catch (e) { toast(e.message, 'error'); }
        },
      }, 'Activar zona +18')));
  }

  async function load() {
    if (zone === 'adult' && !state.prefs.adultEnabled) { lock(); return; }
    content.replaceChildren(spinner());
    try {
      items = (await get('/library?zone=' + zone)).items;
      try { cols = (await get('/collections')).collections; } catch { cols = []; }
      if (col && !cols.some((c) => c.id === col)) col = 0;
      paint();
    } catch (e) {
      content.replaceChildren(errorState(e, load));
    }
  }

  drawTabs();
  box.append(
    h('div', { class: 'row between wrap', style: { marginBottom: '14px' } }, h('h1', { style: { margin: 0 } }, 'Biblioteca'), tabs),
    h('div', { class: 'toolbar' }, search, sortSel, refresh),
    shelfBar, rail, content);
  await load();
}
