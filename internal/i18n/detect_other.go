//go:build !windows

package i18n

import "os"

func init() {
	// detectLocale Unix 读 locale 环境变量，按 GNU gettext 的优先级顺序
	// （LANGUAGE > LC_ALL > LC_MESSAGES > LANG）取第一个非空项归一。
	// 无任何 locale 信息（裸容器/CI）返回空串，由调用方兜底为英语。
	detectLocale = func() Locale {
		for _, k := range []string{"LANGUAGE", "LC_ALL", "LC_MESSAGES", "LANG"} {
			if v := os.Getenv(k); v != "" {
				if l := parseLocaleTag(v); l != "" {
					return l
				}
			}
		}
		return ""
	}
}
