package main

import (
	"fmt"
	"os"

	"portsight/internal/app"
	"portsight/internal/cli"
	"portsight/internal/elevate"
	"portsight/internal/gui"
	"portsight/internal/i18n"
)

var version = "v0.1.0"

func main() {
	args := os.Args[1:]
	// 提权子进程模式：执行任务后退出，不进入主界面（结果经临时文件回传）。
	// 结果路径走第二个可选参数：任务文件本身读不出来时，失败原因也有处可写。
	// ExecuteJob 出错（含写不出结果）必须打 stderr 并非零退出：父进程靠
	// 子进程输出生成诊断摘要，静默退出只会留下空结果黑盒。
	if len(args) >= 2 && args[0] == "--elevated-run" {
		var resultPath string
		if len(args) >= 3 {
			resultPath = args[2]
		}
		if err := elevate.ExecuteJob(args[1], resultPath); err != nil {
			fmt.Fprintln(os.Stderr, i18n.T("提权任务失败: %v", err))
			os.Exit(1)
		}
		os.Exit(0)
	}
	// 常驻提权代理模式：首次提权经系统授权框拉起，之后查看/结束经 IPC 复用，
	// 不再逐操作弹框；父进程退出或空闲 10 分钟自动消亡
	if len(args) >= 2 && args[0] == "--elevated-agent" {
		if err := elevate.RunAgent(args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, i18n.T("提权代理失败: %v", err))
			os.Exit(1)
		}
		os.Exit(0)
	}
	// 提权重启标记：由提权前的旧实例拉起，等待旧实例释放单实例锁后进入 GUI
	relaunchWait := false
	if len(args) > 0 && args[0] == "--elevated-relaunch" {
		relaunchWait = true
		args = args[1:]
	}
	mode, _ := app.DecideMode(args)
	if mode == app.ModeGUI {
		os.Exit(gui.Run(version, relaunchWait))
	}
	fixConsole()
	os.Exit(run(args, relaunchWait))
}

func run(args []string, relaunchWait bool) int {
	mode, sub := app.DecideMode(args)
	switch mode {
	case app.ModeGUI:
		return gui.Run(version, relaunchWait)
	case app.ModeCLI:
		return cli.Run(sub, args[1:])
	case app.ModeVersion:
		fmt.Printf("portsight %s\n", version)
		return 0
	case app.ModeHelp:
		printHelp()
		return 0
	default:
		fmt.Fprintf(os.Stderr, "%s\n\n", i18n.T("未知命令 %q", sub))
		printHelp()
		return 2
	}
}

func printHelp() {
	fmt.Print(i18n.T(`portsight — 查看端口占用并结束进程

用法:
  portsight                  打开 GUI 窗口
  portsight gui              同上
  portsight list [端口...]    列出端口占用（-v 宽表，--json，--connections/--all）
  portsight info <端口...>    下钻进程详情：路径、命令行、启动时间、父进程
  portsight kill <端口...>    结束占用端口的进程（先优雅后强杀；脚本模式需 --yes；--dry-run 仅预览）
  portsight --version        显示版本
  portsight --help           显示本帮助
`))
}
