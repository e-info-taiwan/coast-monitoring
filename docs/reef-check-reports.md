# Reef Check 報告輸出

## 後台操作

單場與列表的篩選結果都可以依交付對象下載 ZIP。每次下載均讀取資料庫中已儲存的場次、穿越線及觀測紀錄，歷史匯入的場次也走相同流程。

| 交付格式 | ZIP 內容 |
| --- | --- |
| 珊瑚礁體檢總部上傳格式 | 每場一份 Site。依實際調查方法提供 Line、Belt 工作簿 |
| TaiBIF 上傳格式 | Line 匯出表層逐點底質長表 XLSX，保留原始輸入碼與底質分類。Belt 匯出 Event-Core、Occurance（沿用交付檔名）、MoF 及 eMoF 四份 CSV，依場次與子樣區關聯 |
| 內部科導分析格式 | 依所選氣瓶及實際方法提供底質與生物分析工作簿、跨場次比較 Summary，以及當次與歷年獨立 PNG |

點選「其他下載」可個別下載下列工作簿。

| 下載項目 | 工作表與資料 |
| --- | --- |
| 底質 Line Excel | DATA 依四段各 40 點列出標準表層代碼，另附 GRAPHS、INSTRUCTIONS、FIELD SHEET |
| 生物 Belt Excel | DATA 按 S1～S4 列出魚類、無脊椎、衝擊與罕見生物，另附 GRAPHS、INSTRUCTIONS 及兩張現場手板 |
| 樣點 Site Excel | DATA 包含日期、時間、度分秒座標、環境及調查團隊，FIELD SHEET SITE 可列印使用 |
| 下載報告套組 ZIP | 每場一份 Site，另依該場記錄的方法產生 Line 和 Belt，並依樣點附上 Summary |

樣點優先使用正式英文名稱。Line 以 HC 表示硬珊瑚型態，以 SI 表示表層泥沙複合代碼。NA 保留，計算各段覆蓋率時排除 NA 與空白點。Belt 百分比依 Excel 的百分比格式儲存。Site 資料庫未記錄的欄位留白，單一實測水溫同時填入 Surface、3 m、10 m 三格，實際觀測深度另行保留。天氣保留原值、僅在總部輸出轉為 sunny／cloudy／raining；能見度上下限相同時輸出單值。

底質與生物的「詳細資料」下載保留台灣版原始記錄、尺寸與 EXPORT 附表，Summary 提供歷年比較。

列表的 **下載篩選報告 ZIP** 依已套用的年份、樣點、方法、搜尋字串選取全部符合場次，跨分頁；選中場次保留全部方法。一次最多 100 場，超過會要求縮小範圍，不截斷。編輯期間停用下載，輸出只使用已儲存資料。

報告僅供管理員下載，下載不變更資料或發布狀態。包含目前篩選中的草稿、已發布與封存場次。

## 詳細資料與歷年 Summary 範本

| 類型 | 來源檔案 | 保留的主要工作表 |
| --- | --- | --- |
| 底質 | `20260411_合界春_底質_M_LineTransect.xlsx` | DATA、GRAPHS、GRAPHS_SI、EXPORT、使用指引、siteName |
| 魚類／無脊椎 | `20260411_合界春_魚類無脊椎_M_Belt Transect.xlsx` | DATA、GRAPHS、EXPORT、INSTRUCTIONS、FIELD SHEET FISH、FIELD SHEET INVERTS、siteName |
| 製圖與歷年統計 | `合界_202604_製圖＆歷年Summary Data charts_魚類尺寸示範.xlsx` | 本次日期頁、Summary (line)、Summary (fish)、Summary (fish size)、Summary (Invertebrates)、Impacts |

程式內嵌的是清除範例輸入值後的範本；下載不依賴 Drive 或外部試算表服務。原始 OOXML 樣式與圖表結構保留，不使用 openpyxl 重新儲存範本。準備腳本 `scripts/prepare-report-templates.py` 只在更新範本時使用 openpyxl 翻譯共享公式。

依格式說明不輸出泥下模式：Line 保留表層複合代碼與珊瑚型態圖，移除獨立泥下底質圖及其統計區。Summary 範本中舊的兩個隱藏除錯頁及 2020／2021 手工計數頁不輸出。

## 統計與資料完整性

- 底質 DATA 保留四段 × 40 點的原始排列。輸入碼含 0／1～9、a／b／c、91～98、9a／9b／9c。底層 `down` 記錄不輸出。
- 空白／NA 不補為零。整體覆蓋率為各段該類點數總和除以各段有效點數總和；例如 10/40 與 10/20 合計為 20/60。段次百分比用於計算 SD／SE：SD 使用 n−1，SE=SD/√n；n<2 時 SD／SE 留白。表面硬珊瑚型態以 A+B+C 為分母，混有未分型 HC 時排除該次型態統計。
- 魚類尺寸資料填入原範本各列，再推導整合數字、石斑魚與硨磲貝總數。若資料未分體長，標示未分體長，不把總數推定成某一尺寸；EXPORT 附表保留原始尺寸欄位。
- 長刺海膽以每段 Diadema + Echinothrix 推導，再重新計算 SD／SE；任一成員缺值時該段合計留白。原本分開的海膽欄仍保留。
- 珊瑚損害與垃圾同時保留原始件數及 0～3 衍生級別；原範本的環境衝擊圖使用級別。疾病百分比不推定為逐點疾病數。逐點白化與舊手填總數依現有來源使用，不相加。
- EXPORT 原有欄位位置保留，另外在右側加上 event_id 與 TaiBIF_event_id。交換 ID 使用 `RC_yyyymmdd_siteCode_hhmm_depth`，子樣區加 `_1`～`_4`；歷史無時間使用 `na`，內部原始 event_id 不改寫。原始底質拆欄、記錄狀態、自訂物種、罕見生物尺寸與備註附在 EXPORT 下方。
- 圖表的範例數值快取全部清除並依新資料重建，標題換成實際樣點、日期、深度。下載後不需先重算才能看到正確圖表。
- 使用者文字寫為文字，不能成為公式。帳號 email、活動代碼不匯出。

## 歷年與跨深度 Summary

Summary 首頁使用這次選取的氣瓶。歷年頁另依選取的樣點＋深度，從資料庫取得全部已發布歷史並加入所選氣瓶；不受首頁日期、清單分頁及手動選取 100 場的限制。未選草稿及封存場次不自動納入，範例工作簿資料不作為執行來源。

每頁比較兩個氣瓶，超過兩個時在同一工作簿增加比較頁及對應歷年頁。首頁列出完整選取清單，系列標明樣點、深度、日期、時間、活動類型及發布狀態。同深度常規與 EcoDiver、同日不同時間及跨站均保留，不取最後一筆覆蓋。圖表來源、快取及正負誤差棒範圍跟隨各頁實際欄數。歷年資料新增或更正後，重新下載即可反映。

## TaiBIF 契約

Belt 批次合併為一組四份 CSV，各檔只有一列表頭。Event-Core、Occurance、MoF、eMoF 依序為 18、15、6、6 欄，eMoF 的 eventID 與 occurrenceID 指向同一子樣區。缺正式 siteCode、英文行政區或分類對照、交換 ID 重複時，產檔失敗並提示核對，不提供殘缺 ZIP。

Occurrence 包含 kingdom、phylum、class、order、family。石鱸依明確分級記錄輸出 adult／juvenile，不將其他段的幼魚記錄套到本段。recordedBy 使用該方法的完整中文記錄者，多人以 ` | ` 分隔；sharks、turtles、mantas 留白。空白 Other＝0 排除，具名物種的 0 保留。

MoF 珊瑚損害及垃圾保留原始件數與 count，科導圖才使用 0–3 級；歷史只有級別時標記 historical_level，不反推件數。蝶魚 ≥5 cm 的 eMoF 為 at least 5。底質長表逐點保留原始碼、泥下屬性與 Disease；沒有逐點疾病資料的歷史紀錄不推定為正常或疾病。

## 年度原始檔備份

後台選擇年度後按「年度原始檔備份」，先取得全年檔案清單及未壓縮總大小，再每批下載 25 檔；不受場次列表分頁或 100 場報表上限限制。每批包含 manifest.json，記錄原始檔名、氣瓶與方法。缺少歷史原始 Excel 會列於 missing_originals，重建的報表不冒充原始檔。備份期間清單版本變更會回報衝突，須重新下載完整批次。

管理 API：`GET /api/admin/reef-check-data/backups/{year}`；ZIP 使用同一路徑加 `/archive.zip?offset=0&version=清單版本`。後續 offset 每次加 25。備份沿用管理員權限，不公開檔案。

維運可執行 `go run ./cmd/reef-annual-backup --year 2026 --directory /private/backups --retention-days 90`。儲存位置亦可用 REEF_BACKUP_DIRECTORY；retention-days 預設 0（不自動清理）。頻率由外部排程器設定。`--original-file` 搭配 `--event-ids` 可補登原始 Excel 與內部氣瓶 ID，未提供檔案不會自動尋找或猜測來源。

## API

```
GET /api/admin/reef-check-data/events/{id}/report.zip?format=headquarters
GET /api/admin/reef-check-data/events/{id}/report.zip?format=taibif
GET /api/admin/reef-check-data/events/{id}/report.zip?format=internal
GET /api/admin/reef-check-data/events/{id}/report.xlsx?kind=line
GET /api/admin/reef-check-data/events/{id}/report.xlsx?kind=belt
GET /api/admin/reef-check-data/events/{id}/report.xlsx?kind=site
GET /api/admin/reef-check-data/events/{id}/report.xlsx?kind=detail-line
GET /api/admin/reef-check-data/events/{id}/report.xlsx?kind=detail-belt
GET /api/admin/reef-check-data/events/{id}/report.xlsx?kind=summary
GET /api/admin/reef-check-data/reports.zip?format=internal&year=2026&site=2&method=line&search=合界
```

舊 `.xlsx` 路徑保留，沒有 kind 時預設 Summary；多場比較可用列表 ZIP。兩者沿用 admin session 權限，回傳 attachment、`Cache-Control: no-store`。無符合場次為 404，無效參數／沒有對應方法／超過數量上限為 400；不回傳部分工作簿。

## 驗證

Go 測試比較範本的 styles.xml、欄寬、合併儲存格、列印設定；檢查範例個資清除、圖表參照、缺值與計算公式、子樣區對應、深度分組、管理員權限及下載類型。輸出亦用獨立的 openpyxl 讀取驗證工作表與圖表物件；不以它重新儲存檔案。

```sh
GOCACHE=/tmp/coast-report-go-cache go test ./internal/report ./internal/http -run 'Test(ReferenceTemplate|Template|SiltMorphology|ReefReport|ReefTemplate)'
node --check web/admin/reef-data.js
```

2026-12-29 本機 Go 全套（含隔離 PGlite 資料庫整合）及 116 項 JavaScript 測試通過。桌面 Excel 重算、客戶 A1–A10 真實資料逐檔驗收及外部平台上傳仍需分別驗證，不能以公式／XML 自動檢查代替。
