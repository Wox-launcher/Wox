package system

import (
	"wox/common"
	"wox/common/icons"
	"wox/plugin"
	"wox/util"
)

const (
	themeTypeKey   = "theme_type"
	themeSourceKey = "theme_source"
	themeStatusKey = "theme_install_status"
)

type themeFilterValue string

const (
	themeStandard    themeFilterValue = "standard"
	themeImage       themeFilterValue = "image"
	themeWoxView     themeFilterValue = "woxview"
	themeAuto        themeFilterValue = "auto"
	themeSystem      themeFilterValue = "system"
	themeThirdParty  themeFilterValue = "third-party"
	themeInstalled   themeFilterValue = "installed"
	themeUninstalled themeFilterValue = "uninstalled"
	themeUpgradable  themeFilterValue = "upgradable"
)

type themeQueryFilter struct {
	kind, source, status themeFilterValue
}

// Ignore stale store selections if the user goes offline during a query.
func newThemeQueryFilter(values map[string]string, online bool) themeQueryFilter {
	f := themeQueryFilter{kind: themeFilterValue(values[themeTypeKey]), source: themeFilterValue(values[themeSourceKey])}
	if online {
		f.status = themeFilterValue(values[themeStatusKey])
	}
	return f
}

// Image and WoxView are independent capabilities. Auto themes have their own category.
func (f themeQueryFilter) matchesType(image, view, auto bool) bool {
	switch f.kind {
	case themeStandard:
		return !image && !view && !auto
	case themeImage:
		return image
	case themeWoxView:
		return view
	case themeAuto:
		return auto
	default:
		return true
	}
}

// The current theme follows the same rules as other installed themes.
func (f themeQueryFilter) matchesInstalled(t common.Theme, availableVersion string) bool {
	if f.status == themeUninstalled || (f.source == themeSystem && !t.IsSystem) || (f.source == themeThirdParty && t.IsSystem) {
		return false
	}
	if f.status == themeUpgradable && !plugin.IsVersionUpgradable(t.Version, availableVersion) {
		return false
	}
	return f.matchesType(t.HasImageAssets(), t.Surfaces.HasViews(), t.IsAutoAppearance)
}

func (f themeQueryFilter) matchesStore(m common.StoreThemeManifest) bool {
	return f.source != themeSystem && f.status != themeInstalled && f.status != themeUpgradable &&
		f.matchesType(m.ImageTheme, m.WoxViewTheme, false)
}

// Offline queries contain only installed themes and have no update metadata.
func themeQueryRefinements(online bool) []plugin.QueryRefinement {
	all := plugin.QueryRefinementOption{Value: "all", Title: "i18n:ui_all"}
	selectOne := func(id, title, hotkey string, options ...plugin.QueryRefinementOption) plugin.QueryRefinement {
		return plugin.QueryRefinement{
			Id: id, Title: title, Hotkey: util.PrimaryHotkey(hotkey), Type: plugin.QueryRefinementTypeSingleSelect,
			DefaultValue: []string{all.Value}, Options: append([]plugin.QueryRefinementOption{all}, options...),
		}
	}
	filters := []plugin.QueryRefinement{
		selectOne(themeTypeKey, "i18n:ui_setting_theme_filter_type", "t",
			plugin.QueryRefinementOption{Value: string(themeStandard), Title: "i18n:ui_setting_theme_filter_standard"},
			plugin.QueryRefinementOption{Value: string(themeImage), Title: "i18n:ui_setting_theme_image_tag", Icon: icons.Get(icons.ThemeImage)},
			plugin.QueryRefinementOption{Value: string(themeWoxView), Title: "i18n:ui_setting_theme_filter_woxview", Icon: icons.Get(icons.ThemeWoxView)},
			plugin.QueryRefinementOption{Value: string(themeAuto), Title: "i18n:ui_setting_theme_filter_auto"}),
		selectOne(themeSourceKey, "i18n:ui_setting_theme_filter_source", "shift+s",
			plugin.QueryRefinementOption{Value: string(themeSystem), Title: "i18n:ui_setting_theme_section_system", Icon: icons.Get(icons.PluginSystem)},
			plugin.QueryRefinementOption{Value: string(themeThirdParty), Title: "i18n:ui_setting_theme_section_third_party"}),
	}
	if online {
		filters = append(filters, selectOne(themeStatusKey, "i18n:ui_plugin_filter_install_status", "s",
			plugin.QueryRefinementOption{Value: string(themeInstalled), Title: "i18n:ui_plugin_filter_installed"},
			plugin.QueryRefinementOption{Value: string(themeUninstalled), Title: "i18n:ui_not_installed"},
			plugin.QueryRefinementOption{Value: string(themeUpgradable), Title: "i18n:ui_plugin_filter_upgradable"}))
	}
	return filters
}
