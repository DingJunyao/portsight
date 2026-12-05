package cli

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"portsight/internal/core"
	"portsight/internal/elevate"

	"golang.org/x/term"
)

type killDeps struct {
	lister       *core.Lister
	terminator   *core.Terminator
	in           io.Reader // 确认提示的输入源；为 nil 时按脚本模式处理
	isTTY        bool      // 交互模式判定（真实运行 = stdin 是终端）
	out, errW    io.Writer
	graceTimeout time.Duration // 测试注入用，0 = 内核默认
	forceTimeout time.Duration
}

func runKill(args []string) int {
	d := killDeps{
		lister:     core.DefaultLister,
		terminator: core.DefaultTerminator,
		in:         os.Stdin,
		isTTY:      term.IsTerminal(int(os.Stdin.Fd())),
		out:        os.Stdout,
		errW:       os.Stderr,
	}
	return runKillWith(d, args)
}

func runKillWith(d killDeps, args []string) int {
	assumeYes := false
	dryRun := false
	var ports []uint16
	for _, a := range args {
		if a == "--yes" || a == "-y" {
			assumeYes = true
			continue
		}
		if a == "--dry-run" {
			dryRun = true
			continue
		}
		n, err := strconv.ParseUint(a, 10, 16)
		if err != nil || n == 0 {
			fmt.Fprintf(d.errW, "kill: 无效参数 %q（端口 1-65535，或 --yes/--dry-run）\n", a)
			return 1
		}
		ports = append(ports, uint16(n))
	}
	if len(ports) == 0 {
		fmt.Fprintln(d.errW, "kill: 需要端口参数，如 portsight kill 8080")
		return 1
	}

	rows, err := d.lister.ListVerbose(core.OccupancyFilter{Ports: ports, Scope: core.Listen})
	if err != nil {
		fmt.Fprintln(d.errW, "kill:", err)
		return 1
	}
	if len(rows) == 0 {
		for _, p := range ports {
			fmt.Fprintf(d.out, "端口 %d 无占用\n", p)
		}
		return 0
	}
	targets := make([]core.Occupancy, len(rows))
	for i, r := range rows {
		targets[i] = r.Occupancy
	}

	// 提权分流（故事 11-13）：需提权目标走 UAC 提升副本；
	// 权限内目标走原路径（全程零弹窗）；系统拒杀目标由内核规则处理。
	hasElevated := false
	for _, tg := range targets {
		if core.RefuseReason(tg.PID) == "" && tg.NeedsElevation {
			hasElevated = true
			break
		}
	}

	var opts core.TerminateOptions
	opts.GraceTimeout = d.graceTimeout
	opts.ForceTimeout = d.forceTimeout
	opts.DryRun = dryRun
	switch {
	case dryRun:
		// dry-run 无副作用，不需要确认也不要求 --yes（故事 9）
	case hasElevated:
		// UAC 授权框即用户确认（故事 12）：交互模式提示后直接提权，脚本模式需 --yes
		switch {
		case assumeYes:
		case d.isTTY && d.in != nil:
			fmt.Fprintln(d.out, "目标需要管理员权限，将弹出 UAC 授权框确认…")
		default:
			fmt.Fprintln(d.errW, "kill: 目标需要管理员权限。请以管理员身份运行，或在交互模式确认后重试（脚本模式需 --yes）")
			return 1
		}
		return runKillElevated(d, targets)
	case assumeYes:
		// 已显式授权，直接执行
	case d.isTTY && d.in != nil:
		opts.Confirm = func([]core.Occupancy) bool { return confirmPrompt(d, rows) }
	default:
		fmt.Fprintln(d.errW, "kill: 脚本模式（stdin 非终端）需要 --yes 才会结束进程，本次拒绝执行")
		return 1
	}

	rep := d.terminator.Terminate(targets, opts)
	if rep.DryRun {
		fmt.Fprintln(d.out, "将结束以下进程（--dry-run 预览，未执行任何终止）:")
		for _, r := range rep.Results {
			fmt.Fprintf(d.out, "  PID %d  %s  端口 %d\n", r.PID, r.ProcessName, r.Port)
		}
		return 0
	}
	ok := true
	for _, r := range rep.Results {
		switch {
		case r.Skipped:
			fmt.Fprintf(d.out, "已跳过 PID %d (%s)\n", r.PID, r.ProcessName)
		case r.Refused:
			fmt.Fprintf(d.out, "PID %d (%s) %v\n", r.PID, r.ProcessName, r.Err)
			ok = false
		case r.Err != nil:
			fmt.Fprintf(d.out, "PID %d (%s) 失败: %v\n", r.PID, r.ProcessName, r.Err)
			ok = false
		case r.Killed:
			mode := "强杀"
			if r.Graceful {
				mode = "优雅"
			}
			note := ""
			if r.Note != "" {
				note = "（" + r.Note + "）"
			}
			fmt.Fprintf(d.out, "PID %d (%s) 已结束 [%s]%s\n", r.PID, r.ProcessName, mode, note)
		}
	}
	for _, rc := range rep.Recheck {
		if rc.Released {
			fmt.Fprintf(d.out, "端口 %d 已释放\n", rc.Port)
		} else {
			fmt.Fprintf(d.out, "端口 %d 仍被占用\n", rc.Port)
			ok = false
		}
	}
	if !ok {
		return 1
	}
	return 0
}

// runKillElevated 经 UAC 提升副本执行终止并回传报告（授权框即用户确认）。
func runKillElevated(d killDeps, targets []core.Occupancy) int {
	portSeen := map[uint16]bool{}
	var ports []uint16
	for _, tg := range targets {
		if !portSeen[tg.Port] {
			portSeen[tg.Port] = true
			ports = append(ports, tg.Port)
		}
	}
	rep, err := elevate.RunElevatedKill(ports)
	if err != nil {
		fmt.Fprintln(d.errW, "kill:", err)
		return 1
	}
	ok := true
	for _, line := range core.ReportLines(rep) {
		fmt.Fprintln(d.out, line)
	}
	for _, r := range rep.Results {
		if r.Refused || r.Err != nil {
			ok = false
		}
	}
	for _, rc := range rep.Recheck {
		if !rc.Released {
			ok = false
		}
	}
	if !ok {
		return 1
	}
	return 0
}

func confirmPrompt(d killDeps, rows []core.VerboseRow) bool {
	fmt.Fprintln(d.out, "将结束以下进程:")
	seen := map[int32]bool{}
	for _, r := range rows {
		if seen[r.PID] {
			continue
		}
		seen[r.PID] = true
		fmt.Fprintf(d.out, "  PID %d  %s  %s\n", r.PID, r.ProcessName, r.Exe)
	}
	fmt.Fprint(d.out, "确认结束? [y/N] ")
	line, err := bufio.NewReader(d.in).ReadString('\n')
	if err != nil {
		fmt.Fprintln(d.out)
		return false
	}
	answer := strings.ToLower(strings.TrimSpace(line))
	return answer == "y" || answer == "yes"
}

func isTerminal(f *os.File) bool {
	return term.IsTerminal(int(f.Fd()))
}
