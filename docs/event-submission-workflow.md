# Reef Check 多人提交與雙人審核

`event` 是共用場次；`event_submission` 保存不可覆寫的個人提交內容、記錄者姓名與登入使用者（活動代碼匿名填報時為空）。既有瀏覽器本機草稿仍可繼續編輯，送出後建立獨立 submission，原始資料不會被合併結果覆寫。

## 操作

1. 潛水員透過原填報頁驗證活動並送出。相同樣點、日期、時間與深度會找到同一場次；若實際記錄時間或深度不同，可填窗口提供的「既有場次編號」，由後端驗證活動與樣點歸屬。
2. 管理員進入「調查發布 → 合併、確認與發布」，查看共用場次、所有來源與差異。不同觀測項目自動整合，記錄者姓名取聯集；相同觀測項目的不同值需逐欄選用或人工修正。NA、空白與 0 不互換，不會自動加總或平均。
3. 所有衝突處理完成並通過既有完整性驗證後，交易式取代正式觀測明細，狀態改為 `merged`，保存 `merged_by`、`merged_at` 與合併稽核紀錄。時間與深度可依核對結果修正，樣點或日期不同需先核對場次，不能直接跨場次合併。
4. 另一位管理員核對正式觀測結果及處理歷程後確認，狀態改為 `confirmed`，記錄 `confirmed_by`、`confirmed_at`。後端與資料庫約束都禁止合併者自行確認。
5. `confirmed` 才能發布；審核狀態與 `publication_status` 獨立。

新增提交、重新合併、修改正式觀測、參與者或填報環境資訊都會撤銷原確認並回到草稿發布狀態。合併與確認使用版本雜湊及場次鎖，拒絕過期操作。所有 submission 都參與合併，衝突處理與採用來源保存在 `event_merge_audit`，也出現在管理介面與公開內容稽核頁。

## Schema 與 API

Migration：`000024_event_submissions.sql`。部署後端前以明確指定的 `DATABASE_URL` 執行 `go run ./cmd/migrate`。既有歷史場次保留其資料與發布狀態，預設審核狀態是 `pending`，不虛構合併者或確認者；本次不自動把歷史匯入資料轉成潛水員 submission。歷史場次若要走新審核流程，需有對應的完整 submission，合併會以提交內容取代正式明細。

- 既有 `POST /api/public/reef-check/surveys` 和 `/api/app/reef-check/surveys` 改為保存 submission，回傳 `submission_id` 與場次 `id`。
- 可選的 `event_db_id` 指定加入既有場次；匿名加入仍必須驗證活動代碼與場次活動歸屬。
- `GET /api/admin/reef-check-data/events/{id}/merge`：來源、差異、正式場次、版本與稽核歷程。
- `POST /api/admin/reef-check-data/events/{id}/merge`：`{version, resolutions}`，resolutions 以回傳的欄位路徑對應採用值。未解決差異、無效值或版本過期均拒絕。
- `POST /api/admin/reef-check-data/events/{id}/confirm`：`{version}`，僅限非合併者的管理員。

Submission 的活動存取代碼不會保存到資料庫或稽核紀錄。未登入填報的姓名屬於自填資訊；此功能沿用既有活動代碼驗證方式，不將自填姓名宣稱為已驗證身分。

## 驗證

```sh
go test ./...
REEF_DATA_TEST_DATABASE_URL='<isolated migrated PostgreSQL DSN>' go test ./internal/repository -count=1
node --test web/admin/tests/*.test.mjs scripts/prd-db/*.test.mjs
```
