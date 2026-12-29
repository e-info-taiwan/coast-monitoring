const esc=v=>String(v??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))
export async function mountImportMatches(host,sites,apiFetch){
 host.textContent='載入待對應資料…'
 try{
  const rows=await apiFetch('/admin/reef-import/site-matches')
  host.innerHTML=rows.map(r=>`<form data-match="${r.id}"><p>${esc(r.source_filename)} 第 ${r.source_row} 列：${esc(r.source_identity.name_en)}／${esc(r.source_identity.name_zh)}／${esc(r.source_identity.site_code)}</p><p>${esc(r.reason)}</p><label>核定目標樣點<select name="site_id" required><option value="">請人工核對後選擇</option>${sites.filter(s=>s.is_approved).map(s=>`<option value="${s.id}">${esc(s.name_zh)} (${esc(s.site_code)})</option>`).join('')}</select></label><button type="submit">確認配對</button><p role="status"></p></form>`).join('')||'<p>目前沒有待對應資料。</p>'
  for(const form of host.querySelectorAll('form'))form.onsubmit=async e=>{e.preventDefault();const row=rows.find(r=>String(r.id)===form.dataset.match),button=form.querySelector('button');button.disabled=true
   try{await apiFetch(`/admin/reef-import/site-matches/${row.id}`,{method:'PATCH',body:{site_id:Number(form.elements.site_id.value),version:row.version}});form.querySelector('[role=status]').textContent='配對已確認。請重新執行該份匯入。';form.elements.site_id.disabled=true}catch(error){form.querySelector('[role=status]').textContent=error.message;button.disabled=false}
  }
 }catch(error){host.textContent=error.message}
}
