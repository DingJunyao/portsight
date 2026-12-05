package gui

import (
	"runtime"
	"time"

	guilib "github.com/go-gui-org/go-gui/gui"

	"portsight/internal/core"
)

// DebugWindow 构造与 Run 相同配置（主题/字体/hinting）的窗口，并注入一份
// fake 选中详情，供离线渲染视觉调试（cmd/guismoke）使用。
func DebugWindow(version string) *guilib.Window {
	applyDebugTheme()
	s := fakeUIState()
	return guilib.NewWindow(guilib.WindowCfg{
		State:             s,
		Title:             "portsight " + version,
		Width:             980,
		Height:            620,
		EnableTextHinting: true,
		OnInit: func(w *guilib.Window) {
			w.SetView(mainView)
			confirmKill(w, core.Occupancy{Port: 8080, Protocol: core.TCP, PID: 22152, ProcessName: "java.exe"},
				`C:\opt\jdk\jdk8u512-b09\bin\java.exe`)
		},
	})
}

func applyDebugTheme() {
	if t, ok := guilib.ThemeGet("windows"); ok {
		if runtime.GOOS == "windows" {
			cfg := t.Cfg
			cfg.TextStyleDef.Family = "Microsoft YaHei UI"
			t = guilib.ThemeMaker(cfg)
		}
		guilib.SetTheme(t.WithPadding(false))
	}
}

func fakeUIState() *uiState {
	return &uiState{
		scope:    scopeLabels[0],
		interval: intervalLabels[0],
		all: []core.Occupancy{
			{Port: 138, Protocol: core.UDP, PID: 4, ProcessName: "System", User: "SYSTEM", Addr: "172.28.128.1"},
			{Port: 8080, Protocol: core.TCP, PID: 22152, ProcessName: "java.exe", User: "WIN-LVKVKG7DIAO\\STF-DJY", Addr: "0.0.0.0"},
		},
		selPID:   22152,
		selPort:  8080,
		selProto: core.TCP,
		selAddr:  "0.0.0.0",
		detail: &core.ProcessDetail{
			Occupancy: core.Occupancy{
				Port: 8080, Protocol: core.TCP, PID: 22152,
				ProcessName: "java.exe", User: "WIN-LVKVKG7DIAO\\STF-DJY", Addr: "0.0.0.0",
			},
			Addrs:      []string{"0.0.0.0", "::"},
			Exe:        `C:\opt\jdk\jdk8u512-b09\bin\java.exe`,
			Cmdline:    `java -Dserver.port=8080 -jar sre-mes.jar --spring.profiles.active=dev`,
			StartTime:  time.UnixMilli(1764800000000),
			ParentPID:  1960,
			ParentName: "bash.exe",
		},
		report: []string{"PID 22152 (java.exe) 已结束 [强杀]", "端口 8080 已释放"},
	}
}

// bisectView 排版解剖：fieldRow 各属性对行距的贡献。
func bisectView(w *guilib.Window) guilib.View {
	pair := func(label string, key guilib.TextCfg, val guilib.TextCfg) guilib.View {
		return guilib.Column(guilib.ContainerCfg{
			Sizing:  guilib.FillFit,
			Spacing: guilib.SpacingPx(4),
			Content: []guilib.View{
				guilib.Label(label, guilib.TextStyle{}),
				guilib.Row(guilib.ContainerCfg{
					Sizing:  guilib.FillFit,
					VAlign:  guilib.VAlignMiddle,
					Spacing: guilib.SpacingMedium,
					Content: []guilib.View{guilib.Text(key), guilib.Text(val)},
				}),
				guilib.Row(guilib.ContainerCfg{
					Sizing:  guilib.FillFit,
					VAlign:  guilib.VAlignMiddle,
					Spacing: guilib.SpacingMedium,
					Content: []guilib.View{guilib.Text(key), guilib.Text(val)},
				}),
			},
		})
	}
	baseKey := guilib.TextCfg{Text: "端口"}
	baseVal := guilib.TextCfg{Text: "138"}

	minKey := guilib.TextCfg{Text: "端口", MinWidth: 104}

	titleKey := guilib.TextCfg{Text: "端口"}
	titleKey.TextStyle = guilib.CurrentTheme().TextStyleTitleSmall

	wrapVal := guilib.TextCfg{Text: "138", Mode: guilib.TextModeWrap, Sizing: guilib.FillFit, Focusable: true}

	return guilib.Column(guilib.ContainerCfg{
		Sizing:  guilib.FillFill,
		Padding: guilib.PaddingMedium,
		Spacing: guilib.SpacingSmall,
		Content: []guilib.View{
			pair("B0 基线", baseKey, baseVal),
			pair("B1 键 MinWidth104", minKey, baseVal),
			pair("B2 键 TitleSmall", titleKey, baseVal),
			pair("B3 值 wrap+FillFit+Focusable", baseKey, wrapVal),
			pair("B4 全组合（当前 fieldRow）", minKey, wrapVal),
		},
	})
}
