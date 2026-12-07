# 017 多语言支持与三语言 README

状态：已完成（2026-12-06）

## 背景

工具当前全部文案为简体中文硬编码，要求增加繁体中文与英语支持、自动跟随系统语言，并补齐三语言 README。

## 实现

- 新增 `internal/i18n`（叶子包）：文案键 = 简体中文原文（含格式占位），`messages_zh_tw.go` / `messages_en.go` 两份「键→译文」目录，未命中回退键本身（=简体），漏翻只降级不报错（ADR-0006）。
- 语言判定（进程内一次）：`PORTSIGHT_LANG` 覆盖 → 平台检测 → 英语兜底。Windows 读 `GetUserDefaultUILanguage`（LANGID 子语言分简繁：大陆/新加坡=简体，台湾/香港/澳门=繁体）；Unix 按 gettext 优先级读 `LANGUAGE`/`LC_ALL`/`LC_MESSAGES`/`LANG`，标签归一支持 `zh_CN.UTF-8`/`zh-Hant`/`C` 等形态。
- 全仓约 150 条文案迁移到 `i18n.T`：main 帮助/错误、core（`RefuseReason`/终止备注/`ReportLines`）、cli（kill/info/render 全部输出）、elevate（任务/代理/Windows/Unix 全部错误与提示）、gui（表头/详情/按钮/对话框/状态栏/macOS 菜单/关于框）。
- 各测试包 TestMain 钉 `i18n.SetLocale(i18n.ZHCN)`（与既有 `CurrentIsAdmin` 注入同一模式），断言不随宿主系统语言漂移。
- i18n 包测试：locale 标签归一、简体键直返、繁/英命中与未收录回退、目录占位符一致性（防译文漏 `%d/%v`）、繁体目录简体字形抽查。
- 三份 README：`README.md`（英文主入口）+ `README.zh-CN.md`（简体）+ `README.zh-TW.md`（繁体），顶部互链。
- 冒烟假数据（`gui.DebugWindowStyle`）的报告行改经 `core.ReportLines` 生成，随语言同步。

## 验证

- `go test ./...` 全绿（含新 i18n 包）；`go vet ./...` 干净；gofmt 无差异。
- 六目标交叉编译通过（windows/linux/darwin × amd64/arm64；darwin amd64 CLI-only 构建过）。
- 实机 Windows 验证：`PORTSIGHT_LANG=en/zh-TW/默认` 三态下 `list` 表头与 `[needs elevation]/[需提權]` 标记、`kill`/`info` 参数错误、`--help` 全部随语言切换；默认态跟随系统（本机 zh-CN）。
- `guismoke` 离线渲染三语言 PNG（`.scratch/smoke-{en,zhtw,zhcn}.png`），布局无破版。

## 术语约定（繁中，ADR-0006 后果节同步）

进程→行程、端口→連接埠、协议→協定、用户→使用者、地址→位址、命令行→命令列、文件→檔案、信息→資訊、终端→終端機、交互→互動、搜索→搜尋、刷新→重新整理、窗口→視窗、占用→佔用。
