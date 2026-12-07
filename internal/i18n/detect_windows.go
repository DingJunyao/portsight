//go:build windows

package i18n

import "syscall"

func init() {
	// detectLocale Windows 读用户 UI 语言（GetUserDefaultUILanguage 的 LANGID）：
	// 中文按子语言区分简繁——02(大陆)/04(新加坡) 为简体，01(台湾)/03(香港)/
	// 0A(澳门) 及其余为繁体；非中文（含英语与三语之外的所有语言）归英语。
	detectLocale = func() Locale {
		getLang := syscall.NewLazyDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage")
		r, _, _ := getLang.Call()
		if r == 0 {
			return ""
		}
		langid := uint16(r)
		if langid&0x03ff == 0x0004 { // 中文
			switch langid >> 10 {
			case 0x02, 0x04: // 简体（大陆/新加坡）
				return ZHCN
			default: // 繁体（台湾/香港/澳门等）
				return ZHTW
			}
		}
		return EN
	}
}
