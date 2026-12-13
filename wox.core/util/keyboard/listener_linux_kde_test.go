//go:build linux && cgo

package keyboard

import (
	"reflect"
	"testing"
	"wox/util"

	"github.com/godbus/dbus/v5"
)

// The fallback may only rename a confirmed Wox action whose label is stale.
func TestKDEShortcutLabelUpdates(t *testing.T) {
	app := util.LinuxDesktopAppID
	actions := [][]string{
		{app, "main", "Wox", "Wox global hotkey"},
		{app, "plugin", "Wox", "Dictation — Hotkey"},
		{app, "old", "Wox", "Wox global hotkey"},
		{"other", "main", "Other", "Existing"},
		{app, "blank", "Wox", "Existing"},
		{app, "main"},
	}
	spec := func(id, label string) portalShortcutSpec {
		return portalShortcutSpec{ID: id, Options: map[string]dbus.Variant{"description": dbus.MakeVariant(label)}}
	}
	specs := []portalShortcutSpec{spec("main", "Open Wox"), spec("plugin", "Dictation — Hotkey"), spec("missing", "Missing"), spec("blank", "")}
	want := [][]string{{app, "main", "Wox", "Open Wox"}}
	if got := kdeShortcutLabelUpdates(actions, specs); !reflect.DeepEqual(got, want) {
		t.Fatalf("label updates = %v, want %v", got, want)
	}
}

// Cleanup must retain disabled or remapped live actions and unrelated KDE entries.
func TestStaleKDEShortcutIDs(t *testing.T) {
	app := util.LinuxDesktopAppID
	active := []string{"wox_shortcut_LOGO_space", "wox_shortcut_ALT_semicolon"}
	actions := [][]string{
		{app, active[0], "Wox", "Wox global hotkey"},
		{app, active[1], "Wox", "Dictation — Hotkey"},
		{app, "wox_shortcut_CTRL_space", "Wox", "Open Wox"},
		{app, "custom", "Wox", "Wox global hotkey"},
		{"other", "wox_shortcut_ALT_space", "Other", "Wox global hotkey"},
		{app, "wox_shortcut_", "Wox", "Incomplete"},
		{app, "wox_shortcut_ALT_k"},
	}
	if got := staleKDEShortcutIDs(actions, active); !reflect.DeepEqual(got, []string{"wox_shortcut_CTRL_space"}) {
		t.Fatalf("stale IDs = %v", got)
	}
	if got := staleKDEShortcutIDs(actions[1:], active); len(got) != 0 {
		t.Fatalf("removed entries with missing live owner: %v", got)
	}
	if got := staleKDEShortcutIDs(actions, nil); len(got) != 0 {
		t.Fatalf("removed entries with empty group: %v", got)
	}
}
