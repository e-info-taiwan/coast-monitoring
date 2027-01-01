'use strict';
import {airMetadata, airSourceText} from './air-temperature.mjs';
import {ENTRY_FORMAT, METHODS, WEATHER, SITE_GROUPS, siteSnapshot, boardRows, photoIdValid, isReceipt} from './entry-contract.mjs';
/* Offline, framework-free prototype. All persisted values are escaped on render. */
const C = window.REEF;
const previewBoard=Object.fromEntries(['fish','invert','rare','impact'].map(k=>[k,C[k]]));
let boardVersion=ENTRY_FORMAT, boardSignature='', activityEvents=null, verifiedDraft=null;
const DEBUG = new URLSearchParams(window.location.search).get('debug')==='1';
if(!DEBUG&&window.location.protocol!=='file:')C.sites=[];
const KEY = DEBUG?'teia-reefcheck-debug-records-v1':'teia-reefcheck-records-v2';
const $ = s => document.querySelector(s);
const esc = v => String(v ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
function displayDate(value){return String(value??'').replace(/(\d{4})[-/](\d{1,2})[-/](\d{1,2})/g,(_,y,m,d)=>`${y}.${m.padStart(2,'0')}.${d.padStart(2,'0')}`);}
function displaySize(value){return String(value??'').replace(/>\s*20\s*cm/gi,'≥20cm');}
function displayTaxon(value){return String(value??'').replaceAll('櫻花蝦','清潔蝦');}
const starts = [0,25,50,75];
const points = starts.flatMap((start,s) => Array.from({length:40},(_,i)=>({key:String(start+i/2),s:s+1,p:start+i/2})));
const pointGroups = starts.flatMap((start)=>[0,10].flatMap(column=>[0,2.5,5,7.5].map(offset=>Array.from({length:5},(_,i)=>points.find(p=>p.p===start+column+offset+i/2)))));
function defaultSegment(){return window.innerWidth<=1366?1:0;}
let records = readRecords(), state = fresh(), step = 0, sheet = 'line', segment = defaultSegment(), reviewSegment = defaultSegment(), layer = 'surface', linePage = 0, reviewGroup = 0, reviewMode = 'raw';
let timer, storageFailed = false, lastCell = null, saving = false;
let currentUser = null, csrfToken = '', submitError = null;
let submitFailureKind='',entryBoardStatus=DEBUG||window.location.protocol==='file:'?'local':'loading';
function entryBoardIssue(){
  // Earlier v5 drafts have the same row IDs but no unclassified Parrotfish row.
  if(boardSignature && state.boardSignature && state.boardSignature!==boardSignature){
    const previous=JSON.parse(boardSignature);
    const total=previous.findIndex(r=>r[0]==='fish'&&r[1]===15&&r[2]==='Parrotfish'&&!r[3]);
    if(total!==-1)previous.splice(total,1);
    if(state.boardSignature===JSON.stringify(previous)&&state.boardVersion===boardVersion)
      return entryBoardStatus==='ready'?'':'請重新載入記錄板設定。';
  }
  if(state.boardVersion && state.boardVersion!==boardVersion || state.boardSignature && boardSignature && state.boardSignature!==boardSignature)
    return '草稿的記錄板版本與目前設定不符。請重新載入，若仍不符請保留備份並聯絡窗口。';
  return entryBoardStatus==='ready'||entryBoardStatus==='local'?'':entryBoardStatus==='loading'?'正在載入記錄板設定，請稍候再繼續。':'無法取得相符的記錄板設定，請重新載入；不要先補 0 或送出。';}
function entryBoardNotice(){const issue=entryBoardIssue();return issue?`<aside id="entry-board-notice" class="callout warning" role="status"><div><b>${esc(issue)}</b>${entryBoardStatus!=='loading'?button('重新載入記錄板設定','refresh-entry-board','','small'):''}</div></aside>`:'';}
let missingFishTotal=false;
function fishModeIssue(){
  return missingFishTotal && state.methods.includes('fish') && state.fishLengthMode==='combined'
    ? '目前系統尚未開放不分體長的魚類記錄板提交。可先填寫並儲存草稿，請勿改填分級數量。' : '';
}
function applyEntryBoard(board){
  entryBoardStatus='error';
  // The previous v5 board lacks row 15. Validate every other ID before
  // enabling draft-only entry; never submit a local row to that server.
  const draftOnly=Array.isArray(board?.taxa)&&!board.taxa.some(r=>r.taxon_group==='fish'&&r.name_en==='Parrotfish'&&!r.size_class);
  const expected=draftOnly?{...previewBoard,fish:previewBoard.fish.slice(0,15)}:previewBoard;
  const {lists,version,signature}=boardRows(board,expected);
  if(draftOnly)lists.fish.push([...previewBoard.fish[15],'15']);
  missingFishTotal=draftOnly;
  Object.assign(C,lists);
  boardVersion=version;boardSignature=signature;
  entryBoardStatus='ready';
}
async function refreshEntryBoard(){
  if(DEBUG||window.location.protocol==='file:')return;
  entryBoardStatus='loading';
  try{
    const response=await fetch('/api/public/reef-check/config?format='+encodeURIComponent(ENTRY_FORMAT),{credentials:'include',cache:'no-store'});
    if(!response.ok)throw Error('Board unavailable');
    const config=await response.json();
    applyEntryBoard(config.entry_boards?.[ENTRY_FORMAT]??config.entry_board);
  }
  catch{entryBoardStatus='error';}
  if(step===0){
    const notice=$('#entry-board-notice');
    if(notice)notice.outerHTML=entryBoardNotice();
    else if(entryBoardIssue())$('#main').insertAdjacentHTML('afterbegin',entryBoardNotice());
  }else render();
}
let activityBusy=false,photoBusy=false;
const photoPreviews=new Map();
const removedLocalIDs=new Set();
let environmentPreview={key:'',status:'idle',data:null},environmentVersion=0,environmentDraft='';
function fresh(meta = {}) {
  return {id:globalThis.crypto?.randomUUID?.() || `draft-${Date.now()}-${Math.random().toString(36).slice(2)}`,methods:[],handboardPhotos:[],activityCode:'',activity:null,meta:{site:'',date:'',time:'',endTime:'',majorStorms:'',lastStorm:'',depth:'',temperature:'',visibility:'',visibilityMin:'',visibilityMax:'',leader:'',scientist:'',weather:'',airTemperature:'',latitude:'',longitude:'',...meta},recorders:{line:'',fish:'',invert:''},fishLengthMode:'combined',coralMorphology:'general',line:{},down:{},healthStatus:{},disease:{},siteDescription:{},linePhase:'entry',mud:false,bleaching:false,bleach:{},fish:{},invert:{},rare:{},impact:{},custom:{fish:[],invert:[],rare:[]},rareDetails:{},notApplicable:{fish:[],invert:[],rare:[],impact:[]},rkcNote:'',otherDamageNote:'',notes:'',missingReason:'',status:'draft',step:0,updated:''};
}
function migrateRecord(record){
  if(!record?.meta)return record;
  record.disease??={};record.siteDescription??={};
  // Numeric zeros in JSON backups are observations, not empty cells.
  for(const k of ['line','down','fish','invert','rare','impact'])for(const [id,value] of Object.entries(record[k]||{})){
    if(typeof value==='number')record[k][id]=String(value);
  }
  // Legacy null isn't proof of an explicit review. Keep it pending.
  for(const k of ['endTime','majorStorms','lastStorm'])record.meta[k]??='';
  // v4 used a synthetic key for the unclassified Grouper row.
  for(let i=1;i<=4;i++)if(record.fish?.['grouper-combined:'+i]!=null && record.fish['13:'+i]==null)
    record.fish['13:'+i]=record.fish['grouper-combined:'+i];
  if(record.coordinateOrigin && ['latitude','longitude'].every(k=>record.meta[k]===record.coordinateOrigin[k])){
    record.meta.latitude=record.meta.longitude='';record.coordinateOrigin=null;
  }
  if(record.meta.visibilityMin===undefined)record.meta.visibilityMin=record.meta.visibility??'';
  if(record.meta.visibilityMax===undefined)record.meta.visibilityMax=record.meta.visibility??'';
  if(record.meta.visibility===undefined)record.meta.visibility='';
  if(record.fishLengthMode!=='split'&&record.fishLengthMode!=='combined')record.fishLengthMode='';
  if(!['entry','number-review','bleaching','complete'].includes(record.linePhase))record.linePhase='entry';
  record.healthStatus={...(record.healthStatus||{})};
  for(const [key,value] of Object.entries(record.bleached||{})){
    if(record.healthStatus[key]!=null||typeof value!=='boolean')continue;
    if(value)record.healthStatus[key]='bleached';
    else if(record.linePhase==='complete')record.healthStatus[key]='not_bleached';
  }
  delete record.bleached;
  record.activityCode=record.activityCode||'';record.activity=record.activity||null;
  record.coralMorphology=record.coralMorphology||'';record.rareDetails=record.rareDetails||{};
  record.rkcNote=record.rkcNote||'';record.otherDamageNote=record.otherDamageNote||'';
  for(const k of ['weather','airTemperature','latitude','longitude'])if(record.meta[k]===undefined)record.meta[k]='';
  record.notApplicable={fish:[],invert:[],rare:[],impact:[],...(record.notApplicable||{})};
  for(const k of ['fish','invert','rare','impact'])if(!Array.isArray(record.notApplicable[k]))record.notApplicable[k]=[];
  for(const k of ['fish','invert']){if(record.notApplicable[k].length)record.ack=false;record.notApplicable[k]=[];}
  return record;
}
function readRecords(){try{const data=JSON.parse(localStorage.getItem(KEY)||'[]');return Array.isArray(data)?data.filter(x=>x?.id&&Array.isArray(x.methods)&&x.meta&&x.line&&x.custom).map(migrateRecord):[];}catch{return [];}}
function persist(change=true){
  if(removedLocalIDs.has(state.id))return;
  if(!state.dbSave&&step===2&&entryBoardStatus==='ready'&&!entryBoardIssue()){state.boardVersion=boardVersion;state.boardSignature=boardSignature;}
  if(change){state.status='draft';state.ack=false;submitError=null;submitFailureKind='';delete state.simulatedSave;delete state.dbSave;}
  state.step=step;state.updated=new Date().toISOString();
  const i=records.findIndex(x=>x.id===state.id);
  if(i<0)records.push(structuredClone(state));else records[i]=structuredClone(state);
  try{
    localStorage.setItem(KEY,JSON.stringify(records));
    storageFailed=false;
    const saveInfo = isReceipt(state.dbSave) ? '已存入資料庫 · 本機留存' : (currentUser ? `草稿（${currentUser.name || currentUser.email}）` : '草稿已儲存在此裝置');
    $('#save-status').textContent=saveInfo;
    $('#save-status').classList.remove('storage-warning');
  }catch{
    storageFailed=true;
    $('#save-status').textContent='儲存失敗，請下載草稿';
    $('#save-status').classList.add('storage-warning');
    toast('此瀏覽器無法儲存，請下載草稿備份。');
  }
}
function toast(text){$('#toast').textContent=text;$('#toast').hidden=false;clearTimeout(timer);timer=setTimeout(()=>$('#toast').hidden=true,4200);}
function methodList(){return ['line','fish','invert'].filter(k=>state.methods.includes(k));}
function sheetList(){return methodList().flatMap(k=>k==='invert'?['invert','rare','impact']:[k]);}
function recorderName(k){return {line:'底質',fish:'指標性魚類',invert:'指標性無脊椎動物'}[k]+'記錄者';}
function sheetTitle(k){return {fish:'指標性魚類記錄板',invert:'指標性無脊椎動物記錄板',impact:'環境衝擊記錄（件數）'}[k]||`${sheetName(k)}記錄板`;}
function sheetName(k){return {line:'底質',fish:'魚類',invert:'無脊椎動物',rare:'罕見生物',impact:'環境衝擊'}[k];}
function siteName(){const s=C.sites.find(s=>s[2]===state.meta.site||s[1]===state.meta.site);return s?.[1] || '尚未選擇樣點';}
function siteId(){const s=C.sites.find(s=>s[2]===state.meta.site||s[1]===state.meta.site);return s&&s[3]?s[3]:0;}
function eventId(){
  const m=state.meta,code=selectedSiteDetails().site_code||'',tm=m.time||'na',parts=timeParts();
  if(!/^[A-Za-z0-9]+(?:-[A-Za-z0-9]+)*$/.test(code)||!/^\d{4}-\d{2}-\d{2}$/.test(m.date)||!Number.isFinite(Number(m.depth))||Number(m.depth)<0.1||Number(m.depth)>15)return '';
  if(tm==='na'&&(parts.hour||parts.minute)&&m.time!=='na')return '';
  if(tm!=='na'&&!/^([01]\d|2[0-3]):[0-5]\d$/.test(tm))return '';
  return `RC_${m.date.replaceAll('-','')}_${code}_${tm.replace(':','')}_${Number(m.depth)}`;
}
function eventKey(){const m=state.meta;return `${m.site}|${m.date}|${m.time.replace(':','-')}|${Number(m.depth)}m`;}
function duplicateRecord(){
  const currentIndex=records.findIndex(r=>r.id===state.id);
  return records.find((r,i)=>r.id!==state.id&&r.meta.site===state.meta.site&&r.meta.date===state.meta.date&&r.meta.time===state.meta.time&&Number(r.meta.depth)===Number(state.meta.depth)&&
    (i<currentIndex||['line','fish','invert','rare','impact'].some(k=>Object.values(r[k]||{}).some(v=>v!==''))));
}
function button(text,action,extra='',kind=''){return `<button type="button" class="button ${kind}" data-action="${action}" ${extra}>${text}</button>`;}
function intro(n,title,description=''){return `<section class="page-intro"><h1>${title}</h1>${description?`<p>${description}</p>`:''}</section>`;}
function render(){
  lastCell=null;
  if(step===1)applySiteDefaults();
  if(environmentDraft!==state.id){environmentDraft=state.id;invalidateEnvironment(false);}
  const debugLink=$('#debug-mode-link');
  debugLink.hidden=window.location.protocol!=='file:'&&!DEBUG;
  debugLink.href=DEBUG?'?':'?debug=1';
  debugLink.textContent=DEBUG?'離開測試模式':'開啟測試模式';
  $('#workflow').innerHTML=[['調查數據輸入','準備本次調查的記錄板或照片'],['調查樣點資訊','每次僅填寫同一深度的調查資料'],['輸入調查數據','依原始記錄板逐格填寫'],['檢查與提交','']].map(([a,b],i)=>`<button class="step ${step===i?'active':step>i?'done':''}" data-action="step" data-step="${i}" ${step===i?'aria-current="step"':''}><span class="step-num">${step>i?'✓':i+1}</span><span><b>${a}</b>${b?`<small>${b}</small>`:''}</span></button>`).join('');
  const page=step===0?chooseView():step===1?metaView():step===2?boardView():step===3?reviewView():completeView();
  $('#main').innerHTML=(DEBUG?'<aside class="debug-banner" role="status"><b>測試模式</b><span>可跳關預覽，不會送出。</span></aside>':'')+page
    .replace('垃圾分級由件數自動換算', '珊瑚損害與垃圾均由件數自動分級')
    .replace('垃圾顯示原始件數', '珊瑚損害與垃圾顯示原始件數');
  if(step<4&&entryBoardIssue())$('#main').insertAdjacentHTML('afterbegin',entryBoardNotice());
  $('#workflow').inert=saving;$('.topbar').inert=saving;
  updateCounters();
  if(step===1){updateCoordinateFields();void refreshEnvironment();}
}
function go(n){
  if(isReceipt(state.dbSave)&&n<4){
    state={...structuredClone(state),id:fresh().id,handboardPhotos:[],activity:null,status:'draft',ack:false,uploaded:false};
    delete state.dbSave;delete state.simulatedSave;step=0;n=0;
    toast('先前投稿與回執已保留，另存為新草稿。請重新核對活動並附上本次照片。');
  }
  if(DEBUG&&n>0&&!state.methods.length){state.methods=['line'];sheet='line';}
  if(!DEBUG&&n>0&&!state.methods.length){toast('先選擇至少一種調查。');return;}
  if(!DEBUG&&n>0&&(!state.activity||verifiedDraft!==state.id||activityBusy||state.activity.demo)){step=0;render();toast('請先確認活動代碼。');return;}
  if(!DEBUG&&n>1){const errors=metaErrors();if(errors.length){step=1;render();$('#meta-error').textContent=errors.join('；');$('#metadata-form').reportValidity();return;}
    const duplicate=!selectedEvent()&&duplicateRecord();
    if(duplicate&&state.independentEventKey!==eventKey()){modal('此場次已有其他紀錄',`<p>可以開啟原紀錄繼續填寫；若是另一位潛水員的觀察，請另建獨立紀錄，交由管理員合併。</p><div class="actions">${button('返回核對資訊','duplicate-back')}${button('開啟原紀錄','resume',`data-id="${esc(duplicate.id)}"`)}${button('另建獨立觀察紀錄','duplicate-independent',`data-next="${n}"`,'primary')}</div>`);return;}
  }
  if(!DEBUG&&n===3&&state.methods.includes('line')&&state.linePhase!=='complete'){step=2;sheet='line';render();toast('請先確認全部原始代號並完成白化標記。');return;}
  step=n;if(step===1)applySiteDefaults();if(step===2&&!sheetList().includes(sheet))sheet=sheetList()[0];
  persist(false);render();$('#main').focus();window.scrollTo({top:0});
}
function miniTable(k){return `<table class="mini-sheet" aria-hidden="true"><thead><tr><th>${k==='line'?'m':'物種'}</th><th>第 1 子樣區</th><th>第 2 子樣區</th><th>第 3 子樣區</th><th>第 4 子樣區</th></tr></thead><tbody>${[0,1,2].map((r)=>`<tr><td>${k==='line'?r*.5:k==='fish'?['蝶魚','石鱸','笛鯛'][r]:['清潔蝦','海膽','海參'][r]}</td>${[0,1,2,3].map(()=>'<td>—</td>').join('')}</tr>`).join('')}</tbody></table>`;}
function chooseView(){
  const other=records.filter(r=>r.id!==state.id&&r.status==='draft');
  return intro(1,'調查數據輸入','台灣珊瑚礁體檢 · 選擇調查類別，可複選。')+
    activityView()+eventPicker()+(other.length?`<div class="saved-banner"><span>可在本機草稿與紀錄繼續輸入先前的草稿。</span>${button('打開草稿 →','drafts','','quiet')}</div>`:'')+
    `<div class="method-grid">${Object.entries(C.methods).map(([k,m],i)=>`<label class="method-card"><input type="checkbox" name="method" value="${k}" ${state.methods.includes(k)?'checked':''} ${submitted(k)&&!state.methods.includes(k)?'disabled':''} aria-label="${m.name}"><h2>${m.name}${submitted(k)?'（已提交）':''}</h2>${miniTable(k)}<span class="mini-caption">${k==='invert'?'包含罕見生物、環境衝擊':''}</span></label>`).join('')}</div>
    <div class="actions"><span id="selection-count" class="selection-count">已選擇 ${state.methods.length} 種調查</span>${button('下一步：輸入樣點資訊 <span class="arrow">→</span>','step','data-step="1"','primary')}</div>`;
}
function activityView(){return `<section class="panel activity-panel"><h2>活動代碼</h2><div class="activity-code-row"><label class="field"><span class="sr-only">活動代碼</span><input data-activity-code value="${esc(state.activityCode)}" autocomplete="off" autocapitalize="characters" placeholder="活動窗口提供的代碼" ${activityBusy?'disabled':''}></label>${button(activityBusy?'確認中…':'確認活動代碼','verify-activity',activityBusy?'disabled':'','primary')}</div>${state.activity?`<p class="review-ok">✓ ${esc(state.activity.name)} · ${esc(displayDate(state.activity.start_date))}–${esc(displayDate(state.activity.end_date))}${state.activity.demo?' · 測試活動':''}</p>`:''}<p id="activity-error" class="form-error" role="alert"></p>${DEBUG?button('帶入測試活動','demo-activity','','quiet small'):''}</section>`;}
function allowedSites(){return state.activity&&!state.activity.demo?C.sites.filter(s=>state.activity.site_ids.includes(s[3])):C.sites;}
// Other volunteers' event summaries live only in this verified session, never in a backup.
function activityVerified(){return verifiedDraft===state.id&&activityEvents!==null;}
function currentEvents(){return activityVerified()&&Array.isArray(activityEvents)?activityEvents:null;}
function selectedEvent(){return currentEvents()?.find(x=>x.event_db_id===Number(state.meta.eventDBID));}
function matchingCylinder(){
  const ev=selectedEvent(),m=state.meta;
  return ev&&ev.site_id===siteId()&&ev.survey_date===m.date&&Number(ev.depth_m)===Number(m.depth)&&ev.event_time===m.time?ev:null;
}
function submitted(k){return selectedEvent()?.submitted_methods.includes(METHODS[k])||false;}
function resumable(ev){
  return ev.can_continue&&ev.remaining_methods.length>0&&ev.event_time!=='na';
}
function sharedPerson(ev,key){
  const names=new Set(ev.submitted_methods.flatMap(m=>ev.methods?.[m]?.[key]||[])
    .filter(n=>typeof n==='string'&&n.trim()).map(n=>n.trim()));
  return names.size===1?[...names][0]:'';
}
function eventWarnings(ev){
  return [ev.identity_review_pending?'氣瓶歸屬待管理員確認':'',ev.has_conflicts?'投稿內容有差異，請核對共用資料':''].filter(Boolean).join('；');
}
function eventSummary(event){
  const site=C.sites.find(s=>s[3]===event.site_id);
  return [site?.[1],displayDate(event.survey_date),event.event_time,event.depth_m+' m'].join(' · ');
}
function eventPicker(){
  if(!state.activity||state.activity.demo)return '';
  const events=activityVerified()?activityEvents:null;
  if(!events)return '<p class="form-error">請重新確認活動代碼與氣瓶狀態。可保留草稿，暫不能提交。</p>';
  if(!Array.isArray(events))return '<p class="callout warning">活動代碼已驗證，但系統未提供既有氣瓶清單。請核對樣點、日期、深度與開始時間，系統會依這些資料比對氣瓶。</p>'+(state.meta.eventDBID?'<p>原草稿的氣瓶尚未核對。可保留全部填寫內容，改由系統比對。</p>'+button('保留內容，改用時間比對','detach-cylinder','','quiet'):'');
  return `<section class="panel"><h2>這次要填哪一支氣瓶？</h2>
    ${events.map(ev=>{
      const done=Object.keys(METHODS).filter(k=>ev.submitted_methods.includes(METHODS[k])).map(sheetName);
      const active=selectedEvent()===ev;
      return `<div class="event-option"><div><b>${esc(eventSummary(ev))}</b><p>已提交：${esc(done.join('、')||'尚無')}</p>${eventWarnings(ev)?`<p class="form-error">${eventWarnings(ev)}</p>`:''}</div>
        ${!resumable(ev)?(done.length===3?'已全部提交':'暫不可續填'):active?'✓ 續填中':button('續填這支氣瓶','select-cylinder',`data-id="${ev.event_db_id}"`,'small')}</div>`;
    }).join('')||'<p>目前沒有可續填的氣瓶。</p>'}
    ${state.meta.eventDBID?button('改填另一支氣瓶','select-cylinder','','quiet'):'<p>未選既有氣瓶時，請直接選擇本次調查項目。</p>'}
  </section>`;
}
function chooseCylinder(id){
  const ev=id?currentEvents()?.find(e=>e.event_db_id===Number(id)):null;
  if(!currentEvents()||id&&(!ev||!resumable(ev)))return;
  const site=ev&&allowedSites().find(s=>s[3]===ev.site_id);
  if(ev&&!site){toast('此樣點不在活動範圍，請重新確認活動。');return;}
  // Never reuse the previous submission's photos, counts, raw values or receipt.
  if(state.methods.length||state.handboardPhotos.length||state.meta.time)persist(false);
  const previous=state;
  state=fresh();step=0;linePage=0;layer='surface';sheet='line';verifiedDraft=state.id;
  state.activity=previous.activity;state.activityCode=previous.activityCode;
  if(ev){
    const info=ev.entry_metadata||{};
    const fields={site:site[2],eventDBID:ev.event_db_id,date:ev.survey_date,time:ev.event_time,endTime:info.end_time,
      depth:ev.depth_m,leader:sharedPerson(ev,'team_leaders'),scientist:sharedPerson(ev,'team_scientists'),temperature:ev.water_temp_c,
      weather:info.weather,majorStorms:info.destructive_storm==null?'':info.destructive_storm?'Yes':'No',lastStorm:info.last_storm,
      visibilityMin:ev.visibility_min_m,visibilityMax:ev.visibility_max_m};
    for(const [k,value] of Object.entries(fields))if(value!=null)state.meta[k]=String(value);
    state.siteDescription=siteSnapshot(info.site_snapshot);
    state.snapshotSite=siteId();
    // Recorder and photos belong to the new submission, not a previous diver.
    state.methods=Object.keys(METHODS).filter(k=>ev.remaining_methods.includes(METHODS[k]));
    initializeScientificObservations();
  }else{
    if(allowedSites().length===1)state.meta.site=allowedSites()[0][2];
    if(state.activity.start_date===state.activity.end_date)state.meta.date=state.activity.start_date;
  }
  invalidateEnvironment();persist();render();
}
function eventErrors(){
  if(DEBUG||!state.activity)return [];
  const ev=selectedEvent(),m=state.meta;
  if(m.eventDBID&&!ev)return ['請返回第一步重新核對要續填的氣瓶'];
  if(ev&&!resumable(ev))return ['這支氣瓶目前不可續填，請返回第一步確認最新狀態'];
  if(ev&&(ev.site_id!==siteId()||ev.survey_date!==m.date||Number(ev.depth_m)!==Number(m.depth)))return ['續填氣瓶的樣點、日期或深度不符，請返回第一步選擇另一支氣瓶'];
  if(methodList().some(submitted))return ['所選氣瓶已有該方法的投稿，請返回第一步核對調查項目'];
  return [];
}
function eventNotice(){
  const m=state.meta,ev=selectedEvent();
  const matches=(currentEvents()||[]).filter(x=>x.site_id===siteId()&&x.survey_date===m.date&&Number(x.depth_m)===Number(m.depth));
  const conflicts=matches.filter(x=>m.time&&x.event_time!==m.time);
  const duplicate=matches.some(x=>x.event_time===m.time&&x!==ev);
  return `<div id="event-notice" class="wide" aria-live="polite">
    ${matchingCylinder()?`<b>續填：${esc(eventSummary(ev))}</b>${eventWarnings(ev)?`<p class="form-error">${eventWarnings(ev)}</p>`:''}`:''}
    ${conflicts.length?`<p class="callout warning">同日同站同深度已有其他時間（${esc(conflicts.map(x=>x.event_time).join('、'))}）的紀錄。將列為潛在衝突，由管理員確認是否同一支氣瓶。</p>`:''}
    ${duplicate?'同時間已有紀錄，可返回第一步續填。獨立投稿會交由管理員核對，不會覆寫原值。':''}
  </div>`;
}
function verifiedEvents(activity){
  const rows=activity.events,methods=Object.values(METHODS);
  // An omitted list isn't proof that the activity has no prior surveys.
  if(rows===undefined)return 'not_provided';
  if(!Array.isArray(rows)||rows.some(ev=>!Number.isSafeInteger(ev?.event_db_id)||ev.event_db_id<1||
    !activity.site_ids.includes(ev.site_id)||ev.activity_id!=null&&ev.activity_id!==activity.activity_id||
    !ev.survey_date||!ev.event_time||!(ev.depth_m>0)||typeof ev.can_continue!=='boolean'||
    !Array.isArray(ev.submitted_methods)||!Array.isArray(ev.remaining_methods)||
    ev.submitted_methods.length+ev.remaining_methods.length!==methods.length||
    methods.some(m=>ev.submitted_methods.includes(m)===ev.remaining_methods.includes(m)))||
    new Set(rows.map(ev=>ev.event_db_id)).size!==rows.length)throw Error('氣瓶資料不完整');
  return rows;
}
async function loadActivity(code,action){
  const res=await fetch('/api/public/reef-check/activities/'+action,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({code}),credentials:'include',cache:'no-store'});
  const data=await res.json();
  if(!res.ok||!data.activity_id||!Array.isArray(data.site_ids))throw Error(data.error||'活動代碼無效或已停用。');
  return {data,events:verifiedEvents(data)};
}
async function refreshSubmittedActivity(record){
  const code=record.activityCode.trim(),id=record.activity.activity_id;
  try{
    const {data,events}=await loadActivity(code,'events');
    if(state!==record||verifiedDraft!==record.id)return;
    if(data.activity_id!==id||!Array.isArray(events))throw Error();
    activityEvents=events;
    if(step===4)render();
  }catch{
    // A refresh failure must never turn a saved receipt into a failed submission.
    if(state===record&&verifiedDraft===record.id){
      activityEvents=null;verifiedDraft=null;
      toast('投稿已儲存。氣瓶清單更新失敗，下一筆請重新確認活動代碼。');
    }
  }
}
async function verifyActivity(){
  if(activityBusy)return;
  const code=state.activityCode.trim(),draft=state.id;
  if(!code){$('#activity-error').textContent='請輸入活動代碼。';return;}
  activityBusy=true;activityEvents=null;verifiedDraft=null;render();
  try{
    const {data,events}=await loadActivity(code,'verify');
    if(state.id!==draft||state.activityCode.trim()!==code)return;
    const {activity_id,name,start_date,end_date,site_ids}=data;
    state.activity={activity_id,name,start_date,end_date,site_ids};
    activityEvents=events;verifiedDraft=draft;
    const sites=allowedSites();
    if(!state.meta.site&&sites.length===1)state.meta.site=sites[0][2];
    if(!state.meta.date&&start_date===end_date)state.meta.date=start_date;
    applySiteDefaults();persist();
  }catch(err){
    if(state.id!==draft)return;
    state.activity=null;activityBusy=false;render();
    $('#activity-error').textContent=window.location.protocol==='file:'?'本機預覽無法驗證正式活動；請開啟測試模式查看，正式填報需在網站上驗證。':err.message;return;
  }finally{activityBusy=false;}
  render();
}
function entrySettings(){return `${state.methods.includes('line')?`<fieldset class="entry-mode"><legend>是否紀錄硬珊瑚型態？ <span class="required">必選</span></legend>${[['general','否'],['classified','是（後續硬珊瑚請輸入：a,b,c）']].map(([v,label])=>`<label><input type="radio" name="coral-morphology" value="${v}" ${state.coralMorphology===v?'checked':''}>${label}</label>`).join('')}</fieldset>`:''}${state.methods.includes('fish')?`<fieldset class="entry-mode"><legend>魚類是否分體長紀錄？ <span class="required">必選</span></legend>${[['combined','否'],['split','是']].map(([v,label])=>`<label><input type="radio" name="fish-length-mode" value="${v}" ${state.fishLengthMode===v?'checked':''}>${label}</label>`).join('')}<p id="fish-mode-notice" role="status" ${fishModeIssue()?'':'hidden'}>${fishModeIssue()}</p></fieldset>`:''}`;}
function field(label,key,type='text',required=false,hint='',attrs=''){
  return `<label class="field"><span class="field-label">${label}${required?' <span class="required">必填</span>':''}</span><input name="${key}" data-meta="${key}" type="${type}" value="${esc(state.meta[key])}" ${required?'required':''} ${attrs}>${hint?`<small>${hint}</small>`:''}</label>`;
}
function timeParts(key='time'){
  const [hour='',minute='']=String(state.meta[key]==='na'?'':state.meta[key]||'').split(':');
  return state[key+'Input']||{hour,minute};
}
function timeControl(key='time'){
  const p=timeParts(key),start=key==='time',label=start?'開始時間':'結束時間';
  const part=(name,title,max)=>`<label>${title}（00–${max}）<input required name="${start?'start':'end'}-${name}" data-time-key="${key}" data-time-part="${name}" aria-label="${label}：${title}，00 至 ${max}" type="text" inputmode="numeric" autocomplete="off" maxlength="2" pattern="[0-9]{1,2}" placeholder="${title}" value="${esc(p[name])}"></label>`;
  return `<fieldset class="time-control"><legend>${label}（24 小時制） <span class="required">必填</span></legend><div class="time-parts">${part('hour','時',23)}<span aria-hidden="true">:</span>${part('minute','分',59)}</div></fieldset>`;
}
function setTimePart(part,value,finish=false,key='time'){
  const p={...timeParts(key)},max=part==='hour'?23:59;
  p[part]=String(value).replace(/[^0-9]/g,'').slice(0,2);
  if(finish&&p[part]!==''&&Number(p[part])<=max)p[part]=p[part].padStart(2,'0');
  state[key+'Input']=p;
  state.meta[key]=/^\d{1,2}$/.test(p.hour)&&Number(p.hour)<=23&&/^\d{1,2}$/.test(p.minute)&&Number(p.minute)<=59?`${p.hour.padStart(2,'0')}:${p.minute.padStart(2,'0')}`:'';
  return p[part];
}
function selectedSiteDetails(){return C.sites.find(s=>s[2]===state.meta.site||s[1]===state.meta.site)?.[4]||{};}
function applySiteDefaults(){
  const site=siteId(), details=selectedSiteDetails();
  if(!site || state.snapshotSite===site)return;
  const previous=state.snapshotSite?{}:state.siteDescription;
  state.siteDescription={...siteSnapshot(details.site_defaults),...previous};
  state.snapshotSite=site;
  state.snapshotEdited=Object.keys(previous).length>0;
}
function updateCoordinateFields(){
  if(step!==1)return;
  const hint=$('#coordinate-hint');
  if(hint)hint.textContent='只填本次實測經緯度。兩格留白時，儲存時會沿用完整的樣點座標；樣點沒有座標時保留空白。';
}
function siteDescriptionPanel(){
  if(!state.meta.site)return '';
  const values=state.siteDescription;
  function control([key,label,type,kind]){
    const value=values[key]??'';
    if(key==='state_province'||key==='city_town'){
      const site=selectedSiteDetails();
      return `<div class="field"><span class="field-label">${label}</span><span>${esc((key==='state_province'?site.county:site.location)||value||'未提供')}</span></div>`;
    }
    if(kind==='multi'){
      const selected=Array.isArray(value)?value:[value];
      return `<fieldset class="wide preset-multi"><legend>${label}（可複選）</legend>${[...new Set([...type,...selected.filter(Boolean)])].map(v=>`<label><input type="checkbox" data-site-field="${key}" value="${esc(v)}" ${selected.includes(v)?'checked':''}>${esc(v)}</label>`).join('')}</fieldset>`;
    }
    const input=Array.isArray(type)
      ?`<select data-site-field="${key}"><option value="">未提供</option>${[...new Set([...type,...(value!==''?[value]:[])])].map(v=>`<option value="${esc(v)}" ${v===value?'selected':''}>${v==='Yes'?'是':v==='No'?'否':esc(v)}${key==='river_mouth_width_m'&&Number.isFinite(Number(v))?' m（原值）':''}</option>`).join('')}</select>`
      :`<input data-site-field="${key}" type="${type||'text'}" ${type==='number'?'min="0" step="any" inputmode="decimal"':''} value="${esc(value)}">`;
    return `<label class="field"><span class="field-label">${label}</span>${input}</label>`;
  }
  return `<section class="panel" id="site-description"><h2>本次樣點資料</h2><p>${state.meta.eventDBID?'沿用此氣瓶的樣點快照，僅在需要更新時填寫。':'依樣點預設帶入，可按本次調查修正，不會更動樣點主檔。'}</p>${SITE_GROUPS.map(([label,fields],i)=>`<details ${i===0?'open':''}><summary>${label}</summary><div class="fields">${fields.filter(([key])=>values.any_protection==='Yes'||!['protection_enforced','poaching_level','banned_activities','banned_activities_other'].includes(key)).map(control).join('')}</div></details>`).join('')}</section>`;
}
function weatherControl(){
  const value=state.meta.weather;
  return `<label class="field"><span class="field-label">天氣 <span class="required">必填</span></span><select data-meta="weather" required><option value="">請選擇</option>${Object.entries(WEATHER).map(([v,label])=>`<option value="${v}" ${v===value?'selected':''}>${label} ${v}</option>`).join('')}</select>${value&&!Object.hasOwn(WEATHER,value)?`<small>原稿：${esc(value)}，請核對選項。</small>`:''}</label>`;
}
function stormControl(){
  return `<fieldset class="entry-mode wide"><legend>是否發生破壞珊瑚的重大風暴 <span class="required">必填</span></legend>${['No','Yes'].map(v=>`<label><input type="radio" name="storm" data-meta="majorStorms" value="${v}" ${state.meta.majorStorms===v?'checked':''} required>${v==='Yes'?'是':'否'}</label>`).join('')}</fieldset><div id="storm-time" class="wide">${stormTime()}</div>`;
}
function stormTime(){return state.meta.majorStorms==='Yes'?field('最近一次風暴發生時間','lastStorm','text',true,'可填中文或英文'):'';}
function environmentRequest(){
  if(DEBUG||window.location.protocol==='file:'||!state.activity||!state.activityCode||!siteId()||!/^\d{4}-\d{2}-\d{2}$/.test(state.meta.date)||!/^([01]\d|2[0-3]):[0-5]\d$/.test(state.meta.time))return null;
  return {activity_code:state.activityCode,site_id:siteId(),survey_date:state.meta.date,event_time:state.meta.time};
}
function invalidateEnvironment(clearAuto=true){if(clearAuto){if(state.airTemperatureAuto!=null&&String(state.meta.airTemperature)===String(state.airTemperatureAuto)){state.meta.airTemperature='';const field=$('[data-meta="airTemperature"]');if(field)field.value='';}state.airTemperatureAuto=null;state.airTemperatureReference=null;if(state.airTemperatureSource==='cwa_codis')state.airTemperatureSource='unknown';}environmentVersion++;environmentPreview={key:'',status:'idle',data:null};updateEnvironmentPanel();}
function environmentMarkup(){
  const ref=environmentPreview,reminder='若鄰近有測站但未抓到資料，請至後台確認樣點附近測站。';
  if(DEBUG||window.location.protocol==='file:')return '<b>氣象署參考氣溫</b><p>本機／測試模式不查詢正式氣溫。</p>';
  if(ref.status==='loading')return '<b>氣象署參考氣溫</b><p>正在查詢此樣點測站、調查日期與開始時間…</p>';
  if(ref.status==='error')return `<b>氣象署參考氣溫</b><p>暫時無法取得資料，可繼續手動填寫氣溫，不影響存草稿。</p>${button('重新查詢','refresh-environment','','quiet small')}`;
  const d=ref.data;
  if(d){
    const hasStation=Boolean(d.station_id),hasTemp=hasStation&&d.air_temperature_c!=null;
    const name=d.station_name||d.station_id||'尚未對應測站';
    return `<b>氣象署參考氣溫${hasTemp?` · ${esc(d.air_temperature_c)} °C`:''}</b><p>${esc(name)}${hasTemp&&d.observed_at?` · 觀測時間：${esc(displayDate(new Date(d.observed_at).toLocaleString('zh-TW',{timeZone:'Asia/Taipei',hour12:false})))}`:''}</p>${hasTemp?'<small>參考值；已填的氣溫不會被覆蓋。</small>':`<p>${esc(d.message||(hasStation?'此測站在開始時間附近沒有可用氣溫。':'此樣點尚未對應氣象署測站。'))}</p><small>${reminder}</small>`}`;
  }
  return '<b>氣象署參考氣溫</b><p>選好樣點、日期與開始時間後查詢；時間未記錄時請手動填寫氣溫。</p>';
}
function updateEnvironmentPanel(){if(step!==1)return;const el=$('#environment-reference');if(el)el.innerHTML=environmentMarkup();const source=$('#air-source');if(source)source.textContent=airSourceText(airMetadata(state.meta.airTemperature,state.airTemperatureReference,state.airTemperatureSource||'unknown'));}
async function refreshEnvironment(force=false){
  const input=environmentRequest();if(!input){if(environmentPreview.key)invalidateEnvironment();else updateEnvironmentPanel();return;}
  const key=JSON.stringify(input),draft=state.id;
  if(!force&&environmentPreview.key===key){updateEnvironmentPanel();return;}
  const savedRef=state.airTemperatureReference;
  if(savedRef&&(savedRef.site_id!==input.site_id||savedRef.survey_date!==input.survey_date||savedRef.event_time!==input.event_time))invalidateEnvironment();
  const version=++environmentVersion;environmentPreview={key,status:'loading',data:null};updateEnvironmentPanel();
  try{
    const response=await fetch('/api/public/reef-check/entry-environment',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(input),credentials:'include'});
    if(!response.ok)throw new Error('environment unavailable');const data=await response.json();
    if(version!==environmentVersion||state.id!==draft||JSON.stringify(environmentRequest())!==key)return;
    environmentPreview={key,status:'ready',data};
    if(data.air_temperature_c!=null&&(state.meta.airTemperature===''||(state.airTemperatureSource==='cwa_codis'&&String(state.meta.airTemperature)===String(state.airTemperatureAuto)))){state.meta.airTemperature=String(data.air_temperature_c);state.airTemperatureAuto=state.meta.airTemperature;state.airTemperatureReference=data.reference||null;state.airTemperatureSource=data.reference?'cwa_codis':'unknown';const field=$('[data-meta="airTemperature"]');if(field)field.value=state.meta.airTemperature;persist();}
  }catch(_){if(version!==environmentVersion||state.id!==draft||JSON.stringify(environmentRequest())!==key)return;environmentPreview={key,status:'error',data:null};}
  updateEnvironmentPanel();
}
function visibilityControl(){
  const m=state.meta, [lo,hi]=visibilityValues(),range=lo!==null&&hi!==null&&lo!==hi;
  return `<label class="field"><span class="field-label">能見度（m） <span class="required">必填</span></span><input name="visibility" data-meta="visibility" type="number" min="0" max="100" step="any" ${range?'':'required'} value="${range?'':esc(lo??'')}"><small id="legacy-visibility">${range?`原草稿能見度 ${esc(lo)}–${esc(hi)} m；未重新填寫前保留原範圍。`:''}</small></label>`;
}
function visibilityValues(){
  const m=state.meta,v=asNumber(m.visibility),lo=v??asNumber(m.visibilityMin),hi=v??asNumber(m.visibilityMax);
  return [lo??hi,hi??lo];
}
function temperatureFields(){return `${field('水溫（°C）','temperature','number',true,'依電腦錶即可','min="0" max="45" step="0.1" placeholder="例如 27.5"')}<aside id="environment-reference" class="environment-reference wide" aria-live="polite">${environmentMarkup()}</aside><p id="air-source" class="wide" role="status">${esc(airSourceText(airMetadata(state.meta.airTemperature,state.airTemperatureReference,state.airTemperatureSource||'unknown')))}</p>`;}
function depthChoice(){
  if(state.depthChoice==='other')return 'other';
  const v=state.meta.depth;
  return v===''?'':Number(v)===5?'5':Number(v)===10?'10':'other';
}
function depthControl(){const choice=depthChoice();return `<fieldset class="depth-control"><legend>調查深度（m） <span class="required">必填</span></legend><div class="depth-tags">${[['5','5m'],['10','10m'],['other','其他']].map(([v,label])=>`<label class="depth-tag"><input type="radio" name="depth-choice" value="${v}" ${choice===v?'checked':''} required><span>${label}</span></label>`).join('')}</div>${choice==='other'?`<label class="field depth-custom">自訂深度（m）<input name="depth" data-meta="depth" type="number" inputmode="decimal" min="0.1" max="15" step="0.1" value="${esc(state.meta.depth)}" placeholder="例如 3.8" required></label>`:''}</fieldset>`;}
function selectDepth(choice){
  if(!['5','10','other'].includes(choice))return;
  const previous=depthChoice();
  state.meta.depth=choice==='other'?(previous==='other'?state.meta.depth:''):choice;
  state.depthChoice=choice;
  persist();
}
function metaView(){return intro(2,'調查基本資料')+
  `<form id="metadata-form" ${DEBUG?'novalidate':''}><section class="panel"><div class="panel-heading"><div><h2>樣點資訊</h2></div></div><div class="fields">${eventNotice()}<label class="field wide"><span class="field-label">調查樣點 <span class="required">必填</span></span><select required name="site" data-meta="site"><option value=""></option>${[...new Set(allowedSites().map(s=>s[0]))].map(region=>`<optgroup label="${esc(region)}">${allowedSites().filter(s=>s[0]===region).map(s=>`<option value="${esc(s[2])}" ${state.meta.site===s[2]?'selected':''}>${esc(s[1])} · ${esc(s[2])}</option>`).join('')}</optgroup>`).join('')}</select></label>
  ${field('調查日期','date','date',true,'',state.activity?`min="${esc(state.activity.start_date)}" max="${esc(state.activity.end_date)}"`:'')}<div class="wide time-pair">${timeControl()}${timeControl('endTime')}</div><div id="depth-control">${depthControl()}</div>${temperatureFields()}${visibilityControl()}${weatherControl()}${field('氣溫（°C）','airTemperature','number',false,'','min="-20" max="60" step="0.1"')}${field('觀測緯度','latitude','number',false,'','min="-90" max="90" step="any"')}${field('觀測經度','longitude','number',false,'','min="-180" max="180" step="any"')}<p class="wide coordinate-hint" id="coordinate-hint"></p>${stormControl()}</div></section>${siteDescriptionPanel()}
  <section class="panel"><div class="panel-heading"><div><h2>記錄人員（請填全名，勿用綽號）</h2><p>多人以「、」分隔。</p></div></div><div class="fields">${methodList().map(k=>`<label class="field"><span class="field-label">${recorderName(k)} <span class="required">必填</span></span><input name="recorder-${k}" data-recorder="${k}" value="${esc(state.recorders[k])}" required></label>`).join('')}${field('調查隊長（或佈線員）','leader','text',true,'')}${field('科學指導員','scientist','text',true,'')}</div></section>${entrySettings()}${handboardPhotoPanel()}<p class="form-error" id="meta-error" role="alert"></p><div class="actions">${button('← 回調查項目選擇','step','data-step="0"')}<button class="button primary" type="submit">開始填寫記錄板 <span class="arrow">→</span></button></div></form>`;}
function metaErrors(){
  const m=state.meta,e=[];
  if(!String(m.leader||'').trim())e.push('請填調查隊長（或佈線員）');
  if(!String(m.scientist||'').trim())e.push('請填科學指導員');
  if(!C.sites.some(s=>s[2]===m.site)||(!DEBUG&&!siteId()))e.push('請選擇正式樣點');
  if(!/^\d{4}-\d{2}-\d{2}$/.test(m.date))e.push('請填調查日期');
  for(const [key,label] of [['time','開始'],['endTime','結束']])
    if(!/^([01]\d|2[0-3]):[0-5]\d$/.test(m[key]))e.push(`請填完整的調查${label}時間（24 小時制）`);
  if(!Object.hasOwn(WEATHER,m.weather))e.push('請選擇天氣');
  if(!['Yes','No'].includes(m.majorStorms))e.push('請回答是否發生破壞珊瑚的重大風暴');
  if(m.majorStorms==='Yes'&&!String(m.lastStorm||'').trim())e.push('請填最近一次風暴發生時間');
  if(siteId()&&!matchingCylinder()&&!selectedSiteDetails().site_code)e.push('樣點尚未設定 siteCode，請聯絡管理員');
  if(!(Number(m.depth)>=0.1&&Number(m.depth)<=15))e.push('深度請填 0.1–15 m');
  if(asNumber(m.temperature)===null||m.temperature<0||m.temperature>45)e.push('水溫請填 0–45°C');
  const [lo,hi]=visibilityValues();
  if(lo===null||hi===null||lo<0||hi>100||lo!==hi)e.push('能見度請填 0–100 m 的單一數值；舊稿區間需先核對再填寫');
  for(const [,fields] of SITE_GROUPS)for(const [key,label,type] of fields){
    const value=state.siteDescription[key];
    if(type==='number'&&value!=null&&value!==''&&(!Number.isFinite(Number(value))||Number(value)<0))e.push(label+'請填非負數值');
  }
  methodList().forEach(k=>{if(!state.recorders[k].trim())e.push(`請填${recorderName(k)}`);});
  const photos=state.handboardPhotos||[];
  if(photos.length>8||new Set(photos.map(p=>p.id)).size!==photos.length||photos.some(p=>!photoIdValid(p.id)||p.site_id!==siteId()||p.date!==m.date||p.activity_id&&p.activity_id!==state.activity?.activity_id||!methodList().some(k=>METHODS[k]===p.method)))e.push('記錄板照片與活動、樣點、日期或調查類別不符，請核對後重新上傳');
  if(photoBusy)e.push('記錄板照片仍在上傳');
  return [...e,...extraMetaErrors(),...eventErrors()];
}
function strip(){return `<section class="survey-strip" aria-label="本支氣瓶"><div><small>樣點</small><b>${esc(siteName())}</b></div><div><small>日期</small><b>${esc(displayDate(state.meta.date))}</b></div><div><small>調查開始</small><b>${esc(state.meta.time)}</b></div><div><small>深度</small><b>${esc(state.meta.depth)} m</b></div>${button('修改調查資訊','step','data-step="1"','quiet small')}</section>`;}
// Entry aliases are a handboard contract, not the database numeric_code lookup.
const entryBaseCodes=['HC','SC','RKC','NIA','SP','RC','RB','SD','SI','OT'];
const mudBaseCodes=entryBaseCodes.slice(0,8);
const entryCanonicalCodes=new Set([...entryBaseCodes,'NA','HC-a','HC-b','HC-c','SI(HC-a)','SI(HC-b)','SI(HC-c)',...mudBaseCodes.map(c=>`SI(${c})`)]);
function normalizeCode(value){
  let t=String(value??'').trim().toUpperCase().replaceAll('（','(').replaceAll('）',')');
  // Normalize punctuation/spacing only; do not guess unknown spellings (RD, NI…).
  t=t.replace(/^HC\s*-\s*([ABC])$/,'HC-$1').replace(/^SI\s*\(\s*([A-Z]+(?:\s*-\s*[ABC])?)\s*\)$/,(_,c)=>`SI(${c.replace(/\s/g,'')})`);
  if(t==='-')return 'NA';if(t==='SI(SI)')return 'SI';if(t==='0'||t==='10')return 'OT';
  if(/^[1-9]$/.test(t))return entryBaseCodes[Number(t)-1];
  if(/^[ABC]$/.test(t))return `HC-${t.toLowerCase()}`;
  if(/^HC-[ABC]$/.test(t))return `HC-${t.slice(-1).toLowerCase()}`;
  if(/^9[1-8]$/.test(t))return `SI(${mudBaseCodes[Number(t)-91]})`;
  const mudForm=t.match(/^9([ABC])$/)||t.match(/^SI\(HC-([ABC])\)$/);
  if(mudForm)return `SI(HC-${mudForm[1].toLowerCase()})`;
  return t;
}
function substrateIssue(value,down=false){
  const t=normalizeCode(value);
  if(!t)return {kind:'missing',label:'未填',message:'尚未填寫，請核對原始記錄板；必填調查不能填 NA。'};
  if(t==='NA')return {kind:'required',label:'必填',message:'必填底質調查不能填 NA，請核對原始記錄板。'};
  if(!entryCanonicalCodes.has(t))return /^SI\((OT|NA|HC-[ABC])\)$/.test(t)
    ?{kind:'combination',label:'組合未定義',message:`目前尚未定義 ${t} 這種泥下組合，請核對記錄板並交由窗口確認；不會自動改成其他底質。`}
    :{kind:'unknown',label:'未知代碼',message:`未辨識的底質代碼「${String(value).trim()}」，請依記錄板代碼表核對；不會猜測轉換。`};
  if(t==='OT'&&String(value).trim()!=='0')return {kind:'required',label:'請用 0',message:'新版其他（OT）只接受 0。舊稿保留原值，請對照記錄板後再修正。'};
  if(down&&/^SI\(/.test(t))return {kind:'layer',label:'欄位不符',message:'泥下欄請填下層本身的底質，不要再加前綴 9。'};
  if(!/^(?:[0-9abc]|9[1-8abc])$/.test(String(value).trim()))return {kind:'required',label:'請填原始代號',message:'請依記錄板填原始數字或小寫型態代號，不填轉換後的英文代碼。'};
  if(down&&t==='OT')return {kind:'combination',label:'組合未定義',message:'目前沒有 SI(OT)，請核對記錄板。'};
  if(state.coralMorphology==='classified'&&(t==='HC'||t==='SI(HC)'))
    return {kind:'mode',label:'模式不符',message:'分型態時請使用 a／b／c 或泥下 9a／9b／9c，不混填 1、91。'};
  if(state.coralMorphology!=='classified'&&/HC-[abc]/.test(t))
    return {kind:'mode',label:'模式不符',message:'請先在調查基本資料選擇紀錄硬珊瑚型態。'};
  return null;
}
function validCode(v,down=false){return substrateIssue(v,down)===null;}
function substrateFieldClass(issue){return !issue?'':['mode','layer','combination'].includes(issue.kind)?'code-warning':'invalid';}
function substrateFeedbackId(k,key){return `substrate-feedback-${k}-${String(key).replace('.','-')}`;}
function updateSubstrateField(el,showEmpty=false){
  const issue=substrateIssue(el.value,el.dataset.cell==='down'),active=Boolean((showEmpty||el.value.trim())&&issue),cls=active?substrateFieldClass(issue):'';
  el.classList.toggle('invalid',cls==='invalid');el.classList.toggle('code-warning',cls==='code-warning');el.setAttribute('aria-invalid',String(active));
  const feedback=$(`#${substrateFeedbackId(el.dataset.cell,el.dataset.key)}`);
  if(feedback){feedback.hidden=!active;feedback.textContent=active?`${issue.label}：${issue.message}`:'';feedback.classList.toggle('context-warning',cls==='code-warning');}
  return issue;
}
function substrateLegend(down=false){
 const classified=state.coralMorphology==='classified';
 const rows=C.substrates.filter(r=>(!down||r[0]!=='OT')&&(classified?r[0]!=='HC':!/^HC-/.test(r[0])));
 return `<details class="code-help"><summary>查看${down?'泥下底質':'底質'}代碼說明</summary><div class="line-legend">${rows.map(r=>`<span><b>${r[0]==='OT'?'0':r[2]} ${r[0]}</b> ${r[1]}</span>`).join('')}${down?'':`<span><b>${classified?'9a、9b、9c、92–98':'91–98'}</b> 泥下底質合成代碼</span>`}</div></details>`;
}
function normalizeNumber(v){const t=String(v).trim();return /^(na|-)$/i.test(t)?'NA':t;}
function validNumber(v,type='count'){const t=normalizeNumber(v);return t==='NA'||t!==''&&/^\d+(?:\.\d+)?$/.test(t)&&Number.isFinite(Number(t))&&Number(t)>=0&&(type==='percent'?Number(t)<=100:Number.isSafeInteger(Number(t)))&&(type!=='level'||Number(t)<=3);}
function rowsFor(k){const base=k==='fish'?fishRows():C[k].map((r,i)=>({id:String(r[k==='impact'?4:3]??i),name:r[0],zh:displayTaxon(r[1]),size:k==='impact'?'':r[2],type:k==='impact'?r[2]:'count',group:k==='impact'?r[3]:k}));return [...base,...(state.custom[k]||[]).map(r=>({...r,size:'',type:'count',group:k}))];}
function fishRows(){
  const rows=C.fish.map((r,i)=>({id:String(r[3]??i),name:r[0],zh:displayTaxon(r[1]),size:r[2],type:'count',group:'fish'}));
  const sized=new Set(rows.filter(r=>r.size).map(r=>r.name));
  // A saved, pre-change combined board actually recorded two Parrotfish classes.
  const oldReceipt=isReceipt(state.dbSave)&&state.fishLengthMode==='combined'&&
    starts.every((_,s)=>beltCellIsBlank('fish','15:'+(s+1)))&&
    starts.some((_,s)=>!beltCellIsBlank('fish','6:'+(s+1))||!beltCellIsBlank('fish','14:'+(s+1)));
  return rows.filter(r=>!sized.has(r.name)||Boolean(r.size)===(state.fishLengthMode==='split'||(oldReceipt&&r.name==='Parrotfish')));
}
function rowCanBeExcluded(k){return k==='rare'||k==='impact';}
function rowApplicable(k,id){return !rowCanBeExcluded(k)||!(state.notApplicable[k]||[]).includes(id);}
function applicableRows(k){return rowsFor(k).filter(r=>rowApplicable(k,r.id));}
function excludedRows(k){return rowsFor(k).filter(r=>!rowApplicable(k,r.id));}
// Values recorded in the other mode must never turn into zeros in this one.
function pendingFishChecks(){
  const current=fishRows();
  return C.fish.flatMap(([name,zh,size,id],i)=>{
    id=String(id??i);
    if(current.some(r=>r.id===id))return [];
    const needsCheck=starts.some((_,s)=>!beltCellIsBlank('fish',id+':'+(s+1))&&
      current.some(r=>r.name===name&&beltCellIsBlank('fish',r.id+':'+(s+1))));
    if(!needsCheck)return [];
    const values=starts.map((_,s)=>esc(state.fish[id+':'+(s+1)]??'—')).join('／');
    return [esc(zh)+' '+esc(displaySize(size)||'總數')+'：'+values];
  });
}
function legacyFishNotice(){
  const pending=pendingFishChecks();
  return pending.length?`<p class="callout warning">草稿另一種體長模式已填：${pending.join('；')}。請按原始記錄板核對並填寫目前模式，不會自動拆分、加總或補零。</p>`:'';
}
function zeroFillSheets(k){return sheetList().filter(s=>['fish','invert','rare'].includes(s)&&(!k||s===k));}
function beltCellIsBlank(k,key){return state[k][key]==null||String(state[k][key]).trim()==='';}
function zeroFillCount(k){return applicableRows(k).reduce((n,r)=>n+starts.filter((_,s)=>beltCellIsBlank(k,`${r.id}:${s+1}`)).length,0);}
function trashLevel(value){const n=Number(value);return !Number.isFinite(n)||n<0?null:n===0?0:n===1?1:n<=4?2:3;}
function extraMetaErrors(){
  const e=[],m=state.meta;
  if(entryBoardIssue())e.push(entryBoardIssue());
  if(!state.activity)e.push('請先驗證活動代碼');
  else if(!state.activity.demo){if(!allowedSites().some(s=>s[2]===m.site))e.push('樣點不在本活動範圍');if(m.date<state.activity.start_date||m.date>state.activity.end_date)e.push('日期不在本活動範圍');}
  if(state.methods.includes('fish')&&!['split','combined'].includes(state.fishLengthMode))e.push('請選擇魚類體長模式');
  if(state.methods.includes('line')&&!['general','classified'].includes(state.coralMorphology))e.push('請選擇硬珊瑚型態記錄方式');
  for(const [key,min,max,label] of [['airTemperature',-20,60,'氣溫'],['latitude',-90,90,'緯度'],['longitude',-180,180,'經度']])if(m[key]!==''&&m[key]!==undefined&&(!Number.isFinite(Number(m[key]))||Number(m[key])<min||Number(m[key])>max))e.push(`${label}格式或範圍錯誤`);
  if((asNumber(m.latitude)===null)!==(asNumber(m.longitude)===null))e.push('經緯度請一起填寫或一起留白');return e;
}
function rkcStats(){const codes=points.map(canonical).filter(c=>c&&c!=='NA'&&entryCanonicalCodes.has(c)),count=codes.filter(c=>c==='RKC').length;return {count,total:codes.length,percent:codes.length?count/codes.length*100:null,required:codes.length>0&&count/codes.length>=0.1};}
function needsOtherDamageNote(){return rowsFor('impact').filter(r=>r.name==='Coral damage: other').some(r=>starts.some((_,s)=>Number(state.impact[`${r.id}:${s+1}`])>0));}
function investigationNotes(){
  if(step===2&&(sheet==='line'?state.linePhase!=='complete':sheet!=='impact'))return '';
  const rkc=rkcStats();
  return `<section class="panel investigation-notes" id="investigation-notes"><h2>補充記錄(Comment)</h2>${state.methods.includes('line')&&rkc.required?`<p>新死珊瑚 RKC：${Number(rkc.percent.toFixed(2))}%（${rkc.count}／${rkc.total} 點）</p><label class="field"><span class="field-label">新死珊瑚達 10%：可能原因 <span class="required">必填</span></span><textarea data-state="rkcNote" placeholder="說明可能造成新死珊瑚原因或重大事件">${esc(state.rkcNote)}</textarea></label>`:''}${state.methods.includes('invert')&&needsOtherDamageNote()?`<label class="field"><span class="field-label">其他珊瑚損害說明 <span class="required">必填</span></span><textarea data-state="otherDamageNote" placeholder="例如：結螺、人為踢斷等等">${esc(state.otherDamageNote)}</textarea></label>`:''}<label class="field">備註（選填）<textarea data-state="notes" placeholder="現場補充資訊。">${esc(state.notes)}</textarea></label></section>`;
}
function bleachingSummary(){
  const stats=['HC','SC'].map(code=>starts.map((_,s)=>{
    const ps=points.filter(p=>p.s===s+1&&(code==='HC'?/^HC(?:-[abc])?$/.test(canonical(p)||''):canonical(p)==='SC'));
    return {valid:points.filter(p=>p.s===s+1).every(p=>entryCanonicalCodes.has(canonical(p))&&canonical(p)!=='NA'),total:ps.length,bleached:ps.filter(p=>pointHealthStatus(p)==='bleached').length,pending:ps.filter(p=>pointHealthStatus(p)===null).length};
  }));
  return `<section class="bleaching-summary" data-bleaching-summary><h3>珊瑚與白化統計</h3><table><thead><tr><th>統計項目</th>${starts.map((_,s)=>`<th>子樣區 ${s+1}</th>`).join('')}</tr></thead><tbody>${['HC','SC'].map((code,i)=>['total','bleached'].map(kind=>`<tr data-coral-group="${code}" data-summary-kind="${kind}"><th scope="row">${code} ${kind==='total'?'記錄總數':'白化標記數'}</th>${stats[i].map(stat=>`<td>${stat.valid?`${stat[kind]}${kind==='bleached'&&stat.pending?`<small>待確認 ${stat.pending} 格</small>`:''}`:'待確認底質'}</td>`).join('')}</tr>`).join('')).join('')}</tbody></table></section>`;
}
function entryNumberValid(k,r,value){return validNumber(value,r.type)&&(normalizeNumber(value)!=='NA'||k==='impact'&&r.type==='percent');}
function initializeScientificObservations(){if(!state.methods.includes('invert'))return;for(const r of rowsFor('impact').filter(r=>r.type==='percent'))for(let n=1;n<=4;n++){const key=`${r.id}:${n}`;if(state.impact[key]===undefined)state.impact[key]='NA';}}
function hasRequiredNA(){return sheetList().some(k=>k==='line'?points.some(p=>normalizeCode(state.line[p.key]||'')==='NA'||state.mud&&normalizeCode(state.down[p.key]||'')==='NA'):applicableRows(k).some(r=>starts.some((_,n)=>normalizeNumber(state[k][`${r.id}:${n+1}`]||'')==='NA'&&!(k==='impact'&&r.type==='percent'))));}
function missingReason(){return state.missingReason.trim()||(!hasRequiredNA()&&unknownCount()?'科導未評估':'');}
function extraEntryIssues(){
  const list=[];
  for(const k of sheetList()){const count=k==='line'?points.filter(p=>normalizeCode(state.line[p.key]||'')==='NA'||state.mud&&normalizeCode(state.down[p.key]||'')==='NA').length:applicableRows(k).reduce((n,r)=>n+starts.filter((_,i)=>normalizeNumber(state[k][`${r.id}:${i+1}`]||'')==='NA'&&!(k==='impact'&&r.type==='percent')).length,0);if(count)list.push({text:`${sheetName(k)}：${count} 格必填調查不能填 NA，請依記錄板核對；科導未評估項目可保留 NA。`,sheet:k,kind:'invalid'});}
  if(state.methods.includes('invert'))for(const k of ['rare','impact'])for(const r of excludedRows(k)){
    if(!state.custom[k]?.some(c=>c.id===r.id))list.push({text:`${sheetName(k)}：${r.zh} 是本版必要項目；請恢復此列並核對四個子樣區。`,sheet:k});
  }
  if(state.methods.includes('line')){
    if(state.linePhase!=='complete')list.push({text:'請先完成原始代號核對與白化標記。',sheet:'line'});
    const unmarked=points.find(p=>isBleachableCode(canonical(p))&&state.healthStatus[p.key]!=='unknown'&&pointHealthStatus(p)===null);
    if(unmarked)list.push({text:`${unmarked.p} m 珊瑚點尚未核對白化。`,sheet:'line',key:unmarked.key});
    if(rkcStats().required&&!state.rkcNote.trim())list.push({text:'RKC 已達 10%，請填寫可能原因。',field:'rkcNote'});
  }
  if(state.methods.includes('invert')&&needsOtherDamageNote()&&!state.otherDamageNote.trim())list.push({text:'已記錄其他珊瑚損害，請填寫獨立說明。',field:'otherDamageNote'});
  return list;
}
function rareDetailFields(){return state.custom.rare.length?`<section class="rare-details"><h3>其他</h3>${state.custom.rare.map(r=>`<div class="fields"><label class="field">備註（選填）<input data-rare-detail="notes" data-row-id="${r.id}" value="${esc(state.rareDetails[r.id]?.notes||'')}" placeholder="其他調查時的觀察"></label></div>`).join('')}</section>`:'';}
function activeMudPoints(){return points.filter(p=>normalizeCode(state.line[p.key]||'')==='SI');}
function groupProblem(index,currentLayer=layer){
  const group=pointGroups[index]||[];
  if(currentLayer==='down')return group.find(p=>normalizeCode(state.line[p.key]||'')==='SI'&&!validCode(state.down[p.key]||'',true));
  return group.find(p=>!validCode(state.line[p.key]||''));
}
function sheetStats(k){
  const cells=k==='line'?points.map(p=>({v:state.line[p.key]||'',valid:v=>validCode(v)})):applicableRows(k).flatMap(r=>starts.map((_,i)=>({v:state[k][`${r.id}:${i+1}`]||'',valid:v=>entryNumberValid(k,r,v)})));
  return {total:cells.length,filled:cells.filter(c=>c.v!=='').length,valid:cells.filter(c=>c.valid(c.v)).length,missing:cells.filter(c=>c.v==='').length,invalid:cells.filter(c=>c.v!==''&&!c.valid(c.v)).length,na:cells.filter(c=>normalizeNumber(c.v)==='NA').length};
}
function boardAdvanceButton(){
  if(sheet==='line'){
    if(state.linePhase==='entry')return button('檢查全部數字 →','review-line-numbers','',linePage===pointGroups.length-1?'primary':'quiet');
    if(state.linePhase==='number-review')return button('數字正確，開始標記白化 →','confirm-line-numbers','','primary');
    if(state.linePhase==='bleaching')return button('完成白化標記 →','confirm-line-bleaching','','primary');
  }
  const next=sheetList()[sheetList().indexOf(sheet)+1];return button(next?`下一步：${sheetName(next)} →`:'填寫完畢，整體檢查 →','next-sheet','','primary');
}
function boardView(){if(!sheetList().includes(sheet))sheet=sheetList()[0];return '<h1 class="sr-only">輸入調查數據</h1>'+strip()+
  `<nav class="sheets-nav" aria-label="調查記錄板">${sheetList().map(k=>`<button class="sheet-tab ${sheet===k?'active':''}" data-action="sheet" data-sheet="${k}" ${sheet===k?'aria-current="page"':''}>${sheetName(k)}</button>`).join('')}</nav><section class="board"><div class="board-head"><h2>${sheetTitle(sheet)}</h2><span class="progress"><strong id="filled-count"></strong> / <span id="total-count"></span> <small>已填</small></span></div>${sheet==='fish'?legacyFishNotice():''}${sheet==='line'?lineBoard():beltBoard(sheet)}${sheet==='rare'?rareDetailFields():''}<div class="field-focus" id="field-focus" aria-live="polite" hidden></div></section>
  ${investigationNotes()}
  <div class="actions sticky-actions">${button('← 調查資訊','step','data-step="1"')}<div class="right">${button('下載草稿','export-draft','','quiet')}${zeroFillSheets(sheet).length?button('將空格填入零','zero',`data-sheet="${sheet}"`):''}${boardAdvanceButton()}</div></div>`;}
function groupLabel(group){return `子樣區 ${group[0].s}｜${group[0].p}–${group[4].p} m`;}
function groupPosition(index){return {segment:Math.floor(index/8)+1,within:index%8+1};}
function linePhaseSteps(){const phase=state.linePhase||'entry',current={entry:1,'number-review':2,bleaching:3,complete:4}[phase];return `${''}<div class="line-phase" aria-label="底質填寫流程">${['填入代號','確認代號','標記白化','最後確認'].map((label,i)=>{const cls=current===i+1?'active':current>i+1?'done':'',content=`<b>${current>i+1?'✓':i+1}</b>${label}`;return DEBUG||i+1<current?`<button type="button" class="${cls}" data-action="${DEBUG?'debug-line-phase':'line-return-phase'}" data-phase="${['entry','number-review','bleaching','complete'][i]}" ${current===i+1?'aria-current="step"':''}>${content}</button>`:`<span class="${cls}">${content}</span>`;}).join('')}</div>`;}
function lineLocator(){
  const group=pointGroups[linePage],values=layer==='down'?state.down:state.line,first=Math.floor(linePage/4)*4,columnStart=pointGroups[first][0].p;
  return `<section class="line-locator" aria-label="目前記錄板欄位對照"><div class="locator-heading"><b>子樣區 ${group[0].s}</b><span>${columnStart}–${columnStart+9.5} m</span></div><div class="locator-column"><div class="locator-column-head"><span>m</span><span>代號</span></div>${[0,1,2,3].map(row=>{const index=first+row,ps=pointGroups[index];return `<button type="button" class="locator-group ${index===linePage?'active':''}" data-action="locate-line-group" data-group="${index}" ${index===linePage?'aria-current="location"':''} aria-label="子樣區 ${group[0].s}，${ps[0].p} 至 ${ps[4].p} 公尺${index===linePage?'，目前輸入位置':''}">${ps.map(p=>`<span class="locator-cell"><small>${p.p}</small><i data-map-key="${p.key}">${esc(values[p.key]||'·')}</i></span>`).join('')}</button>`;}).join('')}</div></section>`;
}
function lineGroupNav(groupIndexes=pointGroups.map((_,i)=>i),action='line-page'){
  const cursor=Math.max(0,groupIndexes.indexOf(linePage)),prev=groupIndexes[cursor-1],next=groupIndexes[cursor+1];
  return `<div class="zoom-nav">${button('← 上一組',action,prev===undefined?'disabled':`data-group="${prev}"`,'small')}${next===undefined?'':button('確認這 5 格，下一組 →',action,`data-group="${next}"`,'primary small')}</div>`;
}
function lineEntryBoard(){
  if(!state.mud)layer='surface';const isDown=layer==='down',group=pointGroups[linePage]||pointGroups[0],values=isDown?state.down:state.line,pos=groupPosition(linePage);
  return `${linePhaseSteps()}<div class="line-zoom-head"><div>${state.mud?`<p class="eyebrow">${isDown?'泥下底質':'表面底質'}</p>`:''}<h3>${groupLabel(group)}</h3></div><strong aria-label="本子樣區第 ${pos.within} 組，共 8 組">${pos.within}<small>/ 8 組</small></strong></div>
  <div class="zoom-progress" aria-hidden="true"><i style="width:${pos.within/8*100}%"></i></div>
  ${state.mud?`<div class="layer-switch">${button('上：表面數字','layer','data-layer="surface"',layer==='surface'?'primary':'')}${button('下：泥下數字','layer','data-layer="down"',isDown?'primary':'')}</div>`:''}
  <div class="line-entry-workspace">${lineLocator()}
  <div class="line-entry-input"><div class="line-zoom-list">${group.map((p,i)=>{const v=values[p.key]||'',enabled=!isDown||normalizeCode(state.line[p.key]||'')==='SI',k=isDown?'down':'line',issue=enabled&&v?substrateIssue(v,isDown):null,id=substrateFeedbackId(k,p.key),cls=substrateFieldClass(issue);return `<label class="line-zoom-row ${enabled?'':'disabled'}"><span><b>${p.p} m</b></span><input type="text" inputmode="text" autocapitalize="off" autocomplete="off" spellcheck="false" data-cell="${k}" data-key="${p.key}" data-order="${linePage*5+i}" data-segment="${p.s}" data-position="${p.p}" aria-label="第 ${p.s} 子樣區 ${p.p} m ${isDown?'泥下':'表面'}底質原始代號" aria-describedby="${id}" value="${esc(v)}" placeholder="${enabled?'':'不適用'}" ${enabled?'':'disabled'} class="${cls}" ${issue?'aria-invalid="true"':''}><small id="${id}" class="substrate-feedback ${cls==='code-warning'?'context-warning':''}" ${issue?'':'hidden'}>${issue?esc(`${issue.label}：${issue.message}`):''}</small></label>`;}).join('')}</div>${lineGroupNav()}</div>
  </div>
  ${substrateLegend(isDown)}
  <div class="line-bottom"><p id="mud-progress" class="inline-note"></p></div>`;
}
function substrateHandboard(mode='raw',marking=false,readOnly=false){
  const down=state.mud&&layer==='down'&&mode==='raw'&&!marking,values=down?state.down:state.line;
  return `<div class="raw-board-scroll" tabindex="0" role="region" aria-label="${down?'泥下':'表面'}底質記錄板，可左右滑動"><table class="raw-review-board"><caption class="sr-only">${down?'泥下':'表面'}底質記錄板</caption><thead><tr>${starts.map((start,s)=>`<th colspan="4" scope="colgroup">子樣區 ${s+1}<small>${start}–${start+19.5} m</small></th>`).join('')}</tr><tr>${starts.map(()=>`<th scope="col">m</th><th scope="col">${mode==='raw'?'代號':'代碼'}</th><th scope="col">m</th><th scope="col">${mode==='raw'?'代號':'代碼'}</th>`).join('')}</tr></thead><tbody>${Array.from({length:20},(_,row)=>`<tr class="${row%5===4?'group-end':''}">${starts.map((start,s)=>[0,1].map(col=>{
    const key=String(start+col*10+row/2),p=points.find(p=>p.key===key),code=canonical(p),v=mode==='raw'?values[key]||'':code||'',applicable=!down||normalizeCode(state.line[key]||'')==='SI',issue=applicable?substrateIssue(v,down):null,index=s*8+col*4+Math.floor(row/5);
    const note=issue&&v?`<small title="${esc(issue.message)}">${esc(issue.label)}</small>`:'';
    const content=marking?`<div class="raw-marking-cell" data-review-key="${key}"><b>${esc(v||'未填')}</b>${note}${mode==='raw'&&state.mud&&normalizeCode(state.line[key]||'')==='SI'?`<small>下：${esc(state.down[key]||'未填')}</small>`:''}${isBleachableCode(code)?(readOnly?bleachReadOnly(p):bleachMarker(p,code)):'<small>—</small>'}</div>`:`<button type="button" data-action="edit-line-group" data-group="${index}" data-layer="${down?'down':'surface'}" data-review-key="${key}" aria-label="子樣區 ${s+1}，${key} 公尺，${down?'泥下':'表面'}原始值 ${esc(v||'未填')}${issue?'，'+esc(issue.label)+'：'+esc(issue.message):''}，點選修改">${esc(v||'未填')}${note}</button>`;
    return `<th scope="row" class="raw-position ${col===0?'segment-start':''}">${key}</th><td class="${applicable?(issue?(substrateFieldClass(issue)==='code-warning'?'raw-warning':'raw-error'):''):'raw-inactive'}">${applicable?content:'<span aria-label="不適用">—</span>'}</td>`;
  }).join('')).join('')}</tr>`).join('')}</tbody></table></div>`;
}
function lineNumberReview(){
  const complete=state.linePhase==='complete';if(!state.mud)layer='surface';
  if(complete)return `${linePhaseSteps()}<div class="number-review-head"><h3>最後確認</h3></div><div id="review-line-panel" data-review-line-panel>${reviewLinePanel()}</div>${bleachingSummary()}`;
  return `${linePhaseSteps()}<div class="number-review-head"><div><h3>再檢查一次吧！</h3></div><p>點選數字可修改。</p></div>${state.mud?`<div class="layer-switch">${button('上：表面數字','layer','data-layer="surface"',layer==='surface'?'primary':'')}${button('下：泥下數字','layer','data-layer="down"',layer==='down'?'primary':'')}</div>`:''}${substrateHandboard()}${complete?bleachingSummary():''}`;
}
function bleachingGroupIndexes(){return pointGroups.map((group,i)=>group.some(p=>isBleachableCode(canonical(p)))?i:-1).filter(i=>i>=0);}
function lineBleachingBoard(){
  return `${linePhaseSteps()}<div class="number-review-head"><h3>標記白化與疾病</h3><p>點選表面或泥下珊瑚。無法判斷請選「未知」；完成時，其餘未標記的珊瑚將確認為未白化。疾病另記。</p></div>${substrateHandboard('raw',true)}${bleachingSummary()}`;
}
function lineBoard(){
  if(state.linePhase==='number-review'||state.linePhase==='complete')return lineNumberReview();
  if(state.linePhase==='bleaching')return lineBleachingBoard();
  return lineEntryBoard();
}
function bleachTable(){return `<div class="table-scroll"><table class="slate belt-table"><caption>分段白化點數（不是百分比）</caption><thead><tr><th>底質類型</th>${starts.map((_,s)=>`<th>子樣區 ${s+1}</th>`).join('')}</tr></thead><tbody>${['HC','SC'].map((code,ci)=>`<tr><th class="row-label">${code} 白化點數</th>${starts.map((_,s)=>`<td><input data-cell="bleach" data-key="${code}:${s+1}" data-order="${ci*4+s}" aria-label="${code} 子樣區 ${s+1}白化點數" value="${esc(state.bleach[`${code}:${s+1}`]||'')}" placeholder="·" inputmode="numeric"></td>`).join('')}</tr>`).join('')}</tbody></table></div>`;}
function beltBoard(k){if(k==='fish'&&!state.fishLengthMode)return `<div class="empty-bleaching"><h3>先選擇魚類體長模式</h3><p>依記錄板決定分體長或不分體長，才能顯示正確列。</p>${button('返回選擇體長模式','step','data-step="1"','primary')}</div>`;const rows=rowsFor(k),excluded=excludedRows(k).length;return `<div class="board-tools"><span>${k==='impact'?'珊瑚損害與垃圾填件數：一個寶特瓶是 1 件、一坨魚線是 1 件、判斷為同一事件造成珊瑚損害為 1 件。':rowCanBeExcluded(k)?'確實調查但未發現請填 0 ，代表沒有該物種的目擊紀錄。':'確實調查但未發現請填 0 ，代表沒有該物種的目擊紀錄。'}</span><div class="tool-actions">${k==='impact'?button('查看系統分級','impact-help','','small quiet'):''}</div></div>
  ${excluded?`<div class="excluded-summary">已標記 ${excluded} 列「本記錄板未列」；這些列不會產生觀測資料。</div>`:''}
  <div class="table-scroll belt-scroll" tabindex="0" role="region" aria-label="${sheetName(k)}記錄板，可上下左右捲動，表頭固定"><table class="slate belt-table"><caption class="sr-only">${sheetName(k)}記錄板</caption><colgroup><col class="row-name"><col><col><col><col><col class="sum-col"></colgroup><thead><tr><th scope="col">調查項目</th>${starts.map((s,i)=>`<th scope="col">子樣區 ${i+1}<small>${s}–${s+20} m</small></th>`).join('')}<th scope="col">${k==='impact'?'合計／換算':'合計'}</th></tr></thead><tbody>${rows.map((r,ri)=>{const applicable=rowApplicable(k,r.id);return `<tr class="${applicable?'':'row-not-applicable'}"><th class="row-label" scope="row">${esc(r.zh)} ${r.size?`<span class="mini-badge">${esc(displaySize(r.size))}</span>`:''}<small>${esc(r.name)}${k==='impact'&&r.type==='percent'?' · %':''}</small>${rowCanBeExcluded(k)&&!applicable?`<label class="row-applicability"><input type="checkbox" data-row-applicability data-sheet="${k}" data-row-id="${r.id}" ${applicable?'':'checked'}> 本記錄板未列</label>`:''}</th>${starts.map((_,s)=>{const key=`${r.id}:${s+1}`,v=state[k][key]||'';return `<td><input type="text" inputmode="${r.type==='percent'?'decimal':'numeric'}" autocomplete="off" data-cell="${k}" data-key="${key}" data-type="${r.type}" data-order="${ri*4+s}" aria-label="${esc(r.zh+' '+displaySize(r.size))} 子樣區 ${s+1}${k==='impact'?(r.type==='count'?'原始件數':'百分比'):'數量'}" value="${esc(v)}" placeholder="${applicable?'·':'—'}" ${applicable?'':'disabled'} class="${v&&!entryNumberValid(k,r,v)?'invalid':''}"></td>`;}).join('')}<td class="row-total" data-total-sheet="${k}" data-row-id="${r.id}">—</td></tr>`;}).join('')}</tbody></table></div>
  ${k==='rare'?`<div class="custom-row"><input id="custom-name" aria-label="其他罕見生物名稱" placeholder="其他罕見生物名稱" maxlength="80">${button('＋ 新增','add-custom','data-sheet="rare"','small')}</div>`:''}${k!=='impact'?state.custom[k].map(r=>`<div class="custom-row"><span>其他：${esc(r.zh)}</span>${button('修改名稱／移除','edit-custom',`data-sheet="${k}" data-id="${r.id}"`,'small quiet')}</div>`).join(''):''}`;}

function rowSummary(k,r,vals){
  if(!vals.every(v=>validNumber(v,r.type)&&normalizeNumber(v)!=='NA'))return '—';
  const numbers=vals.map(Number),sum=numbers.reduce((a,b)=>a+b,0);
  if(k==='impact'&&(r.group==='trash'||r.group==='coral_damage'))return `${sum} 件 · ${numbers.map(trashLevel).join('/')} 級`;
  if(k==='impact')return `平均 ${Math.round(sum/4*100)/100}${r.type==='percent'?'%':''}`;
  return String(sum);
}
function updateCounters(){
  if(step!==2)return;
  document.querySelectorAll('[data-map-key]').forEach(el=>{el.textContent=(layer==='down'?state.down:state.line)[el.dataset.mapKey]||'·';});
  for(const k of sheetList()){const s=sheetStats(k),el=$(`[data-tab-count="${k}"]`);if(el)el.textContent=`${s.filled}/${s.total}`;}
  const st=sheetStats(sheet);$('#filled-count').textContent=st.filled;$('#total-count').textContent=st.total;
  document.querySelectorAll('[data-total-sheet]').forEach(el=>{const k=el.dataset.totalSheet,r=rowsFor(k).find(r=>r.id===el.dataset.rowId);if(!rowApplicable(k,r.id)){el.textContent='未列';return;}const vals=starts.map((_,i)=>state[k][`${r.id}:${i+1}`]||'');el.textContent=rowSummary(k,r,vals);});
  if($('#mud-progress')){const ps=activeMudPoints(),n=ps.filter(p=>validCode(state.down[p.key]||'',true)).length;$('#mud-progress').textContent=state.mud?`已紀錄有 ${ps.length} 處為 SI ，泥下已填 ${n} / ${ps.length}。`:'';}
}
function issueLocations(k,kind){
  const entries=k==='line'?points.map(p=>({v:state.line[p.key]||'',valid:v=>validCode(v),label:`第 ${p.s} 子樣區 ${p.p} m處`})):
    applicableRows(k).flatMap(r=>starts.map((_,s)=>({v:state[k][`${r.id}:${s+1}`]||'',valid:v=>entryNumberValid(k,r,v),label:`${r.zh}${r.size?' '+displaySize(r.size):''} 子樣區 ${s+1}`})));
  const found=entries.filter(x=>kind==='missing'?x.v==='':x.v!==''&&!x.valid(x.v));return found.slice(0,3).map(x=>x.label).join('、')+(found.length>3?'等':'');
}
function substrateIssues(down=false){
  const groups=new Map(),values=down?state.down:state.line;
  for(const p of down?activeMudPoints():points){const issue=substrateIssue(values[p.key]||'',down);if(!issue||!down&&issue.kind==='missing')continue;const group=groups.get(issue.kind)||{issue,points:[]};group.points.push(p);groups.set(issue.kind,group);}
  return [...groups.values()].map(({issue,points:ps})=>({text:`${down?'泥下':'表面'}底質：${ps.length} 格${issue.label}（${ps.slice(0,3).map(p=>`${p.p} m`).join('、')}${ps.length>3?'等':''}）。${issue.message}`,sheet:'line',layer:down?'down':'surface',key:ps[0].key,kind:issue.kind}));
}
function issues(){const result=metaErrors().map(text=>({text,step:1}));for(const k of sheetList()){
  const st=sheetStats(k);if(st.missing)result.push({text:`${sheetName(k)}：還有 ${st.missing} 格未填（${issueLocations(k,'missing')}）。點此回填。`,sheet:k,kind:'missing'});if(k==='line')result.push(...substrateIssues());else if(st.invalid)result.push({text:`${sheetName(k)}：${st.invalid} 格無效（${issueLocations(k,'invalid')}）。點此修正。`,sheet:k,kind:'invalid'});
  if(k==='line'&&state.mud)result.push(...substrateIssues(true));
  if(k==='line'&&state.bleaching)for(const code of ['HC','SC'])for(let s=1;s<=4;s++){const v=state.bleach[`${code}:${s}`]||'',max=points.filter(p=>{const c=normalizeCode(state.line[p.key]||'');return p.s===s&&(code==='HC'?c==='HC'||/^HC-[abc]$/.test(c):c==='SC');}).length;if(!validNumber(v)||v!=='NA'&&Number(v)>max)result.push({text:`${code} 第 ${s} 子樣區白化點数：請填 0–${max}，不可超過已記錄的 ${code} 點數。`,sheet:'line',key:`${code}:${s}`,cell:'bleach'});}
  }
  result.push(...extraEntryIssues());
  if(!DEBUG){
    if(fishModeIssue())result.push({text:fishModeIssue(),step:1});
    if(entryBoardStatus!=='ready'&&!entryBoardIssue())result.push({text:'正式提交需要線上記錄板設定。',step:0});
    if(!activityVerified())result.push({text:'請回第一步重新確認活動代碼與氣瓶狀態。',step:0});
    if(!methodList().length)result.push({text:'尚未選擇調查項目。',step:0});
    for(const k of methodList())if(!state.handboardPhotos?.some(p=>p.id&&p.method===METHODS[k]))
      result.push({text:`請上傳${sheetName(k)}原始記錄板照片。`,step:1});
  }
  return result;
}
function unknownCount(){let n=sheetList().reduce((n,k)=>n+sheetStats(k).na,0);if(state.methods.includes('line')){if(state.mud)n+=activeMudPoints().filter(p=>normalizeCode(state.down[p.key]||'')==='NA').length;if(state.bleaching)n+=Object.values(state.bleach).filter(v=>v==='NA').length;}return n;}
function reviewView(){const list=issues();return intro(4,'檢查與提交')+strip()+eventNotice()+
  `<section class="panel"><h2>記錄板核對</h2>${sheetList().map(k=>{const st=sheetStats(k),excluded=k==='line'?0:excludedRows(k).length;return `<div class="review-row"><div><b>${sheetName(k)} <span class="review-count">${st.valid}／${st.total}</span></b><p>記錄者：${esc(state.recorders[k==='rare'||k==='impact'?'invert':k])}${st.na?' · '+st.na+(k==='impact'?' 格科導未評估':' 格 NA，請修正'):''}</p></div>${button('返回步驟3修改','sheet',`data-sheet="${k}" aria-label="修改${sheetName(k)}記錄板"`,'small')}</div>`;}).join('')}${finalReviewTables()}</section>
  ${investigationNotes()}

  <section id="review-issues">${issueMarkup(list)}</section><label class="check-ack"><input id="acknowledge" type="checkbox" ${state.ack?'checked':''}><span>我已對照記錄板，確認樣點資訊、各子樣區紀錄與白化位置。<small>送出後，待自然環資工作人員審核完成，即可顯示於前台。</small></span></label><div class="actions review-submit-actions">${button('← 返回記錄板','step','data-step="2"')}<div class="right">${button('下載草稿','export-draft','','quiet')}${button(DEBUG?'預覽完成頁':'提交調查記錄','complete','','primary')}</div></div><p id="complete-error" class="form-error" role="alert">${submitFailureKind==='validation'&&submitError?esc('伺服器檢查未通過（不是網路問題）：'+submitError):''}</p>`;}
function issueMarkup(list){const serverError=submitFailureKind==='validation'&&submitError;return (serverError?`<div class="callout warning" role="alert"><div><b>伺服器檢查未通過，尚未儲存</b><p>${esc(submitError)}</p><p>${storageFailed?'請先下載草稿備份，資料仍在此畫面。':'原有數值已保留，可下載草稿備份。'}</p></div></div>`:'')+(list.length?`<div class="callout warning"><div><b>有 ${list.length} 項需要補充</b><ul class="issue-list">${list.map((x,i)=>`<li><button class="issue-link" data-action="issue" data-index="${i}">${esc(x.text)}</button></li>`).join('')}</ul></div></div>`:serverError?'':`<div class="review-ok">✓ 所選記錄板的必填格與範圍檢查通過${unknownCount()?'；NA 已附原因，仍需窗口確認':''}。</div>`);}
function canonical(p){const up=normalizeCode(state.line[p.key]||'');if(up!=='SI'||!state.mud)return up||null;const d=normalizeCode(state.down[p.key]||'');if(d==='SI')return 'SI';if(d==='NA')return 'NA';return validCode(state.down[p.key],true)?`SI(${d})`:null;}
function reviewValue(value,valid=true){const empty=value===null||value===undefined||value==='';return `<span class="review-value ${empty||!valid?'review-invalid':value==='NA'?'review-na':''}">${esc(empty?'未填':value)}</span>`;}
function isBleachableCode(code){
  return /^(?:HC(?:-[abc])?|SC|SI\((?:HC(?:-[abc])?|SC)\))$/.test(code||'');
}
function pointHealthStatus(p){
  if(!isBleachableCode(canonical(p)))return null;
  const status=state.healthStatus[p.key];
  return status==='bleached'||status==='not_bleached'?status:null;
}
function clearHealth(key){delete state.healthStatus[key];delete state.disease[key];}
function pointAttributes(p){
  const code=canonical(p),mud=code?.match(/^SI\((.+)\)$/),underlying=mud?.[1]||null;
  const status=pointHealthStatus(p);
  return {
    raw_input_code:state.mud&&state.line[p.key]==='9'&&underlying?'9'+state.down[p.key]:state.line[p.key]??null, substrate_code:code,
    substrate:mud?'SI':code?.split('-')[0]??null,
    coral_morphology:code?.match(/HC-([abc])/i)?.[1]?.toLowerCase()??null,
    silt_underlying:underlying?.split('-')[0]??null,
    health_reviewed:isBleachableCode(code)&&(status!==null||state.linePhase==='complete'&&state.healthStatus[p.key]==='unknown'),
    health_status:status,is_bleached:status===null?null:status==='bleached',
    disease_status:isBleachableCode(code)?state.disease[p.key]??null:null
  };
}
function bleachReadOnly(p){
  const status=pointHealthStatus(p);
  return `<span class="bleach-readonly ${status==='bleached'?'active':''}">${canonical(p)?.startsWith('SI(')?'泥下 · ':''}${status==='bleached'?'● 已標記白化':status==='not_bleached'?'○ 已確認未白化':'白化未知'}${state.disease[p.key]?' · 疾病':''}</span>`;
}
function bleachMarker(p,code){
  if(!isBleachableCode(code))return '';
  const status=state.healthStatus[p.key],mud=code.startsWith('SI('),disease=state.disease[p.key]===true;
  const control=(action,label,on)=>`<button type="button" class="bleach-marker ${on?'active':''}" data-action="${action}" data-key="${p.key}" aria-pressed="${on}" aria-label="${p.p} m ${mud?'泥下':'表面'}${label}"><small>${label}</small></button>`;
  return `<div class="health-controls">${mud?'<strong>泥下</strong>':''}
    ${control('toggle-bleach-point',status==='bleached'?'已標記白化':status==='not_bleached'?'已確認未白化':'點選標記白化',status==='bleached')}
    ${control('toggle-unknown','未知',status==='unknown')}
    ${control('toggle-disease','疾病',disease)}</div>`;
}
function reviewLineCell(p){const code=canonical(p),shown=reviewMode==='raw'?(state.line[p.key]||null):code;return `<div class="review-cell"><span><small>${reviewMode==='raw'?'原始代號':'轉換代碼'}</small>${reviewValue(shown,reviewMode==='raw'?validCode(shown??''):entryCanonicalCodes.has(code)&&code!=='NA')}</span>${bleachMarker(p,code)}</div>`;}
function reviewLineTable(){const group=pointGroups[reviewGroup]||pointGroups[0];return `<div class="final-zoom-list">${group.map(p=>`<div class="final-zoom-row"><b>${p.p} m</b>${reviewLineCell(p)}</div>`).join('')}</div>`;}
function reviewBeltTable(k){return `<div class="table-scroll belt-scroll" tabindex="0" role="region" aria-label="${sheetName(k)}對照記錄板，可上下左右捲動，表頭固定"><table class="slate belt-table"><caption>${sheetName(k)}</caption><colgroup><col class="row-name"><col><col><col><col><col class="sum-col"></colgroup><thead><tr><th scope="col">調查項目</th>${starts.map((start,s)=>`<th scope="col">子樣區 ${s+1}<small>${start}–${start+20} m</small></th>`).join('')}<th scope="col">${k==='impact'?'合計／換算':'合計'}</th></tr></thead><tbody>${rowsFor(k).map(r=>{const applicable=rowApplicable(k,r.id),vals=starts.map((_,s)=>state[k][`${r.id}:${s+1}`]??''),total=applicable?rowSummary(k,r,vals):'未列';return `<tr class="${applicable?'':'row-not-applicable'}"><th class="row-label" scope="row">${esc(r.zh)} ${r.size?`<span class="mini-badge">${esc(displaySize(r.size))}</span>`:''}<small>${esc(r.name)}${k==='impact'&&r.type==='percent'?' · %':''}</small></th>${applicable?vals.map(v=>`<td>${reviewValue(v,entryNumberValid(k,r,v))}</td>`).join(''):`<td colspan="4"><span class="review-value">本記錄板未列</span></td>`}<td class="row-total">${total}</td></tr>`;}).join('')}</tbody></table></div>`;}
function reviewLinePanel(){ return substrateHandboard('raw',true,true); }
function reviewTables(){return sheetList().map(k=>k==='line'?`<div id="review-line-panel" data-review-line-panel>${reviewLinePanel()}</div>`:reviewBeltTable(k)).join('');}
function finalReviewTables(){
  const others=sheetList().filter(k=>k!=='line');
  return `${state.methods.includes('line')?`<section class="review-detail"><h3>底質</h3><div id="review-line-panel" data-review-line-panel>${reviewLinePanel()}</div>${bleachingSummary()}</section>`:''}${others.length?`<section class="review-detail"><h3>其他調查類別</h3>${others.map(reviewBeltTable).join('')}</section>`:''}`;
}
async function submitRecord(){
  if(photoBusy){toast('記錄板照片仍在上傳，請稍候再送出。');return;}
  if(saving)return;
  if(DEBUG){step=4;render();$('#main').focus();window.scrollTo({top:0});return;}
  if(issues().length){step=3;render();$('#complete-error').textContent='請先處理待補充項目；可先下載草稿。';return;}
  if(!state.ack){step=3;render();$('#complete-error').textContent='請勾選已對照原始記錄板的確認。';$('#acknowledge').focus();return;}

  // Persist the draft first; reloading during request is recoverable.
  state.status='draft';delete state.simulatedSave;delete state.dbSave;persist(false);
  saving=true;submitError=null;submitFailureKind='';step=4;render();$('#main').focus();window.scrollTo({top:0});

  try {
    const p = submissionPayload();
    const headers = { 'Content-Type': 'application/json' };
    if (csrfToken) headers['X-CSRF-Token'] = csrfToken;

    const res = await fetch('/api/public/reef-check/surveys', {
      method: 'POST',
      headers,
      credentials: 'include',
      body: JSON.stringify(p)
    });

    if (res.ok) {
      const result = await res.json().catch(()=>null);
      if(res.status!==201||!isReceipt(result)){
        submitFailureKind='server';submitError='沒有收到有效的儲存回執。請先向活動窗口確認投稿狀態，避免重複提交。';
        state.status='draft';persist(false);return;
      }
      state.status = result.review_status || (unknownCount() ? 'needs_review' : 'submitted');
      state.dbSave = result;
      state.uploaded = true;
      activityEvents=null;
      void refreshSubmittedActivity(state);
      persist(false);
    } else {
      let errMsg = `伺服器回應錯誤 (${res.status})`;
      try {
        const errJson = await res.json();
        if (errJson.error) errMsg = errJson.error;
      } catch (_) {}
      if(res.status===400 && errMsg==='請使用最新版填報頁並驗證活動代碼')
        errMsg='伺服器尚未接受新版記錄板（v5）。請聯絡活動窗口確認系統版本，不需重填。';
      else if(errMsg.includes('珊瑚點缺少白化核對')&&p.substrate_points.some(x=>isBleachableCode(x.substrate_code)&&x.health_status===null))
        errMsg='伺服器未接受「白化未知」。請保留原始觀測，聯絡活動窗口，不要改填未白化。';
      else if(errMsg.includes('無效底質 canonical code')&&/SI\(HC-[ABC]\)/i.test(errMsg))
        errMsg='伺服器未接受泥下硬珊瑚型態代號。請保留 9a／9b／9c 原值，聯絡活動窗口。';
      submitError = errMsg;
      submitFailureKind = res.status===400||res.status===409||res.status===422?'validation':'server';
      if(submitFailureKind==='validation'){step=3;state.ack=false;}
      state.status = 'draft';
      persist(false);
      toast(`儲存未成功：${errMsg}`);
    }
  } catch (err) {
    submitFailureKind='network';
    submitError = '網路連線失敗，請檢查網路連線後重試。';
    state.status = 'draft';
    toast('網路連線失敗，請先下載草稿或稍候重試。');
  } finally {
    if(storageFailed&&!isReceipt(state.dbSave)){state.status='draft';const i=records.findIndex(r=>r.id===state.id);if(i>=0)records[i]=structuredClone(state);}
    saving=false;
    render();
    $('#main').focus();
    if(submitFailureKind==='validation')$('#review-issues').scrollIntoView({block:'start'});
  }
}
function completeView(){
  if(DEBUG)return intro(4,'完成頁預覽')+`<section class="panel success-panel"><div class="success-icon debug-success" aria-hidden="true">✓</div><p role="status">測試模式，未送出資料。</p><div class="actions">${button('返回檢查','step','data-step="3"','primary')}${button('重新預覽','step','data-step="0"')}</div></section>`;
  if(saving)return intro(4,'正在提交數據')+`<section class="panel success-panel" aria-busy="true"><div class="save-spinner" aria-hidden="true"></div><p role="status">請稍等。請勿關閉頁面，或重複送出。</p></section>`;
  if(submitError)return intro(4,'數據提交失敗')+`<section class="panel success-panel"><p class="form-error" role="alert">${esc(submitError)}</p><p>${submitFailureKind==='network'?'請確認網路連線正常後重試。<br>':'伺服器未完成儲存，請稍後重試或聯絡管理員。'}${storageFailed?'資料仍在目前畫面，請先下載備份。':'草稿已保留在此瀏覽器，不必重新填寫。'}</p><div class="actions">${button('重試','complete','','primary')}${button('下載備份','export-draft')}${button('返回檢查','step','data-step="3"')}</div></section>`;
  if(storageFailed&&!isReceipt(state.dbSave))return intro(4,'草稿未能儲存')+`<section class="panel success-panel"><p role="alert">資料仍在目前畫面。請先下載備份，不要關閉頁面。</p><div class="actions">${button('重新儲存','complete','','primary')}${button('下載備份','export-draft')}${button('返回檢查','step','data-step="3"')}</div></section>`;
  const receipt=state.dbSave,isDB=isReceipt(receipt);
  return intro(4,isDB?`已送出，待自然環資工作人員審核完畢，即可顯示於前台！<br>恭喜完成 ${esc(state.meta.date.slice(0,4))}年度<br>${esc(receipt.site_name_zh||siteName())}台灣珊瑚礁體檢數據填寫！`:'本機紀錄')+
    `<section class="panel success-panel"><div class="success-icon" aria-hidden="true">✓</div>${storageFailed?'<p role="alert">已收到回執，但本機未能保存，請下載備份。</p>':''}<dl class="save-receipt"><div><dt>樣點</dt><dd>${esc(siteName())}</dd></div><div><dt>日期／開始時間</dt><dd>${esc(displayDate(state.meta.date))} · ${esc(state.meta.time)}</dd></div><div><dt>深度／調查</dt><dd>${esc(state.meta.depth)} m · ${methodList().map(k=>C.methods[k].short).join('、')}</dd></div>${isDB?`<div><dt>儲存時間</dt><dd>${esc(displayDate(new Date(receipt.saved_at).toLocaleString('zh-TW',{timeZone:'Asia/Taipei',hour12:false})))}</dd></div><div><dt>回執編號</dt><dd>${esc(receipt.receipt_id)}</dd></div>${receipt.id?`<div><dt>場次編號</dt><dd>${esc(receipt.id)}</dd></div>`:''}`:''}</dl>${unknownCount()?`<div class="callout warning"><p>${unknownCount()} 格科導未評估與原因已保留。</p></div>`:''}<div class="actions">${button('查看紀錄','view-saved')}${button('下載備份','export-draft','','quiet')}</div></section><div class="actions"><span></span>${isDB&&currentEvents()?.some(ev=>ev.event_db_id===receipt.id&&resumable(ev))?button('續填這支氣瓶','select-cylinder',`data-id="${receipt.id}"`):''}${button('下一筆調查記錄 →','new-same','','primary')}</div>`;
}
function submissionPayload(){
  // Draft exports retain display-only annotations; the API accepts only its wire fields.
  const {entry_board_version,uploaded,exported_at,not_applicable_rows,db_save,simulated_save,...data}=payload();
  data.substrate_points=data.substrate_points.map(({substrate,coral_morphology,silt_underlying,...point})=>point);
  data.belt_observations=data.belt_observations.map(({entry_row_id,...row})=>row);
  data.impact_observations=data.impact_observations.map(({entry_row_id,...row})=>row);
  // Exact site/date/depth/time can join an existing event without an ID.
  // Let the server preserve its snapshot or seed a new event from site defaults.
  if(state.snapshotEdited===false&&!matchingCylinder())delete data.entry_metadata.site_snapshot;
  data.substrate_bleaching=[];
  return data;
}
function payload(draft=false){
  const event=eventKey(),id=eventId(),m=state.meta;
  const key=k=>`${event}|${{line:'line',fish:'belt_fish',invert:'belt_invert'}[k]}`;
  const [visibilityMin,visibilityMax]=visibilityValues();
  const data={
    format:ENTRY_FORMAT,entry_board_version:boardVersion,
    activity_code:state.activityCode,
    ...(matchingCylinder()?{event_db_id:Number(m.eventDBID)}:{}),
    handboard_photos:(state.handboardPhotos||[]).map(({id,method})=>({id,method})),
    entry_metadata:{end_time:m.endTime,destructive_storm:m.majorStorms?m.majorStorms==='Yes':null,last_storm:m.majorStorms==='Yes'?m.lastStorm.trim():'',
      site_snapshot:m.eventDBID&&!state.snapshotEdited?undefined:siteSnapshot(state.siteDescription,true),weather:m.weather,...airMetadata(m.airTemperature,state.airTemperatureReference,state.airTemperatureSource||'unknown'),latitude:asNumber(m.latitude),longitude:asNumber(m.longitude)},
    rkc_bleaching_note:state.rkcNote,
    other_damage_note:state.otherDamageNote,
    bleaching_mode:'point_marks',
    status:draft?'draft':unknownCount()?'needs_review':'complete_local',
    uploaded:!draft && isReceipt(state.dbSave),
    exported_at:new Date().toISOString(),
    event:{
      event_key:event,
      event_id:id,
      site_id:siteId(),
      site_name_en__lookup:selectedSiteDetails().name_en??m.site,
      site_name_zh:siteName(),
      survey_date:m.date,
      event_time:m.time||'na',
      depth_m:m.depth===''?null:Number(m.depth)
    },
    transects:methodList().map(k=>({
      transect_key:key(k),
      event_id:id,
      fish_size_mode:k==='fish'?state.fishLengthMode:'',
      classify_hard_coral:k==='line'&&state.coralMorphology==='classified',
      method:{line:'line',fish:'belt_fish',invert:'belt_invert'}[k],
      fish_length_mode:k==='fish'&&state.fishLengthMode?state.fishLengthMode:undefined,
      coral_morphology:k==='line'?state.coralMorphology:undefined,
      start_time:m.time,
      water_temp_c:m.temperature===''?null:Number(m.temperature),
      visibility_min_m:visibilityMin,
      visibility_max_m:visibilityMax,
      recorders:state.recorders[k].split(/[、,，]/).map(x=>x.trim()).filter(Boolean),
      team_leader:m.leader,
      team_scientist:m.scientist,
      comments:state.notes
    })),
    substrate_points:[],
    substrate_bleaching:[],
    belt_observations:[],
    impact_observations:[],
    mud_audit:[],
    not_applicable_rows:sheetList().filter(k=>k!=='line').flatMap(k=>excludedRows(k).map(r=>({sheet:k,row_id:r.id,name:r.name,size:r.size||null,reason:'not_on_source_board'}))),
    missing_reason:missingReason(),
    validation_issues:issues().map(x=>x.text)
  };
  if(state.methods.includes('line')){
    data.substrate_points=points.map(p=>({
      transect_key:key('line'),
      segment:p.s,
      position_m:p.p,
      ...pointAttributes(p),
      substrate_layer:'surface'
    }));
    if(state.mud)data.mud_audit=activeMudPoints().map(p=>({
      position_m:p.p,
      segment:p.s,
      surface:normalizeCode(state.line[p.key]),
      down:state.down[p.key]?normalizeCode(state.down[p.key]):null,
      canonical:canonical(p)
    }));
    if(state.bleaching)data.substrate_bleaching=['HC','SC'].flatMap(code=>starts.map((_,s)=>({
      transect_key:key('line'),
      substrate_code:code,
      segment:s+1,
      record_status:state.bleach[`${code}:${s+1}`]==='NA'?'not_recorded':'recorded',
 bleached_points:asNumber(state.bleach[`${code}:${s+1}`])
    })));
  }
  for(const k of ['fish','invert','rare'])if(state.methods.includes(k==='rare'?'invert':k))
    data.belt_observations.push(...applicableRows(k).flatMap(r=>starts.map((_,s)=>({
      transect_key:key(k==='rare'?'invert':k),
      taxon_group:k,
      taxon_name_en__lookup:r.name,
      taxon_size_class__lookup:r.size,
      taxon_local_row_id:r.id,
      entry_row_id:state.custom[k].some(c=>c.id===r.id)?undefined:r.id,
      observed_size:k==='rare'?(state.rareDetails[r.id]?.size||''):undefined,
      notes:k==='rare'?(state.rareDetails[r.id]?.notes||''):undefined,
      segment:s+1,
      count:asNumber(state[k][`${r.id}:${s+1}`]),
      record_status:state[k][`${r.id}:${s+1}`]==='NA'?'not_recorded':state[k][`${r.id}:${s+1}`]===undefined||state[k][`${r.id}:${s+1}`]===''?'blank':'recorded'
    }))));
  if(state.methods.includes('invert'))
    data.impact_observations=applicableRows('impact').flatMap(r=>starts.map((_,s)=>{
      const raw=asNumber(state.impact[`${r.id}:${s+1}`]);
      return {
        transect_key:key('invert'),
        entry_row_id:r.id,
        impact_group:r.group,
        impact_name_en__lookup:r.name,
        impact_value_type:r.type,
        source_unit:r.type,
        segment:s+1,
        raw_value:raw,
        record_status:raw===null?'not_recorded':'recorded'
      };
    }));
  if(state.dbSave)data.db_save=structuredClone(state.dbSave);
  if(state.simulatedSave)data.simulated_save=structuredClone(state.simulatedSave);
  if(draft)data.draft_state=structuredClone(state);
  return data;
}
function asNumber(v){return v!=null&&String(v).trim()!==''&&v!=='NA'&&Number.isFinite(Number(v))?Number(v):null;}
function saveJsonFile(data,name){const blob=new Blob([JSON.stringify(data,null,2)],{type:'application/json'}),url=URL.createObjectURL(blob),a=document.createElement('a');a.href=url;a.download=name;a.click();setTimeout(()=>URL.revokeObjectURL(url),1000);toast('已啟動下載，請查看瀏覽器下載項目。');}
function localBackup(rows){return {format:'reefcheck-local-backup-v1',exported_at:new Date().toISOString(),records:rows};}
function download(draft){saveJsonFile(draft?localBackup([state]):payload(false),`${(eventId()||'reefcheck').replace(/[^\w.\-]/g,'_')}-${draft?'draft':'record'}.json`);}
function parseLocalBackup(text){
  let data=JSON.parse(text,(key,value)=>{if(['__proto__','prototype','constructor'].includes(key))throw Error('備份包含不支援的欄位。');return value;});
  if(['reefcheck-web-v4',ENTRY_FORMAT].includes(data?.format)){
    if(!data.draft_state)throw Error('此檔是觀測資料匯出，未包含可還原的草稿資訊。請使用草稿備份檔。');
    data={format:'reefcheck-local-backup-v1',records:[data.draft_state]};
  }
  if(data?.format!=='reefcheck-local-backup-v1'||!Array.isArray(data.records))throw Error('請選擇從「本機草稿與紀錄」下載的草稿備份 JSON。');
  const object=value=>Boolean(value)&&typeof value==='object'&&!Array.isArray(value);
  return data.records.map(record=>{
    if(!object(record)||typeof record.id!=='string'||!record.id||!Array.isArray(record.methods)||record.methods.some(k=>!['line','fish','invert'].includes(k))||!object(record.meta)||!object(record.line)||!object(record.custom))throw Error('草稿資料不完整，未載入任何紀錄。');
    for(const k of ['fish','invert','rare'])if(record.custom[k]!==undefined&&(!Array.isArray(record.custom[k])||record.custom[k].some(row=>!object(row)||['id','name','zh'].some(field=>typeof row[field]!=='string'))))throw Error('草稿自訂資料格式錯誤。');
    for(const k of ['siteDescription','disease','recorders','rareDetails','notApplicable','bleach'])if(record[k]!==undefined&&!object(record[k]))throw Error('草稿集合欄位格式錯誤。');
    const meta={...record.meta};
    if(meta.visibility!==undefined&&meta.visibility!==''){if(meta.visibilityMin===undefined)meta.visibilityMin=meta.visibility;if(meta.visibilityMax===undefined)meta.visibilityMax=meta.visibility;}
    const base=fresh(),restored={...base,...record,meta:{...base.meta,...meta},recorders:{...base.recorders,...record.recorders},custom:{...base.custom,...record.custom}};
    for(const k of ['line','down','healthStatus','fish','invert','rare','impact'])if(!object(restored[k])||Object.values(restored[k]).some(value=>value!==null&&!['string','number','boolean'].includes(typeof value)))throw Error('草稿記錄板資料格式錯誤。');
    for(const details of Object.values(restored.rareDetails))if(!object(details)||['size','notes'].some(k=>details[k]!==undefined&&typeof details[k]!=='string'))throw Error('草稿罕見生物資料格式錯誤。');
    for(const rows of Object.values(restored.notApplicable))if(!Array.isArray(rows)||rows.some(id=>typeof id!=='string'))throw Error('草稿記錄板列資料格式錯誤。');
    if(Object.values(restored.meta).some(value=>value!==null&&!['string','number','boolean'].includes(typeof value)))throw Error('草稿調查資訊格式錯誤。');
    for(const k of ['site','date','time','endTime','majorStorms','lastStorm'])if(typeof restored.meta[k]!=='string')throw Error('草稿樣點或時間格式錯誤。');
    if(!Number.isInteger(restored.step)||restored.step<0||restored.step>4)throw Error('草稿步驟格式錯誤。');
    if(Object.values(restored.recorders).some(value=>typeof value!=='string'))throw Error('草稿記錄人員格式錯誤。');
    for(const k of ['activityCode','rkcNote','otherDamageNote','notes','missingReason'])if(typeof restored[k]!=='string')throw Error('草稿文字欄位格式錯誤。');
    if(restored.handboardPhotos&&(!Array.isArray(restored.handboardPhotos)||restored.handboardPhotos.some(photo=>!object(photo)||!['line','belt_fish','belt_invert'].includes(photo.method))))throw Error('草稿照片資料格式錯誤。');
    if(Object.values(restored.disease).some(v=>v!==null&&typeof v!=='boolean'))throw Error('草稿疾病資料格式錯誤。');
    if(Object.values(restored.siteDescription).some(v=>v!=null&&!['string','number','boolean'].includes(typeof v)&&(!Array.isArray(v)||v.some(item=>typeof item!=='string'))))throw Error('草稿樣點預設格式錯誤。');
    if(!isReceipt(restored.dbSave)){restored.status='draft';delete restored.dbSave;}
    restored.activity=null;restored.ack=false;
    return migrateRecord(restored);
  });
}
function mergeLocalBackup(current,incoming){
  const merged=[...current];let added=0,skipped=0;
  const comparable=record=>JSON.stringify({...record,activity:null,ack:false});
  for(const record of incoming){
    const same=merged.find(item=>item?.id===record.id);
    if(same&&comparable(same)===comparable(record)){skipped++;continue;}
    merged.push(same?{...record,id:fresh().id}:record);added++;
  }
  return {records:merged,added,skipped};
}
async function restoreLocalBackup(input){
  const file=input.files?.[0];if(!file)return;
  try{
    const incoming=parseLocalBackup(await file.text());
    if(state.methods.length)persist(false);
    const stored=JSON.parse(localStorage.getItem(KEY)||'[]');
    if(!Array.isArray(stored))throw Error('原有儲存空間格式異常，未覆寫。');
    const result=mergeLocalBackup(stored,incoming);
    localStorage.setItem(KEY,JSON.stringify(result.records));records=readRecords();
    records.forEach(record=>removedLocalIDs.delete(record.id));
    openDrafts();toast(`已載入 ${result.added} 份紀錄${result.skipped?`，相同紀錄 ${result.skipped} 份未重複載入`:''}。請重新核對活動代碼及內容。`);
  }catch(error){const el=$('#draft-backup-error');if(el)el.textContent=`載入失敗：${error.message} 原有紀錄保留。`;}
  input.value='';
}
function modal(title,body){$('#modal-content').innerHTML=`<div class="modal-title"><h2>${title}</h2><button data-action="close" aria-label="關閉對話框">×</button></div>${body}`;if(!$('#modal').open)$('#modal').showModal();}
function localRecordSummary(r){return `<b>${esc(C.sites.find(s=>s[2]===r.meta.site||s[1]===r.meta.site)?.[1]||'尚未選擇樣點')}</b><small>${esc(r.meta.date?displayDate(r.meta.date):'日期未填')} · ${esc(r.meta.time||'時間未填')} · ${esc(r.meta.depth||'—')} m</small>`;}
function confirmLocalRecordDeletion(id){
  const record=records.find(r=>r.id===id);if(!record)return;
  const sent=Boolean(record.dbSave||record.uploaded);
  modal('刪除這筆本機紀錄？',`<div class="delete-record-summary">${localRecordSummary(record)}</div><p>${sent?'這筆資料已送出。此次只刪除此瀏覽器的副本，不會刪除資料庫中的觀測資料。':'此操作將刪除儲存於目前瀏覽器的紀錄，刪除後無法復原。若尚未上傳資料，建議先下載草稿備份。'}</p><p id="delete-local-error" class="form-error" role="alert"></p><div class="actions">${button('取消','drafts','autofocus','quiet')}${button('確認刪除此紀錄紀錄','confirm-delete-local-record',`data-id="${esc(id)}"`,'danger')}</div>`);
  document.querySelector('#modal-content [data-action="drafts"]')?.focus();
}
function resetDeletedLocalRecord(){state=fresh();step=0;sheet='line';layer='surface';linePage=0;reviewGroup=0;reviewMode='raw';}
function deleteLocalRecord(id){
  if(!records.some(r=>r.id===id))return;
  try{
    // Re-read storage so deleting one record does not overwrite another tab's
    // newly saved records. Preserve unrelated entries, even unknown formats.
    const stored=JSON.parse(localStorage.getItem(KEY)||'[]');
    if(!Array.isArray(stored))throw new Error('invalid local records');
    localStorage.setItem(KEY,JSON.stringify(stored.filter(r=>r?.id!==id)));
  }catch(_){const el=$('#delete-local-error');if(el)el.textContent='刪除失敗，無法更新瀏覽器儲存空間。原本的紀錄未刪除，請稍後再試。';return;}
  removedLocalIDs.add(id);records=readRecords();
  if(state.id===id){resetDeletedLocalRecord();storageFailed=false;}
  render();openDrafts();
  $('#save-status').textContent=storageFailed?'目前草稿尚未儲存，請下載備份':records.length?'本機紀錄已更新':'此瀏覽器沒有本機紀錄';
  if(!storageFailed)$('#save-status').classList.remove('storage-warning');toast('已刪除此瀏覽器的本機紀錄；資料庫資料未變更。');
}
function openDrafts(){modal('本機草稿與紀錄',`<p>草稿可下載備份並在其他裝置載入。照片檔案仍保留在原上傳服務，備份只保存照片關聯。</p>${records.filter(r=>r.status==='draft').length>15?'<p class="callout warning" role="status">目前草稿較多，可以刪除不需要的紀錄，或先下載備份再刪除；仍可繼續新增。</p>':''}<p id="draft-backup-error" class="form-error" role="alert"></p>${records.length?records.slice().reverse().map(r=>`<div class="draft-item"><div>${localRecordSummary(r)}<small>${r.methods.map(k=>C.methods[k].short).join('、')} · ${r.status==='draft'?'草稿':r.status==='needs_review'?'已存・待確認':r.uploaded||r.dbSave?'已存入資料庫':'已完成・本機'}</small><small>最後自動儲存：${esc(r.updated?displayDate(new Date(r.updated).toLocaleString('zh-TW',{timeZone:'Asia/Taipei',hour12:false})):'尚未記錄')}</small><small>活動代碼：${esc(r.activityCode||'尚未填寫')}</small></div><div class="draft-actions">${button('開啟','resume',`data-id="${esc(r.id)}"`,'small')}${button('下載草稿','backup-local-record',`data-id="${esc(r.id)}"`,'small')}${button('刪除此紀錄','delete-local-record',`data-id="${esc(r.id)}" aria-label="刪除此筆本機紀錄"`,'small danger')}</div></div>`).join(''):'<p>還沒有儲存的紀錄。</p>'}<div class="actions"><label class="button">載入草稿<input id="draft-backup-file" type="file" accept="application/json,.json" class="sr-only"></label>${records.length?button('下載全部備份','backup-all-drafts'):''}${button('新增一筆調查記錄','new','','primary')}</div>`);}
function help(){modal('填寫說明',`<ol><li><b>輸入活動代碼、選擇調查項目，開始填寫樣點資訊。</b>以單一穿越線為完整調查資料單位，包含底質、魚類及無脊椎動物三類調查資料。調查日期、時間、深度、能見度及水溫為該穿越線的共用基本資料，三類調查皆沿用相同資訊，無須重複填寫。</li><li><b>底質每次填 5 格</b>每個子樣區包含 40 格，請以 5 個底質代碼為一組，依序填寫，完成後手動切換至下一組。填寫時請逐一核對樣線點位，確保代碼與點位正確對應。</li><li><b>泥下底質記錄</b>請填入 91–98 的對應代碼；若選擇記錄硬珊瑚型態，則以 9a、9b、9c 取代 91，其餘代碼（92–98）維持不變。</li><li><b>底質代號輸入完畢統一勾選白化</b>表面與泥下珊瑚都可標記白化、未知或疾病。確認完成後，未標記的珊瑚視為未白化，白化總數只計表面。</li><li><b>魚類無脊椎生物填寫</b>完成目擊數量填寫後，可一鍵將剩餘空格填入 0，並請再次核對各項目數量，確認資料無誤。必填調查不能填 NA；科導未評估項目可保留 NA。</li><li><b>環境衝擊請填件數</b>系統將依填入的目擊件數，自動換算為對應的衝擊程度等級：0 件為 0 級、1 件為 1 級、2–4 件為 2 級、5 件以上為 3 級，無須手動填寫等級。</li><li><b>罕見生物的其他</b>可填入其他罕見生物的名稱。</li><li><b>未送出資料自動儲存於本機</b>尚未送出的資料皆會即時儲存於目前使用的裝置及瀏覽器中，並非儲存於雲端。若網路連線不穩定，可先將已填寫的資料下載為草稿檔案，待網路恢復後，再匯入草稿繼續填寫或重新上傳。</li><li><b>草稿備份</b>更換裝置、瀏覽器或清除瀏覽器資料，可能導致未送出的資料遺失，建議適時下載草稿備份。</li></ol>`);}
function setFieldFocus(html){const panel=$('#field-focus');if(!panel)return;panel.hidden=false;const canNA=lastCell?.dataset.cell==='impact'&&lastCell.dataset.type==='percent';panel.innerHTML=`<span id="focus-description">${html}</span>${canNA?button('科導未評估 NA','mark-na','','small'):''}`;}

function handleCell(el){
  const k=el.dataset.cell,key=el.dataset.key,old=el.dataset.previous??state[k][key]??'';
  const explicitSilt=k==='line'&&/^SI\s*[（(]\s*SI\s*[）)]$/i.test(el.value.trim());
  const v=k==='line'||k==='down'?el.value.trim().replace(/^9?[ABC]$/,s=>s.toLowerCase()):normalizeNumber(el.value);
  state[k][key]=v;el.value=v;el.dataset.previous=v;
  const isSubstrate=k==='line'||k==='down',issue=isSubstrate?updateSubstrateField(el):null,valid=isSubstrate?!issue:entryNumberValid(k,{type:el.dataset.type||'count'},v);
  if(!isSubstrate){el.classList.toggle('invalid',v!==''&&!valid);el.setAttribute('aria-invalid',String(v!==''&&!valid));}
  if(k==='line'&&normalizeCode(old)!==normalizeCode(v)&&state.down[key]){delete state.down[key];toast('上層已更改，該位置泥下值已清除，請重新核對。');}
  if((k==='line'||k==='down')&&normalizeCode(old)!==normalizeCode(v))clearHealth(key);
  if(k==='line'||k==='down')state.linePhase='entry';
  if(explicitSilt)state.down[key]='SI';persist();updateCounters();
  setFieldFocus(`<b>${esc(el.getAttribute('aria-label'))}</b> ${issue?'· '+esc(issue.message):v&&!valid?'· 數量或範圍不符，請核對。':normalizeNumber(v)==='NA'?'· 科導未評估。':explicitSilt?'· 最終代碼將記為 SI，原始輸入與泥下 SI 仍保留。':isSubstrate?'· '+esc(v):''}`);
}
document.addEventListener('change',e=>{
  const el=e.target;
  if(el.id==='draft-backup-file'){void restoreLocalBackup(el);return;}
  if(el.matches('[data-handboard-photo]')){void uploadHandboardPhoto(el);return;}
  if(el.dataset.timePart){el.value=setTimePart(el.dataset.timePart,el.value,true,el.dataset.timeKey);persist();if(el.dataset.timeKey==='time'){$('#event-notice').outerHTML=eventNotice();void refreshEnvironment();}return;}
  if(el.dataset.meta==='airTemperature'){state.airTemperatureAuto=null;state.airTemperatureReference=null;state.airTemperatureSource='manual';}
  if(el.dataset.meta==='site'){
    if(state.meta.site!==el.value){
      state.meta.latitude=state.meta.longitude='';
      state.coordinateOrigin=null;
    }
    state.meta.site=el.value;applySiteDefaults();invalidateEnvironment();persist();render();return;
  }
  if(el.dataset.meta==='majorStorms')$('#storm-time').innerHTML=stormTime();
  if(el.dataset.siteField==='any_protection'){
    const opened=[...document.querySelectorAll('#site-description details')].map(d=>d.open);
    $('#site-description').outerHTML=siteDescriptionPanel();
    document.querySelectorAll('#site-description details').forEach((d,i)=>d.open=opened[i]);
  }
  if(el.dataset.meta==='date')void refreshEnvironment();
  if(step===1&&['date','depth'].includes(el.dataset.meta))$('#event-notice').outerHTML=eventNotice();
  if(['site','date'].includes(el.dataset.meta)){const panel=$('#handboard-photo-panel');if(panel)panel.outerHTML=handboardPhotoPanel();}
  if(el.name==='depth-choice'){
    selectDepth(el.value);$('#event-notice').outerHTML=eventNotice();$('#depth-control').innerHTML=depthControl();

    $(el.value==='other'?'[data-meta="depth"]':`[name="depth-choice"][value="${el.value}"]`).focus();
  }
  if(el.name==='method'){state.methods=[...document.querySelectorAll('[name="method"]:checked')].map(x=>x.value);initializeScientificObservations();persist();$('#selection-count').textContent=`已選擇 ${state.methods.length} 種調查`;}
  if(el.name==='fish-length-mode'){
    state.fishLengthMode=el.value;persist();
    const notice=$('#fish-mode-notice');
    if(notice){notice.textContent=fishModeIssue();notice.hidden=!notice.textContent;}
    toast('已切換整張魚類記錄板；其他模式的數值仍保留於草稿。');
  }
  if(el.name==='coral-morphology'){state.coralMorphology=el.value;persist();}
  if(el.hasAttribute('data-row-applicability')){const k=el.dataset.sheet,id=el.dataset.rowId;if(!rowCanBeExcluded(k))return;const list=new Set(state.notApplicable[k]||[]);if(el.checked)list.add(id);else list.delete(id);state.notApplicable[k]=[...list];persist();render();toast(el.checked?'已標記為本記錄板未列，不會產生觀測值。':'已恢復這一列，請填寫四個子樣區數值。');}
  if(el.dataset.cell)handleCell(el);
  if(el.dataset.toggle){const k=el.dataset.toggle;if(!el.checked&&(k==='mud'?Object.keys(state.down).length:Object.keys(state.bleach).length)){el.checked=true;modal('關閉這張附表？',`<p>已填的資料會保留在草稿，但關閉期間不會放進完成記錄。重新勾選後可以繼續核對。</p><div class="actions">${button('保留附表','close')}${button('確認關閉','disable-extra',`data-extra="${k}"`,'primary')}</div>`);}else{state[k]=el.checked;persist();render();}}
  if(el.id==='acknowledge'){state.ack=el.checked;persist(false);}
});
document.addEventListener('input',e=>{const el=e.target;if(el.matches('[data-handboard-photo]')){void uploadHandboardPhoto(el);return;}
  if(el.dataset.timePart){el.value=setTimePart(el.dataset.timePart,el.value,false,el.dataset.timeKey);el.setAttribute('aria-invalid',String(el.value!==''&&Number(el.value)>(el.dataset.timePart==='hour'?23:59)));persist();return;}if(el.hasAttribute('data-activity-code')){state.activityCode=el.value;state.activity=null;activityEvents=null;verifiedDraft=null;persist();}if(el.dataset.rareDetail){state.rareDetails[el.dataset.rowId]={...(state.rareDetails[el.dataset.rowId]||{}),[el.dataset.rareDetail]:el.value};persist();}if(el.dataset.siteField){
    const key=el.dataset.siteField;
    state.snapshotEdited=true;
    state.siteDescription[key]=el.type==='checkbox'?[...document.querySelectorAll('[data-site-field="'+key+'"]:checked')].map(x=>x.value):el.value;
    persist();return;
  }
  if(el.dataset.meta==='site')return;
  if(el.dataset.meta){if(el.dataset.meta==='visibility'){state.meta.visibilityMin='';state.meta.visibilityMax='';$('#legacy-visibility').textContent='';el.required=true;}if(el.dataset.meta==='airTemperature'){state.airTemperatureAuto=null;state.airTemperatureReference=null;state.airTemperatureSource='manual';}state.meta[el.dataset.meta]=el.value;if(el.dataset.meta==='airTemperature')updateEnvironmentPanel();if(['latitude','longitude'].includes(el.dataset.meta)){state.coordinateOrigin=null;updateCoordinateFields();}persist();}if(el.dataset.recorder){state.recorders[el.dataset.recorder]=el.value;persist();}if(el.dataset.state){state[el.dataset.state]=el.value;persist();if(step===3){$('#review-issues').innerHTML=issueMarkup(issues());$('#acknowledge').checked=false;}}if(el.dataset.cell){const k=el.dataset.cell,key=el.dataset.key,old=state[k][key]||'',v=k==='line'||k==='down'?el.value.trim():normalizeNumber(el.value);state[k][key]=v;if(k==='line'&&validCode(v)&&normalizeCode(v)!==normalizeCode(old)&&state.down[key])delete state.down[key];if((k==='line'||k==='down')&&normalizeCode(old)!==normalizeCode(v))clearHealth(key);if(k==='line'||k==='down')state.linePhase='entry';if(k==='line'&&/^SI[（(]SI[）)]$/i.test(el.value.trim()))state.down[key]='SI';persist();updateCounters();}});
document.addEventListener('input',e=>{const el=e.target;if(!['line','down'].includes(el.dataset.cell))return;const issue=updateSubstrateField(el);setFieldFocus(`<b>${esc(el.getAttribute('aria-label'))}</b> · ${esc(issue?issue.message:normalizeCode(el.value)==='NA'?'未記錄，完成前請說明原因。':el.value)}`);});
document.addEventListener('input',e=>{const el=e.target;if(el.dataset.timeKey==='time'||['site','date'].includes(el.dataset.meta)||el.hasAttribute('data-activity-code'))invalidateEnvironment();});
document.addEventListener('focusin',e=>{const el=e.target;if(el.dataset.cell){lastCell=el;el.dataset.previous=state[el.dataset.cell][el.dataset.key]||'';const issue=el.value&&['line','down'].includes(el.dataset.cell)?substrateIssue(el.value,el.dataset.cell==='down'):null;setFieldFocus(`<b>${esc(el.getAttribute('aria-label'))}</b>${issue?' · '+esc(issue.message):''}`);}});
document.addEventListener('keydown',e=>{
  const el=e.target;if(!el.dataset.cell||!['Tab','Enter','ArrowUp','ArrowDown'].includes(e.key))return;
  const cells=[...document.querySelectorAll(`[data-cell="${el.dataset.cell}"]:not(:disabled)`)].sort((a,b)=>Number(a.dataset.order)-Number(b.dataset.order));const index=cells.indexOf(el),delta=e.key==='ArrowUp'||e.shiftKey?-1:1,next=cells[index+delta];
  if(next){e.preventDefault();handleCell(el);next.focus();next.select();}else if(e.key==='Enter'){e.preventDefault();handleCell(el);toast('這 5 格已填完；請先核對，再按「確認這 5 格，下一組」。');}
});
document.addEventListener('paste',e=>{
  const el=e.target;if(!el.dataset.cell)return;const text=e.clipboardData.getData('text');if(!/[\n\t]/.test(text))return;
  if(['line','down'].includes(el.dataset.cell)&&text.includes('\t')){e.preventDefault();toast('底質請只複製單欄代碼，不包含公尺或其他欄，避免對錯位置。');return;}
  const tokens=text.trim().split(/\r?\n|\t/),cells=[...document.querySelectorAll(`[data-cell="${el.dataset.cell}"]:not(:disabled)`)].sort((a,b)=>Number(a.dataset.order)-Number(b.dataset.order)),start=cells.indexOf(el);
  e.preventDefault();if(tokens.length>cells.length-start){toast(`貼上有 ${tokens.length} 格，但目前剩 ${cells.length-start} 格。請減少範圍後再貼。`);return;}
  tokens.forEach((v,i)=>{cells[start+i].value=v;handleCell(cells[start+i]);});toast(`已依填寫順序貼上 ${tokens.length} 格，請核對位置。`);
});
document.addEventListener('submit',e=>{if(e.target.id==='metadata-form'){e.preventDefault();go(2);}});
document.addEventListener('click',e=>{
  const el=e.target.closest('[data-action]');if(!el)return;const a=el.dataset.action;e.preventDefault();
  if(saving)return;
  if(a==='select-cylinder'){chooseCylinder(el.dataset.id);return;}
  if(a==='detach-cylinder'&&activityVerified()&&!currentEvents()&&state.meta.eventDBID){
    delete state.meta.eventDBID;
    persist();render();return;
  }
  if(a==='remove-photo'){state.handboardPhotos=(state.handboardPhotos||[]).filter(p=>p.id!==el.dataset.photo);const url=photoPreviews.get(el.dataset.photo);if(url)URL.revokeObjectURL(url);photoPreviews.delete(el.dataset.photo);persist();render();return;}
  if(a==='refresh-environment'){void refreshEnvironment(true);return;}
  if(a==='delete-local-record'){confirmLocalRecordDeletion(el.dataset.id);return;}
  if(a==='confirm-delete-local-record'){deleteLocalRecord(el.dataset.id);return;}
  if(a==='debug-line-phase'){
    if(!DEBUG||!['entry','number-review','bleaching','complete'].includes(el.dataset.phase))return;
    state.linePhase=el.dataset.phase;sheet='line';if(!state.methods.includes('line'))state.methods.push('line');
    if(state.linePhase==='complete'){reviewGroup=linePage;go(3);}else{step=2;persist(false);render();}
  }
  else if(a==='line-return-phase'){if(step!==2||!['entry','number-review','bleaching'].includes(el.dataset.phase))return;state.linePhase=el.dataset.phase;if(state.linePhase==='bleaching')linePage=bleachingGroupIndexes()[0]||0;persist();render();}
  else if(a==='locate-line-group'){const index=Number(el.dataset.group);if(!Number.isInteger(index)||!pointGroups[index])return;linePage=index;render();}
  else if(a==='home'||a==='step')go(a==='home'?0:Number(el.dataset.step));
  else if(a==='duplicate-independent'){state.independentEventKey=eventKey();$('#modal').close();go(Number(el.dataset.next)||2);}
  else if(a==='duplicate-back'){$('#modal').close();go(1);}
  else if(a==='mark-na'){if(lastCell?.isConnected&&lastCell.dataset.cell==='impact'&&lastCell.dataset.type==='percent'){lastCell.value='NA';handleCell(lastCell);lastCell.focus();}else toast('請先選取要標記的格子。');}
  else if(a==='verify-activity'){void verifyActivity();}
  else if(a==='demo-activity'){if(!DEBUG)return;state.activityCode='DEMO';state.activity={name:'測試活動',start_date:'2000-01-01',end_date:'2099-12-31',site_ids:C.sites.map(s=>s[3]).filter(Boolean),demo:true};persist();render();}
  else if(a==='help')help();else if(a==='drafts')openDrafts();else if(a==='close'){$('#modal').close();$('#modal-content').innerHTML='';}
  else if(a==='impact-help'){modal('原始件數與系統分級',`<p>珊瑚損害與垃圾都請直接抄錄記錄板的原始件數，不需要自己換算。</p><ul><li>0 件 → 0 級</li><li>1 件 → 1 級</li><li>2–4 件 → 2 級</li><li>5 件以上 → 3 級</li></ul><p>資料庫只保留志工填寫的原始件數；級別由後台隨時計算。</p><div class="actions">${button('我知道了','close','','primary')}</div>`);}
  else if(a==='sheet'){sheet=el.dataset.sheet;go(2);}
  else if(a==='line-page'){
    const destination=Number(el.dataset.group),bad=destination>linePage&&groupProblem(linePage);
    if(bad&&!DEBUG){const down=layer==='down',cell=document.querySelector(`[data-cell="${down?'down':'line'}"][data-key="${CSS.escape(bad.key)}"]`),issue=substrateIssue((down?state.down:state.line)[bad.key]||'',down);cell?.focus();if(cell)updateSubstrateField(cell,true);toast(`${down?'泥下':'表面'} ${bad.p} m：${issue.message}`);return;}
    linePage=destination;render();document.querySelector(`[data-cell="${layer==='down'?'down':'line'}"]`)?.focus();
  }
  else if(a==='line-bleach-page'){linePage=Number(el.dataset.group);render();}
  else if(a==='edit-line-group'){linePage=Number(el.dataset.group);state.linePhase='entry';layer=el.dataset.layer==='down'?'down':'surface';persist();render();document.querySelector(`[data-cell="${layer==='down'?'down':'line'}"]`)?.focus();}
  else if(a==='review-line-numbers'){state.linePhase='number-review';persist();render();window.scrollTo({top:0});}
  else if(a==='confirm-line-numbers'){
    const surfaceBad=points.find(p=>!validCode(state.line[p.key]||'')),downBad=state.mud&&activeMudPoints().find(p=>!validCode(state.down[p.key]||'',true)),bad=surfaceBad||downBad,isDownBad=!surfaceBad&&Boolean(downBad);
    if(bad&&!DEBUG){linePage=pointGroups.findIndex(group=>group.includes(bad));layer=isDownBad?'down':'surface';state.linePhase='entry';persist();render();const issue=substrateIssue((isDownBad?state.down:state.line)[bad.key]||'',isDownBad),cell=document.querySelector(`[data-cell="${isDownBad?'down':'line'}"][data-key="${CSS.escape(bad.key)}"]`);cell?.focus();if(cell)updateSubstrateField(cell,true);toast(`${isDownBad?'泥下':'表面'} ${bad.p} m：${issue.message}`);return;}
    points.forEach(p=>{if(!isBleachableCode(canonical(p)))clearHealth(p.key);});state.linePhase='bleaching';linePage=bleachingGroupIndexes()[0]||0;persist();render();window.scrollTo({top:0});
  }
  else if(a==='confirm-line-bleaching'){if(step!==2||state.linePhase!=='bleaching')return;points.forEach(p=>{if(isBleachableCode(canonical(p))&&state.healthStatus[p.key]==null)state.healthStatus[p.key]='not_bleached';});state.linePhase='complete';persist();render();$('#investigation-notes')?.scrollIntoView({block:'center'});}
  else if(a==='segment'){segment=Number(el.dataset.segment);render();}
  else if(a==='review-segment'){reviewSegment=Number(el.dataset.segment);$('#review-line-panel').innerHTML=reviewLinePanel();$(`[data-action="review-segment"][data-segment="${reviewSegment}"]`).focus({preventScroll:true});}
  else if(a==='review-group'){reviewGroup=Number(el.dataset.group);$('#review-line-panel').innerHTML=reviewLinePanel();$(`[data-action="review-group"][data-group="${reviewGroup}"]`)?.focus({preventScroll:true});}
  else if(a==='review-mode'){if(!['raw','canonical'].includes(el.dataset.mode))return;reviewMode=el.dataset.mode;const panel=el.closest('[data-review-line-panel]')||$('#review-line-panel');panel.innerHTML=reviewLinePanel();panel.querySelector(`[data-action="review-mode"][data-mode="${reviewMode}"]`)?.focus({preventScroll:true});}
  else if(['toggle-bleach-point','toggle-unknown','toggle-disease'].includes(a)){
    if(step!==2||state.linePhase!=='bleaching'||sheet!=='line')return;
    const key=el.dataset.key,p=points.find(p=>p.key===key);
    if(!p||!isBleachableCode(canonical(p)))return;
    if(a==='toggle-disease'){
      state.disease[key]=!state.disease[key];
    }else{
      const status=a==='toggle-unknown'?'unknown':'bleached';
      state.healthStatus[key]=state.healthStatus[key]===status?'not_bleached':status;
    }
    persist();
    const panel=el.closest?.('.health-controls');
    if(panel)panel.outerHTML=bleachMarker(p,canonical(p));
    document.querySelectorAll('[data-bleaching-summary]').forEach(node=>node.outerHTML=bleachingSummary());
  }
  else if(a==='layer'){layer=el.dataset.layer;render();}
  else if(a==='next-sheet'){const idx=sheetList().indexOf(sheet);if(idx<sheetList().length-1){sheet=sheetList()[idx+1];go(2);}else go(3);}
  else if(a==='export-draft')download(true);
  else if(a==='backup-local-record'){const row=records.find(r=>r.id===el.dataset.id);if(row)saveJsonFile(localBackup([row]),'reefcheck-draft.json');}
  else if(a==='backup-all-drafts')saveJsonFile(localBackup(records),'reefcheck-local-backup.json');
  else if(a==='export'){if(issues().length){go(3);toast('還有需補充項目，請先檢查或下載草稿。');}else download(false);}
  else if(a==='refresh-entry-board'){void refreshEntryBoard();}
  else if(a==='complete'){void submitRecord();}
  else if(a==='view-saved'){modal('已儲存的紀錄（資料庫／本機）',`<p>${esc(siteName())} · ${esc(displayDate(state.meta.date))} · ${esc(state.meta.time)} · ${esc(state.meta.depth)} m</p>${reviewTables()}<div class="actions">${button('關閉','close')}${button('修改這份紀錄','edit-saved','','primary')}</div>`);}
  else if(a==='edit-saved'){$('#modal').close();$('#modal-content').innerHTML='';go(3);}
  else if(a==='zero'){if(el.dataset.sheet==='fish'&&pendingFishChecks().length){toast('另一種體長模式已有數值，請先按原始記錄板核對並填寫對應格。');return;}const sheets=zeroFillSheets(el.dataset.sheet),n=sheets.reduce((sum,k)=>sum+zeroFillCount(k),0);if(!n){toast('沒有可補零的空白格；已填入代號及 NA 都保持不變。');return;}modal(`是否將 ${sheets.map(sheetName).join('、')} 空格都填入零？`,`<p>將以下記錄板中適用項目的 <b>${n} 個空白格</b>填成 0：</p><ul>${sheets.filter(k=>zeroFillCount(k)).map(k=>`<li>${sheetName(k)}：${zeroFillCount(k)} 格</li>`).join('')}</ul><p>請確認所有目擊數量皆已填入對應的調查項目，且剩餘空格皆為已完成調查但未目擊的項目，方可填入 0。</p><div class="actions">${button('返回核對','close')}${button('確認填 0','confirm-zero',el.dataset.sheet?`data-sheet="${el.dataset.sheet}"`:'','primary')}</div>`);}
  else if(a==='confirm-zero'){if(el.dataset.sheet==='fish'&&pendingFishChecks().length)return;const sheets=zeroFillSheets(el.dataset.sheet),n=sheets.reduce((sum,k)=>sum+zeroFillCount(k),0);if(!n)return;sheets.forEach(k=>applicableRows(k).forEach(r=>starts.forEach((_,s)=>{const key=`${r.id}:${s+1}`;if(beltCellIsBlank(k,key))state[k][key]='0';})));persist();$('#modal').close();render();toast(`已將 ${n} 個空白格補成 0，請重新核對並勾選確認後送出。`);}
  else if(a==='add-custom'){const name=$('#custom-name').value.trim(),k=el.dataset.sheet;if(!name){toast('先填其他生物的實際名稱。');$('#custom-name').focus();return;}if(rowsFor(k).some(r=>r.zh.toLowerCase()===name.toLowerCase())){toast('這個類群已在表格內，請直接填寫原列。');return;}state.custom[k].push({id:'custom-'+Date.now().toString(36),name:`Other: ${name}`,zh:name});persist();render();toast('已新增一列，請填入四個子樣區數量。');}
  else if(a==='add-unspecified-other'){const k=el.dataset.sheet;if(rowsFor(k).some(r=>r.name==='Other')){toast('這張記錄板已有未註明的 Other 列。');return;}state.custom[k].push({id:`legacy-other-${k}`,name:'Other',zh:'其他（原表未註明）',legacy:true});persist();render();toast('已新增歷史 Other 列；請填四個子樣區數量。');}
  else if(a==='edit-custom'){const r=state.custom[el.dataset.sheet].find(r=>r.id===el.dataset.id);modal('修改其他類群',`<label class="field">生物名稱<input id="rename-custom" value="${esc(r.zh)}" maxlength="80"></label><p>修改名稱會保留已填數值；移除會一併刪除這一列的四個子樣區數值。</p><div class="actions">${button('移除此列','remove-custom',`data-sheet="${el.dataset.sheet}" data-id="${r.id}"`,'danger')}${button('儲存名稱','rename-custom',`data-sheet="${el.dataset.sheet}" data-id="${r.id}"`,'primary')}</div><p id="rename-error" class="form-error" role="alert"></p>`);}
  else if(a==='rename-custom'){const k=el.dataset.sheet,id=el.dataset.id,name=$('#rename-custom').value.trim();if(!name||rowsFor(k).some(r=>r.id!==id&&r.zh.toLowerCase()===name.toLowerCase())){$('#rename-error').textContent='請填寫不重複的實際生物名稱。';return;}const r=state.custom[k].find(r=>r.id===id);r.zh=name;r.name=`Other: ${name}`;persist();$('#modal').close();render();}
  else if(a==='remove-custom'){const k=el.dataset.sheet,id=el.dataset.id;state.custom[k]=state.custom[k].filter(r=>r.id!==id);state.notApplicable[k]=(state.notApplicable[k]||[]).filter(x=>x!==id);starts.forEach((_,s)=>delete state[k][`${id}:${s+1}`]);persist();$('#modal').close();render();toast('已移除該自訂類群與四個子樣區數值。');}
  else if(a==='disable-extra'){state[el.dataset.extra]=false;persist();$('#modal').close();render();}
  else if(a==='issue'){const x=issues()[Number(el.dataset.index)];if(!x)return;if(x.field){document.querySelector(`[data-state="${x.field}"]`)?.focus();return;}if(x.reason){$('[data-state="missingReason"]').focus();return;}if(x.step===0){go(0);return;}if(x.step===1){go(1);return;}sheet=x.sheet;layer=x.layer||'surface';segment=0;if(sheet==='line'){const point=x.key&&points.find(p=>p.key===x.key)||points.find(p=>x.kind==='missing'?!state.line[p.key]:state.line[p.key]&&!validCode(state.line[p.key]));if(point){linePage=pointGroups.findIndex(group=>group.includes(point));state.linePhase='entry';}}go(2);let input;if(x.key)input=document.querySelector(`[data-cell="${x.cell||x.layer==='down'&&'down'||sheet}"][data-key="${CSS.escape(x.key)}"]`);else input=[...document.querySelectorAll(`[data-cell="${sheet}"]`)].find(el=>x.kind==='missing'?!el.value:el.classList.contains('invalid'));input?.focus();input?.scrollIntoView({block:'center'});}
  else if(a==='resume'){const saved=records.find(r=>r.id===el.dataset.id);if(!saved)return;state=structuredClone(saved);submitError=null;submitFailureKind='';linePage=0;layer='surface';step=state.status==='draft'?Math.min(state.step,3):4;sheet=sheetList()[0];$('#modal').close();render();window.scrollTo({top:0});}
  else if(a==='new'||a==='new-same'){const m=a==='new-same'?{site:state.meta.site,date:state.meta.date,leader:state.meta.leader,scientist:state.meta.scientist}:{};if(state.methods.length)persist(false);state=fresh(m);step=0;sheet='line';layer='surface';linePage=0;reviewGroup=0;$('#modal').close();render();window.scrollTo({top:0});}
});
// Keep v1 drafts intact. Never overwrite another tab's newly created record.
window.addEventListener('storage',e=>{if(e.key===KEY){const wasSaved=records.some(r=>r.id===state.id);records=readRecords();if(wasSaved&&!records.some(r=>r.id===state.id)){removedLocalIDs.add(state.id);if(!saving){resetDeletedLocalRecord();render();}toast('這筆本機紀錄已在其他分頁移除；不會重新存回，資料庫不受影響。');}else{toast('另一個分頁更新了紀錄；繼續填寫前請確認使用的是同一份草稿。');}}});
render();
initApp();

async function initApp(){
  try{
    const res=await fetch('/api/session',{credentials:'include'});
    if(res.ok){
      const data=await res.json();
      if(data.authenticated&&data.user){
        currentUser=data.user;
        csrfToken=data.csrf_token||'';
        persist(false);
      }
    }
  }catch(_){}

  try{
    const res=await fetch('/api/public/reef-check/entry-sites',{credentials:'include'});
    if(res.ok){
      const dbSites=await res.json();
      if(Array.isArray(dbSites)&&dbSites.length){
        C.sites=dbSites.filter(s=>s.is_active).map(s=>[
          s.region||'其他樣點',
          s.name_zh,
          s.name_en||s.name_zh,
          s.id,{county:s.county,location:s.location,site_defaults:{country:s.country,...s.site_defaults},site_code:s.site_code||'',name_en:s.name_en||'',latitude:s.latitude,longitude:s.longitude,cwa_station_id:s.cwa_station_id,cwa_station_name:s.cwa_station_name}
        ]);
        if(state.meta.site){applySiteDefaults();persist(false);}
        if(step===1)render();
      }
    }
  }catch(_){}
  await refreshEntryBoard();
}

function handboardPhotoPanel(){
 const photos=state.handboardPhotos||[];
 return `<section class="panel" id="handboard-photo-panel"><h2>原始記錄板照片 <span class="required">提交前必填</span></h2><p>每個調查項目請至少附一張照片。每份填報最多 8 張 JPEG／PNG，每張上限 5 MB、2,000 萬像素。先驗證活動並填寫樣點及日期。</p>${methodList().map(k=>`<label class="field">${esc(C.methods[k].short)}記錄板照片<input type="file" accept="image/jpeg,image/png" data-handboard-photo data-method="${({line:'line',fish:'belt_fish',invert:'belt_invert'})[k]}" ${DEBUG||photoBusy||!state.activity||!siteId()||!state.meta.date||photos.length>=8?'disabled':''}></label>`).join('')}<p role="status" id="photo-status">${photoBusy?'照片上傳中…':photos.length?`已上傳 ${photos.length} 張，送出填報時一併關聯。`:''}</p><div class="handboard-photos">${photos.map(p=>`<figure>${photoPreviews.has(p.id)?`<img src="${photoPreviews.get(p.id)}" alt="記錄板照片預覽" style="max-width:240px;max-height:180px">`:''}<figcaption>${esc(sheetName(Object.keys(METHODS).find(k=>METHODS[k]===p.method)))} · ${esc(p.name||'記錄板照片')} · ${esc(p.date)}<button type="button" data-action="remove-photo" data-photo="${esc(p.id)}">移除關聯</button></figcaption></figure>`).join('')}</div></section>`;
}
async function uploadHandboardPhoto(input){
 const file=input.files?.[0];if(DEBUG||!file||photoBusy||state.handboardPhotos.length>=8)return;
 const context={id:state.id,activity:state.activity?.activity_id,site:siteId(),date:state.meta.date,method:input.dataset.method};
 if(!state.activity||!context.site||!context.date){toast('請先驗證活動並填寫樣點及日期。');input.value='';return;}
 if(!['image/jpeg','image/png'].includes(file.type)||file.size>5*1024*1024){toast('請選擇 5 MB 以內的 JPEG 或 PNG 圖片。');input.value='';return;}
 photoBusy=true;input.disabled=true;const status=$('#photo-status');if(status)status.textContent='照片上傳中…';
 try{
  if(typeof createImageBitmap==='function'){
    const image=await createImageBitmap(file);
    const pixels=image.width*image.height;image.close();
    if(pixels>20000000)throw Error('每張照片最多 2,000 萬像素。');
  }
  const form=new FormData();form.append('photo',file);form.append('activity_code',state.activityCode);form.append('site_id',String(context.site));form.append('survey_date',context.date);form.append('method',context.method);
  const response=await fetch('/api/public/reef-check/handboard-photos',{method:'POST',body:form,credentials:'include'});const data=await response.json();if(!response.ok)throw Error(data.error||'照片上傳失敗');
  if(!photoIdValid(data.id)||data.method!==context.method)throw Error('上傳未取得相符的照片編號與調查項目。');
  if(state.activity?.activity_id!==context.activity||state.id!==context.id||siteId()!==context.site||state.meta.date!==context.date)throw Error('樣點或日期已變更，請重新選擇照片。');
  state.handboardPhotos??=[];state.handboardPhotos.push({id:data.id,method:context.method,activity_id:context.activity,name:file.name,site_id:context.site,date:context.date});photoPreviews.set(data.id,URL.createObjectURL(file));persist();photoBusy=false;render();
 }catch(error){const status=$('#photo-status');if(status)status.textContent=error.message;input.disabled=false;input.value='';}finally{photoBusy=false;}
}
