package definition

import "context"

// WoxViewSettingSize selects a preferred modal width in logical units.
type WoxViewSettingSize string

const (
	WoxViewSettingSmall  WoxViewSettingSize = "small"
	WoxViewSettingMedium WoxViewSettingSize = "medium"
	WoxViewSettingLarge  WoxViewSettingSize = "large"
)

// PluginSettingValueWoxView describes a modal entry without a persisted form value.
type PluginSettingValueWoxView struct {
	Key         string
	Label       string
	Tooltip     string
	ActionLabel string
	Size        WoxViewSettingSize
}

func (v PluginSettingValueWoxView) GetKey() string          { return v.Key }
func (v PluginSettingValueWoxView) GetDefaultValue() string { return "" }

// Translate leaves the registration key stable across language changes.
func (v PluginSettingValueWoxView) Translate(tr func(context.Context, string) string) PluginSettingDefinitionValue {
	ctx := context.Background()
	v.Label = tr(ctx, v.Label)
	if v.Tooltip != "" {
		v.Tooltip = tr(ctx, v.Tooltip)
	}
	if v.ActionLabel != "" {
		v.ActionLabel = tr(ctx, v.ActionLabel)
	}
	return &v
}
