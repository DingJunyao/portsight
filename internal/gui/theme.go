package gui

import (
	"runtime"

	guilib "github.com/go-gui-org/go-gui/gui"
)

// 平台观感（ADR-0005）：按 GOOS 选用 go-gui 内置平台预设主题对
// （浅色 / 深色），让同一套视图代码在三端分别呈现 WinUI / AppKit /
// GNOME 观感，并通过 FollowSystemAppearance 跟随系统明暗切换。
// 主题注册名即 ThemeGet 的键，深色名 = 浅色名 + "-dark"。
const (
	themeStyleWindows = "windows"
	themeStyleMacOS   = "macos"
	themeStyleGnome   = "gnome"
	themeStyleLight   = "light"
	themeStyleDark    = "dark"
)

// windowsUIFont 中文 Windows 应用的原生 UI 字体：默认 Segoe UI
// 不含中文，回退字体不可控；其余平台留系统默认（macOS 回退苹方、
// Linux 走 fontconfig，中文回退均由系统保证）。
const windowsUIFont = "Microsoft YaHei UI"

// platformThemeStyles 返回当前平台的 [浅色, 深色] 主题注册名。
func platformThemeStyles() (light, dark string) {
	switch runtime.GOOS {
	case "windows":
		return themeStyleWindows, themeStyleWindows + "-dark"
	case "darwin":
		return themeStyleMacOS, themeStyleMacOS + "-dark"
	case "linux":
		return themeStyleGnome, themeStyleGnome + "-dark"
	default:
		return themeStyleLight, themeStyleDark
	}
}

// themeStyleFor 解析冒烟/调试用的主题样式名（windows/macos/gnome）；
// 空串或未知值按宿主平台自动选择。
func themeStyleFor(style string) (light, dark string) {
	switch style {
	case themeStyleWindows, themeStyleMacOS, themeStyleGnome:
		return style, style + "-dark"
	default:
		return platformThemeStyles()
	}
}

// loadTheme 取注册主题并做应用级调整：
//   - WithPadding(false)：切掉主题给容器默认加的 12px 内边距，
//     行高收紧（否则每个 Row 都会被 padding 撑到 ~42px）；
//   - Windows 宿主钉微软雅黑（与样式名无关：按渲染平台决定中文字体）。
func loadTheme(name string) (guilib.Theme, bool) {
	t, ok := guilib.ThemeGet(name)
	if !ok {
		return guilib.Theme{}, false
	}
	if runtime.GOOS == "windows" {
		cfg := t.Cfg
		cfg.TextStyleDef.Family = windowsUIFont
		t = guilib.ThemeMaker(cfg)
	}
	return t.WithPadding(false), true
}

// applyPlatformTheme 把当前平台浅色主题设为应用默认主题：
// 未跟随系统外观的窗口（软渲染冒烟、无法读取系统设置的桌面）用它兜底。
func applyPlatformTheme() {
	applyThemeStyle("")
}

// applyThemeStyle 按样式名设置应用默认主题（冒烟渲染的三平台预览入口）。
func applyThemeStyle(style string) {
	light, _ := themeStyleFor(style)
	if t, ok := loadTheme(light); ok {
		guilib.SetTheme(t)
	}
}

// followSystemAppearance 让窗口跟随 OS 明暗设置在平台主题对之间切换。
// 必须在 backend.Run 之前调用：Windows 首帧标题栏即为正确明暗
// （OnInit 在窗口显示之后才跑，从那里调用会看到明暗跳变）。
// OS 报告不了明暗时窗口保持应用默认主题，保持跟随以便后端挂上后生效。
func followSystemAppearance(w *guilib.Window, style string) {
	lightName, darkName := themeStyleFor(style)
	light, okL := loadTheme(lightName)
	dark, okD := loadTheme(darkName)
	if okL && okD {
		w.FollowSystemAppearance(light, dark)
	}
}
