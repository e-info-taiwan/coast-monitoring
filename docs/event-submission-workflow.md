# Reef Check 調查管理：提交、審核與版本發布

## 單一入口

「Reef Check 調查管理」合併原觀測資料與調查發布入口，同一列表可篩選場次、審核狀態及發布狀態。舊的 `#public_content:event` 連結會導向 `#reef_data`。正式觀測仍可檢視與下載；所有修改透過 submission 進行。

- 已發布且沒有待處理草稿：主要操作為「修改」。
- 已發布且有修改：操作為「處理修改草稿」，公開網站仍顯示原版本。
- 未發布：依狀態提供「合併與審核」、「確認」或「發布」。

## 資料與流程

`event` 與其觀測明細保存正式版本，`event_submission` 保存每位填寫者的紀錄。`event_working_result` 保存本輪合併結果，編輯、合併與另一位管理員確認均不會覆寫正式明細。

1. 潛水員提交獨立紀錄；相同樣點、日期、時間及深度共用場次，也可以明確填入同活動的既有場次編號。
2. 「修改」會從當前資料庫明細建立完整 submission，而非直接使用可能過期的最後送出快照。草稿表單可修改數值、場次時間、環境資訊、備註與記錄者，0 與 NA 分開保存。
3. 每次儲存修改都新增一筆以 `supersedes_id` 關聯舊紀錄的 submission，原紀錄不覆寫；只將本輪未被取代的紀錄納入合併。
4. 管理員合併、逐項選用或修正衝突。記錄者姓名取聯集，數值不自動加總或平均。資料完整性在隔離的資料庫 savepoint 驗證，驗證後回滾測試寫入，將結果存入 `event_working_result`，記錄合併者。
5. 另一位管理員確認待發布結果，後端及資料庫約束都禁止合併者自行確認。
6. 發布時檢查審核版本、正式資料基準與確認狀態，於同一交易內寫入正式明細並發布。任何失敗都回滾；公開讀者會看到完整舊版本或完整新版本。

公開版本的時間戳在審核期間保持不變。重新發布後進入下一個 `submission_generation`，舊紀錄與稽核歷程仍保留，不會與下一次修改重複合併。新 submission 或草稿修改會撤銷本輪合併與確認，保留原公開版本。直接修改已發布觀測、參與人員或刪除已發布場次的舊 API 會拒絕操作，導引使用草稿流程。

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
