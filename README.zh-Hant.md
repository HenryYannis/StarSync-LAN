# StarSync-LAN

[简体中文](README.md) | **繁體中文** | [English](README.en.md)

基於 Syncthing 的輕量級區域網路多中心星型（Multi-Hub Star）檔案同步工具 —— 專為告別全網狀 P2P 導致的 Wi-Fi 空口壅塞與連線爆炸而設計。適用於小型公司、培訓機構、電腦教室、實驗室等數十台裝置在同一區域網路內的零配置團隊檔案同步。

[![Build Portable ZIP](https://github.com/HenryYannis/StarSync-LAN/actions/workflows/build.yml/badge.svg)](https://github.com/HenryYannis/StarSync-LAN/actions/workflows/build.yml)
![Go Version](https://img.shields.io/badge/Go-1.20-00ADD8?logo=go&logoColor=white)
![Syncthing Core](https://img.shields.io/badge/Syncthing-v1.27.0-0891B2)
![Platform](https://img.shields.io/badge/Windows-7%20%7C%2010%20%7C%2011-0078D6?logo=windows&logoColor=white)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

---

## 為什麼需要 StarSync-LAN？

傳統的全網狀 P2P 同步工具（如微力同步、Resilio Sync 等會自動組成全網狀互連的工具，或手動配對成網狀的 Syncthing）會讓區域網路內的所有裝置兩兩互連（**Full Mesh**）。當同一個 Wi-Fi 下有 $N$ 台裝置時，連線數會以 $\frac{N(N-1)}{2}$ 呈平方倍暴增：

- **35 台電腦全網互連** = **595 對** P2P 連線、持續的心跳與索引同步扇出、雙倍無線空口消耗（`電腦A -> 路由器 -> 電腦B`），極易耗盡家用或電信商路由器的 Wi-Fi 空口資源與轉發能力。
- **35 台電腦使用 StarSync-LAN（3 中心星型）** = **99 對**連線（約 100 對），終端裝置之間零直連互傳，大幅降低無線通道爭用與路由器負載；且任一台中心主機離線時，其餘中心主機仍可維持全網同步。

```text
  傳統全網狀互連 (595 對連線)               StarSync-LAN 多中心星型 (~100 對連線)
        PC1 ─── PC2 ─── PC3                        Hub-1 ═══════ Hub-2
         │  ╲  ╱ │  ╲  ╱ │                        ╱  │  ╲       ╱  │  ╲
        PC4 ─── PC5 ─── PC6                     PC1 PC2 PC3   PC4 PC5 PC6
   (Wi-Fi 空口壅塞、連線數爆炸)                (終端僅連中心節點，大幅減負)
```

---

## 核心特性

- **多中心星型拓撲**：在 `hubs.txt` 中指定 `2~3` 台常開機的主力電腦作為中心節點（Hub）。終端機僅連線至中心節點，中心節點之間自動互連並同步全網檔案。
- **零設定預設資料夾配對**：徹底解決原版 Syncthing 繁瑣的雙向手動確認問題。終端機首次啟動自動綁定中心節點，中心節點後台透過本地 REST API 自動放行區網新裝置，並自動共享**預設同步資料夾**。
- **全網統一免安裝可攜包**：所有電腦使用完全相同的一份 `.zip`（不區分伺服器/用戶端版本），所有設定、憑證與索引資料庫皆存放於 `./data` 目錄，解壓即用。
- **區網防壅塞最佳化**：自動關閉全域探索（Global Discovery）、公網中繼（Relaying）、UPnP、匿名統計回報與自動更新，並限制並行資料夾同步數，減少不必要的背景探測與外網流量。
- **極簡原生 Win32 系統匣**：純 Go 開發（無 Electron/Python 執行環境），老舊電腦秒開、極低記憶體佔用，自動寫入目前使用者開機自啟（`HKCU\...\Run`），結束時乾淨關閉子程序 `syncthing.exe`。
- **完整 Windows 相容性**：採用 **Go 1.20** + **Syncthing v1.27.0**（已停用自動更新），同一份壓縮檔即可相容 **Windows 7 / Windows 10 / Windows 11**。

> 📌 **預設資料夾與額外資料夾的共享規則說明（非 Bug，依設計生效）**：
> - **預設共享資料夾（`starsync-shared`）**：用於全網零設定同步。中心節點會自動勾選所有已配對裝置，且每次重啟時會自動補齊遺漏的共享勾選——**若有裝置不需同步全員檔案，請勿放在預設資料夾中**。
> - **手動新增的額外資料夾（如教師專用、分組資料夾）**：**不會**自動共享給全員。中心節點預設關閉「自動接收資料夾」，需在接收端網頁上手動點擊一次「新增」同意接收；在中心節點取消勾選任何裝置後，也不會再被自動加回。（學生機對中心機仍保留自動接收，方便老師單向分發資料夾給指定學生。）

---

## 快速開始（3 步驟部署）

> 📖 **圖文使用教學**：[StarSync-LAN 詳細圖文部署教學](https://xbkjz.cn/posts/2026/12-07-starsync-lan-tutorial/) ｜ 🚀 **高速下載鏡像**：[files.xbkjz.cn/apps/starsync-lan](https://files.xbkjz.cn/apps/starsync-lan/)

1. **下載壓縮檔**：從 [GitHub Releases](https://github.com/HenryYannis/StarSync-LAN/releases)（或 [下載鏡像](https://files.xbkjz.cn/apps/starsync-lan/)）下載 `StarSync-LAN-win64.zip`（64 位元）或 `StarSync-LAN-win32.zip`（32 位元，相容老舊裝置與混用環境），解壓至 `2~3` 台常開機的主力電腦（中心節點）。
2. **填寫 `hubs.txt`**：
   - 在這幾台中心節點上雙擊執行 `StarSync.exe`，再雙擊右下角系統匣圖示開啟 `http://127.0.0.1:8384`。
   - 複製每台中心節點的**裝置 ID（Device ID）**，填入 `hubs.txt`（每行一個 ID）。
   - *（選填）* 在 ID 後空一格附上固定區網 IP，直連更快：
     ```text
     XXXXXXX-XXXXXXX-XXXXXXX-XXXXXXX-XXXXXXX-XXXXXXX-XXXXXXX-XXXXXXX tcp://192.168.1.100:22000
     ```
3. **批次分發**：將包含已填妥 `hubs.txt` 的整個 `StarSync` 資料夾複製到其餘所有電腦，每台雙擊執行一次 `StarSync.exe`，在彈窗中選擇本機同步資料夾後即可自動組網、自動配對並開啟開機自啟動。

---

## 系統匣操作與目錄結構

- **雙擊系統匣圖示**：以預設瀏覽器開啟 `http://127.0.0.1:8384`，可檢視已連線裝置、同步進度或變更同步資料夾路徑。
- **右鍵選單**：
  - `打开管理界面 (127.0.0.1:8384)`
  - `开机自启动`（支援一鍵勾選/取消，手動取消後不會再自動復選）
  - `使用教程`
  - `检查更新`
  - `重启 StarSync`（熱重啟核心並重新讀取 `hubs.txt`）
  - `退出 StarSync`（同步安全停止後台 `syncthing.exe`）

```text
StarSync/
├── StarSync.exe           # 純 Go 1.20 原生 Win32 系統匣啟動器
├── hubs.txt               # 中心節點 Device ID 名單（建議 2~3 台）
├── LICENSE                # MIT 授權條款（Go 系統匣包裝器）
├── core/
│   ├── syncthing.exe      # 內建 Syncthing v1.27.0 核心
│   └── LICENSE            # Syncthing MPL-2.0 授權文本
└── data/                  # 首次執行自動產生的可攜設定、憑證與索引庫
```

---

## 從原始碼編譯

使用內建的 GitHub Actions（`.github/workflows/build.yml`）即可在雲端自動編譯打包，無需本地開發環境。如需手動交叉編譯，請使用 **Go 1.20**：

```bash
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags="-H windowsgui -s -w" -o StarSync.exe .
```

將編譯出的 `StarSync.exe` 與 `core/syncthing.exe`（v1.27.0 以相容 Win 7，或置於同目錄）放在一起即可執行。

---

## 致謝

本專案核心同步引擎基於開源專案 [Syncthing](https://syncthing.net/)（MPL-2.0 授權）。

---

## 授權條款

- 本專案（Go 系統匣包裝器）以 **MIT** 授權條款開源，全文見 [LICENSE](LICENSE)。
- 分發包內附的同步引擎 `core/syncthing.exe` 為 **Syncthing v1.27.0**，採用 **MPL-2.0** 授權條款，其授權文本隨包提供於 `core/LICENSE`，原始碼見 [syncthing/syncthing](https://github.com/syncthing/syncthing/releases/tag/v1.27.0)。
