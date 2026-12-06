# 015 常驻提权代理（授权一次）与 Windows SmartScreen 指引

状态：已完成（2026-12-06；真机反馈：一次会话提权三次过于打扰 + SmartScreen 拦截未签名应用）

## 需求

1. 提权应该只要一次：查看全部、查看详情、结束进程不应各弹一次授权框。
2. SmartScreen 拦截未签名应用：程序上无法消除（二进制声誉问题），缓解为
   授权次数降到一次 + 文档指引。

## 现象（真机迭代）

1. 首版代理真机报「提权代理未启动（授权可能已取消）」：代理进程启动后立刻
   退出，死因随无控制台的 GUI 子系统进程消失，父进程无从得知。
2. 诊断加固后现形：「等待代理连接失败：The handle is invalid」——服务端
   句柄管理 bug：`handleAgentConn` 返回时 `os.File.Close()` 关闭的是管道
   句柄本身（销毁实例而非仅断开），循环却拿已关句柄继续 ConnectNamedPipe；
   启动探测的「拨号即关闭」恰好踩中该窗口（服务端读到 EOF → 销毁句柄 →
   复用已关句柄 → 退出）。
3. 句柄修复后复测：「等待提权代理上线超时（90 秒）」——代理活着、管道已建，
   但父进程连接始终被拒。根因是 Windows **强制完整性控制（MIC）**：代理以
   高完整性运行，其命名管道被自动打上高完整性标签，普通（中完整性）父进程
   对其写入被拒，DACL 授权了也没用。

## 实现（internal/elevate/agent.go + agent_unix.go + agent_windows.go + main.go）

- **常驻提权代理** `--elevated-agent`：首次提权经系统授权框拉起代理进程；
  传输为「4 字节小端长度 + JSON 帧」的请求-响应，一请求一连接。
  - Windows：命名管道 `\\.\pipe\portsight-agent-<父PID>`，DACL 限定发起
    用户 SID（argv 传入，取自父进程令牌）；
  - Unix：`$TMPDIR/portsight-agent-<父PID>.sock`，0600 且 chown 给发起用户。
- 动作分发抽为 `runJob`（list/kill/details 与一次性文件模式共用），代理与
  `--elevated-run` 走同一份任务语义（kill 仍带确认的 PID+端口并做占用校验，
  拒杀规则不放松）。
- 代理生命周期：父进程退出（探测父 PID）或空闲 10 分钟自动消亡；Unix 退出
  前清理 socket；已有活代理占住管道/socket 时新实例静默退出。
- 调用链：`RunElevatedKill/Details/List` → 代理在线直发 → 不在线拉起（一次
  授权）→ 启动失败/取消原样报错（不回退避免二次弹框）→ 代理在但请求失败 →
  退回一次性文件模式。
- **代理诊断回传**：Windows 代理 argv 追加诊断文件路径（握手目录探测选择），
  启动失败（SDDL 解析/创建命名管道/等待连接）先写诊断文件再退出；父进程在
  「代理提前退出」分支读取并原样展示。创建命名管道失败不再静默退出——先
  探测既有代理可服务才静默。
- **详情自动经代理补全**：选中行本地读不全（NeedsElevation）且代理在线时，
  `loadDetail` 自动经代理补全详情——不再需要逐行手动点「提权查看完整详情」。
- **提权详情后的终止正确路由**：提权视角下 NeedsElevation 标记会消失，
  `detailElevated` 行的终止复用 011 的 resolved 语义（仍经提升副本执行），
  修掉「提权查看详情后杀 SYSTEM 走本地路径必失败」的旧坑；结束按钮对这类
  行保持「（管理员）」标注。
- **确认弹窗文案跟随代理状态**：代理在线时说「将经已授权的提权代理执行」，
  不再误导「将弹出 UAC 授权框」（`elevate.RunNotice`）。
- **命名管道服务端改为每连接重建实例**：`handleAgentConn` 返回时
  `os.File.Close()` 关闭的是管道句柄本身（销毁实例而非仅断开），循环复用
  已关句柄会报 The handle is invalid；改为循环内重建管道 + 父进程拨号带
  100ms×5 短重试，跨过实例重建间隙。
- **管道 SDDL 追加完整性标签** `S:(ML;;NW;;;LW)`（低标签 + NoWriteUp）：
  高完整性代理创建的命名管道被 MIC 自动打上高完整性标签，中完整性父进程
  写入被拒；显式降标签后中完整性父进程可连接写入，跨用户仍被 DACL 拦截。
- GUI/CLI 零改动：`RunElevated*` 签名不变，GUI 与 CLI 自动受益（CLI kill 的
  识别+结束两段也合并为一次授权）。

## SmartScreen 指引（无法程序化消除）

- 未签名二进制经 UAC 拉起时会出「Windows 已保护你的电脑」，点「仍要运行」；
- 下载得到的二进制可 `Unblock-File .\portsight.exe` 去掉 MOTW 后不再触发；
- 长期方案：代码签名证书签名（自签不积累声誉）或走 winget 等有声誉的分发渠道。

## 验收

- `go vet` / `go test -count=1 ./...`（新增 `TestAgentFraming`、
  `TestRunJobUnknownAction`）通过；windows / linux amd64+arm64 / darwin
  arm64 / darwin amd64（GUI 桩）编译通过。
- 真机复测项（Windows / 树莓派）：首次提权一次授权后，「提权查看全部信息 →
  选中查看详情 → 结束进程」全程零弹窗；结束 GUI 后代理进程应自动退出；
  取消首次授权应报「已取消授权」且不重复弹框。
- 已知边界：代理空闲 10 分钟后消亡，下次操作需重新授权一次；代理以提升权限
  响应本机发起用户连接，跨账户不可连接（Windows 按用户 SID 限定、Unix 按
  socket 属主限定）。
