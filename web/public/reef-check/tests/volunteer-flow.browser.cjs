// Optional local acceptance: node tests/volunteer-flow.browser.cjs (Playwright + Chrome).
// Every request, including the simulated two-device service, is fulfilled in memory.
const fs=require('node:fs');
const path=require('node:path');
const vm=require('node:vm');
const assert=require('node:assert/strict');
const photoId=n=>'00000000-0000-4000-8000-'+String(n).padStart(12,'0');
const web=path.resolve(__dirname,'../../..');
const window={};
vm.runInNewContext(fs.readFileSync(path.join(__dirname,'../catalog.js'),'utf8'),{window});
const C=window.REEF;
const entry_board=process.env.REEF_TEST_BOARD?JSON.parse(fs.readFileSync(process.env.REEF_TEST_BOARD,'utf8')):{format:'reefcheck-web-v5',version:'test-5',
  taxa:['fish','invert','rare'].flatMap(group=>C[group].map(([name_en,name_zh,size_class],i)=>({
    taxon_group:group,name_en,name_zh,size_class,entry_row_id:String(i),is_active:true
  }))),
  impacts:C.impact.map(([name_en,name_zh,value_type,impact_group],i)=>({
    name_en,name_zh,value_type,impact_group,entry_row_id:String(i),is_active:true
  }))};
const url='http://reef.invalid/public/reef-check/';
const events=[],posts=[],errors=[],calls=[];
let failure='',photos=0;
async function route(request){
  const req=request.request(),u=new URL(req.url()),name=u.pathname.split('/').at(-1);
  if(u.origin!=='http://reef.invalid')return request.abort();
  if(!u.pathname.startsWith('/api/')){
    const asset=path.resolve(web,'.'+u.pathname+(name?'':'index.html'));
    if(!asset.startsWith(web+path.sep)||!fs.existsSync(asset))return request.abort();
    return request.fulfill({path:asset});
  }
  calls.push(name);
  const ok=json=>request.fulfill({json});
  switch(name){
    case 'session': return ok({});
    case 'entry-sites':return ok([{name_zh:'測試站',name_en:'Test',site_code:'T1',id:8,is_active:true,latitude:24,longitude:121,county:'測試縣',site_defaults:{orientation:'E-W'}}]);
    case 'config':assert.equal(u.searchParams.get('format'),'reefcheck-web-v5');return ok({entry_board});
    case 'verify':
    case 'events':
      if(name==='events'&&posts.length===2)return request.abort();
      assert.deepEqual(req.postDataJSON(),{code:'LOCAL'});
      return ok({name:'測試活動',activity_id:4,start_date:'2026-12-26',end_date:'2026-12-26',site_ids:[8],events});
    case 'entry-environment':return ok({air_temperature_c:null});
    case 'handboard-photos':return ok({id:photoId(++photos),method:['line','belt_fish','belt_invert'][photos-1]});
    case 'surveys':{
      const data=req.postDataJSON();
      if(failure==='network')return request.abort();
      if(failure==='version')return request.fulfill({status:400,json:{error:'請使用最新版填報頁並驗證活動代碼'}});
      if(failure==='mud')return request.fulfill({status:400,json:{error:'validation error: 無效底質 canonical code "SI(HC-A)"'}});
      if(failure==='unknown')return request.fulfill({status:400,json:{error:'validation error: 珊瑚點缺少白化核對'}});
      if(failure==='validation')return request.fulfill({status:422,json:{error:'測試欄位錯誤'}});
      if(failure==='receipt')return ok({});
      posts.push(data);
      if(posts.length===1)events.push({...data.event,event_db_id:66,entry_metadata:data.entry_metadata,
        water_temp_c:27,visibility_min_m:6,visibility_max_m:6,submitted_methods:[],methods:{}});
      const event=events[0],t=data.transects[0];
      event.submitted_methods.push(t.method);
      event.methods[t.method]={submitted:true,team_leaders:[t.team_leader],team_scientists:[t.team_scientist],recorders:t.recorders};
      event.remaining_methods=['line','belt_fish','belt_invert'].filter(m=>!event.submitted_methods.includes(m));
      event.can_continue=event.remaining_methods.length>0;
      return request.fulfill({status:201,json:{status:'saved',receipt_id:'test-'+posts.length,saved_at:'2026-12-26T03:00:00Z',id:66}});
    }
    default:return request.abort();
  }
}
async function run(){
 const {chromium}=require('playwright');
 const browser=await chromium.launch({channel:'chrome',headless:true});
 try{
  const device=async (ua,width,height)=>{
    const page=await browser.newPage({userAgent:ua,viewport:{width,height},hasTouch:true});
    page.setDefaultTimeout(3500);
    page.on('pageerror',e=>{errors.push(e.message);console.error('Page:',e.message)});
    await page.route('**/*',route);await page.goto(url,{waitUntil:'domcontentloaded'});
    return page;
  };
  const phone=await device('Mozilla/5.0 (iPhone; Mobile)',844,390);
  assert.equal(await phone.locator('h1').innerText(),'請使用電腦／平板開啟');
  assert.equal(await phone.locator('input,button').count(),0);assert.deepEqual(calls,[]);
  const tablet=async()=>{
    const p=await device('Mozilla/5.0 (iPad; CPU OS 17_0 like Mac OS X)',820,1180);
    await p.locator('.activity-panel').waitFor();
    await p.locator('.callout.warning').waitFor({state:'hidden'});
    await p.fill('[data-activity-code]','LOCAL');
    await p.click('[data-action="verify-activity"]');
    await p.getByText('這次要填哪一支氣瓶？').waitFor().catch(async e=>{console.log(calls,await p.locator('main').innerText());throw e});
    return p;
  };
  const upload=async(p,method)=>{
    const img=await p.locator('h1').first().screenshot();
    await p.locator('[data-method="'+method+'"]').setInputFiles({name:'test.png',mimeType:'image/png',buffer:img});
    await p.locator('[data-action="remove-photo"]').waitFor();
  };
  const next='[data-action="step"][data-step="1"].primary';
  const a=await tablet();
  await a.locator('.method-card').first().click();
  await a.click(next);
  assert.equal(await a.inputValue('[data-meta="latitude"]'),'');
  assert.equal(await a.inputValue('[data-site-field="orientation"]'),'E-W');
  await a.getByText('測試縣',{exact:true}).waitFor();
  await a.selectOption('[data-site-field="orientation"]','N-S');
  const times=await a.locator('.time-control').evaluateAll(nodes=>nodes.map(n=>n.offsetTop));
  assert.equal(times[0],times[1]);
  assert.equal(await a.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true);
  for(const [key,value] of Object.entries({'start-hour':'9','start-minute':'30','end-hour':'11','end-minute':'0',
    'recorder-line':'甲',leader:'乙',scientist:'丙',temperature:'27',visibility:'6'}))await a.fill('[name="'+key+'"]',value);
  await a.locator('.depth-tag').first().click();
  await a.selectOption('[data-meta="weather"]','Raining');
  await a.check('[name="storm"][value="Yes"]');
  await a.fill('[data-meta="lastStorm"]','去年 August');
  await a.check('[name="coral-morphology"][value="classified"]');
  await upload(a,'line');
  await a.click('button[type="submit"]');
  await a.locator('[data-cell="line"]').first().waitFor();
  await a.evaluate(()=>{
    for(let i=0;i<32;i++){
      const inputs=[...document.querySelectorAll('[data-cell="line"]')];
      if(inputs.length!==5||Number(inputs[0].dataset.order)!==5*i)throw Error('wrong group '+i);
      inputs.forEach((input,j)=>{
        input.value=i===0?['9a','92','b','2','0'][j]:'6';
        input.dispatchEvent(new Event('input',{bubbles:true}));
        input.dispatchEvent(new Event('change',{bubbles:true}));
      });
      if(!inputs[0].isConnected)throw Error('advanced without confirmation');
      if(i<31)document.querySelector('.zoom-nav .primary').click();
    }
  });
  await a.click('[data-action="review-line-numbers"]');
  await a.click('[data-action="confirm-line-numbers"]');
  await a.click('[data-action="toggle-bleach-point"][data-key="0"]');
  await a.click('[data-action="toggle-disease"][data-key="0.5"]');
  await a.click('[data-action="toggle-unknown"][data-key="1"]');
  await a.click('[data-action="confirm-line-bleaching"]');
  await a.click('[data-action="next-sheet"]');
  assert.equal(await a.locator('.health-controls').count(),0);
  assert.equal(await a.locator('[data-review-key]').count(),160);
  const submit=async p=>{await p.check('#acknowledge');await p.click('[data-action="complete"]')};
  failure='version';await submit(a);
  await a.locator('#review-issues').getByText(/尚未接受新版記錄板/).waitFor();
  failure='mud';await submit(a);
  await a.locator('#review-issues').getByText(/未接受泥下硬珊瑚型態/).waitFor();
  failure='unknown';await submit(a);
  await a.locator('#review-issues').getByText(/未接受「白化未知」/).waitFor();
  failure='validation';await submit(a);
  await a.locator('#review-issues').getByText('測試欄位錯誤',{exact:true}).waitFor();
  failure='network';await submit(a);
  await a.getByText(/網路連線失敗/).first().waitFor();
  failure='receipt';await a.click('[data-action="complete"]');
  await a.getByText(/沒有收到有效/).first().waitFor();
  failure='';await a.click('[data-action="complete"]');
  await a.getByText('test-1',{exact:true}).waitFor();
  assert.equal(posts[0].substrate_points.length,160);
  assert.equal(posts[0].format,'reefcheck-web-v5');
  assert.equal(posts[0].substrate_points[0].raw_input_code,'9a');
  assert.equal(posts[0].substrate_points[0].substrate_code,'SI(HC-a)');
  assert.equal(posts[0].substrate_points[0].health_status,'bleached');
  assert.equal(posts[0].substrate_points[0].health_reviewed,true);
  assert.equal(posts[0].substrate_points[1].disease_status,true);
  assert.equal(posts[0].substrate_points[2].health_status,null);
  assert.equal(posts[0].entry_metadata.last_storm,'去年 August');
  assert.equal(posts[0].entry_metadata.destructive_storm,true);
  assert.equal(posts[0].entry_metadata.site_snapshot.orientation,'N-S');
  await a.locator('[data-action="select-cylinder"]').waitFor();
  assert.equal(calls.filter(n=>n==='events').length,1);
  assert.equal(posts[0].substrate_points[2].health_reviewed,true);
  assert.equal(posts[0].substrate_points[2].is_bleached,null);
  assert.equal(posts[0].entry_metadata.end_time,'11:00');
  await a.click('[data-action="select-cylinder"]');
  assert.ok(await a.locator('[name="method"][value="line"]').isDisabled());
  assert.equal(await a.locator('[data-action="remove-photo"]').count(),0);
  const b=await tablet();
  await b.click('[data-action="select-cylinder"]');
  assert.ok(await b.locator('[name="method"][value="line"]').isDisabled());
  await b.locator('.method-card').last().click();
  await b.click(next);
  assert.equal(await b.inputValue('[name="scientist"]'),'丙');
  assert.equal(await b.locator('[data-action="remove-photo"]').count(),0);
  await b.fill('[name="start-minute"]','45');await b.fill('[name="recorder-fish"]','丁');
  await b.getByText(/潛在衝突/).waitFor();
  await b.fill('[name="start-minute"]','30');
  await b.getByText(/魚類是否分體長紀錄/).waitFor();
  assert.equal(await b.isChecked('[name="fish-length-mode"][value="combined"]'),true);
  const hasTotal=entry_board.taxa.some(r=>r.name_en==='Parrotfish'&&!r.size_class);
  assert.equal(await b.isVisible('#fish-mode-notice'),!hasTotal);
  await b.check('[name="fish-length-mode"][value="split"]');
  assert.equal(await b.isVisible('#fish-mode-notice'),false);
  await upload(b,'belt_fish');
  await b.click('button[type="submit"]');
  await b.fill('[data-key="14:1"]','4');
  await b.click('[data-action="zero"]');await b.click('[data-action="confirm-zero"]');
  await b.click('[data-action="next-sheet"]');
  await submit(b);
  await b.getByText('test-2',{exact:true}).waitFor();
  await b.getByText(/投稿已儲存。氣瓶清單更新失敗/).waitFor();
  assert.equal(await b.locator('[data-action="complete"]').count(),0);
  assert.equal(posts[1].event_db_id,66);
  assert.ok(!('site_snapshot' in posts[1].entry_metadata));
  assert.deepEqual(posts[1].transects.map(t=>t.method),['belt_fish']);
  assert.deepEqual(posts[1].substrate_points,[]);
  assert.deepEqual(posts[1].handboard_photos,[{id:photoId(2),method:'belt_fish'}]);
  assert.equal(posts[1].belt_observations.find(r=>r.taxon_local_row_id==='14').count,4);
  // Third volunteer completes only the remaining method, with a distinct board.
  const c=await tablet();
  await c.click('[data-action="select-cylinder"]');
  await c.click(next);
  await c.fill('[name="recorder-invert"]','戊');
  await c.click('button[type="submit"]');
  await c.fill('[data-key="14:1"]','3');
  for(const k of ['invert','rare']){
    await c.click('[data-action="zero"][data-sheet="'+k+'"]');
    await c.click('[data-action="confirm-zero"]');
    await c.click('[data-action="next-sheet"]');
  }
  await c.locator('[data-cell="impact"][data-type="count"]').evaluateAll(cells=>cells.forEach(input=>{
    input.value=input.dataset.key==='2:1'?'1':'0';
    input.dispatchEvent(new Event('input',{bubbles:true}));
  }));
  await c.click('[data-action="next-sheet"]');
  await c.getByText('請上傳無脊椎動物原始記錄板照片。').click();
  await upload(c,'belt_invert');
  await c.click('.step[data-step="3"]');
  await c.fill('[data-state="otherDamageNote"]','本機測試原因');
  await submit(c);
  await c.getByText('test-3',{exact:true}).waitFor();
  assert.equal(posts[2].event_db_id,66);
  assert.equal(posts[2].belt_observations.find(r=>r.taxon_name_en__lookup==='Echinothrix').count,3);
  assert.equal(posts[2].impact_observations.filter(r=>r.raw_value===null).length,16);
  assert.ok(posts[2].impact_observations.every(r=>r.source_unit===r.impact_value_type));
  assert.equal(posts[2].missing_reason,'科導未評估');
  assert.equal(posts[2].other_damage_note,'本機測試原因');
  assert.deepEqual(posts.map(p=>p.transects[0].recorders),[['甲'],['丁'],['戊']]);
  assert.deepEqual(posts.map(p=>p.handboard_photos[0].id),[1,2,3].map(photoId));
  const full=await tablet();
  await full.getByText('已全部提交').waitFor();
  assert.equal(await full.locator('[data-action="select-cylinder"]').count(),0);
  assert.equal(calls.filter(n=>n==='events').length,3);
  assert.deepEqual(errors,[]);
  console.log('PASS: phone blocked before API; iPad 820px; 32 manual groups; 400 (version/mud/unknown), 422, network, invalid receipt; A line, B fish, C invert/rare/impact, own photos, original numbers and receipts (mock service only).');
 }finally{await browser.close()}
}
if(!process.env.NODE_TEST_CONTEXT)run().catch(e=>{console.error(e);process.exitCode=1});
