package cli

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"

	"portsight/internal/core"
	"portsight/internal/i18n"
)

type listOpts struct {
	ports   []uint16
	scope   core.Scope
	jsonOut bool
	verbose bool
}

// parseListArgs 把 list 的参数切成端口与开关，未知开关一律报错。
func parseListArgs(args []string) (listOpts, error) {
	opts := listOpts{scope: core.Listen}
	for _, a := range args {
		switch a {
		case "--connections":
			opts.scope = core.WithConnections
		case "--all":
			opts.scope = core.All
		case "--json":
			opts.jsonOut = true
		case "-v", "--verbose":
			opts.verbose = true
		default:
			n, err := strconv.ParseUint(a, 10, 16)
			if err != nil || n == 0 {
				return opts, fmt.Errorf("无效参数 %q（端口 1-65535，或 --connections/--all/--json/-v）", a)
			}
			opts.ports = append(opts.ports, uint16(n))
		}
	}
	return opts, nil
}

// renderList 输出精简五列表格。
func renderList(entries []core.Occupancy) string {
	var b strings.Builder
	w := tabwriter.NewWriter(&b, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, i18n.T("端口\t协议\t进程名\tPID\t用户\t监听地址"))
	for _, o := range entries {
		fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\t%s\n", o.Port, o.Protocol, cliName(o.ProcessName, o.NeedsElevation), pidCell(o.PID), o.User, o.Addr)
	}
	w.Flush()
	return b.String()
}

// renderVerbose 输出 -v 八列宽表（含路径与命令行）。
func renderVerbose(rows []core.VerboseRow) string {
	var b strings.Builder
	w := tabwriter.NewWriter(&b, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, i18n.T("端口\t协议\t进程名\tPID\t用户\t监听地址\t路径\t命令行"))
	for _, r := range rows {
		fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			r.Port, r.Protocol, cliName(r.ProcessName, r.NeedsElevation), pidCell(r.PID), r.User, r.Addr, r.Exe, r.Cmdline)
	}
	w.Flush()
	return b.String()
}

// pidCell PID 列显示：认不出属主时显示 ?，不输出误导性的 0。
func pidCell(pid int32) string {
	if pid <= 0 {
		return "?"
	}
	return strconv.Itoa(int(pid))
}

// renderInfo 输出 info 下钻详情卡（按进程合并，多地址一行）。
// 各标签行以空格手工对齐到同一列（全角标签按两列宽计）。
func renderInfo(details []core.ProcessDetail) string {
	var b strings.Builder
	for i, d := range details {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "%s\n", i18n.T("端口 %d (%s)", d.Port, d.Protocol))
		fmt.Fprintf(&b, "%s\n", i18n.T("  进程名:    %s", d.ProcessName))
		fmt.Fprintf(&b, "%s\n", i18n.T("  PID:       %s", pidCell(d.PID)))
		fmt.Fprintf(&b, "%s\n", i18n.T("  用户:      %s", d.User))
		fmt.Fprintf(&b, "%s\n", i18n.T("  监听地址:  %s", strings.Join(d.Addrs, ", ")))
		fmt.Fprintf(&b, "%s\n", i18n.T("  路径:      %s", d.Exe))
		fmt.Fprintf(&b, "%s\n", i18n.T("  命令行:    %s", d.Cmdline))
		fmt.Fprintf(&b, "%s\n", i18n.T("  启动时间:  %s", core.FormatTime(d.StartTime)))
		parent := "-"
		if d.ParentPID > 0 {
			parent = fmt.Sprintf("%d (%s)", d.ParentPID, d.ParentName)
		}
		fmt.Fprintf(&b, "%s\n", i18n.T("  父进程:    %s", parent))
	}
	return b.String()
}

// cliName 需提权条目在列表里带标记（故事 11）。
func cliName(name string, needsElevation bool) string {
	if needsElevation {
		return name + " " + i18n.T("[需提权]")
	}
	return name
}

func runList(args []string) int {
	opts, err := parseListArgs(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, "list:", err)
		return 1
	}
	filter := core.OccupancyFilter{Ports: opts.ports, Scope: opts.scope}
	if opts.verbose {
		rows, err := core.DefaultLister.ListVerbose(filter)
		if err != nil {
			fmt.Fprintln(os.Stderr, "list:", err)
			return 1
		}
		if len(rows) == 0 {
			fmt.Println(i18n.T("无占用"))
			return 0
		}
		if opts.jsonOut {
			os.Stdout.Write(core.VerboseRowsJSON(rows))
			fmt.Println()
		} else {
			fmt.Print(renderVerbose(rows))
		}
		return 0
	}
	entries, err := core.List(filter)
	if err != nil {
		fmt.Fprintln(os.Stderr, "list:", err)
		return 1
	}
	if len(entries) == 0 {
		fmt.Println(i18n.T("无占用"))
		return 0
	}
	if opts.jsonOut {
		os.Stdout.Write(core.OccupanciesJSON(entries))
		fmt.Println()
	} else {
		fmt.Print(renderList(entries))
	}
	return 0
}
