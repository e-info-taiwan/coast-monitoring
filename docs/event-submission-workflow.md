# Reef Check 調查管理：提交、審核與版本發布

## 單一入口

「Reef Check 調查管理」合併原觀測資料與調查發布入口，同一列表可篩選場次、審核狀態及發布狀態。舊的 `#public_content:event` 連結會導向 `#reef_data`。正式觀測仍可檢視與下載；所有修改透過 submission 進行。

- 已發布且沒有待處理草稿：主要操作為「修改」。
- 已發布且有修改：操作為「處理修改草稿」，公開網站仍顯示原版本。
- 未發布：依狀態提供「第一位核對」、「第二位核對」或「發布」。

## 資料與流程

`event` 與其觀測明細保存正式版本，`event_submission` 保存每位填寫者的紀錄。`event_working_result` 保存本輪合併結果，編輯、合併與另一位管理員確認均不會覆寫正式明細。

1. 潛水員提交獨立紀錄；相同樣點、日期、時間及深度共用場次，也可以明確填入同活動的既有場次編號。
2. 「修改」會從當前資料庫明細建立完整 submission，而非直接使用可能過期的最後送出快照。草稿表單可修改數值、場次時間、環境資訊、備註與記錄者，0 與 NA 分開保存。
3. 每次儲存修改都新增一筆以 `supersedes_id` 關聯舊紀錄的 submission，原紀錄不覆寫；只將本輪未被取代的紀錄納入合併。
4. 無衝突的提交會自動整合成候選草稿，但不計為人工核對。管理員逐項選用或修正衝突，第一次儲存合併結果即記錄第一位核對。記錄者姓名取聯集，數值不自動加總或平均。資料完整性在隔離的資料庫 savepoint 驗證，驗證後回滾測試寫入，將結果存入 `event_working_result`，記錄合併者。
5. 另一位管理員確認待發布結果，後端及資料庫約束都禁止合併者自行確認。
6. 發布時檢查審核版本、正式資料基準與確認狀態，於同一交易內寫入正式明細並發布。任何失敗都回滾；公開讀者會看到完整舊版本或完整新版本。

公開版本的時間戳在審核期間保持不變。重新發布後進入下一個 `submission_generation`，舊紀錄與稽核歷程仍保留，不會與下一次修改重複合併。新 submission 或草稿修改會重建本輪候選結果，但保留已記錄的第一、第二位核對者與核對時間；有衝突時清除候選結果，阻擋發布，保留原公開版本。直接修改已發布觀測、參與人員或刪除已發布場次的舊 API 會拒絕操作，導引使用草稿流程。

## 2026-12-29：不同時間的氣瓶歸屬核對

同一活動、樣點、日期及深度出現不同時間的新投稿時，建立 `reef_event_identity_review` 候選，不只憑時間自動認定為不同氣瓶。歸屬尚未確認時禁止發布。

管理員透過 `POST /api/admin/reef-check-data/events/{id}/identity` 送出 `{version,target_event_id}`：target_event_id=0 確認分開；正數代表將未發布的來源整合至該候選。交易中重新檢查目標的樣點、日期、深度、活動及封存狀態，過期版本或歸屬改變回報衝突。

整合保留所有原始投稿及來源氣瓶，以 `source_kind=identity_transfer`、`supersedes_id` 在目標建立本輪有效投稿的後繼紀錄，來源封存。舊輪次及已被取代的資料不重新加入候選。照片隨原始 payload 保留，原始 Excel 同時保留來源及目標關聯；年度備份可追查兩者。整合後仍須處理欄位衝突、完整性檢查及兩人核對。

## 既有草稿遷移

Migration `000025_submission_revisions.sql` 會從既有 `publication_status='draft'` 場次的實際資料重建 submission，標記 `source_kind='migrated_draft'`，以唯一的 `migration_key` 防止重複遷移。已有本輪提交但仍有舊正式草稿明細的待審場次，也會保留該明細為獨立來源供比較。

- 不推測提交者，未知 `submitted_by` 保留 NULL。
- 保存 0、NULL／NA、原始手板代碼、歷史單位、記錄者，以及完整原始明細 `source_snapshot`；不保存活動存取代碼。
- 遷移不刪除原始 event、穿越線或觀測資料。這些明細可作參考，草稿工作流以 submissions 為準。
- 已發布資料不會自動改成草稿或被假設為已確認；原有發布狀態保留，只有開始修改才建立新 submission。
- 舊版已合併或已確認但未發布的結果會轉存待發布結果，保留原審核者。
- 不足以通過完整性驗證的歷史草稿，須補齊有效資料後才能合併與發布；不以 0 填補缺漏。可透過志工手板以同場次編號補交觀測。

重新發布保留未修改的觀察者關聯、海溫來源、原始手板代碼及附帶目擊資料；合併與確認者不會被當作原始觀察者。

## API 與部署

- `POST /api/admin/reef-check-data/events/{id}/edit`：`{version}`，建立或開啟修改草稿，回傳 `submission_id`。
- `PATCH /api/admin/reef-check-data/events/{id}/submissions/{submission}`：`{version,resolutions}`，新增取代版本，保留原提交。
- `GET /api/admin/reef-check-data/events/{id}/merge`：本輪來源、差異、待發布結果、權限與版本。
- `POST /api/admin/reef-check-data/events/{id}/merge`：`{version,resolutions}`。
- `POST /api/admin/reef-check-data/events/{id}/confirm`：`{version}`，僅非合併者的管理員可確認。
- `PATCH /api/admin/reef-check-data/events/{id}/publication`：發布時帶 `{publication_status:"published",version,confirm:true}`，版本過期會拒絕。

Migration 需先於新版查詢生效。服務啟動時會依序自動執行未套用的 migrations；也可對明確指定的 `DATABASE_URL` 執行 `go run ./cmd/migrate`。本次修改不需要重寫已部署的 `000024`。

```sh
go test ./...
REEF_DATA_TEST_DATABASE_URL='<isolated migrated PostgreSQL DSN>' go test ./internal/repository -count=1
node --test web/admin/tests/*.test.mjs scripts/prd-db/*.test.mjs
```

## 2026-12-15：樣點代碼與新場次 ID

新建立的場次統一由後端使用正式樣點 `site.site_code` 產生
`RC_yyyymmdd_siteCode_hhmm_depth`，志工填報頁同步預覽相同格式：

- 後壁湖花園：`RC_20261028_HBG_0930_5`。
- 時間未記錄：`RC_20261028_HBG_na_5`；00:00 則為 `0000`，不等同未記錄。
- 深度以公尺數值表示，例如 `5`、`5.5`，不附加 `m`。
- 不從中英文樣點名稱推導代碼，不為重複 ID 添加流水尾碼。
- 同樣點／日期／時間／深度的後台新增回報衝突；志工重複填報加入既有場次。
- 樣點 API 的讀取與寫入欄位為 `site_code`，後台「樣點設定 → 基本資料」可維護；缺少代碼時拒絕新建場次。

部署須先依既有流程執行 `go run ./cmd/migrate`，套用
`000026_site_code.sql` 後再啟用新版程式。此遷移依 2026-12-15 提供的
「台灣珊瑚礁體檢siteCode_氣溫測站對照表.csv」收錄 57 筆正式對照，
僅更新中／英文名稱可唯一對應的既有樣點。找不到或對應有歧義者不猜測，
部署後可用以下唯讀查詢檢查待補代碼：

```sql
SELECT id, name_zh, name_en FROM site
WHERE is_active AND site_code IS NULL ORDER BY id;
```

對照表的氣溫測站不覆寫海溫測站；座標亦不在此遷移的更新範圍。
既有場次 ID、歷史匯入檔內的 ID、穿越線關聯與已提交回執維持原值。
樣點改名或補上 siteCode 不會批次重編歷史 ID。

## 2026-12-15：調查管理驗收補強

- 氣瓶依開始時間識別；空白與 `na` 都是未記錄，同日、樣點及深度共用一個氣瓶。不同調查方法以各自 transect 保存；同一方法的點位／物種依項目身分合併，不重複新增。不加總或平均衝突數值。配對跨越 survey 的開始日期，歷史多日出動不會另建同一氣瓶。明確指定場次編號也須符合日期、樣點、時間、深度及活動。
- 新增與發布均保留未記錄時間；資料完整性檢查接受 `na`，不虛構時刻。既有重複場次會回報衝突，交由管理員核對。
- `merged` 顯示「待第二位核對」，`confirmed` 顯示「兩位核對完成」。後端重新查驗核對者是啟用中的管理員，禁止同一人擔任兩位。核對後／發布後修正數值保留核對紀錄，仍須明確發布才更新公開資料。
- 草稿改以工作區完整頁面編輯，保留返回調查列表。歷程包含原始提交、各次取代版本、修改人員、核對者、時間與版本快照。
- 觀測座標放在 `reef_check_entry_metadata.latitude/longitude`，與 `site` 座標分離。志工未提供兩者時由後端填入樣點座標；任一單獨缺漏仍拒絕。樣點也沒有座標時維持 NULL。
- 移除底質數字／代碼切換，核對介面保留手板數字與白化標記；資料庫分類及各報表轉換規則維持各自用途。

### 氣溫來源

`000028_air_stations.sql` 依交付 CSV 建立 20 個氣溫測站及 57 個 siteCode 配對。
`site.cwa_air_station_id` 與既有海象測站欄位分離。查詢氣象署 CODIS 當日逐時氣溫，
使用開始時間前後一小時內最近的有效值；保留有效 0，排除缺值／異常品質旗標。
沒有時間、配對或有效觀測時提示手動輸入，不跨日期、不改用其他測站。
手動氣溫優先，前端自動填值會在日期、樣點或時間更動時清除重查。
手板水溫僅保留手動輸入，不再預設自動抓海溫；歷史海溫及來源保留。

- 志工：`POST /api/public/reef-check/entry-environment`，驗證活動範圍。
- 管理員：`GET /api/admin/reef-check-data/air-temperature?site_id=…&date=…&time=…`。
- 回應值為 `air_temperature_c`、`station_id`、`station_name`、`observed_at`、`source`、`message`。
- CODIS 查詢上限 8 秒並傳遞取消訊號；按測站／日期快取 1 小時。來源失敗回傳錯誤，不冒充成功空資料。

### 手板照片

`POST /api/public/reef-check/handboard-photos` 接受 multipart 的 `photo`、`activity_code`、
`site_id`、`survey_date`、`method`。檢查活動範圍及真實圖片內容；支援 JPEG／PNG，
每張 5 MB、2,000 萬像素，每份志工提交最多 8 張。合併後最多 64 張。
照片存於 PostgreSQL bytea，避免 Cloud Run 暫存磁碟重啟遺失。
提交的 `handboard_photos` 僅存 `{id,method}`，後端再次驗證照片的活動／樣點／日期／方法。
照片以 ID 取聯集並保留歷史關聯，後台登入管理員才可讀取圖片，不產生公開圖片 URL。
移除尚未送出的照片只移除本機草稿關聯；已上傳但未提交的圖片不會自動清除。

### 部署與驗證

依既有遷移流程先套用 `000026`–`000029` 再啟用新版。本地測試不代表已套用線上 DB。

新增驗收涵蓋：同氣瓶無時間合併、歷史多日 survey 配對、跨方法自動整合、衝突保留、
觀測座標回填與獨立保存、圖片格式／範圍／發布後保留、停用核對者拒絕、自我核對拒絕、
第一位核對後修改仍待第二位、兩位核對後修改及再次發布保留原核對紀錄。

## 地點層級圖表（2026-12-15）

先套用 `000030`–`000032`：新增 `reef_location`、`site.reef_location_id`、固定圖表與指標主檔、地點顯示設定及限縮 transect 的統計函式。`site.location` 保留鄉鎮區文字；一般觀測的 `locations` 資料表不變。

地點配對來源為「海洋網站樣點下拉選單與組合」的「樣點名稱與地點組合」分頁（spreadsheet `16sCU0uGNeT_YHa0rBi_FdoSSicXVFKcGvJGr6D8jI2g`，gid `1800300389`），共 38 筆。依中英文名稱唯一匹配；對照表未列或名稱有歧義者維持未配對，後台可選擇上層地點。不得以行政區或測站推定圖表分組。siteCode 使用 `000026` 的 57 筆對照；兩份交付 CSV 中後壁湖花園有 HBB／HBG 差異，使用者確認採較新氣溫測站對照表的 **HBG**。

後台「地點與圖表」可新增／改名地點，分別顯示／隱藏十張圖表；「調查樣點」基本資料可編輯 siteCode 及所屬地點，並顯示同地點共用的十張設定。移除獨立「活珊瑚共用群組」操作區。舊 site/group 設定與原始統計 API 留存相容性，新的地點圖表不套用舊共用群組。

### 給前端的地點 API

- `GET /api/public/reef-check/locations`：地點主檔。
- `GET /api/public/reef-check/locations/{id}/display`：地點、所屬啟用樣點、已發布觀測年度、可見圖表與固定指標順序。
- `GET /api/public/reef-check/locations/{id}/series`：同一份結構加各圖表的 `series` 與 `availability`。
- `GET /api/public/reef-check/locations/{id}/export.csv`：與 JSON 共用統計結果，保留圖表 key、樣點、場次、日期時間、深度、單位、平均、SD、SE、n、缺值原因、資料更新時間。

篩選：`year` 只選擇單一年度／進階圖表（未指定時用該地點最新已發布年度）；`from_year`／`to_year`、`depth_m`、`survey_date`、`event_id`／`event_ids`、`site_id` 對所有圖表取交集。未指定起訖年份，歷年圖表取完整歷史；每次調查保留獨立場次，各樣點及深度分別呈現。`chart_keys` 可選下列固定圖表，逗號分隔。

| chart_key | 圖表 | 固定項目數 | 單位 |
| --- | --- | --- | --- |
| substrate_cover | 底質覆蓋率 | 10 | percent（%） |
| fish_density | 指標性魚類族群密度 | 10 | individuals_per_100m2 |
| grouper_size | 石斑魚尺寸分布 | 5 | individuals_per_100m2 |
| invert_density | 指標性無脊椎動物族群密度 | 10 | individuals_per_100m2 |
| clam_size | 硨磲貝尺寸分布 | 6 | individuals_per_100m2 |
| impact_level | 環境衝擊 | 5 | impact_level（0–3 級） |
| coral_morphology | 硬珊瑚型態佔比 | 3 | percent（百分比堆疊圖） |
| fish_size | 魚類尺寸分布 | 10 | individuals_per_100m2 |
| live_coral_history | 歷年活珊瑚覆蓋率 HC＋SC | 1 | percent |
| algae_history | 歷年藻類覆蓋率 NIA | 1 | percent |

各列 `chart` 為上表 chart_key、`key` 為該圖固定指標 key。分組指標可能由多個正式物種相加，不能將 key 當作 taxon_id。完整清單與順序由 `indicators` 回傳；新物種不自動加入。`availability` 依是否存在有效統計值決定，全部無效時顯示「無資料」，有效零值保留。

每段為一個樣本，先在段內合併必要的尺寸成員，再算平均／樣本 SD／SE。缺少任一必要成員或記為 NA，該段不計入 n；n<2 無 SD／SE。不把總數平均直接相加來推導 SD。石斑未分體長合計無法分辨 ≥30／<30，兩項維持缺值。歷史未標體長的蝴蝶魚／笛鯛，在同 transect 確實存在小型列時才可識別為大型列；未分類 HC 不推估 A／B／C。硬珊瑚型態以已分類 HC 點為分母，含未分類 HC 的場次不提供該圖。環境衝擊沿用現有件數分級規則（0→0、1→1、2–4→2、≥5→3），歷史分級保留原值。

只有已發布事件與啟用樣點提供公開統計。讀取無長期快取，發布／撤回／修改後重新讀取即更新。查詢限縮地點、場次與 transect，歷年資料僅計算歷年圖表；API 整體上限 20 秒、SQL statement_timeout 18 秒，錯誤不回成功空集合。


## 活動內容編輯（2026-12-15）

部署前依序套用至 `000033_activity_editor.sql`。活動新增／編輯使用獨立頁面；「新增活動」、「儲存」、「調查樣點」採新版文案，新增仍由後端固定建立草稿。活動日期降冪排序與年度／活動類型篩選保留，活動表單不再提供人工排序及活動狀態。

- `data.recruitment_type`：`reef_check`（珊瑚礁體檢）、`ocean_lecture`（海洋講座）、`ecodiver`（EcoDriver 增能）。舊 public/internal 先轉為 reef_check，管理者可依內容調整；舊客戶端輸入保留相容性。
- 珊瑚礁體檢使用 `data.reef_location_id` 及 `site_ids`。地點選擇使用 Reef Check 地點主檔，後端驗證所有樣點屬於所選地點，`location` 名稱由主檔帶入。舊活動僅在既有樣點全屬同一地點時自動補配對；其他情況由管理者選擇。
- 海洋講座／EcoDriver 的 `location` 為自由文字，隱藏調查填報及樣點區塊，送出時清除 `site_ids`、`reef_location_id`、`expires_at` 並停用填報。後端拒絕非調查活動啟用填報，或以重發操作重新開啟。
- 開始、結束、報名截止及代碼失效均分成日期與文字時間欄，時間為 24 小時制 `HH:mm`，以台灣時區 RFC 3339 儲存。新增 `data.registration_deadline`（可空白）；公開行事曆以截止時間及活動結束時間判斷報名連結，未設定截止時以活動結束為準。
- 啟用填報且未指定 `expires_at` 時，後端預設活動結束當天 22:00（UTC+8）。前端隨結束日期帶入預設值，使用者手動修改後不再覆蓋。報名截止與填報截止是獨立設定。
- 新活動代碼採 `RC-` 加 10 位隨機 Base32 字元；驗證仍使用雜湊，驗證 API 加上請求頻率限制。`reef_check_activity.code_value` 僅保存新建立／重發的原碼，供已登入工作人員的活動內容 API 取回 `entry_code`，回應禁止快取。公開內容、公開代碼驗證及稽核紀錄均不回傳原碼。一般儲存不更換代碼；重發後舊碼失效，停用後拒絕填報。
- 舊代碼只有雜湊，無法還原，遷移不自動更換或停用它。需由管理者重發一次，之後重新整理／離開頁面再回來都可再次複製。

驗證包含三種表單、地點連動與跨地點拒絕、日期時間及手動期限、草稿預設、短碼及重新讀取、重發／停用／過期、公開 API 與稽核不洩漏代碼。Chrome 使用本機測試 API 驗證建立、重新整理後複製、類型切換與儲存；資料庫整合測試使用隔離 PGlite，未寫入線上資料。
