//go:build linux && cgo

package keyboard

import "testing"

func TestKDEDeleteRelayLeavesModifiedDeleteAlone(t *testing.T) {
	deleteCode, _ := keyToEvdevKeyCode(KeyDelete)
	for _, modifier := range []Key{KeyLeftCtrl, KeyRightAlt, KeyCapsLock} {
		t.Run(modifier.Character(), func(t *testing.T) {
			modifierCode, _ := keyToEvdevKeyCode(modifier)
			first, second := &kdeRelayDevice{}, &kdeRelayDevice{}
			relay := &kdeHoldRelay{code: deleteCode, devices: []*kdeRelayDevice{first, second}, handler: func(RawKeyEvent) bool {
				t.Fatal("modified Delete entered standalone hold tracking")
				return false
			}}
			relay.consumeKey(first, modifierCode, 1)
			if relay.consumeKey(second, deleteCode, 1) || relay.consumeKey(second, deleteCode, 2) {
				t.Fatal("modified Delete press or repeat was consumed")
			}
			relay.consumeKey(first, modifierCode, 0)
			if relay.consumeKey(second, deleteCode, 0) {
				t.Fatal("Delete release was consumed after the modifier was released")
			}
		})
	}
}
