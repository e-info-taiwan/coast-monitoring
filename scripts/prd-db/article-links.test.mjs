import {test} from 'node:test'
import assert from 'node:assert/strict'
import {JSDOM} from 'jsdom'
import {createPublicContent} from '../../web/admin/public-content.js'

test('article management lists reports with linked site names and category filters', async () => {
 const dom=new JSDOM('<main></main>');const panel=dom.window.document.querySelector('main')
 const app=createPublicContent({apiFetch:async path=>path==='/admin/sites'?[{id:1,name_zh:'合界'}]:[
  {id:1,publication_status:'published',related_site_ids:[1],data:{title:'調查報告',category:'observation_report'}},
  {id:2,publication_status:'draft',data:{title:'新消息',category:'news'}}],drawer:{open(){}},notify(){}})
 app.render(panel,'article');await new Promise(resolve=>setTimeout(resolve,0))
 assert.match(panel.textContent,/關聯樣點：合界/)
 panel.querySelector('[data-category="observation_report"]').click()
 assert.match(panel.querySelector('tbody').textContent,/調查報告/)
 assert.doesNotMatch(panel.querySelector('tbody').textContent,/新消息/)
 app.reset();dom.window.close()
})

test('article editor shows survey date and enforces 64 Unicode characters without truncating',async()=>{
 const dom=new JSDOM('<main></main><aside></aside>',{url:'https://example.invalid/admin/'})
 const old={window:globalThis.window,document:globalThis.document,FormData:globalThis.FormData}
 Object.assign(globalThis,{window:dom.window,document:dom.window.document,FormData:dom.window.FormData})
 const panel=document.querySelector('main'),body=document.querySelector('aside'),writes=[]
 const app=createPublicContent({notify(){},drawer:{close(){},open(o){body.innerHTML=o.html;o.bind(body)}},apiFetch:async(path,opts)=>{
  if(opts?.method){writes.push(opts.body);return {id:1,data:opts.body.data,publication_status:'draft'}}
  return []
 }})
 try{
  app.render(panel,'article');await new Promise(r=>setTimeout(r,0))
  panel.querySelector('[data-pc="new"]').click();await new Promise(r=>setTimeout(r,0))
  const form=body.querySelector('form')
  assert.doesNotMatch(body.textContent,/觀測報告/)
  assert.equal(form.elements.category.querySelector('[value="observation_report"]').textContent,'調查報告')
  form.elements.category.value='observation_report';form.elements.title.value='報告';form.elements.external_url.value='https://example.org/report'
  form.elements.date.value='2026-12-15';form.elements.survey_date.value='2026-10-28'
  const summary=form.elements.summary
  summary.value='🐠'.repeat(65);summary.dispatchEvent(new window.Event('input',{bubbles:true}))
  assert.match(body.querySelector('#pc-summary-count').textContent,/65／64/)
  assert.equal(summary.getAttribute('aria-invalid'),'true')
  await form.onsubmit({preventDefault(){}})
  assert.equal(writes.length,0);assert.match(form.querySelector('[role="alert"]').textContent,/最多 64 字/)
  assert.equal(Array.from(summary.value).length,65)
  summary.value='🐠'.repeat(64);summary.dispatchEvent(new window.Event('input',{bubbles:true}))
  assert.equal(summary.getAttribute('aria-invalid'),'false')
  await form.onsubmit({preventDefault(){}})
  assert.equal(writes.length,1)
  assert.equal(writes[0].data.survey_date,'2026-10-28');assert.equal(writes[0].data.date,'2026-12-15')
  assert.equal(writes[0].data.summary,'🐠'.repeat(64))
 }finally{app.reset();Object.assign(globalThis,old);dom.window.close()}
})
