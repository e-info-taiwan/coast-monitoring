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
