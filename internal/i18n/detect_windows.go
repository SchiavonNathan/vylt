//go:build windows

package i18n

import "syscall"

var (
	modKernel32               = syscall.NewLazyDLL("kernel32.dll")
	procGetUserDefaultUILang  = modKernel32.NewProc("GetUserDefaultUILanguage")
)

const langPortuguesePrimary = 0x16 // LANG_PORTUGUESE

// detectSystemLang inspects the Windows UI language and returns LangPT for Portuguese, LangEN otherwise.
func detectSystemLang() Lang {
	if procGetUserDefaultUILang.Find() != nil {
		return LangEN
	}
	langID, _, _ := procGetUserDefaultUILang.Call()
	primary := uint16(langID) & 0x03FF
	if primary == langPortuguesePrimary {
		return LangPT
	}
	return LangEN
}
