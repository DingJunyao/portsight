// guismoke 把 portsight 的 GUI 主视图离线渲染成 PNG，用于排版调试与视觉回归。
// 用法: go run ./cmd/guismoke <out.png> [windows|macos|gnome]
// 第二个参数指定主题样式预览（缺省按宿主平台自动选择）。
// darwin/amd64 无 go-gui 视图层（internal/gui 为 CLI 桩），排除构建。
//
//go:build !(darwin && amd64)

package main

import (
	"fmt"
	"os"

	"github.com/go-gui-org/go-gui/gui/backend/soft"

	"portsight/internal/gui"
)

func main() {
	if len(os.Args) < 2 || len(os.Args) > 3 {
		fmt.Fprintln(os.Stderr, "usage: guismoke <out.png> [windows|macos|gnome]")
		os.Exit(2)
	}
	style := ""
	if len(os.Args) == 3 {
		style = os.Args[2]
	}
	w := gui.DebugWindowStyle("dev", style)
	if err := soft.RenderToPNG(w, 2, os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "render:", err)
		os.Exit(1)
	}
	fmt.Println("written", os.Args[1])
}
