import { state, readerPrefs, saveReaderPrefs } from '../state.js';
import { get, api } from '../api.js';
import { h, icon, toast, spinner, chapterLabel, numStr, matchBadge } from '../ui.js';
import { deviceInfo, recordProgress, queueProgress } from '../offline.js';

export async function view(box, [idStr], ctx) {
  const id = Number(idStr);
  const prefs = readerPrefs();
  const globalMode = prefs.mode;           // default mode; a series may override it
  const SERIES = 'mangaku.reader.series';  // { mangaId: 'webtoon' | 'paged' }
  const persist = () => saveReaderPrefs({ ...prefs, mode: globalMode });
  const seriesModes = () => { try { return JSON.parse(localStorage.getItem(SERIES) || '{}'); } catch { return {}; } };
  const startLast = ctx.query.get('p') === 'last';
  const resume = ctx.query.has('resume') ? Number(ctx.query.get('resume')) : NaN;
  const fallbackFrom = ctx.query.has('fallback') ? Number(ctx.query.get('from')) : 0;
  let automaticFallbackAttempted = false;
  const alternativeRequest = new AbortController();
  let preparedAlternatives;
  function fetchAlternatives() {
    return get('/chapters/' + id + '/alternatives', { signal: alternativeRequest.signal });
  }
  let info = null, count = 0, cur = 0;
  let disposed = false, uiHidden = false, saveTimer = null, lastSaved = -1, hideTimer = null;
  let panel = null, settingsEl = null, pill = null, endCleanup = () => {};
  let pageEls = [], observer = null, scrollRaf = 0;
  const retries = {};
  const preloaded = new Map();

  const root = h('div', { class: 'reader' });
  const stage = h('div', { style: { flex: '1', display: 'flex', minHeight: '0', position: 'relative' } });
  const titleEl = h('div', { class: 'ttl' }, h('b', null, 'Cargando…'), h('span'));
  const slider = h('input', { type: 'range', min: 0, max: 0, value: 0, 'aria-label': 'Página', onPointerdown: () => { sliding = true; }, onChange: () => { sliding = false; } });
  window.addEventListener('pointerup', () => { setTimeout(() => { sliding = false; }, 400); });
  const label = h('span', { style: { minWidth: '64px', textAlign: 'center', fontVariantNumeric: 'tabular-nums' } }, '– / –');
  const prevBtn = h('button', { class: 'btn sm', title: 'Capítulo anterior', onClick: () => goChapter(info && info.prev, true) }, icon('back'), 'Cap.');
  const nextBtn = h('button', { class: 'btn sm', title: 'Capítulo siguiente', onClick: () => advanceChapter() }, 'Cap.', icon('next'));
  const backBtn = h('button', { class: 'btn sm icon-only', title: 'Volver', onClick: goBack }, icon('back'));
  const setBtn = h('button', { class: 'btn sm icon-only', title: 'Ajustes del lector', onClick: toggleSettings }, icon('sliders'));
  const fsBtn = h('button', { class: 'btn sm icon-only', title: 'Pantalla completa', onClick: () => { document.fullscreenElement ? document.exitFullscreen() : root.requestFullscreen?.(); } }, '⛶');
  const MIN_ZOOM = 0.5, MAX_ZOOM = 3;
  const zoomLbl = h('button', { class: 'btn sm zoom-lbl', title: 'Tamaño original (0)', onClick: () => animateZoom(1) }, '100%');
  const zoomOut = h('button', { class: 'btn sm icon-only', title: 'Alejar el manga (−)', 'aria-label': 'Alejar', onClick: () => stepZoom(-1) }, icon('minus'));
  const zoomIn = h('button', { class: 'btn sm icon-only', title: 'Acercar el manga (+)', 'aria-label': 'Acercar', onClick: () => stepZoom(1) }, icon('plus'));
  const zoomBox = h('div', { class: 'zoombox', role: 'group', 'aria-label': 'Zoom del manga' }, zoomOut, zoomLbl, zoomIn);
  const listBtn = h('button', { class: 'btn sm icon-only', title: 'Capítulos (C)', 'aria-label': 'Capítulos', onClick: () => toggleDrawer() }, icon('list'));
  const top = h('div', { class: 'bar top' }, backBtn, titleEl, listBtn, zoomBox, fsBtn, setBtn);
  const rprog = h('div', { class: 'rprog' }, h('i'));
  const pagepill = h('div', { class: 'pagepill', 'aria-hidden': 'true' });
  let sliding = false;
  const bottom = h('div', { class: 'bar bottom' }, prevBtn, slider, label, nextBtn);
  root.append(stage, rprog, top, bottom, pagepill);
  document.body.classList.add('reading');
  document.body.append(root);

  const pageUrl = (n) => `/api/chapters/${id}/pages/${n}?reader=1`;
  const clamp = (n) => Math.max(0, Math.min(count - 1, n));
  const inDevice = () => !!(info && info.device);

  function goBack() {
    if (state.offlineMode || inDevice()) location.hash = '#/downloads';
    else if (info) location.hash = '#/manga/' + info.manga.id;
    else history.length > 1 ? history.back() : (location.hash = '#/library');
  }

  function goChapter(cid, last) {
    if (!cid) { toast(last ? 'Es el primer capítulo' : 'No hay más capítulos', ''); return; }
    saveNow(true);
    location.hash = `#/read/${cid}${last ? '?p=last' : ''}`;
  }

  // ---------- reading progress ----------
  function scheduleSave() { clearTimeout(saveTimer); saveTimer = setTimeout(() => saveNow(false), 700); }

  async function saveNow(keepalive) {
    clearTimeout(saveTimer);
    if (!info || !count) return;
    const read = cur >= count - 1;
    if (cur === lastSaved && !read) return;
    lastSaved = cur;
    recordProgress(id, cur, read);
    if (inDevice() || state.serverDown) { queueProgress(id, cur, read).catch(() => {}); return; }
    try {
      await api(`/chapters/${id}/progress`, { method: 'PUT', body: { page: cur, read, ...(Number.isSafeInteger(fallbackFrom) && fallbackFrom > 0 ? { fallbackFrom } : {}) }, keepalive });
    } catch (e) {
      if (e.network) queueProgress(id, cur, read).catch(() => {});
    }
  }

  // ---------- chrome ----------
  function setUI(visible) {
    uiHidden = !visible;
    root.classList.toggle('ui-hidden', uiHidden);
    if (uiHidden && settingsEl) closeSettings();
  }
  const toggleUI = () => setUI(uiHidden);

  function paintHeader() {
    const c = info.chapter;
    titleEl.replaceChildren(h('b', null, info.manga.title), h('span', null, chapterLabel(c) + (inDevice() ? ' · guardado en el dispositivo' : ' · ' + (info.manga.sourceName || ''))));
    prevBtn.disabled = !info.prev; nextBtn.disabled = !info.next && inDevice();

    slider.max = Math.max(0, count - 1);
    slider.dir = prefs.mode === 'paged' && prefs.dir === 'rtl' ? 'rtl' : 'ltr';
  }

  function setProg(f) { rprog.firstChild.style.transform = `scaleX(${Math.max(0, Math.min(1, f))})`; }
  function paintPos() {
    slider.value = cur;
    label.textContent = `${cur + 1} / ${count}`;
    pagepill.textContent = `${cur + 1}/${count}`;
    if (!root.querySelector('.webtoon')) setProg(count > 1 ? cur / (count - 1) : 1);
  }

  // ---------- settings sheet ----------
  function closeSettings() { settingsEl && settingsEl.remove(); settingsEl = null; }
  function toggleSettings() {
    if (settingsEl) { closeSettings(); return; }
    settingsEl = h('div', { class: 'settings sheet', role: 'dialog', 'aria-label': 'Ajustes del lector' });
    renderSheet();
    root.append(settingsEl);
  }
  function renderSheet() {
    if (!settingsEl) return;
    const keep = settingsEl.scrollTop;
    const seg = (key, opts, after) => {
      const wrap = h('div', { class: 'seg', role: 'group' });
      const paint = () => wrap.querySelectorAll('button').forEach((b) => b.classList.toggle('on', String(b.dataset.v) === String(prefs[key])));
      opts.forEach(([v, l]) => wrap.append(h('button', { class: 'seg-btn', dataset: { v: String(v) }, onClick: () => {
        prefs[key] = typeof v === 'number' ? v : v; persist(); paint();
        if (after) after(v); else { applyFit(); applyComfort(); rebuild(); renderSheet(); }
      } }, l)));
      paint();
      return wrap;
    };
    const group = (title, ...kids) => h('section', { class: 'sgroup' }, h('h4', null, title), ...kids);
    const line = (label, ctl) => h('div', { class: 'sline' }, h('span', null, label), ctl);
    const sw = (key, label, after) => h('label', { class: 'sline switch' }, h('span', null, label),
      h('input', { type: 'checkbox', checked: !!prefs[key], onChange: (e) => { prefs[key] = e.target.checked; persist(); after && after(); } }));
    const modeSeg = h('div', { class: 'seg' }, [['webtoon', 'Scroll continuo'], ['paged', 'Página a página']].map(([v, l]) =>
      h('button', { class: 'seg-btn' + (prefs.mode === v ? ' on' : ''), onClick: () => {
        prefs.mode = v;
        const m = seriesModes(); if (info) m[info.manga.id] = v; localStorage.setItem(SERIES, JSON.stringify(m));
        rebuild(); renderSheet();
      } }, l)));
    settingsEl.replaceChildren(
      h('div', { class: 'grip', onClick: closeSettings }),
      h('div', { class: 'row between', style: { marginBottom: '4px' } }, h('b', null, 'Ajustes del lector'), h('button', { class: 'btn sm ghost icon-only', 'aria-label': 'Cerrar', onClick: closeSettings }, icon('x'))),
      group('Lectura', modeSeg, h('p', { class: 'muted small', style: { margin: '6px 0 0' } }, 'Se recuerda para esta serie: lee el webtoon en vertical y el manga página a página.'),
        ...(prefs.mode === 'paged' ? [line('Dirección', seg('dir', [['rtl', '← Manga'], ['ltr', 'Cómic →']])), line('Ajuste', seg('fit', [['screen', 'Pantalla'], ['width', 'Ancho'], ['orig', 'Original']]))]
          : [line('Ancho de columna', seg('wide', [['600', 'Estrecho'], ['900', 'Medio'], ['1400', 'Ancho'], ['100%', 'Completo']])),
            line('Autodesplazamiento', seg('scroll', [[0, 'No'], [1, 'Lento'], [2, 'Normal'], [3, 'Rápido']], () => { autoScroll(); renderSheet(); }))]),
        sw('autoNext', 'Pasar al siguiente capítulo automáticamente')),
      group('Pantalla', line('Brillo', slide('bright', 30, 100, 5, '%')), line('Filtro cálido', slide('warm', 0, 100, 5, '%')),
        line('Fondo', seg('bg', [['#000000', 'Negro'], ['#1a1b22', 'Gris'], ['#f4f1ea', 'Papel'], ['#ffffff', 'Blanco']], () => { applyComfort(); renderSheet(); })),
        sw('wake', 'Mantener la pantalla encendida', wakeLock)),
      group('Atajos', h('div', { class: 'keys small' }, [['+ − 0', 'Zoom del manga'], ['Rueda · ↑ ↓', 'Desplazar'], ['Espacio', 'Bajar una pantalla'], ['← →', 'Página anterior / siguiente'], ['C', 'Lista de capítulos'], ['F', 'Pantalla completa'], ['A', 'Autodesplazamiento'], ['Doble clic', 'Zoom rápido']]
        .map(([k, d]) => h('div', { class: 'krow' }, h('kbd', null, k), h('span', { class: 'muted' }, d))))));
    settingsEl.scrollTop = keep;
  }

  function slide(key, min, max, step, unit) {
    const out = h('span', { class: 'muted small' }, prefs[key] + unit);
    return h('div', { class: 'row', style: { gap: '10px' } },
      h('input', { type: 'range', min, max, step, value: prefs[key], style: { flex: 1 }, onInput: (e) => { prefs[key] = Number(e.target.value); out.textContent = prefs[key] + unit; applyComfort(); }, onChange: () => persist() }), out);
  }

  // ---------- chapter drawer ----------
  let drawer = null;
  async function toggleDrawer() {
    if (drawer) { drawer.remove(); drawer = null; return; }
    if (!info || inDevice() || state.offlineMode) { toast('La lista de capítulos necesita conexión con el servidor'); return; }
    const list = h('div', { class: 'dr-list' }, spinner());
    drawer = h('div', { class: 'drawer', role: 'dialog', 'aria-label': 'Capítulos' },
      h('div', { class: 'row between' }, h('b', null, info.manga.title), h('button', { class: 'btn sm ghost icon-only', 'aria-label': 'Cerrar', onClick: toggleDrawer }, icon('x'))), list);
    root.append(drawer);
    try {
      const { chapters } = await get(`/manga/${info.manga.id}/chapters`);
      if (!drawer) return;
      list.replaceChildren(...chapters.map((c) => h('a', { class: 'dr-item' + (c.id === id ? ' cur' : '') + (c.read ? ' read' : ''), href: '#/read/' + c.id, onClick: () => saveNow(true) },
        h('span', null, chapterLabel(c)), c.read ? icon('check') : (c.page > 0 ? h('span', { class: 'badge dim' }, 'pág. ' + (c.page + 1)) : null))));
      list.querySelector('.cur')?.scrollIntoView({ block: 'center' });
    } catch (e) { list.replaceChildren(h('p', { class: 'error' }, e.message)); }
  }

  // ---------- comfort: brightness, warm filter, background, wake lock, auto-scroll ----------
  const warmEl = h('div', { class: 'warm', 'aria-hidden': 'true' });
  root.append(warmEl);
  let wake = null, scrollRaf2 = 0;
  function applyComfort() {
    stage.style.filter = prefs.bright < 100 ? `brightness(${prefs.bright}%)` : '';
    warmEl.style.background = prefs.warm ? `rgba(255,140,30,${(prefs.warm / 100) * 0.4})` : 'transparent';
    root.style.background = prefs.bg;
    root.style.setProperty('--wt-w', /^\d+$/.test(String(prefs.wide)) ? prefs.wide + 'px' : '100%');
    root.classList.toggle('light-bg', prefs.bg === '#ffffff' || prefs.bg === '#f4f1ea');
  }
  async function wakeLock() {
    try {
      if (prefs.wake && 'wakeLock' in navigator && !document.hidden && !wake) {
        wake = await navigator.wakeLock.request('screen');
        wake.addEventListener('release', () => { wake = null; });
      } else if (!prefs.wake && wake) { await wake.release(); wake = null; }
    } catch { /* not allowed: ignore */ }
  }
  const onVis = () => { if (!document.hidden) wakeLock(); };
  document.addEventListener('visibilitychange', onVis);
  function autoScroll() {
    cancelAnimationFrame(scrollRaf2);
    cancelAnimationFrame(zoomFrame);
    cancelAnimationFrame(gestureFrame);
    clearTimeout(zoomSave);
    const wt = stage.querySelector('.webtoon');
    if (wt) wt.classList.toggle('autoscroll', !!prefs.scroll);
    if (!prefs.scroll || !wt || disposed) return;
    const step = () => {
      if (disposed || !prefs.scroll || !wt.isConnected) return;
      wt.scrollTop += [0, 0.6, 1.4, 2.6][prefs.scroll] || 0;
      scrollRaf2 = requestAnimationFrame(step);
    };
    scrollRaf2 = requestAnimationFrame(step);
  }
  applyComfort(); wakeLock();
  queueMicrotask(() => setZoom(prefs.zoom || 1));

  // ---------- zoom of the manga itself (not the browser page) ----------
  const clampZoom = (value) => Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, value));
  let zoomFrame = 0, zoomTarget = null, zoomSave = 0;
  function animateZoom(next) {
    zoomTarget = clampZoom(next);
    cancelAnimationFrame(zoomFrame);
    const from = prefs.zoom || 1;
    const to = zoomTarget;
    if (matchMedia('(prefers-reduced-motion: reduce)').matches) {
      setZoom(to, false);
      zoomTarget = null;
      persist();
      return;
    }
    const start = performance.now();
    const tick = (now) => {
      const progress = Math.min(1, (now - start) / 150);
      setZoom(from + (to - from) * (1 - (1 - progress) ** 2), false);
      if (progress < 1) zoomFrame = requestAnimationFrame(tick);
      else { zoomFrame = 0; zoomTarget = null; persist(); }
    };
    zoomFrame = requestAnimationFrame(tick);
  }
  function stepZoom(dir) {
    const current = zoomTarget ?? (prefs.zoom || 1);
    animateZoom(current * 1.05 ** dir);
  }
  function setZoom(z, save = true) {
    z = clampZoom(z);
    if (Math.abs(z - (prefs.zoom || 1)) < 1e-6 && zoomLbl.dataset.init) return;
    prefs.zoom = z; if (save) persist();
    zoomLbl.dataset.init = '1';
    zoomLbl.textContent = Math.round(z * 100) + '%';
    zoomOut.disabled = z <= MIN_ZOOM; zoomIn.disabled = z >= MAX_ZOOM;
    zoomLbl.classList.toggle('on', Math.abs(z - 1) > 0.01);
    const wt = stage.querySelector('.webtoon');
    if (wt) {
      // keep the same spot of the manga in the middle of the screen
      const mid = wt.getBoundingClientRect().top + wt.clientHeight / 2;
      const el = pageEls.find((e) => { const r = e.getBoundingClientRect(); return r.bottom > mid; }) || pageEls[cur];
      if (!el) return;
      const r0 = el.getBoundingClientRect(), frac = r0.height ? (mid - r0.top) / r0.height : 0;
      relayout();
      const r1 = el.getBoundingClientRect();
      wt.scrollTop += (r1.top + frac * r1.height) - mid;
    } else paintZoomPaged();
  }
  let paintZoomPaged = () => {};
  let pinch = null, gestureFrame = 0, gestureZoom = null;
  function queueGestureZoom(next) {
    cancelAnimationFrame(zoomFrame);
    zoomTarget = null;
    gestureZoom = clampZoom(next);
    if (!gestureFrame) {
      gestureFrame = requestAnimationFrame(() => {
        gestureFrame = 0;
        setZoom(gestureZoom, false);
        gestureZoom = null;
      });
    }
    clearTimeout(zoomSave);
    zoomSave = setTimeout(persist, 160);
  }
  root.addEventListener('wheel', (event) => {
    if (!event.ctrlKey || !event.deltaY) return;
    event.preventDefault();
    const pixels = event.deltaY * (event.deltaMode === 1 ? 16 : event.deltaMode === 2 ? root.clientHeight : 1);
    const delta = Math.max(-100, Math.min(100, pixels));
    queueGestureZoom((gestureZoom ?? (prefs.zoom || 1)) * Math.exp(-delta * .0008));
  }, { passive: false });

  const dist = (touches) => Math.hypot(touches[0].clientX - touches[1].clientX, touches[0].clientY - touches[1].clientY);
  root.addEventListener('touchstart', (event) => {
    if (event.touches.length === 2) pinch = { d: Math.max(1, dist(event.touches)), z: prefs.zoom || 1 };
  }, { passive: true });
  root.addEventListener('touchmove', (event) => {
    if (!pinch || event.touches.length !== 2) return;
    if (event.cancelable) event.preventDefault();
    queueGestureZoom(pinch.z * (dist(event.touches) / pinch.d) ** .75);
  }, { passive: false });
  for (const type of ['touchend', 'touchcancel']) {
    root.addEventListener(type, (event) => { if (event.touches.length < 2) pinch = null; }, { passive: true });
  }
  root.addEventListener('dblclick', (e) => {
    if (prefs.mode !== 'webtoon' || e.target.closest('.bar, .settings, .drawer, .panel')) return;
    window.getSelection()?.removeAllRanges();
    animateZoom((prefs.zoom || 1) > 1.05 ? 1 : 1.25);
  });

  function applyFit() {
    root.classList.remove('fit-screen', 'fit-width', 'fit-orig');
    root.classList.add('fit-' + prefs.fit);
  }

  // ---------- errors & source fallback ----------
  function closePanel() { panel && panel.remove(); panel = null; }

  function showPill(reason) {
    if (pill || inDevice()) return;
    pill = h('button', { class: 'fallback-pill', onClick: () => { pill.remove(); pill = null; openFallback(reason); } }, '⚠ Este capítulo no carga · Probar otra fuente');
    root.append(pill);
  }

  let checkingContinuation = false;
  async function advanceChapter() {
    if (!info) return;
    if (info.next) { goChapter(info.next, false); return; }
    if (inDevice() || checkingContinuation || info.placeholder) return;
    checkingContinuation = true;
    nextBtn.disabled = true;
    try {
      const { alternatives } = await get('/chapters/' + id + '/alternatives?next=1');
      if (disposed) return;
      const backup = alternatives.find((entry) => entry.hasChapter && entry.match === 'exact');
      if (backup) goChapter(backup.chapterId, false);
      else toast('El siguiente capítulo aún no está disponible.', '', 2500);
    } catch {
      if (!disposed) toast('No se pudieron comprobar las fuentes de respaldo.', '', 2500);
    } finally {
      checkingContinuation = false;
      if (!disposed) nextBtn.disabled = false;
    }
  }

  async function openFallback(reason, automatic = false) {
    if (automatic && (automaticFallbackAttempted || ctx.query.has('fallback'))) automatic = false;
    if (automatic) automaticFallbackAttempted = true;
    closePanel();
    const boxEl = h('div', { class: 'box stack' });
    panel = h('div', { class: 'panel' }, boxEl);
    root.append(panel);
    const mid = info ? info.manga.id : 0;
    const actions = () => h('div', { class: 'row wrap', style: { justifyContent: 'flex-end' } },
      h('button', { class: 'btn ghost', onClick: closePanel }, 'Cerrar'),
      h('button', { class: 'btn', onClick: () => { closePanel(); load(); } }, icon('refresh'), 'Reintentar'),
      mid ? h('a', { class: 'btn', href: '#/manga/' + mid }, 'Ir a la serie') : null);
    boxEl.append(h('h2', null, 'No se pudo cargar el capítulo'),
      h('p', { class: 'muted' }, reason || 'La fuente actual no responde o el capítulo no está disponible.'),
      spinner(info?.placeholder ? 'Buscando la serie en otras fuentes…' : 'Buscando este mismo capítulo en otras fuentes…'));
    try {
      const { alternatives, chapterNumber } = (await preparedAlternatives) ?? await fetchAlternatives();
      if (disposed || !panel) return;
      const withCh = alternatives.filter((a) => a.hasChapter);
      const match = withCh.find((a) => a.match === 'exact');
      if (automatic && chapterNumber != null && match && !new URLSearchParams(location.hash.split('?')[1]).has('fallback')) {
        const position = count > 0 ? cur / count : null;
        saveNow(true);
        location.replace('#/read/' + match.chapterId + '?fallback=1&from=' + id + (position == null ? '' : '&resume=' + position));
        return;
      }
      const without = alternatives.filter((a) => !a.hasChapter);
      boxEl.replaceChildren(...[
        h('h2', null, 'No se pudo cargar el capítulo'),
        h('p', { class: 'muted' }, reason || 'La fuente actual no responde o el capítulo no está disponible.'),
        withCh.length
          ? h('div', null, h('h3', null, chapterNumber == null ? 'Capítulos disponibles en otras fuentes' : 'Puedes leer el capítulo ' + numStr(chapterNumber) + ' en:'),
            withCh.map((a) => h('div', { class: 'altitem' },
              h('div', { class: 'grow' }, h('div', { class: 'row wrap', style: { gap: '6px' } }, h('b', null, a.sourceName), matchBadge(a.match), a.downloaded && h('span', { class: 'badge ok', title: 'Capítulos guardados en el servidor' }, 'En el servidor')), h('div', { class: 'muted small' }, a.title + ' · ' + chapterLabel({ number: a.chapterNumber, title: a.chapterTitle }))),
              h('a', { class: 'btn primary sm', href: '#/read/' + a.chapterId }, a.downloaded ? 'Leer del servidor' : 'Leer aquí'))))
          : h('p', null, chapterNumber == null ? 'La fuente no indicó el número real. Abre la serie en otra fuente para elegir un capítulo.' : 'No encontramos una copia con páginas disponibles para este capítulo.'),
        without.length > 0 && h('div', null, h('h3', null, 'Otras fuentes con la serie'),
          without.map((a) => h('div', { class: 'altitem dim' },
            h('div', { class: 'grow' }, h('div', { class: 'row wrap', style: { gap: '6px' } }, h('b', null, a.sourceName), matchBadge(a.match)), h('div', { class: 'muted small' }, a.title)),
            h('a', { class: 'btn sm', href: '#/manga/' + a.mangaId }, 'Ver serie')))),
        actions()].filter(Boolean));
    } catch (e) {
      if (disposed || !panel) return;
      boxEl.replaceChildren(h('h2', null, 'No se pudo cargar el capítulo'),
        h('p', { class: 'error' }, e.network ? 'Sin conexión con el servidor. Puedes leer lo guardado en Descargas › Dispositivo.' : e.message), actions());
    }
  }

  function onPageError(n, el) {
    const tries = (retries[n] = (retries[n] || 0) + 1);
    if (n === cur && !inDevice() && !ctx.query.has('fallback') && !preparedAlternatives) {
      // Resolve metadata while the original image retries.
      preparedAlternatives = fetchAlternatives().catch(() => null);
    }
    if (tries <= 2) {
      setTimeout(() => { if (!disposed) el.src = pageUrl(n) + '&r=' + tries; }, 1200 * tries);
      return;
    }
    if (el.dataset && el.dataset.n !== undefined && el.parentNode && !el.parentNode.querySelector(`.retry[data-n="${n}"]`)) {
      el.after(h('button', { class: 'retry btn', dataset: { n }, onClick: (e) => { e.currentTarget.remove(); retries[n] = 0; el.src = pageUrl(n) + '&r=' + Date.now(); } }, icon('refresh'), `Reintentar la página ${n + 1}`));
    }
    if (inDevice()) toast('No se pudo leer la página ' + (n + 1) + ' guardada en el dispositivo', 'error');
    else fallbackForPage(n);
  }

  function fallbackForPage(n) {
    if (inDevice() || n !== cur || (retries[n] || 0) <= 2) return;
    const reason = 'Las imágenes de este capulo no cargan desde ' + (info.manga.sourceName || 'la fuente') + '.';
    if (automaticFallbackAttempted || ctx.query.has('fallback')) {
      showPill(reason);
      return;
    }
    openFallback(reason, true);
  }

  // ---------- paged mode ----------
  function buildPaged(start) {
    const img = h('img', { alt: '', draggable: false, fetchPriority: 'high', decoding: 'async' });
    const spin = h('div', { class: 'loading' }, h('div', { class: 'spinner' }));
    const pager = h('div', { class: 'pager' }, img, spin);
    paintZoomPaged = () => {
      const z = prefs.zoom || 1;
      pager.classList.toggle('zoomed', z !== 1);
      if (z === 1 || !img.naturalWidth) { img.style.width = img.style.maxWidth = img.style.maxHeight = img.style.height = ''; return; }
      const base = prefs.fit === 'width' ? pager.clientWidth / img.naturalWidth : prefs.fit === 'orig' ? 1 : Math.min(pager.clientWidth / img.naturalWidth, pager.clientHeight / img.naturalHeight);
      img.style.maxWidth = img.style.maxHeight = 'none'; img.style.height = 'auto';
      img.style.width = Math.round(img.naturalWidth * base * z) + 'px';
    };
    img.addEventListener('load', () => {
      if (lastSaved < 0 && !info.chapter.read) saveNow(false);
      spin.style.display = 'none';
      paintZoomPaged();
      preload(cur + 1);
      preload(cur + 2);
      // very long strips: fit the width and let the reader scroll inside the page
      pager.classList.toggle('tall', img.naturalHeight / Math.max(1, img.naturalWidth) > 2.2);
      pager.scrollTop = 0;
    });
    img.addEventListener('error', () => onPageError(cur, img));
    const forward = () => (cur < count - 1 ? show(cur + 1) : advanceChapter());
    const backward = () => (cur > 0 ? show(cur - 1) : goChapter(info.prev, true));
    const rtl = prefs.dir === 'rtl';
    stage.append(pager);

    // taps: left / centre / right thirds
    pager.addEventListener('click', (e) => {
      const x = e.clientX / window.innerWidth;
      if (x < 0.3) (rtl ? forward : backward)(); else if (x > 0.7) (rtl ? backward : forward)(); else toggleUI();
    });

    // mouse wheel: scroll inside long pages, otherwise flip pages
    let wheelLock = 0;
    pager.addEventListener('wheel', (e) => {
      if (e.ctrlKey) return;
      e.preventDefault();
      const scrollable = pager.scrollHeight > pager.clientHeight + 2;
      const down = e.deltaY > 0;
      if (scrollable) {
        const atEnd = down ? pager.scrollTop + pager.clientHeight >= pager.scrollHeight - 2 : pager.scrollTop <= 1;
        if (!atEnd) { pager.scrollTop += e.deltaY; return; }
      }
      const now = Date.now();
      if (now - wheelLock < 420 || Math.abs(e.deltaY) < 4) return;
      wheelLock = now;
      down ? forward() : backward();
    }, { passive: false });

    // touch: horizontal swipe flips; vertical swipe past the edge of a long page flips
    let tx = 0, ty = 0, edge = 0;
    pager.addEventListener('touchstart', (e) => {
      tx = e.touches[0].clientX; ty = e.touches[0].clientY;
      edge = pager.scrollHeight <= pager.clientHeight + 2 ? 3 : (pager.scrollTop <= 1 ? 1 : 0) | (pager.scrollTop + pager.clientHeight >= pager.scrollHeight - 2 ? 2 : 0);
    }, { passive: true });
    pager.addEventListener('touchend', (e) => {
      if (pinch || e.touches.length) return;
      const dx = e.changedTouches[0].clientX - tx, dy = e.changedTouches[0].clientY - ty;
      if (Math.abs(dx) > 60 && Math.abs(dx) > Math.abs(dy) * 1.5) { ((dx < 0) === rtl ? backward : forward)(); return; }
      if (Math.abs(dy) > 70 && Math.abs(dy) > Math.abs(dx) * 1.5) {
        if (dy < 0 && (edge & 2)) forward(); else if (dy > 0 && (edge & 1)) backward();
      }
    }, { passive: true });

    function show(n) {
      cur = clamp(n);
      spin.style.display = '';
      img.src = pageUrl(cur);
      pager.scrollTop = 0;
      paintPos();
      scheduleSave();
      if (cur >= count - 1 && !info.next) toast('Fin del capítulo', 'ok', 1800);
    }
    root._show = show;
    root._key = (e) => {
      const room = pager.scrollHeight > pager.clientHeight + 2;
      if (e.key === 'ArrowRight') { e.preventDefault(); (rtl ? backward : forward)(); }
      else if (e.key === 'ArrowLeft') { e.preventDefault(); (rtl ? forward : backward)(); }
      else if (e.key === 'ArrowDown' || e.key === ' ' || e.key === 'PageDown') {
        e.preventDefault();
        if (room && pager.scrollTop + pager.clientHeight < pager.scrollHeight - 2) pager.scrollBy({ top: pager.clientHeight * 0.85, behavior: 'smooth' }); else forward();
      } else if (e.key === 'ArrowUp' || e.key === 'PageUp') {
        e.preventDefault();
        if (room && pager.scrollTop > 1) pager.scrollBy({ top: -pager.clientHeight * 0.85, behavior: 'smooth' }); else backward();
      }
    };
    show(start);
  }

  function preload(n) {
    if (n < 0 || n >= count || preloaded.has(n)) return;
    const im = new Image();
    im.fetchPriority = 'low';
    im.src = pageUrl(n);
    preloaded.set(n, im);
    if (preloaded.size > 12) preloaded.delete(preloaded.keys().next().value);
  }

  // ---------- continuous scroll mode ----------
  // Pages are laid out so each one is comfortable: a page that fits the screen is
  // centred and "magnetic" (scroll-snap), normal pages are scaled to the screen
  // height, and very long strips use the full column and scroll freely.
  function columnWidth(wt) {
    const w = String(prefs.wide);
    const base = /^\d+$/.test(w) ? Math.min(wt.clientWidth, Number(w)) : wt.clientWidth;
    return base * (prefs.zoom || 1);
  }
  function layoutPage(el, wt, wrap) {
    const z = prefs.zoom || 1;
    const colW = columnWidth(wt), H = wt.clientHeight;
    wrap.style.maxWidth = 'none';
    wrap.style.width = Math.round(colW) + 'px';
    wrap.style.marginLeft = wrap.style.marginRight = colW < wt.clientWidth ? 'auto' : '0';
    wt.classList.toggle('zoomed', colW > wt.clientWidth + 1);
    if (!el.naturalWidth) return;
    const r = el.naturalHeight / el.naturalWidth;
    el.classList.remove('fits');
    el.style.width = '';
    el.style.minHeight = '0';
    let w = colW;
    if (r * colW <= H) el.classList.add('fits');
    else if (r <= 1.9) { w = Math.min(colW, Math.floor((H / r) * z)); el.style.width = w + 'px'; if (r * w <= H * 1.02) el.classList.add('fits'); }
    if (el.dataset.n === '0') { // leave room above the first page so it can sit in the middle too
      const hh = r * w;
      wrap.style.paddingTop = el.classList.contains('fits') ? Math.max(0, Math.round((H - hh) / 2)) + 'px' : '';
    }
  }
  const relayout = () => { const wt = stage.querySelector('.webtoon'); if (wt) pageEls.forEach((el) => layoutPage(el, wt, wt.firstChild)); };
  let resizeT = 0;
  const onResize = () => { clearTimeout(resizeT); resizeT = setTimeout(relayout, 150); };
  window.addEventListener('resize', onResize);

  function buildWebtoon(start) {
    const wt = h('div', { class: 'webtoon', tabindex: '-1' });
    const wrap = h('div', { class: 'wrap' });
    pageEls = [];
    const load = (el) => { if (!el.src) el.src = pageUrl(Number(el.dataset.n)); };
    const loadAhead = () => {
      load(pageEls[cur]);
      const ahead = navigator.connection?.saveData ? 2 : 4;
      pageEls.slice(cur + 1, cur + 1 + ahead).forEach(load);
    };
    let started = false;
    const pageObserver = new IntersectionObserver((entries) => entries.forEach((entry) => {
      if (entry.isIntersecting) {
        load(entry.target);
        pageObserver.unobserve(entry.target);
      }
    }), { root: wt, rootMargin: '650px 0px' });
    observer = pageObserver;
    const loadNearby = () => {
      if (started || disposed || !wt.isConnected) return;
      started = true;
      for (const page of pageEls) if (!page.hasAttribute('src')) pageObserver.observe(page);
    };
    for (let i = 0; i < count; i++) {
      const el = h('img', { alt: '', draggable: false, fetchPriority: i === start ? 'high' : 'low', decoding: 'async', dataset: { n: i } });
      el.addEventListener('load', () => { el.classList.add('loaded'); el.parentNode.querySelector(`.retry[data-n="${i}"]`)?.remove(); layoutPage(el, wt, wrap); if (settling && i <= anchor) go(anchor, false); });
      el.addEventListener('error', () => { if (el.src) onPageError(i, el); });
      pageEls.push(el); wrap.append(el);
    }
    const endNote = h('p', { class: 'muted small', style: { minHeight: '1.2em' } });
    const endCard = h('div', { class: 'end' },
      h('div', { class: 'endmark' }, icon('check')),
      h('h3', null, info.next ? 'Capítulo terminado' : 'Has llegado al final'),
      h('p', { class: 'muted' }, info.next ? '¿Seguimos con el siguiente?' : 'No hay más capítulos por ahora. Te avisaremos cuando salgan nuevos.'),
      h('div', { class: 'row', style: { justifyContent: 'center' } },
        (info.next || !inDevice()) && h('button', { class: 'btn primary', onClick: advanceChapter }, info.next ? 'Siguiente capítulo' : 'Buscar siguiente en otra fuente', icon('next')),
        h('button', { class: 'btn', onClick: goBack }, 'Volver a la serie')),
      endNote);
    wrap.append(endCard);
    let autoT = 0;
    let triedAutoContinuation = false;
    const endObs = new IntersectionObserver(([e]) => {
      clearInterval(autoT); endNote.textContent = '';
      if (!e.isIntersecting || !prefs.autoNext || settling) return;
      if (!info.next) {
        if (!triedAutoContinuation && !inDevice()) {
          triedAutoContinuation = true;
          advanceChapter();
        }
        return;
      }
      let n = 5;
      endNote.textContent = `Pasando al siguiente en ${n} s… (desplázate para cancelar)`;
      autoT = setInterval(() => { n--; if (n <= 0) { clearInterval(autoT); goChapter(info.next, false); } else endNote.textContent = `Pasando al siguiente en ${n} s… (desplázate para cancelar)`; }, 1000);
    }, { root: wt, threshold: 0.9 });
    endObs.observe(endCard);
    endCleanup = () => { endObs.disconnect(); clearInterval(autoT); };
    wt.append(wrap);
    stage.append(wt);
    // tap: top fifth scrolls up, bottom fifth scrolls down, the middle shows or hides the controls
    wt.addEventListener('click', (e) => {
      if (window.getSelection()?.toString() || e.detail > 1 || e.target.closest('button, a')) return;
      const r = wt.getBoundingClientRect(), f = (e.clientY - r.top) / r.height;
      if (f < 0.2) wt.scrollBy({ top: -wt.clientHeight * 0.85, behavior: 'smooth' });
      else if (f > 0.8) wt.scrollBy({ top: wt.clientHeight * 0.85, behavior: 'smooth' });
      else toggleUI();
    });
    let lastY = wt.scrollTop;
    // While pages above the resume point are still loading the layout shifts: keep the
    // resume page in place until the reader first interacts (or a few seconds pass).
    let settling = true, anchor = clamp(start);
    const settle = () => { settling = false; };
    setTimeout(settle, 4000);
    ['wheel', 'touchstart', 'keydown', 'pointerdown'].forEach((ev) => wt.addEventListener(ev, settle, { once: true, passive: true }));
    document.addEventListener('keydown', settle, { once: true });
    wt.addEventListener('scroll', () => {
      const y = wt.scrollTop, max = wt.scrollHeight - wt.clientHeight;
      setProg(max > 0 ? y / max : 1);
      if (!settling && !sliding && !settingsEl && !drawer && !prefs.scroll && Math.abs(y - lastY) > 16) {
        // controls get out of the way while reading down and return when scrolling back up
        if (y > lastY && !uiHidden && y > 80) setUI(false); else if (y < lastY && uiHidden) setUI(true);
        lastY = y;
      }
      if (scrollRaf || settling) return;
      scrollRaf = requestAnimationFrame(() => {
        scrollRaf = 0;
        const mid = wt.getBoundingClientRect().top + wt.clientHeight * 0.5;
        for (let i = 0; i < pageEls.length; i++) {
          const r = pageEls[i].getBoundingClientRect();
          if (r.bottom > mid) { if (i !== cur) { cur = i; loadAhead(); paintPos(); scheduleSave(); fallbackForPage(cur); } break; }
        }
        if (wt.scrollTop + wt.clientHeight >= wt.scrollHeight - 4 && cur < count - 1) { cur = count - 1; paintPos(); scheduleSave(); }
      });
    }, { passive: true });

    const go = (n, smooth) => {
      const el = pageEls[clamp(n)];
      el.scrollIntoView({ block: el.classList.contains('fits') ? 'center' : 'start', behavior: smooth ? 'smooth' : 'instant' });
    };
    root._show = (n) => { const far = Math.abs(n - cur) > 1; cur = clamp(n); loadAhead(); go(cur, !far); paintPos(); scheduleSave(); fallbackForPage(cur); };
    const by = (px) => wt.scrollBy({ top: px, behavior: 'smooth' });
    root._key = (e) => {
      const H = wt.clientHeight;
      switch (e.key) {
        case 'ArrowDown': e.preventDefault(); by(H * 0.18); break;
        case 'ArrowUp': e.preventDefault(); by(-H * 0.18); break;
        case ' ': case 'PageDown': e.preventDefault(); by(e.shiftKey ? -H * 0.88 : H * 0.88); break;
        case 'PageUp': e.preventDefault(); by(-H * 0.88); break;
        case 'ArrowRight': e.preventDefault(); if (cur >= count - 1) advanceChapter(); else root._show(cur + 1); break;
        case 'ArrowLeft': e.preventDefault(); if (cur <= 0) goChapter(info.prev, true); else root._show(cur - 1); break;
        case 'Home': e.preventDefault(); root._show(0); break;
        case 'End': e.preventDefault(); wt.scrollTo({ top: wt.scrollHeight, behavior: 'smooth' }); break;
        default:
      }
    };
    cur = clamp(start);
    const initialPage = pageEls[cur];
    initialPage.addEventListener('load', () => {
      if (lastSaved < 0 && !info.chapter.read) saveNow(false);
      loadNearby();
    }, { once: true });
    initialPage.addEventListener('error', loadNearby, { once: true });
    wt.addEventListener('scroll', loadNearby, { once: true, passive: true });
    loadAhead();
    relayout();
    pageEls[cur].addEventListener('load', () => go(cur, false), { once: true });
    go(cur, false);
    paintPos();
    wt.focus({ preventScroll: true });
  }

  function rebuild() {
    const keep = cur;
    observer && observer.disconnect();
    endCleanup(); endCleanup = () => {};
    stage.replaceChildren();
    pageEls = [];
    paintHeader();
    prefs.mode === 'webtoon' ? buildWebtoon(keep) : buildPaged(keep);
    autoScroll();
  }

  slider.addEventListener('input', () => root._show && root._show(Number(slider.value)));
  const onKey = (e) => {
    if (e.key === 'Escape') { if (drawer) toggleDrawer(); else if (panel) closePanel(); else if (settingsEl) closeSettings(); else goBack(); return; }
    if (e.key === '+' || e.key === '=') { e.preventDefault(); stepZoom(1); return; }
    if (e.key === '-' || e.key === '_') { e.preventDefault(); stepZoom(-1); return; }
    if (e.key === '0') { e.preventDefault(); animateZoom(1); return; }
    if (e.key === 'c' || e.key === 'C') { toggleDrawer(); return; }
    if (e.key === 'f' || e.key === 'F') { document.fullscreenElement ? document.exitFullscreen() : root.requestFullscreen?.(); return; }
    if ((e.key === 'a' || e.key === 'A') && prefs.mode === 'webtoon') { prefs.scroll = prefs.scroll ? 0 : (prefs.scrollSpeed || 2); persist(); autoScroll(); toast(prefs.scroll ? 'Autodesplazamiento activado' : 'Autodesplazamiento detenido'); return; }
    if (root._key && !panel) root._key(e);
  };
  document.addEventListener('keydown', onKey);
  const onHide = () => saveNow(true);
  window.addEventListener('pagehide', onHide);

  // ---------- load ----------
  let initialChapter = ctx.initialChapter;
  async function load() {
    stage.replaceChildren(spinner('Cargando capítulo…'));
    try {
      if (initialChapter) {
        const request = initialChapter;
        initialChapter = null;
        const result = await request;
        if (result.error) throw result.error;
        info = result.info;
      } else {
        info = await get('/chapters/' + id);
      }
    } catch (e) {
      if (e.network || (e.data && e.data.offline)) {
        info = await deviceInfo(id);
        if (!info) {
          stage.replaceChildren(h('div', { class: 'center' }, h('div', { class: 'big' }, '📡'), h('h3', null, 'Sin conexión con el servidor'),
            h('p', { class: 'muted' }, 'Este capítulo no está guardado en el dispositivo.'),
            h('div', { class: 'row' }, h('button', { class: 'btn', onClick: load }, 'Reintentar'), h('a', { class: 'btn primary', href: '#/downloads' }, 'Ver descargas'))));
          return;
        }
      } else {
        stage.replaceChildren(h('div', { class: 'center' }, h('h3', null, e.status === 403 ? 'Contenido +18 desactivado' : 'No se pudo abrir'),
          h('p', { class: 'muted' }, e.message),
          h('div', { class: 'row' }, e.status === 403 && h('a', { class: 'btn primary', href: '#/settings' }, 'Ir a Ajustes'), h('button', { class: 'btn', onClick: goBack }, 'Volver'))));
        return;
      }
    }
    count = info.count || 0;
    { const ov = seriesModes()[info.manga.id]; if (ov === 'webtoon' || ov === 'paged') prefs.mode = ov; }
    paintHeader();
    if (info.error || !count) {
      stage.replaceChildren(h('div', { class: 'center' }, h('div', { class: 'big' }, '⚠️'), h('h3', null, info.error || 'El capítulo no tiene páginas')));
      setUI(true);
      openFallback(info.error, true);
      return;
    }
    const fromBackup = ctx.query.has('fallback') && Number.isFinite(resume) && resume >= 0 && resume < 1;
    const start = fromBackup ? clamp(Math.floor(resume * count)) : startLast ? count - 1 : info.chapter.read ? 0 : clamp(info.chapter.page || 0);
    lastSaved = -1;
    stage.replaceChildren();
    applyFit();
    prefs.mode === 'webtoon' ? buildWebtoon(start) : buildPaged(start);
    autoScroll();
    if (fromBackup) {
      scheduleSave();
      toast("Continuaste el capítulo en " + info.manga.sourceName + ".", "ok");
    }
    clearTimeout(hideTimer);
    hideTimer = setTimeout(() => !disposed && !panel && setUI(false), 2500);
  }

  await load();

  return () => {
    disposed = true;
    alternativeRequest.abort();
    clearTimeout(hideTimer); clearTimeout(saveTimer);
    saveNow(true);
    document.removeEventListener('keydown', onKey);
    document.removeEventListener('visibilitychange', onVis);
    window.removeEventListener('resize', onResize);
    cancelAnimationFrame(scrollRaf2);
    cancelAnimationFrame(zoomFrame);
    cancelAnimationFrame(gestureFrame);
    clearTimeout(zoomSave);
    if (wake) wake.release().catch(() => {});
    window.removeEventListener('pagehide', onHide);
    observer && observer.disconnect();
    endCleanup();
    if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
    root.remove();
    document.body.classList.remove('reading');
  };
}
