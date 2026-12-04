package core

import (
	"os/user"
	"strings"

	"github.com/shirou/gopsutil/v4/process"
)

// ProcessInfo 按 PID 查询进程信息，测试注入 fake 实现。
type ProcessInfo interface {
	Name(pid int32) (string, error)
	User(pid int32) (string, error)
	Exe(pid int32) (string, error)
	Cmdline(pid int32) (string, error)
	CreateTime(pid int32) (int64, error)
	Ppid(pid int32) (int32, error)
}

// gopsProc 基于 gopsutil 的进程信息实现。
type gopsProc struct{}

func (gopsProc) Name(pid int32) (string, error) {
	p, err := process.NewProcess(pid)
	if err != nil {
		return "", err
	}
	return p.Name()
}

func (gopsProc) User(pid int32) (string, error) {
	p, err := process.NewProcess(pid)
	if err != nil {
		return "", err
	}
	return p.Username()
}

func (gopsProc) Exe(pid int32) (string, error) {
	p, err := process.NewProcess(pid)
	if err != nil {
		return "", err
	}
	return p.Exe()
}

func (gopsProc) Cmdline(pid int32) (string, error) {
	p, err := process.NewProcess(pid)
	if err != nil {
		return "", err
	}
	return p.Cmdline()
}

func (gopsProc) CreateTime(pid int32) (int64, error) {
	p, err := process.NewProcess(pid)
	if err != nil {
		return 0, err
	}
	return p.CreateTime()
}

func (gopsProc) Ppid(pid int32) (int32, error) {
	p, err := process.NewProcess(pid)
	if err != nil {
		return 0, err
	}
	return p.Ppid()
}

func currentUserName() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		return lastSegment(u.Username)
	}
	return ""
}

func lastSegment(s string) string {
	if i := strings.LastIndexAny(s, `\/`); i >= 0 {
		return s[i+1:]
	}
	return s
}
