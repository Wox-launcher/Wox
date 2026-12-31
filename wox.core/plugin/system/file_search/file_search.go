package system

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"wox/common"
	"wox/common/icons"
	"wox/plugin"
	"wox/plugin/system/file_search/indexpolicy"
	"wox/setting"
	"wox/setting/definition"
	"wox/setting/validator"
	"wox/util"
	"wox/util/clipboard"
	"wox/util/diagnostic"
	"wox/util/filesearch"
	"wox/util/filesearchservice"
	filesearchservicemgr "wox/util/filesearchservice/manager"
	"wox/util/nativecontextmenu"
	"wox/util/pathquery"
	"wox/util/permission"
	"wox/util/recentfiles"
	"wox/util/shell"
	"wox/util/trash"
)

var fileIcon = icons.Get(icons.PluginFile)

const (
	PluginID                  = common.FileSearchPluginID
	ToolSearch                = "search"
	ToolSearchEntryTypeFolder = "folder"
)

// FileSearchToolResult is the public search hit returned by the search tool.
type FileSearchToolResult struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	IsDir bool   `json:"isDir"`
	Score int64  `json:"score"`
}

const fileRootsSettingKey = "roots"
const contentRootsSettingKey = "contentRoots"
const fileIgnorePatternsSettingKey = "ignorePatterns"
const fileSkipHiddenFilesSettingKey = "skipHiddenFiles"
const fileShowPreviewSettingKey = "showPreview"
const fileGlobalResultLimitSettingKey = "globalResultLimit"
const fileSearchToolbarMsgID = "file-search-status"
const fileSearchStatusCommand = "status"

// Content search setting keys.
const contentSearchEnabledKey = "contentSearchEnabled"
const contentSearchExtensionsKey = "contentSearchExtensions"
const fileIndexStatsSettingKey = "indexStats"
const fileIndexServiceSettingKey = "indexService"

const contentSearchToolbarMsgID = "file-search-content-status"

const (
	slowFileSearchQueryThresholdMs   int64 = 40
	slowFileSearchStageThresholdMs   int64 = 15
	incrementalToolbarMinimumShowMs  int64 = 1000
	fullIndexCompletionToolbarHoldMs int64 = 1000 * 5
	contentCrawlDebounceWindow             = 1 * time.Second
	toolbarActivityPathMaxChars            = 42
	toolbarErrorReasonMaxChars             = 28
	fileSearchResultLimit                  = 100
	fileSearchGlobalResultLimit            = 5
	fileSearchContentResultLimit           = 20
	fileSearchRecentResultLimit            = 50
	fileSearchRecentCandidateLimit         = 80
	fileSearchRefinedCandidateLimit        = 300
	fileSearchRecentCacheTTL               = 2 * time.Second
	fileSearchRecentWarmDelay              = 1500 * time.Millisecond
)

// listRecentFilesFn is the OS recent-file lookup so tests can inject fixtures
// without touching Spotlight, Windows Recent, or recently-used.xbel.
var listRecentFilesFn = recentfiles.List

// executeFileIndexServiceFn lets lifecycle tests avoid the machine-wide service.
var executeFileIndexServiceFn = filesearchservicemgr.Execute

const (
	fileSearchTypeRefinementKey     = "file_type"
	fileSearchTypeRefinementAll     = "all"
	fileSearchTypeRefinementFile    = "file"
	fileSearchTypeRefinementFolder  = "folder"
	fileSearchTypeRefinementContent = "content"
)

type fileRootSetting struct {
	Path string `json:"Path"`
}

type fileIgnorePatternSetting struct {
	Pattern string `json:"Pattern"`
}

func init() {
	plugin.AllSystemPlugin = append(plugin.AllSystemPlugin, &FileSearchPlugin{})
}

type FileSearchPlugin struct {
	api                      plugin.API
	engine                   *filesearch.Engine
	indexPolicy              *fileSearchIndexPolicy
	unsubscribeStatusChange  func()
	toolbarMsgStateMu        sync.Mutex
	lastToolbarMsgSignature  string
	toolbarQueryActive       bool
	toolbarRevision          uint64
	contentToolbarMsg        *plugin.ToolbarMsg
	contentToolbarGeneration uint64
	serviceUpdateStatus      filesearchservice.Status
	completionHoldUntilMs    int64
	completionHoldGeneration int64
	contentSearchStateMu     sync.Mutex
	contentSearchGeneration  int64
	contentCrawlCancel       context.CancelFunc
	contentCrawlTimer        *time.Timer
	contentCrawlPending      bool
	contentCrawlPendingGen   int64
	contentCrawlRunning      bool
	contentCrawlRunningGen   int64
	contentCrawlStopped      chan struct{}
	rootsSyncMu              sync.Mutex
	serviceSyncMu            sync.Mutex
	rootsSyncGeneration      atomic.Int64
	recentCacheMu            sync.Mutex
	recentCacheItems         []filesearch.SearchResult
	recentCacheOSCount       int
	recentCacheSkipHidden    bool
	recentCacheExpiresAt     time.Time
	recentWarmCancel         context.CancelFunc
}

func (c *FileSearchPlugin) invalidateRecentFilesCache() {
	c.recentCacheMu.Lock()
	c.recentCacheItems = nil
	c.recentCacheOSCount = 0
	c.recentCacheExpiresAt = time.Time{}
	c.recentCacheMu.Unlock()
}

func (c *FileSearchPlugin) CheckAfterWake(ctx context.Context) {
	if c.engine != nil {
		c.engine.CheckAfterWake(ctx)
	}
}

// ReleasePreparedSearchText returns clean index pages and drops derived search
// data on long hides. The durable index stays mapped across searches.
func (c *FileSearchPlugin) ReleasePreparedSearchText() {
	if c.engine != nil {
		if err := c.engine.ReleaseIdleMemory(); err != nil {
			util.GetLogger().Warn(context.Background(), "filesearch idle memory release: "+diagnostic.ErrorKind(err))
		}
	}
}

type fileSearchQueryDiagnostics struct {
	toolbarElapsedMs int64
	searchElapsedMs  int64
	buildElapsedMs   int64
	statElapsedMs    int64
	statCount        int
	statMissCount    int
	directoryCount   int
	thumbnailCount   int
}

func (c *FileSearchPlugin) GetMetadata() plugin.Metadata {
	return plugin.Metadata{
		Id:            PluginID,
		Name:          "i18n:plugin_file_plugin_name",
		Author:        "Wox Launcher",
		Website:       plugin.SystemPluginGuideBaseURL + "/guide/plugins/system/file.html",
		Version:       "1.0.0",
		MinWoxVersion: "2.0.0",
		Runtime:       "Go",
		Description:   "i18n:plugin_file_plugin_description",
		Icon:          fileIcon.String(),
		Entry:         "",
		TriggerKeywords: []string{
			"*",
			"f",
		},
		DefaultQueryHint: &common.QueryHint{
			Highlights: []common.QueryHighlight{{
				// Consume quoted text (including unfinished input) without capturing it.
				Pattern: `(?i)"[^"]*"?|(?:^|[[:space:]])((?:in|parent|ext|size|dm|file|folder|!?(?:regex|re)):)`,
				Group:   1,
				Kind:    common.QueryHighlightKeyword,
			}},
		},
		SupportedOS: []string{
			"Windows",
			"Macos",
			"Linux",
		},
		Features: []plugin.MetadataFeature{
			{Name: plugin.MetadataFeatureDisableAutoCommandHint},
		},
		SettingDefinitions: definition.PluginSettingDefinitions{
			{
				Type:  definition.PluginSettingDefinitionTypeDynamic,
				Value: &definition.PluginSettingValueDynamic{Key: fileIndexServiceSettingKey},
			},
			{
				Type:               definition.PluginSettingDefinitionTypeTable,
				IsPlatformSpecific: true,
				Value: &definition.PluginSettingValueTable{
					Key:          fileRootsSettingKey,
					DefaultValue: defaultFileSearchRootPathsJSON(),
					Title:        "i18n:plugin_file_setting_roots_title",
					Tooltip:      "i18n:plugin_file_setting_roots_tooltip",
					Columns: []definition.PluginSettingValueTableColumn{
						{
							Key:   "Path",
							Label: "i18n:plugin_file_setting_root_path",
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
				Type: definition.PluginSettingDefinitionTypeCheckBox,
				Value: &definition.PluginSettingValueCheckBox{
					Key:          fileSkipHiddenFilesSettingKey,
					Label:        "i18n:plugin_file_setting_skip_hidden_files_label",
					Tooltip:      "i18n:plugin_file_setting_skip_hidden_files_tooltip",
					DefaultValue: "true",
				},
			},
			{
				Type: definition.PluginSettingDefinitionTypeCheckBox,
				Value: &definition.PluginSettingValueCheckBox{
					Key:          fileShowPreviewSettingKey,
					Label:        "i18n:plugin_file_setting_show_preview_label",
					Tooltip:      "i18n:plugin_file_setting_show_preview_tooltip",
					DefaultValue: "true",
				},
			},
			{
				Type: definition.PluginSettingDefinitionTypeTextBox,
				Value: &definition.PluginSettingValueTextBox{
					Key:          fileGlobalResultLimitSettingKey,
					Label:        "i18n:plugin_file_setting_global_result_limit_label",
					Tooltip:      "i18n:plugin_file_setting_global_result_limit_tooltip",
					DefaultValue: strconv.Itoa(fileSearchGlobalResultLimit),
					Validators: []validator.PluginSettingValidator{
						{
							Type:  validator.PluginSettingValidatorTypeNotEmpty,
							Value: &validator.PluginSettingValidatorNotEmpty{},
						},
						{
							Type: validator.PluginSettingValidatorTypeIsNumber,
							Value: &validator.PluginSettingValidatorIsNumber{
								IsInteger: true,
							},
						},
					},
				},
			},
			{
				Type:               definition.PluginSettingDefinitionTypeTable,
				IsPlatformSpecific: true,
				Value: &definition.PluginSettingValueTable{
					Key:          fileIgnorePatternsSettingKey,
					DefaultValue: defaultFileSearchIgnorePatternsJSON(),
					Title:        "i18n:plugin_file_setting_ignore_patterns_title",
					Tooltip:      "i18n:plugin_file_setting_ignore_patterns_tooltip",
					Columns: []definition.PluginSettingValueTableColumn{
						{
							Key:     "Pattern",
							Label:   "i18n:plugin_file_setting_ignore_pattern",
							Tooltip: "i18n:plugin_file_setting_ignore_pattern_tooltip",
							Type:    definition.PluginSettingValueTableColumnTypeText,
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
			// Content search settings.
			{
				Type: definition.PluginSettingDefinitionTypeHead,
				Value: &definition.PluginSettingValueHead{
					Content: "i18n:plugin_file_setting_content_search_head",
				},
			},
			{
				Type: definition.PluginSettingDefinitionTypeCheckBox,
				Value: &definition.PluginSettingValueCheckBox{
					Key:          contentSearchEnabledKey,
					Label:        "i18n:plugin_file_setting_content_search_enabled",
					Tooltip:      "i18n:plugin_file_setting_content_search_enabled_tooltip",
					DefaultValue: "false",
				},
			},
			{
				Type:               definition.PluginSettingDefinitionTypeTable,
				IsPlatformSpecific: true,
				Value: &definition.PluginSettingValueTable{
					Key:          contentRootsSettingKey,
					DefaultValue: defaultFileSearchRootPathsJSON(),
					Title:        "i18n:plugin_file_setting_content_roots_title",
					Tooltip:      "i18n:plugin_file_setting_content_roots_tooltip",
					Columns: []definition.PluginSettingValueTableColumn{
						{
							Key:   "Path",
							Label: "i18n:plugin_file_setting_root_path",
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
				Type: definition.PluginSettingDefinitionTypeTable,
				Value: &definition.PluginSettingValueTable{
					Key:          contentSearchExtensionsKey,
					DefaultValue: defaultContentSearchExtensionsJSON(),
					Title:        "i18n:plugin_file_setting_content_extensions",
					Tooltip:      "i18n:plugin_file_setting_content_extensions_tooltip",
					Columns: []definition.PluginSettingValueTableColumn{
						{
							Key:   "Extension",
							Label: "i18n:plugin_file_setting_content_extension",
							Type:  definition.PluginSettingValueTableColumnTypeText,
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
				Type: definition.PluginSettingDefinitionTypeDynamic,
				Value: &definition.PluginSettingValueDynamic{
					Key: fileIndexStatsSettingKey,
				},
			},
		},
	}
}

func (c *FileSearchPlugin) Init(ctx context.Context, initParams plugin.InitParams) {
	c.api = initParams.API
	c.api.OnGetDynamicSetting(ctx, c.dynamicIndexStatsSetting)
	c.indexPolicy = newFileSearchIndexPolicy()
	c.indexPolicy.SetIgnorePatterns(c.getConfiguredIgnorePatternValues(ctx))
	c.indexPolicy.SetSkipHiddenFiles(c.getConfiguredSkipHiddenFiles(ctx))

	if runtime.GOOS == "windows" {
		filesearchservicemgr.GetStatus()
	}
	serviceRunning := runtime.GOOS == "windows" && filesearchservice.IsRunning()
	engine, initErr := filesearch.NewEngineWithOptions(ctx, filesearch.EngineOptions{
		Policy:        c.indexPolicy.toFilesearchPolicy(),
		SkipNameIndex: serviceRunning && !c.isContentSearchEnabled(ctx),
	})
	if initErr != nil {
		c.api.Log(ctx, plugin.LogLevelError, "file search initialization failed: "+diagnostic.ErrorKind(initErr))
		return
	}
	c.engine = engine
	c.api.Log(ctx, plugin.LogLevelInfo, "File search engine initialized")
	c.api.RegisterPluginTool(ctx, plugin.RegisterPluginToolOption{
		Tool: plugin.PluginToolDescriptor{
			Name:        ToolSearch,
			Description: "i18n:plugin_file_tool_search",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query":      map[string]any{"type": "string"},
					"entry_type": map[string]any{"type": "string", "enum": []any{ToolSearchEntryTypeFolder}},
				},
				"required": []any{"query"},
			},
			OutputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"results": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"path":  map[string]any{"type": "string"},
								"name":  map[string]any{"type": "string"},
								"isDir": map[string]any{"type": "boolean"},
								"score": map[string]any{"type": "integer"},
							},
							"required": []any{"path", "name", "isDir", "score"},
						},
					},
				},
				"required": []any{"results"},
			},
			Annotations: plugin.PluginToolAnnotations{ReadOnly: true, Idempotent: true},
		},
		Handler: c.searchTool,
	})
	c.unsubscribeStatusChange = c.engine.OnStatusChanged(func(status filesearch.StatusSnapshot) {
		c.handleStatusChanged(status)
	})
	if util.IsDev() {
		// Feature addition: expose a dev-only diagnostic command for live File
		// Search triage. Runtime commands keep this out of production builds while
		// making the `status` command discoverable during local debugging sessions.
		c.api.RegisterQueryCommands(ctx, []plugin.MetadataCommand{
			{Command: fileSearchStatusCommand, Description: "File Search internal status"},
		})
	}

	// Sync toolbar state once when the session enters file-search query mode because
	// the previous per-keystroke refresh forced a synchronous UI round-trip on every
	// Query() call even though later status changes already arrive through events.
	// Enter-time sync keeps the initial state correct and lets inactive sessions rely
	// on manager-side ignore behavior instead of blocking every search.
	c.api.OnEnterPluginQuery(ctx, func(ctx context.Context) {
		c.enterToolbarQuery()
		if runtime.GOOS == "windows" {
			c.refreshServiceUpdateNotice(ctx, filesearchservicemgr.GetStatus())
		}
		c.syncToolbarMsg(ctx, false)
	})
	c.api.OnLeavePluginQuery(ctx, func(ctx context.Context) {
		// Reset the local de-duplication state when the file-search query session ends.
		// The manager already clears the visible toolbar msg on leave, so keeping the
		// old signature here would incorrectly suppress the first toolbar refresh when
		// the user enters file-search again during the same indexing run.
		c.resetToolbarMsgState()
	})

	if runtime.GOOS == "windows" && !util.IsTestMode() {
		warmCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
		c.recentCacheMu.Lock()
		if c.recentWarmCancel != nil {
			c.recentWarmCancel()
		}
		c.recentWarmCancel = cancel
		c.recentCacheMu.Unlock()
		util.Go(warmCtx, "warm windows recent files cache", func() {
			timer := time.NewTimer(fileSearchRecentWarmDelay)
			defer timer.Stop()
			select {
			case <-warmCtx.Done():
				return
			case <-timer.C:
			}
			// Pre-populate recentfiles COM/OLE caches shortly after startup so the
			// first `f ` query avoids the ~400ms cold parse stall.
			_, _ = listRecentFilesFn(warmCtx, recentfiles.ListOption{Limit: fileSearchRecentCandidateLimit})
		})
	}

	c.syncUserRoots(ctx)
	if runtime.GOOS == "windows" {
		util.Go(ctx, "auto-update file index service", func() {
			status := filesearchservicemgr.GetStatus()
			c.refreshServiceUpdateNotice(ctx, status)
			if status.State != filesearchservice.StateUpdateReady {
				return
			}
			util.GetLogger().Info(ctx, fmt.Sprintf("updating file index service from %s to %s", status.InstalledVersion, status.EmbeddedVersion))
			if err := filesearchservicemgr.Execute(ctx, "update"); err != nil {
				util.GetLogger().Warn(ctx, "failed to update file index service automatically: "+diagnostic.ErrorKind(err))
				return
			}
			c.serviceSyncMu.Lock()
			defer c.serviceSyncMu.Unlock()
			generation := c.nextContentSearchGeneration()
			c.stopContentCrawlWork()
			defer c.requestContentCrawl(ctx, generation)
			if err := c.engine.RefreshNativeNameIndex(ctx); err != nil {
				util.GetLogger().Warn(ctx, "updated file index service could not start its source: "+diagnostic.ErrorKind(err))
				return
			}
			if !c.isContentSearchEnabled(ctx) {
				c.engine.DisableLocalNameIndex()
			} else {
				c.syncUserRoots(ctx)
			}
			util.GetLogger().Info(ctx, "file index service updated automatically to "+status.EmbeddedVersion)
			c.refreshServiceUpdateNotice(ctx, filesearchservicemgr.GetStatus())
		})
	}

	// Initialize content index if enabled. Full crawl requests are debounced and
	// serialized; the incremental hook is installed before the crawl so changes
	// arriving during a long catch-up pass are not lost.
	if c.isContentSearchEnabled(ctx) {
		generation := c.nextContentSearchGeneration()
		c.requestContentCrawl(ctx, generation)
	} else if err := c.engine.ResetContentIndex(ctx); err != nil {
		c.api.Log(ctx, plugin.LogLevelWarning, fmt.Sprintf("failed to remove disabled content search database: %s", diagnostic.ErrorKind(err)))
	}

	c.api.OnSettingChanged(ctx, func(callbackCtx context.Context, key string, value string) {
		if key == fileRootsSettingKey {
			c.syncUserRoots(callbackCtx)
			return
		}
		if key == contentRootsSettingKey {
			c.syncUserRoots(callbackCtx)
			c.onContentPolicyChanged(callbackCtx)
			return
		}
		if key == fileIgnorePatternsSettingKey {
			c.serviceSyncMu.Lock()
			defer c.serviceSyncMu.Unlock()
			c.syncIgnorePatterns(callbackCtx)
			if c.usesServiceFilenameIndex() {
				c.syncUserRoots(callbackCtx)
			}
			c.onFileSearchPolicyChanged(callbackCtx)
			return
		}
		if key == fileSkipHiddenFilesSettingKey {
			c.syncSkipHiddenFiles(callbackCtx)
			c.invalidateRecentFilesCache()
			c.onFileSearchPolicyChanged(callbackCtx)
			return
		}
		if key == contentSearchEnabledKey {
			if value == "true" {
				c.engine.EnableLocalNameIndex(callbackCtx)
				c.syncUserRoots(callbackCtx)
				generation := c.nextContentSearchGeneration()
				c.requestContentCrawl(callbackCtx, generation)
			} else {
				c.nextContentSearchGeneration()
				c.stopContentCrawlWork()
				if err := c.engine.ResetContentIndex(callbackCtx); err != nil {
					c.api.Log(callbackCtx, plugin.LogLevelWarning, fmt.Sprintf("failed to remove content search database: %s", diagnostic.ErrorKind(err)))
				}
				c.clearContentToolbarMsg(callbackCtx, 0)
				c.syncUserRoots(callbackCtx)
			}
			return
		}
		if key == contentSearchExtensionsKey {
			c.onContentPolicyChanged(callbackCtx)
			return
		}
	})

	c.api.OnUnload(ctx, func(ctx context.Context) {
		c.recentCacheMu.Lock()
		warmCancel := c.recentWarmCancel
		c.recentWarmCancel = nil
		c.recentCacheItems = nil
		c.recentCacheOSCount = 0
		c.recentCacheExpiresAt = time.Time{}
		c.recentCacheMu.Unlock()
		if warmCancel != nil {
			warmCancel()
		}
		c.resetToolbarMsgState()
		c.nextContentSearchGeneration()
		c.stopContentCrawlWork()
		if c.unsubscribeStatusChange != nil {
			c.unsubscribeStatusChange()
			c.unsubscribeStatusChange = nil
		}
		if c.engine != nil {
			_ = c.engine.Close()
		}
		c.api.ClearToolbarMsg(ctx, contentSearchToolbarMsgID)
	})
}

// HandleSettingAction runs lifecycle operations exposed by the File Search service row.
func (c *FileSearchPlugin) HandleSettingAction(ctx context.Context, actionID string) error {
	if err := executeFileIndexServiceFn(ctx, actionID); err != nil {
		return err
	}
	// Successful install/update uses the embedded version; uninstall removes the opt-in.
	c.refreshServiceUpdateNotice(ctx, filesearchservice.Status{})
	if c.engine == nil {
		return nil
	}
	// The UI can publish service readiness before local scanners finish stopping.
	// Its action context is cancelled on return, so background work needs its own lifetime.
	backgroundCtx := context.WithoutCancel(ctx)
	util.Go(backgroundCtx, "sync file search after service action", func() {
		c.serviceSyncMu.Lock()
		defer c.serviceSyncMu.Unlock()
		generation := c.nextContentSearchGeneration()
		c.stopContentCrawlWork()
		defer c.requestContentCrawl(backgroundCtx, generation)
		// Reconcile current state instead of replaying a stale start/uninstall action.
		if err := c.engine.RefreshNativeNameIndex(backgroundCtx); err != nil {
			util.GetLogger().Warn(backgroundCtx, "file search native source refresh failed: "+diagnostic.ErrorKind(err))
			c.engine.EnableLocalNameIndex(backgroundCtx)
			c.syncUserRoots(backgroundCtx)
			return
		}
		if !filesearchservice.IsRunning() || c.isContentSearchEnabled(backgroundCtx) {
			c.engine.EnableLocalNameIndex(backgroundCtx)
		} else {
			c.engine.DisableLocalNameIndex()
		}
		c.syncUserRoots(backgroundCtx)
	})
	return nil
}

// fileIndexServiceSetting maps current SCM state into the Windows-only settings row.
func (c *FileSearchPlugin) fileIndexServiceSetting() definition.PluginSettingDefinitionItem {
	if runtime.GOOS != "windows" {
		return definition.PluginSettingDefinitionItem{}
	}
	status := filesearchservicemgr.GetStatus()
	value := &definition.PluginSettingValueService{
		Key: fileIndexServiceSettingKey, Title: "i18n:plugin_file_setting_service_title", Description: "i18n:plugin_file_setting_service_description",
		Detail: status.InstalledVersion,
	}
	switch status.State {
	case filesearchservice.StateNotInstalled:
		value.Status = "i18n:plugin_file_setting_service_not_installed"
		value.Actions = []definition.PluginSettingValueServiceAction{{ID: "install", Label: "i18n:plugin_file_setting_service_install", Primary: true, Enabled: true}}
	case filesearchservice.StateRunning:
		value.Status = "i18n:plugin_file_setting_service_running"
		value.Actions = []definition.PluginSettingValueServiceAction{{ID: "uninstall", Label: "i18n:plugin_file_setting_service_uninstall", Danger: true, Enabled: true}}
	case filesearchservice.StateStopped:
		value.Status = "i18n:plugin_file_setting_service_stopped"
		value.Actions = []definition.PluginSettingValueServiceAction{{ID: "start", Label: "i18n:plugin_file_setting_service_start", Primary: true, Enabled: true}, {ID: "uninstall", Label: "i18n:plugin_file_setting_service_uninstall", Danger: true, Enabled: true}}
	case filesearchservice.StateUpdateReady:
		value.Status = "i18n:plugin_file_setting_service_update_ready"
		value.Detail = status.InstalledVersion + " → " + status.EmbeddedVersion
		value.Actions = []definition.PluginSettingValueServiceAction{{ID: "update", Label: "i18n:plugin_file_setting_service_update", Primary: true, Enabled: true}, {ID: "uninstall", Label: "i18n:plugin_file_setting_service_uninstall", Danger: true, Enabled: true}}
	case filesearchservice.StateNeedsUpdate:
		value.Status = "i18n:plugin_file_setting_service_needs_update"
		value.Detail = status.Detail
		// Legacy services do not have the authenticated self-update method yet,
		// so this one-time update reuses the elevated install/repair path.
		value.Actions = []definition.PluginSettingValueServiceAction{{ID: "start", Label: "i18n:plugin_file_setting_service_update", Primary: true, Enabled: true}, {ID: "uninstall", Label: "i18n:plugin_file_setting_service_uninstall", Danger: true, Enabled: true}}
	case filesearchservice.StateUnhealthy:
		value.Status = "i18n:plugin_file_setting_service_unhealthy"
		value.Detail = status.Detail
		value.Actions = []definition.PluginSettingValueServiceAction{{ID: "start", Label: "i18n:plugin_file_setting_service_repair", Primary: true, Enabled: true}, {ID: "uninstall", Label: "i18n:plugin_file_setting_service_uninstall", Danger: true, Enabled: true}}
	default:
		value.Status = "i18n:plugin_file_setting_service_unavailable"
		value.Detail = status.Detail
	}
	return definition.PluginSettingDefinitionItem{Type: definition.PluginSettingDefinitionTypeFileIndexService, Value: value, SearchAliases: []string{"MFT", "USN", "service"}}
}

// isContentSearchEnabled returns whether content search is toggled on in settings.
func (c *FileSearchPlugin) isContentSearchEnabled(ctx context.Context) bool {
	return c.api.GetSetting(ctx, contentSearchEnabledKey) == "true"
}

// nextContentSearchGeneration invalidates delayed content-search work that
// belongs to the previous content-search policy.
func (c *FileSearchPlugin) nextContentSearchGeneration() int64 {
	c.contentSearchStateMu.Lock()
	defer c.contentSearchStateMu.Unlock()
	c.contentSearchGeneration++
	return c.contentSearchGeneration
}

// stopContentCrawlWork cancels scheduled and running content crawl work.
func (c *FileSearchPlugin) stopContentCrawlWork() {
	c.contentSearchStateMu.Lock()
	stopped := c.stopContentCrawlWorkLocked()
	c.contentSearchStateMu.Unlock()
	if stopped != nil {
		<-stopped
	}
}

// stopContentCrawlWorkLocked clears queued crawl work and cancels the active
// crawl context. The returned channel closes after the active crawler exits.
func (c *FileSearchPlugin) stopContentCrawlWorkLocked() <-chan struct{} {
	if c.contentCrawlTimer != nil {
		c.contentCrawlTimer.Stop()
		c.contentCrawlTimer = nil
	}
	c.contentCrawlPending = false
	c.contentCrawlPendingGen = 0
	if c.contentCrawlCancel != nil {
		c.contentCrawlCancel()
		c.contentCrawlCancel = nil
	}
	return c.contentCrawlStopped
}

// isContentSearchCurrent checks whether delayed content-search work is still current.
func (c *FileSearchPlugin) isContentSearchCurrent(ctx context.Context, generation int64) bool {
	c.contentSearchStateMu.Lock()
	defer c.contentSearchStateMu.Unlock()
	return c.isContentSearchCurrentLocked(ctx, generation)
}

// runIfContentSearchCurrent runs fn only when the delayed content-search work is still current.
func (c *FileSearchPlugin) runIfContentSearchCurrent(ctx context.Context, generation int64, fn func()) bool {
	c.contentSearchStateMu.Lock()
	defer c.contentSearchStateMu.Unlock()
	if !c.isContentSearchCurrentLocked(ctx, generation) {
		return false
	}
	fn()
	return true
}

func (c *FileSearchPlugin) isContentSearchCurrentLocked(ctx context.Context, generation int64) bool {
	return c.contentSearchGeneration == generation && c.isContentSearchEnabled(ctx)
}

// requestContentCrawl debounces full content crawl requests and keeps only the
// latest content-search policy while a crawl is already running.
func (c *FileSearchPlugin) requestContentCrawl(ctx context.Context, generation int64) {
	if c.engine == nil {
		return
	}

	c.contentSearchStateMu.Lock()
	defer c.contentSearchStateMu.Unlock()
	if !c.isContentSearchCurrentLocked(ctx, generation) {
		return
	}
	c.contentCrawlPending = true
	c.contentCrawlPendingGen = generation
	if c.contentCrawlRunning {
		if c.contentCrawlRunningGen != generation && c.contentCrawlCancel != nil {
			c.contentCrawlCancel()
		}
		return
	}
	c.resetContentCrawlTimerLocked()
}

// resetContentCrawlTimerLocked restarts the quiet window used to coalesce
// repeated content crawl requests from settings table edits.
func (c *FileSearchPlugin) resetContentCrawlTimerLocked() {
	if c.contentCrawlTimer != nil {
		c.contentCrawlTimer.Stop()
	}
	c.contentCrawlTimer = time.AfterFunc(contentCrawlDebounceWindow, func() {
		c.startPendingContentCrawl(util.NewTraceContext())
	})
}

// startPendingContentCrawl starts the latest debounced full crawl request.
func (c *FileSearchPlugin) startPendingContentCrawl(ctx context.Context) {
	c.contentSearchStateMu.Lock()
	if c.contentCrawlRunning || !c.contentCrawlPending {
		c.contentSearchStateMu.Unlock()
		return
	}
	generation := c.contentCrawlPendingGen
	if !c.isContentSearchCurrentLocked(ctx, generation) {
		c.contentCrawlPending = false
		c.contentCrawlPendingGen = 0
		c.contentSearchStateMu.Unlock()
		return
	}
	runningCtx, cancel := context.WithCancel(ctx)
	c.contentCrawlPending = false
	c.contentCrawlPendingGen = 0
	c.contentCrawlRunning = true
	c.contentCrawlRunningGen = generation
	c.contentCrawlCancel = cancel
	c.contentCrawlStopped = make(chan struct{})
	c.contentCrawlTimer = nil
	c.contentSearchStateMu.Unlock()

	c.showContentToolbarMsg(ctx, plugin.ToolbarMsg{
		Id:            contentSearchToolbarMsgID,
		Title:         fmt.Sprintf(c.api.GetTranslation(ctx, "plugin_file_content_indexing_progress"), 0),
		Indeterminate: true,
	})

	// Wait for filesearch to finish indexing before starting content crawl.
	c.waitForFileSearchIdle(runningCtx)
	if runningCtx.Err() != nil || !c.isContentSearchCurrent(ctx, generation) {
		c.finishContentCrawl(ctx, generation)
		return
	}

	roots := c.getContentSearchRootRecords(runningCtx)
	fsPolicy := c.indexPolicy.toFilesearchPolicy()
	exts := filesearch.ContentExtensionsFromList(filesearch.ContentExtensionListFromSetting(c.api.GetSetting(runningCtx, contentSearchExtensionsKey)))

	c.contentSearchStateMu.Lock()
	if !c.contentCrawlRunning || c.contentCrawlRunningGen != generation || !c.isContentSearchCurrentLocked(ctx, generation) {
		c.contentSearchStateMu.Unlock()
		cancel()
		c.finishContentCrawl(runningCtx, generation)
		return
	}
	c.contentSearchStateMu.Unlock()

	c.startContentHook(runningCtx, generation)
	c.api.Log(runningCtx, plugin.LogLevelInfo, "Content index: starting full crawl")
	done := c.engine.StartContentCrawl(runningCtx, roots, fsPolicy, exts, filesearch.ContentDefaultMaxReadBytes, func(progress filesearch.ContentCrawlProgress) {
		if runningCtx.Err() == nil && c.isContentSearchCurrent(runningCtx, generation) {
			c.handleContentCrawlProgress(runningCtx, generation, progress)
		}
	})
	util.Go(runningCtx, "content crawl completion", func() {
		err := <-done
		if err != nil && !errors.Is(err, context.Canceled) && c.isContentSearchCurrent(runningCtx, generation) {
			c.api.Log(runningCtx, plugin.LogLevelError, "Content index failed: "+diagnostic.ErrorKind(err))
			status := filesearch.StatusSnapshot{ErrorRootCount: 1, LastError: err.Error()}
			c.showContentToolbarMsg(runningCtx, plugin.ToolbarMsg{
				Id: contentSearchToolbarMsgID, Title: c.api.GetTranslation(runningCtx, "plugin_file_content_index_failed"), Icon: icons.Get(icons.ActionError),
				Actions: c.toolbarMsgActions(runningCtx, status, false),
			})
			c.api.ShowToastMsg(runningCtx, plugin.ShowToastMsgOption{Message: "i18n:plugin_file_content_index_failed"})
		}
		c.finishContentCrawl(runningCtx, generation)
	})
}

// finishContentCrawl releases the single full-crawl slot and schedules the latest pending policy.
func (c *FileSearchPlugin) finishContentCrawl(ctx context.Context, generation int64) {
	c.contentSearchStateMu.Lock()
	var stopped chan struct{}
	if c.contentCrawlRunning && c.contentCrawlRunningGen == generation {
		c.contentCrawlRunning = false
		c.contentCrawlRunningGen = 0
		c.contentCrawlCancel = nil
		stopped = c.contentCrawlStopped
		c.contentCrawlStopped = nil
		if c.contentCrawlPending {
			c.resetContentCrawlTimerLocked()
		}
	}
	c.contentSearchStateMu.Unlock()
	if stopped != nil {
		close(stopped)
	}
}

// startContentHook installs the incremental content index hook so file changes
// detected by the scanner's change feed are applied to the content FTS index
// even while a catch-up crawl is running. The hook reuses the same extension
// whitelist and read-byte cap as the crawler.
func (c *FileSearchPlugin) startContentHook(ctx context.Context, generation int64) {
	if c.engine == nil {
		return
	}
	exts := filesearch.ContentExtensionsFromList(filesearch.ContentExtensionListFromSetting(c.api.GetSetting(ctx, contentSearchExtensionsKey)))
	c.runIfContentSearchCurrent(ctx, generation, func() {
		c.engine.StartContentHook(ctx, c.getContentSearchRootRecords(ctx), c.indexPolicy.toFilesearchPolicy(), exts, filesearch.ContentDefaultMaxReadBytes)
	})
}

// waitForFileSearchIdle polls the filesearch engine status until it finishes
// indexing AND search artifact rebuild. The content crawl is deferred until
// both are done so the DB is not locked when content crawl tries to write.
func (c *FileSearchPlugin) waitForFileSearchIdle(ctx context.Context) {
	if c.engine == nil {
		return
	}
	var activeFullRun filesearch.StatusSnapshot
	for {
		status, err := c.engine.GetStatus(ctx)
		if err == nil && status.IsIndexing {
			c.handleStatusChanged(status)
			if status.ActiveRunKind == filesearch.RunKindFull {
				activeFullRun = status
			}
		} else if err == nil && activeFullRun.ActiveRunKind == filesearch.RunKindFull {
			stats, statsErr := c.engine.GetIndexStats(ctx)
			if statsErr == nil {
				activeFullRun.ActiveRunFileCount = stats.FileCount
				activeFullRun.ActiveRunEntryCount = stats.EntryCount
				if stats.LastElapsedMs > 0 {
					activeFullRun.ActiveRunElapsedMs = stats.LastElapsedMs
				}
			}
			activeFullRun.IsIndexing = false
			activeFullRun.ActiveRunStatus = filesearch.RunStatusCompleted
			activeFullRun.ActiveStage = ""
			c.handleStatusChanged(activeFullRun)
			activeFullRun = filesearch.StatusSnapshot{}
		}
		localIndexing, localErr := c.engine.IsLocalIndexing(ctx)
		if (err != nil || !status.IsIndexing) && (localErr != nil || !localIndexing) {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

// handleContentCrawlProgress shows or clears the content crawl toolbar message.
func (c *FileSearchPlugin) handleContentCrawlProgress(ctx context.Context, generation int64, progress filesearch.ContentCrawlProgress) {
	if progress.Complete {
		averageRate := estimateCompletedIndexRate(int64(progress.FilesIndexed), progress.ElapsedMillis)
		toolbarGeneration := c.showContentToolbarMsg(ctx, plugin.ToolbarMsg{
			Id: contentSearchToolbarMsgID,
			Title: fmt.Sprintf(
				c.api.GetTranslation(ctx, "plugin_file_content_index_ready"),
				formatFileSearchCount(int64(progress.FilesIndexed)),
				c.formatFileSearchIndexDuration(ctx, progress.ElapsedMillis),
				formatFileSearchCount(averageRate),
			),
		})
		time.AfterFunc(5*time.Second, func() {
			if c.isContentSearchCurrent(ctx, generation) {
				c.clearContentToolbarMsg(ctx, toolbarGeneration)
			}
		})
		return
	}

	c.showContentToolbarMsg(ctx, plugin.ToolbarMsg{
		Id:            contentSearchToolbarMsgID,
		Title:         fmt.Sprintf(c.api.GetTranslation(ctx, "plugin_file_content_indexing_progress"), progress.FilesIndexed),
		Indeterminate: true,
	})
}

// onFileSearchPolicyChanged handles ignore/hidden setting changes by
// resetting the content index and queueing a crawl with the new policy.
func (c *FileSearchPlugin) onFileSearchPolicyChanged(ctx context.Context) {
	if !c.isContentSearchEnabled(ctx) {
		return
	}
	generation := c.nextContentSearchGeneration()
	c.stopContentCrawlWork()
	if err := c.engine.ResetContentIndex(ctx); err != nil {
		c.api.Log(ctx, plugin.LogLevelWarning, fmt.Sprintf("failed to reset content search database after file search policy change: %s", diagnostic.ErrorKind(err)))
	}
	c.requestContentCrawl(ctx, generation)
}

// onContentPolicyChanged handles extension whitelist changes by resetting the
// content index and queueing a crawl with the new extension set.
func (c *FileSearchPlugin) onContentPolicyChanged(ctx context.Context) {
	if !c.isContentSearchEnabled(ctx) {
		return
	}
	generation := c.nextContentSearchGeneration()
	c.stopContentCrawlWork()
	if err := c.engine.ResetContentIndex(ctx); err != nil {
		c.api.Log(ctx, plugin.LogLevelWarning, fmt.Sprintf("failed to reset content search database after content policy change: %s", diagnostic.ErrorKind(err)))
	}
	c.requestContentCrawl(ctx, generation)
}

// getContentSearchRootRecords builds []filesearch.RootRecord from the
// configured content search directories.
func (c *FileSearchPlugin) getContentSearchRootRecords(ctx context.Context) []filesearch.RootRecord {
	paths := c.getEffectiveContentRootPaths(ctx)
	roots := make([]filesearch.RootRecord, 0, len(paths))
	for i, p := range paths {
		roots = append(roots, filesearch.RootRecord{
			ID:     fmt.Sprintf("content-root-%d", i),
			Path:   p,
			Kind:   filesearch.RootKindUser,
			Status: filesearch.RootStatusIdle,
		})
	}
	return roots
}

// search runs the shared indexed name-search path for queries and plugin commands.
func (c *FileSearchPlugin) search(ctx context.Context, raw string, limit int) ([]filesearch.SearchResult, error) {
	if c.engine == nil {
		return nil, fmt.Errorf("file search engine is not initialized")
	}
	if limit <= 0 {
		limit = fileSearchResultLimit
	}

	// File search bypasses plugin.IsStringMatch, so every caller must carry the
	// global pinyin setting into the indexed search path.
	usePinyin := setting.GetSettingManager().GetWoxSetting(ctx).UsePinYin.Get()
	return c.engine.Search(ctx, filesearch.SearchQuery{Raw: raw, DisablePinyin: !usePinyin}, limit)
}

// searchTool exposes indexed results to other plugins without leaking the engine instance.
func (c *FileSearchPlugin) searchTool(ctx context.Context, option plugin.InvokePluginToolHandlerOption) plugin.InvokePluginToolHandlerResult {
	raw, _ := option.Arguments["query"].(string)
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return plugin.InvokePluginToolHandlerResult{Error: &plugin.PluginToolError{Code: plugin.PluginToolErrorExecutionFailed, Message: "query is required"}}
	}

	// Folder-only callers (open/save "select folder") need enough directory hits
	// after filtering; widen the candidate window before trimming to the limit.
	entryType, _ := option.Arguments["entry_type"].(string)
	entryType = strings.ToLower(strings.TrimSpace(entryType))
	searchLimit := fileSearchResultLimit
	if entryType == ToolSearchEntryTypeFolder {
		searchLimit = fileSearchRefinedCandidateLimit
	}

	results, err := c.search(ctx, raw, searchLimit)
	if err != nil {
		return plugin.InvokePluginToolHandlerResult{Error: &plugin.PluginToolError{Code: plugin.PluginToolErrorExecutionFailed, Message: err.Error()}}
	}
	if entryType == ToolSearchEntryTypeFolder {
		results = refineFileSearchResults(results, fileSearchTypeRefinementFolder, fileSearchResultLimit)
	}
	entries := make([]FileSearchToolResult, 0, len(results))
	for _, item := range results {
		entries = append(entries, FileSearchToolResult{Path: item.Path, Name: item.Name, IsDir: item.IsDir, Score: item.Score})
	}
	return plugin.InvokePluginToolHandlerResult{Output: map[string]any{"results": entries}}
}

func (c *FileSearchPlugin) Query(ctx context.Context, query plugin.Query) plugin.QueryResponse {
	// Folder handles existing paths and child-name completion inside existing directories.
	if query.IsGlobalQuery() && pathquery.IsBrowseQuery(query.Search) {
		return plugin.QueryResponse{}
	}

	queryStartedAt := util.GetSystemTimestamp()
	diagnostics := fileSearchQueryDiagnostics{}

	if c.isStatusQuery(query) {
		if c.engine == nil {
			return plugin.QueryResponse{}
		}
		return c.queryStatus(ctx)
	}

	if strings.TrimSpace(query.Search) == "" {
		// Feature addition: an empty triggered File Search query lists OS
		// recent files
		// Global empty queries stay empty so start-page / "*" do not dump
		// recents into mixed results.
		if query.Type != plugin.QueryTypeInput || query.IsGlobalQuery() {
			return plugin.QueryResponse{}
		}
		return c.queryRecentFiles(ctx, query, queryStartedAt)
	}

	if query.TriggerKeyword != "" && (query.Search == "?" || strings.HasPrefix(query.Search, "? ")) {
		return c.syntaxHelp(query)
	}
	if c.engine == nil {
		return plugin.QueryResponse{}
	}

	searchStartedAt := util.GetSystemTimestamp()
	selectedType := selectedFileSearchType(query)
	request := filesearch.SearchQuery{Raw: query.Search}
	if selectedType != fileSearchTypeRefinementContent {
		request.DisablePinyin = !setting.GetSettingManager().GetWoxSetting(ctx).UsePinYin.Get()
	}
	if query.TriggerKeyword != "" {
		kind := filesearch.AnyEntry
		switch selectedType {
		case fileSearchTypeRefinementFile:
			kind = filesearch.FilesOnly
		case fileSearchTypeRefinementFolder:
			kind = filesearch.FoldersOnly
		}
		parsed, err := filesearch.ParseSearchQuery(query.Search, request.DisablePinyin, kind)
		if err != nil {
			return c.searchNotice(ctx, query, "i18n:plugin_file_syntax_invalid")
		}
		request = parsed
	}
	results, err := c.searchFileQuery(ctx, query, request, selectedType)
	// A superseded search can finish after the next keystroke has started a query.
	if ctx.Err() != nil || errors.Is(err, context.Canceled) {
		return plugin.QueryResponse{}
	}
	diagnostics.searchElapsedMs = util.GetSystemTimestamp() - searchStartedAt
	if errors.Is(err, filesearch.ErrScopeNotIndexed) {
		return c.searchNotice(ctx, query, "i18n:plugin_file_scope_missing")
	}
	if err != nil {
		c.logQueryDiagnostics(ctx, query.Id, diagnostics, 0, util.GetSystemTimestamp()-queryStartedAt)
		c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("file search failed: %T", err))
		c.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: err.Error()})
		return plugin.QueryResponse{}
	}
	resultLimit := c.fileSearchResultLimitFor(ctx, query, selectedType)
	if query.IsGlobalQuery() {
		resultLimit++
	}
	results = refineFileSearchResults(results, selectedType, resultLimit)
	queryResults := c.materializeFileSearchResults(ctx, query, results, false, &diagnostics)
	c.logQueryDiagnostics(ctx, query.Id, diagnostics, len(queryResults), util.GetSystemTimestamp()-queryStartedAt)

	if query.TriggerKeyword != "" {
		actions := c.searchQueryActions(query, request)
		for i := range queryResults {
			queryResults[i].Actions = append(queryResults[i].Actions, actions...)
		}
	}
	response := plugin.NewQueryResponse(queryResults)
	response.Refinements = c.buildFileSearchRefinements(ctx)
	return response
}

// queryRecentFiles prefers OS recents, with an indexed-modification fallback on macOS.
func (c *FileSearchPlugin) queryRecentFiles(ctx context.Context, query plugin.Query, queryStartedAt int64) plugin.QueryResponse {
	diagnostics := fileSearchQueryDiagnostics{}
	searchStartedAt := util.GetSystemTimestamp()
	selectedType := selectedFileSearchType(query)
	skipHidden := c.getConfiguredSkipHiddenFiles(ctx)

	var results []filesearch.SearchResult
	var osCount int
	var fallback bool
	var readFailed bool
	cacheHit := false

	c.recentCacheMu.Lock()
	if !c.recentCacheExpiresAt.IsZero() && time.Now().Before(c.recentCacheExpiresAt) && c.recentCacheSkipHidden == skipHidden {
		results = append([]filesearch.SearchResult(nil), c.recentCacheItems...)
		osCount = c.recentCacheOSCount
		cacheHit = true
	}
	c.recentCacheMu.Unlock()

	if !cacheHit {
		items, err := listRecentFilesFn(ctx, recentfiles.ListOption{Limit: fileSearchRecentCandidateLimit})
		readFailed = err != nil
		if err != nil {
			c.api.Log(ctx, plugin.LogLevelWarning, fmt.Sprintf("recent files lookup failed: %s", diagnostic.ErrorKind(err)))
			items = nil
		}
		osCount = len(items)
		results = recentFilesToSearchResults(items, skipHidden)
		// Spotlight can return no rows when indexing is disabled. Keep OS recents
		// authoritative otherwise, and leave Windows/Linux recent-file behavior intact.
		fallback = runtime.GOOS == "darwin" && (err != nil || len(items) == 0)
		if fallback && ctx.Err() == nil {
			results, err = c.engine.RecentModified(ctx, fileSearchRecentResultLimit, func(item filesearch.SearchResult) bool {
				if skipHidden && isHiddenFileSearchPath(item.Path) {
					return false
				}
				if selectedType == fileSearchTypeRefinementFile && item.IsDir || selectedType == fileSearchTypeRefinementFolder && !item.IsDir {
					return false
				}
				_, statErr := os.Lstat(item.Path)
				return statErr == nil
			})
			if err != nil {
				readFailed = true
				c.api.Log(ctx, plugin.LogLevelWarning, fmt.Sprintf("recent modified fallback failed: %s", diagnostic.ErrorKind(err)))
			}
		} else if !fallback && err == nil && len(items) > 0 {
			c.recentCacheMu.Lock()
			c.recentCacheItems = append([]filesearch.SearchResult(nil), results...)
			c.recentCacheOSCount = osCount
			c.recentCacheSkipHidden = skipHidden
			c.recentCacheExpiresAt = time.Now().Add(fileSearchRecentCacheTTL)
			c.recentCacheMu.Unlock()
		}
	}

	diagnostics.searchElapsedMs = util.GetSystemTimestamp() - searchStartedAt
	results = refineFileSearchResults(results, selectedType, fileSearchRecentResultLimit)
	queryResults := c.materializeFileSearchResults(ctx, query, results, !fallback, &diagnostics)
	if fallback {
		c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("recent files: source=index_modified visible=%d", len(queryResults)))
	}
	c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("recent files: os=%d visible=%d", osCount, len(queryResults)))
	c.logQueryDiagnostics(ctx, query.Id, diagnostics, len(queryResults), util.GetSystemTimestamp()-queryStartedAt)

	response := plugin.NewQueryResponse(queryResults)
	response.Refinements = c.buildFileSearchRefinements(ctx)
	if len(queryResults) == 0 && ctx.Err() == nil {
		switch {
		case readFailed:
			response.EmptyState = &plugin.QueryEmptyState{Title: "i18n:plugin_file_recent_unavailable"}
		case selectedType == fileSearchTypeRefinementAll:
			response.EmptyState = &plugin.QueryEmptyState{
				Title:    "i18n:plugin_file_recent_empty",
				SubTitle: "i18n:plugin_file_recent_hint",
			}
		}
	}
	return response
}

// recentFilesToSearchResults keeps existing, non-hidden OS recents in access order.
func recentFilesToSearchResults(items []recentfiles.File, skipHidden bool) []filesearch.SearchResult {
	results := make([]filesearch.SearchResult, 0, len(items))
	for index, item := range items {
		var isDir bool
		var modTime time.Time
		var size int64
		if item.HasMeta {
			isDir = item.IsDir
			modTime = item.ModTime
			size = item.Size
		} else {
			info, err := os.Lstat(item.Path)
			if err != nil {
				continue
			}
			isDir = info.IsDir()
			modTime = info.ModTime()
			size = info.Size()
		}
		if skipHidden && isHiddenFileSearchPath(item.Path) {
			continue
		}
		results = append(results, filesearch.SearchResult{
			Path:       item.Path,
			Name:       filepath.Base(item.Path),
			ParentPath: filepath.Dir(item.Path),
			IsDir:      isDir,
			Mtime:      modTime.UnixMilli(),
			Size:       size,
			Score:      int64(len(items) - index),
		})
	}
	return results
}

// materializeFileSearchResults turns indexed or recent rows into launcher results.
func (c *FileSearchPlugin) materializeFileSearchResults(ctx context.Context, query plugin.Query, results []filesearch.SearchResult, recent bool, diagnostics *fileSearchQueryDiagnostics) []plugin.QueryResult {
	// Split result-materialization timing out from engine search timing because
	// os.Stat/icon setup can make the plugin itself look slow even when the
	// indexed lookup has already finished.
	buildStartedAt := util.GetSystemTimestamp()
	hasMore := false
	if query.IsGlobalQuery() {
		limit := c.getConfiguredGlobalResultLimit(ctx)
		hasMore = len(results) > limit
		if hasMore {
			results = results[:limit]
		}
	}
	// Reuse type icon sources within a query. Native extraction and image I/O
	// are deferred until a visible result requests hydration.
	fileTypeIcons := map[string]common.WoxImage{}
	showPreview := c.getConfiguredShowPreview(ctx)
	showHiddenFiles := !c.getConfiguredSkipHiddenFiles(ctx)
	contentSearchEnabled := c.isContentSearchEnabled(ctx)
	queryResults := make([]plugin.QueryResult, 0, len(results))
	for index, item := range results {
		score := item.Score
		if query.IsGlobalQuery() {
			// File scores include index-specific tiers above the global cap. Use
			// their order so the launcher does not re-sort all hits as ties.
			score = plugin.GlobalQueryPluginScoreLimit - int64(index)
		}
		icon := resolveFileSearchResultIcon(ctx, item, fileTypeIcons, diagnostics)
		actions := c.buildFileSearchResultActions(ctx, item, contentSearchEnabled)

		group, groupScore := fileSearchResultGroup(query)
		queryResult := plugin.QueryResult{
			Payloads:    []plugin.QueryResultPayload{plugin.PathResultPayload(item.Path, item.Name, item.IsDir)},
			Title:       item.Name,
			SubTitle:    item.Path,
			Icon:        icon,
			Score:       score,
			IdentityKey: item.Path,
			Group:       group,
			GroupScore:  groupScore,
			Tails:       fileSearchResultTails(item, recent),
			Actions:     actions,
			Restore:     &plugin.QueryResultRestore{Data: common.ContextData{"path": item.Path}},
			DragData: &plugin.QueryResultDragData{
				Type:  plugin.QueryResultDragDataTypeFiles,
				Files: []string{item.Path},
			},
		}
		// Split preserves the trailing separator, including for files at a volume root.
		if parent, name := filepath.Split(item.Path); name != "" && name == item.Name {
			queryResult.ListSubTitle = parent
		}
		queryResult.Preview = plugin.WoxPreview{
			PreviewType:     plugin.WoxPreviewTypeFile,
			PreviewData:     item.Path,
			DefaultHidden:   !showPreview,
			ShowHiddenFiles: item.IsDir && showHiddenFiles,
		}
		queryResults = append(queryResults, queryResult)
	}
	if hasMore {
		for _, keyword := range c.api.GetTriggerKeywords(ctx, plugin.GetTriggerKeywordsOption{}).TriggerKeywords {
			if keyword == "" || keyword == "*" {
				continue
			}
			queryResults = append(queryResults, c.buildFileSearchMoreResult(ctx, query, len(results), keyword))
			break
		}
	}
	diagnostics.buildElapsedMs = util.GetSystemTimestamp() - buildStartedAt
	return queryResults
}

// buildFileSearchMoreResult continues the search through the plugin's configured trigger.
func (c *FileSearchPlugin) buildFileSearchMoreResult(ctx context.Context, query plugin.Query, visibleCount int, triggerKeyword string) plugin.QueryResult {
	group, groupScore := fileSearchResultGroup(query)
	return plugin.QueryResult{
		Title:      fmt.Sprintf(c.api.GetTranslation(ctx, "plugin_file_search_more"), query.Search),
		SubTitle:   fmt.Sprintf(c.api.GetTranslation(ctx, "plugin_file_search_more_subtitle"), visibleCount),
		Icon:       icons.Get(icons.ActionSearch),
		Group:      group,
		GroupScore: groupScore,
		// Keep this navigation row below file hits even after ordinary usage boosts.
		Score: math.MinInt32,
		Actions: []plugin.QueryResultAction{{
			Name:                   "i18n:plugin_file_search_more_action",
			Icon:                   icons.Get(icons.ActionSearch),
			PreventHideAfterAction: true,
			Action: func(ctx context.Context, _ plugin.ActionContext) {
				queryText := triggerKeyword + " "
				if query.Command != "" {
					queryText += query.Command + " "
				}
				queryText += query.Search
				c.api.ChangeQuery(ctx, common.PlainQuery{
					QueryType:        plugin.QueryTypeInput,
					QueryText:        queryText,
					QueryRefinements: query.Refinements,
				})
			},
		}},
	}
}

// fileSearchResultGroup keeps global-search file hits in their own section so
// they do not interleave with other plugins when the user adds "*".
func fileSearchResultGroup(query plugin.Query) (string, int64) {
	if !query.IsGlobalQuery() {
		return "", 0
	}
	return "i18n:plugin_file_group", 0
}

// searchFileQuery recalls name and content candidates for the selected type filter.
func (c *FileSearchPlugin) searchFileQuery(ctx context.Context, query plugin.Query, request filesearch.SearchQuery, selectedType string) ([]filesearch.SearchResult, error) {
	candidateLimit := c.fileSearchCandidateLimit(ctx, query, selectedType)
	if selectedType == fileSearchTypeRefinementContent {
		// Query the content index directly so name-matching files that also hit
		// content stay visible, instead of only the extras appended after names.
		return c.queryContentSearchResults(ctx, request, candidateLimit), nil
	}

	if request.HasFilters() {
		candidateLimit = fileSearchResultLimit
	}
	results, err := c.engine.Search(ctx, request, candidateLimit)
	if err != nil {
		return nil, err
	}
	if !request.HasFilters() && selectedType != fileSearchTypeRefinementFolder {
		contentLimit := c.fileSearchResultLimitFor(ctx, query, selectedType)
		if query.IsGlobalQuery() {
			contentLimit++
		}
		results = c.appendContentSearchResults(ctx, request.Raw, results, contentLimit)
	}
	return results, nil
}

func (c *FileSearchPlugin) fileSearchCandidateLimit(ctx context.Context, query plugin.Query, selectedType string) int {
	if query.IsGlobalQuery() {
		// One extra candidate detects truncation without counting every match.
		return c.getConfiguredGlobalResultLimit(ctx) + 1
	}
	if selectedType != fileSearchTypeRefinementAll {
		// Type filters need a wider candidate window before plugin-side filtering.
		// Keep the default query window small to preserve its latency and memory use.
		return fileSearchRefinedCandidateLimit
	}
	return fileSearchResultLimit
}

func (c *FileSearchPlugin) fileSearchResultLimitFor(ctx context.Context, query plugin.Query, selectedType string) int {
	if query.IsGlobalQuery() {
		return c.getConfiguredGlobalResultLimit(ctx)
	}
	if selectedType != fileSearchTypeRefinementFolder && selectedType != fileSearchTypeRefinementContent {
		return fileSearchResultLimit + fileSearchContentResultLimit
	}
	return fileSearchResultLimit
}

// getConfiguredGlobalResultLimit reads the global-search cap. Empty, invalid, or non-positive values stay at the default.
func (c *FileSearchPlugin) getConfiguredGlobalResultLimit(ctx context.Context) int {
	if c == nil || c.api == nil {
		return fileSearchGlobalResultLimit
	}
	raw := strings.TrimSpace(c.api.GetSetting(ctx, fileGlobalResultLimitSettingKey))
	if raw == "" {
		return fileSearchGlobalResultLimit
	}
	limit, err := strconv.Atoi(raw)
	if err != nil || limit <= 0 {
		c.api.Log(ctx, plugin.LogLevelWarning, "Failed to parse file search global result limit, using default")
		return fileSearchGlobalResultLimit
	}
	if limit > fileSearchResultLimit {
		return fileSearchResultLimit
	}
	return limit
}

// queryContentSearchResults converts current content-index hits into result rows.
func (c *FileSearchPlugin) queryContentSearchResults(ctx context.Context, request filesearch.SearchQuery, limit int) []filesearch.SearchResult {
	if !c.isContentSearchEnabled(ctx) || c.engine == nil {
		return nil
	}

	contentHits, err := c.engine.SearchContentQuery(ctx, request, limit)
	if err != nil {
		c.api.Log(ctx, plugin.LogLevelWarning, fmt.Sprintf("content search failed: %T", err))
		return nil
	}

	results := make([]filesearch.SearchResult, 0, len(contentHits))
	for index, hit := range contentHits {
		result, ok := contentHitToSearchResult(hit, index, len(contentHits))
		if !ok {
			continue
		}
		results = append(results, result)
	}
	return results
}

// appendContentSearchResults adds existing content hits to the common result envelope before refinements run.
func (c *FileSearchPlugin) appendContentSearchResults(ctx context.Context, queryText string, nameResults []filesearch.SearchResult, limit int) []filesearch.SearchResult {
	contentResults := c.queryContentSearchResults(ctx, filesearch.SearchQuery{Raw: queryText}, limit)
	if len(contentResults) == 0 {
		return nameResults
	}

	existingPaths := make(map[string]bool, len(nameResults))
	for _, result := range nameResults {
		existingPaths[result.Path] = true
	}

	for _, result := range contentResults {
		if existingPaths[result.Path] {
			continue
		}
		nameResults = append(nameResults, result)
		existingPaths[result.Path] = true
		if limit > 0 && len(nameResults) >= limit {
			break
		}
	}
	return nameResults
}

// contentHitToSearchResult materializes one content-index hit after confirming the path is still a file.
func contentHitToSearchResult(hit filesearch.ContentSearchResult, index int, total int) (filesearch.SearchResult, bool) {
	info, err := os.Lstat(hit.Path)
	if err != nil || info.IsDir() {
		return filesearch.SearchResult{}, false
	}
	return filesearch.SearchResult{
		Path:           hit.Path,
		Name:           filepath.Base(hit.Path),
		ParentPath:     filepath.Dir(hit.Path),
		Mtime:          info.ModTime().UnixMilli(),
		Size:           info.Size(),
		Score:          int64(total - index),
		IsContentMatch: true,
	}, true
}

// fileSearchResultTails marks content-index hits and OS recent-file rows.
func fileSearchResultTails(item filesearch.SearchResult, recent bool) []plugin.QueryResultTail {
	if recent {
		tail := plugin.NewQueryResultTailText("i18n:plugin_file_result_tail_recent")
		tail.Tooltip = "i18n:plugin_file_result_tail_recent_tooltip"
		return []plugin.QueryResultTail{tail}
	}
	if !item.IsContentMatch {
		return nil
	}

	tail := plugin.NewQueryResultTailText("i18n:plugin_file_result_tail_content")
	tail.Tooltip = "i18n:plugin_file_result_tail_content_tooltip"
	return []plugin.QueryResultTail{tail}
}

// buildFileSearchResultActions keeps folder navigation integrated with the path-browse plugin.
func (c *FileSearchPlugin) buildFileSearchResultActions(ctx context.Context, item filesearch.SearchResult, contentSearchEnabled bool) []plugin.QueryResultAction {
	actions := []plugin.QueryResultAction{
		{
			Name: "i18n:plugin_file_open",
			Icon: icons.Get(icons.ActionOpen),
			Action: func(ctx context.Context, actionContext plugin.ActionContext) {
				if err := shell.Open(item.Path); err != nil {
					c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to open file search result: pathKind=%s err=%s", diagnostic.PathKind(item.Path), diagnostic.ErrorKind(err)))
					c.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: fmt.Sprintf(c.api.GetTranslation(ctx, "plugin_app_open_failed_description"), err.Error())})
					return
				}
				if recordErr := recentfiles.RecordAccess(ctx, item.Path); recordErr != nil {
					c.api.Log(ctx, plugin.LogLevelDebug, fmt.Sprintf("failed to record recent file access: pathKind=%s err=%s", diagnostic.PathKind(item.Path), diagnostic.ErrorKind(recordErr)))
				} else {
					c.invalidateRecentFilesCache()
				}
			},
		},
	}

	browsePath := item.Path
	browseName := "i18n:plugin_folder_enter"
	if !item.IsDir {
		browsePath = filepath.Dir(item.Path)
		browseName = "i18n:plugin_folder_browse_containing_folder"
	}
	actions = append(actions, plugin.QueryResultAction{
		Name:                   browseName,
		Icon:                   icons.Get(icons.ActionBrowse),
		Hotkey:                 "shift+enter",
		PreventHideAfterAction: true,
		Action: func(ctx context.Context, actionContext plugin.ActionContext) {
			c.api.ChangeQuery(ctx, plugin.FolderBrowseQuery(browsePath))
		},
	})
	if !item.IsDir {
		actions = append(actions, plugin.QueryResultAction{
			Name: "i18n:plugin_file_open_containing_folder",
			Icon: icons.Get(icons.ActionOpenContainingFolder),
			Action: func(ctx context.Context, actionContext plugin.ActionContext) {
				if err := shell.OpenFileInFolder(item.Path); err != nil {
					c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to reveal file search result: pathKind=%s err=%s", diagnostic.PathKind(item.Path), diagnostic.ErrorKind(err)))
					c.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: fmt.Sprintf(c.api.GetTranslation(ctx, "plugin_app_open_failed_description"), err.Error())})
				}
			},
			Hotkey: util.PrimaryHotkey("enter"),
		})
	}
	actions = append(actions, c.buildCopyPathAction(item.Path), c.buildCopyNameAction(item))

	actions = append(actions, plugin.QueryResultAction{
		Name: "i18n:plugin_clipboard_delete",
		Icon: icons.Get(icons.ActionDelete),
		Action: func(ctx context.Context, actionContext plugin.ActionContext) {
			err := trash.MoveToTrash(item.Path)
			if err != nil {
				c.api.Log(ctx, plugin.LogLevelError, "move file to trash failed: "+diagnostic.ErrorKind(err))
				c.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: err.Error()})
				return
			}
		},
	})

	// Bug fix: Linux only has file-manager-specific fallbacks here, not a true
	// native system context menu. Hide the action when the platform cannot
	// deliver the behavior promised by the label instead of showing a no-op.
	if nativecontextmenu.IsSupported() {
		actions = append(actions, plugin.QueryResultAction{
			Name: "i18n:plugin_file_show_context_menu",
			Icon: icons.Get(icons.ActionContextMenu),
			Action: func(ctx context.Context, actionContext plugin.ActionContext) {
				c.api.Log(ctx, plugin.LogLevelInfo, "showing file context menu")
				err := nativecontextmenu.ShowContextMenu(item.Path)
				if err != nil {
					c.api.Log(ctx, plugin.LogLevelError, "open file context menu failed: "+diagnostic.ErrorKind(err))
					c.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: err.Error()})
				}
			},
			Hotkey:                 util.PrimaryHotkey("m"),
			PreventHideAfterAction: true,
		})
	}

	actions = append(actions,
		// Feature addition: manual full reindex belongs in the action panel
		// of file-search results instead of appearing as a separate result.
		// Keeping it off the main result list avoids polluting empty queries
		// and ordinary filename searches while still making recovery easy.
		c.buildIndexFilesAction(),
	)
	if contentSearchEnabled {
		actions = append(actions, c.buildRebuildContentIndexAction())
	}

	return actions
}

// RestoreQueryResult rebuilds a file or folder result when the stored path still exists.
func (c *FileSearchPlugin) RestoreQueryResult(ctx context.Context, request plugin.RestoreQueryResultRequest) (*plugin.QueryResult, error) {
	path := strings.TrimSpace(request.Data["path"])
	if path == "" {
		path = strings.TrimSpace(request.IdentityKey)
	}
	if path == "" {
		return nil, fmt.Errorf("empty file path in restore data")
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, fmt.Errorf("file no longer exists: %s", path)
	}
	item := filesearch.SearchResult{
		Path:       path,
		Name:       filepath.Base(path),
		ParentPath: filepath.Dir(path),
		IsDir:      info.IsDir(),
		Mtime:      info.ModTime().UnixMilli(),
		Size:       info.Size(),
	}
	results := c.materializeFileSearchResults(ctx, plugin.Query{}, []filesearch.SearchResult{item}, false, &fileSearchQueryDiagnostics{})
	if len(results) == 0 {
		return nil, fmt.Errorf("failed to restore file: %s", path)
	}
	return &results[0], nil
}

// buildCopyPathAction copies the result path for both files and folders.
func (c *FileSearchPlugin) buildCopyPathAction(path string) plugin.QueryResultAction {
	return plugin.QueryResultAction{
		Name:   "i18n:plugin_file_copy_path",
		Icon:   icons.Get(icons.ActionCopyPath),
		Hotkey: util.PrimaryHotkey("shift+c"),
		Action: func(ctx context.Context, actionContext plugin.ActionContext) {
			c.api.Copy(ctx, plugin.CopyParams{Type: plugin.CopyTypePlainText, Text: path})
		},
	}
}

// buildCopyNameAction copies the leaf name, including volume roots that have no extra path segment.
func (c *FileSearchPlugin) buildCopyNameAction(item filesearch.SearchResult) plugin.QueryResultAction {
	name := fileSearchCopyName(item)
	return plugin.QueryResultAction{
		Name:   "i18n:plugin_file_copy_name",
		Icon:   icons.Get(icons.ActionCopyName),
		Hotkey: util.PrimaryHotkey("shift+n"),
		Action: func(ctx context.Context, actionContext plugin.ActionContext) {
			c.api.Copy(ctx, plugin.CopyParams{Type: plugin.CopyTypePlainText, Text: name})
		},
	}
}

// fileSearchCopyName prefers the indexed name and keeps volume roots readable.
func fileSearchCopyName(item filesearch.SearchResult) string {
	if name := strings.TrimSpace(item.Name); name != "" && name != "." && name != string(os.PathSeparator) {
		return name
	}
	clean := filepath.Clean(strings.TrimSpace(item.Path))
	name := filepath.Base(clean)
	if name == "" || name == "." || name == string(os.PathSeparator) {
		return clean
	}
	return name
}

func (c *FileSearchPlugin) buildIndexFilesAction() plugin.QueryResultAction {
	return plugin.QueryResultAction{
		Name:                   "i18n:plugin_file_index_files",
		Icon:                   icons.Get(icons.ActionExecute),
		PreventHideAfterAction: true,
		Action: func(ctx context.Context, actionContext plugin.ActionContext) {
			c.indexFilesFromScratch(ctx)
		},
	}
}

// buildRebuildContentIndexAction exposes content-only recovery without rebuilding the name/path index.
func (c *FileSearchPlugin) buildRebuildContentIndexAction() plugin.QueryResultAction {
	return plugin.QueryResultAction{
		Name:                   "i18n:plugin_file_rebuild_content_index",
		Icon:                   icons.Get(icons.ActionUpdate),
		PreventHideAfterAction: true,
		Action: func(ctx context.Context, actionContext plugin.ActionContext) {
			c.rebuildContentIndex(ctx)
		},
	}
}

// rebuildContentIndex removes only contentsearch.db and schedules a fresh content crawl.
func (c *FileSearchPlugin) rebuildContentIndex(ctx context.Context) {
	if c.engine == nil || !c.isContentSearchEnabled(ctx) {
		return
	}
	generation := c.nextContentSearchGeneration()
	c.stopContentCrawlWork()

	rebuildCtx := util.NewTraceContext()
	util.Go(rebuildCtx, "filesearch reset content index", func() {
		if !c.isContentSearchCurrent(rebuildCtx, generation) {
			return
		}
		if err := c.engine.ResetContentIndex(rebuildCtx); err != nil {
			c.api.Log(rebuildCtx, plugin.LogLevelError, "Failed to reset content search index: "+diagnostic.ErrorKind(err))
			c.api.ShowToastMsg(rebuildCtx, plugin.ShowToastMsgOption{Message: "i18n:plugin_file_rebuild_content_index_failed"})
			return
		}
		c.clearContentToolbarMsg(rebuildCtx, 0)
		if c.isContentSearchCurrent(rebuildCtx, generation) {
			c.requestContentCrawl(rebuildCtx, generation)
		}
	})
}

func (c *FileSearchPlugin) indexFilesFromScratch(ctx context.Context) {
	if c.engine == nil {
		return
	}
	// Show feedback before closing the old readers and resetting persisted data.
	c.cancelCompletionToolbarHold()
	c.syncToolbarMsgWithStatus(ctx, filesearch.StatusSnapshot{
		IsIndexing: true, ActiveRunKind: filesearch.RunKindFull, ActiveRunStatus: filesearch.RunStatusPlanning,
	}, false)
	generation := c.nextContentSearchGeneration()
	c.stopContentCrawlWork()

	// Use a fresh trace context instead of the action ctx — the action ctx is
	// tied to the query session and may be cancelled before the rebuild
	// finishes, which would abort waitForFileSearchIdle and skip the content
	// crawl restart.
	rebuildCtx := util.NewTraceContext()
	util.Go(rebuildCtx, "filesearch reset index", func() {
		// RebuildIndex deletes the entire filesearch storage directory and opens
		// a fresh filesearch.db. contentsearch.db is recreated lazily only if the
		// content crawl restarts below.
		if err := c.engine.RebuildIndex(rebuildCtx); err != nil {
			c.api.Log(rebuildCtx, plugin.LogLevelError, "Failed to reset file search index: "+diagnostic.ErrorKind(err))
			c.api.ShowToastMsg(rebuildCtx, plugin.ShowToastMsgOption{Message: "i18n:plugin_file_index_files_failed"})
			c.syncToolbarMsgWithStatus(rebuildCtx, filesearch.StatusSnapshot{ErrorRootCount: 1, LastError: err.Error()}, false)
			return
		}
		c.syncUserRoots(rebuildCtx)
		c.syncToolbarMsg(rebuildCtx, true)

		// Wait for filesearch to finish indexing before starting content crawl.
		c.waitForFileSearchIdle(rebuildCtx)

		// Restart content crawl if enabled. RebuildIndex removed the old
		// contentsearch.db, so this will open a fresh DB and do a full crawl.
		// The hook is installed before the crawl so concurrent changes are retained.
		if c.isContentSearchCurrent(rebuildCtx, generation) {
			c.requestContentCrawl(rebuildCtx, generation)
		}
	})
}

func (c *FileSearchPlugin) buildFileSearchRefinements(ctx context.Context) []plugin.QueryRefinement {
	return []plugin.QueryRefinement{
		c.buildFileSearchTypeRefinement(ctx),
	}
}

func (c *FileSearchPlugin) buildFileSearchTypeRefinement(ctx context.Context) plugin.QueryRefinement {
	// Feature addition: type filtering belongs in QueryRefinement instead of
	// command syntax so users can keep typing the same file query while quickly
	// narrowing results to files or folders from the keyboard. Content is only
	// offered when that search mode is enabled so the extra chip stays hidden
	// for name-only users.
	return plugin.QueryRefinement{
		Id:           fileSearchTypeRefinementKey,
		Title:        "i18n:plugin_file_refinement_type",
		Type:         plugin.QueryRefinementTypeSingleSelect,
		DefaultValue: []string{fileSearchTypeRefinementAll},
		Hotkey:       fileSearchPlatformHotkey("t"),
		Persist:      false,
		Options:      fileSearchTypeRefinementOptions(c.isContentSearchEnabled(ctx)),
	}
}

func fileSearchTypeRefinementOptions(includeContent bool) []plugin.QueryRefinementOption {
	options := []plugin.QueryRefinementOption{
		{Value: fileSearchTypeRefinementAll, Title: "i18n:plugin_file_refinement_type_all"},
		{Value: fileSearchTypeRefinementFile, Title: "i18n:plugin_file_refinement_type_file"},
		{Value: fileSearchTypeRefinementFolder, Title: "i18n:plugin_file_refinement_type_folder"},
	}
	if includeContent {
		options = append(options, plugin.QueryRefinementOption{
			Value: fileSearchTypeRefinementContent,
			Title: "i18n:plugin_file_refinement_type_content",
		})
	}
	return options
}

func fileSearchPlatformHotkey(key string) string {
	return util.PrimaryHotkey(key)
}

func selectedFileSearchType(query plugin.Query) string {
	switch query.Refinements[fileSearchTypeRefinementKey] {
	case fileSearchTypeRefinementFile, fileSearchTypeRefinementFolder, fileSearchTypeRefinementContent:
		return query.Refinements[fileSearchTypeRefinementKey]
	default:
		return fileSearchTypeRefinementAll
	}
}

func refineFileSearchResults(results []filesearch.SearchResult, selectedType string, limit int) []filesearch.SearchResult {
	refined := make([]filesearch.SearchResult, 0, len(results))
	for _, result := range results {
		switch selectedType {
		case fileSearchTypeRefinementFile:
			if result.IsDir {
				continue
			}
		case fileSearchTypeRefinementFolder:
			if !result.IsDir {
				continue
			}
		}
		refined = append(refined, result)
	}

	if limit > 0 && len(refined) > limit {
		return append([]filesearch.SearchResult(nil), refined[:limit]...)
	}
	return refined
}

func resolveFileSearchResultIcon(ctx context.Context, result filesearch.SearchResult, fileTypeIcons map[string]common.WoxImage, diagnostics *fileSearchQueryDiagnostics) common.WoxImage {
	if result.IsDir {
		diagnostics.directoryCount++
		// Feature addition: macOS .app bundles are indexed as directories, so the
		// old directory-first branch always returned the generic folder icon and
		// bypassed the same bundle icon resolver used by the App plugin. Keep this
		// narrow to .app packages so ordinary folders do not pay per-path icon cost.
		if shouldResolveFileSearchMacAppBundleIcon(result.Path) {
			return common.NewWoxImageLazyLoadCandidate(common.NewWoxImageFileIcon(result.Path), common.ResultListIconSize)
		}
		return icons.Get(icons.ResultFolder)
	}

	extension := strings.ToLower(strings.TrimSpace(filepath.Ext(result.Path)))
	if util.IsWindows() && (extension == ".exe" || extension == ".dll" || extension == ".ico") {
		// Icon containers need per-file artwork. Handle ICO before image thumbnails
		// so native extraction stays lazy and never delays the search results.
		return common.NewWoxImageLazyLoadCandidate(common.NewWoxImageFileIcon(result.Path), common.ResultListIconSize)
	}

	if shouldUseFileSearchImageThumbnail(result.Path) {
		diagnostics.thumbnailCount++
		// Existence checks and image decoding belong to visible-icon hydration.
		// Even a missing image must not add per-result filesystem work to a query.
		return common.NewWoxImageLazyLoadCandidate(common.NewWoxImageAbsolutePath(result.Path), common.ResultListIconSize)
	}

	if cachedIcon, ok := fileTypeIcons[extension]; ok {
		return cachedIcon
	}
	// The converter defers a type source before probing raster caches and
	// supplies the target size when it creates the lazy marker.
	icon := common.NewWoxImageFileTypeIcon(extension)
	fileTypeIcons[extension] = icon
	return icon
}

func shouldResolveFileSearchMacAppBundleIcon(directoryPath string) bool {
	if !util.IsMacOS() {
		return false
	}

	cleanPath := strings.TrimRight(strings.TrimSpace(directoryPath), string(filepath.Separator))
	return strings.EqualFold(filepath.Ext(cleanPath), ".app")
}

func shouldUseFileSearchImageThumbnail(filePath string) bool {
	switch strings.ToLower(filepath.Ext(strings.TrimSpace(filePath))) {
	case ".avif", ".bmp", ".gif", ".heic", ".heif", ".ico", ".jpeg", ".jpg", ".png", ".svg", ".tif", ".tiff", ".webp":
		return true
	default:
		return false
	}
}

func (c *FileSearchPlugin) syncUserRoots(ctx context.Context) {
	if c.engine == nil {
		return
	}

	// Setting callbacks run asynchronously. A stale callback that already
	// sampled roots must not overwrite a newer SaveSetting after it finishes.
	generation := c.rootsSyncGeneration.Add(1)
	c.rootsSyncMu.Lock()
	defer c.rootsSyncMu.Unlock()
	if generation != c.rootsSyncGeneration.Load() {
		return
	}

	effectiveRoots := c.getEngineRootPaths(ctx)
	c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("Syncing file search roots: %d roots", len(effectiveRoots)))
	if err := c.engine.SyncUserRoots(ctx, effectiveRoots); err != nil {
		c.api.Log(ctx, plugin.LogLevelError, "Failed to sync file search roots: "+diagnostic.ErrorKind(err))
	}
}

// getEngineRootPaths returns the local name-index roots. Filename directories
// are omitted when the Windows service already owns full-disk filename search.
// Content directories stay included here; the engine omits those already
// covered by native volumes and scans only the remaining configured roots.
func (c *FileSearchPlugin) getEngineRootPaths(ctx context.Context) []string {
	var paths []string
	if !c.usesServiceFilenameIndex() {
		paths = append(paths, c.getConfiguredRootPaths(ctx)...)
	}
	if c.isContentSearchEnabled(ctx) {
		paths = append(paths, c.getConfiguredContentRootPaths(ctx)...)
	}
	return filesearch.NormalizeUserRootPaths(ctx, paths)
}

// NativeVolumeRoots supplies the read-only filename roots shown in Settings.
func (c *FileSearchPlugin) NativeVolumeRoots() []string {
	if c.engine == nil {
		return nil
	}
	return c.engine.NativeVolumeRoots()
}

func (c *FileSearchPlugin) usesServiceFilenameIndex() bool {
	return runtime.GOOS == "windows" && filesearchservice.IsRunning()
}

func (c *FileSearchPlugin) getEffectiveContentRootPaths(ctx context.Context) []string {
	return filesearch.NormalizeUserRootPaths(ctx, c.getConfiguredContentRootPaths(ctx))
}

func (c *FileSearchPlugin) getConfiguredRootPaths(ctx context.Context) []string {
	return c.parseConfiguredRootPaths(ctx, fileRootsSettingKey, false)
}

func (c *FileSearchPlugin) getConfiguredContentRootPaths(ctx context.Context) []string {
	// Missing or unreadable contentRoots falls back to filename roots so
	// upgrades before the split migration still crawl the same directories.
	return c.parseConfiguredRootPaths(ctx, contentRootsSettingKey, true)
}

func (c *FileSearchPlugin) parseConfiguredRootPaths(ctx context.Context, key string, fallbackToFilenameRoots bool) []string {
	raw := strings.TrimSpace(c.api.GetSetting(ctx, key))
	if raw == "" {
		if fallbackToFilenameRoots {
			return c.getConfiguredRootPaths(ctx)
		}
		return nil
	}

	paths, err := parseFileSearchRootSettingJSON(raw)
	if err != nil {
		c.api.Log(ctx, plugin.LogLevelWarning, fmt.Sprintf("Failed to parse %s setting: %s", key, diagnostic.ErrorKind(err)))
		if fallbackToFilenameRoots {
			return c.getConfiguredRootPaths(ctx)
		}
		return nil
	}
	return paths
}

// parseFileSearchRootSettingJSON expands a roots/contentRoots table value into
// cleaned directory paths. An empty JSON array is a deliberate empty list.
func parseFileSearchRootSettingJSON(raw string) ([]string, error) {
	var roots []fileRootSetting
	if err := json.Unmarshal([]byte(raw), &roots); err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(roots))
	for _, root := range roots {
		if path := expandFileSearchRootPath(root.Path); path != "" {
			paths = append(paths, path)
		}
	}
	return paths, nil
}

func (c *FileSearchPlugin) syncIgnorePatterns(ctx context.Context) {
	if c.indexPolicy == nil {
		return
	}

	patterns := c.getConfiguredIgnorePatternValues(ctx)
	c.indexPolicy.SetIgnorePatterns(patterns)
	c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("Syncing file search ignore patterns: %d patterns", len(patterns)))
	if c.engine != nil {
		// Feature addition: ignore rules now come from plugin settings, so changing
		// them must rebuild the index. Updating the shared policy alone would only
		// affect future file-system events and would leave already-indexed ignored
		// paths visible until some unrelated full scan happened.
		c.engine.UpdatePolicy(c.indexPolicy.toFilesearchPolicy())
	}
}

func (c *FileSearchPlugin) syncSkipHiddenFiles(ctx context.Context) {
	if c.indexPolicy == nil {
		return
	}

	enabled := c.getConfiguredSkipHiddenFiles(ctx)
	c.indexPolicy.SetSkipHiddenFiles(enabled)
	c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("Syncing file search hidden-file policy: skipHiddenFiles=%t", enabled))
	if c.engine != nil {
		// Feature addition: hidden-file behavior is now controlled independently
		// from user glob patterns. Updating it must request a rescan so rows that
		// became included or excluded are reconciled with the new policy.
		c.engine.UpdatePolicy(c.indexPolicy.toFilesearchPolicy())
	}
}

func (c *FileSearchPlugin) getConfiguredIgnorePatternValues(ctx context.Context) []string {
	raw := strings.TrimSpace(c.api.GetSetting(ctx, fileIgnorePatternsSettingKey))
	if raw == "" {
		return appendRequiredFileSearchIgnorePatterns(defaultFileSearchIgnorePatterns)
	}

	var patterns []fileIgnorePatternSetting
	if err := json.Unmarshal([]byte(raw), &patterns); err != nil {
		c.api.Log(ctx, plugin.LogLevelWarning, "Failed to parse file search ignore patterns setting: "+diagnostic.ErrorKind(err))
		return appendRequiredFileSearchIgnorePatterns(defaultFileSearchIgnorePatterns)
	}

	values := make([]string, 0, len(patterns))
	for _, pattern := range patterns {
		if value := strings.TrimSpace(pattern.Pattern); value != "" {
			values = append(values, value)
		}
	}
	return appendRequiredFileSearchIgnorePatterns(values)
}

func appendRequiredFileSearchIgnorePatterns(patterns []string) []string {
	values := append([]string(nil), patterns...)
	required := indexpolicy.WoxFileSearchStorageIgnorePattern
	if containsFileSearchIgnorePattern(values, required) {
		return values
	}

	// Bug fix: existing users can already have a serialized ignorePatterns value
	// from before Wox's own storage was excluded. Keep the internal storage rule
	// mandatory so the scanner cannot index its SQLite DB and self-trigger future
	// FSEvents/USN dirty batches.
	return append(values, required)
}

func containsFileSearchIgnorePattern(patterns []string, target string) bool {
	target = strings.TrimSpace(target)
	for _, pattern := range patterns {
		if strings.EqualFold(strings.TrimSpace(pattern), target) {
			return true
		}
	}
	return false
}

func (c *FileSearchPlugin) getConfiguredSkipHiddenFiles(ctx context.Context) bool {
	raw := strings.TrimSpace(c.api.GetSetting(ctx, fileSkipHiddenFilesSettingKey))
	if raw == "" {
		return true
	}

	enabled, err := strconv.ParseBool(raw)
	if err != nil {
		c.api.Log(ctx, plugin.LogLevelWarning, "Failed to parse file search skip hidden files setting: "+diagnostic.ErrorKind(err))
		return true
	}
	return enabled
}

func (c *FileSearchPlugin) getConfiguredShowPreview(ctx context.Context) bool {
	raw := strings.TrimSpace(c.api.GetSetting(ctx, fileShowPreviewSettingKey))
	if raw == "" {
		return true
	}

	enabled, err := strconv.ParseBool(raw)
	if err != nil {
		c.api.Log(ctx, plugin.LogLevelWarning, "Failed to parse file search show preview setting: "+diagnostic.ErrorKind(err))
		return true
	}
	return enabled
}

func defaultFileSearchRootPathsJSON() string {
	// Feature change: search roots are now fully visible configuration. The old
	// implementation appended hidden Desktop/Documents/Downloads/Pictures roots,
	// which made the table look optional while the engine still indexed paths the
	// user could not see or remove. New installs show the home directory as the
	// default row, and migration backfills the same visible root for existing users.
	if util.IsTestMode() {
		return "[]"
	}

	homeDir, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(homeDir) == "" {
		return "[]"
	}

	data, err := json.Marshal([]fileRootSetting{{Path: filepath.Clean(homeDir)}})
	if err != nil {
		return "[]"
	}
	return string(data)
}

func expandFileSearchRootPath(rawPath string) string {
	path := strings.TrimSpace(rawPath)
	if path == "" {
		return ""
	}

	if path == "~" || strings.HasPrefix(path, "~/") {
		homeDir, err := os.UserHomeDir()
		if err != nil || strings.TrimSpace(homeDir) == "" {
			return filepath.Clean(path)
		}
		if path == "~" {
			return filepath.Clean(homeDir)
		}
		// Bug fix: users and migrations can store a home-relative root. Expanding it
		// before SyncUserRoots keeps the engine's persisted root identity absolute,
		// so duplicate checks and change-feed paths compare the same representation.
		return filepath.Clean(filepath.Join(homeDir, strings.TrimPrefix(path, "~/")))
	}

	return filepath.Clean(path)
}

func defaultFileSearchIgnorePatternsJSON() string {
	rows := make([]fileIgnorePatternSetting, 0, len(defaultFileSearchIgnorePatterns))
	for _, pattern := range defaultFileSearchIgnorePatterns {
		rows = append(rows, fileIgnorePatternSetting{Pattern: pattern})
	}

	data, err := json.Marshal(rows)
	if err != nil {
		return "[]"
	}
	return string(data)
}

// contentSearchExtensionSetting is the JSON row shape for the
// contentSearchExtensions table setting: [{"Extension":"txt"},...].
type contentSearchExtensionSetting struct {
	Extension string `json:"Extension"`
}

func defaultContentSearchExtensionsJSON() string {
	exts := filesearch.ContentDefaultExtensions()
	rows := make([]contentSearchExtensionSetting, 0, len(exts))
	for _, ext := range exts {
		rows = append(rows, contentSearchExtensionSetting{Extension: ext})
	}
	data, err := json.Marshal(rows)
	if err != nil {
		return "[]"
	}
	return string(data)
}

// getConfiguredContentExtensions reads the contentSearchExtensions table
// setting and returns the extension list. Falls back to defaults on parse error.
func (c *FileSearchPlugin) getConfiguredContentExtensions(ctx context.Context) []string {
	return filesearch.ContentExtensionListFromSetting(c.api.GetSetting(ctx, contentSearchExtensionsKey))
}

func (c *FileSearchPlugin) syncToolbarMsg(ctx context.Context, includeReady bool) {
	if c.engine == nil {
		c.api.ClearToolbarMsg(ctx, fileSearchToolbarMsgID)
		return
	}

	status, err := c.engine.GetStatus(ctx)
	if err != nil {
		c.api.Log(ctx, plugin.LogLevelWarning, "Failed to load file search status: "+diagnostic.ErrorKind(err))
		return
	}

	c.syncToolbarMsgWithStatus(ctx, status, includeReady)
}

func (c *FileSearchPlugin) syncToolbarMsgWithStatus(ctx context.Context, status filesearch.StatusSnapshot, includeReady bool) {
	if msg, ok := c.serviceUpdateToolbarMsg(ctx); ok {
		c.cancelCompletionToolbarHold()
		if c.takeToolbarMsgUpdate(buildToolbarMsgSignature(msg)) {
			c.api.ShowToolbarMsg(ctx, msg)
		}
		return
	}
	completionSummary := isFullIndexCompletionSummary(status)
	toolbarMsg, found := c.buildToolbarMsgFromStatus(ctx, status, includeReady)
	if !found {
		// Bug fix: a full-index completion summary is followed immediately by an
		// idle status snapshot after the scanner clears its transient run state.
		// Keep that summary visible briefly instead of letting the idle snapshot
		// clear it within a single UI frame.
		if c.shouldHoldCompletionToolbar() {
			return
		}
		c.cancelCompletionToolbarHold()
		c.syncIndexedFileCount(ctx, c.engine, 0)
		return
	}

	if !completionSummary && !statusHasToolbarError(status) && c.shouldHoldCompletionToolbar() && status.ActiveRunKind != filesearch.RunKindFull {
		// Bug fix: the completion hold used to protect only against the idle clear
		// emitted after the scanner removed its transient run state. A quick follow-up
		// incremental run could still replace the "Indexed ..." summary in the next
		// frame. A newly started full rebuild must replace the summary immediately.
		return
	}

	signature := buildToolbarMsgSignature(toolbarMsg)
	// Only push toolbar updates when the rendered snapshot changes. The status
	// listener can emit many identical preparation snapshots, and forwarding each one
	// forced redundant ShowToolbarMsg round-trips plus duplicate debug logs.
	if !c.takeToolbarMsgUpdate(signature) {
		return
	}

	if completionSummary {
		c.scheduleCompletionToolbarClear(ctx, c.armCompletionToolbarHold())
	} else {
		// Any live progress/error toolbar replaces the completion summary and must
		// invalidate its delayed clear so a new index run is not cleared by an old timer.
		c.cancelCompletionToolbarHold()
	}
	c.logToolbarStatusSnapshot(ctx, status)
	c.api.ShowToolbarMsg(ctx, toolbarMsg)
}

func (c *FileSearchPlugin) buildToolbarMsgFromStatus(ctx context.Context, status filesearch.StatusSnapshot, includeReady bool) (plugin.ToolbarMsg, bool) {
	if isFullIndexCompletionSummary(status) {
		return plugin.ToolbarMsg{
			Id:        fileSearchToolbarMsgID,
			IsPersist: true,
			Title:     c.buildFullIndexCompletedToolbarTitle(ctx, status),
			Icon:      fileIcon,
		}, true
	}

	if !includeReady && !status.IsIndexing && !statusHasToolbarError(status) {
		return plugin.ToolbarMsg{}, false
	}

	title := c.api.GetTranslation(ctx, "plugin_file_status_error")
	icon := icons.Get(icons.ActionRunAsAdministrator)
	progress := (*int)(nil)
	indeterminate := false
	hasPermissionError := util.IsMacOS() && isFileAccessPermissionError(status.LastError)
	if status.IsIndexing {
		if shouldSuppressShortIncrementalToolbar(status) {
			return plugin.ToolbarMsg{}, false
		}
		// Feature change: keep the Raycast-style compact status, but name the
		// active run kind explicitly. Full runs are user-visible rebuilds, while
		// incremental runs often reconcile dirty watcher events immediately after
		// a rebuild; using the same text made that expected follow-up look like a
		// duplicate full index.
		title = c.buildIndexingToolbarTitle(ctx, status)
		// Bug fix: the compact indexing message still belongs to File Search.
		// Keep the plugin icon visible and let the progress field own only the
		// activity spinner, instead of clearing the icon to remove old phase noise.
		icon = fileIcon
		indeterminate = true
	} else if hasPermissionError {
		title = c.api.GetTranslation(ctx, "plugin_file_status_permission")
	} else if !statusHasToolbarError(status) {
		return plugin.ToolbarMsg{}, false
	}

	if statusHasToolbarError(status) && !status.IsIndexing {
		title = c.decorateRootErrorToolbarTitle(ctx, title, status)
	}

	return plugin.ToolbarMsg{
		Id:            fileSearchToolbarMsgID,
		IsPersist:     true,
		Title:         title,
		Icon:          icon,
		Progress:      progress,
		Indeterminate: indeterminate,
		Actions:       c.toolbarMsgActions(ctx, status, hasPermissionError),
	}, true
}

func shouldSuppressShortIncrementalToolbar(status filesearch.StatusSnapshot) bool {
	// UX optimization: most direct-delta incremental runs finish in well under a
	// second. Showing a toolbar message for those fast background reconciles
	// creates visible noise without helping the user, so keep them silent unless
	// the run crosses the minimum display threshold. Error snapshots are never
	// suppressed because they may require user action.
	return status.IsIndexing &&
		status.ActiveRunKind == filesearch.RunKindIncremental &&
		status.ActiveRunElapsedMs < incrementalToolbarMinimumShowMs &&
		status.ErrorRootCount == 0 &&
		status.LastError == ""
}

func isFullIndexCompletionSummary(status filesearch.StatusSnapshot) bool {
	return status.ActiveRunKind == filesearch.RunKindFull &&
		status.ActiveRunStatus == filesearch.RunStatusCompleted &&
		status.ActiveRunElapsedMs > 0 && !statusHasToolbarError(status)
}

func statusHasToolbarError(status filesearch.StatusSnapshot) bool {
	return status.ErrorRootCount > 0 || status.LastError != ""
}

func (c *FileSearchPlugin) buildFullIndexCompletedToolbarTitle(ctx context.Context, status filesearch.StatusSnapshot) string {
	fileCount := status.ActiveRunFileCount
	if fileCount < 0 {
		fileCount = 0
	}
	if fileCount == 0 {
		// Bug fix: the scanner may occasionally be unable to read final counts at
		// the exact completion boundary even though the index is searchable. In that
		// case, omit the count instead of showing a false "0 files" summary.
		return fmt.Sprintf(
			c.api.GetTranslation(ctx, "plugin_file_status_index_complete_no_count"),
			c.formatFileSearchIndexDuration(ctx, status.ActiveRunElapsedMs),
		)
	}

	// Feature addition: full indexing now ends with a Raycast-style summary.
	// The core emits this only after full-run bulk SQLite maintenance finishes,
	// so the count and duration describe the complete persisted index rather
	// than the earlier executor completion snapshot.
	averageRate := estimateCompletedIndexRate(fileCount, status.ActiveRunElapsedMs)
	return fmt.Sprintf(
		c.api.GetTranslation(ctx, "plugin_file_status_index_complete"),
		formatFileSearchCount(fileCount),
		c.formatFileSearchIndexDuration(ctx, status.ActiveRunElapsedMs),
		formatFileSearchCount(averageRate),
	)
}

func (c *FileSearchPlugin) buildIndexingToolbarTitle(ctx context.Context, status filesearch.StatusSnapshot) string {
	indexedFileCount := status.ActiveRunFileCount
	switch status.ActiveRunKind {
	case filesearch.RunKindFull:
		elapsed := c.formatFileSearchIndexDuration(ctx, status.ActiveRunElapsedMs)
		if status.ActiveRunElapsedMs <= 0 {
			elapsed = fmt.Sprintf(c.api.GetTranslation(ctx, "plugin_file_status_index_duration_seconds"), 0)
		}
		if status.ActiveRunStatus == filesearch.RunStatusFinalizing {
			// Column construction and publication can outlast ingestion. Keep the
			// count and elapsed time visible instead of freezing the last scan rate.
			return fmt.Sprintf(c.api.GetTranslation(ctx, "plugin_file_status_full_indexing_saving"), formatFileSearchCount(indexedFileCount), elapsed)
		}
		return fmt.Sprintf(
			c.api.GetTranslation(ctx, "plugin_file_status_full_indexing_progress"),
			formatFileSearchCount(indexedFileCount),
			formatFileSearchCount(estimateActiveIndexRate(indexedFileCount, status.ActiveRunElapsedMs)),
			elapsed,
		)
	case filesearch.RunKindIncremental:
		if status.ActiveJobKind == filesearch.JobKindFinalizeRoot && status.ActiveRunStatus == filesearch.RunStatusFinalizing {
			// UX fix: incremental streaming can write many small SQLite batches while
			// it scans, so showing "saving index" for every write makes the toolbar
			// alternate with elapsed progress. Reserve the saving text for the final
			// root finalize job, which is the single end-of-run persistence boundary.
			return c.api.GetTranslation(ctx, "plugin_file_status_incremental_indexing_saving")
		}
		// Bug fix: incremental reconciles can spend most of their time applying a
		// scoped SQLite diff after the scanner has already counted files. Showing
		// a per-second rate during that long apply phase made old snapshots look
		// impossibly fast, so incremental status reports the real elapsed boundary
		// instead of a derived throughput.
		return fmt.Sprintf(
			c.api.GetTranslation(ctx, "plugin_file_status_incremental_indexing_elapsed"),
			formatFileSearchCount(indexedFileCount),
			c.formatFileSearchIndexDuration(ctx, status.ActiveRunElapsedMs),
		)
	}
	indexRate := estimateActiveIndexRate(indexedFileCount, status.ActiveRunElapsedMs)
	// Bug fix: live indexing status should never fall back to internal phase
	// text such as "writing index" or "syncing". A zero value is valid at the
	// beginning of a run. The run-kind-specific key also prevents post-full
	// incremental reconciliation from being rendered as a second identical index;
	// the generic key remains only for legacy/root-only snapshots that do not
	// carry a run kind yet.
	return fmt.Sprintf(
		c.api.GetTranslation(ctx, "plugin_file_status_indexing_progress"),
		formatFileSearchCount(indexedFileCount),
		formatFileSearchCount(indexRate),
	)
}

func formatFileSearchCount(value int64) string {
	if value < 0 {
		value = 0
	}
	text := fmt.Sprintf("%d", value)
	if len(text) <= 3 {
		return text
	}

	var builder strings.Builder
	prefixLen := len(text) % 3
	if prefixLen == 0 {
		prefixLen = 3
	}
	builder.WriteString(text[:prefixLen])
	for index := prefixLen; index < len(text); index += 3 {
		builder.WriteByte(',')
		builder.WriteString(text[index : index+3])
	}
	return builder.String()
}

func estimateActiveIndexRate(indexedFileCount int64, elapsedMs int64) int64 {
	if indexedFileCount <= 0 || elapsedMs <= 0 {
		return 0
	}
	// Bug fix: toolbar signatures include the rendered title. Computing the rate
	// from raw milliseconds changed the title on nearly every status snapshot,
	// which defeated duplicate suppression and spammed ShowToolbarMsg during one
	// run. Whole-second buckets preserve the visible throughput signal without
	// making every millisecond a distinct UI state.
	elapsedSeconds := elapsedMs / 1000
	if elapsedSeconds <= 0 {
		elapsedSeconds = 1
	}
	return indexedFileCount / elapsedSeconds
}

func estimateCompletedIndexRate(indexedFileCount int64, elapsedMs int64) int64 {
	if indexedFileCount <= 0 || elapsedMs <= 0 {
		return 0
	}
	rate := (indexedFileCount*1000 + elapsedMs/2) / elapsedMs
	if rate <= 0 {
		return 1
	}
	return rate
}

func (c *FileSearchPlugin) formatFileSearchIndexDuration(ctx context.Context, elapsedMs int64) string {
	if elapsedMs < 0 {
		elapsedMs = 0
	}
	seconds := (elapsedMs + 999) / 1000
	if seconds <= 0 {
		seconds = 1
	}
	if seconds < 60 {
		return fmt.Sprintf(c.api.GetTranslation(ctx, "plugin_file_status_index_duration_seconds"), seconds)
	}

	minutes := seconds / 60
	remainingSeconds := seconds % 60
	if minutes < 60 {
		return fmt.Sprintf(c.api.GetTranslation(ctx, "plugin_file_status_index_duration_minutes"), minutes, remainingSeconds)
	}

	hours := minutes / 60
	remainingMinutes := minutes % 60
	return fmt.Sprintf(c.api.GetTranslation(ctx, "plugin_file_status_index_duration_hours"), hours, remainingMinutes)
}

func (c *FileSearchPlugin) handleStatusChanged(status filesearch.StatusSnapshot) {
	c.syncToolbarMsgWithStatus(util.NewTraceContext(), status, false)
}

func (c *FileSearchPlugin) takeToolbarMsgUpdate(signature string) bool {
	c.toolbarMsgStateMu.Lock()
	defer c.toolbarMsgStateMu.Unlock()
	c.toolbarRevision++

	if c.lastToolbarMsgSignature == signature {
		return false
	}

	c.lastToolbarMsgSignature = signature
	return true
}

func (c *FileSearchPlugin) resetToolbarMsgState() {
	c.toolbarMsgStateMu.Lock()
	defer c.toolbarMsgStateMu.Unlock()

	c.toolbarQueryActive = false
	c.toolbarRevision++
	c.contentToolbarMsg = nil
	c.contentToolbarGeneration++
	c.lastToolbarMsgSignature = ""
	c.completionHoldUntilMs = 0
	c.completionHoldGeneration++
}

func (c *FileSearchPlugin) shouldHoldCompletionToolbar() bool {
	c.toolbarMsgStateMu.Lock()
	defer c.toolbarMsgStateMu.Unlock()

	return c.completionHoldUntilMs > util.GetSystemTimestamp()
}

func (c *FileSearchPlugin) armCompletionToolbarHold() int64 {
	c.toolbarMsgStateMu.Lock()
	defer c.toolbarMsgStateMu.Unlock()

	// Bug fix: the scanner reports the completion summary and then clears its
	// transient run state immediately. Store an explicit hold window in the
	// plugin layer because this is display policy, not indexer state.
	c.completionHoldGeneration++
	c.completionHoldUntilMs = util.GetSystemTimestamp() + fullIndexCompletionToolbarHoldMs
	c.toolbarRevision++
	return c.completionHoldGeneration
}

func (c *FileSearchPlugin) cancelCompletionToolbarHold() {
	c.toolbarMsgStateMu.Lock()
	defer c.toolbarMsgStateMu.Unlock()

	if c.completionHoldUntilMs == 0 {
		return
	}
	c.completionHoldUntilMs = 0
	c.completionHoldGeneration++
}

func (c *FileSearchPlugin) clearCompletionToolbarIfCurrent(ctx context.Context, generation int64) {
	c.toolbarMsgStateMu.Lock()

	if c.completionHoldGeneration != generation || c.completionHoldUntilMs == 0 || c.completionHoldUntilMs > util.GetSystemTimestamp() {
		c.toolbarMsgStateMu.Unlock()
		return
	}
	// Keep the generation check and clear request under the same lock. Otherwise
	// a new index run could publish progress with the same toolbar id in the tiny
	// gap between validating the old timer and sending ClearToolbarMsg.
	c.completionHoldUntilMs = 0
	c.completionHoldGeneration++
	c.lastToolbarMsgSignature = ""
	c.toolbarRevision++
	revision := c.toolbarRevision
	c.api.ClearToolbarMsg(ctx, fileSearchToolbarMsgID)
	c.toolbarMsgStateMu.Unlock()
	c.syncIndexedFileCount(ctx, c.engine, revision)
}

func (c *FileSearchPlugin) scheduleCompletionToolbarClear(ctx context.Context, generation int64) {
	clearCtx := util.NewTraceContext()
	util.Go(clearCtx, "filesearch completion toolbar clear", func() {
		time.Sleep(time.Duration(fullIndexCompletionToolbarHoldMs) * time.Millisecond)
		// The generation check prevents a delayed completion clear from removing
		// toolbar progress for a newer index run that reused the same toolbar id.
		c.clearCompletionToolbarIfCurrent(clearCtx, generation)
	})
}

func (c *FileSearchPlugin) logToolbarStatusSnapshot(ctx context.Context, status filesearch.StatusSnapshot) {
	// c.api.Log(ctx, plugin.LogLevelDebug, fmt.Sprintf(
	// 	"File search status: roots=%d preparing=%d scanning=%d syncing=%d writing=%d finalizing=%d errors=%d active=%s run=%s stage=%s progress=%d/%d run_progress=%d/%d root=%d/%d dirs=%d/%d items=%d/%d pending=%d/%d discovered=%d initial=%v",
	// 	status.RootCount,
	// 	status.PreparingRootCount,
	// 	status.ScanningRootCount,
	// 	status.SyncingRootCount,
	// 	status.WritingRootCount,
	// 	status.FinalizingRootCount,
	// 	status.ErrorRootCount,
	// 	status.ActiveRootStatus,
	// 	status.ActiveRunStatus,
	// 	status.ActiveStage,
	// 	status.ActiveProgressCurrent,
	// 	status.ActiveProgressTotal,
	// 	status.RunProgressCurrent,
	// 	status.RunProgressTotal,
	// 	status.ActiveRootIndex,
	// 	status.ActiveRootTotal,
	// 	status.ActiveDirectoryIndex,
	// 	status.ActiveDirectoryTotal,
	// 	status.ActiveItemCurrent,
	// 	status.ActiveItemTotal,
	// 	status.PendingDirtyRootCount,
	// 	status.PendingDirtyPathCount,
	// 	status.ActiveDiscoveredCount,
	// 	status.IsInitialIndexing,
	// ))
}

func buildToolbarMsgSignature(msg plugin.ToolbarMsg) string {
	progress := "nil"
	if msg.Progress != nil {
		progress = fmt.Sprintf("%d", *msg.Progress)
	}

	actionParts := make([]string, 0, len(msg.Actions))
	for _, action := range msg.Actions {
		actionParts = append(actionParts, strings.Join([]string{
			action.Id,
			action.Name,
			action.ContextData["details"],
			action.Icon.String(),
			action.Hotkey,
			fmt.Sprintf("%t", action.IsDefault),
			fmt.Sprintf("%t", action.PreventHideAfterAction),
		}, "|"))
	}

	return strings.Join([]string{
		msg.Id,
		msg.Title,
		msg.Icon.String(),
		fmt.Sprintf("%t", msg.HideIcon),
		progress,
		fmt.Sprintf("%t", msg.Indeterminate),
		strings.Join(actionParts, "||"),
	}, ":::")
}

func (c *FileSearchPlugin) logQueryDiagnostics(ctx context.Context, queryID string, diagnostics fileSearchQueryDiagnostics, resultCount int, totalElapsedMs int64) {
	msg := fmt.Sprintf(
		"file_search query diagnostics: id=%s total=%dms toolbar=%dms search=%dms build=%dms stat=%dms stat_calls=%d stat_miss=%d results=%d dirs=%d thumbnails=%d",
		queryID,
		totalElapsedMs,
		diagnostics.toolbarElapsedMs,
		diagnostics.searchElapsedMs,
		diagnostics.buildElapsedMs,
		diagnostics.statElapsedMs,
		diagnostics.statCount,
		diagnostics.statMissCount,
		resultCount,
		diagnostics.directoryCount,
		diagnostics.thumbnailCount,
	)

	if totalElapsedMs >= slowFileSearchQueryThresholdMs ||
		diagnostics.searchElapsedMs >= slowFileSearchStageThresholdMs ||
		diagnostics.buildElapsedMs >= slowFileSearchStageThresholdMs ||
		diagnostics.statElapsedMs >= slowFileSearchStageThresholdMs {
		c.api.Log(ctx, plugin.LogLevelInfo, "slow "+msg)
		return
	}

	c.api.Log(ctx, plugin.LogLevelDebug, msg)
}

func (c *FileSearchPlugin) buildPreparingToolbarTitle(ctx context.Context, status filesearch.StatusSnapshot) string {
	if status.ActiveDiscoveredCount <= 0 {
		return c.api.GetTranslation(ctx, "plugin_file_status_preparing")
	}

	return fmt.Sprintf(
		c.api.GetTranslation(ctx, "plugin_file_status_preparing_progress"),
		status.ActiveDiscoveredCount,
	)
}

func (c *FileSearchPlugin) buildScanningToolbarTitle(ctx context.Context, status filesearch.StatusSnapshot) string {
	if status.ActiveDirectoryTotal <= 0 || status.ActiveItemTotal <= 0 {
		return c.api.GetTranslation(ctx, "plugin_file_status_indexing")
	}

	return fmt.Sprintf(
		c.api.GetTranslation(ctx, "plugin_file_status_scanning_progress"),
		status.ActiveDirectoryIndex,
		status.ActiveDirectoryTotal,
		status.ActiveItemCurrent,
		status.ActiveItemTotal,
	)
}

func (c *FileSearchPlugin) buildSyncingToolbarTitle(ctx context.Context, status filesearch.StatusSnapshot) string {
	if status.PendingDirtyRootCount <= 0 && status.PendingDirtyPathCount <= 0 {
		return c.api.GetTranslation(ctx, "plugin_file_status_syncing")
	}

	return fmt.Sprintf(
		c.api.GetTranslation(ctx, "plugin_file_status_syncing_progress"),
		status.PendingDirtyRootCount,
		status.PendingDirtyPathCount,
	)
}

func resolveToolbarProgressPercent(current int64, total int64) (int, bool) {
	if total <= 0 {
		return 0, false
	}

	progressValue := int((current * 100) / total)
	if progressValue < 0 {
		progressValue = 0
	}
	if progressValue > 100 {
		progressValue = 100
	}

	return progressValue, true
}

func decorateRunToolbarTitle(title string, status filesearch.StatusSnapshot) string {
	activity := buildRunActivityLabel(status)
	if strings.TrimSpace(activity) == "" {
		return title
	}
	return title + " · " + activity
}

func buildRunActivityLabel(status filesearch.StatusSnapshot) string {
	scopePath := strings.TrimSpace(status.ActiveScopePath)
	if scopePath == "" {
		scopePath = strings.TrimSpace(status.ActiveRootPath)
	}
	return shortenToolbarPath(scopePath, toolbarActivityPathMaxChars)
}

func normalizeToolbarPath(value string) string {
	normalized := strings.TrimSpace(value)
	normalized = strings.ReplaceAll(normalized, "/", `\`)
	for strings.Contains(normalized, `\\`) {
		normalized = strings.ReplaceAll(normalized, `\\`, `\`)
	}
	return strings.TrimRight(normalized, `\`)
}

func shortenToolbarPath(value string, maxChars int) string {
	normalized := normalizeToolbarPath(value)
	if normalized == "" || maxChars <= 0 || len(normalized) <= maxChars {
		return normalized
	}

	rootPrefix, segments := splitToolbarPath(normalized)
	if len(segments) == 0 {
		return normalized
	}
	if len(segments) == 1 {
		// The previous single-segment fallback returned only the tail with a
		// leading ellipsis, which hid the path head entirely. Keeping both ends
		// visible makes long file names and deep folder hints easier to
		// distinguish in the launcher toolbar.
		return trimToolbarMiddle(normalized, maxChars)
	}

	first := segments[0]
	last := segments[len(segments)-1]
	if candidate := joinToolbarPath(rootPrefix, []string{first, "...", last}); len(candidate) <= maxChars {
		return candidate
	}
	if candidate := joinToolbarPath(rootPrefix, []string{"...", last}); len(candidate) <= maxChars {
		return candidate
	}
	// The previous final fallback still produced `...\\tail`, which made
	// multiple active roots look identical whenever they shared the same
	// suffix. Center truncation keeps the drive/root and trailing segment at
	// the same time, matching the toolbar expectation for scan progress paths.
	return trimToolbarMiddle(normalized, maxChars)
}

func splitToolbarPath(normalized string) (string, []string) {
	if normalized == "" {
		return "", nil
	}

	rootPrefix := ""
	remainder := normalized
	if len(normalized) >= 3 && normalized[1] == ':' && normalized[2] == '\\' {
		rootPrefix = normalized[:3]
		remainder = normalized[3:]
	} else if strings.HasPrefix(normalized, `\`) {
		rootPrefix = `\`
		remainder = strings.TrimLeft(normalized, `\`)
	}

	rawSegments := strings.Split(remainder, `\`)
	segments := make([]string, 0, len(rawSegments))
	for _, segment := range rawSegments {
		if strings.TrimSpace(segment) == "" {
			continue
		}
		segments = append(segments, segment)
	}
	return rootPrefix, segments
}

func joinToolbarPath(rootPrefix string, segments []string) string {
	filtered := make([]string, 0, len(segments))
	for _, segment := range segments {
		if strings.TrimSpace(segment) == "" {
			continue
		}
		filtered = append(filtered, segment)
	}
	if len(filtered) == 0 {
		return strings.TrimRight(rootPrefix, `\`)
	}
	if rootPrefix == "" {
		return strings.Join(filtered, `\`)
	}
	return strings.TrimRight(rootPrefix, `\`) + `\` + strings.Join(filtered, `\`)
}

func trimToolbarMiddle(value string, maxChars int) string {
	if maxChars <= 0 || len(value) <= maxChars {
		return value
	}
	return util.EllipsisMiddle(value, maxChars)
}

func (c *FileSearchPlugin) decorateRootErrorToolbarTitle(ctx context.Context, title string, status filesearch.StatusSnapshot) string {
	parts := make([]string, 0, 2)
	errorRootPath := shortenToolbarPath(status.ErrorRootPath, toolbarActivityPathMaxChars)
	if errorRootPath != "" {
		parts = append(parts, errorRootPath)
	}

	errorReason := c.buildRootErrorToolbarReason(ctx, status.LastError)
	if errorReason != "" {
		parts = append(parts, errorReason)
	}

	if len(parts) == 0 {
		return title
	}
	// A generic "needs attention" banner is too vague when one configured root
	// fails. Keep the root and a short cause visible without turning the toolbar
	// into the full diagnostic surface.
	return title + " · " + strings.Join(parts, " · ")
}

// buildRootErrorToolbarReason condenses persisted scanner errors into a short
// cause that can fit beside the failing root in the launcher toolbar.
func (c *FileSearchPlugin) buildRootErrorToolbarReason(ctx context.Context, message string) string {
	message = strings.TrimSpace(message)
	if message == "" {
		return ""
	}

	normalized := strings.ToLower(message)
	if strings.Contains(normalized, "access is denied") || strings.Contains(normalized, "permission denied") || strings.Contains(normalized, "operation not permitted") {
		return c.getToolbarTranslation(ctx, "plugin_file_status_error_reason_access_denied", "Access denied")
	}

	return trimToolbarMiddle(lastToolbarErrorSegment(message), toolbarErrorReasonMaxChars)
}

// getToolbarTranslation keeps toolbar helpers usable in tests that do not wire
// the full plugin translation service.
func (c *FileSearchPlugin) getToolbarTranslation(ctx context.Context, key string, fallback string) string {
	if c == nil || c.api == nil {
		return fallback
	}

	translation := strings.TrimSpace(c.api.GetTranslation(ctx, key))
	if translation == "" || translation == key {
		return fallback
	}
	return translation
}

// lastToolbarErrorSegment keeps generic error fallbacks compact while retaining
// the usually actionable suffix from wrapped Go errors.
func lastToolbarErrorSegment(message string) string {
	message = strings.TrimSpace(message)
	if message == "" {
		return ""
	}

	parts := strings.Split(message, ":")
	for index := len(parts) - 1; index >= 0; index-- {
		part := strings.TrimSpace(parts[index])
		if part != "" {
			return part
		}
	}
	return message
}

// toolbarMsgActions offers recovery and copies the original scanner details rather than the abbreviated title.
func (c *FileSearchPlugin) toolbarMsgActions(ctx context.Context, status filesearch.StatusSnapshot, hasPermissionError bool) []plugin.ToolbarMsgAction {
	if status.IsIndexing || !statusHasToolbarError(status) {
		return nil
	}
	actions := []plugin.ToolbarMsgAction{}
	if hasPermissionError && util.IsMacOS() {
		actions = append(actions, plugin.ToolbarMsgAction{
			Id: "open-privacy", Name: "i18n:plugin_file_status_open_privacy_settings", Icon: icons.Get(icons.ActionRunAsAdministrator), Hotkey: util.PrimaryHotkey("enter"),
			Action: func(ctx context.Context, _ plugin.ToolbarMsgActionContext) {
				permission.OpenPrivacySecuritySettings(ctx)
			},
		})
	}
	actions = append(actions, plugin.ToolbarMsgAction{
		Id: "open-settings", Name: "i18n:plugin_file_status_open_settings", Icon: icons.Get(icons.ActionSettings), PreventHideAfterAction: true,
		Action: func(ctx context.Context, _ plugin.ToolbarMsgActionContext) {
			plugin.GetPluginManager().GetUI().OpenSettingWindow(ctx, common.SettingWindowContext{Path: "/plugin/setting", Param: PluginID})
		},
	})
	details := strings.TrimSpace(strings.Join([]string{status.ErrorRootPath, status.LastError}, "\n"))
	if details != "" {
		actions = append(actions, plugin.ToolbarMsgAction{
			Id: "copy-error", Name: "i18n:plugin_file_status_copy_error", Icon: icons.Get(icons.ActionCopy), PreventHideAfterAction: true,
			ContextData: common.ContextData{"details": details},
			Action: func(ctx context.Context, actionContext plugin.ToolbarMsgActionContext) {
				if err := clipboard.WriteText(actionContext.ContextData["details"]); err != nil {
					util.GetLogger().Error(ctx, "copy file index error: "+diagnostic.ErrorKind(err))
					c.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: "i18n:ui_toolbar_copy_failed"})
				}
			},
		})
	}
	return actions
}

func isFileAccessPermissionError(message string) bool {
	message = strings.ToLower(strings.TrimSpace(message))
	if message == "" {
		return false
	}

	return strings.Contains(message, "operation not permitted") || strings.Contains(message, "permission denied")
}
