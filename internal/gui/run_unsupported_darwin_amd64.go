//go:build darwin && amd64

package gui

import (
	"fmt"
	"os"

	"portsight/internal/i18n"
)

// Run：go-gui v0.101.0 的 macOS 后端仅支持 arm64（Intel Mac 不支持，链接期即拒绝）。
// darwin/amd64 构建只提供 CLI 子命令；GUI 请求在此给出明确指引而非编译失败。
func Run(version string, relaunchWait bool) int {
	fmt.Fprintln(os.Stderr, i18n.T("portsight %s GUI 暂不支持 macOS Intel（go-gui 框架仅支持 Apple Silicon）。", version))
	fmt.Fprintln(os.Stderr, i18n.T("CLI 子命令仍然可用：portsight list / info <端口> / kill <端口>"))
	return 1
}
