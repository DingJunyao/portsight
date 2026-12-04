package core

type Protocol string

const (
	TCP Protocol = "tcp"
	UDP Protocol = "udp"
)

// Scope 控制「占用」的展示范围（见 CONTEXT.md）。
type Scope int

const (
	// Listen 只报监听占用：TCP LISTEN + 已绑定 UDP。
	Listen Scope = iota
	// WithConnections 在监听之外增加活跃连接（ESTABLISHED 等）。
	WithConnections
	// All 展示全部套接字状态。
	All
)

type OccupancyFilter struct {
	Ports []uint16
	Scope Scope
}

// Occupancy 是占用列表的一行。
type Occupancy struct {
	Port           uint16
	Protocol       Protocol
	PID            int32
	ProcessName    string
	User           string
	Addr           string
	NeedsElevation bool
}
