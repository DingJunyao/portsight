package core

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// fakeKiller 可编排的终止器：控制存活状态翻转点。
type fakeKiller struct {
	alive      bool
	dieOnGrace bool
	dieOnForce bool
	onDie      func()
	graced     []int32
	forced     []int32
}

func (f *fakeKiller) die() {
	f.alive = false
	if f.onDie != nil {
		f.onDie()
	}
}

func (f *fakeKiller) Grace(pid int32) error {
	f.graced = append(f.graced, pid)
	if f.dieOnGrace {
		f.die()
	}
	return nil
}

func (f *fakeKiller) Force(pid int32) error {
	f.forced = append(f.forced, pid)
	if f.dieOnForce {
		f.die()
	}
	return nil
}

func (f *fakeKiller) Alive(int32) bool { return f.alive }

// mutTable 可开关的套接字表：dead=true 时模拟套接字全部消失。
type mutTable struct {
	rows []fakeRow
	dead bool
}

func (m *mutTable) Read() ([]SocketRow, error) {
	if m.dead {
		return nil, nil
	}
	out := make([]SocketRow, 0, len(m.rows))
	for _, r := range m.rows {
		out = append(out, SocketRow{Protocol: r.proto, LocalAddr: r.addr, LocalPort: r.port, State: r.state, PID: r.pid})
	}
	return out, nil
}

func killTestTerminator(k TerminatorImpl) *Terminator {
	table := fakeTable{rows: []fakeRow{
		{TCP, "0.0.0.0", 8080, "LISTEN", 100},
		{TCP, "::", 8080, "LISTEN", 100},
		{TCP, "0.0.0.0", 3000, "LISTEN", 101},
	}}
	return NewTerminator(k, NewLister(table, fakeProc{}, "me"))
}

func fastOpts() TerminateOptions {
	return TerminateOptions{GraceTimeout: 10 * time.Millisecond, ForceTimeout: 10 * time.Millisecond}
}

func TestTerminateGraceful(t *testing.T) {
	k := &fakeKiller{alive: true, dieOnGrace: true}
	rep := killTestTerminator(k).Terminate(
		[]Occupancy{{Port: 8080, Protocol: TCP, PID: 100, ProcessName: "node"}}, fastOpts())
	if len(rep.Results) != 1 {
		t.Fatalf("results: %+v", rep.Results)
	}
	r := rep.Results[0]
	if !r.Killed || !r.Graceful || r.Err != nil {
		t.Errorf("graceful kill: %+v", r)
	}
	if len(k.forced) != 0 {
		t.Errorf("force should not be called: %v", k.forced)
	}
}

func TestTerminateForceAfterGraceTimeout(t *testing.T) {
	k := &fakeKiller{alive: true, dieOnForce: true}
	rep := killTestTerminator(k).Terminate(
		[]Occupancy{{Port: 8080, Protocol: TCP, PID: 100, ProcessName: "node"}}, fastOpts())
	r := rep.Results[0]
	if !r.Killed || r.Graceful || r.Err != nil {
		t.Errorf("force kill: %+v", r)
	}
	if len(k.graced) != 1 || len(k.forced) != 1 {
		t.Errorf("grace then force expected: graced=%v forced=%v", k.graced, k.forced)
	}
}

// forceErrKiller：Force 报错且目标随后自行退出（taskkill 与退出竞跑的竞态）。
type forceErrKiller struct {
	fakeKiller
}

func (f *forceErrKiller) Force(pid int32) error {
	f.die()
	return errors.New("exit status 128")
}

func TestTerminateForceRaceReportsKilled(t *testing.T) {
	k := &forceErrKiller{fakeKiller{alive: true}}
	rep := killTestTerminator(k).Terminate(
		[]Occupancy{{Port: 8080, Protocol: TCP, PID: 100, ProcessName: "node"}}, fastOpts())
	r := rep.Results[0]
	if !r.Killed || r.Err != nil {
		t.Errorf("force race with self-exit must report killed, got %+v", r)
	}
	if r.Note == "" {
		t.Errorf("race kill must note the self-exit: %+v", r)
	}
}

func TestTerminateStubborn(t *testing.T) {
	k := &fakeKiller{alive: true}
	rep := killTestTerminator(k).Terminate(
		[]Occupancy{{Port: 8080, Protocol: TCP, PID: 100, ProcessName: "node"}}, fastOpts())
	r := rep.Results[0]
	if r.Killed || r.Err == nil {
		t.Errorf("stubborn should fail: %+v", r)
	}
}

func TestTerminateAlreadyGone(t *testing.T) {
	k := &fakeKiller{alive: false}
	rep := killTestTerminator(k).Terminate(
		[]Occupancy{{Port: 8080, Protocol: TCP, PID: 100, ProcessName: "node"}}, fastOpts())
	r := rep.Results[0]
	if !r.Killed || r.Note == "" || len(k.graced) != 0 {
		t.Errorf("already gone: %+v", r)
	}
}

func TestTerminateConfirmDeclined(t *testing.T) {
	k := &fakeKiller{alive: true}
	opts := fastOpts()
	opts.Confirm = func([]Occupancy) bool { return false }
	rep := killTestTerminator(k).Terminate(
		[]Occupancy{{Port: 8080, Protocol: TCP, PID: 100, ProcessName: "node"}}, opts)
	if len(rep.Results) != 1 || !rep.Results[0].Skipped {
		t.Errorf("declined: %+v", rep.Results)
	}
	if len(k.graced) != 0 {
		t.Errorf("declined kill must not touch process: %v", k.graced)
	}
}

func TestTerminateDedupByPID(t *testing.T) {
	k := &fakeKiller{alive: true, dieOnGrace: true}
	rep := killTestTerminator(k).Terminate([]Occupancy{
		{Port: 8080, Protocol: TCP, PID: 100, ProcessName: "node", Addr: "0.0.0.0"},
		{Port: 8080, Protocol: TCP, PID: 100, ProcessName: "node", Addr: "::"},
	}, fastOpts())
	if len(rep.Results) != 1 {
		t.Errorf("dual-stack rows must dedup to one PID: %+v", rep.Results)
	}
	if len(k.graced) != 1 {
		t.Errorf("grace called %d times, want 1", len(k.graced))
	}
}

func TestTerminateRecheck(t *testing.T) {
	tbl := &mutTable{rows: []fakeRow{{TCP, "0.0.0.0", 8080, "LISTEN", 100}}}
	k := &fakeKiller{alive: true, dieOnGrace: true, onDie: func() { tbl.dead = true }}
	term := NewTerminator(k, NewLister(tbl, fakeProc{}, "me"))
	rep := term.Terminate([]Occupancy{
		{Port: 8080, Protocol: TCP, PID: 100, ProcessName: "node"},
	}, fastOpts())
	if len(rep.Recheck) != 1 || !rep.Recheck[0].Released {
		t.Errorf("recheck after death should release: %+v", rep.Recheck)
	}
}

func TestTerminateRefusesSystemPID(t *testing.T) {
	k := &fakeKiller{alive: true, dieOnForce: true}
	rep := killTestTerminator(k).Terminate(
		[]Occupancy{{Port: 137, Protocol: UDP, PID: 1, ProcessName: "System"}}, fastOpts())
	r := rep.Results[0]
	if !r.Refused || r.Err == nil || r.Killed {
		t.Errorf("system pid must be refused: %+v", r)
	}
	if !strings.Contains(r.Err.Error(), "系统进程") {
		t.Errorf("refusal must explain system process: %v", r.Err)
	}
	if len(k.graced)+len(k.forced) != 0 {
		t.Error("refused target must not be touched")
	}
}

func TestTerminateRefusesSelf(t *testing.T) {
	k := &fakeKiller{alive: true, dieOnForce: true}
	term := NewTerminatorSelf(k, NewLister(fakeTable{}, fakeProc{}, "me"), 424242)
	rep := term.Terminate(
		[]Occupancy{{Port: 8080, Protocol: TCP, PID: 424242, ProcessName: "portsight"}}, fastOpts())
	r := rep.Results[0]
	if !r.Refused || r.Err == nil {
		t.Errorf("self kill must be refused: %+v", r)
	}
	if !strings.Contains(r.Err.Error(), "自身") {
		t.Errorf("refusal must explain self: %v", r.Err)
	}
	if len(k.graced)+len(k.forced) != 0 {
		t.Error("self target must not be touched")
	}
}

func TestTerminateDryRunNoSignals(t *testing.T) {
	k := &fakeKiller{alive: true, dieOnGrace: true}
	opts := fastOpts()
	opts.DryRun = true
	rep := killTestTerminator(k).Terminate(
		[]Occupancy{{Port: 8080, Protocol: TCP, PID: 100, ProcessName: "node"}}, opts)
	if !rep.DryRun {
		t.Error("report must be marked dry-run")
	}
	if len(rep.Results) != 1 || rep.Results[0].PID != 100 {
		t.Errorf("preview must list target: %+v", rep.Results)
	}
	if len(k.graced)+len(k.forced) != 0 || !k.alive {
		t.Errorf("dry-run must send no signals: %+v alive=%v", k.graced, k.alive)
	}
	if len(rep.Recheck) != 0 {
		t.Errorf("dry-run needs no recheck: %+v", rep.Recheck)
	}
}

func TestRefuseReason(t *testing.T) {
	if RefuseReason(4) == "" || RefuseReason(1) == "" || RefuseReason(0) == "" {
		t.Error("system PIDs must have refusal reason")
	}
	if RefuseReason(1234) != "" {
		t.Error("normal PID must not be refused")
	}
}

func TestReportLines(t *testing.T) {
	rep := TerminateReport{
		Results: []TerminateResult{
			{PID: 100, ProcessName: "node", Killed: true, Graceful: true},
			{PID: 4, ProcessName: "System", Refused: true, Err: errors.New("拒绝: 系统进程不可结束（PID 4）")},
		},
		Recheck: []PortRecheck{{Port: 8080, Released: true}},
	}
	joined := strings.Join(ReportLines(rep), "\n")
	for _, want := range []string{"已结束 [优雅]", "拒绝: 系统进程不可结束", "端口 8080 已释放"} {
		if !strings.Contains(joined, want) {
			t.Errorf("report missing %q:\n%s", want, joined)
		}
	}
}
