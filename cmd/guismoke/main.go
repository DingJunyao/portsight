// guismoke 把 portsight 的 GUI 主视图离线渲染成 PNG，用于排版调试与视觉回归。
// 用法: go run ./cmd/guismoke <out.png>
package main

import (
	"fmt"
	"os"

	"github.com/go-gui-org/go-gui/gui/backend/soft"

	"portsight/internal/gui"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: guismoke <out.png>")
		os.Exit(2)
	}
	w := gui.DebugWindow("dev")
	if err := soft.RenderToPNG(w, 2, os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "render:", err)
		os.Exit(1)
	}
	fmt.Println("written", os.Args[1])
}
