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
		guilib.SetTheme(t)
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

// fieldRowV 带开关的详情行（排版调试用）。
func fieldRowV(key, id, value string, useTitle bool, minWidth float32, valueFocusable, fixedKey bool) guilib.View {
	kc := guilib.TextCfg{Text: key}
	if useTitle {
		kc.TextStyle = guilib.CurrentTheme().TextStyleTitle
	}
	if minWidth > 0 {
		kc.MinWidth = minWidth
	}
	if fixedKey {
		kc.Sizing = guilib.FixedFixed
	}
	vc := guilib.TextCfg{ID: id, Text: value, Mode: guilib.TextModeWrap, Focusable: valueFocusable}
	return guilib.Row(guilib.ContainerCfg{
		Sizing:  guilib.FillFit,
		VAlign:  guilib.VAlignMiddle,
		Spacing: guilib.SpacingMedium,
		Content: []guilib.View{
			guilib.Text(kc),
			guilib.Text(vc),
		},
	})
}

func bisectRows(fixedKey bool) guilib.View {
	inner := []guilib.View{
		fieldRowV("端口", "b1", "138", true, 104, true, fixedKey),
		fieldRowV("进程名", "b2", "System", true, 104, true, fixedKey),
		fieldRowV("PID", "b3", "4", true, 104, true, fixedKey),
	}
	return guilib.Column(guilib.ContainerCfg{
		Sizing:  guilib.FillFit,
		Spacing: guilib.SpacingPx(4),
		Content: inner,
	})
}

// bisectView 排版调试用：监听地址行对齐方案对比。
func bisectView(w *guilib.Window) guilib.View {
	addrVariant := func(label string, pad guilib.Padding, vAlign guilib.VerticalAlign, style guilib.TextStyle) guilib.View {
		chips := []guilib.View{
			guilib.Badge(guilib.BadgeCfg{Label: "0.0.0.0", TextStyle: style, Padding: pad}),
			guilib.Badge(guilib.BadgeCfg{Label: "::", TextStyle: style, Padding: pad}),
		}
		return guilib.Column(guilib.ContainerCfg{
			Sizing:  guilib.FillFit,
			Spacing: guilib.SpacingPx(4),
			Content: []guilib.View{
				guilib.Label(label, guilib.TextStyle{}),
				guilib.Row(guilib.ContainerCfg{
					Sizing:  guilib.FillFit,
					VAlign:  vAlign,
					Spacing: guilib.SpacingMedium,
					Content: []guilib.View{
						guilib.Text(guilib.TextCfg{
							Text:      "监听地址",
							TextStyle: guilib.CurrentTheme().TextStyleTitleSmall,
							MinWidth:  104,
						}),
						guilib.Row(guilib.ContainerCfg{
							Sizing:  guilib.FillFit,
							Spacing: guilib.SpacingSmall,
							Content: chips,
						}),
					},
				}),
			},
		})
	}
	return guilib.Column(guilib.ContainerCfg{
		Sizing:  guilib.FillFill,
		Padding: guilib.PaddingMedium,
		Spacing: guilib.SpacingSmall,
		Content: []guilib.View{
			addrVariant("X1 NoPadding+中对齐", guilib.NoPadding, guilib.VAlignMiddle, guilib.CurrentTheme().TextStyleDef),
			addrVariant("X2 小内边距+中对齐", guilib.PadAll(guilib.PadSmall), guilib.VAlignMiddle, guilib.CurrentTheme().TextStyleDef),
			addrVariant("X3 NoPadding+上对齐", guilib.NoPadding, guilib.VAlignTop, guilib.CurrentTheme().TextStyleDef),
		},
	})
}
