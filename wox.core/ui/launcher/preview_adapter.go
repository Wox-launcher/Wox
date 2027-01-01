package launcher

import (
	"context"
	"crypto/sha256"
	"fmt"
	"math"
	"net/url"
	"os"
	pathpkg "path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"wox/common"
	"wox/common/icons"
	"wox/i18n"
	"wox/plugin"
	woxcomponent "wox/ui/launcher/component"
	previewview "wox/ui/launcher/view/preview"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/ui/woxview"
	"wox/util"
	"wox/util/diagnostic"
	"wox/util/overlay"
	"wox/util/overlay/imageoverlay"
)

// buildPreview resolves controller-owned preview state into a pure preview view.
func (a *App) buildPreview(result queryResult, palette uiPalette, width, height, imageScale float32) woxwidget.Widget {
	return a.buildPreviewWithChatHeader(result, palette, width, height, imageScale, true, false, false)
}

// buildPreviewWithChatHeader lets preview-only windows host chat navigation in their platform title bar.
func (a *App) buildPreviewWithChatHeader(result queryResult, palette uiPalette, width, height, imageScale float32, showChatHeader, fullBleed, hidePreviewTags bool) woxwidget.Widget {
	preview := a.remotePreview.resolvePreview(result.Preview)
	if preview.PreviewType == "remote" {
		return previewview.PreviewLoading(width, height, palette.componentTheme().PreviewText)
	}
	if preview.PreviewType == "query_requirement_settings" {
		return a.buildRequirementPreview(result, preview, palette, width, height)
	}
	if preview.PreviewType == "trigger_keyword_conflict" {
		return a.buildTriggerConflictPreview(result, preview, palette, width, height, imageScale)
	}
	if preview.PreviewType == "media" {
		data, err := decodeMediaPreview(preview.PreviewData)
		if err != nil {
			return a.unavailablePreview(palette, width, height)
		}
		return a.buildMediaPreview(result, data, palette, width, height)
	}
	if preview.PreviewType == "chat" {
		return a.buildChatPreview(result, preview, palette, width, height, imageScale, showChatHeader)
	}
	scrollKey := result.QueryID + "\x00" + result.ID + "\x00" + preview.PreviewType
	if preview.PreviewType == "update" {
		data, err := decodeStructuredPreview[updatePreviewData](preview.PreviewData)
		if err != nil {
			return a.unavailablePreview(palette, width, height)
		}
		return a.buildUpdatePreview(scrollKey, data, palette, width, height, imageScale)
	}
	var tags []previewview.PreviewTag
	if !hidePreviewTags {
		tags = append(a.previews.previewTags(preview.PreviewTags), a.previews.previewTags(a.previews.previewBodyTags(preview))...)
	}
	action := a.previews.previewFooterAction(preview)
	theme := a.previewTheme(palette, preview.PreviewType)
	layout := previewview.ResolvePreviewLayout(width, height, len(tags) > 0 || action != nil, theme, fullBleed)
	body := a.buildPreviewBody(result, scrollKey, preview, palette, layout.BodyWidth, layout.BodyHeight, imageScale, fullBleed)
	return previewview.PreviewView(previewview.PreviewProps{
		Width: width, Height: height, Tags: tags, Action: action, Body: body, Theme: theme, Window: a.window, OnTagHover: a.previews.setPreviewTooltip, FullBleed: fullBleed,
	})
}

// unavailablePreview uses launcher density even for previews with platform-owned contents.
func (a *App) unavailablePreview(palette uiPalette, width, height float32) woxwidget.Widget {
	theme := palette.componentTheme()
	theme.Controls.DensityScale = a.appearance.densityMetrics.normalized().scale
	return previewview.PreviewError(a.language.translate("i18n:ui_preview_unavailable"), width, height, theme)
}

// previewTheme keeps the preview's tag strip and body on the same density.
func (a *App) previewTheme(palette uiPalette, kind plugin.WoxPreviewType) woxcomponent.Theme {
	theme := palette.componentTheme()
	switch kind {
	case plugin.WoxPreviewTypeFile, plugin.WoxPreviewTypeList, plugin.WoxPreviewTypeShell:
		theme.Controls.DensityScale = a.appearance.densityMetrics.normalized().scale
	}
	return theme
}

func (a *App) buildPreviewBody(result queryResult, scrollKey string, preview queryPreview, palette uiPalette, width, height, imageScale float32, fullBleed bool) woxwidget.Widget {
	content := func(value string, color woxui.Color) woxwidget.Widget {
		if strings.TrimSpace(value) == "" {
			value = a.language.translate("i18n:ui_preview_unavailable")
		}
		return a.previews.buildScrollablePreviewText(scrollKey, value, color, preview.ScrollPosition, width, height, palette.componentTheme())
	}
	theme := a.previewTheme(palette, preview.PreviewType)
	theme.Controls.DensityScale = a.appearance.densityMetrics.normalized().scale
	switch preview.PreviewType {
	case previewUnavailable:
		return previewview.PreviewError(a.language.translate("i18n:ui_preview_unavailable"), width, height, theme)
	case plugin.WoxPreviewTypeShell:
		return a.buildShellPreview(result, theme, width, height, imageScale, fullBleed)
	case "woxview":
		return a.buildWoxViewPreview(result, scrollKey, preview, palette, width, height, imageScale)
	case "text":
		return a.previews.buildTextPreview(scrollKey, preview.PreviewData, preview.ScrollPosition, palette, width, height)
	case "markdown":
		return a.previews.buildMarkdownPreview(scrollKey, preview.PreviewData, "", preview.ScrollPosition, palette, width, height, imageScale)
	case "image":
		source, ok := parsePreviewImage(preview.PreviewData)
		if !ok {
			return previewview.PreviewError(a.language.translate("i18n:ui_preview_image_load_failed"), width, height, theme)
		}
		overlay := source
		if candidate, valid := parsePreviewImage(preview.PreviewOverlayData); valid {
			overlay = candidate
		}
		return a.previews.buildPreviewImage(source, overlay, palette, width, height, imageScale)
	case "file":
		file := a.previews.displayFilePreview(preview)
		switch file.Kind {
		case filePreviewImage:
			return a.previews.buildPreviewImage(file.Image, file.Image, palette, width, height, imageScale)
		case filePreviewError:
			failure := previewview.PreviewFailureProps{Message: a.language.translate(file.Text), Width: width, Height: height, Theme: theme}
			if file.Path != "" {
				failure.RetryLabel = a.language.translate("i18n:ui_preview_retry")
				failure.OnRetry = func() { a.filePreview.retryFilePreview(file.Path) }
			}
			return previewview.PreviewFailure(failure)
		case filePreviewLoading:
			return previewview.PreviewLoading(width, height, palette.componentTheme().PreviewText)
		case filePreviewMarkdown:
			return a.previews.buildMarkdownPreview(scrollKey, a.previews.filePreviewDisplayText(file), filepath.Dir(preview.PreviewData), preview.ScrollPosition, palette, width, height, imageScale)
		case filePreviewCode:
			note := ""
			if file.Limited {
				note = a.language.translate("i18n:ui_file_preview_code_preview_limited")
			}
			offset := float32(0)
			if preview.ScrollPosition == "bottom" {
				offset = math.MaxFloat32
			}
			return previewview.CodePreview(previewview.CodePreviewProps{
				ID: scrollKey, Value: file.Text, Tokens: file.CodeTokens, Note: note,
				Width: width, Height: height, InitialOffset: offset, Window: a.window, Theme: palette.componentTheme(),
			})
		case filePreviewMedia:
			return a.buildFileMedia(file, palette, width, height, imageScale)
		case filePreviewNative:
			return a.buildNativeFilePreview(file.NativeFilePath, palette, width, height)
		case filePreviewLarge, filePreviewTooLarge, filePreviewOpenOnly, filePreviewSeparate:
			return a.previews.buildLargeFilePreview(file, palette, width, height, imageScale)
		case filePreviewFolder:
			return a.previews.buildFolderPreview(scrollKey, file, palette, width, height, imageScale)
		case filePreviewArchive:
			return a.previews.buildArchivePreview(scrollKey, file, palette, width, height, imageScale)
		default:
			// File contents are structured reader data, so keep them top-left aligned instead of using the centered quote treatment for standalone text previews.
			return content(a.previews.filePreviewDisplayText(file), previewColorWithOpacity(palette.previewText, 0.86))
		}
	case "list":
		data, err := decodePreviewList(preview.PreviewData)
		if err != nil {
			return previewview.PreviewError(a.language.translate("i18n:ui_preview_unavailable"), width, height, theme)
		}
		return a.previews.buildListPreview(scrollKey, data, palette, width, height, imageScale)
	case "plugin_detail":
		data, err := decodeStructuredPreview[pluginDetailPreviewData](preview.PreviewData)
		if err != nil {
			return previewview.PreviewError(a.language.translate("i18n:ui_preview_unavailable"), width, height, theme)
		}
		return a.buildPluginDetailPreview(data, palette, width, height, imageScale)
	case "ai_stream":
		data, err := decodeStructuredPreview[aiStreamPreviewData](preview.PreviewData)
		if err != nil {
			return previewview.PreviewError(a.language.translate("i18n:ui_preview_unavailable"), width, height, theme)
		}
		return content(formatAIStreamPreview(data), palette.previewText)
	case "url":
		return content("URL preview\n\n"+preview.PreviewData+"\n\nThe embedded browser surface will be attached through the platform preview host.", palette.previewText)
	case "webview":
		return a.webView.buildWebViewPreview(preview.PreviewData, palette, width, height, fullBleed)
	default:
		return content(preview.PreviewData, palette.previewText)
	}
}

// buildWoxViewPreview retains the selected document and updates its tree in place.
func (a *App) buildWoxViewPreview(result queryResult, key string, preview queryPreview, palette uiPalette, width, height, imageScale float32) woxwidget.Widget {
	data := preview.PreviewData
	if a.previews.woxView == nil || a.previews.woxViewKey != key || a.previews.woxViewID != preview.WoxViewID || a.previews.woxViewData != data {
		tree := preview.woxViewTree
		var err error
		if tree == nil {
			tree, err = woxview.Parse([]byte(data))
		}
		if err == nil && tree.HasHandlers() && preview.WoxViewID == "" {
			err = fmt.Errorf("interactive preview requires WoxViewID")
		}
		if err != nil {
			return a.unavailablePreview(palette, width, height)
		}
		if a.previews.woxView == nil || a.previews.woxViewKey != key || a.previews.woxViewID != preview.WoxViewID {
			a.previews.clearWoxViewPreview()
			a.previews.woxView = woxview.NewView()
			a.previews.woxViewReady = make(chan struct{})
			a.previews.woxViewResult = result
			a.startWoxViewPreviewEvents(result, preview.WoxViewID)
		}
		a.previews.woxView.SetTree(tree)
		a.previews.woxViewKey, a.previews.woxViewData, a.previews.woxViewID = key, data, preview.WoxViewID
	}
	if a.visible && !a.isDestroyed() && !a.previews.woxViewShown && preview.WoxViewID != "" {
		a.previews.woxViewShown = true
		a.previews.enqueueWoxViewLifecycle(result, preview.WoxViewID, plugin.WoxViewPreviewEventShow, a.previews.woxViewReady)
	}
	view, events := a.previews.woxView, a.previews.woxViewEvents
	return a.previews.woxView.Build(woxview.BuildProps{
		DisplayScale: imageScale,
		Width:        width, Height: height, Theme: palette.componentTheme().Controls, Window: a.window,
		IDPrefix: "preview/" + key, Translate: a.language.translate,
		OnNodeEvent: func(event woxview.Event) {
			if a.previews.woxView != view || !view.HasHandler(event.Handler) || events == nil {
				return
			}
			if !events.Push(event) {
				util.GetLogger().Warn(a.lifecycleCtx, "WoxView preview event queue full")
			}
		},
		OnOpenLink: func(target string) {
			if a.window != nil {
				if err := a.window.OpenExternalURL(target); err != nil {
					util.GetLogger().Error(a.lifecycleCtx, fmt.Sprintf("open WoxView preview link failed: %s", diagnostic.ErrorKind(err)))
				}
			}
		},
	})
}

// startWoxViewPreviewEvents serializes callbacks away from the UI thread and cancels them on replacement.
func (a *App) startWoxViewPreviewEvents(result queryResult, document string) {
	a.previews.woxViewEvents, a.previews.woxViewCancel = nil, nil
	if document == "" {
		return
	}
	service, ok := a.services.(interface {
		DispatchWoxViewPreviewEvent(context.Context, string, string, string, string, plugin.WoxViewPreviewEvent) error
	})
	if !ok {
		return
	}
	ctx, cancel := context.WithCancel(a.lifecycleCtx)
	// Each document owns its inbox, so replacement cannot merge with old changes.
	events := util.NewCoalescingQueue(128, woxview.Event.CoalescingKey)
	view := a.previews.woxView
	ready := a.previews.woxViewReady
	a.previews.woxViewEvents, a.previews.woxViewCancel = events, cancel
	util.Go(ctx, "WoxView preview events", func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-events.Ready():
				event, ok := events.Pop()
				if !ok {
					continue
				}
				select {
				case <-ready:
				case <-ctx.Done():
					return
				}
				if ctx.Err() != nil {
					return
				}
				valid := false
				if err := a.runOnUI("validate WoxView preview event", func() {
					valid = ctx.Err() == nil && a.previews.woxView == view && view.HasHandler(event.Handler)
				}); err != nil || !valid {
					continue
				}
				if err := service.DispatchWoxViewPreviewEvent(ctx, a.sessionID, result.QueryID, result.ID, document, plugin.WoxViewPreviewEvent{Handler: string(event.Handler), Args: event.Args, Key: event.Key}); err != nil && ctx.Err() == nil {
					util.GetLogger().Warn(ctx, "WoxView preview event delivery failed: "+err.Error())
				}
			}
		}
	})
}

// buildMarkdownPreview injects launcher-owned image and external-link actions into the shared native component.
func (a *previewController) buildMarkdownPreview(scrollKey, value, baseDirectory, scrollPosition string, palette uiPalette, width, height, imageScale float32) woxwidget.Widget {
	initialOffset := float32(0)
	if scrollPosition == "bottom" {
		initialOffset = float32(math.MaxFloat32)
	}
	markdown := a.markdownProps(scrollKey, value, baseDirectory, palette, max(float32(0), width-40), imageScale)
	theme := palette.componentTheme()
	theme.Controls = markdown.Theme
	return previewview.MarkdownPreviewView(previewview.MarkdownPreviewProps{
		ID: scrollKey, Document: markdown.Document, Width: width, Height: height, InitialOffset: initialOffset, Theme: theme, Window: a.window(),
		ImageScale: imageScale, ImageRevision: a.imageStore.imagesRevision.Load() + 1,
		ResolveImage: markdown.ResolveImage, ImageDownloading: markdown.ImageDownloading, DownloadingImageLabel: markdown.DownloadingImageLabel, EnlargeImageLabel: markdown.EnlargeImageLabel,
		ReleaseImage: markdown.ReleaseImage, OnOpenImage: markdown.OnOpenImage, OnOpenLink: markdown.OnOpenLink,
	})
}

// markdownProps centralizes the image and link actions shared by generic and structured Markdown previews.
func (a *previewController) markdownProps(id, value, baseDirectory string, palette uiPalette, width, imageScale float32) woxcomponent.MarkdownProps {
	return a.markdownPropsWithDocument(id, a.markdownDocument(value), baseDirectory, palette, width, imageScale)
}

// markdownPropsWithDocument shares actions without reparsing a chat's retained document.
func (a *previewController) markdownPropsWithDocument(id string, document woxcomponent.MarkdownDocument, baseDirectory string, palette uiPalette, width, imageScale float32) woxcomponent.MarkdownProps {
	resolveSource := func(source string) (woxImage, bool) {
		trimmed := strings.TrimSpace(source)
		if trimmed == "" {
			return woxImage{}, false
		}
		if parsed, err := url.Parse(trimmed); err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") {
			// Only local files supply a base directory. Selecting an untrusted
			// Markdown file must not automatically contact its image hosts.
			if baseDirectory != "" {
				return woxImage{}, false
			}
			return woxImage{ImageType: "url", ImageData: parsed.String()}, true
		}
		if strings.HasPrefix(strings.ToLower(trimmed), "file://") {
			if localPath, ok := markdownFileURLToPath(trimmed, runtime.GOOS == "windows"); ok {
				return woxImage{ImageType: "absolute", ImageData: localPath}, true
			}
			return woxImage{}, false
		}
		if filepath.IsAbs(trimmed) {
			return woxImage{ImageType: "absolute", ImageData: filepath.Clean(trimmed)}, true
		}
		if baseDirectory != "" {
			return woxImage{ImageType: "absolute", ImageData: filepath.Join(baseDirectory, trimmed)}, true
		}
		return woxImage{}, false
	}
	imageLoadError := func() string {
		if a.language != nil {
			if translated := a.language.translate("i18n:ui_preview_image_load_failed"); translated != "" {
				return translated
			}
		}
		return "Failed to load image"
	}
	imageCloudDownloadingLabel := "Downloading from Cloud Sync..."
	enlargeLabel := ""
	if a.language != nil {
		enlargeLabel = a.language.translate("i18n:ui_preview_image_enlarge")
		if translated := a.language.translate("i18n:ui_preview_image_cloud_downloading"); translated != "" {
			imageCloudDownloadingLabel = translated
		}
	}
	theme := palette.componentTheme().Controls
	if a.appearance != nil {
		theme.DensityScale = a.appearance.densityMetrics.normalized().scale
	}
	return woxcomponent.MarkdownProps{
		ID: id, Document: document, Width: width, Theme: theme, Window: a.window(),
		DownloadingImageLabel: imageCloudDownloadingLabel, EnlargeImageLabel: enlargeLabel,
		ResolveImage: func(source string) (*woxui.Image, string) {
			imageSource, ok := resolveSource(source)
			if !ok {
				return nil, imageLoadError()
			}
			size := markdownImageRequestSize(width, imageScale)
			image := a.imageForViewport(imageSource, size)
			if image != nil {
				return image, ""
			}
			if a.imageErrorFor(imageSource, size) != "" {
				return nil, imageLoadError()
			}
			return nil, ""
		},
		ImageDownloading: func(source string) bool {
			if a.imageDownloadingFor == nil {
				return false
			}
			imageSource, ok := resolveSource(source)
			if !ok {
				return false
			}
			return a.imageDownloadingFor(imageSource, markdownImageRequestSize(width, imageScale))
		},
		ReleaseImage: func(source string) {
			imageSource, ok := resolveSource(source)
			if !ok {
				return
			}
			a.releaseViewportImage(imageSource, markdownImageRequestSize(width, imageScale))
		},
		OnOpenImage: func(source string) {
			if imageSource, ok := resolveSource(source); ok {
				a.openPreviewImageOverlay(imageSource)
			}
		},
		OnOpenLink: func(target string) {
			if err := a.window().OpenExternalURL(target); err != nil {
				util.GetLogger().Warn(a.lifecycleCtx, "open Markdown preview link failed: "+diagnostic.ErrorKind(err))
			}
		},
	}
}

// markdownFileURLToPath converts a local file:// Markdown image URL into a filesystem path.
// Non-localhost hosts are rejected to avoid unintended UNC/SMB requests on Windows.
func markdownFileURLToPath(raw string, isWindows bool) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(strings.ToLower(trimmed), "file://") {
		return "", false
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || !strings.EqualFold(parsed.Scheme, "file") {
		return "", false
	}
	if parsed.Host != "" && !strings.EqualFold(parsed.Host, "localhost") {
		return "", false
	}
	p := parsed.Path
	if p == "" {
		return "", false
	}
	if isWindows {
		if len(p) >= 3 && p[0] == '/' && ((p[1] >= 'a' && p[1] <= 'z') || (p[1] >= 'A' && p[1] <= 'Z')) && p[2] == ':' {
			p = p[1:]
		}
		cleaned := pathpkg.Clean(strings.ReplaceAll(p, "\\", "/"))
		if len(cleaned) == 2 && cleaned[1] == ':' {
			cleaned += "/"
		}
		return strings.ReplaceAll(cleaned, "/", "\\"), true
	}
	return pathpkg.Clean(p), true
}

// markdownImageRequestSize is the physical raster size for one Markdown picture.
func markdownImageRequestSize(width, imageScale float32) int {
	return min(2048, max(256, physicalImageSize(int(math.Ceil(float64(width))), imageScale)))
}

// markdownDocument bounds AST reuse so repeated frames do not reparse unchanged streaming content.
func (a *previewController) markdownDocument(value string) woxcomponent.MarkdownDocument {
	hash := sha256.Sum256([]byte(value))
	key := fmt.Sprintf("%x", hash)
	if document, ok := a.mdDocs[key]; ok {
		return document
	}
	document := woxcomponent.ParseMarkdown(value)
	if len(a.mdDocs) >= 64 {
		a.mdDocs = map[string]woxcomponent.MarkdownDocument{}
	}
	a.mdDocs[key] = document
	return document
}

// filePreviewDisplayText appends the Flutter-era limited-preview note after a bounded read.
func (a *previewController) filePreviewDisplayText(file filePreviewContent) string {
	text := file.Text
	if !file.Limited {
		return text
	}
	note := a.language.translate("i18n:ui_file_preview_code_preview_limited")
	if strings.TrimSpace(text) == "" {
		return note
	}
	return text + "\n\n" + note
}

// displayFilePreview applies per-result visibility and renderer failures without changing the cached inspection.
func (a *previewController) displayFilePreview(preview queryPreview) filePreviewContent {
	file := a.filePreview.filePreviewFor(preview.PreviewData)
	switch file.Kind {
	case filePreviewFolder:
		if preview.showHiddenFiles && file.Folder.WithHidden != nil {
			file.Folder = *file.Folder.WithHidden
		}
	case filePreviewMedia:
		if session := a.filePreview.media; session != nil && session.path == file.Path && session.failed {
			file.Kind = filePreviewOpenOnly
			file.Text = a.language.translate("i18n:ui_file_preview_unavailable")
		}
	case filePreviewNative:
		native := a.nativeFile
		active := native.nativeFilePreviewPath == file.Path
		if active && native.nativeFilePreviewError != "" {
			file.Kind = filePreviewOpenOnly
		} else if !active && !file.NativeFileAutoLoad && native.nativeFilePreviewPendingPath != file.Path && native.nativeFilePreviewManualPath != file.Path {
			file.Kind = filePreviewLarge
		}
	}
	return file
}

// buildLargeFilePreview resolves the system artwork at backing resolution while
// leaving the layout in logical units, even after moving between displays.
func (a *previewController) buildLargeFilePreview(file filePreviewContent, palette uiPalette, width, height, imageScale float32) woxwidget.Widget {
	theme := palette.componentTheme()
	theme.Controls.DensityScale = a.appearance.densityMetrics.normalized().scale
	tr := a.language.translate
	size := physicalImageSize(int(theme.Controls.Scaled(previewview.LargeFileIconSize)), imageScale)
	icon := a.imageForSize(fromCoreImage(common.NewWoxImageFileIcon(file.Path)), size)
	if icon == nil {
		icon = a.imageForSize(fromCoreImage(icons.Get(icons.ResultFile)), size)
	}
	props := previewview.LargeFilePreviewProps{
		Width: width, Height: height, Theme: theme, Icon: icon, Path: file.Path, Title: filepath.Base(file.Path),
		Summary: file.TypeLabel + " · " + formatFileSize(file.Size), OnHover: a.setPreviewTooltip,
	}
	switch file.Kind {
	case filePreviewLarge:
		props.Action = tr("i18n:ui_file_preview_load_full_preview")
		props.Hotkey = primaryHotkey("l")
		props.OnLoad = func() {
			if a.filePreview.isSelected(file.Path) {
				a.filePreview.requestManualFilePreview(file.Path)
			}
		}
	case filePreviewTooLarge, filePreviewOpenOnly, filePreviewSeparate:
		if file.Kind == filePreviewSeparate {
			props.PreviewAction = tr("i18n:ui_file_preview_window")
			props.PreviewHotkey = filePreviewWindowHotkey()
			props.OnPreview = func() { a.filePreview.openWindow(file.Path) }
		}
		props.Message = file.Text
		if file.Kind == filePreviewTooLarge {
			props.Message = tr("i18n:ui_file_preview_size_limit")
		}
		props.Action = tr("i18n:ui_file_preview_open_file")
		props.OnLoad = func() { a.filePreview.openSelectedFile(file.Path) }
	}
	if !file.Modified.IsZero() {
		date := file.Modified.Format("2006-01-02 15:04")
		if a.language.activeCode() == string(i18n.LangCodeEnUs) {
			date = file.Modified.Format("Jan 2, 2006, 15:04")
		}
		age := a.fileModifiedTag(file.Modified, time.Now())
		props.Modified = previewview.PreviewTag{Label: age.Label, Tooltip: age.Tooltip}
		props.Properties = append(props.Properties, previewview.LargeFilePreviewProperty{ID: "modified", Label: tr("i18n:ui_file_preview_property_modified"), Value: date})
	}
	if location := filepath.Dir(file.Path); location != "." {
		props.Properties = append(props.Properties, previewview.LargeFilePreviewProperty{ID: "location", Label: tr("i18n:ui_file_preview_property_location"), Value: previewLocation(location), Tooltip: location})
	}
	return previewview.LargeFilePreviewView(props)
}

// previewLocation shortens a whole home directory prefix while retaining the original path for hover.
func previewLocation(location string) string {
	if runtime.GOOS != "windows" {
		if home, err := os.UserHomeDir(); err == nil && (location == home || strings.HasPrefix(location, home+"/")) {
			return "~" + strings.TrimPrefix(location, home)
		}
	}
	return location
}

// buildFolderPreview uses the list's fixed-height path so each frame only
// formats sizes, joins paths and resolves artwork for the visible rows.
func (a *previewController) buildFolderPreview(scrollKey string, file filePreviewContent, palette uiPalette, width, height, imageScale float32) woxwidget.Widget {
	props, size := a.listPreviewProps(scrollKey+"\x00"+file.Path, palette, width, height, imageScale)
	props.Empty = a.language.translate("i18n:ui_file_preview_folder_empty")
	props.EmptyIcon = icons.ControlFolderOpen
	entries, root := file.Folder.Entries, file.Path
	props.Count = len(entries)
	props.ItemAt = func(index int) previewview.PreviewListItem {
		entry := entries[index]
		path := filepath.Join(root, entry.Name)
		row := previewview.PreviewListItem{Title: entry.Name, FilePath: path}
		if entry.HasSize {
			row.Tail = formatFileSize(entry.Size)
		}
		row.Icon = a.listPreviewIcon(fromCoreImage(icons.ForPath(path, entry.IsDir)), size)
		return row
	}
	return previewview.PreviewList(props)
}

// buildArchivePreview reuses PreviewList with catalog icons so virtual archive
// paths never trigger OS fileicon extraction against non-existent disk paths.
func (a *previewController) buildArchivePreview(scrollKey string, file filePreviewContent, palette uiPalette, width, height, imageScale float32) woxwidget.Widget {
	props, size := a.listPreviewProps(scrollKey+"\x00"+file.Path, palette, width, height, imageScale)
	props.Empty = a.language.translate("i18n:ui_file_preview_archive_empty")
	props.EmptyIcon = icons.SymbolArchive
	entries := file.Archive.Entries
	props.Count = len(entries)
	folderIcon := fromCoreImage(icons.Get(icons.ResultFolder))
	fileIcon := fromCoreImage(icons.Get(icons.ResultFile))
	props.ItemAt = func(index int) previewview.PreviewListItem {
		entry := entries[index]
		row := previewview.PreviewListItem{Title: entry.Path, FilePath: entry.Path}
		if entry.HasSize {
			row.Tail = formatFileSize(entry.Size)
		}
		if entry.IsDir {
			row.Icon = a.listPreviewIcon(folderIcon, size)
		} else {
			row.Icon = a.listPreviewIcon(fileIcon, size)
		}
		return row
	}
	return previewview.PreviewList(props)
}

// archivePreviewTags reports exact folder/file counts when the full index was
// read, or a bounded item count when a streaming scan stopped early.
func (a *previewController) archivePreviewTags(archive archivePreviewContent) []previewTag {
	if archive.PartialScan {
		return []previewTag{{Label: strings.ReplaceAll(a.language.translate("i18n:ui_file_preview_folder_items_count_limited"), "{count}", strconv.Itoa(archive.FolderCount+archive.FileCount))}}
	}
	return []previewTag{
		{Label: strings.ReplaceAll(a.language.translate("i18n:ui_file_preview_folder_folders_count"), "{count}", strconv.Itoa(archive.FolderCount))},
		{Label: strings.ReplaceAll(a.language.translate("i18n:ui_file_preview_folder_files_count"), "{count}", strconv.Itoa(archive.FileCount))},
	}
}

// folderPreviewTags counts only children shown by the current visibility policy.
func (a *previewController) folderPreviewTags(folder folderPreviewContent) []previewTag {
	return []previewTag{
		{Label: strings.ReplaceAll(a.language.translate("i18n:ui_file_preview_folder_folders_count"), "{count}", strconv.Itoa(folder.FolderCount))},
		{Label: strings.ReplaceAll(a.language.translate("i18n:ui_file_preview_folder_files_count"), "{count}", strconv.Itoa(folder.FileCount))},
	}
}

// filePreviewPathTag builds the trailing compact path tag with a full-path tooltip for file and folder previews.
func filePreviewPathTag(previewData string, file filePreviewContent) (previewTag, bool) {
	path := strings.TrimSpace(file.Path)
	if path == "" {
		path = strings.TrimSpace(previewData)
	}
	if path == "" {
		return previewTag{}, false
	}
	return previewTag{Label: path, Tooltip: path, MiddleEllipsis: true}, true
}

// previewFooterAction exposes the on-demand native preview shortcut alongside built-in OOXML previews.
func (a *previewController) previewFooterAction(preview queryPreview) *previewview.PreviewAction {
	if preview.PreviewType != "file" {
		return nil
	}
	hotkey := filePreviewWindowHotkey()
	if hotkey == "" {
		return nil
	}
	file := a.displayFilePreview(preview)
	if file.Kind != filePreviewMarkdown || !file.supportsNativePreviewWindow() {
		return nil
	}
	return &previewview.PreviewAction{
		ID:     "file-preview-window",
		Label:  a.language.translate("i18n:ui_file_preview_full_preview"),
		Hotkey: hotkey,
		OnTap:  func() { a.filePreview.openWindow(file.Path) },
	}
}

// previewBodyTags resolves metadata before the body is built at its final tagged height.
func (a *previewController) previewBodyTags(preview queryPreview) []previewTag {
	switch preview.PreviewType {
	case "file":
		file := a.displayFilePreview(preview)
		var tags []previewTag
		switch file.Kind {
		case filePreviewLarge, filePreviewTooLarge, filePreviewOpenOnly, filePreviewSeparate:
			// The details view already shows the type, size and full path on hover.
			return nil
		case filePreviewFolder:
			tags = a.folderPreviewTags(file.Folder)
		default:
			// Cached tags start with type and size. Keep the age ahead of encoding and archive details.
			if len(file.Tags) >= 2 && !file.Modified.IsZero() {
				tags = append(tags, file.Tags[:2]...)
				tags = append(tags, a.fileModifiedTag(file.Modified, time.Now()))
				tags = append(tags, file.Tags[2:]...)
			} else {
				tags = append(tags, file.Tags...)
			}
			if file.Kind == filePreviewArchive {
				tags = append(tags, a.archivePreviewTags(file.Archive)...)
			}
		}
		if pathTag, ok := filePreviewPathTag(preview.PreviewData, file); ok {
			tags = append(tags, pathTag)
		}
		return tags
	case "ai_stream":
		data, err := decodeStructuredPreview[aiStreamPreviewData](preview.PreviewData)
		if err == nil {
			return previewTagsForValues(data.StatusLabel)
		}
	}
	return nil
}

func (a *previewController) buildScrollablePreviewText(scrollKey, value string, color woxui.Color, scrollPosition string, width, height float32, theme woxcomponent.Theme) woxwidget.Widget {
	return buildScrollablePreviewTextWithDensity(a.window(), scrollKey, value, color, scrollPosition, width, height, theme, a.appearance.densityMetrics)
}

// buildScrollablePreviewTextWithDensity takes typography input explicitly for deferred builders.
func buildScrollablePreviewTextWithDensity(window *woxui.Window, scrollKey, value string, color woxui.Color, scrollPosition string, width, height float32, theme woxcomponent.Theme, density launcherDensityMetrics) woxwidget.Widget {
	fontSize := density.scaled(woxcomponent.PreviewBodyFontSize)
	lineHeight := density.scaled(22)
	initialOffset := float32(0)
	if scrollPosition == "bottom" {
		initialOffset = float32(math.MaxFloat32)
	}
	return previewview.ScrollablePreviewText(previewview.ScrollablePreviewTextProps{
		ID: scrollKey, Value: value, Color: color, Width: width, Height: height, FontSize: fontSize, LineHeight: lineHeight, InitialOffset: initialOffset,
		Window: window, Theme: theme,
	})
}

func (a *previewController) buildTextPreview(scrollKey, value, scrollPosition string, palette uiPalette, width, height float32) woxwidget.Widget {
	if strings.TrimSpace(value) == "" {
		value = a.language.translate("i18n:ui_preview_unavailable")
	}
	return buildTextPreviewWithDensity(a.window(), scrollKey, value, scrollPosition, palette, width, height, a.appearance.densityMetrics)
}

// buildTextPreviewWithDensity takes typography input explicitly for deferred builders.
func buildTextPreviewWithDensity(window *woxui.Window, scrollKey, value, scrollPosition string, palette uiPalette, width, height float32, density launcherDensityMetrics) woxwidget.Widget {
	fontSize := density.scaled(woxcomponent.PreviewQuoteFontSize)
	lineHeight := density.scaled(25)
	style := woxui.TextStyle{Size: fontSize}
	theme := palette.componentTheme()
	if !previewview.TextPreviewFits(value, window, style, width, height, lineHeight) {
		return buildScrollablePreviewTextWithDensity(window, scrollKey, value, previewColorWithOpacity(palette.previewText, 0.86), scrollPosition, width, height, theme, density)
	}
	return previewview.TextPreview(previewview.TextPreviewProps{
		ID: scrollKey, Value: value, Width: width, Height: height, FontSize: fontSize, LineHeight: lineHeight, Theme: theme, Window: window,
	})
}

func (a *previewController) previewTextLayout(window *woxui.Window, scrollKey, value string, style woxui.TextStyle, width, lineHeight float32) woxwidget.TextBlockLayout {
	// Cache by semantic source, so changing reasoning replaces its previous version.
	const maxSourceBytes = 2 << 20
	cached := a.previewLayouts[scrollKey]
	if cached == nil || cached.value != value {
		retained := len(value)
		for id, entry := range a.previewLayouts {
			if id != scrollKey {
				retained += len(entry.value)
			}
		}
		if retained > maxSourceBytes || (cached == nil && len(a.previewLayouts) >= 128) {
			clear(a.previewLayouts)
		}
	}
	if cached == nil {
		cached = &textLayoutCache{}
	}
	if len(value) <= maxSourceBytes {
		a.previewLayouts[scrollKey] = cached
	}
	font := a.fontFamily()
	return cached.measure(value, textLayoutKey{session: scrollKey, font: font, window: window, width: width, lineHeight: lineHeight, style: style})
}

// releasePinnedPreviewImage drops the full-bleed preview pin when another preview is shown.
func (a *previewController) releasePinnedPreviewImage() {
	if a.pinnedPreview.size == 0 {
		return
	}
	a.imageStore.releaseViewportImageKey(a.pinnedPreview.key)
	a.pinnedPreview = viewportPreviewPin{}
}

func (a *previewController) buildPreviewImage(source, overlay woxImage, palette uiPalette, width, height, imageScale float32) woxwidget.Widget {
	size := previewImageRequestSize(width, height, imageScale)
	key, _, _ := imageAppearanceCacheKey(source, nil, size, size, a.appearance.palette.isDark(), nil)
	if a.pinnedPreview.key != key {
		a.releasePinnedPreviewImage()
	}
	a.pinnedPreview = viewportPreviewPin{source: source, size: size, key: key}
	image := a.imageForViewport(source, size)
	theme := palette.componentTheme()
	theme.Controls.DensityScale = a.appearance.densityMetrics.normalized().scale
	loadingLabel := ""
	if image == nil {
		if a.imageErrorFor(source, size) != "" {
			return previewview.PreviewFailure(previewview.PreviewFailureProps{
				Message: a.language.translate("i18n:ui_preview_image_load_failed"), Width: width, Height: height, Theme: theme,
				RetryLabel: a.language.translate("i18n:ui_preview_retry"),
				OnRetry: func() {
					if a.pinnedPreview.key == key {
						a.imageStore.retryPreviewImage(key)
					}
				},
			})
		}
		if a.imageDownloadingFor != nil && a.imageDownloadingFor(source, size) {
			loadingLabel = "Downloading from Cloud Sync..."
			if a.language != nil {
				if translated := a.language.translate("i18n:ui_preview_image_cloud_downloading"); translated != "" {
					loadingLabel = translated
				}
			}
		}
	}
	var onTap func()
	enlargeLabel := ""
	if previewImageOverlayAllowed(a.show()) {
		if a.language != nil {
			enlargeLabel = a.language.translate("i18n:ui_preview_image_enlarge")
		}
		onTap = func() { a.openPreviewImageOverlay(overlay) }
	}
	return previewview.PreviewImage(previewview.PreviewImageProps{
		ID: imageKey(source), Width: width, Height: height, Image: image, LoadingColor: theme.PreviewText, LoadingLabel: loadingLabel, OnTap: onTap,
		Theme: theme.Controls, EnlargeLabel: enlargeLabel,
	})
}

// previewImageOverlayAllowed keeps sticker overlays for sidebar and split image
// previews. Full preview-only windows already show the image at window size, so
// another tap should not open a second overlay.
func previewImageOverlayAllowed(show showAppParams) bool {
	return !(show.ShowPreviewTitleBar && show.HideQueryBox && show.HideToolbar)
}

func (a *previewController) openPreviewImageOverlay(image woxImage) {
	util.Go(a.lifecycleCtx, "open preview image overlay", func() {
		ctx, cancel := context.WithTimeout(a.lifecycleCtx, 10*time.Second)
		defer cancel()
		// Keep full-size previews in the process that owns the originating window.
		err := imageoverlay.Show(util.WithSessionContext(ctx, a.sessionID), imageoverlay.Options{
			Image:       common.WoxImage{ImageType: image.ImageType, ImageData: image.ImageData},
			FitToScreen: true, Topmost: true, Movable: true, CloseOnEscape: true, Anchor: overlay.AnchorCenter,
			ResolveURL: func(ctx context.Context, source common.WoxImage) (common.WoxImage, error) {
				return a.services.ResolveImage(ctx, a.sessionID, source, 0)
			},
		})
		if err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "open preview image overlay failed: "+diagnostic.ErrorKind(err))
		}
	})
}

// listPreviewProps shares logical density and backing image resolution between list previews.
func (a *previewController) listPreviewProps(scrollKey string, palette uiPalette, width, height, imageScale float32) (previewview.PreviewListProps, int) {
	theme := palette.componentTheme()
	theme.Controls.DensityScale = a.appearance.densityMetrics.normalized().scale
	size := physicalImageSize(int(theme.Controls.Scaled(previewview.PreviewListIconSize)), imageScale)
	return previewview.PreviewListProps{
		ID: scrollKey, Width: width, Height: height, Theme: theme, OnTooltip: a.setPreviewTooltip,
	}, size
}

// buildListPreview preserves plugin status rows and shared file locations.
func (a *previewController) buildListPreview(scrollKey string, data previewListData, palette uiPalette, width, height, imageScale float32) woxwidget.Widget {
	props, size := a.listPreviewProps(scrollKey, palette, width, height, imageScale)
	props.Items = a.listPreviewItems(data, size)
	if len(props.Items) == 0 {
		props.Empty = a.language.translate("i18n:ui_no_data")
	}
	return previewview.PreviewList(props)
}

// listPreviewIcon keeps native extraction lazy and uses the catalog while it loads.
func (a *previewController) listPreviewIcon(source woxImage, size int) func() *woxui.Image {
	return func() *woxui.Image {
		icon := a.imageForSize(source, size)
		if icon == nil && source.ImageType == common.WoxImageTypeFileIcon {
			return a.imageForSize(fromCoreImage(icons.Get(icons.ResultFile)), size)
		}
		return icon
	}
}

// listPreviewItems groups only file identities. Repeated plugin status messages
// and custom labels using a file icon must remain attached to their own rows.
func (a *previewController) listPreviewItems(data previewListData, size int) []previewview.PreviewListItem {
	items := make([]previewview.PreviewListItem, 0, len(data.Items)+1)
	sharedDirectory := len(data.Items) > 1
	for _, item := range data.Items {
		row := previewview.PreviewListItem{Title: item.Title, Subtitle: item.Subtitle}
		if len(item.Tails) > 0 {
			row.Tail = item.Tails[0].Text
		}
		if item.Icon != nil && item.Icon.ImageType != "" {
			source := *item.Icon
			row.Loading = isLoadingIcon(source)
			if source.ImageType == common.WoxImageTypeFileIcon && filepath.Base(source.ImageData) == item.Title && filepath.Dir(source.ImageData) == item.Subtitle {
				row.FilePath = source.ImageData
				row.Subtitle = previewLocation(item.Subtitle)
			}
			if !row.Loading {
				row.Icon = a.listPreviewIcon(source, size)
			}
		}
		sharedDirectory = sharedDirectory && row.FilePath != "" && item.Subtitle == data.Items[0].Subtitle
		items = append(items, row)
	}
	if sharedDirectory {
		directory := data.Items[0].Subtitle
		header := previewview.PreviewListItem{
			Heading: true, Title: items[0].Subtitle, FilePath: directory,
			Icon: func() *woxui.Image { return a.imageForSize(fromCoreImage(icons.Get(icons.ControlFolderOpen)), size) },
		}
		for i := range items {
			items[i].Subtitle = ""
		}
		items = append([]previewview.PreviewListItem{header}, items...)
	}
	return items
}

func (a *previewController) previewTags(tags []previewTag) []previewview.PreviewTag {
	return previewTagsWith(tags, a.language.translate)
}

// previewTagsWith resolves tags through an explicit translator.
func previewTagsWith(tags []previewTag, translate func(string) string) []previewview.PreviewTag {
	resolved := make([]previewview.PreviewTag, 0, len(tags))
	for _, tag := range tags {
		label := strings.TrimSpace(translate(tag.Label))
		tooltip := strings.TrimSpace(translate(tag.Tooltip))
		if label == "" {
			label = tooltip
		}
		if label != "" {
			resolved = append(resolved, previewview.PreviewTag{Label: label, Tooltip: tooltip, MiddleEllipsis: tag.MiddleEllipsis})
		}
	}
	return resolved
}

// setPreviewTooltip anchors preview and chat chrome help to the window that owns the hover.
func (a *previewController) setPreviewTooltip(inside bool, text string, anchor woxui.Rect) {
	a.tooltips.setNativeHoverTooltip(&a.previewTooltipRevision, "go-ui-preview-tag", "update preview tag tooltip", inside, text, anchor, "top", a.previewTooltipWindow)
}

// previewTooltipWindow keeps dedicated-chat hover anchors on that window instead of the hidden launcher.
func (a *previewController) previewTooltipWindow() *woxui.Window {
	if window := a.chatWindow.chatNativeWindow(); window != nil && (a.chatWindow.chatWindowFocused || !a.visible()) {
		return window
	}
	return a.window()
}

func previewColorWithOpacity(color woxui.Color, opacity float32) woxui.Color {
	opacity = min(max(float32(0), opacity), float32(1))
	color.A = uint8(opacity*255 + 0.5)
	return color
}
