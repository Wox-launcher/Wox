package raycast

import (
	"context"
	"testing"

	"wox/common"
	"wox/plugin"

	"github.com/stretchr/testify/require"
)

// An unavailable plugin disables only its unverified rows, even after a successful batch.
func TestNoteImportPreviewDispatchAndUnavailableDestination(t *testing.T) {
	notes := make([]mappedNote, 513)
	notes[0] = mappedNote{id: "note:0", title: "清单", body: "☑ 完成", sourceID: "old-id"}
	calls := 0
	previewNoteImports(t.Context(), notes, func(_ context.Context, caller *plugin.Instance, option plugin.InvokePluginToolOption) plugin.InvokePluginToolResult {
		calls++
		require.Nil(t, caller)
		require.Equal(t, common.NotesPluginID, option.PluginId)
		require.Equal(t, "preview_note_imports", option.Name)
		items := option.Arguments["items"].([]map[string]string)
		if calls == 2 {
			require.Len(t, items, 1)
			return plugin.InvokePluginToolResult{Error: &plugin.PluginToolError{Code: plugin.PluginToolErrorPluginUnavailable}}
		}
		require.Len(t, items, 512)
		require.Equal(t, map[string]string{
			"fingerprint": "a02beb5aa1dbff2a11a074f4862e707c672c5c67618b85bb44cc3f29a5454c0f",
			"titleHash":   "188bc79127e8665017dae5c4f15929d8ecb26dfa61b99019dc2e4c05f7bb14b2",
			"bodyHash":    "a5cd22be7adfee0904795248d05cc6575c44debbeb6ad8aa74a99999a0afb500",
		}, items[0])
		states := make([]any, len(items))
		for i := range states {
			states[i] = "exists"
		}
		states[1], states[2] = "conflict", "new"
		return plugin.InvokePluginToolResult{Output: map[string]any{"statuses": states}}
	})
	require.Equal(t, 2, calls)
	require.Equal(t, statusExists, notes[0].status)
	require.Equal(t, statusConflict, notes[1].status)
	items := noteItems(notes)
	require.Len(t, items, 2)
	require.True(t, items[0].Selectable)
	require.False(t, items[1].Selectable)
	require.Equal(t, statusUnsupported, items[1].Status)
}
