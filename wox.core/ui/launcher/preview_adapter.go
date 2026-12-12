package launcher

import (
	"context"
	"crypto/sha256"
	"fmt"
	"math"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"wox/common"
	"wox/common/icons"
	"wox/plugin"
	woxcomponent "wox/ui/launcher/component"
	previewview "wox/ui/launcher/view/preview"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/ui/woxview"
	"wox/util"
	"wox/util/diagnostic"
)

// buildPreview resolves controller-owned preview state into a pure preview view.
func (a *App) buildPreview(result queryResult, palette uiPalette, width, height, imageScale float32) woxwidget.Widget {
	return a.buildPreviewWithChatHeader(result, palette, width, height, imageScale, true, false)
}

// buildPreviewWithChatHeader lets preview-only windows host chat navigation in their platform title bar.
func (a *App) buildPreviewWithChatHeader(result queryResult, palette uiPalette, width, height, imageScale float32, showChatHeader, fullBleed bool) woxwidget.Widget {
	preview := a.remotePreview.resolvePreview(result.Preview)
	if preview.PreviewType == "remote" {
		return woxwidget.Container{Width: width, Height: height}
	}
	if preview.PreviewType == "query_requirement_settings" {
		return a.buildRequirementPreview(result, preview, palette, width, height)
	}
	if preview.PreviewType == "trigger_keyword_conflict" {
		return a.buildTriggerConflictPreview(result, preview, palette, width, height)
	}
	if preview.PreviewType == "media" {
		data, err := decodeMediaPreview(preview.PreviewData)
		if err != nil {
			return previewview.PreviewError(fmt.Sprintf("Invalid media preview: %v", err), width, height, palette.componentTheme())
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
			return previewview.PreviewError(fmt.Sprintf("Invalid update preview: %v", err), width, height, palette.componentTheme())
		}
		return a.buildUpdatePreview(scrollKey, data, palette, width, height, imageScale)
	}
	tags := append(a.previews.previewTags(preview.PreviewTags), a.previews.previewTags(a.previews.previewBodyTags(preview))...)
	if preview.PreviewType == "terminal" {
		return a.buildTerminalPreview(a.terminal.terminalPreviewSnapshotFor(preview), palette, width, height, imageScale, tags)
	}
	layout := previewview.ResolvePreviewLayout(width, height, len(tags) > 0, palette.componentTheme(), fullBleed)
	body := a.buildPreviewBody(result, scrollKey, preview, palette, layout.BodyWidth, layout.BodyHeight, imageScale, fullBleed)
	return previewview.PreviewView(previewview.PreviewProps{
		Width: width, Height: height, Tags: tags, Body: body, Theme: palette.componentTheme(), Window: a.window, OnTagHover: a.previews.setPreviewTooltip, FullBleed: fullBleed,
	})
}

func (a *App) buildPreviewBody(result queryResult, scrollKey string, preview queryPreview, palette uiPalette, width, height, imageScale float32, fullBleed bool) woxwidget.Widget {
	content := func(value string, color woxui.Color) woxwidget.Widget {
		if strings.TrimSpace(value) == "" {
			value = "No preview available"
		}
		return a.previews.buildScrollablePreviewText(scrollKey, value, color, preview.ScrollPosition, width, height, palette.componentTheme())
	}
	errorText := palette.componentTheme().ErrorText
	switch preview.PreviewType {
	case "woxview":
		return a.buildWoxViewPreview(result, scrollKey, preview, palette, width, height)
	case "text":
		return a.previews.buildTextPreview(scrollKey, preview.PreviewData, preview.ScrollPosition, palette, width, height)
	case "markdown":
		return a.previews.buildMarkdownPreview(scrollKey, preview.PreviewData, "", preview.ScrollPosition, palette, width, height, imageScale)
	case "image":
		source, ok := parsePreviewImage(preview.PreviewData)
		if !ok {
			return content("Invalid image preview data", errorText)
		}
		overlay := source
		if candidate, valid := parsePreviewImage(preview.PreviewOverlayData); valid {
			overlay = candidate
		}
		return a.previews.buildPreviewImage(source, overlay, palette, width, height)
	case "file":
		file := a.filePreview.filePreviewFor(preview.PreviewData)
		switch file.Kind {
		case "image":
			return a.previews.buildPreviewImage(file.Image, file.Image, palette, width, height)
		case "error":
			return content(file.Text, errorText)
		case "loading":
			return previewview.PreviewLoading(width, height, palette.componentTheme().PreviewText)
		case "markdown":
			return a.previews.buildMarkdownPreview(scrollKey, a.previews.filePreviewDisplayText(file), filepath.Dir(preview.PreviewData), preview.ScrollPosition, palette, width, height, imageScale)
		case "code":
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
		case "media":
			return a.buildFileMedia(file, palette, width, height, imageScale)
		case "native_file":
			return a.buildNativeFilePreview(file.NativeFilePath, file.NativeFileAutoLoad, palette, width, height)
		case "large", "too_large":
			return a.previews.buildLargeFilePreview(file, palette, width, height)
		case "folder":
			return a.previews.buildFolderPreview(file, palette, width, height, imageScale)
		default:
			// File contents are structured reader data, so keep them top-left aligned instead of using the centered quote treatment for standalone text previews.
			return content(a.previews.filePreviewDisplayText(file), previewColorWithOpacity(palette.previewText, 0.86))
		}
	case "list":
		data, err := decodePreviewList(preview.PreviewData)
		if err != nil {
			return content(fmt.Sprintf("Invalid list preview data: %v", err), errorText)
		}
		return a.previews.buildListPreview(data, palette, width, height)
	case "plugin_detail":
		data, err := decodeStructuredPreview[pluginDetailPreviewData](preview.PreviewData)
		if err != nil {
			return content(fmt.Sprintf("Invalid plugin detail preview: %v", err), errorText)
		}
		return a.buildPluginDetailPreview(data, palette, width, height)
	case "ai_stream":
		data, err := decodeStructuredPreview[aiStreamPreviewData](preview.PreviewData)
		if err != nil {
			return content(fmt.Sprintf("Invalid AI stream preview: %v", err), errorText)
		}
		return content(formatAIStreamPreview(data), palette.previewText)
	case "hotkey_overview":
		data, err := decodeStructuredPreview[hotkeyOverviewPreviewData](preview.PreviewData)
		if err != nil {
			data = hotkeyOverviewPreviewData{}
		}
		return a.buildHotkeyOverviewPreview(data, palette, width, height)
	case "url":
		return content("URL preview\n\n"+preview.PreviewData+"\n\nThe embedded browser surface will be attached through the platform preview host.", palette.previewText)
	case "webview":
		return a.webView.buildWebViewPreview(preview.PreviewData, palette, width, height, fullBleed)
	default:
		return content(preview.PreviewData, palette.previewText)
	}
}

// buildWoxViewPreview retains the selected document and updates its tree in place.
func (a *App) buildWoxViewPreview(result queryResult, key string, preview queryPreview, palette uiPalette, width, height float32) woxwidget.Widget {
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
			return previewview.PreviewError(fmt.Sprintf("Invalid WoxView preview: %v", err), width, height, palette.componentTheme())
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
		Width: width, Height: height, Theme: palette.componentTheme().Controls, Window: a.window,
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
	return previewview.MarkdownPreviewView(previewview.MarkdownPreviewProps{
		ID: scrollKey, Document: markdown.Document, Width: width, Height: height, InitialOffset: initialOffset, Theme: palette.componentTheme(), Window: a.window(),
		ResolveImage: markdown.ResolveImage, ReleaseImage: markdown.ReleaseImage, OnOpenImage: markdown.OnOpenImage, OnOpenLink: markdown.OnOpenLink,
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
		if strings.HasPrefix(trimmed, "file://") {
			parsed, err := url.Parse(trimmed)
			if err != nil {
				return woxImage{}, false
			}
			path, err := url.PathUnescape(parsed.Path)
			if err != nil || path == "" {
				return woxImage{}, false
			}
			return woxImage{ImageType: "absolute", ImageData: filepath.Clean(path)}, true
		}
		if filepath.IsAbs(trimmed) {
			return woxImage{ImageType: "absolute", ImageData: filepath.Clean(trimmed)}, true
		}
		if baseDirectory != "" {
			return woxImage{ImageType: "absolute", ImageData: filepath.Join(baseDirectory, trimmed)}, true
		}
		return woxImage{}, false
	}
	return woxcomponent.MarkdownProps{
		ID: id, Document: document, Width: width, Theme: palette.componentTheme().Controls, Window: a.window(),
		ResolveImage: func(source string) (*woxui.Image, string) {
			imageSource, ok := resolveSource(source)
			if !ok {
				return nil, "Unsupported Markdown image: " + source
			}
			size := markdownImageRequestSize(width, imageScale)
			return a.imageForViewport(imageSource, size), a.imageErrorFor(imageSource, size)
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

// buildLargeFilePreview restores Flutter's details-first gate for expensive file previews.
func (a *previewController) buildLargeFilePreview(file filePreviewContent, palette uiPalette, width, height float32) woxwidget.Widget {
	sizeLabel := formatFileSize(file.Size)
	title := a.language.translate("i18n:ui_file_preview_large_file_title")
	message := strings.ReplaceAll(a.language.translate("i18n:ui_file_preview_large_file_message"), "{size}", sizeLabel)
	action := a.language.translate("i18n:ui_file_preview_load_full_preview")
	if hotkey := strings.Join(formatHotkeyLabels(primaryHotkey("l")), "+"); hotkey != "" {
		action = fmt.Sprintf("%s (%s)", action, hotkey)
	}
	onLoad := func() { a.filePreview.requestManualFilePreview(file.Path) }
	if file.Kind == "too_large" {
		title = strings.ReplaceAll(a.language.translate("i18n:ui_file_preview_too_large"), "{size}", formatFileSizeMegabytes(file.Size))
		message = ""
		action = ""
		onLoad = nil
	}
	properties := []previewview.LargeFilePreviewProperty{
		{Label: a.language.translate("i18n:ui_file_preview_property_type"), Value: file.TypeLabel},
		{Label: a.language.translate("i18n:ui_file_preview_property_size"), Value: sizeLabel},
	}
	if !file.Modified.IsZero() {
		properties = append(properties, previewview.LargeFilePreviewProperty{Label: a.language.translate("i18n:ui_file_preview_property_modified"), Value: file.Modified.Format(time.DateTime)})
	}
	if location := filepath.Dir(file.Path); location != "" && location != "." {
		properties = append(properties, previewview.LargeFilePreviewProperty{Label: a.language.translate("i18n:ui_file_preview_property_location"), Value: location})
	}
	return previewview.LargeFilePreviewView(previewview.LargeFilePreviewProps{
		Width: width, Height: height, Theme: palette.componentTheme(), Title: title, Message: message, Properties: properties,
		Action: action, OnLoad: onLoad,
	})
}

// buildFolderPreview maps inspected directory metadata into the dedicated folder preview.
func (a *previewController) buildFolderPreview(file filePreviewContent, palette uiPalette, width, height, imageScale float32) woxwidget.Widget {
	folder := file.Folder
	entries := make([]previewview.FolderPreviewEntry, 0, len(folder.Entries))
	for _, entry := range folder.Entries {
		item := previewview.FolderPreviewEntry{Name: entry.Name, IsDir: entry.IsDir}
		if !entry.IsDir && entry.HasSize {
			item.Size = formatFileSize(entry.Size)
		}
		entries = append(entries, item)
	}
	more := ""
	if remaining := folderPreviewMoreCount(folder); remaining > 0 {
		more = strings.ReplaceAll(a.language.translate("i18n:ui_file_preview_folder_more_entries_not_shown"), "{count}", strconv.Itoa(remaining))
	}
	errorText := ""
	if folder.Error != "" {
		errorText = a.language.translate("i18n:ui_file_preview_folder_read_failed")
	}
	folderIcon := fromCoreImage(icons.Get(icons.PluginFolder))
	fileIcon := fromCoreImage(icons.Get(icons.PluginFile))
	return previewview.FolderPreviewView(previewview.FolderPreviewProps{
		Width: width, Height: height, Theme: palette.componentTheme(),
		Path:       folder.Path,
		FolderIcon: a.imageForSize(folderIcon, physicalImageSize(20, imageScale)),
		FileIcon:   a.imageForSize(fileIcon, physicalImageSize(20, imageScale)),
		Entries:    entries, More: more,
		Empty: a.language.translate("i18n:ui_file_preview_folder_empty"), Error: errorText,
	})
}

// folderPreviewTags shows separate shallow counts; incomplete scans remain lower bounds.
func (a *previewController) folderPreviewTags(folder folderPreviewContent) []previewTag {
	if folder.Error != "" {
		return nil
	}
	folders, files := strconv.Itoa(folder.FolderCount), strconv.Itoa(folder.FileCount)
	if !folder.CountedAll {
		folders += "+"
		files += "+"
	}
	return []previewTag{
		{Label: strings.ReplaceAll(a.language.translate("i18n:ui_file_preview_folder_folders_count"), "{count}", folders)},
		{Label: strings.ReplaceAll(a.language.translate("i18n:ui_file_preview_folder_files_count"), "{count}", files)},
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

// previewBodyTags resolves metadata before the body is built at its final tagged height.
func (a *previewController) previewBodyTags(preview queryPreview) []previewTag {
	switch preview.PreviewType {
	case "file":
		file := a.filePreview.filePreviewFor(preview.PreviewData)
		var tags []previewTag
		if file.Kind == "folder" {
			tags = a.folderPreviewTags(file.Folder)
		} else {
			tags = append([]previewTag(nil), file.Tags...)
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
	return a.buildScrollablePreviewTextWithDensity(scrollKey, value, color, scrollPosition, width, height, theme, a.appearance.densityMetrics)
}

// buildScrollablePreviewTextWithDensity takes typography input explicitly for deferred builders.
func (a *previewController) buildScrollablePreviewTextWithDensity(scrollKey, value string, color woxui.Color, scrollPosition string, width, height float32, theme woxcomponent.Theme, density launcherDensityMetrics) woxwidget.Widget {
	fontSize := density.scaled(woxcomponent.PreviewBodyFontSize)
	lineHeight := density.scaled(22)
	initialOffset := float32(0)
	if scrollPosition == "bottom" {
		initialOffset = float32(math.MaxFloat32)
	}
	return previewview.ScrollablePreviewText(previewview.ScrollablePreviewTextProps{
		ID: scrollKey, Value: value, Color: color, Width: width, Height: height, FontSize: fontSize, LineHeight: lineHeight, InitialOffset: initialOffset,
		Window: a.window(), Theme: theme,
	})
}

func (a *previewController) buildTextPreview(scrollKey, value, scrollPosition string, palette uiPalette, width, height float32) woxwidget.Widget {
	return a.buildTextPreviewWithDensity(scrollKey, value, scrollPosition, palette, width, height, a.appearance.densityMetrics)
}

// buildTextPreviewWithDensity takes typography input explicitly for deferred builders.
func (a *previewController) buildTextPreviewWithDensity(scrollKey, value, scrollPosition string, palette uiPalette, width, height float32, density launcherDensityMetrics) woxwidget.Widget {
	if strings.TrimSpace(value) == "" {
		value = "No preview available"
	}
	fontSize := density.scaled(woxcomponent.PreviewQuoteFontSize)
	lineHeight := density.scaled(25)
	style := woxui.TextStyle{Size: fontSize}
	theme := palette.componentTheme()
	if !previewview.TextPreviewFits(value, a.window(), style, width, height, lineHeight) {
		return a.buildScrollablePreviewTextWithDensity(scrollKey, value, previewColorWithOpacity(palette.previewText, 0.86), scrollPosition, width, height, theme, density)
	}
	return previewview.TextPreview(previewview.TextPreviewProps{
		ID: scrollKey, Value: value, Width: width, Height: height, FontSize: fontSize, LineHeight: lineHeight, Theme: theme, Window: a.window(),
	})
}

// buildResolvedTextPreview builds text, ai_stream and url previews only from already-resolved inputs
// so a Boundary rebuild never reads mutable launcher state beyond what its signature covers.
func (a *App) buildResolvedTextPreview(result queryResult, preview queryPreview, palette uiPalette, density launcherDensityMetrics, translations map[string]string, width, height float32, fullBleed bool) woxwidget.Widget {
	translate := func(value string) string { return translateFrom(translations, value) }
	scrollKey := result.QueryID + "\x00" + result.ID + "\x00" + preview.PreviewType
	tags := append(previewTagsWith(preview.PreviewTags, translate), previewTagsWith(a.previews.previewBodyTags(preview), translate)...)
	layout := previewview.ResolvePreviewLayout(width, height, len(tags) > 0, palette.componentTheme(), fullBleed)
	theme := palette.componentTheme()
	scrollable := func(value string, color woxui.Color) woxwidget.Widget {
		if strings.TrimSpace(value) == "" {
			value = "No preview available"
		}
		return a.previews.buildScrollablePreviewTextWithDensity(scrollKey, value, color, preview.ScrollPosition, layout.BodyWidth, layout.BodyHeight, theme, density)
	}
	var body woxwidget.Widget
	switch preview.PreviewType {
	case "text":
		body = a.previews.buildTextPreviewWithDensity(scrollKey, preview.PreviewData, preview.ScrollPosition, palette, layout.BodyWidth, layout.BodyHeight, density)
	case "ai_stream":
		data, err := decodeStructuredPreview[aiStreamPreviewData](preview.PreviewData)
		if err != nil {
			body = scrollable(fmt.Sprintf("Invalid AI stream preview: %v", err), theme.ErrorText)
		} else {
			body = scrollable(formatAIStreamPreview(data), palette.previewText)
		}
	default:
		body = scrollable("URL preview\n\n"+preview.PreviewData+"\n\nThe embedded browser surface will be attached through the platform preview host.", palette.previewText)
	}
	return previewview.PreviewView(previewview.PreviewProps{
		Width: width, Height: height, Tags: tags, Body: body, Theme: theme, Window: a.window, OnTagHover: a.previews.setPreviewTooltip, FullBleed: fullBleed,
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

func (a *previewController) buildPreviewImage(source, overlay woxImage, palette uiPalette, width, height float32) woxwidget.Widget {
	size := previewImageRequestSize(width, height)
	key, _, _ := imageAppearanceCacheKey(source, nil, size, size, a.appearance.palette.isDark(), nil)
	if a.pinnedPreview.key != key {
		a.releasePinnedPreviewImage()
	}
	a.pinnedPreview = viewportPreviewPin{source: source, size: size, key: key}
	image := a.imageForViewport(source, size)
	theme := palette.componentTheme()
	message := ""
	if image == nil {
		if imageErr := a.imageErrorFor(source, size); imageErr != "" {
			message = "Unable to load image preview:\n" + imageErr
		}
	}
	var onTap func()
	if previewImageOverlayAllowed(a.show()) {
		onTap = func() { a.openPreviewImageOverlay(overlay) }
	}
	return previewview.PreviewImage(previewview.PreviewImageProps{
		ID: imageKey(source), Width: width, Height: height, Image: image, Message: message, MessageColor: theme.ErrorText, LoadingColor: theme.PreviewText, OnTap: onTap,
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
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := a.services.ShowPreviewImage(ctx, a.sessionID, common.WoxImage{ImageType: image.ImageType, ImageData: image.ImageData}); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "open preview image overlay failed: "+diagnostic.ErrorKind(err))
		}
	})
}

func (a *previewController) buildListPreview(data previewListData, palette uiPalette, width, height float32) woxwidget.Widget {
	items := make([]previewview.PreviewListItem, 0, len(data.Items))
	for index, item := range data.Items {
		tail := ""
		if len(item.Tails) > 0 {
			tail = item.Tails[0].Text
		}
		var icon = (*woxui.Image)(nil)
		loading := item.Icon != nil && isLoadingIcon(*item.Icon)
		if item.Icon != nil && !loading {
			icon = a.imageFor(*item.Icon)
		}
		items = append(items, previewview.PreviewListItem{
			Title: item.Title, Subtitle: item.Subtitle, Tail: tail, Icon: icon, Loading: loading, FallbackColor: resultColors[index%len(resultColors)],
		})
	}
	return previewview.PreviewList(previewview.PreviewListProps{Width: width, Height: height, Items: items, Theme: palette.componentTheme()})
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
