package i18n

import (
	"strings"
	"testing"
)

// TestParseLocaleTag locale 标签归一：简繁区分、编码集剥离、LANGUAGE 列表、
// C/POSIX、三语之外的语言归英语。
func TestParseLocaleTag(t *testing.T) {
	cases := map[string]Locale{
		"zh_CN.UTF-8":   ZHCN,
		"zh_CN":         ZHCN,
		"zh":            ZHCN,
		"zh-Hans":       ZHCN,
		"zh-Hans-CN":    ZHCN,
		"zh_SG":         ZHCN,
		"zh_TW.UTF-8":   ZHTW,
		"zh_TW":         ZHTW,
		"zh_HK":         ZHTW,
		"zh_MO":         ZHTW,
		"zh-Hant-TW":    ZHTW,
		"zh_TW:en_US":   ZHTW, // LANGUAGE 优先级列表取第一项
		"en_US.UTF-8":   EN,
		"en":            EN,
		"C":             EN,
		"POSIX":         EN,
		"ja_JP.UTF-8":   EN, // 三语之外归英语
		"de_DE@euro":    EN,
		"":              "",
		"   ":           "",
		".UTF-8":        "",
		"zh_CN@cjktest": ZHCN, // modifier 剥离
		"ZH-tw":         ZHTW, // 大小写不敏感
	}
	for in, want := range cases {
		if got := parseLocaleTag(in); got != want {
			t.Errorf("parseLocaleTag(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestTKeysAsSource 简体为源语言：键即文案，不查目录。
func TestTKeysAsSource(t *testing.T) {
	SetLocale(ZHCN)
	if got := T("端口 %d 已释放", 8080); got != "端口 8080 已释放" {
		t.Errorf("zh-CN should echo the key: %q", got)
	}
	if got := T("已取消"); got != "已取消" {
		t.Errorf("zh-CN no-arg: %q", got)
	}
}

// TestTCatalogAndFallback 繁体/英语命中目录；漏翻键回退简体原文。
func TestTCatalogAndFallback(t *testing.T) {
	SetLocale(ZHTW)
	if got := T("端口 %d 已释放", 8080); got != "連接埠 8080 已釋放" {
		t.Errorf("zh-TW catalog hit: %q", got)
	}
	SetLocale(EN)
	if got := T("端口 %d 已释放", 8080); got != "port 8080 released" {
		t.Errorf("en catalog hit: %q", got)
	}
	// 未收录的键回退键本身（=简体）
	if got := T("未收录的键 %d", 1); got != "未收录的键 1" {
		t.Errorf("missing key should fall back to source: %q", got)
	}
	// （%s）英语用半角括号（终止报告备注括号）
	SetLocale(EN)
	if got := T("（%s）", "note"); got != " (note)" {
		t.Errorf("en note paren: %q", got)
	}
}

// TestCurrentOverride PORTSIGHT_LANG 覆盖自动检测。
func TestCurrentOverride(t *testing.T) {
	SetLocale(EN)
	t.Setenv("PORTSIGHT_LANG", "")
	if got := Current(); got != EN {
		t.Errorf("SetLocale should pin: %q", got)
	}
}

// TestCatalogPlaceholders 目录值必须保留键中的格式占位符（数量与顺序），
// 防止漏译 %d/%v/%s 导致运行期 Sprintf 缺参或错位。
func TestCatalogPlaceholders(t *testing.T) {
	for locale, cat := range catalogs {
		for key, val := range cat {
			if val == "" {
				t.Errorf("%s: empty value for key %q", locale, key)
				continue
			}
			kp, vp := placeholders(key), placeholders(val)
			if strings.Join(kp, ",") != strings.Join(vp, ",") {
				t.Errorf("%s: placeholder mismatch for key %q: key=%v value=%v", locale, key, kp, vp)
			}
		}
	}
}

// placeholders 按序提取动词占位符（%d/%s/%v/%q/%w）；%% 转义不计。
func placeholders(s string) []string {
	var out []string
	for i := 0; i < len(s)-1; i++ {
		if s[i] != '%' {
			continue
		}
		switch s[i+1] {
		case '%':
			i++
		case 'd', 's', 'v', 'q', 'w':
			out = append(out, "%"+string(s[i+1]))
		}
	}
	return out
}

// TestCatalogNoSimplified 繁体目录值不得含典型简体字形（逐字抽查），
// 防止把简体原文当译文粘贴。仅收集简繁字形不同的字，避开「行程」的
// 「程」、「位址」的「址」等简繁同形字。
func TestCatalogNoSimplified(t *testing.T) {
	simplified := "进协户监地动启间线录级权认终执码变处输优强杀结别词调阅"
	for key, val := range catalogs[ZHTW] {
		for _, r := range val {
			if strings.ContainsRune(simplified, r) {
				t.Errorf("zh-TW value for key %q contains simplified char %q: %q", key, string(r), val)
				break
			}
		}
	}
}
