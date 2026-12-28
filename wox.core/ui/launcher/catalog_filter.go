package launcher

import (
	woxcomponent "wox/ui/launcher/component"
	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
)

// Size both catalogs from the translated labels, keeping a full dropdown column.
func catalogFilterPanelProps(window *woxui.Window, panel launcherview.CatalogFilterPanelProps) *launcherview.CatalogFilterPanelProps {
	labelWidth := float32(80)
	if window != nil {
		for _, field := range panel.Fields {
			if metrics, err := window.MeasureText(field.Label, woxui.TextStyle{Size: panel.Theme.Scaled(woxcomponent.SettingsLabelFontSize)}); err == nil {
				labelWidth = max(labelWidth, metrics.Size.Width)
			}
		}
	} else {
		// Without native font metrics, give the label the unused width in the minimum panel.
		labelWidth = 360 - 32 - 12 - woxcomponent.SettingsChoiceControlWidth
	}
	labelWidth = min(labelWidth, float32(160))
	width := float32(32) + labelWidth + 12 + woxcomponent.SettingsChoiceControlWidth
	panel.Width, panel.LabelWidth = max(float32(360), width), labelWidth
	return &panel
}

// Pointer activation supplies bounds. Keyboard activation resolves the same anchor by key.
func (c *generalSettingsController) openCatalogFilterChoice(item settingItem, anchor woxui.Rect, onChoose func(settingChoice)) {
	if len(item.choices) == 0 {
		return
	}
	if anchor.Width <= 0 || anchor.Height <= 0 {
		if host := c.settings.host; host != nil {
			anchor, _ = host.BoundsForKey(launcherview.SettingChoiceAnchorKey(item.key))
		}
	}
	c.EndEdit()
	c.SetChoicePicker(&settingChoicePickerState{
		item: item, anchor: anchor,
		onChoose: onChoose,
	})
	c.updateSettingsText(false)
	c.settings.invalidateSettingsWindow()
}
