import {airMetadata, airSourceText} from "../../public/reef-check/air-temperature.mjs"
import test from 'node:test'
import assert from 'node:assert/strict'
import {readFile} from 'node:fs/promises'
import vm from 'node:vm'
import { substrateDisplay } from '../substrate-display.mjs'

const source = await readFile(new URL('../reef-data.js', import.meta.url), 'utf8')
const tick = () => new Promise(resolve => setImmediate(resolve))

// Exercise the production click/change/submit handlers with the API's JSON contract.
class Element {
  constructor() { this.nodes = new Map(); this.handlers = {}; this.style = {}; this.value = ''; this.textContent = ''; this.isConnected = true }
  set innerHTML(html) {
    this.html = html
    this.nodes.clear()
    for (const match of html.matchAll(/<(input|select|small|button|form|p)\b([^>]*\bid="([^"]+)"[^>]*)>/g)) {
      const node = this.querySelector(`#${match[3]}`)
      node.value = match[2].match(/\bvalue="([^"]*)"/)?.[1] || ''
      node.disabled = /\bdisabled\b/.test(match[2])
      if (match[1] === 'select') {
        const body = html.slice(match.index + match[0].length).split('</select>')[0]
        node.options = [...body.matchAll(/value="([^"]*)"/g)].map(m => m[1])
        Object.defineProperty(node, 'value', {
          get() { return this.selected || '' },
          set(v) { this.selected = this.options.includes(v) ? v : '' },
        })
      }
    }
  }
  get innerHTML() { return this.html }
  querySelector(id) { if (!this.nodes.has(id)) this.nodes.set(id, new Element()); return this.nodes.get(id) }
  querySelectorAll() { return [] }
  get popoverTargetElement() { return this.querySelector('#rd-download-options') }
  addEventListener(type, fn) { this.handlers[type] = fn }
  remove() { this.isConnected = false }
}

async function setup({stations = [{id: '1106', name_zh: '龍洞', area_name: '東北部', station_type: '浮標'}], temperature = async path => new URLSearchParams(path.split("?")[1]).get("site_id")==="2"?{air_temperature_c:null,message:"未配對氣溫測站"}:{air_temperature_c:26.5,station_id:"C0R880",station_name:"後壁湖",message:"已取得氣溫，手動值優先"}} = {}) {
  const calls = []
  let overlay
  const panel = new Element()
  const context = vm.createContext({
    URLSearchParams, console, substrateDisplay, airMetadata, airSourceText,
    window: {addEventListener() {}},
    document: {createElement: () => new Element(), body: {appendChild(el) { overlay = el }}},
    FormData: class { constructor(form) { this.data = form.data } get(k) { return this.data[k] ?? null } getAll(k) { return this.data[k] || [] } },
  })
  vm.runInContext(source.replace(/^import .*$/gm, '').replace('export function createReefData', 'function createReefData'), context)
  const app = context.createReefData({onCount() {}, apiFetch: async (path, options) => {
    calls.push({path, options})
    if (path.endsWith('/stations')) { if (stations instanceof Error) throw stations; return stations }
    if (path.endsWith('/sites')) return [{id: 1, name_zh: '樣點 A', cwa_station_id: '1106'}, {id: 2, name_zh: '樣點 B'}, {id: 3, name_zh: '樣點 C', cwa_station_id: '1200'}]
    if (path.includes('/air-temperature?')) return temperature(path)
    if (options?.method === 'POST') return {event: {id: 9}}
    if (path.endsWith('/events/9')) return {event: {id: 9, event_time: '09:00'}, transects: []}
    return []
  }})
  await app.load()
  app.render(panel)
  await panel.querySelector('#rd-create-event').handlers.click()
  return {overlay, calls, panel, node: id => overlay.querySelector(`#${id}`)}
}

test('site-linked air temperature populates the separate field and submitted metadata',async()=>{
 const {overlay,node,calls,panel}=await setup()
 assert.match(panel.innerHTML,/href="\/admin\/#public_content:activity"/)
 assert.doesNotMatch(overlay.innerHTML,/查詢海溫|rd-station-override/)
 node('rd-create-site').value='1';node('rd-create-time').value='09:30';node('rd-create-site').handlers.change();await tick()
 assert.equal(node('rd-create-air-temp').value,'26.5');assert.equal(node('rd-create-water-temp').value,'')
 assert.equal(node('rd-create-station-display').value,'後壁湖 (C0R880)')
 assert.match(calls.find(c=>c.path.includes('/air-temperature?')).path,/site_id=1/)
 const form=node('rd-dialog-form');form.data={site_id:'1',survey_date:'2026-11-04',event_time:'09:30',depth_m:'5',methods:['line'],fish_size_mode:'split',air_temperature_c:'26.5',water_temp_c:'24',latitude:'22.3',longitude:'120.4'}
 await form.onsubmit({preventDefault(){}})
 const sent=calls.find(c=>c.options?.method==='POST').options.body
 assert.equal(sent.water_temp_c,24);assert.equal(sent.entry_metadata.air_temperature_c,26.5);assert.equal(sent.entry_metadata.latitude,22.3);assert.equal(sent.sea_temp_source,'manual');assert.equal(overlay.isConnected,false)
})
test('site change clears automatic air temperature; a manual value including zero survives',async()=>{
 const {node}=await setup();const change=async value=>{node('rd-create-site').value=value;node('rd-create-site').handlers.change();await tick()}
 await change('1');assert.equal(node('rd-create-air-temp').value,'26.5')
 await change('2');assert.equal(node('rd-create-air-temp').value,'');assert.equal(node('rd-create-station-display').value,'未配對氣溫測站')
 node('rd-create-air-temp').value='0';node('rd-create-air-temp').oninput();await change('1');assert.equal(node('rd-create-air-temp').value,'0')
})
test('late station response cannot overwrite the current site or manually entered air temperature',async()=>{
 const requests=[];const {node}=await setup({temperature:()=>new Promise(resolve=>requests.push(resolve))})
 node('rd-create-site').value='1';node('rd-create-site').handlers.change()
 node('rd-create-site').value='2';node('rd-create-site').handlers.change()
 requests[1]({station_id:null,air_temperature_c:null,message:'未配對氣溫測站'});await tick()
 requests[0]({station_id:'OLD',station_name:'舊站',air_temperature_c:28});await tick()
 assert.equal(node('rd-create-station-display').value,'未配對氣溫測站');assert.equal(node('rd-create-air-temp').value,'')
 node('rd-create-site').value='1';node('rd-create-site').handlers.change();node('rd-create-air-temp').value='29';node('rd-create-air-temp').oninput()
 requests[2]({station_id:'NEW',station_name:'新站',air_temperature_c:26});await tick();assert.equal(node('rd-create-air-temp').value,'29')
})
test('missing air temperature and request errors allow manual data entry',async()=>{
 for(const temperature of [async()=>({air_temperature_c:null,message:'當日沒有可用氣溫'}),async()=>{throw Error('來源暫停')}]){
  const {node,overlay}=await setup({temperature});node('rd-create-site').value='1';node('rd-create-site').handlers.change();await tick()
  assert.equal(node('rd-create-air-temp').value,'');assert.match(node('rd-cwa-temp-hint').textContent,/沒有可用氣溫|氣溫查詢失敗/);assert.match(overlay.innerHTML,/>建立場次</)
 }
})

const airRef={id:'3dc5f1bd-240c-453f-9d83-2c8fe60e1d19',site_id:1,survey_date:'2026-11-04',event_time:'09:30',station_id:'C0R880',station_name:'後壁湖',air_temperature_c:0,observed_at:'2026-11-04T09:00:00+08:00',fetched_at:'2026-11-05T10:00:00+08:00'}
test('automatic provenance survives submission and manual edits clear it',async()=>{
 for(const manual of [false,true]){
  const {node,calls}=await setup({temperature:async()=>({air_temperature_c:0,station_id:'C0R880',station_name:'後壁湖',reference:airRef})})
  node('rd-create-site').value='1';node('rd-create-time').value='09:30';node('rd-create-site').handlers.change();await tick()
  assert.equal(node('rd-create-air-temp').value,'0')
  assert.match(node('rd-cwa-temp-hint').textContent,/氣象署自動帶入.*後壁湖.*觀測.*取得/)
  if(manual){node('rd-create-air-temp').value='24';node('rd-create-air-temp').oninput()}
  const form=node('rd-dialog-form');form.data={site_id:'1',survey_date:'2026-11-04',event_time:'09:30',depth_m:'5',methods:['line'],fish_size_mode:'split',air_temperature_c:manual?'24':'0',water_temp_c:'',latitude:'',longitude:''}
  await form.onsubmit({preventDefault(){}})
  const metadata=calls.find(c=>c.options?.method==='POST').options.body.entry_metadata
  assert.equal(metadata.air_temperature_source,manual?'manual':'cwa_codis')
  assert.equal(metadata.air_temperature_reference,manual?null:airRef)
  assert.equal(metadata.air_temperature_c,manual?24:0)
 }
})
