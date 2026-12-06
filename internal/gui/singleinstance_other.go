//go:build !windows

package gui

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

// AcquireSingleInstance 非 Windows 平台用锁文件 + PID 活性检查实现单实例。
// 已有实例运行时返回 false（窗口聚焦交由用户自行切换）。
func AcquireSingleInstance() bool {
	return tryAcquireSingleInstance()
}

// tryAcquireSingleInstance 只尝试获取锁文件，不做额外处理：
// 提权重启出来的新实例等待旧实例退出时使用。
// root 提权重启接管旧用户的锁文件时会恢复其属主，保证后续普通实例仍能获取。
func tryAcquireSingleInstance() bool {
	path := filepath.Join(os.TempDir(), "portsight-gui.lock")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return true // 锁文件不可用时放行
	}
	data := make([]byte, 32)
	n, _ := f.ReadAt(data, 0)
	if pid, perr := strconv.Atoi(strings.TrimSpace(string(data[:n]))); perr == nil && pid > 0 {
		if instanceAlive(pid) {
			// 声明接管者身份：提权重启的旧实例轮询到锁 pid 变化即让位退出
			if err := f.Truncate(0); err == nil {
				f.Seek(0, 0)
				fmt.Fprintf(f, "%d", os.Getpid())
			}
			f.Close()
			return false // 已有实例存活
		}
		// 已退出（含僵尸）：接管锁文件
	}
	info, serr := f.Stat()
	if err := f.Truncate(0); err == nil {
		f.Seek(0, 0)
		fmt.Fprintf(f, "%d", os.Getpid())
		// root 接管旧用户锁文件：恢复原属主（提权重启场景）
		if serr == nil && os.Getuid() == 0 {
			if st, ok := info.Sys().(*syscall.Stat_t); ok {
				_ = f.Chown(int(st.Uid), int(st.Gid))
			}
		}
	}
	return true // 持有文件句柄，进程退出时由系统回收
}

// lockHolderPid 读取锁文件中记录的持有者 pid；无锁文件/无 pid 返回 0。
// 提权重启的旧实例轮询此值：变成新实例的 pid 即接管者就绪，旧实例让位。
func lockHolderPid() int {
	data, err := os.ReadFile(filepath.Join(os.TempDir(), "portsight-gui.lock"))
	if err != nil {
		return 0
	}
	pid, perr := strconv.Atoi(strings.TrimSpace(string(data)))
	if perr != nil {
		return 0
	}
	return pid
}

// instanceAlive 报告进程是否仍然存活。Linux 走 /proc 区分僵尸态：
// 已退出但未被父进程收尸的僵尸对 Signal(0) 依然成功，不能算存活，
// 否则提权重启的新实例会误判旧实例还在而放弃获取锁（真机树莓派踩坑）。
func instanceAlive(pid int) bool {
	if runtime.GOOS == "linux" {
		data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
		if err != nil {
			return false // /proc 无此进程：已退出
		}
		return !procZombie(data)
	}
	p, perr := os.FindProcess(pid)
	if perr != nil {
		return false
	}
	return p.Signal(syscall.Signal(0)) == nil
}

// procZombie 判断 /proc/<pid>/stat 的 state 字段是否为 Z（已退出未收尸）。
// comm 字段可含空格与括号，state 在最后一个 ')' 之后的下一个字段；
// 解析不出时按「非僵尸」处理（宁可多等一次重试，不误杀活实例）。
func procZombie(stat []byte) bool {
	i := bytes.LastIndexByte(stat, ')')
	if i < 0 || i+2 >= len(stat) {
		return false
	}
	return stat[i+2] == 'Z'
}
