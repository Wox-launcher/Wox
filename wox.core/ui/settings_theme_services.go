package ui

import (
	"context"
	"fmt"
	"strings"
	"wox/i18n"
	"wox/network"

	"wox/common"
	"wox/setting"
	"wox/ui/contract"

	"github.com/google/uuid"
	"github.com/samber/lo"
)

// CurrentTheme returns the platform-resolved active theme.
func (s *CoreServices) CurrentTheme(ctx context.Context, sessionID string) (common.Theme, error) {
	return GetUIManager().GetCurrentTheme(uiServiceContext(ctx, sessionID)), nil
}

// ThemeCatalogRevision validates cached rows without reading packages or fetching manifests.
func (s *CoreServices) ThemeCatalogRevision(catalog contract.ThemeCatalog) contract.ThemeCatalogRevision {
	_, language := i18n.GetI18nManager().ActiveLanguage()
	revision := contract.ThemeCatalogRevision{Themes: GetUIManager().themeRevision.Load(), Language: language}
	if catalog == contract.ThemeCatalogStore {
		revision.Store = GetStoreManager().themeManifestRevision()
		revision.Offline = network.IsOffline()
	}
	return revision
}

// Themes returns one resolved theme catalog for the current platform.
func (s *CoreServices) Themes(ctx context.Context, sessionID string, catalog contract.ThemeCatalog) ([]contract.ThemeCatalogItem, error) {
	ctx = uiServiceContext(ctx, sessionID)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// The guide needs only built-in previews. Skip user package reads and image decoding entirely.
	if catalog == contract.ThemeCatalogSystem {
		manager := GetUIManager()
		items := make([]contract.ThemeCatalogItem, 0, len(manager.systemThemeIds))
		for _, id := range manager.systemThemeIds {
			theme := manager.GetThemeById(id)
			if theme.ThemeId == "" || !omarchyAutoThemeForDisplay(id) {
				continue
			}
			items = append(items, contract.ThemeCatalogItem{Theme: manager.resolvePlatformTheme(ctx, theme)})
		}
		return items, nil
	}
	if catalog == contract.ThemeCatalogStore {
		if network.IsOffline() {
			return nil, network.ErrOffline
		}
		manifests := GetStoreManager().GetThemeManifests()
		if len(manifests) == 0 {
			if err := GetStoreManager().RefreshThemeManifests(ctx); err != nil {
				return nil, err
			}
			manifests = GetStoreManager().GetThemeManifests()
		}
		installedIDs := make(map[string]bool)
		for _, theme := range GetUIManager().GetAllThemes(ctx) {
			installedIDs[theme.ThemeId] = true
		}
		result := make([]contract.ThemeCatalogItem, 0, len(manifests))
		for _, manifest := range manifests {
			result = append(result, contract.ThemeCatalogItem{
				Theme:        common.Theme{ThemeId: manifest.Id, IsInstalled: installedIDs[manifest.Id]},
				Manifest:     manifest,
				IsUpgradable: GetUIManager().IsThemeUpgradable(manifest.Id, manifest.Version),
			})
		}
		return result, nil
	}
	if catalog != contract.ThemeCatalogInstalled {
		return nil, fmt.Errorf("unsupported theme catalog %q", catalog)
	}

	themes := GetUIManager().GetAllThemes(ctx)
	result := make([]contract.ThemeCatalogItem, len(themes))
	for index, theme := range themes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		theme.IsInstalled = true
		theme.IsSystem = GetUIManager().IsSystemTheme(theme.ThemeId)
		result[index] = contract.ThemeCatalogItem{
			Theme:        stripThemeAssets(theme),
			IsUpgradable: GetUIManager().IsThemeUpgradable(theme.ThemeId, theme.Version),
		}
	}
	return result, nil
}

// InstalledThemePreview resolves the same platform variant as the catalog before reading its images.
func (s *CoreServices) InstalledThemePreview(ctx context.Context, sessionID, themeID string) common.Theme {
	ctx = uiServiceContext(ctx, sessionID)
	manager := GetUIManager()
	theme := manager.resolvePlatformTheme(ctx, manager.GetThemeById(themeID))
	return manager.ThemeWithAssets(ctx, theme)
}

// OperateTheme performs one theme lifecycle action against core-owned managers.
func (s *CoreServices) OperateTheme(ctx context.Context, sessionID string, themeID string, operation contract.ThemeOperation) error {
	ctx = uiServiceContext(ctx, sessionID)
	switch operation {
	case contract.ThemeOperationInstall:
		manifest, exists := lo.Find(GetStoreManager().GetThemeManifests(), func(item common.StoreThemeManifest) bool {
			return item.Id == themeID
		})
		if !exists {
			return fmt.Errorf("theme %q not found in the store", themeID)
		}
		if err := GetStoreManager().InstallManifest(ctx, manifest); err != nil {
			return fmt.Errorf("install theme %q: %w", themeID, err)
		}
		return nil
	case contract.ThemeOperationUninstall:
		theme, exists := lo.Find(GetUIManager().GetAllThemes(ctx), func(item common.Theme) bool {
			return item.ThemeId == themeID
		})
		if !exists {
			return fmt.Errorf("theme %q is not installed", themeID)
		}
		currentThemeID := setting.GetSettingManager().GetWoxSetting(ctx).ThemeId.Get()
		if err := GetStoreManager().Uninstall(ctx, theme); err != nil {
			return fmt.Errorf("uninstall theme %q: %w", themeID, err)
		}
		if currentThemeID == themeID {
			GetUIManager().ChangeToDefaultTheme(ctx)
			return nil
		}
		if err := resetAutoThemeEndpoints(ctx, themeID); err != nil {
			return err
		}
		if current := GetUIManager().GetThemeById(currentThemeID); current.IsAutoAppearance {
			GetUIManager().ApplyCurrentTheme(ctx)
		}
		return nil
	case contract.ThemeOperationApply:
		theme, exists := lo.Find(GetUIManager().GetAllThemes(ctx), func(item common.Theme) bool {
			return item.ThemeId == themeID
		})
		if !exists {
			return fmt.Errorf("theme %q is not installed", themeID)
		}
		GetUIManager().ChangeTheme(ctx, theme)
		return nil
	default:
		return fmt.Errorf("unsupported theme operation %q", operation)
	}
}

// InstallMigratedTheme saves a theme mapped from another launcher and selects it.
// The mapped id is kept so importing the same source theme again updates that file.
func (s *CoreServices) InstallMigratedTheme(ctx context.Context, sessionID string, theme common.Theme) error {
	ctx = uiServiceContext(ctx, sessionID)
	if strings.TrimSpace(theme.ThemeId) == "" || strings.TrimSpace(theme.ThemeName) == "" {
		return fmt.Errorf("migrated theme is incomplete")
	}
	if GetUIManager().IsSystemTheme(theme.ThemeId) {
		return fmt.Errorf("cannot overwrite system theme")
	}
	theme.IsSystem = false
	theme.IsInstalled = true
	theme.IsAutoAppearance = false
	return GetStoreManager().Install(ctx, theme)
}

// SaveAutoTheme persists one user Auto theme document without applying it.
func (s *CoreServices) SaveAutoTheme(ctx context.Context, sessionID string, name string, lightThemeID string, darkThemeID string, themeID string, overwrite bool) (common.Theme, error) {
	ctx = uiServiceContext(ctx, sessionID)
	installed := installedThemeIndex(ctx)
	if err := validateAutoThemeDraft(name, lightThemeID, darkThemeID, installed); err != nil {
		return common.Theme{}, err
	}
	template := autoThemeTemplate(ctx)
	if overwrite {
		if strings.TrimSpace(themeID) == "" {
			return common.Theme{}, fmt.Errorf("theme id is empty")
		}
		if GetUIManager().IsSystemTheme(themeID) {
			return common.Theme{}, fmt.Errorf("can't overwrite system theme")
		}
		existing := GetUIManager().GetThemeById(themeID)
		if existing.ThemeId == "" {
			return common.Theme{}, fmt.Errorf("theme %q is not installed", themeID)
		}
		if !existing.IsAutoAppearance {
			return common.Theme{}, fmt.Errorf("theme %q is not an auto theme", themeID)
		}
		template = existing
	} else {
		themeID = uuid.NewString()
	}
	theme := composeUserAutoTheme(themeID, name, template, lightThemeID, darkThemeID)
	if err := GetStoreManager().PersistInstalled(ctx, theme); err != nil {
		return common.Theme{}, fmt.Errorf("save auto theme: %w", err)
	}
	return theme, nil
}

func installedThemeIndex(ctx context.Context) map[string]common.Theme {
	themes := map[string]common.Theme{}
	for _, theme := range GetUIManager().GetAllThemes(ctx) {
		themes[theme.ThemeId] = theme
	}
	return themes
}

func autoThemeTemplate(ctx context.Context) common.Theme {
	if theme := GetUIManager().GetThemeById(setting.DefaultAutoThemeId); theme.ThemeId != "" {
		return theme
	}
	return common.Theme{SchemaVersion: 2, MinWoxVersion: "2.4.3", AppBackgroundColor: "#232933BF"}
}

// validateAutoThemeDraft checks the name and light/dark endpoints for one Auto theme.
func validateAutoThemeDraft(name, lightThemeID, darkThemeID string, themes map[string]common.Theme) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("theme name is empty")
	}
	if err := validateAutoThemeEndpoint(lightThemeID, themes); err != nil {
		return err
	}
	return validateAutoThemeEndpoint(darkThemeID, themes)
}

func validateAutoThemeEndpoint(themeID string, themes map[string]common.Theme) error {
	themeID = strings.TrimSpace(themeID)
	if themeID == "" {
		return fmt.Errorf("auto theme endpoint is empty")
	}
	theme, ok := themes[themeID]
	if !ok {
		return fmt.Errorf("theme %q is not installed", themeID)
	}
	if theme.IsAutoAppearance {
		return fmt.Errorf("auto themes cannot be used as light or dark variants")
	}
	return nil
}

// composeUserAutoTheme builds a persistable Auto document from a system template.
func composeUserAutoTheme(id, name string, template common.Theme, lightThemeID, darkThemeID string) common.Theme {
	theme := template
	theme.ThemeId = id
	theme.ThemeName = strings.TrimSpace(name)
	theme.IsSystem = false
	theme.IsInstalled = true
	theme.IsAutoAppearance = true
	theme.LightThemeId = lightThemeID
	theme.DarkThemeId = darkThemeID
	if strings.TrimSpace(theme.ThemeAuthor) == "" {
		theme.ThemeAuthor = "Wox Launcher"
	}
	if strings.TrimSpace(theme.ThemeUrl) == "" {
		theme.ThemeUrl = "https://github.com/Wox-launcher/Wox"
	}
	if strings.TrimSpace(theme.Version) == "" {
		theme.Version = "1.0.0"
	}
	if theme.SchemaVersion == 0 {
		theme.SchemaVersion = 2
	}
	theme.Windows = nil
	theme.MacOS = nil
	theme.Linux = nil
	return theme
}

func resetAutoThemeEndpoints(ctx context.Context, removedThemeID string) error {
	for _, theme := range GetUIManager().GetAllThemes(ctx) {
		if !theme.IsAutoAppearance || GetUIManager().IsSystemTheme(theme.ThemeId) {
			continue
		}
		stored := GetUIManager().GetThemeById(theme.ThemeId)
		lightID, darkID, changed := replaceRemovedAutoEndpoints(removedThemeID, stored.LightThemeId, stored.DarkThemeId)
		if !changed {
			continue
		}
		stored.LightThemeId = lightID
		stored.DarkThemeId = darkID
		if err := GetStoreManager().PersistInstalled(ctx, stored); err != nil {
			return fmt.Errorf("update auto theme %q: %w", stored.ThemeId, err)
		}
	}
	return nil
}

func replaceRemovedAutoEndpoints(removedID, lightID, darkID string) (string, string, bool) {
	changed := false
	if lightID == removedID {
		lightID = setting.DefaultLightThemeId
		changed = true
	}
	if darkID == removedID {
		darkID = setting.DefaultDarkThemeId
		changed = true
	}
	return lightID, darkID, changed
}
