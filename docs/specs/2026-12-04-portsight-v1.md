# portsight v1 规格说明书

日期：2026-12-04
来源：grill-with-docs 共识（术语见 [CONTEXT.md](../../CONTEXT.md)，决策记录见 [docs/adr/](../adr/)）

## 1. 问题陈述

开发机上端口冲突（EADDRINUSE）是高频痛点。定位并结束占用进程在不同平台需要记忆不同的命令链：Windows 是 `netstat -ano | findstr` + `taskkill`（PowerShell 写法尤其反直觉），Unix 是 `lsof`/`ss` + `kill`。要查看或结束其他用户/系统进程时，现有做法要求以管理员/root 重新运行，打断工作流。

现有开源工具均只覆盖一部分：jkfran/killport（CLI 单文件但默认即杀、无提权、无 GUI）、productdevbook/port-killer（GUI 精良但无 Linux、无 CLI）、treadiehq/port-kill（GUI 仅 macOS）、TNT-Likely/killport（仅托盘）。**没有任何工具同时做到：查看优先、按需提权、GUI+CLI 合一、三平台单文件。**

## 2. 方案概述

portsight：Go 单二进制，三层结构：

```
┌───────────┐  ┌───────────┐
│  CLI 前端  │  │  GUI 前端  │   薄壳：解析参数 / 渲染表格
└─────┬─────┘  └─────┬─────┘
      └───────┬──────┘
       ┌──────▼──────┐
       │   core 内核  │   占用查询、进程详情、终止、提权判定与执行
       └─────────────┘
```

- 无参数或 `portsight gui` → 窗口模式；带参数 → CLI 模式（见 ADR-0001 后果）。
- 内核是唯一包含平台差异代码的层；两个前端不直接接触系统 API。
- GUI 与 CLI 并行推进（共识），共享同一内核接口。
- GUI 前端统一 go-gui（ADR-0004，2026-12-04 变更）：纯 Go、免 cgo、GPU 自绘渲染；过滤、范围、刷新等 UI 逻辑为共享纯逻辑层。

## 3. 用户故事

### CLI 查询

1. 开发者运行 `portsight list`，看到全部「占用」（监听）条目表格：端口、协议（TCP/UDP）、进程名、PID、用户、监听地址（如 `0.0.0.0:8080`），无需记忆平台命令。
2. 运行 `portsight list 8080`，只显示与 8080 相关的条目；支持多个端口参数。
3. 运行 `portsight list --connections`，额外显示活跃连接（ESTABLISHED 等）；`--all` 显示全部套接字状态（见 CONTEXT.md「占用」）。
4. 运行 `portsight list --json`，输出结构稳定、可被 jq 解析的 JSON；脚本模式退出码语义稳定。
5. 指定端口无占用时，`list` 正常退出（码 0）并明确提示无占用；`kill` 无占用时同样幂等成功。

### CLI 结束

6. 交互模式运行 `portsight kill 8080`：先展示将被结束的目标（PID + 进程名 + 路径）并等待确认；拒绝则不产生任何终止动作。确认列表按进程合并：同一 PID 的多个监听地址只出现一行。
7. 确认后先发优雅信号（Unix SIGTERM / Windows GUI 程序 WM_CLOSE）；约 3 秒未退出自动强杀（SIGKILL / `taskkill /F /T`，Windows 连带子进程树）；结束后复查端口并报告「已释放」。
8. 脚本模式（stdin 非终端）运行 `portsight kill 8080` 且无 `--yes`：立即拒绝执行、输出原因、非零退出码，绝不挂起等待输入（见 CONTEXT.md「交互模式 / 脚本模式」）。
9. `portsight kill 8080 --dry-run`：只输出目标预览，不终止任何进程，退出码 0；`--dry-run` 与 `--yes` 组合仍只预览。
10. 对 PID 1 和 portsight 自身进程的结束请求，硬性拒绝并说明原因（CLI 与 GUI 一致）。

### 提权

11. 当前权限不足以完整查看的条目（如其他用户/系统进程），在 `list` 和 GUI 中带「需提权」标记；用户对该条目发起操作（查看详情 / 结束）时弹系统授权框（Windows UAC、macOS 系统授权对话框、Linux pkexec/sudo）。授权文案按平台区分，Linux/macOS 不出现 UAC 字样（2026-12-06 变更）。
12. 授权成功后自动继续原操作并展示完整结果；拒绝授权则操作中止并明确报告，不降级为半吊子输出。info 对受限条目在交互模式下询问提权补全，拒绝时保留已有信息并在 stderr 提示 sudo 重试（2026-12-06 变更）。**GUI 授权一次（2026-12-06 第三次变更）**：GUI 遇到需提权操作时，确认后以管理员权限重启自身（一次授权），重启后列表/详情/结束全部本地直读直杀、无提权标记。**CLI 授权一次**：识别 + 结束经常驻提权代理合并为一次授权，代理不可用时退回一次性模式。
13. 平时操作自身权限内目标时，全程零提权弹窗；sudo/root/提升后运行 portsight 时，其他用户的进程视为权限内目标（2026-12-06 变更）。

### 提权安全（2026-12-06 需求变更：真机反馈驱动）

21. 身份未知（PID 拿不到）的占用条目绝不作为终止目标：`info`/`kill` 先提权识别进程身份，向用户展示真实 PID/进程名/路径并确认后才提权执行；`kill` 全流程任何输出都不得出现「结束 PID 0」。
22. kill 永远不按裸端口执行：提权任务必须携带用户确认过的 PID+端口对，提升副本校验「该 PID 此刻仍占用该端口」后才终止，占用已变化（进程退出/换属主/PID 复用）的一律跳过并在报告中说明。

### GUI 提权查看全部与平台观感（2026-12-06 需求变更）

23. GUI 检测到列表存在需提权条目（进程名/用户当前权限读不出）时，底栏结束按钮左侧显示「提权查看全部信息」按钮（无选中时独占右下角）；点击确认后**以管理员权限重启** GUI，重启后列表/详情/结束全部本地直读直杀（管理员视角无提权标记）。授权取消/失败在结果区明确报告，当前窗口保留。
24. GUI 按 GOOS 呈现各平台原生观感（Windows=WinUI、macOS=AppKit、Linux=GNOME 预设主题），跟随系统深/浅色模式整体切换；macOS 提供原生菜单栏（App 菜单关于/退出 ⌘Q、标准 Edit、查看→刷新 ⌘R、窗口菜单）。

### GUI

14. 启动即显示全部占用表格，默认五列：端口、进程名、PID、用户、监听地址；搜索框按端口/进程名/PID 实时过滤；支持手动刷新与可调自动刷新间隔。
15. 占用范围过滤器三档：监听（默认）/ 加活跃连接 / 全部状态，与 CLI 参数一一对应。
16. 选中条目打开详情面板：可执行文件路径、完整命令行、启动时间、父进程（PID + 进程名）；权限不足时显示「需提权」标记，授权后补全。
17. 点击结束 → 确认弹窗（PID + 进程名 + 路径）→ 执行与故事 7 相同的优雅→强杀流程 → 行更新或移除，失败时明确报错。

### 分发

18. CI 矩阵产出三平台（Windows、Linux、macOS）× amd64、arm64 的单文件二进制，无运行时依赖；macOS arm64 附带最小 .app 包（双击启动不经终端）。macOS GUI 仅支持 arm64（go-gui 框架限制），darwin/amd64 产物为 CLI-only、GUI 启动时给出明确指引（2026-12-06 变更）。

### 多语言（2026-12-06 需求变更）

25. 界面与输出支持简体中文、繁体中文、英语三套文案，进程启动时自动跟随系统语言：Windows 读用户 UI 语言（中文按子语言分简繁），Unix 读 `LANGUAGE`/`LC_ALL`/`LC_MESSAGES`/`LANG`；三语之外与读不到的兜底为英语（ADR-0006）。
26. `PORTSIGHT_LANG` 环境变量（`zh-CN`/`zh-TW`/`en`）显式覆盖系统判定；语言在进程内钉死一次，提权子进程同机同用户自动判定一致。README 提供同样的三语言版本。

### CLI 下钻（2026-12-04 需求变更：查看时下钻进程信息）

19. `portsight info <端口>` 展示该端口所有占用进程的完整详情：进程名、PID、用户、监听地址、可执行路径、完整命令行、启动时间、父进程（PID + 进程名）；按进程合并展示，同一 PID 的多个监听地址合并为一行；`info --json` 输出同构数据（`addrs` 数组）；端口无占用时明确提示并以退出码 2 结束。
20. `portsight list --verbose`（`-v`）在精简五列之后追加「路径」「命令行」两列；`-v --json` 在基础字段之上追加 `exe`、`cmdline`。

## 4. 已定决策

对话中敲定，不再翻案（详见对应 ADR / CONTEXT.md）：

| 决策 | 内容 | 出处 |
|---|---|---|
| 技术栈 | Go + Fyne，gopsutil 枚举 | ADR-0001 |
| 提权策略 | 遇障才提权，操作时授权、授权后自动续作 | ADR-0002 |
| 提权安全 | kill 不按裸端口执行：提权任务携带确认的 PID+端口，副本校验占用未变化；管理员视角不再标记需提权 | ADR-0002（2026-12-06 变更） |
| 结束策略 | 先优雅约 3 秒，超时自动强杀 | ADR-0003 |
| 占用定义 | 默认 LISTEN（TCP LISTEN / UDP 绑定），扩展需显式开启 | CONTEXT.md |
| CLI 行为契约 | 交互/脚本双模式，脚本模式禁交互提示 | CONTEXT.md |
| 防误杀 | 确认展示目标 + `--dry-run` + 拒杀 PID 1/自身；不维护保护端口名单 | 共识 |
| GUI 形态 | 单窗口列表，关窗即退；托盘后置 | 共识 |
| 推进顺序 | 内核 + CLI + GUI 并行 | 共识 |
| 项目身份 | 开源，命名 portsight | 共识 |
| CLI 下钻 | `info <端口>` 详情卡 + `list -v` 宽表 + GUI 详情字段扩充（2026-12-04 变更） | 共识 |
| GUI 框架 | go-gui（纯 Go、免 cgo、GPU 自绘），替代 ADR-0001 的 Fyne（ADR-0004，2026-12-04 变更） | 共识 |
| 平台渲染 | Linux arm64 GUI 默认 CPU 渲染（SBC 无 GL 3.3 core），`GOGUI_RENDERER=gl` 可覆盖；macOS GUI 仅 arm64 | 2026-12-06 变更 |
| 多语言 | 简中原文作键 + 繁中/英语目录，系统语言自动判定，`PORTSIGHT_LANG` 覆盖（ADR-0006，2026-12-06 变更） | 共识 |

规格补充（综合时钉死的小默认，拆票时可调）：

- 命令面：`portsight [gui] | list [端口...] | info <端口> | kill <端口...>`，外加 `--help` / `--version`。
- `list` 退出码：0 正常（含空结果）、1 出错；`kill` 无占用为幂等成功（码 0），方便脚本重试；`info` 无占用为查询落空（码 2）。
- 优雅→强杀的超时为约 3 秒，具体常数实现阶段定，不进配置。

## 5. 测试决策

**接缝（seam）**：整个 v1 的测试靶心是内核的两个稳定接口——

```go
type OccupancyFilter struct {
    Ports     []uint16
    Scope     OccupancyScope // Listen | WithConnections | All
}

func List(filter OccupancyFilter) ([]Occupancy, error)
// Occupancy 含 Port, Protocol, PID, ProcessName, User, Addr, NeedsElevation

type TerminateOptions struct {
    DryRun  bool
    AssumeYes bool
    Confirm func(target Occupancy) bool // 交互确认由前端注入
}

func Terminate(targets []Occupancy, opts TerminateOptions) (TerminateReport, error)
```

- 提权是内核内部细节：`NeedsElevation` 是条目字段，`Terminate` 自行完成提升与结果回传，前端只消费报告。
- 平台差异（TCP 表枚举、进程信息、信号/强杀）在内核内再隔离一层进程表接口，单元测试注入 fake 进程表，不依赖真机状态。
- CLI 与 GUI 是薄壳：CLI 层测试参数解析与交互/脚本模式分流；GUI 手工验收（表格、过滤、确认弹窗、提权标记）。
- 集成冒烟（每平台一条）：启动监听测试端口的子进程 → `List` 可见 → `Terminate` → `List` 消失。
- 「完成」的定义：故事 1-18 在维护者 Windows 日常机全数通过；CI 三平台编译与单元测试绿。

## 6. 明确不做

- 托盘/菜单栏常驻、开机自启（GUI 后置形态）。
- K8s 端口转发管理、Cloudflare Tunnel 集成（port-killer 的地盘，不追）。
- SSH 远程端口管理（port-kill 的特色）。
- 容器（Docker/OrbStack 等）端口映射识别与容器终止——v1 不做，内核接口已可扩展。
- 内置保护端口名单。
- CPU / 内存占用列展示（端口卫士有，v1 不做，数据源已备）。
- watch/监控模式、端口变化通知、自动更新。
- macOS 公证与签名（v1 提供 Gatekeeper 绕过说明即可）。
- Windows 之外平台的提权 GUI 密码框自绘（交给 pkexec / 系统对话框）。
- 系统原生控件观感（go-gui 为 GPU 自绘渲染，接受现代自定义观感，见 ADR-0004）。

## 7. 补充说明

- Windows 提权预告（实现阶段展开）：授权后拉起独立的提升辅助进程完成动作，结果经标准输出/临时文件回传原进程；查看详情与终止共用同一条提权路径。
- 发布渠道（scoop / winget / Homebrew tap）属发布阶段工作，v1 只保证 GitHub Releases 有产物。
- 本地目录现为 `E:\port_killer`，开源仓库名用 portsight；目录是否随之改名不影响规格。
- 竞品调研结论保留在本 spec 第 1 节，作为差异化定位的依据，后续 README 可直接引用。
