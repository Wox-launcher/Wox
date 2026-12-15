//go:build darwin

package quickjump

import (
	"testing"
	"wox/util/keyboard"
)

func TestDarwinRawKeySkipsPrintableKeysWhenTypeToSearchDisabled(t *testing.T) {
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
