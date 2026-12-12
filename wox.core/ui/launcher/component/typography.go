package component

// Launcher typography uses density-scaled base sizes shared with Flutter's interface metrics.
const (
	QueryFontSize          = float32(28)
	GlanceFontSize         = float32(15)
	AttentionBadgeFontSize = float32(15)
	ResultTitleFontSize    = float32(15)
	ResultSubtitleFontSize = float32(12)
	TailFontSize           = float32(11)
	// Title-row alias/hotkey type matches result tails so both accessories read as one size.
	ResultTitleTagFontSize = TailFontSize
	ListEmptyFontSize      = float32(13)
	ActionHeaderFontSize   = float32(12)
	ActionTitleFontSize    = float32(13)
	ActionFilterFontSize   = float32(13)
	ToolbarFontSize        = float32(12)
	PreviewBodyFontSize    = float32(14)
	PreviewCodeFontSize    = float32(13)
	PreviewQuoteFontSize   = float32(17)
	GridHeaderFontSize     = float32(13)
	GridItemTitleFontSize  = float32(12)
)

// Settings typography values are normal-density bases. Draw sites scale them with ControlTheme.Scaled.
const (
	SettingsPageTitleFontSize       = float32(22)
	SettingsPageDescriptionFontSize = float32(13)
	SettingsSectionTitleFontSize    = float32(11)
	SettingsSectionMetadataFontSize = float32(10)
	SettingsLabelFontSize           = float32(13)
	SettingsHelpFontSize            = float32(12)
	SettingsControlFontSize         = float32(13)
	SettingsSecondaryFontSize       = float32(12)
	SettingsSearchTitleFontSize     = float32(13)
	SettingsSearchSubtitleFontSize  = float32(11)
	TableHeaderFontSize             = float32(13)
	TableBodyFontSize               = float32(13)
	TableEmptyFontSize              = float32(13)
	ButtonFontSize                  = float32(13)
	CompactButtonFontSize           = float32(11)
	TagFontSize                     = float32(11)
	CompactTagFontSize              = float32(9)
)
