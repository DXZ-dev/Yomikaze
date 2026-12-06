import { state, emit, applyTheme } from './state.js';
import { put } from './api.js';
import { setMeta } from './offline.js';

/** Saves a partial preference update on the server and keeps a local snapshot. */
export async function savePrefs(patch) {
  const next = { ...state.prefs, ...patch };
  const saved = await put('/prefs', next);
  state.prefs = saved;
  applyTheme();
  setMeta('user', { user: state.user, prefs: saved }).catch(() => {});
  emit();
  return saved;
}
