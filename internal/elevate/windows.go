//go:build windows

package elevate

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"portsight/internal/core"
)

const (
	seeMaskNoCloseProcess = 0x00000040
	seeMaskNoAsync        = 0x00001000
	swHide                = 0
	elevatedWaitMs        = 30000
	errorCancelled        = syscall.Errno(1223)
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
}

func runElevatedKillWindows(ports []uint16) (core.TerminateReport, error) {
	result, err := runElevatedJob(Job{Action: "kill", Ports: ports})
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

func runElevatedDetailsWindows(port uint16) ([]core.ProcessDetail, error) {
	result, err := runElevatedJob(Job{Action: "details", Ports: []uint16{port}})
	if err != nil {
		return nil, err
	}
	if result.Err != "" {
		return nil, errors.New(result.Err)
	}
	return result.Details, nil
}

// runElevatedJob 以 runas 方式拉起自身副本执行任务，阻塞至子进程退出并回读结果。
// ShellExecuteExW runas 会弹出 UAC 授权框（故事 12：系统授权框即用户确认）。
func runElevatedJob(job Job) (JobResult, error) {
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
	defer os.Remove(jobPath)

	verb, _ := windows.UTF16PtrFromString("runas")
	exePtr, _ := windows.UTF16PtrFromString(exe)
	params, _ := windows.UTF16PtrFromString(fmt.Sprintf(`--elevated-run %q`, jobPath))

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
			return JobResult{}, errors.New("已取消授权")
		}
		return JobResult{}, fmt.Errorf("提权启动失败: %v", callErr)
	}
	if se.hProcess == 0 {
		return JobResult{}, errors.New("提权进程句柄不可用")
	}

	waitRet, _, _ := procWaitForSingleObject.Call(uintptr(se.hProcess), elevatedWaitMs)
	if waitRet != 0 {
		windows.CloseHandle(se.hProcess)
		return JobResult{}, errors.New("提权进程执行超时（30 秒）")
	}
	var exitCode uint32
	procGetExitCodeProcess.Call(uintptr(se.hProcess), uintptr(unsafe.Pointer(&exitCode)))
	windows.CloseHandle(se.hProcess)

	resultData, err := os.ReadFile(resultPath)
	if err != nil {
		return JobResult{}, fmt.Errorf("读取提权结果失败: %w", err)
	}
	os.Remove(resultPath)
	var result JobResult
	if err := json.Unmarshal(resultData, &result); err != nil {
		return JobResult{}, fmt.Errorf("解析提权结果失败: %w", err)
	}
	return result, nil
}

// unsafeSizeofJob 占位：shellExecuteInfo 大小在 windows.go 内定义，
// 这里通过 unsafe.Sizeof 于编译期取值，避免两处维护。
func unsafeSizeofJob() uintptr {
	return unsafe.Sizeof(shellExecuteInfo{})
}
