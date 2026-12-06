//go:build linux && arm64

package gui

import "os"

// Linux arm64 的 GUI 默认走 CPU 渲染器。
//
// 树莓派 5 等常见 ARM SBC 的 Mesa 驱动（V3D 等）只支持到 OpenGL 3.1，
// 打不出 go-gui 要求的 GL 3.3 core 上下文：框架探针把「EGL 能打开但建
// 上下文失败」当作不确定仍选 GL，窗口初始化时必然失败并直接退出
// （eglCreateContext(3.3 core) failed, error 0x3009）。CPU 渲染器对
// 本工具的表格界面足够流畅，因此 arm64 上默认 soft；
// 显式设置 GOGUI_RENDERER=gl 可恢复探测 GPU 的默认行为。
func ensureDefaultRenderer() {
	if os.Getenv(rendererEnvVar) == "" {
		os.Setenv(rendererEnvVar, rendererSoft)
	}
}

const (
	rendererEnvVar = "GOGUI_RENDERER"
	rendererSoft   = "soft"
)
