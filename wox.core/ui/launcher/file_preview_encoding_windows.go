//go:build windows

package launcher

import "golang.org/x/sys/windows"

var kernel32GetACP = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetACP")

// defaultLegacyTextEncodings prioritizes the Windows active ANSI code page.
func defaultLegacyTextEncodings() []textPreviewEncoding {
	codePage, _, _ := kernel32GetACP.Call()
	switch uint32(codePage) {
	case 950:
		return legacyEncodingOrderForTag(textEncodingBig5)
	case 932:
		return legacyEncodingOrderForTag(textEncodingShiftJIS)
	case 949:
		return legacyEncodingOrderForTag(textEncodingEUCKR)
	default:
		return legacyEncodingOrderForTag(textEncodingGB18030)
	}
}
