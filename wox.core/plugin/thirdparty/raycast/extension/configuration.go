package extension

import (
	"context"
	"fmt"
	"wox/common"
	"wox/common/icons"
	"wox/i18n"
	"wox/plugin"
)

// confirmDefault keeps first-run confirmation separate from value validation.
func (p Preference) confirmDefault() bool {
	return !p.pathType() && !p.Multiple && (p.Default != nil || p.Type == prefDropdown && len(p.Data) > 0)
}

// requiredPreferences lets the launcher's existing Save and Continue preview handle missing fields.
func requiredPreferences(prefs []Preference, prefix string) []plugin.MetadataQueryRequirement {
	var requirements []plugin.MetadataQueryRequirement
	for _, p := range prefs {
		if p.Required != nil && *p.Required && !p.Multiple && p.Type != prefCheckbox {
			requirements = append(requirements, plugin.MetadataQueryRequirement{SettingKey: prefix + p.Name, ConfirmDefault: p.confirmDefault()})
		}
	}
	return requirements
}

// configurationError never includes the stored value, which may be a credential.
type configurationError struct {
	key   string
	title string
}

func (e *configurationError) Error() string {
	if e.title != "" {
		return e.title
	}
	return e.key
}

// openPreferences routes both Raycast settings scopes to the installed plugin's native editor.
func (p *extensionPlugin) openPreferences(ctx context.Context) error {
	ui := plugin.GetPluginManager().GetUI()
	if ui == nil {
		return fmt.Errorf("settings UI unavailable")
	}
	ui.OpenSettingWindow(ctx, common.SettingWindowContext{Path: "/plugin/setting", Param: p.descriptor.Metadata.Id})
	return nil
}

// configurationResult also covers stale paths and multi-value controls not handled by the inline preview.
func (p *extensionPlugin) configurationResult(ctx context.Context, err error) plugin.QueryResponse {
	name := p.descriptor.Metadata.GetName(ctx)
	title := fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_query_requirement_settings_title"), name)
	action := plugin.QueryResultAction{Id: "configure", Name: fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_sys_open_plugin_settings"), name), Icon: icons.Get(icons.ActionSettings), PreventHideAfterAction: true,
		Action: func(ctx context.Context, _ plugin.ActionContext) { _ = p.openPreferences(ctx) }}
	return plugin.NewQueryResponse([]plugin.QueryResult{{Id: "configure", Title: title, SubTitle: err.Error(), Icon: icons.Get(icons.StatusWarning), Actions: []plugin.QueryResultAction{action}}})
}
