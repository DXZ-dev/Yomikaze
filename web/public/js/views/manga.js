import { state } from '../state.js';
import { get, put, post, del } from '../api.js';
import { h, icon, toast, spinner, errorState, cover, chapterLabel, fmtDate, modal, confirmDialog, matchBadge } from '../ui.js';
import { saveChapter, removeChapter, savedChapterIds } from '../offline.js';

const ACTIVE = new Set(['queued', 'downloading']);

export async function view(box, [idStr]) {
  const id = Number(idStr);
  let manga, chapters = [], stale = false, chapErr = null;
  let selecting = false;
  const selected = new Set();
  let saved = new Set();
  let poll = null, disposed = false;
  const deviceBusy = new Set();
  let headKey = -1;

  const head = h('div');
  const chBox = h('div');
  const altBox = h('div');
  const copyBox = h('div');
  box.append(head, altBox, copyBox, chBox);
  if (!state.offlineMode) {
    get(`/manga/${id}/server-copies`).then(({ copies }) => {
      if (!copies.length) return;
      copyBox.replaceChildren(h('div', { class: 'card srvcopy stack' }, h('b', null, icon('server'), ' Ya está descargado en el servidor'),
        h('div', { class: 'muted small' }, 'Estos capítulos se leen directo del servidor, sin depender de la fuente (más rápido y sin fallos):'),
        ...copies.map((c) => h('div', { class: 'altitem' }, h('div', { class: 'grow' }, h('b', null, c.sourceName), h('div', { class: 'muted small' }, c.title + ' · ' + c.chapters + ' capítulo(s) descargados')),
          h('a', { class: 'btn primary sm', href: '#/manga/' + c.mangaId }, 'Leer desde el servidor')))));
    }).catch(() => {});
  }
  head.append(spinner());

  async function loadManga(refresh = false, summary = false) {
    const r = await get(`/manga/${id}${refresh ? '?refresh=1' : summary ? '?summary=1' : ''}`);
    manga = r.manga;
    if (r.warning) toast('No se pudieron actualizar los datos: ' + r.warning);
    if (!summary) await loadLibSet();
  }

  async function loadChapters(refresh = false, initial) {
    try {
      const result = initial ? await initial : { data: await get(`/manga/${id}/chapters${refresh ? '?refresh=1' : ''}`) };
      if (result.error) throw result.error;
      const r = result.data;
      chapters = r.chapters; stale = r.stale; chapErr = null;
    } catch (e) { chapErr = e; }
    if (disposed) return;
    drawChapters();
    savedChapterIds().then((ids) => {
      if (disposed) return;
      saved = ids;
      drawChapters();
    }).catch(() => {});
    schedulePoll();
  }

  function schedulePoll() {
    clearTimeout(poll);
    if (disposed || !chapters.some((c) => ACTIVE.has(c.download))) return;
    poll = setTimeout(() => loadChapters(), 3000);
  }

  // ---------- header ----------
  function firstUnread() {
    const asc = [...chapters].reverse();
    const inProgress = asc.filter((c) => !c.read && c.page > 0).pop();
    return inProgress || asc.find((c) => !c.read) || null;
  }

  async function showCollections() {
    let cols;
    try { cols = (await get('/collections')).collections; } catch (e) { toast(e.message, 'error'); return; }
    const list = h('div', { class: 'stack' });
    const draw = () => list.replaceChildren(...(cols.length ? cols.map((c) => h('label', { class: 'chip toggle' + (c.mangaIds.includes(manga.id) ? ' active' : '') },
      h('input', { type: 'checkbox', checked: c.mangaIds.includes(manga.id), onChange: async (e) => {
        try {
          if (e.target.checked) { await put(`/collections/${c.id}/items/${manga.id}`, {}); c.mangaIds.push(manga.id); }
          else { await del(`/collections/${c.id}/items/${manga.id}`); c.mangaIds = c.mangaIds.filter((x) => x !== manga.id); }
          draw();
        } catch (x) { toast(x.message, 'error'); e.target.checked = !e.target.checked; }
      } }), icon('folder'), c.name)) : [h('p', { class: 'muted small' }, 'Aún no tienes colecciones. Crea la primera abajo (por ejemplo «Favoritos» o «Para el fin de semana»).')]));
    draw();
    const nm = h('input', { type: 'text', placeholder: 'Nueva colección…', maxLength: 40 });
    const add = async () => {
      if (!nm.value.trim()) return;
      try { const r = await post('/collections', { name: nm.value }); cols.push({ id: r.id, name: nm.value.trim(), count: 0, mangaIds: [] }); nm.value = ''; draw(); } catch (e) { toast(e.message, 'error'); }
    };
    nm.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); add(); } });
    await modal({ title: 'Colecciones', body: h('div', { class: 'stack' }, list, h('div', { class: 'row' }, nm, h('button', { class: 'btn primary', onClick: add }, 'Crear'))), actions: [{ label: 'Listo', value: true, class: 'primary' }] });
  }
  const isAdmin = state.user && state.user.role === 'admin';
  let libSet = null;
  async function loadLibSet() {
    libSet = null;
    if (manga && manga.inLibrary && !state.offlineMode) { try { libSet = await get(`/library/${id}/settings`); } catch { /* ignore */ } }
  }
  async function saveLibSet(patch) {
    const next = { notify: libSet.notify, autoDownload: libSet.autoDownload, status: libSet.status, ...patch };
    try { libSet = { ...libSet, ...(await put(`/library/${id}/settings`, next)) }; toast(patch.status !== undefined ? 'Estado guardado' : patch.notify !== undefined ? (next.notify ? 'Te avisaremos de capítulos nuevos' : 'Avisos silenciados') : (next.autoDownload ? 'Los capítulos nuevos se descargarán solos' : 'Descarga automática desactivada'), 'ok'); } catch (e) { toast(e.message, 'error'); }
    drawHead();
  }

  function drawHead() {
    const next = firstUnread();
    const anyRead = chapters.some((c) => c.read || c.page > 0);
    const zoneBtn = manga.inLibrary && (manga.zone === 'adult'
      ? h('button', { class: 'btn', onClick: () => moveZone('normal') }, 'Mover a zona normal')
      : state.prefs.adultEnabled && h('button', { class: 'btn', onClick: () => moveZone('adult') }, 'Mover a +18'));
    head.replaceChildren(
      h('a', { class: 'btn ghost sm', href: '#/library', style: { marginBottom: '12px' } }, icon('back'), 'Biblioteca'),
      h('div', { class: 'hero' },
        h('div', { class: 'cover' }, cover(manga)),
        h('div', { class: 'stack' },
          h('div', null,
            h('h1', { style: { marginBottom: '4px' } }, manga.title),
            h('div', { class: 'row wrap muted small' },
              h('span', { class: 'chip static' }, manga.sourceName),
              manga.adult && h('span', { class: 'badge adult' }, '+18'),
              manga.author && h('span', null, manga.author),
              manga.artist && manga.artist !== manga.author && h('span', null, '· ' + manga.artist),
              manga.status && h('span', null, '· ' + manga.status))),
          h('div', { class: 'row wrap' },
            next && h('a', { class: 'btn primary', href: '#/read/' + next.id }, icon('book'), (anyRead ? 'Continuar ' : 'Empezar · ') + chapterLabel(next).split(' — ')[0]),
            h('button', {
              class: 'btn ' + (manga.inLibrary ? '' : 'primary'),
              onClick: async () => {
                try {
                  if (manga.inLibrary) { await del('/library/' + id); toast('Quitado de la biblioteca'); } else { const r = await put('/library/' + id); toast(r.zone === 'adult' ? 'Guardado en la zona +18' : 'Añadido a la biblioteca', 'ok'); }
                  await loadManga(); drawHead();
                } catch (e) { toast(e.message, 'error'); }
              },
            }, icon(manga.inLibrary ? 'check' : 'plus'), manga.inLibrary ? 'En biblioteca' : 'Añadir a biblioteca'),
            zoneBtn,
            h('button', { class: 'btn icon-only', title: 'Actualizar', onClick: async () => { try { await loadManga(true); drawHead(); await loadChapters(true); toast('Actualizado', 'ok'); } catch (e) { toast(e.message, 'error'); } } }, icon('refresh')),
            h('button', { class: 'btn', onClick: async () => {
              const url = location.origin + '/m/' + id;
              try { if (navigator.share) { await navigator.share({ title: manga.title, text: 'Mira «' + manga.title + '» en Yomikaze', url }); return; } } catch (e) { if (e.name === 'AbortError') return; }
              try { await navigator.clipboard.writeText(url); toast('Enlace copiado: pégalo a tu amigo', 'ok'); } catch { prompt('Copia este enlace:', url); }
            } }, icon('share'), 'Compartir'),
            h('button', { class: 'btn', onClick: showAlternatives }, icon('swap'), 'Otras fuentes'),
            manga.inLibrary && !state.offlineMode && h('button', { class: 'btn', onClick: showCollections }, icon('folder'), 'Colecciones')),
          libSet && h('div', { class: 'row wrap lib-switches' },
            h('label', { class: 'chip shelf-pick' }, icon('book'), h('select', { 'aria-label': 'Estado de lectura', onChange: (e) => saveLibSet({ status: e.target.value }) },
              [['auto', 'Estado: automático'], ['reading', 'Leyendo'], ['plan', 'Por leer'], ['paused', 'En pausa'], ['completed', 'Leído'], ['dropped', 'Abandonado']].map(([v, l]) => h('option', { value: v, selected: libSet.status === v }, l)))),
            h('label', { class: 'chip toggle' + (libSet.notify ? ' active' : '') }, h('input', { type: 'checkbox', checked: libSet.notify, onChange: (e) => saveLibSet({ notify: e.target.checked }) }), icon('bell'), 'Avisar de capítulos nuevos'),
            isAdmin && h('label', { class: 'chip toggle' + (libSet.autoDownload ? ' active' : '') }, h('input', { type: 'checkbox', checked: libSet.autoDownload, onChange: (e) => saveLibSet({ autoDownload: e.target.checked }) }), icon('download'), 'Descargar automáticamente')),
          manga.genres.length > 0 && h('div', { class: 'row wrap' }, manga.genres.map((g) => h('span', { class: 'chip static' }, g))),
          manga.description && descBlock(manga.description))));
  }

  // Minimal, safe markdown (bold, italic, links, bullets): built with DOM nodes, never innerHTML.
  function inlineMd(line) {
    const out = []; const re = /\*\*(.+?)\*\*|\[([^\]]+)\]\((https?:\/\/[^)\s]+)\)|(?<![*\w])\*([^*\n]+)\*(?!\w)/g;
    let last = 0, m;
    while ((m = re.exec(line))) {
      if (m.index > last) out.push(line.slice(last, m.index));
      if (m[1] != null) out.push(h('strong', null, m[1]));
      else if (m[2] != null) out.push(h('a', { href: m[3], target: '_blank', rel: 'noopener noreferrer' }, m[2]));
      else out.push(h('em', null, m[4]));
      last = re.lastIndex;
    }
    if (last < line.length) out.push(line.slice(last));
    return out;
  }
  function renderMd(text) {
    const nodes = []; let list = null;
    for (const raw of String(text).replace(/\r/g, '').split('\n')) {
      const line = raw.trim();
      const li = /^[-*•]\s+(.*)$/.exec(line);
      if (li) { if (!list) { list = h('ul'); nodes.push(list); } list.append(h('li', null, ...inlineMd(li[1]))); continue; }
      list = null;
      if (line) nodes.push(h('p', null, ...inlineMd(line)));
    }
    return nodes;
  }

  function descBlock(text) {
    const d = h('div', { class: 'desc' }, ...renderMd(text));
    const long = text.length > 280;
    const btn = h('button', { class: 'btn ghost sm', onClick: () => { d.classList.toggle('open'); btn.textContent = d.classList.contains('open') ? 'Ver menos' : 'Ver más'; } }, 'Ver más');
    return h('div', null, d, long && btn);
  }

  async function moveZone(zone) {
    try { await put(`/library/${id}/zone`, { zone }); toast(zone === 'adult' ? 'Movido a la zona +18' : 'Movido a la zona normal', 'ok'); await loadManga(); drawHead(); } catch (e) { toast(e.message, 'error'); }
  }

  // ---------- alternatives ----------
  async function showAlternatives() {
    altBox.replaceChildren(h('div', { class: 'card altbox stack' }, h('h3', null, 'Otras fuentes'), spinner('Buscando este manga en otras fuentes…')));
    try {
      const { alternatives } = await get(`/manga/${id}/alternatives`);
      altBox.replaceChildren(h('div', { class: 'card altbox' },
        h('div', { class: 'row between' }, h('h3', { style: { margin: 0 } }, 'Otras fuentes'), h('button', { class: 'btn ghost sm icon-only', onClick: () => altBox.replaceChildren() }, icon('x'))),
        alternatives.length
          ? h('div', { style: { marginTop: '10px' } }, alternatives.map((a) => h('a', { class: 'altitem', href: '#/manga/' + a.mangaId, style: { color: 'inherit' } },
            h('div', { class: 'grow' }, h('div', { class: 'row wrap', style: { gap: '6px' } }, h('b', null, a.sourceName), matchBadge(a.match), a.downloaded && h('span', { class: 'badge ok', title: 'Capítulos guardados en el servidor' }, 'En el servidor')), h('div', { class: 'muted small' }, a.title)), icon('next'))))
          : h('p', { class: 'muted' }, 'No encontramos este manga en las demás fuentes.')));
    } catch (e) { altBox.replaceChildren(h('div', { class: 'card altbox' }, errorState(e, showAlternatives))); }
  }

  // ---------- chapters ----------
  function dlBadge(c) {
    if (c.download === 'done') return h('span', { class: 'badge ok', title: 'Descargado en el servidor' }, icon('server', 'sm'), ' ');
    if (c.download === 'error') return h('span', { class: 'badge adult', title: 'Error de descarga' }, '!');
    if (ACTIVE.has(c.download)) {
      const pct = c.dlTotal ? Math.round((c.dlPages / c.dlTotal) * 100) : 0;
      return h('span', { class: 'badge dim' }, c.download === 'queued' ? 'en cola' : pct + '%');
    }
    return null;
  }

  function chapterRow(c) {
    const pct = c.pageCount > 0 && c.page > 0 && !c.read ? Math.min(100, Math.round(((c.page + 1) / c.pageCount) * 100)) : 0;
    const chk = selecting && h('input', {
      type: 'checkbox', checked: selected.has(c.id),
      onClick: (e) => e.stopPropagation(),
      onChange: (e) => { e.target.checked ? selected.add(c.id) : selected.delete(c.id); drawBulk(); },
    });
    return h('div', {
      class: 'ch' + (c.read ? ' read' : ''),
      onClick: () => { if (selecting) { selected.has(c.id) ? selected.delete(c.id) : selected.add(c.id); drawChapters(); } else location.hash = '#/read/' + c.id; },
    },
    chk,
    h('div', { class: 'grow' },
      h('div', { class: 'name' }, chapterLabel(c)),
      h('div', { class: 'sub' }, [c.scanlator, fmtDate(c.publishedAt), c.lang && c.lang !== 'multi' ? c.lang.toUpperCase() : ''].filter(Boolean).join(' · ')),
      pct > 0 && h('div', { class: 'progressbar' }, h('i', { style: { width: pct + '%' } }))),
    dlBadge(c),
    saved.has(c.id) && h('span', { class: 'badge ok', title: 'Guardado en este dispositivo' }, icon('device', 'sm')),
    !selecting && rowMenu(c));
  }

  function rowMenu(c) {
    return h('button', {
      class: 'btn sm icon-only ghost', title: 'Opciones',
      onClick: async (e) => {
        e.stopPropagation();
        const r = await modal({
          title: chapterLabel(c), body: h('div'),
          actions: [
            { label: c.read ? 'Marcar no leído' : 'Marcar leído', value: c.read ? 'unread' : 'read' },
            ...(isAdmin ? [c.download === 'done' || ACTIVE.has(c.download)
              ? { label: 'Quitar del servidor', value: 'undl', class: 'danger' }
              : { label: 'Descargar en el servidor', value: 'dl' }] : []),
            saved.has(c.id) ? { label: 'Quitar del dispositivo', value: 'undev', class: 'danger' } : { label: 'Guardar en el dispositivo', value: 'dev' },
            { label: 'Cerrar', value: null, class: 'ghost' },
          ],
        });
        if (r) await bulk(r, [c.id]);
      },
    }, '⋯');
  }

  async function bulk(action, ids) {
    try {
      if (action === 'read' || action === 'unread') {
        await post('/chapters/read', { ids, read: action === 'read' });
      } else if (action === 'dl') {
        const r = await post('/downloads', { chapterIds: ids });
        toast(r.queued ? `${r.queued} capítulo(s) en cola. Se podrán leer sin internet.` : 'Ya estaban descargados', 'ok');
      } else if (action === 'undl') {
        for (const cid of ids) await del('/downloads/' + cid);
        toast('Descarga eliminada');
      } else if (action === 'dev') {
        await toDevice(ids);
      } else if (action === 'undev') {
        for (const cid of ids) await removeChapter(cid);
        toast('Eliminado del dispositivo');
      }
    } catch (e) { toast(e.message, 'error'); }
    selected.clear();
    await loadChapters();
  }

  async function toDevice(ids) {
    const todo = ids.filter((cid) => !saved.has(cid) && !deviceBusy.has(cid));
    if (!todo.length) { toast('Ya está guardado en este dispositivo'); return; }
    const t = toast(`Guardando ${todo.length} capítulo(s) en el dispositivo…`, '', 600000);
    let ok = 0;
    for (const [i, cid] of todo.entries()) {
      deviceBusy.add(cid);
      try {
        await saveChapter(cid, (d, total) => { t.textContent = `Guardando capítulo ${i + 1}/${todo.length} · página ${d}/${total}`; });
        ok++;
      } catch (e) { toast(e.message, 'error', 6000); } finally { deviceBusy.delete(cid); }
    }
    t.remove();
    if (ok) toast(`${ok} capítulo(s) guardados. Se leen aunque el servidor no esté disponible.`, 'ok', 5000);
  }

  const bulkBar = h('div', { class: 'row wrap', style: { marginBottom: '10px' } });
  function drawBulk() {
    const ids = [...selected];
    bulkBar.replaceChildren(
      h('span', { class: 'muted' }, ids.length + ' seleccionado(s)'),
      ...(ids.length ? [
        h('button', { class: 'btn sm', onClick: () => bulk('read', ids) }, 'Leído'),
        h('button', { class: 'btn sm', onClick: () => bulk('unread', ids) }, 'No leído'),
        isAdmin && h('button', { class: 'btn sm', onClick: () => bulk('dl', ids) }, icon('server'), 'Servidor'),
        h('button', { class: 'btn sm', onClick: () => bulk('dev', ids) }, icon('device'), 'Dispositivo'),
        isAdmin && h('button', { class: 'btn sm danger', onClick: () => bulk('undl', ids) }, icon('trash'), 'Quitar del servidor'),
      ] : []));
  }

  let chOpen = false, chFind = '';
  const CH_COMPACT = 12;
  function chapterList() {
    if (!chapters.length) return h('div', { class: 'empty' }, 'No hay capítulos legibles aquí en tus idiomas. Puede que la serie sea de licencia oficial (la fuente solo enlaza a la editorial), o que no exista en tus idiomas. Revisa Ajustes › Idiomas o pulsa "Otras fuentes".');
    const q = chFind.trim().toLowerCase();
    const matches = q ? chapters.filter((c) => (chapterLabel(c) + ' ' + (c.scanlator || '')).toLowerCase().includes(q)) : chapters;
    const compact = !q && !chOpen && !selecting && matches.length > CH_COMPACT + 2;
    const shown = compact ? matches.slice(0, CH_COMPACT) : matches;
    return h('div', null,
      chapters.length > 15 && h('div', { class: 'row', style: { marginBottom: '8px' } },
        h('input', { class: 'search chfind', type: 'search', placeholder: 'Buscar capítulo…', value: chFind, 'aria-label': 'Buscar capítulo',
          onInput: (e) => { chFind = e.target.value; const pos = e.target.selectionStart; drawChapters(); const i = chBox.querySelector('.chfind'); i.focus(); i.setSelectionRange(pos, pos); } })),
      shown.length ? h('div', { class: 'chlist' + (chOpen && matches.length > 40 ? ' capped' : '') }, shown.map(chapterRow)) : h('div', { class: 'empty' }, 'Ningún capítulo coincide.'),
      compact && h('div', { class: 'chmore' }, h('button', { class: 'btn', onClick: () => { chOpen = true; drawChapters(); } }, `Mostrar los ${matches.length - CH_COMPACT} restantes`)),
      !q && chOpen && matches.length > CH_COMPACT + 2 && h('div', { class: 'chmore' }, h('button', { class: 'btn ghost', onClick: () => { chOpen = false; drawChapters(); } }, 'Contraer lista')));
  }

  function drawChapters() {
    if (chapErr) {
      chBox.replaceChildren(h('h2', null, 'Capítulos'), errorState(chapErr, () => { chBox.replaceChildren(spinner()); loadChapters(true); }));
      return;
    }
    const unread = chapters.filter((c) => !c.read);
    chBox.replaceChildren(
      h('div', { class: 'row between wrap', style: { marginBottom: '10px' } },
        h('h2', { style: { margin: 0 } }, `${chapters.length} capítulo(s)`, stale && h('span', { class: 'badge dim', style: { marginLeft: '8px' }, title: 'Sin conexión: mostrando lo guardado' }, 'sin conexión')),
        h('div', { class: 'row wrap' },
          unread.length > 0 && h('button', { class: 'btn sm', onClick: () => bulk(isAdmin ? 'dl' : 'dev', unread.slice(0, 200).map((c) => c.id)) }, icon('download'), isAdmin ? 'Descargar no leídos' : 'Guardar no leídos en el dispositivo'),
          h('button', { class: 'btn sm', onClick: () => { selecting = !selecting; selected.clear(); drawChapters(); } }, icon('list'), selecting ? 'Cancelar' : 'Seleccionar'),
          selecting && h('button', { class: 'btn sm', onClick: () => { chapters.forEach((c) => selected.add(c.id)); drawChapters(); } }, 'Todos'))),
      ...(selecting ? [bulkBar] : []),
      chapterList());
    if (selecting) drawBulk();
    const nid = (firstUnread() || {}).id || 0;
    if (nid !== headKey) { headKey = nid; drawHead(); } // avoid collapsing the description on every poll
  }

  const initial = get(`/manga/${id}/chapters`).then((data) => ({ data }), (error) => ({ error }));
  try {
    await loadManga(false, true);
  } catch (e) {
    box.replaceChildren(errorState(e, () => location.reload()));
    return;
  }
  drawHead();
  chBox.append(spinner());
  loadChapters(false, initial);
  loadManga().then(() => { if (!disposed) drawHead(); }).catch(() => {});
  return () => { disposed = true; clearTimeout(poll); };
}
