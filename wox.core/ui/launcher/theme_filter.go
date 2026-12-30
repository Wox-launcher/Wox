package launcher

import (
	"strings"

	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	"wox/util"
)

type themeFilterField string

const (
	themeFieldType    themeFilterField = "type"
	themeFieldSource  themeFilterField = "source"
	themeFieldUpgrade themeFilterField = "upgrade"
	themeFieldInstall themeFilterField = "install"
)

type themeFilterValue string

const (
	themeFilterStandard      themeFilterValue = "standard"
	themeFilterImage         themeFilterValue = "image"
	themeFilterWoxView       themeFilterValue = "woxview"
	themeFilterAuto          themeFilterValue = "auto"
	themeFilterSystem        themeFilterValue = "system"
	themeFilterThirdParty    themeFilterValue = "third-party"
	themeFilterUpgradable    themeFilterValue = "upgradable"
	themeFilterNotUpgradable themeFilterValue = "not-upgradable"
	themeFilterInstalled     themeFilterValue = "installed"
	themeFilterUninstalled   themeFilterValue = "uninstalled"
)

// The zero value shows every theme. Changing catalogs clears the mode-specific fields.
type themeFilterState struct {
	kind, source, upgrade, install themeFilterValue
}

// themeMatchesQuery aligns theme catalog search with plugin catalog fuzzy and optional pinyin matching.
func themeMatchesQuery(theme *themeSettingsTheme, query string, usePinYin bool) bool {
	query = strings.TrimSpace(query)
	if query == "" {
		return true
	}
	for _, text := range [...]string{theme.Name, theme.NameEn, theme.ID, theme.Author, theme.Description, theme.DescriptionEn} {
		if text != "" && util.IsStringMatch(text, query, usePinYin) {
			return true
		}
	}
	return false
}

// Search, keyboard navigation and preview selection must agree on the visible rows.
// Image and WoxView are independent capabilities, so a mixed theme matches either.
func (f themeFilterState) matches(theme *themeSettingsTheme, query string, usePinYin bool) bool {
	if !themeMatchesQuery(theme, query, usePinYin) {
		return false
	}
	if f.source != "" && (f.source == themeFilterSystem) != theme.IsSystem {
		return false
	}
	if f.upgrade != "" && (f.upgrade == themeFilterUpgradable) != theme.IsUpgradable {
		return false
	}
	if f.install != "" && (f.install == themeFilterInstalled) != theme.IsInstalled {
		return false
	}
	switch f.kind {
	case themeFilterStandard:
		return !theme.ImageTheme && !theme.WoxViewTheme && !theme.IsAuto
	case themeFilterImage:
		return theme.ImageTheme
	case themeFilterWoxView:
		return theme.WoxViewTheme
	case themeFilterAuto:
		return theme.IsAuto
	default:
		return true
	}
}

func (c *themeSettingsController) usePinYin() bool {
	if c.generalSettings == nil || c.generalSettings() == nil {
		return false
	}
	return c.generalSettings().Data().UsePinYin
}

// A reload may change install or upgrade status while the filter is still active.
func (c *themeSettingsController) visibleThemeSelection(preferred int) int {
	query := c.themeSearchQueryLocked()
	usePinYin := c.usePinYin()
	if preferred >= 0 && preferred < len(c.themes) && c.themeFilters.matches(&c.themes[preferred], query, usePinYin) {
		return preferred
	}
	for i := range c.themes {
		if c.themeFilters.matches(&c.themes[i], query, usePinYin) {
			return i
		}
	}
	return -1
}

// Do not reload artwork for a preview that is still visible.
func (c *themeSettingsController) applyThemeFilters(filters themeFilterState) {
	c.themeFilters = filters
	if index := c.visibleThemeSelection(c.themeSelected); index != c.themeSelected {
		c.themeUninstallArmed = ""
		c.SetThemeSelected(index)
	}
	c.settings.invalidateSettingsWindow()
}

// Opening a modal filter panel releases native text input from the search field.
func (c *themeSettingsController) openThemeFilterPanel() {
	c.themeFilterOpen = true
	c.themeSearchFocused = false
	c.updateSettingsText(false)
	c.settings.invalidateSettingsWindow()
}

func (c *themeSettingsController) closeThemeFilterPanel() {
	c.themeFilterOpen = false
	c.settings.invalidateSettingsWindow()
}

// Change one dropdown without discarding the search or the other active filters.
func (c *themeSettingsController) setThemeFilter(field themeFilterField, value themeFilterValue) {
	f := c.themeFilters
	switch field {
	case themeFieldType:
		f.kind = value
	case themeFieldSource:
		f.source = value
	case themeFieldUpgrade:
		f.upgrade = value
	case themeFieldInstall:
		f.install = value
	}
	c.applyThemeFilters(f)
}

// Each catalog offers only the filters its metadata can answer.
func (c *themeSettingsController) themeFilterItems(tab themeSettingsSnapshot) []settingItem {
	f := tab.ThemeFilters
	tr := c.language.translate
	choice := func(value themeFilterValue, key string) settingChoice {
		return settingChoice{value: string(value), label: tr(key)}
	}
	all := choice("", "i18n:ui_all")
	kinds := []settingChoice{all, choice(themeFilterStandard, "i18n:ui_setting_theme_filter_standard"),
		choice(themeFilterImage, "i18n:ui_setting_theme_image_tag"), choice(themeFilterWoxView, "i18n:ui_setting_theme_filter_woxview")}
	if tab.ThemesMode == "installed" {
		kinds = append(kinds, choice(themeFilterAuto, "i18n:ui_setting_theme_filter_auto"))
	}
	fields := []settingItem{{key: string(themeFieldType), title: tr("i18n:ui_setting_theme_filter_type"), value: string(f.kind), choices: kinds}}
	if tab.ThemesMode == "store" {
		fields = append(fields, settingItem{key: string(themeFieldInstall), title: tr("i18n:ui_plugin_filter_install_status"), value: string(f.install),
			choices: []settingChoice{all, choice(themeFilterInstalled, "i18n:ui_plugin_filter_installed"), choice(themeFilterUninstalled, "i18n:ui_not_installed")}})
	} else {
		fields = append(fields,
			settingItem{key: string(themeFieldSource), title: tr("i18n:ui_setting_theme_filter_source"), value: string(f.source),
				choices: []settingChoice{all, choice(themeFilterSystem, "i18n:ui_setting_theme_section_system"), choice(themeFilterThirdParty, "i18n:ui_setting_theme_section_third_party")}},
			settingItem{key: string(themeFieldUpgrade), title: tr("i18n:ui_plugin_filter_upgrade_status"), value: string(f.upgrade),
				choices: []settingChoice{all, choice(themeFilterUpgradable, "i18n:ui_plugin_filter_upgradable"), choice(themeFilterNotUpgradable, "i18n:ui_plugin_filter_not_upgradable")}})
	}
	return fields
}

// Derive labels and picker options from the same snapshot.
func (c *themeSettingsController) themeFilterPanelProps(snapshot settingsSnapshot) *launcherview.CatalogFilterPanelProps {
	if !snapshot.theme.ThemeFilterOpen {
		return nil
	}
	fields := c.themeFilterItems(snapshot.theme)
	panel := launcherview.CatalogFilterPanelProps{
		Theme: snapshot.palette, ResetLabel: c.language.translate("i18n:ui_plugin_filter_reset"), ResetEnabled: snapshot.theme.ThemeFilters != (themeFilterState{}),
		OnReset: func() { c.applyThemeFilters(themeFilterState{}) }, OnDismiss: c.closeThemeFilterPanel,
	}
	for _, field := range fields {
		panel.Fields = append(panel.Fields, launcherview.CatalogFilterField{ID: field.key, Label: field.title, Value: settingValueLabel(field)})
	}
	panel.OnOpen = func(id string, anchor woxui.Rect) {
		for _, field := range fields {
			if field.key == id {
				field.key = "theme-filter-" + id
				c.generalSettings().openCatalogFilterChoice(field, anchor, func(option settingChoice) {
					c.setThemeFilter(themeFilterField(id), themeFilterValue(option.value))
				})
				return
			}
		}
	}
	return catalogFilterPanelProps(c.settings.settingsNativeWindow(), panel)
}
