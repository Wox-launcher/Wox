package keyboard

import "fmt"

// ReplayStandaloneTap is unavailable for passive Linux raw listeners.
func ReplayStandaloneTap(nativeCode uint32) error {
	return fmt.Errorf("standalone hold hotkeys are unavailable on Linux")
}

// ForegroundInputTarget is unavailable without intercepting input.
func ForegroundInputTarget() uint64 { return 0 }

// StandaloneHoldListenerReady reports whether the intercepting listener is active.
func StandaloneHoldListenerReady() bool { return false }
