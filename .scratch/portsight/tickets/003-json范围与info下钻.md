# 003 --json、占用范围与 info 下钻

**Blocked by**: 002

## 目标
查询侧数据丰富化一次到位：`list` 三档范围 + `--json`；`portsight info <端口>` 下钻详情卡；`list --verbose` 宽表。

## 涉及层
- [x] 逻辑层：ProcessInfo 接缝扩展 Exe / Cmdline / CreateTime / Ppid（父进程名经 Name 解析）；`ListVerbose`（Occupancy + Exe + Cmdline）；`Info(port)`（详情，含父进程）；JSON 输出结构定义并冻结字段
- [x] UI层：`--connections` / `--all` / `--json`；`list -v` 八列宽表（追加路径、命令行）；`info <端口>` 详情卡（`info --json` 同构输出）；路由加 info 子命令
- [x] 测试：范围过滤与 verbose/info 的 fake 注入单测；JSON 字段稳定性；详情卡渲染；路由用例

## 验收标准
- 规格故事 3、4、19、20 通过
- `portsight info 8899` 显示路径、命令行、启动时间、父进程；`info --json | node -e JSON.parse` 合法
- `portsight list -v` 宽表含路径与命令行列
- info 端口无占用时明确提示、退出码 2；info 缺端口参数时用法错误、退出码 1
