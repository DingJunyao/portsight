# 005 拒杀保护与 --dry-run

**Blocked by**: 004

## 目标
防误杀生效：硬性拒杀 PID 1 与自身，`--dry-run` 只预览不终止。

## 涉及层
- [x] 逻辑层：Terminate 内核级拒绝 PID 1 与 portsight 自身进程（前端不可绕过）；`DryRun` 分支：返回将要执行的目标清单，不发送任何信号
- [x] UI层：`--dry-run` 输出预览（与 kill 确认界面同格式）；拒杀时给出明确错误信息与非零退出码；`--dry-run` 与 `--yes` 组合仍只预览
- [x] 测试：拒杀单测（自身 PID、PID 1 模拟）；dry-run 零副作用验证（目标进程仍存活）

## 验收标准
- 规格故事 9、10 通过
- `portsight kill --dry-run` 执行后目标进程仍存活
- 拒杀提示能区分「PID 1」与「portsight 自身」两种原因
