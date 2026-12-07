package i18n

// catalogEN 英语文案目录：键 = 简体中文原文（含格式占位与对齐空格）。
// 值须保持键中的占位符与对齐意图（如 info 详情卡的列对齐）。
var catalogEN = map[string]string{
	// 帮助与入口
	`portsight — 查看端口占用并结束进程

用法:
  portsight                  打开 GUI 窗口
  portsight gui              同上
  portsight list [端口...]    列出端口占用（-v 宽表，--json，--connections/--all）
  portsight info <端口...>    下钻进程详情：路径、命令行、启动时间、父进程
  portsight kill <端口...>    结束占用端口的进程（先优雅后强杀；脚本模式需 --yes；--dry-run 仅预览）
  portsight --version        显示版本
  portsight --help           显示本帮助
`: `portsight — view port occupancy and terminate processes

Usage:
  portsight                  open the GUI window
  portsight gui              same as above
  portsight list [ports...]   list port occupancy (-v wide table, --json, --connections/--all)
  portsight info <ports...>   drill into process details: path, command line, start time, parent
  portsight kill <ports...>   terminate the processes occupying ports (graceful first, then force; --yes required in script mode; --dry-run previews only)
  portsight --version        show version
  portsight --help           show this help
`,
	"未知命令 %q":    "unknown command %q",
	"提权任务失败: %v": "elevated task failed: %v",
	"提权代理失败: %v": "elevated agent failed: %v",
	"无占用":        "no occupied ports",
	"端口 %d 无占用":  "port %d not in use",

	// 平台限制（darwin/amd64 CLI-only 指引）
	"portsight %s GUI 暂不支持 macOS Intel（go-gui 框架仅支持 Apple Silicon）。": "portsight %s does not support the GUI on Intel Macs (the go-gui framework only supports Apple Silicon).",
	"CLI 子命令仍然可用：portsight list / info <端口> / kill <端口>":             "CLI subcommands still work: portsight list / info <port> / kill <port>",

	// 内核：拒杀与终止报告
	"拒绝: 系统进程不可结束（PID %d）":    "refused: system process cannot be terminated (PID %d)",
	"拒绝: 不能结束 portsight 自身进程": "refused: cannot terminate the portsight process itself",
	"进程已自行退出":                 "process already exited",
	"进程在终止过程中退出":              "process exited during termination",
	"强杀后进程仍存活":                "process still alive after force kill",
	"已跳过 PID %d (%s)":         "skipped PID %d (%s)",
	"PID %d (%s) 失败: %v":      "PID %d (%s) failed: %v",
	"强杀":                      "force",
	"优雅":                      "graceful",
	"PID %d (%s) 已结束 [%s]%s":  "PID %d (%s) terminated [%s]%s",
	"（%s）":                    " (%s)",
	"端口 %d 已释放":               "port %d released",
	"端口 %d 仍被占用":              "port %d still in use",

	// CLI：kill
	"kill: 无效参数 %q（端口 1-65535，或 --yes/--dry-run）": "kill: invalid argument %q (expect ports 1-65535, or --yes/--dry-run)",
	"kill: 需要端口参数，如 portsight kill 8080":          "kill: port arguments required, e.g. portsight kill 8080",
	"kill: 脚本模式（stdin 非终端）需要 --yes 才会结束进程，本次拒绝执行": "kill: script mode (stdin is not a terminal) requires --yes to terminate processes; refusing to proceed this time",
	"将结束以下进程（--dry-run 预览，未执行任何终止）:":              "The following processes will be terminated (--dry-run preview, nothing was terminated):",
	"  PID %d  %s  端口 %d": "  PID %d  %s  port %d",
	"  端口 %d 的占用进程需提权识别（--dry-run 不执行提权）":              "  the occupant of port %d needs elevation to identify (--dry-run performs no elevation)",
	"kill: 目标进程身份需要管理员权限识别。请在交互模式确认，或加 --yes（脚本模式）后重试": "kill: identifying the target process requires administrator privileges. Confirm in interactive mode, or retry with --yes (script mode)",
	"以下端口的占用进程需要管理员权限才能识别：%s":                          "identifying the occupants of the following ports requires administrator privileges: %s",
	"提权识别进程信息? [y/N] ": "Elevate to identify process info? [y/N] ",
	"已取消":              "cancelled",
	"端口占用已变化，没有可结束的目标":                           "port occupancy has changed; no targets left to terminate",
	"kill: 目标需要管理员权限。请在交互模式确认后重试，或加 --yes（脚本模式）": "kill: targets require administrator privileges. Confirm in interactive mode and retry, or add --yes (script mode)",
	"确认结束? [y/N] ": "Confirm termination? [y/N] ",
	"端口 %d 的占用已变化（提权后仍无法识别），已跳过": "occupancy of port %d has changed (still unidentifiable after elevation); skipped",
	"将结束以下进程:":    "The following processes will be terminated:",
	"    路径: %s":  "    Path: %s",
	"    命令行: %s": "    Command: %s",

	// CLI：info
	"无效参数 %q（应为端口 1-65535）":        "invalid argument %q (expect ports 1-65535)",
	"需要端口参数，如 portsight info 8080": "port arguments required, e.g. portsight info 8080",
	"以下端口的进程信息需要管理员权限获取：%s":        "process info for the following ports requires administrator privileges: %s",
	"提权查看完整详情? [y/N] ":             "Elevate to view full details? [y/N] ",

	// CLI：表格与详情卡（标签行按列对齐）
	"端口\t协议\t进程名\tPID\t用户\t监听地址":          "PORT\tPROTO\tPROCESS\tPID\tUSER\tLISTEN ADDR",
	"端口\t协议\t进程名\tPID\t用户\t监听地址\t路径\t命令行": "PORT\tPROTO\tPROCESS\tPID\tUSER\tLISTEN ADDR\tPATH\tCOMMAND",
	"端口 %d (%s)":      "Port %d (%s)",
	"  进程名:    %s":    "  Process:   %s",
	"  PID:       %s": "  PID:       %s",
	"  用户:      %s":   "  User:      %s",
	"  监听地址:  %s":     "  Listen:    %s",
	"  路径:      %s":   "  Path:      %s",
	"  命令行:    %s":    "  Command:   %s",
	"  启动时间:  %s":     "  Started:   %s",
	"  父进程:    %s":    "  Parent:    %s",
	"[需提权]":           "[needs elevation]",

	// 提权：确认提示与兜底建议
	"当前平台提权暂未实现":                                   "elevation is not implemented on this platform yet",
	"此操作需要管理员权限，确认后将弹出 UAC 授权框。":                   "This operation requires administrator privileges; a UAC consent prompt will appear after you confirm.",
	"此操作需要管理员权限，确认后将弹出系统密码授权框。":                    "This operation requires administrator privileges; a system password prompt will appear after you confirm.",
	"此操作需要管理员权限，确认后将弹出系统授权框（pkexec）；纯终端环境改用 sudo。": "This operation requires administrator privileges; a system consent prompt (pkexec) will appear after you confirm; in a plain terminal, use sudo instead.",
	"提示: 请以管理员身份重新运行 portsight 后重试":                "Tip: run portsight as administrator and retry",
	"提示: 可用 `sudo portsight <子命令> <端口>` 直接重试":      "Tip: retry directly with `sudo portsight <subcommand> <port>`",
	"提示: 完整信息需要管理员权限，请以管理员身份运行 `%s` 获取":            "Tip: full details require administrator privileges; run `%s` as administrator to get them",
	"提示: 完整信息需要管理员权限，可运行 `sudo %s` 获取":             "Tip: full details require administrator privileges; run `sudo %s` to get them",

	// 提权：任务执行与 IPC
	"读取任务失败: %v":             "failed to read the job file: %v",
	"读取任务失败: %v（写结果也失败: %v）": "failed to read the job file: %v (writing the result also failed: %v)",
	"写出结果失败: %v":             "failed to write the result: %v",
	"修正结果文件属主失败: %v":         "failed to fix the result file owner: %v",
	"任务缺少结果路径":               "the job is missing its result path",
	"进程已退出或端口占用已变化":          "the process has exited or the port occupancy has changed",
	"帧长度超限":                  "frame length exceeds the limit",
	"缺少端口参数":                 "missing port arguments",
	"读取详情失败: %s":             "failed to read details: %s",
	"未知任务: %s":               "unknown task: %s",
	"提权进程异常: %v":             "elevated process panicked: %v",
	"任务解析失败: %v":             "failed to parse the job: %v",

	// 提权：Windows
	"已取消授权":          "authorization cancelled",
	"提权启动失败(%s): %v": "elevated launch failed (%s): %v",
	"写 %s: %v":       "write %s: %v",
	"创建 %s: %v（退回默认 ACL 也失败: %v）": "create %s: %v (fallback to the default ACL also failed: %v)",
	"创建任务文件失败: %v":                "failed to create the job file: %v",
	"提权进程句柄不可用":                   "elevated process handle unavailable",
	"提权进程执行超时（30 秒）":              "elevated process timed out (30s)",
	"读取提权结果失败: %w":                "failed to read the elevated result: %w",
	"提权副本没有回传结果（任务已授权执行但结果文件为空）；请重试": "the elevated copy returned no result (the task was authorized but the result file is empty); please retry",
	"解析提权结果失败: %w":       "failed to parse the elevated result: %w",
	"解析 SDDL 失败(%s): %v": "failed to parse SDDL (%s): %v",
	"创建命名管道失败: %v":       "failed to create the named pipe: %v",
	"等待代理连接失败: %v":       "failed to wait for an agent connection: %v",
	"读取当前用户 SID 失败: %v":  "failed to read the current user SID: %v",
	"创建诊断文件失败: %v":       "failed to create the diagnostic file: %v",
	"提权代理启动失败(%s): %v":   "failed to launch the elevated agent (%s): %v",
	"等待提权代理上线超时（90 秒）":   "timed out waiting for the elevated agent to come online (90s)",
	"提权代理未启动: %s":        "the elevated agent did not start: %s",
	"提权代理未启动（授权可能已取消）":   "the elevated agent did not start (authorization may have been cancelled)",

	// 提权：Unix
	"提权代理启动失败: %v": "failed to launch the elevated agent: %v",
	"平台 %s 暂不支持提权": "elevation is not supported on %s yet",
	"需要管理员权限：请安装 pkexec，或在终端执行 `sudo portsight <子命令> <端口>` 后重试": "administrator privileges required: install pkexec, or run `sudo portsight <subcommand> <port>` in a terminal and retry",
	"提权需要 setsid(util-linux): %v":              "elevation requires setsid (util-linux): %v",
	"提权需要管理员权限：请在终端执行 `sudo portsight` 启动 GUI": "administrator privileges required: run `sudo portsight` in a terminal to start the GUI",
	"提权启动失败: %v":                               "elevated launch failed: %v",
	"提权启动未完成: %v":                              "elevated launch did not complete: %v",
	"提权启动未完成: %v（日志尾部: %s）":                    "elevated launch did not complete: %v (log tail: %s)",
	"等待管理员实例上线超时（120 秒）。认证框未出现或已取消；诊断日志: %s": "timed out waiting for the administrator instance (120s). The consent prompt never appeared or was cancelled; diagnostic log: %s",
	"提权执行失败: %s":           "elevated execution failed: %s",
	"提权副本没有回传结果（副本输出: %s）": "the elevated copy returned no result (copy output: %s)",
	"桌面会话缺少 polkit 认证代理，pkexec 无法弹出授权框；可安装并启用认证代理（树莓派 OS: sudo apt install lxpolkit），或在终端用 sudo 重试": "the desktop session has no polkit authentication agent, so pkexec cannot show its consent prompt; install and enable an authentication agent (Raspberry Pi OS: sudo apt install lxpolkit), or retry with sudo in a terminal",

	// GUI：过滤器与状态栏
	"监听":               "Listening",
	"监听+连接":            "Listening+Conn",
	"全部":               "All",
	"手动":               "Manual",
	"每 2 秒":            "Every 2s",
	"每 5 秒":            "Every 5s",
	"每 10 秒":           "Every 10s",
	"加载中…":             "Loading…",
	"查询失败: %v":         "query failed: %v",
	"共 %d 个占用，显示 %d 个": "%d entries in total, %d shown",
	" · 管理员":           " · Administrator",
	" · 部分条目需提权":       " · some entries need elevation",

	// GUI：主界面
	"端口":                "Port",
	"协议":                "Proto",
	"进程名":               "Process",
	"用户":                "User",
	"监听地址":              "Listen Addr",
	"搜索：端口 / 进程名 / PID": "Search: port / process / PID",
	"刷新":                "Refresh",
	"正在结束…":             "Terminating…",
	"结束该进程":             "Kill Process",
	"提权识别并结束":           "Identify & Kill (Admin)",
	"结束该进程（管理员）":        "Kill Process (Admin)",
	"提权查看全部信息":          "Elevate to View All",
	"当前权限无法读取部分进程的名称与用户。": "Current privileges cannot read the names and owners of some processes.",
	"加载详情中…":       "Loading details…",
	"详情加载失败: %v":   "failed to load details: %v",
	"无详情（进程可能已退出）": "no details (the process may have exited)",
	"状态":           "Status",
	"错误":           "Error",
	"权限":           "Privilege",
	"路径":           "Path",
	"命令行":          "Command",
	"启动时间":         "Started",
	"父进程":          "Parent",
	"需提权":          "needs elevation",
	"提权查看完整详情":     "Elevate for Full Details",
	"当前权限无法读取该进程的完整信息（路径/命令行等）。": "Current privileges cannot read the full details of this process (path, command line, etc.).",
	"端口 %d 的占用进程身份需要管理员权限识别。":    "Identifying the occupant of port %d requires administrator privileges.",
	"结束该进程需要管理员权限，重启后重新选择并结束即可。": "Killing this process requires administrator privileges; relaunch as administrator, then select and kill it again.",
	"确认结束进程":  "Confirm Termination",
	"取消":      "Cancel",
	"确认结束":    "Terminate",
	"需要管理员权限": "Administrator Privileges Required",
	"将以管理员权限重新启动 portsight，当前窗口将关闭；重启后重新选择目标即可。": "portsight will relaunch with administrator privileges and the current window will close; select your target again after the relaunch.",
	"以管理员重启":   "Relaunch as Admin",
	"提权失败: %v": "elevation failed: %v",

	// GUI：macOS 原生菜单与关于框
	"关于 portsight": "About portsight",
	"查看":           "View",
	"跨平台端口占用查看与进程结束工具": "Cross-platform port occupancy viewer and process terminator",
	"好": "OK",
}
