import {mountImportMatches} from "./site-import-review.js"
import {siteDefaultsForm, readSiteDefaults} from "./site-defaults.js"
import { mountLocationCharts, mountSiteCharts } from "./location-workspace.js"
const esc = (v) =>
  String(v ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
const field = (name, label, value = "", type = "text") =>
  `<label class="form-field"><span>${esc(label)}</span><input name="${name}" type="${type}" ${type === "number" ? 'step="any"' : ""} value="${esc(value)}"></label>`
const area = (name, label, value = "") =>
  `<label class="form-field pc-wide"><span>${esc(label)}</span><textarea name="${name}">${esc(value)}</textarea></label>`
const select = (name, label, options, value) =>
  `<label class="form-field"><span>${esc(label)}</span><select name="${name}">${options.map(([v, l]) => `<option value="${esc(v)}" ${String(v) === String(value ?? "") ? "selected" : ""}>${esc(l)}</option>`).join("")}</select></label>`
const statusOptions = [
  ["draft", "草稿"],
  ["published", "發布"],
  ["archived", "封存"],
]
const numeric = (v) => (v === "" ? null : Number(v))
export function affectedSiteIDs(before, after) {
  return [...new Set([...before, ...after].map((x) => Number(x.site_id)))].sort((a, b) => a - b)
}
export function parseOptionalList(value, numbers = false) {
  if (value.trim() === "") return null
  if (value.trim() === "[]") return []
  return value.split(",").map((x) => (numbers ? Number(x.trim()) : x.trim()))
}

export async function openSiteWorkspace({ siteID, apiFetch, drawer, notify, onSaved }) {
  const [sites, display, profiles, annotations, articles, locations] = await Promise.all([
    apiFetch("/admin/sites"),
    apiFetch(`/admin/sites/${siteID}/display`),
    apiFetch("/admin/public-content/profile"),
    apiFetch("/admin/public-content/annotation"),
    apiFetch("/admin/public-content/article"),
    apiFetch("/admin/reef-locations"),
  ])
  const site = sites.find((x) => String(x.id) === String(siteID))
  if (!site) throw new Error("找不到樣點")
  const dirty = new Set()
  const revisions = new Map()
  const chartDirty = (key, changed) => { if(changed) dirty.add(`chart:${key}`); else dirty.delete(`chart:${key}`) }
  const form = (id, title, body) =>
    `<form data-form="${id}" class="editor-form pc-form"><h3>${esc(title)}</h3><div class="pc-grid">${body}</div><p role="status" data-result></p><div class="editor-actions sw-actions"><button class="primary-button" type="submit">儲存${esc(title)}</button></div></form>`
  const basic = [
    field("name_zh", "中文名稱", site.name_zh),
    field("name_en", "英文名稱", site.name_en),
    field("site_code", "樣點代碼（siteCode）", site.site_code),
    field("region", "分區", site.region),
    field("county", "縣市", site.county),
    field("location", "鄉鎮區／位置", site.location),
    `<fieldset class="pc-wide"><legend>所屬調查地點（可多選、可留空）</legend>${(locations||[]).map(l=>`<label><input type="checkbox" name="reef_location_ids" value="${l.id}" ${(site.reef_location_ids || [site.reef_location_id]).includes(l.id)?'checked':''}>${esc(l.name)}</label>`).join('')}</fieldset>`,
    area("historical_aliases", "歷史英文名稱／別名（每行一個，僅供匯入配對）", (site.historical_aliases||[]).join("\n")),
    select("is_approved", "核定公開樣點", [["true","已核定"],["false","歷史主檔／尚未核定"]], String(site.is_approved)),
    field("latitude", "緯度", site.latitude, "number"),
    field("longitude", "經度", site.longitude, "number"),
    select(
      "is_active",
      "啟用",
      [
        ["true", "啟用"],
        ["false", "停用"],
      ],
      String(site.is_active),
    ),
    `<label class="form-field pc-wide">搜尋氣溫測站<input type="search" id="sw-station-search" placeholder="站名或站號"><select name="cwa_air_station_id" id="sw-station"><option value="${esc(site.cwa_air_station_id || "")}">${esc(site.cwa_air_station_name || site.cwa_air_station_id || "未設定")}</option></select></label><p class="pc-wide" id="sw-station-status" role="status">設定來源：${esc(({manual:"人工指定",imported:"匯入對照",unknown:"未記錄"})[site.cwa_air_station_source] || "未記錄")} ${esc(site.cwa_air_station_updated_at || "")}</p><button type="button" id="sw-sync">重新載入測站清單</button><p id="sw-sync-status" role="status"></p>`,
  siteDefaultsForm(site.site_defaults),
  ].join("")
  const contentBody =
    select(
      "kind",
      "內容種類",
      [
        ["profile", "樣點介紹"],
        ["annotation", "事件註記"],
      ],
      "profile",
    ) +
    select("content_id", "編輯內容", [["", "新增草稿"]], "") +
    field("title", "標題") +
    area("summary", "說明") +
    field("date", "原文／事件日期（未知可空白）", "", "date") +
    field("end_date", "事件結束日期", "", "date") + select("event_type", "事件類型", [["unconfirmed_bleaching","尚待確認白化"],["heat_bleaching","高溫白化"],["typhoon","颱風"],["cold","寒害"]], "unconfirmed_bleaching") +
    field("source_url", "事件查證來源", "", "url") +
    field("image_url", "圖片網址", "", "url") +
    select("publication_status", "發布狀態", statusOptions, "draft")
  drawer.open({
    eyebrow: "調查樣點",
    title: site.name_zh,
    subtitle: "各區獨立儲存；其他區的修改會保留。",
    guard: () => !dirty.size || window.confirm("此樣點仍有未儲存修改，確定離開？"),
    html: `<div class="site-workspace"><section class="pc-form-section">${form("basic", "基本資料", basic)}<details><summary>匯入樣點待對應</summary><div id="sw-import-matches"></div></details></section><section class="pc-form-section"><h2>公開資訊與報告</h2>${form("content", "公開內容", contentBody)}<h3>調查報告</h3><p class="meta-line">僅關聯既有調查報告；新增或修改文章請至「文章連結」。隱藏與解除關聯只影響本站。</p><div id="sw-reports"></div><div class="pc-grid">${select("report_article", "關聯既有調查報告", [["", "請選擇"], ...articles.filter((a) => a.data.category === "observation_report").map((a) => [a.id, a.data.title])], "")}<button type="button" id="sw-add-report">關聯至本站</button></div><p id="sw-report-result" role="status"></p></section><section class="pc-form-section"><h2>圖表顯示</h2><div id="sw-location-charts"></div></section></div>`,
    bind(body) {
      const mark = (f) => {
        const key = f.dataset.form
        dirty.add(key)
        revisions.set(key, (revisions.get(key) || 0) + 1)
      }
      const bindForm = (f, save) => {
        f.addEventListener("input", () => mark(f))
        f.addEventListener("change", () => mark(f))
        f.onsubmit = async (event) => {
          event.preventDefault()
          const button = f.querySelector('[type="submit"]'),
            result = f.querySelector("[data-result]"),
            revision = revisions.get(f.dataset.form)
          button.disabled = true
          try {
            await save(new FormData(f), f)
            if (revisions.get(f.dataset.form) === revision) dirty.delete(f.dataset.form)
            result.textContent = "已儲存；其他區修改保留。"
            onSaved?.()
          } catch (error) {
            result.textContent = error.message || "儲存失敗"
          } finally {
            button.disabled = false
          }
        }
      }
      void mountImportMatches(body.querySelector("#sw-import-matches"),sites,apiFetch)
      const basicForm = body.querySelector('[data-form="basic"]')
      bindForm(basicForm, async (f) => {
        const input = Object.fromEntries([...f].filter(([key])=>!key.startsWith("defaults.")))
        input.site_defaults=readSiteDefaults(f)
        delete input["undefined"]
        for (const key of ["latitude", "longitude"]) input[key] = numeric(input[key])
        input.is_active = input.is_active === "true"
        input.is_approved = input.is_approved === "true"
        input.reef_location_ids = f.getAll("reef_location_ids").map(Number)
        input.historical_aliases = String(f.get("historical_aliases")||"").split("\n").map(x=>x.trim()).filter(Boolean)
        if (JSON.stringify(input.reef_location_ids) !== JSON.stringify(site.reef_location_ids || []) && [...dirty].some(key=>key.startsWith('chart:'))) throw new Error("請先儲存尚未完成的圖表設定，再變更上層地點。")
        // Unrelated saves never turn an automatic/unknown mapping into manual.
        if (!basicForm.querySelector('[name="cwa_air_station_id"]').dataset.changed) delete input.cwa_air_station_id
        const saved = await apiFetch(`/admin/sites/${siteID}`, { method: "PATCH", body: input })
        const previousLocation = JSON.stringify(site.reef_location_ids)
        Object.assign(site, saved)
        if (previousLocation !== JSON.stringify(site.reef_location_ids)) void mountAllCharts()
        delete basicForm.querySelector('[name="cwa_air_station_id"]').dataset.changed
        body.querySelector("#sw-station-status").textContent =
          `設定來源：${({manual:"人工指定",imported:"匯入對照",unknown:"未記錄"})[site.cwa_air_station_source] || "未記錄"} ${site.cwa_air_station_updated_at || ""}`
      })
      let stations = []
      const stationSelect = body.querySelector("#sw-station")
      const renderStations = () => {
        const value = stationSelect.value,
          query = body.querySelector("#sw-station-search").value.toLowerCase()
        const rows = stations.filter((s) => s.id === value || `${s.id} ${s.name_zh}`.toLowerCase().includes(query))
        stationSelect.innerHTML = `<option value="">不設定測站</option>${rows.map((s) => `<option value="${esc(s.id)}" ${s.id === value ? "selected" : ""}>${esc(s.name_zh)} (${esc(s.id)}) · ${esc(s.station_type === "cwb" ? "氣象站" : "自動氣象站")}</option>`).join("")}`
        if (value && !rows.some((s) => s.id === value)) {
          const option = document.createElement("option")
          option.value = value
          option.textContent = `目前對應 ${value}（清單未提供）`
          option.selected = true
          stationSelect.append(option)
        }
      }
      const loadStations = async () => {
        try {
          stations = await apiFetch("/admin/cwa-air/stations")
          renderStations()
        } catch (error) {
          body.querySelector("#sw-station-status").textContent = `測站清單載入失敗：${error.message}`
        }
      }
      body.querySelector("#sw-station-search").oninput = renderStations
      function stationStatus() {
        const station = stations.find(s => s.id === stationSelect.value)
        body.querySelector("#sw-sync-status").textContent = station
          ? `最近取得資料：${station.last_fetched_at || "尚無紀錄"}。氣溫依調查日期與時間查詢。`
          : "尚未指定氣溫測站；填報時可手動輸入氣溫。"
      }
      stationSelect.onchange = () => { stationSelect.dataset.changed = "true"; stationStatus() }
      body.querySelector("#sw-sync").onclick = async () => {
        const button = body.querySelector("#sw-sync")
        button.disabled = true
        try { await loadStations(); stationStatus() } finally { button.disabled = false }
      }
      void loadStations().then(stationStatus)

      const contentForm = body.querySelector('[data-form="content"]')
      let current = null
      const all = [...profiles, ...annotations]
      const choices = () => {
        const kind = contentForm.elements.kind.value
        return all.filter(
          (c) =>
            c.kind === kind && (Number(c.site_id) === Number(siteID) || (c.data.site_ids||[]).includes(Number(siteID)) || (c.data.location_ids||[]).some(id=>(site.reef_location_ids||[]).includes(id))),
        )
      }
      function renderContentOptions() {
        contentForm.elements.content_id.innerHTML = `<option value="">新增草稿</option>${choices()
          .map((c) => `<option value="${c.id}">${esc(c.data.title)} · ${esc(c.publication_status)}</option>`)
          .join("")}`
      }
      function fillContent() {
        current = choices().find((c) => String(c.id) === contentForm.elements.content_id.value) || null
        for (const key of ["title", "summary", "date", "end_date", "event_type", "source_url", "image_url"])
          contentForm.elements[key].value = current?.data[key] || ""
        contentForm.elements.publication_status.value = current?.publication_status || "draft"
        dirty.delete("content")
      }
      contentForm.elements.kind.onchange = () => {
        if (dirty.has("content") && !window.confirm("切換內容會捨棄此內容尚未儲存的修改，確定？")) {
          contentForm.elements.kind.value = current?.kind || "profile"
          return
        }
        renderContentOptions()
        fillContent()
      }
      contentForm.elements.content_id.onchange = () => {
        if (dirty.has("content") && !window.confirm("切換內容會捨棄此內容尚未儲存的修改，確定？")) {
          contentForm.elements.content_id.value = current?.id || ""
          return
        }
        fillContent()
      }
      renderContentOptions()
      fillContent()
      bindForm(contentForm, async (f) => {
        const kind = String(f.get("kind")),
          data = { ...current?.data }
        for (const key of ["title", "summary", "date", "end_date", "event_type", "source_url", "image_url"])
          data[key] = f.get(key)
        if(kind==="annotation"){ data.site_ids=[...new Set([...(data.site_ids||[]),Number(siteID)])];if(!data.event_type)data.event_type="unconfirmed_bleaching" }
        if (!["profile", "annotation"].includes(kind)) throw new Error("調查報告請至文章連結管理，本站僅提供關聯功能")
        if (f.get("publication_status") === "archived" && !window.confirm("確定封存此內容？")) throw new Error("已取消")
        const saved = await apiFetch(`/admin/public-content/${kind}${current ? `/${current.id}` : ""}`, {
          method: current ? "PATCH" : "POST",
          body: {
            kind,
            site_id: Number(siteID),
            data,
            publication_status: f.get("publication_status"),
            version: current?.updated_at || "",
            confirm: true,
          },
        })
        const index = all.findIndex((x) => x.id === saved.id)
        if (index >= 0) all[index] = saved
        else all.push(saved)
        current = saved
        renderContentOptions()
        contentForm.elements.content_id.value = saved.id
        contentForm.elements.publication_status.value = saved.publication_status

      })
      let links = display.report_links || []
      function renderLinks() {
        body.querySelector("#sw-reports").innerHTML =
          links
            .map(
              (l) =>
                `<div class="pc-form-section sw-report"><b>${esc(articles.find((a) => a.id === l.article_id)?.data.title || `報告 ${l.article_id}`)}</b><p class="meta-line">調查日期：${esc(articles.find((a) => a.id === l.article_id)?.data.survey_date || "未記錄")}</p><div class="sw-actions"><button type="button" data-report-toggle="${l.article_id}">${l.is_visible ? "在本站隱藏" : "在本站顯示"}</button><button type="button" data-report-remove="${l.article_id}">解除本站關聯</button></div></div>`,
            )
            .join("") || "<p>尚無關聯報告</p>"
      }
      async function changeLink(input) {
        await apiFetch(`/admin/sites/${siteID}/reports`, { method: "PATCH", body: input })
        const d = await apiFetch(`/admin/sites/${siteID}/display`)
        links = d.report_links || []
        renderLinks()
      }
      body.querySelector("#sw-reports").onclick = async (event) => {
        const button = event.target.closest("button")
        if (!button) return
        const id = Number(button.dataset.reportToggle || button.dataset.reportRemove),
          link = links.find((l) => l.article_id === id)
        button.disabled = true
        try {
          await changeLink({ ...link, is_visible: !link.is_visible, remove: Boolean(button.dataset.reportRemove) })
        } catch (e) {
          body.querySelector("#sw-report-result").textContent = e.message
          button.disabled = false
        }
      }
      body.querySelector("#sw-add-report").onclick = async () => {
        const id = Number(body.querySelector('[name="report_article"]').value)
        if (!id) return
        try {
          if (links.some((l) => l.article_id === id)) throw new Error("此報告已關聯本站")
          await changeLink({ article_id: id, is_visible: true })
        } catch (e) {
          body.querySelector("#sw-report-result").textContent = e.message
        }
      }
      renderLinks()
      async function mountAllCharts(){
        const host=body.querySelector("#sw-location-charts")
        host.innerHTML=`<div data-site-charts></div>${(site.reef_location_ids||[]).map(id=>`<div data-location="${id}"></div>`).join('')}`
        await mountSiteCharts(host.querySelector('[data-site-charts]'),siteID,apiFetch,chartDirty)
        for(const id of site.reef_location_ids||[]) await mountLocationCharts(host.querySelector(`[data-location="${id}"]`),id,apiFetch,(key,changed)=>chartDirty(`${id}:${key}`,changed))
      }
      void mountAllCharts()
      notify?.({ tone: "info", title: "各區可獨立儲存，草稿不會連帶發布。", id: "site-workspace" })
    },
  })
}
