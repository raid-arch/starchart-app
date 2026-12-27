// A local HTTP server cannot install a service worker on another device.
// Assemble a separate, offline-only editor shell here, with no remote scripts.
// Cache only static files. Project contents live in IndexedDB, never in URLs.
const version='hoshizu-pocket-2001';
const base=self.registration.scope;
const at=path=>new URL(path,base).href;
const icons=['icon-180.png','icon-192.png','icon-512.png'].map(name=>at('../'+name));
async function get(path){
  const res=await fetch(at(path),{cache:'reload',credentials:'omit',referrerPolicy:'no-referrer'});
  if(!res.ok||res.redirected)throw Error('Missing '+path);
  return res;
}
self.addEventListener('install',event=>event.waitUntil((async()=>{
  const [html,css,home,pocket]=await Promise.all(['../index.html','../home.css','../home.js','editor.js'].map(async path=>(await get(path)).text()));
  if(!html.includes('/* HOME_SERVER */')||!home.includes('/* POCKET_CLIENT */')||!pocket.includes('startPocket()'))throw Error('Incomplete editor');
  const app=home.replace('const pocketMode=false;','const pocketMode=true;').replace('/* POCKET_CLIENT */',()=>pocket);
  const output=html.split('\n').filter(line=>!line.startsWith('<script src=')&&!(line.startsWith('<link ')&&line.includes('https:'))).join('\n')
    .replace(/<title>.*?<\/title>/,'<title>星図 持ち出し</title>')
    .replace('name="apple-mobile-web-app-title" content="星図"','name="apple-mobile-web-app-title" content="星図 持ち出し"')
    .replaceAll('href="./icon-', 'href="../icon-')
    .replace('</head>',()=>'<meta name="referrer" content="no-referrer"><style>'+css+'</style></head>')
    .replace('/* HOME_SERVER */',()=>app);
  const cache=await caches.open(version);
  for(const url of icons)await cache.put(url,await get(url));
  await cache.put(at('manifest.json'),await get('manifest.json'));
  await cache.put(base,new Response(output,{headers:{
    'Content-Type':'text/html;charset=utf-8','Referrer-Policy':'no-referrer',
    'Content-Security-Policy':"default-src 'none'; img-src 'self' data: blob:; manifest-src 'self'; worker-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src http:; base-uri 'none'; frame-ancestors 'none'; form-action 'none'"
  }}));
})()));
self.addEventListener('activate',event=>event.waitUntil(self.clients.claim()));
self.addEventListener('fetch',event=>{
  if(event.request.method!=='GET')return;
  const url=new URL(event.request.url);
  url.search='';url.hash='';
  if(!url.href.startsWith(base)&&!(event.request.mode!=='navigate'&&icons.includes(url.href)))return;
  const target=event.request.mode==='navigate'?base:url.href;
  event.respondWith(caches.open(version).then(c=>c.match(target)).then(r=>r||fetch(event.request)));
});
