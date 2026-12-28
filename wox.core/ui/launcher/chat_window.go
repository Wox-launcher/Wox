package launcher

import (
	"fmt"
	"math"
	"runtime"
	"strings"
	"sync"
	"wox/util/screen"

	"wox/common"
	"wox/common/icons"
	woxcomponent "wox/ui/launcher/component"
	launcherview "wox/ui/launcher/view"
	previewview "wox/ui/launcher/view/preview"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
)

const (
	chatWindowRole          = woxui.WindowRoleApplication
	chatWindowDefaultWidth  = float32(900)
	chatWindowDefaultHeight = float32(680)
	chatWindowMinimumWidth  = float32(640)
	chatWindowMinimumHeight = float32(480)
)

var (
	chatWindowIconOnce  sync.Once
	chatWindowIconImage *woxui.Image
)

// chatWindowIcon decodes the 256 px taskbar glyph on first open instead of at package init,
// so sessions that never open the chat window do not keep the raster resident.
func chatWindowIcon() *woxui.Image {
	chatWindowIconOnce.Do(func() {
		chatWindowIconImage, _ = decodeWoxImageWithTint(fromCoreImage(icons.Get(icons.PluginAIChat)), nil, 256)
	})
	return chatWindowIconImage
}

func chatWindowNativeMinSize() woxui.Size {
	return woxui.Size{Width: chatWindowMinimumWidth, Height: chatWindowMinimumHeight}
}

// sidebarMinSize keeps the dedicated chat content readable while its history is open.
func (a *chatWindowController) sidebarMinSize() woxui.Size {
	open := a.chat != nil && a.chat.chatPreview != nil && chatHistoryVisible(a.chat.chatPreview.panel, a.chat.chatPreview.sidebarOpen)
	minimum := chatWindowNativeMinSize()
	minimum.Width = woxcomponent.SidebarMinimumWidth(minimum.Width, chatHistorySidebarWidth, open)
	return minimum
}

// syncSidebarMinSize shares window resizing with other sidebar hosts.
func (a *chatWindowController) syncSidebarMinSize() {
	window := a.chatNativeWindow()
	if window == nil {
		return
	}
	minimum := a.sidebarMinSize()
	if a.chatWindowRestoreFrame.Width > 0 && a.chatWindowRestoreFrame.Width < minimum.Width {
		previous := a.chatWindowRestoreFrame
		a.chatWindowRestoreFrame.Width = minimum.Width
		a.chatWindowRestoreFrame = fitSidebarWindow(a.chatWindowRestoreFrame, previous)
	}
	// Native resize can synchronously render another frame before SetBounds returns.
	previous := a.sidebarMinimumWidth
	a.sidebarMinimumWidth = minimum.Width
	if err := syncSidebarWindow(window, minimum, a.chatWindowMaximized, clampChatWindowBounds, nil); err != nil {
		a.sidebarMinimumWidth = previous
		util.GetLogger().Error(a.lifecycleCtx, fmt.Sprintf("resize chat sidebar: %v", err))
		return
	}
}

func chatOpenWindowHotkey() string { return primaryHotkey("shift+o") }

// requestOpenDedicatedChatWindow pops the current conversation into the single chat window.
func (a *App) requestOpenDedicatedChatWindow() {
	util.Go(a.lifecycleCtx, "open dedicated chat window", func() {
		if err := a.openDedicatedChatWindow(); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, fmt.Sprintf("open dedicated chat window: %v", err))
		}
	})
}

// chatWindowOpen reports whether the dedicated chat window still has a live native instance.
func (a *chatWindowController) chatWindowOpen() bool {
	return a != nil && a.chatView != nil && a.chatView.Lifecycle() != woxui.WindowLifecycleClosed
}

// chatSurfaceVisible is true while launcher chat or the dedicated window can present the conversation.
func (a *App) chatSurfaceVisible() bool {
	return a.visible || a.chatWindow.chatWindowOpen()
}

func (a *chatWindowController) chatNativeWindow() *woxui.Window {
	if !a.chatWindowOpen() {
		return nil
	}
	return a.chatView.Window()
}

func (a *chatWindowController) invalidateChatWindow() {
	if window := a.chatNativeWindow(); window != nil {
		_ = window.Invalidate()
	}
}

// invalidateChatSurfaces refreshes launcher chat and the dedicated window together.
func (a *App) invalidateChatSurfaces() {
	if a.window != nil {
		_ = a.window.Invalidate()
	}
	a.chatWindow.invalidateChatWindow()
}

// chatTextInputWindow routes imperative IME updates to the active input surface.
func (a *App) chatTextInputWindow() *woxui.Window {
	if a.chatWindow.chatWindowFocused || !a.visible {
		if window := a.chatWindow.chatNativeWindow(); window != nil {
			return window
		}
	}
	return a.window
}

// openDedicatedChatWindow creates or focuses the single resizable chat window.
func (a *App) openDedicatedChatWindow() error {
	var openErr error
	if err := a.runOnUI("open dedicated chat window", func() {
		openErr = a.openDedicatedChatWindowLocked()
	}); err != nil {
		return err
	}
	return openErr
}

// openDedicatedChatWindowLocked transfers presentation and input ownership on the UI thread.
func (a *App) openDedicatedChatWindowLocked() error {
	if a.chat.chatPreview == nil {
		return fmt.Errorf("chat is not active")
	}
	managed, err := a.chatWindow.ensureChatWindow()
	if err != nil {
		return err
	}
	a.chat.chatPreview.active = true
	a.chat.chatFullscreen = false
	a.chat.prefetchChatCatalogs()
	a.chat.updateChatTextInput(true)
	if _, err := managed.Show(); err != nil {
		return err
	}
	a.hideLauncherAfterChatPopOut()
	return managed.Window().Invalidate()
}

// hideLauncherAfterChatPopOut leaves the conversation in the dedicated window.
func (a *App) hideLauncherAfterChatPopOut() {
	// Keep attached decorations in the native hide transaction. Suppress
	// synchronous focus loss before retiring their playback and attachment.
	a.visible = false
	a.chat.chatFullscreen = false
	if a.launcher != nil {
		if err := a.launcher.Hide(); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, fmt.Sprintf("hide launcher after chat pop-out: %v", err))
		}
	}
	a.setLauncherVisible(false)
	if a.launcher != nil && a.isPrimary {
		util.Go(a.lifecycleCtx, "notify hidden after chat pop-out", func() {
			if err := a.notifyHidden(); err != nil {
				util.GetLogger().Warn(a.lifecycleCtx, fmt.Sprintf("notify hidden after chat pop-out: %v", err))
			}
		})
	}
}

// ensureChatWindow creates the dedicated chat host once per native lifetime.
func (a *chatWindowController) ensureChatWindow() (*woxui.ManagedWindow, error) {
	if a.windows == nil {
		return nil, fmt.Errorf("window manager is not initialized")
	}
	var managed *woxui.ManagedWindow
	var openErr error
	var fontFamily string
	var isDark bool
	created := false
	if err := woxui.Call(func() {
		if existing := a.chatView; existing != nil && existing.Lifecycle() != woxui.WindowLifecycleClosed {
			managed = existing
			return
		}
		host := woxwidget.NewHost(a.buildChatWindow)
		id := chatWindowID
		if !a.isPrimary {
			// Named launcher sessions must not attach another host to the primary chat window.
			id = a.windowID + ".chat"
		}
		managed, _, openErr = a.windows.Open(id, woxui.WindowOptions{
			Title:               a.chatWindowTitle(),
			Size:                woxui.Size{Width: chatWindowDefaultWidth, Height: chatWindowDefaultHeight},
			MinSize:             a.sidebarMinSize(),
			TitleBarControls:    woxui.TitleBarControls{Height: launcherview.ChatWindowTitleBarHeight, Close: true, Minimize: true, Maximize: true},
			OnMaximizeRequested: a.toggleChatWindowMaximize,
			Role:                chatWindowRole, Icon: chatWindowIcon(), Resizable: true, HideOnBlur: false,
			OnFrame: func(list *woxui.DisplayList, frame woxui.FrameInfo) {
				if a.sidebarMinimumWidth != a.sidebarMinSize().Width {
					a.syncSidebarMinSize()
				}
				host.Frame(list, frame)
			}, OnPointer: host.Pointer,
			OnFocus: func(event woxui.FocusEvent) {
				host.SetWindowFocused(event.Active)
				a.chatWindowFocused = event.Active
				if event.Active {
					a.chat.updateChatTextInput(true)
				}
			},
			OnKey: func(event woxui.KeyEvent) bool {
				return a.dispatchWindowKey(event, host, common.AIChatPluginID, a.requestCloseChatWindow, a.chat.onDedicatedChatKey)
			},
			OnTextInput:      func(event woxui.TextInputEvent) { host.TextInput(event) },
			OnFileDrop:       a.handleChatWindowFileDrop,
			OnCloseRequested: a.requestCloseChatWindow,
			OnClosed: func() {
				host.Dispose()
				a.onChatWindowClosed()
			},
		})
		if openErr == nil {
			host.Attach(managed.Window())
			a.chatView = managed
			a.chatHost = host
			a.chatWindowGeneration++
			fontFamily = a.fontFamily()
			isDark = a.palette().isDark()
			created = true
		}
	}); err != nil {
		return nil, err
	}
	if openErr != nil {
		return nil, openErr
	}
	if !created {
		return managed, nil
	}
	window := managed.Window()
	if err := window.SetAppearance(isDark); err != nil {
		_ = managed.Close()
		return nil, err
	}
	if err := window.SetFontFamily(fontFamily); err != nil {
		_ = managed.Close()
		return nil, err
	}
	if a.chatWindowRestoreFrame.Width > 0 && a.chatWindowRestoreFrame.Height > 0 && !a.chatWindowMaximized {
		bounds := clampChatWindowBounds(a.chatWindowRestoreFrame)
		bounds.Width = max(bounds.Width, a.sidebarMinSize().Width)
		bounds = fitSidebarWindow(bounds, a.chatWindowRestoreFrame)
		_ = window.SetBounds(bounds)
	} else if err := window.CenterOnMouseScreen(woxui.Size{Width: chatWindowDefaultWidth, Height: chatWindowDefaultHeight}); err != nil {
		util.GetLogger().Warn(a.lifecycleCtx, fmt.Sprintf("center dedicated chat window: %v", err))
	}
	a.syncSidebarMinSize()
	if a.chatWindowMaximized {
		a.maximizeChatWindowOn(window)
	}
	return managed, nil
}

// chatWindowTitle resolves the shared native and accessibility window label.
func (a *chatWindowController) chatWindowTitle() string {
	title := strings.TrimSpace(a.language.translate("i18n:ui_ai_chat_window_title"))
	if title == "" || title == "i18n:ui_ai_chat_window_title" {
		return "Wox Chat"
	}
	return title
}

// closeChatWindow saves placement before the native handle is destroyed.
func (a *chatWindowController) closeChatWindow() error {
	var managed *woxui.ManagedWindow
	if err := a.runOnUI("close dedicated chat window", func() {
		managed = a.chatView
		if managed != nil && !a.chatWindowMaximized {
			if bounds, err := managed.Window().Bounds(); err == nil {
				a.chatWindowRestoreFrame = bounds
			}
		}
	}); err != nil {
		return err
	}
	if managed == nil {
		return nil
	}
	return managed.Close()
}

// onChatWindowClosed returns preview lifecycle and keyboard ownership to the launcher.
func (a *App) onChatWindowClosed() {
	a.chatWindow.chatWindowGeneration++
	a.chatWindow.chatView = nil
	a.chatWindow.chatHost = nil
	a.chatWindow.chatWindowFocused = false
	if a.destroyed.Load() {
		return
	}
	a.previews.setPreviewTooltip(false, "", woxui.Rect{})
	if a.visible && a.chat.chatFullscreen {
		// Closing one entrance must not discard the conversation still open in the other.
		a.invalidateChatSurfaces()
		return
	}
	a.chat.deactivateChatPreview()
	a.previews.reconcileSelectedPreviewOnUI()
	if !a.isPrimary && !a.visible {
		util.Go(a.lifecycleCtx, "close chat launcher session", func() {
			if err := a.Close(); err != nil {
				util.GetLogger().Warn(a.lifecycleCtx, fmt.Sprintf("close chat launcher session: %v", err))
			}
		})
	}
}

// buildChatWindow adapts the current conversation to the dedicated window view.
func (a *App) buildChatWindow(frame woxui.FrameInfo) woxwidget.Widget {
	width := frame.Size.Width
	height := frame.Size.Height
	a.chatWindow.syncChatWindowMaximizedFromFrame(frame.Size)
	theme := a.appearance.palette.componentTheme()
	titleBar := a.buildChatWindowTitleBar(width, frame.WindowFocused, theme)
	bodyHeight := max(float32(0), height-launcherview.ChatWindowTitleBarHeight)
	body := a.buildActiveChatPreview(width, bodyHeight, frame.Scale, false)
	return launcherview.ChatWindow(launcherview.ChatWindowProps{
		Width: width, Height: height, Title: a.chatWindow.chatWindowTitle(), TitleBar: titleBar, Body: body, Theme: theme,
	})
}

// buildActiveChatPreview shares the preview view with the dedicated conversation owner.
func (a *App) buildActiveChatPreview(width, height, imageScale float32, showHeader bool) woxwidget.Widget {
	snapshot := snapshotChatPreviewLocked(a.chat.chatPreview)
	if snapshot == nil {
		return nil
	}
	a.chat.attachChatPreviewCatalogs(snapshot)
	return a.buildChatPreviewFromSnapshot(snapshot, a.appearance.palette, width, height, imageScale, showHeader, false)
}

// buildChatWindowTitleBar supplies conversation data and stable native callbacks to the view.
func (a *App) buildChatWindowTitleBar(width float32, active bool, theme woxcomponent.Theme) woxwidget.Widget {
	snapshot := snapshotChatPreviewLocked(a.chat.chatPreview)
	var header *previewview.ChatHeaderProps
	if snapshot != nil {
		props := a.chatHeaderProps(snapshot, a.appearance.palette, width, launcherview.ChatWindowTitleBarHeight, false, false)
		props.OnDrag = a.chatWindow.startChatWindowDrag
		props.OnDoubleTap = a.chatWindow.toggleChatWindowMaximize
		header = &props
	}
	return launcherview.ChatWindowTitleBar(launcherview.ChatWindowTitleBarProps{
		Width: width, Platform: runtime.GOOS, Active: active, Maximized: a.chatWindow.chatWindowMaximized, Theme: theme, Header: header, Icon: chatWindowIcon(),
		OnDrag: a.chatWindow.startChatWindowDrag, OnMinimize: a.chatWindow.minimizeChatWindow, OnMaximize: a.chatWindow.toggleChatWindowMaximize, OnClose: a.chatWindow.requestCloseChatWindow,
	})
}

// startChatWindowDrag hands the pointer to the dedicated chat window, not the launcher.
func (a *chatWindowController) startChatWindowDrag() {
	if a.chatWindowMaximized {
		a.restoreChatWindowFromMaximize()
	}
	if window := a.chatNativeWindow(); window != nil {
		_ = window.StartDragging()
	}
}

// requestCloseChatWindow schedules native destruction outside the input callback.
func (a *chatWindowController) requestCloseChatWindow() {
	util.Go(a.lifecycleCtx, "close dedicated chat window", func() {
		if err := a.closeChatWindow(); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, fmt.Sprintf("close dedicated chat window: %v", err))
		}
	})
}

func (a *chatWindowController) minimizeChatWindow() {
	if window := a.chatNativeWindow(); window != nil {
		_ = window.Minimize()
	}
}

// toggleChatWindowMaximize switches between the saved frame and the active display work area.
func (a *chatWindowController) toggleChatWindowMaximize() {
	if a.chatWindowMaximized {
		a.restoreChatWindowFromMaximize()
		return
	}
	a.maximizeChatWindow()
}

func (a *chatWindowController) maximizeChatWindow() {
	a.maximizeChatWindowOn(a.chatNativeWindow())
}

// maximizeChatWindowOn saves logical placement before filling the window's display.
func (a *chatWindowController) maximizeChatWindowOn(window *woxui.Window) {
	if window == nil {
		return
	}
	bounds, err := window.Bounds()
	if err != nil {
		return
	}
	if !a.chatWindowMaximized || a.chatWindowRestoreFrame.Width <= 0 || a.chatWindowRestoreFrame.Height <= 0 {
		a.chatWindowRestoreFrame = bounds
	}
	target := chatMaximizeBounds(bounds)
	if err := window.SetBounds(target); err != nil {
		return
	}
	a.chatWindowMaximized = true
	a.invalidateChatWindow()
}

// restoreChatWindowFromMaximize restores the saved logical frame with minimum-size constraints.
func (a *chatWindowController) restoreChatWindowFromMaximize() {
	window := a.chatNativeWindow()
	if window == nil {
		return
	}
	target := a.chatWindowRestoreFrame
	if target.Width <= 0 || target.Height <= 0 {
		target = woxui.Rect{Width: chatWindowDefaultWidth, Height: chatWindowDefaultHeight}
	}
	target = clampChatWindowBounds(target)
	target.Width = max(target.Width, a.sidebarMinSize().Width)
	if err := window.SetBounds(target); err != nil {
		return
	}
	a.chatWindowMaximized = false
	a.invalidateChatWindow()
}

// syncChatWindowMaximizedFromFrame recognizes native resizing after a custom maximize.
func (a *chatWindowController) syncChatWindowMaximizedFromFrame(size woxui.Size) {
	if !a.chatWindowMaximized {
		return
	}
	var current woxui.Rect
	if window := a.chatNativeWindow(); window != nil {
		if bounds, err := window.Bounds(); err == nil {
			current = bounds
		}
	}
	if current.Width <= 0 || current.Height <= 0 {
		current.Width, current.Height = size.Width, size.Height
	}
	target := chatMaximizeBounds(current)
	if math.Abs(float64(size.Width-target.Width)) <= 4 && math.Abs(float64(size.Height-target.Height)) <= 4 {
		return
	}
	a.chatWindowMaximized = false
	a.chatWindowRestoreFrame = current
}

// clampChatWindowBounds enforces logical minimum dimensions without changing the desktop origin.
func clampChatWindowBounds(bounds woxui.Rect) woxui.Rect {
	if bounds.Width < chatWindowMinimumWidth {
		bounds.Width = chatWindowMinimumWidth
	}
	if bounds.Height < chatWindowMinimumHeight {
		bounds.Height = chatWindowMinimumHeight
	}
	return bounds
}

// chatMaximizeBounds fills the work area that contains most of the current frame.
func chatMaximizeBounds(current woxui.Rect) woxui.Rect {
	displays, err := screen.ListDisplays()
	if err != nil || len(displays) == 0 {
		return current
	}
	return chatMaximizeBoundsToDisplays(current, displays)
}

func chatMaximizeBoundsToDisplays(current woxui.Rect, displays []screen.Display) woxui.Rect {
	if len(displays) == 0 {
		return current
	}
	best := displays[0].WorkArea
	bestArea := -1
	for _, display := range displays {
		work := display.WorkArea
		left, top := max(int(current.X), work.X), max(int(current.Y), work.Y)
		right, bottom := min(int(current.X+current.Width), work.Right()), min(int(current.Y+current.Height), work.Bottom())
		area := max(0, right-left) * max(0, bottom-top)
		if area > bestArea || (area == bestArea && display.Primary) {
			best, bestArea = work, area
		}
	}
	return woxui.Rect{X: float32(best.X), Y: float32(best.Y), Width: float32(best.Width), Height: float32(best.Height)}
}
