import test from 'node:test'
import assert from 'node:assert/strict'
import {JSDOM} from 'jsdom'
import {mountEventMerge} from '../../web/admin/event-merge.js'
const fixture = () => ({event:{id:4,site_name:'測試樣點',survey_date:'2026-12-19',event_time:'09:00',depth_m:5,review_status:'pending'},version:'v1',submissions:[{id:1,recorder_names:['甲<script>'],created_at:'今天'},{id:2,recorder_names:['乙'],created_at:'今天'}],fields:[{path:'/belt_observations/["fish","Snapper","",1]/count',conflict:true,choices:[{submission_id:1,value:0},{submission_id:2,value:3}]},{path:'/entry_metadata/latitude',conflict:false,choices:[{submission_id:1,value:25}]}]})
async function setup(review=fixture(),fail=false){const dom=new JSDOM('<main></main>');let posted=null,changed=0;const api=async(p,o)=>{if(!o)return review;posted={path:p,...o};if(fail)throw Error('資料已更新，請重新載入');return {status:'ok'}};const root=dom.window.document.querySelector('main');await mountEventMerge(root,4,api,async()=>{changed++});return{dom,root,posted:()=>posted,changed:()=>changed}}
test('merge UI presents every source, safely escapes names, and sends selected conflict values with version',async()=>{const f=await setup();try{assert.ok(f.root.textContent.includes('甲<script>'));assert.equal(f.root.querySelector('script'),null);const choice=f.root.querySelector('[data-choice]');assert.equal(choice.required,true);choice.value='1';await f.root.querySelector('form').onsubmit({preventDefault(){}});assert.equal(f.posted().path,'/admin/reef-check-data/events/4/merge');assert.deepEqual(f.posted().body,{version:'v1',resolutions:{'/belt_observations/["fish","Snapper","",1]/count':3}});assert.equal(f.changed(),1)}finally{f.dom.window.close()}})
test('manual numeric correction preserves zero; invalid numeric input is not posted',async()=>{const f=await setup();try{const choice=f.root.querySelector('[data-choice]');choice.value='custom';choice.onchange();const input=f.root.querySelector('[data-custom]');assert.equal(input.hidden,false);input.value='no-number';await f.root.querySelector('form').onsubmit({preventDefault(){}});assert.equal(f.posted(),null);assert.equal(f.root.querySelector('[data-merge-error]').hidden,false);input.value='0';await f.root.querySelector('form').onsubmit({preventDefault(){}});assert.equal(Object.values(f.posted().body.resolutions)[0],0)}finally{f.dom.window.close()}})
test('merger cannot use confirmation control; another admin can confirm the loaded version',async()=>{for(const allowed of [false,true]){const r=fixture();r.event.review_status='merged';r.can_confirm=allowed;const f=await setup(r);try{assert.equal(f.root.querySelector('[data-confirm-merge]').disabled,!allowed);if(allowed){await f.root.querySelector('[data-confirm-merge]').onclick();assert.equal(f.posted().path,'/admin/reef-check-data/events/4/confirm');assert.deepEqual(f.posted().body,{version:'v1'})}}finally{f.dom.window.close()}}})
test('stale review errors keep resolutions and preserve confirmation permission',async()=>{const r=fixture();r.event.review_status='merged';r.can_confirm=false;const f=await setup(r,true);try{f.root.querySelector('[data-choice]').value='0';await f.root.querySelector('form').onsubmit({preventDefault(){}});assert.equal(f.root.querySelector('[data-choice]').value,'0');assert.equal(f.root.querySelector('[data-confirm-merge]').disabled,true);assert.match(f.root.querySelector('[data-merge-error]').textContent,/重新載入/)}finally{f.dom.window.close()}})

test('diff source buttons preview and submit zero or missing values without coercion',async()=>{
 const review=fixture();review.fields[0].choices[1].value=null
 const f=await setup(review)
 try {
  const buttons=f.root.querySelectorAll('[data-pick]')
  buttons[0].click()
  assert.equal(buttons[0].getAttribute('aria-pressed'),'true')
  assert.equal(f.root.querySelector('[data-result]').textContent,'0')
  assert.match(f.root.querySelector('[data-resolution-progress]').textContent,/1 \/ 1/)
  assert.ok(buttons[1].closest('article').classList.contains('is-excluded'))
  buttons[1].click()
  assert.equal(buttons[0].getAttribute('aria-pressed'),'false')
  assert.equal(f.root.querySelector('[data-result]').textContent,'未記錄')
  await f.root.querySelector('form').onsubmit({preventDefault(){}})
  assert.equal(Object.values(f.posted().body.resolutions)[0],null)
 }finally{f.dom.window.close()}
})

test('diff does not submit unresolved fields and restores previous manual resolutions',async()=>{
 const f=await setup()
 try{await f.root.querySelector('form').onsubmit({preventDefault(){}});assert.equal(f.posted(),null);assert.equal(f.root.querySelector('[data-merge-error]').hidden,false)}finally{f.dom.window.close()}
 const review=fixture();review.event.review_status='merged';review.history=[{action:'merge',resolutions:{[review.fields[0].path]:8}}]
 const restored=await setup(review)
 try{assert.equal(restored.root.querySelector('[data-choice]').value,'custom');assert.equal(restored.root.querySelector('[data-custom]').value,'8');assert.equal(restored.root.querySelector('[data-result]').textContent,'8');const input=restored.root.querySelector('[data-custom]');input.value='0';input.oninput();assert.equal(restored.root.querySelector('[data-result]').textContent,'0')}finally{restored.dom.window.close()}
})

test('reviewed corrections retain review wording and source images and change history are readable',async()=>{
 const r=fixture();r.event.review_status='confirmed';r.merger_name='第一位';r.confirmer_name='第二位';r.history=[{action:'edit',actor_name:'編輯者',created_at:'2026-12-15',result:{entry_metadata:{latitude:22.4}},submission_ids:[3]}]
 r.submissions[0].payload={handboard_photos:[{id:'00000000-0000-4000-8000-000000000001',method:'line'}]}
 const f=await setup(r);try{
  assert.match(f.root.textContent,/兩位核對完成/);assert.match(f.root.textContent,/儲存修改（保留核對紀錄）/)
  assert.equal(f.root.querySelector('[data-confirm-merge]'),null);assert.match(f.root.textContent,/修改草稿 · 編輯者/)
  assert.equal(f.root.querySelector('.handboard-photos figure').dataset.handboardPhoto,'00000000-0000-4000-8000-000000000001');assert.equal(f.root.querySelector('.handboard-photos img').getAttribute('src'),null)
 }finally{f.dom.window.close()}
})
