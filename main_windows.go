//go:build windows

package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// fixConsole：GUI 子系统构建（-ldflags "-H windowsgui"）下，从 PowerShell/cmd
// 直接运行 CLI 子命令时进程没有标准输出/错误句柄；附着父控制台并重绑。
// mintty（管道）与重定向（> file）场景句柄已有效，不做任何改动。
func fixConsole() {
	out, err1 := windows.GetStdHandle(windows.STD_OUTPUT_HANDLE)
	errF, err2 := windows.GetStdHandle(windows.STD_ERROR_HANDLE)
	hasOut := err1 == nil && out != windows.InvalidHandle && out != 0
	hasErr := err2 == nil && errF != windows.InvalidHandle && errF != 0
	if hasOut && hasErr {
		return
	}
	kernel32 := windows.NewLazySystemDLL("kernel32.dll")
	attach := kernel32.NewProc("AttachConsole")
	const attachParentProcess = ^uintptr(0) // ATTACH_PARENT_PROCESS = (DWORD)-1
	if r, _, _ := attach.Call(attachParentProcess); r == 0 {
		return
	}
	rebind := func(std uint32, f **os.File) {
		if h, err := windows.GetStdHandle(std); err == nil && h != windows.InvalidHandle && h != 0 {
			*f = os.NewFile(uintptr(h), "conout$")
		}
	}
	if !hasOut {
		rebind(windows.STD_OUTPUT_HANDLE, &os.Stdout)
	}
	if !hasErr {
		rebind(windows.STD_ERROR_HANDLE, &os.Stderr)
	}
}
