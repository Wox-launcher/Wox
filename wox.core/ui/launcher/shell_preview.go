package launcher

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"runtime"
	"strings"
	"unicode/utf8"

	"wox/plugin"
	"wox/plugin/system/shell/interactive"
	woxcomponent "wox/ui/launcher/component"
	launcherview "wox/ui/launcher/view"
	previewview "wox/ui/launcher/view/preview"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
	"wox/util/clipboard"
)

const shellPreviewFocusKey woxwidget.Key = "launcher-shell-preview-input"

type shellPreviewServices interface {
	OpenShellPreview(context.Context, string, interactive.Options, interactive.Size) (*interactive.Session, bool, error)
}

type shellMenuEnablement struct {
	canCopy, canPaste, canSelectAll bool
}

// shellPreviewState owns the active Ghostty viewport binding, search bar, selection, and fullscreen state.
type shellPreviewState struct {
	queryID, resultID string
	previewData       string
	options           interactive.Options
	sessionKey        string
	run               *shellPreviewRun
	lastFrame         *interactive.Frame
	size              interactive.Size
	focusPending      bool
	markedText        string
	pasteTooLarge     bool
	selection         previewview.ShellSelection
	fullscreen        bool
	searchOpen        bool
	searchEditor      *woxui.TextEditor
	caseSensitive     bool
	menuAnchor        woxui.Point
	menuEnablement    shellMenuEnablement
	// cellHeight is the logical row height of the last built grid, used to turn dirty rows into repaint rects.
	cellHeight float32
}

type shellPreviewRun struct {
	cancel        context.CancelFunc
	session       *interactive.Session
	ownedByViewer bool
	frame         *interactive.Frame
	err           error
}

// detachShellRun stops watching the current session and frees it only when owned by the preview viewer.
func (s *shellPreviewState) detachRun() {
	if s.run == nil {
		return
	}
	run := s.run
	s.run = nil
	if run.cancel != nil {
		run.cancel()
	}
	if run.ownedByViewer && run.session != nil {
		run.session.Close()
	}
}

// reconcileShellPreview attaches the viewport to whichever Shell result is currently selected.
func (a *App) reconcileShellPreview(result queryResult) {
	state := &a.shellPreview
	if result.ID == "" || result.Preview.PreviewType != plugin.WoxPreviewTypeShell {
		if state.run == nil && state.resultID == "" && !state.fullscreen && !state.searchOpen {
			return
		}
		wasFullscreen := state.fullscreen
		searchWasOpen := state.searchOpen
		a.closeShellContextMenu()
		state.detachRun()
		size := state.size
		*state = shellPreviewState{size: size}
		if a.host != nil && a.host.HasFocus(shellPreviewFocusKey) {
			a.returnShellFocus()
		} else if searchWasOpen {
			a.restoreQueryTextInput()
		}
		if wasFullscreen {
			_ = a.applyWindowBounds()
		}
		return
	}

	var options interactive.Options
	_ = json.Unmarshal([]byte(result.Preview.PreviewData), &options)

	// Keep the attached Core-owned session alive across 250ms UpdateResult metadata refreshes.
	if state.run != nil && state.run.err == nil && state.run.session != nil && !state.run.ownedByViewer {
		sameLiveSession := options.Mode == interactive.PreviewModeSession &&
			options.SessionID != "" &&
			state.options.SessionID == options.SessionID
		sameInteractive := options.Mode == interactive.PreviewModeInteractive &&
			state.options.Mode == interactive.PreviewModeInteractive &&
			options.SessionID != "" &&
			state.options.SessionID == options.SessionID &&
			state.options.Directory == options.Directory &&
			state.options.Interpreter == options.Interpreter &&
			(state.run.frame == nil || !state.run.frame.Exited)
		if sameLiveSession || sameInteractive {
			state.queryID = result.QueryID
			state.resultID = result.ID
			state.previewData = result.Preview.PreviewData
			state.options = options
			return
		}
	}

	if state.queryID == result.QueryID && state.resultID == result.ID && state.previewData == result.Preview.PreviewData {
		return
	}

	sameRow := state.queryID == result.QueryID && state.resultID == result.ID
	wasFullscreen := state.fullscreen
	searchWasOpen := state.searchOpen
	prevFrame := state.lastFrame
	if state.run != nil && state.run.frame != nil {
		prevFrame = state.run.frame
	}
	a.closeShellContextMenu()
	state.detachRun()

	nextFullscreen := false
	if sameRow {
		nextFullscreen = wasFullscreen
	}
	sessionKey := options.SessionID
	if sessionKey == "" {
		sessionKey = options.HistoryID
	}
	if sessionKey == "" {
		sessionKey = result.ID
	}
	*state = shellPreviewState{
		queryID:     result.QueryID,
		resultID:    result.ID,
		previewData: result.Preview.PreviewData,
		options:     options,
		sessionKey:  sessionKey,
		lastFrame:   prevFrame,
		size:        state.size,
		fullscreen:  nextFullscreen,
	}
	if a.host != nil && a.host.HasFocus(shellPreviewFocusKey) {
		a.returnShellFocus()
	} else if searchWasOpen {
		a.restoreQueryTextInput()
	}
	if wasFullscreen != nextFullscreen {
		_ = a.applyWindowBounds()
	}
	a.attachShellSession(result, options, a.shouldAutoFocusShellPreview(options))
}

// shouldAutoFocusShellPreview reports whether a preview-only window should focus the terminal immediately.
func (a *App) shouldAutoFocusShellPreview(options interactive.Options) bool {
	return a.isPreviewOnlyWindow() && (options.Mode == interactive.PreviewModeInteractive || options.Mode == interactive.PreviewModeSession)
}

// shellPreviewHasLiveInput reports whether a live interactive shell session is attached or starting.
func (a *App) shellPreviewHasLiveInput() bool {
	state := &a.shellPreview
	if state.run == nil || state.run.err != nil {
		return false
	}
	if state.options.Mode != interactive.PreviewModeInteractive && state.options.Mode != interactive.PreviewModeSession {
		return false
	}
	return state.run.frame == nil || (!state.run.frame.Exited && !state.run.frame.ReadOnly)
}

// openShellPreview focuses a live Ghostty session or restarts an exited interactive shell.
func (a *App) openShellPreview(result queryResult) {
	selected, preview, visible := a.previews.selectedPreviewForLifecycle()
	if !visible || selected.QueryID != result.QueryID || selected.ID != result.ID || preview.PreviewType != plugin.WoxPreviewTypeShell {
		return
	}
	var options interactive.Options
	_ = json.Unmarshal([]byte(preview.PreviewData), &options)
	a.attachShellSession(result, options, true)
}

// focusLiveShellPreview moves focus into an active, non-exited Ghostty PTY (e.g. via Tab).
func (a *App) focusLiveShellPreview() bool {
	state := &a.shellPreview
	if state.run == nil || state.run.session == nil || state.run.err != nil {
		return false
	}
	if state.run.frame != nil && (state.run.frame.Exited || state.run.frame.ReadOnly) {
		return false
	}
	if state.searchOpen {
		a.closeShellSearch()
	}
	state.focusPending = true
	if a.host != nil && a.host.RequestFocus(shellPreviewFocusKey) {
		state.focusPending = false
	}
	a.invalidateShellPreview()
	return true
}

// attachShellSession binds the viewport to a Core-owned live session or lightweight static replay.
func (a *App) attachShellSession(result queryResult, options interactive.Options, focus bool) {
	service, ok := a.services.(shellPreviewServices)
	if !ok {
		return
	}
	state := &a.shellPreview
	if state.queryID != result.QueryID || state.resultID != result.ID {
		return
	}
	state.focusPending = focus
	if run := state.run; run != nil && run.err == nil && run.session != nil && (run.frame == nil || !run.frame.Exited) {
		if focus && a.host != nil && a.host.RequestFocus(shellPreviewFocusKey) {
			state.focusPending = false
		}
		a.invalidateShellPreview()
		return
	}

	state.detachRun()
	ctx, cancel := context.WithCancel(a.lifecycleCtx)
	request := &shellPreviewRun{cancel: cancel}
	state.run = request
	state.markedText = ""
	state.pasteTooLarge = false
	state.selection = previewview.ShellSelection{}

	size := state.size
	if size.Columns == 0 {
		size = interactive.DefaultSize()
	}

	// Static previews (idle command / saved command script) need no I/O or process, so render synchronously
	// on the UI thread to prevent a blank frame while typing continuously.
	if options.Mode == interactive.PreviewModeStatic {
		session, err := interactive.NewStatic(options.Text, options.Status, size)
		request.session = session
		request.ownedByViewer = true
		request.err = err
		if session != nil {
			request.frame = session.Frame()
			state.lastFrame = request.frame
		}
		state.focusPending = false
		a.invalidateShellPreview()
		return
	}
	a.invalidateShellPreview()

	util.Go(ctx, "open shell preview", func() {
		session, ownedByViewer, err := service.OpenShellPreview(ctx, a.sessionID, options, size)
		if err != nil && ctx.Err() == nil {
			util.GetLogger().Warn(ctx, fmt.Sprintf("open shell preview: %v", err))
		}
		var sub <-chan struct{}
		var unsub func()
		var initialFrame *interactive.Frame
		if session != nil {
			sub, unsub = session.Subscribe()
			initialFrame = session.Frame()
		}

		attached := false
		dispatchErr := a.runOnUI("attach shell preview", func() {
			if state.run != request || ctx.Err() != nil {
				return
			}
			attached = true
			request.session = session
			request.ownedByViewer = ownedByViewer
			request.err = err
			request.frame = initialFrame
			if initialFrame != nil {
				state.lastFrame = initialFrame
			}
			if err != nil || (initialFrame != nil && (initialFrame.Exited || initialFrame.ReadOnly)) {
				state.focusPending = false
			}
			if session != nil && state.size.Columns > 0 {
				session.Resize(state.size)
			}
			a.invalidateShellPreview()
		})
		if dispatchErr != nil || ctx.Err() != nil || !attached || session == nil {
			if unsub != nil {
				unsub()
			}
			if ownedByViewer && session != nil {
				session.Close()
			}
			cancel()
			return
		}
		defer unsub()
		a.watchShellPreview(ctx, request, session, sub)
	})
}

// watchShellPreview forwards latest Ghostty frames to the UI without owning Core session teardown.
func (a *App) watchShellPreview(ctx context.Context, request *shellPreviewRun, session *interactive.Session, changes <-chan struct{}) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-session.Done():
			frame := session.Frame()
			if frame != nil {
				_ = a.runOnUI("publish final shell frame", func() {
					state := &a.shellPreview
					if state.run != request || ctx.Err() != nil {
						return
					}
					request.frame = frame
					state.lastFrame = frame
					a.invalidateShellPreview()
				})
			}
			return
		case <-changes:
			frame := session.Frame()
			if frame == nil {
				continue
			}
			if err := a.runOnUI("publish shell frame", func() {
				state := &a.shellPreview
				if state.run != request || ctx.Err() != nil || request.frame == frame {
					return
				}
				prevFrame := request.frame
				hadSelection := state.selection.All || state.selection.Anchor != state.selection.End
				if prevFrame == nil || prevFrame.FullText != frame.FullText {
					state.selection = previewview.ShellSelection{}
				}
				request.frame = frame
				state.lastFrame = frame
				if frame.Exited && a.host != nil && a.host.HasFocus(shellPreviewFocusKey) {
					a.returnShellFocus()
				}
				a.invalidateShellFrameChange(prevFrame, frame, hadSelection && state.selection == (previewview.ShellSelection{}))
			}); err != nil {
				return
			}
		}
	}
}

func (a *App) invalidateShellPreview() {
	if a.window != nil {
		_ = a.window.Invalidate()
	}
}

// invalidateShellGrid repaints only the terminal grid. Selection, scroll and blur do not touch the
// results list or toolbar, and a full-window repaint is expensive with software rendering.
func (a *App) invalidateShellGrid() {
	if a.host != nil && a.shellPreview.sessionKey != "" && a.host.InvalidateKey(previewview.TerminalOutputKey(a.shellPreview.sessionKey)) {
		return
	}
	a.invalidateShellPreview()
}

// invalidateShellGridRows repaints only the grid rows minRow..maxRow, which is typically the single
// prompt row while typing.
func (a *App) invalidateShellGridRows(minRow, maxRow int) {
	state := &a.shellPreview
	if a.host != nil && state.sessionKey != "" && state.cellHeight > 0 {
		// The width is clamped to the grid by InvalidateKeyRect.
		local := woxui.Rect{Y: float32(minRow) * state.cellHeight, Width: 1 << 20, Height: float32(maxRow-minRow+1) * state.cellHeight}
		if a.host.InvalidateKeyRect(previewview.TerminalOutputKey(state.sessionKey), local) {
			return
		}
	}
	a.invalidateShellGrid()
}

// shellFrameDirtyRows returns the inclusive row span whose cells or cursor differ between two
// frames of the same geometry. ok is false when the frames cannot be compared row by row;
// minRow > maxRow means nothing visible changed.
func shellFrameDirtyRows(prev, next *interactive.Frame) (minRow, maxRow int, ok bool) {
	if prev == nil || next == nil || prev.Size != next.Size || len(prev.Cells) != len(next.Cells) || next.Size.Columns <= 0 {
		return 0, 0, false
	}
	columns := next.Size.Columns
	rows := len(next.Cells) / columns
	minRow, maxRow = rows, -1
	mark := func(row int) {
		if row < 0 || row >= rows {
			return
		}
		minRow, maxRow = min(minRow, row), max(maxRow, row)
	}
	for row := 0; row < rows; row++ {
		start, end := row*columns, (row+1)*columns
		for index := start; index < end; index++ {
			if prev.Cells[index] != next.Cells[index] {
				mark(row)
				break
			}
		}
	}
	if prev.CursorColumn != next.CursorColumn || prev.CursorRow != next.CursorRow || prev.CursorVisible != next.CursorVisible {
		mark(prev.CursorRow)
		mark(next.CursorRow)
	}
	return minRow, maxRow, true
}

// invalidateShellFrameChange picks the smallest repaint for a newly published frame. Status,
// search and exit changes alter the footer, so they still repaint the whole preview.
func (a *App) invalidateShellFrameChange(prev, next *interactive.Frame, selectionCleared bool) {
	if prev == nil || prev.Status != next.Status || prev.Exited != next.Exited || prev.ReadOnly != next.ReadOnly ||
		prev.PasteBlocked != next.PasteBlocked || prev.SearchTotal != next.SearchTotal || prev.SearchIndex != next.SearchIndex ||
		(prev.Err != nil) != (next.Err != nil) {
		a.invalidateShellPreview()
		return
	}
	if selectionCleared {
		a.invalidateShellGrid()
		return
	}
	minRow, maxRow, ok := shellFrameDirtyRows(prev, next)
	switch {
	case !ok:
		a.invalidateShellGrid()
	case minRow <= maxRow:
		a.invalidateShellGridRows(minRow, maxRow)
	}
}

func (a *App) returnShellFocus() {
	a.shellPreview.focusPending = false
	a.shellPreview.markedText = ""
	if a.host != nil {
		a.host.RequestFocus(launcherview.LauncherQueryInputKey)
	}
	a.restoreQueryTextInput()
	a.invalidateShellPreview()
}

func (a *App) shellViewportProps(theme woxcomponent.Theme, width, height, scale, barHeight float32) (previewview.ShellPreviewProps, interactive.Size) {
	style := woxui.TextStyle{Size: theme.Controls.Scaled(woxcomponent.PreviewCodeFontSize), Family: woxui.FontFamilyMonospace}
	if strings.TrimSpace(a.generalSettings.Data().AppFontFamily) != "" {
		style.Family = woxui.FontFamilyUI
	}
	var measure func(string, woxui.TextStyle) (woxui.TextMetrics, error)
	if a.window != nil {
		measure = a.window.MeasureText
	}
	cellWidth, cellHeight := shellCellMetrics(style, measure)
	padding := theme.Controls.Scaled(8)
	bottomInset := barHeight
	if bottomInset <= 0 {
		bottomInset = padding
	}
	size, cellWidth, cellHeight := shellGridMetrics(width-2*padding, height-bottomInset-padding, cellWidth, cellHeight, scale)
	return previewview.ShellPreviewProps{
		Width: width, Height: height, Padding: padding, BarHeight: barHeight, Theme: theme,
		CellWidth: cellWidth, CellHeight: cellHeight, Style: style, FocusKey: shellPreviewFocusKey,
	}, size
}

func shellCellMetrics(style woxui.TextStyle, measure func(string, woxui.TextStyle) (woxui.TextMetrics, error)) (width, height float32) {
	width, height = style.Size*0.61, style.Size*1.35
	if measure == nil {
		return width, height
	}
	samples := []struct {
		text    string
		columns float32
	}{{"M", 1}, {"W", 1}, {"@", 1}, {"界", 2}}
	if style.Family == woxui.FontFamilyMonospace {
		samples = samples[:1]
	}
	var measuredWidth float32
	for _, sample := range samples {
		if metrics, err := measure(sample.text, style); err == nil {
			measuredWidth = max(measuredWidth, metrics.Size.Width/sample.columns)
			height = max(height, metrics.Size.Height)
		}
	}
	if measuredWidth > 0 {
		width = max(1, measuredWidth)
	}
	return width, height
}

// buildShellPreview paints the unified Ghostty surface, status/help bar, Find bar, and Fullscreen toggle.
func (a *App) buildShellPreview(result queryResult, theme woxcomponent.Theme, width, height, scale float32, fullBleed bool) woxwidget.Widget {
	state := &a.shellPreview
	searchHeight := float32(0)
	if state.searchOpen {
		searchHeight = 58
	}
	openLabel := a.language.translate("i18n:plugin_shell_interactive_open")
	reopenText := a.language.translate("i18n:plugin_shell_interactive_reopen")
	helpText := a.language.translate("i18n:plugin_shell_interactive_keys")
	onOpen := func() { a.openShellPreview(result) }

	isInteractiveMode := state.options.Mode == interactive.PreviewModeInteractive
	if state.queryID != result.QueryID || state.resultID != result.ID {
		rowHeight := float32(0)
		if !fullBleed {
			rowHeight = theme.Controls.Scaled(34)
		}
		barHeight := rowHeight + searchHeight
		props, _ := a.shellViewportProps(theme, width, height, scale, barHeight)
		state.cellHeight = props.CellHeight
		props.SessionKey = state.sessionKey
		props.Open, props.Reopen, props.Help, props.OnOpen = openLabel, reopenText, helpText, onOpen
		if isInteractiveMode {
			props.AutomationID, props.Label, props.Interactive = "shell-interactive-screen", openLabel, true
		} else {
			props.AutomationID, props.Label = "launcher.preview.terminal.output", state.options.Command
			if props.Label == "" {
				props.Label = result.Title
			}
			props.Interactive = state.options.Mode == interactive.PreviewModeSession
		}
		props.Frame = state.lastFrame
		var fallbackOpts interactive.Options
		_ = json.Unmarshal([]byte(result.Preview.PreviewData), &fallbackOpts)
		fallbackStatus := fallbackOpts.Status
		fallbackLabel := a.shellStatusLabel(fallbackStatus)
		if fallbackOpts.Mode == interactive.PreviewModeInteractive {
			fallbackLabel = props.Help
		}
		if barHeight > 0 {
			props.Footer = previewview.ShellOutputToolbar(previewview.ShellOutputToolbarProps{
				Width: max(float32(0), width-2*props.Padding), RowHeight: rowHeight, SearchHeight: searchHeight, Theme: theme, Window: a.window,
				SessionID: state.sessionKey, Status: fallbackStatus, StatusLabel: fallbackLabel,
				Fullscreen: state.fullscreen, HideActions: fullBleed,
				SearchHotkey:     strings.Join(formatHotkeyLabels(primaryHotkey("shift+f")), "+"),
				FullscreenHotkey: strings.Join(formatHotkeyLabels(primaryHotkey("b")), "+"),
				OnOpenSearch:     a.openShellSearch, OnToggleFullscreen: a.toggleShellFullscreen,
				OnTagHover: a.previews.setPreviewTooltip,
			})
		}
		return previewview.ShellPreviewView(props)
	}

	status := state.options.Status
	matchCount := 0
	matchIndex := -1
	var frame *interactive.Frame
	errText := ""
	if run := state.run; run != nil {
		frame = run.frame
		if frame == nil && run.err == nil {
			frame = state.lastFrame
		}
		if run.frame != nil {
			if run.frame.Status != "" {
				status = run.frame.Status
			}
			matchCount = run.frame.SearchTotal
			matchIndex = run.frame.SearchIndex
		}
		if run.err != nil {
			errText = a.language.translate("i18n:plugin_shell_interactive_failed")
		} else if isInteractiveMode && run.frame != nil && run.frame.Err != nil {
			errText = a.language.translate("i18n:plugin_shell_interactive_exited")
		}
		if run.frame != nil && run.frame.PasteBlocked {
			helpText = a.language.translate("i18n:plugin_shell_interactive_paste_blocked")
		}
	}
	if state.pasteTooLarge {
		helpText = a.language.translate("i18n:plugin_shell_interactive_paste_large")
	}

	statusLabel := helpText
	reopenLabel := ""
	if isInteractiveMode {
		if frame != nil && frame.Exited {
			reopenLabel = reopenText
			if errText != "" {
				statusLabel = errText
			} else {
				statusLabel = a.language.translate("i18n:plugin_shell_interactive_exited")
			}
		}
	} else {
		statusLabel = a.shellStatusLabel(status)
	}

	// Preview-only windows omit the idle hint and action strip; only search or
	// exited/error states claim bottom chrome so the terminal fills the window.
	showStatusRow := !fullBleed || reopenLabel != "" || errText != "" || state.pasteTooLarge || (frame != nil && frame.PasteBlocked)
	rowHeight := float32(0)
	if showStatusRow {
		rowHeight = theme.Controls.Scaled(34)
	}
	barHeight := rowHeight + searchHeight
	props, size := a.shellViewportProps(theme, width, height, scale, barHeight)
	state.cellHeight = props.CellHeight
	props.SessionKey = state.sessionKey
	props.Open, props.Reopen, props.Help, props.OnOpen = openLabel, reopenText, helpText, onOpen
	props.Frame, props.Error = frame, errText
	if isInteractiveMode {
		props.AutomationID, props.Label, props.Interactive = "shell-interactive-screen", openLabel, true
	} else {
		props.AutomationID, props.Label = "launcher.preview.terminal.output", state.options.Command
		if props.Label == "" {
			props.Label = result.Title
		}
		props.Interactive = state.options.Mode == interactive.PreviewModeSession
	}
	if state.size != size {
		state.size = size
		if state.run != nil && state.run.session != nil {
			state.run.session.Resize(size)
		}
	}

	if barHeight > 0 {
		var searchEditing woxui.TextEditingState
		if state.searchEditor != nil {
			searchEditing = state.searchEditor.State()
		}
		toolbarWidth := max(float32(0), width-2*props.Padding)
		props.Footer = previewview.ShellOutputToolbar(previewview.ShellOutputToolbarProps{
			Width: toolbarWidth, RowHeight: rowHeight, SearchHeight: searchHeight, Theme: theme, Window: a.window,
			SessionID: state.sessionKey, Status: status, StatusLabel: statusLabel,
			ReopenLabel: reopenLabel, OnReopen: props.OnOpen,
			SearchEditing: searchEditing, SearchOpen: state.searchOpen, CaseSensitive: state.caseSensitive,
			Fullscreen: state.fullscreen, HideActions: fullBleed, MatchCount: matchCount, MatchIndex: matchIndex,
			SearchHotkey:     strings.Join(formatHotkeyLabels(primaryHotkey("shift+f")), "+"),
			FullscreenHotkey: strings.Join(formatHotkeyLabels(primaryHotkey("b")), "+"),
			OnOpenSearch:     a.openShellSearch, OnCloseSearch: a.closeShellSearch,
			OnSetSearch: a.setShellSearchQuery, OnSearchChanged: func(value string) { _ = a.setShellSearchQuery(value) },
			OnSearchKey: a.onShellPreviewShortcutKey, OnMoveSearch: a.moveShellSearch,
			OnToggleSearchCase: a.toggleShellSearchCase, OnToggleFullscreen: a.toggleShellFullscreen,
			OnTagHover: a.previews.setPreviewTooltip,
		})
	}

	props.MarkedText, props.Selection = state.markedText, state.selection
	props.OnKey = a.onShellPreviewKey
	props.OnText = a.onShellPreviewText
	props.OnFocus = func() {
		if a.host != nil {
			a.host.RequestFocus(shellPreviewFocusKey)
		}
	}
	props.OnBlur = func() { state.markedText = ""; a.invalidateShellGrid() }
	props.OnSelect = func(index int, extend bool) {
		state.selection.All = false
		if !extend {
			state.selection.Anchor = index
		}
		state.selection.End = index
		a.refreshShellContextMenuIfStale()
		a.invalidateShellGrid()
	}
	props.OnSelectWord = func(index int) {
		if props.Frame == nil {
			return
		}
		state.selection.All = false
		state.selection.Anchor, state.selection.End = previewview.ShellWordCellRange(props.Frame, index)
		a.refreshShellContextMenuIfStale()
		a.invalidateShellGrid()
	}
	props.OnSelectLine = func(index int) {
		if props.Frame == nil {
			return
		}
		state.selection.All = false
		state.selection.Anchor, state.selection.End = previewview.ShellLineCellRange(props.Frame, index)
		a.refreshShellContextMenuIfStale()
		a.invalidateShellGrid()
	}
	props.OnCopy = a.copyShellPreviewOutput
	props.OnSelectAll = a.selectAllShellPreview
	props.OnContextMenu = a.openShellContextMenu
	props.OnScroll = func(rows int) {
		state.selection = previewview.ShellSelection{}
		if state.run != nil && state.run.session != nil {
			state.run.session.Scroll(rows)
		}
		a.invalidateShellGrid()
	}
	return previewview.ShellPreviewView(props)
}

func (a *App) shellStatusLabel(status string) string {
	switch status {
	case "running":
		return a.language.translate("i18n:plugin_shell_status_running")
	case "completed":
		return a.language.translate("i18n:plugin_shell_status_success")
	case "failed":
		return a.language.translate("i18n:plugin_shell_status_failed")
	case "killed":
		return a.language.translate("i18n:plugin_shell_status_killed")
	case "idle":
		return a.language.translate("i18n:plugin_shell_enter_to_execute")
	default:
		return ""
	}
}

func shellGridMetrics(width, height, cellWidth, cellHeight, scale float32) (interactive.Size, float32, float32) {
	if scale <= 0 {
		scale = 1
	}
	physicalWidth := max(1, int(math.Ceil(float64(cellWidth*scale))))
	physicalHeight := max(1, int(math.Ceil(float64(cellHeight*scale))))
	cellWidth, cellHeight = float32(physicalWidth)/scale, float32(physicalHeight)/scale
	size := interactive.Size{
		Columns:         min(interactive.MaxColumns, max(1, int(width/cellWidth))),
		Rows:            min(interactive.MaxRows, max(1, int(height/cellHeight))),
		CellWidthPixels: physicalWidth, CellHeightPixels: physicalHeight,
	}
	return size, cellWidth, cellHeight
}

// onShellPreviewKey handles keyboard input when focus is inside a live Ghostty terminal.
func (a *App) onShellPreviewKey(event woxui.KeyEvent) bool {
	state := &a.shellPreview
	if !event.Down || event.Composing {
		return false
	}
	if hotkeyMatches(a.actionPanelHotkey(), event) {
		return a.actions.onActionKey(event)
	}
	if hotkeyMatches(primaryHotkey("shift+f"), event) {
		a.openShellSearch()
		return true
	}
	if hotkeyMatches(primaryHotkey("b"), event) {
		a.toggleShellFullscreen()
		return true
	}
	if event.Key == woxui.KeyEscape && event.Modifiers == 0 {
		if a.isPreviewOnlyWindow() {
			a.closePreviewWindow()
			return true
		}
		a.returnShellFocus()
		return true
	}
	run := state.run
	if run == nil || run.session == nil {
		return false
	}
	ctrl := event.Modifiers&woxui.KeyModifierControl != 0
	alt := event.Modifiers&woxui.KeyModifierAlt != 0
	shift := event.Modifiers&woxui.KeyModifierShift != 0
	meta := event.Modifiers&woxui.KeyModifierMeta != 0
	clipboardShortcut := !alt && (runtime.GOOS == "darwin" && meta && !ctrl || runtime.GOOS != "darwin" && ctrl && shift && !meta)
	if clipboardShortcut && event.Key == "c" {
		if text := shellCopyText(run, state.selection, false); text != "" {
			_ = clipboard.WriteText(text)
		}
		return true
	}
	if run.frame != nil && run.frame.Exited {
		return false
	}
	if clipboardShortcut && event.Key == "v" {
		a.pasteIntoShellPreview()
		return true
	}
	if event.Key == woxui.KeyEscape && event.Modifiers == woxui.KeyModifierShift {
		a.sendShellInput(run.session.Key(interactive.Key{Name: "escape", Repeat: event.Repeat}))
		return true
	}
	name := string(event.Key)
	if name == "" || meta || ctrl && alt || !ctrl && !alt && (utf8.RuneCountInString(name) == 1 || event.Key == woxui.KeySpace) {
		return false
	}
	a.sendShellInput(run.session.Key(interactive.Key{Name: name, Ctrl: ctrl, Alt: alt, Shift: shift, Repeat: event.Repeat}))
	return true
}

// onShellPreviewShortcutKey handles Find, Fullscreen, Copy, and context-menu dismissal while focus is outside the PTY.
func (a *App) onShellPreviewShortcutKey(event woxui.KeyEvent) bool {
	if !event.Down || event.Composing {
		return false
	}
	state := &a.shellPreview
	if state.resultID == "" || state.run == nil {
		return false
	}
	if event.Key == woxui.KeyEscape && a.host != nil && a.host.HasOverlay() && a.host.OverlayOwner() == previewview.TerminalOutputKey(state.sessionKey) {
		a.closeShellContextMenu()
		return true
	}
	if event.Modifiers.HasPrimary() && event.Key == woxui.Key("c") && !a.shellSearchFocused() && a.copyShellPreviewSelection() {
		return true
	}
	if hotkeyMatches(primaryHotkey("shift+f"), event) {
		a.openShellSearch()
		return true
	}
	if hotkeyMatches(primaryHotkey("b"), event) {
		a.toggleShellFullscreen()
		return true
	}
	if !state.searchOpen || !a.shellSearchFocused() {
		return false
	}
	if event.Key == woxui.KeyEscape {
		a.closeShellSearch()
		return true
	}
	if event.Key == woxui.KeyEnter {
		delta := 1
		if event.Modifiers&woxui.KeyModifierShift != 0 {
			delta = -1
		}
		a.moveShellSearch(delta)
		return true
	}
	return false
}

func (a *App) onShellPreviewTextInput(_ woxui.TextInputEvent) bool {
	state := &a.shellPreview
	return state.searchOpen && state.searchEditor != nil && a.shellSearchFocused()
}

func (a *App) shellSearchFocused() bool {
	state := &a.shellPreview
	return a.host != nil && state.searchOpen && a.host.HasFocus(previewview.TerminalSearchInputKey(state.sessionKey))
}

func (a *App) onShellPreviewText(event woxui.TextInputEvent) bool {
	state := &a.shellPreview
	// footerChanged covers the paste warning in the status row; gridChanged only the IME text.
	footerChanged, gridChanged := false, false
	if event.Kind == woxui.TextInputCompose {
		gridChanged = state.markedText != event.Text
		state.markedText = event.Text
	} else {
		gridChanged = state.markedText != ""
		footerChanged = state.pasteTooLarge
		state.markedText = ""
		state.pasteTooLarge = false
		if run := state.run; run != nil && run.session != nil && event.Text != "" && (run.frame == nil || !run.frame.Exited) {
			a.sendShellInput(run.session.Text(event.Text))
		}
	}
	// An ordinary commit is repainted when the PTY echoes it; repainting here as well would draw
	// a frame with no visible change before every echo.
	if footerChanged {
		a.invalidateShellPreview()
	} else if gridChanged {
		a.invalidateShellGrid()
	}
	return true
}

func (a *App) sendShellInput(accepted bool) {
	if accepted {
		return
	}
	if run := a.shellPreview.run; run != nil {
		run.err = fmt.Errorf("shell input was not accepted")
		a.invalidateShellPreview()
	}
}

func (a *App) pasteIntoShellPreview() {
	state := &a.shellPreview
	run := state.run
	if run == nil || run.session == nil || (run.frame != nil && (run.frame.Exited || run.frame.ReadOnly)) {
		return
	}
	text, err := clipboard.ReadText()
	if err != nil || text == "" {
		return
	}
	state.pasteTooLarge = len(text) > interactive.MaxPaste
	a.invalidateShellPreview()
	if state.pasteTooLarge {
		return
	}
	a.sendShellInput(run.session.Paste(text))
}

func (a *App) openShellSearch() {
	state := &a.shellPreview
	if state.resultID == "" || state.run == nil {
		return
	}
	state.searchOpen = true
	if state.searchEditor == nil {
		state.searchEditor = woxui.NewTextEditor("")
	}
	if state.run.session != nil {
		state.run.session.Search(strings.TrimSpace(state.searchEditor.State().Text), state.caseSensitive)
	}
	if a.host != nil {
		a.host.RequestFocus(previewview.TerminalSearchInputKey(state.sessionKey))
	}
	a.updateFormTextInput(true)
	a.invalidateShellPreview()
}

func (a *App) closeShellSearch() {
	state := &a.shellPreview
	state.searchOpen = false
	if state.run != nil && state.run.session != nil {
		state.run.session.Search("", state.caseSensitive)
	}
	if a.isPreviewOnlyWindow() && a.shellPreviewHasLiveInput() {
		a.focusLiveShellPreview()
		return
	}
	a.restoreQueryTextInput()
	a.invalidateShellPreview()
}

func (a *App) setShellSearchQuery(value string) error {
	state := &a.shellPreview
	if !state.searchOpen || state.searchEditor == nil {
		return nil
	}
	state.searchEditor.SetText(value, false)
	if state.run != nil && state.run.session != nil {
		state.run.session.Search(strings.TrimSpace(value), state.caseSensitive)
	}
	a.invalidateShellPreview()
	return nil
}

func (a *App) moveShellSearch(delta int) {
	state := &a.shellPreview
	if !state.searchOpen || state.run == nil || state.run.session == nil {
		return
	}
	state.run.session.MoveSearch(delta)
	a.invalidateShellPreview()
}

func (a *App) toggleShellSearchCase() {
	state := &a.shellPreview
	if !state.searchOpen {
		return
	}
	state.caseSensitive = !state.caseSensitive
	if state.run != nil && state.run.session != nil && state.searchEditor != nil {
		state.run.session.Search(strings.TrimSpace(state.searchEditor.State().Text), state.caseSensitive)
	}
	a.invalidateShellPreview()
}

func (a *App) toggleShellFullscreen() {
	state := &a.shellPreview
	if state.resultID == "" || state.run == nil || a.isPreviewOnlyWindow() {
		return
	}
	state.fullscreen = !state.fullscreen
	_ = a.applyWindowBounds()
	a.invalidateShellPreview()
}

func (a *App) selectAllShellPreview() {
	state := &a.shellPreview
	if state.run == nil || state.run.frame == nil {
		return
	}
	state.selection = previewview.ShellSelection{All: true}
	a.refreshShellContextMenuIfStale()
	a.invalidateShellPreview()
}

func (a *App) copyShellPreviewOutput() {
	state := &a.shellPreview
	if state.run == nil || state.run.frame == nil {
		return
	}
	text := shellCopyText(state.run, state.selection, true)
	if text != "" {
		_ = clipboard.WriteText(text)
	}
}

func (a *App) copyShellPreviewSelection() bool {
	state := &a.shellPreview
	if state.run == nil || state.run.frame == nil {
		return false
	}
	text := shellCopyText(state.run, state.selection, false)
	if text == "" {
		return false
	}
	_ = clipboard.WriteText(text)
	return true
}

// shellCopyText resolves the text to copy. Live frames only hold the viewport, so Select All and
// the no-selection fallback ask the session for the complete scrollback.
func shellCopyText(run *shellPreviewRun, selection previewview.ShellSelection, fallbackAll bool) string {
	if run == nil || run.frame == nil {
		return ""
	}
	fullText := func() string {
		if run.session != nil {
			if text := run.session.FullText(); text != "" {
				return text
			}
		}
		return run.frame.FullText
	}
	if selection.All {
		return fullText()
	}
	if text := previewview.ShellSelectedText(run.frame, selection); text != "" {
		return text
	}
	if fallbackAll {
		return fullText()
	}
	return ""
}

func (a *App) clearShellSelection() {
	state := &a.shellPreview
	if !state.selection.All && state.selection.Anchor == state.selection.End {
		return
	}
	state.selection = previewview.ShellSelection{}
	a.refreshShellContextMenuIfStale()
	a.invalidateShellPreview()
}

func computeShellMenuEnablement(state *shellPreviewState) shellMenuEnablement {
	if state == nil || state.run == nil || state.run.frame == nil {
		return shellMenuEnablement{}
	}
	frame := state.run.frame
	canPaste := !frame.Exited && !frame.ReadOnly
	return shellMenuEnablement{
		canCopy:      previewview.ShellSelectedText(frame, state.selection) != "",
		canPaste:     canPaste,
		canSelectAll: strings.TrimSpace(frame.FullText) != "",
	}
}

func (a *App) openShellContextMenu(windowPos woxui.Point) {
	state := &a.shellPreview
	if a.host == nil || state.run == nil || state.run.frame == nil {
		return
	}
	en := computeShellMenuEnablement(state)
	if !en.canCopy && !en.canPaste && !en.canSelectAll {
		return
	}
	theme := a.appearance.palette.componentTheme()
	owner := previewview.TerminalOutputKey(state.sessionKey)
	var token uint64
	clear := func() {
		a.host.ClearOverlay(owner, token)
	}
	menu := woxcomponent.BuildTextEditContextMenu(woxcomponent.TextEditContextMenuProps{
		ID: "launcher.preview.terminal.menu", Theme: theme.Controls,
		CanCopy: en.canCopy, CanPaste: en.canPaste, CanSelectAll: en.canSelectAll,
		OnAction: func(action woxcomponent.TextEditContextAction) {
			clear()
			live := computeShellMenuEnablement(&a.shellPreview)
			switch action {
			case woxcomponent.TextEditContextCopy:
				if live.canCopy {
					a.copyShellPreviewOutput()
				}
			case woxcomponent.TextEditContextPaste:
				if live.canPaste {
					a.pasteIntoShellPreview()
				}
			case woxcomponent.TextEditContextSelectAll:
				if live.canSelectAll {
					a.selectAllShellPreview()
				}
			}
		},
	})
	token = a.host.SetOverlay(owner, woxcomponent.PlaceTextEditContextMenu(a.host.FrameSize(), windowPos, string(owner), menu, clear))
	state.menuAnchor = windowPos
	state.menuEnablement = en
}

func (a *App) refreshShellContextMenuIfStale() {
	state := &a.shellPreview
	if a.host == nil || state.sessionKey == "" || a.host.OverlayOwner() != previewview.TerminalOutputKey(state.sessionKey) {
		return
	}
	next := computeShellMenuEnablement(state)
	if next == state.menuEnablement {
		return
	}
	a.openShellContextMenu(state.menuAnchor)
}

func (a *App) closeShellContextMenu() {
	state := &a.shellPreview
	if a.host == nil || state.sessionKey == "" {
		return
	}
	a.host.ClearOverlay(previewview.TerminalOutputKey(state.sessionKey), 0)
}
