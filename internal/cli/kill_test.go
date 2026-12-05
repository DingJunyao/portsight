package cli

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	"portsight/internal/core"
	"portsight/internal/elevate"
)

type ktKiller struct {
	alive      bool
	dieOnGrace bool
	dieOnForce bool
	tbl        *ktTable
	graced     []int32
	forced     []int32
}

func (f *ktKiller) die() {
	f.alive = false
	if f.tbl != nil {
		f.tbl.rows = nil
	}
}

func (f *ktKiller) Grace(pid int32) error {
	f.graced = append(f.graced, pid)
	if f.dieOnGrace {
		f.die()
	}
	return nil
}

func (f *ktKiller) Force(pid int32) error {
	f.forced = append(f.forced, pid)
	if f.dieOnForce {
		f.die()
	}
	return nil
}

func (f *ktKiller) Alive(int32) bool { return f.alive }

type ktTable struct{ rows []core.SocketRow }

func (t *ktTable) Read() ([]core.SocketRow, error) { return t.rows, nil }

type ktProc struct{}

const testGraceTimeout = 10 * time.Millisecond

func (ktProc) Name(int32) (string, error)      { return "node", nil }
func (ktProc) User(int32) (string, error)      { return "me", nil }
func (ktProc) Exe(int32) (string, error)       { return `C:\node.exe`, nil }
func (ktProc) Cmdline(int32) (string, error)   { return "node server.js", nil }
func (ktProc) CreateTime(int32) (int64, error) { return 1764800000000, nil }
func (ktProc) Ppid(int32) (int32, error)       { return 42, nil }

func killTestDeps(k *ktKiller, in io.Reader, isTTY bool) (killDeps, *bytes.Buffer, *bytes.Buffer) {
	tbl := &ktTable{rows: []core.SocketRow{
		{Protocol: core.TCP, LocalAddr: "0.0.0.0", LocalPort: 8080, State: "LISTEN", PID: 100},
	}}
	k.tbl = tbl
	lister := core.NewLister(tbl, ktProc{}, "me")
	out, errW := &bytes.Buffer{}, &bytes.Buffer{}
	d := killDeps{
		lister:       lister,
		terminator:   core.NewTerminator(k, lister),
		in:           in,
		isTTY:        isTTY,
		out:          out,
		errW:         errW,
		graceTimeout: testGraceTimeout,
		forceTimeout: testGraceTimeout,
	}
	return d, out, errW
}

func TestKillScriptModeRefusesWithoutYes(t *testing.T) {
	k := &ktKiller{alive: true, dieOnForce: true}
	d, _, errW := killTestDeps(k, nil, false)
	code := runKillWith(d, []string{"8080"})
	if code != 1 {
		t.Errorf("exit=%d, want 1", code)
	}
	if !strings.Contains(errW.String(), "--yes") {
		t.Errorf("refusal must mention --yes: %q", errW.String())
	}
	if len(k.graced)+len(k.forced) != 0 {
		t.Error("refusal must not touch process")
	}
}

func TestKillYesFlagForcesInScriptMode(t *testing.T) {
	k := &ktKiller{alive: true, dieOnForce: true}
	d, out, _ := killTestDeps(k, nil, false)
	code := runKillWith(d, []string{"--yes", "8080"})
	if code != 0 {
		t.Errorf("exit=%d, want 0; out=%s", code, out.String())
	}
	if !strings.Contains(out.String(), "强杀") || !strings.Contains(out.String(), "已释放") {
		t.Errorf("report missing force/release: %s", out.String())
	}
}

func TestKillInteractiveDeclined(t *testing.T) {
	k := &ktKiller{alive: true}
	d, out, _ := killTestDeps(k, strings.NewReader("n\n"), true)
	code := runKillWith(d, []string{"8080"})
	if code != 0 {
		t.Errorf("decline should be a clean no-op, exit=%d", code)
	}
	if !strings.Contains(out.String(), "已跳过") {
		t.Errorf("report missing skip: %s", out.String())
	}
	if len(k.graced)+len(k.forced) != 0 {
		t.Error("declined kill must not touch process")
	}
}

func TestKillInteractiveGraceful(t *testing.T) {
	k := &ktKiller{alive: true, dieOnGrace: true}
	d, out, _ := killTestDeps(k, strings.NewReader("y\n"), true)
	code := runKillWith(d, []string{"8080"})
	if code != 0 {
		t.Errorf("exit=%d out=%s", code, out.String())
	}
	if !strings.Contains(out.String(), "优雅") {
		t.Errorf("graceful report missing: %s", out.String())
	}
}

func TestKillConfirmShowsPath(t *testing.T) {
	k := &ktKiller{alive: true, dieOnGrace: true}
	d, out, _ := killTestDeps(k, strings.NewReader("y\n"), true)
	runKillWith(d, []string{"8080"})
	if !strings.Contains(out.String(), `C:\node.exe`) {
		t.Errorf("confirm must show path: %s", out.String())
	}
}

func TestKillNoOccupancyIdempotent(t *testing.T) {
	d, out, _ := killTestDeps(&ktKiller{alive: false}, nil, false)
	code := runKillWith(d, []string{"--yes", "9999"})
	if code != 0 {
		t.Errorf("no occupancy must be idempotent success, exit=%d", code)
	}
	if !strings.Contains(out.String(), "无占用") {
		t.Errorf("missing empty hint: %s", out.String())
	}
}

func TestKillMissingPortArg(t *testing.T) {
	d, _, errW := killTestDeps(&ktKiller{alive: false}, nil, false)
	if code := runKillWith(d, []string{"--yes"}); code != 1 {
		t.Errorf("missing port should exit 1, got %d", code)
	}
	if !strings.Contains(errW.String(), "端口") {
		t.Errorf("usage error must mention port: %s", errW.String())
	}
}

func TestKillRefusedSystemPID(t *testing.T) {
	k := &ktKiller{alive: true, dieOnForce: true}
	tbl := &ktTable{rows: []core.SocketRow{
		{Protocol: core.UDP, LocalAddr: "0.0.0.0", LocalPort: 137, State: "", PID: 1},
	}}
	k.tbl = tbl
	lister := core.NewLister(tbl, ktProc{}, "me")
	out := &bytes.Buffer{}
	d := killDeps{
		lister:       lister,
		terminator:   core.NewTerminator(k, lister),
		in:           nil,
		isTTY:        false,
		out:          out,
		errW:         &bytes.Buffer{},
		graceTimeout: testGraceTimeout,
		forceTimeout: testGraceTimeout,
	}
	code := runKillWith(d, []string{"--yes", "137"})
	if code != 1 {
		t.Errorf("refused kill should exit 1, got %d; out=%s", code, out.String())
	}
	if !strings.Contains(out.String(), "系统进程") {
		t.Errorf("refusal must explain system process: %s", out.String())
	}
	if len(k.graced)+len(k.forced) != 0 {
		t.Error("refused target must not be touched")
	}
}

func TestKillDryRunPreviewOnly(t *testing.T) {
	k := &ktKiller{alive: true, dieOnForce: true}
	d, out, _ := killTestDeps(k, nil, false)
	code := runKillWith(d, []string{"--yes", "--dry-run", "8080"})
	if code != 0 {
		t.Errorf("dry-run exit=%d out=%s", code, out.String())
	}
	if !strings.Contains(out.String(), "预览") {
		t.Errorf("dry-run must label preview: %s", out.String())
	}
	if len(k.graced)+len(k.forced) != 0 || !k.alive {
		t.Errorf("dry-run must not touch process: alive=%v", k.alive)
	}
}

func TestKillConfirmDedupsSamePID(t *testing.T) {
	k := &ktKiller{alive: true, dieOnGrace: true}
	tbl := &ktTable{rows: []core.SocketRow{
		{Protocol: core.TCP, LocalAddr: "0.0.0.0", LocalPort: 8080, State: "LISTEN", PID: 100},
		{Protocol: core.TCP, LocalAddr: "::", LocalPort: 8080, State: "LISTEN", PID: 100},
	}}
	k.tbl = tbl
	lister := core.NewLister(tbl, ktProc{}, "me")
	out := &bytes.Buffer{}
	d := killDeps{
		lister:       lister,
		terminator:   core.NewTerminator(k, lister),
		in:           strings.NewReader("y\n"),
		isTTY:        true,
		out:          out,
		errW:         &bytes.Buffer{},
		graceTimeout: testGraceTimeout,
		forceTimeout: testGraceTimeout,
	}
	if code := runKillWith(d, []string{"8080"}); code != 0 {
		t.Errorf("exit=%d out=%s", code, out.String())
	}
	if n := strings.Count(out.String(), "\n  PID 100"); n != 1 {
		t.Errorf("confirm must show the process once, got %d times:\n%s", n, out.String())
	}
}

func TestKillDryRunWithoutYesInScriptMode(t *testing.T) {
	k := &ktKiller{alive: true, dieOnForce: true}
	d, out, _ := killTestDeps(k, nil, false)
	code := runKillWith(d, []string{"--dry-run", "8080"})
	if code != 0 {
		t.Errorf("script dry-run without --yes must still preview, exit=%d out=%s", code, out.String())
	}
	if len(k.graced)+len(k.forced) != 0 {
		t.Error("dry-run must not touch process")
	}
}

// elevatedDeps 构造“需提权”目标（当前用户与进程属主不同）。
func elevatedDeps(k *ktKiller) killDeps {
	tbl := &ktTable{rows: []core.SocketRow{
		{Protocol: core.TCP, LocalAddr: "0.0.0.0", LocalPort: 8080, State: "LISTEN", PID: 100},
	}}
	k.tbl = tbl
	lister := core.NewLister(tbl, ktProc{}, "different-user")
	return killDeps{
		lister:       lister,
		terminator:   core.NewTerminator(k, lister),
		in:           nil,
		isTTY:        false,
		out:          &bytes.Buffer{},
		errW:         &bytes.Buffer{},
		graceTimeout: testGraceTimeout,
		forceTimeout: testGraceTimeout,
	}
}

func swapRunElevatedKill(t *testing.T, fn func([]uint16) (core.TerminateReport, error)) {
	t.Helper()
	old := elevate.RunElevatedKill
	elevate.RunElevatedKill = fn
	t.Cleanup(func() { elevate.RunElevatedKill = old })
}

func TestKillElevatedScriptRefusesWithoutYes(t *testing.T) {
	called := false
	swapRunElevatedKill(t, func([]uint16) (core.TerminateReport, error) {
		called = true
		return core.TerminateReport{}, nil
	})
	k := &ktKiller{alive: true}
	d := elevatedDeps(k)
	code := runKillWith(d, []string{"8080"})
	if code != 1 {
		t.Errorf("elevated target in script mode must refuse, exit=%d", code)
	}
	if !strings.Contains(d.errW.(*bytes.Buffer).String(), "管理员权限") {
		t.Errorf("refusal must mention elevation: %s", d.errW.(*bytes.Buffer).String())
	}
	if called {
		t.Error("must not elevate without --yes")
	}
	if len(k.graced)+len(k.forced) != 0 {
		t.Error("must not touch process")
	}
}

func TestKillElevatedWithYesCallsElevated(t *testing.T) {
	var gotPorts []uint16
	swapRunElevatedKill(t, func(ports []uint16) (core.TerminateReport, error) {
		gotPorts = ports
		rep := core.TerminateReport{
			Results: []core.TerminateResult{{PID: 100, ProcessName: "node", Killed: true}},
			Recheck: []core.PortRecheck{{Port: 8080, Released: true}},
		}
		return rep, nil
	})
	k := &ktKiller{alive: true}
	d := elevatedDeps(k)
	code := runKillWith(d, []string{"--yes", "8080"})
	if code != 0 {
		t.Errorf("elevated with --yes should succeed, exit=%d out=%s", code, d.out.(*bytes.Buffer).String())
	}
	if len(gotPorts) != 1 || gotPorts[0] != 8080 {
		t.Errorf("elevated ports wrong: %v", gotPorts)
	}
	if !strings.Contains(d.out.(*bytes.Buffer).String(), "已结束") {
		t.Errorf("report missing: %s", d.out.(*bytes.Buffer).String())
	}
	if len(k.graced)+len(k.forced) != 0 {
		t.Error("elevated path must not run local terminator")
	}
}
