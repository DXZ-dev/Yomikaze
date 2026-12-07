import { get } from '../api.js';
import { h, icon, spinner, emptyState, errorState, mangaCard, srcIcon, toast } from '../ui.js';
import { state } from '../state.js';
import { savePrefs } from '../prefs.js';

const SK = 'mangaku.source';
const FK = 'mangaku.explore.filters';
const FLT0 = { status: '', genre: '', xgenre: '', zone: '', lib: '', src: '', text: '', sort: '' };

export async function view(box, [srcParam]) {
  let sources;
  try {
    sources = (await get('/sources?catalog=all'))?.sources;
    if (!Array.isArray(sources)) {
      sources = (await get('/sources?catalog=all', { cache: 'reload' }))?.sources;
    }
    if (!Array.isArray(sources)) throw new Error('No se pudo cargar el catálogo de fuentes. Intenta de nuevo.');
  } catch (e) { box.append(errorState(e, () => location.reload())); return; }
  const ALL = { id: 'all', name: 'Todos', latest: true, adult: false, kind: 'all', lang: '' };
  if (sources.length) sources = [ALL, ...sources];
  if (!sources.length) { box.append(emptyState('🔌', 'No hay fuentes disponibles', 'Revisa la configuración del servidor.')); return; }

  let src = sources.find((s) => s.id === srcParam) || sources.find((s) => s.id === localStorage.getItem(SK)) || ALL;
  let mode = 'popular';
  let query = '';
  let page = 1;
  let loading = false;
  let token = 0;
  let listingRequest;
  let items = [];
  const flt = { ...FLT0 };
  try { Object.assign(flt, JSON.parse(localStorage.getItem(FK) || '{}')); } catch { /* defaults */ }
  const saveFlt = () => localStorage.setItem(FK, JSON.stringify(flt));

  const grid = h('div', { class: 'grid' });
  const status = h('div');
  const more = h('div', { class: 'row', style: { justifyContent: 'center', margin: '20px 0' } });
  const pills = h('div', { class: 'pills', role: 'tablist' });
  const modeTabs = h('div', { class: 'tabs' });
  const input = h('input', { class: 'search', type: 'search', placeholder: src.id === 'all' ? 'Buscar manga o manhwa por título…' : 'Buscar en ' + src.name + '…', enterKeyHint: 'search', autocomplete: 'off', 'aria-label': 'Buscar manga o manhwa por título' });
  const suggestions = h('div', { class: 'title-suggestions', 'aria-label': 'Sugerencias de títulos', hidden: true });
  const searchField = h('div', { class: 'title-search-field' }, input, suggestions);
  let timer, request, revision = 0;
  function hideSuggestions() {
    clearTimeout(timer);
    request?.abort();
    revision++;
    suggestions.hidden = true;
    suggestions.replaceChildren();
  }

  const normal = (text) => text.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();
  function showSuggestions(results, term) {
    const needle = normal(term);
    const rank = (m) => {
      const title = normal(m.title);
      return title === needle ? 0 : title.startsWith(needle) ? 1 : title.includes(needle) ? 2 : 3;
    };
    const matches = [...new Map(results.map((m) => [m.id, m])).values()]
      .filter((m) => rank(m) < 3).sort((a, b) => rank(a) - rank(b)).slice(0, 8);
    suggestions.replaceChildren(...matches.map((m) => h('a', { href: '#/manga/' + m.id },
      h('span', null, m.title), m.sourceName && h('small', null, m.sourceName))));
    suggestions.hidden = matches.length === 0;
  }

  function suggest() {
    hideSuggestions();
    const term = input.value.trim();
    if (term.length < 2) return;
    showSuggestions(items, term);
    const current = revision;
    timer = setTimeout(async () => {
      request = new AbortController();
      const params = new URLSearchParams({ q: term, page: 1 });
      if (src.id === 'all' && flt.zone) params.set('zone', flt.zone);
      const path = src.id === 'all' ? '/explore' : '/sources/' + encodeURIComponent(src.id);
      try {
        const result = await get(path + '/search?' + params, { signal: request.signal });
        if (Array.isArray(result?.items) && current === revision && box.isConnected && document.activeElement === input) showSuggestions([...items, ...(result.items || [])], term);
      } catch {
        // Keep any matching titles already available in the current list.
      }
    }, 320);
  }

  input.addEventListener('input', suggest);
  input.addEventListener('focus', () => { if (suggestions.hidden) suggest(); });
  searchField.addEventListener('focusout', (event) => {
    if (!searchField.contains(event.relatedTarget)) hideSuggestions();
  });
  searchField.addEventListener('keydown', (event) => {
    if (event.key === 'Escape') {
      if (event.target !== input) input.focus();
      hideSuggestions();
    }
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      const options = [input, ...suggestions.querySelectorAll('a')];
      if (options.length === 1) return;
      event.preventDefault();
      const i = options.indexOf(event.target);
      options[(i + (event.key === 'ArrowDown' ? 1 : -1) + options.length) % options.length].focus();
    }
  });
  const form = h('form', { class: 'toolbar', onSubmit: (e) => { e.preventDefault(); hideSuggestions(); query = input.value.trim(); mode = query ? 'search' : 'popular'; reset(); } },
    searchField, h('button', { class: 'btn primary', type: 'submit' }, icon('search'), 'Buscar'));

  const STATUS = [['ongoing', 'En curso'], ['completed', 'Finalizado'], ['hiatus', 'En pausa'], ['cancelled', 'Cancelado']];
  const statusKey = (st) => {
    st = (st || '').toLowerCase();
    if (/ongoing|publishing$|releasing/.test(st)) return 'ongoing';
    if (/complet|finish/.test(st)) return 'completed';
    if (/hiatus/.test(st)) return 'hiatus';
    if (/cancel|discontinu/.test(st)) return 'cancelled';
    return '';
  };
  const filterBar = h('div', { class: 'filters' });
  const sel = (label, key, opts) => h('label', null, label,
    h('select', { onChange: (e) => { flt[key] = e.target.value; saveFlt(); if (key === 'zone') reset(); else drawGrid(); } },
      opts.map(([v, l]) => h('option', { value: v, selected: flt[key] === v }, l))));
  const textIn = h('input', { type: 'search', class: 'flt-text', placeholder: 'Filtrar resultados…', value: flt.text, onInput: (e) => { flt.text = e.target.value; saveFlt(); drawGrid(true); } });
  const count = h('span', { class: 'muted small flt-count' });
  const norm = (t) => String(t || '').normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase();
  const isActive = () => flt.status || flt.genre || flt.xgenre || flt.lib || flt.src || flt.text || flt.sort || flt.zone !== FLT0.zone;
  function drawFilters() {
    const genres = new Map(); const srcs = new Map();
    items.forEach((m) => { (m.genres || []).forEach((g) => genres.set(g, (genres.get(g) || 0) + 1)); if (m.sourceName) srcs.set(m.sourceName, (srcs.get(m.sourceName) || 0) + 1); });
    if (flt.genre && !genres.has(flt.genre)) flt.genre = '';
    if (flt.xgenre && !genres.has(flt.xgenre)) flt.xgenre = '';
    if (flt.src && !srcs.has(flt.src)) flt.src = '';
    const ranked = [...genres].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0])).slice(0, 80).map(([g, n]) => [g, `${g} (${n})`]);
    const sOpts = [['', 'Todas'], ...[...srcs].sort((a, b) => b[1] - a[1]).map(([n, c]) => [n, `${n} (${c})`])];
    filterBar.replaceChildren(
      icon('filter'),
      sel('Estado', 'status', [['', 'Todos'], ...STATUS]),
      sel('Género', 'genre', [['', 'Todos'], ...ranked]),
      sel('Sin género', 'xgenre', [['', 'Ninguno'], ...ranked]),
      ...(src.id === 'all' ? [sel('Zona', 'zone', [['normal', 'Solo normal'], ['', 'Normal y +18'], ['adult', 'Solo +18']])] : []),
      ...(src.id === 'all' && srcs.size > 1 ? [sel('Fuente', 'src', sOpts)] : []),
      sel('Biblioteca', 'lib', [['', 'Todas'], ['in', 'En mi biblioteca'], ['out', 'Fuera de mi biblioteca'], ['dl', 'Descargadas']]),
      sel('Orden', 'sort', [['', 'Predeterminado'], ['az', 'Título A → Z'], ['za', 'Título Z → A'], ['adult', '+18 al final']]),
      h('label', null, 'Buscar', textIn),
      count,
      isActive() && h('button', { class: 'btn sm ghost', onClick: () => { const z = flt.zone; Object.assign(flt, FLT0); textIn.value = ''; saveFlt(); if (z !== FLT0.zone) reset(); else drawGrid(); } }, 'Limpiar'));
  }
  function visible() {
    const t = norm(flt.text);
    const out = items.filter((m) =>
      (!flt.status || statusKey(m.status) === flt.status)
      && (!flt.genre || (m.genres || []).includes(flt.genre))
      && (!flt.xgenre || !(m.genres || []).includes(flt.xgenre))
      && (!flt.src || m.sourceName === flt.src)
      && (!flt.lib || (flt.lib === 'in' ? m.inLibrary : flt.lib === 'out' ? !m.inLibrary : m.downloaded > 0))
      && (!t || norm(m.title).includes(t) || norm(m.author).includes(t)));
    if (flt.sort === 'az' || flt.sort === 'za') out.sort((a, b) => a.title.localeCompare(b.title, 'es', { sensitivity: 'base' }) * (flt.sort === 'za' ? -1 : 1));
    else if (flt.sort === 'adult') out.sort((a, b) => (a.adult ? 1 : 0) - (b.adult ? 1 : 0));
    return out;
  }
  function drawGrid(keepBar) {
    const shown = visible();
    grid.replaceChildren(...shown.map((m, i) => mangaCard(m, { eager: i === 0 })));
    if (keepBar) { count.textContent = `${shown.length} de ${items.length}`; } else { drawFilters(); count.textContent = `${shown.length} de ${items.length}`; }
    status.replaceChildren(...(!shown.length && !loading ? [emptyState('🔍', items.length ? 'Nada coincide con los filtros' : 'Sin resultados',
      items.length ? 'Quita algún filtro o pulsa «Cargar más».' : 'Prueba con otra búsqueda, otro idioma u otra fuente.')] : []));
  }

  function pick(s) {
    src = s; localStorage.setItem(SK, s.id); history.replaceState(null, '', '#/explore/' + s.id);
    if (mode === 'latest' && !s.latest) mode = 'popular';
    flt.zone = FLT0.zone; saveFlt();
    hideSuggestions(); input.placeholder = s.id === 'all' ? 'Buscar manga o manhwa por título…' : 'Buscar en ' + s.name + '…'; drawPills(); drawModes(); reset();
  }

  const favs = () => (Array.isArray(state.prefs.favSources) ? state.prefs.favSources : []);
  async function toggleFav(s) {
    const cur = favs();
    const next = cur.includes(s.id) ? cur.filter((x) => x !== s.id) : [...cur, s.id];
    try { await savePrefs({ favSources: next }); } catch (e) { toast(e.message, 'error'); return; }
    drawPills();
  }
  const panel = h('div', { class: 'srcpanel', hidden: true });
  let panelQ = '';
  const sourceList = h('div', { class: 'srclist' });
  const sourceInput = h('input', { class: 'search', type: 'search', placeholder: 'Buscar fuente…',
    'aria-label': 'Buscar fuente', onInput: (e) => { panelQ = e.target.value; drawPanel(); },
  });
  panel.append(sourceInput, sourceList);
  const closePanel = () => { panel.hidden = true; };
  const closeOnClick = (e) => { if (!panel.hidden && !e.target.closest('.srcpick, .srcpanel')) closePanel(); };
  document.addEventListener('click', closeOnClick);
  const healthDot = (s) => s.health === 'down' ? h('span', { class: 'hdot down', title: 'No responde ahora' }) : s.health === 'slow' ? h('span', { class: 'hdot slow', title: 'Lenta' }) : null;

  function drawPanel() {
    const f = favs();
    const q = panelQ.toLowerCase();
    const list = sources.filter((s) => !q || s.name.toLowerCase().includes(q));
    const row = (s) => h('div', { class: 'srcrow' + (s.id === src.id ? ' active' : '') },
      h('button', { class: 'srcgo', onClick: () => { closePanel(); pick(s); } }, srcIcon(s, 22), h('span', { class: 'nm' }, s.name),
        s.lang && s.id !== 'all' && h('span', { class: 'badge dim' }, s.lang), s.adult && h('span', { class: 'badge adult' }, '+18'), healthDot(s)),
      s.id !== 'all' && h('button', { class: 'favbtn' + (f.includes(s.id) ? ' on' : ''), title: f.includes(s.id) ? 'Quitar de favoritas' : 'Marcar como favorita',
        'aria-pressed': f.includes(s.id), onClick: () => { toggleFav(s).then(drawPanel); } }, icon('star')));
    const favList = list.filter((s) => f.includes(s.id));
    const rest = list.filter((s) => !f.includes(s.id));
    sourceList.replaceChildren(
      ...(favList.length ? [h('div', { class: 'srcgrp' }, '★ Favoritas'), ...favList.map(row)] : []),
      ...(rest.length ? [h('div', { class: 'srcgrp' }, 'Fuentes (' + rest.filter((s) => s.id !== 'all').length + ')'), ...rest.map(row)] : []),
      ...(!list.length ? [h('p', { class: 'muted small' }, 'Ninguna fuente coincide.')] : []));

  }

  function drawPills() {
    const f = favs();
    const chips = [sources[0], ...f.map((id) => sources.find((s) => s.id === id)).filter(Boolean)];
    const cur = src.id !== 'all' && !f.includes(src.id) ? [src] : [];
    const pickBtn = h('button', { class: 'chip srcpick', 'aria-haspopup': 'listbox', onClick: (e) => {
      e.stopPropagation(); panel.hidden = !panel.hidden; if (!panel.hidden) {
        const r = e.currentTarget.getBoundingClientRect(); panel.style.top = (r.bottom + 6) + 'px';
        if (innerWidth > 760) panel.style.left = Math.max(12, Math.min(r.left, innerWidth - 392)) + 'px'; else panel.style.left = '12px'; panelQ = ''; sourceInput.value = ''; drawPanel(); sourceInput.focus(); }
    } }, icon('compass'), 'Fuentes (' + (sources.length - 1) + ')', icon('chevron'));
    const favNow = src.id !== 'all' && h('button', { class: 'chip favtoggle' + (f.includes(src.id) ? ' on' : ''), title: f.includes(src.id) ? 'Quitar de favoritas' : 'Añadir a favoritas',
      onClick: () => toggleFav(src) }, icon('star'), f.includes(src.id) ? 'Favorita' : 'Marcar favorita');
    pills.replaceChildren(
      ...[...chips, ...cur].map((s) => h('button', { class: 'chip ' + (s.id === src.id ? 'active' : ''), role: 'tab', onClick: () => pick(s) },
        srcIcon(s, 18), s.name, s.adult && h('span', { class: 'badge adult' }, '+18'), healthDot(s))),
      h('span', { class: 'srcwrap' }, pickBtn, panel), ...(favNow ? [favNow] : []));
  }

  function drawModes() {
    const defs = [['popular', 'Populares'], ...(src.latest ? [['latest', 'Recientes']] : [])];
    if (mode === 'search') defs.push(['search', 'Resultados']);
    modeTabs.replaceChildren(...defs.map(([k, l]) =>
      h('button', {
        class: mode === k ? 'active' : '',
        onClick: () => { if (k === 'search') return; mode = k; query = ''; input.value = ''; hideSuggestions(); drawModes(); reset(); },
      }, l)));
  }

  function reset() { listingRequest?.abort(); token++; loading = false; page = 1; items = []; grid.replaceChildren(); status.replaceChildren(); more.replaceChildren(); drawModes(); load(); }

  async function load() {
    if (loading) return;
    loading = true;
    const my = ++token;
    const controller = new AbortController();
    listingRequest = controller;
    more.replaceChildren(h('div', { class: 'spinner sm' }));
    if (page === 1) status.replaceChildren(spinner());
    try {
      const q = mode === 'search' ? `&q=${encodeURIComponent(query)}` : '';
      const zone = src.id === 'all' && flt.zone ? `&zone=${flt.zone}` : '';
      const url = src.id === 'all' ? `/explore/${mode}?page=${page}${q}${zone}` : `/sources/${encodeURIComponent(src.id)}/${mode}?page=${page}${q}`;
      const result = get(url, { signal: controller.signal });
      if (src.id === 'all' && mode === 'search' && page === 1) {
        get(url + '&preview=1', { signal: controller.signal }).then((preview) => {
          if (my !== token || !loading || !preview?.items?.length) return;
          items = preview.items;
          drawGrid();
          status.append(h('p', { class: 'muted small' }, 'Buscando en más fuentes…'));
        }).catch(() => {});
      }
      const res = await result;
      if (my !== token) return;
      if (!Array.isArray(res?.items)) throw new Error('No se pudo cargar el listado. Intenta de nuevo.');
      items = page === 1 ? (res.items.length ? res.items : items) : items.concat(res.items);
      loading = false;
      drawGrid();
      if (res.stale) status.append(h("p", { class: "muted small" }, "Mostrando resultados guardados mientras la fuente vuelve a responder."));
      if (res.failed && res.failed.length) status.append(h('p', { class: 'muted small' }, 'No respondieron: ' + res.failed.slice(0, 5).join(', ') + (res.failed.length > 5 ? '…' : '')));
      more.replaceChildren(...(res.hasNext ? [h('button', { class: 'btn', onClick: () => { page++; load(); } }, 'Cargar más')] : []));
    } catch (e) {
      if (my !== token) return;
      more.replaceChildren();
      const err = errorState(e, () => { loading = false; load(); });
      if (e.data && e.data.offline && !e.network) {
        err.append(h('p', { class: 'muted small' }, 'Si no hay internet, lo que descargaste sigue disponible en ',
          h('a', { href: '#/downloads' }, 'Descargas'), '.'));
      }
      if (page === 1) status.replaceChildren(err); else status.replaceChildren(err);
    } finally {
      controller.abort();
      if (my === token) loading = false;
    }
  }

  drawPills(); drawModes(); drawFilters();
  box.append(h('h1', null, 'Explorar'), pills, h('div', { style: { height: '10px' } }), form, filterBar, modeTabs, h('div', { style: { height: '16px' } }), grid, status, more);
  load();
  return () => {
    listingRequest?.abort();
    token++;
    hideSuggestions();
    document.removeEventListener('click', closeOnClick);
  };
}
