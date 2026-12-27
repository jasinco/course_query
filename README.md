# 臺科大課程查詢

搜尋臺科大的課程、排課表，並安排志願序的小工具。在自己的電腦上執行，有自己的視窗，也可以改用瀏覽器。

這是學生自製的非官方工具，**不會替你選課**。唯一會動到學校系統的是 [Firefox 外掛](#firefox-外掛)的「匯入志願序」，而且要你在學校的頁面上看過、按下確認才會送出。登記、志願序和結果都以學校的選課系統為準。

*An unofficial course search and timetable planner for NTUST (Taiwan Tech). It runs on your own computer: download it from [Releases](https://github.com/jasinco/course_query/releases), or [build it from source](#從原始碼執行).*

![左邊是課程搜尋與篩選，右邊是每週課表和登記志願的順序](assets/overview.png)

## 開始使用

### 下載與安裝

到 [Releases](https://github.com/jasinco/course_query/releases) 下載符合你電腦的檔案。檔名裡的 `*` 是版本號，一般電腦選 `amd64`，ARM 處理器選 `arm64`。

**Windows 11**

1. 下載 `course-query-setup-*-amd64.exe` 並執行。只會安裝給目前的使用者，不需要系統管理員權限。
2. 從開始功能表開啟「臺科大課程查詢」。

安裝檔沒有付費的開發者簽章，所以 Windows 可能會擋下來，這時按「其他資訊」，再按「仍要執行」。不想安裝的話，下載 `course-query-*-windows-amd64.zip`，解壓縮後執行 `course-query.exe`。

**Linux**

需要 GTK 4.14 和 WebKitGTK 6.0 以上，例如 Ubuntu 24.04、Debian 13、Fedora 40，或更新的版本，以及 Arch Linux。

| 發行版 | 下載 | 安裝 |
|---|---|---|
| Debian、Ubuntu | `course-query_*_amd64.deb` | `sudo apt install ./course-query_*_amd64.deb` |
| Fedora | `course-query-*.x86_64.rpm` | `sudo dnf install ./course-query-*.x86_64.rpm` |
| Arch Linux 和其他 | `course-query-*-linux-amd64.tar.gz` 和 `install.sh` | `sh install.sh course-query-*-linux-amd64.tar.gz` |

三種方式都會在應用程式選單加上「臺科大課程查詢」，並加上 `course-query` 指令。`install.sh` 只安裝在你的家目錄，不需要 root，也會告訴你缺少哪個套件；移除時執行 `sh install.sh --uninstall`。

Ubuntu 24.04 以上請用 `.deb`。它附有 AppArmor 設定檔，WebKitGTK 需要它才能在沙箱裡顯示網頁；用 `install.sh` 安裝的話，會改用瀏覽器開啟。

**macOS**

下載 `course-query-*-macos-arm64.zip`（Intel 處理器選 `amd64`）並解壓縮，在那個資料夾裡執行 `xattr -d com.apple.quarantine course-query`，再執行 `./course-query`。

移除或更新程式都不會刪掉你的課表。

### 從原始碼執行

需要 [Go](https://go.dev/dl/) 1.27.3、[Node.js](https://nodejs.org/) 22.12 和 [pnpm](https://pnpm.io/installation) 12 以上。

```sh
git clone https://github.com/jasinco/course_query.git
cd course_query
make run
```

`make run` 會先產生網頁，再編譯並開啟程式。更新原始碼後，再執行一次就會重新產生有變動的部分。只想編譯的話用 `make`，要加[選項](#選項)就寫成 `make run ARGS="-semester 1151"`。

沒有 `make`（例如在 Windows 上）時，依序執行：

```sh
pnpm --dir frontend install
pnpm --dir frontend build
go run .
```

兩種方式都會開啟視窗。第一次執行要先下載課程資料，大約 20 秒。

### 視窗與瀏覽器

- **關閉視窗就會結束程式。** 視窗開著的時候，瀏覽器也可以用 <http://127.0.0.1:8765> 開啟同一份課表，兩邊的修改會同步。
- **想一直用瀏覽器**，執行時加上 `-browser`，並在終端機按 Ctrl+C 結束。
- **想讓程式留在背景**，用 `-open=false` 執行。之後再執行一次 `./course-query` 會開啟視窗，關掉視窗時背景的程式會繼續執行。
- **匯出的 CSV** 會存到「下載」資料夾，並開啟那個資料夾。
- **找不到網頁元件時**會改用瀏覽器開啟。視窗用系統的網頁元件顯示畫面，macOS 和 Windows 11 已經內建，Linux 的安裝套件會一起裝好 WebKitGTK。
- **畫面不順時**，加上 `-browser` 改用瀏覽器。在 Linux 上，視窗預設用顯示卡繪圖，但虛擬機器和部分 NVIDIA 官方驅動程式除外，因為視窗可能會空白或打不開；這時用處理器繪圖，視窗越大越慢。使用 NVIDIA 官方驅動程式時，需要 620 以上的版本和 Wayland，而且沒有其他廠牌的顯示卡，才會預設用顯示卡。可以用 `-gpu on` 試試看，視窗空白就改回來。
- **選單**：在 Windows 和 Linux 上按 Alt 或 F10 會顯示，可以縮放畫面、重新載入，或改用瀏覽器開啟。

如果 8765 連接埠被其他程式佔用，會依序改用 8766、8767、18765、28765。全部都被佔用時會說明原因：關掉佔用的程式後重新開啟，或用 `-port` 指定別的。

同一時間只能執行一個 course-query，因為課表等資料存在 JSON 檔案裡，兩個程式同時寫會互相蓋掉。已經在執行時再開一次，只會回到原本的視窗或頁面；要換學期或連接埠，請先結束原本的程式。

程式停止回應時，開著的頁面會在下方提示。這段時間的修改會先留在頁面裡，重新執行程式後自動存回。

## 功能

- **找課**：用課名、老師、課號或備註搜尋，再依系所、年級、通識向度、必選修、名額等條件篩選。選系所時可以直接打簡稱或代碼，例如「資工」或 CS；通識向度可以同時選好幾個。
- **用正規表示式找課**：在搜尋框裡用 `/` 把條件包起來，例如 `/^資料|結構/` 會找「資料」開頭或含有「結構」的課，後面還可以再加一般的關鍵字，例如 `/^資料|結構/ w3`。`^` 和 `$` 是課名、課號、老師，或單位加備註的開頭和結尾；要找括號本身就寫 `\(`。沒有包起來的文字照原樣搜尋。
- **找某系某年級的課**：同時選單位和年級，例如資訊工程系、一年級，就會列出學校排給那個班級的課，包括國文等其他單位開的課。按「只看本系開的課」可以排除那些課。
- **用時段找課**：在課表上點選或拖曳空白時段，只列出那些時段的課。關掉「顯示課表」會讓已選的課只剩外框，有課的時段也能選，方便找替代的課。
- **排課表**：加入課程後會顯示總學分，並提醒衝堂。
- **先試放再加入**：指著清單裡的一門課，課表上就會用白色標出它的時段，衝堂時變成紅色。
- **看課表上的課**：指著課表上的一門課，就會展開完整課名、老師、時間、教室和你的留言，同一門課的其他時段也會亮起來。
- **捲動**：清單的捲軸可以直接拉到任何一門課，也可以用 Page Up、Page Down、空白鍵、Home 和 End。滑鼠在課表那一側時，捲動的就是課表。
- **留言**：每門課都可以寫一段只給自己看的提醒，例如「開學前問加簽」。按課名打開詳細資料就能寫，有留言的課在清單和課表上會有小標記，指著它就能看到內容。從課表移除課程不會刪掉留言，複製清單時也不會帶出去。
- **收藏**：按課程旁邊的 ☆ 把它記下來，之後勾選「已收藏」就能只看這些課。收藏和課表分開，不會算進學分，從課表移除課程也不會取消收藏。
- **匯出 CSV**：把課表存成可以用 Excel 開啟的檔案，包含時間、名額、志願、收藏和你的留言。要傳給別人之前，記得先看過留言那一欄。
- **志願序**：時間重疊的課可以「互為備選」，拖曳 ☰ 排出先後順序，學分只計算一門。每個志願有自己的顏色，課表和清單裡相同；已確定的課都是綠色。
- **中籤機會**：估計每個志願抽中的機會，同一科目（國文、英文、體育等）合在一起算。機會偏低的科目，會建議可以補的同科目課程和更好的順序，按一下就能套用。補的課只從你的系（必修課最多的那個系）和通識、語言、體育課裡挑，不會有其他系開的課。這是依學校 2019 年說明的抽籤方式和目前登記人數的估計，不是保證。
- **匯入選課清單**：把學校選課系統裡的課表或志願序帶進來。可以貼上 [Firefox 外掛](#firefox-外掛)複製的內容，或在「選課清單」、「初選登記選課」頁面按 Ctrl+S 存檔，再選擇那個檔案。兩頁都匯入後，只在「選課清單」裡的課會收在「必修課」裡，不用排志願。
- **帶回學校的頁面**：志願排好後按「複製志願序」，再到學校的「初選登記選課」頁按 [Firefox 外掛](#firefox-外掛)的「匯入志願序」，不用一門一門拖。
- **看過去的成績**：課程的詳細資料會顯示 [myNTUST](https://myntust.com) 上的平均 GPA 和成績分布，並註明是哪個學期、哪位老師。需要自己的 API Token，見[過去成績](#過去成績)。
- **AI 代理的建議**：AI 代理可以排另外一份志願序，附上每門課的理由，不會動到你的。頁面會把它和你目前的順序、中籤機會放在一起比較，由你決定整份採用、只加其中一門，或是略過。採用後可以復原，也不會移除你原本的志願。
- **給 AI 代理和程式使用**：程式執行時提供本機 API，可以查課程、讀取和修改課表，說明見 [API.md](API.md)。也可以直接用[命令列](#命令列)。
- **看上課時間的位置**：在課程的詳細資料裡，指著「時間」就會出現小課表，標出這門課、你已排的課和衝堂的時段。手機上點一下時間即可。
- **課程大綱**：在課程的詳細資料裡按「課程大綱」，會開啟學校的課程查詢頁面並填好課號，按「查詢」後再點「⋯」。

| 關掉「顯示課表」，找同時段的其他課 | 匯入選課清單 |
|---|---|
| ![已選的課只剩外框，選取了週二第 2 到 4 節，左邊列出那些時段的課](assets/ignore.png) | ![匯入視窗，可以貼上課號或選擇存下來的網頁](assets/import.png) |

圖中的課表是範例。

課表、留言、收藏和 AI 代理的建議存在你的電腦裡（Linux 是 `~/.config/course-query/`，Windows 是 `%AppData%\course-query\`，macOS 是 `~/Library/Application Support/course-query/`，裡面的 `plan-1152.json`、`comments-1152.json`、`stars-1152.json` 和 `proposal-1152.json`，每學期各一個檔案），不會上傳。直接點兩下網頁檔使用時，則只存在瀏覽器裡。

> **注意：** 從選課系統存下來的網頁含有你的姓名和登入憑證，請不要分享或上傳。放在 `saved/` 資料夾裡的檔案會被 Git 忽略。

## 選項

使用安裝好的程式時，把 `go run .` 換成 `course-query`，Windows 的寫法見[命令列](#命令列)。

| 指令 | 用途 |
|---|---|
| `go run .` | 開啟最新學期 |
| `go run . -semester 1151` | 開啟指定學期（115 學年度第 1 學期） |
| `go run . -port 9000` | 只用這個連接埠，不自動換成別的 |
| `go run . -browser` | 用瀏覽器開啟，不用視窗 |
| `go run . -open=false` | 只在背景執行，不開啟視窗或瀏覽器 |
| `go run . -gpu on` | 在 Linux 上一律用顯示卡繪製視窗，`off` 則一律不用 |
| `go run . -download` | 在目前的資料夾產生 `courses.js`。在 `frontend/dist` 裡執行 `go run ../.. -download`，之後就可以直接點兩下那裡的 `index.html` 使用 |

## 命令列

程式執行時，可以在另一個終端機視窗查課和修改課表。頁面開著的話，幾秒內就會看到變動。

| 指令 | 用途 |
|---|---|
| `./course-query search 線性代數 -fit -seats` | 找還有名額、不與課表衝堂的課 |
| `./course-query search -dim F -slots F6,F7 -within` | 找週五第 6、7 節的 F 向度通識 |
| `./course-query search '/^資料\|結構/'` | 用正規表示式找課，要加引號 |
| `./course-query show CS1006302` | 一門課的詳細資料 |
| `./course-query star CS1006302` | 收藏一門課，取消用 `unstar` |
| `./course-query search -starred` | 列出收藏的課 |
| `./course-query plan` | 課表、學分、衝堂和備選 |
| `./course-query plan add CS1006302` | 加入課表，移除用 `remove` |
| `./course-query plan rank CS1006302 -at 1` | 排成第 1 志願，取消用 `unrank` |
| `./course-query plan odds` | 估計各志願的中籤機會並建議順序，加上 `-apply` 就套用 |
| `./course-query suggest` | 看 AI 代理建議的志願序。代理用 `suggest add`、`rank`、`why` 等指令修改它，你同意後才用 `suggest pull` 放進課表 |
| `./course-query plan -csv -o 課表.csv` | 把課表存成 CSV，包含留言 |
| `./course-query search -dept CS -csv -o 資工.csv` | 把所有符合的課存成 CSV |
| `./course-query class CS 1` | 學校排給資訊工程系一年級的課 |
| `./course-query grades CS1006302` | 過去成績 |
| `./course-query help` | 所有指令和篩選條件 |

用安裝套件或 `install.sh` 裝好的，可以省略 `./`。從原始碼執行時，把 `./course-query` 換成 `go run .`。加上 `-json` 會輸出 JSON，方便程式讀取。

在 Windows 的 PowerShell 裡，先執行這一行，之後就可以在同一個視窗用 `course-query` 開頭的指令：

```powershell
Set-Alias course-query "$env:LOCALAPPDATA\Programs\course-query\course-query.exe"
```

在這個資料夾裡使用 Claude Code 時，它會透過 `.claude/skills/course-planner` 學會這些指令，可以直接請它幫忙找課。

## 過去成績

成績來自學生團隊經營的 [myNTUST](https://myntust.com)，由同學上傳的成績單統計而成，只供參考。它的服務條款禁止爬蟲，所以這個程式只使用它公開的 [API](https://myntust.com/api)，而且要用你自己的 Token：

1. 在 myNTUST 註冊並登入，完成信箱和學號驗證。
2. 到 [API Token 管理](https://myntust.com/api/management)建立一個 Token 並複製。
3. 在課程查詢裡點任何一門課，按「設定 myNTUST Token 來查詢」，貼上後按「儲存」。

之後打開一門課的詳細資料時，就會查詢那門課，結果在電腦裡保留一週。如果是同一位老師的成績，課程列表也會顯示 GPA。

Token 像密碼一樣，只存在你的電腦裡（和課表同一個資料夾的 `myntust-token`），請不要分享。不想用了，刪除那個檔案即可。

## Firefox 外掛

`plugins/firefox` 會在學校選課系統的兩個頁面右下角加上按鈕：

| 頁面 | 按鈕 | 做什麼 |
|---|---|---|
| 選課清單 | 複製選課清單 | 複製清單裡所有課程的課號 |
| 初選登記選課 | 複製志願序 | 複製「登記志願清單」的課號，依目前的順序 |
| 初選登記選課 | 匯入志願序 | 把課程查詢排好的志願序存到學校的系統 |

### 從學校帶到課程查詢

按下複製的按鈕後回到課程查詢，按「匯入選課清單」，貼到文字框裡，再按「匯入」。直接在頁面上按 Ctrl+V 也會開啟同一個視窗並填好內容。兩頁分開複製、分開貼上，先後都可以。

### 從課程查詢帶到學校

1. 在課程查詢的「登記志願」旁按「複製志願序」。
2. 到學校的「初選登記選課」頁按「匯入志願序」。瀏覽器可能會先問要不要貼上，按「貼上」。在頁面上按 Ctrl+V 也可以。
3. 看過列出來的新順序，再按下確認。**這一步會直接存到學校的系統**，和自己拖曳、輸入課碼一樣。

- 還沒登記的課會先標出來，由你決定要一起加入，還是只排已經登記的。加入時一次一門，每門間隔 3 秒，途中可以停止。
- 學校沒有收下的課會列出來，學校有說明原因時也會一起顯示。
- 只有學校那裡才有的志願會留在最後面，外掛**不會取消任何志願**。
- 存好後會重新載入一次，確認學校存下的順序和你要的相同。學期不同的志願序不會匯入。

### 隱私與安裝

外掛只使用課號、課名和學期，不讀取姓名等個人資料，除了你確認後存到學校的系統，不會連線到任何地方。

**安裝到 Firefox：** 開啟 `about:debugging#/runtime/this-firefox`，按「載入暫用附加元件」，選擇 `plugins/firefox/manifest.json`。Firefox 只允許永久安裝經 Mozilla 簽署的外掛，所以重新啟動後要再載入一次。

**安裝到 Zen Browser：** 可以永久安裝。從 [Releases](https://github.com/jasinco/course_query/releases) 下載 `course-query-firefox.xpi`，或自己打包：

```sh
make plugin   # 產生 course-query.xpi
```

到 `about:config` 把 `xpinstall.signatures.required` 設為 `false`，再把 `.xpi` 檔拖進瀏覽器視窗。這個設定會讓瀏覽器接受任何未簽署的外掛，之後安裝其他外掛時請留意來源。

## 資料更新

資料來自[學校的課程查詢系統](https://querycourse.ntust.edu.tw/QueryCourse/)。頁面開著時每天自動更新一次，也可以按「更新資料」。選課人數是下載當時的數字，不是即時的。

為了不給學校網站太多負擔，程式會限制連線次數，修改程式時請保留這些限制：

- 請求一次只送一個，間隔 3 秒。
- 兩次下載至少間隔 10 分鐘，重新啟動也一樣。
- 下載失敗後等 10 分鐘，連續失敗則加倍，最長 6 小時。
- 班級的課每班每天最多查一次，兩次查詢至少間隔 10 秒，一天最多 20 次。

## 開發

| 檔案 | 內容 |
|---|---|
| `frontend/` | 網頁，用 [Solid](https://www.solidjs.com) 2 和 TypeScript 寫成 |
| `catalog.go` | 下載並整理課程資料 |
| `classes.go` | 查詢各系各年級的課 |
| `grades.go` | 查詢 myNTUST 的過去成績 |
| `throttle.go` | 限制連線次數 |
| `main.go` | 指令選項與啟動 |
| `ports.go` | 選擇連接埠，被佔用時改用別的 |
| `lock.go`、`lock_unix.go`、`lock_windows.go` | 檔案鎖，確保只有一個程式在執行 |
| `cli.go` | 命令列 |
| `api.go`、`API.md` | 網頁與程式使用的 API，以及它的說明 |
| `search.go` | API 的課程搜尋，規則與網頁相同 |
| `plan.go` | 儲存課表，計算衝堂、備選和學分 |
| `comments.go` | 儲存留言 |
| `stars.go` | 儲存收藏 |
| `proposal.go`、`suggest.go` | AI 代理建議的志願序，以及它的指令 |
| `csv.go` | 匯出 CSV |
| `names.go` | 系所代碼與課程標籤 |
| `window.go`、`console_*.go` | 程式的視窗、選單和錯誤訊息，以及 Windows 的主控台 |
| `mygo.config.ts`、`tools/winres/` | 安裝檔的設定，以及 Windows 執行檔的圖示和版本 |
| `tools/try/` | 在 GitHub Actions 上安裝並開啟視窗的檢查 |
| `plugins/firefox/` | Firefox 外掛：`copy.js` 從學校複製清單，`rank.js` 把志願序帶回學校的頁面 |

`go test ./...` 不會連線到學校網站。

修改網頁時執行 `make dev`，開啟它顯示的網址，存檔後畫面就會更新。如果程式已經在執行，就會使用它的資料，否則會自動啟動一個，按 Ctrl+C 時一起結束。這個網頁改到的是你真正的課表。

改好後執行 `make`（會先檢查型別），再重新啟動程式。

### 打包

```sh
make package
```

`dist/` 裡就會有各平台的安裝檔和壓縮檔、Firefox 外掛和校驗碼，也就是 Release 上的那些檔案。Windows 和 Linux 的檔案由 [mygo](https://github.com/egoist/mygo) 依照 `mygo.config.ts` 產生。在 Linux 上要產生 Windows 的安裝檔，需要先安裝 [NSIS](https://nsis.sourceforge.io)，沒有的話會略過。版本號取自 git 標籤，也可以自己指定，或只打包需要的平台：

```sh
make package VERSION=v0.5.0 PLATFORMS="linux/amd64 windows/amd64"
```

Arch Linux 可以把它做成套件，用 pacman 管理：

```sh
make package PLATFORMS=linux/amd64
cd build/linux-amd64 && makepkg -si
```

只要外掛的話用 `make plugin`，會產生 `course-query.xpi`。

### 發佈新版本

先在 [CHANGELOG.md](CHANGELOG.md) 加上新版本的一段，它會成為 Release 頁面的說明。推送版本標籤後，GitHub Actions 會在 Linux、macOS 和 Windows 上測試，執行 `make package`，在 Windows 11 和 Ubuntu 上實際安裝並開啟視窗，都成功才建立 Release：

```sh
git tag -m v0.2.0 v0.2.0
git push origin v0.2.0
```

名稱帶有 `-` 的標籤（例如 `v0.2.0-rc1`）會標示為預先發行版本。

## 授權

程式碼採用 [MIT 授權](LICENSE)。網頁內含的 [Inter](https://github.com/rsms/inter)、[Azeret Mono](https://github.com/displaay/azeret) 和 [Kaisei Tokumin](https://github.com/Font-Kai/Kaisei) 字型採用 [SIL Open Font License 1.1](https://openfontlicense.org)。課程資料來自國立臺灣科技大學，不在此授權範圍內。
