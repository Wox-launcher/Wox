package system

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"path"
	"path/filepath"
	runtimedebug "runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
	"wox/common"
	"wox/common/icons"
	"wox/plugin"
	"wox/plugin/integration/notetool"
	"wox/plugin/system"
	"wox/plugin/system/migrateapply"
	shellplugin "wox/plugin/system/shell"
	"wox/setting/definition"
	"wox/setting/validator"
	"wox/util"
	"wox/util/clipboard"
	"wox/util/diagnostic"
	"wox/util/ocr"
	"wox/util/processmemory"
	"wox/util/shell"
	"wox/util/window"

	"github.com/disintegration/imaging"
	"github.com/google/uuid"
	"golang.org/x/image/bmp"
)

var clipboardIcon = icons.Get(icons.PluginClipboard)
var isKeepTextHistorySettingKey = "is_keep_text_history"
var textHistoryDaysSettingKey = "text_history_days"
var isKeepImageHistorySettingKey = "is_keep_image_history"
var imageHistoryDaysSettingKey = "image_history_days"
var clipboardImageTextRecognitionSettingKey = "image_text_recognition_enabled"
var clipboardOCRModelSettingKey = "ocr_model"
var primaryActionSettingKey = "primary_action"
var primaryActionValueCopy = "copy"
var primaryActionValuePaste = "paste"

// primaryActionCode returns the configured Enter action, defaulting to paste.
func (c *ClipboardPlugin) primaryActionCode(ctx context.Context) string {
	code := strings.TrimSpace(c.api.GetSetting(ctx, primaryActionSettingKey))
	if code == "" {
		return primaryActionValuePaste
	}
	return code
}

// applyCopyPastePrimaryAction puts Enter on the configured primary action and
// ctrl/cmd+enter on the other when paste to the active window is available.
func applyCopyPastePrimaryAction(copyAction *plugin.QueryResultAction, pasteAction *plugin.QueryResultAction, primaryActionCode string) {
	copyIsDefault := primaryActionCode == primaryActionValueCopy
	copyAction.IsDefault = copyIsDefault
	if pasteAction == nil {
		return
	}
	pasteAction.IsDefault = !copyIsDefault
	alternate := util.PrimaryHotkey("enter")
	if copyIsDefault {
		pasteAction.Hotkey = alternate
	} else {
		copyAction.Hotkey = alternate
	}
}

var favoritesSettingKey = "favorites"
var favoriteRankStatsSettingKey = "favorite_rank_stats"
var showFavoritesByDefaultSettingKey = "show_favorites_by_default"
var ignoredApplicationsSettingKey = "ignored_applications"

const favoriteMoveScoreGap int64 = 10

const (
	clipboardTypeRefinementKey   = "clipboard_type"
	clipboardTypeRefinementAll   = "all"
	clipboardTypeRefinementFile  = "file"
	clipboardTypeRefinementText  = "text"
	clipboardTypeRefinementImage = "image"
	clipboardTypeRefinementLink  = "link"
)

func init() {
	migrateapply.ImportClipboardItems = importMigratedClipboard
	plugin.AllSystemPlugin = append(plugin.AllSystemPlugin, &ClipboardPlugin{
		maxHistoryCount:       5000,
		imageCache:            util.NewHashMap[string, *ImageCacheEntry](),
		faviconFetchAttempted: util.NewHashMap[string, bool](),
	})
}

// ImageCacheEntry represents cached preview and icon images
type ImageCacheEntry struct {
	Preview common.WoxImage
	Icon    common.WoxImage
}

// FavoriteClipboardItem represents a favorite clipboard item stored in settings
type FavoriteClipboardItem struct {
	ID        string   `json:"id"`
	Type      string   `json:"type"`
	Content   string   `json:"content"`
	FilePath  string   `json:"filePath,omitempty"`
	FilePaths []string `json:"filePaths,omitempty"`
	ImageHash *string  `json:"imageHash,omitempty"`
	IconData  *string  `json:"iconData,omitempty"`
	Width     *int     `json:"width,omitempty"`
	Height    *int     `json:"height,omitempty"`
	FileSize  *int64   `json:"fileSize,omitempty"`
	Alias     *string  `json:"alias,omitempty"`
	OCRText   *string  `json:"ocrText,omitempty"`
	Timestamp int64    `json:"timestamp"`
	CreatedAt int64    `json:"createdAt"`
	UseCount  int64    `json:"-"`
	RankBonus int64    `json:"-"`
	RankOrder int64    `json:"-"`
}

type favoriteRankStat struct {
	UseCount  int64 `json:"useCount,omitempty"`
	RankBonus int64 `json:"rankBonus,omitempty"`
	RankOrder int64 `json:"rankOrder,omitempty"`
}

// ClipboardDBInterface defines the interface for clipboard database operations
type ClipboardDBInterface interface {
	Insert(ctx context.Context, record ClipboardRecord) error
	Update(ctx context.Context, record ClipboardRecord) error
	UpdateTimestamp(ctx context.Context, id string, timestamp int64) error
	UpdateContent(ctx context.Context, id string, content string) error
	UpdateAlias(ctx context.Context, id string, alias *string) error
	UpdateOCRText(ctx context.Context, id string, ocrText *string) error
	Delete(ctx context.Context, id string) error
	GetRecent(ctx context.Context, limit, offset int) ([]ClipboardRecord, error)
	GetRecentByType(ctx context.Context, recordType string, limit, offset int) ([]ClipboardRecord, error)
	SearchText(ctx context.Context, searchTerm string, limit int) ([]ClipboardRecord, error)
	SearchByType(ctx context.Context, searchTerm string, recordType string, limit int) ([]ClipboardRecord, error)
	GetByID(ctx context.Context, id string) (*ClipboardRecord, error)
	DeleteExpired(ctx context.Context, textDays, imageDays int) (int64, error)
	EnforceMaxCount(ctx context.Context, maxCount int) (int64, error)
	GetStats(ctx context.Context) (map[string]int, error)
	Close() error
}

type ClipboardPlugin struct {
	api             plugin.API
	db              ClipboardDBInterface
	maxHistoryCount int
	backgroundTasks sync.WaitGroup
	favoritesMu     sync.Mutex
	// Cache for generated preview and icon images to avoid regeneration
	imageCache *util.HashMap[string, *ImageCacheEntry]
	// faviconFetchAttempted remembers hosts already requested this session so a
	// missing or failed favicon is not retried until Wox restarts.
	faviconFetchAttempted *util.HashMap[string, bool]
	// linkPreviewAttempted remembers URLs already requested this session.
	linkPreviewAttempted sync.Map
	// linkResults maps the result ids from the latest clipboard query to their URLs.
	linkResultsMu sync.Mutex
	linkResults   map[string]clipboardVisibleLink
	// Query identity is protected by linkResultsMu so a late response cannot repopulate old rows.
	linkQueryID   string
	linkSessionID string

	pasteMu sync.Mutex
	// pasteCursorID is the history record shown by `cb paste`. Empty means newest.
	pasteCursorID string
	// skipHistoryUntil blocks Watch persistence after a sequential paste restore
	// so writing an older item cannot insert a duplicate row and reset the cursor.
	skipHistoryUntil int64

	// imagePostProcessMu serializes heavy large-image cleanup and OCR so rapid
	// screenshots do not stack multiple native OCR allocations concurrently.
	imagePostProcessMu sync.Mutex
}

const (
	clipboardLargeImageReleasePixels int64 = 1_000_000
	clipboardPostProcessSettleDelay        = 50 * time.Millisecond
)

type clipboardImagePostProcess struct {
	recordID      string
	imagePath     string
	runOCR        bool
	releaseMemory bool
}

func (p clipboardImagePostProcess) needed() bool {
	return p.runOCR || p.releaseMemory
}

type ignoredClipboardApplication struct {
	Name     string          `json:"Name"`
	Identity string          `json:"Identity"`
	Path     string          `json:"Path"`
	Icon     common.WoxImage `json:"Icon"`
}

type ignoredClipboardApplicationRow struct {
	App ignoredClipboardApplication `json:"App"`
}

func (c *ClipboardPlugin) GetMetadata() plugin.Metadata {
	return plugin.Metadata{
		Id:            common.ClipboardPluginID,
		Name:          "i18n:plugin_clipboard_plugin_name",
		Author:        "Wox Launcher",
		Website:       plugin.SystemPluginGuideBaseURL + "/guide/plugins/system/clipboard.html",
		Version:       "1.0.0",
		MinWoxVersion: "2.0.0",
		Runtime:       "Go",
		Description:   "i18n:plugin_clipboard_plugin_description",
		Icon:          clipboardIcon.String(),
		Entry:         "",
		TriggerKeywords: []string{
			"cb", "clipboard",
		},
		Features: []plugin.MetadataFeature{
			{Name: plugin.MetadataFeatureDisableAutoCommandHint},
			{
				Name: plugin.MetadataFeatureIgnoreAutoScore,
			},
			{
				Name: plugin.MetadataFeatureQueryEnv,
				Params: map[string]any{
					"requireActiveWindowName": true,
					"requireActiveWindowPid":  true,
					"requireActiveWindowId":   true,
					"requireActiveWindowIcon": true,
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
				Command:     "fav",
				Description: "i18n:plugin_clipboard_command_fav_description",
				QueryHint: &common.QueryHint{Elements: []common.QueryElement{
					{Id: "search", Kind: common.QueryElementArgument, Placeholder: "i18n:plugin_clipboard_command_fav_search_placeholder"},
				}},
			},
			{
				Command:     clipboardPasteCommand,
				Description: "i18n:plugin_clipboard_command_paste_description",
			},
		},
		SupportedOS: []string{
			"Windows",
			"Macos",
			"Linux",
		},
		SettingDefinitions: []definition.PluginSettingDefinitionItem{
			{
				Type: definition.PluginSettingDefinitionTypeCheckBox,
				Value: &definition.PluginSettingValueCheckBox{
					Key:          isKeepTextHistorySettingKey,
					Label:        "i18n:plugin_clipboard_enable_text_history",
					DefaultValue: "true",
				},
			},
			{
				Type: definition.PluginSettingDefinitionTypeTextBox,
				Value: &definition.PluginSettingValueTextBox{
					Key:          textHistoryDaysSettingKey,
					Label:        "i18n:plugin_clipboard_keep_text_history",
					Suffix:       "i18n:plugin_clipboard_days",
					DefaultValue: "90",
				},
			},
			{
				Type: definition.PluginSettingDefinitionTypeCheckBox,
				Value: &definition.PluginSettingValueCheckBox{
					Key:          isKeepImageHistorySettingKey,
					Label:        "i18n:plugin_clipboard_enable_image_history",
					DefaultValue: "true",
				},
			},
			{
				Type: definition.PluginSettingDefinitionTypeTextBox,
				Value: &definition.PluginSettingValueTextBox{
					Key:          imageHistoryDaysSettingKey,
					Label:        "i18n:plugin_clipboard_keep_image_history",
					Suffix:       "i18n:plugin_clipboard_days",
					DefaultValue: "3",
				},
			},
			{
				Type: definition.PluginSettingDefinitionTypeCheckBox,
				Value: &definition.PluginSettingValueCheckBox{
					Key:          clipboardImageTextRecognitionSettingKey,
					Label:        "i18n:plugin_clipboard_image_text_recognition",
					Tooltip:      "i18n:plugin_clipboard_image_text_recognition_tooltip",
					DefaultValue: "true",
				},
			},
			{
				Type: definition.PluginSettingDefinitionTypeDynamic,
				Value: &definition.PluginSettingValueDynamic{
					Key: clipboardOCRModelSettingKey,
				},
			},
			{
				Type: definition.PluginSettingDefinitionTypeSelect,
				Value: &definition.PluginSettingValueSelect{
					Key:          primaryActionSettingKey,
					Label:        "i18n:plugin_clipboard_primary_action",
					Tooltip:      "i18n:plugin_clipboard_primary_action_tooltip",
					DefaultValue: primaryActionValuePaste,
					Options: []definition.PluginSettingValueSelectOption{
						{Label: "i18n:plugin_clipboard_primary_action_copy_to_clipboard", Value: primaryActionValueCopy},
						{Label: "i18n:plugin_clipboard_primary_action_paste_to_active_app", Value: primaryActionValuePaste},
					},
				},
			},
			{
				Type: definition.PluginSettingDefinitionTypeCheckBox,
				Value: &definition.PluginSettingValueCheckBox{
					Key:          showFavoritesByDefaultSettingKey,
					Label:        "i18n:plugin_clipboard_show_favorites_by_default",
					Tooltip:      "i18n:plugin_clipboard_show_favorites_by_default_tooltip",
					DefaultValue: "false",
				},
			},
			{
				Type: definition.PluginSettingDefinitionTypeHead,
				Value: &definition.PluginSettingValueHead{
					Content: "i18n:plugin_clipboard_privacy",
				},
				DisabledInPlatforms: []util.Platform{util.PlatformLinux},
			},
			{
				Type: definition.PluginSettingDefinitionTypeTable,
				Value: &definition.PluginSettingValueTable{
					Key:          ignoredApplicationsSettingKey,
					Title:        "i18n:plugin_clipboard_ignored_applications",
					Tooltip:      "i18n:plugin_clipboard_ignored_applications_tooltip",
					DefaultValue: "[]",
					MaxHeight:    220,
					InlineTable:  true,
					Columns: []definition.PluginSettingValueTableColumn{
						{
							Key:     "App",
							Label:   "i18n:plugin_clipboard_ignored_applications_app",
							Tooltip: "i18n:plugin_clipboard_ignored_applications_tooltip",
							Width:   420,
							Type:    definition.PluginSettingValueTableColumnTypeApp,
							Validators: []validator.PluginSettingValidator{
								{Type: validator.PluginSettingValidatorTypeNotEmpty, Value: &validator.PluginSettingValidatorNotEmpty{}},
								{Type: validator.PluginSettingValidatorTypeUnique, Value: &validator.PluginSettingValidatorUnique{}},
							},
						},
					},
				},
				DisabledInPlatforms: []util.Platform{util.PlatformLinux},
				IsPlatformSpecific:  true,
			},
		},
	}
}

func (c *ClipboardPlugin) Init(ctx context.Context, initParams plugin.InitParams) {
	c.api = initParams.API
	c.backgroundTasks = sync.WaitGroup{}
	if c.imageCache == nil {
		c.imageCache = util.NewHashMap[string, *ImageCacheEntry]()
	}
	if c.faviconFetchAttempted == nil {
		c.faviconFetchAttempted = util.NewHashMap[string, bool]()
	}
	c.api.OnGetDynamicSetting(ctx, func(ctx context.Context, key string) definition.PluginSettingDefinitionItem {
		if key != clipboardOCRModelSettingKey || !c.isImageTextRecognitionEnabled(ctx) {
			return definition.PluginSettingDefinitionItem{}
		}
		return system.BuildOCRModelSetting(ctx, clipboardOCRModelSettingKey, "i18n:plugin_clipboard_ocr_model", "i18n:plugin_clipboard_ocr_model_tooltip")
	})
	// Initialize database
	db, err := NewClipboardDB(ctx, c.GetMetadata().Id)
	if err != nil {
		c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to initialize clipboard database: %s", diagnostic.ErrorKind(err)))
		return
	}
	c.db = db
	c.api.OnMRURestore(ctx, c.handleMRURestore)
	c.syncPaddleWorkflowConsumer(ctx)
	c.api.OnSettingChanged(ctx, func(callbackCtx context.Context, key string, _ string) {
		if key == clipboardImageTextRecognitionSettingKey || key == clipboardOCRModelSettingKey {
			c.syncPaddleWorkflowConsumer(callbackCtx)
		}
	})
	runtimeCtx, cancelRuntime := context.WithCancel(util.NewTraceContext())

	// Migration is now handled by the central migrator during app startup
	// No need for plugin-specific migration code here

	// Start periodic cleanup routine
	c.backgroundTasks.Add(1)
	util.Go(runtimeCtx, "clipboard cleanup routine", func() {
		defer c.backgroundTasks.Done()
		c.startCleanupRoutine(runtimeCtx)
	})

	// Log initial database statistics
	c.logDatabaseStats(ctx)

	unwatch := clipboard.Watch(func(data clipboard.Data) {
		if runtimeCtx.Err() != nil {
			return
		}
		if c.shouldSkipHistoryCapture() {
			c.api.Log(runtimeCtx, plugin.LogLevelInfo, "skipping clipboard history capture from sequential paste restore")
			return
		}
		if c.shouldIgnoreClipboardChange(runtimeCtx) {
			return
		}
		c.api.Log(runtimeCtx, plugin.LogLevelInfo, fmt.Sprintf("clipboard data changed, type=%s", data.GetType()))

		// Defer post-processing until after this Watch callback returns so data
		// drops out of scope before Go heap release and WinRT OCR allocate memory.
		var postTasks []clipboardImagePostProcess
		defer func() {
			for _, task := range postTasks {
				c.scheduleImagePostProcess(runtimeCtx, task)
			}
		}()

		if data.GetType() == clipboard.ClipboardTypeFile {
			fileData := data.(*clipboard.FilePathData)
			if c.shouldTreatFileClipboardAsImages(fileData.FilePaths) {
				imageDataList := c.getImageDataListFromFilePaths(runtimeCtx, fileData.FilePaths)
				if len(imageDataList) == 0 {
					return
				}
				for _, imageData := range imageDataList {
					if task := c.processClipboardData(runtimeCtx, imageData); task.needed() {
						postTasks = append(postTasks, task)
					}
				}
				return
			}
		}

		if task := c.processClipboardData(runtimeCtx, data); task.needed() {
			postTasks = append(postTasks, task)
		}
	})

	// Stop producers and background database users before closing the connection.
	c.api.OnUnload(ctx, func(callbackCtx context.Context) {
		cancelRuntime()
		unwatch()
		c.backgroundTasks.Wait()
		if c.db != nil {
			if err := c.db.Close(); err != nil {
				c.api.Log(callbackCtx, plugin.LogLevelError, fmt.Sprintf("failed to close clipboard database: %s", diagnostic.ErrorKind(err)))
			}
			c.db = nil
		}
		ocr.SetPaddleWorkflowConsumer(callbackCtx, c.GetMetadata().Id, false)
	})
}

func (c *ClipboardPlugin) syncPaddleWorkflowConsumer(ctx context.Context) {
	needed := c.isImageTextRecognitionEnabled(ctx) && c.ocrModel(ctx) == ocr.ModelPaddlePPOCRv6Small
	ocr.SetPaddleWorkflowConsumer(ctx, c.GetMetadata().Id, needed)
}

// shouldIgnoreClipboardChange blocks capture before any clipboard data is persisted or processed.
func (c *ClipboardPlugin) shouldIgnoreClipboardChange(ctx context.Context) bool {
	rows, err := parseIgnoredClipboardApplications(c.api.GetSetting(ctx, ignoredApplicationsSettingKey))
	if err != nil {
		util.GetLogger().Warn(ctx, fmt.Sprintf("clipboard: failed to parse ignored applications: %s", diagnostic.ErrorKind(err)))
		// A corrupted privacy rule must not silently allow clipboard capture.
		return true
	}
	if len(rows) == 0 {
		return false
	}

	activeWindowPid := window.GetActiveWindowPid()
	identity := strings.TrimSpace(window.GetProcessIdentity(activeWindowPid))
	if identity == "" || !isIgnoredClipboardApplication(rows, identity) {
		return false
	}

	util.GetLogger().Info(ctx, "clipboard change excluded by application rule")
	return true
}

// parseIgnoredClipboardApplications decodes rows produced by the shared application table.
func parseIgnoredClipboardApplications(value string) ([]ignoredClipboardApplicationRow, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	var rows []ignoredClipboardApplicationRow
	if err := json.Unmarshal([]byte(value), &rows); err != nil {
		return nil, err
	}
	return rows, nil
}

// isIgnoredClipboardApplication compares stable platform process identities.
func isIgnoredClipboardApplication(rows []ignoredClipboardApplicationRow, identity string) bool {
	identity = strings.TrimSpace(identity)
	if identity == "" {
		return false
	}
	for _, row := range rows {
		if strings.EqualFold(strings.TrimSpace(row.App.Identity), identity) {
			return true
		}
	}
	return false
}

func (c *ClipboardPlugin) processClipboardData(ctx context.Context, data clipboard.Data) clipboardImagePostProcess {
	var fileSignature string
	var imageHash string
	var isLargeImage bool
	if data.GetType() == clipboard.ClipboardTypeImage {
		imageData := data.(*clipboard.ImageData)
		bounds := imageData.Image.Bounds()
		isLargeImage = int64(bounds.Dx())*int64(bounds.Dy()) >= clipboardLargeImageReleasePixels
	}

	if data.GetType() == clipboard.ClipboardTypeText && !c.isKeepTextHistory(ctx) {
		return clipboardImagePostProcess{}
	}
	if data.GetType() == clipboard.ClipboardTypeFile && !c.isKeepTextHistory(ctx) {
		return clipboardImagePostProcess{}
	}
	if data.GetType() == clipboard.ClipboardTypeImage && !c.isKeepImageHistory(ctx) {
		return clipboardImagePostProcess{releaseMemory: isLargeImage}
	}
	if data.GetType() == clipboard.ClipboardTypeImage {
		imageData := data.(*clipboard.ImageData)
		imageHash = c.calculateImageHash(imageData.Image)
		bounds := imageData.Image.Bounds()
		c.api.Log(
			ctx,
			plugin.LogLevelInfo,
			fmt.Sprintf("clipboard image captured: width=%d height=%d", bounds.Dx(), bounds.Dy()),
		)
	}
	if data.GetType() == clipboard.ClipboardTypeFile {
		fileData := data.(*clipboard.FilePathData)
		if len(fileData.FilePaths) == 0 {
			return clipboardImagePostProcess{}
		}
		fileSignature = c.calculateFileListHash(fileData.FilePaths)
	}

	// Validate text data
	if data.GetType() == clipboard.ClipboardTypeText {
		textData := data.(*clipboard.TextData)
		if len(textData.Text) == 0 || strings.TrimSpace(textData.Text) == "" {
			return clipboardImagePostProcess{}
		}
	}

	// Check for duplicate content by querying the most recent record
	if c.isDuplicateContent(ctx, data, imageHash, fileSignature) {
		c.api.Log(ctx, plugin.LogLevelInfo, "duplicate clipboard content, skipping")
		c.resetPasteCursor()
		// Repeated copies may predate this session's preview fetch, even though
		// they do not insert another history row.
		if data.GetType() == clipboard.ClipboardTypeText {
			textData := data.(*clipboard.TextData)
			if util.IsUrl(textData.Text) {
				c.scheduleLinkPreviewFetch(ctx, util.NormalizeUrl(textData.Text))
			}
		}
		return clipboardImagePostProcess{releaseMemory: isLargeImage}
	}

	// Create new record (always non-favorite initially)
	record := ClipboardRecord{
		ID:         uuid.NewString(),
		Type:       string(data.GetType()),
		Timestamp:  util.GetSystemTimestamp(),
		IsFavorite: false,
		CreatedAt:  time.Now(),
	}

	// Handle different data types
	if data.GetType() == clipboard.ClipboardTypeText {
		textData := data.(*clipboard.TextData)
		record.Content = textData.Text

		// Try to get active window icon for text clipboard
		if iconImage, iconErr := system.GetActiveWindowIcon(ctx); iconErr == nil {
			iconStr := iconImage.String()
			record.IconData = &iconStr
		}
	} else if data.GetType() == clipboard.ClipboardTypeImage {
		// Save image to disk
		imageData := data.(*clipboard.ImageData)
		imageFilePath := path.Join(util.GetLocation().GetImageCacheDirectory(), fmt.Sprintf("clipboard_%s.png", record.ID))

		if saveErr := imaging.Save(imageData.Image, imageFilePath); saveErr != nil {
			c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to save image to disk: %s", diagnostic.ErrorKind(saveErr)))
			return clipboardImagePostProcess{releaseMemory: isLargeImage}
		}

		// Get image dimensions
		width := imageData.Image.Bounds().Dx()
		height := imageData.Image.Bounds().Dy()

		// Get file size
		var fileSize int64
		if fileInfo, err := os.Stat(imageFilePath); err == nil {
			fileSize = fileInfo.Size()
		}

		record.FilePath = imageFilePath
		record.ImageHash = &imageHash
		record.Width = &width
		record.Height = &height
		record.FileSize = &fileSize
		record.Content = fmt.Sprintf("Image (%d×%d) (%s)", width, height, c.formatFileSize(fileSize))
		c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("saved clipboard image to disk: %s", diagnostic.PathKind(imageFilePath)))

		c.saveDibCache(ctx, imageData.Image, record.ID)

		// Generate preview and icon caches at insert time to avoid query-time decoding/resizing
		imagePreviewFile := path.Join(util.GetLocation().GetImageCacheDirectory(), fmt.Sprintf("clipboard_%s_preview.png", record.ID))
		imageIconFile := path.Join(util.GetLocation().GetImageCacheDirectory(), fmt.Sprintf("clipboard_%s_icon_plain.png", record.ID))
		previewImg := imaging.Resize(imageData.Image, 400, 0, imaging.Lanczos)
		// Reuse the 400px preview when downscaling large images instead of scanning the full raster twice.
		iconSource := imageData.Image
		if width >= 400 {
			iconSource = previewImg
		}
		iconImg := common.NewImageThumbnail(iconSource)
		if err := imaging.Save(previewImg, imagePreviewFile); err != nil {
			c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to save clipboard image preview cache: %s", diagnostic.ErrorKind(err)))
		}
		if err := imaging.Save(iconImg, imageIconFile); err != nil {
			c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to save clipboard image icon cache: %s", diagnostic.ErrorKind(err)))
		}
		// Pre-warm memory cache so first query is instant
		if util.IsFileExists(imagePreviewFile) && util.IsFileExists(imageIconFile) {
			c.imageCache.Store(record.ID, &ImageCacheEntry{
				Preview: common.NewWoxImageAbsolutePath(imagePreviewFile),
				Icon:    common.NewWoxImageAbsolutePath(imageIconFile),
			})
		}
	} else if data.GetType() == clipboard.ClipboardTypeFile {
		fileData := data.(*clipboard.FilePathData)
		record.FilePaths = append([]string(nil), fileData.FilePaths...)
		record.Content = c.buildClipboardFileRecordContent(fileData.FilePaths)
	}

	// Insert into database (non-favorite items only)
	if err := c.db.Insert(ctx, record); err != nil {
		c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to insert clipboard record: %s", diagnostic.ErrorKind(err)))
		return clipboardImagePostProcess{releaseMemory: isLargeImage}
	}
	c.resetPasteCursor()

	// Enforce max count limit
	if deletedCount, err := c.db.EnforceMaxCount(ctx, c.maxHistoryCount); err != nil {
		c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to enforce max count: %s", diagnostic.ErrorKind(err)))
	} else if deletedCount > 0 {
		c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("enforced max count, deleted %d old records", deletedCount))
	}

	c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("saved clipboard %s to database", data.GetType()))
	// Page metadata is fetched after the record is stored so a slow or failed
	// request cannot delay clipboard history. Queries only read the cache.
	if link := clipboardRecordLink(record); link != "" {
		c.scheduleLinkPreviewFetch(ctx, link)
	}
	c.scheduleLinkFaviconPrefetch(ctx, []ClipboardRecord{record})

	if data.GetType() == clipboard.ClipboardTypeImage {
		return clipboardImagePostProcess{
			recordID:      record.ID,
			imagePath:     record.FilePath,
			runOCR:        c.isImageTextRecognitionEnabled(ctx),
			releaseMemory: isLargeImage,
		}
	}
	return clipboardImagePostProcess{}
}

func (c *ClipboardPlugin) newClipboardQueryResponse(results []plugin.QueryResult) plugin.QueryResponse {
	response := plugin.NewQueryResponse(results)
	response.Refinements = []plugin.QueryRefinement{c.buildClipboardTypeRefinement()}
	return response
}

func (c *ClipboardPlugin) buildClipboardTypeRefinement() plugin.QueryRefinement {
	// Feature addition: clipboard now exposes type filtering through the common
	// QueryRefinement channel instead of adding another plugin-specific command.
	// The values stay simple strings because the UI only owns selection state;
	// the plugin owns the filtering semantics.
	return plugin.QueryRefinement{
		Id:           clipboardTypeRefinementKey,
		Title:        "i18n:plugin_clipboard_refinement_type",
		Type:         plugin.QueryRefinementTypeSingleSelect,
		DefaultValue: []string{clipboardTypeRefinementAll},
		Hotkey:       clipboardTypeRefinementHotkey(),
		Persist:      false,
		Options: []plugin.QueryRefinementOption{
			{Value: clipboardTypeRefinementAll, Title: "i18n:plugin_clipboard_refinement_type_all"},
			{Value: clipboardTypeRefinementText, Title: "i18n:plugin_clipboard_refinement_type_text"},
			{Value: clipboardTypeRefinementFile, Title: "i18n:plugin_clipboard_refinement_type_file"},
			{Value: clipboardTypeRefinementImage, Title: "i18n:plugin_clipboard_refinement_type_image"},
			{Value: clipboardTypeRefinementLink, Title: "i18n:plugin_clipboard_refinement_type_link"},
		},
	}
}

func clipboardTypeRefinementHotkey() string {
	return util.PrimaryHotkey("t")
}

func (c *ClipboardPlugin) getSelectedClipboardType(query plugin.Query) string {
	selectedType := query.Refinements[clipboardTypeRefinementKey]
	if selectedType == "" {
		return clipboardTypeRefinementAll
	}

	switch selectedType {
	case clipboardTypeRefinementText:
		return string(clipboard.ClipboardTypeText)
	case clipboardTypeRefinementFile:
		return string(clipboard.ClipboardTypeFile)
	case clipboardTypeRefinementImage:
		return string(clipboard.ClipboardTypeImage)
	case clipboardTypeRefinementLink:
		return clipboardTypeRefinementLink
	default:
		return clipboardTypeRefinementAll
	}
}

func clipboardRecordMatchesType(recordType string, content string, selectedType string) bool {
	// Feature addition: Link is a derived clipboard text subtype, not a stored
	// database type. Keeping the check here lets favorites, recents, and search
	// results share the same filter without changing persisted records.
	if selectedType == clipboardTypeRefinementLink {
		return recordType == string(clipboard.ClipboardTypeText) && util.IsUrl(content)
	}
	return selectedType == clipboardTypeRefinementAll || recordType == selectedType
}

// clipboardSearchItem is the shared search view of a history or favorite record.
type clipboardSearchItem struct {
	Type      string
	Content   string
	Alias     *string
	OCRText   *string
	FilePaths []string
}

func clipboardFavoriteMatchesSearch(ctx context.Context, favoriteItem FavoriteClipboardItem, search string, selectedType string) bool {
	return clipboardItemMatchesSearch(ctx, clipboardSearchItem{
		Type:      favoriteItem.Type,
		Content:   favoriteItem.Content,
		Alias:     favoriteItem.Alias,
		OCRText:   favoriteItem.OCRText,
		FilePaths: clipboardFavoriteFilePaths(favoriteItem),
	}, search, selectedType)
}

// clipboardFavoriteVisibleInFavQuery decides whether a favorite belongs in `cb fav`.
// An empty search keeps the type-only listing, including file favorites in All.
// A non-empty search reuses the shared matcher used by `cb <keyword>`.
func clipboardFavoriteVisibleInFavQuery(ctx context.Context, favoriteItem FavoriteClipboardItem, search string, selectedType string) bool {
	if strings.TrimSpace(search) == "" {
		return clipboardRecordMatchesType(favoriteItem.Type, favoriteItem.Content, selectedType)
	}
	return clipboardFavoriteMatchesSearch(ctx, favoriteItem, search, selectedType)
}

func clipboardRecordMatchesSearch(ctx context.Context, record ClipboardRecord, search string, selectedType string) bool {
	return clipboardItemMatchesSearch(ctx, clipboardSearchItem{
		Type:      record.Type,
		Content:   record.Content,
		Alias:     record.Alias,
		OCRText:   record.OCRText,
		FilePaths: clipboardRecordFilePaths(record),
	}, search, selectedType)
}

func clipboardItemMatchesSearch(ctx context.Context, item clipboardSearchItem, search string, selectedType string) bool {
	if !clipboardRecordMatchesType(item.Type, item.Content, selectedType) {
		return false
	}

	for _, candidate := range clipboardSearchCandidates(item, selectedType) {
		if clipboardSearchCandidateMatches(ctx, candidate, search) {
			return true
		}
	}

	return false
}

// clipboardSearchCandidates returns the fields a query may match for one record.
func clipboardSearchCandidates(item clipboardSearchItem, selectedType string) []string {
	// All stays text-plus-image-OCR. File history is still opt-in through the
	// File refinement so path fragments do not leak into everyday cb searches.
	if selectedType == clipboardTypeRefinementAll && item.Type == string(clipboard.ClipboardTypeFile) {
		return nil
	}

	var candidates []string
	// Image content is usually a cache path. Matching it in All would make
	// queries like "png" return every screenshot; Image refinement still can.
	if item.Type != string(clipboard.ClipboardTypeImage) || selectedType != clipboardTypeRefinementAll {
		candidates = append(candidates, item.Content)
	}
	if item.Alias != nil {
		candidates = append(candidates, *item.Alias)
	}
	if item.OCRText != nil && (selectedType == clipboardTypeRefinementAll || selectedType == string(clipboard.ClipboardTypeImage)) {
		candidates = append(candidates, *item.OCRText)
	}
	if item.Type == string(clipboard.ClipboardTypeFile) {
		for _, filePath := range item.FilePaths {
			candidates = append(candidates, filePath, filepath.Base(filePath))
		}
	}

	return candidates
}

func clipboardSearchCandidateMatches(ctx context.Context, candidate string, search string) bool {
	search = strings.TrimSpace(search)
	if search == "" {
		return true
	}
	if strings.TrimSpace(candidate) == "" {
		return false
	}

	// Feature fix: clipboard OCR text participates in the same fuzzy matcher as
	// other Wox results. This keeps pinyin search controlled by the global
	// UsePinYin setting instead of using SQLite LIKE or plain substring checks.
	matched, _ := plugin.IsStringMatchScore(ctx, candidate, search)
	return matched
}

func (c *ClipboardPlugin) Query(ctx context.Context, query plugin.Query) plugin.QueryResponse {
	c.beginClipboardLinkQuery(query)
	var results []plugin.QueryResult
	var iconRecords []ClipboardRecord
	var favoriteScores map[string]int64
	selectedType := c.getSelectedClipboardType(query)
	showFavorites := c.api.GetSetting(ctx, showFavoritesByDefaultSettingKey) == "true"
	localSend := sync.OnceValue(func() localSendTarget { return getLocalSendTarget(ctx) })
	notesAvailable := sync.OnceValue(func() bool { return notetool.Available(ctx, c.api) })
	addResult := func(record ClipboardRecord) *plugin.QueryResult {
		iconRecords = append(iconRecords, record)
		result := c.convertRecordToResultWithNotes(ctx, record, query, notesAvailable)
		c.appendLocalSendAction(&result, record, localSend)
		if record.IsFavorite && !query.IsGlobalQuery() {
			result.Score = favoriteScores[record.ID]
		}
		results = append(results, result)
		return &results[len(results)-1]
	}

	if query.Command == clipboardPasteCommand {
		return c.querySequentialPaste(ctx, query)
	}

	if c.db == nil {
		c.api.Log(ctx, plugin.LogLevelError, "database not initialized")
		return c.newClipboardQueryResponse(results)
	}

	if query.Command == "fav" {
		// Get favorite records from settings
		favorites, err := c.getFavoriteItems(ctx)
		if err != nil {
			c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to get favorites: %s", diagnostic.ErrorKind(err)))
			return c.newClipboardQueryResponse(results)
		}
		favoriteScores = favoriteDisplayScores(favorites)
		sortFavoritesByRank(favorites)

		for i, favoriteItem := range favorites {
			if !clipboardFavoriteVisibleInFavQuery(ctx, favoriteItem, query.Search, selectedType) {
				continue
			}
			record := c.convertFavoriteToRecord(favoriteItem)
			result := addResult(record)
			if query.Search == "" && selectedType == clipboardTypeRefinementAll {
				c.appendFavoriteMoveActions(result, record.ID, i, len(favorites))
			}
		}
		return c.clipboardQueryResponse(ctx, query, results, iconRecords)
	}

	if query.Search == "" {
		if selectedType == clipboardTypeRefinementAll && showFavorites {
			// When enabled, the clipboard view keeps favorites first. Explicit type
			// refinements should narrow history instead of jumping to the
			// high-score Favorites group; users can still use "cb fav" for that.
			favorites, err := c.getFavoriteItems(ctx)
			if err != nil {
				c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to get favorites: %s", diagnostic.ErrorKind(err)))
			} else {
				favoriteScores = favoriteDisplayScores(favorites)
				sortFavoritesByRank(favorites)
				for i, favoriteItem := range favorites {
					if !clipboardRecordMatchesType(favoriteItem.Type, favoriteItem.Content, selectedType) {
						continue
					}
					record := c.convertFavoriteToRecord(favoriteItem)
					result := addResult(record)
					c.appendFavoriteMoveActions(result, record.ID, i, len(favorites))
				}
			}
		}

		// Get recent non-favorite records from database
		var recent []ClipboardRecord
		var recentErr error
		if selectedType == clipboardTypeRefinementAll {
			recent, recentErr = c.db.GetRecent(ctx, 50, 0)
		} else if selectedType == clipboardTypeRefinementLink {
			// Link refinement is derived from text records, so query text history
			// first and then apply the shared URL rule in memory.
			recent, recentErr = c.db.GetRecentByType(ctx, string(clipboard.ClipboardTypeText), 50, 0)
		} else {
			recent, recentErr = c.db.GetRecentByType(ctx, selectedType, 50, 0)
		}
		if recentErr != nil {
			c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to get recent records: %s", diagnostic.ErrorKind(recentErr)))
		} else {
			for _, record := range recent {
				if !clipboardRecordMatchesType(record.Type, record.Content, selectedType) {
					continue
				}
				// All records in database are non-favorite now
				addResult(record)
			}
		}

		return c.clipboardQueryResponse(ctx, query, results, iconRecords)
	}

	// Search historical content. All matches text records and image OCR text.
	// Explicit type refinements stay scoped to that type.
	var allResults []ClipboardRecord

	// Search in favorites from settings
	if showFavorites {
		favorites, err := c.getFavoriteItems(ctx)
		if err == nil {
			favoriteScores = favoriteDisplayScores(favorites)
			for _, favoriteItem := range favorites {
				if clipboardFavoriteMatchesSearch(ctx, favoriteItem, query.Search, selectedType) {
					record := c.convertFavoriteToRecord(favoriteItem)
					allResults = append(allResults, record)
				}
			}
		}
	}

	// Search in database records. Fetch history candidates and apply the same
	// plugin matcher used elsewhere so pinyin queries reach Chinese OCR text.
	searchResults, err := c.searchClipboardRecords(ctx, query.Search, selectedType, 100)
	if err != nil {
		c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to search clipboard records: %s", diagnostic.ErrorKind(err)))
	} else {
		allResults = append(allResults, searchResults...)
	}

	for _, record := range allResults {
		if !clipboardRecordMatchesType(record.Type, record.Content, selectedType) {
			continue
		}
		addResult(record)
	}

	return c.clipboardQueryResponse(ctx, query, results, iconRecords)
}

func (c *ClipboardPlugin) searchClipboardRecords(ctx context.Context, search string, selectedType string, limit int) ([]ClipboardRecord, error) {
	scanLimit := c.maxHistoryCount
	if scanLimit <= 0 {
		scanLimit = 5000
	}

	var records []ClipboardRecord
	var err error
	if selectedType == clipboardTypeRefinementLink {
		records, err = c.db.GetRecentByType(ctx, string(clipboard.ClipboardTypeText), scanLimit, 0)
	} else if selectedType == clipboardTypeRefinementAll {
		// All needs both text and image rows so OCR text can participate.
		// GetRecent keeps timestamp order across types; file rows are skipped
		// later by clipboardSearchCandidates.
		records, err = c.db.GetRecent(ctx, scanLimit, 0)
	} else {
		records, err = c.db.GetRecentByType(ctx, selectedType, scanLimit, 0)
	}
	if err != nil {
		return nil, err
	}

	results := make([]ClipboardRecord, 0, limit)
	for _, record := range records {
		if !clipboardRecordMatchesSearch(ctx, record, search, selectedType) {
			continue
		}
		results = append(results, record)
		if limit > 0 && len(results) >= limit {
			break
		}
	}
	return results, nil
}

// isDuplicateContent checks if the content is duplicate by comparing with the most recent record
func (c *ClipboardPlugin) isDuplicateContent(ctx context.Context, data clipboard.Data, imageHash string, fileSignature string) bool {
	// Check most recent record from database
	recent, err := c.db.GetRecent(ctx, 1, 0)
	var lastRecord *ClipboardRecord
	if err == nil && len(recent) > 0 {
		lastRecord = &recent[0]
	}

	// Check most recent favorite from settings
	favorites, err := c.getFavoriteItems(ctx)
	var lastFavorite *FavoriteClipboardItem
	if err == nil && len(favorites) > 0 {
		// Find the most recent favorite by timestamp
		for i := range favorites {
			if lastFavorite == nil || favorites[i].Timestamp > lastFavorite.Timestamp {
				lastFavorite = &favorites[i]
			}
		}
	}

	// Determine which is more recent
	var mostRecentRecord *ClipboardRecord
	if lastRecord != nil && lastFavorite != nil {
		if lastRecord.Timestamp > lastFavorite.Timestamp {
			mostRecentRecord = lastRecord
		} else {
			favoriteRecord := c.convertFavoriteToRecord(*lastFavorite)
			mostRecentRecord = &favoriteRecord
		}
	} else if lastRecord != nil {
		mostRecentRecord = lastRecord
	} else if lastFavorite != nil {
		favoriteRecord := c.convertFavoriteToRecord(*lastFavorite)
		mostRecentRecord = &favoriteRecord
	} else {
		return false
	}

	if mostRecentRecord.Type != string(data.GetType()) {
		return false
	}

	if data.GetType() == clipboard.ClipboardTypeText {
		textData := data.(*clipboard.TextData)
		if mostRecentRecord.Content == textData.Text {
			// Update timestamp of existing record
			c.updateRecordTimestamp(ctx, mostRecentRecord, util.GetSystemTimestamp())
			return true
		}
	}

	if data.GetType() == clipboard.ClipboardTypeImage {
		if imageHash != "" && mostRecentRecord.ImageHash != nil && *mostRecentRecord.ImageHash == imageHash {
			// Update timestamp of existing record
			c.updateRecordTimestamp(ctx, mostRecentRecord, util.GetSystemTimestamp())
			return true
		}
	}

	if data.GetType() == clipboard.ClipboardTypeFile {
		if fileSignature != "" && c.calculateFileListHash(mostRecentRecord.FilePaths) == fileSignature {
			c.updateRecordTimestamp(ctx, mostRecentRecord, util.GetSystemTimestamp())
			return true
		}
	}

	return false
}

func (c *ClipboardPlugin) calculateImageHash(img image.Image) string {
	return clipboard.ImageHash(img)
}

func (c *ClipboardPlugin) calculateFileListHash(filePaths []string) string {
	if len(filePaths) == 0 {
		return ""
	}

	normalizedPaths := make([]string, 0, len(filePaths))
	for _, filePath := range filePaths {
		trimmed := strings.TrimSpace(filePath)
		if trimmed == "" {
			continue
		}
		normalizedPaths = append(normalizedPaths, filepath.Clean(trimmed))
	}
	if len(normalizedPaths) == 0 {
		return ""
	}

	joinedPaths := strings.Join(normalizedPaths, "\n")
	sum := sha256.Sum256([]byte(joinedPaths))
	return hex.EncodeToString(sum[:])
}

func (c *ClipboardPlugin) shouldTreatFileClipboardAsImages(filePaths []string) bool {
	// Preserve the old image-history behavior only for one copied image file.
	// Multiple copied images should stay grouped as one file-list clipboard item.
	if len(filePaths) != 1 {
		return false
	}

	return c.isImageFilePath(filePaths[0])
}

func (c *ClipboardPlugin) buildClipboardFileRecordContent(filePaths []string) string {
	if len(filePaths) == 0 {
		return ""
	}

	firstPath := filepath.Clean(filePaths[0])
	firstName := filepath.Base(firstPath)
	if len(filePaths) == 1 {
		return firstName
	}

	return fmt.Sprintf("%s (+%d)", firstName, len(filePaths)-1)
}

func resolveClipboardDirectoryPath(content string) string {
	path, isDir := resolveClipboardFilesystemPath(content)
	if !isDir {
		return ""
	}
	return path
}

// resolveClipboardFilesystemPath accepts an absolute file or folder path from clipboard text.
func resolveClipboardFilesystemPath(content string) (string, bool) {
	path := strings.TrimSpace(content)
	if path == "" {
		return "", false
	}

	if len(path) >= 2 {
		firstChar := path[0]
		lastChar := path[len(path)-1]
		if (firstChar == '"' && lastChar == '"') || (firstChar == '\'' && lastChar == '\'') {
			path = strings.TrimSpace(path[1 : len(path)-1])
		}
	}
	if path == "" {
		return "", false
	}

	if path == "~" {
		homeDir, err := os.UserHomeDir()
		if err != nil {
			return "", false
		}
		path = homeDir
	} else if strings.HasPrefix(path, "~/") || strings.HasPrefix(path, "~\\") {
		homeDir, err := os.UserHomeDir()
		if err != nil {
			return "", false
		}
		path = filepath.Join(homeDir, path[2:])
	}

	if !filepath.IsAbs(path) {
		return "", false
	}

	path = filepath.Clean(path)
	info, err := os.Stat(path)
	if err != nil {
		return "", false
	}
	return path, info.IsDir()
}

// locationLinkActions hands a clipboard filesystem location to Shell, Folder, and Notes.
func (c *ClipboardPlugin) locationLinkActions(path string, isDir bool, includeNotes bool) []plugin.QueryResultAction {
	actions := []plugin.QueryResultAction{
		shellplugin.OpenAtDirectoryAction(c.api, path, isDir),
		system.BrowsePathAction(c.api, path),
	}
	if includeNotes {
		actions = append(actions, notetool.CreateNoteAction(c.api, "", "", path))
	}
	return actions
}

// openContainingFolderAction reveals a clipboard-backed file in the system file manager.
func (c *ClipboardPlugin) openContainingFolderAction(record ClipboardRecord, filePath string) plugin.QueryResultAction {
	return plugin.QueryResultAction{
		Name: "i18n:plugin_clipboard_open_containing_folder",
		Icon: icons.Get(icons.ActionOpenContainingFolder),
		Action: func(ctx context.Context, actionContext plugin.ActionContext) {
			if err := shell.OpenFileInFolder(filePath); err != nil {
				c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to open clipboard file in folder: id=%s pathKind=%s err=%s", record.ID, diagnostic.PathKind(filePath), diagnostic.ErrorKind(err)))
				return
			}
			c.recordUsed(ctx, record)
		},
	}
}

// editTitleAction edits the clipboard item's result title, stored in Alias.
// The action is named "title" so it does not collide with Set result alias.
func (c *ClipboardPlugin) editTitleAction(record ClipboardRecord) plugin.QueryResultAction {
	defaultValue := ""
	if record.Alias != nil {
		defaultValue = *record.Alias
	}
	return plugin.QueryResultAction{
		Name:                   "i18n:plugin_clipboard_edit_title",
		Icon:                   icons.Get(icons.ActionEdit),
		Type:                   plugin.QueryResultActionTypeForm,
		PreventHideAfterAction: true,
		Form: definition.PluginSettingDefinitions{
			{
				Type: definition.PluginSettingDefinitionTypeTextBox,
				Value: &definition.PluginSettingValueTextBox{
					Key:          "title",
					Label:        "i18n:plugin_clipboard_edit_title_label",
					DefaultValue: defaultValue,
					Tooltip:      "i18n:plugin_clipboard_edit_title_hint",
				},
			},
		},
		OnSubmit: func(ctx context.Context, actionContext plugin.FormActionContext) {
			raw := actionContext.Values["title"]
			var aliasPtr *string
			if raw != "" {
				aliasPtr = &raw
			}

			isUpdateSuccess := false
			if record.IsFavorite {
				if err := c.updateFavoriteAlias(ctx, record.ID, aliasPtr); err != nil {
					c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to update favorite title: %s", diagnostic.ErrorKind(err)))
					c.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: "Failed to update favorite title: " + err.Error()})
				} else {
					c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("updated favorite record title: %s", record.ID))
					isUpdateSuccess = true
				}
			} else {
				if err := c.db.UpdateAlias(ctx, record.ID, aliasPtr); err != nil {
					c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to update title: %s", diagnostic.ErrorKind(err)))
					c.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: "Failed to update clipboard title: " + err.Error()})
				} else {
					c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("updated clipboard record title: %s", record.ID))
					isUpdateSuccess = true
				}
			}

			if isUpdateSuccess {
				c.api.RefreshQuery(ctx, plugin.RefreshQueryParam{PreserveSelectedIndex: true})
			}
		},
	}
}

// convertRecordToResult converts a database record to a query result
func (c *ClipboardPlugin) convertRecordToResult(ctx context.Context, record ClipboardRecord, query plugin.Query) plugin.QueryResult {
	return c.convertRecordToResultWithNotes(ctx, record, query, func() bool { return notetool.Available(ctx, c.api) })
}

func (c *ClipboardPlugin) convertRecordToResultWithNotes(ctx context.Context, record ClipboardRecord, query plugin.Query, notesAvailable func() bool) plugin.QueryResult {
	var result plugin.QueryResult
	if record.Type == string(clipboard.ClipboardTypeText) {
		result = c.convertTextRecordWithNotes(ctx, record, query, notesAvailable)
	} else if record.Type == string(clipboard.ClipboardTypeFile) {
		result = c.convertFileRecordWithNotes(ctx, record, query, notesAvailable)
	} else if record.Type == string(clipboard.ClipboardTypeImage) {
		result = c.convertImageRecordWithNotes(ctx, record, query, notesAvailable)
	} else {
		return plugin.QueryResult{
			Title: "ERR: Unknown record type",
		}
	}
	// Id stays on the record so a refresh can reselect this item after it moves.
	if record.ID != "" {
		result.Id = record.ID
	}
	result.IdentityKey = record.ID
	result.Actions = attachClipboardMRUContext(result.Actions, record.ID)
	return result
}

// favoriteMoveAction adjusts the full favorites order from cb and cb fav.
func (c *ClipboardPlugin) favoriteMoveAction(id string, up bool) plugin.QueryResultAction {
	name := "i18n:plugin_clipboard_move_favorite_down"
	icon := icons.ActionMoveDown
	if up {
		name = "i18n:plugin_clipboard_move_favorite_up"
		icon = icons.ActionMoveUp
	}
	return plugin.QueryResultAction{
		Name:                   name,
		Icon:                   icons.Get(icon),
		ContextData:            clipboardMRUContext(id),
		PreventHideAfterAction: true,
		Action: func(ctx context.Context, _ plugin.ActionContext) {
			c.moveFavoriteAndRefresh(ctx, id, up)
		},
	}
}

// appendFavoriteMoveActions adds one-step moves for a favorite in the full ranked list.
// Callers use it only when that whole list is on screen, so each move stays one visible step.
func (c *ClipboardPlugin) appendFavoriteMoveActions(result *plugin.QueryResult, id string, index int, count int) {
	if index > 0 {
		result.Actions = append(result.Actions, c.favoriteMoveAction(id, true))
	}
	if index+1 < count {
		result.Actions = append(result.Actions, c.favoriteMoveAction(id, false))
	}
}

func clipboardMRUContext(recordID string) common.ContextData {
	return common.ContextData{"recordId": recordID}
}

func attachClipboardMRUContext(actions []plugin.QueryResultAction, recordID string) []plugin.QueryResultAction {
	for i := range actions {
		if actions[i].ContextData == nil {
			actions[i].ContextData = clipboardMRUContext(recordID)
			continue
		}
		actions[i].ContextData["recordId"] = recordID
	}
	return actions
}

// handleMRURestore rebuilds a clipboard result when the stored record still exists.
func (c *ClipboardPlugin) handleMRURestore(ctx context.Context, mruData plugin.MRUData) (*plugin.QueryResult, error) {
	record, err := c.findClipboardRecord(ctx, mruData.ContextData["recordId"])
	if err != nil {
		return nil, err
	}
	result := c.convertRecordToResult(ctx, *record, plugin.Query{Env: mruData.Env})
	c.appendLocalSendAction(&result, *record, func() localSendTarget { return getLocalSendTarget(ctx) })
	return &result, nil
}

// findClipboardRecord looks up a record in favorites first, then history.
// Starring a clipboard item moves it out of SQLite into settings, so alias and
// MRU restore cannot depend on GetByID alone.
func (c *ClipboardPlugin) findClipboardRecord(ctx context.Context, id string) (*ClipboardRecord, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, fmt.Errorf("empty clipboard record id in context data")
	}

	favorites, err := c.getFavoriteItems(ctx)
	if err != nil {
		c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to get favorites for record lookup: %s", diagnostic.ErrorKind(err)))
	} else {
		for _, favoriteItem := range favorites {
			if favoriteItem.ID == id {
				record := c.convertFavoriteToRecord(favoriteItem)
				return &record, nil
			}
		}
	}

	if c.db == nil {
		return nil, fmt.Errorf("clipboard record no longer exists: %s", id)
	}
	record, err := c.db.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if record == nil {
		return nil, fmt.Errorf("clipboard record no longer exists: %s", id)
	}
	return record, nil
}

func clipboardRecordFilePaths(record ClipboardRecord) []string {
	if len(record.FilePaths) > 0 {
		return record.FilePaths
	}
	if record.Type == string(clipboard.ClipboardTypeFile) && strings.TrimSpace(record.FilePath) != "" {
		return []string{record.FilePath}
	}
	return nil
}

func clipboardFavoriteFilePaths(item FavoriteClipboardItem) []string {
	if len(item.FilePaths) > 0 {
		return item.FilePaths
	}
	if item.Type == string(clipboard.ClipboardTypeFile) && strings.TrimSpace(item.FilePath) != "" {
		return []string{item.FilePath}
	}
	return nil
}

// convertFileRecord converts a file list record to a query result.
func (c *ClipboardPlugin) convertFileRecord(ctx context.Context, record ClipboardRecord, query plugin.Query) plugin.QueryResult {
	return c.convertFileRecordWithNotes(ctx, record, query, func() bool { return notetool.Available(ctx, c.api) })
}

func (c *ClipboardPlugin) convertFileRecordWithNotes(ctx context.Context, record ClipboardRecord, query plugin.Query, notesAvailable func() bool) plugin.QueryResult {
	filePaths := clipboardRecordFilePaths(record)
	primaryActionCode := c.primaryActionCode(ctx)
	group, groupScore := c.getResultGroup(ctx, record)

	title := record.Content
	if record.Alias != nil && *record.Alias != "" {
		title = *record.Alias
	}
	if strings.TrimSpace(title) == "" {
		title = c.buildClipboardFileRecordContent(filePaths)
	}

	icon := c.resolveClipboardFileRecordIcon(filePaths)
	tails := c.buildClipboardFileRecordTails(filePaths)

	actions := []plugin.QueryResultAction{
		{
			Name: "i18n:plugin_clipboard_primary_action_copy_to_clipboard",
			Icon: icons.Get(icons.ActionCopy),
			Action: func(ctx context.Context, actionContext plugin.ActionContext) {
				if err := clipboard.Write(&clipboard.FilePathData{FilePaths: append([]string(nil), filePaths...)}); err != nil {
					c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to restore file clipboard record: id=%s err=%s", record.ID, diagnostic.ErrorKind(err)))
					return
				}
				c.recordUsed(ctx, record)
			},
		},
	}

	c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("active window pid=%d", query.Env.ActiveWindowPid))
	pasteToActiveWindowAction, pasteToActiveWindowErr := system.GetPasteToActiveWindowAction(ctx, c.api, query.Env, func(actionCtx context.Context) error {
		if err := clipboard.Write(&clipboard.FilePathData{FilePaths: append([]string(nil), filePaths...)}); err != nil {
			return fmt.Errorf("failed to restore file clipboard record before paste: %w", err)
		}
		c.recordUsed(actionCtx, record)
		return nil
	})
	if pasteToActiveWindowErr == nil {
		applyCopyPastePrimaryAction(&actions[0], &pasteToActiveWindowAction, primaryActionCode)
		actions = append(actions, pasteToActiveWindowAction)
	} else {
		applyCopyPastePrimaryAction(&actions[0], nil, primaryActionCode)
		c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("skip paste to active window action: %s", diagnostic.ErrorKind(pasteToActiveWindowErr)))
	}

	if len(filePaths) == 1 {
		singlePath := filePaths[0]
		actions = append(actions, plugin.QueryResultAction{
			Name: "i18n:plugin_clipboard_open_path",
			Icon: icons.Get(icons.ActionOpen),
			Action: func(ctx context.Context, actionContext plugin.ActionContext) {
				if err := shell.Open(singlePath); err != nil {
					c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to open clipboard file path: id=%s pathKind=%s err=%s", record.ID, diagnostic.PathKind(singlePath), diagnostic.ErrorKind(err)))
					return
				}
				c.recordUsed(ctx, record)
			},
		})

		if !util.IsDirExists(singlePath) {
			actions = append(actions, c.openContainingFolderAction(record, singlePath))
		}
		actions = append(actions, c.locationLinkActions(singlePath, util.IsDirExists(singlePath), notesAvailable())...)
	} else if len(filePaths) > 0 {
		actions = append(actions, c.openContainingFolderAction(record, filePaths[0]))
		if notesAvailable() {
			actions = append(actions, notetool.CreateNoteAction(c.api, "", strings.Join(filePaths, "\n"), ""))
		}
	}

	if !record.IsFavorite {
		actions = append(actions, plugin.QueryResultAction{
			Name:                   "i18n:plugin_clipboard_mark_favorite",
			Icon:                   icons.Get(icons.ActionStar),
			PreventHideAfterAction: true,
			Action: func(ctx context.Context, actionContext plugin.ActionContext) {
				if err := c.markAsFavorite(ctx, record); err != nil {
					c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to set favorite: %s", diagnostic.ErrorKind(err)))
				} else {
					c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("marked record as favorite: %s", record.ID))
					c.api.ChangeQuery(ctx, common.PlainQuery{QueryType: plugin.QueryTypeInput, QueryText: "cb fav "})
				}
			},
		})
	} else {
		actions = append(actions, plugin.QueryResultAction{
			Name:                   "i18n:plugin_clipboard_cancel_favorite",
			Icon:                   icons.Get(icons.ActionUnstar),
			PreventHideAfterAction: true,
			Action: func(ctx context.Context, actionContext plugin.ActionContext) {
				if err := c.cancelFavorite(ctx, record.ID); err != nil {
					c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to cancel favorite: %s", diagnostic.ErrorKind(err)))
				} else {
					c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("cancelled record favorite: %s", record.ID))
					c.api.RefreshQuery(ctx, plugin.RefreshQueryParam{PreserveSelectedIndex: true})
				}
			},
		})
	}

	actions = append(actions, c.editTitleAction(record))
	actions = append(actions, plugin.QueryResultAction{
		Name:                   "i18n:plugin_clipboard_delete",
		Icon:                   icons.Get(icons.ActionDelete),
		PreventHideAfterAction: true,
		Hotkey:                 util.PrimaryHotkey("d"),
		Action: func(ctx context.Context, actionContext plugin.ActionContext) {
			if err := c.deleteRecord(ctx, record); err != nil {
				c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to delete record: %s", diagnostic.ErrorKind(err)))
				return
			}
			c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("deleted clipboard record: %s", record.ID))
			c.api.RefreshQuery(ctx, plugin.RefreshQueryParam{PreserveSelectedIndex: true})
		},
	})

	return plugin.QueryResult{
		Title:      title,
		Icon:       icon,
		Group:      group,
		GroupScore: groupScore,
		Preview:    c.buildClipboardFilePreview(ctx, filePaths, record.Timestamp),
		Score:      record.Timestamp,
		Tails:      tails,
		Actions:    actions,
		DragData: &plugin.QueryResultDragData{
			Type:  plugin.QueryResultDragDataTypeFiles,
			Files: append([]string(nil), filePaths...),
		},
	}
}

func (c *ClipboardPlugin) resolveClipboardFileRecordIcon(filePaths []string) common.WoxImage {
	if len(filePaths) == 0 {
		return icons.Get(icons.PluginFile)
	}

	if len(filePaths) > 1 {
		return icons.Get(icons.ActionMultipleFiles)
	}

	singlePath := strings.TrimSpace(filePaths[0])
	if singlePath == "" {
		return icons.Get(icons.PluginFile)
	}
	if util.IsDirExists(singlePath) {
		return icons.Get(icons.PluginFolder)
	}

	return common.NewWoxImageFileIcon(singlePath)
}

func (c *ClipboardPlugin) buildClipboardFileRecordTails(filePaths []string) []plugin.QueryResultTail {
	if len(filePaths) <= 1 {
		return nil
	}

	return []plugin.QueryResultTail{plugin.NewQueryResultTailText(strconv.Itoa(len(filePaths)))}
}

func (c *ClipboardPlugin) buildClipboardFilePreview(ctx context.Context, filePaths []string, timestamp int64) plugin.WoxPreview {
	previewTags := []plugin.WoxPreviewTag{
		{Label: util.FormatTimestamp(timestamp), Tooltip: "i18n:plugin_clipboard_copy_date"},
		{Label: fmt.Sprintf(c.api.GetTranslation(ctx, "selection_files_count_value"), len(filePaths)), Tooltip: "i18n:selection_files_count"},
	}

	if len(filePaths) == 1 {
		singlePath := filePaths[0]
		if util.IsFileExists(singlePath) && !util.IsDirExists(singlePath) {
			previewTags = append(previewTags,
				plugin.WoxPreviewTag{Label: util.GetFileCreatedAt(singlePath), Tooltip: "i18n:selection_created_at"},
				plugin.WoxPreviewTag{Label: util.GetFileModifiedAt(singlePath), Tooltip: "i18n:selection_modified_at"},
				plugin.WoxPreviewTag{Label: util.GetFileSize(singlePath), Tooltip: "i18n:selection_size"},
			)
			return plugin.WoxPreview{
				PreviewType: plugin.WoxPreviewTypeFile,
				PreviewData: singlePath,
				PreviewTags: previewTags,
			}
		}
	}

	// Previewing a clipboard batch must not probe every path: those filesystem
	// calls can block the entire query, particularly for cloud-backed directories.
	const maxPreviewFiles = 10
	shown := filePaths[:min(len(filePaths), maxPreviewFiles)]
	items := make([]plugin.WoxPreviewListItem, 0, len(shown))
	for _, filePath := range shown {
		items = append(items, plugin.WoxPreviewListItem{
			Title:    filepath.Base(filePath),
			Subtitle: filepath.Dir(filePath),
		})
	}
	if remaining := len(filePaths) - len(shown); remaining > 0 {
		previewTags = append(previewTags, plugin.WoxPreviewTag{Label: fmt.Sprintf(c.api.GetTranslation(ctx, "selection_remaining_files_not_shown"), remaining)})
	}

	previewJSON, err := json.Marshal(plugin.WoxPreviewListData{Items: items})
	if err != nil {
		c.api.Log(ctx, plugin.LogLevelWarning, fmt.Sprintf("failed to marshal clipboard file preview: %s", diagnostic.ErrorKind(err)))
		fallback := strings.Join(shown, "\n")
		if len(filePaths) > len(shown) {
			fallback += "\n" + previewTags[len(previewTags)-1].Label
		}
		return plugin.WoxPreview{
			PreviewType: plugin.WoxPreviewTypeText,
			PreviewData: fallback,
			PreviewTags: previewTags,
		}
	}

	return plugin.WoxPreview{
		PreviewType: plugin.WoxPreviewTypeList,
		PreviewData: string(previewJSON),
		PreviewTags: previewTags,
	}
}

// convertTextRecord converts a text record to a query result
func (c *ClipboardPlugin) convertTextRecord(ctx context.Context, record ClipboardRecord, query plugin.Query) plugin.QueryResult {
	return c.convertTextRecordWithNotes(ctx, record, query, func() bool { return notetool.Available(ctx, c.api) })
}

func (c *ClipboardPlugin) convertTextRecordWithNotes(ctx context.Context, record ClipboardRecord, query plugin.Query, notesAvailable func() bool) plugin.QueryResult {
	primaryActionCode := c.primaryActionCode(ctx)
	openDirectoryPath := resolveClipboardDirectoryPath(record.Content)
	filesystemPath, filesystemIsDir := resolveClipboardFilesystemPath(record.Content)
	normalizedLink := ""
	if util.IsUrl(record.Content) {
		normalizedLink = util.NormalizeUrl(record.Content)
	}

	actions := []plugin.QueryResultAction{
		{
			Name: "i18n:plugin_clipboard_copy",
			Icon: icons.Get(icons.ActionCopy),
			Action: func(ctx context.Context, actionContext plugin.ActionContext) {
				if err := clipboard.WriteText(record.Content); err != nil {
					c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to copy text record to clipboard: id=%s err=%s", record.ID, diagnostic.ErrorKind(err)))
					return
				}
				c.recordUsed(ctx, record)
			},
		},
	}

	// paste to active window
	c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("active window pid=%d", query.Env.ActiveWindowPid))
	pasteToActiveWindowAction, pasteToActiveWindowErr := system.GetPasteToActiveWindowAction(ctx, c.api, query.Env, func(actionCtx context.Context) error {
		if err := clipboard.WriteText(record.Content); err != nil {
			return fmt.Errorf("failed to copy text record before paste action: %w", err)
		}
		c.recordUsed(actionCtx, record)
		return nil
	})
	if pasteToActiveWindowErr == nil {
		applyCopyPastePrimaryAction(&actions[0], &pasteToActiveWindowAction, primaryActionCode)
		actions = append(actions, pasteToActiveWindowAction)
	} else {
		applyCopyPastePrimaryAction(&actions[0], nil, primaryActionCode)
		c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("skip paste to active window action: %s", diagnostic.ErrorKind(pasteToActiveWindowErr)))
	}

	var linkPreview clipboardLinkPreview
	var linkPreviewOK bool
	if normalizedLink != "" {
		linkPreview, linkPreviewOK = loadClipboardLinkPreview(ctx, normalizedLink)
		actions = append(actions, plugin.QueryResultAction{
			Id:   clipboardOpenLinkActionID,
			Name: "i18n:plugin_clipboard_open_link",
			Icon: icons.Get(icons.ActionOpen),
			Action: func(ctx context.Context, actionContext plugin.ActionContext) {
				if err := shell.Open(normalizedLink); err != nil {
					c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to open clipboard link: error=%s", diagnostic.ErrorKind(err)))
					return
				}
				c.recordUsed(ctx, record)
			},
		})
		if linkPreview.Title != "" {
			actions = append(actions, c.copyLinkTextAction(clipboardCopyLinkTitleActionID, "i18n:plugin_clipboard_copy_link_title", linkPreview.Title))
		}
		if linkPreview.Description != "" {
			actions = append(actions, c.copyLinkTextAction(clipboardCopyLinkDescriptionActionID, "i18n:plugin_clipboard_copy_link_description", linkPreview.Description))
		}
	}

	if openDirectoryPath != "" {
		actions = append(actions, plugin.QueryResultAction{
			Name: "i18n:plugin_clipboard_open_path",
			Icon: icons.Get(icons.ActionOpenContainingFolder),
			Action: func(ctx context.Context, actionContext plugin.ActionContext) {
				if err := shell.Open(openDirectoryPath); err != nil {
					c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to open clipboard directory path: id=%s pathKind=%s err=%s", record.ID, diagnostic.PathKind(openDirectoryPath), diagnostic.ErrorKind(err)))
					return
				}
				c.recordUsed(ctx, record)
			},
		})
	}

	if filesystemPath != "" && !filesystemIsDir {
		actions = append(actions, c.openContainingFolderAction(record, filesystemPath))
	}

	if filesystemPath != "" {
		actions = append(actions, c.locationLinkActions(filesystemPath, filesystemIsDir, notesAvailable())...)
	} else if notesAvailable() {
		actions = append(actions, notetool.CreateNoteAction(c.api, "", record.Content, ""))
	}

	if !record.IsFavorite {
		actions = append(actions, plugin.QueryResultAction{
			Name:                   "i18n:plugin_clipboard_mark_favorite",
			Icon:                   icons.Get(icons.ActionStar),
			PreventHideAfterAction: true,
			Action: func(ctx context.Context, actionContext plugin.ActionContext) {
				if err := c.markAsFavorite(ctx, record); err != nil {
					c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to set favorite: %s", diagnostic.ErrorKind(err)))
				} else {
					c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("marked record as favorite: %s", record.ID))
					c.api.ChangeQuery(ctx, common.PlainQuery{QueryType: plugin.QueryTypeInput, QueryText: "cb fav "})
				}
			},
		})
	} else {
		actions = append(actions, plugin.QueryResultAction{
			Name:                   "i18n:plugin_clipboard_cancel_favorite",
			Icon:                   icons.Get(icons.ActionUnstar),
			PreventHideAfterAction: true,
			Action: func(ctx context.Context, actionContext plugin.ActionContext) {
				if err := c.cancelFavorite(ctx, record.ID); err != nil {
					c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to cancel favorite: %s", diagnostic.ErrorKind(err)))
				} else {
					c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("cancelled record favorite: %s", record.ID))
					c.api.RefreshQuery(ctx, plugin.RefreshQueryParam{PreserveSelectedIndex: true})
				}
			},
		})
	}

	actions = append(actions, c.editTitleAction(record))
	// add edit action to edit text content
	actions = append(actions, plugin.QueryResultAction{
		Name:                   "i18n:plugin_clipboard_edit_text",
		Icon:                   icons.Get(icons.ActionEdit),
		Type:                   plugin.QueryResultActionTypeForm,
		PreventHideAfterAction: true,
		Form: definition.PluginSettingDefinitions{
			{
				Type: definition.PluginSettingDefinitionTypeTextBox,
				Value: &definition.PluginSettingValueTextBox{
					Key:          "content",
					Label:        "i18n:plugin_clipboard_edit_text_label",
					DefaultValue: record.Content,
					Tooltip:      "i18n:plugin_clipboard_edit_text_hint",
					MaxLines:     10,
				},
			},
		},
		OnSubmit: func(ctx context.Context, actionContext plugin.FormActionContext) {
			raw := actionContext.Values["content"]
			if raw == "" {
				return
			}

			isUpdateSuccess := false
			// if record is favorite, update in settings, else update in database
			if record.IsFavorite {
				if err := c.updateFavoriteContent(ctx, record.ID, raw); err != nil {
					c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to update favorite content: %s", diagnostic.ErrorKind(err)))
					c.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: "Failed to update favorite content: " + err.Error()})
				} else {
					c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("updated favorite record content: %s", record.ID))
					isUpdateSuccess = true
				}
			} else {
				if err := c.db.UpdateContent(ctx, record.ID, raw); err != nil {
					c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to update content: %s", diagnostic.ErrorKind(err)))
					c.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: "Failed to update clipboard content: " + err.Error()})
				} else {
					c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("updated clipboard record content: %s", record.ID))
					isUpdateSuccess = true
				}
			}

			if isUpdateSuccess {
				// Refresh query to update all result data including form default values and action closures
				c.api.RefreshQuery(ctx, plugin.RefreshQueryParam{PreserveSelectedIndex: true})
			}
		},
	})

	// Delete action (works for both history and favorites)
	actions = append(actions, plugin.QueryResultAction{
		Name:                   "i18n:plugin_clipboard_delete",
		Icon:                   icons.Get(icons.ActionDelete),
		PreventHideAfterAction: true,
		Hotkey:                 util.PrimaryHotkey("d"),
		Action: func(ctx context.Context, actionContext plugin.ActionContext) {
			if err := c.deleteRecord(ctx, record); err != nil {
				c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to delete record: %s", diagnostic.ErrorKind(err)))
				return
			}
			c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("deleted clipboard record: %s", record.ID))
			c.api.RefreshQuery(ctx, plugin.RefreshQueryParam{PreserveSelectedIndex: true})
		},
	})

	group, groupScore := c.getResultGroup(ctx, record)
	icon := c.resolveTextRecordIcon(ctx, record, normalizedLink)

	// Determine title: use alias if set, otherwise use content
	var title string
	if record.Alias != nil && *record.Alias != "" {
		title = *record.Alias
	} else {
		title = strings.TrimSpace(util.EllipsisMiddle(record.Content, 80))
	}

	previewType := plugin.WoxPreviewTypeText
	previewData := record.Content
	previewOverlay := ""
	subtitle := ""
	if normalizedLink != "" {
		// Link rows stay on the shared Markdown preview. A cached page image is a
		// standalone Markdown image, and a direct image URL uses the image preview.
		linkResult := buildClipboardLinkResultPreview(record.Content, normalizedLink, linkPreview, linkPreviewOK)
		previewType = linkResult.Type
		previewData = linkResult.Data
		previewOverlay = linkResult.OverlayData
		subtitle = linkResult.SubTitle
	}

	return plugin.QueryResult{
		Title:      title,
		SubTitle:   subtitle,
		Icon:       icon,
		Group:      group,
		GroupScore: groupScore,
		Preview: plugin.WoxPreview{
			PreviewType:        previewType,
			PreviewData:        previewData,
			PreviewOverlayData: previewOverlay,
			PreviewTags: []plugin.WoxPreviewTag{
				clipboardTimestampTag(record.Timestamp, time.Now()),
				// Preview pills show values only, so the character unit belongs in
				// the value. Keep that unit localized instead of hard-coding a
				// Chinese suffix into English and other languages.
				{Label: fmt.Sprintf(c.api.GetTranslation(ctx, "plugin_clipboard_copy_characters_value"), utf8.RuneCountInString(record.Content)), Tooltip: "i18n:plugin_clipboard_copy_characters"},
			},
		},

		Score:   record.Timestamp,
		Actions: actions,
	}
}

func formatClipboardLinkMarkdown(rawContent string, normalizedLink string) string {
	displayText := strings.TrimSpace(rawContent)
	return fmt.Sprintf("[%s](%s)", escapeClipboardMarkdownLinkText(displayText), escapeClipboardMarkdownLinkDestination(normalizedLink))
}

func escapeClipboardMarkdownLinkText(text string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `[`, `\[`, `]`, `\]`)
	return replacer.Replace(text)
}

func escapeClipboardMarkdownLinkDestination(link string) string {
	replacer := strings.NewReplacer(" ", "%20", "(", "%28", ")", "%29")
	return replacer.Replace(link)
}

// convertImageRecord converts an image record to a query result
func (c *ClipboardPlugin) convertImageRecord(ctx context.Context, record ClipboardRecord, query plugin.Query) plugin.QueryResult {
	return c.convertImageRecordWithNotes(ctx, record, query, func() bool { return notetool.Available(ctx, c.api) })
}

func (c *ClipboardPlugin) convertImageRecordWithNotes(ctx context.Context, record ClipboardRecord, query plugin.Query, notesAvailable func() bool) plugin.QueryResult {
	previewWoxImage, iconWoxImage := c.resolveImagePreviewAndIcon(record)
	overlayWoxImage := common.NewWoxImageAbsolutePath(record.FilePath)

	group, groupScore := c.getResultGroup(ctx, record)

	previewTags := []plugin.WoxPreviewTag{
		clipboardTimestampTag(record.Timestamp, time.Now()),
	}

	if record.Width != nil && record.Height != nil {
		// Width and height now share one value because the preview shell only
		// shows metadata values by default. Keeping dimensions together saves
		// pill space while preserving the exact image size in the tooltip.
		previewTags = append(previewTags, plugin.WoxPreviewTag{Label: fmt.Sprintf("%d × %d", *record.Width, *record.Height), Tooltip: "i18n:plugin_clipboard_image_dimensions"})
	}
	if record.FileSize != nil {
		previewTags = append(previewTags, plugin.WoxPreviewTag{Label: c.formatFileSize(*record.FileSize), Tooltip: "i18n:plugin_clipboard_image_size"})
	}
	if record.OCRText != nil && strings.TrimSpace(*record.OCRText) != "" {
		// Feature addition: OCR uses an explicit tag so the visible footer says
		// "OCR" while the tooltip carries the full recognized text. Legacy
		// PreviewProperties would show a truncated value as the tag label.
		previewTags = append(previewTags, plugin.WoxPreviewTag{Label: "OCR", Tooltip: strings.TrimSpace(*record.OCRText)})
	}

	title := "i18n:plugin_clipboard_refinement_type_image"
	if record.Alias != nil && *record.Alias != "" {
		title = *record.Alias
	}
	var details []string
	if record.Width != nil && record.Height != nil {
		details = append(details, fmt.Sprintf("%d × %d", *record.Width, *record.Height))
	}
	if record.FileSize != nil {
		details = append(details, c.formatFileSize(*record.FileSize))
	}

	result := plugin.QueryResult{
		Title:             title,
		SubTitle:          strings.Join(details, " · "),
		Icon:              iconWoxImage,
		IconShowContainer: true,
		Group:             group,
		GroupScore:        groupScore,
		Preview: plugin.WoxPreview{
			PreviewType: plugin.WoxPreviewTypeImage,
			PreviewData: previewWoxImage.String(),
			// Keep the inline preview on the cached thumbnail for query performance, but route
			// click-to-enlarge through the original PNG so the native overlay shows the real image.
			PreviewOverlayData: overlayWoxImage.String(),
			PreviewTags:        previewTags,
		},
		Score: record.Timestamp,
		DragData: &plugin.QueryResultDragData{
			Type:  plugin.QueryResultDragDataTypeFiles,
			Files: []string{record.FilePath},
		},
		Actions: []plugin.QueryResultAction{
			{
				Name: "i18n:plugin_clipboard_primary_action_copy_to_clipboard",
				Icon: icons.Get(icons.ActionCopy),
				Action: func(ctx context.Context, actionContext plugin.ActionContext) {
					if err := c.restoreImageRecordToClipboard(ctx, record); err != nil {
						c.api.Log(ctx, plugin.LogLevelError, err.Error())
						return
					}
					c.recordUsed(ctx, record)
				},
			},
		},
	}

	primaryActionCode := c.primaryActionCode(ctx)
	c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("active window pid=%d", query.Env.ActiveWindowPid))
	pasteToActiveWindowAction, pasteToActiveWindowErr := system.GetPasteToActiveWindowAction(ctx, c.api, query.Env, func(actionCtx context.Context) error {
		if err := c.restoreImageRecordToClipboard(actionCtx, record); err != nil {
			c.api.Log(actionCtx, plugin.LogLevelError, err.Error())
			return errors.New(c.api.GetTranslation(actionCtx, "plugin_clipboard_image_restore_failed"))
		}
		c.recordUsed(actionCtx, record)
		return nil
	})
	if pasteToActiveWindowErr == nil {
		applyCopyPastePrimaryAction(&result.Actions[0], &pasteToActiveWindowAction, primaryActionCode)
		result.Actions = append(result.Actions, pasteToActiveWindowAction)
	} else {
		applyCopyPastePrimaryAction(&result.Actions[0], nil, primaryActionCode)
		c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("skip paste to active window action: %s", diagnostic.ErrorKind(pasteToActiveWindowErr)))
	}

	if strings.TrimSpace(record.FilePath) != "" {
		result.Actions = append(result.Actions, c.openContainingFolderAction(record, record.FilePath))
	}

	if !record.IsFavorite {
		result.Actions = append(result.Actions, plugin.QueryResultAction{
			Name:                   "i18n:plugin_clipboard_mark_favorite",
			Icon:                   icons.Get(icons.ActionStar),
			PreventHideAfterAction: true,
			Action: func(ctx context.Context, actionContext plugin.ActionContext) {
				if err := c.markAsFavorite(ctx, record); err != nil {
					c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to set favorite: %s", diagnostic.ErrorKind(err)))
				} else {
					c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("marked record as favorite: %s", record.ID))
					c.api.ChangeQuery(ctx, common.PlainQuery{QueryType: plugin.QueryTypeInput, QueryText: "cb fav "})
				}
			},
		})
	} else {
		result.Actions = append(result.Actions, plugin.QueryResultAction{
			Name:                   "i18n:plugin_clipboard_cancel_favorite",
			Icon:                   icons.Get(icons.ActionUnstar),
			PreventHideAfterAction: true,
			Action: func(ctx context.Context, actionContext plugin.ActionContext) {
				if err := c.cancelFavorite(ctx, record.ID); err != nil {
					c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to cancel favorite: %s", diagnostic.ErrorKind(err)))
				} else {
					c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("cancelled record favorite: %s", record.ID))
					c.api.RefreshQuery(ctx, plugin.RefreshQueryParam{PreserveSelectedIndex: true})
				}
			},
		})
	}

	if record.ImageHash != nil {
		if action, ok := system.ScreenshotEditActionForImage(*record.ImageHash); ok {
			result.Actions = append(result.Actions, action)
		}
	}
	result.Actions = append(result.Actions, c.editTitleAction(record))
	result.Actions = append(result.Actions, plugin.QueryResultAction{
		Name:                   "i18n:plugin_clipboard_delete",
		Icon:                   icons.Get(icons.ActionDelete),
		PreventHideAfterAction: true,
		Hotkey:                 util.PrimaryHotkey("d"),
		Action: func(ctx context.Context, actionContext plugin.ActionContext) {
			if err := c.deleteRecord(ctx, record); err != nil {
				c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to delete record: %s", diagnostic.ErrorKind(err)))
				return
			}
			c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("deleted clipboard record: %s", record.ID))
			c.api.RefreshQuery(ctx, plugin.RefreshQueryParam{PreserveSelectedIndex: true})
		},
	})
	if record.OCRText != nil {
		if ocrText := strings.TrimSpace(*record.OCRText); ocrText != "" {
			actions := []plugin.QueryResultAction{result.Actions[0], system.NewCopyOCRTextAction(c.api, ocrText)}
			result.Actions = append(actions, result.Actions[1:]...)
		}
	}
	if notesAvailable() {
		result.Actions = append(result.Actions, notetool.CreateNoteAction(c.api, "", "", record.FilePath))
	}
	return result
}

// restoreImageRecordToClipboard writes a cached image record back to the system clipboard.
func (c *ClipboardPlugin) restoreImageRecordToClipboard(ctx context.Context, record ClipboardRecord) error {
	if record.FilePath == "" || !util.IsFileExists(record.FilePath) {
		return fmt.Errorf("clipboard restore skipped, file missing: id=%s", record.ID)
	}

	// On Windows, also load DIB data from cache for better performance in pasting to apps
	if util.IsWindows() {
		dibPath := c.getDibCachePath(record.ID)
		if util.IsFileExists(dibPath) {
			pngData, pngErr := os.ReadFile(record.FilePath)
			if pngErr != nil {
				c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to read PNG cache: id=%s pathKind=%s err=%s", record.ID, diagnostic.PathKind(record.FilePath), diagnostic.ErrorKind(pngErr)))
			} else {
				dibData, readErr := os.ReadFile(dibPath)
				if readErr != nil {
					c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to read DIB cache: id=%s pathKind=%s err=%s", record.ID, diagnostic.PathKind(dibPath), diagnostic.ErrorKind(readErr)))
				} else {
					c.api.Log(
						ctx,
						plugin.LogLevelInfo,
						fmt.Sprintf("restoring image from cache: pngBytes=%d dibBytes=%d", len(pngData), len(dibData)),
					)

					if writeErr := clipboard.WriteImageBytes(pngData, dibData); writeErr == nil {
						c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("restored image from cache to clipboard: id=%s", record.ID))
						return nil
					} else {
						c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to restore image from PNG+DIB cache: id=%s err=%s", record.ID, diagnostic.ErrorKind(writeErr)))
					}
				}
			}
		} else {
			c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("DIB cache not found, fallback to image decode: id=%s pathKind=%s", record.ID, diagnostic.PathKind(dibPath)))
		}
	}

	if img := c.loadImageFromFile(ctx, record.FilePath); img != nil {
		c.api.Log(
			ctx,
			plugin.LogLevelInfo,
			fmt.Sprintf("restoring image from file decode: id=%s pathKind=%s width=%d height=%d", record.ID, diagnostic.PathKind(record.FilePath), img.Bounds().Dx(), img.Bounds().Dy()),
		)
		if err := clipboard.Write(&clipboard.ImageData{Image: img}); err != nil {
			return fmt.Errorf("failed to restore image from file: id=%s error=%s", record.ID, diagnostic.ErrorKind(err))
		}
		c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("restored image from file decode to clipboard: id=%s", record.ID))
		return nil
	}
	return fmt.Errorf("failed to decode image file for clipboard restore: id=%s", record.ID)
}

// deleteRecord removes a clipboard record from its storage (DB or favorites) and cleans up related assets
func (c *ClipboardPlugin) deleteRecord(ctx context.Context, record ClipboardRecord) error {
	// Remove from data source
	if record.IsFavorite {
		if err := c.removeFromFavorites(ctx, record.ID); err != nil {
			return fmt.Errorf("failed to remove favorite %s: %w", record.ID, err)
		}
	} else {
		if err := c.db.Delete(ctx, record.ID); err != nil {
			return fmt.Errorf("failed to delete record %s from DB: %w", record.ID, err)
		}
	}

	// Clean up files and memory cache
	c.deleteRecordAssets(ctx, record)
	return nil
}

// deleteRecordAssets removes image file, preview/icon caches, and memory cache for a record
func (c *ClipboardPlugin) deleteRecordAssets(ctx context.Context, record ClipboardRecord) {
	if record.Type != string(clipboard.ClipboardTypeImage) {
		return
	}

	// Remove original image file if any
	if record.FilePath != "" && util.IsFileExists(record.FilePath) {
		if err := os.Remove(record.FilePath); err != nil {
			c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to remove image file: %s", diagnostic.ErrorKind(err)))
		}
	}

	// Remove cached preview and icon files
	cacheDir := util.GetLocation().GetImageCacheDirectory()
	previewPath := path.Join(cacheDir, fmt.Sprintf("clipboard_%s_preview.png", record.ID))
	iconPath := path.Join(cacheDir, fmt.Sprintf("clipboard_%s_icon_plain.png", record.ID))
	_ = os.Remove(previewPath)
	_ = os.Remove(iconPath)
	_ = os.Remove(path.Join(cacheDir, fmt.Sprintf("clipboard_%s_icon_v3.png", record.ID)))
	_ = os.Remove(path.Join(cacheDir, fmt.Sprintf("clipboard_%s_icon_v2.png", record.ID)))
	_ = os.Remove(path.Join(cacheDir, fmt.Sprintf("clipboard_%s_icon.png", record.ID)))
	_ = os.Remove(c.getDibCachePath(record.ID))

	// Remove memory cache
	c.imageCache.Delete(record.ID)
}

// recordUsed counts successful favorite actions while keeping history's recency behavior.
func (c *ClipboardPlugin) recordUsed(ctx context.Context, record ClipboardRecord) {
	if record.IsFavorite {
		c.favoritesMu.Lock()
		defer c.favoritesMu.Unlock()
		favorites, err := c.getFavoriteItems(ctx)
		if err != nil {
			c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to count favorite use: %s", diagnostic.ErrorKind(err)))
			return
		}
		for i := range favorites {
			if favorites[i].ID == record.ID {
				favorites[i].UseCount++
				if err := c.saveFavoriteRankStats(ctx, favorites); err != nil {
					c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to save favorite use: %s", diagnostic.ErrorKind(err)))
				}
				return
			}
		}
		return
	}
	if err := c.db.UpdateTimestamp(ctx, record.ID, util.GetSystemTimestamp()); err != nil {
		c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to move record to top: %s", diagnostic.ErrorKind(err)))
	}
}

// getResultGroup returns the group and score for a result
func (c *ClipboardPlugin) getResultGroup(ctx context.Context, record ClipboardRecord) (string, int64) {
	if record.IsFavorite {
		return "i18n:plugin_clipboard_group_favorites", 100
	}

	if util.GetSystemTimestamp()-record.Timestamp < 1000*60*60*24 {
		return "i18n:plugin_clipboard_group_today", 90
	}
	if util.GetSystemTimestamp()-record.Timestamp < 1000*60*60*24*2 {
		return "i18n:plugin_clipboard_group_yesterday", 80
	}

	return "i18n:plugin_clipboard_group_history", 10
}

// getDefaultTextIcon returns the default text icon
func (c *ClipboardPlugin) getDefaultTextIcon() common.WoxImage {
	return icons.Get(icons.ActionText)
}

// clipboardTimestampTag keeps recent metadata compact while retaining the exact time on hover.
func clipboardTimestampTag(timestamp int64, now time.Time) plugin.WoxPreviewTag {
	copied := time.UnixMilli(timestamp).In(now.Location())
	format := "01-02 15:04"
	if copied.Year() != now.Year() {
		format = "2006-01-02 15:04"
	} else if copied.YearDay() == now.YearDay() {
		format = "15:04"
	}
	return plugin.WoxPreviewTag{Label: copied.Format(format), Tooltip: copied.Format("2006-01-02 15:04:05")}
}

// resolveImagePreviewAndIcon uses cached thumbnails without decoding originals during a query.
func (c *ClipboardPlugin) resolveImagePreviewAndIcon(record ClipboardRecord) (previewImg, iconImg common.WoxImage) {
	cached, exists := c.imageCache.Load(record.ID)
	if exists {
		return cached.Preview, cached.Icon
	}

	imagePreviewFile := path.Join(util.GetLocation().GetImageCacheDirectory(), fmt.Sprintf("clipboard_%s_preview.png", record.ID))
	imageIconFile := path.Join(util.GetLocation().GetImageCacheDirectory(), fmt.Sprintf("clipboard_%s_icon_plain.png", record.ID))

	hasPreview := util.IsFileExists(imagePreviewFile)
	hasIcon := util.IsFileExists(imageIconFile)
	if hasPreview && hasIcon {
		previewImg = common.NewWoxImageAbsolutePath(imagePreviewFile)
		iconImg = common.NewWoxImageAbsolutePath(imageIconFile)

		// Cache the result in memory for faster access
		c.imageCache.Store(record.ID, &ImageCacheEntry{
			Preview: previewImg,
			Icon:    iconImg,
		})
		return
	}

	// A missing thumbnail must not force every query to decode and resize the
	// original. The UI loads the selected preview and visible row icons on demand.
	previewImg = c.getDefaultTextIcon()
	originalExists := record.FilePath != "" && util.IsFileExists(record.FilePath)
	if hasPreview {
		previewImg = common.NewWoxImageAbsolutePath(imagePreviewFile)
	} else if originalExists {
		previewImg = common.NewWoxImageAbsolutePath(record.FilePath)
	}
	iconImg = icons.Get(icons.ActionPreview)
	if hasIcon {
		iconImg = common.NewWoxImageAbsolutePath(imageIconFile)
	} else if originalExists {
		iconImg = common.NewWoxImageLazyLoadCandidate(common.NewWoxImageAbsolutePath(record.FilePath), common.ResultListIconSize)
	}
	return previewImg, iconImg
}

// loadImageFromFile loads an image from a file path
func (c *ClipboardPlugin) loadImageFromFile(ctx context.Context, filePath string) image.Image {
	if filePath == "" || !util.IsFileExists(filePath) {
		return nil
	}

	file, err := os.Open(filePath)
	if err != nil {
		c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to open image file: %s", diagnostic.ErrorKind(err)))
		return nil
	}
	defer file.Close()

	img, _, err := image.Decode(file)
	if err != nil {
		c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to decode image: %s", diagnostic.ErrorKind(err)))
		return nil
	}

	return img
}

func (c *ClipboardPlugin) getDibCachePath(id string) string {
	return path.Join(util.GetLocation().GetImageCacheDirectory(), fmt.Sprintf("clipboard_%s.dib", id))
}

func (c *ClipboardPlugin) saveDibCache(ctx context.Context, img image.Image, recordID string) {
	if !util.IsWindows() {
		return
	}

	if err := writeDIBCache(c.getDibCachePath(recordID), img); err != nil {
		c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to save dib cache: %s", diagnostic.ErrorKind(err)))
	}
}

// writeDIBCache streams the bitmap rows to disk and publishes the cache only after a successful close.
func writeDIBCache(path string, img image.Image) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".clipboard-dib-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())

	buffer := bufio.NewWriterSize(file, 64*1024)
	const bmpFileHeaderSize = 14
	err = bmp.Encode(&dibWriter{dst: buffer, headerRemaining: bmpFileHeaderSize}, img)
	if err == nil {
		err = buffer.Flush()
	}
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), path)
}

// CF_DIB starts immediately after the BMP file header, even if the encoder splits it across writes.
type dibWriter struct {
	dst             io.Writer
	headerRemaining int
}

func (w *dibWriter) Write(p []byte) (int, error) {
	skip := min(w.headerRemaining, len(p))
	w.headerRemaining -= skip
	if skip == len(p) {
		return skip, nil
	}
	n, err := w.dst.Write(p[skip:])
	return skip + n, err
}

func (c *ClipboardPlugin) getImageDataListFromFilePaths(ctx context.Context, filePaths []string) []*clipboard.ImageData {
	imageDataList := make([]*clipboard.ImageData, 0)
	for _, filePath := range filePaths {
		if !c.isImageFilePath(filePath) {
			continue
		}
		if img := c.loadImageFromFile(ctx, filePath); img != nil {
			imageDataList = append(imageDataList, &clipboard.ImageData{Image: img})
		}
	}

	return imageDataList
}

func (c *ClipboardPlugin) isImageFilePath(filePath string) bool {
	if filePath == "" {
		return false
	}

	imageExts := map[string]bool{
		".png":  true,
		".jpg":  true,
		".jpeg": true,
		".gif":  true,
		".bmp":  true,
		".webp": true,
		".tiff": true,
		".tif":  true,
		".ico":  true,
	}

	ext := strings.ToLower(filepath.Ext(filePath))
	return imageExts[ext]
}

// isKeepTextHistory checks if text history should be kept
func (c *ClipboardPlugin) isKeepTextHistory(ctx context.Context) bool {
	return c.api.GetSetting(ctx, isKeepTextHistorySettingKey) == "true"
}

// isKeepImageHistory checks if image history should be kept
func (c *ClipboardPlugin) isKeepImageHistory(ctx context.Context) bool {
	return c.api.GetSetting(ctx, isKeepImageHistorySettingKey) == "true"
}

// isImageTextRecognitionEnabled checks whether clipboard images should be OCR-indexed.
func (c *ClipboardPlugin) isImageTextRecognitionEnabled(ctx context.Context) bool {
	return c.api.GetSetting(ctx, clipboardImageTextRecognitionSettingKey) == "true"
}

func (c *ClipboardPlugin) ocrModel(ctx context.Context) string {
	return system.NormalizeOCRModelID(c.api.GetSetting(ctx, clipboardOCRModelSettingKey))
}

// scheduleImagePostProcess releases Go's large capture buffers once the Watch
// callback returns and serializes OCR so Go and native WinRT peaks do not overlap.
func (c *ClipboardPlugin) scheduleImagePostProcess(ctx context.Context, task clipboardImagePostProcess) {
	if !task.needed() || ctx.Err() != nil {
		return
	}
	if task.runOCR && (task.recordID == "" || task.imagePath == "") {
		task.runOCR = false
		if !task.releaseMemory {
			return
		}
	}

	c.backgroundTasks.Add(1)
	util.Go(ctx, "clipboard image post-process", func() {
		defer c.backgroundTasks.Done()

		timer := time.NewTimer(clipboardPostProcessSettleDelay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}

		c.imagePostProcessMu.Lock()
		defer c.imagePostProcessMu.Unlock()

		if task.releaseMemory {
			releaseClipboardImageMemory()
		}
		if task.runOCR && ctx.Err() == nil {
			// Feature addition: clipboard image OCR is intentionally independent
			// from screenshot OCR sidecars. The clipboard plugin owns its own index
			// field because cb queries search clipboard records, not screenshot files.
			c.recognizeClipboardImageText(ctx, task.recordID, task.imagePath)
			if task.releaseMemory {
				releaseClipboardImageMemory()
			}
		}
	})
}

func releaseClipboardImageMemory() {
	runtimedebug.FreeOSMemory()
	_ = processmemory.ReleaseIdleNativeHeap()
}

func (c *ClipboardPlugin) recognizeClipboardImageText(ctx context.Context, recordID string, imagePath string) {
	result, err := ocr.Recognize(ctx, ocr.Request{ImagePath: imagePath, ModelID: c.ocrModel(ctx)})
	if err != nil {
		if errors.Is(err, ocr.ErrUnsupported) || errors.Is(err, ocr.ErrUnavailable) {
			c.api.Log(ctx, plugin.LogLevelDebug, fmt.Sprintf("clipboard image text recognition skipped: id=%s err=%s", recordID, diagnostic.ErrorKind(err)))
			return
		}
		c.api.Log(ctx, plugin.LogLevelWarning, fmt.Sprintf("clipboard image text recognition failed: id=%s pathKind=%s err=%s", recordID, diagnostic.PathKind(imagePath), diagnostic.ErrorKind(err)))
		return
	}

	text := strings.TrimSpace(result.Text)
	if text == "" {
		c.api.Log(ctx, plugin.LogLevelDebug, fmt.Sprintf("clipboard image text recognition produced no text: id=%s engine=%s", recordID, result.Engine))
		return
	}

	// Feature addition: update only the OCR column after insert so clipboard
	// capture stays fast and image persistence succeeds even when system OCR
	// is slow, missing, or returns no text.
	if err := c.db.UpdateOCRText(ctx, recordID, &text); err != nil {
		c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to save clipboard image OCR text: id=%s err=%s", recordID, diagnostic.ErrorKind(err)))
		return
	}
	c.api.Log(ctx, plugin.LogLevelDebug, fmt.Sprintf("clipboard image text recognition saved: id=%s engine=%s", recordID, result.Engine))
}

// getTextHistoryDays returns the number of days to keep text history
func (c *ClipboardPlugin) getTextHistoryDays(ctx context.Context) int {
	textHistoryDaysStr := c.api.GetSetting(ctx, textHistoryDaysSettingKey)
	if textHistoryDaysStr == "" {
		return 90
	}

	if textHistoryDaysInt, err := strconv.Atoi(textHistoryDaysStr); err == nil {
		return textHistoryDaysInt
	}
	return 90
}

// getImageHistoryDays returns the number of days to keep image history
func (c *ClipboardPlugin) getImageHistoryDays(ctx context.Context) int {
	imageHistoryDaysStr := c.api.GetSetting(ctx, imageHistoryDaysSettingKey)
	if imageHistoryDaysStr == "" {
		return 3
	}

	if imageHistoryDaysInt, err := strconv.Atoi(imageHistoryDaysStr); err == nil {
		return imageHistoryDaysInt
	}
	return 3
}

// startCleanupRoutine starts a background routine to periodically clean up expired data
func (c *ClipboardPlugin) startCleanupRoutine(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	c.performCleanup(ctx)

	ticker := time.NewTicker(30 * time.Minute) // Run cleanup every 30 minutes
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.performCleanup(ctx)
		}
	}
}

// performCleanup removes expired history entries and orphaned cache files
func (c *ClipboardPlugin) performCleanup(ctx context.Context) {
	c.api.Log(ctx, plugin.LogLevelInfo, "starting clipboard cleanup routine")

	if c.db == nil {
		return
	}

	// Clean up expired database records
	textDays := c.getTextHistoryDays(ctx)
	imageDays := c.getImageHistoryDays(ctx)

	deletedCount, err := c.db.DeleteExpired(ctx, textDays, imageDays)
	if err != nil {
		c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to delete expired records: %s", diagnostic.ErrorKind(err)))
	} else if deletedCount > 0 {
		c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("deleted %d expired records", deletedCount))
	}

	// Clean up orphaned cache files
	c.cleanupOrphanedCacheFiles(ctx)

	// Clean up memory cache
	c.cleanupMemoryCache(ctx)

	// Log database statistics
	c.logDatabaseStats(ctx)

	c.api.Log(ctx, plugin.LogLevelInfo, "clipboard cleanup completed")
}

// cleanupOrphanedCacheFiles removes cache files that no longer have corresponding database records
func (c *ClipboardPlugin) cleanupOrphanedCacheFiles(ctx context.Context) {
	cacheDir := util.GetLocation().GetImageCacheDirectory()
	if !util.IsFileExists(cacheDir) {
		return
	}

	// Get all current record IDs from database
	recent, err := c.db.GetRecent(ctx, 10000, 0) // Get a large number to cover all records
	if err != nil {
		c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to get records for cleanup: %s", diagnostic.ErrorKind(err)))
		return
	}

	validIds := make(map[string]bool)
	for _, record := range recent {
		validIds[record.ID] = true
	}

	// Scan cache directory for clipboard files
	files, err := os.ReadDir(cacheDir)
	if err != nil {
		c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to read cache directory: %s", diagnostic.ErrorKind(err)))
		return
	}

	removedCount := 0
	for _, file := range files {
		name := file.Name()
		if !strings.HasPrefix(name, "clipboard_") {
			continue
		}

		ext := strings.ToLower(filepath.Ext(name))
		if ext != ".png" && ext != ".dib" {
			continue
		}

		baseName := strings.TrimSuffix(name, ext)
		parts := strings.Split(baseName, "_")
		if len(parts) < 2 {
			continue
		}

		id := parts[1]
		if !validIds[id] {
			filePath := path.Join(cacheDir, name)
			if removeErr := os.Remove(filePath); removeErr == nil {
				removedCount++
			}
		}
	}

	if removedCount > 0 {
		c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("removed %d orphaned cache files", removedCount))
	}
}

// cleanupMemoryCache removes cache entries for records that no longer exist
func (c *ClipboardPlugin) cleanupMemoryCache(ctx context.Context) {
	if c.imageCache.Len() == 0 {
		return
	}

	// Get current record IDs
	recent, err := c.db.GetRecent(ctx, 1000, 0)
	if err != nil {
		return
	}

	validIds := make(map[string]bool)
	for _, record := range recent {
		validIds[record.ID] = true
	}

	// Remove cache entries for non-existent records
	removedCount := 0
	for _, id := range c.imageCache.Keys() {
		if !validIds[id] {
			c.imageCache.Delete(id)
			removedCount++
		}
	}

	if removedCount > 0 {
		c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("cleaned up %d memory cache entries", removedCount))
	}
}

// logDatabaseStats logs current database statistics
func (c *ClipboardPlugin) logDatabaseStats(ctx context.Context) {
	if c.db == nil {
		return
	}

	stats, err := c.db.GetStats(ctx)
	if err != nil {
		c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to get database stats: %s", diagnostic.ErrorKind(err)))
		return
	}

	c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf(
		"clipboard database stats - total: %d, favorites: %d, text: %d, images: %d",
		stats["total"], stats["favorites"], stats["text"], stats["images"]))
}

// formatFileSize formats file size in bytes to human readable format
func (c *ClipboardPlugin) formatFileSize(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

// getFavoriteItems retrieves favorite items from settings
func (c *ClipboardPlugin) getFavoriteItems(ctx context.Context) ([]FavoriteClipboardItem, error) {
	favoritesJson := c.api.GetSetting(ctx, favoritesSettingKey)
	if favoritesJson == "" {
		return []FavoriteClipboardItem{}, nil
	}

	var favorites []FavoriteClipboardItem
	if err := json.Unmarshal([]byte(favoritesJson), &favorites); err != nil {
		c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to unmarshal favorites: %s", diagnostic.ErrorKind(err)))
		return []FavoriteClipboardItem{}, nil
	}
	stats, err := c.getFavoriteRankStats(ctx)
	if err != nil {
		c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to read favorite ranking: %s", diagnostic.ErrorKind(err)))
		return favorites, nil
	}
	for i := range favorites {
		if stat, ok := stats[favorites[i].ID]; ok {
			favorites[i].UseCount = stat.UseCount
			favorites[i].RankBonus = stat.RankBonus
			favorites[i].RankOrder = stat.RankOrder
		}
	}

	return favorites, nil
}

// getFavoriteRankStats loads the compact usage and manual-order data by favorite ID.
func (c *ClipboardPlugin) getFavoriteRankStats(ctx context.Context) (map[string]favoriteRankStat, error) {
	raw := c.api.GetSetting(ctx, favoriteRankStatsSettingKey)
	if raw == "" {
		return nil, nil
	}
	var stats map[string]favoriteRankStat
	if err := json.Unmarshal([]byte(raw), &stats); err != nil {
		return nil, err
	}
	return stats, nil
}

// saveFavoriteRankStats keeps frequent usage writes separate from large favorite content.
func (c *ClipboardPlugin) saveFavoriteRankStats(ctx context.Context, favorites []FavoriteClipboardItem) error {
	stats := make(map[string]favoriteRankStat, len(favorites))
	for _, item := range favorites {
		if item.UseCount != 0 || item.RankBonus != 0 || item.RankOrder != 0 {
			stats[item.ID] = favoriteRankStat{UseCount: item.UseCount, RankBonus: item.RankBonus, RankOrder: item.RankOrder}
		}
	}
	raw, err := json.Marshal(stats)
	if err != nil {
		return fmt.Errorf("failed to marshal favorite ranking: %w", err)
	}
	result := c.api.SetSetting(ctx, plugin.SetSettingOption{Key: favoriteRankStatsSettingKey, Value: string(raw)})
	if !result.Success {
		return fmt.Errorf("failed to save favorite ranking: %s", result.ErrMsg)
	}
	return nil
}

func (item FavoriteClipboardItem) rankScore() int64 {
	return item.UseCount + item.RankBonus
}

// sortFavoritesByRank keeps old favorites in timestamp order and manual ties in chosen order.
func sortFavoritesByRank(favorites []FavoriteClipboardItem) {
	sort.Slice(favorites, func(i, j int) bool {
		if favorites[i].rankScore() != favorites[j].rankScore() {
			return favorites[i].rankScore() > favorites[j].rankScore()
		}
		if favorites[i].RankOrder != favorites[j].RankOrder {
			return favorites[i].RankOrder > favorites[j].RankOrder
		}
		if favorites[i].Timestamp != favorites[j].Timestamp {
			return favorites[i].Timestamp > favorites[j].Timestamp
		}
		return favorites[i].ID < favorites[j].ID
	})
}

// favoriteDisplayScores reserves the lower score range for deterministic timestamp ties.
func favoriteDisplayScores(favorites []FavoriteClipboardItem) map[string]int64 {
	ordered := append([]FavoriteClipboardItem(nil), favorites...)
	sortFavoritesByRank(ordered)
	scores := make(map[string]int64, len(ordered))
	scale := int64(len(ordered) + 1)
	for i, item := range ordered {
		scores[item.ID] = item.rankScore()*scale + int64(len(ordered)-i)
	}
	return scores
}

// moveFavoriteOneStep promotes the lower item with a ten-use gap, preserving every other rank.
func moveFavoriteOneStep(favorites []FavoriteClipboardItem, id string, up bool) bool {
	sortFavoritesByRank(favorites)
	index := -1
	for i := range favorites {
		if favorites[i].ID == id {
			index = i
			break
		}
	}
	if index < 0 || (up && index == 0) || (!up && index == len(favorites)-1) {
		return false
	}

	above := index
	promoted := index + 1
	if up {
		above = index - 1
		promoted = index
	}
	favorites[promoted].RankBonus = favorites[above].rankScore() + favoriteMoveScoreGap - favorites[promoted].UseCount

	// Widen crowded scores above the swap so a single move never jumps two places.
	previousScore := favorites[promoted].rankScore()
	for i := above - 1; i >= 0; i-- {
		if favorites[i].rankScore() < previousScore+favoriteMoveScoreGap {
			favorites[i].RankBonus = previousScore + favoriteMoveScoreGap - favorites[i].UseCount
		}
		previousScore = favorites[i].rankScore()
	}
	favorites[above], favorites[promoted] = favorites[promoted], favorites[above]
	for i := range favorites {
		favorites[i].RankOrder = int64(len(favorites) - i)
	}
	return true
}

// moveFavoriteAndRefresh persists one rank change and immediately redraws the list.
func (c *ClipboardPlugin) moveFavoriteAndRefresh(ctx context.Context, id string, up bool) {
	c.favoritesMu.Lock()
	favorites, err := c.getFavoriteItems(ctx)
	if err == nil && moveFavoriteOneStep(favorites, id, up) {
		err = c.saveFavoriteRankStats(ctx, favorites)
	} else if err == nil {
		c.favoritesMu.Unlock()
		return
	}
	c.favoritesMu.Unlock()
	if err != nil {
		c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to move favorite: %s", diagnostic.ErrorKind(err)))
		return
	}
	// SelectedResultId follows the moved favorite. PreserveSelectedIndex would
	// stay on the old row, which is a different item after the swap.
	c.api.RefreshQuery(ctx, plugin.RefreshQueryParam{SelectedResultId: id})
}

// saveFavoriteItems saves favorite items to settings
func (c *ClipboardPlugin) saveFavoriteItems(ctx context.Context, favorites []FavoriteClipboardItem) error {
	favoritesJson, err := json.Marshal(favorites)
	if err != nil {
		return fmt.Errorf("failed to marshal favorites: %w", err)
	}

	result := c.api.SetSetting(ctx, plugin.SetSettingOption{Key: favoritesSettingKey, Value: string(favoritesJson)})
	if !result.Success {
		return fmt.Errorf("failed to save favorites: %s", result.ErrMsg)
	}
	return nil
}

// addToFavorites adds an item to favorites settings
func (c *ClipboardPlugin) addToFavorites(ctx context.Context, record ClipboardRecord) error {
	c.favoritesMu.Lock()
	defer c.favoritesMu.Unlock()
	favorites, err := c.getFavoriteItems(ctx)
	if err != nil {
		return err
	}

	// Check if already exists
	for _, fav := range favorites {
		if fav.ID == record.ID {
			return nil // Already exists
		}
	}

	// Convert ClipboardRecord to FavoriteClipboardItem
	favoriteItem := FavoriteClipboardItem{
		ID:        record.ID,
		Type:      record.Type,
		Content:   record.Content,
		FilePath:  record.FilePath,
		FilePaths: append([]string(nil), record.FilePaths...),
		ImageHash: record.ImageHash,
		IconData:  record.IconData,
		Width:     record.Width,
		Height:    record.Height,
		FileSize:  record.FileSize,
		Alias:     record.Alias,
		OCRText:   record.OCRText,
		Timestamp: record.Timestamp,
		CreatedAt: record.CreatedAt.Unix(),
	}

	favorites = append(favorites, favoriteItem)
	return c.saveFavoriteItems(ctx, favorites)
}

// removeFromFavorites removes an item from favorites settings
func (c *ClipboardPlugin) removeFromFavorites(ctx context.Context, id string) error {
	c.favoritesMu.Lock()
	defer c.favoritesMu.Unlock()
	favorites, err := c.getFavoriteItems(ctx)
	if err != nil {
		return err
	}

	// Find and remove the item
	for i, fav := range favorites {
		if fav.ID == id {
			favorites = append(favorites[:i], favorites[i+1:]...)
			break
		}
	}

	if err := c.saveFavoriteItems(ctx, favorites); err != nil {
		return err
	}
	if err := c.saveFavoriteRankStats(ctx, favorites); err != nil {
		c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to prune favorite ranking: %s", diagnostic.ErrorKind(err)))
	}
	return nil
}

// convertFavoriteToRecord converts FavoriteClipboardItem to ClipboardRecord
func (c *ClipboardPlugin) convertFavoriteToRecord(item FavoriteClipboardItem) ClipboardRecord {
	return ClipboardRecord{
		ID:         item.ID,
		Type:       item.Type,
		Content:    item.Content,
		FilePath:   item.FilePath,
		FilePaths:  append([]string(nil), item.FilePaths...),
		ImageHash:  item.ImageHash,
		IconData:   item.IconData,
		Width:      item.Width,
		Height:     item.Height,
		FileSize:   item.FileSize,
		Alias:      item.Alias,
		OCRText:    item.OCRText,
		Timestamp:  item.Timestamp,
		IsFavorite: true,
		CreatedAt:  time.Unix(item.CreatedAt, 0),
	}
}

// markAsFavorite moves an item from database to favorites settings
func (c *ClipboardPlugin) markAsFavorite(ctx context.Context, record ClipboardRecord) error {
	// Add to favorites settings
	if err := c.addToFavorites(ctx, record); err != nil {
		return fmt.Errorf("failed to add to favorites: %w", err)
	}

	// Remove from database if it exists there
	if err := c.db.Delete(ctx, record.ID); err != nil {
		c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("failed to remove from database (may not exist): %s", diagnostic.ErrorKind(err)))
	}

	return nil
}

// cancelFavorite moves an item from favorites settings to database
func (c *ClipboardPlugin) cancelFavorite(ctx context.Context, id string) error {
	// Get the favorite item first
	favorites, err := c.getFavoriteItems(ctx)
	if err != nil {
		return fmt.Errorf("failed to get favorites: %w", err)
	}

	var favoriteItem *FavoriteClipboardItem
	for _, fav := range favorites {
		if fav.ID == id {
			favoriteItem = &fav
			break
		}
	}

	if favoriteItem == nil {
		return fmt.Errorf("favorite item not found: %s", id)
	}

	// Convert to ClipboardRecord and add to database
	record := c.convertFavoriteToRecord(*favoriteItem)
	record.IsFavorite = false // Mark as non-favorite
	if err := c.db.Insert(ctx, record); err != nil {
		return fmt.Errorf("failed to insert to database: %w", err)
	}

	// Remove from favorites settings
	if err := c.removeFromFavorites(ctx, id); err != nil {
		return fmt.Errorf("failed to remove from favorites: %w", err)
	}

	return nil
}

func (c *ClipboardPlugin) updateFavoriteContent(ctx context.Context, id string, newContent string) error {
	c.favoritesMu.Lock()
	defer c.favoritesMu.Unlock()
	favorites, err := c.getFavoriteItems(ctx)
	if err != nil {
		return err
	}

	for i := range favorites {
		if favorites[i].ID == id {
			favorites[i].Content = newContent
			return c.saveFavoriteItems(ctx, favorites)
		}
	}

	return fmt.Errorf("favorite item not found: %s", id)
}

func (c *ClipboardPlugin) updateFavoriteAlias(ctx context.Context, id string, alias *string) error {
	c.favoritesMu.Lock()
	defer c.favoritesMu.Unlock()
	favorites, err := c.getFavoriteItems(ctx)
	if err != nil {
		return err
	}

	for i := range favorites {
		if favorites[i].ID == id {
			favorites[i].Alias = alias
			return c.saveFavoriteItems(ctx, favorites)
		}
	}

	return fmt.Errorf("favorite item not found: %s", id)
}

// updateRecordTimestamp updates the timestamp of a record in the appropriate storage
func (c *ClipboardPlugin) updateRecordTimestamp(ctx context.Context, record *ClipboardRecord, timestamp int64) {
	if record.IsFavorite {
		// Update in favorites settings
		c.favoritesMu.Lock()
		defer c.favoritesMu.Unlock()
		favorites, err := c.getFavoriteItems(ctx)
		if err != nil {
			c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to get favorites for timestamp update: %s", diagnostic.ErrorKind(err)))
			return
		}

		for i := range favorites {
			if favorites[i].ID == record.ID {
				favorites[i].Timestamp = timestamp
				if err := c.saveFavoriteItems(ctx, favorites); err != nil {
					c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to save favorites after timestamp update: %s", diagnostic.ErrorKind(err)))
				}
				return
			}
		}
	} else {
		// Update in database
		if err := c.db.UpdateTimestamp(ctx, record.ID, timestamp); err != nil {
			c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to update timestamp in database: %s", diagnostic.ErrorKind(err)))
		}
	}
}
