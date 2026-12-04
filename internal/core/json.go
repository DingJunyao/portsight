package core

import (
	"encoding/json"
	"time"
)

const timeLayout = "2006-01-02 15:04:05"

// FormatTime 统一详情时间的显示格式，零值显示 -。
func FormatTime(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.Format(timeLayout)
}

type OccupancyJSON struct {
	Port           uint16   `json:"port"`
	Protocol       Protocol `json:"protocol"`
	PID            int32    `json:"pid"`
	ProcessName    string   `json:"process_name"`
	User           string   `json:"user"`
	Addr           string   `json:"addr"`
	NeedsElevation bool     `json:"needs_elevation"`
}

func occupancyJSON(o Occupancy) OccupancyJSON {
	return OccupancyJSON{
		Port:           o.Port,
		Protocol:       o.Protocol,
		PID:            o.PID,
		ProcessName:    o.ProcessName,
		User:           o.User,
		Addr:           o.Addr,
		NeedsElevation: o.NeedsElevation,
	}
}

// OccupanciesJSON 输出 list --json，字段结构冻结。
func OccupanciesJSON(list []Occupancy) []byte {
	out := make([]OccupancyJSON, len(list))
	for i, o := range list {
		out[i] = occupancyJSON(o)
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	return b
}

type VerboseJSON struct {
	OccupancyJSON
	Exe     string `json:"exe"`
	Cmdline string `json:"cmdline"`
}

// VerboseRowsJSON 输出 list -v --json。
func VerboseRowsJSON(rows []VerboseRow) []byte {
	out := make([]VerboseJSON, len(rows))
	for i, r := range rows {
		out[i] = VerboseJSON{OccupancyJSON: occupancyJSON(r.Occupancy), Exe: r.Exe, Cmdline: r.Cmdline}
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	return b
}

type DetailJSON struct {
	Port           uint16   `json:"port"`
	Protocol       Protocol `json:"protocol"`
	PID            int32    `json:"pid"`
	ProcessName    string   `json:"process_name"`
	User           string   `json:"user"`
	Addrs          []string `json:"addrs"`
	NeedsElevation bool     `json:"needs_elevation"`
	Exe            string   `json:"exe"`
	Cmdline        string   `json:"cmdline"`
	StartTime      string   `json:"start_time"`
	ParentPID      int32    `json:"parent_pid"`
	ParentName     string   `json:"parent_name"`
}

// DetailsJSON 输出 info --json，按进程合并。
func DetailsJSON(details []ProcessDetail) []byte {
	out := make([]DetailJSON, len(details))
	for i, d := range details {
		out[i] = DetailJSON{
			Port:           d.Port,
			Protocol:       d.Protocol,
			PID:            d.PID,
			ProcessName:    d.ProcessName,
			User:           d.User,
			Addrs:          d.Addrs,
			NeedsElevation: d.NeedsElevation,
			Exe:            d.Exe,
			Cmdline:        d.Cmdline,
			StartTime:      FormatTime(d.StartTime),
			ParentPID:      d.ParentPID,
			ParentName:     d.ParentName,
		}
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	return b
}
