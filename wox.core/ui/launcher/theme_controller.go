package launcher

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"wox/common"
	"wox/ui/contract"
	woxcomponent "wox/ui/launcher/component"
	previewview "wox/ui/launcher/view/preview"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
)

// themeSettingsSnapshot is the immutable Theme tab state consumed by the view layer.
type themeSettingsSnapshot struct {
	Themes                []themeSettingsTheme
	ThemesMode            string
	ThemesLoading         bool
	ThemesLoaded          bool
	ThemesError           string
	ThemeSelected         int
	ThemeSearch           woxui.TextEditingState
	ThemeSearchFocused    bool
	ThemeFilters          themeFilterState
	ThemeFilterOpen       bool
	ThemeDetailTab        string
	ThemeOperation        string
	ThemeUninstallArmed   string
	ThemeWallpaperPath    string
	ThemeWallpaperImage   *woxui.Image
	ThemeWallpaperBlurred *woxui.Image
	ThemeWallpaperLoading bool
	ThemeEditor           *themeEditorPreviewSnapshot
	AutoEditor            *autoThemeEditorSnapshot
}

// A non-nil slice also caches a successful empty catalog.
type themeCatalogCache struct {
	themes        []themeSettingsTheme
	revision      contract.ThemeCatalogRevision
	cancelPreload context.CancelFunc
}

// clear invalidates even a request whose UI callback is already queued.
func (cache *themeCatalogCache) clear() {
	if cache.cancelPreload != nil {
		cache.cancelPreload()
	}
	*cache = themeCatalogCache{}
}

// themeSettingsController owns the Theme settings page and the theme editor: catalog
// list, selection, search, install/apply operations, auto-theme editing, wallpaper
// loading, the live editor draft with its color dialog and AI assistant, and their view
// props. Applying a theme to every window stays with App through applyTheme; the other
// collaborators are injected by bindThemeSettings.
type themeSettingsController struct {
	deps CommonDeps

	services     themeSettingsServices
	sessionID    string
	lifecycleCtx context.Context
	runOnUI      func(string, func()) error
	language     *languageCatalog
	settings     *settingsWindowController
	// onboarding shares the demo wallpaper with the first-run appearance page.
	onboarding *onboardingController

	generalSettings func() *generalSettingsController
	pluginSettings  func() *pluginSettingsController
	settingsSearch  func() *settingsSearchController

	reloadTheme             func() error
	applyTheme              func(theme themeData)
	previewDraft            func(themeData)
	resumeDraft             *settingsThemeDraft
	reloadSettings          func() error
	imageForTint            func(woxImage, *woxui.Color, int) *woxui.Image
	imageForSurface         func(woxImage, int, woxui.Color) *woxui.Image
	updateSettingsText      func(bool)
	buildFormField          func(fields formFieldsSnapshot, callbacks formFieldCallbacks, palette woxcomponent.ControlTheme, index int, definition formDefinition, width, height float32) woxwidget.Widget
	openPreviewImage        func(image woxImage)
	setSettingChoiceTooltip func(inside bool, text string, anchor woxui.Rect)
	setSettingsHoverTooltip func(inside bool, text string, anchor woxui.Rect, side string)

	// The editor's AI assistant renders its conversation with the AI Chat message views.
	chatDensityScale   func() float32
	chatRoundProps     func(item chatRenderItem, theme woxcomponent.Theme, toggle func()) previewview.ChatMessageProps
	prepareChatMessage func(props previewview.ChatMessageProps, window *woxui.Window, width, imageScale float32) previewview.ChatMessageProps

	cancelPreview         context.CancelFunc
	installedCatalog      themeCatalogCache
	storeCatalog          themeCatalogCache
	catalogLoadID         uint64
	themes                []themeSettingsTheme
	pickerCatalog         *themePickerCatalog
	themesMode            string
	themesLoading         bool
	themesLoaded          bool
	themesError           string
	themeSelected         int
	themeSearchEditor     *woxui.TextEditor
	themeSearchFocused    bool
	themeFilters          themeFilterState
	themeFilterOpen       bool
	themeDetailTab        string
	themeOperation        string
	themeUninstallArmed   string
	themeWallpaperPath    string
	themeWallpaperImage   *woxui.Image
	themeWallpaperBlurred *woxui.Image
	themeWallpaperLoading bool
	themeWallpaperLoadID  uint64
	themeEditor           *themeEditorPreviewState
	autoEditor            *autoThemeEditorState
}

// themeSettingsServices is the Core surface used by the Theme page and theme editor.
type themeSettingsServices interface {
	contract.ThemeCatalogSettingsServices
	contract.ThemeCurrentSettingsServices
	contract.ThemePreviewSettingsServices
	contract.ThemeOperationSettingsServices
	AIModels(ctx context.Context, sessionID string) ([]contract.AIModel, error)
}

func newThemeSettingsController(deps CommonDeps) *themeSettingsController {
	return &themeSettingsController{deps: deps}
}

// bindThemeSettings wires the Theme page to Core, the Settings window, the first-run
// guide and the App-wide theme application.
func (a *App) bindThemeSettings() {
	c := a.themeSettings
	if c == nil {
		return
	}
	c.services = a.services
	c.sessionID = a.sessionID
	c.lifecycleCtx = a.lifecycleCtx
	c.runOnUI = a.runOnUI
	c.language = &a.language
	c.settings = &a.settingsWindow
	c.onboarding = &a.onboarding

	c.generalSettings = func() *generalSettingsController { return a.generalSettings }
	c.pluginSettings = func() *pluginSettingsController { return a.pluginSettings }
	c.settingsSearch = func() *settingsSearchController { return a.settingsSearch }

	c.reloadTheme = a.appearance.reloadTheme
	c.applyTheme = a.applyTheme
	c.reloadSettings = a.reloadSettings
	c.imageForTint = a.imageForTint
	c.imageForSurface = a.imageForSurface
	c.updateSettingsText = a.updateSettingsTextInput
	c.buildFormField = a.buildFormField
	c.openPreviewImage = a.previews.openPreviewImageOverlay
	c.setSettingChoiceTooltip = a.settingsWindow.setSettingChoiceTooltip
	c.setSettingsHoverTooltip = a.settingsWindow.setSettingsHoverTooltip

	c.chatDensityScale = a.chatDensityScale
	c.chatRoundProps = a.chatRoundProps
	c.prepareChatMessage = a.prepareChatMessage
}

// themeEditorNativeWindow is the Settings window, which hosts the theme editor.
func (c *themeSettingsController) themeEditorNativeWindow() *woxui.Window {
	return c.settings.settingsNativeWindow()
}

func (c *themeSettingsController) invalidateThemeEditorWindow() {
	if window := c.themeEditorNativeWindow(); window != nil {
		_ = window.Invalidate()
	}
}

func (c *themeSettingsController) updateThemeEditorTextInput(enabled bool) {
	c.updateSettingsText(enabled)
}

func (c *themeSettingsController) restoreThemeEditorTextInput() {
	c.updateSettingsText(false)
}

func (c *themeSettingsController) Themes() []themeSettingsTheme {
	return append([]themeSettingsTheme(nil), c.themes...)
}

func (c *themeSettingsController) SetThemes(themes []themeSettingsTheme) {
	c.themes = append([]themeSettingsTheme(nil), themes...)
}

func (c *themeSettingsController) ThemesMode() string {
	return c.themesMode
}

func (c *themeSettingsController) SetThemesMode(mode string) {
	c.themesMode = mode
}

func (c *themeSettingsController) ThemesLoading() bool {
	return c.themesLoading
}

func (c *themeSettingsController) SetThemesLoading(loading bool) {
	c.themesLoading = loading
}

func (c *themeSettingsController) ThemesLoaded() bool {
	return c.themesLoaded
}

func (c *themeSettingsController) SetThemesLoaded(loaded bool) {
	c.themesLoaded = loaded
}

func (c *themeSettingsController) ThemesError() string {
	return c.themesError
}

func (c *themeSettingsController) SetThemesError(msg string) {
	c.themesError = msg
}

func (c *themeSettingsController) ThemeSelected() int {
	return c.themeSelected
}

func (c *themeSettingsController) SetThemeSelected(index int) {
	c.themeSelected = index
	c.refreshThemePreview()
}

func (c *themeSettingsController) ThemeSearchEditor() *woxui.TextEditor {
	return c.themeSearchEditor
}

func (c *themeSettingsController) SetThemeSearchEditor(editor *woxui.TextEditor) {
	c.themeSearchEditor = editor
}

func (c *themeSettingsController) ThemeSearchFocused() bool {
	return c.themeSearchFocused
}

func (c *themeSettingsController) SetThemeSearchFocused(focused bool) {
	c.themeSearchFocused = focused
}

func (c *themeSettingsController) ThemeDetailTab() string {
	return c.themeDetailTab
}

func (c *themeSettingsController) SetThemeDetailTab(tab string) {
	c.themeDetailTab = tab
}

func (c *themeSettingsController) ThemeOperation() string {
	return c.themeOperation
}

func (c *themeSettingsController) SetThemeOperation(op string) {
	c.themeOperation = op
}

func (c *themeSettingsController) ThemeUninstallArmed() string {
	return c.themeUninstallArmed
}

func (c *themeSettingsController) SetThemeUninstallArmed(id string) {
	c.themeUninstallArmed = id
}

func (c *themeSettingsController) ThemeWallpaperPath() string {
	return c.themeWallpaperPath
}

func (c *themeSettingsController) SetThemeWallpaperPath(path string) {
	c.themeWallpaperPath = path
}

func (c *themeSettingsController) ThemeWallpaperImage() *woxui.Image {
	return c.themeWallpaperImage
}

func (c *themeSettingsController) SetThemeWallpaperImage(img *woxui.Image) {
	c.themeWallpaperImage = img
}

func (c *themeSettingsController) ThemeWallpaperBlurred() *woxui.Image {
	return c.themeWallpaperBlurred
}

func (c *themeSettingsController) SetThemeWallpaperBlurred(img *woxui.Image) {
	c.themeWallpaperBlurred = img
}

func (c *themeSettingsController) ThemeWallpaperLoading() bool {
	return c.themeWallpaperLoading
}

func (c *themeSettingsController) SetThemeWallpaperLoading(loading bool) {
	c.themeWallpaperLoading = loading
}

func (c *themeSettingsController) ThemeWallpaperLoadID() uint64 {
	return c.themeWallpaperLoadID
}

func (c *themeSettingsController) SetThemeWallpaperLoadID(id uint64) {
	c.themeWallpaperLoadID = id
}

func (c *themeSettingsController) ThemeEditor() *themeEditorPreviewState {
	return c.themeEditor
}

func (c *themeSettingsController) SetThemeEditor(editor *themeEditorPreviewState) {
	c.themeEditor = editor
}

func (c *themeSettingsController) AutoEditor() *autoThemeEditorState {
	return c.autoEditor
}

func (c *themeSettingsController) SetAutoEditor(editor *autoThemeEditorState) {
	c.autoEditor = editor
	c.refreshThemePreview()
}

func (c *themeSettingsController) catalogCache(catalog contract.ThemeCatalog) *themeCatalogCache {
	if catalog == contract.ThemeCatalogStore {
		return &c.storeCatalog
	}
	return &c.installedCatalog
}

// Preserve the query and filters across Settings tabs without reopening a modal.
func (c *themeSettingsController) leaveThemePage() {
	c.themeSearchFocused = false
	c.themeFilterOpen = false
	c.SetAutoEditor(nil)
}

// resetThemeCatalog clears navigation state while keeping both catalogs available.
func (c *themeSettingsController) resetThemeCatalog(mode string) {
	// A late response must not replace the list restored by a newer navigation.
	c.catalogLoadID++
	c.clearThemePreview()
	c.themesMode = mode
	c.themes = nil
	c.pickerCatalog = nil
	c.themesLoaded = false
	c.themesLoading = false
	c.themesError = ""
	c.themeSelected = -1
	c.themeSearchEditor = nil
	c.themeSearchFocused = false
	c.themeFilters = themeFilterState{}
	c.themeFilterOpen = false
	c.themeDetailTab = "preview"
	c.themeUninstallArmed = ""
	c.autoEditor = nil
}

// prepareThemeCatalog restores a valid list before the first frame and reports whether to fetch it.
func (c *themeSettingsController) prepareThemeCatalog() bool {
	if c.themesMode == "editor" || c.themesLoading {
		return false
	}
	catalog := contract.ThemeCatalog(c.themesMode)
	cache := c.catalogCache(catalog)
	if cache.themes != nil || cache.cancelPreload != nil {
		if cache.revision != c.services.ThemeCatalogRevision(catalog) {
			c.clearThemePreview()
			cache.clear()
			c.themes = nil
			c.themeSelected = -1
			c.themesLoaded = false
		} else if cache.themes != nil && !c.themesLoaded {
			c.restoreThemeCatalog(cache)
		}
	}
	if c.themeSearchEditor == nil {
		c.themeSearchEditor = woxui.NewTextEditor("")
	}
	c.themesLoading = !c.themesLoaded
	return c.themesLoading && cache.cancelPreload == nil
}

// Restore against the current theme, which may have changed since preloading began.
func (c *themeSettingsController) restoreThemeCatalog(cache *themeCatalogCache) {
	c.themes = cache.themes
	c.themeSelected = c.visibleThemeSelection(themeCatalogSelection(c.themes, "", c.currentThemeID()))
	c.themesLoaded = true
	c.themesError = ""
}

// showThemeCatalog joins an existing preload when navigation beats the first response.
func (c *themeSettingsController) showThemeCatalog() {
	if c.prepareThemeCatalog() {
		c.preloadCatalog(contract.ThemeCatalog(c.themesMode))
	} else if c.themesLoaded {
		c.refreshThemePreview()
	}
}

// clearThemePreview drops the decorated copy without changing previously published snapshots.
func (c *themeSettingsController) clearThemePreview() {
	if c.cancelPreview != nil {
		c.cancelPreview()
		c.cancelPreview = nil
		c.themes = c.installedCatalog.themes
		c.pickerCatalog = nil
	}
}

// refreshThemePreview keeps decoded surfaces scoped to the current selection or AUTO pair.
// The cached catalog contains only swatches, so scrolling through themes cannot retain every wallpaper.
func (c *themeSettingsController) refreshThemePreview() {
	c.clearThemePreview()
	if c.settings == nil || !c.settings.open || c.settings.tab != "theme" || c.themesMode != "installed" || !c.themesLoaded {
		return
	}
	var light, dark string
	if editor := c.autoEditor; editor != nil {
		light, dark = editor.lightThemeID, editor.darkThemeID
	} else if c.themeSelected >= 0 && c.themeSelected < len(c.themes) {
		selected := c.themes[c.themeSelected]
		if selected.IsAuto {
			light, dark = selected.LightThemeID, selected.DarkThemeID
		} else {
			light = selected.ID
		}
	}
	var indexes []int
	for i := range c.themes {
		theme := &c.themes[i]
		if theme.ImageTheme && (theme.ID == light || theme.ID == dark) {
			indexes = append(indexes, i)
		}
	}
	if len(indexes) == 0 {
		return
	}
	ctx, cancel := context.WithCancel(c.lifecycleCtx)
	c.cancelPreview = cancel
	themes := slices.Clone(c.themes)
	util.Go(ctx, "load selected theme preview", func() {
		for _, i := range indexes {
			if ctx.Err() != nil {
				return
			}
			source := c.services.InstalledThemePreview(ctx, c.sessionID, themes[i].ID)
			if ctx.Err() != nil {
				return
			}
			if source.ThemeId == themes[i].ID {
				themes[i].previewTheme = fromCoreTheme(source)
			}
		}
		c.deps.OnUI("publish selected theme preview", func() {
			if ctx.Err() != nil {
				return
			}
			c.themes = themes
			c.pickerCatalog = nil
			c.deps.Invalidate()
		})
	})
}

// preloadCatalogs warms both lists without activating a page or building its detail view.
func (c *themeSettingsController) preloadCatalogs() {
	if !c.settings.open {
		return
	}
	c.preloadCatalog(contract.ThemeCatalogInstalled)
	c.preloadCatalog(contract.ThemeCatalogStore)
}

// preloadCatalog reserves the request on the UI thread. Only the catalog currently
// awaiting its first frame may publish selection, loading or error state.
func (c *themeSettingsController) preloadCatalog(catalog contract.ThemeCatalog) {
	cache := c.catalogCache(catalog)
	if cache.themes != nil || cache.cancelPreload != nil || c.services == nil {
		return
	}
	ctx, cancel := context.WithCancel(c.lifecycleCtx)
	revision := c.services.ThemeCatalogRevision(catalog)
	cache.revision = revision
	cache.cancelPreload = cancel
	util.Go(ctx, "preload settings themes", func() {
		defer cancel()
		themes, err := loadThemeCatalog(ctx, c.services, c.sessionID, catalog)
		c.deps.OnUI("finish theme catalog preload", func() {
			if ctx.Err() != nil {
				return
			}
			cache.cancelPreload = nil
			waiting := contract.ThemeCatalog(c.themesMode) == catalog && c.themesLoading
			if revision != c.services.ThemeCatalogRevision(catalog) {
				if waiting {
					c.preloadCatalog(catalog)
				}
				return
			}
			if err == nil {
				cache.themes = themes
			}
			if !waiting {
				return
			}
			c.themesLoading = false
			if err != nil {
				c.themesError = err.Error()
			} else {
				c.restoreThemeCatalog(cache)
				c.refreshThemePreview()
			}
			c.deps.Invalidate()
		})
	})
}

// releaseThemeCatalog drops packaged artwork when the Settings window closes.
func (c *themeSettingsController) releaseThemeCatalog() {
	c.resetThemeCatalog("")
	c.installedCatalog.clear()
	c.storeCatalog.clear()
}

// ReloadThemes fetches one catalog while retaining the full resolved palette for local preview.
// preferredID, when non-empty, selects which theme becomes ThemeSelected after the load.
func (c *themeSettingsController) ReloadThemes(ctx context.Context, service contract.ThemeCatalogSettingsServices, sessionID string, mode, preferredID, fallbackID string) error {
	if mode != "store" && mode != "installed" {
		return fmt.Errorf("unsupported theme catalog %q", mode)
	}
	catalog := contract.ThemeCatalog(mode)
	var loadID uint64
	if !c.deps.OnUI("start loading theme catalog", func() {
		if c.settings != nil && (!c.settings.open || c.themesMode != mode) {
			return
		}
		// A mutation must refresh from Core even if an earlier preload is pending.
		c.clearThemePreview()
		c.catalogCache(catalog).clear()
		c.catalogLoadID++
		loadID = c.catalogLoadID
		c.themesLoading = true
		c.themesError = ""
		c.deps.Invalidate()
	}) || loadID == 0 {
		return nil
	}

	// Sample before reading so a concurrent file edit cannot mark old previews as fresh.
	revision := service.ThemeCatalogRevision(catalog)
	themes, err := loadThemeCatalog(ctx, service, sessionID, catalog)
	if err != nil {
		return c.finishThemeLoadError(loadID, err)
	}

	c.deps.OnUI("apply theme catalog", func() {
		if loadID != c.catalogLoadID {
			return
		}
		*c.catalogCache(catalog) = themeCatalogCache{themes: themes, revision: revision}
		if preferredID == "" && c.themesMode == mode && c.themeSelected >= 0 && c.themeSelected < len(c.themes) {
			preferredID = c.themes[c.themeSelected].ID
		}
		if preferredID == "" && mode == "installed" {
			preferredID = fallbackID
		}
		c.themes = themes
		c.themesMode = mode
		c.themesLoading = false
		c.themesLoaded = true
		c.themesError = ""
		if c.themeSearchEditor == nil {
			c.themeSearchEditor = woxui.NewTextEditor("")
		}
		if c.themeDetailTab == "" {
			c.themeDetailTab = "preview"
		}
		c.SetThemeSelected(c.visibleThemeSelection(themeCatalogSelection(themes, preferredID, fallbackID)))
		c.deps.Invalidate()
	})
	return nil
}

// loadThemeCatalog builds the same immutable rows for background loads and explicit refreshes.
func loadThemeCatalog(ctx context.Context, service contract.ThemeCatalogSettingsServices, sessionID string, catalog contract.ThemeCatalog) ([]themeSettingsTheme, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	items, err := service.Themes(ctx, sessionID, catalog)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	themes := make([]themeSettingsTheme, 0, len(items))
	for _, item := range items {
		if strings.TrimSpace(item.Manifest.Id) != "" {
			manifest := item.Manifest
			entry := themeSettingsTheme{
				ID: manifest.Id, Name: manifest.GetName(ctx), Author: manifest.Author, URL: manifest.Website,
				Version: manifest.Version, Description: manifest.GetDescription(ctx),
				IsInstalled: item.Theme.IsInstalled, IsUpgradable: item.IsUpgradable,
				ImageTheme: manifest.ImageTheme, WoxViewTheme: manifest.WoxViewTheme,
				ScreenshotURLs: append([]string(nil), manifest.ScreenshotUrls...),
			}
			if manifest.IconColors.HasColors() {
				entry.HasSwatch = true
				entry.previewTheme = storeThemeSwatchPreview(manifest.IconColors)
			}
			themes = append(themes, entry)
			continue
		}
		source := item.Theme
		// Installed themes lack store flags. Detect both before dropping the swatch artwork.
		hasViews := source.Surfaces.HasViews()
		sources, sourceErr := source.ThemeAssetSources()
		// Swatches use colors only. Skip even the image header reads until selection.
		if len(sources) > 0 {
			source.Surfaces = nil
			source.AssetFiles = nil
		}
		themes = append(themes, themeSettingsTheme{
			ID: source.ThemeId, Name: source.GetName(ctx), Author: source.ThemeAuthor, URL: source.ThemeUrl, Version: source.Version, Description: source.GetDescription(ctx),
			IsSystem: source.IsSystem, IsInstalled: source.IsInstalled, IsUpgradable: item.IsUpgradable, IsAuto: source.IsAutoAppearance,
			ImageTheme: sourceErr == nil && len(sources) > 0, WoxViewTheme: hasViews,
			DarkThemeID: source.DarkThemeId, LightThemeID: source.LightThemeId,
			previewTheme: fromCoreTheme(source),
		})
	}
	sort.SliceStable(themes, func(i, j int) bool {
		if catalog == contract.ThemeCatalogInstalled && themes[i].IsSystem != themes[j].IsSystem {
			return themes[i].IsSystem
		}
		return strings.ToLower(themes[i].Name) < strings.ToLower(themes[j].Name)
	})
	return themes, nil
}

// storeThemeSwatchPreview keeps only the colors the catalog icon paints.
func storeThemeSwatchPreview(colors common.StoreThemeIconColors) themeData {
	query := colors.Query
	if strings.EqualFold(strings.TrimSpace(query), "transparent") {
		query = "#00000000"
	}
	preview := themeData{
		AppBackgroundColor:              colors.Background,
		QueryBoxBackgroundColor:         query,
		ResultItemActiveBackgroundColor: colors.Selected,
		AppBorderColor:                  colors.Outline,
		QuerySeparatorColor:             colors.Separator,
		ResultItemActiveIndicatorColor:  colors.Indicator,
	}
	if strings.TrimSpace(colors.Separator) != "" {
		width := 1
		preview.QuerySeparatorThickness = &width
	}
	if strings.TrimSpace(colors.Indicator) != "" {
		width := 1
		preview.ResultItemActiveIndicatorWidth = &width
	}
	if colors.OutlineWidth > 0 && strings.TrimSpace(colors.Outline) != "" {
		width := colors.OutlineWidth
		preview.AppBorderWidth = &width
	}
	return preview
}

// themeCatalogSelection keeps the list on the requested theme, then the applied
// theme, instead of the first row when an uninstalled id is gone.
func themeCatalogSelection(themes []themeSettingsTheme, preferredID, fallbackID string) int {
	if len(themes) == 0 {
		return -1
	}
	if index := indexOfThemeID(themes, preferredID); index >= 0 {
		return index
	}
	if index := indexOfThemeID(themes, fallbackID); index >= 0 {
		return index
	}
	return 0
}

func indexOfThemeID(themes []themeSettingsTheme, id string) int {
	if id == "" {
		return -1
	}
	for index, theme := range themes {
		if theme.ID == id {
			return index
		}
	}
	return -1
}

// finishThemeLoadError releases the loading gate on both transport and decode failures.
func (c *themeSettingsController) finishThemeLoadError(loadID uint64, err error) error {
	c.deps.OnUI("apply theme catalog error", func() {
		if loadID != c.catalogLoadID {
			return
		}
		c.themesLoading = false
		c.themesLoaded = false
		c.themesError = err.Error()
		c.deps.Invalidate()
	})
	return err
}

// Snapshot returns a copy of the Theme state for the view layer.
func (c *themeSettingsController) Snapshot() themeSettingsSnapshot {
	var themeSearch woxui.TextEditingState
	if c.themeSearchEditor != nil {
		themeSearch = c.themeSearchEditor.State()
	}
	return themeSettingsSnapshot{
		// SetThemes and ReloadThemes replace the whole slice. Snapshots can share its immutable backing array.
		Themes:                c.themes,
		ThemesMode:            c.themesMode,
		ThemesLoading:         c.themesLoading,
		ThemesLoaded:          c.themesLoaded,
		ThemesError:           c.themesError,
		ThemeSelected:         c.themeSelected,
		ThemeSearch:           themeSearch,
		ThemeSearchFocused:    c.themeSearchFocused,
		ThemeFilters:          c.themeFilters,
		ThemeFilterOpen:       c.themeFilterOpen,
		ThemeDetailTab:        c.themeDetailTab,
		ThemeOperation:        c.themeOperation,
		ThemeUninstallArmed:   c.themeUninstallArmed,
		ThemeWallpaperPath:    c.themeWallpaperPath,
		ThemeWallpaperImage:   c.themeWallpaperImage,
		ThemeWallpaperBlurred: c.themeWallpaperBlurred,
		ThemeWallpaperLoading: c.themeWallpaperLoading,
		ThemeEditor:           snapshotThemeEditorPreviewLocked(c.themeEditor),
		AutoEditor:            snapshotAutoThemeEditor(c.autoEditor),
	}
}

type autoThemeEditorState struct {
	active       bool
	overwrite    bool
	sourceID     string
	nameEditor   *woxui.TextEditor
	nameFocused  bool
	lightThemeID string
	darkThemeID  string
	hoverSlot    string
	pickerSlot   string
	error        string
	saving       bool
}

type autoThemeEditorSnapshot struct {
	Active       bool
	Overwrite    bool
	SourceID     string
	Name         woxui.TextEditingState
	NameFocused  bool
	LightThemeID string
	DarkThemeID  string
	HoverSlot    string
	PickerSlot   string
	Error        string
	Saving       bool
}

func snapshotAutoThemeEditor(state *autoThemeEditorState) *autoThemeEditorSnapshot {
	if state == nil || !state.active {
		return nil
	}
	var name woxui.TextEditingState
	if state.nameEditor != nil {
		name = state.nameEditor.State()
	}
	return &autoThemeEditorSnapshot{
		Active: state.active, Overwrite: state.overwrite, SourceID: state.sourceID,
		Name: name, NameFocused: state.nameFocused, LightThemeID: state.lightThemeID, DarkThemeID: state.darkThemeID,
		HoverSlot: state.hoverSlot, PickerSlot: state.pickerSlot, Error: state.error, Saving: state.saving,
	}
}
