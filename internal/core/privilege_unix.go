//go:build !windows

package core

import "os"

// platformIsAdmin Unix 实现：root（euid 0）可以查看并结束任何进程。
func platformIsAdmin() bool {
	return os.Geteuid() == 0
}
