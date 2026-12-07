//go:build !(darwin && amd64)

package gui

import (
	guilib "github.com/go-gui-org/go-gui/gui"

	"portsight/internal/i18n"
)

// macOS 原生菜单栏（ADR-0005）：App 菜单（关于/退出 ⌘Q 由 go-gui
// 自动装配）、自动装配的 Edit/Window 标准菜单、「查看 → 刷新 ⌘R」。
// go-gui 的原生菜单仅 macOS 后端生效，其余平台 SetNativeMenubar
// 静默无操作，因此调用方用 runtime.GOOS 分流、此处不设构建标签。
func installNativeMenubar(app *guilib.App, w *guilib.Window, version string) {
	// 菜单项与快捷键都经窗口命令注册表路由：AppKit 点击 → CommandID
	// → 主窗口 QueueCommand → Execute（帧线程，可直接触碰状态）。
	if err := w.RegisterCommands(
		guilib.Command{
			ID:       "view.refresh",
			Label:    i18n.T("刷新"),
			Shortcut: guilib.Shortcut{Key: guilib.KeyR, Modifiers: guilib.ModSuper},
			Global:   true,
			Execute: func(_ *guilib.Event, w *guilib.Window) {
				refreshAsync(w)
			},
		},
		guilib.Command{
			ID:     "app.about",
			Label:  i18n.T("关于 portsight"),
			Global: true,
			Execute: func(_ *guilib.Event, w *guilib.Window) {
				showAbout(w, version)
			},
		},
	); err != nil {
		return // 命令注册失败时退回无原生菜单：应用仍可用
	}
	app.SetNativeMenubar(guilib.NativeMenubarCfg{
		AppName:           "portsight",
		IncludeEditMenu:   true, // 复制/粘贴等标准 Edit 菜单（搜索框、详情文本可用）
		IncludeWindowMenu: true,
		AboutActionID:     "app.about", // 关于项走自建对话框而非系统 About 面板
		Menus: []guilib.NativeMenuCfg{
			{
				Title: i18n.T("查看"),
				Items: []guilib.NativeMenuItemCfg{
					{ID: "view.refresh", Text: i18n.T("刷新"), CommandID: "view.refresh",
						Shortcut: guilib.Shortcut{Key: guilib.KeyR, Modifiers: guilib.ModSuper}},
				},
			},
		},
	})
}

// showAbout 关于对话框（macOS App 菜单「关于 portsight」入口）。
func showAbout(w *guilib.Window, version string) {
	w.Dialog(guilib.DialogCfg{
		ID:         "about",
		DialogType: guilib.DialogCustom,
		Title:      i18n.T("关于 portsight"),
		// WithPadding(false) 之后对话框需显式内边距，否则内容贴边
		Padding:  guilib.PaddingLarge,
		MinWidth: guilib.Some(float32(320)),
		CustomView: func(w *guilib.Window) guilib.View {
			lines := []string{
				"portsight " + version,
				i18n.T("跨平台端口占用查看与进程结束工具"),
				"Windows · Linux · macOS",
			}
			body := make([]guilib.View, 0, len(lines)+1)
			for _, l := range lines {
				body = append(body, wrapText(l))
			}
			body = append(body, guilib.Row(guilib.ContainerCfg{
				Sizing:  guilib.FillFit,
				HAlign:  guilib.HAlignEnd,
				Spacing: guilib.SpacingMedium,
				Content: []guilib.View{
					guilib.Button(guilib.ButtonCfg{
						ID:       "about-ok",
						Label:    i18n.T("好"),
						Variant:  guilib.ButtonPrimary,
						Padding:  guilib.PaddingMedium,
						MinWidth: 88,
						OnClick: func(ctx guilib.EventCtx) {
							ctx.Window.DialogDismiss()
						},
					}),
				},
			}))
			return guilib.Column(guilib.ContainerCfg{
				Sizing:  guilib.FillFit,
				Spacing: guilib.SpacingMedium,
				Content: body,
			})
		},
		FocusID: "about-ok",
	})
}
