//go:build windows

package gui

import (
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	guiMutexName       = "portsight-gui-single-instance"
	errorAlreadyExists = syscall.Errno(183)
	titlePrefix        = "portsight"
	swRestore          = 9
)

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	procEnumWindows         = user32.NewProc("EnumWindows")
	procGetWindowTextW      = user32.NewProc("GetWindowTextW")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procShowWindow          = user32.NewProc("ShowWindow")
	procIsIconic            = user32.NewProc("IsIconic")
)

// AcquireSingleInstance 保证只有一个 GUI 实例（命名互斥量）。
// 重复启动时激活已有窗口（还原+前置）并返回 false。
func AcquireSingleInstance() bool {
	kernel32 := windows.NewLazySystemDLL("kernel32.dll")
	createMutex := kernel32.NewProc("CreateMutexW")
	namePtr, err := windows.UTF16PtrFromString(guiMutexName)
	if err != nil {
		return true
	}
	h, _, callErr := createMutex.Call(0, 0, uintptr(unsafe.Pointer(namePtr)))
	if h == 0 {
		return true // 创建失败宁可放行，不打不开
	}
	if callErr != nil && syscall.Errno(callErr.(syscall.Errno)) == errorAlreadyExists {
		windows.CloseHandle(windows.Handle(h))
		focusExistingWindow()
		return false
	}
	return true
}

// focusExistingWindow 枚举顶层窗口，按标题前缀找到 portsight 主窗口并前置。
func focusExistingWindow() {
	cb := syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		buf := make([]uint16, 64)
		n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if n > 0 && strings.HasPrefix(windows.UTF16ToString(buf[:n]), titlePrefix) {
			if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
				procShowWindow.Call(hwnd, swRestore)
			}
			procSetForegroundWindow.Call(hwnd)
			return 0
		}
		return 1
	})
	procEnumWindows.Call(cb, 0)
}
