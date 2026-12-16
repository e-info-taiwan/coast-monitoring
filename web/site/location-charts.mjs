const esc = v => String(v ?? '').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))
const colors=['#176a75','#ad5b35','#6d5fa4','#37814d','#ab497f','#7d6926','#387a9b','#b16b86','#658237','#857177']
const number=v=>v==null?'無資料':Number(v).toLocaleString('zh-TW',{maximumFractionDigits:3})
const sampleKey=r=>`${r.site_id}:${r.event_id}:${r.depth_m}`
const sampleName=r=>`${r.site_name} · ${r.survey_date} ${r.event_time||'時間未記錄'} · ${r.depth_m}m`

export function annualChartMarkup(chart) {
  const samples=[...new Map(chart.series.map(r=>[sampleKey(r),r])).values()]
  const valid=chart.series.filter(r=>r.value!=null)
  if(!valid.length)return '<p class="chart-empty">無資料</p>'
  const stacked=chart.render_type==='stacked_percent'
  const width=Math.max(850,(stacked?samples.length:chart.indicators.length)*100),height=380
  const max=chart.unit==='percent'?100:chart.unit==='impact_level'?3:Math.max(1,...valid.map(r=>r.value+(r.se||0)))*1.1
  const x0=60,y0=270,plotWidth=width-85,plotHeight=220
  const band=plotWidth/(stacked?samples.length:chart.indicators.length)
  const y=v=>y0-v/max*plotHeight
  let svg=''
  for(let n=0;n<=4;n++){const v=max*n/4;svg+=`<line x1="${x0}" x2="${width-20}" y1="${y(v)}" y2="${y(v)}" stroke="#d7e1df"/><text x="${x0-8}" y="${y(v)+4}" text-anchor="end" font-size="12">${number(v)}</text>`}
  svg+=`<text x="8" y="23" font-size="13">${esc(chart.unit_label)}</text>`
  if(stacked){
    samples.forEach((sample,index)=>{
      const rows=chart.indicators.map(i=>chart.series.find(r=>sampleKey(r)===sampleKey(sample)&&r.key===i.key))
      let total=0
      if(rows.every(r=>r?.value!=null))rows.forEach((row,i)=>{const x=x0+index*band+band*.2,w=band*.6,h=row.value/max*plotHeight;svg+=`<rect x="${x}" y="${y(total+row.value)}" width="${w}" height="${h}" fill="${colors[i]}"><title>${esc(sampleName(row))} · ${esc(row.name)}：${number(row.value)}%</title></rect>`;total+=row.value})
      svg+=`<text x="${x0+(index+.5)*band}" y="${y0+22}" text-anchor="middle" font-size="12">${index+1}</text>`
    })
  }else chart.indicators.forEach((indicator,index)=>{
    const barWidth=band*.75/Math.max(1,samples.length)
    samples.forEach((sample,j)=>{
      const row=chart.series.find(r=>sampleKey(r)===sampleKey(sample)&&r.key===indicator.key)
      if(row?.value==null)return
      const x=x0+index*band+band*.125+j*barWidth
      svg+=`<rect x="${x}" y="${y(row.value)}" width="${barWidth*.9}" height="${row.value/max*plotHeight}" fill="${colors[j%colors.length]}"><title>${esc(sampleName(row))} · ${esc(row.name)}：${number(row.value)} ${esc(chart.unit_label)}，n=${row.n}</title></rect>`
      if(row.se!=null)svg+=`<line x1="${x+barWidth*.45}" x2="${x+barWidth*.45}" y1="${y(Math.min(max,row.value+row.se))}" y2="${y(Math.max(0,row.value-row.se))}" stroke="#243c3a"/>`
    })
    const x=x0+(index+.5)*band
    svg+=`<text transform="translate(${x},${y0+16}) rotate(-35)" text-anchor="end" font-size="12">${esc(indicator.name)}</text>`
  })
  const legend=stacked?chart.indicators.map((c,i)=>`<span style="color:${colors[i]}">● ${esc(c.name)}</span>`):samples.map((s,i)=>`<span style="color:${colors[i%colors.length]}">● ${esc(sampleName(s))}</span>`)
  return `<div class="location-chart-legend">${legend.join(' ')}</div>${stacked?`<p>${samples.map((s,i)=>`${i+1}：${esc(sampleName(s))}`).join('；')}</p>`:''}<div class="table-scroll"><svg style="min-width:${width}px;width:100%" viewBox="0 0 ${width} ${height}" role="img" aria-label="${esc(chart.title)}">${svg}</svg></div><details><summary>查看數值與統計</summary><div class="table-scroll"><table><thead><tr><th>樣點／日期／深度</th><th>項目</th><th>值</th><th>單位</th><th>SD</th><th>SE</th><th>n</th><th>缺值原因</th></tr></thead><tbody>${chart.series.map(r=>`<tr><td>${esc(sampleName(r))}<small>${esc(r.event_id)}</small></td><td>${esc(r.name)}</td><td>${number(r.value)}</td><td>${esc(chart.unit_label)}</td><td>${number(r.sd)}</td><td>${number(r.se)}</td><td>${r.n}</td><td>${esc(r.missing_reason)}</td></tr>`).join('')}</tbody></table></div></details>`
}

export async function openLocationPanel({panel,site,request,historyMarkup,isCurrent,siteContent='',onCompare}) {
  panel.innerHTML='<p role="status">載入地點圖表…</p>'
  const display=await request(`/api/public/reef-check/locations/${site.reef_location_id}/display`)
  if(!isCurrent())return
  panel.innerHTML=`<button class="close" data-close>關閉</button><h2>${esc(display.location.name)}</h2><p>同地點各樣點、深度及調查日期獨立呈現。</p>${siteContent?`<details data-site-info><summary>所選樣點資訊與報告</summary>${siteContent}</details>`:''}<form data-filter><label>單一年度圖表<select name="year">${display.years.map(y=>`<option value="${y}">${y}</option>`).join('')||'<option value="">無調查年度</option>'}</select></label><label>樣點<select name="site"><option value="">全部樣點</option>${display.sites.map(s=>`<option value="${s.id}">${esc(s.name_zh)} (${esc(s.site_code)})</option>`).join('')}</select></label><button>更新圖表</button></form><p>歷年圖表顯示完整已發布歷史資料；不按年度合併。</p><a data-csv>下載地點圖表 CSV</a><div data-charts aria-live="polite"></div>`
  panel.querySelector('[data-close]').onclick=()=>panel.hidden=true
  const compareButton=panel.querySelector('[data-add-compare]');if(compareButton)compareButton.onclick=onCompare
  let generation=0
  const load=async()=>{
    const mine=++generation,form=panel.querySelector('[data-filter]'),q=new URLSearchParams()
    if(form.elements.year.value)q.set('year',form.elements.year.value)
    if(form.elements.site.value)q.set('site_id',form.elements.site.value)
    panel.querySelector('[data-csv]').href=`/api/public/reef-check/locations/${site.reef_location_id}/export.csv?${q}`
    panel.querySelector('[data-charts]').textContent='載入中…'
    try{
      const data=await request(`/api/public/reef-check/locations/${site.reef_location_id}/series?${q}`)
      if(mine!==generation||!isCurrent())return
      const selected=form.elements.site.value
      panel.querySelector('[data-charts]').innerHTML=data.charts.map(c=>{
        const chart={...c,series:c.series.filter(r=>!selected||String(r.site_id)===selected)}
        return `<section class="card"><h3>${esc(c.title)} <small>${esc(c.unit_label)}</small></h3>${c.period==='history'?(chart.series.some(r=>r.value!=null)?historyMarkup(chart.series):'<p>無資料</p>'):annualChartMarkup(chart)}</section>`
      }).join('')||'<p>此地點圖表均已隱藏。</p>'
    }catch(error){if(mine===generation&&isCurrent())panel.querySelector('[data-charts]').textContent=error.message}
  }
  panel.querySelector('[data-filter]').onsubmit=event=>{event.preventDefault();void load()}
  await load()
}
