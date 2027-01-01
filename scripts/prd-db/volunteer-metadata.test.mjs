import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import {JSDOM} from 'jsdom'

const base=new URL('../../web/public/reef-check/',import.meta.url)
const siteFixtures=[
 {id:1,is_active:true,region:'小琉球',name_zh:'美人洞',name_en:'MeiRenDong',site_code:'TEST-BC',latitude:22.35,longitude:120.38},
 {id:2,is_active:true,region:'北海岸',name_zh:'另一樣點',name_en:'OtherSite',site_code:'TEST-OTHER',latitude:25.1,longitude:121.2},
 {id:3,is_active:true,region:'其他',name_zh:'缺座標樣點',name_en:'NoCoordinates',site_code:'TEST-NOCOORD',latitude:null,longitude:null}
]
function boardFixture(w){return {format:'reefcheck-web-v5',taxa:['fish','invert','rare'].flatMap(k=>w.REEF[k].map((r,i)=>({id:i+1,taxon_group:k,name_en:r[0],name_zh:r[1],size_class:r[2]||'',entry_row_id:String(r[3]??i),is_active:true,is_aggregate:false}))),impacts:w.REEF.impact.map((r,i)=>({id:i+1,impact_group:r[3],name_en:r[0],name_zh:r[1],value_type:r[2]==='count'?'level':r[2],has_raw_count:r[2]==='count',entry_row_id:String(r[4]??i),is_active:true}))}}
function setup({debug=false,local=false}={}){
 const dom=new JSDOM(fs.readFileSync(new URL('index.html',base),'utf8'),{url:(local?'file:///Users/mac/coral/coast-monitoring/web/public/reef-check/index.html':'https://example.invalid/public/reef-check/')+(debug?'?debug=1':''),runScripts:'outside-only'})
 const w=dom.window;w.structuredClone=structuredClone;w.scrollTo=()=>{};w.HTMLElement.prototype.scrollIntoView=()=>{};const requests=[]
 w.fetch=async(path,options)=>{
  if(path==='/api/session')return {ok:false}
  if(path==='/api/public/reef-check/entry-sites')return {ok:true,json:async()=>siteFixtures}
  if(path==='/api/public/reef-check/config?format=reefcheck-web-v5')return {ok:true,json:async()=>({entry_board:boardFixture(w)})}
  if(path==='/api/public/reef-check/entry-environment')return new Promise(resolve=>requests.push({input:JSON.parse(options.body),resolve}))
  throw Error('Unexpected request '+path)
 }
 w.eval(fs.readFileSync(new URL('catalog.js',base),'utf8'))
 w.eval(fs.readFileSync(new URL('air-temperature.mjs',base),'utf8').replace(/^export /gm,''))
 w.eval(fs.readFileSync(new URL('entry-contract.mjs',base),'utf8').replace(/^export /gm,'')+'\n'+fs.readFileSync(new URL('app.js',base),'utf8').replace(/^import .*$/gm,'').replace(/\nrender\(\);\ninitApp\(\);/,'\n')+'\nwindow.__entryRun=source=>eval(source);')
 const run=source=>w.__entryRun(source)
 w.entryBoardFixture=boardFixture(w);run('applyEntryBoard(window.entryBoardFixture)')
 run(`state.activityCode='RC-FIXTURE';state.activity={name:'測試活動',site_ids:[1,2,3],start_date:'2026-11-06',end_date:'2026-11-08'};state.methods=['line'];state.meta.date='2026-11-06';step=1;render();`)
 const input=(selector,value,event='input')=>{const el=w.document.querySelector(selector);assert.ok(el,selector);el.value=value;el.dispatchEvent(new w.Event(event,{bubbles:true}));return el}
 const selectSite=value=>{input('[data-meta="site"]',value);input('[data-meta="site"]',value,'change')}
 return {dom,w,requests,run,input,selectSite}
}
const flush=()=>new Promise(resolve=>setTimeout(resolve,0))

test('live entry loads its shared template, retains stable draft row keys and blocks mismatched configuration',async()=>{
 const f=setup();try{
  await f.run('initApp()');assert.equal(f.run('entryBoardStatus'),'ready')
  const board=boardFixture(f.w);board.taxa.reverse();board.impacts.reverse()
  f.w.reordered=board;f.run(`state.invert['0:1']='7';state.impact['0:1']='2';applyEntryBoard(window.reordered)`)
  assert.equal(f.run(`rowsFor('invert').find(r=>r.name==='Banded coral shrimp').id`),'0')
  assert.equal(f.run(`rowsFor('impact').find(r=>r.name==='Coral damage: boat/anchor').id`),'0')
  assert.equal(f.run(`state.invert[rowsFor('invert').find(r=>r.name==='Banded coral shrimp').id+':1']`),'7')
  const originalFetch=f.w.fetch
  f.w.fetch=async p=>p==='/api/public/reef-check/config?format=reefcheck-web-v5'?{ok:true,json:async()=>({taxa:[],impacts:[]})}:originalFetch(p)
  await f.run('refreshEntryBoard()')
  assert.equal(f.run('entryBoardStatus'),'error')
  assert.ok(f.run('metaErrors().some(x=>x.includes("記錄板設定"))'))
  assert.ok(f.w.document.querySelector('[data-action="refresh-entry-board"]'))
  f.w.fetch=originalFetch;await f.run('refreshEntryBoard()');assert.equal(f.run('entryBoardStatus'),'ready')
  assert.equal(f.w.document.querySelector('[data-action="refresh-entry-board"]'),null)
 }finally{f.w.close()}
})

test('a complete browser entry handles validation, server and network failures differently without losing data',async()=>{
 const f=setup();try{
  await f.run('initApp()')
  f.run(`state.methods=['fish'];state.fishLengthMode='combined';state.meta={...state.meta,site:'MeiRenDong',date:'2026-11-06',time:'09:30',depth:'5',endTime:'10:30',leader:'Lead',scientist:'Sci',weather:'Sunny',temperature:'27',majorStorms:'No',visibility:'8'};verifiedDraft=state.id;activityEvents=[];state.handboardPhotos=[{id:'00000000-0000-4000-8000-000000000001',site_id:1,date:state.meta.date,method:'belt_fish'}];state.recorders.fish='Fixture';rowsFor('fish').forEach(r=>starts.forEach((_,s)=>state.fish[r.id+':'+(s+1)]='0'));state.fish['0:1']='11';state.ack=true;step=3;render()`)
  assert.equal(f.run('issues().length'),0)
  assert.equal(f.run("submissionPayload().belt_observations.length"),36)
  const originalFetch=f.w.fetch;let posts=0
  f.w.fetch=async()=>{posts++;throw Error('submission should be blocked')}
  f.run(`{
    const previous=structuredClone(window.entryBoardFixture);
    previous.taxa=previous.taxa.filter(r=>r.taxon_group!=='fish'||r.entry_row_id!=='15');
    applyEntryBoard(previous);
  }`)
  await f.run('submitRecord()')
  assert.equal(posts,0)
  assert.match(f.w.document.body.textContent,/尚未開放不分體長/)
  f.run('applyEntryBoard(window.entryBoardFixture);render()')
  f.w.fetch=async(p,o)=>{if(p==='/api/public/reef-check/surveys'){posts++;return {ok:false,status:400,json:async()=>({error:'魚類手板缺少「蝴蝶魚」：第 2 段'})}}return originalFetch(p,o)}
  await f.run('submitRecord()')
  assert.equal(posts,1);assert.equal(f.run('step'),3);assert.equal(f.run('state.ack'),false)
  assert.ok(f.w.document.querySelector('#complete-error').textContent.includes('蝴蝶魚'))
  assert.ok(f.w.document.querySelector('#complete-error').textContent.includes('不是網路問題'))
  assert.ok(f.w.document.querySelector('#review-issues [role="alert"]').textContent.includes('尚未儲存'))
  assert.equal(f.w.document.querySelector('.review-ok'),null)
  assert.equal(f.run(`state.fish['0:1']`),'11')
  f.run('persist()');assert.equal(f.run('submitFailureKind'),'')
  f.w.fetch=async()=>({ok:false,status:500,json:async()=>({error:'Temporary server error'})})
  f.run('state.ack=true');await f.run('submitRecord()')
  assert.equal(f.run('step'),4);assert.ok(f.w.document.querySelector('#main').textContent.includes('聯絡管理員'))
  assert.ok(!f.w.document.querySelector('#main').textContent.includes('確認網路連線正常'))
  f.w.fetch=async()=>{throw Error('Network offline')}
  await f.run('submitRecord()')
  assert.equal(f.run('submitFailureKind'),'network');assert.ok(f.w.document.querySelector('#main').textContent.includes('確認網路連線正常'))
  assert.equal(f.run(`state.fish['0:1']`),'11')
 }finally{f.w.close()}
})

test('excluding a required rare or impact row is surfaced before submission, not hidden by the progress counter',()=>{
 const f=setup({debug:true});try{
  f.run(`state.methods=['invert'];state.notApplicable.rare=['0'];state.notApplicable.impact=['0']`)
  const text=f.run('extraEntryIssues().map(x=>x.text).join(";")')
  assert.ok(text.includes('鯊魚'));assert.ok(text.includes('船錨'));assert.ok(text.includes('必要項目'))
 }finally{f.w.close()}
})

test('fish and invert cannot exclude rows, including restored legacy drafts',()=>{
 const f=setup({debug:true});try{
  f.run(`state.methods=['fish','invert'];state.fishLengthMode='combined';state.notApplicable.fish=['0'];state.notApplicable.invert=['0'];step=2;sheet='fish';render()`)
  for(const k of ['fish','invert']){
   f.run(`sheet='${k}';render()`)
   assert.equal(f.w.document.querySelectorAll('[data-row-applicability]').length,0)
   assert.ok(!f.w.document.querySelector('.board-tools').textContent.includes('本手板未列'))
   assert.equal(f.w.document.querySelectorAll('.belt-table input:disabled').length,0)
   assert.equal(f.run(`excludedRows('${k}').length`),0)
   assert.equal(f.run(`sheetStats('${k}').total`),f.run(`rowsFor('${k}').length*4`))
   assert.equal(f.w.document.querySelector('[data-action="zero"]').dataset.sheet,k)
   assert.ok(f.w.document.querySelector('.table-scroll.belt-scroll[tabindex="0"]'))
  }
  f.run(`state.ack=true;state.fish['0:1']='7';state=migrateRecord(state)`)
  assert.equal(f.run('state.ack'),false)
  assert.equal(f.run('state.notApplicable.fish.length+state.notApplicable.invert.length'),0)
  assert.equal(f.run(`state.fish['0:1']`),'7')
  f.run(`sheet='rare';render()`)
  assert.equal(f.w.document.querySelectorAll('[data-row-applicability]').length,0)
  f.run("state.notApplicable.rare=['0'];render()")
  assert.ok(f.w.document.querySelectorAll('[data-row-applicability]').length>0)
 }finally{f.w.close()}
})

test('zero-fill applies only to the current board and preserves NA, existing numbers and other boards',()=>{
 const f=setup({debug:true});try{
  f.w.HTMLDialogElement.prototype.showModal=function(){this.setAttribute('open','')}
  f.w.HTMLDialogElement.prototype.close=function(){this.removeAttribute('open')}
  f.run(`state.methods=['line','fish','invert'];state.fishLengthMode='combined';state.fish['0:1']='7';state.fish['0:2']='NA';state.invert['0:1']='2';state.ack=true;step=2;sheet='fish';render()`)
  const blank=f.run(`zeroFillCount('fish')`),other=f.run(`zeroFillCount('invert')`)
  const zero=f.w.document.querySelector('[data-action="zero"]');assert.equal(zero.dataset.sheet,'fish');zero.click()
  const dialog=f.w.document.querySelector('#modal');assert.equal(dialog.open,true);assert.ok(dialog.textContent.includes(blank+' 個空白格'))
  dialog.querySelector('[data-action="close"]').click();assert.equal(f.run(`zeroFillCount('fish')`),blank)
  f.w.document.querySelector('[data-action="zero"]').click();dialog.querySelector('[data-action="confirm-zero"]').click()
  assert.equal(f.run(`zeroFillCount('fish')`),0);assert.equal(f.run(`zeroFillCount('invert')`),other)
  assert.equal(f.run(`state.fish['0:1']`),'7');assert.equal(f.run(`state.fish['0:2']`),'NA');assert.equal(f.run(`state.invert['0:1']`),'2');assert.equal(f.run('state.ack'),false)
  f.run('step=3;render()');assert.equal(f.w.document.querySelector('[data-action="zero"]'),null)
 }finally{f.w.close()}
})

test('Belt scroll containers pin the segment header above sticky row labels',()=>{
 const css=fs.readFileSync(new URL('styles.css',base),'utf8')
 assert.match(css,/\.table-scroll\.belt-scroll\{[^}]*max-height:70dvh;[^}]*overflow:auto/)
 assert.match(css,/\.belt-scroll \.belt-table thead th\{[^}]*position:sticky;top:0;z-index:3/)
 assert.match(css,/\.belt-scroll \.belt-table thead th:first-child\{left:0;z-index:4/)
 const f=setup({debug:true});try{
  f.run(`state.methods=['fish'];state.fishLengthMode='split';step=3;render()`)
  assert.ok(f.w.document.querySelector('.review-detail .belt-scroll'))
 }finally{f.w.close()}
})

test('24-hour numeric fields preserve focus and produce canonical 15:40 without AM/PM',async()=>{
 const f=setup();try{
  await f.run('initApp()');f.selectSite('MeiRenDong')
  assert.equal(f.w.document.querySelector('input[type="time"]'),null)
  const hour=f.w.document.querySelector('[data-time-part="hour"]');assert.equal(hour.value,'');assert.equal(hour.placeholder,'時');assert.equal(f.w.document.querySelector('[data-time-part="minute"]').placeholder,'分');hour.focus()
  f.input('[data-time-part="hour"]','15');assert.equal(f.w.document.activeElement,hour)
  f.input('[data-time-part="minute"]','40');f.input('[data-time-part="minute"]','40','change')
  assert.equal(f.run('state.meta.time'),'15:40');assert.equal(f.requests.length,1)
  assert.ok(f.w.document.querySelector('.time-control').textContent.includes('24 小時制'))
  f.input('[data-time-part="hour"]','24');assert.equal(f.run('state.meta.time'),'')
  f.input('[data-time-part="hour"]','0');f.input('[data-time-part="hour"]','0','change');f.input('[data-time-part="minute"]','5');f.input('[data-time-part="minute"]','5','change')
  assert.equal(f.run('state.meta.time'),'00:05')
 }finally{f.w.close()}
})

test('site coordinates stay server-side, switching clears missing coordinates, reload preserves manual draft',async()=>{
 const f=setup();try{
  await f.run('initApp()');f.selectSite('MeiRenDong')
  assert.equal(f.w.document.querySelector('[data-meta="latitude"]').value,'')
  assert.equal(f.w.document.querySelector('[data-meta="longitude"]').value,'')
  f.input('[data-meta="latitude"]','22.351');f.input('[data-meta="longitude"]','120.381')
  await f.run('initApp()');assert.equal(f.run('state.meta.latitude'),'22.351');assert.equal(f.run('state.meta.longitude'),'120.381')
  f.run('state=readRecords().find(r=>r.id===state.id);render()')
  assert.equal(f.w.document.querySelector('[data-meta="latitude"]').value,'22.351')
  f.selectSite('OtherSite');assert.equal(f.run('state.meta.latitude'),'');assert.equal(f.run('state.meta.longitude'),'')
  f.selectSite('NoCoordinates');assert.equal(f.run('state.meta.latitude'),'');assert.equal(f.run('state.meta.longitude'),'')
  assert.ok(f.w.document.querySelector('#coordinate-hint').textContent.includes('沒有座標時保留空白'))
 }finally{f.w.close()}
})

test('temperature preview shows station, Taiwan time and reference without substituting manual values',async()=>{
 const f=setup();try{
  await f.run('initApp()');f.selectSite('MeiRenDong')
  f.input('[data-time-part="hour"]','15');f.input('[data-time-part="minute"]','40');f.input('[data-time-part="minute"]','40','change')
  assert.equal(f.requests.length,1);assert.deepEqual(f.requests[0].input,{activity_code:'RC-FIXTURE',site_id:1,survey_date:'2026-11-06',event_time:'15:40'})
  f.requests[0].resolve({ok:true,json:async()=>({site_id:1,station_id:'ST01',station_name:'測試氣溫站',air_temperature_c:27.2,observed_at:'2026-11-06T07:00:00Z'})});await flush()
  const panel=f.w.document.querySelector('#environment-reference')
  assert.ok(panel.textContent.includes('27.2 °C'));assert.ok(panel.textContent.includes('測試氣溫站'));assert.ok(panel.textContent.includes('15:00:00'))
  assert.equal(f.w.document.querySelector('[data-meta="temperature"]').value,'')
  assert.equal(f.run('payload().transects[0].water_temp_c'),null)
  assert.equal(f.run('payload().entry_metadata.air_temperature_c'),27.2)
  f.input('[data-meta="temperature"]','25.5');f.selectSite('OtherSite')
  assert.equal(f.run('payload().transects[0].water_temp_c'),25.5);assert.equal(f.requests.length,2)
  const css=fs.readFileSync(new URL('styles.css',base),'utf8')
  assert.ok(css.includes('.time-parts input::placeholder'))
  assert.ok(css.includes('.time-parts input:placeholder-shown'))
 }finally{f.w.close()}
})

test('missing station and missing same-day observation show the requested backend reminder, not a fake value',async()=>{
 const f=setup();try{
  await f.run('initApp()');f.selectSite('MeiRenDong');f.input('[data-time-part="hour"]','15');f.input('[data-time-part="minute"]','40','change')
  const panel=()=>f.w.document.querySelector('#environment-reference'),reminder='若鄰近有測站但未抓到資料，請至後台確認樣點附近測站。'
  f.requests[0].resolve({ok:true,json:async()=>({site_id:1,station_id:null,air_temperature_c:null,message:'此樣點尚未對應氣象署測站'})});await flush()
  assert.ok(panel().textContent.includes('尚未對應氣象署測站'));assert.ok(panel().textContent.includes(reminder));assert.ok(!panel().textContent.includes('°C'))
  const next=f.run('refreshEnvironment(true)');f.requests[1].resolve({ok:true,json:async()=>({site_id:1,station_id:'ST01',station_name:'測試氣溫站',air_temperature_c:null})});await next
  assert.ok(panel().textContent.includes('開始時間附近沒有可用氣溫'));assert.ok(panel().textContent.includes(reminder))
  assert.equal(f.requests[1].input.survey_date,'2026-11-06');assert.equal(f.run('state.meta.temperature'),'')
  const failed=f.run('refreshEnvironment(true)');f.requests[2].resolve({ok:false});await failed
  assert.ok(panel().textContent.includes('暫時無法取得'));assert.ok(!panel().textContent.includes('尚未對應'))
  panel().querySelector('[data-action="refresh-environment"]').click();assert.equal(f.requests.length,4)
  f.requests[3].resolve({ok:true,json:async()=>({site_id:1,station_id:'ST01',air_temperature_c:0})});await flush()
  assert.ok(panel().textContent.includes('0 °C'));assert.equal(f.run('state.meta.temperature'),'')
 }finally{f.w.close()}
})

test('preview ignores late responses after site, incomplete time or draft changes',async()=>{
 const f=setup();try{
  await f.run('initApp()');f.selectSite('MeiRenDong');f.input('[data-time-part="hour"]','15');f.input('[data-time-part="minute"]','40','change')
  f.selectSite('OtherSite');assert.equal(f.requests.length,2)
  f.requests[1].resolve({ok:true,json:async()=>({site_id:2,station_id:'ST02',station_name:'目前測站',air_temperature_c:28})});await flush()
  f.requests[0].resolve({ok:true,json:async()=>({site_id:1,station_id:'ST01',station_name:'舊測站',air_temperature_c:21})});await flush()
  assert.ok(f.w.document.querySelector('#environment-reference').textContent.includes('目前測站'));assert.ok(!f.w.document.querySelector('#environment-reference').textContent.includes('舊測站'))
  f.input('[data-time-part="minute"]','');assert.ok(!f.w.document.querySelector('#environment-reference').textContent.includes('28 °C'))
  f.input('[data-time-part="minute"]','41','change');assert.equal(f.requests.length,3)
  f.input('[data-time-part="minute"]','');f.requests[2].resolve({ok:true,json:async()=>({site_id:2,station_id:'ST02',air_temperature_c:29})});await flush()
  assert.ok(!f.w.document.querySelector('#environment-reference').textContent.includes('29 °C'))
  f.input('[data-time-part="minute"]','42','change');assert.equal(f.requests.length,4)
  f.run('state={...state,id:"another-draft",meta:{...state.meta}};render()');assert.equal(f.requests.length,5)
  f.requests[3].resolve({ok:true,json:async()=>({site_id:2,station_id:'ST02',air_temperature_c:19})});await flush()
  assert.ok(!f.w.document.querySelector('#environment-reference').textContent.includes('19 °C'))
  f.requests[4].resolve({ok:true,json:async()=>({site_id:2,station_id:'ST02',air_temperature_c:26})});await flush()
  assert.ok(f.w.document.querySelector('#environment-reference').textContent.includes('26 °C'))
 }finally{f.w.close()}
})

test('local and debug pages show an explanation but never request official reference temperatures',async()=>{
 for(const options of [{debug:true},{local:true}]){
  const f=setup(options);try{
   await f.run('initApp()');f.selectSite('MeiRenDong');f.input('[data-time-part="hour"]','15');f.input('[data-time-part="minute"]','40','change')
   await f.run('refreshEnvironment(true)');assert.equal(f.requests.length,0)
   assert.ok(f.w.document.querySelector('#environment-reference').textContent.includes('本機／測試模式不查詢正式氣溫'))
  }finally{f.w.close()}
 }
})

test('next group is directly below the five input rows, and legacy 10 remains visible but requires explicit correction to 0',()=>{
 const f=setup();try{
  f.run('step=2;state.coralMorphology="general";points.slice(0,5).forEach(p=>state.line[p.key]="10");render()')
  const right=f.w.document.querySelector('.line-entry-input'),list=right.querySelector('.line-zoom-list'),nav=right.querySelector('.zoom-nav')
  assert.ok(list.compareDocumentPosition(nav)&f.w.Node.DOCUMENT_POSITION_FOLLOWING)
  assert.equal(list.querySelectorAll('input').length,5);assert.equal(list.querySelectorAll('input.invalid').length,5)
  assert.equal(f.run('linePage'),0);assert.equal(f.run('state.line["0"]'),'10');assert.equal(f.run('canonical(points[0])'),'OT')
  assert.equal(f.run('payload().substrate_points[0].substrate_code'),'OT')
  nav.querySelector('[data-action="line-page"][data-group="1"]').click();assert.equal(f.run('linePage'),0)
  f.run('points.slice(0,5).forEach(p=>state.line[p.key]="0");render()')
  f.w.document.querySelector('.zoom-nav [data-group="1"]').click();assert.equal(f.run('linePage'),1)
  f.run('linePage=0;state.line["0"]="11";render()');assert.equal(f.w.document.querySelectorAll('.line-zoom-list input.invalid').length,1)
  f.input('[data-cell="line"][data-key="0"]','0','change');assert.equal(f.w.document.querySelectorAll('.line-zoom-list input.invalid').length,0)
  assert.equal(f.run('state.line["0"]'),'0')
 }finally{f.w.close()}
})

test('entry code mappings do not guess unknown codes or confuse empty, NA and OT',()=>{
 const f=setup();try{
  f.run('state.coralMorphology="classified"')
  const base=['HC','SC','RKC','NIA','SP','RC','RB','SD','SI','OT']
  base.forEach((code,i)=>{assert.equal(f.run(`normalizeCode("${i+1}")`),code);assert.equal(f.run(`validCode("${i+1}")`),i>0&&i<9)})
  base.slice(0,8).forEach((code,i)=>assert.equal(f.run(`normalizeCode("${91+i}")`),`SI(${code})`))
  assert.equal(f.run('normalizeCode("0")'),'OT');assert.equal(f.run('normalizeCode("-")'),'NA')
  assert.equal(f.run('substrateIssue("").kind'),'missing');assert.equal(f.run('normalizeCode("")'),'')
  for(const raw of ['NI','RD','SL','HCA','101','11','SI(RD)'])assert.equal(f.run(`substrateIssue(${JSON.stringify(raw)}).kind`),'unknown')
  for(const raw of ['9a','9b','9c','a','b','c'])assert.equal(f.run(`validCode(${JSON.stringify(raw)})`),true)
  for(const raw of ['SI(OT)','SI(NA)'])assert.equal(f.run(`substrateIssue(${JSON.stringify(raw)}).kind`),'combination')
 }finally{f.w.close()}
})

test('known morphology codes show an actionable mode warning across entry, review and navigation',()=>{
 const f=setup();try{
  f.run('step=2;state.coralMorphology="general";points.forEach(p=>state.line[p.key]="6");render()')
  const selector='[data-cell="line"][data-key="0"]',el=f.w.document.querySelector(selector);el.focus()
  f.input(selector,'a')
  assert.equal(f.w.document.activeElement,el);assert.equal(el.value,'a');assert.equal(f.run('state.line["0"]'),'a')
  assert.equal(el.classList.contains('code-warning'),true);assert.equal(el.classList.contains('invalid'),false);assert.equal(el.getAttribute('aria-invalid'),'true')
  const feedback=f.w.document.getElementById(el.getAttribute('aria-describedby'))
  assert.equal(feedback.hidden,false);assert.ok(feedback.textContent.includes('模式不符'));assert.ok(feedback.textContent.includes('硬珊瑚型態'))
  f.w.document.querySelector('[data-action="line-page"][data-group="1"]').click()
  assert.equal(f.run('linePage'),0);assert.ok(f.w.document.querySelector('#toast').textContent.includes('硬珊瑚型態'))
  assert.ok(f.run('substrateIssues()[0].text').includes('模式不符'))
  const table=new JSDOM(f.run('substrateHandboard()'));try{const cell=table.window.document.querySelector('[data-review-key="0"]');assert.ok(cell.textContent.includes('模式不符'));assert.equal(cell.closest('td').classList.contains('raw-warning'),true)}finally{table.window.close()}
  f.run('state.coralMorphology="classified";render()')
  assert.equal(f.w.document.querySelector(selector).value,'a');assert.equal(f.w.document.querySelector(selector).getAttribute('aria-invalid'),null)
  assert.equal(f.run('payload().substrate_points[0].substrate_code'),'HC-a')
  f.input(selector,'RD');assert.equal(f.w.document.querySelector(selector).classList.contains('invalid'),true);assert.equal(f.w.document.querySelector(selector).classList.contains('code-warning'),false)
  assert.ok(f.w.document.querySelector('#substrate-feedback-line-0').textContent.includes('未知代碼'))
  f.input(selector,'0');assert.equal(f.w.document.querySelector(selector).getAttribute('aria-invalid'),'false');assert.equal(f.w.document.querySelector('#substrate-feedback-line-0').hidden,true)
  f.run('C.sites=[["小琉球","美人洞","MeiRenDong",1,{site_code:"TEST-BC"}]];state.line["0"]="a";state.coralMorphology="general";Object.assign(state.meta,{site:"MeiRenDong",time:"09:30",depth:"5",endTime:"10:30",leader:"Lead",scientist:"Sci",weather:"Sunny",temperature:"27",majorStorms:"No",visibility:"8"});state.recorders.line="測試志工";verifiedDraft=state.id;activityEvents=[];step=3;render()')
  assert.equal(f.run('metaErrors().length'),0)
  const issueIndex=f.run('issues().findIndex(x=>x.kind==="mode")')
  assert.ok(issueIndex>=0);f.w.document.querySelector(`[data-action="issue"][data-index="${issueIndex}"]`).click()
  assert.equal(f.run('step'),2);assert.equal(f.run('linePage'),0);assert.equal(f.w.document.activeElement.dataset.key,'0')
 }finally{f.w.close()}
})

test('mud input distinguishes final composites from lower-layer values and has a scoped legend',()=>{
 const f=setup();try{
  f.run('step=2;state.coralMorphology="general";state.mud=true;layer="down";points.slice(0,5).forEach(p=>state.line[p.key]="9");render()')
  const selector='[data-cell="down"][data-key="0"]'
  f.input(selector,'94')
  assert.equal(f.run('substrateIssue(state.down["0"],true).kind'),'layer')
  assert.ok(f.w.document.querySelector('#substrate-feedback-down-0').textContent.includes('不要再加前綴'))
  assert.equal(f.w.document.querySelector(selector).classList.contains('invalid'),false)
  const legend=f.w.document.querySelector('.code-help .line-legend').textContent
  assert.ok(legend.includes('1 HC'));assert.ok(legend.includes('9 SI'));assert.ok(!legend.includes('OT'));assert.ok(!legend.includes('91–98'))
  f.input(selector,'0');assert.equal(f.run('substrateIssue(state.down["0"],true).kind'),'combination')
  assert.ok(f.w.document.querySelector('#substrate-feedback-down-0').textContent.includes('SI(OT)'))
  f.input(selector,'4');assert.equal(f.run('canonical(points[0])'),'SI(NIA)');assert.equal(f.run('state.down["0"]'),'4')
  const audit=f.run('payload().mud_audit[0]');assert.equal(audit.surface,'SI');assert.equal(audit.down,'NIA');assert.equal(audit.canonical,'SI(NIA)')
  f.input(selector,'SI （ SI ）','change');assert.equal(f.run('canonical(points[0])'),'SI');assert.equal(f.run('state.down["0"]'),'SI （ SI ）');assert.equal(f.run('payload().mud_audit[0].down'),'SI')
  f.input(selector,'NA');assert.equal(f.run('canonical(points[0])'),'NA');assert.equal(f.run('unknownCount()'),1)
  f.run('layer="surface";render()');assert.ok(f.w.document.querySelector('.line-legend').textContent.includes('0 OT'));assert.ok(f.w.document.querySelector('.line-legend').textContent.includes('91–98'))
 }finally{f.w.close()}
})

test('known spacing and parentheses are normalized for payloads but original input remains untouched',()=>{
 const f=setup();try{
  f.run('step=2;state.coralMorphology="classified";render()')
  const selector='[data-cell="line"][data-key="0"]'
  for(const [raw,code] of [['si （ hc ）','SI(HC)'],['SI (SC)','SI(SC)'],['HC - a','HC-a']]){
   f.input(selector,raw,'change')
   assert.equal(f.w.document.querySelector(selector).value,raw);assert.equal(f.run('state.line["0"]'),raw)
   assert.equal(f.run('payload().substrate_points[0].substrate_code'),code)
   assert.equal(f.w.document.querySelector(selector).classList.contains('invalid'),true)
  }
  f.input(selector,'SI （ SI ）','change');assert.equal(f.run('state.line["0"]'),'SI （ SI ）');assert.equal(f.run('state.down["0"]'),'SI');assert.equal(f.run('canonical(points[0])'),'SI')
 }finally{f.w.close()}
})

test('empty fields stay empty and block normal navigation with a missing-value message',()=>{
 const f=setup();try{
  f.run('step=2;state.coralMorphology="general";render()')
  f.w.document.querySelector('[data-action="line-page"][data-group="1"]').click()
  assert.equal(f.run('linePage'),0);assert.equal(f.run('state.line["0"]??""'),'')
  const el=f.w.document.querySelector('[data-cell="line"][data-key="0"]')
  assert.equal(el.getAttribute('aria-invalid'),'true');assert.ok(f.w.document.querySelector('#substrate-feedback-line-0').textContent.includes('尚未填寫'))
  assert.ok(!f.w.document.querySelector('#toast').textContent.includes('未知代碼'))
 }finally{f.w.close()}
})

test('bleaching uses health_status and leaves points unknown until an explicit completion confirmation',()=>{
 const f=setup();try{
  f.run('step=2;state.coralMorphology="classified";points.forEach(p=>state.line[p.key]="6");Object.assign(state.line,{"0":"b","0.5":"2","1":"a","1.5":"9a"});state.linePhase="number-review";render()')
  f.w.document.querySelector('[data-action="confirm-line-numbers"]').click()
  assert.equal(f.run('state.linePhase'),'bleaching');assert.equal(f.run('Object.keys(state.healthStatus).length'),0)
  const selector='[data-action="toggle-bleach-point"][data-key="0"]'
  assert.equal(f.w.document.querySelector(selector).textContent.trim(),'點選標記白化')
  assert.ok(f.w.document.querySelector(selector).getAttribute('aria-label').includes('點選標記白化'))
  assert.match(f.w.document.querySelector('[data-action="toggle-bleach-point"][data-key="1.5"]').getAttribute('aria-label'),/泥下/)
  f.w.document.querySelector('[data-action="toggle-unknown"][data-key="1.5"]').click()
  assert.equal(f.run('submissionPayload().substrate_points[3].health_reviewed'),false)
  assert.equal(f.run('payload().substrate_points[0].health_status'),null)
  f.w.document.querySelector(selector).click();assert.equal(f.run('state.healthStatus["0"]'),'bleached')
  assert.equal(f.w.document.querySelector(selector).getAttribute('aria-pressed'),'true');assert.ok(f.w.document.querySelector('[data-bleaching-summary]').textContent.includes('待確認'))
  f.w.document.querySelector(selector).click();assert.equal(f.run('pointHealthStatus(points[0])'),'not_bleached')
  f.w.document.querySelector(selector).click();f.w.document.querySelector('[data-action="confirm-line-bleaching"]').click()
  assert.equal(f.run('state.healthStatus["0"]'),'bleached');assert.equal(f.run('state.healthStatus["0.5"]'),'not_bleached');assert.equal(f.run('state.healthStatus["1"]'),'not_bleached')
  assert.equal(f.run('payload().substrate_points[3].health_status'),null);assert.equal(f.run('payload().substrate_points[4].health_status'),null)
  assert.equal(f.run('submissionPayload().substrate_points[3].health_reviewed'),true)
  assert.equal(f.run('submissionPayload().substrate_points[3].is_bleached'),null)
  assert.equal(f.run('submissionPayload().substrate_points[4].health_reviewed'),false)
  assert.equal(f.run('submissionPayload().substrate_points[0].is_bleached'),true)
  assert.ok(f.run('bleachingSummary()').includes('HC 白化標記數</th><td>1</td>'))
  f.run('step=3;state.ack=true;render()');assert.equal(f.w.document.querySelector(selector),null)
  assert.equal(f.run('state.healthStatus["0"]'),'bleached');assert.equal(f.run('state.ack'),true)
  f.run('step=2;state.linePhase="entry";render()');f.input('[data-cell="line"][data-key="0"]','2','change')
  assert.equal(f.run('pointHealthStatus(points[0])'),null)
 }finally{f.w.close()}
})

test('legacy local marks migrate without promoting unfinished default negatives to confirmed health status',()=>{
 const f=setup();try{
  f.run('state.linePhase="bleaching";state.bleached={"0":true,"0.5":false};state=migrateRecord(state)')
  assert.equal(f.run('state.healthStatus["0"]'),'bleached');assert.equal(f.run('state.healthStatus["0.5"]'),undefined);assert.equal(f.run('state.bleached'),undefined)
  f.run('state.linePhase="complete";state.bleached={"0.5":false};state=migrateRecord(state)')
  assert.equal(f.run('state.healthStatus["0.5"]'),'not_bleached')
 }finally{f.w.close()}
})

test('both final review screens preserve original numbers and bleaching with no conversion tabs',()=>{
 const f=setup();try{
  f.run('state.coralMorphology="classified";state.linePhase="complete";points.forEach(p=>state.line[p.key]="6");state.line["0"]="1";state.healthStatus["0"]="bleached";state.ack=true;reviewMode="raw"')
  const initial=f.run('JSON.stringify({line:state.line,health:state.healthStatus,points:payload().substrate_points})')
  for(const screen of [2,3]){
   f.run(`step=${screen};reviewMode="raw";render()`)
   const panel=f.w.document.querySelector('[data-review-line-panel]')
   assert.ok(panel);assert.equal(panel.closest('details'),null)
   assert.equal(panel.querySelector('[data-review-key="0"]>b').textContent,'1')
   assert.equal(panel.querySelector('[data-action="review-mode"]'),null)
   assert.equal(panel.querySelector('[data-action="toggle-bleach-point"]'),null);assert.ok(panel.querySelector('[data-review-key="0"] .bleach-readonly.active'))
   assert.equal(f.run('state.ack'),true)
   assert.equal(f.run('JSON.stringify({line:state.line,health:state.healthStatus,points:payload().substrate_points})'),initial)
   assert.equal(f.w.document.querySelectorAll('[data-bleaching-summary]').length,1)
  }
 }finally{f.w.close()}
})

test('coral totals remain independent of bleaching marks, include morphology and exclude mud composites',()=>{
 const f=setup();try{
  f.run('step=3;state.coralMorphology="classified";state.linePhase="complete";state.mud=true;points.forEach(p=>state.line[p.key]="6");Object.assign(state.line,{"0":"b","0.5":"2","1":"a","1.5":"2","2":"9","2.5":"0","3":"6","25":"c","35":"2"});state.down["2"]="a";points.forEach(p=>{if(isBleachableCode(canonical(p)))state.healthStatus[p.key]="not_bleached"});state.healthStatus["0"]="bleached";state.healthStatus["1.5"]="bleached";render()')
  const values=(group,kind)=>[...f.w.document.querySelector(`[data-coral-group="${group}"][data-summary-kind="${kind}"]`).querySelectorAll('td')].map(td=>td.textContent)
  assert.deepEqual(values('HC','total'),['2','1','0','0']);assert.deepEqual(values('SC','total'),['2','1','0','0'])
  assert.deepEqual(values('HC','bleached'),['1','0','0','0']);assert.deepEqual(values('SC','bleached'),['1','0','0','0'])
  assert.equal(f.w.document.querySelector('[data-action="toggle-bleach-point"]'),null)
  f.run('state.healthStatus["0"]="not_bleached";render()')
  assert.deepEqual(values('HC','total'),['2','1','0','0']);assert.deepEqual(values('SC','total'),['2','1','0','0'])
  assert.deepEqual(values('HC','bleached'),['0','0','0','0']);assert.deepEqual(values('SC','bleached'),['1','0','0','0'])
  assert.equal(f.run('payload().substrate_points.find(p=>p.position_m===2).substrate_code'),'SI(HC-a)')
  f.run('delete state.line["0"];render()')
  assert.equal(values('HC','total')[0],'待確認底質');assert.equal(values('HC','bleached')[0],'待確認底質')
 }finally{f.w.close()}
})

test('event identifiers use assigned site codes, optional time, and consistent export IDs',async()=>{
 const f=setup();try{
  await f.run('initApp()')
  f.run(`C.sites=[['墾丁','後壁湖花園','HouBiGarden',1,{site_code:'HBG'}]];state.meta={...fresh().meta,site:'HouBiGarden',date:'2026-10-28',time:'09:30',depth:'5'};delete state.timeInput;`)
  assert.equal(f.run('eventId()'),'RC_20261028_HBG_0930_5')
  assert.equal(f.run('payload().event.event_id'),'RC_20261028_HBG_0930_5')
  assert.equal(f.run('payload().transects[0].event_id'),'RC_20261028_HBG_0930_5')
  f.run(`state.meta.time='';`)
  assert.equal(f.run('eventId()'),'RC_20261028_HBG_na_5')
  assert.equal(f.run('payload().event.event_time'),'na')
  f.run(`setTimePart('hour','9');`)
  assert.equal(f.run('eventId()'),'')
  assert.ok(f.run('metaErrors().some(e=>e.includes("完整"))'))
  f.run(`setTimePart('minute','30');`)
  assert.equal(f.run('eventId()'),'RC_20261028_HBG_0930_5')
  f.run(`C.sites[0][2]='Renamed site';state.meta.site='Renamed site';`)
  assert.equal(f.run('eventId()'),'RC_20261028_HBG_0930_5')
  f.run(`delete C.sites[0][4].site_code;`)
  assert.equal(f.run('eventId()'),'')
  assert.ok(f.run('metaErrors().some(e=>e.includes("siteCode"))'))
 }finally{f.w.close()}
})

test('manual air temperature including zero wins over a pending reference; stale automatic values clear on time edits',async()=>{
 const f=setup();try{
  await f.run('initApp()');f.selectSite('MeiRenDong');f.input('[data-time-part="hour"]','15');f.input('[data-time-part="minute"]','40','change')
  f.input('[data-meta="airTemperature"]','0')
  f.requests[0].resolve({ok:true,json:async()=>({station_id:'C0R880',air_temperature_c:25})});await flush()
  assert.equal(f.run('payload().entry_metadata.air_temperature_c'),0)
  f.input('[data-meta="airTemperature"]','');const request=f.run('refreshEnvironment(true)');f.requests[1].resolve({ok:true,json:async()=>({station_id:'C0R880',air_temperature_c:25})});await request
  assert.equal(f.run('payload().entry_metadata.air_temperature_c'),25)
  f.input('[data-time-part="minute"]','');assert.equal(f.run('payload().entry_metadata.air_temperature_c'),null)
 }finally{f.w.close()}
})

test('handboard image input enables after site selection, uploads bytes and attaches scoped references',async()=>{
 const f=setup();try{
  await f.run('initApp()');assert.equal(f.w.document.querySelector('[data-handboard-photo]').disabled,true)
  f.selectSite('MeiRenDong');const input=f.w.document.querySelector('[data-handboard-photo]');assert.equal(input.disabled,false)
  f.w.URL.createObjectURL=()=> 'blob:photo-fixture';f.w.URL.revokeObjectURL=()=>{}
  Object.defineProperty(input,'files',{value:[new f.w.File(['png fixture'],'手板.png',{type:'image/png'})]})
  const original=f.w.fetch;let upload
  f.w.fetch=async(path,options)=>{if(path.endsWith('/handboard-photos')){upload=options.body;return {ok:true,json:async()=>({id:'00000000-0000-4000-8000-000000000001',method:'line'})}}return original(path,options)}
  await f.run('uploadHandboardPhoto(document.querySelector("[data-handboard-photo]"))')
  assert.equal(upload.get('site_id'),'1');assert.equal(upload.get('method'),'line');assert.equal(upload.get('photo').name,'手板.png');assert.equal(upload.get('activity_code'),'RC-FIXTURE')
  assert.equal(f.run('payload().handboard_photos.length'),1);assert.equal(f.run('payload().handboard_photos[0].method'),'line')
  assert.equal(f.w.document.querySelector('#handboard-photo-panel img').getAttribute('src'),'blob:photo-fixture')
  f.input('[data-meta="date"]','2026-11-07');f.input('[data-meta="date"]','2026-11-07','change');assert.ok(f.run('metaErrors().some(e=>e.includes("照片"))'))
  f.w.document.querySelector('[data-action="remove-photo"]').click();assert.equal(f.run('payload().handboard_photos.length'),0)
 }finally{f.w.close()}
})

test('volunteer source is retained across draft rendering and cleared by manual editing',async()=>{
 const f=setup();try{
  await f.run('initApp()');f.selectSite('MeiRenDong');f.input('[data-time-part="hour"]','15');f.input('[data-time-part="minute"]','40','change')
  const reference={id:'00000000-0000-4000-8000-000000000001',site_id:1,survey_date:'2026-11-06',event_time:'15:40',station_id:'ST01',station_name:'測試氣溫站',air_temperature_c:0,observed_at:'2026-11-06T07:00:00Z',fetched_at:'2026-11-07T01:00:00Z'}
  f.requests[0].resolve({ok:true,json:async()=>({station_id:'ST01',air_temperature_c:0,reference})});await flush()
  assert.equal(f.run('payload().entry_metadata.air_temperature_source'),'cwa_codis')
  assert.equal(f.run('payload().entry_metadata.air_temperature_reference.id'),reference.id)
  f.run('render()')
  assert.equal(f.run('payload().entry_metadata.air_temperature_c'),0)
  assert.equal(f.run('payload().entry_metadata.air_temperature_reference.fetched_at'),reference.fetched_at)
  assert.match(f.w.document.querySelector('#air-source').textContent,/氣象署自動帶入.*測試氣溫站.*觀測.*取得/)
  f.input('[data-meta="airTemperature"]','24')
  assert.equal(f.run('payload().entry_metadata.air_temperature_source'),'manual')
  assert.equal(f.run('payload().entry_metadata.air_temperature_reference'),null)
 }finally{f.w.close()}
})
