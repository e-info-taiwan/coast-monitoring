const esc = v => String(v ?? '').replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;').replaceAll('"','&quot;').replaceAll("'",'&#39;')
const api = '/admin/activity-attendance'
const personLabel = p => `#${p.id} ${p.name_zh || '（無中文名）'} / ${p.name_en || '—'} / ${p.certificate || '無證號'}${p.is_active ? '' : '（停用）'}`
const activityLabel = a => `#${a.id} ${a.title} · ${a.start_date}～${a.end_date || a.start_date}`
const options = (items,label) => '<option value="">請明確選擇</option>'+items.map(x=>`<option value="${x.id}">${esc(label(x))}</option>`).join('')

export function parseAttendanceCSV(text) {
  const rows=[];let row=[],cell='',quoted=false
  text=text.replace(/^\uFEFF/,'')
  for(let i=0;i<text.length;i++){
    const c=text[i]
    if(c==='"'){if(quoted&&text[i+1]==='"'){cell+='"';i++}else quoted=!quoted}
    else if(c===','&&!quoted){row.push(cell);cell=''}
    else if((c==='\n'||c==='\r')&&!quoted){if(c==='\r'&&text[i+1]==='\n')i++;row.push(cell);if(row.some(x=>x.trim()))rows.push(row);row=[];cell=''}
    else cell+=c
  }
  if(quoted)throw Error('CSV 引號未閉合')
  row.push(cell);if(row.some(x=>x.trim()))rows.push(row)
  const headers=rows.shift()||[]
  const names=['來源列','姓名','證號','活動名稱','日期','操作項目']
  if(names.some(n=>!headers.includes(n)))throw Error('CSV 欄位需包含：'+names.join('、'))
  return rows.map(r=>Object.fromEntries(['key','name_zh','certificate','activity_name','date','operation'].map((k,i)=>[k,r[headers.indexOf(names[i])]?.trim()||''])))
}

export function createActivityAttendance({apiFetch,notify}) {
  let panel=null,epoch=0,workspace=null,busy=false,search='',mode='pending',activity='',person='',page=0,preview=null,importData=null
  const alert=(message,tone='danger')=>notify({title:tone==='ok'?'活動出席已更新':'活動出席',message,tone,id:'attendance'})
  async function load(){
    if(!panel)return
    const n=++epoch,host=panel
    try{const data=await apiFetch(api);if(n!==epoch||panel!==host)return;workspace=data;draw()}
    catch(e){if(n===epoch&&panel===host){panel.innerHTML=`<p role="alert">${esc(e.message)}</p><button data-retry>重新載入</button>`;panel.querySelector('[data-retry]').onclick=load}}
  }
  async function mutate(path,body,method='POST') {
    if(busy)return
    busy=true;panel.querySelectorAll('button').forEach(b=>b.disabled=true)
    try {const result=await apiFetch(path,{method,body});alert(result.linked!=null?`本次連結 ${result.linked} 筆來源，待確認 ${result.pending} 筆，已存在 ${result.unchanged||0} 筆。`:'變更已保存。','ok');preview=null;importData=null;await load();return result}
    catch(e){alert(e.message)}
    finally{busy=false;panel?.querySelectorAll('button').forEach(b=>b.disabled=false)}
  }
  function filtered(){
    const rows=mode==='confirmed'||mode==='revoked'?workspace.attendance.filter(r=>r.is_active===(mode==='confirmed')):workspace.reviews.filter(r=>r.status===mode)
    return rows.filter(r=>(!activity||String(r.activity_id||r.match?.activity_id)===activity)&&(!person||String(r.diver_id||r.match?.diver_id)===person)&&(!search||JSON.stringify(r).toLocaleLowerCase().includes(search.toLocaleLowerCase())))
  }
  function table(){
    const rows=filtered(),pages=Math.max(1,Math.ceil(rows.length/50));page=Math.min(page,pages-1)
    const confirmed=mode==='confirmed'||mode==='revoked'
    return `<div class="meta-line">符合 ${rows.length} 筆 · 第 ${page+1} / ${pages} 頁</div><div class="attendance-table"><table><thead><tr>${(confirmed?['日期／活動','人員（保留原 ID）','核實依據','操作']:['來源／日期／場次','姓名與證號','核對結果','操作']).map(x=>`<th>${x}</th>`).join('')}</tr></thead><tbody>${rows.slice(page*50,page*50+50).map(r=>confirmed?`<tr><td>${esc(r.date)}<br>#${r.activity_id} ${esc(r.activity_name)}</td><td>#${r.diver_id} ${esc(r.name_zh)}<br>${esc(r.name_en)}<br>${esc(r.certificate)}</td><td>${esc(r.evidence)}</td><td>${r.is_active?`<button data-revoke="${r.id}">撤回出席</button>`:'已撤回'}</td></tr>`:`<tr><td>${esc(r.batch)} · 第 ${esc(r.source.key)} 列<br>${esc(r.source.date)} ${esc(r.source.activity_name)}<br><a href="${esc(r.source_url)}" target="_blank" rel="noopener noreferrer">來源文件</a></td><td>${esc(r.source.name_zh)}<br>${esc(r.source.certificate||'未提供證號')}<br>${esc(r.source.operation)}</td><td>${esc(r.reason)}<br>目前：${esc(r.match.reason)}<br>人員候選：${esc(r.match.diver_candidates.join(', ')||'無')}<br>活動候選：${esc(r.match.activity_candidates.join(', ')||'無')}</td><td>${r.status==='linked'?`出席 #${r.attendance_id}`:`<button data-review="${r.id}">逐筆核對</button>`}</td></tr>`).join('')||'<tr><td colspan="4">沒有符合條件的資料。</td></tr>'}</tbody></table></div><div class="editor-actions"><button data-prev ${page===0?'disabled':''}>上一頁</button><button data-next ${page+1>=pages?'disabled':''}>下一頁</button></div>`
  }
  function bindTable(){
    panel.querySelector('[data-prev]').onclick=()=>{if(page>0){page--;drawRows()}}
    panel.querySelector('[data-next]').onclick=()=>{page++;drawRows()}
    panel.querySelectorAll('[data-review]').forEach(b=>b.onclick=()=>editor(workspace.reviews.find(r=>r.id===Number(b.dataset.review))))
    panel.querySelectorAll('[data-revoke]').forEach(b=>b.onclick=()=>revoke(workspace.attendance.find(r=>r.id===Number(b.dataset.revoke))))
  }
  function drawRows(){panel.querySelector('[data-rows]').innerHTML=table();bindTable()}
  function draw(){
    if(!panel||!workspace)return
    panel.innerHTML=`<div class="panel-header"><div><h2>活動出席</h2><p>記錄實際出席日期與人員。人員以 ID 與證號辨識，同名紀錄分開保留。</p><p>${workspace.attendance.filter(r=>r.is_active).length} 筆有效出席 · ${workspace.reviews.filter(r=>r.status==='pending').length} 筆來源待確認</p></div><div class="editor-actions"><button data-refresh>重新整理</button><button data-add>新增出席</button><button data-reconcile>重新核對待確認資料</button></div></div>
    <details><summary>匯入歷史出席</summary><p>先預覽，再匯入。只有完整證號、中文姓名及活動均能唯一確認才自動連結；其他來源保留待確認。</p><form data-import><label>批次名稱<input name="batch" maxlength="200" placeholder="例如：2021–2026 志工出席統計"></label><label>來源文件網址<input name="source_url" type="url" placeholder="https://drive.google.com/..."></label><label>出席匯入檔<input name="file" type="file" accept=".csv,.json" required></label><p>CSV 欄位：來源列、姓名、證號、活動名稱、日期、操作項目。日期格式 YYYY-MM-DD；亦支援已準備的出席 JSON 匯入檔。</p><button type="submit">預覽匯入</button></form><div data-preview></div></details>
    <div class="attendance-filters"><label>狀態<select data-mode><option value="pending">待確認來源</option><option value="confirmed">有效出席</option><option value="linked">已連結來源</option><option value="dismissed">已排除來源</option><option value="revoked">已撤回出席</option></select></label><label>活動<select data-activity><option value="">全部活動</option>${options(workspace.activities,activityLabel).replace('<option value="">請明確選擇</option>','')}</select></label><label>人員<select data-person><option value="">全部人員</option>${options(workspace.people,personLabel).replace('<option value="">請明確選擇</option>','')}</select></label><label>搜尋<input data-search type="search" value="${esc(search)}" placeholder="姓名、證號、來源或 ID"></label></div><div data-rows>${table()}</div><section data-editor></section>
    <details><summary>最近 200 筆出席異動紀錄</summary>${workspace.audit.map(a=>`<p>#${a.id} · ${esc(a.created_at)} · ${esc(a.action)} · 出席 ${a.attendance_id||'—'} · 來源 ${a.source_id||'—'}</p><details><summary>變更內容</summary><pre>${esc(JSON.stringify({before:a.before_data,after:a.after_data},null,2))}</pre></details>`).join('')||'<p>尚無異動</p>'}</details>`
    panel.querySelector('[data-mode]').value=mode;panel.querySelector('[data-activity]').value=activity;panel.querySelector('[data-person]').value=person
    for(const [key,set] of [['mode',v=>mode=v],['activity',v=>activity=v],['person',v=>person=v]])panel.querySelector(`[data-${key}]`).onchange=e=>{set(e.target.value);page=0;drawRows()}
    panel.querySelector('[data-search]').oninput=e=>{search=e.target.value;page=0;drawRows()}
    panel.querySelector('[data-refresh]').onclick=load
    panel.querySelector('[data-add]').onclick=()=>editor(null)
    panel.querySelector('[data-reconcile]').onclick=()=>mutate(api+'/reconcile',{})
    panel.querySelector('[data-import]').onsubmit=previewImport
    bindTable()
  }
  async function previewImport(event){
    event.preventDefault();const form=event.currentTarget,file=form.elements.file.files[0];if(!file)return
    if(file.size>900000){alert('匯入檔需小於 900 KB，每批最多 1000 筆。');return}
    const n=epoch,host=panel
    try{
      const text=await file.text();const data=file.name.toLowerCase().endsWith('.json')?JSON.parse(text):{batch:form.elements.batch.value.trim(),source_url:form.elements.source_url.value.trim(),rows:parseAttendanceCSV(text)}
      const result=await apiFetch(api+'/preview',{method:'POST',body:data});if(n!==epoch||host!==panel)return
      preview=result;importData=data
      panel.querySelector('[data-preview]').innerHTML=`<p role="status">批次：${esc(data.batch)} · ${data.rows.length} 筆來源；${result.linked} 筆符合自動連結條件，${result.pending} 筆保留待確認。重複批次不重複建立出席。</p><button data-apply-import>匯入並建立明確關聯</button><div class="attendance-table"><table><thead><tr><th>來源列</th><th>姓名／證號</th><th>日期／場次</th><th>核對結果</th></tr></thead><tbody>${result.rows.map(r=>`<tr><td>${esc(r.source.key)}</td><td>${esc(r.source.name_zh)} ${esc(r.source.certificate)}</td><td>${esc(r.source.date)} ${esc(r.source.activity_name)}</td><td>${esc(r.match.reason)}<br>人員 ID ${r.match.diver_id||'待確認'}／活動 ID ${r.match.activity_id||'待確認'}</td></tr>`).join('')}</tbody></table></div>`
      panel.querySelector('[data-apply-import]').onclick=()=>mutate(api+'/import',importData)
    }catch(e){alert(e.message)}
  }
  function editor(review){
    const host=panel.querySelector('[data-editor]')
    host.innerHTML=`<h3>${review?'核對來源第 '+esc(review.source.key)+' 列':'新增活動出席'}</h3>${review?`<p>${esc(review.source.date)} · ${esc(review.source.activity_name)} · ${esc(review.source.name_zh)} · ${esc(review.source.certificate)}</p><p>只連結選定人員 ID，不會合併任何同名紀錄。</p>`:''}<form data-attendance-form><label>活動<select name="activity_id">${options(workspace.activities,activityLabel)}</select></label><label>人員<select name="diver_id">${options(workspace.people,personLabel)}</select></label><label>出席日期<input name="date" type="date" value="${esc(review?.source.date||'')}" ${review?'readonly':''} required></label><label>核實依據／待確認原因<textarea name="reason" maxlength="2000" required></textarea></label><div class="editor-actions"><button type="submit" value="link">確認並建立出席</button>${review?'<button type="submit" value="pending">保留待確認</button><button type="submit" value="dismiss">排除此來源</button>':''}<button type="button" data-cancel>取消</button></div></form>`
    const form=host.querySelector('form')
    if(review){form.elements.activity_id.value=review.match.activity_id||'';form.elements.diver_id.value=review.match.diver_id||''}
    host.querySelector('[data-cancel]').onclick=()=>host.replaceChildren()
    form.onsubmit=e=>{e.preventDefault();const decision=e.submitter?.value||'link';const body={activity_id:Number(form.elements.activity_id.value),diver_id:Number(form.elements.diver_id.value),date:form.elements.date.value,reason:form.elements.reason.value.trim(),version:review?.version||'',decision};if(decision==='link'&&(!body.activity_id||!body.diver_id)){alert('請明確選擇活動與人員 ID。');return}mutate(review?api+'/review/'+review.id:api,body,review?'PATCH':'POST')}
    host.scrollIntoView?.({block:'start',behavior:'smooth'})
  }
  function revoke(row){
    const host=panel.querySelector('[data-editor]');host.innerHTML=`<h3>撤回出席 #${row.id}</h3><p>${esc(row.date)} · ${esc(row.activity_name)} · #${row.diver_id} ${esc(row.name_zh)}</p><p>保留歷程，相關來源會標記已排除。重新自動核對不會恢復此筆出席。</p><form><label>撤回原因<textarea name="reason" maxlength="2000" required></textarea></label><button type="submit">確認撤回</button><button type="button" data-cancel>取消</button></form>`
    host.querySelector('[data-cancel]').onclick=()=>host.replaceChildren()
    host.querySelector('form').onsubmit=e=>{e.preventDefault();mutate(api+'/'+row.id,{version:row.version,reason:e.currentTarget.elements.reason.value.trim()},'PATCH')};host.scrollIntoView?.({block:'start'})
  }
  return {render(host){panel=host;panel.innerHTML='<p>正在載入活動出席…</p>';load()},leave(){epoch++;panel=null;preview=null;importData=null},reset(){epoch++;panel=null;workspace=null;preview=null;importData=null}}
}
