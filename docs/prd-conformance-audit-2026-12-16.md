# PRD 符合度檢查 — 2026-12-16

## 結論與範圍

**目前版本已部署，但尚未完全符合最新 PRD，不能以 CI 綠燈代表整體驗收通過。** 活動編輯、短代碼保存、觀測合併及雙人核對已有實作與測試；圖表設定層級、年度篩選、比較 API、調查報告排序、氣溫來源追蹤及新版志工填報仍有缺口。

本次只讀檢查程式、規格、測試及開發站公開 API，並彙整同一輪先前的瀏覽器部署驗證。未修改程式、線上資料、活動代碼或執行資料移轉。只新增本檢查文件。

- 程式版本：`4dbe7faa5dd8d5ea6abcb64ce65a5f36789f1ce0`（`feat: backend review changes`）。
- [網站 PRD](https://github.com/e-info-taiwan/coast-monitoring-website/blob/main/prd/珊瑚觀測網站%20PRD.md)：0.9.26，2026-12-16；檢查時 blob SHA `dbc5dd38f805d032f1e0b45778785cadde28803c`。
- [Schema 規格](https://github.com/e-info-taiwan/coast-monitoring-website/blob/main/prd/珊瑚礁調查資料庫%20Schema%20規格（Reef%20Check）.md)：v1.18；檢查時 blob SHA `227f4a4530cf2e9b1360f8c639bd20c32338f69c`。
- Schema 第 9 章仍對應較舊的 PRD 0.9.13，包含六圖表、海溫及只在產碼時顯示等舊契約。衝突部分以最新 PRD 及使用者確認為準，不要求改回舊行為。
- 正式公開網站是另一個 repository；本次沒有完整驗收該站的地圖、比較畫面及所有設計稿。後端公開 API 的問題已可獨立確認。

狀態中的「已實作／測試通過」只涵蓋所列行為，不代表全部線上操作及實體裝置驗收完成。

## 優先處理的確認缺口

| 編號 | PRD 要求 | 現況與證據 | 修正驗收條件 |
|---|---|---|---|
| G01 | §3.3、3.9：依地點聚合資料，但每個樣點獨立控制十圖顯示 | `web/admin/site-workspace.js` 呼叫 `mountLocationCharts(site.reef_location_id)`；`internal/repository/location_charts.go` 寫入 `reef_location_chart_setting(location_id, chart_key)`，會影響整個地點；另有「地點與圖表」入口 | A 樣點關圖不改 B 樣點；A 的資料仍能出現在 B 已開啟的地點圖。補十圖有效設定、來源、還原預設及舊六圖設定移轉對照 |
| G02 | §6.7：沿用 `from_year/to_year`，相同年份代表單年圖表 | 線上 `from_year=2024&to_year=2024&chart_keys=substrate_cover` 回 200、0 列且 `year=2025`；改 `year=2024` 才回 40 列。`LocationSeries` 在未傳 `year` 時另取最新年度，造成雙重年度條件 | 使用 PRD 年度參數即可取得 2024 年資料；JSON、CSV 和圖表一致；與其他日期條件取交集 |
| G03 | §6.7：`chart_key` 精確選圖，與來源類型 `chart` 分開 | 線上 `chart_key=substrate_cover` 被忽略，回十圖、356 列；handler 只認 `chart_keys`。統計列 `chart=fish_density`，沒有獨立 `chart_key`；CSV 沿用舊統計列型別 | 固定並公布前後端共用契約；支援 PRD 參數或明確相容轉接，不靜默忽略；列及 CSV 保留來源類型、圖表識別、地點／樣點識別、物種／aggregate 語意 |
| G04 | §3.4：取消固定兩站比較 | 線上三站比較回 400「比較需剛好兩個不同樣點」；`internal/http/public_reef_handlers.go:95`、`:101` 仍限制兩站 | 多樣點 JSON／CSV 以同一篩選及統計邏輯比較；站數上限另確認，不沿用固定兩站 |
| G05 | §3.6、3.9：報告清單和最新報告依調查日期排序 | `survey_date` 欄位已新增，但 `internal/repository/site_display.go:99` 仍 `ORDER BY data->>'date'`，使用文章日期 | 以 `survey_date DESC NULLS LAST` 排序及選最新；缺日期列待補，不猜日期。測試文章日期與調查日期相反的案例 |
| G06 | §3.11：樣點可管理氣溫測站，觀測保存氣溫來源 | 已有 `cwa_air_station_id`、氣溫查詢及快取；樣點基本資料仍呼叫 `/admin/cwa-marine/stations`、儲存 `cwa_station_id`。填報主要只落存氣溫數值，沒有完整落存來源站／來源觀測時間／取得時間／自動或人工來源 | 樣點頁可編輯氣溫站；送出後逐值讀回來源資訊；人工改值有來源狀態；舊水溫及海溫紀錄不改意義 |
| G07 | §3.7：新填報送出必須有原始記錄板照片 | `ValidateHandboardPhotos` 對空陣列回成功；前端 `metaErrors()` 沒有照片缺漏檢查。圖片上傳已實作，但仍是選填 | 前後端皆拒絕新填報缺照片；歷史無照片維持缺值。各方法覆蓋、張數及檔案限制另確認 |
| G08 | §3.7：照片可追溯原檔，檔名含日期／樣點／深度／方法 | 上傳型別及 DB 寫入有樣點、日期、方法、圖片內容；原始檔名只留在前端狀態，沒有完整保存與指定輸出命名流程 | 保存原始名稱與觀測／方法關聯；下載及年度備份包含照片、可辨識檔名，不只上傳成功 |
| G09 | §3.7、7：志工與後台均禁止手機操作 | 後台已有 `device-access.js` 和測試；志工 `index.html`／`app.js` 沒有對應阻擋 | 手機進入兩個入口都顯示指定文字且無法操作；平板與桌面可用，公開網站手機仍可用 |
| G10 | §3.7：新版 Site Form、開始及結束時間、單值能見度 | 新填報仍允許空開始時間→`na`；表單仍最低／最高能見度，未完整對接新版 Site Form。參見 `web/public/reef-check/app.js:234–237`、`internal/service/reef_event_id.go` | 新填報時間必填與歷史 `na` 相容分開處理；依 Site Form 逐欄保存、讀回及匯出，不只新增畫面欄位 |
| G11 | §3.8：疑似同一氣瓶但開始時間不同，先交管理者判定 | 目前精確比對樣點／日期／時間／深度；時間不同直接另建 event，沒有疑似氣瓶衝突流程。`internal/repository/event_submission.go:68–88` | 保留既有精確合併；補疑似衝突、管理者選合併或分開、未處理禁止發布。不能將所有不同時間都直接合併 |
| G12 | §3.10：新版 event_id 也納入歷史識別移轉 | 新 event 已用 `RC_yyyymmdd_siteCode_hhmm_depth`；函式明確保留舊 ID，未發現歷史舊新 ID 對照及完整移轉流程，線上歷史 ID 仍為舊格式 | 先產生缺碼／碰撞／舊新 ID 對照清單，確認後交易式移轉所有關聯，不重新匯入或複製觀測 |
| G13 | §3.7、5：新版填報記錄板流程 | 還有「手板」「潛水資訊」用詞、泥下勾選、罕見生物／衝擊「本手板未列」及最後全份補零說明；最後核對白化仍可修改。`web/public/reef-check/app.js` 的 workflow、help、reviewLinePanel、toggle-bleach-point 等 | 依最新版逐項調整：記錄板／樣點資訊、固定必要列、僅罕見生物 Other、科導預設 NA＋原因、逐張補零、最後白化唯讀及草稿提示 |
| G14 | §6.2：型態排除原因可辨識 | migration 32 已排除混有未分類 HC 的整條 line，且不影響其他主要底質圖；但回應統一使用「無資料或缺少完整分類紀錄」，不能分辨混用排除、未調查及分母零 | 各原因有獨立 machine reason 與顯示訊息；補 HC=1、A=0、B=1、C=34 的指定案例 |
| G15 | 備份：整年原始 Excel＋照片 | 現有報表匯出最多 100 場，超過會明確拒絕；沒有驗到整年 Excel 與照片的完整備份流程。一般三格式報表不能當此功能已交付 | 支援全年分批／背景打包且不漏頁；核對全部場次、原始資料、照片與檔名；每月 GitHub 備份另待確認 |

### 圖表識別對照缺口

以下既有 key 不能直接當成 PRD 正式 key 已對齊，應有版本化相容策略，避免前端更新後取不到資料。

| 最新 PRD | 現行地點圖表 |
|---|---|
| substrate_cover | substrate_cover |
| indicator_fish_density | fish_density |
| grouper_size_density | grouper_size |
| indicator_invert_density | invert_density |
| clam_size_density | clam_size |
| environmental_impact | impact_level |
| hard_coral_morphology | coral_morphology |
| fish_size_density | fish_size |
| live_coral_history | live_coral_history |
| algae_cover_history | algae_history |

現行地點密度列的 `taxon_id`、`taxon_group`、`size_class`、`fish_size_mode` 留空，採 `butterfly` 等 aggregate key，但缺少完整輸出對照語意；`unit=impact_level` 也與原公開機器單位清單未對齊。不能只改前端標籤。

## 已有實作及其驗證邊界

| 項目 | 檢查結果 | 仍需注意 |
|---|---|---|
| 活動清單按日期降冪、年份／類型篩選 | 有程式、整合測試及先前開發站瀏覽器讀取驗證 | 換頁回頂端仍需完整瀏覽器情境覆測 |
| 活動獨立頁、預設草稿、新增活動／儲存／調查樣點 wording | 開發站表單已確認；無排序與手動活動狀態欄位；日期／時間拆分 | 類型名稱程式為 EcoDriver，最新 PRD 寫 EcoDiver，沿用先前使用者要求的拼字不能直接視為程式錯誤，需統一文件 |
| 活動三類與地點／樣點連動 | 珊瑚礁體檢採地點＋樣點；另外兩類自填地點且隱藏調查填報。瀏覽器與整合測試已檢查 | 舊活動一律預設 reef_check，講座／增能舊資料仍須分類對帳；野柳有同名兩筆樣點需確認 |
| 短代碼、離開再回來可複製、一般儲存不換碼、重發／停用 | migration 33＋`activity_editor_integration_test.go` 覆蓋保存、讀回、重發及公開回應不洩漏；22:00 預設在開發站表單已確認 | 舊 hash-only 代碼不可還原，需明確重發才會有可複製值。這輪沒有在線上新增活動後重登入測試，以免製造測試資料 |
| 日期／樣點／開始時間／深度的精確氣瓶合併、各方法分開 | service 與 repository 整合測試通過；完全相同、補件、衝突有處理；空時間視同一氣瓶符合先前確認 | 最新 PRD 的新填報時間必填及疑似時間衝突另見 G10、G11 |
| 兩位不同合格工作人員核對、後續修改保留核對、異動紀錄 | `survey_management_integration_test.go` 通過，含同人不得第二核對、停用帳號拒絕、修正後核對與歷史保留 | 不能據此宣稱新增的照片必填等發布完整性條件也已符合 |
| 觀測座標與樣點座標分開、缺觀測座標帶入樣點 | SubmitSurvey 有伺服器 fallback，整合測試通過 | 樣點本身缺座標時仍缺，不猜座標；20 個補值及所有主檔配對需另做資料對帳 |
| siteCode 欄位及新 event ID | 有格式／唯一性檢查與整合測試，缺碼會阻擋，不以樣點名拼 ID；HBG 已在開發站讀到 | 合界同名樣點等仍缺碼；新 ID 規則不代表歷史移轉完成 |
| 調查報告分類、既有文章關聯、各站隱藏／解除、64 字摘要 | 前後端與相關測試存在，樣點不直接建立報告；獨立 survey_date 已新增 | 排序未接 survey_date，見 G05 |
| 十圖固定項目及後端統計 | location chart 整合測試驗證項目數、段內先合計再算 SD／SE、0／NULL、不同日期／深度、撤回即反映及新物種不自動增加 | 控制層級、API key、年度／比較、來源欄位仍不合格，不能整組標完成 |
| 原始數字顯示、OT=10 與輸入 0 別名、NA 區分、白化狀態 | 既有程式及測試保留相應區分；不需把觀測 OT 分類重新匯入 | 最新 1a／1b／1c、9a／9b／9c 接受範圍與所有匯出需另外擴充契約測試，不由目前全綠推論完成 |
| 圖片上傳及管理端檢視 | 已有實際圖片解析、大小驗證、活動／樣點／方法範圍檢查與存取控管 | 必填、原檔名及備份仍未完成，見 G07、G08、G15 |

## 開發站只讀重現紀錄

基底：`https://coast-monitoring-dev-1011078206374.asia-east1.run.app/api/public/reef-check`。
下列為 2026-12-16 單次循序請求的端到端時間，包含網路成本，不是壓力測試。

| 路徑／條件 | HTTP | 結果 | 秒 |
|---|---|---|---:|
| `/compare?site_ids=102,151,8` | 400 | 比較需剛好兩個不同樣點 | 10.637 |
| `/locations/1/series?from_year=2024&to_year=2024&chart_keys=substrate_cover` | 200 | 0 列，回應年度仍 2025 | 7.708 |
| `/locations/1/series?year=2024&chart_keys=substrate_cover` | 200 | 40 列 | 6.523 |
| `/locations/1/series?year=2025&chart_key=substrate_cover` | 200 | 忽略單圖條件，十圖共 356 列 | 7.761 |

同一輪先前的讀取驗證：合界地點全部十圖 356 列約 6.6–7.7 秒；地點 CSV 356 列／25 欄約 7.393 秒。這只證明該次查詢低於 30 秒，尚未完成 PRD 指定的完整歷年、各篩選組合、多站比較、JSON／CSV 逐值一致、首次／重複／並發及查詢取消驗收。

## 測試與部署

本次重新執行：

```sh
node --test scripts/prd-db/*.test.mjs web/admin/tests/*.test.mjs \
  web/site/map-clusters.test.mjs web/public/reef-check/tests/*.cjs
```

結果：112 passed、0 failed、0 skipped。

```sh
GOCACHE=/tmp/coast-prd-audit-gocache \
REEF_DATA_TEST_DATABASE_URL='postgres://test@127.0.0.1/test?sslmode=disable' \
REEF_PGLITE_RUNNER="$PWD/scripts/prd-db/server.mjs" \
go test ./... -count=1 -timeout=180s
```

結果：所有 Go package 通過，exit code 0。Repository 整合測試啟用專案 PGlite 隔離 runner，套用專案 migrations；沒有連線修改線上資料庫。首次因預設 Go cache 目錄無寫入權限未能執行，改用 `/tmp` cache 後完整重跑成功。

同一輪先前已確認部署：

- [Cloud Build 0ce89a1d-b0ba-4418-ab94-2823dab50d8a](https://console.cloud.google.com/cloud-build/builds;region=global/0ce89a1d-b0ba-4418-ab94-2823dab50d8a?project=tnf-rc)：六步 SUCCESS，來源 commit `4dbe7fa`。
- Cloud Run `coast-monitoring-dev-00047-m56` 健康，100% 流量；image tag `4dbe7fa`。
- 程式在啟動 HTTP 前執行 migrations；新版成功啟動及欄位可用可佐證流程已進行，但本次沒有直接讀線上 `schema_migrations`／schema dump。不要將推論當作逐版 SQL 紀錄。

### 為何測試全綠仍有缺口

現有測試部分鎖定的是目前實作，例如 location chart 測試以 `SaveLocationChart`、`year` 及舊 key 為正確結果；尚未測「A 樣點關閉不影響 B」、PRD `from_year/to_year`／`chart_key`、三站比較、新填報缺照片拒絕及報告依 survey_date 排序。應先加入這些規格案例，再修實作，不能只重跑原有測試當最新 PRD 驗收。

## 尚未宣告通過的交付

1. **資料對帳**：631 人員、4,535 關聯、20 樣點座標、所有地點／siteCode／氣溫站配對、舊活動分類與缺調查日期。本次沒有全面查驗線上匯入明細，應列差異，不以 migration 檔存在當完成。
2. **報表視覺**：三種指定格式、舊場次、英文姓名／樣點 fallback、TaiBIF Raw_Code、軸標題、圖形位置／陰影／標籤及檔案日期，需實際下載並以相容試算表軟體逐份對樣本；現有 Go report 測試通過不能替代視覺驗收。
3. **統計細節**：硬珊瑚型態目前是各段比例再平均；PRD 表述為型態點數／A+B+C。需用各段分母不等案例鎖定正式聚合尺度，避免以等分母測資掩蓋差異。所有尺寸邊界與 aggregate 來源也須逐項對原始記錄板。
4. **公開前台／裝置**：另一個 repository 的正式前台、實體平板、手機禁止操作及完整活動→填報→雙人核對→發布→公開圖表流程，尚未整輪執行。
5. **PRD 明列待確認**：照片各方法覆蓋與限制、比較站數上限、短碼長度與防猜策略、未填報名截止政策、氣溫補抓／同步方式、小數深度與 siteCode 標準化、每月 GitHub 備份等，與已確定但未實作的需求分開追蹤。

建議先補 G01–G07 的契約及回歸案例，再處理新版填報／歷史移轉與備份；最後做正式前台、報表與裝置驗收。任何歷史 ID 或舊分類移轉，都先提供可審查的對帳結果，不能直接猜值批次改寫。

## 後續修正：志工填報頁手機阻擋

依使用者追加指示，G09 已在本機補齊：志工入口沿用後台 `device-access.js`，手機只顯示「請使用電腦、平板開啟」，不載入填報程式與資料主檔模組，因此不註冊填報操作、不讀寫本機草稿、不啟動填報 API 請求。電腦、iPad、Android 平板及窄視窗電腦仍啟動填報。

裝置模擬與既有填報測試共 17 項通過，包含 iPhone／Android 橫直向、手機桌面模式、iPad 桌面 UA、觸控筆電；Go `internal/http` 測試通過，涵蓋 `/`、`/public/reef-check/` 的頁面與阻擋腳本可用性。JavaScript 模組語法檢查及 `git diff --check` 通過。這是自動化模擬，尚未做實體裝置驗收；本次修正尚未 commit／push 或部署，前述線上基準仍為 `4dbe7fa`。

## 後續修正：年度篩選

依使用者追加指示，G02 已在本機修正。地點圖表指定 `from_year=2024&to_year=2024` 時，不再額外限制為最新年度。跨年、只有起年或訖年、明確全範圍、指定日期或場次集合，都依所給條件查詢並保留各場次；跨年回應的單一 `year` 為 NULL，不錯標成最新年度。既有 `year=` 保留相容性，與其他條件同時提供時仍取交集。無指定時間條件的預設單年圖表仍選最新已發布年度，歷年圖仍涵蓋完整範圍。

先加入資料庫回歸案例確認原版本失敗，再修復查詢；單年、跨年、單邊年份、無已發布資料、日期交集、舊日期、場次集合及既有 `year=` 相容案例均通過。HTTP 測試確認 JSON／CSV 傳入相同年度條件，非法或顛倒的年份兩者皆回 400，保留原本 0／NULL／更新時間的輸出測試。此次不改資料庫結構或觀測資料，不需要 migration；尚未 commit／push 或部署，線上 40 筆案例需在新版部署後覆驗。

## 後續修正：氣溫測站編輯與來源追蹤

G06 已在本機補齊：樣點設定改用氣溫測站搜尋清單，可指定或解除配對，記錄人工設定者與時間；非測站欄位的修改不覆寫配對來源。樣點列表同步顯示氣溫站，舊海溫欄位保留。

自動氣溫建立伺服器來源參照，保存測站代號／名稱、來源觀測時間、實際取得時間及樣點／日期／開始時間；送出、合併、雙人核對及發布均驗證參照。前端不能冒用參照修改站名或時間。人工改值轉為人工來源，原始來源保留在既有異動紀錄。更換測站不回寫既有觀測來源；舊資料來源不足時明示未記錄，不用現有配對猜補。

新增遷移 `000034_air_temperature_provenance.sql`，需要依既有遷移流程套用後啟用新版。Go 全套（含隔離資料庫）通過；前端與 PRD 回歸涵蓋自動來源送出、手動覆寫、0°C、缺站／缺時間及過期非同步回應。Chrome 本機以正式樣點元件配測試 API 實際驗證搜尋、更換、儲存及解除配對；隔離資料庫另驗證完整提交至發布及來源讀回。尚未 commit／push、執行線上遷移或部署；線上實測待部署後執行。
