//go:build !windows

package elevate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"portsight/internal/core"
)

func init() {
	RunElevatedKill = runElevatedKillUnix
	RunElevatedDetails = runElevatedDetailsUnix
	RunElevatedList = runElevatedListUnix
}

// jobTargets 把原进程确认过的目标转成任务载荷（只带 PID + 端口）。
func jobTargets(targets []core.Occupancy) []JobTarget {
	out := make([]JobTarget, 0, len(targets))
	for _, tg := range targets {
		out = append(out, JobTarget{PID: tg.PID, Port: tg.Port})
	}
	return out
}

func runElevatedKillUnix(targets []core.Occupancy) (core.TerminateReport, error) {
	result, err := runElevatedJobUnix(Job{Action: "kill", Targets: jobTargets(targets)})
	if err != nil {
		return core.TerminateReport{}, err
	}
	if result.Report != nil {
		return *result.Report, nil
	}
	if result.Err != "" {
		return core.TerminateReport{}, errors.New(result.Err)
	}
	return core.TerminateReport{}, nil
}

func runElevatedDetailsUnix(ports []uint16) ([]core.ProcessDetail, error) {
	result, err := runElevatedJobUnix(Job{Action: "details", Ports: ports})
	if err != nil {
		return nil, err
	}
	if result.Err != "" {
		return nil, errors.New(result.Err)
	}
	return result.Details, nil
}

func runElevatedListUnix(scope core.Scope) ([]core.Occupancy, error) {
	result, err := runElevatedJobUnix(Job{Action: "list", Scope: int(scope)})
	if err != nil {
		return nil, err
	}
	if result.Err != "" {
		return nil, errors.New(result.Err)
	}
	return result.Occupancies, nil
}

// runElevatedJobUnix 按平台选择授权方式拉起提升副本：
// macOS 用 osascript 图形密码框；Linux 桌面会话用 pkexec；纯终端回退 sudo -n。
func runElevatedJobUnix(job Job) (JobResult, error) {
	exe, err := os.Executable()
	if err != nil {
		return JobResult{}, err
	}
	jobFile, err := os.CreateTemp("", "portsight-job-*.json")
	if err != nil {
		return JobResult{}, err
	}
	jobPath := jobFile.Name()
	resultPath := jobPath + ".result"
	job.ResultPath = resultPath
	jobData, err := json.Marshal(job)
	if err != nil {
		jobFile.Close()
		return JobResult{}, err
	}
	if _, err := jobFile.Write(jobData); err != nil {
		jobFile.Close()
		return JobResult{}, err
	}
	jobFile.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	child := fmt.Sprintf("%q --elevated-run %q", exe, jobPath)
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		script := fmt.Sprintf("do shell script %q with administrator privileges", child)
		cmd = exec.CommandContext(ctx, "osascript", "-e", script)
	case "linux":
		if isDesktopSession() {
			cmd = exec.CommandContext(ctx, "pkexec", exe, "--elevated-run", jobPath)
		} else if err := exec.Command("sudo", "-n", "true").Run(); err == nil {
			cmd = exec.CommandContext(ctx, "sudo", "-n", exe, "--elevated-run", jobPath)
		} else {
			return JobResult{}, errors.New("需要管理员权限：请在终端执行 `sudo portsight kill <端口>` 后重试")
		}
	default:
		return JobResult{}, fmt.Errorf("平台 %s 暂不支持提权", runtime.GOOS)
	}

	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.ToLower(strings.TrimSpace(string(out)))
		if strings.Contains(msg, "cancel") || strings.Contains(msg, "dismiss") {
			return JobResult{}, errors.New("已取消授权")
		}
		excerpt := msg
		if len(excerpt) > 200 {
			excerpt = excerpt[:200]
		}
		return JobResult{}, fmt.Errorf("提权执行失败: %s", excerpt)
	}

	resultData, err := os.ReadFile(resultPath)
	if err != nil {
		return JobResult{}, fmt.Errorf("读取提权结果失败: %w", err)
	}
	os.Remove(resultPath)
	os.Remove(jobPath)
	var result JobResult
	if err := json.Unmarshal(resultData, &result); err != nil {
		return JobResult{}, fmt.Errorf("解析提权结果失败: %w", err)
	}
	return result, nil
}

func isDesktopSession() bool {
	return os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
}
