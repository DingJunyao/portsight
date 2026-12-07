package cli

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"portsight/internal/core"
	"portsight/internal/elevate"
	"portsight/internal/i18n"
)

// TestMain 把管理员判定钉成「非管理员」、语言钉成简体中文：CLI 测试的
// 提权分流与文案断言不依赖运行身份和宿主系统语言。
func TestMain(m *testing.M) {
	core.CurrentIsAdmin = func() bool { return false }
	i18n.SetLocale(i18n.ZHCN)
	os.Exit(m.Run())
}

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

type ktProc struct {
	user string // 非空时覆盖属主用户（模拟其他用户的进程）
}

const testGraceTimeout = 10 * time.Millisecond

func (ktProc) Name(int32) (string, error) { return "node", nil }
func (p ktProc) User(int32) (string, error) {
	if p.user != "" {
		return p.user, nil
	}
	return "me", nil
}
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

// unknownIdentityDeps 构造“身份未知”目标（PID 0，Linux 普通用户典型态）。
func unknownIdentityDeps(k *ktKiller, in io.Reader, isTTY bool) (killDeps, *bytes.Buffer, *bytes.Buffer) {
	tbl := &ktTable{rows: []core.SocketRow{
		{Protocol: core.TCP, LocalAddr: "127.0.0.1", LocalPort: 11434, State: "LISTEN", PID: 0},
	}}
	k.tbl = tbl
	lister := core.NewLister(tbl, ktProc{}, "ding")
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

func swapRunElevatedKill(t *testing.T, fn func([]core.Occupancy) (core.TerminateReport, error)) {
	t.Helper()
	old := elevate.RunElevatedKill
	elevate.RunElevatedKill = fn
	t.Cleanup(func() { elevate.RunElevatedKill = old })
}

func swapRunElevatedDetails(t *testing.T, fn func([]uint16) ([]core.ProcessDetail, error)) {
	t.Helper()
	old := elevate.RunElevatedDetails
	elevate.RunElevatedDetails = fn
	t.Cleanup(func() { elevate.RunElevatedDetails = old })
}

func TestKillElevatedScriptRefusesWithoutYes(t *testing.T) {
	called := false
	swapRunElevatedKill(t, func([]core.Occupancy) (core.TerminateReport, error) {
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
	var gotTargets []core.Occupancy
	swapRunElevatedKill(t, func(targets []core.Occupancy) (core.TerminateReport, error) {
		gotTargets = targets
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
	if len(gotTargets) != 1 || gotTargets[0].Port != 8080 || gotTargets[0].PID != 100 {
		t.Errorf("elevated targets wrong: %+v", gotTargets)
	}
	if !strings.Contains(d.out.(*bytes.Buffer).String(), "已结束") {
		t.Errorf("report missing: %s", d.out.(*bytes.Buffer).String())
	}
	if len(k.graced)+len(k.forced) != 0 {
		t.Error("elevated path must not run local terminator")
	}
}

// TestKillUnknownIdentityScriptRefuses：PID 0 在脚本模式无 --yes 时必须拒绝，
// 不得把 PID 0 当成目标（2026-12-06 反馈：PID 0 很危险）。
func TestKillUnknownIdentityScriptRefuses(t *testing.T) {
	killed := false
	swapRunElevatedKill(t, func([]core.Occupancy) (core.TerminateReport, error) {
		killed = true
		return core.TerminateReport{}, nil
	})
	resolved := false
	swapRunElevatedDetails(t, func([]uint16) ([]core.ProcessDetail, error) {
		resolved = true
		return nil, nil
	})
	k := &ktKiller{alive: true}
	d, _, errW := unknownIdentityDeps(k, nil, false)
	code := runKillWith(d, []string{"11434"})
	if code != 1 {
		t.Errorf("unknown identity in script mode must refuse, exit=%d", code)
	}
	if !strings.Contains(errW.String(), "管理员权限") {
		t.Errorf("refusal must mention elevation: %s", errW.String())
	}
	if killed || resolved {
		t.Error("must not elevate without --yes")
	}
	if len(k.graced)+len(k.forced) != 0 {
		t.Error("must not touch PID 0 locally")
	}
}

// TestKillUnknownIdentityTTYResolvesThenConfirms：交互模式先提权识别身份，
// 再以真实 PID 确认，最后提权执行；全程不得出现“结束 PID 0”。
func TestKillUnknownIdentityTTYResolvesThenConfirms(t *testing.T) {
	var gotTargets []core.Occupancy
	swapRunElevatedKill(t, func(targets []core.Occupancy) (core.TerminateReport, error) {
		gotTargets = targets
		return core.TerminateReport{
			Results: []core.TerminateResult{{PID: 1021, ProcessName: "ollama", Killed: true, Graceful: true}},
			Recheck: []core.PortRecheck{{Port: 11434, Released: true}},
		}, nil
	})
	var gotPorts []uint16
	swapRunElevatedDetails(t, func(ports []uint16) ([]core.ProcessDetail, error) {
		gotPorts = ports
		return []core.ProcessDetail{{
			Occupancy: core.Occupancy{Port: 11434, Protocol: core.TCP, PID: 1021, ProcessName: "ollama", User: "ollama", Addr: "127.0.0.1"},
			Exe:       "/usr/local/bin/ollama", Cmdline: "/usr/local/bin/ollama serve",
		}}, nil
	})
	k := &ktKiller{alive: true}
	d, out, _ := unknownIdentityDeps(k, strings.NewReader("y\ny\n"), true)
	code := runKillWith(d, []string{"11434"})
	if code != 0 {
		t.Errorf("exit=%d out=%s", code, out.String())
	}
	if len(gotPorts) != 1 || gotPorts[0] != 11434 {
		t.Errorf("resolve ports wrong: %v", gotPorts)
	}
	if len(gotTargets) != 1 || gotTargets[0].PID != 1021 || gotTargets[0].Port != 11434 {
		t.Errorf("kill targets must carry confirmed PID+port, got %+v", gotTargets)
	}
	if strings.Contains(out.String(), "PID 0") {
		t.Errorf("output must never offer PID 0:\n%s", out.String())
	}
	for _, want := range []string{"PID 1021", "ollama", "/usr/local/bin/ollama", "已结束", "已释放"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output missing %q:\n%s", want, out.String())
		}
	}
	if len(k.graced)+len(k.forced) != 0 {
		t.Error("unknown identity must not be killed locally")
	}
}

// TestKillUnknownIdentityDeclineResolve：拒绝提权识别时干净退出，不产生任何终止。
func TestKillUnknownIdentityDeclineResolve(t *testing.T) {
	called := false
	swapRunElevatedKill(t, func([]core.Occupancy) (core.TerminateReport, error) {
		called = true
		return core.TerminateReport{}, nil
	})
	swapRunElevatedDetails(t, func([]uint16) ([]core.ProcessDetail, error) {
		t.Error("declined resolve must not elevate")
		return nil, nil
	})
	k := &ktKiller{alive: true}
	d, out, _ := unknownIdentityDeps(k, strings.NewReader("n\n"), true)
	if code := runKillWith(d, []string{"11434"}); code != 1 {
		t.Errorf("declined resolve should exit 1, got %d out=%s", code, out.String())
	}
	if !strings.Contains(out.String(), "已取消") {
		t.Errorf("decline must be reported: %s", out.String())
	}
	if called {
		t.Error("declined flow must not kill")
	}
}

// TestKillUnknownIdentityWithYesStillConfirmsPID：--yes 跳过交互但必须先识别
// 身份再执行，提权目标里不允许出现 PID 0。
func TestKillUnknownIdentityWithYesStillConfirmsPID(t *testing.T) {
	var gotTargets []core.Occupancy
	swapRunElevatedKill(t, func(targets []core.Occupancy) (core.TerminateReport, error) {
		gotTargets = targets
		return core.TerminateReport{}, nil
	})
	swapRunElevatedDetails(t, func([]uint16) ([]core.ProcessDetail, error) {
		return []core.ProcessDetail{{
			Occupancy: core.Occupancy{Port: 11434, Protocol: core.TCP, PID: 1021, ProcessName: "ollama"},
		}}, nil
	})
	k := &ktKiller{alive: true}
	d, out, _ := unknownIdentityDeps(k, nil, false)
	if code := runKillWith(d, []string{"--yes", "11434"}); code != 0 {
		t.Errorf("exit=%d out=%s", code, out.String())
	}
	if len(gotTargets) != 1 || gotTargets[0].PID != 1021 {
		t.Errorf("--yes must still resolve identity first, got %+v", gotTargets)
	}
	if strings.Contains(out.String(), "PID 0") {
		t.Errorf("PID 0 must never appear as kill target:\n%s", out.String())
	}
}

// TestKillAdminOtherUserDirectPath：管理员（sudo/root）视角下其他用户的进程
// 不再标记需提权，走本地确认直杀路径（2026-12-06 反馈：sudo 下不该弹 UAC）。
func TestKillAdminOtherUserDirectPath(t *testing.T) {
	old := core.CurrentIsAdmin
	core.CurrentIsAdmin = func() bool { return true }
	t.Cleanup(func() { core.CurrentIsAdmin = old })

	elevatedCalled := false
	swapRunElevatedKill(t, func([]core.Occupancy) (core.TerminateReport, error) {
		elevatedCalled = true
		return core.TerminateReport{}, nil
	})
	k := &ktKiller{alive: true, dieOnGrace: true}
	d := elevatedDeps(k)
	code := runKillWith(d, []string{"--yes", "8080"})
	if code != 0 {
		t.Errorf("admin direct kill should succeed, exit=%d", code)
	}
	if elevatedCalled {
		t.Error("admin must not go through elevation")
	}
	if len(k.graced) != 1 {
		t.Errorf("admin must terminate locally, graced=%v", k.graced)
	}
}
