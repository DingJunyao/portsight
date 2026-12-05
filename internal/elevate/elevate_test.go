package elevate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestJobJSONRoundTrip(t *testing.T) {
	job := Job{Action: "kill", Ports: []uint16{8080, 3000}, ResultPath: `C:\tmp\r.json`}
	data, err := json.Marshal(job)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var back Job
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if back.Action != job.Action || len(back.Ports) != 2 || back.Ports[0] != 8080 || back.ResultPath != job.ResultPath {
		t.Errorf("round trip mismatch: %+v", back)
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
	ExecuteJob(jobPath)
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
	// 找不到任务文件时静默退出，不 panic、不写任何文件
	ExecuteJob(filepath.Join(t.TempDir(), "nope.json"))
}
