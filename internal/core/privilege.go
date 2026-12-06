package core

// CurrentIsAdmin 报告当前进程是否已具备管理员权限（Windows 提权令牌 / Unix euid==0）。
// 包级变量供测试注入 fake（AGENTS：提权/拒杀路径用包级变量注入）。
var CurrentIsAdmin = platformIsAdmin
