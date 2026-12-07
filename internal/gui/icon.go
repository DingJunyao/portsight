package gui

import (
	"portsight/assets"
)

// 应用图标（512px PNG，构建期内嵌）：随 WindowCfg.IconPNG 交给框架设为
// 窗口/任务栏图标（Windows WM_SETICON、X11 _NET_WM_ICON、macOS Dock）。
var appIconPNG = assets.IconPNG
