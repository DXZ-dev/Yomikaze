import { get, post, del } from '../api.js';
import { h, confirmDialog, toast } from '../ui.js';

export function extensionPanel(sources) {
  const panel = h('details', { class: 'card extension-panel' }, h('summary', null, 'Fuentes y extensiones'));
  const sourceTitle = h('summary');
  const sourceList = h('ul', { class: 'extension-sources' });
  const active = h('details', null, sourceTitle, sourceList);
  function setSources(entries) {
    sourceTitle.textContent = 'Fuentes activas (' + entries.length + ')';
    sourceList.replaceChildren(...entries.map((s) =>
      h('li', null, s.name, s.adult && h('span', { class: 'badge adult' }, '+18'),
        s.kind !== 'bridge' && h('span', { class: 'muted small' }, 'Integrada'))));
  }
  setSources(sources);
  const search = h('input', { type: 'search', class: 'search', placeholder: 'Buscar por nombre o fuente…',
    'aria-label': 'Buscar por nombre o fuente', onInput: reset });
  const filter = h('select', { 'aria-label': 'Estado de instalación', onChange: reset },
    h('option', { value: 'installed' }, 'Instaladas'),
    h('option', { value: 'available' }, 'Disponibles'),
    h('option', { value: 'all' }, 'Todas'));
  const list = h('div', { class: 'extension-list' });
  const status = h('p', { class: 'muted small', role: 'status' });
  const refresh = h('button', { type: 'button', class: 'btn sm', onClick: load }, 'Actualizar lista');
  const next = h('button', { type: 'button', class: 'btn sm', hidden: true,
    onClick: () => { limit += 30; draw(); } }, 'Mostrar más');
  let entries = [];
  let limit = 30;
  let busy = false;
  let loaded = false;
  panel.append(h('div', { class: 'stack' }, active, h('div', { class: 'toolbar' }, search, filter, refresh), status, list, next));
  panel.addEventListener('toggle', () => { if (panel.open && !loaded) load(); });

  function reset() {
    limit = 30;
    draw();
  }

  function draw() {
    const term = search.value.trim().toLocaleLowerCase();
    const visible = entries.filter((e) => (filter.value === 'all' || e.isInstalled === (filter.value === 'installed'))
      && [e.name, e.pkgName, e.lang, ...(e.source?.nodes || []).map((s) => s.name)]
        .some((text) => text?.toLocaleLowerCase().includes(term)));
    const installed = entries.filter((e) => e.isInstalled).length;
    status.textContent = visible.length + ' resultados · ' + installed + ' extensiones instaladas';
    next.hidden = visible.length <= limit;
    list.replaceChildren(...visible.slice(0, limit).map((e) =>
      h('div', { class: 'extension-row' },
        h('div', null, h('strong', null, e.name),
          h('div', { class: 'muted small' }, [e.lang, e.versionName].filter(Boolean).join(' · ')),
          e.source?.nodes?.length > 0 && h('div', { class: 'muted small' },
            e.source.nodes.map((s) => s.name + (s.lang ? ' (' + s.lang + ')' : '')).join(', '))),
        h('button', { type: 'button', class: 'btn sm' + (e.isInstalled ? ' danger' : ''), disabled: busy,
          onClick: () => change(e) }, e.isInstalled ? 'Desinstalar' : 'Instalar'))));
  }

  async function load() {
    if (busy) return;
    busy = true;
    refresh.disabled = true;
    status.textContent = 'Consultando el catálogo de extensiones…';
    try {
      const [result, info] = await Promise.all([
        get('/admin/extensions'), get('/admin/info').catch(() => null),
      ]);
      if (info) setSources(info.sources);
      entries = (result.extensions || []).sort((a, b) => a.name.localeCompare(b.name));
      loaded = true;
    } catch (error) {
      status.textContent = error.message;
      return;
    } finally {
      busy = false;
      refresh.disabled = false;
    }
    draw();
  }

  async function change(entry) {
    if (busy) return;
    if (entry.isInstalled && !await confirmDialog('¿Desinstalar ' + entry.name + '? Sus fuentes dejarán de estar disponibles.',
      { ok: 'Desinstalar', danger: true })) return;
    if (busy) return;
    busy = true;
    draw();
    status.textContent = 'Aplicando el cambio en el motor…';
    try {
      const path = '/admin/extensions/' + encodeURIComponent(entry.pkgName);
      const result = await (entry.isInstalled ? del(path) : post(path, {}));
      toast(entry.isInstalled ? 'Extensión desinstalada' : 'Extensión instalada', 'ok');
      if (!result.sourcesRefreshed) toast('Las fuentes se actualizarán cuando el motor vuelva a responder.');
    } catch (error) {
      toast(error.message, 'error');
    } finally {
      busy = false;
      await load();
    }
  }
  return panel;
}
