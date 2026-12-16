package ui

import (
	"encoding/json"
	"strings"
	"testing"
	"wox/common/icons"
	"wox/plugin"
	"wox/ui/woxview"

	"github.com/stretchr/testify/require"
)

func TestFilesystemPermissionReviewDialogDefaultsCheckedAndSubmits(t *testing.T) {
	tr := func(key string) string { return strings.TrimPrefix(key, "ui_") }
	req := plugin.FilesystemPermissionReviewRequest{
		PluginID: "obsidian",
		Name:     "Obsidian",
		Reason:   "Discover and index Obsidian vaults",
		Icon:     icons.Get(icons.SettingsPlugins),
		Paths:    []string{"/Users/demo/Library/Application Support/obsidian/obsidian.json", "/Users/demo/Notes"},
	}
	d := filesystemPermissionReviewDialog{
		request:  req,
		tr:       tr,
		finished: make(chan reviewOutcome, 1),
	}
	opts := d.options()
	require.Equal(t, plugin.WindowPresentationOverlay, opts.Window.Presentation)
	require.True(t, *opts.Window.Focusable)
	require.True(t, *opts.Window.Topmost)

	doc := opts.Content.Data
	tree, err := woxview.Parse([]byte(doc))
	require.NoError(t, err)
	require.NotNil(t, tree.TitleBar())
	require.Contains(t, doc, "obsidian.json")
	require.Contains(t, doc, "/Users/demo/Notes")
	require.Contains(t, doc, "Discover and index Obsidian vaults")
	require.Contains(t, doc, "select_all")
	require.Contains(t, doc, "deselect_all")
	require.Contains(t, doc, `"value":true`)

	payload, err := json.Marshal(map[string]any{
		"Handler": "apply",
		"Args":    []any{map[string]bool{"0": true, "1": false}},
	})
	require.NoError(t, err)
	d.handleEvent(plugin.WindowEvent{Type: plugin.WindowEventWoxView, Data: payload})
	outcome := <-d.finished
	require.NoError(t, outcome.err)
	require.Equal(t, []bool{true, false}, outcome.choices)

	cancelPayload, _ := json.Marshal(map[string]any{"Handler": "cancel"})
	d.handleEvent(plugin.WindowEvent{Type: plugin.WindowEventWoxView, Data: cancelPayload})
	cancelOutcome := <-d.finished
	require.NoError(t, cancelOutcome.err)
	require.Nil(t, cancelOutcome.choices)
}

func TestFilesystemWritePermissionReviewDialogLayoutAndSubmits(t *testing.T) {
	tr := func(key string) string { return strings.TrimPrefix(key, "ui_") }
	req := plugin.FilesystemPermissionReviewRequest{
		PluginID:        "obsidian",
		Name:            "Obsidian",
		Reason:          "Edit notes in vault",
		Icon:            icons.Get(icons.SettingsPlugins),
		Paths:           []string{"/Users/demo/Documents/MyVault"},
		Access:          plugin.FilesystemAccessReadWrite,
		WriteExtensions: []string{".md", ".canvas"},
	}
	d := filesystemPermissionReviewDialog{
		request:  req,
		tr:       tr,
		finished: make(chan reviewOutcome, 1),
	}
	opts := d.options()
	require.Equal(t, float64(540), *opts.Window.Width)
	require.Equal(t, float64(420), *opts.Window.MinWidth)

	doc := opts.Content.Data
	tree, err := woxview.Parse([]byte(doc))
	require.NoError(t, err)
	require.NotNil(t, tree.TitleBar())
	require.Contains(t, doc, `"type":"tag"`)
	require.Contains(t, doc, `".md"`)
	require.Contains(t, doc, `".canvas"`)
	require.Contains(t, doc, `"type":"divider"`)
	require.Contains(t, doc, "plugin_filesystem_write_permission_allow")

	payload, err := json.Marshal(map[string]any{
		"Handler": "apply",
		"Args":    []any{map[string]bool{"0": true}},
	})
	require.NoError(t, err)
	d.handleEvent(plugin.WindowEvent{Type: plugin.WindowEventWoxView, Data: payload})
	outcome := <-d.finished
	require.NoError(t, outcome.err)
	require.Equal(t, []bool{true}, outcome.choices)
}
