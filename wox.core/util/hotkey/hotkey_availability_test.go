package hotkey

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"wox/util/keyboard"
)

func TestCheckHotkeyAvailabilityProbesWithoutRegistrationRetries(t *testing.T) {
	originalRegister := registerGlobalHotkey
	originalTry := tryRegisterGlobalHotkey
	t.Cleanup(func() {
		registerGlobalHotkey = originalRegister
		tryRegisterGlobalHotkey = originalTry
	})

	tryCalls := 0
	registerGlobalHotkey = func(keyboard.Modifier, keyboard.Key, func()) (keyboard.HotkeyRegistration, error) {
		t.Fatal("availability probe used the retrying registrar")
		return nil, nil
	}
	tryRegisterGlobalHotkey = func(keyboard.Modifier, keyboard.Key, func()) (keyboard.HotkeyRegistration, error) {
		tryCalls++
		return nil, fmt.Errorf("failed to register hotkey (err=1409)")
	}

	available, err := CheckHotkeyAvailability(context.Background(), "ctrl+shift+p")
	if available || err != nil {
		t.Fatalf("probe = available=%v err=%v, want a fast conflict", available, err)
	}
	if tryCalls != availabilityProbeMaxAttempts {
		t.Fatalf("probe attempts = %d, want %d one-shot registrations", tryCalls, availabilityProbeMaxAttempts)
	}
}

func TestCheckHotkeyAvailabilityPreservesBackendError(t *testing.T) {
	original := platformHotkeyAvailableCheck
	t.Cleanup(func() { platformHotkeyAvailableCheck = original })
	for _, backendErr := range []error{keyboard.ErrHotkeyConflict, keyboard.ErrGlobalHotkeysUnavailable, errors.New("unreadable configuration")} {
		platformHotkeyAvailableCheck = func(context.Context, string) (bool, bool, error) {
			return false, true, backendErr
		}
		available, err := CheckHotkeyAvailability(context.Background(), "Ctrl+K")
		if available || !errors.Is(err, backendErr) {
			t.Fatalf("lost backend error: available=%v err=%v want=%v", available, err, backendErr)
		}
	}
}

type probeRegistrationStub struct {
	unregistered int
}

// Probing a second owner must never replace or unregister the live callback.
func TestProbeHotkeyAvailabilityPreservesDoubleModifier(t *testing.T) {
	defer replaceRawKeyListenerForTest(t, func(keyboard.RawKeyHandler) (keyboard.RawKeySubscription, error) {
		return noopRawKeySubscription{}, nil
	})()
	original := platformHotkeyAvailableCheck
	platformHotkeyAvailableCheck = nil
	t.Cleanup(func() { platformHotkeyAvailableCheck = original })

	called := false
	if err := registerDoubleHotKey(keyboard.KeyCtrl, func() { called = true }); err != nil {
		t.Fatal(err)
	}
	defer unregisterDoubleHotKey(keyboard.KeyCtrl)
	available, err := ProbeHotkeyAvailability(t.Context(), "ctrl+ctrl")
	if available || err != nil {
		t.Errorf("occupied double Ctrl probe = %t, %v", available, err)
	}
	callback, ok := doubleKeyCallbacks.Load(keyboard.KeyCtrl)
	if !ok {
		t.Fatal("probe removed the existing callback")
	}
	callback()
	if !called {
		t.Fatal("probe replaced the existing callback")
	}
}

func (s *probeRegistrationStub) Unregister() error {
	s.unregistered++
	return nil
}

func TestProbeHotkeyAvailabilitySingleAttempt(t *testing.T) {
	originalRegister := registerGlobalHotkey
	originalTry := tryRegisterGlobalHotkey
	originalPlatform := platformHotkeyAvailableCheck
	t.Cleanup(func() {
		registerGlobalHotkey = originalRegister
		tryRegisterGlobalHotkey = originalTry
		platformHotkeyAvailableCheck = originalPlatform
	})
	platformHotkeyAvailableCheck = nil
	registerGlobalHotkey = func(keyboard.Modifier, keyboard.Key, func()) (keyboard.HotkeyRegistration, error) {
		t.Fatal("quiet probe used the retrying registrar")
		return nil, nil
	}

	t.Run("unavailable stops after one attempt", func(t *testing.T) {
		tryCalls := 0
		tryRegisterGlobalHotkey = func(keyboard.Modifier, keyboard.Key, func()) (keyboard.HotkeyRegistration, error) {
			tryCalls++
			return nil, fmt.Errorf("failed to register hotkey (err=1409)")
		}
		available, err := ProbeHotkeyAvailability(context.Background(), "alt+space")
		if available || err != nil {
			t.Fatalf("probe = available=%v err=%v, want (false, nil)", available, err)
		}
		if tryCalls != 1 {
			t.Fatalf("probe attempts = %d, want 1", tryCalls)
		}
	})

	t.Run("available unregisters immediately", func(t *testing.T) {
		stub := &probeRegistrationStub{}
		tryRegisterGlobalHotkey = func(keyboard.Modifier, keyboard.Key, func()) (keyboard.HotkeyRegistration, error) {
			return stub, nil
		}
		available, err := ProbeHotkeyAvailability(context.Background(), "alt+space")
		if !available || err != nil {
			t.Fatalf("probe = available=%v err=%v, want (true, nil)", available, err)
		}
		if stub.unregistered != 1 {
			t.Fatalf("unregistered = %d, want 1", stub.unregistered)
		}
	})

	t.Run("shared listener cannot prove delivery", func(t *testing.T) {
		tryRegisterGlobalHotkey = func(keyboard.Modifier, keyboard.Key, func()) (keyboard.HotkeyRegistration, error) {
			return nil, keyboard.ErrHotkeyNeedsConfirmation
		}
		for _, probe := range []func(context.Context, string) (bool, error){ProbeHotkeyAvailability, CheckHotkeyAvailability} {
			if available, err := probe(t.Context(), "cmd+space"); available || !errors.Is(err, keyboard.ErrHotkeyNeedsConfirmation) {
				t.Fatalf("unconfirmed listener probe = %t, %v", available, err)
			}
		}
	})

	t.Run("propagates unavailable backend error", func(t *testing.T) {
		tryRegisterGlobalHotkey = func(keyboard.Modifier, keyboard.Key, func()) (keyboard.HotkeyRegistration, error) {
			return nil, fmt.Errorf("no portal: %w", keyboard.ErrGlobalHotkeysUnavailable)
		}
		available, err := ProbeHotkeyAvailability(context.Background(), "alt+space")
		if available || !errors.Is(err, keyboard.ErrGlobalHotkeysUnavailable) {
			t.Fatalf("probe = available=%v err=%v, want ErrGlobalHotkeysUnavailable", available, err)
		}
	})
}
