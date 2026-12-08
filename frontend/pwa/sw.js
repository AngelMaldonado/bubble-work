// The app's service worker: the app's own files, never its data.
//
// A build writes this to web/dist/sw.js with its VERSION (a hash of what it
// emitted) and what to keep from the start (`vite.config.ts`, pwaWorker). A new
// build is a new cache: the old one is dropped once this one takes over.
//
// - Pages: always the network. With none, the offline page (no stale app that
//   would show yesterday's board as if it were today's).
// - /assets/…: named by their content, so a copy never goes stale: the cache
//   first, the network the first time. What was kept at install, the cache.
// - The API, MCP, bw and the admin are never touched, and nothing but GET is.

const VERSION = '__VERSION__';
const PRECACHE = __PRECACHE__;
const CACHE = `app-${VERSION}`;
const OFFLINE = '/offline.html';
const NEVER = /^\/(api|mcp|bw|skill|_)(\/|$)/;

self.addEventListener('install', (e) => {
  e.waitUntil(caches.open(CACHE).then((c) => c.addAll(PRECACHE)).then(() => self.skipWaiting()));
});

self.addEventListener('activate', (e) => {
  e.waitUntil(
    caches
      .keys()
      .then((keys) => Promise.all(keys.filter((k) => k.startsWith('app-') && k !== CACHE).map((k) => caches.delete(k))))
      .then(() => self.clients.claim()),
  );
});

self.addEventListener('fetch', (e) => {
  const req = e.request;
  if (req.method !== 'GET') return;
  const url = new URL(req.url);
  if (url.origin !== self.location.origin || NEVER.test(url.pathname)) return;

  if (req.mode === 'navigate') {
    e.respondWith(fetch(req).catch(() => caches.match(OFFLINE)));
    return;
  }
  // What was kept at install (the offline page's icon among them).
  if (PRECACHE.includes(url.pathname)) {
    e.respondWith(caches.match(req).then((hit) => hit || fetch(req)));
    return;
  }
  if (url.pathname.startsWith('/assets/')) {
    e.respondWith(
      caches.match(req).then(
        (hit) =>
          hit ||
          fetch(req).then((res) => {
            if (res.ok) {
              const copy = res.clone();
              caches.open(CACHE).then((c) => c.put(req, copy));
            }
            return res;
          }),
      ),
    );
  }
});
