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
	// 提权子进程模式：执行任务后退出，不进入主界面（结果经临时文件回传）
	if len(args) >= 2 && args[0] == "--elevated-run" {
		elevate.ExecuteJob(args[1])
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
