// Package assets 集中存放应用图标资产：内嵌的运行时窗口图标（GUI 任务栏/
// 标题栏/Dock 用），供 internal/gui 经 go:embed 带入单二进制。
package assets

import _ "embed"

// IconPNG 512px 应用图标的 PNG 字节（icongen 生成，构建期内嵌）。
//
//go:embed icon.png
var IconPNG []byte
