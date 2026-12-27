// Loaded into the same closure as the editor and its normal server client.
// Only use this branch from the cached HTTPS shell.
const hex=bytes=>Array.from(bytes,b=>b.toString(16).padStart(2,'0')).join('');
const randomHex=n=>hex(crypto.getRandomValues(new Uint8Array(n)));
const toBytes=value=>Uint8Array.from(value.match(/../g),s=>parseInt(s,16));
const enc=new TextEncoder();
let db,record,aes,relay,relayReady,ready=false,returned=false,onlinePC=false;
let writes=Promise.resolve(),writeProblem=false,pendingText,loopTimer;
const route=Array.from(fragment.keys())[0]?.split('/')||[];
const menu=action(bar,'持ち出し',showMenu,'pocket-menu');
const installed=matchMedia('(display-mode: standalone)').matches||navigator.standalone===true;
const here=()=>location.replace('./?list');
take.hidden=true;exportDraft.hidden=true;menu.hidden=true;
back.textContent='‹ 一覧';
back.onclick=async()=>{
  if(ready&&!await capture())return;
  here();
};
function transaction(method,...args){
  return new Promise((resolve,reject)=>{
    const tx=db.transaction('works',method==='get'||method==='getAll'?'readonly':'readwrite');
    const req=tx.objectStore('works')[method](...args);
    tx.oncomplete=()=>resolve(req.result);
    tx.onabort=()=>reject(tx.error||Error('保存できませんでした。'));
  });
}
function persist(){
  const copy=structuredClone(record);
  const job=writes.then(()=>transaction('put',copy));
  writes=job.catch(()=>{});
  return job;
}
function help(text){
  page.replaceChildren();
  el('h1',page,'星図　持ち出し版');
  el('p',page,text);
}
function homeURL(){return 'http://'+record.host+':48762';}
function useRelay(packet){
  return new Promise((resolve,reject)=>{
    const channel=new MessageChannel();
    const fail=()=>reject(Error('接続できませんでした。'));
    const timer=setTimeout(()=>{channel.port1.close();fail();},10000);
    channel.port1.onmessage=e=>{
      clearTimeout(timer);channel.port1.close();
      if(e.data)resolve(e.data);else fail();
    };
    relay.postMessage({id,packet},homeURL(),[channel.port2]);
  });
}
function bridge(){
  relayReady=false;
  relay=window.open(homeURL()+'/pocket-bridge','_blank');
  if(!relay)message('ポップアップを許可してからもう一度お試しください。',true);
  else message('接続用のタブを開きました。このタブに戻ってください。');
}
window.addEventListener('message',e=>{
  if(!relay||e.source!==relay||e.origin!==homeURL()||e.data!=='hoshizu-relay-ready')return;
  relayReady=true;
  if(panel.open)panel.close();
  if(!busy)cycle();else setTimeout(cycle,6500);
});
async function callPC(action,data={}){
  const iv=crypto.getRandomValues(new Uint8Array(12));
  const content=enc.encode(JSON.stringify({action,device:record.device,...data}));
  const encrypted=await crypto.subtle.encrypt({name:'AES-GCM',iv,additionalData:enc.encode(id)},aes,content);
  const packet=new Uint8Array(iv.length+encrypted.byteLength);
  packet.set(iv);packet.set(new Uint8Array(encrypted),12);
  let raw;
  if(relayReady&&relay&&!relay.closed){
    try{raw=await useRelay(packet.buffer);}catch(e){relayReady=false;throw e;}
  }else{
    const controller=new AbortController();
    const timer=setTimeout(()=>controller.abort(),6000);
    try{
      const response=await fetch(homeURL()+'/pocket/'+id,{method:'POST',body:packet,credentials:'omit',
        cache:'no-store',referrerPolicy:'no-referrer',redirect:'error',signal:controller.signal,targetAddressSpace:record.host.startsWith('127.')?'loopback':'local'});
      if(!response.ok)throw Error('PC接続エラー');
      raw=await response.arrayBuffer();
    }finally{clearTimeout(timer);}
  }
  const plain=await crypto.subtle.decrypt({name:'AES-GCM',iv:raw.slice(0,12),additionalData:iv},aes,raw.slice(12));
  const reply=JSON.parse(new TextDecoder().decode(plain));
  if(reply.error)throw Object.assign(Error(reply.error),{fromPC:true});
  return reply;
}
function localStatus(){
  if(writeProblem){message('保存失敗　「持ち出し」から原稿を保存してください。',true);return;}
  message(onlinePC?(record.sent===record.seq?'スマホ・PCに保存済み':'スマホに保存済み　同期中'):'スマホに保存済み');
}
function onChange(){
  if(!ready||locked)return;
  dirty=true;
  message('スマホに保存中…');
  clearTimeout(pendingText);
  pendingText=setTimeout(capture,180);
}
async function capture(){
  flushSave();
  clearTimeout(pendingText);
  if(!dirty){await writes;return !writeProblem;}
  try{
    record.work=snapshot();
    record.seq++;
    record.time=Date.now();
    const seq=record.seq;
    dirty=false;
    await persist();
    writeProblem=false;
    if(!dirty&&record.seq===seq)localStatus();
    return true;
  }catch{
    dirty=true;writeProblem=true;
    localStatus();
    return false;
  }
}
function exportCopy(){
  const work=ready&&!locked?snapshot():record.work;
  downloadJson('星図_'+safeFileName(work.name)+'.json',work.graph);
}
function showMenu(){
  panelTitle('持ち出し中');
  el('h3',panel,record.work.name);
  el('p',panel,'PCを切ってもこの端末で書けます。閉じる前に「保存済み」を確認し、ブラウザのデータは消さないでください。');
  if(!installed)el('p',panel,'閉じた後は、同じブラウザで持ち出し版を開きます。「‹ 一覧」をブックマークするか、Androidでは一覧をホーム画面に追加してください。以前の星図アイコンは通常版を開きます。');
  el('p',panel,onlinePC?'PCに接続中です。PCで続きを書くときは編集権を戻してください。':'自宅Wi-FiでPCの星図を起動すると自動で同期します。つながらない場合は「接続用タブを開く」をお試しください。');
  safeAction(panel,'PCに戻す',async()=>{panel.close();await requestReturn();},'primary');
  action(panel,'今すぐ同期',()=>{panel.close();cycle();});
  action(panel,'接続用タブを開く',bridge);
  action(panel,'原稿をJSONで保存',exportCopy);
}
function showReconnect(text){
  help(text);
  action(page,'再接続',()=>cycle(),'primary');
  action(page,'接続用タブを開く',bridge);
  if(record.work)action(page,'原稿をJSONで保存',exportCopy);
  el('p',page,'PCと同じWi-Fiでローカルネットワークへのアクセスを許可してください。接続用タブを使う場合は、開いたままこちらのタブに戻ります。');
}
async function requestReturn(){
  if(!ready||locked)return;
  if(noteHandoff(true))return;
  if(!confirm('原稿を同期してPCへ編集を戻しますか？ 返却を始めるとスマホ側の編集は終了します。'))return;
  message('PCとの接続を確認中…');
  try{
    const status=await callPC('status');
    if(!status.active)throw Error();
    await beginReturn();
  }catch{message('PCに接続できません。持ち出しメニューで接続を確認してください。',true);}
}
async function beginReturn(){
  if(!ready||locked||noteHandoff(true))return;
  // No writes or navigation after the last local snapshot until the durable
  // return marker is committed. Lost replies are retried after a cold launch.
  document.activeElement?.blur();
  locked=true;
  for(const child of document.body.children)if(child!==bar)child.inert=true;
  back.disabled=true;
  menu.disabled=true;
  if(!await capture()){
    locked=false;back.disabled=false;menu.disabled=false;
    for(const child of document.body.children)child.inert=false;
    return;
  }
  record.phase='returning';
  try{await persist();}
  catch{
    record.phase='active';locked=false;back.disabled=false;menu.disabled=false;
    for(const child of document.body.children)child.inert=false;
    message('スマホの空き容量を確認してもう一度お試しください。',true);return;
  }
  message('PCへ返却中…');
  try{
    if(record.sent!==record.seq){
      const reply=await callPC('save',{sequence:record.seq,work:record.work});
      if(reply.saved!==record.seq)throw Error();
    }
    const response=await callPC('return',{sequence:record.seq});
    if(response.returned){await finishReturn();return;}
  }catch{}
  // Reopen in the frozen recovery screen if an acknowledgement was lost.
  location.reload();
}
async function finishReturn(){
  record.phase='returned';
  await persist();
  returned=true;
  if(ready){window.history.replaceState(null,'','./#open/'+id);location.reload();return;}
  showReceipt();
}
function showReceipt(){
  message('返却済み');
  help('「'+record.work.name+'」の編集権をPCへ戻しました。PCの作品一覧から続きを書けます。');
  action(page,'持ち出し一覧',here,'primary');
  action(page,'返却時のJSONを保存',exportCopy);
}
function openLocal(){
  window.history.replaceState(null,'','./#open/'+id);
  loadWork(record.work);
  document.title='星図 持ち出し ｜ '+record.work.name;
  startEditing();
  ready=true;
  homeSession.changed=onChange;
  menu.hidden=false;
  document.addEventListener('input',e=>{
    if(e.target.matches('[contenteditable=true],input[data-stat],input.clue-condition'))onChange();
  });
  window.addEventListener('pagehide',()=>{if(!locked)capture();});
  window.addEventListener('beforeunload',e=>{if(writeProblem){e.preventDefault();e.returnValue=true;}});
  localStatus();
}
async function cycle(){
  if(busy||returned||locked)return;
  clearTimeout(loopTimer);busy=true;
  try{
    if(record.phase==='fetch'){
      const first=await callPC('fetch');
      if(!first.work)throw Object.assign(Error('この持ち出しは終了しています。'),{fromPC:true});
      record.work=prepare(first.work);
      record.revision=first.revision;
      record.phase='pending';
      await persist();
    }
    if(record.phase==='pending'){
      await persist();
      const response=await callPC('confirm',{revision:record.revision});
      if(response.returned){await finishReturn();return;}
      if(!response.active)throw Error();
      record.phase='active';
      await persist();
      openLocal();
      message('持ち出し完了　PCを切れます');
    }
    if(ready&&!await capture())return;
    if(locked)return;
    const sequence=record.seq;
    const reply=sequence>record.sent?
      await callPC('save',{sequence,work:record.work}):await callPC('status');
    if(locked)return;
    if(reply.returned){await finishReturn();return;}
    onlinePC=true;
    if(reply.saved>record.seq)throw Object.assign(Error('PCに新しい原稿があります。JSONで控えを保存してください。'),{fromPC:true});
    if(record.sent!==reply.saved){record.sent=reply.saved;await persist();}
    if(record.phase==='returning'){
      if(reply.saved!==record.seq)throw Error();
      const response=await callPC('return',{sequence:record.seq});
      if(response.returned)await finishReturn();
    }else if(reply.requested){
      await beginReturn();
    }else{
      noteHandoff(false);
      if(!dirty&&!status.textContent.includes('持ち出し完了'))localStatus();
    }
  }catch(e){
    onlinePC=false;
    if(ready&&!locked){
      if(e.fromPC)message(e.message,true);
      else if(!dirty)localStatus();
    }else if(!locked){
      if(e.name==='QuotaExceededError'){help('スマホの空き容量が足りません。PCを切らずに容量を確認してください。');return;}
      message('接続待ち',true);
      showReconnect(e.fromPC?e.message:record.phase==='returning'?'返却待ちです。原稿はこの端末に残っています。':'まだ持ち出しは完了していません。PCを切らずに接続してください。');
    }
  }finally{
    busy=false;
    if(!returned&&!locked&&(ready||record.phase==='returning'))loopTimer=setTimeout(cycle,onlinePC?3200:9000);
  }
}
async function openPocket(host,secret){
  record=await transaction('get',id);
  if(host){
    if(!/^(?:10\.\d+|192\.168|172\.(?:1[6-9]|2\d|3[01])|127\.0)\.\d+\.\d+$/.test(host)||
       new URL('http://'+host).hostname!==host||!/^[\da-f]{64}$/.test(secret))throw Error('持ち出し用QRコードを確認してください。');
    if(record&&record.secret!==secret&&['active','returning'].includes(record.phase))throw Error('このスマホに未返却の作品があります。一覧から確認してください。');
    if(!record||record.secret!==secret){
      record={id,secret,device:randomHex(24),phase:'fetch',seq:0,sent:0,time:Date.now()};
    }
    record.host=host;
    if(record.work)await persist();
  }
  if(!record)throw Error('この端末に原稿がありません。持ち出し用QRを読み取ってください。');
  aes=await crypto.subtle.importKey('raw',toBytes(record.secret),'AES-GCM',false,['encrypt','decrypt']);
  if(record.work)window.history.replaceState(null,'','./#open/'+id);
  if(record.phase==='returned'){showReceipt();return;}
  if(record.phase==='active')openLocal();
  else help(record.phase==='returning'?'PCへ原稿を返却しています…':'持ち出しを準備しています…');
  window.addEventListener('online',cycle);
  document.addEventListener('visibilitychange',()=>{
    if(document.hidden){if(ready&&!locked)capture();}
    else cycle();
  });
  await cycle();
  if(record.work)window.history.replaceState(null,'','./#open/'+id);
}
async function startPocket(){
  document.body.classList.add('home-reading');
  message('持ち出し版');
  if(!navigator.locks||!navigator.serviceWorker?.controller)throw Error('最新版のSafariかChromeの通常タブで開いてください。');
  db=await new Promise((resolve,reject)=>{
    const req=indexedDB.open('hoshizu-pocket-v1',1);
    req.onupgradeneeded=()=>req.result.createObjectStore('works',{keyPath:'id'});
    req.onsuccess=()=>resolve(req.result);req.onerror=()=>reject(req.error);
  });
  if(!route[1]){
    const list=await transaction('getAll');
    const away=list.filter(item=>item.phase!=='returned');
    if(installed&&!params.has('list')&&away.length===1&&away[0].phase==='active'){
      route.push('open',away[0].id);
    }else{
      back.hidden=true;
      help('持ち出した作品はこの端末のブラウザに保存されています。');
      for(const item of list.sort((a,b)=>b.time-a.time)){
        const b=action(page,item.work.name,()=>location.assign('./#open/'+item.id),'mobile-work');
        el('small',b,({pending:'受け取り待ち',returning:'返却待ち',active:'このスマホで編集中',returned:'返却済み'})[item.phase]);
      }
      if(!list.length)el('p',page,'作品が見つかりません。持ち出し済みなら、QRコードを開いたブラウザでこの一覧を開いてください。初めての方はPCの作品一覧で「スマホに持ち出す」を選びます。');
      if(!installed){
        el('h3',page,'次に開くとき');
        el('p',page,'この一覧をブックマークしてください。Androidでは Chrome の「︙」→「ホーム画面に追加」で「星図 持ち出し」を追加できます。以前の星図アイコンは通常版を開きます。');
        const install=document.getElementById('installApp');
        install.textContent='星図 持ち出しをインストール';
        page.append(install);
      }
      return;
    }
  }
  id=route[1];
  if(!/^[\da-f]{48}$/.test(id))throw Error('QRコードを確認してください。');
  navigator.storage?.persist?.().catch(()=>{});
  await navigator.locks.request('hoshizu-pocket-'+id,{ifAvailable:true},async lock=>{
    if(!lock){
      help('この作品は別のタブで開いています。そちらに戻るか、保存済みを確認してそのタブを閉じてください。');
      action(page,'もう一度開く',()=>location.replace('./#open/'+id),'primary');
      return;
    }
    await openPocket(route[0]==='open'?null:route[0],route[2]);
    await new Promise(resolve=>window.addEventListener('pagehide',resolve,{once:true}));
  });
}
startPocket().catch(e=>{message('持ち出し版',true);help(e.message);});
