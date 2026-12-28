// Inlined inside the editor's startup function by server.go.
const pocketMode=false;
homeSession={editing:false,changed(){},viewChart};
const library=el('section',document.body,null,'home-library');
const page=el('div',library,null,'home-page');
const bar=el('div',document.body,null,'home-bar');
document.body.prepend(bar);
const back=action(bar,'‹ 作品一覧',()=>leave('/'));
const status=el('span',bar,'接続中…');
status.setAttribute('role','status');
const take=action(bar,'この端末で編集',()=>{requesting=true;tick();},'primary');
const exportDraft=action(bar,'原稿を保存',()=>downloadJson('星図_退避.json',snapshot().graph));
const params=new URLSearchParams(location.search);
let id=params.get('work');
const fragment=new URLSearchParams(location.hash.slice(1));
window.history.replaceState(null,'',location.pathname+location.search);
const client=Array.from(crypto.getRandomValues(new Uint8Array(16)),b=>b.toString(16).padStart(2,'0')).join('');
const draftPrefix='hoshizu-pending:';
const draftKey=draftPrefix+client;
let key=localStorage.getItem('hoshizu-pair');
let lease='',revision=0,requesting=false,locked=false,busy=false,dirty=false;
let timer,exitTo='',reader=null,unsaved=false,waiting=false,stopped=false;
let serial=0;
function message(text,warn=false){
  status.textContent=text;
  status.classList.toggle('warning',warn);
}
async function api(action,data={},keepalive=false){
  const controller=new AbortController();
  const timeout=setTimeout(()=>controller.abort(),8000);
  try{
    const res=await fetch('/api',{method:'POST',headers:{'Content-Type':'application/json',Authorization:'Bearer '+key},
      body:JSON.stringify({action,client,id,revision,lease,...data}),signal:controller.signal,keepalive});
    if(res.status===401){
      const error=Error('PCで「スマホをつなぐ」を開き、新しいコードを入力してください。');
      error.pair=true;throw error;
    }
    if(!res.ok)throw Error('通信に失敗しました。作品容量とサーバーを確認してください。');
    const dataOut=await res.json();
    if(dataOut.error)throw Error(dataOut.error);
    return dataOut;
  }catch(e){
    if(e.name==='AbortError'||e instanceof TypeError)throw Error('接続待ちです。PCとWi-Fiを確認してください。');
    throw e;
  }finally{clearTimeout(timeout);}
}
function prepare(w){
  const work=syncWork(w,w.graph);
  for(const n of work.graph.nodes){
    n.clues ||= [];
    n.tokenIds ||= n.tokenId?[n.tokenId]:[];
    delete n.tokenId;
    n.collapsed ??= false;
  }
  return work;
}
async function create(work){
  const result=await api('create',{work:prepare(work)});
  location.assign('/?work='+result.id);
}
function safeAction(parent,label,fn,cls){
  return action(parent,label,async e=>{
    const b=e.currentTarget;b.disabled=true;
    try{await fn();}
    catch(err){message(err.message,true);}
    finally{b.disabled=false;}
  },cls);
}
function showDrafts(){
  for(const k of Object.keys(localStorage).filter(k=>k.startsWith(draftPrefix))){
    let draft;
    try{draft=JSON.parse(localStorage[k]);}catch{continue;}
    const box=el('article',page,null,'pending-work');
    el('h3',box,draft.work.name+'　端末の控え');
    el('p',box,new Date(draft.time).toLocaleString('ja-JP')+'　別のタブで保存中の可能性もあります。');
    safeAction(box,'別作品として復元',()=>create({...draft.work,name:draft.work.name+'（端末の控え）'}),'primary');
    action(box,'JSON保存',()=>downloadJson('星図_退避.json',draft.work.graph));
    action(box,'控えを削除',()=>{
      if(confirm('サーバーに保存した原稿を確認しましたか？ この端末の控えだけを削除します。')){
        localStorage.removeItem(k);box.remove();
      }
    });
  }
}
const panel=el('dialog',document.body,null,'home-pair');
function panelTitle(title){
  panel.replaceChildren();
  const head=el('div',panel,null,'home-heading');
  el('h2',head,title);
  action(head,'閉じる',()=>panel.close());
  if(!panel.open)panel.showModal();
  panel.scrollTop=0;
}
async function showPairing(){
  const {codes,code}=await api('pair');
  panelTitle('スマホをつなぐ');
  el('p',panel,'同じWi-Fiのスマホで読み取ってください。5分間・1回限り有効です。登録した端末から全作品を閲覧・編集できます。');
  if(!codes.length)el('p',panel,'ネットワークが見つかりません。自宅のWi-Fiに接続し、通知領域から星図を終了して起動し直してください。');
  const grid=el('div',panel,null,'home-codes');
  for(const item of codes){
    const box=el('div',grid);
    const img=el('img',box);img.src=item.src;img.alt='スマホ登録用QRコード';
    el('p',box,new URL(item.url).origin);
  }
  if(codes.length){
    el('p',panel,'カメラが使えない場合は上のアドレスを開き、次のコードを入力します。');
    el('strong',panel,code.match(/.{4}/g).join('  '),'pair-number');
  }
  safeAction(panel,'コードを再発行',showPairing);
}
async function settings(){
  const data=await api('list');
  panelTitle('設定');
  if(homeSession.editing) action(panel,'作品設定',()=>{panel.close();openProjectSettings();});
  if(data.pc){
    el('h3',panel,'スマホ連携');
    el('p',panel,'ウィンドウを閉じても同期は続きます。停止するには、Windowsの通知領域にある星図を右クリックして「星図を終了」を選びます。');
    safeAction(panel,'スマホをつなぐ',showPairing,'primary');
    el('h3',panel,'星図　v'+data.version);
    el('p',panel,data.update||'更新状況を確認中です。');
    el('p',panel,'起動時に更新を確認します。更新が届いたら通知領域から星図を終了し、もう一度アイコンを開いてください。');
  }else{
    el('h3',panel,'ホーム画面に追加');
    el('p',panel,'作品一覧で、iPhoneはSafariの共有ボタン、AndroidはChromeの︙から「ホーム画面に追加」を選びます。端末によってはブラウザで開きます。');
    el('p',panel,'再登録を求められたら、PCの「スマホをつなぐ」に表示されるコードを入力してください。');
    el('p',panel,'PCで星図が起動中のときに接続できます。');
  }
  el('p',panel,'通信は暗号化されません。信頼できる自宅のネットワークだけで使ってください。');
}
function connect(reason){
  page.replaceChildren();
  message('端末の登録');
  el('h1',page,'星図に接続');
  el('p',page,reason||'PCの作品一覧で「スマホをつなぐ」を押し、表示された12文字のコードを入力してください。');
  const input=el('input',page,null,'home-code-input');
  input.placeholder='登録コード';input.autocomplete='off';input.spellcheck=false;
  const submit=safeAction(page,'接続する',async()=>{
    const code=input.value.toLowerCase().replace(/[\s-]/g,'');
    if(!/^[a-f0-9]{12}$/.test(code)){message('12文字のコードを確認してください。',true);return;}
    key=(await api('join',{code})).key;
    localStorage.setItem('hoshizu-pair',key);
    location.replace('/');
  },'primary');
  input.onkeydown=e=>{if(e.key==='Enter')submit.click();};
}
function pickFromBackup(backup){
  panelTitle('取り込む作品を選ぶ');
  el('p',panel,'選んだ作品をコピーします。元の星図と、このPCにある作品はそのまま残ります。');
  const list=el('div',panel,null,'home-list');
  for(const p of backup.projects){
    const button=safeAction(list,p.name,async()=>{
      const w={...p,graph:backup.graphs[p.id]};
      if(!w.mode)w.mode=inferMode(w,syncGraph(w.graph));
      panel.close();
      await create(w);
    });
    if(p.id===backup.activeProjectId)button.classList.add('primary');
  }
}
let pendingTrip='';
async function offer(p){
  const data=await api('offer',{id:p.id});
  panelTitle(data.away?'持ち出したスマホを再接続':'スマホに持ち出す');
  pendingTrip=data.away?'':p.id;
  el('h3',panel,p.name);
  el('p',panel,data.away?'持ち出した端末の同じブラウザで読み取ってください。':'スマホのカメラで5分以内に読み取り、通常のSafariまたはChromeで開いてください。「持ち出し完了」と出たらスマホの画面をブックマークして、PCを切れます。');
  const grid=el('div',panel,null,'home-codes');
  for(const code of data.codes){
    const box=el('div',grid);
    const img=el('img',box);img.src=code.src;img.alt='持ち出し用QRコード';
    el('p',box,code.host);
  }
  el('p',panel,'QRコードは他人に見せないでください。準備にはインターネットと自宅Wi-Fiが必要です。帰宅後は持ち出し版を開き「PCに戻す」を押します。');
}
async function libraryPage(){
  const data=await api('list');
  page.replaceChildren();
  message(data.pc?'自宅サーバー　PCに接続中':'自宅サーバーに接続中');
  const heading=el('div',page,null,'home-heading');
  el('h1',heading,'星図　作品一覧');
  if(data.pc)safeAction(heading,'スマホをつなぐ',showPairing,'primary');
  else safeAction(heading,'ホーム画面に追加',settings);
  el('p',page,'1作品につき編集は1台まで。別の端末で開くと閲覧画面になり、そこから編集を引き継げます。');
  showDrafts();
  const list=el('div',page,null,'home-list');
  let lastList;
  function showList(projects){
    const summary=JSON.stringify(projects.map(p=>[p.id,p.name,p.owner]));
    if(lastList===summary)return;
    lastList=summary;
    list.replaceChildren();
    for(const p of projects){
      const item=el('div',list,null,'work-unit');
      const card=action(item,'',()=>location.assign('/?work='+p.id));
      el('strong',card,p.name);
      const away=p.owner==='スマホ持ち出し中';
      el('span',card,away?'スマホ持ち出し中　／　閲覧する':p.owner?p.owner+' が編集中　／　閲覧する':'編集する　→');
      if(data.pc&&(!p.owner||away))safeAction(item,away?'接続先を更新':'スマホに持ち出す',()=>offer(p),'carry-action');
      if(away&&panel.open&&pendingTrip===p.id){
        pendingTrip='';
        panelTitle('スマホに編集権を渡しました');
        el('p',panel,'スマホで「持ち出し完了」を確認してからPCを切ってください。');
      }
    }
    if(!projects.length)el('p',list,'まだ作品がありません。下のボタンから始めましょう。');
  }
  showList(data.projects);
  async function refreshList(){
    try{if(!document.hidden)showList((await api('list')).projects);}
    catch(e){message(e.message,true);}
    finally{setTimeout(refreshList,4000);}
  }
  setTimeout(refreshList,4000);
  safeAction(page,'＋ 新しい作品',async()=>{
    const name=prompt('作品名','作品'+(data.projects.length+1))?.trim();
    if(name)await create({name,graph:{nodes:[],links:[]}});
  },'primary');
  const file=el('input',page);file.type='file';file.accept='.json,application/json';file.hidden=true;
  action(page,'作品JSONを取り込む',()=>file.click());
  file.onchange=async()=>{
    const f=file.files[0];if(!f)return;
    file.value='';
    try{
      const parsed=JSON.parse(await f.text());
      if(Array.isArray(parsed.projects)&&parsed.graphs)return pickFromBackup(parsed);
      const w=parsed.graph?parsed:{graph:parsed,name:f.name.replace(/^星図_|\.json$/g,'')};
      w.name=prompt('別作品として追加します。作品名を入力してください。',w.name)?.trim();
      if(!w.name)return;
      if(!w.mode)w.mode=inferMode(w,syncGraph(w.graph));
      await create(w);
    }catch(e){message('取り込めません。書き出しファイルを確認してください。 '+e.message,true);}
  };
  el('p',page,'以前の作品を続けるには「詳細」→「全て書き出し」で保存したファイルを取り込み、作品を選びます。');
  el('p',page,'自宅ネットワーク専用です。通信は暗号化されません。外部へのポート開放はしないでください。');
}
function loadWork(raw){
  const {graph,...metadata}=prepare(raw);
  state=graph;activeProjectId=id;projects=[{id,...metadata}];
  document.title=metadata.name+' ｜ 星図';
}
// Read-only pages never attach the editing canvas. Draw the same two charts
// with inert contents, leaving scrolling and the dialog close button available.
function viewChart(which){
  tab=which;diagramMode=true;relationsList=false;relationFocus='';
  if(!notebook.open)notebook.showModal();
  repaint();
  for(const item of desk.querySelectorAll('.flow-grid,.relation-board,.tools,.flow-key'))item.inert=true;
}
function showReader(owner,away,pc){
  take.hidden=away&&!pc;
  take.disabled=requesting;
  take.textContent=requesting?'切り替え中…':'この端末で編集';
  message(requesting?'元の端末の保存を待っています':owner?'閲覧のみ　'+owner+' が編集中':'閲覧のみ　編集できます');
  if(away){
    take.textContent=requesting?'返却待ち…':'PCに編集を戻す';
    message(requesting?'スマホで持ち出し版を開いてください。':'スマホ持ち出し中　閲覧のみ');
  }
  if(!reader){
    const title=el('h1',page);
    const tools=el('div',page,null,'reader-tools');
    for(const which of ['タイムライン','相関図'])action(tools,which,()=>viewChart(which));
    if(pc)action(tools,'PCの控えを保存',()=>downloadJson('星図_'+safeFileName(currentProject().name)+'.json',syncWork(currentProject(),state)));
    const search=el('input',tools);search.placeholder='本文・人物・資料を検索';search.type='search';
    const content=el('div',page);
    reader=()=>{
      title.textContent=currentProject().name;
      const y=library.scrollTop;
      const expanded=new Set([...content.querySelectorAll('.memo-entry[open]')].map(d=>d.dataset.memoId));
      content.replaceChildren();
      const query=search.value.trim().toLowerCase();
      function section(label,lines){
        const matches=lines.filter(line=>line&&line.toLowerCase().includes(query));
        if(!matches.length)return;
        el('h3',content,label);
        for(const line of matches)el('article',content,line);
      }
      const order=[...new Set([...state.plotOrder,...state.nodes.map(n=>n.id)])];
      const nodes=new Map(state.nodes.map(n=>[n.id,n]));
      section('本文',order.map(i=>nodes.get(i)).filter(Boolean).map(n=>describeNodeForAi({...n,type:typeOf(n.type).label}).slice(1).join('\n')));
      section('伏線',state.threads.map(t=>[t.name,t.stage,name('シーン',t.from),name('シーン',t.to),t.memo].filter(Boolean).join('　')));
      for(const type of Object.keys(fields))section(type,records().filter(r=>r.type===type).map(r=>[r.確定度,describe(r)].filter(Boolean).join('\n')));
      const memos=state.ideas.filter(idea=>ideaText(idea).toLowerCase().includes(query));
      if(memos.length){
        el('h3',content,'メモ');
        const list=el('div',content,null,'memo-list');
        for(const idea of memos.reverse()) memoEntry(list,idea).open=expanded.has(idea.id);
      }
      section('付箋',state.notes.map(n=>n.text));
      section('駒',state.tokens.map(t=>Object.entries(t).filter(([k,v])=>k!=='id'&&v).map(([k,v])=>k+'　'+v).join('\n')));
      if(!content.childElementCount)el('p',content,query?'一致する記録はありません。':'まだ本文や資料がありません。');
      library.scrollTop=y;
    };
    search.oninput=reader;
  }
  reader();
  if(notebook.open)viewChart(tab);
}
// Contenteditable fields normally commit on blur. Also journal the focused
// text without causing a render, so the cursor and undo history stay intact.
function snapshot(){
  const w=syncWork(currentProject(),structuredClone(state));
  const t=document.activeElement;
  if(!t?.dataset)return w;
  const g=w.graph,role=t.dataset.role;
  const val=(t.value??t.textContent??'').trim();
  const find=(list,attr)=>list.find(x=>x.id===t.closest('[data-'+attr+']')?.getAttribute('data-'+attr));
  const node=find(g.nodes,'node-id');
  if(node){
    if(role==='title'||role==='text')node[role]=val;
    if(role==='enemystats')node.enemyStats=val;
    const clue=node.clues.find(c=>c.id===t.dataset.clueId);
    const item=t.dataset.childId?clue?.children?.find(c=>c.id===t.dataset.childId):clue;
    if(item&&role)item[role.endsWith('condition')?'condition':'content']=val;
  }
  const idea=find(g.ideas,'idea-id'),note=find(g.notes,'note-id'),token=find(g.tokens,'token-item-id');
  if(idea&&role==='ideatext')idea.text=t.innerText;
  if(note&&role==='notetext')note.text=val;
  if(token&&(role==='name'||role==='skills'||t.dataset.stat))token[t.dataset.stat||role]=val;
  return w;
}
function journal(){
  if(!dirty)return;
  try{
    localStorage.setItem(draftKey,JSON.stringify({id,revision,time:Date.now(),work:snapshot()}));
    unsaved=false;
  }catch{unsaved=true;exportDraft.hidden=false;message('端末の控えを作れません。原稿を保存してください。',true);}
}
let delay;
function changed(){
  if(!homeSession.editing||locked)return;
  dirty=true;serial++;
  message('保存中…');
  clearTimeout(delay);
  delay=setTimeout(()=>{journal();tick();},350);
}
function startEditing(){
  if(notebook.open)notebook.close();
  library.hidden=true;take.hidden=true;
  document.body.className='home-editing';
  homeSession.editing=true;homeSession.changed=changed;
  loadCreatureTemplates();updateProjectLabel();updateEditionTabs();render();renderTokenList();fitView();
  projectBtn.title='作品名を変更';
  projectBtn.addEventListener('click',e=>{
    e.stopImmediatePropagation();
    const name=prompt('作品名を変更',currentProject().name)?.trim();
    if(name){renameProject(id,name);document.title=name+' ｜ 星図';}
  },true);
  if(pocketMode)return;
  message('編集中　保存済み');
  document.addEventListener('input',e=>{
    if(e.target.matches('[contenteditable=true],input[data-stat],input.clue-condition'))changed();
  });
  document.addEventListener('visibilitychange',()=>{
    if(document.hidden){flushSave();journal();}
    tick();
  });
  window.addEventListener('beforeunload',e=>{
    if(dirty&&!stopped){journal();e.preventDefault();e.returnValue=true;}
  });
  window.addEventListener('pagehide',()=>{
    if(stopped||!lease)return;
    flushSave();journal();
    if(!busy)api('release',{work:dirty?snapshot():null},true).catch(()=>{});
  });
}
function leave(url){
  if(!homeSession.editing){location.assign(url);return;}
  exitTo=url;tick();
}
function freeze(){
  document.activeElement?.blur();flushSave();journal();
  locked=true;
  for(const child of document.body.children)if(child!==bar)child.inert=true;
  for(const dialog of document.querySelectorAll('dialog[open]'))dialog.close();
  bar.inert=false;back.disabled=true;exportDraft.hidden=false;
}
function finish(url){
  stopped=true;
  location.replace(url);
}
function noteHandoff(pending){
  const composing=['ideaTitleInput','ideaTextInput'].some(key=>document.getElementById(key).value.trim());
  const form=document.querySelector('.timeline-transfer[open],#projectSettings[open],#recordEditor[open],#plot[open],.modal-overlay')||
    (composing&&document.getElementById('notesPage').offsetHeight?document.getElementById('notesPage'):null);
  const blocked=form||composing;
  const note=document.getElementById('home-handoff');
  if(!pending||!blocked){note?.remove();return false;}
  const warning=note||el('div',form||bar,null,'home-warning');
  warning.id='home-handoff';
  warning.textContent='編集の切り替え待ちです。入力を保存して画面を閉じてください。';
  if(form)form.prepend(warning);
  else if(warning.parentElement!==bar)bar.append(warning);
  message('フォームの保存後に切り替えます');
  return true;
}
async function pollEditor(){
  flushSave();
  if((waiting||exitTo)&&!locked&&!noteHandoff(true))freeze();
  const version=serial,work=dirty?snapshot():null;
  if(dirty)journal();
  const reply=await api(locked?'release':'sync',{work});
  if(reply.lost){
    const resume=await api('resume');
    if(resume.lease){lease=resume.lease;return;}
    if(!locked&&noteHandoff(true)){
      message('編集権が切れました。入力を確定して控えを作成してください。',true);
      return;
    }
    // This page may have been suspended for longer than its server lease.
    if(!locked)freeze();
    if(dirty){
      stopped=true;back.disabled=unsaved;
      back.onclick=()=>location.assign('/');
      message(unsaved?'編集権が切れました。原稿をファイルに保存してください。':'編集権が切れました。作品一覧で控えを復元できます。',true);
      return;
    }
    finish('/?work='+id+'&read=1');return;
  }
  revision=reply.revision;
  if(version===serial){
    dirty=false;localStorage.removeItem(draftKey);unsaved=false;
    if(work)versions(id,work.graph).catch(()=>{});
  }
  if(locked){finish(exitTo||'/?work='+id+'&read=1');return;}
  waiting=!!reply.handoff;
  if(waiting&&!noteHandoff(true)){freeze();return;}
  if(!waiting&&!exitTo){noteHandoff(false);exportDraft.hidden=!unsaved;message(dirty?'保存中…':'編集中　保存済み');}
}
async function tick(){
  if(busy||stopped)return;
  clearTimeout(timer);busy=true;
  let retry=false;
  try{
    if(homeSession.editing)await pollEditor();
    else{
      const res=await api(requesting?'take':revision||params.has('read')?'read':'open');
      const updated=!!res.work;
      if(updated)loadWork(res.work);
      revision=res.revision;
      if(res.lease){lease=res.lease;startEditing();}
      else if(updated||requesting||status.dataset.owner!==res.owner){
        showReader(res.owner,res.away,res.pc);status.dataset.owner=res.owner;
      }
    }
  }catch(e){
    retry=true;
    delete status.dataset.owner;
    if(dirty)journal();
    message(e.message+(dirty&&!unsaved?'　端末に控えあり':''),true);
    if(homeSession.editing)exportDraft.hidden=false;
  }finally{
    busy=false;
    if(!stopped)timer=setTimeout(tick,retry?3000:locked?10:requesting||dirty?650:2000);
  }
}
window.addEventListener('pageshow',e=>{if(e.persisted)location.reload();});
if(pocketMode){
  /* POCKET_CLIENT */
  return;
}
async function start(){
  document.body.classList.add('home-reading');
  back.hidden=!id;take.hidden=exportDraft.hidden=true;
  if(fragment.has('key'))key=fragment.get('key');
  if(fragment.has('pair'))key=(await api('join',{code:fragment.get('pair')})).key;
  if(!key)return connect();
  localStorage.setItem('hoshizu-pair',key);
  if(id)await tick();
  else await libraryPage();
  safeAction(bar,'設定',settings);
  if(params.has('settings'))await settings();
}
start().catch(err=>{
  if(err.pair)return connect(err.message);
  message('接続を確認してください',true);
  el('h1',page,'星図　自宅サーバー');
  el('p',page,err.message);
  action(page,'再読み込み',()=>location.reload());
});
return;
