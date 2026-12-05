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
	"portsight/internal/elevate"
)

// Run opens the main window and blocks until it is closed.
func Run(version string) int {
	if !AcquireSingleInstance() {
		return 0
	}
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
		// WithPadding(false)：切掉主题给容器默认加的 12px 内边距，
		// 行高收紧（否则每个 Row 都会被 padding 撑到 ~42px）
		guilib.SetTheme(t.WithPadding(false))
	}
	w := guilib.NewWindow(guilib.WindowCfg{
		State:  &uiState{scope: scopeLabels[0], interval: intervalLabels[0], splitRatio: 0.6},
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
	splitRatio float32
	detail     *core.ProcessDetail
	detailErr  error
	detailBusy bool
	// detailElevated 当前详情是否来自提权读取（隐藏提权按钮）
	detailElevated bool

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
	splitRatio := s.splitRatio
	killing, report := s.killing, s.report
	s.mu.Unlock()

	filtered := filterEntries(all, query)

	// 列宽按权重分配（端口/协议/PID 窄，进程名/用户/监听地址宽）：
	// go-gui 无逐列宽度 API，列宽 = Value 文本测量宽，用尾随空格把每列撑到目标宽。
	// 上下分割下面板为全宽：目标总宽 = 窗宽 - 页面内边距24 - 纵向滚动条10 - 缓冲
	paneW, _ := w.WindowSize()
	targetTotal := float32(paneW) - 90
	if targetTotal < 400 {
		targetTotal = 400
	}
	weights := []float32{0.10, 0.10, 0.26, 0.10, 0.26, 0.18}
	targets := make([]float32, len(weights))
	for i, wt := range weights {
		targets[i] = targetTotal * wt
	}
	headers := []string{"端口", "协议", "进程名", "PID", "用户", "监听地址"}
	data := make([][]string, 0, len(filtered)+1)
	data = append(data, headers)
	for _, o := range filtered {
		raw := []string{
			strconv.Itoa(int(o.Port)),
			string(o.Protocol),
			guiName(o),
			strconv.Itoa(int(o.PID)),
			o.User,
			o.Addr,
		}
		row := make([]string, len(raw))
		for j, c := range raw {
			row[j] = padCell(w, c, targets[j])
		}
		data = append(data, row)
	}
	tableCfg := guilib.TableCfgFromData(data)
	tableCfg.ID = "ports-table"
	// FillFill：表格高度受限于窗口，超出部分内部滚动+虚拟化（默认 FillFit 会撑开整页）
	tableCfg.Sizing = guilib.FillFill
	// showcase 风格：无边框 + 冻结表头（滚动时表头常驻）
	tableCfg.BorderStyle = guilib.TableBorderNone
	tableCfg.FreezeHeader = true
	tableCfg.CellPadding = guilib.PadAll(4)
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

	d := s.detail

	splitter := guilib.Splitter(guilib.SplitterCfg{
		ID:          "portsight-splitter",
		Sizing:      guilib.FillFill,
		Orientation: guilib.SplitterVertical,
		HandleSize:  guilib.SomeF(14),
		Collapsed:   collapsedState(selPID != 0),
		// Ratio 必须显式回传：不设置时每帧可能按内容重算，拖动会被重置
		Ratio: guilib.SomeF(splitRatio),
		OnChange: func(ratio float32, _ guilib.SplitterCollapsed, ctx guilib.EventCtx) {
			st := guilib.State[uiState](ctx.Window)
			st.mu.Lock()
			st.splitRatio = ratio
			st.mu.Unlock()
		},
		First: guilib.SplitterPaneCfg{
			Content: []guilib.View{guilib.Table(tableCfg)},
			MinSize: 120,
		},
		Second: guilib.SplitterPaneCfg{
			Content:     []guilib.View{detailCard(w)},
			MinSize:     100,
			Collapsible: true,
		},
	})

	bottomContent := []guilib.View{
		guilib.Label(statusText(len(all), len(filtered), loading, lerr), guilib.TextStyle{}),
		guilib.Column(guilib.ContainerCfg{Sizing: guilib.FillFill}),
	}
	if selPID != 0 && d != nil {
		occ := core.Occupancy{Port: d.Port, Protocol: d.Protocol, PID: d.PID, ProcessName: d.ProcessName}
		path := d.Exe
		needsElev := d.Occupancy.NeedsElevation
		switch {
		case core.RefuseReason(d.PID) != "":
			bottomContent = append(bottomContent, wrapText(core.RefuseReason(d.PID)))
		case killing:
			bottomContent = append(bottomContent, wrapText("正在结束…"))
		default:
			bottomContent = append(bottomContent, killButton(occ, path, needsElev))
		}
	}
	bottom := guilib.Row(guilib.ContainerCfg{
		Sizing:  guilib.FillFit,
		VAlign:  guilib.VAlignMiddle,
		Content: bottomContent,
	})
	var reportViews []guilib.View
	for _, line := range report {
		reportViews = append(reportViews, wrapText(line))
	}

	topBar := guilib.Row(guilib.ContainerCfg{
		Sizing:  guilib.FillFit,
		VAlign:  guilib.VAlignMiddle,
		Spacing: guilib.SpacingMedium,
		Content: []guilib.View{
			guilib.Input(guilib.InputCfg{
				ID:          "portsight-search",
				Sizing:      guilib.FillFit,
				Text:        query,
				Placeholder: "搜索：端口 / 进程名 / PID",
				Padding:     guilib.PaddingMedium,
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
				Padding:  guilib.PaddingMedium,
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
				Padding:  guilib.PaddingMedium,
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
				ID:      "portsight-refresh",
				Padding: guilib.PaddingMedium,
				OnClick: func(ctx guilib.EventCtx) {
					refreshAsync(ctx.Window)
				},
				Content: []guilib.View{
					guilib.Text(guilib.TextCfg{Text: "刷新"}),
				},
			}),
		},
	})

	rootContent := append([]guilib.View{topBar, splitter}, reportViews...)
	rootContent = append(rootContent, bottom)
	return guilib.Column(guilib.ContainerCfg{
		Sizing:  guilib.FillFill,
		Padding: guilib.PaddingMedium,
		Spacing: guilib.SpacingMedium,
		Content: rootContent,
	})
}

// guiName 需提权条目在表格里带标记（故事 11）。
func guiName(o core.Occupancy) string {
	if o.NeedsElevation {
		return o.ProcessName + " [需提权]"
	}
	return o.ProcessName
}

// collapsedState 未选中表格行时折叠详情面板。
func collapsedState(hasSelection bool) guilib.SplitterCollapsed {
	if hasSelection {
		return guilib.SplitterCollapseNone
	}
	return guilib.SplitterCollapseSecond
}

// killButton 结束选中进程的按钮（确认对话框在 confirmKill）；需提权目标走 UAC。
func killButton(occ core.Occupancy, path string, needsElev bool) guilib.View {
	label := "结束该进程"
	if needsElev {
		label = "结束该进程（管理员）"
	}
	return guilib.Button(guilib.ButtonCfg{
		ID:       "portsight-kill",
		Label:    label,
		Variant:  guilib.ButtonSecondary,
		Padding:  guilib.PaddingMedium,
		MinWidth: 112,
		OnClick: func(ctx guilib.EventCtx) {
			confirmKill(ctx.Window, occ, path, needsElev)
		},
	})
}

// padCell 用尾随空格把文本测量宽撑到目标像素（列宽权重分配）。
func padCell(w *guilib.Window, text string, targetPx float32) string {
	cur := w.TextWidth(text, guilib.CurrentTheme().TextStyleDef)
	if cur >= targetPx {
		return text
	}
	sw := w.TextWidth(" ", guilib.CurrentTheme().TextStyleDef)
	if sw <= 0 {
		return text
	}
	n := int((targetPx - cur) / sw)
	if n <= 0 {
		return text
	}
	return text + strings.Repeat(" ", n)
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
	st.detailElevated = false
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

// detailCard 选中进程的详情卡片（滚动区内，无按钮——结束按钮在滚动区外右下角）。
func detailCard(w *guilib.Window) guilib.View {
	s := guilib.State[uiState](w)
	s.mu.Lock()
	d, derr, busy := s.detail, s.detailErr, s.detailBusy
	elevatedView := s.detailElevated
	s.mu.Unlock()

	rows := make([]guilib.View, 0, 12)
	addText := func(key, id, val string) {
		if strings.TrimSpace(val) == "" {
			val = "-"
		}
		rows = append(rows, guilib.Row(guilib.ContainerCfg{
			Sizing:  guilib.FillFit,
			VAlign:  guilib.VAlignTop,
			Spacing: guilib.SpacingMedium,
			Content: []guilib.View{
				guilib.Text(guilib.TextCfg{
					Text:      key,
					TextStyle: guilib.CurrentTheme().TextStyleTitleSmall,
					MinWidth:  104,
				}),
				guilib.Text(guilib.TextCfg{
					ID:        id,
					Text:      val,
					Mode:      guilib.TextModeWrap,
					Focusable: true,
					Sizing:    guilib.FillFit,
				}),
			},
		}))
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
		addText("监听地址", "d-addr", strings.Join(d.Addrs, "  "))
		addText("路径", "d-exe", d.Exe)
		addText("命令行", "d-cmd", d.Cmdline)
		addText("启动时间", "d-time", core.FormatTime(d.StartTime))
		addText("父进程", "d-parent", parentText(d))
		// 需提权条目：标记 + 一键提权查看完整详情（故事 11/12）
		if d.Occupancy.NeedsElevation && !elevatedView {
			rows = append(rows, guilib.Row(guilib.ContainerCfg{
				Sizing:  guilib.FillFit,
				VAlign:  guilib.VAlignTop,
				Spacing: guilib.SpacingMedium,
				Content: []guilib.View{
					guilib.Text(guilib.TextCfg{
						Text:      "权限",
						TextStyle: guilib.CurrentTheme().TextStyleTitleSmall,
						MinWidth:  104,
					}),
					guilib.Row(guilib.ContainerCfg{
						Sizing:  guilib.FillFit,
						Spacing: guilib.SpacingSmall,
						Content: []guilib.View{
							guilib.Badge(guilib.BadgeCfg{
								Label:     "需提权",
								Variant:   guilib.BadgeWarning,
								TextStyle: guilib.CurrentTheme().TextStyleDef,
								Padding:   guilib.NoPadding,
							}),
							guilib.Button(guilib.ButtonCfg{
								ID:       "portsight-elevate-details",
								Label:    "提权查看完整详情",
								Variant:  guilib.ButtonSecondary,
								Padding:  guilib.PaddingSmall,
								MinWidth: 150,
								OnClick: func(ctx guilib.EventCtx) {
									startElevatedDetails(ctx.Window, d.Port, d.PID)
								},
							}),
						},
					}),
				},
			}))
		}
	}

	// 详情区 FillFill 跟随分割面板高度；ScrollVerticalOnly 禁横向滚动，
	// 右侧多留 16px 给纵向滚动条，避免长文本被滚动条盖住。
	return guilib.Column(guilib.ContainerCfg{
		Sizing:     guilib.FillFill,
		Scrollable: true,
		ScrollMode: guilib.ScrollVerticalOnly,
		ID:         "portsight-detail",
		Padding:    guilib.NewPadding(12, 28, 12, 12),
		Spacing:    guilib.SpacingPx(4),
		Content:    rows,
	})
}

func parentText(d *core.ProcessDetail) string {
	if d.ParentPID <= 0 {
		return "-"
	}
	return strconv.Itoa(int(d.ParentPID)) + " (" + d.ParentName + ")"
}

// confirmKill 弹出确认对话框；确认后执行结束（需提权目标经 UAC 提升副本执行）。
func confirmKill(w *guilib.Window, occ core.Occupancy, path string, needsElev bool) {
	w.Dialog(guilib.DialogCfg{
		ID:         "confirm-kill",
		DialogType: guilib.DialogCustom,
		Title:      "确认结束进程",
		// WithPadding(false) 之后对话框需显式内边距，否则内容贴边
		Padding:  guilib.PaddingLarge,
		MinWidth: guilib.Some(float32(380)),
		CustomView: func(w *guilib.Window) guilib.View {
			lines := []string{
				"PID " + strconv.Itoa(int(occ.PID)) + "  " + occ.ProcessName,
			}
			if path != "" {
				lines = append(lines, path)
			}
			if needsElev {
				lines = append(lines, "此操作需要管理员权限，确认后将弹出 UAC 授权框。")
			}
			body := make([]guilib.View, 0, len(lines)+2)
			for _, l := range lines {
				body = append(body, wrapText(l))
			}
			body = append(body, guilib.Row(guilib.ContainerCfg{
				Sizing:  guilib.FillFit,
				HAlign:  guilib.HAlignEnd,
				Spacing: guilib.SpacingMedium,
				Content: []guilib.View{
					guilib.Button(guilib.ButtonCfg{
						ID:         "confirm-kill-cancel",
						Label:      "取消",
						Variant:    guilib.ButtonSecondary,
						Padding:    guilib.PaddingMedium,
						MinWidth:   88,
						SizeBorder: guilib.BorderThin,
						Colors:     guilib.ColorSet{Border: guilib.CurrentTheme().ColorBorder},
						OnClick: func(ctx guilib.EventCtx) {
							ctx.Window.DialogDismiss()
						},
					}),
					guilib.Button(guilib.ButtonCfg{
						ID:       "confirm-kill-yes",
						Label:    "确认结束",
						Variant:  guilib.ButtonPrimary,
						Padding:  guilib.PaddingMedium,
						MinWidth: 96,
						OnClick: func(ctx guilib.EventCtx) {
							ctx.Window.DialogDismiss()
							if needsElev {
								startElevatedKill(ctx.Window, occ)
							} else {
								startKill(ctx.Window, occ)
							}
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
		lines := core.ReportLines(rep)
		s.mu.Lock()
		s.killing = false
		s.report = lines
		s.mu.Unlock()
		refreshAsync(w)
		w.InvalidateLayout()
	}()
}

// startElevatedKill 经 UAC 提升副本终止目标（故事 12：授权后自动续作并展示结果）。
func startElevatedKill(w *guilib.Window, occ core.Occupancy) {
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
		var lines []string
		rep, err := elevate.RunElevatedKill([]uint16{occ.Port})
		if err != nil {
			lines = []string{"提权失败: " + err.Error()}
		} else {
			lines = core.ReportLines(rep)
		}
		s.mu.Lock()
		s.killing = false
		s.report = lines
		s.mu.Unlock()
		refreshAsync(w)
		w.InvalidateLayout()
	}()
}

// startElevatedDetails 经 UAC 提升副本读取完整详情并回填（故事 12）。
func startElevatedDetails(w *guilib.Window, port uint16, pid int32) {
	s := guilib.State[uiState](w)
	s.mu.Lock()
	s.detailBusy = true
	s.mu.Unlock()
	w.InvalidateLayout()

	go func() {
		details, err := elevate.RunElevatedDetails(port)
		s.mu.Lock()
		s.detailBusy = false
		if err != nil {
			s.detailErr = err
		} else {
			for i := range details {
				if details[i].PID == pid {
					s.detail = &details[i]
					break
				}
			}
			if s.detail == nil && len(details) > 0 {
				s.detail = &details[0]
			}
			s.detailErr = nil
			s.detailElevated = true
		}
		s.mu.Unlock()
		w.InvalidateLayout()
	}()
}
