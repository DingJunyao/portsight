package cli

import (
	"strings"
	"testing"

	"portsight/internal/core"
)

func TestRenderList(t *testing.T) {
	out := renderList([]core.Occupancy{
		{Port: 8080, Protocol: core.TCP, PID: 100, ProcessName: "node", User: "me", Addr: "0.0.0.0"},
		{Port: 5353, Protocol: core.UDP, PID: 200, ProcessName: "dnsd", User: "SYSTEM", Addr: "0.0.0.0", NeedsElevation: true},
	})
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("want header + 2 rows, got %d lines:\n%s", len(lines), out)
	}
	for _, col := range []string{"端口", "协议", "进程名", "PID", "用户", "监听地址"} {
		if !strings.Contains(lines[0], col) {
			t.Errorf("header missing column %q: %q", col, lines[0])
		}
	}
	if !strings.Contains(out, "8080") || !strings.Contains(out, "node") {
		t.Errorf("rows missing data:\n%s", out)
	}
}

func TestParseListArgs(t *testing.T) {
	opts, err := parseListArgs([]string{"-v", "--json", "8080", "3000"})
	if err != nil {
		t.Fatalf("parseListArgs: %v", err)
	}
	if !opts.verbose || !opts.jsonOut || opts.scope != core.Listen {
		t.Errorf("flags wrong: %+v", opts)
	}
	if len(opts.ports) != 2 || opts.ports[0] != 8080 {
		t.Errorf("ports wrong: %v", opts.ports)
	}
	if opts, err := parseListArgs([]string{"--all"}); err != nil || opts.scope != core.All {
		t.Errorf("--all: %+v %v", opts, err)
	}
	if opts, err := parseListArgs([]string{"--connections"}); err != nil || opts.scope != core.WithConnections {
		t.Errorf("--connections: %+v %v", opts, err)
	}
	if _, err := parseListArgs([]string{"0"}); err == nil {
		t.Error("port 0 should be invalid")
	}
	if _, err := parseListArgs([]string{"abc"}); err == nil {
		t.Error("non-numeric should be invalid")
	}
	if _, err := parseListArgs([]string{"--bogus"}); err == nil {
		t.Error("unknown flag should be invalid")
	}
}

func TestRenderVerbose(t *testing.T) {
	out := renderVerbose([]core.VerboseRow{
		{Occupancy: core.Occupancy{Port: 8080, Protocol: core.TCP, PID: 100, ProcessName: "node", User: "me", Addr: "0.0.0.0"}, Exe: `C:\node.exe`, Cmdline: "node server.js"},
	})
	for _, col := range []string{"端口", "路径", "命令行"} {
		if !strings.Contains(out, col) {
			t.Errorf("verbose header missing %q:\n%s", col, out)
		}
	}
	if !strings.Contains(out, `C:\node.exe`) || !strings.Contains(out, "node server.js") {
		t.Errorf("verbose rows missing detail:\n%s", out)
	}
}

func TestRenderInfo(t *testing.T) {
	out := renderInfo([]core.ProcessDetail{
		{Occupancy: core.Occupancy{Port: 8080, Protocol: core.TCP, PID: 100, ProcessName: "node", User: "me", Addr: "0.0.0.0"}, Addrs: []string{"0.0.0.0", "::"}, Exe: `C:\node.exe`, Cmdline: "node server.js", ParentPID: 42, ParentName: "bash"},
	})
	for _, want := range []string{"端口 8080", "监听地址:  0.0.0.0, ::", "路径:", "命令行:", "启动时间:", "父进程:    42 (bash)"} {
		if !strings.Contains(out, want) {
			t.Errorf("info card missing %q:\n%s", want, out)
		}
	}
}

func TestParseInfoArgs(t *testing.T) {
	ports, jsonOut, err := parseInfoArgs([]string{"--json", "8080"})
	if err != nil || !jsonOut || len(ports) != 1 {
		t.Errorf("parseInfoArgs: %v %v %v", ports, jsonOut, err)
	}
	if _, _, err := parseInfoArgs(nil); err == nil {
		t.Error("missing port should be invalid")
	}
	if _, _, err := parseInfoArgs([]string{"abc"}); err == nil {
		t.Error("non-numeric should be invalid")
	}
}
