package gui

import (
	"testing"
	"time"

	"portsight/internal/core"
)

func sampleEntries() []core.Occupancy {
	return []core.Occupancy{
		{Port: 8080, Protocol: core.TCP, PID: 100, ProcessName: "node", User: "me", Addr: "0.0.0.0"},
		{Port: 5432, Protocol: core.TCP, PID: 200, ProcessName: "postgres", User: "SYSTEM", Addr: "127.0.0.1"},
	}
}

func TestFilterEntries(t *testing.T) {
	all := sampleEntries()
	if got := filterEntries(all, ""); len(got) != 2 {
		t.Errorf("empty query should return all, got %d", len(got))
	}
	if got := filterEntries(all, "8080"); len(got) != 1 || got[0].Port != 8080 {
		t.Errorf("port query: %+v", got)
	}
	if got := filterEntries(all, "NODE"); len(got) != 1 || got[0].ProcessName != "node" {
		t.Errorf("case-insensitive name query: %+v", got)
	}
	if got := filterEntries(all, "200"); len(got) != 1 || got[0].PID != 200 {
		t.Errorf("pid query: %+v", got)
	}
	if got := filterEntries(all, "xyz"); len(got) != 0 {
		t.Errorf("no match should be empty: %+v", got)
	}
}

func TestScopeFromIndex(t *testing.T) {
	cases := map[int]core.Scope{
		0: core.Listen,
		1: core.WithConnections,
		2: core.All,
		9: core.Listen,
	}
	for i, want := range cases {
		if got := scopeFromIndex(i); got != want {
			t.Errorf("scopeFromIndex(%d) = %v, want %v", i, got, want)
		}
	}
}

func TestIntervalFromIndex(t *testing.T) {
	cases := map[int]time.Duration{
		0: 0,
		1: 2 * time.Second,
		2: 5 * time.Second,
		3: 10 * time.Second,
		7: 0,
	}
	for i, want := range cases {
		if got := intervalFromIndex(i); got != want {
			t.Errorf("intervalFromIndex(%d) = %v, want %v", i, got, want)
		}
	}
}
