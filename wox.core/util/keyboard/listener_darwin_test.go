//go:build darwin

package keyboard

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"testing"
	"time"
)

// Carbon disallows duplicate registrations in one process even without exclusivity.
// Re-exec the test binary so the second owner has its own WindowServer connection.
func TestRegisterGlobalHotkeyAcrossProcessesDarwin(t *testing.T) {
	const modeEnv = "WOX_TEST_CARBON_OWNER"
	const modifiers = ModifierCtrl | ModifierShift | ModifierAlt | ModifierSuper
	const key = KeyF18
	if mode := os.Getenv(modeEnv); mode != "" {
		for _, register := range []func(Modifier, Key, func()) (HotkeyRegistration, error){TryRegisterGlobalHotkey, RegisterGlobalHotkey} {
			reg, err := register(modifiers, key, func() {})
			if reg != nil {
				if releaseErr := reg.Unregister(); releaseErr != nil {
					t.Fatal(releaseErr)
				}
			}
			if mode == "held" && !errors.Is(err, ErrHotkeyConflict) {
				t.Fatalf("exclusive owner did not block registration: %v", err)
			}
			if mode == "released" && (err != nil || reg == nil) {
				t.Fatalf("registration after release: %v", err)
			}
		}
		if mode == "held" {
			// Simulate the disabled Spotlight fallback without changing system shortcuts.
			// Carbon accepts this registration even though the parent owns every press.
			code, err := keyToDarwinKeyCode(key)
			if err != nil {
				t.Fatal(err)
			}
			called := false
			shared, err := registerCarbonHotkey(modifiers, code, func() { called = true }, carbonShared)
			if err != nil {
				t.Fatal(err)
			}
			defer shared.Unregister()
			listener := shared.(*hotkeyRegistration)
			if !listener.DeliveryPending() {
				t.Fatal("a shared listener was confirmed without delivery")
			}
			// Exercise the dispatch callback without generating system-wide input.
			managerMu.Lock()
			press := hotkeyCallbacks[listener.id]
			managerMu.Unlock()
			press()
			if listener.DeliveryPending() || !called {
				t.Fatal("delivery did not confirm and forward the shortcut")
			}
		}
		return
	}

	checkChild := func(mode string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestRegisterGlobalHotkeyAcrossProcessesDarwin$")
		cmd.Env = append(os.Environ(), modeEnv+"="+mode)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("second process (%s): %v\n%s", mode, err, out)
		}
	}
	owner, err := RegisterGlobalHotkey(modifiers, key, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Unregister()
	checkChild("held")
	if err := owner.Unregister(); err != nil {
		t.Fatal(err)
	}
	checkChild("released")
}

// Disabled shortcuts elsewhere in System Settings must not weaken exclusivity.
func TestSpotlightChordDarwin(t *testing.T) {
	for _, tc := range []struct {
		modifiers Modifier
		key       Key
		want      bool
	}{
		{ModifierSuper, KeySpace, true},
		{ModifierSuper | ModifierAlt, KeySpace, true},
		{ModifierSuper | ModifierShift, KeySpace, false},
		{ModifierSuper | ModifierCtrl, KeySpace, false},
		{ModifierSuper, KeyF18, false},
		{ModifierAlt, KeySpace, false},
	} {
		if got := spotlightChord(tc.modifiers, tc.key); got != tc.want {
			t.Errorf("spotlightChord(%d, %d) = %t", tc.modifiers, tc.key, got)
		}
	}
}

func TestRegisterGlobalHotkeyExclusiveConflictDarwin(t *testing.T) {
	modifiers := ModifierCtrl | ModifierShift | ModifierAlt | ModifierSuper
	key := KeyF19

	first, err := RegisterGlobalHotkey(modifiers, key, func() {})
	if err != nil {
		t.Fatalf("first RegisterGlobalHotkey failed: %v", err)
	}
	defer func() {
		if first != nil {
			_ = first.Unregister()
		}
	}()

	if duplicate, err := RegisterGlobalHotkey(modifiers, key, func() {}); err == nil {
		_ = duplicate.Unregister()
		t.Fatal("duplicate RegisterGlobalHotkey succeeded, want ErrHotkeyConflict")
	} else if !errors.Is(err, ErrHotkeyConflict) {
		t.Fatalf("duplicate RegisterGlobalHotkey err = %v, want ErrHotkeyConflict", err)
	}

	if err := first.Unregister(); err != nil {
		t.Fatalf("first Unregister failed: %v", err)
	}
	first = nil

	second, err := RegisterGlobalHotkey(modifiers, key, func() {})
	if err != nil {
		t.Fatalf("re-register after Unregister failed: %v", err)
	}
	defer func() {
		_ = second.Unregister()
	}()
}
