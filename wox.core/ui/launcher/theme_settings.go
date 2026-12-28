package launcher

import (
	"context"
	"fmt"
	"strings"
	"time"
	"wox/util/diagnostic"

	"wox/common/icons"
	"wox/network"
	"wox/setting"
	"wox/ui/contract"
	"wox/ui/launcher/component"
	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
)

type themeSettingsTheme struct {
	ID             string   `json:"ThemeId"`
	Name           string   `json:"ThemeName"`
	Author         string   `json:"ThemeAuthor"`
	URL            string   `json:"ThemeUrl"`
	Version        string   `json:"Version"`
	Description    string   `json:"Description"`
	IsSystem       bool     `json:"IsSystem"`
	IsInstalled    bool     `json:"IsInstalled"`
	IsUpgradable   bool     `json:"IsUpgradable"`
	IsAuto         bool     `json:"IsAutoAppearance"`
	DarkThemeID    string   `json:"DarkThemeId"`
	LightThemeID   string   `json:"LightThemeId"`
	ScreenshotURLs []string `json:"ScreenshotUrls"`
	HasSwatch      bool
	ImageTheme     bool
	WoxViewTheme   bool
	previewTheme   themeData
}

// buildThemeCatalog converts core theme metadata into the pure catalog view.
func (c *themeSettingsController) buildThemeCatalog(snapshot settingsSnapshot, width, height, imageScale float32) woxwidget.Widget {
	return launcherview.ThemeSettingsView(c.themeCatalogProps(snapshot, width, height, imageScale))
}

// The catalog and its overlay share the same immutable installed themes while the editor is open.
type themePickerCatalog struct {
	source          *themeSettingsTheme
	count, selected int
	active, query   string
	filters         themeFilterState
	items, choices  []launcherview.ThemeCatalogItem
	detail          *launcherview.ThemeCatalogItem
}

// themeCatalogRows resolves palettes once, keeping picker choices independent of the catalog search.
func (c *themeSettingsController) themeCatalogRows(snapshot settingsSnapshot, width float32) ([]launcherview.ThemeCatalogItem, []launcherview.ThemeCatalogItem, *launcherview.ThemeCatalogItem) {
	tab := snapshot.theme
	query := strings.ToLower(strings.TrimSpace(tab.ThemeSearch.Text))
	editing := tab.ThemesMode == "installed" && tab.AutoEditor != nil && len(tab.Themes) > 0
	if cached := c.pickerCatalog; editing && cached != nil && cached.source == &tab.Themes[0] &&
		cached.count == len(tab.Themes) && cached.selected == tab.ThemeSelected && cached.active == snapshot.general.Data.ThemeID && cached.query == query && cached.filters == tab.ThemeFilters {
		return cached.items, cached.choices, cached.detail
	}
	c.pickerCatalog = nil
	items := make([]launcherview.ThemeCatalogItem, 0, len(tab.Themes))
	var choices []launcherview.ThemeCatalogItem
	if editing {
		choices = make([]launcherview.ThemeCatalogItem, 0, len(tab.Themes))
	}
	var detail *launcherview.ThemeCatalogItem
	for i := range tab.Themes {
		theme := &tab.Themes[i]
		match := tab.ThemeFilters.matches(theme, query)
		eligible := editing && !theme.IsAuto
		if !match && !eligible {
			continue
		}
		item := themeCatalogItem(*theme, i, snapshot)
		if match {
			items = append(items, item)
		}
		if eligible {
			choices = append(choices, item)
		}
		if match && i == tab.ThemeSelected {
			selected := item
			detail = &selected
			if tab.ThemesMode == "store" {
				c.loadThemeScreenshot(detail, *theme, width)
			}
		}
	}
	if editing {
		c.pickerCatalog = &themePickerCatalog{
			source: &tab.Themes[0], count: len(tab.Themes), selected: tab.ThemeSelected, active: snapshot.general.Data.ThemeID, query: query,
			filters: tab.ThemeFilters, items: items, choices: choices, detail: detail,
		}
	}
	return items, choices, detail
}

// Count matching themes only, excluding group headings.
func (c *themeSettingsController) themeSearchPlaceholder(count int) string {
	key := "i18n:ui_setting_theme_search_placeholder"
	if count == 1 {
		key = "i18n:ui_setting_theme_search_placeholder_one"
	}
	return fmt.Sprintf(c.language.translate(key), count)
}

// themeCatalogProps maps the current theme snapshot into the catalog view model.
func (c *themeSettingsController) themeCatalogProps(snapshot settingsSnapshot, width, height, imageScale float32) launcherview.ThemeSettingsProps {
	themeSnap := snapshot.theme
	items, choices, detail := c.themeCatalogRows(snapshot, width)
	iconTint := snapshot.palette.Text
	searchActionTint := snapshot.palette.Text
	selectedIconTint := snapshot.palette.SelectionText
	installedTint := woxui.Color{R: 56, G: 176, B: 92, A: 255}
	props := launcherview.ThemeSettingsProps{
		Width: width, Height: height, Theme: snapshot.palette, Mode: themeSnap.ThemesMode,
		Error: themeSnap.ThemesError, Operation: themeSnap.ThemeOperation, UninstallArmed: themeSnap.ThemeUninstallArmed, Items: items, Detail: detail,
		Search: themeSnap.ThemeSearch, SearchFocused: themeSnap.ThemeSearchFocused, SearchPlaceholder: c.themeSearchPlaceholder(len(items)),
		LocateLabel: c.language.translate("i18n:ui_setting_theme_locate_current"),
		EmptyLabel:  c.language.translate("i18n:ui_setting_theme_empty_data"), WebsiteLabel: c.language.translate("i18n:ui_setting_theme_website"), InstallLabel: c.language.translate("i18n:ui_setting_theme_install"),
		ApplyLabel: c.language.translate("i18n:ui_setting_theme_apply"), AppliedLabel: c.language.translate("i18n:ui_setting_theme_applied"), UninstallLabel: c.language.translate("i18n:ui_setting_theme_uninstall"), UpdateLabel: c.language.translate("i18n:ui_update"),
		PreviewLabel: c.language.translate("i18n:ui_setting_theme_preview"), DescriptionLabel: c.language.translate("i18n:ui_setting_theme_description"), SystemLabel: c.language.translate("i18n:ui_setting_theme_system_tooltip"),
		SystemSection:         c.language.translate("i18n:ui_setting_theme_section_system"),
		ThirdPartySection:     c.language.translate("i18n:ui_setting_theme_section_third_party"),
		FilterIcon:            c.imageForTint(settingControlIconSource("filter"), &snapshot.palette.TextSecondary, physicalImageSize(16, imageScale)),
		FilterLabel:           c.language.translate("i18n:ui_filter_placeholder"),
		FilterActive:          themeSnap.ThemeFilters != (themeFilterState{}),
		FilterPanel:           c.themeFilterPanelProps(snapshot),
		OnFilter:              c.openThemeFilterPanel,
		ImageThemeIcon:        c.imageForSurface(fromCoreImage(icons.Get(icons.ThemeImage)), physicalImageSize(16, imageScale), snapshot.palette.Background),
		WoxViewThemeIcon:      c.imageForSurface(fromCoreImage(icons.Get(icons.ThemeWoxView)), physicalImageSize(16, imageScale), snapshot.palette.Background),
		WoxViewThemeLabel:     c.language.translate("i18n:ui_setting_theme_woxview_tooltip"),
		ConfirmUninstallLabel: c.language.translate("i18n:ui_setting_theme_confirm_uninstall"),
		ImageMemoryLabel:      c.language.translate("i18n:ui_setting_theme_image_memory"),
		MemoryHint:            c.language.translate("i18n:ui_setting_theme_memory_hint"),
		PreviewTitle:          c.language.translate("i18n:ui_theme_preview_title"),
		PreviewOpenLabel:      c.language.translate("i18n:ui_theme_preview_open"),
		PreviewMoreLabel:      c.language.translate("i18n:toolbar_more_actions"), ActiveDetailTab: themeSnap.ThemeDetailTab, Window: c.settings.settingsNativeWindow(),
		LocateIcon: c.imageForTint(settingControlIconSource("locate"), &searchActionTint, physicalImageSize(18, imageScale)),
		Wallpaper:  themeSnap.ThemeWallpaperImage, WallpaperBlurred: themeSnap.ThemeWallpaperBlurred,
		ExternalIcon: c.imageForTint(settingControlIconSource("external"), &iconTint, physicalImageSize(13, imageScale)), InstalledIcon: c.imageForTint(settingControlIconSource("check-circle"), &installedTint, physicalImageSize(20, imageScale)),
		InstalledSelectedIcon: c.imageForTint(settingControlIconSource("check-circle"), &selectedIconTint, physicalImageSize(20, imageScale)),
		OnSelect:              c.selectTheme,
		OnSearchKey:           c.onThemeSearchKey, OnSearchFocusChange: c.setThemeSearchFocused,
		OnSearchChanged: func(value string) { _ = c.setThemeSearchValue(value) }, OnSetSearchValue: c.setThemeSearchValue,
		OnClear:         func() { _ = c.setThemeSearchValue("") },
		OnLocateCurrent: c.locateCurrentTheme, OnTooltip: c.setSettingChoiceTooltip, OnSelectDetailTab: c.selectThemeDetailTab,
		OnOpenWebsite: c.openSelectedThemeWebsite, OnOperation: c.runThemeOperation,
		CreateAutoLabel: c.language.translate("i18n:ui_setting_theme_new_auto"), CreateAutoIcon: c.imageForTint(settingControlIconSource("add"), &iconTint, physicalImageSize(16, imageScale)),
		EditAutoLabel:   c.language.translate("i18n:ui_setting_theme_edit"),
		ModifyAutoLabel: c.language.translate("i18n:ui_setting_theme_auto_modify"), AutoNamePlaceholder: c.language.translate("i18n:ui_setting_theme_auto_name"),
		SaveAutoLabel: c.language.translate("i18n:ui_save"), CancelAutoLabel: c.language.translate("i18n:ui_cancel"),
		PickLightTitle: c.language.translate("i18n:ui_setting_theme_auto_pick_light"), PickDarkTitle: c.language.translate("i18n:ui_setting_theme_auto_pick_dark"),
		AutoPickerThemes: choices,
		OnCreateAuto:     c.openNewAutoThemeEditor, OnEditAuto: c.openSelectedAutoThemeEditor,
		OnCancelAuto: c.closeAutoThemeEditor, OnSaveAuto: c.saveAutoThemeEditor,
		OnAutoNameChanged: func(value string) { _ = c.setAutoThemeName(value) }, OnSetAutoName: c.setAutoThemeName, OnAutoNameFocusChange: c.setAutoThemeNameFocused,
		OnAutoEditSlot: c.openAutoThemePicker, OnAutoPickTheme: c.pickAutoThemeEndpoint, OnCancelAutoPicker: c.closeAutoThemePicker,
	}
	if detail != nil {
		switch {
		case detail.ImageTheme && detail.WoxViewTheme:
			props.MemoryTooltip = c.language.translate("i18n:ui_setting_theme_memory_mixed")
		case detail.ImageTheme:
			props.MemoryTooltip = c.language.translate("i18n:ui_setting_theme_memory_image")
		case detail.WoxViewTheme:
			props.MemoryTooltip = c.language.translate("i18n:ui_setting_theme_memory_woxview")
		}
	}
	if themeSnap.ThemesMode == "installed" {
		props.SystemIcon = c.imageForSurface(fromCoreImage(icons.Get(icons.PluginSystem)), physicalImageSize(16, imageScale), snapshot.palette.Background)
		if detail != nil || themeSnap.AutoEditor != nil {
			props.PreviewResults = c.themePreviewResults(imageScale, snapshot.palette.Background)
		}
	}
	if editor := themeSnap.AutoEditor; editor != nil {
		props.PickerSearchHint = c.themeSearchPlaceholder(len(choices))
		props.PickerEmptyLabel = c.language.translate("i18n:ui_no_matches")
		switch editor.PickerSlot {
		case "light":
			props.PickerCurrentLabel = c.language.translate("i18n:ui_setting_theme_auto_current_light")
		case "dark":
			props.PickerCurrentLabel = c.language.translate("i18n:ui_setting_theme_auto_current_dark")
		}
		props.AutoEditor = &launcherview.AutoThemeEditorState{
			Active: editor.Active, Overwrite: editor.Overwrite, Name: editor.Name, NameFocused: editor.NameFocused,
			LightThemeID: editor.LightThemeID, DarkThemeID: editor.DarkThemeID, HoverSlot: editor.HoverSlot, PickerSlot: editor.PickerSlot,
			Error: editor.Error, Saving: editor.Saving,
		}
	}
	if themeSnap.ThemesLoading && len(themeSnap.Themes) == 0 {
		props.Message = c.language.translate("i18n:ui_setting_theme_loading")
	} else if themeSnap.ThemesError != "" && len(themeSnap.Themes) == 0 {
		props.Message = themeSnap.ThemesError
		props.MessageError = true
	} else {
		c.applyThemeCatalogEmptyState(&props, themeSnap, searchActionTint, imageScale)
	}
	return props
}

// themePreviewResults uses static catalog artwork and examples without querying the user's apps or files.
func (c *themeSettingsController) themePreviewResults(scale float32, background woxui.Color) []component.LauncherDemoResult {
	icon := func(name string) *woxui.Image {
		return c.imageForSurface(fromCoreImage(icons.Get(name)), physicalImageSize(28, scale), background)
	}
	tr := c.language.translate
	return []component.LauncherDemoResult{
		{Title: tr("i18n:ui_theme_preview_editor"), Subtitle: tr("i18n:ui_theme_preview_application"), Icon: icon(icons.BrandVSCode)},
		{Title: tr("i18n:ui_theme_preview_downloads"), Subtitle: tr("i18n:ui_theme_preview_downloads_path"), Icon: icon(icons.ResultDownloads), Selected: true},
		{Title: tr("i18n:ui_theme_preview_search"), Subtitle: tr("i18n:ui_theme_preview_web_search"), Icon: icon(icons.BrandGoogle)},
		{Title: tr("i18n:ui_theme_preview_expression"), Subtitle: tr("i18n:ui_theme_preview_answer"), Icon: icon(icons.PluginCalculator)},
	}
}

// buildAutoThemeEditorOverlay hosts the Auto editor on the settings window overlay.
func (c *themeSettingsController) buildAutoThemeEditorOverlay(snapshot settingsSnapshot, width, height, imageScale float32) woxwidget.Widget {
	props := c.themeCatalogProps(snapshot, width, height, imageScale)
	props.OverlayWidth = width
	props.OverlayHeight = height
	return launcherview.ThemeAutoEditorOverlay(props)
}

func (c *themeSettingsController) applyThemeCatalogEmptyState(props *launcherview.ThemeSettingsProps, themeSnap themeSettingsSnapshot, iconTint woxui.Color, imageScale float32) {
	if len(props.Items) > 0 {
		return
	}
	emptyIconTint := iconTint
	emptyIconTint.A = 160
	props.EmptyIcon = c.imageForTint(settingControlIconSource("search"), &emptyIconTint, physicalImageSize(24, imageScale))
	if len(themeSnap.Themes) > 0 || strings.TrimSpace(themeSnap.ThemeSearch.Text) != "" {
		props.EmptyTitle = c.language.translate("i18n:ui_no_matches")
		props.EmptyDescription = c.language.translate("i18n:ui_setting_catalog_search_empty_subtitle")
		return
	}
	props.EmptyTitle = c.language.translate("i18n:ui_setting_theme_empty_data")
	props.EmptyDescription = c.language.translate("i18n:ui_setting_theme_empty_subtitle")
}

// themeCatalogItem resolves controller state into one immutable view item.
func themeCatalogItem(theme themeSettingsTheme, sourceIndex int, snapshot settingsSnapshot) launcherview.ThemeCatalogItem {
	previewTheme := paletteForTheme(theme.previewTheme).componentTheme()
	lightTheme := previewTheme
	darkTheme := previewTheme
	if theme.IsAuto {
		lightTheme = themeVariantPreview(snapshot.theme.Themes, theme.LightThemeID, true)
		darkTheme = themeVariantPreview(snapshot.theme.Themes, theme.DarkThemeID, false)
	}
	return launcherview.ThemeCatalogItem{
		SourceIndex: sourceIndex, ID: theme.ID, Name: theme.Name, Author: theme.Author, URL: theme.URL, Version: theme.Version, Description: theme.Description,
		IsSystem: theme.IsSystem, IsInstalled: theme.IsInstalled, IsUpgradable: theme.IsUpgradable, IsAuto: theme.IsAuto,
		HasSwatch: theme.HasSwatch, ImageTheme: theme.ImageTheme, WoxViewTheme: theme.WoxViewTheme,
		Active: theme.ID == snapshot.general.Data.ThemeID, Selected: sourceIndex == snapshot.theme.ThemeSelected,
		PreviewTheme: previewTheme, LightPreviewTheme: lightTheme, DarkPreviewTheme: darkTheme,
	}
}

// loadThemeScreenshot attaches store-only artwork without modifying the list row.
func (c *themeSettingsController) loadThemeScreenshot(item *launcherview.ThemeCatalogItem, theme themeSettingsTheme, width float32) {
	if len(theme.ScreenshotURLs) == 0 || network.IsOffline() {
		return
	}
	source := woxImage{ImageType: "url", ImageData: theme.ScreenshotURLs[0]}
	requestSize := int(min(float32(2048), max(float32(512), width*2)))
	item.Screenshot = c.imageForSurface(source, requestSize, settingsPalette().Background)
	item.ScreenshotLoading = item.Screenshot == nil
	item.OnScreenshot = func() { c.openPreviewImage(source) }
}

// themeVariantPreview resolves an AUTO endpoint and keeps Flutter's readable fallback when it is unavailable.
func themeVariantPreview(themes []themeSettingsTheme, id string, light bool) component.Theme {
	for _, theme := range themes {
		if theme.ID == id {
			return paletteForTheme(theme.previewTheme).componentTheme()
		}
	}
	values := map[string]string{
		"AppBackgroundColor": "#2B2B2B", "QueryBoxBackgroundColor": "#3D3D3D", "QueryBoxFontColor": "#FFFFFF",
		"ResultItemTitleColor": "#FFFFFF", "ResultItemSubTitleColor": "#AAAAAA", "ResultItemActiveBackgroundColor": "#4A4A4A",
		"ResultItemActiveTitleColor": "#FFFFFF", "ResultItemActiveSubTitleColor": "#AAAAAA", "ToolbarBackgroundColor": "#2B2B2B", "ToolbarFontColor": "#FFFFFF",
	}
	if light {
		values = map[string]string{
			"AppBackgroundColor": "#F5F5F5", "QueryBoxBackgroundColor": "#E8E8E8", "QueryBoxFontColor": "#000000",
			"ResultItemTitleColor": "#000000", "ResultItemSubTitleColor": "#666666", "ResultItemActiveBackgroundColor": "#D8D8D8",
			"ResultItemActiveTitleColor": "#000000", "ResultItemActiveSubTitleColor": "#666666", "ToolbarBackgroundColor": "#F5F5F5", "ToolbarFontColor": "#000000",
		}
	}
	return themeEditorPalette(values).componentTheme()
}

// reloadThemes fetches one catalog while retaining the full resolved palette for local preview.
// Delegates state management to themeSettings; passes the active ThemeID as fallback selection.
func (c *themeSettingsController) reloadThemes(mode, preferredID string) error {
	fallbackID := c.currentThemeID()
	return c.ReloadThemes(context.Background(), c.services, c.sessionID, mode, preferredID, fallbackID)
}

func themeSettingsModeForPath(path string) string {
	switch strings.TrimSpace(path) {
	case "/themes/store", "themes.store":
		return "store"
	case "/themes/edit", "/themes.edit", "themes.edit":
		return "editor"
	default:
		return "installed"
	}
}

// switchThemeSettingsMode preserves dirty editor work and loads only the newly selected surface.
func (c *themeSettingsController) switchThemeSettingsMode(mode string) {
	if mode != "installed" && mode != "store" && mode != "editor" {
		return
	}
	if c.ThemeOperation() != "" || c.ThemesMode() == mode {
		return
	}
	themeEditor := c.ThemeEditor()
	if c.ThemesMode() == "editor" && themeEditorDirtyLocked(themeEditor) {
		themeEditor.error = "Save the current theme changes before switching views."
		c.settings.invalidateSettingsWindow()
		return
	}
	c.resetThemeCatalog(mode)
	c.showThemeCatalog()
	loadEditor := mode == "editor" && (themeEditor == nil || !strings.HasPrefix(themeEditor.key, "settings-theme|"))
	c.updateSettingsText(false)
	c.settings.invalidateSettingsWindow()

	if loadEditor {
		util.Go(c.lifecycleCtx, "load settings theme editor", func() {
			if err := c.loadSettingsThemeEditor(); err != nil {
				_ = c.runOnUI("apply settings theme editor error", func() {
					c.SetThemesError(err.Error())
					c.settings.invalidateSettingsWindow()
				})
			}
		})
	}
}

func themeEditorDirtyLocked(state *themeEditorPreviewState) bool {
	if state == nil {
		return false
	}
	syncFormFieldsEditorLocked(&state.formFieldsState)
	for key, value := range state.values {
		if value != state.initial[key] {
			return true
		}
	}
	return false
}

// runThemeOperation keeps install/apply lifecycle in core and mirrors only the active palette locally.
func (c *themeSettingsController) runThemeOperation(kind string) {
	themes := c.Themes()
	selected := c.ThemeSelected()
	if c.ThemeOperation() != "" || selected < 0 || selected >= len(themes) {
		return
	}
	theme := themes[selected]
	switch kind {
	case "install":
		if theme.IsInstalled {
			return
		}
	case "upgrade":
		if !theme.IsInstalled || !theme.IsUpgradable {
			return
		}
	case "apply":
		if !theme.IsInstalled || c.generalSettings().Data().ThemeID == theme.ID {
			return
		}
	case "uninstall":
		if !theme.IsInstalled || theme.IsSystem {
			return
		}
		if c.ThemeUninstallArmed() != theme.ID {
			c.SetThemeUninstallArmed(theme.ID)
			c.settings.invalidateSettingsWindow()
			return
		}
	default:
		return
	}
	c.SetThemeUninstallArmed("")
	c.SetThemesError("")
	c.SetThemeOperation(kind + ":" + theme.ID)
	mode := c.ThemesMode()
	c.settings.invalidateSettingsWindow()

	util.Go(c.lifecycleCtx, kind+" theme", func() {
		operation := contract.ThemeOperation(kind)
		if kind == "upgrade" {
			operation = contract.ThemeOperationInstall
		}
		timeout := 30 * time.Second
		if kind == "install" || kind == "upgrade" {
			timeout = 2 * time.Minute
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		err := c.services.OperateTheme(ctx, c.sessionID, theme.ID, operation)
		cancel()
		if err == nil && kind == "apply" {
			err = c.reloadTheme()
			if err == nil {
				c.generalSettings().Update(func(d *settingsData) { d.ThemeID = theme.ID })
			}
		}
		if err == nil && kind == "upgrade" && theme.ID == c.currentThemeID() {
			err = c.reloadTheme()
		}
		if err == nil && kind == "uninstall" {
			if reloadErr := c.reloadTheme(); reloadErr != nil {
				err = reloadErr
			} else if reloadErr := c.reloadSettings(); reloadErr != nil {
				err = reloadErr
			}
		}
		if err == nil {
			// After uninstall the removed id is gone and core may have switched to Glass.
			// Keep the catalog on the theme that is actually applied.
			selectID := theme.ID
			if kind == "uninstall" {
				selectID = c.currentThemeID()
			}
			err = c.reloadThemes(mode, selectID)
		}
		_ = c.runOnUI("apply theme operation result", func() {
			c.SetThemeOperation("")
			if err != nil {
				c.SetThemesError(err.Error())
			} else {
				c.SetThemesError("")
			}
			c.settings.invalidateSettingsWindow()
		})
		if err != nil {
			util.GetLogger().Warn(c.lifecycleCtx, fmt.Sprintf("%s theme %s failed: %s", kind, theme.ID, diagnostic.ErrorKind(err)))
		}
	})
}

func (c *themeSettingsController) currentThemeID() string {
	return c.generalSettings().Data().ThemeID
}

func (c *themeSettingsController) openSelectedThemeWebsite() {
	themes := c.Themes()
	selected := c.ThemeSelected()
	if selected < 0 || selected >= len(themes) {
		return
	}
	target := strings.TrimSpace(themes[selected].URL)
	if target == "" {
		return
	}
	if err := c.settings.settingsNativeWindow().OpenExternalURL(target); err != nil {
		c.SetThemesError(err.Error())
		c.settings.invalidateSettingsWindow()
	}
}

func (c *themeSettingsController) selectTheme(index int) {
	if c.ThemeOperation() != "" || index < 0 || index >= len(c.themes) {
		return
	}
	c.autoEditor = nil
	c.SetThemeSelected(index)
	c.SetThemeUninstallArmed("")
	c.SetThemesError("")
	c.settings.invalidateSettingsWindow()
}

func (c *themeSettingsController) themeSearchQueryLocked() string {
	editor := c.ThemeSearchEditor()
	if editor == nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(editor.State().Text))
}

func (c *themeSettingsController) setThemeSearchFocused(focused bool) {
	if c.ThemeSearchEditor() == nil {
		c.SetThemeSearchEditor(woxui.NewTextEditor(""))
	}
	c.SetThemeSearchFocused(focused)
	if focused {
		c.settingsSearch().SetFocused(false)
		c.settingsSearch().SetPanel(false)
		c.pluginSettings().SetSearchFocused(false)
	}
	c.settings.invalidateSettingsWindow()
}

func (c *themeSettingsController) setThemeSearchValue(value string) error {
	editor := c.ThemeSearchEditor()
	if editor == nil {
		c.SetThemeSearchEditor(woxui.NewTextEditor(value))
	} else {
		editor.SetText(value, false)
	}
	c.applyThemeFilters(c.themeFilters)
	return nil
}

// Arrow keys stay within the filtered catalog even while search has focus.
func (c *themeSettingsController) onThemeSearchKey(event woxui.KeyEvent) bool {
	if !event.Down || event.Composing || !c.settings.open || c.settings.tab != "theme" || c.ThemesMode() == "editor" || !c.ThemeSearchFocused() || c.themeFilterOpen {
		return false
	}
	switch event.Key {
	case woxui.KeyArrowUp:
		c.moveFilteredThemeSelection(-1)
	case woxui.KeyArrowDown:
		c.moveFilteredThemeSelection(1)
	case woxui.KeyEnter:
		return true
	default:
		return false
	}
	return true
}

func (c *themeSettingsController) onThemeSearchTextInput(_ woxui.TextInputEvent) bool {
	active := c.settings.open && c.settings.tab == "theme" && c.ThemesMode() != "editor" && c.ThemeSearchFocused() && c.ThemeSearchEditor() != nil
	return active
}

func (c *themeSettingsController) locateCurrentTheme() {
	if c.ThemesMode() != "installed" || c.generalSettings().Data().ThemeID == "" {
		return
	}
	c.themeFilters = themeFilterState{}
	c.themeUninstallArmed = ""
	if c.themeSearchEditor == nil {
		c.themeSearchEditor = woxui.NewTextEditor("")
	} else {
		c.themeSearchEditor.SetText("", false)
	}
	c.SetThemeSelected(c.visibleThemeSelection(indexOfThemeID(c.themes, c.currentThemeID())))
	c.settings.invalidateSettingsWindow()
}

func (c *themeSettingsController) selectThemeDetailTab(tab string) {
	if tab != "preview" && tab != "description" {
		return
	}
	c.SetThemeDetailTab(tab)
	c.settings.invalidateSettingsWindow()
}

// Walk the source order so section headings never become keyboard targets.
func (c *themeSettingsController) moveFilteredThemeSelection(delta int) {
	query := c.themeSearchQueryLocked()
	index := c.themeSelected
	if index < 0 && delta < 0 {
		index = 0
	}
	for range c.themes {
		index = (index + delta + len(c.themes)) % len(c.themes)
		if c.themeFilters.matches(&c.themes[index], query) {
			c.selectTheme(index)
			return
		}
	}
}

// The dropdown owns Escape first. While its parent panel is open no keys may activate a theme.
func (c *themeSettingsController) onThemeSettingsKey(event woxui.KeyEvent) bool {
	if !event.Down || event.Composing || !c.settings.open || c.settings.tab != "theme" || c.ThemesMode() == "editor" {
		return false
	}
	if c.themeFilterOpen {
		if event.Key == woxui.KeyEscape {
			c.closeThemeFilterPanel()
		}
		return true
	}
	if editor := c.AutoEditor(); editor != nil && editor.active {
		return false
	}
	if c.ThemeSearchFocused() {
		return c.onThemeSearchKey(event)
	}
	switch event.Key {
	case woxui.KeyArrowUp:
		c.moveFilteredThemeSelection(-1)
	case woxui.KeyArrowDown:
		c.moveFilteredThemeSelection(1)
	case woxui.KeyEnter, woxui.KeySpace:
		selected := c.ThemeSelected()
		if selected < 0 || selected >= len(c.themes) || !c.themeFilters.matches(&c.themes[selected], c.themeSearchQueryLocked()) {
			return true
		}
		theme := c.themes[selected]
		current := c.currentThemeID()
		if !theme.IsInstalled {
			c.runThemeOperation("install")
		} else if theme.IsUpgradable {
			c.runThemeOperation("upgrade")
		} else if theme.ID != current {
			c.runThemeOperation("apply")
		}
	default:
		return false
	}
	return true
}

func (c *themeSettingsController) openNewAutoThemeEditor() {
	c.openAutoThemeEditor(autoThemeEditorState{
		active: true, nameEditor: woxui.NewTextEditor(c.language.translate("i18n:ui_setting_theme_auto_default_name")),
		nameFocused: true, lightThemeID: setting.DefaultLightThemeId, darkThemeID: setting.DefaultDarkThemeId,
	})
}

func (c *themeSettingsController) openSelectedAutoThemeEditor() {
	theme, ok := c.selectedInstalledTheme()
	if !ok || !theme.IsAuto || theme.IsSystem {
		return
	}
	c.openAutoThemeEditor(autoThemeEditorState{
		active: true, overwrite: true, sourceID: theme.ID, nameEditor: woxui.NewTextEditor(theme.Name),
		nameFocused: true, lightThemeID: theme.LightThemeID, darkThemeID: theme.DarkThemeID,
	})
}

func (c *themeSettingsController) openAutoThemeEditor(state autoThemeEditorState) {
	if c.ThemesMode() != "installed" || c.ThemeOperation() != "" {
		return
	}
	copied := state
	c.SetAutoEditor(&copied)
	c.SetThemeUninstallArmed("")
	c.SetThemeSearchFocused(false)
	c.SetThemesError("")
	c.updateSettingsText(true)
	c.settings.invalidateSettingsWindow()
}

func (c *themeSettingsController) closeAutoThemeEditor() {
	c.SetAutoEditor(nil)
	c.updateSettingsText(false)
	c.settings.invalidateSettingsWindow()
}

func (c *themeSettingsController) setAutoThemeName(value string) error {
	editor := c.AutoEditor()
	if editor == nil || !editor.active {
		return nil
	}
	if editor.nameEditor == nil {
		editor.nameEditor = woxui.NewTextEditor(value)
	} else {
		editor.nameEditor.SetText(value, false)
	}
	// Keep typing inside the field. Rebuilding Settings on every keystroke remounts
	// the dialog and makes the name jump even when the shared setting geometry is correct.
	if editor.error != "" {
		editor.error = ""
		c.settings.invalidateSettingsWindow()
	}
	return nil
}

func (c *themeSettingsController) setAutoThemeNameFocused(focused bool) {
	editor := c.AutoEditor()
	if editor == nil || !editor.active {
		return
	}
	editor.nameFocused = focused
	if focused {
		c.SetThemeSearchFocused(false)
		c.updateSettingsText(true)
	}
	c.settings.invalidateSettingsWindow()
}

func (c *themeSettingsController) setAutoThemeHoverSlot(slot string) {
	editor := c.AutoEditor()
	if editor == nil || !editor.active || editor.hoverSlot == slot {
		return
	}
	editor.hoverSlot = slot
	c.settings.invalidateSettingsWindow()
}

func (c *themeSettingsController) openAutoThemePicker(slot string) {
	if slot != "light" && slot != "dark" {
		return
	}
	editor := c.AutoEditor()
	if editor == nil || !editor.active {
		theme, ok := c.selectedInstalledTheme()
		if !ok || !theme.IsAuto || theme.IsSystem {
			return
		}
		c.openAutoThemeEditor(autoThemeEditorState{
			active: true, overwrite: true, sourceID: theme.ID, nameEditor: woxui.NewTextEditor(theme.Name),
			nameFocused: true, lightThemeID: theme.LightThemeID, darkThemeID: theme.DarkThemeID,
		})
		editor = c.AutoEditor()
	}
	if editor == nil || !editor.active || editor.saving {
		return
	}
	editor.pickerSlot = slot
	c.settings.invalidateSettingsWindow()
}

func (c *themeSettingsController) closeAutoThemePicker() {
	editor := c.AutoEditor()
	if editor == nil || !editor.active {
		return
	}
	// Dismissing the picker under the pointer can skip the icon's hover exit.
	if c.setSettingChoiceTooltip != nil {
		c.setSettingChoiceTooltip(false, "", woxui.Rect{})
	}
	editor.pickerSlot = ""
	c.settings.invalidateSettingsWindow()
}

func (c *themeSettingsController) pickAutoThemeEndpoint(themeID string) {
	editor := c.AutoEditor()
	if editor == nil || !editor.active || editor.pickerSlot == "" || strings.TrimSpace(themeID) == "" {
		return
	}
	if editor.pickerSlot == "dark" {
		editor.darkThemeID = themeID
	} else {
		editor.lightThemeID = themeID
	}
	editor.error = ""
	c.refreshThemePreview()
	c.closeAutoThemePicker()
}

func (c *themeSettingsController) saveAutoThemeEditor() {
	editor := c.AutoEditor()
	if editor == nil || !editor.active || editor.saving {
		return
	}
	name := ""
	if editor.nameEditor != nil {
		name = strings.TrimSpace(editor.nameEditor.State().Text)
	}
	if name == "" {
		editor.error = c.language.translate("i18n:ui_theme_editor_name_required")
		c.settings.invalidateSettingsWindow()
		return
	}
	editor.saving = true
	editor.error = ""
	overwrite := editor.overwrite
	sourceID := editor.sourceID
	lightID := editor.lightThemeID
	darkID := editor.darkThemeID
	c.settings.invalidateSettingsWindow()
	c.settings.runSave(c.lifecycleCtx, "save auto theme", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		saved, err := c.services.SaveAutoTheme(ctx, c.sessionID, name, lightID, darkID, sourceID, overwrite)
		cancel()
		if err == nil {
			err = c.reloadThemes("installed", saved.ThemeId)
		}
		if err == nil && saved.ThemeId == c.currentThemeID() {
			err = c.reloadTheme()
		}
		_ = c.runOnUI("apply saved auto theme", func() {
			current := c.AutoEditor()
			if current == nil {
				c.settings.invalidateSettingsWindow()
				return
			}
			current.saving = false
			if err != nil {
				current.error = err.Error()
			} else {
				c.SetAutoEditor(nil)
				c.updateSettingsText(false)
			}
			c.settings.invalidateSettingsWindow()
		})
		if err != nil {
			util.GetLogger().Warn(c.lifecycleCtx, "save auto theme failed: "+diagnostic.ErrorKind(err))
		}
	})
}

func (c *themeSettingsController) selectedInstalledTheme() (themeSettingsTheme, bool) {
	themes := c.Themes()
	selected := c.ThemeSelected()
	if selected < 0 || selected >= len(themes) {
		return themeSettingsTheme{}, false
	}
	return themes[selected], true
}
