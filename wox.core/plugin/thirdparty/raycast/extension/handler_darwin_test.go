//go:build darwin && cgo

package extension

import "testing"

// TestDefaultApplicationInvalidInput keeps invalid and relative targets out of Launch Services.
func TestDefaultApplicationInvalidInput(t *testing.T) {
	for _, target := range []string{"", "relative.txt", "/tmp/example\x00.txt"} {
		if _, err := defaultApplication(target); err == nil {
			t.Fatal("unexpected handler for invalid target")
		}
	}
}
