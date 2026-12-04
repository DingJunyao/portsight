package gui

import (
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	guilib "github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend"

	"portsight/internal/core"
)

// Run opens the main window and blocks until it is closed.
func Run(version string) int {
	// 采用 go-gui 内置的 WinUI/Fluent 风格主题（Windows 11 观感）：
	// 细线直角控件、原生 12px 字号梯、WinUI 蓝强调色
	if t, ok := guilib.ThemeGet("windows"); ok {
		// 中文 UI 钉微软雅黑 UI（中文 Windows 应用的原生字体；
		// 默认 Segoe UI 不含中文，回退字体不可控）。其余平台留系统默认。
		if runtime.GOOS == "windows" {
			cfg := t.Cfg
			cfg.TextStyleDef.Family = "Microsoft YaHei UI"
			t = guilib.ThemeMaker(cfg)
		}
		guilib.SetTheme(t)
	}
	w := guilib.NewWindow(guilib.WindowCfg{
		State:  &uiState{scope: scopeLabels[0], interval: intervalLabels[0]},
		Title:  "portsight " + version,
		Width:  980,
		Height: 620,
		// 字形主干对齐像素网格：分数缩放（125%/150%）下文字更实、不发虚
		EnableTextHinting: true,
		OnInit: func(w *guilib.Window) {
			w.SetView(mainView)
			refreshAsync(w)
			restartTicker(w)
		},
	})
	backend.Run(w)
	return 0
}

type uiState struct {
	mu         sync.Mutex
	all        []core.Occupancy
	loading    bool
	err        error
	query      string
	scope      string
	interval   string
	tickerStop chan struct{}

	// 选中与详情（007）：selPID==0 表示无选中。
	// 身份四元组 PID+Port+Protocol+Addr：双栈条目仅地址不同，必须按鼠标点击的行选中
	selPID     int32
	selPort    uint16
	selProto   core.Protocol
	selAddr    string
	detail     *core.ProcessDetail
	detailErr  error
	detailBusy bool

	// 结束流程（007）
	killing bool
	report  []string
}

// refreshAsync 后台拉取占用数据，完成后唤醒重绘（任何 goroutine 均可调 InvalidateLayout）。
func refreshAsync(w *guilib.Window) {
	s := guilib.State[uiState](w)
	s.mu.Lock()
	if s.loading {
		s.mu.Unlock()
		return
	}
	s.loading = true
	scope := scopeFromLabel(s.scope)
	s.mu.Unlock()
	w.InvalidateLayout()

	ctx := w.Ctx()
	go func() {
		entries, err := core.List(core.OccupancyFilter{Scope: scope})
		select {
		case <-ctx.Done():
			return
		default:
		}
		s.mu.Lock()
		s.all, s.err, s.loading = entries, err, false
		s.mu.Unlock()
		w.InvalidateLayout()
	}()
}

// restartTicker 按当前间隔重启自动刷新定时器；手动模式仅停止。
func restartTicker(w *guilib.Window) {
	s := guilib.State[uiState](w)
	s.mu.Lock()
	if s.tickerStop != nil {
		close(s.tickerStop)
		s.tickerStop = nil
	}
	d := intervalFromLabel(s.interval)
	if d <= 0 {
		s.mu.Unlock()
		return
	}
	stop := make(chan struct{})
	s.tickerStop = stop
	s.mu.Unlock()

	ctx := w.Ctx()
	go func() {
		tk := time.NewTicker(d)
		defer tk.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ctx.Done():
				return
			case <-tk.C:
				refreshAsync(w)
			}
		}
	}()
}

func mainView(w *guilib.Window) guilib.View {
	s := guilib.State[uiState](w)
	s.mu.Lock()
	query, scope, interval := s.query, s.scope, s.interval
	all, loading, lerr := s.all, s.loading, s.err
	selPID, selPort, selProto, selAddr := s.selPID, s.selPort, s.selProto, s.selAddr
	killing, report := s.killing, s.report
	s.mu.Unlock()

	filtered := filterEntries(all, query)
	data := make([][]string, 0, len(filtered)+1)
	data = append(data, []string{"端口", "协议", "进程名", "PID", "用户", "监听地址"})
	for _, o := range filtered {
		data = append(data, []string{
			strconv.Itoa(int(o.Port)),
			string(o.Protocol),
			o.ProcessName,
			strconv.Itoa(int(o.PID)),
			o.User,
			o.Addr,
		})
	}
	tableCfg := guilib.TableCfgFromData(data)
	tableCfg.ID = "ports-table"
	// FillFill：表格高度受限于窗口，超出部分内部滚动+虚拟化（默认 FillFit 会撑开整页）
	tableCfg.Sizing = guilib.FillFill
	// showcase 风格：无边框 + 冻结表头（滚动时表头常驻）
	tableCfg.BorderStyle = guilib.TableBorderNone
	tableCfg.FreezeHeader = true
	tableCfg.CellPadding = guilib.PadAll(guilib.PadMedium)
	// 列宽地板 = 窗口可用宽的均分：六列恒铺满窗口（内容更宽则横向滚动）
	// 注意：列宽测量只看 Value 文本，ColumnWidthDefault 不参与测量，只有 Min 是地板
	if ww, _ := w.WindowSize(); ww > 24 {
		tableCfg.ColumnWidthMin = (float32(ww) - 24) / 6
	}
	// 键盘可导航、单选；索引空间是 cfg.Data（0 = 冻结表头）
	tableCfg.Focusable = true
	tableCfg.OnSelect = onSelectTable
	for i, o := range filtered {
		if selPID != 0 && o.PID == selPID && o.Port == selPort && o.Protocol == selProto && o.Addr == selAddr {
			tableCfg.Selected = map[int]bool{i + 1: true}
			tableCfg.CurrentRow = guilib.Some(i + 1)
			break
		}
	}

	content := []guilib.View{
		guilib.Row(guilib.ContainerCfg{
			Sizing:  guilib.FillFit,
			VAlign:  guilib.VAlignMiddle,
			Spacing: guilib.SpacingMedium,
			Content: []guilib.View{
				guilib.Input(guilib.InputCfg{
					ID:          "portsight-search",
					Sizing:      guilib.FillFit,
					Text:        query,
					Placeholder: "搜索：端口 / 进程名 / PID",
					OnTextChanged: func(text string, ctx guilib.EventCtx) {
						st := guilib.State[uiState](ctx.Window)
						st.mu.Lock()
						st.query = text
						st.mu.Unlock()
					},
				}),
				guilib.Select(guilib.SelectCfg{
					ID:       "portsight-scope",
					Items:    scopeLabels,
					Selected: []string{scope},
					MinWidth: 110,
					OnSelect: func(sel []string, ctx guilib.EventCtx) {
						if len(sel) == 0 {
							return
						}
						st := guilib.State[uiState](ctx.Window)
						st.mu.Lock()
						st.scope = sel[0]
						st.mu.Unlock()
						refreshAsync(ctx.Window)
					},
				}),
				guilib.Select(guilib.SelectCfg{
					ID:       "portsight-interval",
					Items:    intervalLabels,
					Selected: []string{interval},
					MinWidth: 110,
					OnSelect: func(sel []string, ctx guilib.EventCtx) {
						if len(sel) == 0 {
							return
						}
						st := guilib.State[uiState](ctx.Window)
						st.mu.Lock()
						st.interval = sel[0]
						st.mu.Unlock()
						restartTicker(ctx.Window)
					},
				}),
				guilib.Button(guilib.ButtonCfg{
					ID: "portsight-refresh",
					OnClick: func(ctx guilib.EventCtx) {
						refreshAsync(ctx.Window)
					},
					Content: []guilib.View{
						guilib.Text(guilib.TextCfg{Text: "刷新"}),
					},
				}),
			},
		}),
		guilib.Table(tableCfg),
	}

	if selPID != 0 {
		content = append(content, detailCard(w))
	}
	for _, line := range report {
		content = append(content, wrapText(line))
	}

	status := "正在结束进程…"
	if !killing {
		status = statusText(len(all), len(filtered), loading, lerr)
	}
	content = append(content, guilib.Label(status, guilib.TextStyle{}))

	return guilib.Column(guilib.ContainerCfg{
		Sizing:  guilib.FillFill,
		Padding: guilib.PaddingMedium,
		Spacing: guilib.SpacingMedium,
		Content: content,
	})
}

// onSelectTable 记录选中（cfg.Data 索引，0 = 表头）并异步加载详情。
func onSelectTable(sel map[int]bool, current int, ctx guilib.EventCtx) {
	st := guilib.State[uiState](ctx.Window)
	if current < 1 {
		st.mu.Lock()
		st.selPID, st.selPort = 0, 0
		st.selProto, st.selAddr = "", ""
		st.detail, st.detailErr, st.detailBusy = nil, nil, false
		st.mu.Unlock()
		ctx.Window.InvalidateLayout()
		return
	}
	st.mu.Lock()
	all, q := st.all, st.query
	st.mu.Unlock()
	filtered := filterEntries(all, q)
	if current-1 >= len(filtered) {
		return
	}
	occ := filtered[current-1]
	st.mu.Lock()
	st.selPID, st.selPort, st.selProto, st.selAddr = occ.PID, occ.Port, occ.Protocol, occ.Addr
	st.detail, st.detailErr, st.detailBusy = nil, nil, true
	st.mu.Unlock()
	ctx.Window.InvalidateLayout()

	go loadDetail(ctx.Window, occ)
}

// loadDetail 拉取选中进程的详情；仅当选中未变化时应用。
func loadDetail(w *guilib.Window, occ core.Occupancy) {
	s := guilib.State[uiState](w)
	details, err := core.DefaultLister.Info(occ.Port)
	var chosen *core.ProcessDetail
	if err == nil {
		for i := range details {
			if details[i].PID == occ.PID {
				chosen = &details[i]
				break
			}
		}
		if chosen == nil && len(details) > 0 {
			chosen = &details[0]
		}
	}
	s.mu.Lock()
	if s.selPID == occ.PID && s.selPort == occ.Port && s.selProto == occ.Protocol && s.selAddr == occ.Addr {
		s.detailBusy = false
		s.detail = chosen
		s.detailErr = err
	}
	s.mu.Unlock()
	w.InvalidateLayout()
}

// wrapText 按容器宽度自动换行的文本（长命令行/路径不溢出窗口）。
func wrapText(s string) guilib.View {
	return guilib.Text(guilib.TextCfg{Text: s, Mode: guilib.TextModeWrap, Focusable: true})
}

// addrChips 监听地址：每个地址一枚 Badge（NoPadding + 正文字号，与键行等高）。
func addrChips(addrs []string) guilib.View {
	if len(addrs) == 0 {
		return wrapText("-")
	}
	chips := make([]guilib.View, 0, len(addrs))
	for _, a := range addrs {
		chips = append(chips, guilib.Badge(guilib.BadgeCfg{
			Label:     a,
			TextStyle: guilib.CurrentTheme().TextStyleDef,
			Padding:   guilib.NoPadding,
		}))
	}
	return guilib.Row(guilib.ContainerCfg{
		Sizing:  guilib.FillFit,
		Spacing: guilib.SpacingSmall,
		Content: chips,
	})
}

// detailCard 选中进程的详情卡片 + 结束按钮。
func detailCard(w *guilib.Window) guilib.View {
	s := guilib.State[uiState](w)
	s.mu.Lock()
	d, derr, busy := s.detail, s.detailErr, s.detailBusy
	killing := s.killing
	s.mu.Unlock()

	var keys, vals []guilib.View
	addText := func(key, id, val string) {
		if strings.TrimSpace(val) == "" {
			val = "-"
		}
		keys = append(keys, guilib.Text(guilib.TextCfg{
			Text:      key,
			TextStyle: guilib.CurrentTheme().TextStyleTitleSmall,
		}))
		vals = append(vals, guilib.Text(guilib.TextCfg{
			ID:        id,
			Text:      val,
			Mode:      guilib.TextModeWrap,
			Focusable: true,
		}))
	}
	addView := func(key string, v guilib.View) {
		keys = append(keys, guilib.Text(guilib.TextCfg{
			Text:      key,
			TextStyle: guilib.CurrentTheme().TextStyleTitleSmall,
		}))
		vals = append(vals, v)
	}

	switch {
	case busy:
		addText("状态", "d-busy", "加载详情中…")
	case derr != nil:
		addText("错误", "d-err", "详情加载失败: "+derr.Error())
	case d == nil:
		addText("状态", "d-none", "无详情（进程可能已退出）")
	default:
		addText("端口", "d-port", strconv.Itoa(int(d.Port)))
		addText("进程名", "d-name", d.ProcessName)
		addText("PID", "d-pid", strconv.Itoa(int(d.PID)))
		addText("用户", "d-user", d.User)
		addView("监听地址", addrChips(d.Addrs))
		addText("路径", "d-exe", d.Exe)
		addText("命令行", "d-cmd", d.Cmdline)
		addText("启动时间", "d-time", core.FormatTime(d.StartTime))
		addText("父进程", "d-parent", parentText(d))
		if killing {
			addText("状态", "d-killing", "正在结束…")
		} else {
			occ := core.Occupancy{Port: d.Port, Protocol: d.Protocol, PID: d.PID, ProcessName: d.ProcessName}
			path := d.Exe
			addView("操作", guilib.Button(guilib.ButtonCfg{
				ID: "portsight-kill",
				OnClick: func(ctx guilib.EventCtx) {
					confirmKill(ctx.Window, occ, path)
				},
				Content: []guilib.View{guilib.Text(guilib.TextCfg{Text: "结束该进程"})},
			}))
		}
	}

	keysCol := guilib.Column(guilib.ContainerCfg{
		Sizing:  guilib.FitFit,
		Spacing: guilib.SpacingPx(6),
		Content: keys,
	})
	valsCol := guilib.Column(guilib.ContainerCfg{
		Sizing:  guilib.FillFit,
		Spacing: guilib.SpacingPx(6),
		Content: vals,
	})

	// 详情区限高 + 垂直滚动：内容（长命令行等）超高时出现滚动条，不顶爆窗口
	maxH := float32(0)
	if _, wh := w.WindowSize(); wh > 0 {
		maxH = float32(wh) * 0.45
	}
	return guilib.Column(guilib.ContainerCfg{
		Sizing:     guilib.FillFit,
		MaxHeight:  maxH,
		Scrollable: true,
		ID:         "portsight-detail",
		Padding:    guilib.PaddingMedium,
		Spacing:    guilib.SpacingSmall,
		Content: []guilib.View{
			guilib.Row(guilib.ContainerCfg{
				Sizing:  guilib.FillFill,
				Spacing: guilib.SpacingMedium,
				Content: []guilib.View{keysCol, valsCol},
			}),
		},
	})
}

func parentText(d *core.ProcessDetail) string {
	if d.ParentPID <= 0 {
		return "-"
	}
	return strconv.Itoa(int(d.ParentPID)) + " (" + d.ParentName + ")"
}

// confirmKill 弹出确认对话框；确认后执行结束。
func confirmKill(w *guilib.Window, occ core.Occupancy, path string) {
	w.Dialog(guilib.DialogCfg{
		ID:         "confirm-kill",
		DialogType: guilib.DialogCustom,
		Title:      "确认结束进程",
		CustomView: func(w *guilib.Window) guilib.View {
			lines := []string{
				"PID " + strconv.Itoa(int(occ.PID)) + "  " + occ.ProcessName,
			}
			if path != "" {
				lines = append(lines, path)
			}
			body := make([]guilib.View, 0, len(lines)+2)
			for _, l := range lines {
				body = append(body, wrapText(l))
			}
			body = append(body, guilib.Row(guilib.ContainerCfg{
				Sizing:  guilib.FillFit,
				Spacing: guilib.SpacingMedium,
				Content: []guilib.View{
					guilib.Button(guilib.ButtonCfg{
						ID: "confirm-kill-cancel",
						OnClick: func(ctx guilib.EventCtx) {
							ctx.Window.DialogDismiss()
						},
						Content: []guilib.View{guilib.Text(guilib.TextCfg{Text: "取消"})},
					}),
					guilib.Button(guilib.ButtonCfg{
						ID: "confirm-kill-yes",
						OnClick: func(ctx guilib.EventCtx) {
							ctx.Window.DialogDismiss()
							startKill(ctx.Window, occ)
						},
						Content: []guilib.View{guilib.Text(guilib.TextCfg{Text: "确认结束"})},
					}),
				},
			}))
			return guilib.Column(guilib.ContainerCfg{
				Sizing:  guilib.FillFit,
				Spacing: guilib.SpacingMedium,
				Content: body,
			})
		},
		FocusID: "confirm-kill-yes",
	})
}

// startKill 异步执行终止（对话框已确认，不再注入 Confirm），完成后刷新列表并展示报告。
func startKill(w *guilib.Window, occ core.Occupancy) {
	s := guilib.State[uiState](w)
	s.mu.Lock()
	if s.killing {
		s.mu.Unlock()
		return
	}
	s.killing = true
	s.report = nil
	s.mu.Unlock()
	w.InvalidateLayout()

	go func() {
		rep := core.DefaultTerminator.Terminate([]core.Occupancy{occ}, core.TerminateOptions{})
		lines := killReportLines(rep)
		s.mu.Lock()
		s.killing = false
		s.report = lines
		s.mu.Unlock()
		refreshAsync(w)
		w.InvalidateLayout()
	}()
}
