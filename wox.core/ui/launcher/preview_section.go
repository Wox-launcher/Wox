package launcher

import (
	"slices"
	"strings"
	"time"

	"wox/plugin"
	previewview "wox/ui/launcher/view/preview"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// previewSectionKey keeps the resolved, immutable strings themselves. An unchanged
// string shares its backing storage across frames. A remote response can replace
// the fallback without advancing the result row revision.
type previewSectionKey struct {
	QueryID, ResultID                              string
	Kind, Data, Overlay, WoxViewID, ScrollPosition string
	Width, Height, Scale                           float32
	FullBleed, HidePreviewTags, ShowHiddenFiles    bool
	Palette                                        uiPalette
	Density                                        launcherDensityMetrics
	FontFamily                                     string
	Window                                         *woxui.Window
	LanguageRevision, ImageRevision                uint64

	// Settings and live previews can change independently of the plugin payload.
	SettingsRevision                      uint64
	ControllerSignature                   string
	FileKind                              filePreviewKind
	FileRevision, MediaRevision           uint64
	FileSize                              int64
	FileModified                          time.Time
	FileAge                               filePreviewAge
	WebViewData, WebViewError             string
	WebViewFullscreen, TerminalFullscreen bool
}

// Deferred previews use immutable snapshots. The search payload, settings and
// language revisions in Key cover the filtered bindings and their translations.
type previewSectionProps struct {
	Key          previewSectionKey
	Tags         []previewTag
	Hotkeys      *previewview.HotkeyOverview    `boundary:"stable"`
	Translations map[string]string              `boundary:"stable"`
	OnTagHover   func(bool, string, woxui.Rect) `boundary:"stable"`
	Child        woxwidget.Widget               `boundary:"stable"`
}

func (p previewSectionProps) Equal(other previewSectionProps) bool {
	return p.Key == other.Key && slices.Equal(p.Tags, other.Tags)
}

// buildPreviewSection excludes unrelated result actions, tails and query history.
// Native and interactive previews still prepare their lifecycle on every frame.
func (a *App) buildPreviewSection(result queryResult, snapshot viewSnapshot, width, height, imageScale float32) (child woxwidget.Widget) {
	if snapshot.palette.effects != nil {
		defer func() { child = snapshot.palette.scope("Preview", child) }()
	}
	resolved := a.remotePreview.resolvePreview(result.Preview)
	fullBleed := launcherPreviewTitleBarVisible(snapshot)
	hidePreviewTags := snapshot.show.HidePreviewTags
	// The Markdown scroller learns its extent after layout and the image zoom
	// hint follows hover. Cache Markdown content inside the scroller, leaving
	// these interactive layers outside the immutable section boundary.
	switch resolved.PreviewType {
	case "media", "chat", "shell", "markdown", "image":
		return a.buildPreviewWithChatHeader(result, snapshot.palette, width, height, imageScale, !fullBleed, fullBleed, hidePreviewTags)
	}
	translations, revision := a.language.translationSnapshotWithRevision()
	props := previewSectionProps{
		Key: previewSectionKey{
			QueryID: result.QueryID, ResultID: result.ID,
			Kind: resolved.PreviewType, Data: resolved.PreviewData, Overlay: resolved.PreviewOverlayData, ShowHiddenFiles: resolved.showHiddenFiles,
			WoxViewID: resolved.WoxViewID, ScrollPosition: resolved.ScrollPosition,
			Width: width, Height: height, Scale: imageScale, FullBleed: fullBleed, HidePreviewTags: hidePreviewTags,
			Palette: snapshot.palette, Density: snapshot.densityMetrics.normalized(),
			FontFamily: snapshot.appFontFamily, Window: a.window, LanguageRevision: revision,
		},
		Tags: resolved.PreviewTags,
	}
	switch resolved.PreviewType {
	case "text", "ai_stream", "url", plugin.WoxPreviewTypeHotkeyOverview:
		props.Translations = translations
		props.OnTagHover = a.previews.setPreviewTooltip
		if resolved.PreviewType == plugin.WoxPreviewTypeHotkeyOverview {
			props.Key.SettingsRevision = a.generalSettings.appliedRevision
			props.Hotkeys = snapshot.hotkeyOverview
			if props.Hotkeys == nil {
				props.Hotkeys = a.prepareHotkeyOverview(resolved.PreviewData)
			}
		}
	default:
		props.Key.ImageRevision = a.imageStore.imagesRevision.Load()
		props.Key.WebViewFullscreen = snapshot.webViewFullscreen
		props.Key.TerminalFullscreen = snapshot.terminalFullscreen
		a.preparePreviewState(&props)
		props.Child = a.buildPreviewWithChatHeader(result, snapshot.palette, width, height, imageScale, true, fullBleed, hidePreviewTags)
		if props.Key.FileKind == filePreviewMarkdown || props.Key.FileKind == filePreviewImage {
			return props.Child
		}
	}
	return woxwidget.Boundary[previewSectionProps]{Key: "launcher-preview-section", Label: "preview", Props: props, Build: buildPreviewSectionChild}
}

// preparePreviewState records controller-owned inputs before the retained layout check.
func (a *App) preparePreviewState(props *previewSectionProps) {
	key := &props.Key
	switch key.Kind {
	case "query_requirement_settings":
		if form := a.requirements.requirementForm; form != nil {
			key.ControllerSignature = launcherSectionSignature(snapshotRequirementFormLocked(form, a.aiSettings.ModelsError()), a.show.HideToolbar, a.actions.actionPanel)
		}
	case "trigger_keyword_conflict":
		if conflict := a.conflicts.triggerConflict; conflict != nil {
			key.ControllerSignature = launcherSectionSignature(snapshotTriggerConflictPreviewLocked(conflict), a.show.HideToolbar, a.actions.actionPanel)
		}
	case "file":
		file := a.filePreview.filePreviewFor(key.Data)
		key.FileKind, key.FileRevision = file.Kind, file.revision
		// Images are inspected synchronously without a cache publication.
		key.FileSize, key.FileModified = file.Size, file.Modified
		if !file.Modified.IsZero() && file.Kind != filePreviewFolder {
			key.FileAge = previewAge(time.Since(file.Modified))
		}
		switch file.Kind {
		case filePreviewMedia:
			// Playback frames and PDF pages change without republishing the file.
			key.MediaRevision = a.filePreview.mediaRevision
		case filePreviewNative:
			native := &a.nativeFile
			key.ControllerSignature = launcherSectionSignature(native.nativeFilePreviewPath, native.nativeFilePreviewPendingPath, native.nativeFilePreviewManualPath, native.nativeFilePreviewError, native.nativeFilePreviewGeneration)
		}
	}
	if key.Kind == "webview" {
		key.WebViewData, key.WebViewError = a.webView.webViewPreviewData, a.webView.webViewPreviewError
	}
}

// buildPreviewSectionChild never resolves live controller state inside the boundary.
func buildPreviewSectionChild(props previewSectionProps) woxwidget.Widget {
	if props.Child != nil {
		return props.Child
	}
	key := &props.Key
	translate := func(value string) string { return translateFrom(props.Translations, value) }
	scrollKey := key.QueryID + "\x00" + key.ResultID + "\x00" + key.Kind
	var tags []previewview.PreviewTag
	if !key.HidePreviewTags {
		tags = previewTagsWith(props.Tags, translate)
	}
	theme := key.Palette.componentTheme()
	value := key.Data
	invalid := false
	switch key.Kind {
	case "ai_stream":
		data, err := decodeStructuredPreview[aiStreamPreviewData](key.Data)
		if err != nil {
			invalid = true
		} else {
			if !key.HidePreviewTags {
				tags = append(tags, previewTagsWith(previewTagsForValues(data.StatusLabel), translate)...)
			}
			value = formatAIStreamPreview(data)
		}
	case "url":
		value = "URL preview\n\n" + key.Data + "\n\nThe embedded browser surface will be attached through the platform preview host."
	}
	if strings.TrimSpace(value) == "" {
		value = translate("i18n:ui_preview_unavailable")
	}
	if props.Hotkeys != nil || invalid {
		theme.Controls.DensityScale = key.Density.scale
	}
	layout := previewview.ResolvePreviewLayout(key.Width, key.Height, len(tags) > 0, theme, key.FullBleed)
	var body woxwidget.Widget
	if props.Hotkeys != nil {
		body = previewview.HotkeyOverviewPreviewView(previewview.HotkeyOverviewPreviewProps{
			HotkeyOverview: *props.Hotkeys, ID: scrollKey, Window: key.Window, Theme: theme,
			Width: layout.BodyWidth, Height: layout.BodyHeight,
		})
	} else if invalid {
		body = previewview.PreviewError(translate("i18n:ui_preview_unavailable"), layout.BodyWidth, layout.BodyHeight, theme)
	} else if key.Kind == "text" {
		body = buildTextPreviewWithDensity(key.Window, scrollKey, value, key.ScrollPosition, key.Palette, layout.BodyWidth, layout.BodyHeight, key.Density)
	} else {
		body = buildScrollablePreviewTextWithDensity(key.Window, scrollKey, value, key.Palette.previewText, key.ScrollPosition, layout.BodyWidth, layout.BodyHeight, theme, key.Density)
	}
	return previewview.PreviewView(previewview.PreviewProps{
		Width: key.Width, Height: key.Height, Tags: tags, Body: body, Theme: theme, Window: key.Window, OnTagHover: props.OnTagHover, FullBleed: key.FullBleed,
	})
}
