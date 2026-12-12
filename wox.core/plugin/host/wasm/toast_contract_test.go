package wasm

import (
	"context"
	"testing"
	"wox/plugin"

	"github.com/stretchr/testify/require"
)

type toastContractAPI struct {
	recordingAPI
	shown plugin.ShowToastMsgOption
}

func (a *toastContractAPI) ShowToastMsg(_ context.Context, option plugin.ShowToastMsgOption) plugin.ShowToastMsgResult {
	a.shown = option
	if option.Action != nil && option.Action.ContextData["item"] == "reject" {
		return plugin.ShowToastMsgResult{ErrMsg: "rejected"}
	}
	return plugin.ShowToastMsgResult{Success: true}
}

// Drive both ABI directions through the Rust fixture and observe clicks at the clipboard API.
func TestRustToastActionContract(t *testing.T) {
	_, wp, instance := loadFixturePlugin(t, 1024, nil)
	api := &toastContractAPI{recordingAPI: recordingAPI{API: instance.API}}
	wp.setAPI(api)
	show := func(mode, want string) *plugin.ToastMsgAction {
		r, err := wp.QueryWithError(t.Context(), plugin.Query{Search: "toast " + mode})
		require.NoError(t, err)
		require.Len(t, r.Results, 1)
		require.Equal(t, want, r.Results[0].Title)
		require.Equal(t, "Finished", api.shown.Message)
		require.Equal(t, "Fixture", api.shown.Title)
		if mode != "plain" {
			require.NotNil(t, api.shown.Action)
			require.Equal(t, "Open", api.shown.Action.Name)
			require.Equal(t, mode, api.shown.Action.ContextData["item"])
		}
		return api.shown.Action
	}
	click := func(action *plugin.ToastMsgAction) {
		action.Action(t.Context(), plugin.ToastMsgActionContext{ContextData: action.ContextData})
	}
	require.Nil(t, show("plain", "shown"))
	old := show("old", "shown")
	old.Release()
	click(old)
	rejected := show("reject", "rejected")
	click(rejected)
	require.Empty(t, api.copiedTexts)

	// The replacement guest starts its ID sequence again. An old release must leave its first action live.
	require.NoError(t, wp.mod.Close(t.Context()))
	old.Release()
	require.Zero(t, wp.memoryBytes(), "dismissal must not revive the original guest")
	current := show("current", "shown")
	old.Release()
	click(old)
	click(current)
	click(current)
	current.Release()
	require.Equal(t, []string{"current"}, api.copiedTexts)
}
