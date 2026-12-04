package core

import (
	"sort"
	"strings"
	"time"
)

// List 供前端直接使用的包级入口。
func List(filter OccupancyFilter) ([]Occupancy, error) {
	return DefaultLister.List(filter)
}

// DefaultLister 使用 gopsutil 真实平台数据。
var DefaultLister = NewLister(gopsTable{}, gopsProc{}, currentUserName())

// Lister 是占用查询内核，测试通过 NewLister 注入 fake 表与当前用户。
type Lister struct {
	table TableReader
	proc  ProcessInfo
	me    string
}

func NewLister(t TableReader, p ProcessInfo, currentUser string) *Lister {
	return &Lister{table: t, proc: p, me: currentUser}
}

// List 返回过滤后的占用条目，按端口、协议、PID 稳定排序。
func (l *Lister) List(filter OccupancyFilter) ([]Occupancy, error) {
	rows, err := l.table.Read()
	if err != nil {
		return nil, err
	}
	want := make(map[uint16]bool, len(filter.Ports))
	for _, p := range filter.Ports {
		want[p] = true
	}
	var out []Occupancy
	for _, r := range rows {
		if !scopeIncludes(filter.Scope, r) {
			continue
		}
		if len(want) > 0 && !want[r.LocalPort] {
			continue
		}
		out = append(out, l.occupy(r))
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Port != b.Port {
			return a.Port < b.Port
		}
		if a.Protocol != b.Protocol {
			return a.Protocol < b.Protocol
		}
		return a.PID < b.PID
	})
	return out, nil
}

// scopeIncludes 落实 CONTEXT.md 的占用范围语义。
func scopeIncludes(s Scope, r SocketRow) bool {
	isListen := r.Protocol == UDP || r.State == "LISTEN"
	switch s {
	case Listen:
		return isListen
	case WithConnections:
		return isListen || activeState(r.State)
	default:
		return true
	}
}

func activeState(state string) bool {
	switch state {
	case "ESTABLISHED", "SYN_SENT", "SYN_RECV", "CLOSE_WAIT":
		return true
	}
	return false
}

// VerboseRow 是 -v 宽表的一行：占用 + 路径 + 命令行。
type VerboseRow struct {
	Occupancy
	Exe     string
	Cmdline string
}

// ListVerbose 在 List 之上补充路径与命令行。
func (l *Lister) ListVerbose(filter OccupancyFilter) ([]VerboseRow, error) {
	occ, err := l.List(filter)
	if err != nil {
		return nil, err
	}
	out := make([]VerboseRow, len(occ))
	for i, o := range occ {
		vr := VerboseRow{Occupancy: o}
		if e, err := l.proc.Exe(o.PID); err == nil {
			vr.Exe = e
		}
		if c, err := l.proc.Cmdline(o.PID); err == nil {
			vr.Cmdline = c
		}
		out[i] = vr
	}
	return out, nil
}

// ProcessDetail 是 info 下钻的完整详情，按进程合并（同 PID 多监听地址并入 Addrs）。
type ProcessDetail struct {
	Occupancy
	Addrs      []string
	Exe        string
	Cmdline    string
	StartTime  time.Time
	ParentPID  int32
	ParentName string
}

// Info 返回指定端口所有占用进程的完整详情，同 PID 合并为一条。
func (l *Lister) Info(port uint16) ([]ProcessDetail, error) {
	occ, err := l.List(OccupancyFilter{Ports: []uint16{port}, Scope: Listen})
	if err != nil {
		return nil, err
	}
	out := make([]ProcessDetail, 0, len(occ))
	byPID := map[int32]int{}
	for _, o := range occ {
		if i, ok := byPID[o.PID]; ok {
			out[i].Addrs = append(out[i].Addrs, o.Addr)
			continue
		}
		d := ProcessDetail{Occupancy: o, Addrs: []string{o.Addr}}
		if e, err := l.proc.Exe(o.PID); err == nil {
			d.Exe = e
		}
		if c, err := l.proc.Cmdline(o.PID); err == nil {
			d.Cmdline = c
		}
		if ms, err := l.proc.CreateTime(o.PID); err == nil && ms > 0 {
			d.StartTime = time.UnixMilli(ms)
		}
		if pp, err := l.proc.Ppid(o.PID); err == nil && pp > 0 {
			d.ParentPID = pp
			if n, err := l.proc.Name(pp); err == nil {
				d.ParentName = n
			} else {
				d.ParentName = "?"
			}
		}
		byPID[o.PID] = len(out)
		out = append(out, d)
	}
	return out, nil
}

// occupy 补全进程信息并给出提权初判。
func (l *Lister) occupy(r SocketRow) Occupancy {
	o := Occupancy{Port: r.LocalPort, Protocol: r.Protocol, PID: r.PID, Addr: r.LocalAddr}
	name, nerr := l.proc.Name(r.PID)
	usr, uerr := l.proc.User(r.PID)
	if nerr != nil || name == "" {
		o.ProcessName = "?"
		o.NeedsElevation = true
	} else {
		o.ProcessName = name
	}
	if uerr != nil || usr == "" {
		o.User = "?"
		o.NeedsElevation = true
	} else {
		o.User = usr
		if !strings.EqualFold(lastSegment(usr), l.me) {
			o.NeedsElevation = true
		}
	}
	return o
}
