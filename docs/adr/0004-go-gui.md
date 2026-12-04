# GUI 框架：go-gui（统一前端、免 cgo）

维护者对 GUI 的要求：观感轻量、二进制小。调研结论：Go/Rust 均无跨平台真原生控件方案（自绘或 WebView 二选一）。期间曾短暂决定按平台分框架（Windows walk / Linux+macOS gotk3），随后发现 go-gui 并拍板采用：纯 Go、MIT、GPU 自绘渲染（Metal/OpenGL/WebGL 桌面端全免 cgo）、50+ 控件、虚拟化 Table/DataGrid。代价（已知并接受）：go-gui 为 0.x 年轻项目（9 个月、192 star、5 贡献者、v0.101.0，API 可能破坏性变更），观感为「现代自绘」而非系统原生控件；go.mod 锁定版本对冲，升级前读 CHANGELOG 并跑 GUI 冒烟。同时废弃 ADR-0001 的 Fyne 选型（同位自绘但 44MB、全平台 cgo、表格能力弱）。

## 备选方案

- walk + gotk3 分平台：原生观感最优，但 2-3 套 GUI 永久维护，macOS 无 Cocoa 方案。
- 保持 Fyne：同位自绘但更重。
- Wails / Tauri：真窗口+WebView，观感为网页。

## 后果

- 全项目 CGO_ENABLED=0：Windows 构建不再需要 MinGW，CI 可单机交叉编译全部平台。
- go-gui 版本迭代极快（三天一个 minor），升级需谨慎。
- 观感为现代自定义风格，不追求系统原生控件（维护者已接受）。
