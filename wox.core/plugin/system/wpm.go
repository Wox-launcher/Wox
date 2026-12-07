package system

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"wox/common"
	"wox/common/icons"
	"wox/i18n"
	"wox/plugin"
	"wox/setting/definition"
	"wox/setting/validator"
	"wox/util"
	"wox/util/clipboard"
	"wox/util/diagnostic"
	"wox/util/shell"
	"wox/util/trash"

	"github.com/fsnotify/fsnotify"
	"github.com/google/uuid"
	"github.com/samber/lo"
)

var wpmIcon = icons.Get(icons.PluginWPM)
var localPluginDirectoriesKey = "local_plugin_directories"
var autoUpgradePluginsKey = "auto_upgrade_plugins"

const (
	wpmPluginID                            = "e2c5f005-6c73-43c8-bc53-ab04def265b2"
	wpmRecentlyInstalledContextKey         = "wpm_recently_installed"
	wpmInstallOutcomeContextKey            = "wpm_install_outcome"
	wpmStoreSortRefinementKey              = "wpm_store_sort"
	wpmInstallStatusRefinementKey          = "wpm_install_status"
	wpmInstallStatusRefinementAll          = "all"
	wpmInstallStatusRefinementInstalled    = "installed"
	wpmInstallStatusRefinementNotInstalled = "not_installed"
	wpmInstallStatusRefinementUpgradable   = "upgradable"
)

// LocalPlugin is the persisted settings-table row for local plugin directories.
// The JSON key must stay "path" so the table column can read it; encoding/json
// would otherwise write "Path" and the plugin manager would show blank cells.
type LocalPlugin struct {
	Path string `json:"path"`
}

func init() {
	plugin.AllSystemPlugin = append(plugin.AllSystemPlugin, &WPMPlugin{
		reloadPluginTimers: util.NewHashMap[string, *time.Timer](),
	})
}

type WPMPlugin struct {
	api                    plugin.API
	localPluginDirectories []string
	localPlugins           []localPlugin
	reloadPluginTimers     *util.HashMap[string, *time.Timer]
	autoUpgrader           *wpmAutoUpgrader
}

type localPlugin struct {
	metadata plugin.Metadata
	watcher  *util.DirectoryWatch
}

func (w *WPMPlugin) getLocalPluginName(ctx context.Context, metadata plugin.Metadata) string {
	return metadata.GetName(ctx)
}

func (w *WPMPlugin) getLocalPluginDescription(ctx context.Context, metadata plugin.Metadata) string {
	return metadata.GetDescription(ctx)
}

func (w *WPMPlugin) GetMetadata() plugin.Metadata {
	// Keep developer commands callable without advertising them in the query hint.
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
		TriggerQueryHints: map[string]*common.QueryHint{"wpm": commandHint, "store": commandHint, "pm": commandHint},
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
			{
				Name: plugin.MetadataFeatureMRU,
				Params: map[string]any{
					"HashBy": "identityKey",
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
			{
				Command:     "dev.list",
				Description: "i18n:plugin_wpm_command_dev_list",
			},
			{
				Command:     "dev.add",
				Description: "i18n:plugin_wpm_command_dev_add",
			},
			{
				Command:     "dev.remove",
				Description: "i18n:plugin_wpm_command_dev_remove",
			},
			{
				Command:     "dev.reload",
				Description: "i18n:plugin_wpm_command_dev_reload",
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
			{
				Type:               definition.PluginSettingDefinitionTypeTable,
				IsPlatformSpecific: true,
				Value: &definition.PluginSettingValueTable{
					Key:     localPluginDirectoriesKey,
					Title:   "i18n:plugin_wpm_local_plugin_directories",
					Tooltip: "i18n:plugin_wpm_local_plugin_directories_tooltip",
					Columns: []definition.PluginSettingValueTableColumn{
						{
							Key:   "path",
							Label: "i18n:plugin_wpm_path",
							Type:  definition.PluginSettingValueTableColumnTypeDirPath,
							Validators: []validator.PluginSettingValidator{
								{
									Type:  validator.PluginSettingValidatorTypeNotEmpty,
									Value: &validator.PluginSettingValidatorNotEmpty{},
								},
							},
						},
					},
				},
			},
		},
	}
}

func (w *WPMPlugin) Init(ctx context.Context, initParams plugin.InitParams) {
	w.api = initParams.API
	w.api.OnMRURestore(ctx, w.handleMRURestore)
	if util.IsThirdPartyPluginsDisabled() {
		return
	}

	w.reloadAllDevPlugins(ctx)
	w.autoUpgrader = w.newAutoUpgrader()
	w.api.OnSettingChanged(ctx, func(callbackCtx context.Context, key string, value string) {
		switch key {
		case localPluginDirectoriesKey:
			w.applyLocalPluginDirectories(callbackCtx, value)
		case autoUpgradePluginsKey:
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

	util.Go(ctx, "reload dev plugins in dist", func() {
		// must delay reload, because host env is not ready when system plugin init
		time.Sleep(time.Second * 5)

		newCtx := util.NewTraceContext()
		for _, lp := range w.localPlugins {
			w.reloadLocalDistPlugin(newCtx, lp.metadata, "reload after startup")
		}
	})
}

func (w *WPMPlugin) reloadAllDevPlugins(ctx context.Context) {
	w.applyLocalPluginDirectories(ctx, w.api.GetSetting(ctx, localPluginDirectoriesKey))
}

// applyLocalPluginDirectories keeps the in-memory local plugin list aligned with
// the persisted settings table, including live edits that only write the setting.
func (w *WPMPlugin) applyLocalPluginDirectories(ctx context.Context, raw string) {
	localPluginDirs, err := parseLocalPluginDirectorySettings(raw)
	if err != nil {
		w.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("Failed to unmarshal local plugin directories: %s", diagnostic.ErrorKind(err)))
		return
	}

	var pluginDirs []string
	for _, pluginDir := range localPluginDirs {
		directory := strings.TrimSpace(pluginDir.Path)
		if directory == "" {
			continue
		}
		if _, statErr := os.Stat(directory); statErr != nil {
			w.api.Log(ctx, plugin.LogLevelWarning, fmt.Sprintf("Failed to stat local plugin directory, remove it: %s", diagnostic.ErrorKind(statErr)))
			os.RemoveAll(directory)
			continue
		}
		if !containsLocalPluginDirectory(pluginDirs, directory) {
			pluginDirs = append(pluginDirs, directory)
		}
	}

	for _, lp := range append([]localPlugin(nil), w.localPlugins...) {
		if !containsLocalPluginDirectory(pluginDirs, lp.metadata.Directory) {
			w.unloadLocalPluginByDirectory(ctx, lp.metadata.Directory)
		}
	}

	w.localPluginDirectories = pluginDirs
	for _, directory := range pluginDirs {
		if !w.hasLocalPluginDirectory(directory) {
			w.loadDevPlugin(ctx, directory)
		}
	}
}

// parseLocalPluginDirectorySettings reads the settings-table JSON, including
// legacy rows that used a capital Path key from Go's default field name.
func parseLocalPluginDirectorySettings(raw string) ([]LocalPlugin, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return nil, nil
	}

	var localPluginDirs []LocalPlugin
	if err := json.Unmarshal([]byte(raw), &localPluginDirs); err != nil {
		return nil, err
	}
	return localPluginDirs, nil
}

func containsLocalPluginDirectory(directories []string, candidate string) bool {
	for _, directory := range directories {
		if sameLocalPluginDirectory(directory, candidate) {
			return true
		}
	}
	return false
}

// sameLocalPluginDirectory compares local plugin directories after cleaning,
// and ignores case on Windows so picker paths and saved rows stay aligned.
func sameLocalPluginDirectory(left string, right string) bool {
	left = filepath.Clean(strings.TrimSpace(left))
	right = filepath.Clean(strings.TrimSpace(right))
	if left == right {
		return true
	}
	if util.IsWindows() {
		return strings.EqualFold(left, right)
	}
	return false
}

func (w *WPMPlugin) loadDevPlugin(ctx context.Context, pluginDirectory string) {
	if util.IsThirdPartyPluginsDisabled() {
		return
	}
	w.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("start to load dev plugin: %s", diagnostic.PathKind(pluginDirectory)))

	metadata, err := w.parseMetadata(ctx, pluginDirectory)
	if err != nil {
		w.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to parse local plugin metadata: %s", diagnostic.ErrorKind(err)))
		return
	}

	lp := localPlugin{
		metadata: metadata,
	}

	// check if plugin is already loaded
	existingLocalPlugin, exist := lo.Find(w.localPlugins, func(lp localPlugin) bool {
		return lp.metadata.Id == metadata.Id
	})
	if exist {
		w.api.Log(ctx, plugin.LogLevelInfo, "plugin already loaded, unload first")
		w.closeLocalPluginResources(ctx, existingLocalPlugin)
		w.localPlugins = lo.Filter(w.localPlugins, func(lp localPlugin, _ int) bool {
			return lp.metadata.Id != metadata.Id
		})
	}

	// watch dist directory changes and auto reload plugin
	distDirectory := path.Join(pluginDirectory, "dist")
	if _, statErr := os.Stat(distDirectory); statErr == nil {
		watcher, watchErr := util.WatchDirectoryChanges(ctx, distDirectory, func(e fsnotify.Event) {
			if e.Op != fsnotify.Chmod {
				// debounce reload plugin to avoid reload multiple times in a short time
				if t, ok := w.reloadPluginTimers.Load(metadata.Id); ok {
					t.Stop()
				}
				w.reloadPluginTimers.Store(metadata.Id, time.AfterFunc(time.Second*2, func() {
					w.reloadLocalDistPlugin(ctx, metadata, "dist directory changed")
				}))
			}
		})
		if watchErr != nil {
			w.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("Failed to watch dist directory: %s", diagnostic.ErrorKind(watchErr)))
		} else {
			w.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("Watching dist directoryKind: %s", diagnostic.PathKind(distDirectory)))
			lp.watcher = watcher
		}
	}

	w.localPlugins = append(w.localPlugins, lp)
}

func (w *WPMPlugin) parseMetadata(ctx context.Context, directory string) (plugin.Metadata, error) {
	// parse plugin.json in directory
	metadata, metadataErr := plugin.GetPluginManager().ParseMetadata(ctx, directory)
	if metadataErr != nil {
		return plugin.Metadata{}, fmt.Errorf("failed to parse plugin.json in %s: %s", directory, metadataErr.Error())
	}
	return metadata, nil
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
			// Developer commands remain callable but are hidden from command discovery.
			if strings.HasPrefix(command.Command, "dev.") || !strings.Contains(command.Command, search) {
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
		return plugin.NewQueryResponse(w.createCommand())
	}

	if query.Command == "install" {
		if outcome := query.ContextData[wpmInstallOutcomeContextKey]; outcome != "" {
			w.showUpgradeStatus(ctx, outcome, false)
		}
		manifests := plugin.GetStoreManager().Search(ctx, query.Search)
		installed := w.buildInstalledPluginLookup()
		response := plugin.NewQueryResponse(w.buildStorePluginResults(ctx, query, manifests, installed, selectedWPMInstallStatus(query)))
		response.Refinements = []plugin.QueryRefinement{w.buildInstallStatusRefinement(), wpmStoreSortRefinement()}
		return response
	}

	if query.Command == "update" {
		response := plugin.NewQueryResponse(w.updateCommand(ctx, query))
		response.Refinements = []plugin.QueryRefinement{wpmStoreSortRefinement()}
		return response
	}

	if query.Command == "uninstall" {
		return plugin.NewQueryResponse(w.uninstallCommand(ctx, query))
	}

	if query.Command == "dev.add" {
		return plugin.NewQueryResponse(w.addDevCommand(ctx, query))
	}

	if query.Command == "dev.remove" {
		return plugin.NewQueryResponse(w.removeDevCommand(ctx, query))
	}

	if query.Command == "dev.reload" {
		return plugin.NewQueryResponse(w.reloadDevCommand(ctx))
	}

	if query.Command == "dev.list" {
		return plugin.NewQueryResponse(w.listDevCommand(ctx))
	}

	return plugin.QueryResponse{}
}

func (w *WPMPlugin) globalQueryCommand(ctx context.Context, query plugin.Query) []plugin.QueryResult {
	if strings.TrimSpace(query.Search) == "" {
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
		Actions: attachWPMMRUContext([]plugin.QueryResultAction{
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
		}, pluginManifest.Id),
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

func wpmInstallStatusRefinementHotkey() string {
	return util.PrimaryHotkey("s")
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

func (w *WPMPlugin) createCommand() []plugin.QueryResult {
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
				prompt := i18n.GetI18nManager().TranslateWox(ctx, "plugin_wpm_creation_prompt")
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
			Actions: attachWPMMRUContext([]plugin.QueryResultAction{
				{
					Name:                   "i18n:plugin_wpm_uninstall",
					Icon:                   icons.Get(icons.ActionDelete),
					PreventHideAfterAction: true,
					Action: func(ctx context.Context, actionContext plugin.ActionContext) {
						pluginName := pluginInstance.GetName(ctx)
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
			}, pluginInstance.Metadata.Id),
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
						formatStorePluginInstallError(ctx, w.api, pluginManifest, installErr),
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
	showPluginInstallStatus(ctx, w.api, message, inProgress)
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
						formatStorePluginInstallError(ctx, w.api, pluginManifest, installErr),
					), false)
					return
				}

				// Update tails, preview, and actions to the installed state.
				if updatable := w.api.GetUpdatableResult(ctx, actionContext.ResultId); updatable != nil {
					if !showPreview {
						tails := []plugin.QueryResultTail{{Type: plugin.QueryResultTailTypeImage, Image: icons.Get(icons.StatusInstalled)}}
						updatable.Tails = &tails
						w.api.UpdateResult(ctx, *updatable)
					} else {
						newTails := []plugin.QueryResultTail{{Type: plugin.QueryResultTailTypeImage, Image: icons.Get(icons.StatusInstalled)}}
						updatable.Tails = &newTails
						successPreview := w.buildPluginDetailPreview(ctx, pluginManifest, true, false)
						updatable.Preview = &successPreview
						newActions := w.buildPostInstallActions(ctx, pluginManifest)
						updatable.Actions = &newActions
						w.api.UpdateResult(ctx, *updatable)
					}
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

	for index, pluginManifest := range pluginManifests {
		installedPlugin, installedFlag := installedById[pluginManifest.Id]
		upgradeFlag := installedFlag && plugin.IsVersionUpgradable(installedPlugin.Metadata.Version, pluginManifest.Version)
		if !wpmInstallStatusMatches(selectedStatus, installedFlag, upgradeFlag) {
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
			Actions:     attachWPMMRUContext(actions, pluginManifest.Id),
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

// updateCommand lists upgradeable plugins and offers a sequential upgrade of all of them.
func (w *WPMPlugin) updateCommand(ctx context.Context, query plugin.Query) []plugin.QueryResult {
	installed := w.buildInstalledPluginLookup()
	upgrades := wpmUpgradeablePlugins(w.searchStorePlugins(ctx, ""), installed)
	if len(upgrades) == 0 {
		return []plugin.QueryResult{{Title: "i18n:plugin_wpm_all_up_to_date", Icon: wpmIcon}}
	}

	manifests := plugin.GetStoreManager().Search(ctx, query.Search)
	results := w.buildStorePluginResults(ctx, query, manifests, installed, wpmInstallStatusRefinementUpgradable)
	for i := range results {
		for _, manifest := range upgrades {
			if results[i].IdentityKey == manifest.Id {
				results[i].Preview = plugin.WoxPreview{}
				results[i].Tails = []plugin.QueryResultTail{plugin.NewQueryResultTailText(fmt.Sprintf("%s → %s", installed[manifest.Id].Metadata.Version, manifest.Version))}
				results[i].Actions = attachWPMMRUContext([]plugin.QueryResultAction{w.createUpgradeAction(manifest, false)}, manifest.Id)
				break
			}
		}
	}
	all := plugin.QueryResult{
		Title: "i18n:plugin_wpm_upgrade_all", Icon: icons.Get(icons.ActionUpdate),
		IdentityKey: "wpm:upgrade-all", Score: 1000000,
		Actions: []plugin.QueryResultAction{{
			Name: "i18n:plugin_wpm_upgrade_all", Icon: icons.Get(icons.ActionUpdate), PreventHideAfterAction: true,
			Action: func(ctx context.Context, actionContext plugin.ActionContext) {
				var retryActions []plugin.QueryResultAction
				if updatable := w.api.GetUpdatableResult(ctx, actionContext.ResultId); updatable != nil {
					if updatable.Actions != nil {
						retryActions = append(retryActions, (*updatable.Actions)...)
					}
					empty := []plugin.QueryResultAction{}
					updatable.Actions = &empty
					w.api.UpdateResult(ctx, *updatable)
				}
				util.Go(ctx, "upgrade all plugins", func() {
					var failures []string
					for _, manifest := range wpmUpgradeablePlugins(upgrades, w.buildInstalledPluginLookup()) {
						name := manifest.GetName(ctx)
						w.showUpgradeStatus(ctx, fmt.Sprintf(w.api.GetTranslation(ctx, "i18n:plugin_installer_action_start"), w.api.GetTranslation(ctx, "i18n:plugin_installer_upgrade"), name), true)
						err := plugin.GetStoreManager().InstallWithProgress(ctx, manifest, func(message string) {
							w.showUpgradeStatus(ctx, fmt.Sprintf("%s: %s", name, message), true)
						})
						if err != nil {
							failures = append(failures, fmt.Sprintf(w.api.GetTranslation(ctx, "i18n:plugin_installer_action_failed"), w.api.GetTranslation(ctx, "i18n:plugin_installer_upgrade"), formatStorePluginInstallError(ctx, w.api, manifest, err)))
							continue
						}
						w.showUpgradeStatus(ctx, fmt.Sprintf(w.api.GetTranslation(ctx, "i18n:plugin_installer_action_success"), name, w.api.GetTranslation(ctx, "i18n:plugin_installer_verb_upgrade_past")), false)
					}
					if len(failures) == 0 {
						w.showUpgradeStatus(ctx, w.api.GetTranslation(ctx, "i18n:plugin_wpm_all_up_to_date"), false)
					} else {
						w.showUpgradeStatus(ctx, strings.Join(failures, "; "), false)
						if updatable := w.api.GetUpdatableResult(ctx, actionContext.ResultId); updatable != nil {
							updatable.Actions = &retryActions
							w.api.UpdateResult(ctx, *updatable)
						}
					}
				})
			},
		}},
	}
	return append([]plugin.QueryResult{all}, results...)
}

func (w *WPMPlugin) listDevCommand(ctx context.Context) []plugin.QueryResult {
	//list all local plugins
	return lo.Map(w.localPlugins, func(lp localPlugin, _ int) plugin.QueryResult {
		pluginName := w.getLocalPluginName(ctx, lp.metadata)
		pluginDescription := w.getLocalPluginDescription(ctx, lp.metadata)
		iconImage := common.ParseWoxImageOrDefault(lp.metadata.Icon, wpmIcon)
		iconImage, _ = common.ConvertPluginIcon(ctx, iconImage, lp.metadata.Id, lp.metadata.Directory, common.IconConversion{})

		return plugin.QueryResult{
			Id:       uuid.NewString(),
			Title:    pluginName,
			SubTitle: pluginDescription,
			Icon:     iconImage,
			Preview: plugin.WoxPreview{
				PreviewType: plugin.WoxPreviewTypeMarkdown,
				PreviewData: fmt.Sprintf(`
- **Directory**: %s
- **Name**: %s
- **Description**: %s
- **Author**: %s
- **Website**: %s
- **Version**: %s
- **MinWoxVersion**: %s
- **Runtime**: %s
- **Entry**: %s
- **TriggerKeywords**: %s
- **Commands**: %v
- **SupportedOS**: %s
- **Features**: %v
`, lp.metadata.Directory, pluginName, pluginDescription, lp.metadata.Author,
					lp.metadata.Website, lp.metadata.Version, lp.metadata.MinWoxVersion,
					lp.metadata.Runtime, lp.metadata.Entry, lp.metadata.TriggerKeywords,
					lp.metadata.Commands, lp.metadata.SupportedOS, lp.metadata.Features),
			},
			Actions: []plugin.QueryResultAction{
				{
					Name:      "i18n:plugin_wpm_reload",
					Icon:      icons.Get(icons.ActionUpdate),
					IsDefault: true,
					Action: func(ctx context.Context, actionContext plugin.ActionContext) {
						w.reloadLocalDistPlugin(ctx, lp.metadata, "reload by user")
					},
				},
				{
					Name: "i18n:plugin_wpm_open_directory",
					Icon: icons.Get(icons.ActionOpenContainingFolder),
					Action: func(ctx context.Context, actionContext plugin.ActionContext) {
						openErr := shell.Open(lp.metadata.Directory)
						if openErr != nil {
							w.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_wpm_open_directory_failed"), openErr.Error())})
						}
					},
				},
				{
					Name: "i18n:plugin_wpm_remove",
					Icon: icons.Get(icons.ActionHide),
					Action: func(ctx context.Context, actionContext plugin.ActionContext) {
						w.removeLocalPluginDirectory(ctx, lp.metadata.Directory)
					},
				},
				{
					Name: "i18n:plugin_wpm_remove_and_delete",
					Icon: icons.Get(icons.ActionDelete),
					Action: func(ctx context.Context, actionContext plugin.ActionContext) {
						deleteErr := trash.MoveToTrash(lp.metadata.Directory)
						if deleteErr != nil {
							w.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("Failed to delete plugin directory: %s", diagnostic.ErrorKind(deleteErr)))
							return
						}

						w.removeLocalPluginDirectory(ctx, lp.metadata.Directory)
					},
				},
			},
		}
	})
}

func (w *WPMPlugin) reloadDevCommand(ctx context.Context) []plugin.QueryResult {
	return []plugin.QueryResult{
		{
			Title:       "i18n:plugin_wpm_reload_all_plugins",
			IdentityKey: "wpm:reload-all",
			Icon:        wpmIcon,
			Actions: []plugin.QueryResultAction{
				{
					Name:                   "i18n:plugin_wpm_reload",
					Icon:                   icons.Get(icons.ActionUpdate),
					PreventHideAfterAction: true,
					Action: func(ctx context.Context, actionContext plugin.ActionContext) {
						w.reloadAllDevPlugins(ctx)
						util.Go(ctx, "reload dev plugins in dist", func() {
							newCtx := util.NewTraceContext()
							for _, lp := range w.localPlugins {
								w.reloadLocalDistPlugin(newCtx, lp.metadata, "reload after user action")
							}
						})
					},
				},
			},
		},
	}
}

func (w *WPMPlugin) addDevCommand(ctx context.Context, query plugin.Query) []plugin.QueryResult {
	w.api.Log(ctx, plugin.LogLevelInfo, "Please choose a directory to add local plugin")
	pluginDirectories := plugin.GetPluginManager().GetUI().PickFiles(ctx, common.PickFilesParams{IsDirectory: true})
	if len(pluginDirectories) == 0 {
		w.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: "i18n:plugin_wpm_choose_directory"})
		return []plugin.QueryResult{}
	}

	pluginDirectory := pluginDirectories[0]

	if containsLocalPluginDirectory(w.localPluginDirectories, pluginDirectory) {
		w.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: "i18n:plugin_wpm_directory_already_added"})
		return []plugin.QueryResult{}
	}

	w.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("Add local plugin: %s", diagnostic.PathKind(pluginDirectory)))
	w.localPluginDirectories = append(w.localPluginDirectories, pluginDirectory)
	w.saveLocalPluginDirectories(ctx)
	w.loadDevPlugin(ctx, pluginDirectory)
	return []plugin.QueryResult{}
}

func (w *WPMPlugin) removeDevCommand(ctx context.Context, query plugin.Query) []plugin.QueryResult {
	if len(query.Search) == 0 {
		w.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: "i18n:plugin_wpm_input_directory"})
		return []plugin.QueryResult{}
	}

	pluginDirectory := query.Search
	if !containsLocalPluginDirectory(w.localPluginDirectories, pluginDirectory) {
		w.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: "i18n:plugin_wpm_directory_not_found"})
		return []plugin.QueryResult{}
	}

	w.removeLocalPluginDirectory(ctx, pluginDirectory)
	return []plugin.QueryResult{}
}

func (w *WPMPlugin) saveLocalPluginDirectories(ctx context.Context) {
	var localPluginDirs []LocalPlugin
	for _, directory := range w.localPluginDirectories {
		localPluginDirs = append(localPluginDirs, LocalPlugin{Path: directory})
	}

	data, marshalErr := json.Marshal(localPluginDirs)
	if marshalErr != nil {
		w.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("Failed to marshal local plugin directories: %s", diagnostic.ErrorKind(marshalErr)))
		return
	}
	w.api.SaveSetting(ctx, localPluginDirectoriesKey, string(data), true)
}

// removeLocalPluginDirectory persists the remaining directories and drops the
// in-memory local plugin so wpm dev.list matches the settings table immediately.
func (w *WPMPlugin) removeLocalPluginDirectory(ctx context.Context, pluginDirectory string) {
	w.localPluginDirectories = lo.Filter(w.localPluginDirectories, func(directory string, _ int) bool {
		return !sameLocalPluginDirectory(directory, pluginDirectory)
	})
	w.saveLocalPluginDirectories(ctx)
	w.unloadLocalPluginByDirectory(ctx, pluginDirectory)
}

func (w *WPMPlugin) hasLocalPluginDirectory(directory string) bool {
	for _, lp := range w.localPlugins {
		if sameLocalPluginDirectory(lp.metadata.Directory, directory) {
			return true
		}
	}
	return false
}

// unloadLocalPluginByDirectory stops watching a removed local plugin directory
// and unloads the matching dev plugin instance if it is currently running.
func (w *WPMPlugin) unloadLocalPluginByDirectory(ctx context.Context, directory string) {
	remaining := make([]localPlugin, 0, len(w.localPlugins))
	for _, lp := range w.localPlugins {
		if !sameLocalPluginDirectory(lp.metadata.Directory, directory) {
			remaining = append(remaining, lp)
			continue
		}
		w.closeLocalPluginResources(ctx, lp)
		w.unloadLoadedDevPluginInstance(ctx, directory)
	}
	w.localPlugins = remaining
}

// closeLocalPluginResources releases the directory watcher and pending reload timer.
func (w *WPMPlugin) closeLocalPluginResources(ctx context.Context, lp localPlugin) {
	lp.watcher.Close()
	if w.reloadPluginTimers == nil || lp.metadata.Id == "" {
		return
	}
	if timer, ok := w.reloadPluginTimers.Load(lp.metadata.Id); ok && timer != nil {
		timer.Stop()
	}
	w.reloadPluginTimers.Delete(lp.metadata.Id)
}

// unloadLoadedDevPluginInstance unloads a running plugin that was loaded from
// this local development directory.
func (w *WPMPlugin) unloadLoadedDevPluginInstance(ctx context.Context, directory string) {
	manager := plugin.GetPluginManager()
	if manager == nil {
		return
	}
	for _, instance := range manager.GetPluginInstances() {
		if instance == nil || !instance.IsDevPlugin {
			continue
		}
		if sameLocalPluginDirectory(instance.DevPluginDirectory, directory) {
			manager.UnloadPlugin(ctx, instance)
		}
	}
}

func (w *WPMPlugin) reloadLocalDistPlugin(ctx context.Context, localPlugin plugin.Metadata, reason string) error {
	localPluginName := w.getLocalPluginName(ctx, localPlugin)
	w.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("Reloading local plugin, reason: %s", reason))

	// find dist directory, if not exist, prompt user to build it
	distDirectory := path.Join(localPlugin.Directory, "dist")
	_, statErr := os.Stat(distDirectory)
	if statErr != nil {
		w.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("Failed to stat dist directory: %s", diagnostic.ErrorKind(statErr)))
		return statErr
	}

	distPluginMetadata, err := w.parseMetadata(ctx, distDirectory)
	if err != nil {
		w.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("Failed to load local plugin: %s", diagnostic.ErrorKind(err)))
		return err
	}
	distPluginMetadata.IsDev = true
	distPluginMetadata.DevPluginDirectory = localPlugin.Directory

	reloadErr := plugin.GetPluginManager().ReloadPlugin(ctx, distPluginMetadata)
	if reloadErr != nil {
		w.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("Failed to reload plugin: %s", diagnostic.ErrorKind(reloadErr)))
		return reloadErr
	} else {
		w.api.Log(ctx, plugin.LogLevelInfo, "Reloaded local plugin")
	}

	w.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_wpm_reload_success"), localPluginName, reason)})
	return nil
}

func attachWPMMRUContext(actions []plugin.QueryResultAction, pluginID string) []plugin.QueryResultAction {
	for i := range actions {
		if actions[i].ContextData == nil {
			actions[i].ContextData = common.ContextData{"pluginId": pluginID}
			continue
		}
		actions[i].ContextData["pluginId"] = pluginID
	}
	return actions
}

// handleMRURestore opens a still-available store or installed plugin from its id.
func (w *WPMPlugin) handleMRURestore(ctx context.Context, mruData plugin.MRUData) (*plugin.QueryResult, error) {
	pluginID := strings.TrimSpace(mruData.ContextData["pluginId"])
	if pluginID == "" {
		return nil, fmt.Errorf("empty plugin id in context data")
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
			Actions: attachWPMMRUContext([]plugin.QueryResultAction{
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
			}, inst.Metadata.Id),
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
