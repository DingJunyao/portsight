package core

import (
	"errors"
	"fmt"
	"os"
	"time"

	"portsight/internal/i18n"
)

// TerminatorImpl 隔离平台终止手段，测试注入 fake。
type TerminatorImpl interface {
	Grace(pid int32) error
	Force(pid int32) error
	Alive(pid int32) bool
}

const (
	defaultGraceTimeout = 3 * time.Second
	defaultForceTimeout = 2 * time.Second
	killPollInterval    = 100 * time.Millisecond
)

type TerminateOptions struct {
	// Confirm 由前端注入；返回 false 则全部跳过，不触碰任何进程。nil = 直接执行。
	Confirm func(targets []Occupancy) bool
	// GraceTimeout 优雅退出的等待上限，0 = 默认 3 秒。
	GraceTimeout time.Duration
	// ForceTimeout 强杀后的存活复查上限，0 = 默认 2 秒。
	ForceTimeout time.Duration
	// DryRun 只预览将要终止的目标，不发送任何信号（故事 9）。
	DryRun bool
}

type TerminateResult struct {
	PID         int32
	ProcessName string
	Port        uint16
	Skipped     bool
	Killed      bool
	Graceful    bool
	Refused     bool
	Note        string
	Err         error
}

type PortRecheck struct {
	Port     uint16
	Released bool
}

type TerminateReport struct {
	Results []TerminateResult
	Recheck []PortRecheck
	DryRun  bool
}

// Terminator 是终止内核。
type Terminator struct {
	killer TerminatorImpl
	lister *Lister
	self   int32
}

func NewTerminator(k TerminatorImpl, l *Lister) *Terminator {
	return &Terminator{killer: k, lister: l, self: int32(os.Getpid())}
}

// NewTerminatorSelf 供测试注入自身 PID（故事 10 的拒杀判定）。
func NewTerminatorSelf(k TerminatorImpl, l *Lister, self int32) *Terminator {
	return &Terminator{killer: k, lister: l, self: self}
}

// DefaultTerminator 使用平台真实实现。
var DefaultTerminator = NewTerminator(platformTerminator{}, DefaultLister)

// Terminate 按 PID 去重后逐个终止，并复查端口释放情况（ADR-0003：先优雅后强杀）。
func (t *Terminator) Terminate(targets []Occupancy, opts TerminateOptions) TerminateReport {
	if opts.GraceTimeout <= 0 {
		opts.GraceTimeout = defaultGraceTimeout
	}
	if opts.ForceTimeout <= 0 {
		opts.ForceTimeout = defaultForceTimeout
	}
	var rep TerminateReport
	if opts.DryRun {
		rep.DryRun = true
		seen := map[int32]bool{}
		for _, tg := range targets {
			if seen[tg.PID] {
				continue
			}
			seen[tg.PID] = true
			rep.Results = append(rep.Results, TerminateResult{
				PID: tg.PID, ProcessName: tg.ProcessName, Port: tg.Port,
			})
		}
		return rep
	}
	if opts.Confirm != nil && !opts.Confirm(targets) {
		skipSeen := map[int32]bool{}
		for _, tg := range targets {
			if skipSeen[tg.PID] {
				continue
			}
			skipSeen[tg.PID] = true
			rep.Results = append(rep.Results, TerminateResult{
				PID: tg.PID, ProcessName: tg.ProcessName, Port: tg.Port, Skipped: true,
			})
		}
		return rep
	}
	seen := map[int32]bool{}
	portSeen := map[uint16]bool{}
	var involved []uint16
	for _, tg := range targets {
		if !portSeen[tg.Port] {
			portSeen[tg.Port] = true
			involved = append(involved, tg.Port)
		}
		if seen[tg.PID] {
			continue
		}
		seen[tg.PID] = true
		rep.Results = append(rep.Results, t.killOne(tg, opts))
	}
	rep.Recheck = t.recheck(involved)
	return rep
}

// RefuseReason 系统级拒杀规则（内核硬拒绝，前端与提权决策共用）；空串表示可操作。
func RefuseReason(pid int32) string {
	// PID <= 1（init/idle）与 PID 4（Windows System / Linux 内核线程）都属系统进程。
	if pid <= 1 || pid == 4 {
		return i18n.T("拒绝: 系统进程不可结束（PID %d）", pid)
	}
	return ""
}

func (t *Terminator) killOne(tg Occupancy, opts TerminateOptions) TerminateResult {
	res := TerminateResult{PID: tg.PID, ProcessName: tg.ProcessName, Port: tg.Port}
	// 内核级硬拒绝（故事 10），前端无法绕过。
	if reason := RefuseReason(tg.PID); reason != "" {
		res.Refused = true
		res.Err = errors.New(reason)
		return res
	}
	if tg.PID == t.self {
		res.Refused = true
		res.Err = errors.New(i18n.T("拒绝: 不能结束 portsight 自身进程"))
		return res
	}
	if !t.killer.Alive(tg.PID) {
		res.Killed = true
		res.Graceful = true
		res.Note = i18n.T("进程已自行退出")
		return res
	}
	if err := t.killer.Grace(tg.PID); err == nil {
		if waitDie(t.killer, tg.PID, opts.GraceTimeout) {
			res.Killed = true
			res.Graceful = true
			return res
		}
	}
	if err := t.killer.Force(tg.PID); err != nil {
		// 强杀信号与进程自行退出存在竞态（优雅信号可能刚好生效）：
		// 报错时复查一次存活，进程已消失按已结束报告，不误报失败。
		if !t.killer.Alive(tg.PID) {
			res.Killed = true
			res.Graceful = true
			res.Note = i18n.T("进程在终止过程中退出")
			return res
		}
		res.Err = err
		return res
	}
	if waitDie(t.killer, tg.PID, opts.ForceTimeout) {
		res.Killed = true
		return res
	}
	res.Err = errors.New(i18n.T("强杀后进程仍存活"))
	return res
}

func waitDie(k TerminatorImpl, pid int32, timeout time.Duration) bool {
	interval := killPollInterval
	if quarter := timeout / 4; interval > quarter {
		interval = quarter
	}
	if interval <= 0 {
		interval = time.Millisecond
	}
	deadline := time.Now().Add(timeout)
	for {
		if !k.Alive(pid) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(interval)
	}
}

func (t *Terminator) recheck(ports []uint16) []PortRecheck {
	out := make([]PortRecheck, 0, len(ports))
	if len(ports) == 0 {
		return out
	}
	occ, err := t.lister.List(OccupancyFilter{Ports: ports, Scope: Listen})
	occupied := map[uint16]bool{}
	if err == nil {
		for _, o := range occ {
			occupied[o.Port] = true
		}
	}
	for _, p := range ports {
		out = append(out, PortRecheck{Port: p, Released: err == nil && !occupied[p]})
	}
	return out
}

// ReportLines 把终止报告渲染成用户可读的行（CLI 与 GUI 共用）。
func ReportLines(rep TerminateReport) []string {
	var out []string
	for _, r := range rep.Results {
		switch {
		case r.Skipped:
			out = append(out, i18n.T("已跳过 PID %d (%s)", r.PID, r.ProcessName))
		case r.Refused:
			out = append(out, fmt.Sprintf("PID %d (%s) %v", r.PID, r.ProcessName, r.Err))
		case r.Err != nil:
			out = append(out, i18n.T("PID %d (%s) 失败: %v", r.PID, r.ProcessName, r.Err))
		case r.Killed:
			mode := i18n.T("强杀")
			if r.Graceful {
				mode = i18n.T("优雅")
			}
			note := ""
			if r.Note != "" {
				note = i18n.T("（%s）", r.Note)
			}
			out = append(out, i18n.T("PID %d (%s) 已结束 [%s]%s", r.PID, r.ProcessName, mode, note))
		}
	}
	for _, rc := range rep.Recheck {
		if rc.Released {
			out = append(out, i18n.T("端口 %d 已释放", rc.Port))
		} else {
			out = append(out, i18n.T("端口 %d 仍被占用", rc.Port))
		}
	}
	return out
}
