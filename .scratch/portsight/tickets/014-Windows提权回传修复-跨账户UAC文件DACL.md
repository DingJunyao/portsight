# 014 Windows 提权回传修复（跨账户 UAC 的文件 DACL）

状态：已完成（2026-12-06；真机反馈：Windows CLI/GUI 提权报 `open ....json: Access is denied`）

## 现象

1. Windows 上提权（识别/结束/查看全部）授权后失败：提升后的子进程或非提升的原进程
   打开握手文件报 `open ....json: Access is denied`。
2. SDDL 修复后复测：只剩裸 `Access is denied.`，无路径无前缀——定位到父进程
   创建任务文件的 `windows.CreateFile` 原始 Errno 被 `runElevatedJob` 未包装
   直接抛出（唯一无路径无前缀的来源）。
3. 带路径上下文后复测：
   ```
   创建任务文件失败：创建 ....json: Access is denied.
   （退回默认 ACL 也失败: Open ....json: Access denied.）
   ```
   父进程在 `os.TempDir()` 里创建/删除/写入任务文件全部被拒——**父进程的
   临时目录本身对本进程不可写**（TEMP 被改/指向受限目录/受控文件夹拦截等
   环境性原因），与提升子进程无关。

## 根因

任务/结果文件此前靠进程默认令牌 DACL：
- 任务文件由**非提升父进程**创建（UAC 过滤令牌，DACL 不含 Administrators 组）；
- 结果文件由**提升子进程**创建（提升令牌）。
当 UAC 为越肩授权（子进程以另一个管理员账户运行）或父子令牌形态不一致时，
DACL 互不包含对方 → 打开即 Access is denied。与 Linux 的属主问题同源：
跨令牌/跨用户的临时文件握手文件权限不可靠。
SDDL 修复引入的裸错误：父进程 CreateFile（写任务文件）失败时的原始 Errno
没有路径上下文，表现为「只剩 Access is denied、调试没有信息」。

## 修复（internal/elevate/windows.go + elevate.go）

- 握手文件（任务与结果）改用显式 SDDL 创建：
  `D:P(A;;FA;;;SY)(A;;FA;;;BA)(A;;FA;;;AU)`（SYSTEM / Administrators /
  已认证用户完全控制，不继承）——任何管理员账户的提升子进程与任何已认证
  账户的原进程都读得回；
- `writeFileHandback`：windows.CreateFile + SecurityAttributes 全新创建
  （CREATE_ALWAYS 对已存在文件会忽略 SA，先尽力删除残留）；错误一律带路径；
  **SDDL 创建被拒时退回默认 ACL**（os.WriteFile，对齐旧行为保证流程继续），
  两条路都失败才报错且两个错误都带全；
- 结果写出经 `WriteResultJSON` 注入点（默认 writeJSON，Windows 覆写为
  SDDL 版本），ExecuteJob/panic 路径同走；
- 「提权启动失败」带 exe 路径；父进程任务文件创建失败包装为
  「创建任务文件失败: 创建 <路径>: …」——每一环都有定位信息。
- **握手目录探测式选择**：`pickHandbackDir` 依次探测 %TEMP% → 可执行文件
  所在目录（写探针文件验证），选第一个可用的；全部失败时报出每个目录的
  具体错误，不再绑死 %TEMP%。

## 验收

- `go vet` / `go test -count=1 ./...` 通过；windows（`-H windowsgui`）、
  linux arm64、darwin arm64 编译通过。
- 真机复测项（Windows）：
  - 同管理员账户提权：CLI `portsight kill <需提权端口>` 与 GUI 提权按钮全流程；
  - 越肩授权（用另一个管理员账户确认 UAC）：同流程应成功；
  - 失败时错误应带具体路径与 errno，可继续定位。
- 已知边界：握手文件存续期间（秒级）本机已认证用户可读（内容为端口/PID 级
  信息，不含敏感凭据）；写完即删，窗口极小。
