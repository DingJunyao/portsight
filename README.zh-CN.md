# portsight

<div align="center"><img src="assets/icon_256.png" width="128" alt="portsight 图标"></div>

[English](README.md) | 简体中文 | [繁體中文](README.zh-TW.md)

跨平台端口占用查看与进程结束工具：单二进制、免安装，CLI 与 GUI 双形态。平时零弹窗直查直杀，权限不够时才弹系统授权框提权；结束进程先优雅、后强杀。

## 功能特性

- **占用查看**：`list` 列出监听占用（端口、协议、进程名、PID、用户、监听地址），`-v` 宽表附路径与命令行，`--connections` 追加活跃连接，`--all` 显示全部套接字状态，`--json` 输出结构化结果。
- **进程下钻**：`info <端口>` 展示进程完整详情：路径、命令行、启动时间、父进程，多监听地址按进程合并。
- **结束进程**：`kill <端口>` 先发优雅信号（Unix `SIGTERM` / Windows `WM_CLOSE`），约 3 秒未退出自动强杀（`SIGKILL` / `taskkill /F /T`），结束后复查端口并报告是否释放。
- **遇障提权**：其他用户/系统进程的查看与结束按需弹系统授权框（授权一次，全程复用），不要求整个工具常驻管理员权限。
- **GUI**：占用表格 + 搜索过滤 + 刷新间隔 + 详情面板 + 结束确认；三平台原生观感，跟随系统深浅色。
- **多语言**：简体中文 / 繁體中文 / English，自动跟随系统语言。

## 下载安装

从本仓库的 **Releases** 页面下载对应平台的单文件可执行程序（Windows / Linux / macOS，amd64 与 arm64），放到 `PATH` 下即可，无需安装运行时。

### 从源码构建

需要 Go 1.27+（免 cgo，无需 MinGW/clang）：

```bash
go build -o portsight .
```

## 使用

### GUI

```bash
portsight          # 无参数直接打开窗口
portsight gui      # 同上
```

窗口内：搜索框按端口/进程名/PID 过滤；下拉切换占用范围（监听 / 监听+连接 / 全部）与自动刷新间隔；点选行查看进程详情；「结束该进程」经确认对话框执行。列表里出现「需提权」标记的条目时，用「提权查看全部信息」以管理员权限重启整个 GUI。

### CLI 查询

```bash
$ portsight list
端口    协议  进程名        PID    用户         监听地址
8080    tcp   java.exe      22152  ME           0.0.0.0
5432    tcp   postgres      200    SYSTEM       127.0.0.1

$ portsight list 8080          # 只看指定端口（可多个）
$ portsight list --connections # 追加 ESTABLISHED 等活跃连接
$ portsight list --all         # 全部套接字状态
$ portsight list -v            # 宽表：附路径与命令行
$ portsight list --json        # 供 jq 解析的结构化输出

$ portsight info 8080          # 下钻：路径、命令行、启动时间、父进程
```

### CLI 结束

```bash
$ portsight kill 8080          # 交互模式：先列目标，确认后结束
将结束以下进程:
  PID 22152  java.exe
确认结束? [y/N] y
PID 22152 (java.exe) 已结束 [优雅]
端口 8080 已释放

$ portsight kill 8080 --dry-run   # 只预览目标，不执行
$ portsight kill 8080 --yes       # 跳过确认（脚本模式必须显式给 --yes）
```

脚本模式（stdin 非终端）下没有 `--yes` 的 `kill` 会立即拒绝执行并返回非零退出码，绝不挂起等待输入。

## 提权

portsight 平时以当前权限工作，碰到读不出/动不了的进程才提权，且授权一次全程复用：

| 平台 | 授权方式 | GUI 策略 |
| --- | --- | --- |
| Windows | UAC 授权框 | 以管理员权限重启自身，重启后列表/详情/结束全部本地直读直杀 |
| Linux | `sudo -n` 优先，否则 `pkexec`（图形认证框） | 同上 |
| macOS | 系统密码授权框（osascript） | 同上 |

CLI 侧首次提权会拉起常驻提权代理（经系统授权框），之后的查看/结束经本机 IPC 复用授权，不再逐操作弹框；代理在父进程退出或空闲 10 分钟后自动消亡。提权执行只结束「用户确认过的 PID 且此刻仍占用该端口」的目标，端口占用已变化的一律跳过，绝不按裸端口杀。

## 多语言

界面与输出自动跟随系统语言，支持三套文案：

- 简体中文（默认源语言）
- 繁體中文（台湾用语：行程、連接埠、協定、使用者…）
- English

判定顺序：`PORTSIGHT_LANG` 环境变量 → 系统语言（Windows 读用户 UI 语言；Unix 读 `LANGUAGE`/`LC_ALL`/`LC_MESSAGES`/`LANG`）→ 英语。语言在进程启动时判定，`PORTSIGHT_LANG=en`（或 `zh-CN` / `zh-TW`）可强制指定。

## 平台说明

- **Windows**：发布构建为 GUI 子系统（无黑框）；从 PowerShell/cmd 直接运行 CLI 子命令会自动附回控制台。
- **macOS**：仅 Apple Silicon（arm64）提供 GUI；Intel Mac 只支持 CLI。
- **Linux arm64**（树莓派等 SBC）：无 GL 3.3 环境自动回退 CPU 软渲染，可用 `GOGUI_RENDERER` 显式指定。

## 安全设计

- 系统进程（PID ≤ 1、4）与 portsight 自身进程硬性拒绝结束，前端无法绕过。
- 提权密码只在系统认证对话框（UAC / pkexec / osascript）输入，不经软件层。
- 脚本模式禁交互提示：不确认就不动手。
- 身份认不出的占用条目（PID 未知）先提权识别、经确认后才可能成为目标，全程不出现「结束 PID 0」。

## 更多文档

- 架构决策：`docs/adr/`（技术栈、提权策略、终止策略、GUI 框架、平台观感、多语言）
- 需求规格：`docs/specs/`（用户故事）
- 术语表：`CONTEXT.md`
