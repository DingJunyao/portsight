package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"

	"portsight/internal/core"
	"portsight/internal/elevate"
	"portsight/internal/i18n"

	"golang.org/x/term"
)

type infoDeps struct {
	lister    *core.Lister
	in        io.Reader // 提权确认的输入源；nil 或非终端时按脚本模式处理
	isTTY     bool
	out, errW io.Writer
}

func runInfo(args []string) int {
	d := infoDeps{
		lister: core.DefaultLister,
		in:     os.Stdin,
		isTTY:  term.IsTerminal(int(os.Stdin.Fd())),
		out:    os.Stdout,
		errW:   os.Stderr,
	}
	return runInfoWith(d, args)
}

// parseInfoArgs 解析 info 的参数：--json + 一个或多个端口。
func parseInfoArgs(args []string) (ports []uint16, jsonOut bool, err error) {
	for _, a := range args {
		if a == "--json" {
			jsonOut = true
			continue
		}
		n, perr := strconv.ParseUint(a, 10, 16)
		if perr != nil || n == 0 {
			return nil, false, errors.New(i18n.T("无效参数 %q（应为端口 1-65535）", a))
		}
		ports = append(ports, uint16(n))
	}
	if len(ports) == 0 {
		return nil, false, errors.New(i18n.T("需要端口参数，如 portsight info 8080"))
	}
	return ports, jsonOut, nil
}

// runInfoWith info 下钻：权限受限的条目在交互模式下询问提权补全（故事 11/12）；
// 脚本模式不弹提示，只输出已有信息并在 stderr 提示 sudo 重试。
func runInfoWith(d infoDeps, args []string) int {
	ports, jsonOut, err := parseInfoArgs(args)
	if err != nil {
		fmt.Fprintln(d.errW, "info:", err)
		return 1
	}
	var all []core.ProcessDetail
	missing := 0
	for _, p := range ports {
		details, err := d.lister.Info(p)
		if err != nil {
			fmt.Fprintln(d.errW, "info:", err)
			return 1
		}
		if len(details) == 0 {
			fmt.Fprintln(d.out, i18n.T("端口 %d 无占用", p))
			missing++
			continue
		}
		all = append(all, details...)
	}
	if missing == len(ports) {
		return 2
	}

	if !jsonOut {
		all = completeRestricted(d, all)
	}

	if jsonOut {
		d.out.Write(core.DetailsJSON(all))
		fmt.Fprintln(d.out)
	} else {
		fmt.Fprint(d.out, renderInfo(all))
	}
	if !jsonOut && hasRestricted(all) && !core.CurrentIsAdmin() {
		fmt.Fprintln(d.errW, elevate.RunAsHint(portCommand(ports)))
	}
	return 0
}

// portCommand 还原 info 的可重跑命令形态（如 `portsight info 11434`）。
func portCommand(ports []uint16) string {
	return "portsight info " + portList(ports)
}

// hasRestricted 详情里还有权限受限（认不出/动不了）的条目。
func hasRestricted(details []core.ProcessDetail) bool {
	for _, d := range details {
		if d.NeedsElevation {
			return true
		}
	}
	return false
}

// completeRestricted 交互模式下对受限条目询问一次提权补全；
// 拒绝或失败都不丢弃已有信息，只是不再假装完整（故事 12：明确报告）。
func completeRestricted(d infoDeps, all []core.ProcessDetail) []core.ProcessDetail {
	restricted := map[uint16]bool{}
	var ports []uint16
	for _, dt := range all {
		if dt.NeedsElevation && !restricted[dt.Port] {
			restricted[dt.Port] = true
			ports = append(ports, dt.Port)
		}
	}
	if len(ports) == 0 || core.CurrentIsAdmin() {
		return all
	}
	// 脚本模式（stdin 非终端）绝不弹授权框（CONTEXT：脚本模式禁交互提示）：
	// 保留已有信息，输出后由 stderr 提示 sudo 重试。
	if !d.isTTY || d.in == nil {
		return all
	}
	fmt.Fprintf(d.out, "%s\n", i18n.T("以下端口的进程信息需要管理员权限获取：%s", portList(ports)))
	if !askYes(d.out, d.in, i18n.T("提权查看完整详情? [y/N] ")) {
		return all // 拒绝：输出已有信息，stderr 会给出 sudo 提示
	}
	resolved, err := elevate.RunElevatedDetails(ports)
	if err != nil {
		fmt.Fprintln(d.errW, "info:", err)
		fmt.Fprintln(d.errW, elevate.SudoHint())
		return all
	}
	return mergeInfoDetails(all, resolved)
}

// mergeInfoDetails 用提权详情替换同端口的受限条目；识别不出（占用已变化）的保留原样。
func mergeInfoDetails(all, resolved []core.ProcessDetail) []core.ProcessDetail {
	byPort := map[uint16][]core.ProcessDetail{}
	for _, dt := range resolved {
		byPort[dt.Port] = append(byPort[dt.Port], dt)
	}
	out := make([]core.ProcessDetail, 0, len(all))
	for _, dt := range all {
		if rep, ok := byPort[dt.Port]; ok && len(rep) > 0 {
			out = append(out, rep...)
			continue
		}
		out = append(out, dt)
	}
	return out
}
