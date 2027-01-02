package system

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"wox/common"
	"wox/common/icons"
	"wox/i18n"
	"wox/network"
	"wox/plugin"
	"wox/setting"
	"wox/ui"
	"wox/updater"
	"wox/util"
	"wox/util/clipboard"
	"wox/util/diagnostic"
	"wox/util/shell"

	"github.com/google/uuid"
	"github.com/samber/lo"
)

var themeIcon = icons.Get(icons.PluginTheme)

func init() {
	plugin.AllSystemPlugin = append(plugin.AllSystemPlugin, &ThemePlugin{})
}

type ThemePlugin struct {
	api plugin.API
}

func (c *ThemePlugin) GetMetadata() plugin.Metadata {
	return plugin.Metadata{
		Id:            common.ThemePluginID,
		Name:          "i18n:plugin_theme_plugin_name",
		Author:        "Wox Launcher",
		Website:       plugin.SystemPluginGuideBaseURL + "/guide/plugins/system/theme.html",
		Version:       "1.0.0",
		MinWoxVersion: "2.0.0",
		Runtime:       "Go",
		Description:   "i18n:plugin_theme_plugin_description",
		Icon:          themeIcon.String(),
		Entry:         "",
		TriggerKeywords: []string{
			"theme",
		},
		Commands: []plugin.MetadataCommand{
			{
				Command:     "create",
				Description: "i18n:plugin_theme_command_create",
			},
			{
				Command:     "restore",
				Description: "i18n:plugin_theme_restore_command_description",
			},
		},
		SupportedOS: []string{
			"Windows",
			"Macos",
			"Linux",
		},
	}
}

func (c *ThemePlugin) Init(ctx context.Context, initParams plugin.InitParams) {
	c.api = initParams.API
}

func (c *ThemePlugin) Query(ctx context.Context, query plugin.Query) plugin.QueryResponse {
	if query.Command == "create" {
		return plugin.NewQueryResponse(c.createCommand(query))
	}
	if query.Command == "restore" {
		return plugin.NewQueryResponse(c.queryRestore(ctx, query))
	}

	uiManager := plugin.GetPluginManager().GetUI()
	installedThemes := uiManager.GetAllThemes(ctx)
	var storeManifests []common.StoreThemeManifest
	online := !network.IsOffline()
	if online {
		storeManifests = ui.GetStoreManager().GetThemeManifests()
	}
	filter := newThemeQueryFilter(query.Refinements, online)
	var availableVersions map[string]string
	if filter.status == themeUpgradable {
		availableVersions = make(map[string]string, len(storeManifests))
		for _, manifest := range storeManifests {
			availableVersions[manifest.Id] = manifest.Version
		}
	}
	uninstallThemeText := i18n.GetI18nManager().TranslateWox(ctx, "plugin_theme_uninstall_theme")
	currentGroup := i18n.GetI18nManager().TranslateWox(ctx, "plugin_theme_group_current")
	systemGroup := i18n.GetI18nManager().TranslateWox(ctx, "plugin_theme_group_system")
	availableGroup := i18n.GetI18nManager().TranslateWox(ctx, "plugin_theme_group_available")
	storeGroup := i18n.GetI18nManager().TranslateWox(ctx, "plugin_theme_group_store")
	installThemeText := i18n.GetI18nManager().TranslateWox(ctx, "plugin_theme_install_theme")
	openThemeFolderText := i18n.GetI18nManager().TranslateWox(ctx, "plugin_theme_open_containing_folder")

	results := lo.FilterMap(installedThemes, func(theme common.Theme, _ int) (plugin.QueryResult, bool) {
		match := plugin.IsStringMatch(ctx, theme.GetName(ctx), query.Search) || plugin.IsStringMatch(ctx, theme.GetNameEnUs(), query.Search)
		if match && filter.matchesInstalled(theme, availableVersions[theme.ThemeId]) {
			result := installedThemeResult(ctx, uiManager, theme, installedThemes)
			if !theme.IsSystem {
				themeID := theme.ThemeId
				themePath := filepath.Join(util.GetLocation().GetThemeDirectory(), fmt.Sprintf("%s.json", theme.ThemeId))
				packageManifest := filepath.Join(util.GetLocation().GetThemeDirectory(), theme.ThemeId, "theme.json")
				if util.IsFileExists(packageManifest) {
					themePath = packageManifest
				}
				result.Actions = append(result.Actions, plugin.QueryResultAction{
					Name: openThemeFolderText,
					Icon: icons.Get(icons.ActionOpenContainingFolder),
					Action: func(ctx context.Context, actionContext plugin.ActionContext) {
						if err := shell.OpenFileInFolder(themePath); err != nil {
							c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to open theme folder %s: %s", diagnostic.PathKind(themePath), diagnostic.ErrorKind(err)))
						}
					},
				})
				result.Actions = append(result.Actions, plugin.QueryResultAction{
					Name:                   uninstallThemeText,
					Icon:                   icons.Get(icons.ActionDelete),
					PreventHideAfterAction: true,
					Action: func(ctx context.Context, actionContext plugin.ActionContext) {
						if !c.api.Confirm(ctx, plugin.ConfirmOption{
							Title:        "i18n:plugin_theme_uninstall_theme",
							Message:      theme.GetName(ctx),
							ConfirmLabel: "i18n:plugin_theme_uninstall_theme",
							Destructive:  true,
						}).Confirmed {
							return
						}
						if installed, ok := findInstalledTheme(uiManager.GetAllThemes(ctx), themeID); ok {
							uiManager.UninstallTheme(ctx, installed)
						}
						c.api.ChangeQuery(ctx, common.PlainQuery{
							QueryType: plugin.QueryTypeInput,
							QueryText: fmt.Sprintf("%s ", query.TriggerKeyword),
						})
					},
				})
			}
			currentThemeId := setting.GetSettingManager().GetWoxSetting(ctx).ThemeId.Get()
			result.Group, result.GroupScore = installedThemeListGroup(currentThemeId == theme.ThemeId, theme.IsSystem, currentGroup, systemGroup, availableGroup)

			return result, true
		} else {
			return plugin.QueryResult{}, false
		}
	})

	// A filtered-out local theme must not reappear as an installable store result.
	installedIDs := lo.SliceToMap(installedThemes, func(t common.Theme) (string, bool) { return t.ThemeId, true })

	storeResults := lo.FilterMap(storeManifests, func(manifest common.StoreThemeManifest, _ int) (plugin.QueryResult, bool) {
		if installedIDs[manifest.Id] || !filter.matchesStore(manifest) {
			return plugin.QueryResult{}, false
		}

		match := plugin.IsStringMatch(ctx, manifest.GetName(ctx), query.Search) || plugin.IsStringMatch(ctx, manifest.GetNameEnUs(), query.Search)
		if !match {
			return plugin.QueryResult{}, false
		}
		icon := themeIcon
		if manifest.IconColors.HasColors() {
			icon = manifest.IconColors.SwatchImage()
		}
		return plugin.QueryResult{
			Title:       manifest.GetName(ctx),
			SubTitle:    manifest.GetDescription(ctx),
			Tails:       themeResultTails(manifest.ImageTheme, manifest.DynamicTheme, false),
			IdentityKey: manifest.Id,
			Icon:        icon,
			Group:       storeGroup,
			GroupScore:  0,
			Actions: []plugin.QueryResultAction{
				{
					Name:                   installThemeText,
					Icon:                   icons.Get(icons.ActionInstall),
					PreventHideAfterAction: true,
					Action: func(ctx context.Context, actionContext plugin.ActionContext) {
						if network.IsOffline() {
							c.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: "i18n:ui_offline_unavailable"})
							return
						}
						if err := ui.GetStoreManager().InstallManifest(ctx, manifest); err != nil {
							c.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: err.Error()})
						}
					},
				},
			},
		}, true
	})

	response := plugin.NewQueryResponse(append(results, storeResults...))
	response.Refinements = themeQueryRefinements(online)
	return response
}

// Match the Settings badge order and keep memory hints off the description line.
func themeResultTails(imageTheme, dynamicTheme, system bool) []plugin.QueryResultTail {
	var tails []plugin.QueryResultTail
	if imageTheme {
		tails = append(tails, plugin.QueryResultTail{
			Type:    plugin.QueryResultTailTypeImage,
			Image:   icons.Get(icons.ThemeImage),
			Tooltip: "i18n:ui_setting_theme_image_memory",
		})
	}
	if dynamicTheme {
		tails = append(tails, plugin.QueryResultTail{
			Type:    plugin.QueryResultTailTypeImage,
			Image:   icons.Get(icons.ThemeDynamic),
			Tooltip: "i18n:plugin_theme_dynamic_memory_hint",
		})
	}
	if system {
		tails = append(tails, plugin.QueryResultTail{
			Type:    plugin.QueryResultTailTypeImage,
			Image:   icons.Get(icons.PluginSystem),
			Tooltip: "i18n:ui_setting_theme_system_tooltip",
		})
	}
	return tails
}

// RestoreQueryResult rebuilds an installed theme result; uninstalled themes are skipped.
func (c *ThemePlugin) RestoreQueryResult(ctx context.Context, request plugin.RestoreQueryResultRequest) (*plugin.QueryResult, error) {
	themeID := strings.TrimSpace(request.Data["themeId"])
	if themeID == "" {
		themeID = strings.TrimSpace(request.IdentityKey)
	}
	if themeID == "" {
		return nil, fmt.Errorf("empty theme id in restore data")
	}

	uiManager := plugin.GetPluginManager().GetUI()
	installedThemes := uiManager.GetAllThemes(ctx)
	found, ok := findInstalledTheme(installedThemes, themeID)
	if !ok {
		return nil, fmt.Errorf("theme is no longer installed: %s", themeID)
	}

	result := installedThemeResult(ctx, uiManager, found, installedThemes)
	return &result, nil
}

// Search and history use the installed document, which can differ from the store version.
func installedThemeResult(ctx context.Context, uiManager common.UI, theme common.Theme, installedThemes []common.Theme) plugin.QueryResult {
	changeThemeText := i18n.GetI18nManager().TranslateWox(ctx, "plugin_theme_change_theme")
	return plugin.QueryResult{
		Title:       theme.GetName(ctx),
		SubTitle:    theme.GetDescription(ctx),
		Tails:       themeResultTails(theme.HasImageAssets(), theme.IsDynamic(), theme.IsSystem),
		Icon:        themeResultIcon(theme, installedThemes),
		IdentityKey: theme.ThemeId,
		Restore:     &plugin.QueryResultRestore{Data: common.ContextData{"themeId": theme.ThemeId}},
		Actions: []plugin.QueryResultAction{
			{
				Name:                   changeThemeText,
				Icon:                   icons.Get(icons.ActionCorrect),
				PreventHideAfterAction: true,
				Action:                 changeThemeByID(uiManager, theme.ThemeId),
			},
		},
	}
}

// findInstalledTheme returns the theme value for id so callers do not hold pointers into the catalog slice.
func findInstalledTheme(themes []common.Theme, id string) (common.Theme, bool) {
	for _, theme := range themes {
		if theme.ThemeId == id {
			return theme, true
		}
	}
	return common.Theme{}, false
}

// changeThemeByID resolves the theme when the action runs. Result actions live in the query and
// MRU caches, so capturing the whole Theme value (or the entire installed catalog) kept every
// listed theme resident long after the query finished.
func changeThemeByID(uiManager common.UI, themeID string) func(context.Context, plugin.ActionContext) {
	return func(ctx context.Context, _ plugin.ActionContext) {
		theme, ok := findInstalledTheme(uiManager.GetAllThemes(ctx), themeID)
		if !ok {
			util.GetLogger().Warn(ctx, fmt.Sprintf("theme is no longer installed: %s", themeID))
			return
		}
		uiManager.ChangeTheme(ctx, theme)
	}
}

func (c *ThemePlugin) queryRestore(ctx context.Context, query plugin.Query) []plugin.QueryResult {
	return []plugin.QueryResult{
		{
			Title: i18n.GetI18nManager().TranslateWox(ctx, "plugin_theme_restore_title"),
			Icon:  themeIcon,
			Actions: []plugin.QueryResultAction{
				{
					Name:                   i18n.GetI18nManager().TranslateWox(ctx, "plugin_theme_restore_action"),
					Icon:                   icons.Get(icons.ActionUpdate),
					PreventHideAfterAction: true,
					Action: func(ctx context.Context, actionContext plugin.ActionContext) {
						if !c.api.Confirm(ctx, plugin.ConfirmOption{
							Title:        "i18n:plugin_theme_restore_title",
							Message:      "i18n:plugin_theme_restore_warning",
							ConfirmLabel: "i18n:plugin_theme_restore_action",
							Destructive:  true,
						}).Confirmed {
							return
						}
						plugin.GetPluginManager().GetUI().RestoreTheme(ctx)
					},
				},
			},
		},
	}
}

// themeResultIcon reuses the Settings catalog swatch, including AUTO's split variants.
func themeResultIcon(theme common.Theme, catalog []common.Theme) common.WoxImage {
	if !theme.IsAutoAppearance {
		return common.NewWoxImageTheme(theme)
	}
	return common.NewWoxImageThemeAuto(
		themeSwatchVariant(catalog, theme.LightThemeId, true),
		themeSwatchVariant(catalog, theme.DarkThemeId, false),
	)
}

func themeSwatchVariant(catalog []common.Theme, id string, light bool) common.Theme {
	for _, theme := range catalog {
		if theme.ThemeId == id {
			return theme
		}
	}
	if light {
		return common.Theme{
			AppBackgroundColor:              "#F5F5F5",
			QueryBoxBackgroundColor:         "#E8E8E8",
			ResultItemActiveBackgroundColor: "#D8D8D8",
		}
	}
	return common.Theme{
		AppBackgroundColor:              "#2B2B2B",
		QueryBoxBackgroundColor:         "#3D3D3D",
		ResultItemActiveBackgroundColor: "#4A4A4A",
	}
}

// installedThemeListGroup places the active theme first, then remaining system
// themes, then user-installed themes. Higher GroupScore sorts a group higher.
func installedThemeListGroup(isCurrent, isSystem bool, currentGroup, systemGroup, availableGroup string) (string, int64) {
	if isCurrent {
		return currentGroup, 100
	}
	if isSystem {
		return systemGroup, 75
	}
	return availableGroup, 50
}

func (c *ThemePlugin) createCommand(query plugin.Query) []plugin.QueryResult {
	return []plugin.QueryResult{{
		Id:       uuid.NewString(),
		Title:    "i18n:plugin_theme_copy_ai_prompt",
		SubTitle: "i18n:plugin_theme_create_with_ai_description",
		Icon:     themeIcon,
		Actions: []plugin.QueryResultAction{{
			Name:      "i18n:plugin_theme_copy_ai_prompt",
			Icon:      icons.Get(icons.ActionCopy),
			IsDefault: true,
			Action: func(ctx context.Context, actionContext plugin.ActionContext) {
				prompt := buildThemeCreationPrompt(ctx, query.Search)
				if err := clipboard.WriteText(prompt); err != nil {
					util.GetLogger().Error(ctx, fmt.Sprintf("Failed to copy theme creation prompt: %s", diagnostic.ErrorKind(err)))
					c.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: "i18n:plugin_theme_copy_ai_prompt_failed"})
					return
				}
				c.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: "i18n:plugin_theme_ai_prompt_copied"})
			},
		}},
	}}
}

// buildThemeCreationPrompt translates the prompt template and attaches local Wox context.
func buildThemeCreationPrompt(ctx context.Context, idea string) string {
	i18nManager := i18n.GetI18nManager()
	basePrompt := i18nManager.TranslateWox(ctx, "plugin_theme_creation_prompt")
	ideaTemplate := i18nManager.TranslateWox(ctx, "plugin_theme_creation_prompt_idea")
	envHeader := i18nManager.TranslateWox(ctx, "plugin_theme_creation_prompt_env")

	woxDataDir := util.GetLocation().GetWoxDataDirectory()
	bundledSkillDir := ""
	if woxDataDir != "" {
		// Guard against uninitialized Location returning a relative "ai/skills" path.
		bundledSkillDir = filepath.Join(filepath.Clean(filepath.FromSlash(util.GetLocation().GetAISkillsDirectory())), "wox-theme-creator")
	}

	return formatThemeCreationPrompt(
		basePrompt,
		ideaTemplate,
		envHeader,
		idea,
		updater.CURRENT_VERSION,
		runtime.GOOS,
		runtime.GOARCH,
		woxDataDir,
		bundledSkillDir,
	)
}

// formatThemeCreationPrompt assembles the final prompt with an optional idea and environment details.
func formatThemeCreationPrompt(basePrompt, ideaTemplate, envHeader, idea, woxVersion, goos, goarch, woxDataDir, bundledSkillDir string) string {
	prompt := strings.TrimSpace(basePrompt)
	if trimmedIdea := strings.TrimSpace(idea); trimmedIdea != "" {
		prompt += "\n\n" + fmt.Sprintf(ideaTemplate, trimmedIdea)
	}

	osName := goos
	switch strings.ToLower(strings.TrimSpace(goos)) {
	case util.PlatformMacOS:
		osName = "macOS"
	case util.PlatformWindows:
		osName = "Windows"
	case util.PlatformLinux:
		osName = "Linux"
	}

	osLine := osName
	if trimmedArch := strings.TrimSpace(goarch); trimmedArch != "" {
		osLine = fmt.Sprintf("%s (%s)", osName, trimmedArch)
	}

	envLines := []string{
		fmt.Sprintf("- Wox version: %s", woxVersion),
		fmt.Sprintf("- OS: %s", osLine),
	}
	if trimmedDataDir := strings.TrimSpace(woxDataDir); trimmedDataDir != "" {
		envLines = append(envLines, fmt.Sprintf("- Wox data directory: %s", filepath.Clean(filepath.FromSlash(trimmedDataDir))))
	}
	if trimmedSkillDir := strings.TrimSpace(bundledSkillDir); trimmedSkillDir != "" {
		envLines = append(envLines, fmt.Sprintf("- Bundled skill fallback: %s", filepath.Clean(filepath.FromSlash(trimmedSkillDir))))
	}

	return prompt + "\n\n" + envHeader + "\n" + strings.Join(envLines, "\n")
}
