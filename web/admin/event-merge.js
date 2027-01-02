import { mountHandboardPhotos } from "./handboard-photos.js"
let disposePhotos = () => {}
import { renderSubmissionEditor } from "./submission-editor.js"
import {airSourceText} from "../public/reef-check/air-temperature.mjs"
const escape = value => String(value ?? "").replace(/[&<>"']/g, c => ({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"}[c]))
const labels = {pending:"待第一位核對",merged:"待第二位核對",confirmed:"兩位核對完成"}
const fields = {health_reviewed:"白化已核對（允許未知）",end_time:"結束時間",destructive_storm:"重大破壞性風暴",last_storm:"最近風暴資訊",site_snapshot:"本次場址資訊",disease_status:"逐點疾病紀錄",air_temperature_source:"氣溫來源",air_temperature_reference:"氣溫來源紀錄",fish_size_mode:"魚類體長模式",fish_length_mode:"魚類體長模式",classify_hard_coral:"分類硬珊瑚型態",coral_morphology:"硬珊瑚型態",rkc_bleaching_note:"新死珊瑚說明",other_damage_note:"其他損害說明",missing_reason:"未記錄原因",raw_input_code:"原始手板代碼",source_unit:"原始記錄單位",start_time:"開始時間",team_leader:"隊長",team_scientist:"科學指導員",visibility_min_m:"最低能見度",visibility_max_m:"最高能見度",taxon_name_en__lookup:"物種名稱",taxon_size_class__lookup:"體長級距",method:"調查方法",is_bleached:"是否白化",event:"場次",entry_metadata:"環境資訊",event_time:"場次時間",survey_date:"調查日期",depth_m:"深度",latitude:"觀測緯度",longitude:"觀測經度",cwa_station_id:"氣象署測站",weather:"天氣",air_temperature_c:"氣溫",transects:"調查方法",substrate_points:"底質測點",substrate_bleaching:"白化",belt_observations:"物種觀測",impact_observations:"環境衝擊",mud_audit:"泥下紀錄",count:"數量",raw_value:"觀測值",substrate_code:"底質代碼",health_status:"健康狀態",record_status:"記錄狀態",recorders:"記錄者",water_temp_c:"水溫",comments:"備註"}
const pathLabel = path => {
 const parts=path.split("/").filter(Boolean).map(p=>p.replaceAll("~1","/").replaceAll("~0","~"))
 const names={line:"底質",belt_fish:"魚類",belt_invert:"無脊椎",fish:"魚類",invert:"無脊椎",rare:"罕見生物",surface:"表層",down:"泥下",trash:"垃圾",coral_damage:"珊瑚損害",bleaching:"白化",disease:"疾病"}
 return parts.map((p,i)=>{
  if(!p.startsWith("["))return fields[p]||p
  try{const key=JSON.parse(p);const kind=parts[i-1]
   if(kind==="transects")return names[key[0]]||key[0]
   if(kind==="substrate_points")return `第 ${key[0]} 樣區 · ${key[1]} m · ${names[key[2]]||key[2]}`
   if(kind==="mud_audit")return `第 ${key[0]} 樣區 · ${key[1]} m`
   if(kind==="substrate_bleaching")return `第 ${key[0]} 樣區 · ${key[1]}`
   return [...key.slice(0,-1).filter(v=>v!==""&&v!==null&&v!=="count"&&v!=="percent").map(v=>names[v]||v),`第 ${key.at(-1)} 樣區`].join(" · ")
  }catch{return p}
 }).join(" / ")
}
function manualValue(field,text) {
 if(text.trim()==="")return null
 const example=field.choices.map(c=>c.value).find(v=>v!==null)
 if(typeof example==="number" || /\/(count|raw_value|water_temp_c|latitude|longitude|air_temperature_c|visibility_m|visibility_min_m|visibility_max_m|bleached_points)$/.test(field.path)){const v=Number(text);if(!Number.isFinite(v))throw Error("數字無效");return v}
 if(typeof example==="boolean"){if(["是","true"].includes(text.trim()))return true;if(["否","false"].includes(text.trim()))return false;throw Error("請填是或否")}
 return text
}
const valueLabel = v => v && typeof v === "object" && v.station_id && v.observed_at ? airSourceText({air_temperature_c:v.air_temperature_c,air_temperature_source:"cwa_codis",air_temperature_reference:v}) : v === null ? "未記錄" : typeof v === "string" ? (v || "空白") : JSON.stringify(v)

export async function mountEventMerge(root, eventID, apiFetch, onChanged, options = {}) {
 disposePhotos()
 root.innerHTML = '<p role="status">正在載入多人紀錄…</p>'
 try {
  const review = await apiFetch(`/admin/reef-check-data/events/${eventID}/merge`)
  const e=review.event
  options.onLoaded?.(review)
  if(options.startEdit && review.submissions.length<=1){const result=await apiFetch(`/admin/reef-check-data/events/${eventID}/edit`,{method:"POST",body:{version:review.version}});return mountEventMerge(root,eventID,apiFetch,onChanged,{...options,startEdit:false,editing:result.submission_id})}
  const contributors = new Map([[0,"場次共用資訊"],...review.submissions.map(s => [s.id, `#${s.id} ${(s.recorder_names||[]).join("、") || s.submitted_by || "活動代碼填報者"}`])])
  const conflicts=review.fields.filter(f=>f.conflict&&!f.path.endsWith("/recorders"))
  const photos=new Map();for(const source of [...review.submissions,{payload:review.candidate}]){let payload=source.payload;if(typeof payload==='string'){try{payload=JSON.parse(payload)}catch{continue}}for(const p of payload?.handboard_photos||[])photos.set(p.id,p)}
  root.innerHTML=`<header><h3>多人紀錄合併與確認</h3><p>${escape(airSourceText(e.entry_metadata))}</p><p>審核狀態：<strong>${escape(labels[e.review_status]||e.review_status)}</strong> · ${review.submissions.length} 份紀錄 · ${conflicts.length} 個差異</p></header>
   ${e.publication_status==="published"?'<p class="pc-public-version-notice">公開網站持續顯示原已發布版本；下方草稿與合併結果尚未公開。</p>':""}
   ${(review.identity_candidates||[]).length?`<section class="pc-form-section" data-identity><h3>氣瓶歸屬待確認</h3><p>同日、同站、同深度另有不同時間投稿。請先核對是同一支或不同氣瓶。</p><select data-identity-target><option value="0">確認為不同氣瓶，保留分開</option>${review.identity_candidates.map(c=>`<option value="${c.id}">將本次投稿合併至 ${escape(c.event_id)}（${escape(c.event_time)}）</option>`).join('')}</select><button type="button" data-save-identity>確認氣瓶歸屬</button><p role="status"></p></section>`:''}
   <button type="button" class="primary-button" data-start-edit>${review.submissions.length?"修改草稿":"修改"}</button>
   ${photos.size?`<section><h3>手板照片</h3><div class="handboard-photos">${[...photos.values()].map(p=>`<figure data-handboard-photo="${escape(p.id)}"><a target="_blank" rel="noopener"><img hidden alt="${escape(({line:'底質',belt_fish:'魚類',belt_invert:'無脊椎'})[p.method]||'手板')}照片" loading="lazy"></a><figcaption>${escape(({line:'底質',belt_fish:'魚類',belt_invert:'無脊椎'})[p.method]||p.method)}</figcaption><p data-photo-status role="status">照片載入中…</p></figure>`).join('')}</div></section>`:''}
   <div data-submission-editor-host></div><p>需補登觀測項目時，可在<a href="/public/reef-check/" target="_blank" rel="noopener">志工填報頁</a>以同一場次編號提交，再回此處合併。</p>
   <dl><dt>場次 #${escape(e.id)}</dt><dd>${escape(e.site_name)} · ${escape(e.survey_date)} ${escape(e.event_time)} · ${escape(e.depth_m)} m</dd><dt>第一位核對／時間</dt><dd>${escape(review.merger_name||e.merged_by||"尚未核對")} ${escape(e.merged_at||"")}</dd><dt>第二位核對／時間</dt><dd>${escape(review.confirmer_name||e.confirmed_by||"尚未核對")} ${escape(e.confirmed_at||"")}</dd></dl>
   <details><summary>查看 ${review.submissions.length} 份原始紀錄</summary>${review.submissions.map(s=>`<details><summary>${escape(contributors.get(s.id))} · ${escape(({migrated_draft:"既有草稿遷移",published_edit:"已發布版本的修改",published_base:"原已發布版本",admin_edit:"管理員修改",diver:"潛水員提交"})[s.source_kind]||s.source_kind||"")} · ${escape(s.created_at)}</summary><button type="button" class="tiny-button" data-edit-source="${s.id}">修改這份草稿</button><pre style="white-space:pre-wrap;max-height:24rem;overflow:auto">${review.fields.flatMap(f=>f.choices.filter(c=>c.submission_id===s.id).map(c=>`${escape(pathLabel(f.path))}：${escape(valueLabel(c.value))}`)).join("<br>")}</pre></details>`).join("")}</details>
   <details><summary>核對與資料異動紀錄</summary>${(review.history||[]).map(h=>`<p>${escape(({merge:"儲存／第一位核對",confirm:"第二位核對",submit:"提交草稿",edit:"修改草稿"})[h.action]||h.action)} · ${escape(h.actor_name)} · ${escape(h.created_at)} · 來源紀錄：${escape((h.submission_ids||[]).join("、"))}</p>${h.result?`<details><summary>查看此版本資料</summary><pre style="white-space:pre-wrap;max-height:24rem;overflow:auto">${escape(JSON.stringify(h.result,null,2))}</pre></details>`:""}${Object.entries(h.resolutions||{}).map(([p,v])=>`<p>${escape(pathLabel(p))} → ${escape(valueLabel(v))}</p>`).join("")}`).join("")||"尚無審核紀錄"}</details>
   <p>不同項目自動整合；記錄者姓名合併保留。核對完成後修改數值會保留核對資格，並留下異動紀錄。相同項目數值不同時，請逐項決定採用結果。空白、未記錄與 0 視為不同值。</p>
   <form data-merge-form>
    <section class="merge-diff" aria-label="觀測資料差異比較">
     <div class="merge-diff-toolbar"><strong>差異比較</strong><span data-resolution-progress role="status">已處理 0 / ${conflicts.length} 個差異</span></div>
     <p class="merge-diff-help">並排比較來源紀錄，點選「採用此資料」。綠色表示採用、紅色表示未採用；也可人工修正。</p>
     ${conflicts.map((f,i)=>`<section class="merge-diff-file" data-diff="${i}" aria-labelledby="merge-field-${i}">
      <header class="merge-diff-heading"><h4 id="merge-field-${i}">${escape(pathLabel(f.path))}</h4><span data-resolution-state>待選擇</span></header>
      <div class="merge-diff-sources">${f.choices.map((c,j)=>`<article class="merge-diff-source" data-source-choice="${j}">
       <div class="merge-diff-source-heading"><strong>${escape(contributors.get(c.submission_id)||`#${c.submission_id}`)}</strong><button type="button" class="tiny-button" data-pick="${i}" data-value="${j}" aria-pressed="false" aria-label="${escape(pathLabel(f.path))}：採用 ${escape(contributors.get(c.submission_id)||`#${c.submission_id}`)} 的資料">採用此資料</button></div>
       <div class="merge-diff-line"><span class="merge-diff-sign" aria-hidden="true">·</span><pre>${escape(valueLabel(c.value))}</pre></div>
      </article>`).join("")}</div>
      <div class="merge-diff-resolution"><label>採用結果<select aria-label="${escape(pathLabel(f.path))} 採用結果" data-choice="${i}" required><option value="">請選擇</option>${f.choices.map((c,j)=>`<option value="${j}">${c.submission_id===0?"採用場次共用資訊":"採用 #"+c.submission_id}：${escape(valueLabel(c.value))}</option>`).join("")}<option value="custom">人工修正</option></select></label><textarea data-custom="${i}" aria-label="人工修正 ${escape(pathLabel(f.path))}" placeholder="輸入修正值；留空表示未記錄" hidden></textarea>
       <div class="merge-diff-result" data-result-row hidden><span class="merge-diff-sign" aria-hidden="true">+</span><strong>合併結果</strong><output data-result></output></div>
      </div>
     </section>`).join("")}
     ${!conflicts.length?'<p class="merge-diff-empty">✓ 目前沒有需要人工處理的差異，已自動整合為草稿，請核對內容。</p>':""}
    </section>
    <details><summary>查看所有自動整合欄位</summary><table class="data-table"><tbody>${review.fields.filter(f=>!f.conflict).map(f=>`<tr><td>${escape(pathLabel(f.path))}</td><td>${escape(valueLabel(f.choices[0].value))}</td></tr>`).join("")}</tbody></table></details>
    <p data-merge-error role="alert" class="pc-form-error" hidden></p>
    <button type="submit" class="primary-button" ${!review.submissions.length?'disabled':""}>${e.review_status==="pending"?"完成第一位核對":"儲存修改（保留核對紀錄）"}</button>
    ${e.review_status==="merged"?'<button type="button" class="primary-button" data-confirm-merge>完成第二位核對</button><p>須由另一位管理員確認；合併者無法自行確認。請核對下方待發布合併結果，確認後仍須發布才會更新公開版本。</p>':""}
   </form>
   ${review.candidate_fields?.length?`<section><h3>待發布合併結果</h3><p>這是本次合併後的內容，尚未替換公開資料。</p><div class="submission-candidate-table"><table class="data-table"><tbody>${review.candidate_fields.map(f=>`<tr><th>${escape(pathLabel(f.path))}</th><td>${escape(valueLabel(f.choices[0].value))}</td></tr>`).join("")}</tbody></table></div></section>`:""}`
  disposePhotos = mountHandboardPhotos(root, apiFetch)
  const host=root.querySelector('[data-submission-editor-host]')
  const editSource=id=>{const source=review.submissions.find(s=>String(s.id)===String(id));if(source)renderSubmissionEditor(host,review,source,pathLabel,apiFetch,async()=>{await onChanged()})}
  const identityButton=root.querySelector('[data-save-identity]')
  if(identityButton)identityButton.onclick=async()=>{identityButton.disabled=true;try{await apiFetch(`/admin/reef-check-data/events/${eventID}/identity`,{method:'POST',body:{version:review.version,target_event_id:Number(root.querySelector('[data-identity-target]').value)}});await onChanged()}catch(error){root.querySelector('[data-identity] [role=status]').textContent=error.message;identityButton.disabled=false}}
  root.querySelector('[data-start-edit]').onclick=async()=>{if(review.submissions.length>1){const button=root.querySelector('[data-edit-source]');const details=button?.closest('details');if(details){details.open=true;details.parentElement.open=true;button.scrollIntoView?.({block:"center"})}return;}try{const result=await apiFetch(`/admin/reef-check-data/events/${eventID}/edit`,{method:'POST',body:{version:review.version}});await mountEventMerge(root,eventID,apiFetch,onChanged,{...options,startEdit:false,editing:result.submission_id})}catch(e){host.textContent=e.message}}
  root.querySelectorAll('[data-edit-source]').forEach(button=>button.onclick=()=>editSource(button.dataset.editSource))
  if(options.editing)editSource(options.editing)
  function updateDiff(select) {
   const index=select.dataset.choice, value=select.value, custom=value==="custom"
   const input=root.querySelector(`[data-custom="${index}"]`), card=root.querySelector(`[data-diff="${index}"]`)
   input.hidden=!custom
   card.classList.toggle("is-resolved",value!=="")
   card.querySelector('[data-resolution-state]').textContent=value===""?"待選擇":custom?"人工修正":"已選擇"
   card.querySelectorAll('[data-source-choice]').forEach(source=>{
    const selected=value!==""&&!custom&&source.dataset.sourceChoice===value
    source.classList.toggle('is-selected',selected)
    source.classList.toggle('is-excluded',value!==""&&!selected)
    source.querySelector('.merge-diff-sign').textContent=value===""?'·':selected?'+':'−'
    const button=source.querySelector('[data-pick]');button.setAttribute('aria-pressed',String(selected));button.textContent=selected?'✓ 已採用':'採用此資料'
   })
   card.querySelector('[data-result-row]').hidden=value===''
   card.querySelector('[data-result]').textContent=value===''?'':custom?(input.value.trim()===''?'未記錄':input.value):valueLabel(conflicts[Number(index)].choices[Number(value)].value)
   const resolved=[...root.querySelectorAll('[data-choice]')].filter(s=>s.value!=='').length
   root.querySelector('[data-resolution-progress]').textContent=`已處理 ${resolved} / ${conflicts.length} 個差異`
  }
  root.querySelectorAll('[data-choice]').forEach(select=>{select.onchange=()=>updateDiff(select);root.querySelector(`[data-custom="${select.dataset.choice}"]`).oninput=()=>updateDiff(select)})
  root.querySelectorAll('[data-pick]').forEach(button=>button.onclick=()=>{const select=root.querySelector(`[data-choice="${button.dataset.pick}"]`);select.value=button.dataset.value;updateDiff(select)})
  const latest=(review.history||[]).find(h=>h.action==="merge")
  if(latest && e.review_status!=="pending")conflicts.forEach((f,i)=>{if(!Object.hasOwn(latest.resolutions||{},f.path))return;const value=latest.resolutions[f.path];const index=f.choices.findIndex(c=>JSON.stringify(c.value)===JSON.stringify(value));const select=root.querySelector(`[data-choice="${i}"]`);select.value=index<0?"custom":String(index);if(index<0)root.querySelector(`[data-custom="${i}"]`).value=value===null?"":String(value);select.onchange()})
  const form=root.querySelector("[data-merge-form]")
  async function save(action,body){const buttons=[...form.querySelectorAll("button")];const disabled=buttons.map(b=>b.disabled);buttons.forEach(b=>b.disabled=true);const error=root.querySelector("[data-merge-error]");error.hidden=true;try{await apiFetch(`/admin/reef-check-data/events/${eventID}/${action}`,{method:"POST",body});await onChanged()}catch(e){error.textContent=e.message||"儲存失敗，請重新載入後再試。";error.hidden=false;buttons.forEach((b,i)=>b.disabled=disabled[i])}}
  form.onsubmit=async ev=>{ev.preventDefault();const resolutions={};try{conflicts.forEach((f,i)=>{const selected=root.querySelector(`[data-choice="${i}"]`).value;if(selected==="")throw Error("尚有未處理的差異");resolutions[f.path]=selected==="custom"?manualValue(f,root.querySelector(`[data-custom="${i}"]`).value):f.choices[Number(selected)].value})}catch{const error=root.querySelector("[data-merge-error]");error.textContent="請完成所有差異選擇，並檢查人工修正值：數值欄位需填數字；是非欄位請填「是」或「否」。";error.hidden=false;return}await save("merge",{version:review.version,resolutions})}
  const confirm=root.querySelector("[data-confirm-merge]");if(confirm){confirm.disabled=!review.can_confirm;confirm.onclick=()=>save("confirm",{version:review.version})}
 }catch(error){root.innerHTML=`<p class="pc-form-error" role="alert">${escape(error.message)}</p>`}
}
