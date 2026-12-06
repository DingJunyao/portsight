//go:build windows

package core

import (
	"os/exec"
	"strconv"

	"golang.org/x/sys/windows"
)

// platformTerminator 基于 Windows 终止原语（ADR-0003）：
//   - Grace: taskkill（无 /F），向目标发送优雅终止信号；
//   - Force: 先 taskkill /F /T 连带子进程树；taskkill 偶发 128（目标恰在退出、
//     树遍历受阻）且目标仍存活时，直接 TerminateProcess 兜底，保证端口一定被释放。
type platformTerminator struct{}

func (platformTerminator) Grace(pid int32) error {
	return exec.Command("taskkill", "/PID", strconv.Itoa(int(pid))).Run()
}

func (platformTerminator) Force(pid int32) error {
	if err := exec.Command("taskkill", "/F", "/T", "/PID", strconv.Itoa(int(pid))).Run(); err == nil {
		return nil
	}
	// taskkill 失败可能是目标恰已退出（OpenProcess 会失败，交给调用方按已结束处理），
	// 也可能是树遍历受阻而目标仍存活——此时直杀目标本体。
	return terminateProcess(pid)
}

// terminateProcess 直接结束目标进程（不连带子树；树处理已由 taskkill /T 尽力而为）。
func terminateProcess(pid int32) error {
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	return windows.TerminateProcess(h, 1)
}

func (platformTerminator) Alive(pid int32) bool {
	return pidAlive(pid)
}
