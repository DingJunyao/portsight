package gui

import (
	"runtime"
	"strconv"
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
		Height: 560,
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
	mu       sync.Mutex
	all      []core.Occupancy
	loading  bool
	err      error
	query    string
	scope    string
	interval string

	tickerStop chan struct{}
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

	return guilib.Column(guilib.ContainerCfg{
		Sizing:  guilib.FillFill,
		Padding: guilib.PaddingMedium,
		Spacing: guilib.SpacingMedium,
		Content: []guilib.View{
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
			guilib.Label(statusText(len(all), len(filtered), loading, lerr), guilib.TextStyle{}),
		},
	})
}
