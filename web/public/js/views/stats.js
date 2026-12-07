import { get } from '../api.js';
import { h, icon, spinner, errorState } from '../ui.js';

export async function view(box) {
  box.append(h('h1', null, 'Mis estadísticas'), spinner());
  let s;
  try { s = await get('/stats'); } catch (e) { box.replaceChildren(h('h1', null, 'Mis estadísticas'), errorState(e, () => location.reload())); return; }
  const tile = (n, l) => h('div', { class: 'stile' }, h('div', { class: 'n' }, String(n)), h('div', { class: 'muted small' }, l));
  const max = Math.max(1, ...s.perDay.map((d) => d.n));
  const bars = h('div', { class: 'sbars', role: 'img', 'aria-label': 'Capítulos leídos por día (30 días)' },
    s.perDay.map((d) => h('div', { class: 'sbar', title: `${d.day}: ${d.n} capítulo(s)` }, h('i', { style: { height: Math.max(d.n ? 6 : 2, (d.n / max) * 100) + '%' }, class: d.n ? 'on' : '' }))));
  const rank = (title, list) => h('section', { class: 'card stack' }, h('h2', { style: { margin: 0 } }, title),
    list.length ? list.map((g) => {
      const m = list[0].n || 1;
      return h('div', { class: 'rank' }, h('span', { class: 'nm' }, g.name), h('span', { class: 'rbar' }, h('i', { style: { width: (g.n / m) * 100 + '%' } })), h('b', null, g.n));
    }) : h('p', { class: 'muted small' }, 'Aún no hay datos: lee algunos capítulos.'));
  const pct = Math.min(100, Math.round((s.xp / s.nextXp) * 100));
  const level = h('section', { class: 'card stack lvl' }, h('div', { class: 'row' }, h('b', { style: { fontSize: '1.4rem' } }, `${s.icon || ''} Nivel ${s.level} · ${s.title || ''}`), h('span', { class: 'muted small' }, s.xp + ' / ' + s.nextXp + ' XP · 10 XP por capítulo')),
    h('div', { class: 'xpbar' }, h('i', { style: { width: pct + '%' } })));
  const badges = h('section', { class: 'card stack' }, h('h2', { style: { margin: 0 } }, 'Logros · ' + s.badges.filter((b) => b.done).length + '/' + s.badges.length),
    h('div', { class: 'badges' }, s.badges.map((b) => h('div', { class: 'badge' + (b.done ? ' on' : ''), title: b.desc },
      h('span', { class: 'bi' }, b.done ? b.icon : '🔒'), h('b', null, b.name), h('span', { class: 'muted small' }, b.done ? b.desc : b.have + ' / ' + b.target)))));
  let ach = null;
  try { ach = (await get('/me/xp')).achievements; } catch { /* se queda con las insignias de siempre */ }
  const trophies = ach && ach.length ? h('section', { class: 'card stack' },
    h('h2', { style: { margin: 0 } }, 'Logros · ' + ach.filter((a) => a.done).length + '/' + ach.length),
    ...[...new Set(ach.map((a) => a.group))].map((g) => h('div', { class: 'stack' }, h('b', { class: 'muted small' }, g),
      h('div', { class: 'badges' }, ach.filter((a) => a.group === g).map((a) => h('div', { class: 'badge' + (a.done ? ' on' : ''), title: a.desc },
        h('span', { class: 'bi' }, a.done ? a.icon : '🔒'), h('b', null, a.name), h('span', { class: 'muted small' }, a.done ? a.desc : a.have + ' / ' + a.goal))))))) : null;
  box.replaceChildren(h('h1', null, 'Mis estadísticas'), level,
    h('div', { class: 'stiles' }, tile(s.chaptersRead, 'capítulos leídos'), tile(s.seriesRead, 'series leídas'), tile(s.week, 'esta semana'), tile(s.month, 'en 30 días'),
      tile(s.streak + ' 🔥', 'días seguidos'), tile(s.bestStreak, 'mejor racha')),
    trophies || badges,
    h('section', { class: 'card stack' }, h('h2', { style: { margin: 0 } }, 'Últimos 30 días'), bars),
    h('div', { class: 'grid2' }, rank('Géneros favoritos', s.genres), rank('Fuentes más leídas', s.sources)));
}
