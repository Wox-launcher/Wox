package ui

import (
	"context"
	"errors"
	"testing"
	"wox/plugin"
	"wox/setting"
	"wox/ui/contract"

	"github.com/stretchr/testify/require"
)

// The displayed row can combine several triggers as well as repeated identical templates.
func TestPluginHotkeyEdits(t *testing.T) {
	items := []setting.QueryHotkey{{Query: "other open ", Hotkey: "ctrl+a"}, {Query: "other open ", Hotkey: "ctrl+b", Name: "Example", Width: 455, Disabled: true, HideToolbar: true}}
	original := plugin.PluginHotkeyBinding{Index: 1, Value: items[1]}
	targets := []plugin.PluginHotkeyTarget{{Command: "open", Query: "example open ", Bindings: []plugin.PluginHotkeyBinding{original}}}
	edit := contract.PluginQueryHotkeyEdit{Query: "example open ", Hotkey: "ctrl+c", Original: &original, IsSilentExecution: true}
	next, err := editedPluginHotkeys(items, targets, edit)
	require.NoError(t, err)
	require.Equal(t, items[0], next[0])
	want := items[1]
	want.Hotkey = "ctrl+c"
	want.IsSilentExecution = true
	require.Equal(t, want, next[1])
	_, err = editedPluginHotkeys(next, targets, edit)
	require.ErrorIs(t, err, errPluginHotkeyChanged)
	edit.Original = nil
	next, err = editedPluginHotkeys(items, targets, edit)
	require.NoError(t, err)
	require.Equal(t, "example open ", next[2].Query)
	require.True(t, next[2].IsSilentExecution)
	require.Equal(t, items, next[:2])
}

// Registration must precede storage, and a failed commit must restore the original query callback.
func TestPluginHotkeyCommitFailures(t *testing.T) {
	before := []setting.QueryHotkey{{Hotkey: "ctrl+alt+q", Query: "sample "}}
	after := []setting.QueryHotkey{{Hotkey: "ctrl+alt+q", Query: "changed "}}
	for _, failure := range []string{"register", "persist", "restore"} {
		t.Run(failure, func(t *testing.T) {
			var calls []string
			err := commitQueryHotkeys(t.Context(), before, after, func(_ context.Context, items []setting.QueryHotkey) error {
				calls = append(calls, items[0].Query)
				if failure == "register" || failure == "restore" && len(calls) > 1 {
					return errors.New("registration failed")
				}
				return nil
			}, func(items []setting.QueryHotkey) error {
				require.Equal(t, after, items)
				calls = append(calls, "persist")
				return errors.New("storage failed")
			})
			require.Error(t, err)
			if failure == "register" {
				require.Equal(t, []string{"changed "}, calls)
			} else {
				require.Equal(t, []string{"changed ", "persist", "sample "}, calls)
			}
			if failure == "restore" {
				require.EqualError(t, pluginHotkeySaveError(err), "i18n:ui_plugin_hotkey_restore_failed")
			}
		})
	}
}
