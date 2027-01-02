# 2027-01-02 志工 v5 魚類模式整合驗收

## 整合來源與修正

- 前端：`feat/volunteer-v5-integration`，`ed92908547f4eb5c6ff6e1905426eeb764557080`，包含 f3797bc；完整整合 15 個分支變更檔案。
- 新 migration 000043 新增 Parrotfish 總數列 15，保留列 6／14 與所有其他既有 ID。
- 以整張正式魚類板判斷模式；投稿前檢查、實體化、後台建立／修改、資料庫完整性及發布使用相同規則。v4 板保留。
- migration 不改寫既有觀測值、原始投稿或人員關聯；不將總數分配到級距，不對缺漏級距補零。
- 正式列與 API 契約見 `volunteer-v5-api-2026-12-31.md` 第 6 節。

## 隔離資料庫與實際前端 payload

`TestWebBoardPayloadCanSubmitAndPublish` 執行分支原有 `submissionPayload()`；不是用後端手工拼裝來代替前端。

- split：56 筆魚類、全板 128 筆 belt；投稿、第一／第二次核對、實體化及發布成功，逐值核對。
- combined：36 筆魚類、全板 108 筆 belt；投稿、兩次核對、實體化及發布成功。鸚哥魚每段獨立總數 7，四段總數 28，未生成任何級距列。
- 管理端 Event 及可編輯來源讀回保留所有魚類數值；尺寸圖表不納入 combined 總數。
- 管理端新建 split／combined 分別建立 56／36 個待填列；修改既有列不改變板的列數或 taxon 身分。
- 三個獨立前端環境依活動 verify 回應，接續提交同一氣瓶的 line、belt_fish、belt_invert，保留各次照片和記錄者。
- 9a／9b／9c 原始碼、canonical、已核對未知、疾病分開保存；錯誤氣瓶識別、缺必要列、未知 taxon／模式不合會拒絕。

## 自動化驗證結果

- `go test ./...`：全部套件通過；repository 含隔離 PGlite 資料庫完整測試（49.175 秒）。
- `scripts/prd-db npm test`：照片補修後 81／81 通過。
- 後台與地圖 Node tests：38／38 通過。
- entry-rules、frontend-review、volunteer-contract、語法檢查、`go vet ./...` 及 `git diff --check` 通過。
- Cloud Build 的 test-frontend、test 以及 build-image 內 Go 測試均通過。

## 測試機

已建立草稿活動 #179「【驗收測試 2027-01-02】志工 v5 魚類模式（非真實調查）」，僅允許 site 104、2027-01-02，所有待驗收資料均為合成資料。

- 魚類整合版本 `97ceeeaa5da3749f56ed7254d1b270e930c57a40` 的 Cloud Build `871681c7-fee4-47f6-8465-b06f5fd0a166` 成功；`/api/healthz` 回傳 ok。
- 最終程式部署版本為 `e35e31a4560bd0e3fdb83ad6ae9fd47d1bce7ad1`，包含照片預覽補修；Cloud Build `58d1ba5c-8a6c-4acf-9544-1c1402b07d78` 成功。實機 `/admin/handboard-photos.js` 回傳 HTTP 200，內容與提交原始碼完全相同。
- 實機 config 已提供 Parrotfish 列 6／14／15，既有列 ID 不變。
- #2220 `RC_20270102_STP_1601_5`：三個獨立前端執行環境提交 line、belt_fish、belt_invert，回執 RC-S-6／7／8 均為 HTTP 201。魚類為 split 56 筆，三份來源、照片和記錄者分開保存。verify 回傳三方法完成、can_continue=false。
- #2221 `RC_20270102_STP_1602_10`：combined 36 筆，回執 RC-S-9，HTTP 201。鸚哥魚四段各 7、石斑四段各 3，36 列的 size_class 均為空。
- 後台待發布合併結果的 split 56／combined 36 筆數值，已逐列與前端 payload 比對一致。泥下 9a／9b／9c、health_reviewed、未知 null、疾病值分別讀回正確。
- 兩筆已完成第一位核對、沒有合併衝突；伺服器目前仍顯示待第二位管理員核對，不能將實機發布標記為通過。
- 以相同前端 payload 將四段 Parrotfish 改成不存在的 taxon，實機回傳 HTTP 400「未知物種或體長級距」，不發回執。
- Chrome 新版填報頁可列出既有氣瓶；續填後已提交方法停用，只選尚未填寫的調查。
- site 97 的 2025 公開 series 回應與部署前完整一致（64 筆），仍沒有 observations。

## 實機照片預覽補修

實際檢查圖片像素發現既有後台直接以 img URL 讀取管理端圖片，但該端點需要 X-CSRF-Token，導致圖片無法顯示。改用既有 apiFetch 取得授權的 image blob，再提供預覽與原圖連結；不在網址放 token，不修改驗證中介層。切換／移除審核頁會釋放 blob URL，失敗時顯示可重試訊息。新增授權載入、過期回應、失敗與資源釋放測試。


部署後重新載入 Chrome 後台，#2220 的底質、魚類、無脊椎三張照片，以及 #2221 的魚類照片，均以授權 blob 正常顯示；四張圖片皆為 complete=true、naturalWidth=8、naturalHeight=8，與上傳的合成 PNG 一致。

## 尚待另一位管理員完成的驗收

既有流程拒絕同一帳號自我確認；第一位為 hcchien@gmail.com。使用者回報「完成第二位核對」不可按，實機按鈕 disabled，頁面顯示「須由另一位管理員確認；合併者無法自行確認」。部署後重讀，兩筆的第二位核對／時間仍為「尚未核對」，因此維持 merged／draft，未發布。

需由不同於第一位核對者的既有管理員，在測試機 https://coast-monitoring-dev-1011078206374.asia-east1.run.app/admin/ 對 #2220、#2221 完成第二位核對，才能接續實機發布與公開讀回驗收。隔離測試已使用不同的兩個管理員完成雙人核對、正式實體化、發布、後台讀回與尺寸圖表驗證；此結果不代表實機已發布。
