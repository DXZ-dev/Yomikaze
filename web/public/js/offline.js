// Device storage: chapters saved in this browser stay readable with NO server
// connection. Page images live in Cache Storage; metadata and queued reading
// progress live in IndexedDB. The service worker serves the cached pages.
import { api } from './api.js';
import { sleep } from './ui.js';

export const DEVICE_CACHE = 'mangaku-device-v1';
let dbp;

function db() {
  if (dbp) return dbp;
  dbp = new Promise((resolve, reject) => {
    const r = indexedDB.open('mangaku', 1);
    r.onupgradeneeded = () => {
      const d = r.result;
      d.createObjectStore('manga', { keyPath: 'id' });
      d.createObjectStore('chapters', { keyPath: 'id' }).createIndex('mangaId', 'mangaId');
      d.createObjectStore('queue', { keyPath: 'chapterId' });
      d.createObjectStore('meta', { keyPath: 'key' });
    };
    r.onsuccess = () => resolve(r.result);
    r.onerror = () => reject(r.error);
  });
  return dbp;
}

async function run(store, mode, fn) {
  const d = await db();
  return new Promise((resolve, reject) => {
    const t = d.transaction(store, mode);
    const r = fn(t.objectStore(store));
    t.oncomplete = () => resolve(r && r.result);
    t.onerror = t.onabort = () => reject(t.error);
  });
}

export const getMeta = (key) => run('meta', 'readonly', (s) => s.get(key)).then((r) => r && r.value);
export const setMeta = (key, value) => run('meta', 'readwrite', (s) => s.put({ key, value }));
export const delMeta = (key) => run('meta', 'readwrite', (s) => s.delete(key));

const allChapters = () => run('chapters', 'readonly', (s) => s.getAll());
const allManga = () => run('manga', 'readonly', (s) => s.getAll());

export async function savedChapterIds() {
  try { return new Set((await allChapters()).map((c) => c.id)); } catch { return new Set(); }
}

/**
 * Saves a chapter on this device. onProgress(done, total) is called per page.
 * Throws when the chapter cannot be loaded; partial data is cleaned up.
 */
export async function saveChapter(chapterId, onProgress = () => {}) {
  const info = await api(`/chapters/${chapterId}`);
  if (info.error) throw new Error(info.error);
  const { manga: m, chapter: c } = info;
  let detail = {};
  try { detail = (await api(`/manga/${m.id}`)).manga || {}; } catch { /* metadata is optional */ }
  const cache = await caches.open(DEVICE_CACHE);
  const urls = Array.from({ length: info.count }, (_, i) => `/api/chapters/${chapterId}/pages/${i}`);
  let next = 0, done = 0, bytes = 0, failed = null;
  const worker = async () => {
    while (next < urls.length && !failed) {
      const u = urls[next++];
      for (let attempt = 0; ; attempt++) {
        try {
          const r = await fetch(u, { credentials: 'same-origin' });
          if (!r.ok) throw new Error('HTTP ' + r.status);
          bytes += (await r.clone().blob()).size;
          await cache.put(u, r);
          break;
        } catch (e) {
          if (attempt >= 2) { failed = e; return; }
          await sleep(900 * (attempt + 1));
        }
      }
      onProgress(++done, urls.length);
    }
  };
  await Promise.all([worker(), worker(), worker()]);
  if (failed) {
    await Promise.all(urls.map((u) => cache.delete(u)));
    throw new Error('No se pudo guardar el capítulo: ' + failed.message);
  }
  if (m.cover) {
    try { const r = await fetch(m.cover, { credentials: 'same-origin' }); if (r.ok) await cache.put(m.cover, r); } catch { /* cover is optional */ }
  }
  await run('manga', 'readwrite', (s) => s.put({
    id: m.id, title: m.title, cover: m.cover, adult: !!m.adult, source: m.source, sourceName: m.sourceName,
    description: detail.description || '', author: detail.author || '', status: detail.status || '', genres: detail.genres || [],
  }));
  await run('chapters', 'readwrite', (s) => s.put({
    id: c.id, mangaId: m.id, title: c.title, number: c.number, volume: c.volume, count: info.count,
    bytes, savedAt: Date.now(), page: c.page || 0, read: !!c.read,
  }));
  navigator.storage?.persist?.().catch(() => {});
}

export async function removeChapter(chapterId) {
  const cache = await caches.open(DEVICE_CACHE);
  const all = await allChapters();
  const c = all.find((x) => x.id === chapterId);
  if (!c) return;
  await Promise.all(Array.from({ length: c.count }, (_, i) => cache.delete(`/api/chapters/${chapterId}/pages/${i}`)));
  await run('chapters', 'readwrite', (s) => s.delete(chapterId));
  if (!all.some((x) => x.mangaId === c.mangaId && x.id !== chapterId)) {
    const mg = (await allManga()).find((x) => x.id === c.mangaId);
    if (mg && mg.cover) await cache.delete(mg.cover);
    await run('manga', 'readwrite', (s) => s.delete(c.mangaId));
  }
}

const byNumber = (a, b) => a.number - b.number || a.id - b.id;

export async function listDevice() {
  const [mangas, chapters] = await Promise.all([allManga(), allChapters()]);
  return mangas
    .map((m) => ({ manga: m, chapters: chapters.filter((c) => c.mangaId === m.id).sort((a, b) => byNumber(b, a)) }))
    .filter((x) => x.chapters.length)
    .sort((a, b) => a.manga.title.localeCompare(b.manga.title));
}

/** Same shape as GET /api/chapters/{id}, answered entirely from the device. */
export async function deviceInfo(chapterId) {
  const all = await allChapters();
  const c = all.find((x) => x.id === chapterId);
  if (!c) return null;
  const m = (await allManga()).find((x) => x.id === c.mangaId) || { id: c.mangaId, title: 'Manga' };
  const sib = all.filter((x) => x.mangaId === c.mangaId).sort(byNumber);
  const i = sib.findIndex((x) => x.id === chapterId);
  return {
    device: true, count: c.count,
    chapter: { id: c.id, mangaId: c.mangaId, title: c.title, number: c.number, volume: c.volume, page: c.page, read: c.read },
    manga: { id: m.id, title: m.title, cover: m.cover, adult: m.adult, source: m.source, sourceName: 'Este dispositivo' },
    prev: i > 0 ? sib[i - 1].id : 0, next: i >= 0 && i + 1 < sib.length ? sib[i + 1].id : 0,
  };
}

/** Progress is kept locally first and synced to the server when it is reachable. */
export async function recordProgress(chapterId, page, read) {
  try {
    const c = (await allChapters()).find((x) => x.id === chapterId);
    if (c) await run('chapters', 'readwrite', (s) => s.put({ ...c, page, read: c.read || read }));
  } catch { /* not saved on device */ }
}

export async function queueProgress(chapterId, page, read) {
  const prev = (await run('queue', 'readonly', (s) => s.get(chapterId))) || {};
  await run('queue', 'readwrite', (s) => s.put({ chapterId, page, read: !!(prev.read || read), ts: Date.now() }));
}

export async function flushProgress() {
  let items;
  try { items = await run('queue', 'readonly', (s) => s.getAll()); } catch { return 0; }
  let sent = 0;
  for (const it of items) {
    try {
      await api(`/chapters/${it.chapterId}/progress`, { method: 'PUT', body: { page: it.page, read: it.read } });
    } catch (e) {
      if (e.network) break; // still offline: keep the rest queued
    }
    await run('queue', 'readwrite', (s) => s.delete(it.chapterId));
    sent++;
  }
  return sent;
}

export async function deviceUsage() {
  const chapters = await allChapters().catch(() => []);
  const bytes = chapters.reduce((n, c) => n + (c.bytes || 0), 0);
  let quota = 0;
  try { quota = (await navigator.storage.estimate()).quota || 0; } catch { /* unsupported */ }
  return { chapters: chapters.length, bytes, quota };
}
