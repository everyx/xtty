// Package i18n says xtty's messages in the language the app shows: English,
// the source language, or Simplified Chinese, as the system locale asks.
//
// It is a thin layer over NSGo's runtime i18n package: the catalog declares
// the languages, and the messages are a hand-written table here, so no code
// generation (and no nsgo CLI) is needed.
package i18n

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	nsgi18n "github.com/nsgo-dev/nsgo/i18n"
)

// Catalog is xTTY's languages: English, the source, and Simplified Chinese.
// NSGo matches the system locale against them (zh-CN and zh-Hans both take
// zh-Hans), and other packages' messages follow the app's choice.
var Catalog = nsgi18n.NewCatalog("en", "zh-Hans")

func init() { nsgi18n.SetApp(Catalog) }

// Msg names one message of the table.
type Msg string

// The messages of xtty's interface.
const (
	Terminal          Msg = "terminal"
	NewTab            Msg = "newTab"
	SplitRight        Msg = "splitRight"
	SplitDown         Msg = "splitDown"
	SplitLeft         Msg = "splitLeft"
	SplitUp           Msg = "splitUp"
	Copy              Msg = "copy"
	Paste             Msg = "paste"
	SelectAll         Msg = "selectAll"
	Clear             Msg = "clear"
	CloseTab          Msg = "closeTab"
	Search            Msg = "search"
	SearchPlaceholder Msg = "searchPlaceholder"
	CloseSearch       Msg = "closeSearch"
	PreviousMatch     Msg = "previousMatch"
	NextMatch         Msg = "nextMatch"
	ShowTabBar        Msg = "showTabBar"
	HideTabBar        Msg = "hideTabBar"
	CloseTerminal     Msg = "closeTerminal"
	CloseTerminalBody Msg = "closeTerminalBody"
	Cancel            Msg = "cancel"
	Close             Msg = "close"
	StartupFailed     Msg = "startupFailed"
	Restart           Msg = "restart"
)

// messages is each message in the catalog's languages, by BCP 47 tag. A
// language that leaves one out falls back to its parent, then to English.
var messages = map[Msg]map[string]string{
	Terminal: {
		"en":      "Terminal",
		"zh-Hans": "终端",
	},
	NewTab: {
		"en":      "New tab",
		"zh-Hans": "新建标签",
	},
	SplitRight: {
		"en":      "Split right",
		"zh-Hans": "向右分屏",
	},
	SplitDown: {
		"en":      "Split down",
		"zh-Hans": "向下分屏",
	},
	SplitLeft: {
		"en":      "Split left",
		"zh-Hans": "向左分屏",
	},
	SplitUp: {
		"en":      "Split up",
		"zh-Hans": "向上分屏",
	},
	Copy: {
		"en":      "Copy",
		"zh-Hans": "复制",
	},
	Paste: {
		"en":      "Paste",
		"zh-Hans": "粘贴",
	},
	SelectAll: {
		"en":      "Select all",
		"zh-Hans": "全选",
	},
	Clear: {
		"en":      "Clear",
		"zh-Hans": "清屏",
	},
	CloseTab: {
		"en":      "Close tab",
		"zh-Hans": "关闭标签页",
	},
	Search: {
		"en":      "Search",
		"zh-Hans": "搜索",
	},
	SearchPlaceholder: {
		"en":      "Search the terminal",
		"zh-Hans": "搜索终端内容",
	},
	CloseSearch: {
		"en":      "Close search",
		"zh-Hans": "关闭搜索",
	},
	PreviousMatch: {
		"en":      "Previous match",
		"zh-Hans": "上一个匹配",
	},
	NextMatch: {
		"en":      "Next match",
		"zh-Hans": "下一个匹配",
	},
	ShowTabBar: {
		"en":      "Show tab bar",
		"zh-Hans": "显示标签栏",
	},
	HideTabBar: {
		"en":      "Hide tab bar",
		"zh-Hans": "隐藏标签栏",
	},
	CloseTerminal: {
		"en":      "Close terminal",
		"zh-Hans": "关闭终端",
	},
	CloseTerminalBody: {
		"en":      "A program is still running in this terminal. Closing it will end the program.",
		"zh-Hans": "该终端里仍有程序在运行，关闭会结束它。",
	},
	Cancel: {
		"en":      "Cancel",
		"zh-Hans": "取消",
	},
	Close: {
		"en":      "Close",
		"zh-Hans": "关闭",
	},
	StartupFailed: {
		"en":      "The terminal failed to start",
		"zh-Hans": "终端启动失败",
	},
	Restart: {
		"en":      "Restart",
		"zh-Hans": "重启",
	},
}

// In returns m in lang, or in the closest language the catalog has for it,
// English at the end.
func In(locale string, m Msg) string {
	lang := Catalog.Match(locale)
	// The catalog has Chinese only in Simplified script, but every Chinese
	// locale (zh-TW and zh-HK included) asks for Chinese, not English.
	if lang == Catalog.Source() && baseLanguage(locale) == "zh" {
		lang = "zh-Hans"
	}
	for l := lang; l != ""; l = nsgi18n.Parent(l) {
		if s, ok := messages[m][l]; ok {
			return s
		}
	}
	return messages[m][Catalog.Source()]
}

// baseLanguage is locale's language alone: "zh" for "zh-Hans-CN".
func baseLanguage(locale string) string {
	l := strings.ToLower(locale)
	if i := strings.IndexAny(l, "-_"); i >= 0 {
		l = l[:i]
	}
	return l
}

// Language is the language the app shows under cx: of the catalog's, the
// one that suits the system locale best, English at the end. Read in a
// binding, it follows the locale as it changes.
func Language(cx *core.Scope) string { return nsgi18n.Language(cx) }

// T is In for the language the app shows under cx.
func T(cx *core.Scope, m Msg) string { return In(Language(cx), m) }
