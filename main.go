package main

import (
	"fmt"
	"os"

	"portsight/internal/app"
	"portsight/internal/cli"
	"portsight/internal/elevate"
	"portsight/internal/gui"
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
			fmt.Fprintf(os.Stderr, "提权任务失败: %v\n", err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	mode, _ := app.DecideMode(args)
	if mode == app.ModeGUI {
		os.Exit(gui.Run(version))
	}
	fixConsole()
	os.Exit(run(args))
}

func run(args []string) int {
	mode, sub := app.DecideMode(args)
	switch mode {
	case app.ModeGUI:
		return gui.Run(version)
	case app.ModeCLI:
		return cli.Run(sub, args[1:])
	case app.ModeVersion:
		fmt.Printf("portsight %s\n", version)
		return 0
	case app.ModeHelp:
		printHelp()
		return 0
	default:
		fmt.Fprintf(os.Stderr, "未知命令 %q\n\n", sub)
		printHelp()
		return 2
	}
}

func printHelp() {
	fmt.Print(`portsight — 查看端口占用并结束进程

用法:
  portsight                  打开 GUI 窗口
  portsight gui              同上
  portsight list [端口...]    列出端口占用（-v 宽表，--json，--connections/--all）
  portsight info <端口...>    下钻进程详情：路径、命令行、启动时间、父进程
  portsight kill <端口...>    结束占用端口的进程（先优雅后强杀；脚本模式需 --yes；--dry-run 仅预览）
  portsight --version        显示版本
  portsight --help           显示本帮助
`)
}
