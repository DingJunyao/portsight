package gui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"portsight/internal/core"
)

var (
	scopeLabels    = []string{"监听", "监听+连接", "全部"}
	intervalLabels = []string{"手动", "每 2 秒", "每 5 秒", "每 10 秒"}
)

// filterEntries 按查询串过滤：匹配端口、进程名、PID（大小写不敏感的子串匹配）。
func filterEntries(entries []core.Occupancy, query string) []core.Occupancy {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return entries
	}
	out := make([]core.Occupancy, 0, len(entries))
	for _, o := range entries {
		if strings.Contains(strings.ToLower(o.ProcessName), q) ||
			strings.Contains(strconv.Itoa(int(o.Port)), q) ||
			strings.Contains(strconv.Itoa(int(o.PID)), q) {
			out = append(out, o)
		}
	}
	return out
}

// scopeFromLabel 三档过滤器标签映射。
func scopeFromLabel(s string) core.Scope {
	switch s {
	case scopeLabels[1]:
		return core.WithConnections
	case scopeLabels[2]:
		return core.All
	default:
		return core.Listen
	}
}

// intervalFromLabel 刷新间隔标签映射，0 表示仅手动。
func intervalFromLabel(s string) time.Duration {
	switch s {
	case intervalLabels[1]:
		return 2 * time.Second
	case intervalLabels[2]:
		return 5 * time.Second
	case intervalLabels[3]:
		return 10 * time.Second
	default:
		return 0
	}
}

// statusText 状态栏三态文案：空态/加载/出错/计数。
func statusText(total, shown int, loading bool, err error) string {
	switch {
	case loading:
		return "加载中…"
	case err != nil:
		return fmt.Sprintf("查询失败: %v", err)
	case total == 0:
		return "无占用"
	default:
		return fmt.Sprintf("共 %d 个占用，显示 %d 个", total, shown)
	}
}

// killReportLines 把终止报告渲染成与 CLI 一致的行。
func killReportLines(rep core.TerminateReport) []string {
	var out []string
	for _, r := range rep.Results {
		switch {
		case r.Skipped:
			out = append(out, fmt.Sprintf("已跳过 PID %d (%s)", r.PID, r.ProcessName))
		case r.Refused || r.Err != nil:
			out = append(out, fmt.Sprintf("PID %d (%s) %v", r.PID, r.ProcessName, r.Err))
		case r.Killed:
			mode := "强杀"
			if r.Graceful {
				mode = "优雅"
			}
			note := ""
			if r.Note != "" {
				note = "（" + r.Note + "）"
			}
			out = append(out, fmt.Sprintf("PID %d (%s) 已结束 [%s]%s", r.PID, r.ProcessName, mode, note))
		}
	}
	for _, rc := range rep.Recheck {
		if rc.Released {
			out = append(out, fmt.Sprintf("端口 %d 已释放", rc.Port))
		} else {
			out = append(out, fmt.Sprintf("端口 %d 仍被占用", rc.Port))
		}
	}
	return out
}
