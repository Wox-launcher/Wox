package ui

import (
	"testing"
	"wox/setting"
)

func TestFindUnregisteredQueryHotkey(t *testing.T) {
	qh := func(key string, disabled bool) setting.QueryHotkey {
		return setting.QueryHotkey{Hotkey: key, Disabled: disabled}
	}
	registered := func(keys ...string) func(string) bool {
		return func(key string) bool {
			for _, k := range keys {
				if k == key {
					return true
				}
			}
			return false
		}
	}

	for _, tc := range []struct {
		name          string
		previous      []setting.QueryHotkey
		next          []setting.QueryHotkey
		wasRegistered func(string) bool
		isRegistered  func(string) bool
		want          string
	}{
		{"new failing hotkey", nil, []setting.QueryHotkey{qh("ctrl+x", false)}, registered(), registered(), "ctrl+x"},
		{"changed failing hotkey", []setting.QueryHotkey{qh("ctrl+a", false)}, []setting.QueryHotkey{qh("ctrl+x", false)}, registered("ctrl+a"), registered(), "ctrl+x"},
		{"re-enabled failing hotkey", []setting.QueryHotkey{qh("ctrl+x", true)}, []setting.QueryHotkey{qh("ctrl+x", false)}, registered(), registered(), "ctrl+x"},
		{"unrelated previously failing hotkey is tolerated", []setting.QueryHotkey{qh("ctrl+x", false)}, []setting.QueryHotkey{qh("ctrl+x", false), qh("ctrl+b", false)}, registered(), registered("ctrl+b"), ""},
		{"duplicate of previously failing hotkey is rejected", []setting.QueryHotkey{qh("ctrl+x", false)}, []setting.QueryHotkey{qh("ctrl+x", false), qh("ctrl+x", false)}, registered(), registered(), "ctrl+x"},
		{"disabled and empty rows are ignored", nil, []setting.QueryHotkey{qh("ctrl+x", true), qh("  ", false)}, registered(), registered(), ""},
		{"all registered", nil, []setting.QueryHotkey{qh("ctrl+x", false)}, registered(), registered("ctrl+x"), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := findUnregisteredQueryHotkey(tc.previous, tc.next, tc.wasRegistered, tc.isRegistered); got != tc.want {
				t.Fatalf("findUnregisteredQueryHotkey = %q, want %q", got, tc.want)
			}
		})
	}
}
