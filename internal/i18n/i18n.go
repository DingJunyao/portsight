// Package i18n 提供 portsight 全部用户可见文案的多语言支持：
// 简体中文（源语言）、繁体中文、英语三套，进程启动后首次取文案时
// 按系统语言自动判定，PORTSIGHT_LANG 环境变量可显式覆盖。
//
// 文案键 = 简体中文原文（含 %d/%v 等格式占位）：简体直接返回键本身，
// 繁体/英语查目录，未命中回退键本身（即简体）——新增文案时漏翻只会
// 降级为简体，不会报错。
package i18n

import (
	"fmt"
	"os"
	"strings"
	"sync"
)

// Locale 支持的语言。
type Locale string

const (
	ZHCN Locale = "zh-CN"
	ZHTW Locale = "zh-TW"
	EN   Locale = "en"
)

// langOverride 允许用户显式指定语言的环境变量。
const langOverride = "PORTSIGHT_LANG"

// detectLocale 平台实现（detect_windows.go / detect_other.go）：读取系统语言。
// 不可判定时返回空串。测试经 SetLocale 注入，不触达系统。
var detectLocale func() Locale // 由各平台文件赋值

var (
	mu      sync.RWMutex
	current Locale
	decided bool
)

// SetLocale 显式钉住语言（测试注入用），跳过自动判定。
func SetLocale(l Locale) {
	mu.Lock()
	defer mu.Unlock()
	current, decided = l, true
}

// Current 返回当前语言：PORTSIGHT_LANG > 平台检测 > en。仅判定一次。
func Current() Locale {
	mu.RLock()
	if decided {
		l := current
		mu.RUnlock()
		return l
	}
	mu.RUnlock()

	mu.Lock()
	defer mu.Unlock()
	if !decided {
		current, decided = autoLocale(), true
	}
	return current
}

// autoLocale 一次性的语言判定：环境变量覆盖 → 平台检测 → 英语兜底。
func autoLocale() Locale {
	if v := os.Getenv(langOverride); v != "" {
		if l := parseLocaleTag(v); l != "" {
			return l
		}
	}
	if detectLocale != nil {
		if l := detectLocale(); l != "" {
			return l
		}
	}
	return EN
}

// T 以当前语言取文案并按 args 填格式占位；无 args 时原样返回。
// 键 = 简体中文原文，繁体/英语目录命中返回译文，未命中回退键本身。
func T(key string, args ...any) string {
	f := formatFor(Current(), key)
	if len(args) == 0 {
		return f
	}
	return fmt.Sprintf(f, args...)
}

// formatFor 单语言查目录。空语言/简体一律返回键本身。
func formatFor(l Locale, key string) string {
	if l == ZHCN || l == "" {
		return key
	}
	if s, ok := catalogs[l]; ok {
		if v, ok := s[key]; ok && v != "" {
			return v
		}
	}
	return key
}

// catalogs 繁体/英语目录，由 messages_zh_tw.go / messages_en.go 装配。
var catalogs = map[Locale]map[string]string{
	ZHTW: catalogZHTW,
	EN:   catalogEN,
}

// parseLocaleTag 把 locale 标签（zh_TW.UTF-8 / zh-Hant / en / C / POSIX 等）
// 归一到支持的语言；不支持的西文一律归英语（三语之外的系统给英语最稳），
// 空串/纯空白返回空串交回调用方兜底。
func parseLocaleTag(s string) Locale {
	// LANGUAGE 可能是冒号分隔的优先级列表（GNU gettext），取第一项
	if i := strings.IndexByte(s, ':'); i >= 0 {
		s = s[:i]
	}
	// 去编码集（.UTF-8）与 modifier（@euro）
	if i := strings.IndexAny(s, ".@"); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if strings.EqualFold(s, "C") || strings.EqualFold(s, "POSIX") {
		return EN
	}
	s = strings.ReplaceAll(s, "_", "-")
	parts := strings.Split(s, "-")
	switch strings.ToLower(parts[0]) {
	case "zh":
		// 次标签区分简繁：TW/HK/MO/Hant 为繁体，CN/SG/Hans 为简体，缺省简体
		for _, p := range parts[1:] {
			switch strings.ToUpper(p) {
			case "TW", "HK", "MO", "HANT":
				return ZHTW
			case "CN", "SG", "HANS":
				return ZHCN
			}
		}
		return ZHCN
	case "en":
		return EN
	default:
		return EN
	}
}
