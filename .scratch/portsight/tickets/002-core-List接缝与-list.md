# 002 core.List 接缝与 portsight list

**Blocked by**: 001

## 目标
`portsight list [port...]` 真实工作：列出全部「占用」（监听）条目的五列信息表格，内核 List 接缝成形。

## 涉及层
- [x] 逻辑层：core 定义 `Occupancy` / `OccupancyFilter` / `OccupancyScope(Listen)`；平台监听枚举实现（gopsutil 或原生 API，实现时定）；进程信息补全（进程名、所属用户、监听地址）；`NeedsElevation` 初判（非当前用户/系统会话）
- [x] UI层：CLI list 人读表格（交互模式含表头、对齐稳定）；退出码契约：0 正常（含空）、1 出错
- [x] 测试：fake 进程表注入的内核单测；真机冒烟：起监听子进程 → list 可见 → 进程结束后消失

## 验收标准
- 规格故事 1、2 通过（见 docs/specs/2026-12-04-portsight-v1.md §3）
- 指定端口无占用时输出明确空态提示、退出码 0
- 内核单测不依赖真机端口状态
