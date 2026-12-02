// Package notetool integrates launcher actions with the installed Notes plugin.
package notetool

import (
	"context"

	"wox/common"
	"wox/common/icons"
	"wox/plugin"
)

const (
	ToolCreateNote = "create_note"
	ToolOpenNote   = "open_note"
)

// Available reports whether the Notes plugin is currently loaded, enabled, and ready.
// Live queries check the in-memory registry without triggering plugin directory discovery.
func Available(ctx context.Context, api plugin.API) bool {
	if api == nil {
		return false
	}
	if manager := plugin.GetPluginManager(); manager != nil {
		info := manager.GetLoadedPluginInfo(ctx, common.NotesPluginID)
		if info.Installed {
			return info.Enabled && info.Ready
		}
	}
	if _, isReal := api.(*plugin.APIImpl); isReal {
		return false
	}
	info := api.GetPluginInfo(ctx, plugin.GetPluginInfoOption{PluginId: common.NotesPluginID})
	return info.Installed && info.Enabled && info.Ready
}

// AppendCreateNoteAction appends a "Save to Notes" action only when the Notes plugin is available.
func AppendCreateNoteAction(ctx context.Context, actions []plugin.QueryResultAction, api plugin.API, title string, text string, path string) []plugin.QueryResultAction {
	if !Available(ctx, api) {
		return actions
	}
	return append(actions, CreateNoteAction(api, title, text, path))
}

// CreateNoteAction asks Notes to persist a note, then opens it as a separate step.
func CreateNoteAction(api plugin.API, title string, text string, path string) plugin.QueryResultAction {
	return plugin.QueryResultAction{
		Name: "i18n:plugin_notes_action_save",
		Icon: icons.Get(icons.ActionAdd),
		Action: func(ctx context.Context, _ plugin.ActionContext) {
			created := api.InvokePluginTool(ctx, plugin.InvokePluginToolOption{
				PluginId: common.NotesPluginID,
				Name:     ToolCreateNote,
				Arguments: map[string]any{
					"title": title,
					"text":  text,
					"path":  path,
				},
			})
			if created.Error != nil {
				api.Log(ctx, plugin.LogLevelError, "create note failed: "+created.Error.Code)
				api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: created.Error.Message})
				return
			}
			noteID, _ := created.Output["noteId"].(string)
			opened := api.InvokePluginTool(ctx, plugin.InvokePluginToolOption{
				PluginId:  common.NotesPluginID,
				Name:      ToolOpenNote,
				Arguments: map[string]any{"noteId": noteID},
			})
			if opened.Error != nil {
				api.Log(ctx, plugin.LogLevelError, "open note failed: "+opened.Error.Code)
				api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: opened.Error.Message})
			}
		},
	}
}
