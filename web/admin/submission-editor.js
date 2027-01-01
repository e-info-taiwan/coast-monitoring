import {airSourceText} from "../public/reef-check/air-temperature.mjs"
import {substrateDisplay} from "./substrate-display.mjs"
import {siteDefaultFields} from "./site-defaults.js"
const esc = value => String(value ?? "").replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))
const immutable = new Set(['air_temperature_source','air_temperature_reference','format','site_name_zh','site_name_en__lookup','site_id','survey_date','method','segment','position_m','substrate_layer','taxon_group','taxon_name_en__lookup','taxon_size_class__lookup','impact_group','impact_name_en__lookup','impact_value_type','substrate_code','is_bleached','source_unit','raw_input_code','bleaching_mode'])
const choices={health_status:[['','未核對'],['bleached','白化'],['not_bleached','無白化']],record_status:[['recorded','已記錄'],['not_recorded','未記錄（NA）']],fish_size_mode:[['','未指定'],['split','依體長分組'],['combined','合併體長']],fish_length_mode:[['','未指定'],['split','依體長分組'],['combined','合併體長']],coral_morphology:[['','未指定'],['general','不分類型態'],['classified','分類型態']]}
export function renderSubmissionEditor(host,review,source,pathLabel,apiFetch,onSaved){
 const fields=review.fields.filter(f=>f.choices.some(c=>c.submission_id===source.id))
 const editable=fields.filter(f=>!f.path.startsWith('/handboard_photos/')).filter(f=>{const key=f.path.split('/').at(-1);return !immutable.has(key)||(key==='substrate_code'&&f.path.startsWith('/substrate_points/'))})
 const valueOf=f=>f.choices.find(c=>c.submission_id===source.id).value
 const numeric=f=>siteDefaultFields.some(x=>x[2]==='number'&&f.path==='/entry_metadata/site_snapshot/'+x[0])||typeof valueOf(f)==='number'||/\/(count|raw_value|latitude|longitude|air_temperature_c|water_temp_c|depth_m|bleached_points|visibility_m|visibility_min_m|visibility_max_m)$/.test(f.path)
 const defaultField=f=>f.path.startsWith("/entry_metadata/site_snapshot/")?siteDefaultFields.find(x=>x[0]===f.path.split("/").at(-1)):null
 const bool=f=>defaultField(f)?.[2]==='boolean'||typeof valueOf(f)==='boolean'||/\/(classify_hard_coral|health_reviewed|disease_status|destructive_storm|best_reef|protected|protection_enforced)$/.test(f.path)
 function input(f,i){const value=valueOf(f),key=f.path.split('/').at(-1);let options=choices[key];const spec=defaultField(f);if(Array.isArray(spec?.[2])&&!spec?.[3])options=[['','未記錄'],...spec[2].map(v=>[v,v])]
  if(key==='substrate_code')options=['NA','HC','HC-a','HC-b','HC-c','SC','RKC','NIA','SP','RC','RB','SD','SI','OT','SI(HC)','SI(HC-a)','SI(HC-b)','SI(HC-c)','SI(SC)','SI(RKC)','SI(NIA)','SI(SP)','SI(RC)','SI(RB)','SI(SD)'].map(v=>[v,v==='NA'?'未記錄（NA）':substrateDisplay({substrate_code:v,raw_input_code:fields.find(x=>x.path===f.path.replace(/substrate_code$/,'raw_input_code'))?.choices.find(c=>c.submission_id===source.id)?.value}).token])
  if(bool(f))options=[['','未記錄'],['true','是'],['false','否']]
  if(options)return `<select data-field="${i}">${options.map(([v,label])=>`<option value="${v}" ${String(value??'')===v?'selected':''}>${label}</option>`).join('')}</select>`
  return `<input data-field="${i}" type="${numeric(f)?'number':'text'}" ${numeric(f)?'step="any"':''} value="${esc(Array.isArray(value)?value.join('、'):value)}" ${value===null?'placeholder="未記錄"':''}>`
 }
 const payload=typeof source.payload==="string"?JSON.parse(source.payload):source.payload
 host.innerHTML=`<p class="meta-line">${esc(airSourceText(payload?.entry_metadata))}；修改氣溫後會標記為手動填寫。</p><h3>修改草稿 #${esc(source.id)}</h3><p>修改只保存在草稿。未核對場次須完成兩位不同工作人員核對後發布；已核對場次保留核對紀錄，重新發布才會更新公開資料。</p><form data-submission-editor><div class="submission-edit-fields">${editable.map((f,i)=>`<label class="field"><span>${esc(defaultField(f)?.[1]||pathLabel(f.path))}</span>${input(f,i)}</label>`).join('')}</div><p role="alert" data-editor-error hidden></p><button type="submit" class="primary-button">儲存草稿</button><button type="button" data-editor-cancel class="ghost-button">取消</button></form>`
 host.querySelector('[data-editor-cancel]').onclick=()=>{host.innerHTML=''}
 const form=host.querySelector('form');form.onsubmit=async event=>{event.preventDefault();const resolutions={};const error=host.querySelector('[data-editor-error]');error.hidden=true
  const assign=(path,value)=>{if(fields.some(f=>f.path===path))resolutions[path]=value}
  try{
   editable.forEach((f,i)=>{
    const value=form.querySelector(`[data-field="${i}"]`).value,original=valueOf(f);let parsed=value
    if(numeric(f)){parsed=value.trim()===''?null:Number(value);if(parsed!==null&&!Number.isFinite(parsed))throw Error('請填有效數值')}
    else if(bool(f))parsed=value===''?null:value==='true'
    else if(Array.isArray(original)||defaultField(f)?.[3]==='multiple')parsed=value.split(/[、,\n]/).map(s=>s.trim()).filter(Boolean)
    else if(value===''&&(original===null||f.path.endsWith('/health_status')))parsed=null
    if(JSON.stringify(parsed)===JSON.stringify(original))return
    resolutions[f.path]=parsed
    const prefix=f.path.slice(0,f.path.lastIndexOf('/'))
    if(f.path.endsWith('/health_status'))assign(prefix+'/is_bleached',parsed===null?null:parsed==='bleached')
    if(/\/(count|raw_value|bleached_points)$/.test(f.path))assign(prefix+'/record_status',parsed===null?'not_recorded':'recorded')
    if(f.path.endsWith('/record_status')&&parsed==='not_recorded')for(const k of ['count','raw_value','bleached_points'])assign(prefix+'/'+k,null)
    if(f.path.endsWith('/substrate_code')){const raw={HC:'1','HC-a':'a','HC-b':'b','HC-c':'c',SC:'2',RKC:'3',NIA:'4',SP:'5',RC:'6',RB:'7',SD:'8',SI:'9',OT:'0','SI(HC)':'91','SI(SC)':'92','SI(RKC)':'93','SI(NIA)':'94','SI(SP)':'95','SI(RC)':'96','SI(RB)':'97','SI(SD)':'98','SI(HC-a)':'9a','SI(HC-b)':'9b','SI(HC-c)':'9c',NA:'NA'};assign(prefix+'/raw_input_code',raw[parsed])}
    if(f.path.endsWith('/substrate_code')&&!['HC','HC-a','HC-b','HC-c','SC','SI(HC)','SI(HC-a)','SI(HC-b)','SI(HC-c)','SI(SC)'].includes(parsed)){assign(prefix+'/health_status',null);assign(prefix+'/is_bleached',null);assign(prefix+'/disease_status',null);assign(prefix+'/health_reviewed',false)}
    if(f.path.endsWith('/coral_morphology'))assign(prefix+'/classify_hard_coral',parsed==='classified')
    if(f.path.endsWith('/fish_length_mode'))assign(prefix+'/fish_size_mode',parsed)
    if(f.path.endsWith('/fish_size_mode'))assign(prefix+'/fish_length_mode',parsed)
   })
   if(!Object.keys(resolutions).length){error.textContent='尚未修改任何欄位。';error.hidden=false;return}
   form.querySelector('[type=submit]').disabled=true
   await apiFetch(`/admin/reef-check-data/events/${review.event.id}/submissions/${source.id}`,{method:'PATCH',body:{version:review.version,resolutions}})
   await onSaved()
  }catch(e){error.textContent=e.message||'儲存失敗';error.hidden=false;form.querySelector('[type=submit]').disabled=false}
 }
}
