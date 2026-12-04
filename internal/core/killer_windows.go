//go:build windows

package core

import (
	"os/exec"
	"strconv"
)

// platformTerminator 基于 taskkill：Grace 发 WM_CLOSE（对无窗口的的控制台进程会失败，
// 随即走 Force 强杀），Force 带 /T 连带子进程树（ADR-0003）。
type platformTerminator struct{}

func (platformTerminator) Grace(pid int32) error {
	return exec.Command("taskkill", "/PID", strconv.Itoa(int(pid))).Run()
}

func (platformTerminator) Force(pid int32) error {
	return exec.Command("taskkill", "/F", "/T", "/PID", strconv.Itoa(int(pid))).Run()
}

func (platformTerminator) Alive(pid int32) bool {
	return pidAlive(pid)
}
