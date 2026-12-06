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

// InfoMulti 一次下钻多个端口，按传入顺序合并详情。
// 提权副本用一次授权完成多端口查询，避免逐端口弹授权框。
func (l *Lister) InfoMulti(ports []uint16) ([]ProcessDetail, error) {
	out := make([]ProcessDetail, 0, len(ports))
	for _, p := range ports {
		d, err := l.Info(p)
		if err != nil {
			return nil, err
		}
		out = append(out, d...)
	}
	return out, nil
}

// occupy 补全进程信息并给出提权初判。
// 「需提权」的含义是"当前权限认不出或动不了这个进程"：
//   - PID 无从得知（Linux 普通用户扫不出他人进程的 inode 归属）→ 必须提权识别；
//   - 进程名/用户读不到 → 必须提权；
//   - 属主不是自己 → 仅在当前进程没有管理员权限时才需提权
//     （root/提升后的 portsight 可以直接操作其他用户的进程）。
func (l *Lister) occupy(r SocketRow) Occupancy {
	o := Occupancy{Port: r.LocalPort, Protocol: r.Protocol, PID: r.PID, Addr: r.LocalAddr}
	if r.PID <= 0 {
		// 套接字表拿不到属主 PID：标记需提权，身份留给提权后的 info/kill 补全；
		// 管理员视角豁免（已提权仍拿不到时再提权也无济于事）
		o.PID = 0
		o.ProcessName = "?"
		o.User = "?"
		if !CurrentIsAdmin() {
			o.NeedsElevation = true
		}
		return o
	}
	name, nerr := l.proc.Name(r.PID)
	usr, uerr := l.proc.User(r.PID)
	// 管理员视角豁免读取失败类标记：已提权仍读不出来时再提权也无济于事，
	// 标记只会造成「重启后还要提权」的死循环（真机 Windows 反馈）
	blocked := CurrentIsAdmin()
	if nerr != nil || name == "" {
		o.ProcessName = "?"
		if !blocked {
			o.NeedsElevation = true
		}
	} else {
		o.ProcessName = name
	}
	if uerr != nil || usr == "" {
		o.User = "?"
		if !blocked {
			o.NeedsElevation = true
		}
	} else {
		o.User = usr
		if !blocked && !strings.EqualFold(lastSegment(usr), l.me) {
			o.NeedsElevation = true
		}
	}
	return o
}
