# 臺科大課程查詢

搜尋臺科大的課程、排課表，並安排志願序的小工具。在自己的電腦上執行，用瀏覽器操作。

這是學生自製的非官方工具，**不會替你選課**。登記、志願序和結果都以學校的選課系統為準。

*An unofficial course search and timetable planner for NTUST (Taiwan Tech). It runs on your own computer: install Go, then `go run .`*

## 開始使用

需要 [Go](https://go.dev/dl/) 1.25 以上。

```sh
git clone https://github.com/jasinco/course_query.git
cd course_query
go run .
```

瀏覽器會自動開啟 <http://127.0.0.1:8765>。第一次執行要先下載課程資料，大約 20 秒。按 Ctrl+C 結束。

也可以用 `go build` 編譯成單一執行檔 `course-query`，網頁已經包在裡面，之後不需要 Go 就能執行。

## 功能

- **找課**：用課名、老師、課號或備註搜尋，再依系所、通識向度、必選修、學分、名額等條件篩選。
- **用時段找課**：在課表上點選或拖曳空白時段，只列出那些時段的課。按「忽略已選的課」會讓已選的課變淡，有課的時段也能選，方便找替代的課。
- **排課表**：加入課程後會顯示總學分，並提醒衝堂。
- **志願序**：時間重疊的課可以「互為備選」，排出先後順序，學分只計算一門。
- **匯入選課清單**：把學校選課系統裡的課表或志願序帶進來。可以貼上 [Firefox 外掛](#firefox-外掛)複製的內容，或在「選課清單」、「初選登記選課」頁面按 Ctrl+S 存檔，再選擇那個檔案。
- **給 AI 代理和程式使用**：程式執行時提供本機 API，可以查課程、讀取和修改課表，說明見 [API.md](API.md)。
- **課程大綱**：按「大綱」會開啟學校的課程查詢頁面並填好課號，按「查詢」後再點「⋯」。

課表存在你的電腦裡（`~/.config/course-query/plan-1152.json`，每學期一個檔案），不會上傳。直接點兩下 `index.html` 使用時，則只存在瀏覽器裡。

> **注意：** 從選課系統存下來的網頁含有你的姓名和登入憑證，請不要分享或上傳。放在 `saved/` 資料夾裡的檔案會被 Git 忽略。

## 選項

| 指令 | 用途 |
|---|---|
| `go run .` | 開啟最新學期 |
| `go run . -semester 1151` | 開啟指定學期（115 學年度第 1 學期） |
| `go run . -port 9000` | 換一個連接埠 |
| `go run . -open=false` | 不自動開啟瀏覽器 |
| `go run . -download` | 產生 `courses.js`，之後可以直接點兩下 `index.html` 使用 |

## Firefox 外掛

`plugins/firefox` 會在學校選課系統的兩個頁面右下角加上一個按鈕：

| 頁面 | 按鈕 | 複製的內容 |
|---|---|---|
| 選課清單 | 複製選課清單 | 清單裡所有課程的課號 |
| 初選登記選課 | 複製志願序 | 「登記志願清單」的課號，依目前的順序 |

按下後回到課程查詢，按「匯入選課清單」，貼到文字框裡，再按「匯入」。直接在頁面上按 Ctrl+V 也會開啟同一個視窗並填好內容。第一次使用時先貼選課清單，再貼志願序。

外掛只複製課號和學期，不讀取姓名等個人資料，也不會連線到任何地方。

**安裝到 Firefox：** 開啟 `about:debugging#/runtime/this-firefox`，按「載入暫用附加元件」，選擇 `plugins/firefox/manifest.json`。Firefox 只允許永久安裝經 Mozilla 簽署的外掛，所以重新啟動後要再載入一次。

**安裝到 Zen Browser：** 可以永久安裝。先打包：

```sh
cd plugins/firefox && zip -r ../../course-query.xpi .
```

到 `about:config` 把 `xpinstall.signatures.required` 設為 `false`，再把 `course-query.xpi` 拖進瀏覽器視窗。這個設定會讓瀏覽器接受任何未簽署的外掛，之後安裝其他外掛時請留意來源。

## 資料更新

資料來自[學校的課程查詢系統](https://querycourse.ntust.edu.tw/QueryCourse/)。頁面開著時每天自動更新一次，也可以按「更新資料」。選課人數是下載當時的數字，不是即時的。

為了不給學校網站太多負擔，程式會限制連線次數，修改程式時請保留這些限制：

- 請求一次只送一個，間隔 3 秒。
- 兩次下載至少間隔 10 分鐘，重新啟動也一樣。
- 下載失敗後等 10 分鐘，連續失敗則加倍，最長 6 小時。

## 開發

| 檔案 | 內容 |
|---|---|
| `index.html` | 整個網頁介面 |
| `catalog.go` | 下載並整理課程資料 |
| `throttle.go` | 限制連線次數 |
| `main.go` | 指令選項與啟動 |
| `api.go`、`API.md` | 網頁與程式使用的 API，以及它的說明 |
| `search.go` | API 的課程搜尋，規則與網頁相同 |
| `plan.go` | 儲存課表，計算衝堂、備選和學分 |
| `names.go` | 系所代碼與課程標籤 |
| `plugins/firefox/` | 複製選課清單的 Firefox 外掛 |

`go test ./...` 不會連線到學校網站。修改 `index.html` 後要重新執行程式才會生效。

## 授權

程式碼採用 [MIT 授權](LICENSE)。課程資料來自國立臺灣科技大學，不在此授權範圍內。
