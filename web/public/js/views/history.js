import { get } from '../api.js';
import { h, spinner, emptyState, errorState, cover, numStr } from '../ui.js';

function ago(ts) {
  const s = Math.max(0, Date.now() / 1000 - ts);
  if (s < 60) return 'hace un momento';
  if (s < 3600) return `hace ${Math.floor(s / 60)} min`;
  if (s < 86400) return `hace ${Math.floor(s / 3600)} h`;
  if (s < 86400 * 30) return `hace ${Math.floor(s / 86400)} d`;
  return new Date(ts * 1000).toLocaleDateString();
}

export async function view(box) {
  box.append(h('h1', null, 'Historial'), spinner());
  let items;
  try { items = (await get('/history')).items; } catch (e) { box.replaceChildren(h('h1', null, 'Historial'), errorState(e, () => location.reload())); return; }
  const list = items.length
    ? h('div', { class: 'chlist' }, items.map((it) => h('div', { class: 'ch', onClick: () => { location.hash = '#/read/' + it.chapterId; } },
      h('div', { style: { width: '44px', aspectRatio: '2/3', borderRadius: '6px', overflow: 'hidden', flex: 'none', background: 'var(--surface2)' } }, cover(it)),
      h('div', { class: 'grow' },
        h('div', { class: 'name', style: { whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' } }, it.title, ' ', it.adult && h('span', { class: 'badge adult' }, '+18')),
        h('div', { class: 'sub' }, `Cap. ${numStr(it.chapterNumber)}${it.chapterTitle ? ' — ' + it.chapterTitle : ''} · ${it.read ? 'leído' : 'página ' + (it.page + 1)}`)),
      h('div', { class: 'muted small' }, ago(it.updatedAt)))))
    : emptyState('🕘', 'Todavía no has leído nada', 'Lo último que leas aparecerá aquí para continuar.', h('a', { class: 'btn primary', href: '#/explore' }, 'Explorar'));
  box.replaceChildren(h('h1', null, 'Historial'), list);
}
