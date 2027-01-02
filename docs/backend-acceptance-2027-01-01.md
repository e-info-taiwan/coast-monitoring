# 2027-01-01 後端串接驗收紀錄

後續更新：2027-01-02 已收到 ed92908 前端與正式魚類列規格；新的整合結果見 `backend-acceptance-2027-01-02.md`。以下保留當日紀錄。

## 程式修正

main 提交 `e29ed7f32c2953ea8d4257e6426f243afc7cf42a`：公開 Site Form 移除、逐點 health_reviewed、續填共同水溫／能見度、環境事件後台入口及回歸測試。API 契約見 `volunteer-v5-api-2026-12-31.md`。

Go 各套件測試通過，含隔離資料庫整套測試；scripts/prd-db 的 JS 79 項、後台與地圖 38 項、既有填報頁兩套檢查均通過，go vet 與 diff whitespace 檢查通過。實際新版前端 payload 尚待提供：目前指定的 website checkout 為 1139ca6，未找到 v5 填報程式。魚類兩種正式必要列與固定 entry_row_id 尚待正式記錄板，未自行猜測。

## 歷史活動關聯：保留待確認

測試機 `locations/10/series?year=2025&from_year=2025&to_year=2025` 讀到以下 5 場，activity_id 均為 null、activity_type 為空字串。

原始來源：`.local/customer-spec/roster-source-1.txt` 的調查場次表（第 1190 行欄名，第 1337–1340 行資料），明列「EcoDiver場次」欄。以下僅整理原始證據，未建立活動關聯、未更改調查日期。

| event_id | site_id | 資料庫日期／時間／深度 | 原始表格日期 | EcoDiver 場次欄 | 待確認 |
| --- | --- | --- | --- | --- | --- |
| RC_20250830_STP_1500_5 | 104 | 2025-08-30 15:00 / 5m | 2025-08-30 | Y | 需提供對應活動 ID 的明確依據 |
| RC_20250831_GH_0904_10 | 105 | 2025-08-31 09:04 / 10m | 2025-08-31 | Y | 原表基翬為兩條樣線；需確認與兩個氣瓶及活動 ID 的對應 |
| RC_20250831_GH_1150_5 | 105 | 2025-08-31 11:50 / 5m | 2025-08-31 | Y | 同上 |
| RC_20250831_SY_1034_5 | 106 | 2025-08-31 10:34 / 5m | 2025-09-01 | Y | 日期矛盾，需管理者確認 |
| RC_20250901_KMB_1446_3 | 107 | 2025-09-01 14:46 / 3m | 2025-09-01 | Y | 原表座標標於 5m 欄，資料庫為 3m；需核對原始手板及活動 ID |

既有活動清單另有 #129「花東連線」2025/08/30，但名稱／日期不是足夠的場次關聯證據，本次未直接指定。需確認該活動是否對應上述場次，以及其正式 recruitment_type；後端現行 activity_type 取自所關聯活動的 recruitment_type，不會以場次標題推定。

## 開發商驗收資料

測試機透過正常後台建立、編輯並發布 #175：

- 標題：【驗收測試 2027-01-01】開發商欄位（非真實開發案）
- developer：驗收用虛構申請人（已驗證編輯）
- 明確標示所有名稱、申請人與座標均為合成測試資料。
- 已由公開 `/api/public/content/development` 讀回核對。
- 既有 25 筆開發案未補入推測值。


## 部署與實機公開端點驗收

- 已部署程式提交：`d84c60072160e9c55b8d44558247b533794fea44`（包含 e29ed7f 的修正及後台顯示測試同步）。
- Cloud Build：`aedff851-dca8-4ec4-8358-7c2aa47e0f33`，成功。
- 測試機：https://coast-monitoring-dev-1011078206374.asia-east1.run.app
- `/api/healthz`：status=ok。
- 公開 `/api/public/reef-check/sites`：57 筆，site_defaults 欄位 0 筆；基本資料及觀測統計保留。新增 health_reviewed 的 migration 使兩個樣點的 data_updated_at 更新，並非觀測值變更。
- 志工 `/api/public/reef-check/entry-sites`：94 筆，其中 18 組非空 site_defaults；完整回應與部署前一致。
- `/api/public/reef-check/sites/97/series?year=2025`：不再有 observations；64 筆 series、filters、pagination 與部署前逐值一致。
- `/api/public/reef-check/locations/10/series?year=2025&from_year=2025&to_year=2025`：巢狀 sites 無 site_defaults，全部 charts 與部署前逐值一致，仍為 5 個場次。
- `/api/public/reef-check/locations/10/display`：4 個巢狀 sites 均無 site_defaults。
- 管理端歷史快照及三種匯出的保留由隔離資料庫／匯出回歸測試驗證；本次未將新版前端實際 v5 投稿標記為已驗收。

## 環境事件驗收資料

以下三筆皆透過測試機後台建立草稿、重新讀回、發布，再透過 `/api/public/content/annotation` 核對。標題及摘要均明示為非真實合成資料；來源為測試佔位網址 https://example.com/acceptance-fixture，並非真實事件查證來源。

| ID | 測試情境 | 日期 | 類型 | 指定關聯 | 公開 affected_sites | 公開 affected_locations |
| --- | --- | --- | --- | --- | --- | --- |
| 176 | 單樣點 | 2025-08-30 同日 | heat_bleaching | site_ids=[104] | 104 石梯坪 | 10 花東、16 石梯坪 |
| 177 | 跨樣點與期間 | 2025-08-30 至 2025-09-01 | typhoon | site_ids=[105,104] | 104 石梯坪、105 基翬 | 10 花東、16 石梯坪、17 基翬 |
| 178 | 同日多事件、跨地點 | 2025-08-30 同日 | unconfirmed_bleaching | location_ids=[17,16] | 104 石梯坪、105 基翬 | 10 花東、16 石梯坪、17 基翬 |

三筆為不同 ID，均已發布，起訖日期、類型、摘要、來源、受影響樣點與地點名稱均可讀回。同日事件未互相覆寫。沒有變更既有樣點主檔、調查值、歷史活動關聯或志工人員資料。
