# 技术栈选型：Go + Fyne

port_killer 要求 Windows/Linux/macOS 三平台、主流架构的单文件二进制，同时提供 GUI 与 CLI，且依赖越少越好。决定采用 Go + Fyne：Go 静态编译天然满足单文件与交叉编译；gopsutil 提供成熟的跨平台端口/进程枚举；Fyne 提供 GUI 且不需要 webview。

## 备选方案

- Rust + egui：产物更小、无 cgo，但维护者零 Rust 基础，学习成本与开发周期不划算。
- Java + JavaFX：维护者最熟，但 jpackage 产物 50MB 起步，违背轻量单文件初衷。
- Tauri 2：GUI 最精致，但 Windows 依赖 WebView2、Linux 依赖 webkitgtk，不满足少依赖。

## 后果

- Fyne 走 cgo：Windows 本机构建需要 MinGW-w64，跨平台发布依赖 CI 矩阵（各平台各自构建）。
- 单二进制双形态：无参数或 `gui` 子命令进入窗口模式，带参数进入 CLI 模式。
