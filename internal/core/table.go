package core

import (
	"github.com/shirou/gopsutil/v4/net"
)

// SocketRow 是套接字表的原始一行，由平台实现填充。
type SocketRow struct {
	Protocol  Protocol
	LocalAddr string
	LocalPort uint16
	State     string
	PID       int32
}

// TableReader 隔离平台套接字枚举，测试注入 fake 实现。
type TableReader interface {
	Read() ([]SocketRow, error)
}

// gopsTable 基于 gopsutil 的跨平台套接字表实现。
type gopsTable struct{}

func (gopsTable) Read() ([]SocketRow, error) {
	var rows []SocketRow
	for _, proto := range []string{"tcp", "udp"} {
		conns, err := net.Connections(proto)
		if err != nil {
			return nil, err
		}
		p := Protocol(proto)
		for _, c := range conns {
			if c.Laddr.IP == "" {
				continue
			}
			rows = append(rows, SocketRow{
				Protocol:  p,
				LocalAddr: c.Laddr.IP,
				LocalPort: uint16(c.Laddr.Port),
				State:     c.Status,
				PID:       c.Pid,
			})
		}
	}
	return rows, nil
}
