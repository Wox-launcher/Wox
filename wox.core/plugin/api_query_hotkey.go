package plugin

import (
	"context"
	"encoding/json"
	"strings"
	"wox/common"
	"wox/setting"
	"wox/util"
)

// PluginQueryHotkey exposes the safe subset of a user-configured Query Hotkey owned by the calling plugin.
type PluginQueryHotkey struct {
	Name              string
	Hotkey            string
	Query             string
	IsSilentExecution bool
	Disabled          bool
}

type ListQueryHotkeysOption struct{}

type ListQueryHotkeysResult struct {
	Success bool
	ErrMsg  string
	Hotkeys []PluginQueryHotkey
}

type PromptQueryHotkeyOption struct {
	Name              string
	Query             string
	IsSilentExecution bool
}

type PromptQueryHotkeyResult struct {
	Success bool
	ErrMsg  string
}

// queryOwnedByPlugin checks whether a query template starts with one of the plugin's non-global trigger keywords.
func queryOwnedByPlugin(query string, triggerKeywords []string) bool {
	trimmed := strings.TrimLeft(query, " \t")
	if trimmed == "" {
		return false
	}
	lowerQuery := strings.ToLower(trimmed)
	for _, kw := range triggerKeywords {
		trimmedKW := strings.TrimSpace(kw)
		if trimmedKW == "" || trimmedKW == "*" {
			continue
		}
		lowerKW := strings.ToLower(trimmedKW)
		if lowerQuery == lowerKW || strings.HasPrefix(lowerQuery, lowerKW+" ") {
			return true
		}
	}
	return false
}

// ListQueryHotkeys returns only the calling plugin's own non-global Query Hotkeys.
func (a *APIImpl) ListQueryHotkeys(ctx context.Context, _ ListQueryHotkeysOption) ListQueryHotkeysResult {
	if a.pluginInstance == nil {
		return ListQueryHotkeysResult{ErrMsg: "plugin instance unavailable"}
	}
	keywords := a.pluginInstance.GetTriggerKeywords()
	all := setting.GetSettingManager().GetWoxSetting(ctx).QueryHotkeys.Get()
	filtered := make([]PluginQueryHotkey, 0)
	for _, item := range all {
		if !queryOwnedByPlugin(item.Query, keywords) {
			continue
		}
		filtered = append(filtered, PluginQueryHotkey{
			Name:              item.Name,
			Hotkey:            item.Hotkey,
			Query:             item.Query,
			IsSilentExecution: item.IsSilentExecution,
			Disabled:          item.Disabled,
		})
	}
	return ListQueryHotkeysResult{
		Success: true,
		Hotkeys: filtered,
	}
}

// PromptQueryHotkey opens Wox Settings directly on a pre-filled Query Hotkey editor without silently registering any hotkey.
func (a *APIImpl) PromptQueryHotkey(ctx context.Context, option PromptQueryHotkeyOption) PromptQueryHotkeyResult {
	if util.IsHeadlessSession(util.GetContextSessionId(ctx)) {
		return PromptQueryHotkeyResult{ErrMsg: util.ErrRequiresInteraction.Error()}
	}
	if a.pluginInstance == nil {
		return PromptQueryHotkeyResult{ErrMsg: "plugin instance unavailable"}
	}
	query := strings.TrimSpace(option.Query)
	if query == "" {
		return PromptQueryHotkeyResult{ErrMsg: "query template is required"}
	}
	if !queryOwnedByPlugin(query, a.pluginInstance.GetTriggerKeywords()) {
		return PromptQueryHotkeyResult{ErrMsg: "query template must target one of this plugin's trigger keywords"}
	}
	ui := GetPluginManager().GetUI()
	if ui == nil {
		return PromptQueryHotkeyResult{ErrMsg: "the launcher is unavailable"}
	}
	payload := struct {
		Name              string `json:"name"`
		Query             string `json:"query"`
		IsSilentExecution bool   `json:"isSilentExecution"`
	}{
		Name:              strings.TrimSpace(option.Name),
		Query:             query,
		IsSilentExecution: option.IsSilentExecution,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return PromptQueryHotkeyResult{ErrMsg: err.Error()}
	}
	ui.OpenSettingWindow(ctx, common.SettingWindowContext{
		Path:  "/hotkeys",
		Param: "queryHotkey:" + string(raw),
	})
	return PromptQueryHotkeyResult{Success: true}
}
