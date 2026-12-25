const CACHE_NAME = 'hoshizu-shell-v1';
const assets = [
  './index.html', './manifest.json', './icon-32.png', './icon-180.png',
  './icon-192.png', './icon-512.png', './icon-192-maskable.png', './icon-512-maskable.png'
].map(path => new URL(path, self.registration.scope).href);
const home = assets[0];

// Let existing windows finish editing before an updated worker takes control.
self.addEventListener('install', event => {
  event.waitUntil(caches.open(CACHE_NAME).then(cache =>
    cache.addAll(assets.map(url => new Request(url, {cache:'reload'})))
  ));
});

self.addEventListener('activate', event => {
  event.waitUntil(self.clients.claim());
});

async function openApp(){
  const cache = await caches.open(CACHE_NAME);
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), 6000);
  try{
    const response = await fetch(home, {cache:'no-store', signal:controller.signal});
    if(response.ok && !response.redirected){
      const html = await response.clone().text();
      if(html.includes('hoshizu-desktop-v1') && html.trimEnd().endsWith('</html>')){
        try{ await cache.put(home, response.clone()); }catch{}
        return response;
      }
    }
  }catch{
    // Offline or interrupted transfer. Keep the last complete copy.
  }finally{
    clearTimeout(timeout);
  }
  return (await cache.match(home)) || Response.error();
}

self.addEventListener('fetch', event => {
  const req = event.request;
  if(req.method !== 'GET') return;
  const url = new URL(req.url);
  url.search = '';
  url.hash = '';
  if(req.mode === 'navigate' && (url.href === home || url.href === self.registration.scope)){
    event.respondWith(openApp());
  }else if(assets.includes(req.url)){
    event.respondWith(fetch(req).catch(() => caches.match(req, {cacheName:CACHE_NAME})));
  }
});
