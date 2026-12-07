package elevate

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"sync/atomic"
	"time"

	"portsight/internal/core"
	"portsight/internal/i18n"
)

// 常驻提权代理（授权一次、全程复用，故事 12 的 2026-12-06 变更）：
// 首次提权经系统授权框拉起代理进程，之后查看列表/详情/结束都经 IPC 发给
// 代理执行，不再逐操作弹框。传输为「4 字节小端长度 + JSON 载荷」的
// 请求-响应帧，一请求一连接；代理顺序处理，对端断开即回连接循环。
// 代理生命周期：父进程退出或空闲 10 分钟自动消亡（平台各有着落）。

const agentIdleTimeout = 10 * time.Minute

var agentLastActivity atomic.Int64

func agentTouchActivity() { agentLastActivity.Store(time.Now().UnixNano()) }

func agentIdleExpired() bool {
	last := agentLastActivity.Load()
	return last > 0 && time.Since(time.Unix(0, last)) > agentIdleTimeout
}

func writeFrame(w io.Writer, data []byte) error {
	var head [4]byte
	binary.LittleEndian.PutUint32(head[:], uint32(len(data)))
	if _, err := w.Write(head[:]); err != nil {
		return err
	}
	_, err := w.Write(data)
	return err
}

func readFrame(r io.Reader) ([]byte, error) {
	var head [4]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return nil, err
	}
	n := binary.LittleEndian.Uint32(head[:])
	if n > 8<<20 {
		return nil, errors.New(i18n.T("帧长度超限"))
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

// runJob 动作分发（一次性文件模式与常驻代理共用）。
func runJob(job Job) JobResult {
	result := JobResult{}
	switch job.Action {
	case "kill":
		result.Report = executeKillJob(job.Targets)
	case "details":
		if len(job.Ports) == 0 {
			result.Err = i18n.T("缺少端口参数")
			break
		}
		d, err := core.DefaultLister.InfoMulti(job.Ports)
		if err != nil {
			result.Err = i18n.T("读取详情失败: %s", err.Error())
			break
		}
		result.Details = d
	default:
		result.Err = i18n.T("未知任务: %s", job.Action)
	}
	return result
}

// jobTargets 把原进程确认过的目标转成任务载荷（只带 PID + 端口）。
func jobTargets(targets []core.Occupancy) []JobTarget {
	out := make([]JobTarget, 0, len(targets))
	for _, tg := range targets {
		out = append(out, JobTarget{PID: tg.PID, Port: tg.Port})
	}
	return out
}

// runJobSafe panic 转结果错误：代理与文件模式都不允许 panic 逃逸成空结果。
func runJobSafe(job Job) (res JobResult) {
	defer func() {
		if r := recover(); r != nil {
			res = JobResult{Err: i18n.T("提权进程异常: %v", r)}
		}
	}()
	return runJob(job)
}

// watchAgentLifecycle 常驻代理守护：父进程退出或空闲超时即清理退出。
// parentGone / cleanup 由平台实现（cleanup 可为 nil；os.Exit 跳过 defer，
// 平台侧需在此显式清理 socket 等资源）。
func watchAgentLifecycle(ppid int, cleanup func(), parentGone func(int) bool) {
	for {
		time.Sleep(2 * time.Second)
		if agentIdleExpired() || parentGone(ppid) {
			if cleanup != nil {
				cleanup()
			}
			os.Exit(0)
		}
	}
}

// handleAgentConn 顺序处理一条连接上的请求，直到对端断开。
func handleAgentConn(c io.ReadWriteCloser) {
	defer c.Close()
	for {
		data, err := readFrame(c)
		if err != nil {
			return
		}
		var job Job
		if err := json.Unmarshal(data, &job); err != nil {
			if replyAgent(c, JobResult{Err: i18n.T("任务解析失败: %v", err)}) != nil {
				return
			}
			continue
		}
		agentTouchActivity()
		if replyAgent(c, runJobSafe(job)) != nil {
			return
		}
	}
}

func replyAgent(c io.Writer, res JobResult) error {
	data, err := json.Marshal(res)
	if err != nil {
		return err
	}
	return writeFrame(c, data)
}

// agentRequest 单连接请求-响应：发一帧任务、收一帧结果。
func agentRequest(dial func() (io.ReadWriteCloser, error), job Job) (JobResult, error) {
	c, err := dial()
	if err != nil {
		return JobResult{}, err
	}
	defer c.Close()
	data, err := json.Marshal(job)
	if err != nil {
		return JobResult{}, err
	}
	if err := writeFrame(c, data); err != nil {
		return JobResult{}, err
	}
	reply, err := readFrame(c)
	if err != nil {
		return JobResult{}, err
	}
	var res JobResult
	if err := json.Unmarshal(reply, &res); err != nil {
		return JobResult{}, err
	}
	return res, nil
}

func mapKillResult(res JobResult, err error) (core.TerminateReport, error) {
	if err != nil {
		return core.TerminateReport{}, err
	}
	if res.Report != nil {
		return *res.Report, nil
	}
	if res.Err != "" {
		return core.TerminateReport{}, errors.New(res.Err)
	}
	return core.TerminateReport{}, nil
}

func mapDetailsResult(res JobResult, err error) ([]core.ProcessDetail, error) {
	if err != nil {
		return nil, err
	}
	if res.Err != "" {
		return nil, errors.New(res.Err)
	}
	return res.Details, nil
}
