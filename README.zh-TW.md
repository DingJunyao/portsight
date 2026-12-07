# portsight

<div align="center"><img src="assets/icon_256.png" width="128" alt="portsight 圖示"></div>

[English](README.md) | [简体中文](README.zh-CN.md) | 繁體中文

跨平台連接埠佔用檢視與行程結束工具：單一執行檔、免安裝，CLI 與 GUI 雙形態。平時零彈窗直查直殺，權限不夠時才彈系統授權框提權；結束行程先優雅、後強殺。

## 功能特性

- **佔用檢視**：`list` 列出監聽佔用（連接埠、協定、行程名稱、PID、使用者、監聽位址），`-v` 寬表附路徑與命令列，`--connections` 追加活躍連線，`--all` 顯示全部 socket 狀態，`--json` 輸出結構化結果。
- **行程下鑽**：`info <連接埠>` 顯示行程完整詳情：路徑、命令列、啟動時間、父行程，多監聽位址按行程合併。
- **結束行程**：`kill <連接埠>` 先送優雅訊號（Unix `SIGTERM` / Windows `WM_CLOSE`），約 3 秒未退出自動強殺（`SIGKILL` / `taskkill /F /T`），結束後複查連接埠並報告是否釋放。
- **遇障提權**：其他使用者／系統行程的檢視與結束按需彈系統授權框（授權一次，全程複用），不要求整個工具常駐管理員權限。
- **GUI**：佔用表格 + 搜尋過濾 + 重新整理間隔 + 詳情面板 + 結束確認；三平台原生觀感，跟隨系統深淺色。
- **多語言**：簡體中文 / 繁體中文 / English，自動跟隨系統語言。

## 下載安裝

從本儲存庫的 **Releases** 頁面下載對應平台的單一執行檔（Windows / Linux / macOS，amd64 與 arm64），放到 `PATH` 下即可，無需安裝執行環境。

### 從原始碼建置

需要 Go 1.27+（免 cgo，無需 MinGW/clang）：

```bash
go build -o portsight .
```

## 使用

### GUI

```bash
portsight          # 無參數直接開啟視窗
portsight gui      # 同上
```

視窗內：搜尋框按連接埠／行程名稱／PID 過濾；下拉切換佔用範圍（監聽 / 監聽+連線 / 全部）與自動重新整理間隔；點選行檢視行程詳情；「結束此行程」經確認對話框執行。清單裡出現「需提權」標記的項目時，用「提權檢視全部資訊」以管理員權限重新啟動整個 GUI。

### CLI 查詢

```bash
$ portsight list
連接埠  協定  行程名稱      PID    使用者       監聽位址
8080    tcp   java.exe      22152  ME           0.0.0.0
5432    tcp   postgres      200    SYSTEM       127.0.0.1

$ portsight list 8080          # 只看指定連接埠（可多個）
$ portsight list --connections # 追加 ESTABLISHED 等活躍連線
$ portsight list --all         # 全部 socket 狀態
$ portsight list -v            # 寬表：附路徑與命令列
$ portsight list --json        # 供 jq 解析的結構化輸出

$ portsight info 8080          # 下鑽：路徑、命令列、啟動時間、父行程
```

### CLI 結束

```bash
$ portsight kill 8080          # 互動模式：先列目標，確認後結束
將結束以下行程:
  PID 22152  java.exe
確認結束? [y/N] y
PID 22152 (java.exe) 已結束 [優雅]
連接埠 8080 已釋放

$ portsight kill 8080 --dry-run   # 只預覽目標，不執行
$ portsight kill 8080 --yes       # 跳過確認（腳本模式必須明確給 --yes）
```

腳本模式（stdin 非終端機）下沒有 `--yes` 的 `kill` 會立即拒絕執行並回傳非零結束碼，絕不懸停等待輸入。

## 提權

portsight 平時以目前權限工作，碰到讀不出／動不了的行程才提權，且授權一次全程複用：

| 平台 | 授權方式 | GUI 策略 |
| --- | --- | --- |
| Windows | UAC 授權框 | 以管理員權限重新啟動自身，重啟後清單／詳情／結束全部本地直讀直殺 |
| Linux | `sudo -n` 優先，否則 `pkexec`（圖形認證框） | 同上 |
| macOS | 系統密碼授權框（osascript） | 同上 |

CLI 側首次提權會拉起常駐提權代理（經系統授權框），之後的檢視／結束經本機 IPC 複用授權，不再逐操作彈框；代理在父行程退出或閒置 10 分鐘後自動消亡。提權執行只結束「使用者確認過的 PID 且此刻仍佔用該連接埠」的目標，連接埠佔用已變化的一律跳過，絕不按裸連接埠殺。

## 多語言

介面與輸出自動跟隨系統語言，支援三套文案：

- 简体中文（預設源語言）
- 繁體中文（台灣用語：行程、連接埠、協定、使用者…）
- English

判定順序：`PORTSIGHT_LANG` 環境變數 → 系統語言（Windows 讀使用者 UI 語言；Unix 讀 `LANGUAGE`/`LC_ALL`/`LC_MESSAGES`/`LANG`）→ English。語言在行程啟動時判定，`PORTSIGHT_LANG=en`（或 `zh-CN` / `zh-TW`）可強制指定。

## 平台說明

- **Windows**：發布建置為 GUI 子系統（無黑框）；從 PowerShell/cmd 直接執行 CLI 子命令會自動附回主控台。
- **macOS**：僅 Apple Silicon（arm64）提供 GUI；Intel Mac 只支援 CLI。
- **Linux arm64**（樹莓派等 SBC）：無 GL 3.3 環境自動回退 CPU 軟體渲染，可用 `GOGUI_RENDERER` 明確指定。

## 安全設計

- 系統行程（PID ≤ 1、4）與 portsight 自身行程硬性拒絕結束，前端無法繞過。
- 提權密碼只在系統認證對話框（UAC / pkexec / osascript）輸入，不經軟體層。
- 腳本模式禁互動提示：不確認就不動手。
- 身分認不出的佔用項目（PID 未知）先提權識別、經確認後才可能成為目標，全程不出現「結束 PID 0」。

## 更多文件

- 架構決策：`docs/adr/`（技術堆疊、提權策略、終止策略、GUI 框架、平台觀感、多語言）
- 需求規格：`docs/specs/`（使用者故事）
- 術語表：`CONTEXT.md`
