// Package elevate 提供遇障提权：以管理员身份拉起自身副本执行任务，
// 结果经临时文件回传原进程（ADR-0002：遇障才提权，故事 11/12）。
package elevate

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"portsight/internal/core"
)

// Job 提权子进程执行的任务。
type Job struct {
	Action     string   `json:"action"`     // kill | details
	Ports      []uint16 `json:"ports"`      // 目标端口（details 取第一个）
	ResultPath string   `json:"resultPath"` // 结果 JSON 写入路径
}

// JobResult 任务结果，写入 ResultPath 供原进程回读。
type JobResult struct {
	Report  *core.TerminateReport `json:"report,omitempty"`
	Details []core.ProcessDetail  `json:"details,omitempty"`
	Err     string                `json:"err,omitempty"`
}

// 平台实现注入点：windows.go / other.go 在构建期分别赋值。
var (
	RunElevatedKill    = func(ports []uint16) (core.TerminateReport, error) { return core.TerminateReport{}, errNotImplemented }
	RunElevatedDetails = func(port uint16) ([]core.ProcessDetail, error) { return nil, errNotImplemented }
)

var errNotImplemented = errors.New("当前平台提权暂未实现")

// ExecuteJob 提权子进程入口：读取任务、执行、写出结果文件。
// 任何路径（含 panic）都会写出结果，原进程据此回传展示；调用方随后退出即可。
func ExecuteJob(jobPath string) {
	job, err := readJob(jobPath)
	if err != nil {
		return // 连 ResultPath 都读不到，无处回传，静默退出
	}
	result := JobResult{}
	defer func() {
		if r := recover(); r != nil {
			result.Err = fmt.Sprintf("提权进程异常: %v", r)
		}
		_ = writeJSON(job.ResultPath, result)
	}()
	switch job.Action {
	case "kill":
		occ, err := core.List(core.OccupancyFilter{Ports: job.Ports, Scope: core.Listen})
		if err != nil {
			result.Err = "枚举占用失败: " + err.Error()
			return
		}
		rep := core.DefaultTerminator.Terminate(occ, core.TerminateOptions{})
		result.Report = &rep
	case "details":
		if len(job.Ports) == 0 {
			result.Err = "缺少端口参数"
			return
		}
		d, err := core.DefaultLister.Info(job.Ports[0])
		if err != nil {
			result.Err = "读取详情失败: " + err.Error()
			return
		}
		result.Details = d
	default:
		result.Err = "未知任务: " + job.Action
	}
}

func readJob(path string) (Job, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Job{}, err
	}
	var job Job
	if err := json.Unmarshal(data, &job); err != nil {
		return Job{}, err
	}
	if job.ResultPath == "" {
		return Job{}, errors.New("任务缺少结果路径")
	}
	return job, nil
}

func writeJSON(path string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}
