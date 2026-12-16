import {test} from 'node:test'
import assert from 'node:assert/strict'
import {JSDOM} from 'jsdom'
import {annualChartMarkup,openLocationPanel} from '../../web/site/location-charts.mjs'
import {mountLocationCharts} from '../../web/admin/location-workspace.js'
const chart={chart_key:'fish_density',title:'指標性魚類族群密度',unit:'individuals_per_100m2',unit_label:'隻／100 m²',period:'annual',render_type:'bar',is_visible:true,version:'v1',indicators:[{key:'butterfly',name:'蝶魚'},{key:'moray',name:'裸胸鯙'}],series:[]}
const row=(id,value)=>({site_id:id,site_name:`樣點 ${id}`,event_id:`event-${id}`,survey_date:'2025-10-28',event_time:'09:00',depth_m:id===1?5:10,key:'butterfly',name:'蝶魚',value,sd:1,se:.5,n:4,missing_reason:''})
test('annual charts keep fixed category order and independent samples, retain zero and missing',()=>{
 const dom=new JSDOM(annualChartMarkup({...chart,series:[row(1,0),row(2,2),{...row(1,null),key:'moray',name:'裸胸鯙',n:0,missing_reason:'無資料'}]}))
 const doc=dom.window.document
 assert.equal(doc.querySelectorAll('rect').length,2)
 assert.equal(doc.querySelectorAll('tbody tr').length,3)
 assert.ok(doc.querySelector('svg').textContent.indexOf('蝶魚')<doc.querySelector('svg').textContent.lastIndexOf('裸胸鯙'))
 assert.match(doc.querySelector('.location-chart-legend').textContent,/樣點 1.*5m.*樣點 2.*10m/)
 assert.match(doc.querySelector('tbody').textContent,/無資料/)
 assert.match(annualChartMarkup({...chart,series:[row(1,null)]}),/無資料/)
 dom.window.close()
})
test('morphology renders percentage stacks; no invented observations or unsafe labels',()=>{
 const c={...chart,title:'<img src=x>',render_type:'stacked_percent',unit:'percent',unit_label:'%',indicators:[{key:'A',name:'A 空隙型'},{key:'B',name:'B 葉片型'},{key:'C',name:'C 堅實型'}]}
 c.series=c.indicators.map((i,n)=>({...row(1,[20,30,50][n]),...i}))
 const dom=new JSDOM(annualChartMarkup(c));assert.equal(dom.window.document.querySelectorAll('rect').length,3);assert.equal(dom.window.document.querySelectorAll('img').length,0);assert.match(dom.window.document.querySelector('svg').textContent,/100/);dom.window.close()
})
test('location panel uses same annual/site filters for JSON and CSV; history stays independent',async()=>{
 const dom=new JSDOM('<aside></aside>'),panel=dom.window.document.querySelector('aside'),calls=[]
 const display={location:{id:7,name:'東西嶼坪'},years:[2025,2024],sites:[{id:1,name_zh:'東嶼坪東',site_code:'EIE'},{id:2,name_zh:'東嶼坪西',site_code:'EIW'}],charts:[{...chart,series:[row(1,1),row(2,2)]},{...chart,chart_key:'live_coral_history',period:'history',series:[row(1,1),{...row(1,2),event_id:'later',survey_date:'2025-11-01'}]}]}
 let history=[],compared=false
 await openLocationPanel({panel,site:{reef_location_id:7},siteContent:'<p>樣點調查報告</p><button data-add-compare>比較</button>',onCompare:()=>{compared=true},request:async url=>{calls.push(url);return display},historyMarkup:rows=>{history=rows;return '<p>歷年</p>'},isCurrent:()=>true})
 assert.equal(history.length,2)
 assert.match(panel.querySelector('[data-site-info]').textContent,/樣點調查報告/)
 panel.querySelector('[data-add-compare]').click();assert.equal(compared,true)
 const form=panel.querySelector('form');form.elements.year.value='2024';form.elements.site.value='2'
 form.dispatchEvent(new dom.window.Event('submit',{cancelable:true}));await new Promise(r=>setTimeout(r,0))
 assert.equal(calls.at(-1),'/api/public/reef-check/locations/7/series?year=2024&site_id=2')
 assert.equal(panel.querySelector('[data-csv]').getAttribute('href'),'/api/public/reef-check/locations/7/export.csv?year=2024&site_id=2')
 assert.match(panel.textContent,/無資料/)
 dom.window.close()
})
test('location chart editor persists visibility independently with version protection',async()=>{
 const dom=new JSDOM('<main></main>'),holder=dom.window.document.querySelector('main'),writes=[]
 const fetch=async(path,opts)=>{if(opts){writes.push({path,...opts});return {...opts.body,version:'v2'}}return {location:{name:'東西嶼坪'},sites:[{name_zh:'東嶼坪東'},{name_zh:'東嶼坪西'}],charts:[chart]}}
 const dirtiness=[]
 await mountLocationCharts(holder,7,fetch,(key,changed)=>dirtiness.push({key,changed}))
 const form=holder.querySelector('form');form.elements.is_visible.value='false'
 form.dispatchEvent(new dom.window.Event('change'));assert.equal(dirtiness.at(-1).changed,true)
 await form.onsubmit({preventDefault(){}})
 assert.equal(dirtiness.at(-1).changed,false)
 assert.equal(writes[0].path,'/admin/reef-locations/7/charts');assert.equal(writes[0].body.is_visible,false);assert.equal(writes[0].body.version,'v1')
 form.elements.is_visible.value='true';await form.onsubmit({preventDefault(){}});assert.equal(writes[1].body.version,'v2')
 await mountLocationCharts(holder,null,fetch);assert.match(holder.textContent,/尚未設定地點/);dom.window.close()
})
