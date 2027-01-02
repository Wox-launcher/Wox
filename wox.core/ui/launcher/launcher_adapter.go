package launcher

import (
	"crypto/sha256"
	"fmt"
	"math"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"
	"wox/common"
	"wox/common/icons"
	"wox/network"
	"wox/plugin"

	"wox/supervisor"
	woxcomponent "wox/ui/launcher/component"
	launcherview "wox/ui/launcher/view"
	previewview "wox/ui/launcher/view/preview"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
	"wox/util/clipboard"
	"wox/util/diagnostic"
)

type launcherPreparedSectionProps struct {
	Signature string
	Width     float32
	Height    float32
	Child     woxwidget.Widget `boundary:"stable"`
}

// Equal compares the immutable signature and geometry of a prepared launcher section.
func (p launcherPreparedSectionProps) Equal(other launcherPreparedSectionProps) bool {
	return p.Signature == other.Signature && p.Width == other.Width && p.Height == other.Height
}

func launcherPreparedSection(key woxwidget.Key, label string, props launcherPreparedSectionProps) woxwidget.Widget {
	return woxwidget.Boundary[launcherPreparedSectionProps]{Key: key, Label: label, Props: props, Build: func(props launcherPreparedSectionProps) woxwidget.Widget {
		return props.Child
	}}
}

func launcherSectionSignature(values ...any) string {
	hash := sha256.New()
	for _, value := range values {
		_, _ = fmt.Fprintf(hash, "%#v\x00", value)
	}
	return fmt.Sprintf("%x", hash.Sum(nil))
}

func (a *App) launcherFormSectionSignature(snapshot viewSnapshot, panelWidth float32) string {
	return launcherSectionSignature(snapshot.form, snapshot.palette, snapshot.densityMetrics, panelWidth, a.hotkeyRecording.hotkeyRecordingSectionSignature())
}

func (a *App) launcherTableOverlaySectionSignature(snapshot viewSnapshot, width, height, scale float32) string {
	return launcherSectionSignature(snapshot.tableEditor, snapshot.palette, width, height, scale, a.hotkeyRecording.hotkeyRecordingSectionSignature())
}

var resultColors = []woxui.Color{
	{R: 61, G: 205, B: 175, A: 255},
	{R: 255, G: 119, B: 81, A: 255},
	{R: 177, G: 104, B: 255, A: 255},
	{R: 66, G: 153, B: 225, A: 255},
	{R: 238, G: 191, B: 64, A: 255},
}

type viewSnapshot struct {
	queryTabFeedback      uint64
	hint                  *common.QueryHint
	queryHintCandidate    bool
	queryHintActive       int
	editing               woxui.TextEditingState
	results               []queryResult
	resultsRevision       uint64
	resultsQueryID        string
	queryComplete         bool
	queryLoading          bool
	emptyState            launcherview.LauncherEmptyState
	selected              int
	focusedWidget         *widgetCard
	focusedWidgetItem     string
	hoveredResult         int
	resultScroll          scrollController
	resultScrollDetached  bool
	homepageViewport      *quickSelectViewport
	layout                queryLayout
	refinements           []queryRefinement
	refinementsRevision   uint64
	refinementValues      map[string]string
	refinementOpen        bool
	completionHint        *queryCompletionHint
	toolbarMsg            *toolbarMessage
	glance                *glanceItem
	hideGlanceIcon        bool
	attentionUnreadCount  int
	attentionVisible      bool
	mediaIndicatorVisible bool
	form                  *formSnapshot
	tableEditor           *formTableEditorSnapshot
	requirementFormActive bool
	queryFocused          bool
	queryEnabled          bool
	chatFullscreen        bool
	webViewFullscreen     bool
	terminalFullscreen    bool
	actionPanel           bool
	actionPanelPurpose    actionPanelPurpose
	aboutMenuError        string
	actionSelected        int
	actionFilter          string
	actionEntries         []actionPanelEntry
	actionIndices         []int
	toolbarRevision       uint64
	show                  showAppParams
	palette               uiPalette
	densityMetrics        launcherDensityMetrics
	appFontFamily         string
	selectedPreviewType   string
	hotkeyOverview        *previewview.HotkeyOverview
	pluginPreview         *queryResult
	webViewNavigation     woxui.WebViewNavigationState
	quickSelectMode       bool
}

// snapshot prepares one UI-thread-only render view; collection references are consumed before buildLauncher returns.
func (a *App) snapshot() viewSnapshot {
	var tableEditor *formTableEditorSnapshot
	if a.formTables.launcherEditor != nil && a.formTableTargetCurrentLocked(a.formTables.launcherEditor.target) {
		tableEditor = snapshotFormTableEditorLocked(a.formTables.launcherEditor)
	}
	var completionHint *queryCompletionHint
	if a.querySession.completionHint != nil {
		copy := *a.querySession.completionHint
		completionHint = &copy
	}
	var toolbarMsg *toolbarMessage
	if effectiveToolbarMsg := a.toolbar.effectiveToolbarMessage(); effectiveToolbarMsg != nil {
		copy := *effectiveToolbarMsg
		copy.Actions = append([]toolbarMessageAction(nil), effectiveToolbarMsg.Actions...)
		toolbarMsg = &copy
	}
	var glance *glanceItem
	if a.glance.glanceItem != nil {
		copy := *a.glance.glanceItem
		if a.glance.glanceItem.Action != nil {
			action := *a.glance.glanceItem.Action
			copy.Action = &action
		}
		glance = &copy
	}
	actionFilter := ""
	var actionEntries []actionPanelEntry
	var actionIndices []int
	if a.actions.actionPanel && a.actions.actionFilter != nil {
		actionFilter = a.actions.actionFilter.State().Text
		actionEntries = a.actions.currentActionPanelEntries()
		actionIndices = filteredActionIndices(actionEntries, actionFilter, a.language.translationSnapshot(), a.usePinYin())
	}
	var selectedPreview queryPreview
	var pluginPreview *queryResult
	if result, ok := a.previews.pluginPreview.result(); ok {
		pluginPreview = &result
		selectedPreview = result.Preview
	} else if a.resultList.selected >= 0 && a.resultList.selected < len(a.resultList.results) {
		selectedPreview = a.remotePreview.resolvePreview(a.resultList.results[a.resultList.selected].Preview)
	}
	appFontFamily := ""
	if a.generalSettings != nil {
		appFontFamily = a.generalSettings.Data().AppFontFamily
	}
	selected := a.resultList.selected
	card := a.focusedWidgetCard()
	focusedWidgetItem := ""
	if card != nil {
		selected = -1
		focusedWidgetItem = a.widgets.focusedItem
	}
	snapshot := viewSnapshot{
		queryTabFeedback:      a.querySession.queryTabFeedback,
		hint:                  a.querySession.query.QueryHint.Clone(),
		queryHintActive:       a.querySession.queryHintEditorState.active,
		editing:               a.querySession.editor.State(),
		results:               a.resultList.results,
		resultsRevision:       a.resultList.resultsSectionRevision,
		resultsQueryID:        a.resultList.resultsQueryID,
		queryComplete:         a.querySession.queryComplete,
		queryLoading:          a.querySession.queryLoading,
		emptyState:            a.emptyResultsState(),
		selected:              selected,
		focusedWidget:         card,
		focusedWidgetItem:     focusedWidgetItem,
		hoveredResult:         a.resultList.hoveredResult,
		resultScroll:          a.resultList.resultScroll,
		resultScrollDetached:  a.resultList.resultScrollDetached,
		layout:                a.previews.selectedPreviewLayout(),
		refinements:           a.resultList.refinements,
		refinementsRevision:   a.resultList.refinementsSectionRevision,
		refinementValues:      a.querySession.query.QueryRefinements,
		refinementOpen:        a.resultList.refinementOpen,
		completionHint:        completionHint,
		toolbarMsg:            toolbarMsg,
		glance:                glance,
		hideGlanceIcon:        a.generalSettings.Data().HideGlanceIcon,
		attentionUnreadCount:  a.attention.attentionUnreadCount,
		mediaIndicatorVisible: a.mediaIndicator.playing && !a.querySession.queryLoading,
		attentionVisible:      a.attention.attentionEligibleLocked(),
		form:                  snapshotFormLocked(a.forms.form),
		tableEditor:           tableEditor,
		requirementFormActive: a.requirements.requirementForm != nil && a.requirements.requirementForm.active,
		queryFocused:          a.host != nil && a.host.HasFocus(launcherview.LauncherQueryInputKey),
		queryEnabled:          a.queryCanFocus(),
		chatFullscreen:        a.chat.chatFullscreen,
		webViewFullscreen:     a.webView.webViewFullscreen,
		terminalFullscreen:    a.shellPreview.fullscreen,
		actionPanel:           a.actions.actionPanel,
		actionPanelPurpose:    a.actions.actionPanelPurpose,
		aboutMenuError:        a.actions.aboutMenuError,
		actionSelected:        a.actions.actionSelected,
		actionFilter:          actionFilter,
		actionEntries:         actionEntries,
		actionIndices:         actionIndices,
		toolbarRevision:       a.toolbar.toolbarRevision,
		show:                  a.show,
		palette:               a.appearance.palette,
		densityMetrics:        a.appearance.densityMetrics.normalized(),
		appFontFamily:         appFontFamily,
		selectedPreviewType:   selectedPreview.PreviewType,
		pluginPreview:         pluginPreview,
		webViewNavigation:     a.webView.webViewNavigation,
		quickSelectMode:       a.quickSelect.quickSelectMode && !a.quickSelectBlocked(),
	}
	if selectedPreview.PreviewType == plugin.WoxPreviewTypeHotkeyOverview && snapshot.visiblePreviewResult() != nil {
		snapshot.hotkeyOverview = a.prepareHotkeyOverview(selectedPreview.PreviewData)
	}
	return snapshot
}

func (a *App) buildLauncher(frame woxui.FrameInfo) woxwidget.Widget {
	a.syncMediaIndicator()
	snapshotStart := time.Now()
	snapshot := a.snapshot()
	if a.host != nil {
		a.host.RecordSnapshotDuration(time.Since(snapshotStart))
		// Drop or rebuild the query context menu when enablement is stale or the editor is inactive.
		if a.host.OverlayOwner() == launcherview.LauncherQueryInputKey {
			if !snapshot.queryEnabled {
				a.host.ClearOverlay(launcherview.LauncherQueryInputKey, 0)
			} else {
				a.refreshQueryContextMenuIfStale(snapshot.palette.componentTheme())
			}
		}
	}
	contentBounds := woxcomponent.LauncherContentBounds(frame.Size.Width, frame.Size.Height, snapshot.palette.AppContentInset, snapshot.palette.Surfaces)
	width, height := contentBounds.Width, contentBounds.Height
	queryHeight := float32(0)
	chromeFullscreen := snapshot.chatFullscreen || snapshot.terminalFullscreen
	previewFullscreen := chromeFullscreen || snapshot.webViewFullscreen
	queryLineHeight := a.queryLineHeight(snapshot.densityMetrics)
	queryAtBottom := snapshot.show.QueryBoxAtBottom
	if !snapshot.show.HideQueryBox && !chromeFullscreen {
		queryBoxHeight := snapshot.densityMetrics.queryBoxHeightForText(snapshot.editing.Text, queryLineHeight)
		// Flutter kept app padding around the launcher column. With a bottom
		// query box that means bottom padding stays under the query chrome;
		// otherwise empty explorer dialogs leave AppPaddingBottom as a blank
		// strip above the caret.
		queryHeight, _ = launcherQueryChromeMetrics(queryBoxHeight, snapshot.palette.appPadding, queryAtBottom)
	}
	toolbarHeight := float32(0)
	aboutMenuOpen := snapshot.actionPanel && snapshot.actionPanelPurpose == actionPanelPurposeAbout
	widgetHeight := a.widgetRowHeight()
	if !snapshot.show.HideToolbar && !chromeFullscreen && launcherToolbarHasContent(len(snapshot.results) > 0 || widgetHeight > 0, snapshot.toolbarMsg != nil, aboutMenuOpen || snapshot.form != nil) {
		toolbarHeight = snapshot.densityMetrics.toolbarHeight
	}
	refinementHeight := float32(0)
	if queryHeight > 0 && snapshot.refinementOpen && len(snapshot.refinements) > 0 {
		refinementHeight = snapshot.densityMetrics.refinementBarHeight
	}
	previewOnly := launcherPreviewOnly(snapshot)
	showTitleBar := launcherPreviewTitleBarVisible(snapshot)
	var titleBar woxwidget.Widget
	titleBarHeight := float32(0)
	if showTitleBar {
		titleBarHeight = launcherview.SettingsTitleBarHeight
		titleBar = a.buildPreviewTitleBar(snapshot, width, frame.WindowFocused)
	}
	// Window resize is asynchronous; avoid laying out the footer against the
	// previous smaller frame while the new launcher geometry is being applied.
	if height < queryHeight+refinementHeight+titleBarHeight+toolbarHeight {
		toolbarHeight = 0
	}
	if a.motion != nil {
		a.bindThemeMotion(&snapshot, motionLayout{
			widgets: widgetHeight > 0,
			query:   queryHeight > 0, toolbar: toolbarHeight > 0, fullscreen: previewFullscreen || previewOnly,
			exterior: a.isPrimary && !previewOnly, width: width, scale: frame.Scale, window: frame.Size,
		})
	}
	contentHeight := max(0, height-queryHeight-refinementHeight-toolbarHeight-titleBarHeight)
	// Only results extend behind the footer; previews and bottom query chrome
	// retain their usable height so native children never cover the toolbar.
	hasWall := (widgetHeight > 0 || a.featureTipHeight() > 0) && snapshot.layout.GridLayout == nil && !previewFullscreen
	footerOverlay := !hasWall && toolbarHeight > 0 && !queryAtBottom && len(snapshot.results) > 0 && !previewFullscreen
	underlayHeight := float32(0)
	if footerOverlay {
		underlayHeight = toolbarHeight
	}
	var content woxwidget.Widget
	if hasWall {
		content = a.buildHomepageWall(snapshot, width, contentHeight, widgetHeight, frame.Scale)
	} else {
		rowHeight := min(contentHeight, widgetHeight)
		content = a.buildContent(snapshot, width, contentHeight-rowHeight, frame.Scale, underlayHeight)
		if rowHeight > 0 {
			content = woxwidget.Flex{Axis: woxwidget.Vertical, Children: []woxwidget.Widget{a.widgetRow(snapshot, width, rowHeight, frame.Scale), content}}
		}
	}
	var header woxwidget.Widget
	if queryHeight > 0 {
		header = a.buildHeader(snapshot, width, queryHeight, queryLineHeight, frame.Scale)
	}
	var refinements woxwidget.Widget
	if refinementHeight > 0 {
		refinements = a.buildRefinementBar(snapshot, width, refinementHeight, frame.Scale)
	}
	var footer woxwidget.Widget
	if toolbarHeight > 0 {
		footer = a.buildFooter(snapshot, width, toolbarHeight, frame.Scale)
	}
	var floating *launcherview.LauncherFloatingView
	// Native child windows must leave room for floating launcher content.
	const formPanelKey woxwidget.Key = "launcher-form-section"
	nativePreviewOcclusion := woxui.Rect{}
	if snapshot.form != nil {
		panel, panelWidth, _ := a.buildFormPanel(snapshot, width)
		panel = launcherPreparedSection(formPanelKey, "form", launcherPreparedSectionProps{Signature: a.launcherFormSectionSignature(snapshot, panelWidth), Width: panelWidth, Height: height, Child: panel})
		floating = &launcherview.LauncherFloatingView{Child: panel, Left: max(float32(14), width-panelWidth-14), Bottom: toolbarHeight + 12, AnchorBottom: true}
	} else if snapshot.actionPanel {
		queryChromeHeight := queryHeight + refinementHeight
		panel, panelWidth, panelHeight := a.buildActionPanel(snapshot, width, height, queryChromeHeight, toolbarHeight, frame.Scale)
		if panel != nil {
			rightOffset := snapshot.palette.appPadding.Right + launcherview.ActionPanelMargin
			leftOffset := snapshot.palette.appPadding.Left + launcherview.ActionPanelMargin
			bottomOffset := launcherview.ActionPanelBottomOffset(snapshot.palette.appPadding.Bottom)
			left := max(rightOffset, width-panelWidth-rightOffset)
			if snapshot.actionPanelPurpose == actionPanelPurposeAbout || snapshot.actionPanelPurpose == actionPanelPurposeToolbar {
				left = leftOffset
			}
			slot, occlusion := actionPanelFloatingPlacement(left, height, queryChromeHeight, toolbarHeight, panelWidth, panelHeight, bottomOffset)
			slot.Child = panel
			floating = &slot
			nativePreviewOcclusion = occlusion
		}
	}
	var overlay woxwidget.Widget
	var refinementAnchor woxui.Rect
	if refinementHeight > 0 && snapshot.tableEditor == nil {
		var popupBounds woxui.Rect
		overlay, refinementAnchor, popupBounds = a.buildRefinementPicker(snapshot, contentBounds, frame.Scale)
		if overlay != nil {
			nativePreviewOcclusion = popupBounds
		}
	}
	if snapshot.tableEditor != nil {
		overlay = a.formTables.buildFormTableOverlay(snapshot.tableEditor, a.formControlTheme(snapshot), width, height, frame.Scale)
		overlay = launcherPreparedSection("launcher-table-overlay-section", "table-overlay", launcherPreparedSectionProps{Signature: a.launcherTableOverlaySectionSignature(snapshot, width, height, frame.Scale), Width: width, Height: height, Child: overlay})
		nativePreviewOcclusion = woxui.Rect{Width: width, Height: height}
	}
	if pending := a.confirmation; pending != nil {
		overlay = pending.dialog(a.formControlTheme(snapshot))
		nativePreviewOcclusion = woxui.Rect{Width: width, Height: height}
	}
	if nativePreviewOcclusion.Width > 0 && nativePreviewOcclusion.Height > 0 {
		// Native preview occlusion uses window coordinates, while floating panels use content coordinates.
		nativePreviewOcclusion.X += contentBounds.X
		nativePreviewOcclusion.Y += contentBounds.Y
	}
	// The form shrinks to its rows and is anchored from the bottom. Wait for its
	// window bounds without first clearing the outgoing action panel's cutout.
	measureForm := snapshot.form != nil && overlay == nil && a.host != nil
	if !measureForm {
		a.nativeFile.requestNativeFilePreviewOcclusion(nativePreviewOcclusion)
	}
	// Floating UI can cover the foreground and sample the backdrop.
	if m := a.motion; m != nil {
		obstructed := floating != nil || overlay != nil || a.widgets.drag.SourceKey != "" || a.host != nil && a.host.HasOverlay()
		m.configurePlanes(frame.Size, &snapshot.palette, obstructed || snapshot.palette.effects != nil)
	}
	launcherTheme := snapshot.palette.componentTheme()
	if snapshot.palette.effects != nil {
		header = snapshot.palette.scope("QueryBox", header)
		refinements = snapshot.palette.scope("Refinement", refinements)
		footer = snapshot.palette.scope("Toolbar", footer)
		if floating != nil {
			floating.Child = snapshot.palette.scope("Actions", floating.Child)
		}
		overlay = snapshot.palette.scope("Actions", overlay)
	}
	launcher := launcherview.LauncherView(launcherview.LauncherViewProps{
		Width: frame.Size.Width, Height: frame.Size.Height, TitleBar: titleBar, Header: header, Refinements: refinements, Content: content, Footer: footer, FooterOverlay: footerOverlay,
		QueryAtBottom: snapshot.show.QueryBoxAtBottom, Floating: floating, Overlay: overlay, Theme: launcherTheme,
		PreviewOnly: previewOnly, HideAppForeground: previewFullscreen || previewOnly, BorderWidth: snapshot.palette.appPadding.Top, OnDragStart: func() {
			if err := a.window.StartDragging(); err != nil {
				util.GetLogger().Warn(a.lifecycleCtx, "start preview-only window drag failed: "+diagnostic.ErrorKind(err))
			}
		},
	})
	pickerID, pendingFocus := a.resultList.refinementPicker.id, a.resultList.refinementFocusPending
	var afterLayout func()
	if a.host != nil && (measureForm || pickerID != "" || pendingFocus != "") {
		afterLayout = func() {
			if measureForm {
				bounds, _ := a.host.BoundsForKey(formPanelKey)
				a.nativeFile.requestNativeFilePreviewOcclusion(bounds)
			}
			if pendingFocus != "" && a.resultList.refinementFocusPending == pendingFocus {
				a.resultList.refinementFocusPending = ""
				a.host.RequestFocus(pendingFocus)
			}
			if refinementHeight > 0 && pickerID != "" && a.resultList.refinementPicker.id == pickerID {
				if bounds, ok := a.host.BoundsForKey(launcherview.RefinementGroupKey(pickerID)); ok && bounds != refinementAnchor {
					_ = a.window.Invalidate()
				}
			}
		}
	}
	launcherTheme.Controls.DensityScale = snapshot.densityMetrics.scale
	return snapshot.palette.scope("App", launcherview.ObserveLauncherLayout(launcherview.WidgetCardDragOverlay(launcher, a.widgets.drag, launcherTheme), afterLayout))
}

// buildPreviewTitleBar selects browser chrome for direct WebView previews and native title chrome for other full previews.
func (a *App) buildPreviewTitleBar(snapshot viewSnapshot, width float32, windowFocused bool) woxwidget.Widget {
	title := "Wox"
	if snapshot.selected >= 0 && snapshot.selected < len(snapshot.results) {
		title = strings.TrimSpace(snapshot.results[snapshot.selected].Title)
		if title == "" {
			title = strings.TrimSpace(snapshot.results[snapshot.selected].SubTitle)
		}
		if title == "" {
			title = "Wox"
		}
	}
	if launcherPreviewUsesWebView(snapshot) {
		url := strings.TrimSpace(snapshot.webViewNavigation.URL)
		if url == "" || url == "about:blank" {
			url = title
		}
		return launcherview.WebViewTitleBar(launcherview.WebViewTitleBarProps{
			Width: width, Platform: runtime.GOOS, AppIcon: a.appIcon, Theme: snapshot.palette.componentTheme(), Active: windowFocused,
			URL: url, CanGoBack: snapshot.webViewNavigation.CanGoBack, CanGoForward: snapshot.webViewNavigation.CanGoForward,
			GoBackLabel: a.language.translate("i18n:ui_action_webview_go_back"), RefreshLabel: a.language.translate("i18n:ui_action_webview_refresh"),
			GoForwardLabel: a.language.translate("i18n:ui_action_webview_go_forward"), OpenInBrowserLabel: a.language.translate("i18n:ui_action_webview_open_in_browser"),
			OnTooltip: func(inside bool, text string, anchor woxui.Rect) {
				a.tooltips.setNativeHoverTooltip(&a.previews.previewTooltipRevision, "go-ui-titlebar-action", "update title bar tooltip", inside, text, anchor, "bottom", func() *woxui.Window { return a.window })
			},
			OnDrag: func() {
				if a.window != nil {
					_ = a.window.StartDragging()
				}
			},
			OnClose: a.closePreviewWindow,
			OnGoBack: func() {
				if a.window != nil {
					_ = a.window.WebViewGoBack()
				}
			},
			OnGoForward: func() {
				if a.window != nil {
					_ = a.window.WebViewGoForward()
				}
			},
			OnRefresh: func() {
				if a.window != nil {
					_ = a.window.WebViewReload()
				}
			},
			OnOpenInBrowser: a.webView.openWebViewInSystemBrowser,
		})
	}
	preview := a.remotePreview.resolvePreview(snapshot.results[snapshot.selected].Preview)
	if preview.PreviewType == "chat" {
		if chatSnapshot, err := a.chat.chatPreviewSnapshotFor(snapshot.results[snapshot.selected], preview); err == nil {
			_, contentWidth := launcherview.TitleBarContentFrame(runtime.GOOS, true, width)
			header := previewview.ChatHeader(a.chatHeaderProps(chatSnapshot, snapshot.palette, contentWidth, launcherview.SettingsTitleBarHeight, false, true))
			return launcherview.SettingsTitleBar(launcherview.SettingsTitleBarProps{
				Width: width, CloseOnly: true, Content: header, Platform: runtime.GOOS, Theme: snapshot.palette.componentTheme().Controls, Active: windowFocused,
				OnDrag: func() {
					if a.window != nil {
						_ = a.window.StartDragging()
					}
				},
				OnClose: a.closePreviewWindow,
			})
		}
	}
	titleStyle := woxui.TextStyle{Size: 13, Weight: woxui.FontWeightSemibold}
	titleWidth := float32(160)
	if a.window != nil {
		if metrics, err := a.window.MeasureText(title, titleStyle); err == nil {
			titleWidth = metrics.Size.Width + 24
		}
	}
	return launcherview.SettingsTitleBar(launcherview.SettingsTitleBarProps{
		Width: width, CloseOnly: true, Title: title, TitleWidth: titleWidth, Platform: runtime.GOOS, AppIcon: a.appIcon,
		Theme: snapshot.palette.componentTheme().Controls, Active: windowFocused,
		OnDrag: func() {
			if a.window != nil {
				_ = a.window.StartDragging()
			}
		},
		OnMinimize: func() {
			if a.window != nil {
				_ = a.window.Minimize()
			}
		},
		OnClose: a.closePreviewWindow,
	})
}

// launcherPreviewUsesWebView limits browser chrome to the public WebView preview type.
func launcherPreviewUsesWebView(snapshot viewSnapshot) bool {
	if snapshot.selected < 0 || snapshot.selected >= len(snapshot.results) {
		return false
	}
	previewType := snapshot.selectedPreviewType
	if previewType == "" {
		previewType = snapshot.results[snapshot.selected].Preview.PreviewType
	}
	return previewType == "webview"
}

// launcherPreviewOnly identifies the chrome-free layout that needs edge drag hit areas.
func launcherPreviewOnly(snapshot viewSnapshot) bool {
	if snapshot.selected < 0 || snapshot.selected >= len(snapshot.results) {
		return false
	}
	preview := snapshot.results[snapshot.selected].Preview
	return (launcherChromeHidden(snapshot.show, snapshot.chatFullscreen) || snapshot.terminalFullscreen) &&
		launcherPreviewVisible(snapshot.layout, preview) &&
		launcherPreviewRatio(snapshot.layout, snapshot.chatFullscreen || snapshot.webViewFullscreen || snapshot.terminalFullscreen) == 0
}

// launcherPreviewTitleBarVisible limits the opt-in title bar to chrome-free previews.
func launcherPreviewTitleBarVisible(snapshot viewSnapshot) bool {
	if !snapshot.show.ShowPreviewTitleBar || !launcherPreviewOnly(snapshot) {
		return false
	}
	return true
}

// isPreviewOnlyWindow reports whether the active launcher is showing a chrome-free preview-only window.
func (a *App) isPreviewOnlyWindow() bool {
	return launcherPreviewTitleBarVisible(viewSnapshot{
		show:               a.show,
		results:            a.resultList.results,
		selected:           a.resultList.selected,
		layout:             a.previews.selectedPreviewLayout(),
		chatFullscreen:     a.chat.chatFullscreen,
		webViewFullscreen:  a.webView.webViewFullscreen,
		terminalFullscreen: a.shellPreview.fullscreen,
	})
}

// queryLineHeight includes the configured font's native line box so glyphs are not clipped.
func (a *App) queryLineHeight(densityMetrics launcherDensityMetrics) float32 {
	style := woxui.TextStyle{Size: densityMetrics.scaled(woxcomponent.QueryFontSize)}
	metrics, _ := a.window.MeasureText("Ag国", style)
	return densityMetrics.queryLineHeight(metrics.Size.Height)
}

func (a *App) buildHeader(snapshot viewSnapshot, width, height, queryLineHeight, scale float32) woxwidget.Widget {
	queryLineCount := launcherQueryLineCount(snapshot.editing.Text)
	queryBoxHeight := snapshot.densityMetrics.queryBoxHeightForText(snapshot.editing.Text, queryLineHeight)
	queryEditorHeight := queryLineHeight + snapshot.densityMetrics.scaled(4) + float32(queryLineCount-1)*queryLineHeight
	queryLeftPadding := snapshot.densityMetrics.scaled(8)
	if snapshot.palette.QueryBoxPaddingLeft != nil {
		queryLeftPadding = float32(max(0, *snapshot.palette.QueryBoxPaddingLeft))
	}
	accessoryGap := snapshot.densityMetrics.scaled(12)
	horizontalPadding := snapshot.palette.appPadding.Left + snapshot.palette.appPadding.Right
	contentWidth := max(float32(0), width-horizontalPadding-queryLeftPadding-snapshot.densityMetrics.scaled(6))
	queryWidth := contentWidth
	hasAccessory := false
	deductAccessory := func(width float32) {
		gap := accessoryGap
		if hasAccessory {
			gap = snapshot.densityMetrics.scaled(4)
		}
		queryWidth -= width + gap
		hasAccessory = true
	}
	var offlineIndicator woxwidget.Widget
	if network.IsOffline() {
		offlineWidth := snapshot.densityMetrics.scaled(launcherview.OfflineIndicatorSize)
		offlineIndicator = launcherview.OfflineIndicatorView(snapshot.palette.componentTheme(), snapshot.densityMetrics.scale,
			a.language.translate("i18n:ui_offline_enabled_tooltip"), a.openOfflineSettings, a.setOfflineIndicatorHover)
		deductAccessory(offlineWidth)
	}
	attentionWidth := float32(0)
	if snapshot.attentionVisible {
		countText := launcherview.AttentionUnreadCountText(snapshot.attentionUnreadCount)
		metrics, _ := a.window.MeasureText(countText, woxui.TextStyle{Size: snapshot.densityMetrics.scaled(woxcomponent.AttentionBadgeFontSize)})
		attentionWidth = launcherview.AttentionUnreadWidth(metrics.Size.Width, snapshot.densityMetrics.scale)
		deductAccessory(attentionWidth)
	}
	var media woxwidget.Widget
	if snapshot.mediaIndicatorVisible {
		mediaWidth := snapshot.densityMetrics.scaled(launcherview.MediaIndicatorSize)
		media = launcherview.MediaIndicatorView(snapshot.palette.componentTheme(), snapshot.densityMetrics.scale,
			a.language.translate("i18n:plugin_mediaplayer_open"), a.openPlayingMedia, a.setMediaIndicatorHover)
		deductAccessory(mediaWidth)
	}
	glanceGap := accessoryGap
	if hasAccessory {
		glanceGap = snapshot.densityMetrics.scaled(4)
	}
	glanceWidth := float32(0)
	if !snapshot.queryLoading && snapshot.glance != nil {
		hasIcon := !snapshot.hideGlanceIcon && snapshot.glance.Icon.ImageData != ""
		glanceWidth = launcherview.MeasureGlanceWidth(a.window, snapshot.glance.Text, hasIcon, snapshot.densityMetrics.scale)
		queryWidth -= glanceWidth + glanceGap
	}
	refinementWidth := float32(0)
	if !snapshot.queryLoading && len(snapshot.refinements) > 0 {
		refinementWidth = a.refinementToggleWidth(snapshot, scale)
		queryWidth -= refinementWidth + accessoryGap
	}
	var queryIcon *woxui.Image
	var queryIcons []*woxui.Image
	if !snapshot.queryLoading && snapshot.glance == nil {
		if len(snapshot.layout.ScopeIcons) > 0 {
			for _, icon := range snapshot.layout.ScopeIcons {
				if image := a.imageForSize(icon, physicalImageSize(int(snapshot.densityMetrics.scaled(32)), scale)); image != nil {
					queryIcons = append(queryIcons, image)
				}
			}
			if len(queryIcons) > 0 {
				queryWidth -= launcherview.LauncherScopeIconsWidth(len(queryIcons), snapshot.densityMetrics.scale) + accessoryGap
			}
		} else if image := a.imageForSize(snapshot.layout.Icon, physicalImageSize(int(snapshot.densityMetrics.scaled(32)), scale)); image != nil {
			queryIcon = image
			queryWidth -= snapshot.densityMetrics.scaled(49) + accessoryGap
		}
	}
	var refinement woxwidget.Widget
	if !snapshot.queryLoading && len(snapshot.refinements) > 0 {
		refinement = a.buildRefinementToggle(snapshot, scale)
	}
	var attention woxwidget.Widget
	if snapshot.attentionVisible {
		attention = a.buildAttentionUnread(snapshot.attentionUnreadCount, snapshot.palette, attentionWidth, snapshot.densityMetrics)
	}
	var glance woxwidget.Widget
	if !snapshot.queryLoading && snapshot.glance != nil {
		glance = a.buildGlance(*snapshot.glance, snapshot.hideGlanceIcon, snapshot.palette, glanceWidth, scale, snapshot.densityMetrics)
	}
	loading := false
	loadingWidth := float32(0)
	loadingSize := float32(0)
	if snapshot.queryLoading {
		loading = true
		loadingWidth = snapshot.densityMetrics.scaled(49)
		loadingSize = snapshot.densityMetrics.scaled(20)
		queryWidth -= loadingWidth + accessoryGap
	}
	var statusTags []launcherview.LauncherStatusTag
	if util.IsThirdPartyPluginsDisabled() {
		statusTags = append(statusTags, launcherview.LauncherStatusTag{
			ID: "launcher.plugin-mode", Label: a.language.translate("i18n:plugin_feedback_third_party_plugins_disabled_tag"),
			Description: a.language.translate("i18n:plugin_feedback_third_party_plugins_disabled"),
		})
	}
	if supervisor.DebugModeEnabled() {
		statusTags = append(statusTags, launcherview.LauncherStatusTag{
			ID: "launcher.debug-mode", Label: a.language.translate("i18n:plugin_feedback_debug_tag"),
			Description: a.language.translate("i18n:plugin_feedback_debug_disable_subtitle"),
		})
	}
	statusWidth := float32(0)
	for i := range statusTags {
		metrics, _ := a.window.MeasureText(statusTags[i].Label, woxui.TextStyle{Size: snapshot.densityMetrics.scaled(woxcomponent.TagFontSize), Weight: woxui.FontWeightSemibold})
		statusTags[i].Width = metrics.Size.Width + snapshot.densityMetrics.scaled(16)
		statusWidth += statusTags[i].Width
	}
	minQueryWidth := snapshot.densityMetrics.scaled(140)
	if len(statusTags) > 0 {
		gaps := float32(len(statusTags)) * accessoryGap
		// Session indicators take priority over optional glance content on narrow windows.
		if glance != nil && queryWidth-statusWidth-gaps < minQueryWidth {
			glance = nil
			queryWidth += glanceWidth + glanceGap
		}
		available := max(0, queryWidth-minQueryWidth-gaps)
		for i := range statusTags {
			statusTags[i].Width *= min(float32(1), available/statusWidth)
			queryWidth -= statusTags[i].Width + accessoryGap
		}
	}
	var summary woxwidget.Widget
	if snapshot.hotkeyOverview != nil && !loading && glance == nil {
		// Optional preview metadata gives way before the editor or session indicators.
		var summaryWidth float32
		summary, summaryWidth = launcherview.LauncherQuerySummary(a.window, snapshot.hotkeyOverview.Count,
			snapshot.palette.componentTheme(), snapshot.densityMetrics.scale, queryWidth-minQueryWidth-accessoryGap)
		if summary != nil {
			queryWidth -= summaryWidth + accessoryGap
		}
	}
	// Decoration must use the actual slot even when the editor has a larger minimum width.
	queryWidth = max(0, queryWidth)
	_, headerPadding := launcherQueryChromeMetrics(queryBoxHeight, snapshot.palette.appPadding, snapshot.show.QueryBoxAtBottom)
	if snapshot.hint == nil && a.querySession.queryHintEditorState.candidate != nil {
		snapshot.hint = a.querySession.queryHintEditorState.candidate.Clone()
		snapshot.queryHintCandidate = true
	}
	return launcherview.LauncherHeaderView(launcherview.LauncherHeaderProps{
		Width: width, Height: height, QueryBoxHeight: queryBoxHeight, QueryEditorHeight: queryEditorHeight, DensityScale: snapshot.densityMetrics.scale,
		QueryWidth: queryWidth, QueryRadius: snapshot.palette.queryRadius, AppPadding: headerPadding, Theme: snapshot.palette.componentTheme(),
		Query: a.queryViewProps(snapshot, max(minQueryWidth, queryWidth), queryEditorHeight, queryLineHeight), Refinement: refinement, RefinementWidth: refinementWidth,
		Attention: attention, AttentionWidth: attentionWidth, Glance: glance, GlanceWidth: glanceWidth, Icon: queryIcon, Icons: queryIcons,
		OfflineIndicator: offlineIndicator,
		MediaIndicator:   media,
		Summary:          summary,
		StatusTags:       statusTags,
		Loading:          loading, LoadingWidth: loadingWidth, LoadingSize: loadingSize, LoadingColor: snapshot.palette.cursor,
		ShowQuerySeparator: len(snapshot.results) > 0,
		OnDragStart:        a.startLauncherDrag,
	})
}

func (a *App) startLauncherDrag() {
	if err := a.window.StartDragging(); err != nil {
		util.GetLogger().Warn(a.lifecycleCtx, "start launcher window drag failed: "+diagnostic.ErrorKind(err))
	}
}

// launcherQueryChromeMetrics assigns theme app padding to the query chrome the
// same way Flutter did for top vs bottom query layouts.
func launcherQueryChromeMetrics(queryBoxHeight float32, appPadding woxwidget.Insets, queryAtBottom bool) (height float32, headerPadding woxwidget.Insets) {
	headerPadding = appPadding
	if queryAtBottom {
		headerPadding.Top = 0
		return queryBoxHeight + appPadding.Bottom, headerPadding
	}
	headerPadding.Bottom = 0
	return queryBoxHeight + appPadding.Top, headerPadding
}

// queryViewProps prepares text slices and measurements without exposing controller state to the view.
func (a *App) queryViewProps(snapshot viewSnapshot, width, height, lineHeight float32) launcherview.LauncherQueryProps {
	caretHeight := snapshot.densityMetrics.scaled(woxcomponent.QueryLineHeight)
	style := woxui.TextStyle{Size: snapshot.densityMetrics.scaled(woxcomponent.QueryFontSize)}
	queryFocused := snapshot.queryFocused
	state := snapshot.editing
	runes := []rune(state.Text)
	start := max(0, min(len(runes), state.Selection.Start()))
	end := max(start, min(len(runes), state.Selection.End()))
	focus := max(0, min(len(runes), state.Selection.Focus))
	displayRunes := runes
	displayStart, displayEnd, displayFocus := start, end, focus
	compositionStart := -1
	if state.Composition != "" {
		composition := []rune(state.Composition)
		displayRunes = append(append(append([]rune(nil), runes[:start]...), composition...), runes[end:]...)
		compositionStart = start
		displayStart = start + len(composition)
		displayEnd = displayStart
		displayFocus = displayStart
	}
	measure := func(value string) float32 {
		metrics, _ := a.window.MeasureText(value, style)
		return metrics.Size.Width
	}
	completionSuffix := ""
	if snapshot.hint == nil && queryFocused && state.Composition == "" && state.Selection.Collapsed() && state.Selection.Focus == len(runes) && snapshot.completionHint != nil && snapshot.completionHint.InputPrefix == state.Text {
		completionSuffix = snapshot.completionHint.Suffix
	}
	focusQuery := func() {
		if a.widgets.focused != "" {
			a.setFocusedWidget("")
			_ = a.window.Invalidate()
		}
		if a.host != nil {
			a.host.RequestFocus(launcherview.LauncherQueryInputKey)
		}
	}
	lines, caretLine, caretWidth, compositionLine, compositionX, compositionWidth, textWidth := queryDisplayLines(
		displayRunes, displayStart, displayEnd, displayFocus, compositionStart, len([]rune(state.Composition)), measure,
	)
	selectQueryAt := func(point woxui.Point, line bool) {
		focusQuery()
		a.querySession.queryHintEditorState.allSelected = false
		a.actions.hideActionPanel()
		a.deactivateQueryForms()
		a.clearShellSelection()
		offset := a.queryOffsetAt(a.querySession.editor.State().Text, point, style, lineHeight)
		if line {
			a.querySession.editor.SelectLineAt(offset)
		} else {
			a.querySession.editor.SelectWordAt(offset)
		}
		_ = a.window.Invalidate()
	}
	// Measure a fixed sample so typing different scripts cannot move the caret.
	fontMetrics, _ := a.window.MeasureText("Ag", style)
	props := launcherview.LauncherQueryProps{
		TabFeedback: snapshot.queryTabFeedback,
		Width:       width, Height: height, LineHeight: lineHeight, Style: style, State: state, Lines: lines,
		CompletionSuffix: completionSuffix, CaretWidth: caretWidth, CaretLine: caretLine,
		CompositionWidth: compositionWidth, CompositionX: compositionX, CompositionLine: compositionLine, TextWidth: textWidth, CaretHeight: caretHeight, FontMetrics: fontMetrics,
		Focused: queryFocused, Enabled: snapshot.queryEnabled, Theme: snapshot.palette.componentTheme(), OnTapAt: func(point woxui.Point) {
			focusQuery()
			a.placeQueryCaret(point, style, lineHeight)
		},
		OnDoubleTapAt: func(point woxui.Point) { selectQueryAt(point, false) }, OnTripleTapAt: func(point woxui.Point) { selectQueryAt(point, true) },
		OnTapEnd: focusQuery, OnDragStart: func() {
			a.startLauncherDrag()
			focusQuery()
		},
		OnSelectionStart: func(point woxui.Point, modifiers woxui.KeyModifiers) {
			focusQuery()
			a.querySession.queryHintEditorState.allSelected = false
			a.actions.hideActionPanel()
			a.deactivateQueryForms()
			a.clearShellSelection()
			text := a.querySession.editor.State().Text
			focus := a.queryOffsetAt(text, point, style, lineHeight)
			if modifiers&woxui.KeyModifierShift != 0 {
				anchor := a.querySession.editor.State().Selection.Anchor
				a.querySession.selectionAnchor = anchor
				a.querySession.editor.SetSelection(anchor, focus)
			} else {
				a.querySession.selectionAnchor = focus
				a.querySession.editor.SetCaret(focus)
			}
			_ = a.window.Invalidate()
		},
		OnSelectionExtend: func(point woxui.Point) {
			text := a.querySession.editor.State().Text
			focus := a.queryOffsetAt(text, point, style, lineHeight)
			a.querySession.editor.SetSelection(a.querySession.selectionAnchor, focus)
			_ = a.window.Invalidate()
		},
		OnSecondaryTapDown: func(point woxui.Point) {
			if !snapshot.queryEnabled {
				return
			}
			a.openQueryContextMenu(point, snapshot.palette.componentTheme())
		},
		OnKey: a.onKey, OnTextInput: func(event woxui.TextInputEvent) bool { a.onTextInput(event); return true }, OnFocusChange: a.onQueryFocusChanged, OnSetValue: a.setQueryText,
		OnTextInputState: func(state woxui.TextInputState) { _ = a.window.SetTextInputState(state) },
		OnSelectAll: func() error {
			if !a.querySession.onQueryHintKey(woxui.KeyEvent{Key: woxui.Key("a"), Modifiers: queryPrimaryModifier(), Down: true}) {
				a.querySession.editor.SelectAll()
			}
			_ = a.window.Invalidate()
			return nil
		},
		OnCopy: func() error {
			a.querySession.selectTouchedQueryBlocks()
			if a.querySession.queryHintEditorState.allSelected {
				return clipboard.WriteText(a.querySession.query.QueryText)
			}
			if selected := a.querySession.editor.SelectedText(); selected != "" {
				_ = clipboard.WriteText(selected)
			}
			return nil
		},
		OnCut:   a.queryViewClipboardCut,
		OnPaste: a.queryViewClipboardPaste,
	}
	if snapshot.hint != nil {
		props = a.withQueryHints(snapshot, props, measure)
	} else if completionSuffix != "" {
		a.applyCompletionTabHint(&props, snapshot.densityMetrics, measure)
	}
	if state.Composition == "" && a.querySession.query.QueryType == "input" {
		spans := a.querySession.queryHighlights(state.Text, snapshot.hint)
		props.Highlights = measureQueryHighlights(props.Lines, spans, measure)
	}
	return props
}

// applyCompletionTabHint marks the ghost suffix that Tab will insert.
func (a *App) applyCompletionTabHint(props *launcherview.LauncherQueryProps, density launcherDensityMetrics, measure func(string) float32) {
	if props == nil || !props.Focused || props.CompletionSuffix == "" || len(props.Lines) == 0 {
		return
	}
	size, gap := a.queryTabHintChrome(density)
	if size <= 0 {
		return
	}
	last := props.Lines[len(props.Lines)-1]
	attachQueryTabHint(props, launcherview.LauncherQueryTabHint{
		Visible: true, Label: formatHotkeyLabels("tab")[0],
		X: last.TextWidth + measure(props.CompletionSuffix) + gap, Width: size, Height: size,
		Line: len(props.Lines) - 1,
	})
}

// queryMenuEnablement is the Cut/Copy/Paste/Select All snapshot for the launcher query menu.
type queryMenuEnablement struct {
	canCut, canCopy, canPaste, canSelectAll bool
}

func computeQueryMenuEnablement(state woxui.TextEditingState, canFocus bool) queryMenuEnablement {
	hasSelection := !state.Selection.Collapsed()
	return queryMenuEnablement{
		canCut: hasSelection && canFocus, canCopy: hasSelection && canFocus,
		canPaste: canFocus, canSelectAll: state.Text != "" && canFocus,
	}
}

// openQueryContextMenu shows Cut/Copy/Paste/Select All above the launcher query editor.
func (a *App) openQueryContextMenu(windowPos woxui.Point, theme woxcomponent.Theme) {
	if a == nil || a.host == nil || !a.queryCanFocus() {
		return
	}
	state := a.querySession.editor.State()
	en := computeQueryMenuEnablement(state, true)
	owner := launcherview.LauncherQueryInputKey
	var token uint64
	clear := func() {
		a.host.ClearOverlay(owner, token)
	}
	menu := woxcomponent.BuildTextEditContextMenu(woxcomponent.TextEditContextMenuProps{
		ID: "launcher.query.menu", Theme: theme.Controls,
		CanCut: en.canCut, CanCopy: en.canCopy, CanPaste: en.canPaste, CanSelectAll: en.canSelectAll,
		OnAction: func(action woxcomponent.TextEditContextAction) {
			clear()
			live := computeQueryMenuEnablement(a.querySession.editor.State(), a.queryCanFocus())
			switch action {
			case woxcomponent.TextEditContextCut:
				if !live.canCut {
					return
				}
				_ = a.queryViewClipboardCut()
			case woxcomponent.TextEditContextCopy:
				if !live.canCopy {
					return
				}
				if selected := a.querySession.editor.SelectedText(); selected != "" {
					_ = clipboard.WriteText(selected)
				}
			case woxcomponent.TextEditContextPaste:
				if !live.canPaste {
					return
				}
				_ = a.queryViewClipboardPaste()
			case woxcomponent.TextEditContextSelectAll:
				if !live.canSelectAll {
					return
				}
				a.querySession.selectEntireQuery()
				a.refreshQueryContextMenuIfStale(theme)
				_ = a.window.Invalidate()
			}
		},
	})
	token = a.host.SetOverlay(owner, woxcomponent.PlaceTextEditContextMenu(a.host.FrameSize(), windowPos, string(owner), menu, clear))
	a.querySession.queryMenuAnchor = windowPos
	a.querySession.queryMenuEnablement = en
	a.querySession.queryMenuTheme = theme
}

// refreshQueryContextMenuIfStale rebuilds the query menu when selection or focus enablement changed.
func (a *App) refreshQueryContextMenuIfStale(theme woxcomponent.Theme) {
	if a == nil || a.host == nil || a.host.OverlayOwner() != launcherview.LauncherQueryInputKey {
		return
	}
	if !a.queryCanFocus() {
		a.host.ClearOverlay(launcherview.LauncherQueryInputKey, 0)
		return
	}
	if theme == (woxcomponent.Theme{}) {
		theme = a.querySession.queryMenuTheme
	}
	next := computeQueryMenuEnablement(a.querySession.editor.State(), true)
	if next == a.querySession.queryMenuEnablement && theme == a.querySession.queryMenuTheme {
		return
	}
	a.openQueryContextMenu(a.querySession.queryMenuAnchor, theme)
}

func (a *App) queryViewClipboardCut() error {
	a.querySession.selectTouchedQueryBlocks()
	if a != nil && a.querySession.queryHintEditorState.allSelected {
		if err := clipboard.WriteText(a.querySession.query.QueryText); err != nil {
			return err
		}
		a.querySession.replaceWholeQueryHint("")
		return nil
	}
	if a == nil || !a.queryCanFocus() {
		return nil
	}
	previousText := a.querySession.editor.State().Text
	selected := a.querySession.editor.SelectedText()
	if selected != "" {
		_ = clipboard.WriteText(selected)
		if a.querySession.editor.DeleteSelection() {
			a.applyQueryTextChangeLocked(a.querySession.editor.State().Text)
		}
	}
	_ = a.window.InvalidateInteractive()
	a.previews.reconcileSelectedPreview()
	if err := a.sendCurrentQuery(); err != nil {
		util.GetLogger().Warn(a.lifecycleCtx, "send query after cut failed: "+diagnostic.ErrorKind(err))
	}
	a.resizeLauncherForQueryLineChange(previousText)
	return nil
}

// setQueryText applies an accessibility or automation value through the normal query pipeline.
// Replacing the launcher query must drop the previous result's Action Panel. Typing does that
// when the query box takes focus; SetValue does not move focus, so close it here as well.
func (a *App) setQueryText(value string) error {
	a.deactivateQueryForms()
	a.actions.hideActionPanel()
	previousText := a.querySession.editor.State().Text
	value = normalizeQueryNewlines(value)
	a.querySession.rememberQueryHint()
	a.querySession.editor.SetText(value, false)
	a.applyQueryTextChangeLocked(value)
	a.previews.reconcileSelectedPreview()
	_ = a.window.InvalidateInteractive()
	a.resizeLauncherForQueryLineChange(previousText)
	return a.sendCurrentQuery()
}

func (a *App) placeQueryCaret(point woxui.Point, style woxui.TextStyle, lineHeight float32) {
	a.querySession.queryHintEditorState.allSelected = false
	a.actions.hideActionPanel()
	a.deactivateQueryForms()
	a.clearShellSelection()
	text := a.querySession.editor.State().Text
	offset := a.queryOffsetAt(text, point, style, lineHeight)
	a.querySession.editor.SetCaret(offset)
	_ = a.window.Invalidate()
}

// queryOffsetAt maps an editor position to a rune offset using line selection and per-rune midpoints.
func (a *App) queryOffsetAt(text string, point woxui.Point, style woxui.TextStyle, lineHeight float32) int {
	lines := queryRuneLines([]rune(text))
	lineIndex := min(len(lines)-1, max(0, int(point.Y/lineHeight)))
	line := lines[lineIndex]
	runes := line.runes
	offset := len(runes)
	previousWidth := float32(0)
	for index := 1; index <= len(runes); index++ {
		metrics, _ := a.window.MeasureText(string(runes[:index]), style)
		if point.X < (previousWidth+metrics.Size.Width)*0.5 {
			offset = index - 1
			break
		}
		previousWidth = metrics.Size.Width
	}
	return line.start + offset
}

type queryRuneLine struct {
	start int
	runes []rune
}

// queryRuneLines keeps absolute rune offsets while splitting explicit query newlines.
func queryRuneLines(runes []rune) []queryRuneLine {
	lines := make([]queryRuneLine, 0, 1+strings.Count(string(runes), "\n"))
	start := 0
	for index, current := range runes {
		if current == '\n' {
			lines = append(lines, queryRuneLine{start: start, runes: runes[start:index]})
			start = index + 1
		}
	}
	return append(lines, queryRuneLine{start: start, runes: runes[start:]})
}

// queryDisplayLines prepares complete line geometry for the retained scroll viewport.
func queryDisplayLines(runes []rune, selectionStart, selectionEnd, focus, compositionStart, compositionLength int, measure func(string) float32) ([]launcherview.LauncherQueryLine, int, float32, int, float32, float32, float32) {
	runeLines := queryRuneLines(runes)
	caretAbsoluteLine := len(runeLines) - 1
	for index, line := range runeLines {
		if focus <= line.start+len(line.runes) {
			caretAbsoluteLine = index
			break
		}
	}
	lines := make([]launcherview.LauncherQueryLine, 0, len(runeLines))
	caretLine, caretWidth := caretAbsoluteLine, float32(0)
	compositionLine, compositionX, compositionWidth := 0, float32(0), float32(0)
	textWidth := float32(0)
	for index, line := range runeLines {
		lineEnd := line.start + len(line.runes)
		displayLine := launcherview.LauncherQueryLine{Text: string(line.runes)}
		selectedStart := max(line.start, selectionStart)
		selectedEnd := min(lineEnd, selectionEnd)
		if selectedStart < selectedEnd {
			displayLine.PrefixWidth = measure(string(runes[line.start:selectedStart]))
			displayLine.SelectedWidth = measure(string(runes[selectedStart:selectedEnd]))
		}
		displayLine.TextWidth = measure(displayLine.Text)
		lines = append(lines, displayLine)
		textWidth = max(textWidth, displayLine.TextWidth)
		if focus >= line.start && (focus <= lineEnd || index == len(runeLines)-1) {
			caretLine = index
			caretWidth = measure(string(runes[line.start:min(focus, lineEnd)]))
		}
		if compositionStart >= line.start && compositionStart <= lineEnd {
			compositionLine = index
			compositionX = measure(string(runes[line.start:compositionStart]))
			compositionWidth = measure(string(runes[compositionStart:min(len(runes), compositionStart+compositionLength)]))
		}
	}
	return lines, caretLine, caretWidth, compositionLine, compositionX, compositionWidth, textWidth
}

// visiblePreviewResult keeps the pane and the row affordances in sync when
// the selected result has no preview or a plugin supplies its own preview.
func (s *viewSnapshot) visiblePreviewResult() *queryResult {
	result := s.pluginPreview
	if result == nil && s.selected >= 0 && s.selected < len(s.results) {
		result = &s.results[s.selected]
	}
	if result == nil || !launcherPreviewVisible(s.layout, result.Preview) {
		return nil
	}
	return result
}

func (a *App) buildContent(snapshot viewSnapshot, width, height, imageScale, underlayHeight float32) (child woxwidget.Widget) {
	if snapshot.palette.effects != nil {
		defer func() { child = snapshot.palette.scope("Results", child) }()
	}
	if len(snapshot.results) == 0 && snapshot.pluginPreview == nil {
		// A query that finished with nothing still has to report completion. Dropping the
		// status node made "results pending" and "finished empty" indistinguishable to
		// automation, so waiting for completion could only ever succeed on a non-empty
		// result set, and callers had to guess by treating a missing node as settled.
		state := snapshot.emptyState
		if snapshot.queryLoading && !snapshot.show.HideResults && !snapshot.show.HideQueryBox {
			state = launcherview.LauncherEmptyState{Title: "i18n:ui_query_searching"}
		}
		theme := snapshot.palette.componentTheme()
		theme.Controls.DensityScale = snapshot.densityMetrics.normalized().scale
		state.Title = a.language.translate(state.Title)
		return launcherview.LauncherResultsMessage(state, snapshot.queryComplete, width, height, theme)
	}
	result := snapshot.visiblePreviewResult()
	if result == nil {
		if snapshot.show.HideResults {
			return launcherview.WrapLauncherResultsStatus(snapshot.queryComplete, woxwidget.Container{Width: width, Height: height})
		}
		return a.buildResults(snapshot, width, height, imageScale, underlayHeight)
	}
	ratio := launcherPreviewRatio(snapshot.layout, snapshot.chatFullscreen || snapshot.webViewFullscreen || snapshot.terminalFullscreen)
	if ratio <= 0 {
		preview := a.buildPreviewSection(*result, snapshot, width, height, imageScale)
		if launcherChromeHidden(snapshot.show, snapshot.chatFullscreen) && a.remotePreview.resolvePreview(result.Preview).PreviewType != "chat" && !launcherPreviewTitleBarVisible(snapshot) {
			label := a.language.translate("i18n:ui_close")
			if strings.TrimSpace(label) == "" || label == "i18n:ui_close" {
				label = "Close"
			}
			return launcherview.PreviewHoverClose(launcherview.PreviewHoverCloseProps{
				Width: width, Height: height, Child: preview, Label: label, Theme: snapshot.palette.componentTheme(), OnTooltip: a.previews.setPreviewTooltip,
				OnClose: a.closePreviewWindow,
			})
		}
		return wrapPreviewOnlyResults(snapshot, preview)
	}
	if ratio >= 1 {
		return a.buildResults(snapshot, width, height, imageScale, underlayHeight)
	}
	splitX := width * ratio
	previewWidth := width - splitX
	return launcherview.LauncherSplitContentView(
		splitX, a.buildResults(snapshot, splitX, height, imageScale, underlayHeight),
		previewWidth, a.buildPreviewSection(*result, snapshot, previewWidth, height, imageScale),
	)
}

// wrapPreviewOnlyResults keeps query-complete and selected-result automation IDs when the list pane is hidden.
func wrapPreviewOnlyResults(snapshot viewSnapshot, preview woxwidget.Widget) woxwidget.Widget {
	if snapshot.selected >= 0 && snapshot.selected < len(snapshot.results) {
		result := snapshot.results[snapshot.selected]
		preview = woxwidget.Semantics{
			Key: woxwidget.Key("launcher-result-key-" + result.ID), AutomationID: "launcher.result." + result.ID,
			Role: woxui.AccessibilityRoleListItem, Label: result.Title, Description: result.SubTitle, Value: result.Title, Selected: true,
			LiveRegion: woxui.AccessibilityLiveRegionPolite, Child: preview,
		}
	}
	return launcherview.WrapLauncherResultsStatus(snapshot.queryComplete, preview)
}

// launcherPreviewVisible mirrors Flutter's grid preview exceptions for system-owned guidance.
func launcherPreviewVisible(layout queryLayout, preview queryPreview) bool {
	if preview.PreviewData == "" || launcherPreviewRatio(layout, false) >= 1 {
		return false
	}
	if layout.GridLayout == nil {
		return true
	}
	switch preview.PreviewType {
	case "query_requirement_settings", "trigger_keyword_conflict", plugin.WoxPreviewTypeHotkeyOverview:
		return true
	default:
		return false
	}
}

func launcherChromeHidden(show showAppParams, chatFullscreen bool) bool {
	return chatFullscreen || show.HideQueryBox && show.HideToolbar
}

// launcherPreviewRatio keeps chat query layout separate from explicit fullscreen input mode.
func launcherPreviewRatio(layout queryLayout, chatFullscreen bool) float32 {
	ratio := float32(0.4)
	if layout.ResultPreviewWidthRatio != nil && *layout.ResultPreviewWidthRatio >= 0 && *layout.ResultPreviewWidthRatio <= 1 {
		ratio = float32(*layout.ResultPreviewWidthRatio)
	}
	if layout.ChatMode || chatFullscreen {
		return 0
	}
	return ratio
}

// launcherListPadding assigns each gutter once. A toolbar owns the bottom edge;
// AppPaddingBottom is only needed when results themselves end the window.
func launcherListPadding(palette uiPalette, show showAppParams) woxwidget.Insets {
	padding := palette.resultContainerPadding
	padding.Left += palette.appPadding.Left
	padding.Right += palette.appPadding.Right
	if show.QueryBoxAtBottom && !show.HideQueryBox {
		padding.Top += palette.appPadding.Top
	} else if show.HideToolbar {
		padding.Bottom += palette.appPadding.Bottom
	}
	return padding
}

func (a *App) buildResults(snapshot viewSnapshot, width, height, imageScale, underlayHeight float32) woxwidget.Widget {
	if snapshot.actionPanel {
		// Reserve the hover color for the inactive selection. Keep the controller's
		// pointer state intact so closing the panel restores hover without a move.
		snapshot.hoveredResult = -1
	}
	a.resultList.pruneRetainedResultIcons(snapshot.results, snapshot.resultsRevision)
	if snapshot.layout.GridLayout != nil {
		return a.buildGridResults(snapshot, width, height, imageScale, underlayHeight)
	}
	densityMetrics := snapshot.densityMetrics.normalized()
	rowHeight := densityMetrics.resultRowHeight(snapshot.palette)
	groupHeight := densityMetrics.groupHeaderHeight()
	containerPadding := launcherListPadding(snapshot.palette, snapshot.show)
	// A result can arrive before the native resize. Fit the gutters into the
	// remaining space even when the query and toolbar consume the whole frame.
	containerPadding.Top = min(containerPadding.Top, height)
	containerPadding.Bottom = min(containerPadding.Bottom, height-containerPadding.Top)
	height = max(0, height-containerPadding.Top-containerPadding.Bottom)
	rowPadding := snapshot.palette.resultItemPadding
	rowPadding.Left += densityMetrics.scaled(5)
	rowPadding.Right += densityMetrics.scaled(5)
	tailLayoutWidth := max(float32(0), width-containerPadding.Left-containerPadding.Right-snapshot.palette.resultItemPadding.Left-snapshot.palette.resultItemPadding.Right)
	contentHeight := listResultsContentHeight(snapshot.results, 0, 0, rowHeight, groupHeight, resultRowGap)
	scroll := resolveResultScroll(snapshot.results, nil, snapshot.selected, width, height, contentHeight, snapshot.resultScroll, snapshot.resultScrollDetached, snapshot.palette, snapshot.densityMetrics)
	a.resultList.rememberResolvedResultScroll(snapshot, scroll)
	viewport := quickSelectViewport{offset: scroll.offset, height: height, rowHeight: rowHeight, groupHeight: groupHeight, gap: resultRowGap}
	if snapshot.homepageViewport != nil {
		viewport = *snapshot.homepageViewport
	}
	a.quickSelect.rememberQuickSelectViewport(viewport)
	offset := scroll.offset
	var start, end int
	if hp := snapshot.homepageViewport; hp != nil {
		// Inline homepage results share the outer homepage scroll viewport, so virtualize
		// against that visible window rather than the expanded full-list height.
		start, end = visibleListResultRange(snapshot.results, hp.offset, hp.height, hp.topPadding, rowHeight, groupHeight, resultRowGap)
	} else {
		paintHeight := height + underlayHeight + containerPadding.Bottom
		start, end = visibleListResultRange(snapshot.results, offset, paintHeight, 0, rowHeight, groupHeight, resultRowGap)
	}
	startOffset := listResultsPrefixHeight(snapshot.results, start, rowHeight, groupHeight, resultRowGap)
	quickSelectVisible := []bool(nil)
	if snapshot.quickSelectMode {
		quickSelectVisible = a.quickSelect.quickSelectVisibleLocked()
	}
	theme := snapshot.palette.componentTheme()
	tailMetrics := theme.ResultTailMetrics(densityMetrics.scale)
	previewClosed := snapshot.visiblePreviewResult() == nil
	homeDir, _ := os.UserHomeDir()
	items := make([]launcherview.LauncherResultItem, 0, end-start)
	for index := start; index < end; index++ {
		result := snapshot.results[index]
		item := launcherview.LauncherResultItem{
			ID: result.ID, Title: result.Title, Group: result.IsGroup,
			Selected: index == snapshot.selected, SelectionInactive: snapshot.actionPanel, Hovered: index == snapshot.hoveredResult,
		}
		if result.IsGroup {
			items = append(items, item)
			continue
		}
		item.ThemeTitle, item.ThemeSubtitle, item.ThemeBackground = resultThemeColors(snapshot.palette.v3, result.SourcePluginID, item.Hovered, item.ActiveSelection())
		item.Subtitle, item.ListSubtitle = result.SubTitle, result.listSubTitle
		item.Tails, item.TailWidth, item.TailHeight = a.resultTailViewProps(result.Tails, tailLayoutWidth, densityMetrics, tailMetrics, imageScale)
		item.TitleTags = fromCoreResultTitleTags(result.TitleTags)
		item.IconShowContainer = result.IconShowContainer
		item.Loading = isLoadingIcon(result.Icon)
		if !item.Loading {
			item.Icon = a.imageForResultRow(result.ID, result.Icon, physicalImageSize(int(densityMetrics.scaled(32)), imageScale), snapshot.palette, item.ActiveSelection())
		}
		if previewClosed && result.Preview.PreviewData != "" {
			item.OnOpenPreview = func() { a.toggleSelectedPreview() }
		}
		if item.Selected && item.OnOpenPreview != nil {
			color := snapshot.palette.resultTail
			if item.ActiveSelection() {
				color = snapshot.palette.selectedTail
			}
			item.PreviewIcon = a.imageForTint(fromCoreImage(icons.Get(icons.ControlPreviewOpen)), &color, physicalImageSize(int(densityMetrics.scaled(20)), imageScale))
			if hotkey := a.previewToggleHotkey(); hotkey != "" {
				item.PreviewTooltip = strings.ReplaceAll(a.language.translate("i18n:ui_preview_open_tooltip"), "{hotkey}", strings.Join(formatHotkeyLabels(hotkey), "+"))
			} else {
				item.PreviewTooltip = a.language.translate("i18n:ui_hotkey_overview_preview_toggle")
			}
		}
		item.QuickSelectNumber = quickSelectNumberFor(snapshot.results, quickSelectVisible, index)
		item.OnHover = func(inside bool) { a.hoverResult(index, inside) }
		item.OnSelect = func() { a.selectManualResult(index) }
		item.OnSecondaryTapDown = func() { a.openResultActionPanel(index) }
		item.OnActivate = func() { a.activateResult(index) }
		item.OnDragStart = func() { a.resultDrag.startResultDrag(index) }
		item.OnTooltip = a.setResultTailTooltip
		items = append(items, item)
	}
	return launcherview.LauncherResultsView(launcherview.LauncherResultsProps{
		Inline: snapshot.homepageViewport != nil, Width: width, Height: height, UnderlayHeight: underlayHeight, ContentHeight: contentHeight, Offset: offset, StartIndex: start, StartOffset: startOffset, RowHeight: rowHeight, GroupRowHeight: groupHeight, RowGap: resultRowGap,
		ContainerPadding: containerPadding, ItemPadding: rowPadding, ItemRadius: snapshot.palette.resultItemRadius, HomeDir: homeDir,
		TailColor: snapshot.palette.resultTail, SelectedTailColor: snapshot.palette.selectedTail, Theme: theme, DensityScale: densityMetrics.scale, Window: a.window, Items: items,
		Complete: snapshot.queryComplete, ScrollDetached: snapshot.resultScrollDetached,
		OnScroll: func(delta float32) { a.resultList.scrollResultsFrom(snapshot.resultScrollDetached, scroll, delta) },
	})
}

func fromCoreResultTitleTags(tags []resultTitleTag) []launcherview.LauncherResultTitleTag {
	converted := make([]launcherview.LauncherResultTitleTag, len(tags))
	for index, tag := range tags {
		converted[index] = launcherview.LauncherResultTitleTag{
			Text: tag.Text, Kind: tag.Kind, Labels: append([]string(nil), tag.Labels...), Tooltip: tag.Tooltip,
			TooltipAgeFormat: tag.TooltipAgeFormat, TooltipSavedAt: tag.TooltipSavedAt,
		}
	}
	return converted
}

// resultTailViewProps resolves tail images and bounds their measured widths before rendering.
func (a *App) resultTailViewProps(tails []resultTail, rowWidth float32, densityMetrics launcherDensityMetrics, tailMetrics woxcomponent.ResultTailMetrics, imageScale float32) ([]launcherview.LauncherResultTail, float32, float32) {
	tailOuterPadding := densityMetrics.scaled(15)
	tailItemPadding := densityMetrics.scaled(10)
	defaultImageSize := densityMetrics.scaled(20)
	style := woxui.TextStyle{Size: densityMetrics.scaled(woxcomponent.TailFontSize)}
	// Keep at least one third of the row available for labels when metadata is wide.
	// The row owns the outer gaps; reserve only the inner tail width here.
	maximum := max(float32(0), rowWidth*2/3-tailOuterPadding)
	maximumTextWidth := max(float32(0), maximum-tailItemPadding)
	textPadding := 2 * tailMetrics.PaddingWithin(maximumTextWidth)
	items := make([]launcherview.LauncherResultTail, 0, len(tails))
	used := float32(0)
	height := float32(0)
	for _, tail := range tails {
		item := launcherview.LauncherResultTail{Text: tail.Text, TextCategory: tail.TextCategory, Tooltip: tail.Tooltip}
		switch tail.Type {
		case "text":
			if strings.HasPrefix(tail.TextColor, "#") {
				item.TextColor = parseThemeColor(tail.TextColor, woxui.Color{})
			}
			if maximumTextWidth <= 0 {
				continue
			}
			metrics, _ := a.window.MeasureText(tail.Text, style)
			// Only the row knows how much space remains after its actions and title tags.
			// Keep the intrinsic width and full text until that final constraint is known.
			item.Width = metrics.Size.Width + textPadding
			item.Height = tailMetrics.Height
		case "image":
			item.Width = defaultImageSize
			item.Height = defaultImageSize
			if tail.ImageWidth != nil && *tail.ImageWidth > 0 {
				item.Width = float32(*tail.ImageWidth)
			}
			if tail.ImageHeight != nil && *tail.ImageHeight > 0 {
				item.Height = float32(*tail.ImageHeight)
			}
			item.Image = a.imageForDimensions(
				tail.Image,
				physicalImageSize(int(math.Ceil(float64(item.Width))), imageScale),
				physicalImageSize(int(math.Ceil(float64(item.Height))), imageScale),
			)
			if item.Image == nil {
				continue
			}
			if text, ok := centeredSVGText(tail.Image, item.Width, item.Height); ok {
				item.ImageText = text.Value
				item.ImageTextColor = text.Color
				item.ImageTextSize = text.Size
			}
		default:
			continue
		}
		used += tailItemPadding + item.Width
		height = max(height, item.Height)
		items = append(items, item)
	}
	return items, min(maximum, used), height
}

// setResultTailTooltip anchors Flutter-style hover help for result tails to the launcher window.
func (a *App) setResultTailTooltip(inside bool, text string, anchor woxui.Rect) {
	a.tooltips.setNativeHoverTooltip(&a.resultList.resultTailTooltipRevision, "go-ui-result-tail", "update result tail tooltip", inside, text, anchor, "top", func() *woxui.Window { return a.window })
}

// listItemRowHeight returns the painted height of one list row.
func listItemRowHeight(result queryResult, rowHeight, groupHeight float32) float32 {
	if result.IsGroup {
		return groupHeight
	}
	return rowHeight
}

// listResultsContentHeight sums mixed result and group extents so the scroll
// surface matches the painted list instead of assuming a uniform row stride.
func listResultsContentHeight(results []queryResult, topPadding, bottomPadding, rowHeight, groupHeight, gap float32) float32 {
	height := topPadding + bottomPadding
	for index, result := range results {
		height += listItemRowHeight(result, rowHeight, groupHeight)
		if index < len(results)-1 {
			height += gap
		}
	}
	return height
}

// listResultOffset is the top of results[index] in list content coordinates.
func listResultOffset(results []queryResult, index int, topPadding, rowHeight, groupHeight, gap float32) float32 {
	return topPadding + listResultsPrefixHeight(results, index, rowHeight, groupHeight, gap)
}

// listResultsPrefixHeight is the offset of results[count] including the gap after
// each skipped row, matching the previous startIndex * (rowHeight + gap) formula.
func listResultsPrefixHeight(results []queryResult, count int, rowHeight, groupHeight, gap float32) float32 {
	height := float32(0)
	limit := min(count, len(results))
	for index := 0; index < limit; index++ {
		height += listItemRowHeight(results[index], rowHeight, groupHeight) + gap
	}
	return height
}

// listVisibleRowCount includes group headers without spending the result budget.
func listVisibleRowCount(results []queryResult, maxResults int) int {
	for index, result := range results {
		if maxResults <= 0 {
			return index
		}
		if !result.IsGroup {
			maxResults--
		}
	}
	return len(results)
}

// visibleResultRange returns the viewport rows plus a small buffer for smooth scrolling.
func visibleResultRange(count int, offset, viewport, topPadding, rowHeight, gap float32) (int, int) {
	return visibleResultRangeAt(count, offset, viewport, topPadding, gap, func(int) float32 { return rowHeight })
}

// visibleListResultRange uses each row's real height so shorter group headers
// do not shift later result indexes in the virtual window.
func visibleListResultRange(results []queryResult, offset, viewport, topPadding, rowHeight, groupHeight, gap float32) (int, int) {
	return visibleResultRangeAt(len(results), offset, viewport, topPadding, gap, func(index int) float32 {
		return listItemRowHeight(results[index], rowHeight, groupHeight)
	})
}

func visibleResultRangeAt(count int, offset, viewport, topPadding, gap float32, heightAt func(int) float32) (int, int) {
	if count <= 0 || heightAt == nil {
		return 0, 0
	}
	firstHeight := heightAt(0)
	if firstHeight <= 0 {
		return 0, 0
	}
	const overscan = 2
	start := 0
	y := topPadding
	for start < count {
		extent := heightAt(start)
		if y+extent > offset {
			break
		}
		y += extent + gap
		start++
	}
	start = max(0, start-overscan)
	end := start
	y = topPadding
	for index := 0; index < start; index++ {
		y += heightAt(index) + gap
	}
	bottom := offset + viewport
	for end < count && y < bottom {
		y += heightAt(end) + gap
		end++
	}
	end = min(count, end+overscan)
	return start, end
}

// resolveResultScroll follows keyboard selection until pointer scrolling takes ownership of the viewport.
func resolveResultScroll(results []queryResult, layout *gridLayout, selected int, width, viewport, content float32, current scrollController, detached bool, palette uiPalette, densityMetrics launcherDensityMetrics) scrollController {
	scroll := current.withGeometry(viewport, content)
	if detached || selected < 0 || selected >= len(results) || viewport <= 0 || content <= viewport {
		return scroll
	}
	rowHeight := densityMetrics.normalized().resultRowHeight(palette)
	groupHeight := densityMetrics.normalized().groupHeaderHeight()
	top := listResultOffset(results, selected, 0, rowHeight, groupHeight, resultRowGap)
	bottom := top + listItemRowHeight(results[selected], rowHeight, groupHeight)
	if layout != nil {
		top, bottom = gridResultVerticalBounds(results, selected, gridLayoutProps(width, layout, densityMetrics))
	} else {
		for index := selected - 1; index >= 0; index-- {
			if results[index].IsGroup {
				if selected-index <= 2 {
					groupTop := listResultOffset(results, index, 0, rowHeight, groupHeight, resultRowGap)
					// Only reveal the group header when the selected row still fits.
					if bottom-groupTop <= viewport {
						top = groupTop
					}
				}
				break
			}
		}
	}
	scroll.ensureVisible(top, bottom)
	return scroll
}

// rememberResolvedResultScroll makes consecutive key moves start from the viewport that was actually rendered.
func (a *resultController) rememberResolvedResultScroll(snapshot viewSnapshot, scroll scrollController) {
	if a.resultsQueryID == snapshot.resultsQueryID && a.layout.Interactions == snapshot.layout.Interactions {
		a.observeResultScroll(scroll)
	}
	if scroll == snapshot.resultScroll {
		return
	}
	if a.resultsQueryID == snapshot.resultsQueryID && a.selected == snapshot.selected && a.resultScroll == snapshot.resultScroll && a.resultScrollDetached == snapshot.resultScrollDetached {
		a.resultScroll = scroll
	}
}

// scrollResultsFrom detaches pointer scrolling from selection-following until selection changes.
func (a *resultController) scrollResultsFrom(snapshotDetached bool, rendered scrollController, delta float32) {
	base := a.resultScroll
	if !snapshotDetached && !a.resultScrollDetached {
		base = rendered
	}
	base.scrollBy(delta)
	a.observeResultScroll(base)
	a.resultScroll = base
	a.resultScrollDetached = true
}

// Use measured logical extents for both lists and grids, including a short first page.
func (a *resultController) observeResultScroll(scroll scrollController) {
	callbacks := a.layout.Interactions
	if callbacks != nil && callbacks.OnScroll != nil && scroll.offset != a.resultScroll.offset {
		callbacks.OnScroll(scroll.offset)
	}
	if callbacks != nil && callbacks.NearEnd != nil && scroll.viewport > 0 && scroll.maxOffset()-scroll.offset <= scroll.viewport/3 {
		callbacks.NearEnd()
	}
}

func (a *App) buildFooter(snapshot viewSnapshot, width, height, imageScale float32) woxwidget.Widget {
	leftLabel := ""
	var leftIcon *woxui.Image
	progress := 0
	hasProgress := false
	indeterminate := false
	showAboutMenu := aboutMenuButtonVisible(snapshot.actionPanel, snapshot.actionPanelPurpose, snapshot.toolbarMsg)
	if snapshot.toolbarMsg != nil && !showAboutMenu {
		leftLabel = snapshot.toolbarMsg.Title
		if image := a.imageForSize(snapshot.toolbarMsg.Icon, physicalImageSize(18, imageScale)); image != nil {
			leftIcon = image
		}
		if snapshot.toolbarMsg.Progress != nil {
			progress = *snapshot.toolbarMsg.Progress
			hasProgress = true
		} else if snapshot.toolbarMsg.Indeterminate {
			indeterminate = true
		}
	}
	var actions []launcherview.LauncherToolbarAction
	var entries []actionPanelEntry
	if snapshot.actionPanel {
		if slices.Contains(snapshot.actionIndices, snapshot.actionSelected) {
			actions = append(actions, launcherview.LauncherToolbarAction{
				ID: "action-panel-select", Label: a.language.translate("i18n:ui_select"), HotkeyLabels: formatHotkeyLabels("enter"),
				Pinned: true, OnTap: a.actions.activateSelectedAction,
			})
		}
		actions = append(actions, launcherview.LauncherToolbarAction{
			ID: launcherview.LauncherToolbarPanelCloseID, Label: a.language.translate("i18n:ui_close"), HotkeyLabels: formatHotkeyLabels("esc"),
			OnTap: func() { a.actions.hideActionPanel() },
		})
	} else {
		entries = a.launcherActionEntries(snapshot.results, snapshot.selected, snapshot.toolbarMsg)
		if snapshot.focusedWidget != nil {
			entries = append(entries, snapshot.focusedWidget.actionPanelEntries(snapshot.focusedWidgetItem)...)
		}
		for _, entry := range toolbarActionEntries(entries, snapshot.toolbarMsg != nil) {
			if a.resultList.refinementPicker.id != "" && toolbarPinnedAction(entry) {
				continue
			}
			label := a.language.translate(entry.Name)
			if strings.TrimSpace(label) == "" {
				continue
			}
			actions = append(actions, launcherview.LauncherToolbarAction{
				ID: "toolbar-action-" + entry.ID, Label: label, HotkeyLabels: formatHotkeyLabels(entry.Hotkey),
				Disabled: entry.Disabled,
				Pinned:   toolbarPinnedAction(entry), OnTap: func() { a.activateActionPanelEntry(entry) },
			})
		}
		if slices.ContainsFunc(entries, func(entry actionPanelEntry) bool { return entry.Source != actionPanelSourceToolbar }) {
			actions = append(actions, launcherview.LauncherToolbarAction{
				ID: "result-toolbar-more", Label: a.language.translate("i18n:toolbar_more_actions"), HotkeyLabels: formatHotkeyLabels(a.actionPanelHotkey()),
				OnTap: a.actions.toggleActionPanel,
			})
		}
	}
	var menuIcon *woxui.Image
	if showAboutMenu {
		toolbarText := snapshot.palette.toolbarText
		menuIcon = a.imageForTint(fromCoreImage(icons.Get(icons.ControlMenuLines)), &toolbarText, physicalImageSize(18, imageScale))
	}
	props := launcherview.LauncherToolbarProps{
		Width: width, Height: height, Padding: snapshot.palette.toolbarPadding, Theme: snapshot.palette.componentTheme(), Window: a.window, DensityScale: snapshot.densityMetrics.scale,
		Label: leftLabel, Icon: leftIcon, Progress: progress, HasProgress: hasProgress, Indeterminate: indeterminate, Actions: actions,
		StatusHotkeyLabels: formatHotkeyLabels(primaryHotkey("t")), StatusInteractive: snapshot.toolbarMsg != nil && len(snapshot.toolbarMsg.Actions) > 0 && !showAboutMenu, StatusActive: snapshot.actionPanel && snapshot.actionPanelPurpose == actionPanelPurposeToolbar, OnStatusTap: a.toggleToolbarPanel,
		MenuVisible: showAboutMenu, MenuActive: snapshot.actionPanel && snapshot.actionPanelPurpose == actionPanelPurposeAbout,
		MenuLabel: a.language.translate("i18n:toolbar_about_menu"), MenuIcon: menuIcon,
		OnMenuTap: a.toggleAboutMenu, OnMenuHoverAt: a.onAboutMenuHover,
		OnDragStart: func() {
			if err := a.window.StartDragging(); err != nil {
				util.GetLogger().Error(util.NewTraceContext(), fmt.Sprintf("start launcher toolbar window drag: %v", err))
			}
		},
	}
	if snapshot.toolbarMsg != nil && !showAboutMenu {
		// This is read by input handlers on the same UI thread as the measured footer layout.
		truncated := launcherview.LauncherToolbarStatusTruncated(props)
		props.StatusInteractive = props.StatusInteractive || truncated || props.StatusActive
		a.toolbar.messageTruncated = launcherview.LauncherToolbarStatusTruncated(props)
		if a.toolbar.messageTruncated {
			for _, entry := range entries {
				if toolbarPanelShortcutMatches(entry.Hotkey) {
					for index := range props.Actions {
						if props.Actions[index].ID == "toolbar-action-"+entry.ID {
							props.Actions[index].HotkeyLabels = nil
						}
					}
				}
			}
		}
	} else {
		a.toolbar.messageTruncated = false
	}
	return launcherview.LauncherToolbarBoundary(props)
}
