package elevate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"portsight/internal/core"
)

func TestJobJSONRoundTrip(t *testing.T) {
	job := Job{
		Action:     "kill",
		Ports:      []uint16{8080},
		Targets:    []JobTarget{{PID: 1021, Port: 8080}},
		ResultPath: `C:\tmp\r.json`,
	}
	data, err := json.Marshal(job)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var back Job
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if back.Action != job.Action || len(back.Ports) != 1 || back.ResultPath != job.ResultPath {
		t.Errorf("round trip mismatch: %+v", back)
	}
	if len(back.Targets) != 1 || back.Targets[0] != (JobTarget{PID: 1021, Port: 8080}) {
		t.Errorf("targets round trip mismatch: %+v", back.Targets)
	}
}

func TestExecuteJobUnknownActionWritesError(t *testing.T) {
	dir := t.TempDir()
	resultPath := filepath.Join(dir, "result.json")
	jobPath := filepath.Join(dir, "job.json")
	job := Job{Action: "bogus", ResultPath: resultPath}
	data, _ := json.Marshal(job)
	if err := os.WriteFile(jobPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ExecuteJob(jobPath, ""); err != nil {
		t.Fatalf("known-action job should write result without error: %v", err)
	}
	resultData, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatalf("result file missing: %v", err)
	}
	var res JobResult
	if err := json.Unmarshal(resultData, &res); err != nil {
		t.Fatalf("result parse: %v", err)
	}
	if !strings.Contains(res.Err, "未知任务") {
		t.Errorf("want unknown-action error, got %q", res.Err)
	}
}

func TestExecuteJobMissingJobFile(t *testing.T) {
	// 找不到任务文件且未传结果路径 argv：无处回传，返回错误供调用方打 stderr
	err := ExecuteJob(filepath.Join(t.TempDir(), "nope.json"), "")
	if err == nil || !strings.Contains(err.Error(), "读取任务失败") {
		t.Errorf("want read-job error, got %v", err)
	}
}

func TestExecuteJobUnreadableJobWritesErrorToArgvResult(t *testing.T) {
	// 树莓派「unexpected end of JSON input」的根治：任务文件读不出来时，
	// 失败原因也必须经 argv 兜底的结果路径写回，父进程不再拿到空文件
	dir := t.TempDir()
	resultPath := filepath.Join(dir, "result.json")
	if err := ExecuteJob(filepath.Join(dir, "nope.json"), resultPath); err != nil {
		t.Fatalf("error should be reported via result file, got %v", err)
	}
	resultData, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatalf("result file missing: %v", err)
	}
	var res JobResult
	if err := json.Unmarshal(resultData, &res); err != nil {
		t.Fatalf("result parse: %v", err)
	}
	if !strings.Contains(res.Err, "读取任务失败") {
		t.Errorf("want read-job error, got %q", res.Err)
	}
}

// TestValidateKillTargets：提权副本只杀「确认过的 PID 且仍占用该端口」的目标；
// 占用已变化的目标必须跳过，绝不按裸端口执行。
func TestValidateKillTargets(t *testing.T) {
	occupants := map[uint16][]core.ProcessDetail{
		11434: {
			{Occupancy: core.Occupancy{Port: 11434, PID: 1021, ProcessName: "ollama"}},
		},
		8080: {}, // 端口已无占用
	}
	targets := []JobTarget{
		{PID: 1021, Port: 11434}, // 匹配：放行
		{PID: 999, Port: 11434},  // PID 已不在该端口：跳过
		{PID: 100, Port: 8080},   // 端口占用已消失：跳过
	}
	confirmed, skipped := validateKillTargets(targets, occupants)
	want := []core.Occupancy{{PID: 1021, Port: 11434, ProcessName: "ollama"}}
	if !reflect.DeepEqual(confirmed, want) {
		t.Errorf("confirmed = %+v, want %+v", confirmed, want)
	}
	if len(skipped) != 2 {
		t.Fatalf("skipped = %+v, want 2 entries", skipped)
	}
	for _, s := range skipped {
		if !s.Skipped || s.Note == "" {
			t.Errorf("skipped entry must explain itself: %+v", s)
		}
	}
}

func TestAuthNoticePlatformWording(t *testing.T) {
	// Linux/macOS 上不得出现 UAC 字样（2026-12-06 反馈）。
	notice := AuthNotice()
	switch runtime.GOOS {
	case "windows":
		if !strings.Contains(notice, "UAC") {
			t.Errorf("windows notice should mention UAC: %q", notice)
		}
	default:
		if strings.Contains(notice, "UAC") {
			t.Errorf("%s notice must not mention UAC: %q", runtime.GOOS, notice)
		}
	}
}

func TestJobListScopeRoundTrip(t *testing.T) {
	// list 任务携带占用范围（core.Scope 值），往返后必须保留
	job := Job{Action: "list", Scope: int(2), ResultPath: `C:\tmp\r.json`}
	data, err := json.Marshal(job)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var back Job
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if back.Action != "list" || back.Scope != 2 {
		t.Errorf("list scope round trip mismatch: %+v", back)
	}
}

func TestExecuteJobListWritesOccupancies(t *testing.T) {
	// list 任务枚举宿主机真实占用（CI 冒烟同款路径）：结果文件必须
	// 落盘、可解析且不带错误；占用条数允许为 0
	dir := t.TempDir()
	resultPath := filepath.Join(dir, "result.json")
	jobPath := filepath.Join(dir, "job.json")
	job := Job{Action: "list", ResultPath: resultPath}
	data, _ := json.Marshal(job)
	if err := os.WriteFile(jobPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ExecuteJob(jobPath, ""); err != nil {
		t.Fatalf("list job should write result without error: %v", err)
	}
	resultData, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatalf("result file missing: %v", err)
	}
	var res JobResult
	if err := json.Unmarshal(resultData, &res); err != nil {
		t.Fatalf("result parse: %v", err)
	}
	if res.Err != "" {
		t.Errorf("unexpected error: %q", res.Err)
	}
}
