# AGENTS.md

本文件约定本仓库的 AI 协作方式。项目事实以代码和构建配置为准；发现过时或与用户当前要求冲突的内容，指出并按适用的当前要求处理。

## 项目与入口

portsight：跨平台端口占用查看与进程结束工具。单二进制（免 cgo），CLI + GUI（go-gui）双形态，遇障才提权，先优雅后强杀。开源名 portsight，开发目录 E:\port_killer。

- `main.go`：入口分流——GUI 模式、CLI 子命令、`--elevated-run` 提权子进程、`--elevated-agent` 常驻提权代理（CLI）、`--elevated-relaunch` 提权重启的 GUI 实例。
- `internal/app`：模式路由；`internal/cli`：一次性命令（list/info/kill，交互与脚本双模式）。
- `internal/core`：内核接缝——`List`/`Info`/`Terminate`、拒杀规则 `RefuseReason`、报告渲染 `ReportLines`；平台差异（套接字枚举/信号/taskkill）隔离在内核内。
- `internal/gui`：go-gui 主界面（表格/详情/分割条/提权 UI）；`internal/elevate`：提权链路（Windows runas + UAC，Linux pkexec/sudo，macOS osascript）。GUI 提权 = 以管理员权限重启自身（`--elevated-relaunch`，ADR-0002 第三次变更）；CLI 提权 = 常驻提权代理 `--elevated-agent`（授权一次全程复用，父进程退出/空闲 10 分钟自动消亡）或一次性文件模式兜底。
- `cmd/guismoke`：soft 后端离线渲染 PNG，排版调试不依赖真窗口。
- `cmd/icongen`：纯 Go 图标生成器（确定性绘制），产出 `assets/` 的 PNG/ICO/ICNS；根目录 `rsrc_windows_*.syso` 内嵌 Windows exe 图标，随 `go build` 自动链接。
- `docs/adr/`：架构决策（0001 技术栈、0002 遇障提权、0003 先优雅后强杀、0004 go-gui、0005 平台原生观感）；`docs/specs/`：需求规格（24 条用户故事）；`.scratch/portsight/tickets/`：任务票；`CONTEXT.md`：术语表。

## 任务处理

- 默认中文，简洁说明结论、依据和必要的下一步。问答/检查/审查默认只读；实现/修复/修改请求可直接编辑范围内文件。
- 先阅读相关实现、调用方和测试；澄清影响业务含义、验收或外部操作目标的关键问题，常规实现选择自行处理。
- 简单任务直接执行，复杂任务按需规划或委派，不自动展开整套技能流程，不扩大功能和重构范围。
- 修改前检查已有变更，保留用户工作，直接冲突时先沟通；只整理本次涉及的代码、格式和注释。

## 编码约定

- 语言 Go 1.27（见 go.mod），格式化用 gofmt（无 EditorConfig 等额外格式配置）；注释用中文说明业务意图。
- 分层：内核 `internal/core` 是唯一平台差异层；GUI/CLI 为薄壳，不直接接触系统 API。新增能力先进内核接缝（`List`/`Info`/`Terminate` 及其选项），前端只消费结果。
- 平台分支用构建标签（`//go:build windows` / `!windows`）或 `runtime.GOOS` 运行时分流（提权方式、控制台修复）。
- 新增工具、方法、转换、校验、常量或枚举前检索当前/相关模块、公共能力和已有依赖；阅读候选实现、调用方和必要测试，确认语义、空值、副作用及事务边界再直接复用。
- 不复制、换名或增加无职责包装，不引入循环依赖；不适用时优先兼容扩展，确需新增则说明差异，避免过度抽象。仅删除本次确认无用的代码。
- 业务状态、类型码、字典、错误码、阈值、时长、配置键使用常量/枚举/配置，说明单位并放在最小作用域；同义值一处定义，不机械提取基础字面量，不改变存储/接口/序列化契约。
- 可执行文件输出（portsight*.exe、dist/）不入库；调试 PNG 输出到 `.scratch/` 且已被忽略。

## go-gui 框架要点（v0.101.0，踩坑记录）

- darwin/amd64 链接期即报 `macOS_requires_arm64__Intel_Macs_are_not_supported`：Intel Mac 不支持，`internal/gui` 与 `cmd/guismoke` 以 `!(darwin && amd64)` 标签排除，平台只留 CLI。
- Linux 框架在「EGL 能打开但建 GL 3.3 core 上下文失败」时（树莓派等 SBC）不会自动降级，而是窗口初始化失败直接退出：`renderer_linux_arm64.go` 在 arm64 默认置 `GOGUI_RENDERER=soft`（用户显式设置时尊重用户）。
- `backend.Run` 遇 GPU 上下文失败会 `os.Exit(1)`，应用层捕获不到；渲染问题只能在调 `backend.Run` 之前用环境变量规避。
- `Window.Dialog` 支持事件路径之外的调用方（worker/QueueCommand），在 goroutine 里弹确认框是安全的。
- 平台观感走 go-gui 内置平台预设主题对（`windows`/`macos`/`gnome` + 各自 `-dark`），`gui.Run` 按 GOOS 选择并 `FollowSystemAppearance` 跟随系统明暗（ADR-0005）；不要写死单一主题名。Windows 宿主必须钉微软雅黑 UI（默认字体不含中文），跟随系统明暗要在 `backend.Run` 之前调用才有首帧正确的标题栏明暗。
- 主题默认给容器加 12px padding：必须 `SetTheme(t.WithPadding(false))`，否则每个 Row 被撑到 ~42px；控件（Input/Select/Button/Dialog）需各自显式 `Padding` 恢复盒子外观。
- 表格列宽 = Value 文本测量宽：`ColumnWidthDefault` 不参与测量，`ColumnWidthMin` 是唯一地板（均分地板会导致恒出横向滚动条）；逐列权重用尾随空格撑测量宽实现（`padCell`）。
- Splitter：`Ratio` 必须每帧从状态回传（`OnChange` 存回），否则拖动被重置；`Orientation: SplitterVertical` 为上下分割；未选中时用 `Collapsed: SplitterCollapseSecond` 折叠详情面板。
- 可选中/复制文本：`TextCfg.Focusable: true`；自动换行：`Mode: TextModeWrap`；容器限高滚动：`Scrollable: true` + `ScrollMode: ScrollVerticalOnly`（禁横滚）+ `MaxHeight`。
- 对话框：`DialogCustom` = `CustomView` + 自建按钮 + `DialogDismiss`；`WithPadding(false)` 后对话框需显式 `Padding`，否则样式崩坏。
- 需要在真窗口外验证布局时，用 `cmd/guismoke`（`soft.RenderToPNG`）离线渲染 PNG 后直接查看，不猜样式。

## 构建与验证

仓库根目录执行；免 cgo，无需 MinGW/clang。

```bash
# 常规构建（Windows 发布形态：GUI 子系统无黑框 + 符号裁剪，约 19.7MB）
CGO_ENABLED=0 go build -ldflags "-s -w -H windowsgui -X main.version=<版本>" -o portsight.exe .

# 测试（全平台纯 Go）
CGO_ENABLED=0 go test ./...

# 交叉编译验证（Windows、Linux amd64/arm64、macOS arm64 全功能；
# macOS amd64 为 CLI-only——go-gui 框架不支持 Intel Mac，GUI 需编译通过且启动给出指引）
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /dev/null .
CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build ./...

# GUI 离线渲染调试（输出 PNG 到指定路径）
go run ./cmd/guismoke <out.png>

# 重新生成图标资产（assets/ 的 PNG/ICO/ICNS 与各尺寸预览；改图形后重跑）
go run ./cmd/icongen -out assets -preview .scratch/icon-preview

# 图标改动后同步 Windows 资源对象（icongen 生成 icon.ico 后执行；
# rsrc_windows_*.syso 入库，go build 自动内嵌 exe 图标）
go run github.com/akavel/rsrc@v0.10.0 -ico assets/icon.ico -arch amd64 -o rsrc_windows_amd64.syso
go run github.com/akavel/rsrc@v0.10.0 -ico assets/icon.ico -arch arm64 -o rsrc_windows_arm64.syso
```

- Windows 构建必须带 `-H windowsgui`（否则双击出现黑框）；CLI 从 PowerShell 运行依赖 `main_windows.go` 的 AttachConsole 回附。
- 图标：`assets/` 由 `cmd/icongen` 确定性绘制（PNG 受 .gitignore 全局忽略、`!assets/*.png` 白名单放行）；GUI 运行时窗口图标经 `assets.IconPNG`（go:embed）走 `WindowCfg.IconPNG`；macOS .app 图标由 CI 打包 `assets/icon.icns`。
- CI（`.github/workflows/build.yml`）：6 目标矩阵构建 + 单测 + CLI 冒烟（起监听 → list 可见 → kill → 复查释放）+ SHA256；发布 release 或手动 dispatch 触发；Release 资产按 `portsight-<版本>-<平台>-<架构>[.exe]` 命名，macOS 附 .app 打包的 dmg，各资产带同名 .sha256。CI 已在真实远端运行（2026-12-07 v1.0.0）。

## 测试与运行边界

- 业务行为变化更新测试；测试不依赖网络和管理员权限（提权/拒杀路径用包级变量注入 fake，如 `elevate.RunElevatedKill`、`fakeKiller`）。
- 真机 UAC 验收（弹授权框、提权杀 SYSTEM 进程）属于人工验收项，不放进自动化测试。
- `--elevated-run` 模式是提权子进程：执行任务、写结果文件后退出，不进入主界面、不做单实例检查。
- `--elevated-agent` 模式是常驻提权代理：监听 IPC 执行提权任务，不进入主界面、不做单实例检查；随父进程退出或空闲 10 分钟自动消亡。

## 操作边界

- 常规任务编辑可直接执行；删除无关文件、丢弃用户改动、重置或改写历史须明确授权。
- 结束进程是本工具的核心功能，但对系统进程（PID ≤ 1、4）和自身进程的拒杀规则（`core.RefuseReason`）不可放松；提权必须经用户确认的 UAC 流程。
- 不输出或提交密钥、Token、密码、敏感连接信息；个人设置与凭证留在本地私有配置。
- 仅按用户要求 commit；push、合并、发布须相应授权。提交前核查差异和暂存区，作者沿用 Git 配置，提交后报告 commit 与推送状态。

## 交付与按需资料

- 说明改动、关键文件及实际验证命令/结果，区分编译、测试、运行、部署；未执行、跳过或失败须说明原因，不把静态检查写成运行成功。
- 架构决策变更写 `docs/adr/`（沿用现有编号与格式）；新术语进 `CONTEXT.md`；需求或验收变化更新 `docs/specs/` 对应故事；任务状态更新 `.scratch/portsight/tickets/`。
- 接口契约（内核 `List`/`Info`/`Terminate` 签名与 JSON 字段）变化时同步 CLI/GUI 两端与 `docs/specs/`；无数据库、无 SQL 交付。
- 设计文档及图示仅在用户明确要求时提供；不引入数据库、工单系统或与本工具无关的流程。

## 按需资料

以下资料只在触发条件成立时读取，不预加载：

- 改动内核接缝或平台差异实现前：读 `docs/adr/0001`（技术栈背景）、`docs/adr/0002`（提权策略）、`docs/adr/0003`（终止策略）、`docs/adr/0004`（GUI 框架）。
- 需求或验收有歧义时：读 `docs/specs/2026-12-04-portsight-v1.md`（24 条用户故事）与 `CONTEXT.md`（占用、提权、下钻等术语定义）。
- 排版/样式问题：先 `go run ./cmd/guismoke` 离线渲染定位，再改代码；go-gui 框架细节优先查模块缓存内源码（`go env GOMODCACHE` 下 `go-gui-org/go-gui@v0.101.0`）与官方 `examples/`。
