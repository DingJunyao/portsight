# 009 提权 Linux / macOS 后端

**Blocked by**: 008

## 目标
同一提权接口在 Linux 与 macOS 落地，三平台行为一致。

## 涉及层
- [x] 逻辑层：Linux pkexec 优先、sudo 回退（无桌面环境时的降级提示）；macOS 系统授权对话框（osascript with administrator privileges）；复用 008 的辅助进程与结果回传机制
- [x] UI层：无新增（复用 008 的标记与续作流程）
- [x] 测试：CI 外手工验收：Linux 杀 root 进程、macOS 杀其他用户进程；无桌面环境（纯 SSH 会话）的错误台阶

## 验收标准
- 规格故事 11、12、13 在 Linux 与 macOS 各验证一轮
- 无桌面环境时给出明确可执行的错误提示（如「请用 sudo 重跑此命令」）
