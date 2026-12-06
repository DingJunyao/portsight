# 013 树莓派提权失败修复（认证代理 / sudo -n 优先 / 结果文件属主）

状态：已完成（2026-12-06；真机反馈：树莓派 GUI 与 CLI 提权均失败）

## 现象

1. GUI「提权查看全部信息」：
   ```
   error creating textual authentication agent: error opening current controlling
   terminal for the process(`/dev/tty'): no such devices or address
   ```
2. 终端 CLI `portsight kill 11434`：pkexec 文字认证**成功**后，
   ```
   kill: 读取提权结果失败: open /tmp/portsight-job-*.json.result: permission denied
   ```
3. 预创建修复后复测：
   ```
   解析提权结果失败: unexpected end of JSON input
   ```
   即结果文件存在但为空——子进程以 root 跑完却没写出结果。
4. argv 兜底修复后复测：
   ```
   kill: 提权执行失败: 提权任务失败: 写出结果失败:
   open /tmp/portsight-job-3879350322.json.result: permission denied
   ```
   真实根因现形：**root 提权副本对「原进程属主的既有结果文件」open 写入被拒
   （EACCES）**——该机安全机制不允许 root 覆写用户属主文件，预创建方案在该机
   不成立；而最早旧二进制的 root 子进程**自行新建**结果文件始终成功。

## 根因

1. 树莓派桌面会话（Wayland/轻量桌面）没有运行 polkit 认证代理，pkexec 回退到
   文字认证代理；GUI 进程没有控制终端，`/dev/tty` 打不开即失败。原链路在桌面
   会话下只会走 pkexec，无兜底；而树莓派 OS 默认 `pi` 用户免密 sudo，`sudo -n`
   本可直接成功却排在 pkexec 之后（仅纯终端场景才尝试）。
2. 提权副本以 root 身份运行，结果文件由 root 在 /tmp 新建（0600、属主 root），
   原进程（普通用户）读不回来——认证成功也白做。CLI 与 GUI、Linux 与 macOS
   （osascript 同为 root 子进程）全部受影响。

## 修复（internal/elevate/elevate_unix.go）

- Linux 提权链重排：**sudo -n 优先**（免密 sudo 或凭据已缓存 → 无弹窗直接提升；
  探测抽出 `sudoProbe` 包级变量可注入）→ 桌面会话 pkexec → 纯终端报错指引。
- pkexec「缺认证代理」失败（`textual authentication agent` / `/dev/tty` /
  `no such devices or address` 关键词）翻译为可操作提示：安装启用认证代理
  （树莓派 OS: `sudo apt install lxpolkit`）或终端 sudo 重试；`polkitAgentHint`
  纯函数可测。
- **结果文件改由 root 子进程创建后 chown 给原进程**（Job 新增 CallerUID/
  CallerGID，Unix 父进程填 os.Getuid()/Getgid()；子进程写完后 chown，仅
  CallerUID > 0 时执行）：回退到「root 自建文件」这一真机已证可行的路径，
  再用 root 必可执行的 chown 消除属主差；预创建方案（root 覆写用户属主文件）
  在该机被安全机制拒绝，已移除。Windows 不设 Caller 字段、按 GOOS 二次跳过。
- **结果路径经 argv 兜底传入**（`--elevated-run <job> [result]`，main.go +
  ExecuteJob 第二参数）：子进程连任务文件都读不出来时，把「读取任务失败: …」
  写回结果文件——此前这条路径静默退出，父进程拿到空文件报裸 JSON 错。
- **ExecuteJob 改为返回错误（写失败不再吞掉）**：`main --elevated-run` 收到
  错误打 stderr 并以非零码退出，父进程的「副本输出」摘要必然能抓到真实原因
  （如 `写出结果失败: /tmp/...: no space left on device`）；panic 路径保持
  「先落盘、落盘再失败则带原因重新 panic」，杜绝任何静默空结果。
- **父进程显式识别空结果**：结果文件存在但为空时不再报「unexpected end of
  JSON input」，改为「提权副本没有回传结果（副本输出: …）」并附子进程输出摘要
  （≤200 字符）；Windows 侧同步空结果守卫与 argv 兜底。

## 验收

- `go vet` / `go test -count=1 ./...`（新增 `TestPolkitAgentHint`、
  `TestSudoProbeInjectable`、`TestExecuteJobUnreadableJobWritesErrorToArgvResult`）
  通过；linux amd64/arm64、darwin arm64、darwin amd64、windows 交叉编译通过。
- 真机复测项（树莓派）：
  - CLI：`portsight kill <需提权端口>` 认证后应走到身份展示与二次确认；
  - GUI：免密 sudo 机型点「提权查看全部信息」应无弹窗直接补全列表；sudo 需要
    密码的机型应看到中文提示而非英文报错；
  - 结果文件残留：失败取消后 /tmp 下不应留下 portsight-job-*；
  - 若仍失败：每一环都已可诊断（读取任务失败 / 写出结果失败 / chown 失败 /
    副本输出摘要），据实回报即可定位。
- 已知边界：sudo 默认按 tty 缓存凭据，GUI 进程无 tty，终端里刚 sudo 过不一定
  能被 GUI 复用（`timestamp_type=global` 除外）；免密 sudo 不受影响。
