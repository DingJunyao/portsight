//go:build windows

package elevate

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"portsight/internal/i18n"
)

const (
	seeMaskNoCloseProcess = 0x00000040
	seeMaskNoAsync        = 0x00001000
	swHide                = 0
	swShowNormal          = 1
	elevatedWaitMs        = 30000
	errorCancelled        = syscall.Errno(1223)

	// handbackSDDL 任务/结果文件的显式 DACL：SYSTEM、Administrators、
	// 已认证用户完全控制（P = 不继承）。UAC 提升后的子进程可能以另一个
	// 管理员账户运行（越肩授权），父子进程默认令牌的 DACL 互不包含对方，
	// 默认 ACL 的握手文件会互相 Access is denied，必须显式放开。
	handbackSDDL = "D:P(A;;FA;;;SY)(A;;FA;;;BA)(A;;FA;;;AU)"
)

var (
	procShellExecuteExW     = syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteExW")
	procWaitForSingleObject = syscall.NewLazyDLL("kernel32.dll").NewProc("WaitForSingleObject")
	procGetExitCodeProcess  = syscall.NewLazyDLL("kernel32.dll").NewProc("GetExitCodeProcess")
)

// shellExecuteInfo 与 Win32 SHELLEXECUTEINFOW 布局一致（amd64）。
type shellExecuteInfo struct {
	cbSize         uint32
	fMask          uint32
	hwnd           uintptr
	lpVerb         uintptr
	lpFile         uintptr
	lpParameters   uintptr
	lpDirectory    uintptr
	nShow          int32
	_              uint32
	hInstApp       uintptr
	lpIDList       uintptr
	lpClass        uintptr
	hkeyClass      uintptr
	dwHotKey       uint32
	_              uint32
	hIconOrMonitor uintptr
	hProcess       windows.Handle
}

func init() {
	RunElevatedKill = runElevatedKillWindows
	RunElevatedDetails = runElevatedDetailsWindows
	RunAgent = runAgentWindows
	RelaunchElevated = relaunchElevatedWindows
	WriteResultJSON = writeResultJSONWindows
}

// relaunchElevatedWindows 以管理员权限重新启动当前 exe（无参数 = GUI 模式）。
// 只负责拉起：原实例在调用方关闭窗口退出，新实例会重试获取单实例锁。
func relaunchElevatedWindows() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	exePtr, _ := windows.UTF16PtrFromString(exe)
	// 带重启标记：新实例等待旧实例释放单实例锁后再获取（gui.Run relaunchWait）
	relaunchFlag, _ := windows.UTF16PtrFromString(`--elevated-relaunch`)
	se := shellExecuteInfo{
		cbSize:       uint32(unsafeSizeofJob()),
		fMask:        0, // 不需要子进程句柄，也不等待退出
		lpVerb:       uintptr(unsafe.Pointer(verb)),
		lpFile:       uintptr(unsafe.Pointer(exePtr)),
		lpParameters: uintptr(unsafe.Pointer(relaunchFlag)),
		nShow:        swShowNormal,
	}
	ret, _, callErr := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&se)))
	if ret == 0 {
		if errors.Is(callErr, errorCancelled) {
			return errors.New(i18n.T("已取消授权"))
		}
		return fmt.Errorf(i18n.T("提权启动失败(%s): %v"), exe, callErr)
	}
	return nil
}

// writeResultJSONWindows 结果文件用与任务文件相同的显式 SDDL 创建：
// 非提升的原进程（可能是另一个账户）要能读回。
func writeResultJSONWindows(path string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return writeFileHandback(path, data)
}

// writeFileHandback 以显式 SDDL 创建文件并写入（CREATE_ALWAYS 全新建文件，
// SA 才会生效；先尽力删除同名残留）。
func writeFileHandback(path string, data []byte) error {
	// 错误一律带路径：握手文件横跨父子两个令牌，bare errno（如裸
	// Access is denied）无法定位是哪一侧的哪一步
	sd, serr := windows.SecurityDescriptorFromString(handbackSDDL)
	if serr == nil {
		sa := &windows.SecurityAttributes{
			Length:             uint32(unsafe.Sizeof(windows.SecurityAttributes{})),
			SecurityDescriptor: sd,
		}
		_ = os.Remove(path) // CREATE_ALWAYS 对已存在文件会忽略 SA，先清掉
		p, perr := windows.UTF16PtrFromString(path)
		if perr == nil {
			h, cerr := windows.CreateFile(p, windows.GENERIC_WRITE, windows.FILE_SHARE_READ,
				sa, windows.CREATE_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL, 0)
			if cerr == nil {
				f := os.NewFile(uintptr(h), path)
				_, werr := f.Write(data)
				if ferr := f.Close(); werr == nil {
					werr = ferr
				}
				if werr == nil {
					return nil
				}
				return fmt.Errorf(i18n.T("写 %s: %v"), path, werr)
			}
			serr = cerr
		} else {
			serr = perr
		}
	}
	// SDDL 创建被拒时退回默认 ACL（对齐旧行为，提权流程至少能继续）；
	// 两条路都失败才向上报错，路径与两个错误都带全
	if ferr := os.WriteFile(path, data, 0o600); ferr != nil {
		return fmt.Errorf(i18n.T("创建 %s: %v（退回默认 ACL 也失败: %v）"), path, serr, ferr)
	}
	return nil
}

// handbackSeq 保证同进程内多次提权的握手文件名唯一（pid + 序号 + 纳秒）。
var handbackSeq atomic.Uint64

// candidateHandbackDirs 握手文件候选目录：%TEMP% 优先（快、自动清理），
// 可执行文件所在目录兜底——部分环境的 %TEMP% 指向受限/受控目录，
// 对本进程不可写。
func candidateHandbackDirs() []string {
	dirs := []string{os.TempDir()}
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}
	return dirs
}

// pickHandbackDir 探测出一个当前进程可写、可删除的握手目录。
func pickHandbackDir() (string, error) {
	var errs []string
	for _, dir := range candidateHandbackDirs() {
		if dir == "" {
			continue
		}
		probe := filepath.Join(dir, fmt.Sprintf("portsight-probe-%d-%d-%d.tmp",
			os.Getpid(), handbackSeq.Add(1), time.Now().UnixNano()))
		if err := writeFileHandback(probe, []byte("ok")); err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", dir, err))
			continue
		}
		_ = os.Remove(probe)
		return dir, nil
	}
	return "", fmt.Errorf("%s", strings.Join(errs, "; "))
}

// runElevatedJob 以 runas 方式拉起自身副本执行任务，阻塞至子进程退出并回读结果。
// ShellExecuteExW runas 会弹出 UAC 授权框（故事 12：系统授权框即用户确认）。
func runElevatedJob(job Job) (JobResult, error) {
	exe, err := os.Executable()
	if err != nil {
		return JobResult{}, err
	}
	// 握手目录探测式选择（%TEMP% → exe 目录）；任务文件经显式 SDDL 创建
	// （见 writeFileHandback）：提升子进程可能以另一个管理员账户运行，
	// 默认令牌 DACL 读不到父进程的文件
	dir, err := pickHandbackDir()
	if err != nil {
		return JobResult{}, fmt.Errorf(i18n.T("创建任务文件失败: %v"), err)
	}
	jobPath := filepath.Join(dir, fmt.Sprintf("portsight-job-%d-%d-%d.json",
		os.Getpid(), handbackSeq.Add(1), time.Now().UnixNano()))
	resultPath := jobPath + ".result"
	job.ResultPath = resultPath
	jobData, err := json.Marshal(job)
	if err != nil {
		return JobResult{}, err
	}
	if err := writeFileHandback(jobPath, jobData); err != nil {
		return JobResult{}, fmt.Errorf(i18n.T("创建任务文件失败: %v"), err)
	}
	defer os.Remove(jobPath)
	defer os.Remove(resultPath)

	verb, _ := windows.UTF16PtrFromString("runas")
	exePtr, _ := windows.UTF16PtrFromString(exe)
	// 结果路径经 argv 兜底传入：任务文件读不出来时，子进程也能把失败原因写回结果
	params, _ := windows.UTF16PtrFromString(fmt.Sprintf(`--elevated-run %q %q`, jobPath, resultPath))

	se := shellExecuteInfo{
		cbSize:       uint32(unsafeSizeofJob()),
		fMask:        seeMaskNoCloseProcess | seeMaskNoAsync,
		lpVerb:       uintptr(unsafe.Pointer(verb)),
		lpFile:       uintptr(unsafe.Pointer(exePtr)),
		lpParameters: uintptr(unsafe.Pointer(params)),
		nShow:        swHide,
	}
	ret, _, callErr := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&se)))
	if ret == 0 {
		if errors.Is(callErr, errorCancelled) {
			return JobResult{}, errors.New(i18n.T("已取消授权"))
		}
		// 带上 exe 路径：ShellExecuteEx 的 bare errno（如 Access is denied）
		// 无法区分是启动被安全策略拦截还是文件问题
		return JobResult{}, fmt.Errorf(i18n.T("提权启动失败(%s): %v"), exe, callErr)
	}
	if se.hProcess == 0 {
		return JobResult{}, errors.New(i18n.T("提权进程句柄不可用"))
	}

	waitRet, _, _ := procWaitForSingleObject.Call(uintptr(se.hProcess), elevatedWaitMs)
	if waitRet != 0 {
		windows.CloseHandle(se.hProcess)
		return JobResult{}, errors.New(i18n.T("提权进程执行超时（30 秒）"))
	}
	var exitCode uint32
	procGetExitCodeProcess.Call(uintptr(se.hProcess), uintptr(unsafe.Pointer(&exitCode)))
	windows.CloseHandle(se.hProcess)

	resultData, err := os.ReadFile(resultPath)
	if err != nil {
		return JobResult{}, fmt.Errorf(i18n.T("读取提权结果失败: %w"), err)
	}
	// 空结果 = 提权副本跑完但没写出任何内容：给出可诊断信息而非裸 JSON 错
	if len(strings.TrimSpace(string(resultData))) == 0 {
		return JobResult{}, errors.New(i18n.T("提权副本没有回传结果（任务已授权执行但结果文件为空）；请重试"))
	}
	os.Remove(resultPath)
	var result JobResult
	if err := json.Unmarshal(resultData, &result); err != nil {
		return JobResult{}, fmt.Errorf(i18n.T("解析提权结果失败: %w"), err)
	}
	return result, nil
}

// unsafeSizeofJob 占位：shellExecuteInfo 大小在 windows.go 内定义，
// 这里通过 unsafe.Sizeof 于编译期取值，避免两处维护。
func unsafeSizeofJob() uintptr {
	return unsafe.Sizeof(shellExecuteInfo{})
}
