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

func TestNetworkPermissionReviewDialogDefaultsCheckedAndSubmits(t *testing.T) {
	tr := func(key string) string { return strings.TrimPrefix(key, "ui_") }
	req := plugin.NetworkPermissionReviewRequest{
		PluginID: "rss",
		Name:     "RSS Reader",
		Reason:   "Fetch subscribed RSS feeds",
		Icon:     icons.Get(icons.SettingsPlugins),
		Hosts:    []string{"blog.example.com", "news.example.org"},
	}
	d := networkPermissionReviewDialog{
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
	require.Contains(t, doc, "blog.example.com")
	require.Contains(t, doc, "news.example.org")
	require.Contains(t, doc, "Fetch subscribed RSS feeds")
	require.Contains(t, doc, "select_all")
	require.Contains(t, doc, "deselect_all")
	// Checkboxes for runtime network prompts default to true so users can click Allow directly.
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
