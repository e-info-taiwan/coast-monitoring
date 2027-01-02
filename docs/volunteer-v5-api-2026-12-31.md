# 志工 v5 投稿與同氣瓶續填 API

依 2026-12-29 v3 分工規格 V01–V03、B06、B09。前端不需改用舊版 payload；公開與登入投稿皆接受 `reefcheck-web-v4`、`reefcheck-web-v5`。舊 v4 驗證、歷史白化附表與資料維持相容。前端 v5 記錄板讀取 config 的 `entry_boards["reefcheck-web-v5"]`；預設 `entry_board` 保留 v4 供舊頁面使用。

## 1. 驗證並取得可續填氣瓶

`POST /api/public/reef-check/activities/verify`

```json
{"code":"使用者輸入的活動代碼"}
```

保留既有頂層 `id`、`entry_config_id`、`activity_id`、`name`、`start_date`、`end_date`、`site_ids`、`is_active`，新增 `events` 陣列。空活動為 `events: []`。

需要更新狀態時，可重新呼叫 verify，或使用相同 body 呼叫：

`POST /api/public/reef-check/activities/events`

兩個入口回傳相同結構，均重新驗證代碼，不需帳號登入。代碼放 POST body，不放網址；回應 `Cache-Control: no-store`。停用、到期、重發後舊代碼皆為 400，不回傳氣瓶。只列同一穩定 activity_id、目前允許樣點及日期範圍的未封存氣瓶，包含尚未發布的有效投稿。

`events` 項目範例（ID 與資料為示意）：

```json
{
  "event_db_id": 123,
  "event_id": "RC_20261229_TEST_0930_5",
  "site_id": 7,
  "site_name_zh": "示範樣點",
  "site_name_en": "Example site",
  "survey_date": "2026-12-29",
  "event_time": "09:30",
  "depth_m": 5,
  "water_temp_c": 26.5,
  "visibility_min_m": 10,
  "visibility_max_m": 10,
  "publication_status": "draft",
  "review_status": "pending",
  "identity_review_pending": false,
  "has_conflicts": false,
  "can_continue": true,
  "submitted_methods": ["line"],
  "remaining_methods": ["belt_fish", "belt_invert"],
  "methods": {
    "line": {"status":"submitted","submitted":true,"submission_count":1,"recorders":["記錄者甲"],"team_leaders":["隊長甲"],"team_scientists":["科導甲"]},
    "belt_fish": {"status":"not_submitted","submitted":false,"submission_count":0,"recorders":[],"team_leaders":[],"team_scientists":[]},
    "belt_invert": {"status":"not_submitted","submitted":false,"submission_count":0,"recorders":[],"team_leaders":[],"team_scientists":[]}
  },
  "entry_metadata": {"end_time":"10:30","destructive_storm":false,"weather":"Sunny"}
}
```

- `event_db_id` 是續填需要的內部數字 ID；`event_id` 是顯示用氣瓶字串。不要把活動代碼、entry_config_id 或 activity_id 當成 event_db_id。
- 三個 `methods` 固定回傳。submitted 代表已收到此方法，不代表已審核、已發布或資料完整性已通過；前端應標示「已提交」，避免重填。`remaining_methods` 供新投稿選擇。
- 以目前輪次、未被後繼修正取代的投稿為準，不計舊輪次及被取代來源。已發布／歷史氣瓶沒有目前投稿時，由既有方法產生狀態；這種方法的 submission_count 可以是 0。
- `can_continue` 代表尚有未提交的方法。`identity_review_pending` 表示時間差異等氣瓶歸屬尚待管理員確認，不可在前端自行合併。
- `has_conflicts` 表示目前來源內容有差異，交給既有後台核對。若共同 entry_metadata 有衝突，省略該欄而不任選一份帶入。
- `water_temp_c`、`visibility_min_m`、`visibility_max_m` 可帶入新方法；沒有資料時為 null。各來源／方法的值有衝突時，該欄回傳 null 並設 has_conflicts=true，不任選一值。
- 只回傳續填需要的調查人員姓名、基本資料與狀態，不回傳已填觀測數值、照片 ID、Email、帳號 ID 或活動代碼。姓名列表不代表人員主檔合併。

## 2. 接續提交未完成的方法

仍呼叫 `POST /api/public/reef-check/surveys`，payload 保持 v5 契約，另帶頂層 `event_db_id`：

```json
{
  "format":"reefcheck-web-v5",
  "activity_code":"使用者輸入的活動代碼",
  "event_db_id":123,
  "event":{"site_id":7,"survey_date":"2026-12-29","event_time":"09:30","depth_m":5}
}
```

上述僅示範關聯欄位；實際請求仍須附該次選定方法完整的 transects、觀測資料、entry_metadata 與新上傳的記錄板照片。不要重送既有方法的數值或取用其他人的照片。

以 events 回傳的樣點、日期、時間、深度帶入；調查隊長／科導可從已提交方法帶入，再由當次填報者確認，當次方法的記錄者另填。新照片沿用 `/api/public/reef-check/handboard-photos`。投稿時重新驗證活動、範圍、氣瓶與照片，不依賴前一次 verify。跨活動、錯誤日期／樣點／方法照片、錯誤氣瓶識別會拒絕；封存氣瓶不可續填。

相同氣瓶的重送及不同值都保留獨立來源，不靜默覆寫；同活動、同日、同站、同深度但時間不同仍建立待確認歸屬。收到 201 回執後再更新完成畫面並重新查詢 events。

## 3. 後端修正與驗證

- 共用 v4／v5 版本判斷，用於公開／登入投稿、活動鎖定與範圍驗證。
- v5 珊瑚型態、RKC 原因、其他損害原因、新增罕見生物、逐點疾病／白化、泥下型態與原始碼完整保存及讀回。
- 新增 migration `000041_v5_entry_roundtrip.sql`，讓白化摘要使用明確的 point_marks 模式；歷史手填白化維持原值。
- 每個方法保留自身 entry_format；同一氣瓶混合 v4／v5 時，各自用對應記錄板驗證，不強迫舊 v4 補填 v5 新項目。此欄由後端指定，前端不必傳入。
- 整合測試包含真實照片上傳、三方法分次投稿、兩人核對與發布、資料讀回、v4／v5 混合、來源衝突、時間歸屬、跨活動／範圍隔離、封存／停用／到期／舊代碼拒絕。所有測試資料留在隔離測試資料庫。


## 4. 2027-01-01：逐點白化未知與核對狀態

`substrate_points[].health_reviewed` 為布林值，與 `health_status`、`disease_status` 分開保存。正式 v5 珊瑚點（含泥下 HC／SC）契約：

| health_status | health_reviewed | 結果 |
| --- | --- | --- |
| `"bleached"` | true 或省略 | 已白化；後端補為已核對 |
| `"not_bleached"` | true 或省略 | 已確認未白化；後端補為已核對 |
| null | true | 已核對但未知，允許提交，白化保留 null |
| null | false 或省略 | 尚未核對，拒絕正式提交 |

已提供明確白化狀態卻同時傳 `health_reviewed:false` 會拒絕。舊相容欄位 `is_bleached` 若提供，必須與 health_status 一致；未知請同時省略或傳 null，不得帶 false。

疾病可獨立傳 true、false 或 null，不代替白化核對。v4 舊資料的疾病標記相容邏輯保留；v5 不需勾選疾病來保存未知。整張記錄板核對完成時，前端應逐一為已核對珊瑚點設定 health_reviewed=true，不能只送未知的 null。

範例（其餘必填欄位略）：

```json
{"transect_key":"line","segment":1,"position_m":4,"substrate_layer":"surface","substrate_code":"SI(HC-a)","raw_input_code":"9a","health_status":null,"is_bleached":null,"health_reviewed":true,"disease_status":false}
```

migration `000042_point_health_review.sql` 新增核對欄位，僅將既有明確白化狀態標記已核對，不把歷史未知改成未白化。管理端及重新開啟投稿會回傳 health_reviewed。9a／9b／9c 保留 raw_input_code，canonical 為 SI(HC-a/b/c)；主要底質統計計 SI，排除於表面 HC、活珊瑚及表面硬珊瑚型態比例。TaiBIF 未知健康狀態匯出 NA；疾病獨立保存，該格式單一健康欄的既有 Disease 優先規則不變。

## 5. 公開 Site Form 契約調整

公開 `/api/public/reef-check/sites` 與 locations 的 display／series 巢狀 sites 不再回傳 site_defaults。公開 sites/{id}/series 不再回傳 observations 區塊。圖表 series、event_id、日期、時間、深度、篩選、分頁及 CSV 保留。entry-sites、管理端、歷史快照及三種指定匯出維持原資料，不刪除資料庫欄位。

## 6. 2027-01-02：整張魚類記錄板的體長模式

已取得並整合 `feat/volunteer-v5-integration` 的 `ed92908`（包含 `f3797bc`），以 `web/public/reef-check/` 實際 `submissionPayload()` 產生驗收請求。原先待提供前端／正式魚類列清單的項目已解除。

新增 migration `000043_fish_board_modes.sql`，保留所有原有列 ID；新增獨立的 Parrotfish 總數 taxon，`size_class` 空值、`entry_row_id="15"`。config 的 `entry_boards["reefcheck-web-v5"]` 回傳 34 個 taxa（魚類 16 個候選列），由模式選取正式列。

| entry_row_id | name_en | size_class | split | combined |
| --- | --- | --- | --- | --- |
| 0 | Butterflyfish | 空 | 是 | 是 |
| 1 | Haemulidae | 空 | 是 | 是 |
| 2 | Snapper | 空 | 是 | 是 |
| 3 | Barramundi cod | 空 | 是 | 是 |
| 4 | Humphead wrasse | 空 | 是 | 是 |
| 5 | Bumphead parrotfish | 空 | 是 | 是 |
| 6 | Parrotfish | >20cm（既有查找鍵保留） | 是 | 否 |
| 7 | Moray eel | 空 | 是 | 是 |
| 8 | Grouper | <30cm | 是 | 否 |
| 9 | Grouper | 30-40 cm | 是 | 否 |
| 10 | Grouper | 40-50 cm | 是 | 否 |
| 11 | Grouper | 50-60 cm | 是 | 否 |
| 12 | Grouper | >60 cm | 是 | 否 |
| 13 | Grouper | 空 | 否 | 是 |
| 14 | Parrotfish | <20cm | 是 | 否 |
| 15 | Parrotfish | 空 | 否 | 是 |

- `fish_length_mode` 與 `fish_size_mode` 仍依既有 wire contract 一致；split 為 14 列 × 4 段 = 56 筆，combined 為 9 列 × 4 段 = 36 筆。
- 模式依正式記錄板是否有同魚種的分級列判斷；歷史 taxon 字典中的其他級距不會變成新版必要輸入列。
- 發出成功回執前，v5 魚類投稿已檢查 taxon／級距存在、模式相符、正式必要列與重複列。無法對應 taxon 時不再只保存來源後等到實體化才失敗。
- 實體化、後台新建、後台修改核對與發布共用資料庫模式判斷；v4 維持舊板契約。
- 沒有將總數拆成級距、加總舊分級替代新填報總數，或為未調查級距補零。migration 不改寫既有 belt_observation 或原始投稿。
- 圖表維持明確級距查找；未分體長總數不計為鸚哥魚 ≥20 cm 或任何其他級距。匯出沿用獨立 combined 欄位與 NA，原有三種指定格式不改成推測級距。
- 真實前端產生的 payload 整合測試包含照片、跨裝置三方法續填、兩次核對、實體化、發布、後台逐值讀回、9a／9b／9c、未知白化及獨立疾病。實機部署結果另記於 `backend-acceptance-2027-01-02.md`。

## 7. 其他待確認資料

歷史活動類型只來自明確的 event.activity_id → public_content.data.recruitment_type 關聯。未關聯資料維持未知；補資料需提供 event_db_id 或完整場次識別、對應 activity_id、可靠的調查類型及來源，不由標題或日期推測。

環境事件支援起訖日期、四種事件類型、多樣點／多地點、摘要、來源及發布狀態；公開回傳 affected_sites（id/name_zh）及 affected_locations（id/name）。後台獨立「環境事件」入口已補回。

開發商 CRUD／發布／公開讀回已驗證；測試機新增案例 #175「【驗收測試 2027-01-01】開發商欄位（非真實開發案）」，developer 為「驗收用虛構申請人（已驗證編輯）」。舊案沒有來源者維持原值。
