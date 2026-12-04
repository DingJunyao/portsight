# 004 core.Terminate 与 portsight kill

**Blocked by**: 002

## 目标
`portsight kill <port...>` 端到端可用：确认 → 优雅 → 约 3 秒 → 强杀 → 复查端口并报告。

## 涉及层
- [x] 逻辑层：core `Terminate(targets, opts)` + `TerminateReport`；优雅信号（Unix SIGTERM / Windows GUI 程序 WM_CLOSE）→ 超时自动强杀（SIGKILL / `taskkill /F /T` 连带子进程树）；结束后复查端口释放；`Confirm` 回调注入点（前端提供确认逻辑）
- [x] UI层：TTY 检测分流——交互模式展示目标（PID + 进程名 + 路径）后 y/N 确认；脚本模式无 `--yes` 立即拒绝（非零退出、绝不挂起）；`--yes` 跳过确认；无占用幂等成功（退出码 0）
- [x] 测试：真实子进程终止冒烟（TERM 可退出的进程走优雅路径、顽固进程被强杀）；TTY 分流单测

## 验收标准
- 规格故事 5（kill 幂等）、6、7、8 通过
- Spring Boot 类进程走优雅路径，@PreDestroy 可观察执行（本机手验一次）
- 脚本模式 `kill` 无 `--yes` 时 stdin 无任何读取动作
