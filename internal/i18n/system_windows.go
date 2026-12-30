package i18n

import "golang.org/x/sys/windows"

var procGetUserDefaultUILanguage = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage")

// System returns the texts for the Windows display language of the user.
func System() *Text {
	id, _, _ := procGetUserDefaultUILanguage.Call()
	return For(uint16(id))
}
