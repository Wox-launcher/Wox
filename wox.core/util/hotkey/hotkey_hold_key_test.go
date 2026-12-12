package hotkey

import (
	"context"
	"testing"
	"time"
	"wox/util/keyboard"
)

// TestStandaloneHoldTapAndHold checks replay, auto-repeat, and lifecycle ordering.
func TestStandaloneHoldTapAndHold(t *testing.T) {
	replayed := make(chan uint32, 2)
	transitions := make(chan HoldTransition, 2)
	h := &standaloneHold{key: keyboard.KeyDelete, replay: func(code uint32) error {
		replayed <- code
		return nil
	}, onTransition: func(event HoldTransition) { transitions <- event }}
	down := keyboard.RawKeyEvent{Type: keyboard.EventTypeKeyDown, Key: keyboard.KeyDelete, NativeKeyCode: 46}
	up := keyboard.RawKeyEvent{Type: keyboard.EventTypeKeyUp, Key: keyboard.KeyDelete, NativeKeyCode: 46}
	if !h.handle(down) || !h.handle(up) {
		t.Fatal("short press was not consumed")
	}
	select {
	case code := <-replayed:
		if code != 46 {
			t.Fatalf("replayed code = %d", code)
		}
	case <-time.After(time.Second):
		t.Fatal("short press was not replayed")
	}
	if !h.handle(down) || !h.handle(down) {
		t.Fatal("hold or repeat was not consumed")
	}
	select {
	case event := <-transitions:
		if !event.Started {
			t.Fatalf("first transition = %+v", event)
		}
	case <-time.After(holdPressDelay + time.Second):
		t.Fatal("hold did not start")
	}
	if !h.handle(up) {
		t.Fatal("hold release was not consumed")
	}
	select {
	case event := <-transitions:
		if event.Started || event.Reason != HoldEndReleased {
			t.Fatalf("release = %+v", event)
		}
	case <-time.After(time.Second):
		t.Fatal("hold did not end")
	}
	select {
	case code := <-replayed:
		t.Fatalf("hold replayed code %d", code)
	default:
	}
}

// TestStandaloneHoldGroupRegistersAndUnregisters verifies the plugin registration path.
func TestStandaloneHoldGroupRegistersAndUnregisters(t *testing.T) {
	// A fake raw subscription cannot make the native macOS event tap ready.
	// Substitute the whole native registration so the group owns a real hold lifecycle.
	original := registerStandaloneHold
	t.Cleanup(func() { registerStandaloneHold = original })
	var hold *standaloneHold
	registerStandaloneHold = func(key keyboard.Key, onPress, onRelease func(), _ func(HoldTransition)) (*standaloneHold, error) {
		if key != keyboard.KeyDelete || onPress == nil || onRelease == nil {
			t.Fatal("expected a Delete hold with press and release callbacks")
		}
		hold = &standaloneHold{key: key, onPress: onPress, onRelease: onRelease}
		return hold, nil
	}
	group, err := RegisterGroup(context.Background(), []Spec{{CombineKey: "delete", Callback: func() {}, OnRelease: func() {}}})
	if err != nil {
		t.Fatal(err)
	}
	if keys := group.RegisteredCombineKeys(); len(keys) != 1 || keys[0] != "delete" || hold == nil {
		t.Fatalf("registered keys = %v, want a standalone Delete hold", keys)
	}
	group.Unregister(context.Background())
	if !hold.closed {
		t.Fatal("unregistering the group did not close the standalone hold")
	}
}

// TestStandaloneHoldClosesInterceptingListener covers the backend lifecycle without native devices.
func TestStandaloneHoldClosesInterceptingListener(t *testing.T) {
	previousSupport, previousListener := supportsStandaloneHold, tryAddStandaloneHoldListener
	t.Cleanup(func() { supportsStandaloneHold, tryAddStandaloneHoldListener = previousSupport, previousListener })
	supportsStandaloneHold = func(key keyboard.Key) bool { return key == keyboard.KeyDelete }
	listener := &testStandaloneHoldListener{}
	tryAddStandaloneHoldListener = func(key keyboard.Key, handler keyboard.RawKeyHandler) (keyboard.StandaloneHoldSubscription, bool, error) {
		if key != keyboard.KeyDelete {
			t.Fatalf("intercepting listener key = %v, want Delete", key)
		}
		listener.handler = handler
		return listener, true, nil
	}
	hold, err := startStandaloneHold(keyboard.KeyDelete, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	hold.close()
	if listener.handler == nil {
		t.Fatal("standalone hold did not register a key handler")
	}
	if !listener.closed {
		t.Fatal("standalone hold listener was not closed")
	}
}

type testStandaloneHoldListener struct {
	handler keyboard.RawKeyHandler
	closed  bool
}

func (s *testStandaloneHoldListener) ReplayTap(uint32) error { return nil }

func (s *testStandaloneHoldListener) Close() error {
	s.closed = true
	return nil
}

// TestStandaloneHoldPreservesModifiedKeysAndInterruptedTaps checks non-hold input.
func TestStandaloneHoldPreservesModifiedKeysAndInterruptedTaps(t *testing.T) {
	count := 0
	h := &standaloneHold{key: keyboard.KeyDelete, replay: func(uint32) error { count++; return nil }}
	down := keyboard.RawKeyEvent{Type: keyboard.EventTypeKeyDown, Key: keyboard.KeyDelete, NativeKeyCode: 46}
	modified := down
	modified.Modifiers = keyboard.ModifierCtrl
	if h.handle(modified) || h.handle(keyboard.RawKeyEvent{Type: keyboard.EventTypeKeyUp, Key: keyboard.KeyDelete}) {
		t.Fatal("modified Delete was consumed")
	}
	h.handle(down)
	h.handle(keyboard.RawKeyEvent{Type: keyboard.EventTypeKeyDown, Key: keyboard.KeyA})
	h.handle(keyboard.RawKeyEvent{Type: keyboard.EventTypeKeyUp, Key: keyboard.KeyDelete})
	if count != 1 {
		t.Fatalf("interrupted tap replays = %d", count)
	}
}

// TestStandaloneHoldCloseRestoresPendingTapAndIgnoresLateEvents covers teardown.
func TestStandaloneHoldCloseRestoresPendingTapAndIgnoresLateEvents(t *testing.T) {
	count := 0
	h := &standaloneHold{key: keyboard.KeyInsert, replay: func(uint32) error { count++; return nil }}
	down := keyboard.RawKeyEvent{Type: keyboard.EventTypeKeyDown, Key: keyboard.KeyInsert}
	if !h.handle(down) {
		t.Fatal("pending tap was not consumed")
	}
	h.close()
	if count != 1 || h.handle(down) {
		t.Fatalf("replays=%d or listener accepted input after close", count)
	}
}

// TestStandaloneHoldDoesNotReplayIntoAnotherTarget protects input after a focus change.
func TestStandaloneHoldDoesNotReplayIntoAnotherTarget(t *testing.T) {
	target := uint64(1)
	count := 0
	h := &standaloneHold{key: keyboard.KeyDelete, inputTarget: func() uint64 { return target }, replay: func(uint32) error { count++; return nil }}
	h.handle(keyboard.RawKeyEvent{Type: keyboard.EventTypeKeyDown, Key: keyboard.KeyDelete})
	target = 2
	h.handle(keyboard.RawKeyEvent{Type: keyboard.EventTypeKeyUp, Key: keyboard.KeyDelete})
	if count != 0 {
		t.Fatal("short press was replayed into a different target")
	}
}

// TestStandaloneHoldReplaysEachSupportedKey verifies the full standalone set.
func TestStandaloneHoldReplaysEachSupportedKey(t *testing.T) {
	keys := []keyboard.Key{keyboard.KeyDelete, keyboard.KeyInsert}
	for key := keyboard.KeyF1; key <= keyboard.KeyF24; key++ {
		keys = append(keys, key)
	}
	for _, key := range keys {
		count := 0
		h := &standaloneHold{key: key, replay: func(uint32) error { count++; return nil }}
		if !h.handle(keyboard.RawKeyEvent{Type: keyboard.EventTypeKeyDown, Key: key}) || !h.handle(keyboard.RawKeyEvent{Type: keyboard.EventTypeKeyUp, Key: key}) || count != 1 {
			t.Fatalf("key %v did not replay its short press", key)
		}
	}
}
