//go:build !(linux && arm64)

package gui

// ensureDefaultRenderer 其余平台不干预渲染器选择：
// go-gui 的自动探测（GL_RENDERER / EGL 探针）已覆盖虚拟机、llvmpipe 等场景。
func ensureDefaultRenderer() {}
