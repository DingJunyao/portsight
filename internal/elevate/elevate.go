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
	"path/filepath"
	"runtime"
	"strconv"

	"portsight/internal/core"
	"portsight/internal/i18n"
)

// JobTarget 用户确认过的终止目标：进程身份（PID）+ 它占用的端口。
type JobTarget struct {
	PID  int32  `json:"pid"`
	Port uint16 `json:"port"`
}

// Job 提权子进程执行的任务。
type Job struct {
	Action     string      `json:"action"`     // kill | details
	Ports      []uint16    `json:"ports"`      // details 要下钻的端口
	Targets    []JobTarget `json:"targets"`    // kill 的已确认目标（PID + 端口）
	ResultPath string      `json:"resultPath"` // 结果 JSON 写入路径
	// CallerUID/CallerGID：结果文件属主修正（Unix 专用）。提权副本以 root
	// 写出结果后 chown 给原进程，普通权限的原进程才能读回。仅 CallerUID > 0
	// 时执行 chown（调用方是 root 或 Windows 任务/测试缺省 0 时不改属主）。
	CallerUID int `json:"callerUid,omitempty"`
	CallerGID int `json:"callerGid,omitempty"`
}

// JobResult 任务结果，写入 ResultPath 供原进程回读。
type JobResult struct {
	Report  *core.TerminateReport `json:"report,omitempty"`
	Details []core.ProcessDetail  `json:"details,omitempty"`
	Err     string                `json:"err,omitempty"`
}

// 平台实现注入点：windows.go / agent_unix.go / agent_windows.go 在构建期分别赋值。
var (
	RunElevatedKill = func(targets []core.Occupancy) (core.TerminateReport, error) {
		return core.TerminateReport{}, errNotImplemented
	}
	RunElevatedDetails = func(ports []uint16) ([]core.ProcessDetail, error) { return nil, errNotImplemented }
	RunAgent           = func(args []string) error { return errNotImplemented }
	// RelaunchElevated 以管理员权限重新启动 GUI（GUI 提权策略，见 ADR-0002）。
	RelaunchElevated = func() error { return errNotImplemented }
	// WriteResultJSON 结果 JSON 写出。Windows 覆写为显式 SDDL 版本：UAC 提升
	// 后的子进程可能是另一个管理员账户（越肩授权），父子默认令牌 DACL 互不
	// 包含对方，靠默认 ACL 创建的任务/结果文件会互相 Access is denied。
	WriteResultJSON = writeJSON
)

var errNotImplemented = errors.New(i18n.T("当前平台提权暂未实现"))

// AuthNotice 各平台提权确认提示（CLI 与 GUI 共用文案）。
// 只有 Windows 叫 UAC；Linux 是 pkexec/sudo，macOS 是系统密码授权框。
func AuthNotice() string {
	switch runtime.GOOS {
	case "windows":
		return i18n.T("此操作需要管理员权限，确认后将弹出 UAC 授权框。")
	case "darwin":
		return i18n.T("此操作需要管理员权限，确认后将弹出系统密码授权框。")
	default:
		return i18n.T("此操作需要管理员权限，确认后将弹出系统授权框（pkexec）；纯终端环境改用 sudo。")
	}
}

// SudoHint 提权失败/不可用时的可执行兜底建议。
func SudoHint() string {
	if runtime.GOOS == "windows" {
		return i18n.T("提示: 请以管理员身份重新运行 portsight 后重试")
	}
	return i18n.T("提示: 可用 `sudo portsight <子命令> <端口>` 直接重试")
}

// RunAsHint 建议以管理员权限重跑具体命令的提示文案（Windows 讲管理员身份，Unix 讲 sudo）。
func RunAsHint(command string) string {
	if runtime.GOOS == "windows" {
		return i18n.T("提示: 完整信息需要管理员权限，请以管理员身份运行 `%s` 获取", command)
	}
	return i18n.T("提示: 完整信息需要管理员权限，可运行 `sudo %s` 获取", command)
}

// relaunchReadyMarker 提权重启就绪标记文件路径（按旧实例 pid 区分）。
func relaunchReadyMarker(oldPid int) string {
	return filepath.Join(os.TempDir(), fmt.Sprintf("portsight-relaunch-ready-%d", oldPid))
}

// RelaunchReadyMarkerPath 提权重启就绪标记文件路径（按旧实例 pid 区分）。
// 管理员实例启动后创建，旧实例轮询到即关闭让位。
func RelaunchReadyMarkerPath(oldPid int) string {
	return relaunchReadyMarker(oldPid)
}

// NotifyRelaunchReady 创建提权重启就绪标记（管理员实例侧）。仅 Linux 生效：
// 标记按 PORTSIGHT_RELAUNCH_OLDPID 环境变量（旧实例 pid，由 relaunch 经
// env(1) 透传）命名；旧实例轮询到标记即让位退出，管理员实例接管单实例锁。
// 非 Linux 或缺环境变量时为无操作。
func NotifyRelaunchReady() {
	if runtime.GOOS != "linux" {
		return
	}
	old := os.Getenv("PORTSIGHT_RELAUNCH_OLDPID")
	pid, err := strconv.Atoi(old)
	if err != nil || pid <= 0 {
		return
	}
	if f, err := os.Create(relaunchReadyMarker(pid)); err == nil {
		f.Close()
	}
}

// ExecuteJob 提权子进程入口：读取任务、执行、写出结果文件。
// resultPath 由父进程经 argv 兜底传入（优先于任务内嵌路径）：连任务文件都
// 读不出来时，失败原因也要写回结果文件。
// 返回 nil 当且仅当「任务完成且结果已写出」；写出结果本身失败时返回错误，
// 调用方必须打到 stderr 并以非零码退出——否则父进程只能看到空结果文件，
// 无法诊断（树莓派真机教训：静默吞掉写出失败 = 黑盒）。
func ExecuteJob(jobPath, resultPath string) error {
	job, err := readJob(jobPath)
	if err != nil {
		if resultPath == "" {
			return fmt.Errorf(i18n.T("读取任务失败: %v"), err)
		}
		if werr := WriteResultJSON(resultPath, JobResult{Err: i18n.T("读取任务失败: %v", err)}); werr != nil {
			return fmt.Errorf(i18n.T("读取任务失败: %v（写结果也失败: %v）"), err, werr)
		}
		return nil // 失败原因已写进结果文件，父进程会展示给用户
	}
	if resultPath == "" {
		resultPath = job.ResultPath
	}
	result := runJobSafe(job)
	if werr := WriteResultJSON(resultPath, result); werr != nil {
		return fmt.Errorf(i18n.T("写出结果失败: %v"), werr)
	}
	// 结果文件由 root 子进程创建（0600）：改属主给原进程，原进程才能读回。
	// 不走「预创建 + root 覆写」——树莓派真机验证 root 覆写用户属主文件会被
	// 安全机制拒绝（EACCES），而自行创建新文件始终可行
	if runtime.GOOS != "windows" && job.CallerUID > 0 {
		if cerr := os.Chown(resultPath, job.CallerUID, job.CallerGID); cerr != nil {
			return fmt.Errorf(i18n.T("修正结果文件属主失败: %v"), cerr)
		}
	}
	return nil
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
				Note: i18n.T("进程已退出或端口占用已变化"),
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
		return Job{}, errors.New(i18n.T("任务缺少结果路径"))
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
