package notetool

import (
	"context"
	"testing"

	"wox/common"
	"wox/plugin"
	"wox/plugin/plugintest"

	"github.com/stretchr/testify/require"
)

type stubNotesInfoAPI struct {
	plugintest.StubAPI
	info plugin.GetPluginInfoResult
}

func (s stubNotesInfoAPI) GetPluginInfo(_ context.Context, option plugin.GetPluginInfoOption) plugin.GetPluginInfoResult {
	if option.PluginId == common.NotesPluginID {
		return s.info
	}
	return plugin.GetPluginInfoResult{}
}

func TestAvailableAndAppendCreateNoteAction(t *testing.T) {
	ctx := context.Background()

	require.False(t, Available(ctx, nil))
	require.False(t, Available(ctx, plugintest.StubAPI{}))
	require.False(t, Available(ctx, stubNotesInfoAPI{info: plugin.GetPluginInfoResult{
		PluginId: common.NotesPluginID, Installed: true, Enabled: false, Ready: true,
	}}))
	require.False(t, Available(ctx, stubNotesInfoAPI{info: plugin.GetPluginInfoResult{
		PluginId: common.NotesPluginID, Installed: true, Enabled: true, Ready: false,
	}}))

	readyAPI := stubNotesInfoAPI{info: plugin.GetPluginInfoResult{
		PluginId: common.NotesPluginID, Installed: true, Enabled: true, Ready: true,
	}}
	require.True(t, Available(ctx, readyAPI))

	require.Empty(t, AppendCreateNoteAction(ctx, nil, plugintest.StubAPI{}, "title", "text", ""))

	actions := AppendCreateNoteAction(ctx, nil, readyAPI, "title", "text", "")
	require.Len(t, actions, 1)
	require.Equal(t, "i18n:plugin_notes_action_save", actions[0].Name)
}
