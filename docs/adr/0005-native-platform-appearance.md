# GUI 平台原生观感：平台预设主题 + 跟随系统明暗 + macOS 原生菜单栏

维护者要求 GUI 在每个系统上都有原生体验，而不是三端一套「现代自绘」的均质样式。go-gui 内置了按平台精调的预设主题对：`windows`/`windows-dark`（WinUI：微软雅黑基线 12px、直角细线、WinUI 蓝）、`macos`/`macos-dark`（AppKit：系统字体基线 13px、发丝线、#007AFF、焦点光晕）、`gnome`/`gnome-dark`（Adwaita：系统字体基线 15px、#3584E4）。据此决策：GUI 启动按 `runtime.GOOS` 选择对应平台主题对（不识别的平台回退通用 `light`/`dark`），并以 `FollowSystemAppearance` 跟随系统深/浅色设置在主题对之间整体切换（含标题栏明暗）；Windows 宿主继续钉微软雅黑 UI（默认字体不含中文，回退不可控；macOS/Linux 的中文回退由系统字体栈保证，不钉字体）；macOS 后端安装原生菜单栏（App 菜单关于/退出 ⌘Q 由 go-gui 自动装配、标准 Edit/窗口菜单、「查看 → 刷新 ⌘R」经窗口命令注册表路由），Windows/Linux 无全局菜单栏惯例、保持窗口内工具行。此前 ADR-0004「观感为现代自定义风格，不追求系统原生」的表述由本决策取代：框架仍是自绘渲染，但观感按平台主题对齐各自的设计语言。

## 备选方案

- 维持单一 windows 主题（现状）：三端样式一致但都不原生。
- 按 GOOS 自定义三套主题：维护成本高，go-gui 预设已按平台精调。
- 分平台换 GUI 框架：ADR-0004 已否决。

## 后果

- 三端同一套视图代码，观感差异收敛在主题层（背景、强调色、错误色、字号、控件几何），新控件无需按平台写样式分支。
- 深浅色切换是主题对整体切换：`guismoke <png> [windows|macos|gnome]` 可离线预览三端浅色形态。
- macOS 原生菜单栏只在 `backend.RunApp` 的 App 生命周期下生效；`SetNativeMenubar` 在无原生菜单支持的平台静默无操作。
