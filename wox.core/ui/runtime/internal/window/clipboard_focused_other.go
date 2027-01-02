//go:build !linux

package window

// ReadFocusedClipboardText delegates to the platform clipboard backend off Linux.
func ReadFocusedClipboardText() (string, bool, error) { return "", false, nil }

// WriteFocusedClipboardText delegates to the platform clipboard backend off Linux.
func WriteFocusedClipboardText(string) (bool, error) { return false, nil }
