package quickjump

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"wox/common"
	"wox/common/icons"
	"wox/i18n"
	"wox/plugin"
	filesearchplugin "wox/plugin/system/file_search"
	"wox/setting"
	"wox/setting/definition"
	"wox/setting/validator"
	"wox/ui"
	"wox/util"
	"wox/util/diagnostic"
	"wox/util/overlay"
	"wox/util/overlay/textoverlay"
	"wox/util/screen"
	"wox/util/shell"
	"wox/util/window"

	"github.com/google/uuid"
	"golang.org/x/sync/singleflight"
)

type openSaveFolder struct {
	titleKey   string
	path       string
	scoreBoost int64
}

type openSaveHistoryEntry struct {
	Path   string `json:"path"`
	UsedAt int64  `json:"used_at"`
	Count  int    `json:"count"`
}

type quickJumpPathEntry struct {
	Path string `json:"Path"`
}

const (
	openSaveHistorySettingKey      = "openSaveHistory"
	quickJumpPathsSettingKey       = "quickJumpPaths"
	ignoredApplicationsSettingKey  = "ignoredApplications"
	typeToSearchEnabledSettingKey  = "typeToSearchEnabled"
	showDialogSearchHintSettingKey = "showDialogSearchHint"

	quickJumpPluginID                = common.QuickJumpPluginID
	quickJumpCommandAdd              = "add"
	quickJumpDialogHintOverlayName   = "quickjump_dialog_hint"
	quickJumpDialogHintCloseDelay    = 250 * time.Millisecond
	quickJumpDialogPathCacheDuration = 30 * time.Second

	// File search scores an ordinary filename hit in [1_000_000, 1_999_999].
	// A current-folder name that misses that result window is backfilled with
	// only its raw fuzzy score, so this boost has to clear the whole band.
	// The file the user is looking at then stays above unrelated global hits.
	currentDirectoryScoreBoost int64 = 2_000_000
)

func init() {
	plugin.AllSystemPlugin = append(plugin.AllSystemPlugin, &QuickJumpPlugin{})
}

type integrationRuntime struct {
	stopCh              chan struct{}
	onExplorerActivated func(pid int)
	onDialogActivated   func(OpenSaveDialogActivatedEvent)
	onDeactivated       func()
	onExplorerKey       func(string)
	onDialogKey         func(string)
}

type openSaveDialogPathCache struct {
	pid       int
	title     string
	windowId  string
	path      string
	expiresAt time.Time
}

type QuickJumpPlugin struct {
	api                    plugin.API
	integrationRuntime     atomic.Pointer[integrationRuntime]
	dialogPathCacheMu      sync.Mutex
	dialogPathCache        openSaveDialogPathCache
	dialogPathResolveGroup singleflight.Group
	dialogNavigateMu       sync.Mutex
	quickSwitch            *quickSwitchCoordinator
	ignoredApps            ignoredApplicationState
	typeToSearchDisabled   atomic.Bool
	dialogHintDisabled     atomic.Bool
}

func (c *QuickJumpPlugin) GetMetadata() plugin.Metadata {
	return plugin.Metadata{
		Id:            common.QuickJumpPluginID,
		Name:          "i18n:plugin_quickjump_plugin_name",
		Author:        "Wox Launcher",
		Website:       plugin.SystemPluginGuideBaseURL + "/guide/plugins/system/explorer.html",
		Version:       "1.0.0",
		MinWoxVersion: "2.0.0",
		Runtime:       "Go",
		Description:   "i18n:plugin_quickjump_plugin_description",
		Icon:          icons.Get(icons.PluginQuickJump).String(),
		TriggerKeywords: []string{
			"jump",
		},
		Commands: []plugin.MetadataCommand{
			{
				Command:     quickJumpCommandAdd,
				Description: "i18n:plugin_quickjump_command_add",
			},
		},
		SupportedOS: []string{
			"Windows",
			"Macos",
		},
		SettingDefinitions: definition.PluginSettingDefinitions{
			{
				Type: definition.PluginSettingDefinitionTypeCheckBox,
				Value: &definition.PluginSettingValueCheckBox{
					Key:          typeToSearchEnabledSettingKey,
					Label:        "i18n:plugin_quickjump_setting_type_to_search",
					Tooltip:      "i18n:plugin_quickjump_setting_type_to_search_tooltip",
					DefaultValue: "true",
				},
			},
			{
				Type: definition.PluginSettingDefinitionTypeCheckBox,
				Value: &definition.PluginSettingValueCheckBox{
					Key:          showDialogSearchHintSettingKey,
					Label:        "i18n:plugin_quickjump_setting_show_dialog_search_hint",
					Tooltip:      "i18n:plugin_quickjump_setting_show_dialog_search_hint_tooltip",
					DefaultValue: "true",
				},
			},
			{
				Type:               definition.PluginSettingDefinitionTypeTable,
				IsPlatformSpecific: true,
				Value: &definition.PluginSettingValueTable{
					Key:     quickJumpPathsSettingKey,
					Title:   "i18n:plugin_quickjump_setting_quick_jump_paths",
					Tooltip: "i18n:plugin_quickjump_setting_quick_jump_paths_tips",
					Columns: []definition.PluginSettingValueTableColumn{
						{
							Key:   "Path",
							Label: "i18n:plugin_quickjump_setting_quick_jump_path",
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
			{
				Type:               definition.PluginSettingDefinitionTypeTable,
				IsPlatformSpecific: true,
				Value: &definition.PluginSettingValueTable{
					Key:          ignoredApplicationsSettingKey,
					Title:        "i18n:plugin_quickjump_setting_ignored_applications",
					Tooltip:      "i18n:plugin_quickjump_setting_ignored_applications_tooltip",
					DefaultValue: "[]",
					MaxHeight:    220,
					InlineTable:  true,
					Columns: []definition.PluginSettingValueTableColumn{
						{
							Key:     "App",
							Label:   "i18n:plugin_quickjump_setting_ignored_applications_app",
							Tooltip: "i18n:plugin_quickjump_setting_ignored_applications_tooltip",
							Width:   420,
							Type:    definition.PluginSettingValueTableColumnTypeApp,
							Validators: []validator.PluginSettingValidator{
								{Type: validator.PluginSettingValidatorTypeNotEmpty, Value: &validator.PluginSettingValidatorNotEmpty{}},
								{Type: validator.PluginSettingValidatorTypeUnique, Value: &validator.PluginSettingValidatorUnique{}},
							},
						},
					},
				},
			},
		},
		Features: []plugin.MetadataFeature{
			{
				Name: plugin.MetadataFeatureQueryEnv,
				Params: map[string]any{
					"requireActiveWindowName":                         true,
					"requireActiveWindowPid":                          true,
					"requireActiveWindowId":                           true,
					"requireActiveWindowIsOpenSaveDialog":             true,
					"requireActiveWindowIsOpenSaveDialogSelectFolder": true,
				},
			},
		},
	}
}

func (c *QuickJumpPlugin) Init(ctx context.Context, initParams plugin.InitParams) {
	c.api = initParams.API
	c.quickSwitch = newQuickSwitchCoordinator(c.newQuickSwitchDeps())
	c.reloadIgnoredApplications(ctx)
	c.reloadTypeToSearchSetting(ctx)
	c.reloadShowDialogSearchHintSetting(ctx)

	// Keep Explorer/Finder and dialog monitors active while the plugin is enabled;
	// type-to-search and dialog hints are gated individually by their settings.
	c.startIntegrationRuntime(ctx)

	c.api.OnSettingChanged(ctx, func(callbackCtx context.Context, key string, value string) {
		switch key {
		case ignoredApplicationsSettingKey:
			c.reloadIgnoredApplications(callbackCtx)
		case typeToSearchEnabledSettingKey:
			c.reloadTypeToSearchSetting(callbackCtx)
		case showDialogSearchHintSettingKey:
			c.reloadShowDialogSearchHintSetting(callbackCtx)
		}
	})
	c.api.OnUnload(ctx, func(context.Context) {
		c.stopIntegrationRuntime()
	})
}

func (c *QuickJumpPlugin) Query(ctx context.Context, query plugin.Query) plugin.QueryResponse {
	if !c.shouldHandleQuery(ctx, query) {
		return plugin.QueryResponse{}
	}

	if strings.EqualFold(query.Command, quickJumpCommandAdd) {
		return c.queryAddQuickJumpPath(ctx, query)
	}

	return plugin.NewQueryResponse(c.queryExplorerResults(ctx, query))
}

func (c *QuickJumpPlugin) shouldHandleQuery(ctx context.Context, query plugin.Query) bool {
	if !query.IsGlobalQuery() {
		return true
	}

	if c.isIgnoredApplicationPid(query.Env.ActiveWindowPid) {
		return false
	}

	if query.Env.ActiveWindowIsOpenSaveDialog {
		return true
	}

	if _, ok := findDirectoryOpusLister(query.Env.ActiveWindowPid, query.Env.ActiveWindowId); ok {
		return true
	}

	isFileExplorer, err := window.IsFileExplorer(query.Env.ActiveWindowPid)
	if err != nil {
		c.api.Log(ctx, plugin.LogLevelError, "Failed to check if active app is file explorer: "+diagnostic.ErrorKind(err))
		return false
	}
	return isFileExplorer
}

func (c *QuickJumpPlugin) queryExplorerResults(ctx context.Context, query plugin.Query) []plugin.QueryResult {
	search := strings.TrimSpace(query.Search)
	var directoryResults []plugin.QueryResult
	if search == "" {
		directoryResults = c.queryCurrentDirectoryEntries(ctx, query)
	} else if indexedResults, ok := c.queryFileSearchResults(ctx, query, search); ok {
		directoryResults = c.prioritizeCurrentDirectoryHits(ctx, query, indexedResults)
	} else {
		directoryResults = c.queryCurrentDirectoryEntries(ctx, query)
	}
	jumpResults := c.queryJumpFolders(ctx, query)

	results := make([]plugin.QueryResult, 0, len(directoryResults)+len(jumpResults))
	results = append(results, directoryResults...)
	results = append(results, jumpResults...)
	return prioritizeSavedQuickJumpPaths(results, c.loadQuickJumpPaths(ctx), c.normalizePathKey)
}

// prioritizeSavedQuickJumpPaths ranks saved folders above every other matching
// result, including current-folder hits, and collapses their indexed duplicates.
func prioritizeSavedQuickJumpPaths(results []plugin.QueryResult, paths []string, normalize func(string) string) []plugin.QueryResult {
	saved := make(map[string]bool, len(paths))
	for _, path := range paths {
		saved[normalize(path)] = true
	}
	if len(saved) == 0 {
		return results
	}
	highest := int64(0)
	for _, result := range results {
		highest = max(highest, result.Score)
	}
	seen := make(map[string]bool)
	ranked := make([]plugin.QueryResult, 0, len(results))
	for _, result := range results {
		key := normalize(result.SubTitle)
		if saved[key] {
			if seen[key] {
				continue
			}
			seen[key] = true
			result.Score = highest + 1 + max(int64(0), result.Score)
			tail := plugin.NewQueryResultTailText("i18n:plugin_quickjump_result_tail_saved_path")
			tail.Tooltip = "i18n:plugin_quickjump_result_tail_saved_path_tooltip"
			result.Tails = append([]plugin.QueryResultTail{tail}, result.Tails...)
		}
		ranked = append(ranked, result)
	}
	return ranked
}

// prioritizeCurrentDirectoryHits boosts and backfills matches that live in the
// active Explorer/Finder folder so they outrank otherwise-equal global hits.
func (c *QuickJumpPlugin) prioritizeCurrentDirectoryHits(ctx context.Context, query plugin.Query, indexedResults []plugin.QueryResult) []plugin.QueryResult {
	currentPath := c.getCurrentFileExplorerPath(ctx, query.Env)
	var localResults []plugin.QueryResult
	if currentPath != "" {
		localResults = c.queryDirectoryEntriesAtPath(ctx, query, currentPath, strings.TrimSpace(query.Search))
	}
	return mergeCurrentDirectoryResults(indexedResults, localResults, currentPath, c.normalizePathKey)
}

// queryFileSearchResults converts global indexed results into Explorer-specific actions.
func (c *QuickJumpPlugin) queryFileSearchResults(ctx context.Context, query plugin.Query, search string) ([]plugin.QueryResult, bool) {
	folderOnly := query.Env.ActiveWindowIsOpenSaveDialogSelectFolder
	arguments := map[string]any{"query": search}
	// Prefer source-side filtering so folder-only dialogs do not pull file hits.
	if folderOnly {
		arguments["entry_type"] = filesearchplugin.ToolSearchEntryTypeFolder
	}
	c.api.Log(ctx, plugin.LogLevelDebug, fmt.Sprintf("Explorer global file search: isOpenSaveDialogSelectFolder=%v", folderOnly))
	commandResult := c.api.InvokePluginTool(ctx, plugin.InvokePluginToolOption{
		PluginId:  filesearchplugin.PluginID,
		Name:      filesearchplugin.ToolSearch,
		Arguments: arguments,
	})
	if commandResult.Error != nil {
		c.api.Log(ctx, plugin.LogLevelWarning, "Explorer global file search failed: "+diagnostic.ErrorKind(commandResult.Error))
		return nil, false
	}

	payload, err := json.Marshal(commandResult.Output["results"])
	if err != nil {
		c.api.Log(ctx, plugin.LogLevelWarning, "Explorer global file search result encode failed: "+diagnostic.ErrorKind(err))
		return nil, false
	}
	var indexedResults []filesearchplugin.FileSearchToolResult
	if err := json.Unmarshal(payload, &indexedResults); err != nil {
		c.api.Log(ctx, plugin.LogLevelWarning, "Explorer global file search result decode failed: "+diagnostic.ErrorKind(err))
		return nil, false
	}

	results := make([]plugin.QueryResult, 0, len(indexedResults))
	for _, item := range indexedResults {
		if folderOnly && !item.IsDir {
			continue
		}
		results = append(results, c.buildDirectoryEntryResult(ctx, query, item.Name, item.Path, item.IsDir, item.Score, true))
	}
	return results, true
}

func (c *QuickJumpPlugin) queryAddQuickJumpPath(ctx context.Context, query plugin.Query) plugin.QueryResponse {
	path := c.resolveAddPath(ctx, query)
	if path == "" {
		return plugin.QueryResponse{EmptyState: &plugin.QueryEmptyState{
			Title:    "i18n:plugin_quickjump_no_current_folder",
			SubTitle: "i18n:plugin_quickjump_add_path_hint",
		}}
	}

	path = filepath.Clean(path)
	if !c.isDirPath(path) {
		return plugin.QueryResponse{EmptyState: &plugin.QueryEmptyState{Title: "i18n:plugin_quickjump_invalid_folder"}}
	}

	return plugin.NewQueryResponse([]plugin.QueryResult{
		{
			Title:    "i18n:plugin_quickjump_add_quick_jump_title",
			SubTitle: path,
			Icon:     icons.Get(icons.PluginQuickJump),
			Score:    200,
			Actions: []plugin.QueryResultAction{
				{
					Name:      "i18n:ui_add",
					Icon:      icons.Get(icons.ActionAdd),
					IsDefault: true,
					Action: func(ctx context.Context, actionContext plugin.ActionContext) {
						if c.addQuickJumpPath(ctx, path) {
							c.api.RefreshQuery(ctx, plugin.RefreshQueryParam{PreserveSelectedIndex: true})
						}
					},
				},
			},
		},
	})
}

func (c *QuickJumpPlugin) resolveAddPath(ctx context.Context, query plugin.Query) string {
	if query.Command != "" {
		if commandPath := strings.TrimSpace(query.Search); commandPath != "" {
			return commandPath
		}
	}

	return c.getCurrentFileExplorerPath(ctx, query.Env)
}

func (c *QuickJumpPlugin) queryCurrentDirectoryEntries(ctx context.Context, query plugin.Query) []plugin.QueryResult {
	currentPath := c.getCurrentFileExplorerPath(ctx, query.Env)
	if currentPath == "" {
		c.api.Log(ctx, plugin.LogLevelWarning, fmt.Sprintf("Explorer current directory query skipped: path not found (pid=%d, isOpenSaveDialog=%v, isOpenSaveDialogSelectFolder=%v)", query.Env.ActiveWindowPid, query.Env.ActiveWindowIsOpenSaveDialog, query.Env.ActiveWindowIsOpenSaveDialogSelectFolder))
		return []plugin.QueryResult{}
	}
	return c.queryDirectoryEntriesAtPath(ctx, query, currentPath, strings.TrimSpace(query.Search))
}

func (c *QuickJumpPlugin) queryDirectoryEntriesAtPath(ctx context.Context, query plugin.Query, dirPath string, search string) []plugin.QueryResult {
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("Failed to read directory: pathKind=%s err=%s", diagnostic.PathKind(dirPath), diagnostic.ErrorKind(err)))
		return []plugin.QueryResult{}
	}

	folderOnly := query.Env.ActiveWindowIsOpenSaveDialogSelectFolder
	results := make([]plugin.QueryResult, 0, len(entries))
	for _, entry := range entries {
		isDir := entry.IsDir()
		// Folder-pick dialogs only need directories; skip files at the source.
		if folderOnly && !isDir {
			continue
		}

		isMatch := true
		var matchScore int64

		if search != "" {
			isMatch, matchScore = plugin.IsStringMatchScore(ctx, entry.Name(), search)
		}

		if !isMatch {
			continue
		}

		fullPath := filepath.Join(dirPath, entry.Name())
		results = append(results, c.buildDirectoryEntryResult(ctx, query, entry.Name(), fullPath, isDir, matchScore, false))
	}

	return results
}

func (c *QuickJumpPlugin) buildDirectoryEntryResult(ctx context.Context, query plugin.Query, title string, fullPath string, isDir bool, score int64, isGlobalResult bool) plugin.QueryResult {
	defaultAction := plugin.QueryResultAction{
		Name:                   "i18n:plugin_quickjump_reveal_in_explorer",
		Icon:                   icons.Get(icons.ActionOpenContainingFolder),
		IsDefault:              true,
		PreventHideAfterAction: true,
		Action: func(ctx context.Context, actionContext plugin.ActionContext) {
			c.revealEntry(ctx, query.Env, fullPath, isDir, isGlobalResult)
		},
	}
	if isDir {
		defaultAction.Name = "i18n:plugin_quickjump_jump_to"
		defaultAction.Icon = icons.Get(icons.ActionJump)
		defaultAction.Action = func(ctx context.Context, actionContext plugin.ActionContext) {
			c.jumpToFolder(ctx, query.Env, fullPath)
		}
	}

	// A directory query can return thousands of paths. Extract native icons only
	// when their rows become visible, including custom icons on macOS app bundles.
	var icon common.WoxImage
	if isDir && !(util.IsMacOS() && strings.EqualFold(filepath.Ext(title), ".app")) {
		icon = icons.Get(icons.ResultFolder)
	} else {
		icon = common.NewWoxImageLazyLoadCandidate(common.NewWoxImageFileIcon(fullPath), common.ResultListIconSize)
	}

	actions := []plugin.QueryResultAction{
		{
			Name: "i18n:plugin_quickjump_open",
			Icon: icons.Get(icons.ActionOpen),
			Action: func(ctx context.Context, actionContext plugin.ActionContext) {
				shell.Open(fullPath)
			},
		},
	}
	actions = append(actions, defaultAction)

	return plugin.QueryResult{
		Title:       title,
		SubTitle:    fullPath,
		Payloads:    []plugin.QueryResultPayload{plugin.PathResultPayload(fullPath, title, isDir)},
		IdentityKey: fullPath,
		Icon:        icon,
		Score:       score,
		Actions:     actions,
	}
}

func (c *QuickJumpPlugin) revealEntry(ctx context.Context, env plugin.QueryEnv, fullPath string, isDir bool, isGlobalResult bool) {
	if env.ActiveWindowIsOpenSaveDialog {
		entryPath := strings.TrimSpace(fullPath)
		if entryPath == "" {
			c.api.Log(ctx, plugin.LogLevelError, "Reveal entry in open/save failed: empty entry path")
			return
		}

		// Close QuickJump before macOS navigation so HideOnBlur does not race with RestoreActiveWindow.
		if util.IsMacOS() {
			c.api.HideApp(ctx)
		}

		if isGlobalResult && !isDir && !c.navigateFileDialog(ctx, env, filepath.Dir(entryPath)) {
			c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("Navigate open/save dialog to entry parent failed: pid=%d entry=%s", env.ActiveWindowPid, diagnostic.PathKind(entryPath)))
			return
		}

		// Keep the exact dialog target after Wox changes foreground focus.
		if selectFileDialogItemWithHook(ctx, env.ActiveWindowId, env.ActiveWindowPid, entryPath, isGlobalResult && !isDir) {
			if !util.IsMacOS() {
				c.api.HideApp(ctx)
			}
			return
		}
		if window.SelectInFileDialog(env.ActiveWindowId, env.ActiveWindowPid, entryPath) {
			util.Go(ctx, "highlight open/save dialog entry", func() {
				window.HighlightInFileDialog(env.ActiveWindowId, env.ActiveWindowPid, entryPath)
			})
			if !util.IsMacOS() {
				c.api.HideApp(ctx)
			}
			return
		}

		c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("Select entry in open/save failed: pid=%d entry=%s isDir=%v", env.ActiveWindowPid, diagnostic.PathKind(entryPath), isDir))
		return
	}

	if opusLister, ok := findDirectoryOpusLister(env.ActiveWindowPid, env.ActiveWindowId); ok {
		// Go on a file path reads its parent folder and selects the file, so current-folder
		// and global hits share one command.
		if err := opusLister.goTo(ctx, fullPath); err != nil {
			c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("Reveal in Directory Opus failed: pid=%d windowId=%q pathKind=%s err=%s", env.ActiveWindowPid, env.ActiveWindowId, diagnostic.PathKind(fullPath), diagnostic.ErrorKind(err)))
			return
		}
		c.api.HideApp(ctx)
		return
	}

	if isGlobalResult && !isDir {
		if !window.NavigateInFileExplorer(env.ActiveWindowPid, filepath.Dir(fullPath), env.ActiveWindowTitle, env.ActiveWindowId) {
			c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("Navigate explorer to entry parent failed: pid=%d pathKind=%s", env.ActiveWindowPid, diagnostic.PathKind(fullPath)))
			return
		}
	}

	c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("Select in explorer by pid: pid=%d pathKind=%s", env.ActiveWindowPid, diagnostic.PathKind(fullPath)))
	selectionDeadline := time.Now()
	if isGlobalResult && !isDir {
		// ShellWindows updates the navigated tab asynchronously; select as soon as its new document is ready.
		selectionDeadline = selectionDeadline.Add(250 * time.Millisecond)
	}
	for {
		if window.SelectInFileExplorer(env.ActiveWindowPid, fullPath, env.ActiveWindowTitle, env.ActiveWindowId) {
			c.api.HideApp(ctx)
			return
		}
		if time.Now().After(selectionDeadline) {
			c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("Select in explorer by pid failed: pid=%d pathKind=%s", env.ActiveWindowPid, diagnostic.PathKind(fullPath)))
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
}

func (c *QuickJumpPlugin) queryJumpFolders(ctx context.Context, query plugin.Query) []plugin.QueryResult {
	folders := c.getJumpFolderCandidates(ctx)
	if len(folders) == 0 {
		return []plugin.QueryResult{}
	}

	search := strings.TrimSpace(query.Search)
	var results []plugin.QueryResult
	for _, folder := range folders {
		title := i18n.GetI18nManager().TranslateWox(ctx, folder.titleKey)

		isMatch := true
		matchScore := int64(0)
		if search != "" {
			isMatch, matchScore = plugin.IsStringMatchScore(ctx, title, search)
			if !isMatch {
				// Try matching path
				isMatch, matchScore = plugin.IsStringMatchScore(ctx, folder.path, search)
			}
		}
		if !isMatch {
			continue
		}

		score := matchScore + folder.scoreBoost
		results = append(results, c.buildJumpFolderResult(ctx, query, title, folder.path, score))
	}

	return results
}

func (c *QuickJumpPlugin) buildJumpFolderResult(ctx context.Context, query plugin.Query, title string, folderPath string, score int64) plugin.QueryResult {
	actions := []plugin.QueryResultAction{
		{
			Name:                   "i18n:plugin_quickjump_jump_to",
			Icon:                   icons.Get(icons.ActionJump),
			PreventHideAfterAction: true,
			Action: func(ctx context.Context, actionContext plugin.ActionContext) {
				c.jumpToFolder(ctx, query.Env, folderPath)
			},
		},
	}
	return plugin.QueryResult{
		Title:       title,
		Payloads:    []plugin.QueryResultPayload{plugin.PathResultPayload(folderPath, title, true)},
		SubTitle:    folderPath,
		IdentityKey: folderPath,
		Icon:        icons.Get(icons.PluginQuickJump),
		Score:       score,
		Actions:     actions,
	}
}

func (c *QuickJumpPlugin) getJumpFolderCandidates(ctx context.Context) []openSaveFolder {
	candidateIndex := make(map[string]int)
	candidates := make([]openSaveFolder, 0)

	addCandidate := func(candidate openSaveFolder) {
		candidate.path = strings.TrimSpace(candidate.path)
		if candidate.path == "" || !c.isDirPath(candidate.path) {
			return
		}
		candidate.path = filepath.Clean(candidate.path)
		if candidate.titleKey == "" {
			candidate.titleKey = filepath.Base(candidate.path)
		}

		key := c.normalizePathKey(candidate.path)
		if index, ok := candidateIndex[key]; ok {
			if candidate.scoreBoost > candidates[index].scoreBoost {
				candidates[index].scoreBoost = candidate.scoreBoost
			}
			if candidates[index].titleKey == "" && candidate.titleKey != "" {
				candidates[index].titleKey = candidate.titleKey
			}
			return
		}

		candidateIndex[key] = len(candidates)
		candidates = append(candidates, candidate)
	}

	// 1) User managed quick jump paths.
	for _, quickJumpPath := range c.loadQuickJumpPaths(ctx) {
		addCandidate(openSaveFolder{
			titleKey:   filepath.Base(quickJumpPath),
			path:       quickJumpPath,
			scoreBoost: 300,
		})
	}

	// 2) Common system folders.
	homeDir, err := os.UserHomeDir()
	if err == nil {
		systemFolders := []struct {
			titleKey string
			path     string
		}{
			{titleKey: "i18n:plugin_quickjump_common_folder_home", path: homeDir},
			{titleKey: "i18n:plugin_quickjump_common_folder_desktop", path: filepath.Join(homeDir, "Desktop")},
			{titleKey: "i18n:plugin_quickjump_common_folder_documents", path: filepath.Join(homeDir, "Documents")},
			{titleKey: "i18n:plugin_quickjump_common_folder_downloads", path: filepath.Join(homeDir, "Downloads")},
			{titleKey: "i18n:plugin_quickjump_common_folder_pictures", path: filepath.Join(homeDir, "Pictures")},
			{titleKey: "i18n:plugin_quickjump_common_folder_music", path: filepath.Join(homeDir, "Music")},
			{titleKey: "i18n:plugin_quickjump_common_folder_videos", path: filepath.Join(homeDir, "Videos")},
		}
		for _, folder := range systemFolders {
			addCandidate(openSaveFolder{
				titleKey: folder.titleKey,
				path:     folder.path,
			})
		}
	}

	return candidates
}

// getCachedOpenSaveDialogPath returns a recently resolved dialog folder for fast typing in the same dialog query session.
func (c *QuickJumpPlugin) getCachedOpenSaveDialogPath(pid int, title string, windowId string) (string, bool) {
	now := time.Now()
	c.dialogPathCacheMu.Lock()
	defer c.dialogPathCacheMu.Unlock()

	sameDialog := c.dialogPathCache.pid == pid && c.dialogPathCache.path != ""
	if sameDialog {
		if windowId != "" || c.dialogPathCache.windowId != "" {
			sameDialog = c.dialogPathCache.windowId == windowId
		} else {
			sameDialog = c.dialogPathCache.title == title
		}
	}
	if !sameDialog || now.After(c.dialogPathCache.expiresAt) {
		return "", false
	}

	info, err := os.Stat(c.dialogPathCache.path)
	if err != nil || !info.IsDir() {
		c.dialogPathCache = openSaveDialogPathCache{}
		return "", false
	}

	c.dialogPathCache.expiresAt = now.Add(quickJumpDialogPathCacheDuration)
	return c.dialogPathCache.path, true
}

// setCachedOpenSaveDialogPath stores the slow UIA fallback result so subsequent query changes avoid re-reading the dialog tree.
func (c *QuickJumpPlugin) setCachedOpenSaveDialogPath(pid int, title string, windowId string, path string) {
	path = strings.TrimSpace(path)
	if pid <= 0 || path == "" {
		return
	}

	c.dialogPathCacheMu.Lock()
	defer c.dialogPathCacheMu.Unlock()
	c.dialogPathCache = openSaveDialogPathCache{
		pid:       pid,
		title:     title,
		windowId:  windowId,
		path:      path,
		expiresAt: time.Now().Add(quickJumpDialogPathCacheDuration),
	}
}

// clearOpenSaveDialogPathCache drops stale dialog paths when a new hint-driven query session starts.
func (c *QuickJumpPlugin) clearOpenSaveDialogPathCache(pid int) {
	c.dialogPathCacheMu.Lock()
	defer c.dialogPathCacheMu.Unlock()
	if pid <= 0 || c.dialogPathCache.pid == pid {
		c.dialogPathCache = openSaveDialogPathCache{}
	}
}

func (c *QuickJumpPlugin) resolveOpenSaveDialogPath(ctx context.Context, env plugin.QueryEnv) string {
	if cachedPath, ok := c.getCachedOpenSaveDialogPath(env.ActiveWindowPid, env.ActiveWindowTitle, env.ActiveWindowId); ok {
		return cachedPath
	}

	key := fmt.Sprintf("%d:%s:%s", env.ActiveWindowPid, env.ActiveWindowTitle, env.ActiveWindowId)
	value, _, _ := c.dialogPathResolveGroup.Do(key, func() (any, error) {
		if cachedPath, ok := c.getCachedOpenSaveDialogPath(env.ActiveWindowPid, env.ActiveWindowTitle, env.ActiveWindowId); ok {
			return cachedPath, nil
		}

		if strings.TrimSpace(env.ActiveWindowId) != "" {
			if dialogPath := strings.TrimSpace(window.GetFileDialogPathByWindowId(env.ActiveWindowId, env.ActiveWindowPid)); dialogPath != "" {
				c.setCachedOpenSaveDialogPath(env.ActiveWindowPid, env.ActiveWindowTitle, env.ActiveWindowId, dialogPath)
				return dialogPath, nil
			}
		}

		if dialogPath := strings.TrimSpace(window.GetFileDialogPathByPid(env.ActiveWindowPid)); dialogPath != "" {
			c.setCachedOpenSaveDialogPath(env.ActiveWindowPid, env.ActiveWindowTitle, env.ActiveWindowId, dialogPath)
			return dialogPath, nil
		}

		if dialogPath := strings.TrimSpace(window.GetActiveFileDialogPath()); dialogPath != "" {
			c.setCachedOpenSaveDialogPath(env.ActiveWindowPid, env.ActiveWindowTitle, env.ActiveWindowId, dialogPath)
			return dialogPath, nil
		}
		return "", nil
	})

	dialogPath, _ := value.(string)
	dialogPath = strings.TrimSpace(dialogPath)
	return dialogPath
}

// prefetchOpenSaveDialogPath resolves the dialog folder while the hint is visible, hiding the slow fallback from the first typed query.
func (c *QuickJumpPlugin) prefetchOpenSaveDialogPath(ctx context.Context, pid int, title string, windowId string) {
	if pid <= 0 {
		return
	}

	util.Go(ctx, "prefetch open/save dialog path", func() {
		c.resolveOpenSaveDialogPath(ctx, plugin.QueryEnv{
			ActiveWindowPid:              pid,
			ActiveWindowTitle:            title,
			ActiveWindowId:               windowId,
			ActiveWindowIsOpenSaveDialog: true,
		})
	})
}

func (c *QuickJumpPlugin) getCurrentFileExplorerPath(ctx context.Context, env plugin.QueryEnv) string {
	isFileExplorerPid := false
	if env.ActiveWindowPid > 0 {
		if ok, err := window.IsFileExplorer(env.ActiveWindowPid); err != nil {
			c.api.Log(ctx, plugin.LogLevelDebug, fmt.Sprintf("Explorer failed to detect file explorer pid=%d: %s", env.ActiveWindowPid, diagnostic.ErrorKind(err)))
		} else {
			isFileExplorerPid = ok
		}
	}

	isOpenSaveDialog := env.ActiveWindowIsOpenSaveDialog
	shouldUseDialogPath := isOpenSaveDialog && !isFileExplorerPid
	if isOpenSaveDialog && isFileExplorerPid {
		c.api.Log(ctx, plugin.LogLevelDebug, fmt.Sprintf("Explorer ignored open/save flag for finder pid=%d", env.ActiveWindowPid))
	}

	if shouldUseDialogPath {
		if dialogPath := c.resolveOpenSaveDialogPath(ctx, env); dialogPath != "" {
			c.api.Log(ctx, plugin.LogLevelDebug, fmt.Sprintf("Explorer path resolved from file dialog by pid: pid=%d pathKind=%s", env.ActiveWindowPid, diagnostic.PathKind(dialogPath)))
			return dialogPath
		}
	}

	if util.IsMacOS() {
		activePathProbe := strings.TrimSpace(window.GetActiveFileExplorerPath())
		pidPathProbe := strings.TrimSpace(window.GetFileExplorerPathByPid(env.ActiveWindowPid))

		if activePathProbe != "" {
			c.api.Log(ctx, plugin.LogLevelDebug, fmt.Sprintf("Explorer path resolved from active file explorer: pathKind=%s", diagnostic.PathKind(activePathProbe)))
			return activePathProbe
		}
		if pidPathProbe != "" {
			c.api.Log(ctx, plugin.LogLevelDebug, fmt.Sprintf("Explorer path resolved from file explorer by pid: pid=%d pathKind=%s", env.ActiveWindowPid, diagnostic.PathKind(pidPathProbe)))
			return pidPathProbe
		}
	}

	if util.IsWindows() {
		// Directory Opus listers are not Shell windows; read the source tab through dopusrt.
		if opusLister, ok := findDirectoryOpusLister(env.ActiveWindowPid, env.ActiveWindowId); ok {
			opusPath := opusLister.sourcePath(ctx)
			c.api.Log(ctx, plugin.LogLevelDebug, fmt.Sprintf("Explorer path resolved from Directory Opus lister: pid=%d windowId=%q pathKind=%s", env.ActiveWindowPid, env.ActiveWindowId, diagnostic.PathKind(opusPath)))
			return opusPath
		}

		// After Quick Jump takes focus, GetForegroundWindow() is Wox. The
		// captured Explorer HWND is the only safe window to query: probing
		// sibling explorer.exe cabinets can crash Explorer if one owns a
		// modal folder dialog.
		if env.ActiveWindowPid > 0 && strings.TrimSpace(env.ActiveWindowId) != "" {
			if capturedPath := strings.TrimSpace(window.GetFileExplorerPathByWindow(env.ActiveWindowPid, env.ActiveWindowId)); capturedPath != "" {
				c.api.Log(ctx, plugin.LogLevelDebug, fmt.Sprintf("Explorer path resolved from captured window: pid=%d windowId=%q pathKind=%s", env.ActiveWindowPid, env.ActiveWindowId, diagnostic.PathKind(capturedPath)))
				return capturedPath
			}
		}

		// Prefer the actual foreground tab path on Windows 11 (tabs may share the same HWND).
		if activePath := strings.TrimSpace(window.GetActiveFileExplorerPath()); activePath != "" {
			c.api.Log(ctx, plugin.LogLevelDebug, fmt.Sprintf("Explorer path resolved from active file explorer: pathKind=%s", diagnostic.PathKind(activePath)))
			return activePath
		}

		if pidPath := strings.TrimSpace(window.GetFileExplorerPathByPidAndWindowTitle(env.ActiveWindowPid, env.ActiveWindowTitle)); pidPath != "" {
			c.api.Log(ctx, plugin.LogLevelDebug, fmt.Sprintf("Explorer path resolved from file explorer by pid/title: pid=%d pathKind=%s", env.ActiveWindowPid, diagnostic.PathKind(pidPath)))
			return pidPath
		}
	}

	// Compatibility fallback for edge cases where open/save detection flag is false
	// but the active PID still owns an open/save dialog.
	if util.IsWindows() && !shouldUseDialogPath {
		if dialogPath := c.resolveOpenSaveDialogPath(ctx, env); dialogPath != "" {
			c.api.Log(ctx, plugin.LogLevelDebug, fmt.Sprintf("Explorer path resolved from file dialog compatibility fallback: pid=%d pathKind=%s", env.ActiveWindowPid, diagnostic.PathKind(dialogPath)))
			return dialogPath
		}
	}

	c.api.Log(ctx, plugin.LogLevelWarning, fmt.Sprintf("Explorer path resolve failed: pid=%d windowId=%q isOpenSaveDialog=%v", env.ActiveWindowPid, env.ActiveWindowId, isOpenSaveDialog))
	return ""
}

func (c *QuickJumpPlugin) jumpToFolder(ctx context.Context, env plugin.QueryEnv, folderPath string) {
	startedAt := time.Now()
	if env.ActiveWindowIsOpenSaveDialog {
		// Close QuickJump before macOS navigation so HideOnBlur does not race with RestoreActiveWindow.
		if util.IsMacOS() {
			c.api.HideApp(ctx)
		}
		if !c.navigateFileDialog(ctx, env, folderPath) {
			c.api.Log(ctx, plugin.LogLevelError, "failed to navigate open/save dialog")
			c.clearOpenSaveDialogPathCache(env.ActiveWindowPid)
			return
		}
		c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("Navigate open/save dialog succeeded: pid=%d windowId=%q pathKind=%s elapsedMs=%d", env.ActiveWindowPid, env.ActiveWindowId, diagnostic.PathKind(folderPath), time.Since(startedAt).Milliseconds()))
		c.setCachedOpenSaveDialogPath(env.ActiveWindowPid, env.ActiveWindowTitle, env.ActiveWindowId, folderPath)
		if !util.IsMacOS() {
			c.api.HideApp(ctx)
		}
		return
	}

	if opusLister, ok := findDirectoryOpusLister(env.ActiveWindowPid, env.ActiveWindowId); ok {
		err := opusLister.goTo(ctx, folderPath)
		if err == nil {
			c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("Navigate Directory Opus succeeded: pid=%d windowId=%q pathKind=%s elapsedMs=%d", env.ActiveWindowPid, env.ActiveWindowId, diagnostic.PathKind(folderPath), time.Since(startedAt).Milliseconds()))
			c.api.HideApp(ctx)
			return
		}
		// Fall through so the Shell open fallback below still takes the user to the folder.
		c.api.Log(ctx, plugin.LogLevelWarning, fmt.Sprintf("Navigate Directory Opus failed: pid=%d windowId=%q pathKind=%s err=%s", env.ActiveWindowPid, env.ActiveWindowId, diagnostic.PathKind(folderPath), diagnostic.ErrorKind(err)))
	}

	if window.NavigateInFileExplorer(env.ActiveWindowPid, folderPath, env.ActiveWindowTitle, env.ActiveWindowId) {
		c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("Navigate explorer succeeded: pid=%d windowId=%q pathKind=%s elapsedMs=%d", env.ActiveWindowPid, env.ActiveWindowId, diagnostic.PathKind(folderPath), time.Since(startedAt).Milliseconds()))
		c.api.HideApp(ctx)
		return
	}

	if env.ActiveWindowPid > 0 && window.SelectInFileExplorer(env.ActiveWindowPid, folderPath, env.ActiveWindowTitle, env.ActiveWindowId) {
		c.api.HideApp(ctx)
		return
	}

	c.api.Log(ctx, plugin.LogLevelWarning, fmt.Sprintf("Explorer navigation and selection failed; opening folder through Shell: pid=%d windowId=%q pathKind=%s", env.ActiveWindowPid, env.ActiveWindowId, diagnostic.PathKind(folderPath)))
	shell.Open(folderPath)
	c.api.HideApp(ctx)
}

// navigateFileDialog prefers the in-process Shell browser route and keeps the existing automation path as a compatibility fallback.
func (c *QuickJumpPlugin) navigateFileDialog(ctx context.Context, env plugin.QueryEnv, folderPath string) bool {
	c.quickSwitch.Invalidate()
	return c.performFileDialogNavigation(ctx, env.ActiveWindowId, env.ActiveWindowPid, folderPath)
}

func (c *QuickJumpPlugin) addQuickJumpPath(ctx context.Context, path string) bool {
	path = filepath.Clean(strings.TrimSpace(path))
	if path == "" || !c.isDirPath(path) {
		return false
	}

	paths := c.loadQuickJumpPaths(ctx)
	targetKey := c.normalizePathKey(path)
	for _, item := range paths {
		if c.normalizePathKey(item) == targetKey {
			return false
		}
	}

	paths = append(paths, path)
	if !c.saveQuickJumpPaths(ctx, paths) {
		return false
	}

	return true
}

func (c *QuickJumpPlugin) loadQuickJumpPaths(ctx context.Context) []string {
	raw := c.api.GetSetting(ctx, quickJumpPathsSettingKey)
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}

	var entries []quickJumpPathEntry
	if err := json.Unmarshal([]byte(raw), &entries); err != nil {
		c.api.Log(ctx, plugin.LogLevelError, "Failed to unmarshal quick jump paths: "+diagnostic.ErrorKind(err))
		return []string{}
	}

	result := make([]string, 0, len(entries))
	seen := map[string]bool{}
	for _, entry := range entries {
		path := strings.TrimSpace(entry.Path)
		if path == "" || !isCurrentPlatformQuickJumpPath(path) {
			continue
		}
		path = filepath.Clean(path)
		key := c.normalizePathKey(path)
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, path)
	}

	return result
}

func (c *QuickJumpPlugin) saveQuickJumpPaths(ctx context.Context, paths []string) bool {
	entries := make([]quickJumpPathEntry, 0, len(paths))
	for _, path := range paths {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}
		entries = append(entries, quickJumpPathEntry{
			Path: filepath.Clean(path),
		})
	}

	payload, err := json.Marshal(entries)
	if err != nil {
		c.api.Log(ctx, plugin.LogLevelError, "Failed to marshal quick jump paths: "+diagnostic.ErrorKind(err))
		return false
	}

	c.api.SaveSetting(ctx, quickJumpPathsSettingKey, string(payload), true)
	return true
}

func (c *QuickJumpPlugin) isDirPath(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func (c *QuickJumpPlugin) normalizePathKey(path string) string {
	path = filepath.Clean(path)
	if util.IsWindows() {
		return strings.ToLower(path)
	}
	return path
}

// isCurrentPlatformQuickJumpPath reports whether path uses this OS's path shape
// so cloud-synced entries from another platform stay out of the current list.
func isCurrentPlatformQuickJumpPath(path string) bool {
	path = strings.TrimSpace(path)
	if path == "" {
		return false
	}
	if util.IsWindows() {
		return isWindowsQuickJumpPath(path)
	}
	return isUnixQuickJumpPath(path)
}

func isWindowsQuickJumpPath(path string) bool {
	// VolumeName only recognizes drive letters on Windows, but synced paths can come from any OS.
	if len(path) >= 3 && path[1] == ':' && (path[2] == '\\' || path[2] == '/') {
		return ('A' <= path[0] && path[0] <= 'Z') || ('a' <= path[0] && path[0] <= 'z')
	}
	if filepath.VolumeName(path) != "" {
		return true
	}
	return strings.HasPrefix(path, `\\`) || strings.HasPrefix(filepath.ToSlash(path), "//")
}

func isUnixQuickJumpPath(path string) bool {
	if filepath.VolumeName(path) != "" {
		return false
	}
	normalized := filepath.ToSlash(path)
	if strings.HasPrefix(normalized, "//") {
		return false
	}
	return strings.HasPrefix(path, "/")
}

// mergeCurrentDirectoryResults ranks direct children of currentDir above global
// indexed hits and inserts local matches the index missed. Nested paths keep
// their original global scores so only the folder the user is viewing is boosted.
func mergeCurrentDirectoryResults(indexedResults []plugin.QueryResult, localResults []plugin.QueryResult, currentDir string, normalize func(string) string) []plugin.QueryResult {
	localByPath := make(map[string]plugin.QueryResult, len(localResults))
	for _, item := range localResults {
		localByPath[normalize(item.SubTitle)] = item
	}

	seen := make(map[string]bool, len(indexedResults)+len(localResults))
	results := make([]plugin.QueryResult, 0, len(indexedResults)+len(localResults))
	for _, item := range indexedResults {
		pathKey := normalize(item.SubTitle)
		seen[pathKey] = true
		if !isDirectChildPath(item.SubTitle, currentDir, normalize) {
			results = append(results, item)
			continue
		}

		// Prefer the local row so reveal/select stays in the current folder.
		if localItem, ok := localByPath[pathKey]; ok {
			if item.Score > localItem.Score {
				localItem.Score = item.Score
			}
			localItem.Score = boostCurrentDirectoryScore(localItem.Score)
			results = append(results, markCurrentDirectoryResult(localItem))
			continue
		}

		item.Score = boostCurrentDirectoryScore(item.Score)
		results = append(results, markCurrentDirectoryResult(item))
	}

	for _, item := range localResults {
		pathKey := normalize(item.SubTitle)
		if seen[pathKey] {
			continue
		}
		item.Score = boostCurrentDirectoryScore(item.Score)
		results = append(results, markCurrentDirectoryResult(item))
	}
	return results
}

// boostCurrentDirectoryScore lifts a current-folder hit above every global
// filename match. A weak or negative fuzzy score must not fall back into the
// [1_000_000, 1_999_999] filename band.
func boostCurrentDirectoryScore(score int64) int64 {
	if score < 0 {
		score = 0
	}
	return score + currentDirectoryScoreBoost
}

// markCurrentDirectoryResult labels current-folder hits so they stay visually
// distinct from global indexed results in the same list.
func markCurrentDirectoryResult(result plugin.QueryResult) plugin.QueryResult {
	result.Tails = append([]plugin.QueryResultTail{newCurrentDirectoryTail()}, result.Tails...)
	return result
}

func newCurrentDirectoryTail() plugin.QueryResultTail {
	tail := plugin.NewQueryResultTailText("i18n:plugin_quickjump_result_tail_current_folder")
	tail.Tooltip = "i18n:plugin_quickjump_result_tail_current_folder_tooltip"
	return tail
}

func isDirectChildPath(path string, dir string, normalize func(string) string) bool {
	if strings.TrimSpace(path) == "" || strings.TrimSpace(dir) == "" {
		return false
	}
	parent := filepath.Dir(filepath.Clean(path))
	return normalize(parent) == normalize(filepath.Clean(dir))
}

func parseBoolSettingDefaultTrue(value string) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return true
	}
	parsed, err := strconv.ParseBool(trimmed)
	if err != nil {
		return true
	}
	return parsed
}

func (c *QuickJumpPlugin) isTypeToSearchEnabled() bool {
	return !c.typeToSearchDisabled.Load()
}

func (c *QuickJumpPlugin) isShowDialogSearchHintEnabled() bool {
	return !c.dialogHintDisabled.Load()
}

func (c *QuickJumpPlugin) reloadTypeToSearchSetting(ctx context.Context) {
	enabled := parseBoolSettingDefaultTrue(c.api.GetSetting(ctx, typeToSearchEnabledSettingKey))
	c.typeToSearchDisabled.Store(!enabled)
	setTypeToSearchEnabled(enabled)
}

func (c *QuickJumpPlugin) reloadShowDialogSearchHintSetting(ctx context.Context) {
	enabled := parseBoolSettingDefaultTrue(c.api.GetSetting(ctx, showDialogSearchHintSettingKey))
	c.dialogHintDisabled.Store(!enabled)
	if !enabled {
		overlay.Close(quickJumpDialogHintOverlayName)
	}
}

func (c *QuickJumpPlugin) typeToSearchDebugLog(ctx context.Context, format string, args ...any) {
	// c.api.Log(ctx, plugin.LogLevelDebug, "typeToSearch: "+fmt.Sprintf(format, args...))
}

// registerIntegrationMonitors keeps Explorer/Finder and dialog listeners on while the plugin is enabled.
func (c *QuickJumpPlugin) registerIntegrationMonitors() {
	runtime := c.integrationRuntime.Load()
	if runtime == nil {
		return
	}

	StartExplorerMonitor(runtime.onExplorerActivated, runtime.onDeactivated, runtime.onExplorerKey)
	StartExplorerOpenSaveMonitor(runtime.onDialogActivated, runtime.onDeactivated, runtime.onDialogKey)
}

// stopIntegrationRuntime releases listeners and cancels pending work when the plugin is disabled.
func (c *QuickJumpPlugin) stopIntegrationRuntime() {
	runtime := c.integrationRuntime.Swap(nil)
	if runtime == nil {
		return
	}

	if c.quickSwitch != nil {
		c.quickSwitch.Invalidate()
	}
	setIgnoreMonitoredApp(nil)
	setTypeToSearchEnabled(true)
	StopExplorerMonitor()
	StopExplorerOpenSaveMonitor()
	setExplorerDialogHookEnabled(false)
	setExplorerMonitorLogger(nil)
	overlay.Close(quickJumpDialogHintOverlayName)
	overlay.Close("quickjump_hint")
	c.clearOpenSaveDialogPathCache(0)
	close(runtime.stopCh)
}

// startIntegrationRuntime starts Explorer/Finder and dialog foreground listeners once.
func (c *QuickJumpPlugin) startIntegrationRuntime(ctx context.Context) {
	if c.integrationRuntime.Load() != nil {
		return
	}

	setExplorerMonitorLogger(func(msg string) {
		// Keep window identity transitions visible when diagnosing transient dialogs,
		// without enabling raw-key and per-move monitor logging.
		if strings.HasPrefix(msg, "go activate:") || strings.HasPrefix(msg, "go deactivate:") {
			util.GetLogger().Info(ctx, "Quick Jump monitor: "+msg)
			return
		}
		c.typeToSearchDebugLog(ctx, "%s", msg)
	})
	c.typeToSearchDebugLog(ctx, "start integration runtime")

	runtime := &integrationRuntime{stopCh: make(chan struct{})}
	c.integrationRuntime.Store(runtime)
	setIgnoreMonitoredApp(c.isIgnoredApplicationPid)
	setTypeToSearchEnabled(c.isTypeToSearchEnabled())

	type overlayEventType int
	const (
		overlayEventActivate overlayEventType = iota
		overlayEventDeactivate
		overlayEventKey
		overlayEventOpenDialogSearch
	)

	type overlayEvent struct {
		eventType        overlayEventType
		key              string
		ctx              context.Context
		pid              int
		windowID         string
		isDialog         bool
		previousExplorer *ExplorerWindowRef
	}

	events := make(chan overlayEvent, 64)
	pushEvent := func(ev overlayEvent) {
		select {
		case events <- ev:
		default:
		}
	}

	onActivated := func(pid int) {
		c.typeToSearchDebugLog(ctx, "activated pid=%d", pid)
		pushEvent(overlayEvent{eventType: overlayEventActivate, pid: pid})
	}
	onDialogActivated := func(event OpenSaveDialogActivatedEvent) {
		pushEvent(overlayEvent{
			eventType:        overlayEventActivate,
			pid:              event.Pid,
			windowID:         event.WindowID,
			isDialog:         true,
			previousExplorer: event.PreviousExplorer,
		})
	}
	onDeactivated := func() {
		c.typeToSearchDebugLog(ctx, "deactivated")
		pushEvent(overlayEvent{eventType: overlayEventDeactivate})
	}
	onKey := func(key string) {
		traceCtx := context.WithValue(ctx, util.ContextKeyTraceId, uuid.NewString())
		traceCtx = util.WithCoreSessionContext(traceCtx)
		pushEvent(overlayEvent{eventType: overlayEventKey, key: key, ctx: traceCtx})
	}
	requestDialogSearch := func(hintPid int) {
		traceCtx := context.WithValue(ctx, util.ContextKeyTraceId, uuid.NewString())
		traceCtx = util.WithCoreSessionContext(traceCtx)
		pushEvent(overlayEvent{eventType: overlayEventOpenDialogSearch, ctx: traceCtx, pid: hintPid})
	}
	onDialogKey := func(key string) {
		if key == explorerOpenSearchEventKey {
			requestDialogSearch(0)
			return
		}
		onKey(key)
	}

	go func() {
		var (
			active       bool
			activePid    int
			handoffUntil time.Time
			pending      string
			pendingCtx   context.Context
			explorerShow *common.ShowContext
		)

		inHandoff := func() bool {
			return !handoffUntil.IsZero() && time.Now().Before(handoffUntil)
		}

		changeExplorerQuery := func(localCtx context.Context) {
			if pending == "" {
				return
			}
			if explorerShow == nil {
				return
			}
			c.typeToSearchDebugLog(localCtx, "openExplorerInstance %q", pending)
			plugin.GetPluginManager().GetUI().OpenWoxInstance(localCtx, common.OpenWoxInstanceRequest{
				Role:         common.WoxInstanceRoleSecondary,
				InstanceName: string(common.ShowSourceQuickJump),
				Query: common.PlainQuery{
					QueryId:   uuid.NewString(),
					QueryType: plugin.QueryTypeInput,
					QueryText: pending,
					QueryScope: common.QueryScope{
						Plugins: []common.QueryScopePlugin{{PluginID: quickJumpPluginID}},
					},
				},
				ShowApp: *explorerShow,
			})
		}

		// Open/save dialogs default to the filename input. Keep that native focus
		// intact unless the user explicitly clicks the Wox hint.
		openDialogQuery := func(localCtx context.Context, pid int) {
			if pid <= 0 {
				return
			}
			if isDialog, err := window.IsOpenSaveDialogByPid(pid); err != nil || !isDialog {
				return
			}

			dialogWindowId := GetOpenSaveDialogWindowIdByPid(pid)
			x, y, w, h, ok := GetOpenSaveDialogRectByPid(pid)
			if !ok || w <= 0 || h <= 0 {
				return
			}

			overlay.Close(quickJumpDialogHintOverlayName)
			woxSetting := setting.GetSettingManager().GetWoxSetting(localCtx)
			initialWindowHeight := getExplorerInitialWindowHeight(localCtx)
			position := getExplorerWindowPosition(common.WindowRect{X: x, Y: y, Width: w, Height: h}, woxSetting.AppWidth.Get()/2, initialWindowHeight)
			position.DisplayID = screen.DisplayIDForWindow(dialogWindowId)
			showContext := common.ShowContext{
				HideToolbar:          true,
				QueryBoxAtBottom:     true,
				HideOnBlur:           true,
				ShowSource:           common.ShowSourceQuickJump,
				WindowPosition:       &position,
				WindowPositionHeight: initialWindowHeight,
				WindowWidth:          woxSetting.AppWidth.Get() / 2,
			}
			// Seed the owner before the new session query builds its QueryEnv.
			// Re-probe folder-only so Explorer can filter before async snapshot details finish.
			selectFolder := false
			if isSelectFolder, err := window.IsOpenSaveDialogSelectFolderByPid(pid); err == nil {
				selectFolder = isSelectFolder
			}
			sourceWindow := common.ActiveWindowSnapshot{
				Name:                         dialogWindowTitle(pid, dialogWindowId),
				Pid:                          pid,
				WindowId:                     dialogWindowId,
				IsOpenSaveDialog:             true,
				IsOpenSaveDialogSelectFolder: selectFolder,
			}
			ui.GetUIManager().SeedActiveWindowSnapshotForQuery(sourceWindow)
			showContext.RestoreWindow = &sourceWindow
			plugin.GetPluginManager().GetUI().OpenWoxInstance(localCtx, common.OpenWoxInstanceRequest{
				Role:         common.WoxInstanceRoleSecondary,
				InstanceName: string(common.ShowSourceQuickJump),
				Query: common.PlainQuery{
					QueryId:   uuid.NewString(),
					QueryType: plugin.QueryTypeInput,
					QueryScope: common.QueryScope{
						Plugins: []common.QueryScopePlugin{{PluginID: quickJumpPluginID}},
					},
				},
				ShowApp: showContext,
			})
		}

		showDialogHint := func(localCtx context.Context, pid int, dialogWindowId string) {
			if pid <= 0 || c.isIgnoredApplicationPid(pid) {
				return
			}
			title := dialogWindowTitle(pid, dialogWindowId)
			// Prefetch dialog path even when the hint bar is hidden so Ctrl+G/Cmd+G stays responsive.
			c.prefetchOpenSaveDialogPath(localCtx, pid, title, dialogWindowId)
			if !c.isShowDialogSearchHintEnabled() {
				overlay.Close(quickJumpDialogHintOverlayName)
				return
			}
			messageKey := "plugin_quickjump_hint_message_dialog"
			// The old Windows renderer accepted points; DirectWrite uses DIPs.
			fontSize := float32(10.0 * 96.0 / 72.0)
			if util.IsMacOS() {
				messageKey = "plugin_quickjump_hint_message_dialog_macos"
				fontSize = 12
			}

			util.GetLogger().Info(localCtx, fmt.Sprintf("Explorer dialog hint: pid=%d dialogWindowId=%q", pid, dialogWindowId))
			textoverlay.Show(textoverlay.Options{
				Window: overlay.WindowOptions{
					ID:                  quickJumpDialogHintOverlayName,
					StickyWindowPid:     pid,
					Anchor:              overlay.AnchorBelowCenter,
					Topmost:             true,
					StickyWindowId:      dialogWindowId,
					CloseWhenStickyLost: true,
					MaxWidth:            500,
				},
				Message:  c.api.GetTranslation(localCtx, messageKey),
				FontSize: fontSize,
				OnClick: func() bool {
					// Opening search closes this overlay. Let the monitor handle the
					// handoff after the pointer callback releases the UI thread.
					requestDialogSearch(pid)
					return true
				},
			})
		}

		showOverlay := func(localCtx context.Context) bool {
			overlay.Close(quickJumpDialogHintOverlayName)
			if activePid <= 0 || window.GetActiveWindowPid() != activePid {
				c.typeToSearchDebugLog(localCtx, "showOverlay skipped (foreground pid no longer matches explorer pid=%d)", activePid)
				return false
			}
			sourceWindow := common.ActiveWindowSnapshot{
				Name:     window.GetActiveWindowName(),
				Pid:      activePid,
				WindowId: window.GetActiveWindowId(),
			}
			if isDialog, err := window.IsOpenSaveDialogByPid(activePid); err == nil && isDialog {
				sourceWindow.IsOpenSaveDialog = true
				if selectFolder, err := window.IsOpenSaveDialogSelectFolderByPid(activePid); err == nil {
					sourceWindow.IsOpenSaveDialogSelectFolder = selectFolder
				}
			}
			x, y, w, h, ok := GetActiveExplorerRect()
			if !ok {
				x, y, w, h, ok = GetActiveDialogRect()
				if !ok {
					c.typeToSearchDebugLog(localCtx, "showOverlay skipped (no active explorer/dialog rect)")
					return false
				}
			}
			if w <= 0 || h <= 0 {
				c.typeToSearchDebugLog(localCtx, "showOverlay skipped (invalid rect w=%d h=%d)", w, h)
				return false
			}
			c.typeToSearchDebugLog(localCtx, "showOverlay explorerRect=(%d,%d,%d,%d)", x, y, w, h)
			woxSetting := setting.GetSettingManager().GetWoxSetting(localCtx)
			initialWindowHeight := getExplorerInitialWindowHeight(localCtx)
			position := getExplorerWindowPosition(common.WindowRect{X: x, Y: y, Width: w, Height: h}, woxSetting.AppWidth.Get()/2, initialWindowHeight)
			position.DisplayID = screen.DisplayIDForWindow(sourceWindow.WindowId)
			showContext := common.ShowContext{
				HideToolbar:          true,
				QueryBoxAtBottom:     true,
				HideOnBlur:           true,
				ShowSource:           common.ShowSourceQuickJump,
				WindowPosition:       &position,
				WindowPositionHeight: initialWindowHeight,
				WindowWidth:          woxSetting.AppWidth.Get() / 2,
				RestoreWindow:        &sourceWindow,
			}
			ui.GetUIManager().SeedActiveWindowSnapshotForQuery(sourceWindow)
			explorerShow = &showContext
			changeExplorerQuery(localCtx)
			return true
		}

		var handoffTimer *time.Timer
		var handoffC <-chan time.Time
		var dialogHintCloseTimer *time.Timer
		var dialogHintCloseC <-chan time.Time
		stopHandoffTimer := func() {
			if handoffTimer != nil {
				handoffTimer.Stop()
				handoffTimer = nil
			}
			handoffC = nil
		}
		stopDialogHintCloseTimer := func() {
			if dialogHintCloseTimer != nil {
				dialogHintCloseTimer.Stop()
				dialogHintCloseTimer = nil
			}
			dialogHintCloseC = nil
		}
		scheduleDialogHintClose := func() {
			stopDialogHintCloseTimer()
			dialogHintCloseTimer = time.NewTimer(quickJumpDialogHintCloseDelay)
			dialogHintCloseC = dialogHintCloseTimer.C
		}

		resetState := func() {
			handoffUntil = time.Time{}
			pending = ""
			pendingCtx = nil
			explorerShow = nil
			stopHandoffTimer()
		}

		beginHandoff := func() {
			// Brief raw-key capture window after opening the explorer secondary.
			// Focus handoff is not atomic, so fast typing can still arrive here
			// before the launcher text input is ready.
			handoffUntil = time.Now().Add(350 * time.Millisecond)
			stopHandoffTimer()
			handoffTimer = time.NewTimer(350 * time.Millisecond)
			handoffC = handoffTimer.C
		}

		for {
			select {
			case <-runtime.stopCh:
				stopHandoffTimer()
				stopDialogHintCloseTimer()
				return
			case ev := <-events:
				if c.integrationRuntime.Load() != runtime {
					stopHandoffTimer()
					stopDialogHintCloseTimer()
					return
				}
				switch ev.eventType {
				case overlayEventActivate:
					c.typeToSearchDebugLog(ctx, "event activate active=%v handoff=%v pending=%q", active, inHandoff(), pending)
					stopDialogHintCloseTimer()
					active = true
					activePid = ev.pid
					if ev.isDialog {
						if c.isIgnoredApplicationPid(ev.pid) {
							overlay.Close(quickJumpDialogHintOverlayName)
							util.GetLogger().Info(ctx, fmt.Sprintf("Quick Jump monitor: application excluded pid=%d", ev.pid))
						} else {
							c.requestQuickSwitch(ctx, OpenSaveDialogActivatedEvent{
								Pid:              ev.pid,
								WindowID:         ev.windowID,
								PreviousExplorer: ev.previousExplorer,
							})
							showDialogHint(ctx, ev.pid, ev.windowID)
						}
					} else {
						overlay.Close(quickJumpDialogHintOverlayName)
					}
					// Keep pending keys during focus handoff; ShowApp can churn
					// activation before fast-typed keys are pushed to the UI.
					if !inHandoff() {
						resetState()
					}
				case overlayEventDeactivate:
					c.typeToSearchDebugLog(ctx, "event deactivate active=%v handoff=%v pending=%q", active, inHandoff(), pending)
					active = false
					activePid = 0
					c.quickSwitch.Invalidate()
					if util.IsWindows() {
						// Closing the secondary can briefly report another foreground window
						// before the dialog focus retry succeeds. Keep the existing hint alive
						// through that handoff so it does not close and recreate visibly.
						scheduleDialogHintClose()
					} else {
						overlay.Close(quickJumpDialogHintOverlayName)
					}
					if !inHandoff() {
						resetState()
					}
				case overlayEventOpenDialogSearch:
					localCtx := ev.ctx
					if localCtx == nil {
						localCtx = ctx
					}
					if active && activePid > 0 && (ev.pid == 0 || ev.pid == activePid) && !c.isIgnoredApplicationPid(activePid) {
						openDialogQuery(localCtx, activePid)
					}
				case overlayEventKey:
					localCtx := ev.ctx
					if localCtx == nil {
						localCtx = ctx
					}
					if !c.isTypeToSearchEnabled() {
						resetState()
						continue
					}
					if c.isIgnoredApplicationPid(activePid) {
						c.typeToSearchDebugLog(localCtx, "ignore key=%q from ignored app pid=%d", ev.key, activePid)
						continue
					}
					handoff := inHandoff()
					c.typeToSearchDebugLog(localCtx, "event key=%q active=%v handoff=%v pending=%q", ev.key, active, handoff, pending)
					if (!active && !handoff) || ev.key == "" {
						c.typeToSearchDebugLog(localCtx, "ignore key=%q active=%v handoff=%v", ev.key, active, handoff)
						continue
					}
					if pendingCtx == nil {
						pendingCtx = localCtx
						c.typeToSearchDebugLog(pendingCtx, "begin key=%q", ev.key)
					}
					pending += strings.ToLower(ev.key)
					c.typeToSearchDebugLog(pendingCtx, "pending=%q", pending)
					if handoff {
						changeExplorerQuery(localCtx)
						beginHandoff()
						continue
					}
					if !showOverlay(pendingCtx) {
						c.typeToSearchDebugLog(pendingCtx, "showOverlay failed")
						resetState()
						continue
					}
					beginHandoff()
				}
			case <-handoffC:
				resetState()
			case <-dialogHintCloseC:
				dialogHintCloseTimer = nil
				dialogHintCloseC = nil
				overlay.Close(quickJumpDialogHintOverlayName)
			}
		}
	}()

	runtime.onExplorerActivated = onActivated
	runtime.onDialogActivated = onDialogActivated
	runtime.onDeactivated = onDeactivated
	runtime.onExplorerKey = onKey
	runtime.onDialogKey = onDialogKey
	setExplorerDialogHookEnabled(true)
	c.registerIntegrationMonitors()
}

// dialogWindowTitle prefers the captured HWND. Own-process pickers share
// Wox's PID with Settings and Overlay, so a PID title walk can pick the wrong window.
func dialogWindowTitle(pid int, dialogWindowId string) string {
	title := window.GetWindowNameByPid(pid)
	if dialogWindowId == "" {
		return title
	}
	managed, err := window.GetManagedWindow(dialogWindowId, pid, "")
	if err != nil || strings.TrimSpace(managed.Title) == "" {
		return title
	}
	return managed.Title
}

func getExplorerInitialWindowHeight(ctx context.Context) int {
	theme := ui.GetUIManager().GetCurrentTheme(ctx)
	// Explorer overlays position Wox before UI paints the query box. Using
	// the shared density helper keeps compact and comfortable launcher sizes from
	// appearing offset while preserving theme padding exactly as before.
	queryBoxHeight := ui.DensityQueryBoxBaseHeight(ctx) + theme.AppPaddingTop + theme.AppPaddingBottom
	if queryBoxHeight <= 0 {
		queryBoxHeight = 80
	}
	return queryBoxHeight
}

func getExplorerWindowPosition(anchorRect common.WindowRect, windowWidth int, windowHeight int) common.WindowPosition {
	const margin = 20

	x := anchorRect.X + anchorRect.Width - windowWidth - margin
	if x < anchorRect.X+10 {
		x = anchorRect.X + 10
	}

	y := anchorRect.Y + anchorRect.Height - windowHeight - margin
	if y < anchorRect.Y+10 {
		y = anchorRect.Y + 10
	}

	return common.WindowPosition{X: x, Y: y}
}
