package core

import "github.com/shirou/gopsutil/v4/process"

func pidAlive(pid int32) bool {
	ok, err := process.PidExists(pid)
	return err == nil && ok
}
