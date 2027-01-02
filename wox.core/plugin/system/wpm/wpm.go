package wpm

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
	"wox/common"
	"wox/common/icons"
	"wox/i18n"
	"wox/network"
	"wox/plugin"
	"wox/plugin/system"
	"wox/setting/definition"
	"wox/updater"
	"wox/util"
	"wox/util/clipboard"
	"wox/util/diagnostic"
	"wox/util/shell"

	"github.com/google/uuid"
	"github.com/samber/lo"
)

var wpmIcon = icons.Get(icons.PluginWPM)
var autoUpgradePluginsKey = "auto_upgrade_plugins"

const (
	wpmPluginID                            = "e2c5f005-6c73-43c8-bc53-ab04def265b2"
	wpmRecentlyInstalledContextKey         = "wpm_recently_installed"
	wpmInstallOutcomeContextKey            = "wpm_install_outcome"
	wpmStoreSortRefinementKey              = "wpm_store_sort"
	wpmStoreRuntimeRefinementKey           = "wpm_store_runtime"
	wpmStoreWidgetsRefinementKey           = "wpm_store_widgets"
	wpmStoreWidgetsRefinementEnabled       = "true"
	wpmInstallStatusRefinementKey          = "wpm_install_status"
	wpmInstallStatusRefinementAll          = "all"
	wpmInstallStatusRefinementInstalled    = "installed"
	wpmInstallStatusRefinementNotInstalled = "not_installed"
	wpmInstallStatusRefinementUpgradable   = "upgradable"
	wpmUpdateCompletedTailID               = "wpm:upgrade-completed"
)

type wpmStoreRuntimeFilter string

const (
	wpmStoreRuntimeRefinementAll    wpmStoreRuntimeFilter = "all"
	wpmStoreRuntimeRefinementWasm   wpmStoreRuntimeFilter = "wasm"
	wpmStoreRuntimeRefinementNodeJS wpmStoreRuntimeFilter = "nodejs"
	wpmStoreRuntimeRefinementPython wpmStoreRuntimeFilter = "python"
	wpmStoreRuntimeRefinementScript wpmStoreRuntimeFilter = "script"
)

func init() {
	plugin.AllSystemPlugin = append(plugin.AllSystemPlugin, &WPMPlugin{})
}

type WPMPlugin struct {
	api          plugin.API
	autoUpgrader *wpmAutoUpgrader
}

func (w *WPMPlugin) GetMetadata() plugin.Metadata {
	commandHint := &common.QueryHint{CommandSuggestions: true, Elements: []common.QueryElement{
		{Id: "operation", Kind: common.QueryElementArgument, Suggestions: []string{"create", "install", "uninstall", "update"}},
	}}
	return plugin.Metadata{
		Id:            wpmPluginID,
		Name:          "i18n:plugin_wpm_plugin_name",
		Author:        "Wox Launcher",
		Website:       plugin.SystemPluginGuideBaseURL + "/guide/plugins/system/wpm.html",
		Version:       "1.0.0",
		MinWoxVersion: "2.0.0",
		Runtime:       "Go",
		Description:   "i18n:plugin_wpm_plugin_description",
		Icon:          wpmIcon.String(),
		Entry:         "",
		TriggerKeywords: []string{
			"wpm",
			"store",
			"pm",
			"*",
		},
		DefaultQueryHint: commandHint,
		Features: []plugin.MetadataFeature{
			{
				Name: plugin.MetadataFeatureIgnoreAutoScore,
			},
			{
				Name: plugin.MetadataFeatureResultPreviewWidthRatio,
				Params: map[string]any{
					"WidthRatio": 0.35,
				},
			},
		},
		Commands: []plugin.MetadataCommand{
			{
				Command:     "install",
				Description: "i18n:plugin_wpm_command_install",
			},
			{
				Command:     "update",
				Description: "i18n:plugin_wpm_command_update",
			},
			{
				Command:     "uninstall",
				Description: "i18n:plugin_wpm_command_uninstall",
			},
			{
				Command:     "create",
				Description: "i18n:plugin_wpm_command_create",
			},
		},
		SupportedOS: []string{
			"Windows",
			"Macos",
			"Linux",
		},
		SettingDefinitions: definition.PluginSettingDefinitions{
			{
				Type: definition.PluginSettingDefinitionTypeCheckBox,
				Value: &definition.PluginSettingValueCheckBox{
					Key:          autoUpgradePluginsKey,
					Label:        "i18n:plugin_wpm_auto_upgrade_plugins",
					Tooltip:      "i18n:plugin_wpm_auto_upgrade_plugins_tooltip",
					DefaultValue: "false",
				},
			},
		},
	}
}

func (w *WPMPlugin) Init(ctx context.Context, initParams plugin.InitParams) {
	w.api = initParams.API
	if util.IsThirdPartyPluginsDisabled() {
		return
	}

	w.autoUpgrader = w.newAutoUpgrader()
	w.api.OnSettingChanged(ctx, func(callbackCtx context.Context, key string, value string) {
		if key == autoUpgradePluginsKey {
			if value == "true" {
				w.autoUpgrader.ResetAttempted()
				w.autoUpgrader.Trigger(callbackCtx, false)
			} else {
				w.autoUpgrader.CancelPending()
			}
		}
	})

	plugin.GetStoreManager().OnManifestsUpdated(func(callbackCtx context.Context) {
		w.autoUpgrader.Trigger(callbackCtx, true)
	})
	plugin.GetPluginManager().OnAllSessionsHidden(func(callbackCtx context.Context) {
		w.autoUpgrader.OnAllSessionsHidden(callbackCtx)
	})
	if w.api.GetSetting(ctx, autoUpgradePluginsKey) == "true" && len(plugin.GetStoreManager().Search(ctx, "")) > 0 {
		w.autoUpgrader.Trigger(ctx, true)
	}
}

func (w *WPMPlugin) Query(ctx context.Context, query plugin.Query) plugin.QueryResponse {
	if query.IsGlobalQuery() {
		return plugin.NewQueryResponse(w.globalQueryCommand(ctx, query))
	}

	if query.Command == "" {
		// Plugin-scoped queries do not receive fallback command suggestions from the UI.
		var results []plugin.QueryResult
		search := strings.ToLower(strings.TrimSpace(query.Search))
		for _, command := range w.GetMetadata().Commands {
			if !strings.Contains(command.Command, search) {
				continue
			}
			results = append(results, plugin.QueryResult{
				Title:       command.Command,
				SubTitle:    string(command.Description),
				IdentityKey: command.Command,
				Icon:        wpmIcon,
				Actions: []plugin.QueryResultAction{{
					Name:                   command.Command,
					Icon:                   icons.Get(icons.ActionOpen),
					IsDefault:              true,
					PreventHideAfterAction: true,
					Action: func(ctx context.Context, actionContext plugin.ActionContext) {
						w.api.ChangeQuery(ctx, common.PlainQuery{
							QueryType: plugin.QueryTypeInput,
							QueryText: fmt.Sprintf("%s %s ", query.TriggerKeyword, command.Command),
						})
					},
				}},
			})
		}
		return plugin.NewQueryResponse(results)
	}

	if query.Command == "create" {
		return plugin.NewQueryResponse(w.createCommand(query))
	}

	if query.Command == "install" {
		if network.IsOffline() {
			return plugin.NewQueryResponse(w.offlineStoreResult(ctx))
		}
		if outcome := query.ContextData[wpmInstallOutcomeContextKey]; outcome != "" {
			w.showUpgradeStatus(ctx, outcome, false)
		}
		manifests := plugin.GetStoreManager().Search(ctx, query.Search)
		installed := w.buildInstalledPluginLookup()
		response := plugin.NewQueryResponse(w.buildStorePluginResults(ctx, query, manifests, installed, selectedWPMInstallStatus(query)))
		response.Refinements = []plugin.QueryRefinement{
			w.buildInstallStatusRefinement(),
			wpmStoreSortRefinement(),
			wpmStoreRuntimeRefinement(),
			wpmStoreWidgetsRefinement(),
		}
		return response
	}

	if query.Command == "update" {
		if network.IsOffline() {
			return plugin.NewQueryResponse(w.offlineStoreResult(ctx))
		}
		response := w.updateCommand(ctx, query)
		response.Refinements = []plugin.QueryRefinement{wpmStoreSortRefinement()}
		return response
	}

	if query.Command == "uninstall" {
		results := w.uninstallCommand(ctx, query)
		if len(results) == 0 && strings.TrimSpace(query.Search) == "" {
			return plugin.QueryResponse{EmptyState: &plugin.QueryEmptyState{Title: "i18n:plugin_wpm_no_uninstallable_plugins"}}
		}
		return plugin.NewQueryResponse(results)
	}

	return plugin.QueryResponse{}
}

func (w *WPMPlugin) globalQueryCommand(ctx context.Context, query plugin.Query) []plugin.QueryResult {
	if network.IsOffline() || strings.TrimSpace(query.Search) == "" {
		return []plugin.QueryResult{}
	}

	// Feature addition: global query should be discovery-only. The explicit
	// "wpm install" command can show installed, upgradable, and uninstallable
	// rows, but global search stays focused on plugins the user does not have.
	installedById := w.buildInstalledPluginLookup()
	results := []plugin.QueryResult{}
	for _, pluginManifest := range w.searchStorePlugins(ctx, query.Search) {
		if _, installed := installedById[pluginManifest.Id]; installed {
			continue
		}

		results = append(results, w.buildGlobalStorePluginResult(ctx, pluginManifest))
	}

	return results
}

func (w *WPMPlugin) buildGlobalStorePluginResult(ctx context.Context, pluginManifest plugin.StorePluginManifest) plugin.QueryResult {
	pluginName := pluginManifest.GetName(ctx)

	// Feature addition: Enter from global query changes the launcher into the
	// explicit WPM install command instead of installing immediately. This keeps
	// the existing install preview and confirmation flow in one place.
	return plugin.QueryResult{
		Id:          uuid.NewString(),
		Title:       pluginName,
		SubTitle:    pluginManifest.GetDescription(ctx),
		Icon:        w.buildPluginDetailIcon(pluginManifest),
		IdentityKey: pluginManifest.Id,
		Tails:       []plugin.QueryResultTail{plugin.NewQueryResultTailText(i18n.GetI18nManager().TranslateWox(ctx, "plugin_wpm_plugin_store"))},
		Preview:     w.buildPluginDetailPreview(ctx, pluginManifest, false, false),
		Restore:     &plugin.QueryResultRestore{Data: common.ContextData{"pluginId": pluginManifest.Id}},
		Actions: []plugin.QueryResultAction{
			{
				Name:                   "i18n:plugin_wpm_view_install",
				Icon:                   icons.Get(icons.ActionOpen),
				IsDefault:              true,
				PreventHideAfterAction: true,
				Action: func(ctx context.Context, actionContext plugin.ActionContext) {
					w.api.ChangeQuery(ctx, common.PlainQuery{
						QueryType: plugin.QueryTypeInput,
						QueryText: fmt.Sprintf("wpm install %s", pluginName),
					})
				},
			},
		},
	}
}

func (w *WPMPlugin) buildInstallStatusRefinement() plugin.QueryRefinement {
	// Feature addition: WPM install can now narrow store results by install
	// state through the shared QueryRefinement channel. The default "All"
	// value preserves the old install search behavior until the user explicitly
	// chooses a status filter.
	return plugin.QueryRefinement{
		Id:           wpmInstallStatusRefinementKey,
		Title:        "i18n:plugin_wpm_refinement_status",
		Type:         plugin.QueryRefinementTypeSingleSelect,
		DefaultValue: []string{wpmInstallStatusRefinementAll},
		Hotkey:       wpmInstallStatusRefinementHotkey(),
		Persist:      false,
		Options: []plugin.QueryRefinementOption{
			{Value: wpmInstallStatusRefinementAll, Title: "i18n:plugin_wpm_refinement_status_all"},
			{Value: wpmInstallStatusRefinementInstalled, Title: "i18n:plugin_wpm_refinement_status_installed"},
			{Value: wpmInstallStatusRefinementNotInstalled, Title: "i18n:plugin_wpm_refinement_status_not_installed"},
			{Value: wpmInstallStatusRefinementUpgradable, Title: "i18n:plugin_wpm_refinement_status_upgradable"},
		},
	}
}

// wpmStoreSortRefinement exposes the same sort choices as the Settings store.
func wpmStoreSortRefinement() plugin.QueryRefinement {
	return plugin.QueryRefinement{
		Id:           wpmStoreSortRefinementKey,
		Title:        "i18n:ui_plugin_store_sort",
		Type:         plugin.QueryRefinementTypeSingleSelect,
		DefaultValue: []string{string(plugin.StorePluginSortDownloads)},
		Hotkey:       util.PrimaryHotkey("shift+s"),
		Options: []plugin.QueryRefinementOption{
			{Value: string(plugin.StorePluginSortDownloads), Title: "i18n:ui_plugin_store_sort_downloads"},
			{Value: string(plugin.StorePluginSortName), Title: "i18n:ui_plugin_store_sort_default"},
			{Value: string(plugin.StorePluginSortStars), Title: "i18n:ui_plugin_store_sort_stars"},
			{Value: string(plugin.StorePluginSortUpdated), Title: "i18n:ui_plugin_store_sort_updated"},
		},
	}
}

// wpmStoreRuntimeRefinement filters store results by plugin runtime.
func wpmStoreRuntimeRefinement() plugin.QueryRefinement {
	return plugin.QueryRefinement{
		Id:           wpmStoreRuntimeRefinementKey,
		Title:        "i18n:ui_plugin_runtime",
		Type:         plugin.QueryRefinementTypeSingleSelect,
		DefaultValue: []string{string(wpmStoreRuntimeRefinementAll)},
		Hotkey:       util.PrimaryHotkey("r"),
		Options: []plugin.QueryRefinementOption{
			{Value: string(wpmStoreRuntimeRefinementAll), Title: "i18n:ui_all"},
			{Value: string(wpmStoreRuntimeRefinementWasm), Title: "i18n:ui_runtime_name_wasm"},
			{Value: string(wpmStoreRuntimeRefinementNodeJS), Title: "i18n:ui_runtime_name_nodejs"},
			{Value: string(wpmStoreRuntimeRefinementPython), Title: "i18n:ui_runtime_name_python"},
			{Value: string(wpmStoreRuntimeRefinementScript), Title: "i18n:ui_runtime_name_script"},
		},
	}
}

// wpmStoreWidgetsRefinement filters store results to plugins that ship widgets.
// Title is omitted so RefinementsView renders a compact pill instead of repeating
// "Widgets | Widgets", and shift+w avoids the global PrimaryHotkey("w") close shortcut.
func wpmStoreWidgetsRefinement() plugin.QueryRefinement {
	return plugin.QueryRefinement{
		Id:     wpmStoreWidgetsRefinementKey,
		Type:   plugin.QueryRefinementTypeToggle,
		Hotkey: util.PrimaryHotkey("shift+w"),
		Options: []plugin.QueryRefinementOption{
			{Value: wpmStoreWidgetsRefinementEnabled, Title: "i18n:ui_plugin_filter_widgets"},
		},
	}
}

func wpmInstallStatusRefinementHotkey() string {
	return util.PrimaryHotkey("s")
}

func selectedWPMStoreRuntime(query plugin.Query) wpmStoreRuntimeFilter {
	switch wpmStoreRuntimeFilter(strings.ToLower(strings.TrimSpace(query.Refinements[wpmStoreRuntimeRefinementKey]))) {
	case wpmStoreRuntimeRefinementWasm:
		return wpmStoreRuntimeRefinementWasm
	case wpmStoreRuntimeRefinementNodeJS:
		return wpmStoreRuntimeRefinementNodeJS
	case wpmStoreRuntimeRefinementPython:
		return wpmStoreRuntimeRefinementPython
	case wpmStoreRuntimeRefinementScript:
		return wpmStoreRuntimeRefinementScript
	default:
		return wpmStoreRuntimeRefinementAll
	}
}

func wpmStoreRuntimeMatches(selected wpmStoreRuntimeFilter, runtime plugin.Runtime) bool {
	if selected == wpmStoreRuntimeRefinementAll {
		return true
	}
	normalized := plugin.ConvertToRuntime(string(runtime))
	switch selected {
	case wpmStoreRuntimeRefinementWasm:
		return normalized == plugin.PLUGIN_RUNTIME_WASM
	case wpmStoreRuntimeRefinementNodeJS:
		return normalized == plugin.PLUGIN_RUNTIME_NODEJS
	case wpmStoreRuntimeRefinementPython:
		return normalized == plugin.PLUGIN_RUNTIME_PYTHON
	case wpmStoreRuntimeRefinementScript:
		return normalized == plugin.PLUGIN_RUNTIME_SCRIPT
	default:
		return true
	}
}

func isWPMStoreWidgetsOnly(query plugin.Query) bool {
	return strings.EqualFold(strings.TrimSpace(query.Refinements[wpmStoreWidgetsRefinementKey]), wpmStoreWidgetsRefinementEnabled)
}

func selectedWPMInstallStatus(query plugin.Query) string {
	selectedStatus := query.Refinements[wpmInstallStatusRefinementKey]
	if selectedStatus == "" {
		return wpmInstallStatusRefinementAll
	}

	switch selectedStatus {
	case wpmInstallStatusRefinementInstalled, wpmInstallStatusRefinementNotInstalled, wpmInstallStatusRefinementUpgradable:
		return selectedStatus
	default:
		return wpmInstallStatusRefinementAll
	}
}

func wpmInstallStatusMatches(selectedStatus string, installed bool, upgradable bool) bool {
	switch selectedStatus {
	case wpmInstallStatusRefinementInstalled:
		return installed
	case wpmInstallStatusRefinementNotInstalled:
		return !installed
	case wpmInstallStatusRefinementUpgradable:
		return upgradable
	default:
		return true
	}
}

// searchStorePlugins keeps name order for global discovery and bulk upgrades.
func (w *WPMPlugin) searchStorePlugins(ctx context.Context, keyword string) []plugin.StorePluginManifest {
	pluginManifests := plugin.GetStoreManager().Search(ctx, keyword)
	sort.SliceStable(pluginManifests, func(i, j int) bool {
		return pluginManifests[i].GetName(ctx) < pluginManifests[j].GetName(ctx)
	})

	return pluginManifests
}

func (w *WPMPlugin) buildInstalledPluginLookup() map[string]*plugin.Instance {
	// Refactor support: install filtering and global discovery both need an
	// exact installed-state lookup. A map keeps the behavior consistent without
	// repeatedly scanning every installed plugin for each store row.
	installedById := map[string]*plugin.Instance{}
	for _, installedPlugin := range plugin.GetPluginManager().GetPluginInstances() {
		installedById[installedPlugin.Metadata.Id] = installedPlugin
	}

	return installedById
}

func (w *WPMPlugin) offlineStoreResult(_ context.Context) []plugin.QueryResult {
	return []plugin.QueryResult{{
		Title:    "i18n:ui_offline_title",
		SubTitle: "i18n:ui_offline_unavailable",
		Icon:     icons.Get(icons.StatusOffline),
		Actions: []plugin.QueryResultAction{{
			Name:      "i18n:ui_offline_open_settings",
			Icon:      icons.Get(icons.ActionSettings),
			IsDefault: true,
			Action: func(actionCtx context.Context, _ plugin.ActionContext) {
				if ui := plugin.GetPluginManager().GetUI(); ui != nil {
					ui.OpenSettingWindow(actionCtx, common.SettingWindowContext{Path: "/privacy"})
				}
			},
		}},
	}}
}

func (w *WPMPlugin) createCommand(query plugin.Query) []plugin.QueryResult {
	return []plugin.QueryResult{{
		Id:       uuid.NewString(),
		Title:    "i18n:plugin_wpm_copy_ai_prompt",
		SubTitle: "i18n:plugin_wpm_create_with_ai_description",
		Icon:     wpmIcon,
		Actions: []plugin.QueryResultAction{{
			Name:      "i18n:plugin_wpm_copy_ai_prompt",
			Icon:      icons.Get(icons.ActionCopy),
			IsDefault: true,
			Action: func(ctx context.Context, actionContext plugin.ActionContext) {
				prompt := buildPluginCreationPrompt(ctx, query.Search)
				if err := clipboard.WriteText(prompt); err != nil {
					util.GetLogger().Error(ctx, fmt.Sprintf("Failed to copy plugin creation prompt: %s", diagnostic.ErrorKind(err)))
					w.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: "i18n:plugin_wpm_copy_ai_prompt_failed"})
					return
				}
				w.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: "i18n:plugin_wpm_ai_prompt_copied"})
			},
		}},
	}}
}

// buildPluginCreationPrompt translates the prompt template and attaches local Wox context.
func buildPluginCreationPrompt(ctx context.Context, idea string) string {
	i18nManager := i18n.GetI18nManager()
	basePrompt := i18nManager.TranslateWox(ctx, "plugin_wpm_creation_prompt")
	ideaTemplate := i18nManager.TranslateWox(ctx, "plugin_wpm_creation_prompt_idea")
	envHeader := i18nManager.TranslateWox(ctx, "plugin_wpm_creation_prompt_env")

	woxDataDir := util.GetLocation().GetWoxDataDirectory()
	bundledSkillDir := ""
	if woxDataDir != "" {
		// Guard against uninitialized Location returning a relative "ai/skills" path.
		bundledSkillDir = filepath.Join(filepath.Clean(filepath.FromSlash(util.GetLocation().GetAISkillsDirectory())), "wox-plugin-creator")
	}

	return formatPluginCreationPrompt(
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

// formatPluginCreationPrompt assembles the final prompt with an optional idea and environment details.
func formatPluginCreationPrompt(basePrompt, ideaTemplate, envHeader, idea, woxVersion, goos, goarch, woxDataDir, bundledSkillDir string) string {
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

func (w *WPMPlugin) uninstallCommand(ctx context.Context, query plugin.Query) []plugin.QueryResult {
	var results []plugin.QueryResult
	plugins := plugin.GetPluginManager().GetPluginInstances()
	plugins = lo.Filter(plugins, func(pluginInstance *plugin.Instance, _ int) bool {
		return !pluginInstance.IsSystemPlugin
	})
	if query.Search != "" {
		plugins = lo.Filter(plugins, func(pluginInstance *plugin.Instance, _ int) bool {
			isNameMatch := plugin.IsStringMatch(ctx, pluginInstance.GetName(ctx), query.Search)
			isDescriptionMatch := plugin.IsStringMatch(ctx, pluginInstance.GetDescription(ctx), query.Search)
			isTriggerKeywordMatch := lo.SomeBy(pluginInstance.Metadata.TriggerKeywords, func(kw string) bool {
				return plugin.IsStringMatchNoPinYin(ctx, kw, query.Search)
			})
			return isNameMatch || isDescriptionMatch || isTriggerKeywordMatch
		})
	}

	results = lo.Map(plugins, func(pluginInstanceShadow *plugin.Instance, _ int) plugin.QueryResult {
		// action will be executed in another go routine, so we need to copy the variable
		pluginInstance := pluginInstanceShadow

		icon := common.ParseWoxImageOrDefault(pluginInstance.Metadata.Icon, wpmIcon)
		icon = common.ConvertRelativePathToAbsolutePath(ctx, icon, pluginInstance.PluginDirectory)

		return plugin.QueryResult{
			Id:          uuid.NewString(),
			Title:       pluginInstance.GetName(ctx),
			SubTitle:    pluginInstance.GetDescription(ctx),
			Icon:        icon,
			IdentityKey: pluginInstance.Metadata.Id,
			Restore:     &plugin.QueryResultRestore{Data: common.ContextData{"pluginId": pluginInstance.Metadata.Id}},
			Actions: []plugin.QueryResultAction{
				{
					Name:                   "i18n:plugin_wpm_uninstall",
					Icon:                   icons.Get(icons.ActionDelete),
					PreventHideAfterAction: true,
					Action: func(ctx context.Context, actionContext plugin.ActionContext) {
						pluginName := pluginInstance.GetName(ctx)
						if !w.confirmUninstall(ctx, pluginName) {
							return
						}
						w.showUpgradeStatus(ctx, fmt.Sprintf(
							w.api.GetTranslation(ctx, "i18n:plugin_installer_action_start"),
							w.api.GetTranslation(ctx, "i18n:plugin_installer_uninstall"),
							pluginName,
						), true)
						if err := plugin.GetStoreManager().UninstallWithProgress(ctx, pluginInstance, false, func(message string) {
							w.showUpgradeStatus(ctx, fmt.Sprintf("%s: %s", pluginName, message), true)
						}); err != nil {
							w.showUpgradeStatus(ctx, fmt.Sprintf(
								w.api.GetTranslation(ctx, "i18n:plugin_installer_action_failed"),
								w.api.GetTranslation(ctx, "i18n:plugin_installer_uninstall"),
								fmt.Sprintf("%s: %s", pluginName, err.Error()),
							), false)
						} else {
							w.api.RemoveResult(ctx, plugin.RemoveResultOption{ResultId: actionContext.ResultId})
							w.showUpgradeStatus(ctx, fmt.Sprintf(
								w.api.GetTranslation(ctx, "i18n:plugin_installer_action_success"),
								pluginName,
								w.api.GetTranslation(ctx, "i18n:plugin_installer_verb_uninstall_past"),
							), false)
						}
					},
				},
			},
		}
	})
	return results
}

// buildPluginDetailIcon returns the display icon for a store plugin manifest.
func (w *WPMPlugin) buildPluginDetailIcon(manifest plugin.StorePluginManifest) common.WoxImage {
	if manifest.IconEmoji != "" {
		return common.NewWoxImageEmoji(manifest.IconEmoji)
	}
	if manifest.IconUrl != "" {
		return common.NewWoxImageUrl(manifest.IconUrl)
	}
	return wpmIcon
}

// buildPluginDetailPreview constructs the preview for a store plugin result.
// isInstalled reflects whether the plugin is currently installed.
// isInstalling reflects whether an install/upgrade is currently in progress;
// the preview intentionally no longer serializes either state. The result tail
// and toolbar message already carry install progress, and repeating the same
// state inside plugin detail preview made the UI feel noisy.
func (w *WPMPlugin) buildPluginDetailPreview(ctx context.Context, manifest plugin.StorePluginManifest, isInstalled bool, isInstalling bool) plugin.WoxPreview {
	icon := w.buildPluginDetailIcon(manifest)
	pluginDetailData := map[string]interface{}{
		"Id":             manifest.Id,
		"Name":           manifest.GetName(ctx),
		"Description":    manifest.GetDescription(ctx),
		"Author":         manifest.Author,
		"Version":        manifest.Version,
		"Icon":           icon,
		"Website":        manifest.Website,
		"Runtime":        manifest.Runtime,
		"ScreenshotUrls": manifest.ScreenshotUrls,
		"StarCount":      manifest.StarCount,
		"DownloadCount":  manifest.DownloadCount,
		"HasWidgets":     len(manifest.WidgetDeclarations(ctx)) > 0,
	}
	pluginDetailJSON, _ := json.Marshal(pluginDetailData)
	return plugin.WoxPreview{
		PreviewType: plugin.WoxPreviewTypePluginDetail,
		PreviewData: string(pluginDetailJSON),
	}
}

// buildPostInstallActions returns the actions after an in-place upgrade.
// It always includes Uninstall and adds "Start Using" when
// the plugin has a non-wildcard trigger keyword.
func (w *WPMPlugin) buildPostInstallActions(ctx context.Context, pluginManifest plugin.StorePluginManifest) []plugin.QueryResultAction {
	newActions := []plugin.QueryResultAction{w.createUninstallAction(pluginManifest)}

	// Brief wait for plugin manager to register the newly-loaded plugin so its
	// trigger keywords are already available when we build the action list.
	time.Sleep(500 * time.Millisecond)
	instances := plugin.GetPluginManager().GetPluginInstances()
	if len(instances) > 0 {
		if inst, ok := lo.Find(instances, func(it *plugin.Instance) bool { return it.Metadata.Id == pluginManifest.Id }); ok {
			if kw := inst.PrimaryTriggerKeyword(); kw != "" {
				newActions = append(newActions, w.startUsingAction(kw))
			}
		}
	}
	return newActions
}

// startUsingAction opens the plugin with its effective trigger keyword.
func (w *WPMPlugin) startUsingAction(keyword string) plugin.QueryResultAction {
	return plugin.QueryResultAction{
		Name:                   "i18n:plugin_wpm_start_using",
		Icon:                   icons.Get(icons.ActionOpen),
		PreventHideAfterAction: true,
		IsDefault:              true,
		Action: func(ctx context.Context, actionContext plugin.ActionContext) {
			w.api.ChangeQuery(ctx, common.PlainQuery{QueryType: plugin.QueryTypeInput, QueryText: keyword + " "})
		},
	}
}

// createInstallAction creates an install action with immediate UI lock:
// as soon as the user presses Enter the install action is removed and the
// preview shows "Installing..." so they cannot trigger a second install while
// one is already in flight. On failure the install action is restored.
func (w *WPMPlugin) createInstallAction(pluginManifest plugin.StorePluginManifest) plugin.QueryResultAction {
	return plugin.QueryResultAction{
		Name:                   "i18n:plugin_wpm_install",
		Icon:                   icons.Get(icons.ActionInstall),
		PreventHideAfterAction: true,
		Action: func(ctx context.Context, actionContext plugin.ActionContext) {
			// Lock the UI immediately (before spawning the goroutine) so the user
			// cannot press Enter again while the install is running.
			if updatable := w.api.GetUpdatableResult(ctx, actionContext.ResultId); updatable != nil {
				emptyActions := []plugin.QueryResultAction{}
				updatable.Actions = &emptyActions
				installingPreview := w.buildPluginDetailPreview(ctx, pluginManifest, false, true)
				updatable.Preview = &installingPreview
				w.api.UpdateResult(ctx, *updatable)
			}

			util.Go(ctx, "install plugin", func() {
				pluginName := pluginManifest.GetName(ctx)
				w.showUpgradeStatus(ctx, fmt.Sprintf(
					w.api.GetTranslation(ctx, "i18n:plugin_installer_action_start"),
					w.api.GetTranslation(ctx, "i18n:plugin_installer_install"),
					pluginName,
				), true)

				installErr := plugin.GetStoreManager().InstallWithProgress(ctx, pluginManifest, func(message string) {
					w.showUpgradeStatus(ctx, fmt.Sprintf("%s: %s", pluginName, message), true)
				})

				if installErr != nil {
					// Restore the install action so the user can retry after a failure.
					if updatable := w.api.GetUpdatableResult(ctx, actionContext.ResultId); updatable != nil {
						restoredActions := []plugin.QueryResultAction{w.createInstallAction(pluginManifest)}
						updatable.Actions = &restoredActions
						restoredPreview := w.buildPluginDetailPreview(ctx, pluginManifest, false, false)
						updatable.Preview = &restoredPreview
						w.api.UpdateResult(ctx, *updatable)
					}
					w.showUpgradeStatus(ctx, fmt.Sprintf(
						w.api.GetTranslation(ctx, "i18n:plugin_installer_action_failed"),
						w.api.GetTranslation(ctx, "i18n:plugin_installer_install"),
						system.FormatStorePluginInstallError(ctx, w.api, pluginManifest, installErr),
					), false)
					return
				}

				outcome := fmt.Sprintf(
					w.api.GetTranslation(ctx, "i18n:plugin_installer_action_success"),
					pluginName,
					w.api.GetTranslation(ctx, "i18n:plugin_installer_verb_install_past"),
				)
				w.refreshInstallResults(ctx, actionContext.ResultId, outcome, pluginManifest.Id)
			})
		},
	}
}

// showUpgradeStatus keeps installation progress and its outcome in the active WPM toolbar.
func (w *WPMPlugin) showUpgradeStatus(ctx context.Context, message string, inProgress bool) {
	system.ShowPluginInstallStatus(ctx, w.api, message, inProgress)
}

// createUpgradeAction creates an upgrade action with the same UI-lock pattern
// as createInstallAction: the action is immediately removed when triggered to
// prevent double-upgrades, and restored if the upgrade fails.
func (w *WPMPlugin) createUpgradeAction(pluginManifest plugin.StorePluginManifest, showPreview bool) plugin.QueryResultAction {
	return plugin.QueryResultAction{
		Name:                   "i18n:plugin_wpm_upgrade",
		Icon:                   icons.Get(icons.ActionUpdate),
		PreventHideAfterAction: true,
		Action: func(ctx context.Context, actionContext plugin.ActionContext) {
			// Lock the UI immediately so the user cannot press Enter again
			// while the upgrade is running.
			if updatable := w.api.GetUpdatableResult(ctx, actionContext.ResultId); updatable != nil {
				emptyActions := []plugin.QueryResultAction{}
				updatable.Actions = &emptyActions
				if showPreview {
					installingPreview := w.buildPluginDetailPreview(ctx, pluginManifest, true, true)
					updatable.Preview = &installingPreview
				}
				w.api.UpdateResult(ctx, *updatable)
			}

			util.Go(ctx, "upgrade plugin", func() {
				pluginName := pluginManifest.GetName(ctx)
				w.showUpgradeStatus(ctx, fmt.Sprintf(
					w.api.GetTranslation(ctx, "i18n:plugin_installer_action_start"),
					w.api.GetTranslation(ctx, "i18n:plugin_installer_upgrade"),
					pluginName,
				), true)

				installErr := plugin.GetStoreManager().InstallWithProgress(ctx, pluginManifest, func(message string) {
					w.showUpgradeStatus(ctx, fmt.Sprintf("%s: %s", pluginName, message), true)
				})

				if installErr != nil {
					// Restore upgrade + uninstall actions so the user can retry.
					if updatable := w.api.GetUpdatableResult(ctx, actionContext.ResultId); updatable != nil {
						restoredActions := []plugin.QueryResultAction{w.createUpgradeAction(pluginManifest, showPreview)}
						if showPreview {
							restoredActions = append(restoredActions, w.createUninstallAction(pluginManifest))
							restoredPreview := w.buildPluginDetailPreview(ctx, pluginManifest, true, false)
							updatable.Preview = &restoredPreview
						}
						updatable.Actions = &restoredActions
						w.api.UpdateResult(ctx, *updatable)
					}
					w.showUpgradeStatus(ctx, fmt.Sprintf(
						w.api.GetTranslation(ctx, "i18n:plugin_installer_action_failed"),
						w.api.GetTranslation(ctx, "i18n:plugin_installer_upgrade"),
						system.FormatStorePluginInstallError(ctx, w.api, pluginManifest, installErr),
					), false)
					return
				}

				// Update tails, preview, and actions to the installed state.
				if !showPreview {
					w.markUpdateResultCompleted(ctx, actionContext.ResultId)
				} else if updatable := w.api.GetUpdatableResult(ctx, actionContext.ResultId); updatable != nil {
					newTails := []plugin.QueryResultTail{{Type: plugin.QueryResultTailTypeImage, Image: icons.Get(icons.StatusInstalled)}}
					updatable.Tails = &newTails
					successPreview := w.buildPluginDetailPreview(ctx, pluginManifest, true, false)
					updatable.Preview = &successPreview
					newActions := w.buildPostInstallActions(ctx, pluginManifest)
					updatable.Actions = &newActions
					w.api.UpdateResult(ctx, *updatable)
				}

				w.showUpgradeStatus(ctx, fmt.Sprintf(
					w.api.GetTranslation(ctx, "i18n:plugin_installer_action_success"),
					pluginName,
					w.api.GetTranslation(ctx, "i18n:plugin_installer_verb_upgrade_past"),
				), false)
			})
		},
	}
}

// Both the uninstall command and catalog action remove the plugin's settings.
func (w *WPMPlugin) confirmUninstall(ctx context.Context, name string) bool {
	return w.api.Confirm(ctx, plugin.ConfirmOption{
		Title: "i18n:plugin_installer_uninstall", Message: name + "\n" + w.api.GetTranslation(ctx, "i18n:plugin_wpm_uninstall_warning"),
		ConfirmLabel: "i18n:plugin_wpm_uninstall", Destructive: true,
	}).Confirmed
}

// createUninstallAction refreshes the catalog after removing an installed plugin.
func (w *WPMPlugin) createUninstallAction(pluginManifest plugin.StorePluginManifest) plugin.QueryResultAction {
	return plugin.QueryResultAction{
		Name:                   "i18n:plugin_wpm_uninstall",
		Icon:                   icons.Get(icons.ActionDelete),
		PreventHideAfterAction: true,
		Action: func(ctx context.Context, actionContext plugin.ActionContext) {
			pluginName := pluginManifest.GetName(ctx)
			instances := plugin.GetPluginManager().GetPluginInstances()
			if inst, ok := lo.Find(instances, func(it *plugin.Instance) bool { return it.Metadata.Id == pluginManifest.Id }); ok {
				if !w.confirmUninstall(ctx, pluginName) {
					return
				}
				util.Go(ctx, "uninstall plugin", func() {
					w.showUpgradeStatus(ctx, fmt.Sprintf(
						w.api.GetTranslation(ctx, "i18n:plugin_installer_action_start"),
						w.api.GetTranslation(ctx, "i18n:plugin_installer_uninstall"),
						pluginName,
					), true)

					uninstallErr := plugin.GetStoreManager().UninstallWithProgress(ctx, inst, false, func(message string) {
						w.showUpgradeStatus(ctx, fmt.Sprintf("%s: %s", pluginName, message), true)
					})
					if uninstallErr != nil {
						w.showUpgradeStatus(ctx, fmt.Sprintf(
							w.api.GetTranslation(ctx, "i18n:plugin_installer_action_failed"),
							w.api.GetTranslation(ctx, "i18n:plugin_installer_uninstall"),
							fmt.Sprintf("%s(%s): %s", pluginName, pluginManifest.Version, uninstallErr.Error()),
						), false)
						return
					}

					outcome := fmt.Sprintf(
						w.api.GetTranslation(ctx, "i18n:plugin_installer_action_success"),
						pluginName,
						w.api.GetTranslation(ctx, "i18n:plugin_installer_verb_uninstall_past"),
					)
					w.refreshInstallResults(ctx, actionContext.ResultId, outcome, "")
				})
			}
		},
	}
}

// refreshInstallResults carries the outcome into the rebuilt groups because a
// pending toolbar owner change can discard a message queued for the old query.
func (w *WPMPlugin) refreshInstallResults(ctx context.Context, resultID, outcome, recentlyInstalledID string) {
	w.showUpgradeStatus(ctx, outcome, false)
	if ui := plugin.GetPluginManager().GetUI(); ui != nil {
		ui.RefreshQuery(ctx, common.RefreshQueryOptions{
			SelectedResultId: resultID,
			ExpectedQueryId:  util.GetContextQueryId(ctx),
			ContextData: common.ContextData{
				wpmInstallOutcomeContextKey:    outcome,
				wpmRecentlyInstalledContextKey: recentlyInstalledID,
			},
		})
	}
}

// buildStorePluginResults ranks the catalog rows and attaches actions for their install status.
func (w *WPMPlugin) buildStorePluginResults(ctx context.Context, query plugin.Query, pluginManifests []plugin.StorePluginManifest, installedById map[string]*plugin.Instance, selectedStatus string) []plugin.QueryResult {
	var results []plugin.QueryResult
	order := plugin.StorePluginSort(query.Refinements[wpmStoreSortRefinementKey])
	sort.SliceStable(pluginManifests, func(i, j int) bool {
		return order.Less(pluginManifests[i].SortKey(ctx), pluginManifests[j].SortKey(ctx))
	})

	selectedRuntime := selectedWPMStoreRuntime(query)
	widgetsOnly := isWPMStoreWidgetsOnly(query)

	for index, pluginManifest := range pluginManifests {
		installedPlugin, installedFlag := installedById[pluginManifest.Id]
		upgradeFlag := installedFlag && plugin.IsVersionUpgradable(installedPlugin.Metadata.Version, pluginManifest.Version)
		if !wpmInstallStatusMatches(selectedStatus, installedFlag, upgradeFlag) {
			continue
		}
		if !wpmStoreRuntimeMatches(selectedRuntime, pluginManifest.Runtime) {
			continue
		}
		if widgetsOnly && len(pluginManifest.WidgetDeclarations(ctx)) == 0 {
			continue
		}

		// build tails to indicate installation/upgrade status
		var tails []plugin.QueryResultTail
		if installedFlag {
			statusIcon := icons.StatusInstalled
			if upgradeFlag {
				statusIcon = icons.ActionUpgrade
			}
			tails = append(tails, plugin.QueryResultTail{Type: plugin.QueryResultTailTypeImage, Image: icons.Get(statusIcon)})
		} else if metric := order.MetricLabel(pluginManifest.SortKey(ctx)); metric != "" {
			tails = append(tails, plugin.NewQueryResultTailText(metric))
		}

		// decide actions based on install/upgrade status
		var actions []plugin.QueryResultAction
		if installedFlag {
			if upgradeFlag {
				// Upgrade is available: show Upgrade + Uninstall actions.
				actions = []plugin.QueryResultAction{
					w.createUpgradeAction(pluginManifest, true),
					w.createUninstallAction(pluginManifest),
				}
			} else {
				// installed and up-to-date: provide uninstall
				actions = []plugin.QueryResultAction{w.createUninstallAction(pluginManifest)}
				if query.ContextData[wpmRecentlyInstalledContextKey] == pluginManifest.Id {
					if kw := installedPlugin.PrimaryTriggerKeyword(); kw != "" {
						actions = append(actions, w.startUsingAction(kw))
					}
				}
			}
		} else {
			// not installed: show Install
			actions = []plugin.QueryResultAction{w.createInstallAction(pluginManifest)}
		}

		// Add common actions for all plugins
		if pluginManifest.Website != "" {
			actions = append(actions, plugin.QueryResultAction{
				Name: "i18n:plugin_wpm_visit_website",
				Icon: icons.Get(icons.ActionOpen),
				Action: func(ctx context.Context, actionContext plugin.ActionContext) {
					shell.Open(pluginManifest.Website)
				},
			})
		}

		if pluginManifest.DownloadUrl != "" {
			actions = append(actions, plugin.QueryResultAction{
				Name: "i18n:plugin_wpm_manual_download",
				Icon: icons.Get(icons.ActionInstall),
				Action: func(ctx context.Context, actionContext plugin.ActionContext) {
					shell.Open(pluginManifest.DownloadUrl)
				},
			})
		}

		icon := w.buildPluginDetailIcon(pluginManifest)
		pluginName := pluginManifest.GetName(ctx)
		pluginDescription := pluginManifest.GetDescription(ctx)

		// The launcher orders groups and rows by score, independently of their response order.
		result := plugin.QueryResult{
			Title:       pluginName,
			SubTitle:    pluginDescription,
			Icon:        icon,
			IdentityKey: pluginManifest.Id,
			Tails:       tails,
			Preview:     w.buildPluginDetailPreview(ctx, pluginManifest, installedFlag, false),
			Actions:     actions,
			Restore:     &plugin.QueryResultRestore{Data: common.ContextData{"pluginId": pluginManifest.Id}},
			Score:       int64(len(pluginManifests) - index),
		}
		if query.Command == "install" {
			// Stable IDs keep the selected plugin in view when an operation moves it to the other group.
			result.Id = "wpm:install:" + pluginManifest.Id
			result.Group = "i18n:plugin_wpm_refinement_status_installed"
			if !installedFlag {
				result.Group = "i18n:plugin_wpm_refinement_status_not_installed"
				result.GroupScore = 1
			}
		}
		results = append(results, result)
	}
	return results
}

// wpmUpgradeablePlugins selects store entries with a newer version than the installed plugin.
func wpmUpgradeablePlugins(manifests []plugin.StorePluginManifest, installed map[string]*plugin.Instance) []plugin.StorePluginManifest {
	var upgrades []plugin.StorePluginManifest
	for _, manifest := range manifests {
		if instance, ok := installed[manifest.Id]; ok && plugin.IsVersionUpgradable(instance.Metadata.Version, manifest.Version) {
			upgrades = append(upgrades, manifest)
		}
	}
	return upgrades
}

// appendUpdateCompletedTail appends the installed checkmark tail once, keeping existing tails intact.
func appendUpdateCompletedTail(existing *[]plugin.QueryResultTail) []plugin.QueryResultTail {
	completedIcon := icons.Get(icons.StatusInstalled)
	var tails []plugin.QueryResultTail
	if existing != nil {
		tails = append(tails, (*existing)...)
	}
	for _, tail := range tails {
		if tail.Id == wpmUpdateCompletedTailID || (tail.Type == plugin.QueryResultTailTypeImage && tail.Image == completedIcon) {
			return tails
		}
	}
	return append(tails, plugin.QueryResultTail{
		Id:    wpmUpdateCompletedTailID,
		Type:  plugin.QueryResultTailTypeImage,
		Image: completedIcon,
	})
}

// markUpdateResultCompleted appends the installed checkmark tail (preserving any existing
// old -> new version tail) and clears row actions so the finished row cannot be upgraded again.
func (w *WPMPlugin) markUpdateResultCompleted(ctx context.Context, resultID string) {
	if resultID == "" || w.api == nil {
		return
	}
	updatable := w.api.GetUpdatableResult(ctx, resultID)
	if updatable == nil {
		return
	}
	tails := appendUpdateCompletedTail(updatable.Tails)
	emptyActions := []plugin.QueryResultAction{}
	updatable.Tails = &tails
	updatable.Actions = &emptyActions
	w.api.UpdateResult(ctx, *updatable)
}

// lockResultActions clears a row's actions while an upgrade is in flight and returns the previous actions for retry.
func (w *WPMPlugin) lockResultActions(ctx context.Context, resultID string) []plugin.QueryResultAction {
	if resultID == "" || w.api == nil {
		return nil
	}
	updatable := w.api.GetUpdatableResult(ctx, resultID)
	if updatable == nil {
		return nil
	}
	var saved []plugin.QueryResultAction
	if updatable.Actions != nil {
		saved = append(saved, (*updatable.Actions)...)
	}
	empty := []plugin.QueryResultAction{}
	updatable.Actions = &empty
	w.api.UpdateResult(ctx, *updatable)
	return saved
}

// restoreResultActions restores previously saved actions on a row after a failed upgrade.
func (w *WPMPlugin) restoreResultActions(ctx context.Context, resultID string, actions []plugin.QueryResultAction) {
	if resultID == "" || w.api == nil || len(actions) == 0 {
		return
	}
	updatable := w.api.GetUpdatableResult(ctx, resultID)
	if updatable == nil {
		return
	}
	restored := append([]plugin.QueryResultAction(nil), actions...)
	updatable.Actions = &restored
	w.api.UpdateResult(ctx, *updatable)
}

// runUpgradeAll sequentially upgrades each plugin and marks its result row completed as soon as it finishes.
func (w *WPMPlugin) runUpgradeAll(
	ctx context.Context,
	allResultID string,
	retryActions []plugin.QueryResultAction,
	orderedUpgrades []plugin.StorePluginManifest,
	resultIDByPluginID map[string]string,
	installFn func(context.Context, plugin.StorePluginManifest, plugin.InstallProgressCallback) error,
	installedLookup func() map[string]*plugin.Instance,
) {
	var failures []string
	for _, manifest := range orderedUpgrades {
		resultID := resultIDByPluginID[manifest.Id]
		currentInstalled := installedLookup()
		instance, ok := currentInstalled[manifest.Id]
		if !ok || !plugin.IsVersionUpgradable(instance.Metadata.Version, manifest.Version) {
			if ok {
				w.markUpdateResultCompleted(ctx, resultID)
			}
			continue
		}

		pluginRetryActions := w.lockResultActions(ctx, resultID)
		name := manifest.GetName(ctx)
		w.showUpgradeStatus(ctx, fmt.Sprintf(w.api.GetTranslation(ctx, "i18n:plugin_installer_action_start"), w.api.GetTranslation(ctx, "i18n:plugin_installer_upgrade"), name), true)
		err := installFn(ctx, manifest, func(message string) {
			w.showUpgradeStatus(ctx, fmt.Sprintf("%s: %s", name, message), true)
		})
		if err != nil {
			w.restoreResultActions(ctx, resultID, pluginRetryActions)
			failures = append(failures, fmt.Sprintf(w.api.GetTranslation(ctx, "i18n:plugin_installer_action_failed"), w.api.GetTranslation(ctx, "i18n:plugin_installer_upgrade"), system.FormatStorePluginInstallError(ctx, w.api, manifest, err)))
			continue
		}
		w.markUpdateResultCompleted(ctx, resultID)
		w.showUpgradeStatus(ctx, fmt.Sprintf(w.api.GetTranslation(ctx, "i18n:plugin_installer_action_success"), name, w.api.GetTranslation(ctx, "i18n:plugin_installer_verb_upgrade_past")), false)
	}
	if len(failures) == 0 {
		w.markUpdateResultCompleted(ctx, allResultID)
		w.showUpgradeStatus(ctx, w.api.GetTranslation(ctx, "i18n:plugin_wpm_all_up_to_date"), false)
	} else {
		w.showUpgradeStatus(ctx, strings.Join(failures, "; "), false)
		w.restoreResultActions(ctx, allResultID, retryActions)
	}
}

// updateCommand lists upgradeable plugins and offers a sequential upgrade of all of them.
func (w *WPMPlugin) updateCommand(ctx context.Context, query plugin.Query) plugin.QueryResponse {
	installed := w.buildInstalledPluginLookup()
	catalog := w.searchStorePlugins(ctx, "")
	// A missing catalog cannot establish that installed third-party plugins are current.
	if len(catalog) == 0 {
		for _, instance := range installed {
			if !instance.IsSystemPlugin {
				return plugin.QueryResponse{EmptyState: &plugin.QueryEmptyState{Title: "i18n:plugin_wpm_updates_unavailable"}}
			}
		}
	}
	upgrades := wpmUpgradeablePlugins(catalog, installed)
	if len(upgrades) == 0 {
		if strings.TrimSpace(query.Search) != "" {
			return plugin.QueryResponse{}
		}
		return plugin.QueryResponse{EmptyState: &plugin.QueryEmptyState{Title: "i18n:plugin_wpm_all_up_to_date"}}
	}

	upgradeByID := make(map[string]plugin.StorePluginManifest, len(upgrades))
	for _, manifest := range upgrades {
		upgradeByID[manifest.Id] = manifest
	}

	manifests := plugin.GetStoreManager().Search(ctx, query.Search)
	results := w.buildStorePluginResults(ctx, query, manifests, installed, wpmInstallStatusRefinementUpgradable)
	if len(results) == 0 && strings.TrimSpace(query.Search) != "" {
		return plugin.QueryResponse{}
	}
	resultIDByPluginID := make(map[string]string, len(results))
	orderedUpgrades := make([]plugin.StorePluginManifest, 0, len(upgrades))
	seenUpgradeIDs := make(map[string]struct{}, len(upgrades))
	for i := range results {
		manifest, ok := upgradeByID[results[i].IdentityKey]
		if !ok {
			continue
		}
		results[i].Id = "wpm:update:" + manifest.Id
		resultIDByPluginID[manifest.Id] = results[i].Id
		results[i].Preview = plugin.WoxPreview{}
		results[i].Tails = []plugin.QueryResultTail{plugin.NewQueryResultTailText(fmt.Sprintf("%s → %s", installed[manifest.Id].Metadata.Version, manifest.Version))}
		results[i].Actions = []plugin.QueryResultAction{w.createUpgradeAction(manifest, false)}
		orderedUpgrades = append(orderedUpgrades, manifest)
		seenUpgradeIDs[manifest.Id] = struct{}{}
	}
	for _, manifest := range upgrades {
		if _, seen := seenUpgradeIDs[manifest.Id]; !seen {
			orderedUpgrades = append(orderedUpgrades, manifest)
		}
	}

	all := plugin.QueryResult{
		Id:    "wpm:update:all",
		Title: "i18n:plugin_wpm_upgrade_all", Icon: icons.Get(icons.ActionUpdate),
		IdentityKey: "wpm:upgrade-all", Score: 1000000,
		Actions: []plugin.QueryResultAction{{
			Name: "i18n:plugin_wpm_upgrade_all", Icon: icons.Get(icons.ActionUpdate), PreventHideAfterAction: true,
			Action: func(ctx context.Context, actionContext plugin.ActionContext) {
				retryActions := w.lockResultActions(ctx, actionContext.ResultId)
				util.Go(ctx, "upgrade all plugins", func() {
					w.runUpgradeAll(
						ctx,
						actionContext.ResultId,
						retryActions,
						orderedUpgrades,
						resultIDByPluginID,
						plugin.GetStoreManager().InstallWithProgress,
						w.buildInstalledPluginLookup,
					)
				})
			},
		}},
	}
	return plugin.NewQueryResponse(append([]plugin.QueryResult{all}, results...))
}

// RestoreQueryResult opens a still-available store or installed plugin from its id.
func (w *WPMPlugin) RestoreQueryResult(ctx context.Context, request plugin.RestoreQueryResultRequest) (*plugin.QueryResult, error) {
	pluginID := strings.TrimSpace(request.Data["pluginId"])
	if pluginID == "" {
		pluginID = strings.TrimSpace(request.IdentityKey)
	}
	if pluginID == "" {
		return nil, fmt.Errorf("empty plugin id in restore data")
	}
	if inst, ok := lo.Find(plugin.GetPluginManager().GetPluginInstances(), func(item *plugin.Instance) bool {
		return item.Metadata.Id == pluginID
	}); ok {
		icon := common.ParseWoxImageOrDefault(inst.Metadata.Icon, wpmIcon)
		icon = common.ConvertRelativePathToAbsolutePath(ctx, icon, inst.PluginDirectory)
		result := plugin.QueryResult{
			Title:       inst.GetName(ctx),
			SubTitle:    inst.GetDescription(ctx),
			Icon:        icon,
			IdentityKey: inst.Metadata.Id,
			Restore:     &plugin.QueryResultRestore{Data: common.ContextData{"pluginId": inst.Metadata.Id}},
			Actions: []plugin.QueryResultAction{
				{
					Name:                   "i18n:plugin_wpm_start_using",
					Icon:                   icons.Get(icons.ActionOpen),
					PreventHideAfterAction: true,
					Action: func(ctx context.Context, actionContext plugin.ActionContext) {
						if keyword := inst.PrimaryTriggerKeyword(); keyword != "" {
							w.api.ChangeQuery(ctx, common.PlainQuery{QueryType: plugin.QueryTypeInput, QueryText: keyword + " "})
						}
					},
				},
			},
		}
		return &result, nil
	}
	for _, manifest := range w.searchStorePlugins(ctx, "") {
		if manifest.Id != pluginID {
			continue
		}
		result := w.buildGlobalStorePluginResult(ctx, manifest)
		return &result, nil
	}
	return nil, fmt.Errorf("plugin is no longer installed or in the store: %s", pluginID)
}
