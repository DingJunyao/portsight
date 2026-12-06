//go:build !windows

package elevate

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"portsight/internal/core"
)

const (
	agentPollInterval = 300 * time.Millisecond
	agentStartTimeout = 90 * time.Second
)

func init() {
	RunElevatedKill = runElevatedKillUnix
	RunElevatedDetails = runElevatedDetailsUnix
	RunAgent = runAgentUnix
	RelaunchElevated = relaunchElevatedUnix
}

// agentSocketPath 常驻代理的 Unix socket 路径，按父进程 PID 区分实例。
func agentSocketPath(ppid int) string {
	return filepath.Join(os.TempDir(), fmt.Sprintf("portsight-agent-%d.sock", ppid))
}

// RunAgent 常驻提权代理入口（--elevated-agent <sockPath> <ppid> <uid> <gid>）：
// 以 root 监听 Unix socket（0600 且属主修正为原进程用户），顺序处理请求帧；
// 父进程退出或空闲 10 分钟即清理退出。已有活代理占住 socket 时静默退出。
func runAgentUnix(args []string) error {
	if len(args) < 4 {
		return errors.New("代理参数不足")
	}
	sockPath := args[0]
	ppid, _ := strconv.Atoi(args[1])
	uid, _ := strconv.Atoi(args[2])
	gid, _ := strconv.Atoi(args[3])
	_ = os.Remove(sockPath) // 清理已死亡的上一代代理残留
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		// 已有活代理在监听：父进程 dial 得到它，本进程静默退出
		return nil
	}
	if cerr := os.Chown(sockPath, uid, gid); cerr == nil {
		_ = os.Chmod(sockPath, 0o600)
	}
	agentTouchActivity()
	go watchAgentLifecycle(ppid, func() {
		ln.Close()
		os.Remove(sockPath)
	}, parentGoneUnix)
	for {
		c, err := ln.Accept()
		if err != nil {
			os.Remove(sockPath)
			return err
		}
		go handleAgentConn(c)
	}
}

// parentGoneUnix 父进程是否已退出（kill 0 探测）。
func parentGoneUnix(ppid int) bool {
	return syscall.Kill(ppid, 0) != nil
}

// agentDialUnix 父进程侧：连接常驻代理；代理不在时返回拨号错误。
func agentDialUnix(ppid int) func() (io.ReadWriteCloser, error) {
	sockPath := agentSocketPath(ppid)
	return func() (io.ReadWriteCloser, error) {
		return net.DialTimeout("unix", sockPath, time.Second)
	}
}

// launchAgentUnix 经系统授权框拉起常驻代理（本会话第一次提权才会走到）。
// 阻塞至代理 socket 上线；授权取消/代理提前退出即报错，不再回退一次性路径
// 重复弹框。
func launchAgentUnix() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	sockPath := agentSocketPath(os.Getpid())
	_ = os.Remove(sockPath)
	argv := []string{
		"--elevated-agent", sockPath,
		strconv.Itoa(os.Getpid()), strconv.Itoa(os.Getuid()), strconv.Itoa(os.Getgid()),
	}
	quoted := make([]string, 0, len(argv))
	for _, a := range argv {
		quoted = append(quoted, strconv.Quote(a))
	}
	child := strings.Join(quoted, " ")

	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		script := fmt.Sprintf("do shell script %q with administrator privileges", exe+" "+child)
		cmd = exec.Command("osascript", "-e", script)
	case "linux":
		// sudo -n 优先，否则 pkexec（桌面图形框 / 终端文字认证）
		launch, lerr := linuxElevateCommand(append([]string{exe}, argv...))
		if lerr != nil {
			return lerr
		}
		cmd = launch
	default:
		return fmt.Errorf("平台 %s 暂不支持提权", runtime.GOOS)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("提权代理启动失败: %v", err)
	}
	// sudo/pkexec/osascript 认证成功后常驻等待代理；它们退出 = 授权取消/失败
	waitCh := make(chan error, 1)
	go func() { waitCh <- cmd.Wait() }()

	deadline := time.After(agentStartTimeout)
	tick := time.NewTicker(agentPollInterval)
	defer tick.Stop()
	for {
		select {
		case werr := <-waitCh:
			_ = werr
			return errors.New("提权代理未启动（授权可能已取消）")
		case <-deadline:
			return errors.New("等待提权代理上线超时（90 秒）")
		case <-tick.C:
			if c, err := agentDialUnix(os.Getpid())(); err == nil {
				c.Close()
				return nil
			}
		}
	}
}

// linuxElevateCommand 组装 Linux 提权启动命令（代理与一次性文件模式共用）：
// sudo -n 优先（免密 sudo 或凭据已缓存时零弹窗），否则 pkexec——桌面弹图形
// 认证框，终端走文字认证（真机树莓派验证两种都可行）；都不可用才报指引。
func linuxElevateCommand(argv []string) (*exec.Cmd, error) {
	if sudoProbe() {
		return exec.Command("sudo", append([]string{"-n"}, argv...)...), nil
	}
	if p, err := exec.LookPath("pkexec"); err == nil {
		return exec.Command(p, argv...), nil
	}
	return nil, errors.New("需要管理员权限：请安装 pkexec，或在终端执行 `sudo portsight <子命令> <端口>` 后重试")
}

// withAgentUnix 代理优先的一次提权任务执行：
// 代理在线 → 直发；不在线 → 拉起（一次授权）后直发；
// 代理启动失败/取消 → 原样报错；代理在但请求失败 → 退回一次性文件模式。
func withAgentUnix(job Job, once func(Job) (JobResult, error)) (JobResult, error) {
	if res, err := agentRequest(agentDialUnix(os.Getppid()), job); err == nil {
		return res, nil
	}
	if err := launchAgentUnix(); err != nil {
		return JobResult{}, err
	}
	res, err := agentRequest(agentDialUnix(os.Getpid()), job)
	if err != nil {
		return once(job)
	}
	return res, nil
}

func runElevatedKillUnix(targets []core.Occupancy) (core.TerminateReport, error) {
	res, err := withAgentUnix(Job{Action: "kill", Targets: jobTargets(targets)}, func(j Job) (JobResult, error) {
		return runElevatedJobUnix(Job{Action: "kill", Targets: j.Targets})
	})
	return mapKillResult(res, err)
}

func runElevatedDetailsUnix(ports []uint16) ([]core.ProcessDetail, error) {
	res, err := withAgentUnix(Job{Action: "details", Ports: ports}, func(j Job) (JobResult, error) {
		return runElevatedJobUnix(Job{Action: "details", Ports: j.Ports})
	})
	return mapDetailsResult(res, err)
}

// sessionEnvWhitelist 透传给提权后 GUI 的桌面会话变量白名单：
// sudo/pkexec 都会 env_reset，剥掉这些变量后 root 的 GUI 连不上显示服务，
// 表现为「旧窗口关闭后新窗口不出现」（真机树莓派踩坑）。
var sessionEnvWhitelist = []string{
	"DISPLAY", "WAYLAND_DISPLAY", "WAYLAND_SOCKET", "XAUTHORITY",
	"XDG_RUNTIME_DIR", "XDG_SESSION_TYPE", "LANG", "LC_ALL",
	"GOGUI_RENDERER", "DBUS_SESSION_BUS_ADDRESS",
}

// sessionEnvArgs 组装 env(1) 参数：白名单变量 + 目标程序 + 启动参数。
// X11 且 XAUTHORITY 未显式设置时，补上发起用户主目录下的 .Xauthority，
// 否则 root 的 X 客户端过不了认证。
func sessionEnvArgs(exe string) []string {
	want := make(map[string]bool, len(sessionEnvWhitelist))
	for _, k := range sessionEnvWhitelist {
		want[k] = true
	}
	var out []string
	for _, kv := range os.Environ() {
		if i := strings.IndexByte(kv, '='); i > 0 && want[kv[:i]] {
			out = append(out, kv)
		}
	}
	if os.Getenv("DISPLAY") != "" && os.Getenv("XAUTHORITY") == "" {
		if home, herr := os.UserHomeDir(); herr == nil {
			out = append(out, "XAUTHORITY="+filepath.Join(home, ".Xauthority"))
		}
	}
	return append(out, exe, "--elevated-relaunch")
}

// relaunchElevatedUnix 以管理员权限重新启动 GUI（无参数 = GUI 模式）：
// Linux sudo -n 优先（零弹窗）否则 pkexec，macOS osascript。
// 只负责拉起（Start 不 Wait），原 GUI 实例在成功后自行关闭让位。
func relaunchElevatedUnix() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		script := fmt.Sprintf("do shell script %q with administrator privileges",
			"nohup "+strconv.Quote(exe+" --elevated-relaunch")+" >/dev/null 2>&1 &")
		cmd = exec.Command("osascript", "-e", script)
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("提权启动失败: %v", err)
		}
		return nil
	case "linux":
		// sudo -n 优先：免密 sudo 或凭据在缓存中时零弹窗直过；否则 pkexec
		//（桌面需有 polkit 认证代理才弹认证框）。均经 env(1) 透传桌面会话
		// 变量；用 setsid 挂独立会话——认证框生命周期与旧实例彻底解耦，
		// 旧实例关闭不会连带关闭认证框（真机树莓派：认证框 3 秒即被关闭）。
		// setsid/env 必须是绝对路径：pkexec 拒绝相对路径（不弹框、直接
		// 以 127 退出，真机踩坑）
		setsid, serr := exec.LookPath("setsid")
		if serr != nil {
			return fmt.Errorf("提权需要 setsid(util-linux): %v", serr)
		}
		launch, lerr := linuxElevateCommand(append([]string{setsid, "/usr/bin/env"},
			sessionEnvArgs(exe)...))
		if lerr != nil {
			return lerr
		}
		cmd = launch
	default:
		return fmt.Errorf("平台 %s 暂不支持提权", runtime.GOOS)
	}
	// 启动成功即返回（pkexec/lxpolkit 认证对话框在新会话里自行存活）：
	// 旧实例随即关闭让位，用户完成认证后管理员窗口自动出现
	// pkexec/setsid/env 的输出与错误落盘：GUI 进程没有终端可见 stderr，
	// 失败时凭这份日志定位（/tmp/portsight-relaunch-<pid>.log）
	logPath := filepath.Join(os.TempDir(), fmt.Sprintf("portsight-relaunch-%d.log", os.Getpid()))
	if lf, lerr := os.Create(logPath); lerr == nil {
		cmd.Stdout = lf
		cmd.Stderr = lf
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("提权启动失败: %v", err)
	}
	// 包装进程（pkexec）立刻退出 = 无可用授权（sudo 凭据不在缓存、桌面没有
	// 正在运行的 polkit 认证代理，真机树莓派 sudo -k 后复现）：保留旧窗口
	// 并报出可行路径，绝不静默让位（真机教训：静默失败 = 用户被晾住）。
	// 包装进程存活超过宽限期 = 认证/新 GUI 进行中（pkexec/lxpolkit 常驻
	// 等待 GUI 退出），旧实例随后关闭让位；诊断输出在 relaunch 日志里
	waitCh := make(chan error, 1)
	go func() { waitCh <- cmd.Wait() }()
	select {
	case <-waitCh:
		return errors.New("提权启动未完成：当前没有可用的 sudo 授权，桌面也没有正在运行的 polkit 认证代理。" +
			"请在终端执行 `sudo -v`（输入密码）后回来再次点击提权；" +
			"或安装并启动认证代理（sudo apt install lxpolkit）后重试")
	case <-time.After(3 * time.Second):
		return nil
	}
}

// runElevatedJobUnix 一次性文件模式（代理不可用时的兜底）：
// sudo -n 优先 → 桌面会话 pkexec → 纯终端报错指引。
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

	child := fmt.Sprintf("%q --elevated-run %q %q", exe, jobPath, resultPath)
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		script := fmt.Sprintf("do shell script %q with administrator privileges", child)
		cmd = exec.Command("osascript", "-e", script)
	case "linux":
		// sudo -n 优先：免密 sudo（树莓派 OS 默认）或终端里刚 sudo 过、凭据
		// 仍在缓存时，无需认证代理即可提升；否则 pkexec（桌面图形框 / 终端
		// 文字认证）
		launch, lerr := linuxElevateCommand([]string{exe, "--elevated-run", jobPath, resultPath})
		if lerr != nil {
			return JobResult{}, lerr
		}
		cmd = launch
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
