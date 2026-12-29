const esc = v => String(v ?? '').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))
export const ACTIVITY_TYPES = [['reef_check','珊瑚礁體檢'],['ocean_lecture','海洋講座'],['ecodiver','EcoDriver 增能']]
export const activityType = value => ['public','internal','',undefined,null].includes(value) ? 'reef_check' : value
const local = value => value ? new Date(value).toLocaleString('sv-SE',{timeZone:'Asia/Taipei'}).replace(' ','T').slice(0,16) : ''
function dateTime(name,label,value,required=false) {
 const [date='',time='']=local(value).split('T')
 return `<label class="form-field"><span>${label}日期</span><input type="date" name="${name}_date" value="${esc(date)}" ${required?'required':''}></label><label class="form-field"><span>${label}時間</span><input type="text" name="${name}_time" placeholder="HH:mm，例如 09:30" value="${esc(time)}" ${required?'required':''} maxlength="5" autocomplete="off"><span class="form-help">24 小時制，台灣時間</span></label>`
}
export function activityFields(data,sites,locations) {
 const d=data||{},type=activityType(d.recruitment_type),parents=[...new Set(sites.filter(s=>(d.site_ids||[]).includes(s.id)).map(s=>s.reef_location_id))]
 const parent=d.reef_location_id||(parents.length===1?parents[0]:null)||''
 const expiry=d.expires_at||(d.end_at?local(d.end_at).slice(0,10)+'T22:00:00+08:00':'')
 return `<section class="pc-form-section"><h3>活動資訊</h3><div class="pc-grid"><label class="form-field pc-wide"><span>招募類型</span><select name="recruitment_type">${ACTIVITY_TYPES.map(([v,label])=>`<option value="${v}" ${type===v?'selected':''}>${label}</option>`).join('')}</select></label>${dateTime('start_at','開始',d.start_at,true)}${dateTime('end_at','結束',d.end_at,true)}<label class="form-field pc-wide" data-reef-location><span>地點</span><select name="reef_location_id"><option value="">請選擇地點</option>${locations.map(l=>`<option value="${l.id}" ${String(parent)===String(l.id)?'selected':''}>${esc(l.name)}</option>`).join('')}</select><span class="form-help">依地點列出調查樣點。${!parent&&d.location?'原地點：'+esc(d.location)+'，請選擇對應地點。':''}</span></label><label class="form-field pc-wide" data-text-location><span>地點</span><input type="text" name="location" value="${esc(d.location)}"></label>${dateTime('registration_deadline','報名截止',d.registration_deadline)}<label class="form-field pc-wide"><span>報名網址</span><input name="registration_url" type="url" value="${esc(d.registration_url)}"></label></div></section>
 <fieldset class="pc-form-section" data-reef-entry><legend>調查填報</legend><div class="pc-grid"><label class="form-field pc-wide"><span>允許志工填報</span><select name="entry_enabled"><option value="false" ${!d.entry_enabled?'selected':''}>不啟用</option><option value="true" ${d.entry_enabled?'selected':''}>${d.entry_enabled?'已啟用（沿用現有代碼）':'啟用並產生活動代碼'}</option></select></label>${dateTime('expires_at','代碼失效',expiry)}<p class="form-help pc-wide">預設為活動結束當日 22:00，可自行修改；與報名截止時間分開。</p></div></fieldset>
 <fieldset class="pc-form-section" data-reef-sites><legend>調查樣點</legend><label class="form-field"><span>可選擇多個樣點</span><select name="site_ids" multiple size="5" aria-describedby="activity-site-help">${sites.map(s=>`<option value="${s.id}" ${(d.site_ids||[]).includes(s.id)?'selected':''}>${esc(s.name_zh)}</option>`).join('')}</select></label><p class="form-help" id="activity-site-help">先選擇地點，再選擇調查樣點；可按住 Command／Ctrl 多選。</p></fieldset>`
}
export function bindActivityFields(form,sites) {
 const e=form.elements,type=e.recruitment_type,place=e.reef_location_id
 const selected=()=>[...e.site_ids.selectedOptions].map(o=>Number(o.value))
 const renderSites=(initial=false)=>{
  const chosen=selected(),matching=sites.filter(s=>(s.reef_location_ids||[s.reef_location_id]).some(id=>String(id)===place.value)&&place.value)
  const rows=initial?[...matching,...sites.filter(s=>chosen.includes(s.id)&&!matching.includes(s))]:matching
  e.site_ids.innerHTML=rows.map(s=>`<option value="${s.id}" ${chosen.includes(s.id)?'selected':''}>${esc(s.name_zh)}${!matching.includes(s)?'（請重新選擇對應地點）':''}</option>`).join('')
  form.querySelector('#activity-site-help').textContent=!place.value?'請先選擇地點。':matching.length?'可按住 Command／Ctrl 選擇多個調查樣點。':'此地點尚無樣點，請先至「調查樣點」設定所屬地點。'
 }
 const updateType=()=>{
  const reef=type.value==='reef_check'
  for(const selector of ['[data-reef-location]','[data-reef-entry]','[data-reef-sites]']){
   const section=form.querySelector(selector);section.hidden=!reef
   section.querySelectorAll('input,select').forEach(el=>el.disabled=!reef)
  }
  const text=form.querySelector('[data-text-location]');text.hidden=reef;e.location.disabled=reef
  const code=form.parentElement.querySelector('.pc-entry-code');if(code)code.hidden=!reef
 }
 let manualExpiry=Boolean(e.expires_at_date.value&&`${e.expires_at_date.value}T${e.expires_at_time.value}`!==`${e.end_at_date.value}T22:00`)
 for(const name of ['expires_at_date','expires_at_time'])e[name].addEventListener('input',()=>{manualExpiry=true})
 e.end_at_date.addEventListener('input',()=>{if(!manualExpiry){e.expires_at_date.value=e.end_at_date.value;e.expires_at_time.value=e.end_at_date.value?'22:00':''}})
 place.addEventListener('change',()=>renderSites())
 type.addEventListener('change',updateType)
 renderSites(true);updateType()
}
export function collectActivity(form,sites,locations) {
 const e=form.elements
 const time=(name,label,required=false)=>{
  const date=e[name+'_date'].value,clock=e[name+'_time'].value.trim()
  if(!date&&!clock&&!required)return null
  if(!date||!/^([01]?\d|2[0-3]):[0-5]\d$/.test(clock))throw new Error(`${label}請填完整日期與時間（HH:mm）。`)
  const [h,m]=clock.split(':');return `${date}T${h.padStart(2,'0')}:${m}:00+08:00`
 }
 const d={recruitment_type:e.recruitment_type.value,start_at:time('start_at','開始',true),end_at:time('end_at','結束',true),registration_deadline:time('registration_deadline','報名截止'),registration_url:e.registration_url.value.trim(),entry_enabled:false,site_ids:[]}
 if(Date.parse(d.end_at)<Date.parse(d.start_at))throw new Error('結束時間不得早於開始時間。')
 if(d.recruitment_type==='reef_check'){
  const place=locations.find(l=>String(l.id)===e.reef_location_id.value)
  if(!place)throw new Error('請選擇活動地點。')
  d.reef_location_id=place.id;d.location=place.name
  d.site_ids=[...e.site_ids.selectedOptions].map(o=>Number(o.value))
  if(d.site_ids.some(id=>!sites.some(s=>s.id===id&&(s.reef_location_ids||[s.reef_location_id]).includes(place.id))))throw new Error('調查樣點必須屬於所選地點，請重新選擇。')
  d.entry_enabled=e.entry_enabled.value==='true'
  if(d.entry_enabled&&!d.site_ids.length)throw new Error('請至少選擇一個調查樣點，再啟用填報。')
  d.expires_at=time('expires_at','代碼失效')||`${d.end_at.slice(0,10)}T22:00:00+08:00`
 }else d.location=e.location.value.trim()
 return d
}
