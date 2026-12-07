//go:build !(darwin && amd64)

package gui

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	guilib "github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend"

	"portsight/internal/core"
	"portsight/internal/elevate"
	"portsight/internal/i18n"
)

// Run opens the main window and blocks until it is closed.
// relaunchWait：提权重启出来的实例轮询等待旧实例退出释放单实例锁——
// 不设超时：旧实例退出（含崩溃/被杀）后新实例立即接管显示；旧实例若
// 异常驻留，用户可手动结束它，新实例随其退出立即接管。
// 普通启动失败时聚焦已有窗口。
func Run(version string, relaunchWait bool) int {
	if relaunchWait {
		// 声明接管就绪：提权重启的旧实例轮询到就绪标记（按其 pid 命名）即
		// 关闭让位，本实例随即接管单实例锁并显示窗口
		elevate.NotifyRelaunchReady()
		for {
			if tryAcquireSingleInstance() {
				break
			}
			time.Sleep(300 * time.Millisecond)
		}
	} else if !AcquireSingleInstance() {
		return 0
	}
	// Linux arm64 默认 CPU 渲染（树莓派等 SBC 没有 GL 3.3 core，见 renderer_linux_arm64.go）
	ensureDefaultRenderer()
	// 平台观感（ADR-0005）：按 GOOS 选用 go-gui 平台预设主题
	// （Windows=WinUI、macOS=AppKit、Linux=GNOME），未跟随系统明暗的
	// 场景（软渲染冒烟、读不到系统设置的桌面）用它兜底。
	applyPlatformTheme()
	app := guilib.NewApp()
	w := guilib.NewWindow(guilib.WindowCfg{
		State:   &uiState{scope: scopeLabels()[0], interval: intervalLabels()[0], splitRatio: 0.6},
		Title:   "portsight " + version,
		IconPNG: appIconPNG,
		Width:   980,
		Height:  620,
		// 字形主干对齐像素网格：分数缩放（125%/150%）下文字更实、不发虚
		EnableTextHinting: true,
		// X11 任务栏/窗口分组的 WM_CLASS；其余平台由后端忽略
		WMClass: "portsight",
		OnInit: func(w *guilib.Window) {
			w.SetView(mainView)
			// macOS：原生菜单栏（App 菜单/Edit/查看/窗口）；需在后端
			// 挂上之后安装，故放 OnInit。其余平台不调用。
			if runtime.GOOS == "darwin" {
				installNativeMenubar(app, w, version)
			}
			refreshAsync(w)
			restartTicker(w)
		},
	})
	// 跟随系统明暗在 Run 之前调用：Windows 首帧标题栏即为正确明暗，
	// 深浅切换在 windows/macos/gnome 平台主题对之间整体换肤
	followSystemAppearance(w, "")
	backend.RunApp(app, w)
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

	// 选中与详情（007）：hasSel 区分「未选中」与「选中了 PID 0 的受限条目」。
	// 身份四元组 PID+Port+Protocol+Addr：双栈条目仅地址不同，必须按鼠标点击的行选中
	hasSel     bool
	selPID     int32
	selPort    uint16
	selProto   core.Protocol
	selAddr    string
	splitRatio float32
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
	hasSel, selPID, selPort, selProto, selAddr := s.hasSel, s.selPID, s.selPort, s.selProto, s.selAddr
	splitRatio := s.splitRatio
	killing, report := s.killing, s.report
	s.mu.Unlock()

	filtered := filterEntries(all, query)
	// 列表里存在需提权条目（进程名/用户读不出来）即视为「没看到全部信息」；
	// 管理员实例（提权重启后）不会出现此类条目，按钮自然消失
	showElevList := !killing && hasBlockedEntry(filtered)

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
	headers := []string{i18n.T("端口"), i18n.T("协议"), i18n.T("进程名"), "PID", i18n.T("用户"), i18n.T("监听地址")}
	data := make([][]string, 0, len(filtered)+1)
	data = append(data, headers)
	for _, o := range filtered {
		raw := []string{
			strconv.Itoa(int(o.Port)),
			string(o.Protocol),
			guiName(o),
			pidDisplay(o.PID),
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
		if hasSel && o.PID == selPID && o.Port == selPort && o.Protocol == selProto && o.Addr == selAddr {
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
		Collapsed:   collapsedState(hasSel),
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

	status := statusText(len(all), len(filtered), loading, lerr)
	// 管理员标识：提权重启后的实例一眼可辨（排查「重启后仍要提权」时是关键证据）
	if core.CurrentIsAdmin() {
		status += i18n.T(" · 管理员")
	}
	if showElevList {
		status += i18n.T(" · 部分条目需提权")
	}
	bottomContent := []guilib.View{
		guilib.Label(status, guilib.TextStyle{}),
		guilib.Column(guilib.ContainerCfg{Sizing: guilib.FillFill}),
	}
	// 提权入口（故事 23：以管理员权限重启）：结束按钮左侧（无选中时独占右下角）；
	// 管理员实例不存在受限条目，按钮自然消失
	if showElevList {
		bottomContent = append(bottomContent, elevListButton())
	}
	if hasSel && d != nil {
		occ := core.Occupancy{Port: d.Port, Protocol: d.Protocol, PID: d.PID, ProcessName: d.ProcessName}
		path := d.Exe
		needsElev := d.Occupancy.NeedsElevation
		switch {
		case d.PID > 0 && core.RefuseReason(d.PID) != "":
			bottomContent = append(bottomContent, wrapText(core.RefuseReason(d.PID)))
		case killing:
			bottomContent = append(bottomContent, wrapText(i18n.T("正在结束…")))
		default:
			// PID 0（身份受限条目）也给出按钮：确认后以管理员权限重启识别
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
				Placeholder: i18n.T("搜索：端口 / 进程名 / PID"),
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
				Items:    scopeLabels(),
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
				Items:    intervalLabels(),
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
					guilib.Text(guilib.TextCfg{Text: i18n.T("刷新")}),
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
		return o.ProcessName + " " + i18n.T("[需提权]")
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

// pidDisplay 表格 PID 列：认不出属主时显示 ?，不输出误导性的 0。
func pidDisplay(pid int32) string {
	if pid <= 0 {
		return "?"
	}
	return strconv.Itoa(int(pid))
}

// killButton 结束选中进程的按钮（确认对话框在 confirmKill）；需提权目标走
// 系统授权框。破坏性动作用 danger 红，三平台主题各自给出系统惯用的错误色。
func killButton(occ core.Occupancy, path string, needsElev bool) guilib.View {
	label := i18n.T("结束该进程")
	if occ.PID <= 0 {
		label = i18n.T("提权识别并结束")
	} else if needsElev {
		label = i18n.T("结束该进程（管理员）")
	}
	return guilib.Button(guilib.ButtonCfg{
		ID:       "portsight-kill",
		Label:    label,
		Variant:  guilib.ButtonDanger,
		Padding:  guilib.PaddingMedium,
		MinWidth: 112,
		OnClick: func(ctx guilib.EventCtx) {
			confirmKill(ctx.Window, occ, path, needsElev)
		},
	})
}

// elevListButton 提权查看全部信息（故事 23 的底栏入口）：当前权限读不出
// 部分条目的进程名/用户时显示，点击以管理员权限重启 GUI。
func elevListButton() guilib.View {
	return guilib.Button(guilib.ButtonCfg{
		ID:       "portsight-elevate-list",
		Label:    i18n.T("提权查看全部信息"),
		Variant:  guilib.ButtonSecondary,
		Padding:  guilib.PaddingMedium,
		MinWidth: 150,
		OnClick: func(ctx guilib.EventCtx) {
			confirmRelaunch(ctx.Window, i18n.T("当前权限无法读取部分进程的名称与用户。"))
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
		st.hasSel = false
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
	st.hasSel = true
	st.selPID, st.selPort, st.selProto, st.selAddr = occ.PID, occ.Port, occ.Protocol, occ.Addr
	st.detail, st.detailErr, st.detailBusy = nil, nil, true
	st.mu.Unlock()
	ctx.Window.InvalidateLayout()

	go loadDetail(ctx.Window, occ)
}

// loadDetail 拉取选中进程的详情；仅当选中未变化时应用。
// 受限条目读不全时详情卡给出「提权查看完整详情」按钮（以管理员权限重启）。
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
		addText(i18n.T("状态"), "d-busy", i18n.T("加载详情中…"))
	case derr != nil:
		addText(i18n.T("错误"), "d-err", i18n.T("详情加载失败: %v", derr))
	case d == nil:
		addText(i18n.T("状态"), "d-none", i18n.T("无详情（进程可能已退出）"))
	default:
		addText(i18n.T("端口"), "d-port", strconv.Itoa(int(d.Port)))
		addText(i18n.T("进程名"), "d-name", d.ProcessName)
		addText("PID", "d-pid", strconv.Itoa(int(d.PID)))
		addText(i18n.T("用户"), "d-user", d.User)
		addText(i18n.T("监听地址"), "d-addr", strings.Join(d.Addrs, "  "))
		addText(i18n.T("路径"), "d-exe", d.Exe)
		addText(i18n.T("命令行"), "d-cmd", d.Cmdline)
		addText(i18n.T("启动时间"), "d-time", core.FormatTime(d.StartTime))
		addText(i18n.T("父进程"), "d-parent", parentText(d))
		// 需提权条目：标记 + 以管理员权限重启查看完整详情（故事 11/12/23）
		if d.Occupancy.NeedsElevation {
			rows = append(rows, guilib.Row(guilib.ContainerCfg{
				Sizing:  guilib.FillFit,
				VAlign:  guilib.VAlignTop,
				Spacing: guilib.SpacingMedium,
				Content: []guilib.View{
					guilib.Text(guilib.TextCfg{
						Text:      i18n.T("权限"),
						TextStyle: guilib.CurrentTheme().TextStyleTitleSmall,
						MinWidth:  104,
					}),
					guilib.Row(guilib.ContainerCfg{
						Sizing:  guilib.FillFit,
						Spacing: guilib.SpacingSmall,
						Content: []guilib.View{
							guilib.Badge(guilib.BadgeCfg{
								Label:     i18n.T("需提权"),
								Variant:   guilib.BadgeWarning,
								TextStyle: guilib.CurrentTheme().TextStyleDef,
								Padding:   guilib.NoPadding,
							}),
							guilib.Button(guilib.ButtonCfg{
								ID:       "portsight-elevate-details",
								Label:    i18n.T("提权查看完整详情"),
								Variant:  guilib.ButtonSecondary,
								Padding:  guilib.PaddingSmall,
								MinWidth: 150,
								OnClick: func(ctx guilib.EventCtx) {
									confirmRelaunch(ctx.Window, i18n.T("当前权限无法读取该进程的完整信息（路径/命令行等）。"))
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

// confirmKill 弹出结束确认对话框；需提权目标（含 PID 0 身份受限）改走
// 「以管理员权限重启」（GUI 提权策略，ADR-0002 2026-12-06 第二次变更）。
func confirmKill(w *guilib.Window, occ core.Occupancy, path string, needsElev bool) {
	if needsElev {
		if occ.PID <= 0 {
			confirmRelaunch(w, i18n.T("端口 %d 的占用进程身份需要管理员权限识别。", occ.Port))
			return
		}
		confirmRelaunch(w, i18n.T("结束该进程需要管理员权限，重启后重新选择并结束即可。"))
		return
	}
	showKillDialog(w, occ, path)
}

// showKillDialog 普通权限内的结束确认对话框（管理员实例只走这里）。
func showKillDialog(w *guilib.Window, occ core.Occupancy, path string) {
	w.Dialog(guilib.DialogCfg{
		ID:         "confirm-kill",
		DialogType: guilib.DialogCustom,
		Title:      i18n.T("确认结束进程"),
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
						Label:      i18n.T("取消"),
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
						Label:    i18n.T("确认结束"),
						Variant:  guilib.ButtonDanger,
						Padding:  guilib.PaddingMedium,
						MinWidth: 96,
						OnClick: func(ctx guilib.EventCtx) {
							ctx.Window.DialogDismiss()
							startKill(ctx.Window, occ)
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

// confirmRelaunch 提权确认对话框：以管理员权限重新启动 GUI（GUI 提权策略，
// ADR-0002 2026-12-06 第二次变更）。密码只在系统认证对话框（lxpolkit/UAC/
// osascript）输入，不经软件层。成功拉起后关闭当前（非提升）实例，新实例会
// 重试获取单实例锁；失败原因展示在结果区。
func confirmRelaunch(w *guilib.Window, reason string) {
	w.Dialog(guilib.DialogCfg{
		ID:         "relaunch-elevated",
		DialogType: guilib.DialogCustom,
		Title:      i18n.T("需要管理员权限"),
		Padding:    guilib.PaddingLarge,
		MinWidth:   guilib.Some(float32(380)),
		CustomView: func(w *guilib.Window) guilib.View {
			lines := []string{
				reason,
				i18n.T("将以管理员权限重新启动 portsight，当前窗口将关闭；重启后重新选择目标即可。"),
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
						ID:         "relaunch-cancel",
						Label:      i18n.T("取消"),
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
						ID:       "relaunch-yes",
						Label:    i18n.T("以管理员重启"),
						Variant:  guilib.ButtonPrimary,
						Padding:  guilib.PaddingMedium,
						MinWidth: 110,
						OnClick: func(ctx guilib.EventCtx) {
							ctx.Window.DialogDismiss()
							// Dialog 支持事件路径之外的调用方（go-gui view_dialog.go：
							// worker/QueueCommand），在 goroutine 里收尾是安全的。
							go func() {
								if err := elevate.RelaunchElevated(); err != nil {
									s := guilib.State[uiState](w)
									s.mu.Lock()
									s.report = []string{i18n.T("提权失败: %v", err)}
									s.mu.Unlock()
									w.InvalidateLayout()
									return
								}
								if runtime.GOOS != "linux" {
									w.Close() // Windows：管理员实例已由 UAC 拉起，直接让位
									return
								}
								// 切换时机（任一信号即让位）：管理员实例改写单实例锁
								// pid 声明接管，或就绪标记文件出现。轮询不设超时：
								// 认证框开着时旧窗口保持可用；认证取消则旧窗口保留、
								// 可随时重试。锁 pid 活性检查保证旧实例退出（含崩溃/
								// 被杀）后新实例立即接管，不会死锁
								marker := elevate.RelaunchReadyMarkerPath(os.Getpid())
								for {
									time.Sleep(300 * time.Millisecond)
									if p := lockHolderPid(); p != 0 && p != os.Getpid() {
										w.Close()
										return
									}
									if _, err := os.Stat(marker); err == nil {
										w.Close()
										return
									}
								}
							}()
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
		FocusID: "relaunch-yes",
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
