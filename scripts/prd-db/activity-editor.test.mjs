import {test} from 'node:test'
import assert from 'node:assert/strict'
import {JSDOM} from 'jsdom'
import {activityFields,bindActivityFields,collectActivity} from '../../web/admin/activity-fields.js'
import {createPublicContent} from '../../web/admin/public-content.js'
import {activityRegistration,activityTypeLabel} from '../../web/site/activity-calendar.mjs'
const sites=[{id:1,name_zh:'野柳樣點',reef_location_id:7},{id:2,name_zh:'其他樣點',reef_location_id:8}]
const locations=[{id:7,name:'野柳'},{id:8,name:'其他地點'}]
const base={title:'測試',start_at:'2030-10-28T09:00:00+08:00',end_at:'2030-10-28T12:00:00+08:00',recruitment_type:'reef_check',reef_location_id:7,site_ids:[1],entry_enabled:true}
const setup=(data=base)=>{
 const dom=new JSDOM(`<main><form>${activityFields(data,sites,locations)}</form></main>`),form=dom.window.document.querySelector('form')
 bindActivityFields(form,sites)
 const change=(name,value,event='change')=>{form.elements[name].value=value;form.elements[name].dispatchEvent(new dom.window.Event(event,{bubbles:true}))}
 return {dom,form,change}
}
test('activity conditional fields and dependent locations omit irrelevant data',()=>{
 const {dom,form,change}=setup()
 try{
  assert.deepEqual([...form.elements.recruitment_type.options].map(o=>o.textContent),['珊瑚礁體檢','海洋講座','EcoDriver 增能'])
  assert.deepEqual([...form.elements.site_ids.options].map(o=>o.value),['1'])
  change('reef_location_id','8');assert.deepEqual([...form.elements.site_ids.options].map(o=>o.value),['2'])
  assert.throws(()=>collectActivity(form,sites,locations),/至少選擇/)
  form.elements.site_ids.value='2'
  const reef=collectActivity(form,sites,locations);assert.deepEqual(reef.site_ids,[2]);assert.equal(reef.location,'其他地點')
  for(const kind of ['ocean_lecture','ecodiver']){
   change('recruitment_type',kind);form.elements.location.value='自填地點'
   assert.equal(form.querySelector('[data-reef-entry]').hidden,true)
   assert.equal(form.elements.site_ids.disabled,true)
   const d=collectActivity(form,sites,locations)
   assert.equal(d.location,'自填地點');assert.equal(d.entry_enabled,false);assert.deepEqual(d.site_ids,[]);assert.equal(d.reef_location_id,undefined);assert.equal(d.expires_at,undefined)
  }
  change('recruitment_type','reef_check');assert.equal(form.elements.site_ids.disabled,false)
 }finally{dom.window.close()}
})
test('split date/time validation, Taiwan expiry default and explicit override persist',()=>{
 const {dom,form,change}=setup()
 try{
  assert.equal(form.elements.start_at_date.type,'date');assert.equal(form.elements.start_at_time.type,'text')
  assert.equal(form.elements.expires_at_time.value,'22:00')
  change('end_at_date','2030-10-29','input');assert.equal(form.elements.expires_at_date.value,'2030-10-29')
  change('expires_at_time','21:15','input');change('end_at_date','2030-10-30','input')
  assert.equal(form.elements.expires_at_date.value,'2030-10-29');assert.equal(form.elements.expires_at_time.value,'21:15')
  change('registration_deadline_date','2030-10-20');change('registration_deadline_time','9:30')
  let d=collectActivity(form,sites,locations)
  assert.equal(d.registration_deadline,'2030-10-20T09:30:00+08:00');assert.equal(d.expires_at,'2030-10-29T21:15:00+08:00')
  change('start_at_time','24:00');assert.throws(()=>collectActivity(form,sites,locations),/開始/)
  change('start_at_time','09:00');change('registration_deadline_time','');assert.throws(()=>collectActivity(form,sites,locations),/報名截止/)
 }finally{dom.window.close()}
})
test('activity opens full page, keeps draft defaults, removes obsolete controls, and retrieves code after a fresh session',async()=>{
 const dom=new JSDOM('<main></main><aside></aside>',{url:'https://example.invalid/admin/'})
 const previous={window:globalThis.window,document:globalThis.document,FormData:globalThis.FormData}
 Object.assign(globalThis,{window:dom.window,document:dom.window.document,FormData:dom.window.FormData})
 let app,options,saved={id:77,updated_at:'v1',publication_status:'draft',entry_config_id:5,entry_code:'RC-ABCDEFG234',data:base}
 const main=document.querySelector('main'),body=document.querySelector('aside'),tick=()=>new Promise(r=>setTimeout(r,0))
 const create=()=>createPublicContent({notify(){},drawer:{open(o){options=o;body.innerHTML=o.html;o.bind(body)},close(){}},apiFetch:async path=>path==='/admin/sites'?sites:path==='/admin/reef-locations'?locations:[saved]})
 try{
  app=create();app.render(main,'activity');await tick()
  assert.match(main.querySelector('[data-pc=new]').textContent,/新增活動/)
  main.querySelector('[data-pc=new]').click();await tick()
  assert.equal(options.fullPage,true);assert.equal(options.title,'新增活動');assert.equal(body.querySelector('[type=submit]').textContent,'儲存')
  assert.equal(body.querySelector('[name=publication_status]:checked').value,'draft')
  assert.equal(body.querySelector('[name=status]'),null);assert.equal(body.querySelector('[name=sort_order]'),null)
  app.reset();app=create();app.render(main,'activity');await tick()
  main.querySelector('[data-edit="77"]').click();await tick()
  assert.equal(body.querySelector('output').textContent,saved.entry_code)
  assert.match(body.textContent,/重發代碼/);assert.match(body.textContent,/停用填寫/)
 }finally{app?.reset();Object.assign(globalThis,previous);dom.window.close()}
})
test('public calendar registration respects deadline for all three activity types',()=>{
 for(const kind of ['reef_check','ocean_lecture','ecodiver']){
  const d={...base,recruitment_type:kind,registration_deadline:'2030-10-20T22:00:00+08:00',registration_url:'https://example.org/register'}
  assert.equal(activityRegistration(d,Date.parse('2030-10-20T21:59:59+08:00')).open,true)
  assert.equal(activityRegistration(d,Date.parse(d.registration_deadline)).open,false)
  assert.equal(activityTypeLabel(kind)==='活動',false)
 }
})
