//go:build windows

package core

import "golang.org/x/sys/windows"

// platformIsAdmin Windows 实现：当前进程令牌是否经 UAC 提升。
// 提升后可结束其他用户（含 SYSTEM）进程，无需再走提权路径。
func platformIsAdmin() bool {
	tok, err := windows.OpenCurrentProcessToken()
	if err != nil {
		return false
	}
	defer tok.Close()
	return tok.IsElevated()
}
