package cli

import (
	"bytes"
	"strings"
	"testing"

	"portsight/internal/core"
	"portsight/internal/elevate"
)

// restrictedInfoDeps 构造“身份受限”的 info 目标（PID 0，Linux 普通用户典型态）。
func restrictedInfoDeps(in *bytes.Buffer, isTTY bool) (infoDeps, *bytes.Buffer, *bytes.Buffer) {
	tbl := &ktTable{rows: []core.SocketRow{
		{Protocol: core.TCP, LocalAddr: "127.0.0.1", LocalPort: 11434, State: "LISTEN", PID: 0},
	}}
	lister := core.NewLister(tbl, ktProc{}, "ding")
	out, errW := &bytes.Buffer{}, &bytes.Buffer{}
	return infoDeps{
		lister: lister,
		in:     in,
		isTTY:  isTTY,
		out:    out,
		errW:   errW,
	}, out, errW
}

func swapInfoDetails(t *testing.T, fn func([]uint16) ([]core.ProcessDetail, error)) {
	t.Helper()
	old := elevate.RunElevatedDetails
	elevate.RunElevatedDetails = fn
	t.Cleanup(func() { elevate.RunElevatedDetails = old })
}

// TestInfoRestrictedTTYElevates：交互模式询问提权后补全详情。
func TestInfoRestrictedTTYElevates(t *testing.T) {
	swapInfoDetails(t, func([]uint16) ([]core.ProcessDetail, error) {
		return []core.ProcessDetail{{
			Occupancy: core.Occupancy{Port: 11434, Protocol: core.TCP, PID: 1021, ProcessName: "ollama", User: "ollama", Addr: "127.0.0.1"},
			Exe:       "/usr/local/bin/ollama", Cmdline: "/usr/local/bin/ollama serve",
		}}, nil
	})
	in := &bytes.Buffer{}
	in.WriteString("y\n")
	d, out, errW := restrictedInfoDeps(in, true)
	code := runInfoWith(d, []string{"11434"})
	if code != 0 {
		t.Errorf("exit=%d out=%s", code, out.String())
	}
	for _, want := range []string{"PID:       1021", "ollama", "/usr/local/bin/ollama"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("elevated info missing %q:\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "PID:       0") {
		t.Errorf("resolved info must not show PID 0:\n%s", out.String())
	}
	if strings.Contains(errW.String(), "提示") {
		t.Errorf("fully resolved info must not hint sudo:\n%s", errW.String())
	}
}

// TestInfoRestrictedDeclineKeepsPartial：拒绝提权时保留已有信息并提示 sudo。
func TestInfoRestrictedDeclineKeepsPartial(t *testing.T) {
	swapInfoDetails(t, func([]uint16) ([]core.ProcessDetail, error) {
		t.Error("declined info must not elevate")
		return nil, nil
	})
	in := &bytes.Buffer{}
	in.WriteString("n\n")
	d, out, errW := restrictedInfoDeps(in, true)
	code := runInfoWith(d, []string{"11434"})
	if code != 0 {
		t.Errorf("exit=%d out=%s", code, out.String())
	}
	if !strings.Contains(out.String(), "PID:       ?") {
		t.Errorf("partial info must show ? instead of 0:\n%s", out.String())
	}
	if h := errW.String(); !strings.Contains(h, "管理员权限") || !strings.Contains(h, "portsight info 11434") {
		t.Errorf("declined info must hint how to rerun:\n%s", h)
	}
}

// TestInfoRestrictedScriptNoPrompt：脚本模式（--json）不弹提示、不提权。
func TestInfoRestrictedScriptNoPrompt(t *testing.T) {
	swapInfoDetails(t, func([]uint16) ([]core.ProcessDetail, error) {
		t.Error("script mode must not elevate")
		return nil, nil
	})
	d, out, _ := restrictedInfoDeps(nil, false)
	code := runInfoWith(d, []string{"--json", "11434"})
	if code != 0 {
		t.Errorf("exit=%d out=%s", code, out.String())
	}
	s := out.String()
	for _, key := range []string{`"pid": 0`, `"needs_elevation": true`} {
		if !strings.Contains(s, key) {
			t.Errorf("json missing %s:\n%s", key, s)
		}
	}
}

// TestInfoRestrictedScriptTextNoPrompt：脚本模式文本输出同样不弹授权框
// （2026-12-06 回归：非交互 info 曾误触 UAC），只给部分信息 + stderr 提示。
func TestInfoRestrictedScriptTextNoPrompt(t *testing.T) {
	swapInfoDetails(t, func([]uint16) ([]core.ProcessDetail, error) {
		t.Error("script mode must not elevate")
		return nil, nil
	})
	d, out, errW := restrictedInfoDeps(nil, false)
	code := runInfoWith(d, []string{"11434"})
	if code != 0 {
		t.Errorf("exit=%d out=%s", code, out.String())
	}
	if !strings.Contains(out.String(), "PID:       ?") {
		t.Errorf("partial info must keep ? identity:\n%s", out.String())
	}
	if h := errW.String(); !strings.Contains(h, "管理员权限") || !strings.Contains(h, "portsight info 11434") {
		t.Errorf("script info must hint how to rerun:\n%s", h)
	}
}

// TestInfoAdminNoPrompt：管理员视角不受限条目不再询问提权。
func TestInfoAdminNoPrompt(t *testing.T) {
	old := core.CurrentIsAdmin
	core.CurrentIsAdmin = func() bool { return true }
	t.Cleanup(func() { core.CurrentIsAdmin = old })

	tbl := &ktTable{rows: []core.SocketRow{
		{Protocol: core.TCP, LocalAddr: "127.0.0.1", LocalPort: 11434, State: "LISTEN", PID: 1021},
	}}
	lister := core.NewLister(tbl, ktProc{user: "ollama"}, "root")
	out := &bytes.Buffer{}
	d := infoDeps{lister: lister, in: strings.NewReader(""), isTTY: true, out: out, errW: &bytes.Buffer{}}
	if code := runInfoWith(d, []string{"11434"}); code != 0 {
		t.Errorf("exit=%d out=%s", code, out.String())
	}
	if !strings.Contains(out.String(), "PID:       1021") {
		t.Errorf("admin info must resolve directly:\n%s", out.String())
	}
}
