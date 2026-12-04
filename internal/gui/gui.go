package gui

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"portsight/internal/core"
)

// Run opens the main window and blocks until it is closed.
func Run(version string) int {
	a := app.New()
	w := a.NewWindow("portsight " + version)
	u := newUI()
	w.SetContent(u.build())
	w.Resize(fyne.NewSize(960, 560))
	w.ShowAndRun()
	u.stopped.Store(true)
	return 0
}

type ui struct {
	mu       sync.Mutex
	entries  []core.Occupancy
	filtered []core.Occupancy
	err      error
	loading  bool

	search   *widget.Entry
	scopeSel *widget.Select
	avgSel   *widget.Select
	table    *widget.Table
	status   *widget.Label

	inFlight   atomic.Bool
	tickerStop chan struct{}
	stopped    atomic.Bool
}

func newUI() *ui { return &ui{} }

func (u *ui) build() fyne.CanvasObject {
	u.search = widget.NewEntry()
	u.search.SetPlaceHolder("搜索：端口 / 进程名 / PID")
	u.search.OnChanged = func(string) { u.applyFilter() }

	u.scopeSel = widget.NewSelect([]string{"监听", "监听+连接", "全部"}, nil)
	u.scopeSel.SetSelectedIndex(0)
	u.scopeSel.OnChanged = func(string) { u.refreshAsync() }

	u.avgSel = widget.NewSelect([]string{"手动刷新", "每 2 秒", "每 5 秒", "每 10 秒"}, nil)
	u.avgSel.SetSelectedIndex(0)
	u.avgSel.OnChanged = func(string) { u.setInterval(intervalFromIndex(u.avgSel.SelectedIndex())) }

	refreshBtn := widget.NewButton("刷新", u.refreshAsync)

	u.table = widget.NewTableWithHeaders(
		func() (int, int) {
			u.mu.Lock()
			defer u.mu.Unlock()
			return len(u.filtered), 5
		},
		func() fyne.CanvasObject { return widget.NewLabel("template") },
		func(id widget.TableCellID, o fyne.CanvasObject) {
			u.mu.Lock()
			if id.Row >= len(u.filtered) {
				u.mu.Unlock()
				return
			}
			e := u.filtered[id.Row]
			u.mu.Unlock()
			lbl := o.(*widget.Label)
			lbl.Truncation = fyne.TextTruncateEllipsis
			var text string
			switch id.Col {
			case 0:
				text = fmt.Sprintf("%d", e.Port)
			case 1:
				text = e.ProcessName
			case 2:
				text = fmt.Sprintf("%d", e.PID)
			case 3:
				text = e.User
			case 4:
				text = e.Addr
			}
			lbl.SetText(text)
		},
	)
	for i, w := range []float32{70, 230, 90, 260, 180} {
		u.table.SetColumnWidth(i, w)
	}

	u.status = widget.NewLabel("加载中…")
	u.status.Wrapping = fyne.TextWrapWord

	top := container.NewHBox(
		widget.NewLabel("搜索:"), u.search,
		widget.NewLabel("范围:"), u.scopeSel,
		u.avgSel, refreshBtn,
	)
	root := container.NewBorder(top, u.status, nil, nil, u.table)

	u.refreshAsync()
	return root
}

func (u *ui) applyFilter() {
	u.mu.Lock()
	q := ""
	if u.search != nil {
		q = u.search.Text
	}
	u.filtered = filterEntries(u.entries, q)
	u.mu.Unlock()
	u.table.Refresh()
	u.updateStatus()
}

func (u *ui) updateStatus() {
	u.mu.Lock()
	loading, lerr := u.loading, u.err
	total, shown := len(u.entries), len(u.filtered)
	u.mu.Unlock()
	switch {
	case loading:
		u.status.Text = "加载中…"
	case lerr != nil:
		u.status.Text = fmt.Sprintf("查询失败: %v", lerr)
	case total == 0:
		u.status.Text = "无占用"
	default:
		u.status.Text = fmt.Sprintf("共 %d 个占用，显示 %d 个", total, shown)
	}
	if lerr != nil {
		u.status.Importance = widget.DangerImportance
	} else {
		u.status.Importance = widget.MediumImportance
	}
	u.status.Refresh()
}

func (u *ui) refreshAsync() {
	if !u.inFlight.CompareAndSwap(false, true) {
		return
	}
	u.mu.Lock()
	u.loading = true
	u.mu.Unlock()
	u.updateStatus()
	go func() {
		defer u.inFlight.Store(false)
		scope := scopeFromIndex(u.scopeSel.SelectedIndex())
		entries, err := core.DefaultLister.List(core.OccupancyFilter{Scope: scope})
		fyne.Do(func() {
			// 窗口关闭后 fyne.Do 可能触发渲染 panic，属正常退出路径
			defer func() {
				if u.stopped.Load() {
					recover()
				}
			}()
			u.mu.Lock()
			u.loading = false
			u.entries = entries
			u.err = err
			u.mu.Unlock()
			u.applyFilter()
		})
	}()
}

func (u *ui) setInterval(d time.Duration) {
	if u.tickerStop != nil {
		close(u.tickerStop)
		u.tickerStop = nil
	}
	if d <= 0 {
		return
	}
	stop := make(chan struct{})
	u.tickerStop = stop
	go func() {
		ticker := time.NewTicker(d)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				if u.stopped.Load() {
					return
				}
				u.refreshAsync()
			}
		}
	}()
}
