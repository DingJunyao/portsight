package gui

import (
	"strconv"
	"strings"
	"time"

	"portsight/internal/core"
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

// scopeFromIndex 三档过滤器：监听 / 监听+连接 / 全部。
func scopeFromIndex(i int) core.Scope {
	switch i {
	case 1:
		return core.WithConnections
	case 2:
		return core.All
	default:
		return core.Listen
	}
}

// intervalFromIndex 刷新间隔：手动 / 2s / 5s / 10s，0 表示仅手动。
func intervalFromIndex(i int) time.Duration {
	switch i {
	case 1:
		return 2 * time.Second
	case 2:
		return 5 * time.Second
	case 3:
		return 10 * time.Second
	default:
		return 0
	}
}
