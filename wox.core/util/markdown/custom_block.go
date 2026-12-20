package markdown

import (
	"strings"
	"unicode"

	"github.com/yuin/goldmark/ast"
)

const (
	// CustomBlockFencePrefix marks a fenced code block as a host-rendered custom slot.
	CustomBlockFencePrefix = "wox-block:"
	// MaxCustomBlockKeyBytes bounds custom block slot keys to match WoxView node key limits.
	MaxCustomBlockKeyBytes = 256
)

// ValidateCustomBlockKey reports whether key is a non-empty, printable slot identifier.
func ValidateCustomBlockKey(key string) bool {
	if len(key) == 0 || len(key) > MaxCustomBlockKeyBytes {
		return false
	}
	for _, r := range key {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// ParseCustomBlockFence extracts a valid custom block key from a fenced code info string.
func ParseCustomBlockFence(info string) (key string, ok bool) {
	trimmed := strings.Trim(info, " \t")
	key, found := strings.CutPrefix(trimmed, CustomBlockFencePrefix)
	if !found || !ValidateCustomBlockKey(key) {
		return "", false
	}
	return key, true
}

// ExtractCustomBlock extracts the slot key and fallback text from a Goldmark fenced code block.
func ExtractCustomBlock(node *ast.FencedCodeBlock, source []byte) (key, fallbackText string, ok bool) {
	if node == nil || node.Info == nil {
		return "", "", false
	}
	key, ok = ParseCustomBlockFence(string(node.Info.Segment.Value(source)))
	if !ok {
		return "", "", false
	}
	return key, strings.TrimSuffix(string(node.Text(source)), "\n"), true
}

// FormatCustomBlockFence serializes a custom block slot and its fallback text using a fence
// long enough to avoid collisions with backticks inside fallbackText.
func FormatCustomBlockFence(key, fallbackText string) string {
	fenceLen := 3
	run := 0
	for i := 0; i < len(fallbackText); i++ {
		if fallbackText[i] == '`' {
			run++
			if run+1 > fenceLen {
				fenceLen = run + 1
			}
		} else {
			run = 0
		}
	}
	fence := strings.Repeat("`", fenceLen)
	if fallbackText == "" {
		return fence + CustomBlockFencePrefix + key + "\n" + fence
	}
	return fence + CustomBlockFencePrefix + key + "\n" + fallbackText + "\n" + fence
}
