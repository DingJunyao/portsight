package gui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"portsight/internal/core"
)

func sampleEntries() []core.Occupancy {
	return []core.Occupancy{
		{Port: 8080, Protocol: core.TCP, PID: 100, ProcessName: "node", User: "me", Addr: "0.0.0.0"},
		{Port: 5432, Protocol: core.TCP, PID: 200, ProcessName: "postgres", User: "SYSTEM", Addr: "127.0.0.1"},
	}
}

func TestFilterEntries(t *testing.T) {
	all := sampleEntries()
	if got := filterEntries(all, ""); len(got) != 2 {
		t.Errorf("empty query should return all, got %d", len(got))
	}
	if got := filterEntries(all, "8080"); len(got) != 1 || got[0].Port != 8080 {
		t.Errorf("port query: %+v", got)
	}
	if got := filterEntries(all, "NODE"); len(got) != 1 || got[0].ProcessName != "node" {
		t.Errorf("case-insensitive name query: %+v", got)
	}
	if got := filterEntries(all, "200"); len(got) != 1 || got[0].PID != 200 {
		t.Errorf("pid query: %+v", got)
	}
	if got := filterEntries(all, "xyz"); len(got) != 0 {
		t.Errorf("no match should be empty: %+v", got)
	}
}

func TestScopeFromLabel(t *testing.T) {
	cases := map[string]core.Scope{
		"监听":    core.Listen,
		"监听+连接": core.WithConnections,
		"全部":    core.All,
		"未知":    core.Listen,
	}
	for label, want := range cases {
		if got := scopeFromLabel(label); got != want {
			t.Errorf("scopeFromLabel(%q) = %v, want %v", label, got, want)
		}
	}
}

func TestIntervalFromLabel(t *testing.T) {
	cases := map[string]time.Duration{
		"手动":     0,
		"每 2 秒":  2 * time.Second,
		"每 5 秒":  5 * time.Second,
		"每 10 秒": 10 * time.Second,
		"未知":     0,
	}
	for label, want := range cases {
		if got := intervalFromLabel(label); got != want {
			t.Errorf("intervalFromLabel(%q) = %v, want %v", label, got, want)
		}
	}
}

func TestStatusText(t *testing.T) {
	if s := statusText(0, 0, false, nil); s != "无占用" {
		t.Errorf("empty: %q", s)
	}
	if s := statusText(3, 1, false, nil); !strings.Contains(s, "共 3") || !strings.Contains(s, "显示 1") {
		t.Errorf("count: %q", s)
	}
	if s := statusText(3, 3, true, nil); s != "加载中…" {
		t.Errorf("loading: %q", s)
	}
	if s := statusText(0, 0, false, errors.New("boom")); !strings.Contains(s, "查询失败") {
		t.Errorf("error: %q", s)
	}
}

func TestKillReportLines(t *testing.T) {
	rep := core.TerminateReport{
		Results: []core.TerminateResult{
			{PID: 100, ProcessName: "node", Killed: true, Graceful: true},
			{PID: 4, ProcessName: "System", Refused: true, Err: errors.New("拒绝: 系统进程不可结束（PID 4）")},
		},
		Recheck: []core.PortRecheck{{Port: 8080, Released: true}},
	}
	lines := killReportLines(rep)
	joined := strings.Join(lines, "\n")
	for _, want := range []string{"已结束 [优雅]", "拒绝: 系统进程不可结束", "端口 8080 已释放"} {
		if !strings.Contains(joined, want) {
			t.Errorf("report missing %q:\n%s", want, joined)
		}
	}
}
