//go:build !windows

package core

import "syscall"

// platformTerminator 基于 POSIX 信号（ADR-0003）。
type platformTerminator struct{}

func (platformTerminator) Grace(pid int32) error {
	return syscall.Kill(int(pid), syscall.SIGTERM)
}

func (platformTerminator) Force(pid int32) error {
	return syscall.Kill(int(pid), syscall.SIGKILL)
}

func (platformTerminator) Alive(pid int32) bool {
	return pidAlive(pid)
}
