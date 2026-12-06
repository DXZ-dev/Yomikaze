// Shared, tiny global state.
export const state = {
  user: null,
  prefs: { languages: ['en'] },
  serverDown: false, // true when the Yomikaze server itself is unreachable
  offlineMode: false, // app started without a server connection
};

const listeners = new Set();
export const onState = (fn) => { listeners.add(fn); return () => listeners.delete(fn); };
export const emit = () => listeners.forEach((fn) => fn(state));

export function setServerDown(v) {
  if (state.serverDown !== v) { state.serverDown = v; emit(); }
}

// Reader preferences live on the device (they depend on the screen).
const RK = 'mangaku.reader';
export function readerPrefs() {
  const d = { v: 2, mode: 'webtoon', dir: 'rtl', fit: 'screen', bright: 100, warm: 0, bg: '#000000', wide: '900', wake: true, scroll: 0, zoom: 1, autoNext: false };
  try {
    const st = JSON.parse(localStorage.getItem(RK) || '{}');
    if (st.v !== 2) { delete st.mode; delete st.fit; st.v = 2; } // v2: continuous scroll is the new default
    return { ...d, ...st };
  } catch { return d; }
}
export function saveReaderPrefs(p) { localStorage.setItem(RK, JSON.stringify(p)); }

export function applyTheme() {
  const t = state.prefs.theme || localStorage.getItem('mangaku.theme') || 'system';
  const dark = t === 'dark' || (t === 'system' && matchMedia('(prefers-color-scheme: dark)').matches);
  document.documentElement.dataset.theme = dark ? 'dark' : 'light';
  const ac = localStorage.getItem('mangaku.accent');
  if (ac) { document.documentElement.style.setProperty('--accent', ac); document.documentElement.style.setProperty('--accent-ink', '#ffffff'); }
  else { document.documentElement.style.removeProperty('--accent'); document.documentElement.style.removeProperty('--accent-ink'); }
  document.documentElement.dataset.grid = localStorage.getItem('mangaku.grid') || 'normal';
  document.querySelector('meta[name=theme-color]')?.setAttribute('content', dark ? '#0e0f13' : '#f4f5f9');
}
