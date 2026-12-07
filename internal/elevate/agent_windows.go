//go:build windows

package elevate

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"portsight/internal/core"
	"portsight/internal/i18n"
)

const (
	agentPollInterval  = 300 * time.Millisecond
	agentStartTimeout  = 90 * time.Second
	errorPipeConnected = syscall.Errno(539) // ERROR_PIPE_CONNECTED
)

// agentPipeName 常驻代理的命名管道，按父进程 PID 区分实例。
func agentPipeName(ppid int) string {
	return fmt.Sprintf(`\\.\pipe\portsight-agent-%d`, ppid)
}

// currentUserSID 当前进程令牌的用户 SID 字符串（S-1-5-…），用于把代理管道的
// DACL 限定到发起提权的用户。
func currentUserSID() (string, error) {
	var t windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY, &t); err != nil {
		return "", err
	}
	defer t.Close()
	tu, err := t.GetTokenUser()
	if err != nil {
		return "", err
	}
	return tu.User.Sid.String(), nil
}

// RunAgent 常驻提权代理入口（--elevated-agent <ppid> <sid> [errLogPath]）：
// 以发起提权的用户 SID 限定管道 DACL，顺序处理请求帧；父进程退出或空闲
// 10 分钟即退出。已有活代理占住管道时静默退出。
// errLogPath 为可选诊断文件：无控制台的 GUI 子系统进程里 stderr 不可见，
// 任何启动失败先写进该文件，父进程读到后才能给出真实原因。
func runAgentWindows(args []string) error {
	if len(args) < 2 {
		return errors.New(i18n.T("代理参数不足"))
	}
	ppid, _ := strconv.Atoi(args[0])
	// DACL 只放行发起用户；SACL 加低完整性标签 + NoWriteUp：代理以高完整性
	// 运行，其命名管道会被自动打上高完整性标签，普通（中完整性）父进程
	// 连接写入会被拒（真机：等待代理上线 90 秒超时）——显式降标签后，
	// 中完整性父进程可连接写入，其他用户仍被 DACL 拦在门外
	sddl := fmt.Sprintf("D:P(A;;FA;;;%s)S:(ML;;NW;;;LW)", args[1])
	errLog := ""
	if len(args) >= 3 {
		errLog = args[2]
	}
	report := func(err error) error {
		if errLog != "" {
			_ = writeFileHandback(errLog, []byte(err.Error()))
		}
		return err
	}
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return report(fmt.Errorf(i18n.T("解析 SDDL 失败(%s): %v"), sddl, err))
	}
	sa := &windows.SecurityAttributes{
		Length:             uint32(unsafe.Sizeof(windows.SecurityAttributes{})),
		SecurityDescriptor: sd,
	}
	pname, err := windows.UTF16PtrFromString(agentPipeName(ppid))
	if err != nil {
		return report(err)
	}
	agentTouchActivity()
	go watchAgentLifecycle(ppid, nil, parentGoneWindows) // 管道随进程消亡，无需额外清理
	// 每连接重建管道实例：handleAgentConn 返回时 os.File.Close() 关闭的是
	// 管道句柄本身（销毁实例，而非仅断开），复用已关句柄会报 The handle is
	// invalid（真机踩坑）；父进程拨号带重试以跨过实例重建间隙
	for {
		h, err := windows.CreateNamedPipe(pname,
			windows.PIPE_ACCESS_DUPLEX,
			windows.PIPE_TYPE_BYTE|windows.PIPE_READMODE_BYTE|windows.PIPE_WAIT,
			1, 4096, 4096, 0, sa)
		if err != nil {
			// 同名活代理可服务则静默让位；否则把失败原因写进诊断文件
			if c, derr := agentDialWindows(ppid)(); derr == nil {
				c.Close()
				return nil
			}
			return report(fmt.Errorf(i18n.T("创建命名管道失败: %v"), err))
		}
		// 阻塞等连接；父进程在 ConnectNamedPipe 之前就拨号完成时返回
		// ERROR_PIPE_CONNECTED，同样可用
		if err := windows.ConnectNamedPipe(h, nil); err != nil && err != errorPipeConnected {
			windows.CloseHandle(h)
			return report(fmt.Errorf(i18n.T("等待代理连接失败: %v"), err))
		}
		f := os.NewFile(uintptr(h), "portsight-agent-pipe")
		handleAgentConn(f)
	}
}

// parentGoneWindows 父进程是否已退出。
func parentGoneWindows(ppid int) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(ppid))
	if err != nil {
		return true // 进程不存在
	}
	windows.CloseHandle(h)
	return false
}

// agentDialWindows 父进程侧：连接常驻代理。带短重试：服务端一连接一实例，
// 实例重建的间隙拨号会短暂失败（代理不可用则是持续失败，重试后仍报错）。
func agentDialWindows(ppid int) func() (io.ReadWriteCloser, error) {
	return func() (io.ReadWriteCloser, error) {
		var last error
		for attempt := 0; attempt < 5; attempt++ {
			f, err := os.OpenFile(agentPipeName(ppid), os.O_RDWR, 0)
			if err == nil {
				return f, nil
			}
			last = err
			if attempt < 4 {
				time.Sleep(100 * time.Millisecond)
			}
		}
		return nil, last
	}
}

// launchAgentWindows 经 UAC 拉起常驻代理（本会话第一次提权才会走到）。
// 阻塞至代理管道上线；授权取消/代理提前退出即报错，不再回退一次性路径
// 重复弹框。
func launchAgentWindows() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	ppid := os.Getpid()
	sid, err := currentUserSID()
	if err != nil {
		return fmt.Errorf(i18n.T("读取当前用户 SID 失败: %v"), err)
	}
	// 代理诊断文件：子进程任何启动失败先写这里，父进程「未启动」时读取展示
	// （GUI 子系统子进程没有可见的 stderr）
	dir, derr := pickHandbackDir()
	if derr != nil {
		return fmt.Errorf(i18n.T("创建诊断文件失败: %v"), derr)
	}
	errLog := filepath.Join(dir, fmt.Sprintf("portsight-agent-err-%d-%d.log",
		os.Getpid(), handbackSeq.Add(1)))
	_ = os.Remove(errLog)
	verb, _ := windows.UTF16PtrFromString("runas")
	exePtr, _ := windows.UTF16PtrFromString(exe)
	params, _ := windows.UTF16PtrFromString(fmt.Sprintf(`--elevated-agent %d %s %q`, ppid, sid, errLog))

	se := shellExecuteInfo{
		cbSize:       uint32(unsafeSizeofJob()),
		fMask:        seeMaskNoCloseProcess, // 拿 hProcess 用于存活探测；不等待退出
		lpVerb:       uintptr(unsafe.Pointer(verb)),
		lpFile:       uintptr(unsafe.Pointer(exePtr)),
		lpParameters: uintptr(unsafe.Pointer(params)),
		nShow:        swHide,
	}
	ret, _, callErr := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&se)))
	if ret == 0 {
		if errors.Is(callErr, errorCancelled) {
			return errors.New(i18n.T("已取消授权"))
		}
		return fmt.Errorf(i18n.T("提权代理启动失败(%s): %v"), exe, callErr)
	}
	defer windows.CloseHandle(se.hProcess)
	defer os.Remove(errLog)

	deadline := time.Now().Add(agentStartTimeout)
	for {
		if c, err := agentDialWindows(ppid)(); err == nil {
			c.Close()
			return nil
		}
		if time.Now().After(deadline) {
			return errors.New(i18n.T("等待提权代理上线超时（90 秒）"))
		}
		// 子进程已退出但管道未上线 = 启动失败：读诊断文件给出真实原因
		if s, _ := windows.WaitForSingleObject(se.hProcess, uint32(agentPollInterval.Milliseconds())); s == windows.WAIT_OBJECT_0 {
			if b, rerr := os.ReadFile(errLog); rerr == nil && len(strings.TrimSpace(string(b))) > 0 {
				return fmt.Errorf(i18n.T("提权代理未启动: %s"), strings.TrimSpace(string(b)))
			}
			return errors.New(i18n.T("提权代理未启动（授权可能已取消）"))
		}
	}
}

// withAgentWindows 代理优先的一次提权任务执行：
// 代理在线 → 直发；不在线 → 拉起（一次授权）后直发；
// 代理启动失败/取消 → 原样报错；代理在但请求失败 → 退回一次性文件模式。
func withAgentWindows(job Job, once func(Job) (JobResult, error)) (JobResult, error) {
	if res, err := agentRequest(agentDialWindows(os.Getppid()), job); err == nil {
		return res, nil
	}
	if err := launchAgentWindows(); err != nil {
		return JobResult{}, err
	}
	res, err := agentRequest(agentDialWindows(os.Getpid()), job)
	if err != nil {
		return once(job)
	}
	return res, nil
}

func runElevatedKillWindows(targets []core.Occupancy) (core.TerminateReport, error) {
	res, err := withAgentWindows(Job{Action: "kill", Targets: jobTargets(targets)}, func(j Job) (JobResult, error) {
		return runElevatedJob(Job{Action: "kill", Targets: j.Targets})
	})
	return mapKillResult(res, err)
}

func runElevatedDetailsWindows(ports []uint16) ([]core.ProcessDetail, error) {
	res, err := withAgentWindows(Job{Action: "details", Ports: ports}, func(j Job) (JobResult, error) {
		return runElevatedJob(Job{Action: "details", Ports: j.Ports})
	})
	return mapDetailsResult(res, err)
}
