//go:build !windows

package launcher

import (
	"os"
	"strings"
)

// defaultLegacyTextEncodings prioritizes the regional CJK encoding matching the POSIX locale.
func defaultLegacyTextEncodings() []textPreviewEncoding {
	for _, env := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		value := strings.ToLower(strings.TrimSpace(os.Getenv(env)))
		if value == "" {
			continue
		}
		switch {
		case strings.HasPrefix(value, "zh_tw"), strings.HasPrefix(value, "zh_hk"), strings.HasPrefix(value, "zh_mo"):
			return legacyEncodingOrderForTag(textEncodingBig5)
		case strings.HasPrefix(value, "ja"):
			return legacyEncodingOrderForTag(textEncodingShiftJIS)
		case strings.HasPrefix(value, "ko"):
			return legacyEncodingOrderForTag(textEncodingEUCKR)
		case strings.HasPrefix(value, "zh"):
			return legacyEncodingOrderForTag(textEncodingGB18030)
		}
	}
	return legacyEncodingOrderForTag(textEncodingGB18030)
}
