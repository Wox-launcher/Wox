//go:build windows

package quickjump

import (
	"testing"
	"wox/util/keyboard"
)

func TestTypeToSearchPreservesExplorerFunctionKeys(t *testing.T) {
	for _, key := range []keyboard.Key{
		keyboard.KeyF2,
		keyboard.KeyF3,
		keyboard.KeyF4,
		keyboard.KeyF5,
		keyboard.KeyF6,
		keyboard.KeyF10,
		keyboard.KeyF11,
	} {
		event := keyboard.RawKeyEvent{
			Type:      keyboard.EventTypeKeyDown,
			Key:       key,
			Character: key.Character(),
		}
		if shouldDispatchTypeToSearch(event) {
			t.Fatalf("%s triggered type-to-search", key.Character())
		}
	}
}

func TestTypeToSearchAcceptsUnassignedFunctionKey(t *testing.T) {
	event := keyboard.RawKeyEvent{
		Type:      keyboard.EventTypeKeyDown,
		Key:       keyboard.KeyF7,
		Character: "f7",
	}
	if !shouldDispatchTypeToSearch(event) {
		t.Fatal("F7 did not trigger type-to-search")
	}
}

func TestWindowsRawKeySkipsPrintableKeysWhenTypeToSearchDisabled(t *testing.T) {
	t.Cleanup(func() {
		setTypeToSearchEnabled(true)
		stateMu.Lock()
		currentState = stateNone
		explorerKeyListener = nil
		dialogKeyListener = nil
		stateMu.Unlock()
	})

	explorerCalls := 0
	dialogCalls := 0
	stateMu.Lock()
	currentState = stateExplorer
	explorerKeyListener = func(string) { explorerCalls++ }
	dialogKeyListener = func(string) { dialogCalls++ }
	stateMu.Unlock()

	setTypeToSearchEnabled(false)
	consumed := handleExplorerRawKeyEvent(keyboard.RawKeyEvent{
		Type:      keyboard.EventTypeKeyDown,
		Key:       keyboard.KeyA,
		Character: "a",
	})
	if consumed {
		t.Fatal("expected printable key not to be consumed when type-to-search is disabled")
	}
	if explorerCalls != 0 || dialogCalls != 0 {
		t.Fatalf("expected no listener calls when type-to-search is disabled, got explorer=%d dialog=%d", explorerCalls, dialogCalls)
	}
}
