//go:build !windows

package elevate

import "testing"

func TestPolkitAgentHint(t *testing.T) {
	// 树莓派真机原始报错：桌面无 polkit 认证代理，文字代理又无控制终端
	raw := "error creating textual authentication agent: " +
		"error opening current controlling terminal for the process(`/dev/tty'): " +
		"no such devices or address"
	if got := polkitAgentHint(raw); got == "" {
		t.Error("pkexec missing-agent failure should map to an actionable hint")
	}
	// 关键词命中路径各自独立可命中（大小写已在调用方统一转小写）
	for _, msg := range []string{
		"textual authentication agent",
		"error opening current controlling terminal",
		"/dev/tty: no such devices or address",
	} {
		if got := polkitAgentHint(msg); got == "" {
			t.Errorf("hint missing for marker %q", msg)
		}
	}
	// 非该类失败不翻译：取消/随机错误返回空串，交回原有错误处理
	for _, msg := range []string{"request dismissed", "cancelled by user", "some other failure"} {
		if got := polkitAgentHint(msg); got != "" {
			t.Errorf("hint should be empty for %q, got %q", msg, got)
		}
	}
}

func TestSudoProbeInjectable(t *testing.T) {
	// Linux 提权链依赖 sudoProbe 的注入点；默认实现必须存在（探测本机 sudo，
	// 结果随环境不同，不在此断言真值）
	if sudoProbe == nil {
		t.Fatal("sudoProbe must default to a real probe")
	}
	orig := sudoProbe
	sudoProbe = func() bool { return true }
	defer func() { sudoProbe = orig }()
	if !sudoProbe() {
		t.Error("injected probe should be honoured")
	}
}
