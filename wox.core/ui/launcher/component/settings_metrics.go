package component

// Settings pages own the outer frame. Within it a heading owns the space
// before its content, and each natural-height field owns its trailing gap.
// Use a parent gap only for groups whose children have no trailing space.
const (
	SettingsDescriptionGap  = float32(4)
	SettingsContentGap      = float32(8)
	SettingsBlockGap        = float32(20)
	SettingsSectionGap      = float32(24)
	SettingsNestedIndent    = float32(16)
	SettingsLabelControlGap = float32(32)
	SettingsFieldInset      = float32(2)

	// Frame insets are logical window coordinates, independent of font density.
	SettingsPageTopInset          = float32(34)
	SettingsPageBottomInset       = float32(24)
	SettingsScrollbarInset        = float32(8)
	SettingsCatalogInset          = float32(20)
	SettingsCatalogDetailInset    = float32(16)
	SettingsCatalogHeaderHeight   = float32(64)
	SettingsCatalogRowHeight      = float32(62)
	SettingsCatalogDetailIconSize = float32(46)
	SettingsCatalogDividerInset   = float32(10)
)

// Settings control metrics define the ordinary control and row size tiers.
const (
	// SettingsCompactControlHeight is reserved for dense table and toolbar actions.
	SettingsCompactControlHeight = float32(28)
	SettingsControlHeight        = float32(32)
	SettingsSearchHeight         = float32(40)
	SettingsRowHeight            = float32(56)
	SettingsSwitchWidth          = float32(36)
	// SettingsChoiceControlWidth is the shared trailing slot for switches and dropdowns.
	SettingsChoiceControlWidth = float32(200)
	// SettingsPageHorizontalInset is the left and right padding of ordinary Settings pages.
	SettingsPageHorizontalInset = float32(40)
	// SettingsPageFormMaxWidth caps the reading column on form-style Settings pages.
	SettingsPageFormMaxWidth = float32(700)
	SettingsRailMinWidth     = float32(244)
	SettingsRailMaxWidth     = float32(244)
	// SettingsWindowWidth leaves room for the plugin list and detail panes.
	SettingsWindowWidth  = float32(1200)
	SettingsWindowHeight = float32(760)
	// Settings catalog lists share one column so plugin and theme pages stay aligned.
	SettingsCatalogListMinWidth   = float32(220)
	SettingsCatalogListMaxWidth   = float32(320)
	SettingsCatalogDividerGutter  = 2*SettingsCatalogDividerInset + 1
	settingsCatalogListWidthRatio = float32(0.35)
	SettingsNavItemHeight         = float32(40)
	SettingsNavGroupHeight        = float32(28)
	SettingsNavItemGap            = float32(4)
	SettingsNavGroupLead          = float32(8)
	// SettingsSwitchOffTrackAlpha keeps an off switch visible on the glass canvas.
	SettingsSwitchOffTrackAlpha = uint8(120)
)

// SettingsFieldColumnsWidth is the space shared by a label and its controls.
func SettingsFieldColumnsWidth(width float32) float32 {
	return max(float32(0), width-2*SettingsFieldInset-SettingsLabelControlGap)
}

// SettingsPageFrameWidth is the page width that exactly fits the form column.
func SettingsPageFrameWidth() float32 {
	return SettingsPageFormMaxWidth + SettingsPageHorizontalInset*2
}

// SettingsRailWidth keeps the navigation column stable around the default window.
func SettingsRailWidth(windowWidth float32) float32 {
	return min(SettingsRailMaxWidth, max(SettingsRailMinWidth, windowWidth-SettingsPageFrameWidth()))
}

// SettingsCatalogContentSize excludes the frame shared by both catalog routes.
func SettingsCatalogContentSize(width, height float32) (float32, float32) {
	return max(float32(0), width-2*SettingsCatalogInset), max(float32(0), height-2*SettingsCatalogInset)
}

// SettingsCatalogListWidth sizes the shared plugin and theme catalog column.
func SettingsCatalogListWidth(contentWidth float32) float32 {
	width := contentWidth * settingsCatalogListWidthRatio
	return min(SettingsCatalogListMaxWidth, max(SettingsCatalogListMinWidth, float32(int(width+0.5))))
}
