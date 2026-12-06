package core

import (
	"errors"
	"reflect"
	"testing"
)

// fakeTable / fakeProc 注入进程表，测试不依赖真机状态。

type fakeRow struct {
	proto Protocol
	addr  string
	port  uint16
	state string
	pid   int32
}

type fakeTable struct{ rows []fakeRow }

func (f fakeTable) Read() ([]SocketRow, error) {
	out := make([]SocketRow, 0, len(f.rows))
	for _, r := range f.rows {
		out = append(out, SocketRow{Protocol: r.proto, LocalAddr: r.addr, LocalPort: r.port, State: r.state, PID: r.pid})
	}
	return out, nil
}

type fakeProc struct {
	names map[int32]string
	users map[int32]string
	errs  map[int32]error
}

func (f fakeProc) Name(pid int32) (string, error) {
	if e, ok := f.errs[pid]; ok {
		return "", e
	}
	return f.names[pid], nil
}

func (f fakeProc) User(pid int32) (string, error) {
	if e, ok := f.errs[pid]; ok {
		return "", e
	}
	return f.users[pid], nil
}

func (f fakeProc) Exe(int32) (string, error)       { return "", nil }
func (f fakeProc) Cmdline(int32) (string, error)   { return "", nil }
func (f fakeProc) CreateTime(int32) (int64, error) { return 0, nil }
func (f fakeProc) Ppid(int32) (int32, error)       { return 0, nil }

func TestListListenScope(t *testing.T) {
	// 钉住非管理员视角：用例期望「其他用户 → 需提权」
	old := CurrentIsAdmin
	CurrentIsAdmin = func() bool { return false }
	t.Cleanup(func() { CurrentIsAdmin = old })
	l := NewLister(
		fakeTable{rows: []fakeRow{
			{TCP, "0.0.0.0", 8080, "LISTEN", 100},
			{TCP, "127.0.0.1", 8080, "ESTABLISHED", 100},
			{TCP, "0.0.0.0", 5432, "LISTEN", 999},
			{UDP, "0.0.0.0", 5353, "", 200},
			{TCP, "0.0.0.0", 9000, "CLOSE_WAIT", 100},
		}},
		fakeProc{
			names: map[int32]string{100: "node", 200: "dnsd", 999: "postgres"},
			users: map[int32]string{100: "me", 200: "SYSTEM", 999: "postgres"},
		},
		"me",
	)
	got, err := l.List(OccupancyFilter{Scope: Listen})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	want := []Occupancy{
		{Port: 5353, Protocol: UDP, PID: 200, ProcessName: "dnsd", User: "SYSTEM", Addr: "0.0.0.0", NeedsElevation: true},
		{Port: 5432, Protocol: TCP, PID: 999, ProcessName: "postgres", User: "postgres", Addr: "0.0.0.0", NeedsElevation: true},
		{Port: 8080, Protocol: TCP, PID: 100, ProcessName: "node", User: "me", Addr: "0.0.0.0"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got\n%+v\nwant\n%+v", got, want)
	}
}

func TestListScopeExpansion(t *testing.T) {
	l := NewLister(
		fakeTable{rows: []fakeRow{
			{TCP, "0.0.0.0", 8080, "LISTEN", 100},
			{TCP, "127.0.0.1", 8080, "ESTABLISHED", 100},
			{TCP, "0.0.0.0", 9000, "TIME_WAIT", 0},
		}},
		fakeProc{
			names: map[int32]string{100: "node"},
			users: map[int32]string{100: "me"},
		},
		"me",
	)
	n, err := l.List(OccupancyFilter{Scope: WithConnections})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(n) != 2 {
		t.Errorf("WithConnections: got %d rows, want 2 (LISTEN+ESTABLISHED): %+v", len(n), n)
	}
	a, err := l.List(OccupancyFilter{Scope: All})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(a) != 3 {
		t.Errorf("All: got %d rows, want 3: %+v", len(a), a)
	}
}

func TestListPortFilter(t *testing.T) {
	l := NewLister(
		fakeTable{rows: []fakeRow{
			{TCP, "0.0.0.0", 8080, "LISTEN", 100},
			{TCP, "0.0.0.0", 3000, "LISTEN", 101},
		}},
		fakeProc{
			names: map[int32]string{100: "node", 101: "vite"},
			users: map[int32]string{100: "me", 101: "me"},
		},
		"me",
	)
	got, err := l.List(OccupancyFilter{Ports: []uint16{8080}, Scope: Listen})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 1 || got[0].Port != 8080 {
		t.Errorf("port filter: got %+v, want only 8080", got)
	}
}

func TestListLookupFailureMarksElevation(t *testing.T) {
	// 非管理员视角：读取失败必须标记需提权
	old := CurrentIsAdmin
	CurrentIsAdmin = func() bool { return false }
	t.Cleanup(func() { CurrentIsAdmin = old })
	l := NewLister(
		fakeTable{rows: []fakeRow{
			{TCP, "0.0.0.0", 3389, "LISTEN", 7},
		}},
		fakeProc{
			names: map[int32]string{},
			users: map[int32]string{},
			errs:  map[int32]error{7: errors.New("access denied")},
		},
		"me",
	)
	got, err := l.List(OccupancyFilter{Scope: Listen})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("got %+v", got)
	}
	o := got[0]
	if !o.NeedsElevation || o.ProcessName != "?" || o.User != "?" {
		t.Errorf("lookup failure should mark elevation with ?, got %+v", o)
	}
}

func TestListLookupFailureAdminViewNotFlagged(t *testing.T) {
	// 管理员视角（提权重启后的实例）：读取失败不再标记需提权，
	// 否则 GUI 会陷入「重启后仍要提权」的死循环（真机 Windows 反馈）
	old := CurrentIsAdmin
	CurrentIsAdmin = func() bool { return true }
	t.Cleanup(func() { CurrentIsAdmin = old })
	l := NewLister(
		fakeTable{rows: []fakeRow{
			{TCP, "0.0.0.0", 3389, "LISTEN", 7},
			{TCP, "0.0.0.0", 8443, "LISTEN", 0}, // PID 拿不到
		}},
		fakeProc{
			names: map[int32]string{},
			users: map[int32]string{},
			errs:  map[int32]error{7: errors.New("access denied")},
		},
		"me",
	)
	got, err := l.List(OccupancyFilter{Scope: Listen})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	for _, o := range got {
		if o.NeedsElevation {
			t.Errorf("admin view should not flag elevation: %+v", o)
		}
	}
}

func TestListTableError(t *testing.T) {
	l := NewLister(errTable{}, fakeProc{}, "me")
	if _, err := l.List(OccupancyFilter{}); err == nil {
		t.Error("want error when table read fails")
	}
}

type errTable struct{}

func (errTable) Read() ([]SocketRow, error) { return nil, errors.New("boom") }
