import { setServerDown } from './state.js';

export class ApiError extends Error {
  constructor(message, status, data) {
    super(message);
    this.status = status;
    this.data = data || {};
    // status 0 = could not reach the Yomikaze server at all
    this.network = status === 0;
  }
}

export async function api(path, opts = {}) {
  const init = { method: opts.method || 'GET', credentials: 'same-origin', headers: { 'X-Mangaku': '1' }, signal: opts.signal, cache: opts.cache, keepalive: !!opts.keepalive };
  if (opts.body !== undefined) {
    init.headers['Content-Type'] = 'application/json';
    init.body = JSON.stringify(opts.body);
  }
  let res;
  try {
    res = await fetch('/api' + path, init);
  } catch (e) {
    if (e.name === 'AbortError') throw e;
    setServerDown(true);
    throw new ApiError('Sin conexión con el servidor', 0, { offline: true });
  }
  setServerDown(false);
  let data = null;
  if ((res.headers.get('content-type') || '').includes('json')) data = await res.json().catch(() => null);
  if (!res.ok) {
    if (res.status === 401 && path !== '/login' && path !== '/setup') document.dispatchEvent(new Event('mangaku:unauth'));
    throw new ApiError((data && data.error) || `Error ${res.status}`, res.status, data);
  }
  return data;
}

export const get = (p, o) => api(p, o);
export const put = (p, body) => api(p, { method: 'PUT', body });
export const post = (p, body) => api(p, { method: 'POST', body });
export const del = (p) => api(p, { method: 'DELETE' });
