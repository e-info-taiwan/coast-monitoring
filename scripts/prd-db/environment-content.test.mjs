import {test} from 'node:test'
import assert from 'node:assert/strict'
import {JSDOM} from 'jsdom'
import {createPublicContent} from '../../web/admin/public-content.js'

test('environment editor saves dates, source and multiple site/location selections',async()=>{
 const dom=new JSDOM('<main></main><aside></aside>',{url:'https://example.invalid/admin/'})
 const old={window:globalThis.window,document:globalThis.document,FormData:globalThis.FormData}
 Object.assign(globalThis,{window:dom.window,document:dom.window.document,FormData:dom.window.FormData})
 const main=document.querySelector('main'),body=document.querySelector('aside'),writes=[]
 const sites=[{id:1,name_zh:'樣點一'},{id:2,name_zh:'樣點二'}],locations=[{id:7,name:'地點一'},{id:8,name:'地點二'}]
 let saved
 const app=createPublicContent({notify(){},drawer:{open(o){body.innerHTML=o.html;o.bind(body)},close(){}},apiFetch:async(path,opts)=>{
  if(opts?.method){writes.push(opts.body);saved={...opts.body,id:99,updated_at:'v1'};return saved}
  if(path==='/admin/sites')return sites
  if(path==='/admin/reef-locations')return locations
  return saved?[saved]:[]
 }})
 const tick=()=>new Promise(r=>setTimeout(r,0))
 try{
  app.render(main,'annotation');await tick()
  main.querySelector('[data-pc=new]').click();await tick()
  const form=body.querySelector('form')
  for(const [name,value] of Object.entries({title:'驗收事件',summary:'純測試',date:'2026-12-29',end_date:'2026-12-30',event_type:'cold',source_url:'https://example.invalid/source'}))form.elements[name].value=value
  body.querySelectorAll('[name=site_ids],[name=location_ids]').forEach(el=>el.checked=true)
  form.dispatchEvent(new dom.window.Event('submit',{bubbles:true,cancelable:true}));await tick()
  assert.equal(writes.length,1)
  assert.deepEqual(writes[0].data.site_ids,[1,2]);assert.deepEqual(writes[0].data.location_ids,[7,8])
  assert.equal(writes[0].data.event_type,'cold');assert.equal(writes[0].data.date,'2026-12-29');assert.equal(writes[0].data.end_date,'2026-12-30');assert.equal(writes[0].data.summary,'純測試');assert.equal(writes[0].data.source_url,'https://example.invalid/source')
  assert.deepEqual([...body.querySelectorAll('[name=site_ids]:checked')].map(el=>Number(el.value)),[1,2])
  assert.deepEqual([...body.querySelectorAll('[name=location_ids]:checked')].map(el=>Number(el.value)),[7,8])
 }finally{app.reset();Object.assign(globalThis,old);dom.window.close()}
})
