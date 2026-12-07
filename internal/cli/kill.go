package cli

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"portsight/internal/core"
	"portsight/internal/elevate"
	"portsight/internal/i18n"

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

// killTarget 一次 kill 的目标：占用条目 + 已知时的路径/命令行（确认时展示）。
type killTarget struct {
	occ     core.Occupancy
	exe     string
	cmdline string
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
			fmt.Fprintln(d.errW, i18n.T("kill: 无效参数 %q（端口 1-65535，或 --yes/--dry-run）", a))
			return 1
		}
		ports = append(ports, uint16(n))
	}
	if len(ports) == 0 {
		fmt.Fprintln(d.errW, i18n.T("kill: 需要端口参数，如 portsight kill 8080"))
		return 1
	}

	rows, err := d.lister.ListVerbose(core.OccupancyFilter{Ports: ports, Scope: core.Listen})
	if err != nil {
		fmt.Fprintln(d.errW, "kill:", err)
		return 1
	}
	if len(rows) == 0 {
		for _, p := range ports {
			fmt.Fprintln(d.out, i18n.T("端口 %d 无占用", p))
		}
		return 0
	}
	targets := killTargetsFromRows(rows)

	var opts core.TerminateOptions
	opts.GraceTimeout = d.graceTimeout
	opts.ForceTimeout = d.forceTimeout
	opts.DryRun = dryRun

	switch {
	case dryRun:
		// dry-run 无副作用，不做任何提权，只预览（故事 9）
		return previewKill(d, targets)
	case needsElevation(targets):
		// 需提权目标（故事 11-13）：先补全/确认具体进程，再交提权副本按 PID 执行
		return runKillElevatedFlow(d, targets, assumeYes)
	case assumeYes:
		// 已显式授权，直接执行
	case d.isTTY && d.in != nil:
		opts.Confirm = func([]core.Occupancy) bool { return confirmPrompt(d, rows) }
	default:
		fmt.Fprintln(d.errW, i18n.T("kill: 脚本模式（stdin 非终端）需要 --yes 才会结束进程，本次拒绝执行"))
		return 1
	}

	rep := d.terminator.Terminate(occupancies(targets), opts)
	return reportKill(d, rep, opts.DryRun)
}

// killTargetsFromRows 把宽表行折叠成目标列表（同 PID + 端口只留一条，双栈地址合一）。
func killTargetsFromRows(rows []core.VerboseRow) []killTarget {
	seen := map[core.Occupancy]bool{}
	var out []killTarget
	for _, r := range rows {
		key := core.Occupancy{PID: r.PID, Port: r.Port, Protocol: r.Protocol}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, killTarget{occ: r.Occupancy, exe: r.Exe, cmdline: r.Cmdline})
	}
	return out
}

func occupancies(targets []killTarget) []core.Occupancy {
	out := make([]core.Occupancy, len(targets))
	for i, t := range targets {
		out[i] = t.occ
	}
	return out
}

// needsElevation 目标里有没有当前权限处理不了的条目。
// PID 认不出（≤0）也走提权：先提权识别身份，绝不对 PID 0 动手。
func needsElevation(targets []killTarget) bool {
	for _, t := range targets {
		if t.occ.PID <= 0 {
			return true
		}
		if core.RefuseReason(t.occ.PID) == "" && t.occ.NeedsElevation {
			return true
		}
	}
	return false
}

// previewKill dry-run 预览：只展示目标，不提权、不发信号。
func previewKill(d killDeps, targets []killTarget) int {
	fmt.Fprintln(d.out, i18n.T("将结束以下进程（--dry-run 预览，未执行任何终止）:"))
	seen := map[int32]bool{}
	var unknown []uint16
	unknownSeen := map[uint16]bool{}
	for _, t := range targets {
		if t.occ.PID <= 0 {
			if !unknownSeen[t.occ.Port] {
				unknownSeen[t.occ.Port] = true
				unknown = append(unknown, t.occ.Port)
			}
			continue
		}
		if seen[t.occ.PID] {
			continue
		}
		seen[t.occ.PID] = true
		name := cliName(t.occ.ProcessName, t.occ.NeedsElevation)
		fmt.Fprintln(d.out, i18n.T("  PID %d  %s  端口 %d", t.occ.PID, name, t.occ.Port))
	}
	for _, p := range unknown {
		fmt.Fprintln(d.out, i18n.T("  端口 %d 的占用进程需提权识别（--dry-run 不执行提权）", p))
	}
	return 0
}

// runKillElevatedFlow 需提权目标的完整流程：
//  1. 身份未知（PID ≤ 0，Linux 普通用户典型态）→ 先提权读取进程详情补全身份；
//  2. 展示具体目标（PID/进程名/路径/命令行）并请用户确认（--yes 视为已确认）；
//  3. 弹系统授权框，把确认过的 PID+端口 交给提升副本执行——副本只杀
//     「该 PID 此刻仍占用该端口」的目标，绝不按裸端口杀。
func runKillElevatedFlow(d killDeps, targets []killTarget, assumeYes bool) int {
	interactive := d.isTTY && d.in != nil

	// 第一步：身份未知时先提权识别（--yes 视为同意识别）。
	if hasUnknownIdentity(targets) {
		if !assumeYes {
			if !interactive {
				fmt.Fprintln(d.errW, i18n.T("kill: 目标进程身份需要管理员权限识别。请在交互模式确认，或加 --yes（脚本模式）后重试"))
				return 1
			}
			unk := unknownPorts(targets)
			fmt.Fprintln(d.out, i18n.T("以下端口的占用进程需要管理员权限才能识别：%s", portList(unk)))
			if !askYes(d.out, d.in, i18n.T("提权识别进程信息? [y/N] ")) {
				fmt.Fprintln(d.out, i18n.T("已取消"))
				return 1
			}
		}
		resolved, err := elevate.RunElevatedDetails(unknownPorts(targets))
		if err != nil {
			fmt.Fprintln(d.errW, "kill:", err)
			fmt.Fprintln(d.errW, elevate.SudoHint())
			return 1
		}
		targets = mergeResolvedTargets(d, targets, resolved)
		if len(targets) == 0 {
			fmt.Fprintln(d.out, i18n.T("端口占用已变化，没有可结束的目标"))
			return 0
		}
	}

	// 第二步：确认具体进程（--yes 跳过；脚本模式必须 --yes）。
	if !assumeYes {
		if !interactive {
			fmt.Fprintln(d.errW, i18n.T("kill: 目标需要管理员权限。请在交互模式确认后重试，或加 --yes（脚本模式）"))
			return 1
		}
		printKillTargets(d, targets)
		if !askYes(d.out, d.in, i18n.T("确认结束? [y/N] ")) {
			fmt.Fprintln(d.out, i18n.T("已取消"))
			return 1
		}
	} else {
		// --yes 也要留下将杀目标的记录，便于事后核对。
		printKillTargets(d, targets)
	}

	// 第三步：提权执行已确认目标。
	fmt.Fprintln(d.out, elevate.AuthNotice())
	rep, err := elevate.RunElevatedKill(occupancies(targets))
	if err != nil {
		fmt.Fprintln(d.errW, "kill:", err)
		return 1
	}
	return reportKill(d, rep, false)
}

// hasUnknownIdentity 有没有认不出 PID 的目标。
func hasUnknownIdentity(targets []killTarget) bool {
	for _, t := range targets {
		if t.occ.PID <= 0 {
			return true
		}
	}
	return false
}

func unknownPorts(targets []killTarget) []uint16 {
	seen := map[uint16]bool{}
	var out []uint16
	for _, t := range targets {
		if t.occ.PID <= 0 && !seen[t.occ.Port] {
			seen[t.occ.Port] = true
			out = append(out, t.occ.Port)
		}
	}
	return out
}

func portList(ports []uint16) string {
	parts := make([]string, len(ports))
	for i, p := range ports {
		parts[i] = strconv.Itoa(int(p))
	}
	return strings.Join(parts, ", ")
}

// mergeResolvedTargets 用提权读到的详情替换身份未知的目标；
// 端口占用已变化（提权后仍认不出）的条目丢弃并告知。
func mergeResolvedTargets(d killDeps, targets []killTarget, details []core.ProcessDetail) []killTarget {
	byPort := map[uint16][]core.ProcessDetail{}
	for _, dt := range details {
		byPort[dt.Port] = append(byPort[dt.Port], dt)
	}
	var out []killTarget
	seen := map[core.Occupancy]bool{}
	missing := map[uint16]bool{}
	for _, t := range targets {
		if t.occ.PID > 0 {
			if !seen[t.occ] {
				seen[t.occ] = true
				out = append(out, t)
			}
			continue
		}
		found := false
		for _, dt := range byPort[t.occ.Port] {
			key := core.Occupancy{PID: dt.PID, Port: dt.Port, Protocol: dt.Protocol}
			if seen[key] {
				continue
			}
			seen[key] = true
			found = true
			out = append(out, killTarget{occ: dt.Occupancy, exe: dt.Exe, cmdline: dt.Cmdline})
		}
		if !found {
			missing[t.occ.Port] = true
		}
	}
	for p := range missing {
		fmt.Fprintln(d.out, i18n.T("端口 %d 的占用已变化（提权后仍无法识别），已跳过", p))
	}
	return out
}

// printKillTargets 按进程合并展示将要结束的目标（故事 6：确认列表按进程合并）。
func printKillTargets(d killDeps, targets []killTarget) {
	fmt.Fprintln(d.out, i18n.T("将结束以下进程:"))
	seen := map[int32]bool{}
	for _, t := range targets {
		if seen[t.occ.PID] {
			continue
		}
		seen[t.occ.PID] = true
		fmt.Fprintln(d.out, i18n.T("  PID %d  %s  端口 %d", t.occ.PID, t.occ.ProcessName, t.occ.Port))
		if t.exe != "" {
			fmt.Fprintln(d.out, i18n.T("    路径: %s", t.exe))
		}
		if t.cmdline != "" {
			fmt.Fprintln(d.out, i18n.T("    命令行: %s", t.cmdline))
		}
	}
}

// reportKill 输出终止报告（本地执行与提权执行共用），返回退出码。
func reportKill(d killDeps, rep core.TerminateReport, dryRun bool) int {
	if dryRun {
		fmt.Fprintln(d.out, i18n.T("将结束以下进程（--dry-run 预览，未执行任何终止）:"))
		for _, r := range rep.Results {
			fmt.Fprintln(d.out, i18n.T("  PID %d  %s  端口 %d", r.PID, r.ProcessName, r.Port))
		}
		return 0
	}
	for _, line := range core.ReportLines(rep) {
		fmt.Fprintln(d.out, line)
	}
	ok := true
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
	fmt.Fprintln(d.out, i18n.T("将结束以下进程:"))
	seen := map[int32]bool{}
	for _, r := range rows {
		if seen[r.PID] {
			continue
		}
		seen[r.PID] = true
		fmt.Fprintln(d.out, i18n.T("  PID %d  %s  %s", r.PID, r.ProcessName, r.Exe))
	}
	return askYes(d.out, d.in, i18n.T("确认结束? [y/N] "))
}

// askYes 交互确认（脚本模式不会走到这里；调用方先判定 isTTY）。
// 用 Fscanln 逐字节读取，避免 bufio 缓冲吞掉同一输入流里的下一次确认。
func askYes(out io.Writer, in io.Reader, prompt string) bool {
	fmt.Fprint(out, prompt)
	var answer string
	if _, err := fmt.Fscanln(in, &answer); err != nil {
		fmt.Fprintln(out)
		return false
	}
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes"
}
