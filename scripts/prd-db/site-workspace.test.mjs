import { test } from "node:test"
import assert from "node:assert/strict"
import { JSDOM } from "jsdom"
import { openSiteWorkspace, affectedSiteIDs, parseOptionalList } from "../../web/admin/site-workspace.js"

test("site areas save independently and unsaved changes retain leave guard", async () => {
  const dom = new JSDOM("<main></main>", { url: "https://admin.example.invalid" })
  const savedGlobals = { window: globalThis.window, document: globalThis.document, FormData: globalThis.FormData }
  globalThis.window = dom.window
  globalThis.document = dom.window.document
  globalThis.FormData = dom.window.FormData
  const writes = []
  let guard
  const sites = [{ id: 1, name_zh: "A", reef_location_id: 1, reef_location_ids:[1], site_code: "TEST-A", is_active: true, cwa_station_source: "manual", cwa_station_id: "X" }]
  const display = {
    site_id: 1,
    effective_settings: [{ chart_key: "taxa_density", source: "default", is_visible: true }],
    chart_options: {taxa_density: {years:[2018,2025],depths:[5,10],taxa:[{value:'3',label:'蝶魚'}]}},
    groups: [],
    report_links: [],
  }
  const apiFetch = async (path, opts) => {
    if (opts?.method) {
      writes.push({ path, body: opts.body })
      return path.endsWith("/charts") ? { ...opts.body, id: 10, version: "next" } : { ...sites[0], ...opts.body }
    }
    if (path === "/admin/reef-locations") return [{id:1,name:"地點 A"}]
    if (path === "/admin/reef-locations/1/display") return {location:{id:1,name:"地點 A"},sites,charts:[{chart_key:"fish_density",title:"指標性魚類族群密度",unit_label:"隻／100 m²",is_visible:true,version:"",indicators:[{key:"butterfly",name:"蝶魚"}]}]}
    if (path === "/admin/sites") return sites
    if (path.endsWith("/display")) return display
    if (path.includes("sync-status")) return {}
    return []
  }
  const body = dom.window.document.querySelector("main")
  try {
    await openSiteWorkspace({
      siteID: 1,
      apiFetch,
      drawer: {
        open(o) {
          guard = o.guard
          body.innerHTML = o.html
          o.bind(body)
        },
      },
    })
    await new Promise(resolve=>setTimeout(resolve,0))
    const basic = body.querySelector('[data-form="basic"]'),
      content = body.querySelector('[data-form="content"]'),
      chart = body.querySelector('[data-location-chart="fish_density"]')
    const change = (form, key, value) => {
      const el = form.elements.namedItem(key)
      el.value = value
      el.dispatchEvent(new dom.window.Event("input", { bubbles: true }))
    }
    change(content, "summary", "unsaved public description")
    change(chart, "is_visible", "false")
    assert.equal(basic.elements.site_code.value,"TEST-A")
    change(basic, "site_code", "TEST-B")
    change(basic, "name_zh", "Renamed A")
    window.confirm = () => false
    assert.equal(guard(), false)
    await basic.onsubmit({ preventDefault() {} })
    assert.equal(writes.length, 1)
    assert.equal(writes[0].path, "/admin/sites/1")
    assert.equal(writes[0].body.name_zh, "Renamed A")
    assert.equal(writes[0].body.site_code,"TEST-B")
    assert.equal("cwa_station_id" in writes[0].body, false)
    assert.equal(content.elements.summary.value, "unsaved public description")
    assert.equal(chart.elements.is_visible.value, "false")
    assert.equal(body.querySelector("#sw-add-group"),null)
    assert.equal(basic.querySelector('[name="reef_location_ids"]:checked').value,"1")
    assert.equal(guard(), false)
    await chart.onsubmit({ preventDefault() {} })
    assert.equal(writes.length, 2)
    assert.equal(writes[1].body.is_visible, false)
    assert.equal(writes[1].path,"/admin/reef-locations/1/charts")
    assert.equal(guard(), false)
    window.confirm = () => true
    assert.equal(guard(), true)

  } finally {
    Object.assign(globalThis, savedGlobals)
    dom.window.close()
  }
})
test("shared changes include removed sites and nullable versus empty overrides", () => {
  assert.deepEqual(affectedSiteIDs([{ site_id: 1 }, { site_id: 2 }], [{ site_id: 1 }, { site_id: 3 }]), [1, 2, 3])
  assert.equal(parseOptionalList(""), null)
  assert.deepEqual(parseOptionalList("[]"), [])
  assert.deepEqual(parseOptionalList("2,3", true), [2, 3])
})

test('site report area only links existing articles and hides or unlinks for this site',async()=>{
 const dom=new JSDOM('<main></main>',{url:'https://example.invalid/admin/'})
 const old={window:globalThis.window,document:globalThis.document,FormData:globalThis.FormData}
 Object.assign(globalThis,{window:dom.window,document:dom.window.document,FormData:dom.window.FormData})
 const body=document.querySelector('main'),writes=[]
 const article={id:7,kind:'article',publication_status:'published',data:{title:'共用調查報告',category:'observation_report',survey_date:'2026-10-28'}}
 let links=[]
 const apiFetch=async(path,opts)=>{
  if(opts?.method){
   writes.push({path,...opts})
   assert.equal(path,'/admin/sites/1/reports');assert.equal(opts.method,'PATCH')
   links=opts.body.remove?[]:[{...opts.body,site_id:1,version:'v1'}];return {}
  }
  if(path==='/admin/sites')return [{id:1,name_zh:'本站',is_active:true},{id:2,name_zh:'另一站'}]
  if(path.endsWith('/display'))return {effective_settings:[],report_links:links,groups:[]}
  if(path==='/admin/public-content/article')return [article]
  if(path.includes('sync-status'))return {}
  return []
 }
 try{
  await openSiteWorkspace({siteID:1,apiFetch,drawer:{open(o){body.innerHTML=o.html;o.bind(body)}}})
  assert.equal(body.querySelector('[name="kind"] option[value="article"]'),null)
  assert.equal(body.querySelector('[data-form="content"] [name="external_url"]'),null)
  assert.match(body.textContent,/僅關聯既有調查報告/)
  body.querySelector('[name="report_article"]').value='7'
  await body.querySelector('#sw-add-report').onclick()
  assert.equal(writes.length,1);assert.equal(writes[0].body.article_id,7)
  assert.match(body.querySelector('#sw-reports').textContent,/調查日期：2026-10-28/)
  await body.querySelector('#sw-reports').onclick({target:body.querySelector('[data-report-toggle]')})
  assert.equal(writes[1].body.is_visible,false)
  assert.ok(body.querySelector('[data-report-toggle]').textContent.includes('在本站顯示'))
  await body.querySelector('#sw-reports').onclick({target:body.querySelector('[data-report-remove]')})
  assert.equal(writes[2].body.remove,true)
  assert.equal(body.querySelector('[data-report-remove]'),null)
  assert.equal(article.publication_status,'published')
 }finally{Object.assign(globalThis,old);dom.window.close()}
})
