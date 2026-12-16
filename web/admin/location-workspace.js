const esc = v => String(v ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))

export async function mountLocationCharts(holder, locationID, apiFetch, onDirty = () => {}) {
  const token = Symbol()
  holder.loadToken = token
  if (!locationID) { holder.innerHTML = '<p>尚未設定地點；請先在基本資料選擇上層地點並儲存。</p>'; return }
  holder.innerHTML = '<p role="status">載入地點圖表設定…</p>'
  try {
    const display = await apiFetch(`/admin/reef-locations/${locationID}/display`)
    if (holder.loadToken !== token) return
    holder.innerHTML = `<h3>${esc(display.location.name)}</h3><p>同地點樣點：${display.sites.map(s => esc(s.name_zh)).join('、') || '尚無樣點'}。各樣點與深度分別呈現，不合併平均。</p><p>新觀測資料自動更新數據；預設物種、分類及順序固定，不自動增加項目。</p>${display.charts.map(c => `<form data-location-chart="${esc(c.chart_key)}" class="pc-form-section"><h4>${esc(c.title)} · ${esc(c.unit_label)}</h4><p>${c.indicators.map(i => esc(i.name)).join('、')}</p><div class="sw-actions"><label>圖表顯示 <select name="is_visible"><option value="true" ${c.is_visible ? 'selected' : ''}>顯示</option><option value="false" ${!c.is_visible ? 'selected' : ''}>隱藏</option></select></label><button type="submit" class="primary-button">儲存設定</button></div><p data-result role="status"></p></form>`).join('')}`
    for (const form of holder.querySelectorAll('[data-location-chart]')) {
      const chart = display.charts.find(c => c.chart_key === form.dataset.locationChart)
      form.onchange = () => onDirty(chart.chart_key, (form.elements.is_visible.value === 'true') !== chart.is_visible)
      form.onsubmit = async event => {
        event.preventDefault()
        const button = form.querySelector('button'), result = form.querySelector('[data-result]')
        button.disabled = true
        const visible = form.elements.is_visible.value === 'true'
        try {
          const saved = await apiFetch(`/admin/reef-locations/${locationID}/charts`, {method: 'PATCH', body: {chart_key: chart.chart_key, is_visible: visible, version: chart.version}})
          chart.version = saved.version
          chart.is_visible = visible
          form.onchange()
          result.textContent = '已儲存，套用至此地點所有樣點。'
        } catch (error) { result.textContent = error.message || '儲存失敗' }
        finally { button.disabled = false }
      }
    }
  } catch (error) { if (holder.loadToken === token) holder.innerHTML = `<p role="alert">${esc(error.message || '無法載入地點圖表設定')}</p>` }
}

export async function openLocationWorkspace({locationID, apiFetch, drawer, onSaved}) {
  const display = await apiFetch(`/admin/reef-locations/${locationID}/display`)
  const dirty = new Set()
  drawer.open({guard:()=>!dirty.size || window.confirm("此地點仍有未儲存修改，確定離開？"),eyebrow:'Reef Check 地點', title:display.location.name, fullPage:true,
    html:`<form id="location-basic" class="pc-form-section"><label class="form-field">地點名稱<input name="name" required maxlength="100" value="${esc(display.location.name)}"></label><button class="primary-button">儲存名稱</button><p role="status"></p></form><div id="location-charts"></div>`,
    bind(body) {
      const form = body.querySelector('#location-basic')
      form.oninput=()=>{if(form.elements.name.value!==display.location.name)dirty.add('name');else dirty.delete('name')}
      form.onsubmit = async event => {
        event.preventDefault();const button=form.querySelector('button');button.disabled=true
        try {const saved=await apiFetch(`/admin/reef-locations/${locationID}`,{method:'PATCH',body:{name:form.elements.name.value,version:display.location.version}});display.location.version=saved.version;display.location.name=saved.name;form.oninput();form.querySelector('[role="status"]').textContent='已儲存';await onSaved?.()}
        catch(error){form.querySelector('[role="status"]').textContent=error.message}
        finally{button.disabled=false}
      }
      void mountLocationCharts(body.querySelector('#location-charts'),locationID,apiFetch,(key,changed)=>{if(changed)dirty.add(key);else dirty.delete(key)})
    }})
}
