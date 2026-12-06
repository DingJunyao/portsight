// Package elevate 提供遇障提权：以管理员身份拉起自身副本执行任务，
// 结果经临时文件回传原进程（ADR-0002：遇障才提权，故事 11/12）。
//
// 安全规则（2026-12-06 需求变更）：kill 永远不按「裸端口」执行。
// 原进程必须把用户确认过的具体进程（PID + 端口）写进任务，提升副本只结束
// 「该 PID 此刻仍占用该端口」的目标，端口占用已变化或进程已退出的一律跳过，
// 防止确认与执行之间 PID 复用/换主导致杀错进程。
package elevate

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime"

	"portsight/internal/core"
)

// JobTarget 用户确认过的终止目标：进程身份（PID）+ 它占用的端口。
type JobTarget struct {
	PID  int32  `json:"pid"`
	Port uint16 `json:"port"`
}

// Job 提权子进程执行的任务。
type Job struct {
	Action     string      `json:"action"`          // kill | details | list
	Ports      []uint16    `json:"ports"`           // details 要下钻的端口
	Targets    []JobTarget `json:"targets"`         // kill 的已确认目标（PID + 端口）
	Scope      int         `json:"scope,omitempty"` // list 任务的占用范围（core.Scope 值）
	ResultPath string      `json:"resultPath"`      // 结果 JSON 写入路径
}

// JobResult 任务结果，写入 ResultPath 供原进程回读。
type JobResult struct {
	Report      *core.TerminateReport `json:"report,omitempty"`
	Details     []core.ProcessDetail  `json:"details,omitempty"`
	Occupancies []core.Occupancy      `json:"occupancies,omitempty"` // list 任务的完整占用列表
	Err         string                `json:"err,omitempty"`
}

// 平台实现注入点：windows.go / elevate_unix.go 在构建期分别赋值。
var (
	RunElevatedKill = func(targets []core.Occupancy) (core.TerminateReport, error) {
		return core.TerminateReport{}, errNotImplemented
	}
	RunElevatedDetails = func(ports []uint16) ([]core.ProcessDetail, error) { return nil, errNotImplemented }
	RunElevatedList    = func(scope core.Scope) ([]core.Occupancy, error) { return nil, errNotImplemented }
)

var errNotImplemented = errors.New("当前平台提权暂未实现")

// AuthNotice 各平台提权确认提示（CLI 与 GUI 共用文案）。
// 只有 Windows 叫 UAC；Linux 是 pkexec/sudo，macOS 是系统密码授权框。
func AuthNotice() string {
	switch runtime.GOOS {
	case "windows":
		return "此操作需要管理员权限，确认后将弹出 UAC 授权框。"
	case "darwin":
		return "此操作需要管理员权限，确认后将弹出系统密码授权框。"
	default:
		return "此操作需要管理员权限，确认后将弹出系统授权框（pkexec）；纯终端环境改用 sudo。"
	}
}

// SudoHint 提权失败/不可用时的可执行兜底建议。
func SudoHint() string {
	if runtime.GOOS == "windows" {
		return "提示: 请以管理员身份重新运行 portsight 后重试"
	}
	return "提示: 可用 `sudo portsight <子命令> <端口>` 直接重试"
}

// RunAsHint 建议以管理员权限重跑具体命令的提示文案（Windows 讲管理员身份，Unix 讲 sudo）。
func RunAsHint(command string) string {
	if runtime.GOOS == "windows" {
		return fmt.Sprintf("提示: 完整信息需要管理员权限，请以管理员身份运行 `%s` 获取", command)
	}
	return fmt.Sprintf("提示: 完整信息需要管理员权限，可运行 `sudo %s` 获取", command)
}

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
		result.Report = executeKillJob(job.Targets)
	case "details":
		if len(job.Ports) == 0 {
			result.Err = "缺少端口参数"
			return
		}
		d, err := core.DefaultLister.InfoMulti(job.Ports)
		if err != nil {
			result.Err = "读取详情失败: " + err.Error()
			return
		}
		result.Details = d
	case "list":
		// 提升后的进程权限更高，进程名/用户能读全，列表即完整信息
		occ, err := core.List(core.OccupancyFilter{Scope: core.Scope(job.Scope)})
		if err != nil {
			result.Err = "枚举占用失败: " + err.Error()
			return
		}
		result.Occupancies = occ
	default:
		result.Err = "未知任务: " + job.Action
	}
}

// executeKillJob 在提升副本里执行已确认目标：逐个校验「PID 仍占用该端口」，
// 校验通过的交给终止内核；校验失败的以「已跳过」写进报告原样回传。
func executeKillJob(targets []JobTarget) *core.TerminateReport {
	if len(targets) == 0 {
		return &core.TerminateReport{}
	}
	// 每个端口只枚举一次；同端口的多个目标共用同一份占用详情。
	ports := make([]uint16, 0, len(targets))
	seenPort := map[uint16]bool{}
	for _, tg := range targets {
		if !seenPort[tg.Port] {
			seenPort[tg.Port] = true
			ports = append(ports, tg.Port)
		}
	}
	occupants := map[uint16][]core.ProcessDetail{}
	for _, p := range ports {
		d, err := core.DefaultLister.Info(p)
		if err == nil {
			occupants[p] = d
		}
	}
	confirmed, skipped := validateKillTargets(targets, occupants)
	rep := core.DefaultTerminator.Terminate(confirmed, core.TerminateOptions{})
	// 跳过项排最前：先讲清楚哪些目标没动，再报终止结果与端口释放。
	rep.Results = append(skipped, rep.Results...)
	return &rep
}

// validateKillTargets 只放行「该 PID 此刻仍占用该端口」的目标；
// 端口占用已变化的一律判为跳过，这是防 PID 复用/换主误杀的硬闸。
func validateKillTargets(targets []JobTarget, occupants map[uint16][]core.ProcessDetail) ([]core.Occupancy, []core.TerminateResult) {
	var confirmed []core.Occupancy
	var skipped []core.TerminateResult
	for _, tg := range targets {
		name := ""
		valid := false
		for _, d := range occupants[tg.Port] {
			if d.PID == tg.PID {
				valid = true
				name = d.ProcessName
				break
			}
		}
		if !valid {
			// 端口占用已变化（进程退出 / 换了属主 / PID 复用）：宁可不杀。
			skipped = append(skipped, core.TerminateResult{
				PID: tg.PID, Port: tg.Port, ProcessName: name, Skipped: true,
				Note: "进程已退出或端口占用已变化",
			})
			continue
		}
		confirmed = append(confirmed, core.Occupancy{PID: tg.PID, Port: tg.Port, ProcessName: name})
	}
	return confirmed, skipped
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
