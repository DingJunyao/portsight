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
// macOS 用 osascript 图形密码框；Linux 先 sudo -n（免密 sudo 或凭据已缓存时
// 无需任何弹窗，树莓派 OS 默认免密 sudo 即走这条），否则桌面会话用 pkexec，
// 纯终端回退报错指引。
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
	// 失败路径也要清理任务文件（成功路径重复删除无害），与 Windows 版一致
	defer os.Remove(jobPath)
	resultPath := jobPath + ".result"
	job.ResultPath = resultPath
	// 结果文件由 root 子进程创建后 chown 给当前用户（见 ExecuteJob）；
	// 这里不再预创建：树莓派真机 root 覆写用户属主文件会被拒（EACCES）
	job.CallerUID = os.Getuid()
	job.CallerGID = os.Getgid()
	// 失败路径（取消授权/超时/子进程异常）也清理残留的结果文件
	defer os.Remove(resultPath)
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

	child := fmt.Sprintf("%q --elevated-run %q %q", exe, jobPath, resultPath)
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		script := fmt.Sprintf("do shell script %q with administrator privileges", child)
		cmd = exec.CommandContext(ctx, "osascript", "-e", script)
	case "linux":
		// sudo -n 优先：免密 sudo（树莓派 OS 默认）或终端里刚 sudo 过、凭据
		// 仍在缓存时，无需认证代理即可提升；否则桌面会话交给 pkexec 弹授权框
		if sudoProbe() {
			cmd = exec.CommandContext(ctx, "sudo", "-n", exe, "--elevated-run", jobPath, resultPath)
		} else if isDesktopSession() {
			cmd = exec.CommandContext(ctx, "pkexec", exe, "--elevated-run", jobPath, resultPath)
		} else {
			return JobResult{}, errors.New("需要管理员权限：请在终端执行 `sudo portsight kill <端口>` 后重试")
		}
	default:
		return JobResult{}, fmt.Errorf("平台 %s 暂不支持提权", runtime.GOOS)
	}

	out, err := cmd.CombinedOutput()
	msg := strings.ToLower(strings.TrimSpace(string(out)))
	excerpt := msg
	if len(excerpt) > 200 {
		excerpt = excerpt[:200]
	}
	if err != nil {
		if strings.Contains(msg, "cancel") || strings.Contains(msg, "dismiss") {
			return JobResult{}, errors.New("已取消授权")
		}
		if hint := polkitAgentHint(msg); hint != "" {
			return JobResult{}, errors.New(hint)
		}
		return JobResult{}, fmt.Errorf("提权执行失败: %s", excerpt)
	}

	resultData, err := os.ReadFile(resultPath)
	if err != nil {
		return JobResult{}, fmt.Errorf("读取提权结果失败: %w", err)
	}
	// 空结果 = 提权副本跑完但没写出任何内容：给出可诊断信息而非裸 JSON 错，
	// 并附上副本输出便于真机定位（树莓派「unexpected end of JSON input」即此形态）
	if len(strings.TrimSpace(string(resultData))) == 0 {
		if excerpt != "" {
			return JobResult{}, fmt.Errorf("提权副本没有回传结果（副本输出: %s）", excerpt)
		}
		return JobResult{}, errors.New("提权副本没有回传结果（任务已授权执行但结果文件为空）；请重试")
	}
	os.Remove(resultPath)
	var result JobResult
	if err := json.Unmarshal(resultData, &result); err != nil {
		return JobResult{}, fmt.Errorf("解析提权结果失败: %w", err)
	}
	return result, nil
}

// sudoProbe 探测 `sudo -n` 可用性（免密 sudo 或凭据已缓存）。包级变量以便测试注入。
var sudoProbe = func() bool {
	return exec.Command("sudo", "-n", "true").Run() == nil
}

// polkitAgentHint 识别 pkexec「缺认证代理」失败并给出可操作提示，非该类失败返回空串。
// 桌面会话没有 polkit 认证代理（树莓派 OS Wayland/轻量桌面常见）时，pkexec 回退到
// 文字认证代理，而 GUI 进程没有控制终端，/dev/tty 打不开即失败。
func polkitAgentHint(msg string) string {
	for _, m := range []string{"textual authentication agent", "no such devices or address", "/dev/tty"} {
		if strings.Contains(msg, m) {
			return "桌面会话缺少 polkit 认证代理，pkexec 无法弹出授权框；" +
				"可安装并启用认证代理（树莓派 OS: sudo apt install lxpolkit），或在终端用 sudo 重试"
		}
	}
	return ""
}

func isDesktopSession() bool {
	return os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
}
