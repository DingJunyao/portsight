package core

import (
	"os"
	"testing"

	"portsight/internal/i18n"
)

// TestMain 把管理员判定钉成「非管理员」、语言钉成简体中文，让提权标记
// 与文案断言的测试不依赖运行身份和宿主系统语言。
// 需要管理员视角的用例在用例内自行覆盖 CurrentIsAdmin。
func TestMain(m *testing.M) {
	CurrentIsAdmin = func() bool { return false }
	i18n.SetLocale(i18n.ZHCN)
	os.Exit(m.Run())
}

// TestOccupyUnknownPIDMarksElevation：套接字表认不出属主（Linux 普通用户典型态）
// 必须标记需提权，且不得编造 PID 0 的进程名。
func TestOccupyUnknownPIDMarksElevation(t *testing.T) {
	l := NewLister(
		fakeTable{rows: []fakeRow{{TCP, "127.0.0.1", 11434, "LISTEN", 0}}},
		fakeProc{names: map[int32]string{}, users: map[int32]string{}},
		"ding",
	)
	got, err := l.List(OccupancyFilter{Ports: []uint16{11434}, Scope: Listen})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("got %+v", got)
	}
	o := got[0]
	if o.PID != 0 || o.ProcessName != "?" || o.User != "?" || !o.NeedsElevation {
		t.Errorf("unknown owner must stay unknown and need elevation, got %+v", o)
	}
}

// TestOccupyAdminSuppressesUserMismatch：管理员视角下，其他用户的进程不再标记需提权。
func TestOccupyAdminSuppressesUserMismatch(t *testing.T) {
	old := CurrentIsAdmin
	CurrentIsAdmin = func() bool { return true }
	t.Cleanup(func() { CurrentIsAdmin = old })
	l := NewLister(
		fakeTable{rows: []fakeRow{{TCP, "127.0.0.1", 11434, "LISTEN", 1021}}},
		fakeProc{
			names: map[int32]string{1021: "ollama"},
			users: map[int32]string{1021: "ollama"},
		},
		"root",
	)
	got, err := l.List(OccupancyFilter{Ports: []uint16{11434}, Scope: Listen})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 1 || got[0].NeedsElevation {
		t.Errorf("admin must operate other-user process without elevation, got %+v", got)
	}
}
