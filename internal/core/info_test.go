package core

import (
	"errors"
	"strings"
	"testing"
	"time"
)

var errLookup = errors.New("lookup failed")

var verboseProc = fakeProcAll{
	names:    map[int32]string{100: "node", 4: "System", 7: "svchost"},
	users:    map[int32]string{100: "me", 4: "SYSTEM", 7: "SYSTEM"},
	exes:     map[int32]string{100: `C:\node.exe`, 4: "", 7: `C:\svchost.exe`},
	cmdlines: map[int32]string{100: "node server.js --port 8080", 4: "", 7: "svchost -k netsvcs"},
	createMs: map[int32]int64{100: 1764800000000, 4: 1760000000000, 7: 1760000000000},
	ppids:    map[int32]int32{100: 42, 7: 4},
}

// fakeProcAll 实现扩展后的 ProcessInfo 全接口。
type fakeProcAll struct {
	names    map[int32]string
	users    map[int32]string
	exes     map[int32]string
	cmdlines map[int32]string
	createMs map[int32]int64
	ppids    map[int32]int32
}

func (f fakeProcAll) Name(pid int32) (string, error) {
	n, ok := f.names[pid]
	if !ok {
		return "", errLookup
	}
	return n, nil
}

func (f fakeProcAll) User(pid int32) (string, error) {
	u, ok := f.users[pid]
	if !ok {
		return "", errLookup
	}
	return u, nil
}

func (f fakeProcAll) Exe(pid int32) (string, error) {
	e, ok := f.exes[pid]
	if !ok {
		return "", errLookup
	}
	return e, nil
}

func (f fakeProcAll) Cmdline(pid int32) (string, error) {
	c, ok := f.cmdlines[pid]
	if !ok {
		return "", errLookup
	}
	return c, nil
}

func (f fakeProcAll) CreateTime(pid int32) (int64, error) {
	ms, ok := f.createMs[pid]
	if !ok {
		return 0, errLookup
	}
	return ms, nil
}

func (f fakeProcAll) Ppid(pid int32) (int32, error) {
	pp, ok := f.ppids[pid]
	if !ok {
		return 0, errLookup
	}
	return pp, nil
}

func TestListVerbose(t *testing.T) {
	l := NewLister(
		fakeTable{rows: []fakeRow{{TCP, "0.0.0.0", 8080, "LISTEN", 100}}},
		verboseProc, "me",
	)
	rows, err := l.ListVerbose(OccupancyFilter{Scope: Listen})
	if err != nil {
		t.Fatalf("ListVerbose: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("got %d rows", len(rows))
	}
	r := rows[0]
	if r.Exe != `C:\node.exe` || r.Cmdline != "node server.js --port 8080" {
		t.Errorf("verbose fields wrong: %+v", r)
	}
	if r.ProcessName != "node" {
		t.Errorf("embedded Occupancy lost: %+v", r.Occupancy)
	}
}

func TestInfoDetail(t *testing.T) {
	l := NewLister(
		fakeTable{rows: []fakeRow{
			{TCP, "0.0.0.0", 8080, "LISTEN", 100},
			{TCP, "0.0.0.0", 3000, "LISTEN", 4},
		}},
		verboseProc, "me",
	)
	details, err := l.Info(8080)
	if err != nil {
		t.Fatalf("Info: %v", err)
	}
	if len(details) != 1 {
		t.Fatalf("got %d details, want 1", len(details))
	}
	d := details[0]
	if d.Exe != `C:\node.exe` {
		t.Errorf("exe: %q", d.Exe)
	}
	if want := time.UnixMilli(1764800000000); !d.StartTime.Equal(want) {
		t.Errorf("start time: %v, want %v", d.StartTime, want)
	}
	if d.ParentPID != 42 || d.ParentName != "?" {
		t.Errorf("parent: pid=%d name=%q, want 42 (ppid 42 not in table => ?)", d.ParentPID, d.ParentName)
	}

	// 系统进程：PID 4，路径与命令行不可得，父进程无。
	sys, err := l.Info(3000)
	if err != nil {
		t.Fatalf("Info(3000): %v", err)
	}
	if len(sys) != 1 || sys[0].Exe != "" || sys[0].Cmdline != "" {
		t.Errorf("system detail: %+v", sys)
	}
}

func TestInfoGroupsByPID(t *testing.T) {
	l := NewLister(
		fakeTable{rows: []fakeRow{
			{TCP, "0.0.0.0", 8080, "LISTEN", 100},
			{TCP, "::", 8080, "LISTEN", 100},
		}},
		verboseProc, "me",
	)
	details, err := l.Info(8080)
	if err != nil {
		t.Fatalf("Info: %v", err)
	}
	if len(details) != 1 {
		t.Fatalf("same PID must merge to one detail, got %d", len(details))
	}
	d := details[0]
	if len(d.Addrs) != 2 || d.Addrs[0] != "0.0.0.0" || d.Addrs[1] != "::" {
		t.Errorf("addrs merged wrong: %v", d.Addrs)
	}
	if d.Exe != `C:\node.exe` {
		t.Errorf("detail fields must come from single fetch: %q", d.Exe)
	}
}

func TestInfoJSONFields(t *testing.T) {
	l := NewLister(
		fakeTable{rows: []fakeRow{{TCP, "0.0.0.0", 8080, "LISTEN", 100}}},
		verboseProc, "me",
	)
	details, _ := l.Info(8080)
	s := string(DetailsJSON(details))
	for _, key := range []string{`"port"`, `"process_name"`, `"needs_elevation"`, `"addrs"`, `"exe"`, `"cmdline"`, `"start_time"`, `"parent_pid"`, `"parent_name"`} {
		if !strings.Contains(s, key) {
			t.Errorf("detail JSON missing %s:\n%s", key, s)
		}
	}
	verb, _ := l.ListVerbose(OccupancyFilter{Scope: Listen})
	sv := string(VerboseRowsJSON(verb))
	for _, key := range []string{`"port"`, `"exe"`, `"cmdline"`} {
		if !strings.Contains(sv, key) {
			t.Errorf("verbose JSON missing %s:\n%s", key, sv)
		}
	}
}
