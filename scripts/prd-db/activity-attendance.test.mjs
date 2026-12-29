import {test} from 'node:test'
import assert from 'node:assert/strict'
import {JSDOM} from 'jsdom'
import {createActivityAttendance,parseAttendanceCSV} from '../../web/admin/activity-attendance.js'
const tick=()=>new Promise(resolve=>setTimeout(resolve,0))
test('attendance CSV preserves quoted evidence and rejects an incomplete file',()=>{
 const rows=parseAttendanceCSV('\ufeff來源列,姓名,證號,活動名稱,日期,操作項目\r\n3,"林,測試",Taiwan-1,"潮境\n活動",2026-06-14,魚類\r\n')
 assert.equal(rows.length,1);assert.equal(rows[0].name_zh,'林,測試');assert.equal(rows[0].activity_name,'潮境\n活動')
 assert.throws(()=>parseAttendanceCSV('姓名,日期\n人,2026-01-01'),/欄位/)
 assert.throws(()=>parseAttendanceCSV('"unfinished'),/引號/)
})
test('review keeps same names in separate ID options and requires an explicit choice',async()=>{
 const dom=new JSDOM('<main></main>'),panel=dom.window.document.querySelector('main'),calls=[],notices=[]
 const data={people:[{id:1,name_zh:'同名',certificate:'Taiwan-1',is_active:true},{id:2,name_zh:'同名',certificate:'Taiwan-2',is_active:true}],activities:[{id:9,title:'潮境',start_date:'2026-06-14',end_date:'2026-06-14'}],attendance:[],audit:[],reviews:[{id:7,batch:'來源',source_url:'https://example.org/source',source:{key:'3',name_zh:'同名',certificate:'',date:'2026-06-14',activity_name:'潮境'},status:'pending',version:'version-1',reason:'同名待確認',match:{diver_id:0,activity_id:9,diver_candidates:[1,2],activity_candidates:[9],reason:'需確認身分'}}]}
 const app=createActivityAttendance({apiFetch:async(path,opts)=>{calls.push({path,opts});return opts?{saved:true}:data},notify:x=>notices.push(x)})
 try{
  app.render(panel);await tick();panel.querySelector('[data-review]').click()
  const form=panel.querySelector('[data-attendance-form]')
  assert.equal(form.elements.diver_id.value,'')
  assert.equal(form.elements.diver_id.options.length,3)
  assert.match(form.elements.diver_id.options[1].textContent,/#1.*Taiwan-1/)
  assert.match(form.elements.diver_id.options[2].textContent,/#2.*Taiwan-2/)
  form.elements.reason.value='已核對簽到表'
  form.dispatchEvent(new dom.window.SubmitEvent('submit',{bubbles:true,cancelable:true,submitter:form.querySelector('[value="link"]')}))
  await tick();assert.equal(calls.length,1);assert.match(notices.at(-1).message,/明確選擇/)
  form.elements.diver_id.value='2'
  form.dispatchEvent(new dom.window.SubmitEvent('submit',{bubbles:true,cancelable:true,submitter:form.querySelector('[value="link"]')}))
  await tick();assert.equal(calls[1].opts.body.diver_id,2);assert.equal(calls[1].opts.body.version,'version-1');assert.equal(calls[1].path,'/admin/activity-attendance/review/7')
 }finally{app.reset();dom.window.close()}
})
test('leaving attendance while data loads cannot overwrite another admin page',async()=>{
 const dom=new JSDOM('<main></main>'),panel=dom.window.document.querySelector('main');let resolve
 const app=createActivityAttendance({apiFetch:()=>new Promise(r=>resolve=r),notify(){}})
 app.render(panel);app.leave();panel.textContent='另一個頁面';resolve({people:[],activities:[],attendance:[],reviews:[],audit:[]});await tick();assert.equal(panel.textContent,'另一個頁面');app.reset();dom.window.close()
})
