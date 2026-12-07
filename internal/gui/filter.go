package gui

import (
	"strconv"
	"strings"
	"time"

	"portsight/internal/core"
	"portsight/internal/i18n"
)

// scopeLabels/intervalLabels 按当前语言取下拉框标签（函数而非包级变量：
// 语言在进程内钉死后标签才确定，测试注入语言后取值仍正确）。
func scopeLabels() []string {
	return []string{i18n.T("监听"), i18n.T("监听+连接"), i18n.T("全部")}
}

func intervalLabels() []string {
	return []string{i18n.T("手动"), i18n.T("每 2 秒"), i18n.T("每 5 秒"), i18n.T("每 10 秒")}
}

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
	case i18n.T("监听+连接"):
		return core.WithConnections
	case i18n.T("全部"):
		return core.All
	default:
		return core.Listen
	}
}

// intervalFromLabel 刷新间隔标签映射，0 表示仅手动。
func intervalFromLabel(s string) time.Duration {
	switch s {
	case i18n.T("每 2 秒"):
		return 2 * time.Second
	case i18n.T("每 5 秒"):
		return 5 * time.Second
	case i18n.T("每 10 秒"):
		return 10 * time.Second
	default:
		return 0
	}
}

// hasBlockedEntry 列表中是否存在需提权条目（进程名或用户当前权限读不出）。
// GUI 据此判断「没看到全部信息」，决定是否显示提权按钮。
func hasBlockedEntry(entries []core.Occupancy) bool {
	for _, o := range entries {
		if o.NeedsElevation {
			return true
		}
	}
	return false
}

// statusText 状态栏三态文案：空态/加载/出错/计数。
func statusText(total, shown int, loading bool, err error) string {
	switch {
	case loading:
		return i18n.T("加载中…")
	case err != nil:
		return i18n.T("查询失败: %v", err)
	case total == 0:
		return i18n.T("无占用")
	default:
		return i18n.T("共 %d 个占用，显示 %d 个", total, shown)
	}
}
