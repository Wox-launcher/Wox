//go:build darwin

package ime

import "testing"

func TestCopyCurrentInputMethodIDDoesNotCrash(t *testing.T) {
	// Read-only probe: verifies CoreFoundation memory management without mutating
	// the user's active input source. Headless/sandboxed sessions may return "".
	_ = currentInputMethodID()
}
