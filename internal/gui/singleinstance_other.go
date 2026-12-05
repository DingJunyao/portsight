//go:build !windows

package gui

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// AcquireSingleInstance 非 Windows 平台用锁文件 + PID 活性检查实现单实例。
// 已有实例运行时返回 false（窗口聚焦交由用户自行切换）。
func AcquireSingleInstance() bool {
	path := filepath.Join(os.TempDir(), "portsight-gui.lock")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return true // 锁文件不可用时放行
	}
	data := make([]byte, 32)
	n, _ := f.ReadAt(data, 0)
	if pid, perr := strconv.Atoi(strings.TrimSpace(string(data[:n]))); perr == nil && pid > 0 {
		if p, perr := os.FindProcess(pid); perr == nil {
			if err := p.Signal(syscall.Signal(0)); err == nil {
				f.Close()
				return false // 已有实例存活
			}
		}
	}
	if err := f.Truncate(0); err == nil {
		f.Seek(0, 0)
		fmt.Fprintf(f, "%d", os.Getpid())
	}
	return true // 持有文件句柄，进程退出时由系统回收
}
