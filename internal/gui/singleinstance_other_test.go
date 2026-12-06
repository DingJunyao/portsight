//go:build !windows

package gui

import "testing"

// TestProcZombie /proc/<pid>/stat 的僵尸识别：comm 可含空格与括号，
// state 取最后一个 ')' 之后的下一个字段。
func TestProcZombie(t *testing.T) {
	zombie := []byte(" 7740 (portsight) Z 1 ding 0 0 0 0 0")
	if !procZombie(zombie) {
		t.Error("Z state should be recognized as zombie")
	}
	alive := []byte(" 7740 (a b c) S 1 ding 0 0 0 0 0")
	if procZombie(alive) {
		t.Error("S state should not be zombie")
	}
	// 解析不出 state（截断/畸形）按非僵尸处理：宁可多等重试，不误杀活实例
	if procZombie([]byte("7740 (portsight")) {
		t.Error("malformed stat should not be reported as zombie")
	}
}
