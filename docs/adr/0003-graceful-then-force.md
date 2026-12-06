# 结束策略：先优雅后强杀

用户确认结束后，先发送优雅终止信号（Unix SIGTERM / Windows 对 GUI 程序尝试 WM_CLOSE），约 3 秒无响应再自动强杀（SIGKILL / taskkill /F /T）。理由：维护者以 Spring Boot 服务为主，优雅停机让 @PreDestroy、连接池清理得以执行；而自动升级强杀保证卡死进程不需要人工二次介入。该行为是用户可感知的契约（结束会有最长约 3 秒延迟），故记录。

## 2026-12-06 补充（真机反馈驱动）

Windows 强杀以 `taskkill /F /T` 为主，但 taskkill 与目标退出存在竞态、偶发报 128 而目标仍存活滞留端口；故 taskkill 失败且目标仍存活时直接 `TerminateProcess` 兜底，保证「结束即释放端口」的契约不被 taskkill 的偶发失败破坏。

## 备选方案

- 直接强杀：最快，但 Spring Boot 等无法优雅停机，可能留下脏数据。
- 只优雅 + 追问是否强杀：最稳妥，但每次失败都多一步交互。
