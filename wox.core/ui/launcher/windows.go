package launcher

import (
	"context"
	"wox/util/diagnostic"

	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
)

const settingsChangedTopic = "settings.changed"

// ensureSettingsWindow creates the independent settings host once per native lifetime.
func (a *settingsWindowController) ensureSettingsWindow() (*woxui.ManagedWindow, error) {
	if primary := a.primaryOwner(); primary != nil {
		return primary.ensureSettingsWindow()
	}

	var managed *woxui.ManagedWindow
	var openErr error
	var fontFamily string
	created := false
	if err := woxui.Call(func() {
		if existing := a.view; existing != nil && existing.Lifecycle() != woxui.WindowLifecycleClosed {
			managed = existing
			return
		}
		host := woxwidget.NewHost(a.buildSettings)
		managed, _, openErr = a.windows.Open(settingsWindowID, woxui.WindowOptions{
			Title:            a.settingsWindowTitle(),
			Size:             woxui.Size{Width: settingsWindowWidth, Height: settingsWindowHeight},
			Role:             woxui.WindowRoleApplication,
			TitleBarControls: woxui.TitleBarControls{Height: launcherview.SettingsTitleBarHeight, Close: true, Minimize: true},
			OnFrame:          host.Frame,
			OnPointer: func(event woxui.PointerEvent) {
				host.Pointer(event)
				a.finishSettingsPointer(event)
			},
			OnFocus: func(event woxui.FocusEvent) {
				host.SetWindowFocused(event.Active)
				// A held key can be released in another application.
				if !event.Active {
					a.onSettingsWindowBlur()
				}
			},
			OnKey: a.onKey,
			OnTextInput: func(event woxui.TextInputEvent) {
				if !host.TextInput(event) {
					a.onSettingsWindowTextInput(event)
				}
			},
			OnCloseRequested: a.requestSettingsClose,
			OnClosed: func() {
				host.Dispose()
				a.onSettingsWindowClosed()
			},
		})
		if openErr == nil {
			host.Attach(managed.Window())
			a.view = managed
			a.host = host
			a.open = true
			fontFamily = a.fontFamily()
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
	if err := managed.Window().SetAppearance(true); err != nil {
		_ = managed.Close()
		return nil, err
	}
	// Fixed Settings colors still use the system material behind the translucent tint.
	if err := managed.Window().SetWindowChrome(false, nil); err != nil {
		_ = managed.Close()
		return nil, err
	}
	if err := managed.Window().SetFontFamily(fontFamily); err != nil {
		_ = managed.Close()
		return nil, err
	}
	return managed, nil
}

// ensureOnboardingWindow creates the first-run guide as its own managed window.
func (c *onboardingController) ensureOnboardingWindow() (*woxui.ManagedWindow, error) {
	if primary := c.primaryOwner(); primary != nil {
		return primary.ensureOnboardingWindow()
	}

	var managed *woxui.ManagedWindow
	var openErr error
	var fontFamily string
	created := false
	if err := woxui.Call(func() {
		if existing := c.view; existing != nil && existing.Lifecycle() != woxui.WindowLifecycleClosed {
			managed = existing
			return
		}
		host := woxwidget.NewHost(c.buildOnboarding)
		managed, _, openErr = c.windows.Open(onboardingWindowID, woxui.WindowOptions{
			Title:     c.language.translate("i18n:onboarding_title"),
			Size:      woxui.Size{Width: onboardingWindowWidth, Height: onboardingWindowHeight},
			Role:      woxui.WindowRoleApplication,
			OnFrame:   host.Frame,
			OnPointer: host.Pointer,
			OnFocus: func(event woxui.FocusEvent) {
				host.SetWindowFocused(event.Active)
				c.onOnboardingWindowFocus(event)
			},
			OnKey: func(event woxui.KeyEvent) bool {
				if c.hotkeyRecordingUsesOnboardingWindow() && c.onOnboardingWindowKey(event) {
					return true
				}
				if host.Key(event) {
					return true
				}
				return c.onOnboardingWindowKey(event)
			},
			OnTextInput: func(event woxui.TextInputEvent) {
				host.TextInput(event)
			},
			// Closing the guide skips remaining setup unless a migration import is active.
			OnCloseRequested: c.skipOnboarding,
			OnClosed: func() {
				host.Dispose()
				c.onOnboardingWindowClosed()
				c.view = nil
				c.host = nil
			},
		})
		if openErr == nil {
			host.Attach(managed.Window())
			c.view = managed
			c.host = host
			fontFamily = c.fontFamily()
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
	if err := managed.Window().SetAppearance(true); err != nil {
		_ = managed.Close()
		return nil, err
	}
	if err := managed.Window().SetWindowChrome(false, nil); err != nil {
		_ = managed.Close()
		return nil, err
	}
	if err := managed.Window().SetFontFamily(fontFamily); err != nil {
		_ = managed.Close()
		return nil, err
	}
	return managed, nil
}

func (a *settingsWindowController) settingsNativeWindow() *woxui.Window {
	var managed *woxui.ManagedWindow
	if err := a.runOnUI("resolve settings native window", func() {
		managed = a.view
	}); err != nil {
		util.GetLogger().Warn(context.Background(), "resolve settings native window failed: "+diagnostic.ErrorKind(err))
		return a.window()
	}
	if managed == nil {
		return a.window()
	}
	return managed.Window()
}

func (c *onboardingController) onboardingNativeWindow() *woxui.Window {
	var managed *woxui.ManagedWindow
	if err := c.runOnUI("resolve onboarding native window", func() {
		managed = c.view
	}); err != nil {
		util.GetLogger().Warn(context.Background(), "resolve onboarding native window failed: "+diagnostic.ErrorKind(err))
		return c.window()
	}
	if managed == nil {
		return c.window()
	}
	return managed.Window()
}

func (a *settingsWindowController) invalidateSettingsWindow() {
	if window := a.settingsNativeWindow(); window != nil {
		_ = window.Invalidate()
	}
}

func (c *onboardingController) invalidateOnboardingWindow() {
	if window := c.onboardingNativeWindow(); window != nil {
		_ = window.Invalidate()
	}
}

// invalidateLauncherBoundary uses retained geometry for controller-driven local updates.
func (a *App) invalidateLauncherBoundary(key woxwidget.Key) {
	if a.host != nil && a.host.InvalidateBoundary(key) {
		return
	}
	if a.window != nil {
		_ = a.window.Invalidate()
	}
}

// invalidateAllWindows reads the managed views only on the UI thread.
func (a *App) invalidateAllWindows() {
	if a.window != nil {
		_ = a.window.Invalidate()
	}
	if view := a.settingsWindow.view; view != nil {
		_ = view.Window().Invalidate()
	}
	if view := a.onboarding.view; view != nil {
		_ = view.Window().Invalidate()
	}
	if a.wrapped != nil {
		a.wrapped.Invalidate()
	}
	if a.desktopWidgets != nil {
		a.desktopWidgets.InvalidatePendingImages()
	}
	a.chatWindow.invalidateChatWindow()
}

func (a *App) updateSettingsTextInput(enabled bool) {
	window := a.settingsWindow.settingsNativeWindow()
	if window == nil {
		return
	}
	state := woxui.TextInputState{}
	searchFocused := a.settingsSearch.Focused() || a.pluginSettings.SearchFocused()
	if enabled || searchFocused {
		state = woxui.TextInputState{Enabled: true, CursorRect: woxui.Rect{X: 240, Y: 180, Width: 1, Height: 24}}
	}
	_ = window.SetTextInputState(state)
}

// hotkeyRecordingTargetCurrentLocked reports whether a recording target still belongs to a form
// that is on screen, so late recorder results for closed forms are dropped.
func (a *App) hotkeyRecordingTargetCurrentLocked(target *formFieldsState) bool {
	pluginForm := a.pluginSettings.Form()
	tableEditor := a.formTables.activeFormTableEditor()
	return target != nil && (((a.onboarding.isOpen() || (a.settingsWindow.open && a.settingsWindow.tab == "hotkey")) && target == a.hotkeySettings.Form()) ||
		(a.settingsWindow.open && a.settingsWindow.tab == "hotkey" && a.hotkeySettings.ownsShortcut(target)) ||
		a.onboarding.ownsHotkeyTarget(target) ||
		(tableEditor != nil && tableEditor.rowForm == target) ||
		(a.forms.form != nil && target == &a.forms.form.formFieldsState) ||
		(a.requirements.requirementForm != nil && target == &a.requirements.requirementForm.formFieldsState) ||
		(pluginForm != nil && target == &pluginForm.formFieldsState))
}

func (a *App) hotkeyRecordingUsesSettingsWindow() bool {
	state := a.hotkeyRecording.Recording()
	usesSettings := false
	if state != nil {
		pluginForm := a.pluginSettings.Form()
		usesSettings = (!a.onboarding.isOpen() && (state.target == a.hotkeySettings.Form() || a.hotkeySettings.ownsShortcut(state.target))) || (pluginForm != nil && state.target == &pluginForm.formFieldsState)
		if !usesSettings && a.formTables.settingsEditor != nil && a.formTables.settingsEditor.rowForm == state.target {
			usesSettings = true
		}
	}
	return usesSettings
}

func (a *App) hotkeyRecordingUsesOnboardingWindow() bool {
	state := a.hotkeyRecording.Recording()
	return state != nil && a.onboarding.isOpen() && (state.target == a.hotkeySettings.Form() || a.onboarding.ownsHotkeyTarget(state.target))
}

func (a *App) hotkeyRecordingNativeWindow() *woxui.Window {
	if a.hotkeyRecordingUsesOnboardingWindow() {
		return a.onboarding.onboardingNativeWindow()
	}
	if a.hotkeyRecordingUsesSettingsWindow() {
		return a.settingsWindow.settingsNativeWindow()
	}
	return a.window
}

func (a *App) invalidateHotkeyWindows() {
	a.invalidateAllWindows()
}

func (a *App) formFieldNativeWindow(idPrefix string) *woxui.Window {
	switch idPrefix {
	case "hotkey-settings", "onboarding-query-hotkey":
		if a.onboarding.isOpen() {
			return a.onboarding.onboardingNativeWindow()
		}
		return a.settingsWindow.settingsNativeWindow()
	case "plugin-settings", "ai-settings", "cloud-form":
		return a.settingsWindow.settingsNativeWindow()
	case "theme-editor", "theme-editor-dialog":
		return a.themeSettings.themeEditorNativeWindow()
	case "form-table-row":
		return a.formTables.formTableNativeWindow()
	default:
		return a.window
	}
}

// publishSettingsChanged keeps every top-level surface on the same shared settings snapshot.
func (a *App) publishSettingsChanged(payload any) {
	if child := a.helper; child != nil {
		if key, ok := payload.(string); ok {
			// A final edit can outlive its window. Wait until Core has published it before exiting.
			ctx, cancel := a.lifecycleContext()
			defer cancel()
			if err := child.peer.Call(ctx, "changed", key, nil); err != nil {
				util.GetLogger().Warn(ctx, "publish settings change failed: "+diagnostic.ErrorKind(err))
			}
		}
		return
	}
	if a.windows == nil {
		return
	}
	if err := a.windows.Publish(woxui.WindowMessage{Source: settingsWindowID, Topic: settingsChangedTopic, Payload: payload}); err != nil {
		util.GetLogger().Warn(a.lifecycleCtx, "publish settings change failed: "+diagnostic.ErrorKind(err))
	}
}

func (a *App) onSettingsWindowKey(event woxui.KeyEvent) bool {
	if !event.Down || event.Composing {
		return false
	}
	if a.hotkeyRecordingUsesSettingsWindow() && a.hotkeyRecording.onHotkeyRecordingKey(event) {
		return true
	}
	if a.formTables.formTableUsesSettingsWindow() {
		return a.formTables.onFormTableKey(event)
	}
	return a.onSettingsKey(event)
}

func (a *App) onSettingsWindowTextInput(event woxui.TextInputEvent) {
	if a.formTables.formTableUsesSettingsWindow() && a.formTables.onFormTableTextInput(event) {
		return
	}
	if a.pluginSettings.onPluginSearchTextInput(event) {
		return
	}
	if a.settingsSearch.onSettingsSearchTextInput(event) {
		return
	}
	if a.themeSettings.onThemeEditorPreviewTextInput(event) {
		return
	}
	if a.cloudSettings.onCloudFormTextInput(event) {
		return
	}
	if a.generalSettings.onBuiltInSettingsTextInput(event) {
		return
	}
	a.pluginSettings.onPluginSettingsTextInput(event)
}

func (a *App) onOnboardingWindowKey(event woxui.KeyEvent) bool {
	if !event.Down || event.Composing {
		return false
	}
	if a.hotkeyRecordingUsesOnboardingWindow() && a.hotkeyRecording.onHotkeyRecordingKey(event) {
		return true
	}
	return a.onboarding.onOnboardingKey(event)
}

func (a *App) onLauncherWindowClosed() {
	a.previews.releasePinnedPreviewImage()
	wasVisible := a.visible
	a.launcher = nil
	a.host = nil
	a.setLauncherVisible(false)
	isPrimary := a.isPrimary
	if !isPrimary {
		a.destroyed.Store(true)
	}
	if !isPrimary {
		util.Go(a.lifecycleCtx, "destroy secondary launcher after close", func() {
			if wasVisible {
				if err := a.notifyHidden(); err != nil {
					util.GetLogger().Warn(a.lifecycleCtx, "notify Wox core after secondary close failed: "+diagnostic.ErrorKind(err))
				}
			}
			a.destroySecondary()
		})
	}
}

// onSettingsWindowClosed releases window-owned interaction state before notifying core.
func (a *App) onSettingsWindowClosed() {
	a.generalSettings.resetDeveloperTokenState()
	wasRecording := a.hotkeyRecordingUsesSettingsWindow()
	wasOpen := a.settingsWindow.endSessionLocked()
	a.syncWidgetPreview(false)
	if !a.visible {
		a.stopDecorationTimer()
	}
	a.formTables.discardSettingsEditor()
	a.generalSettings.EndEdit()
	a.settingsSearch.ReleaseWindowMemory()
	a.pluginSettings.ReleaseWindowMemory()
	a.themeSettings.releaseThemeCatalog()
	a.themeSettings.releaseDemoWallpaperLocked()
	a.generalSettings.SetChoicePicker(nil)
	a.generalSettings.SetShowDisplayPicker(nil)
	a.generalSettings.ClearShowDisplays()
	a.cloudSettings.SetForm(nil)
	a.cloudSettings.SetActionMenu("")
	a.cloudSettings.SetPluginDialog(nil)
	// The cloud tab reloads its snapshot on open, so the installed plugin catalog it
	// fetched for the exclusion list does not need to outlive the window.
	a.cloudSettings.SetPlugins(nil)
	a.cloudSettings.SetLoaded(false)
	a.aiSettings.SetForm(nil)
	a.pluginSettings.abandonModelManager()
	a.generalSettings.SetForm(nil)
	a.hotkeyRecording.ClearRecording()
	if !a.onboarding.isOpen() {
		a.hotkeySettings.ReleaseWindowMemory()
	} else {
		a.hotkeySettings.SetForm(nil)
		a.hotkeySettings.SetFocused(false)
	}
	if form := a.pluginSettings.Form(); form != nil {
		syncFormFieldsEditorLocked(&form.formFieldsState)
		form.active = false
	}
	if themeEditor := a.themeSettings.ThemeEditor(); themeEditor != nil {
		if themeEditor.ai.cancel != nil {
			themeEditor.ai.cancel()
			themeEditor.ai.cancel = nil
			themeEditor.ai.busy = false
			themeEditor.ai.request++
			themeEditor.ai.status = ""
		}
		themeEditor.active = false
	}
	launcherVisible := a.visible
	a.settingsWindow.setSettingChoiceTooltip(false, "", woxui.Rect{})

	if wasRecording {
		a.hotkeyRecording.postHotkeyRecordingStopped()
	}
	if child := a.helper; child != nil {
		if wasOpen {
			child.finish()
		}
		return
	}
	if wasOpen {
		if err := a.notifySettingViewChanged(false); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "notify Wox core after settings close failed: "+diagnostic.ErrorKind(err))
		}
		if !launcherVisible {
			if err := a.notifyHidden(); err != nil {
				util.GetLogger().Warn(a.lifecycleCtx, "notify Wox core after final window hide failed: "+diagnostic.ErrorKind(err))
			}
		}
	}
	util.Go(a.lifecycleCtx, "refresh glance after settings close", func() {
		a.glance.refreshGlance("settingsChanged", "", nil)
	})
}

// openOnboarding replaces Settings with the first-run guide and hands the hotkey
// recorder to the guide's hotkey page.
func (a *App) openOnboarding() error {
	if a.management != nil {
		return a.openManagementWindow(OnboardingHelperTask, settingWindowContext{})
	}
	if a.helper != nil && a.helper.task == SettingsHelperTask {
		return a.helper.peer.Notify(a.lifecycleCtx, "onboarding", true)
	}
	if err := a.reloadSettings(); err != nil {
		return err
	}
	wasSettings := false
	var settingsView *woxui.ManagedWindow
	installations := detectOnboardingMigrations(context.Background())
	if err := a.runOnUI("prepare onboarding", func() {
		wasSettings = a.settingsWindow.open
		a.settingsWindow.open = false
		a.syncWidgetPreview(false)
		a.onboarding.beginSessionLocked(installations)
		a.hotkeyRecording.stopHotkeyRecording()
		settingsView = a.settingsWindow.view
		a.rebuildSettingsFormsOnUI(a.generalSettings.Data())
		setFormFieldsFocusLocked(a.hotkeySettings.Form(), 0)
	}); err != nil {
		return err
	}
	if wasSettings {
		if settingsView != nil {
			_ = settingsView.Hide()
		}
		if err := a.notifySettingViewChanged(false); err != nil {
			return err
		}
	}
	return a.onboarding.present()
}

func (a *App) onOnboardingWindowClosed() {
	wasRecording := a.hotkeyRecordingUsesOnboardingWindow()
	wasOpen := a.onboarding.leaveLocked()
	if wasRecording {
		a.hotkeyRecording.ClearRecording()
		a.hotkeyRecording.postHotkeyRecordingStopped()
	}
	if wasOpen && a.helper != nil {
		a.helper.finish()
		return
	}
	if wasOpen {
		if err := a.onboarding.notifyOnboardingViewChanged(false); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "notify Wox core after onboarding close failed: "+diagnostic.ErrorKind(err))
		}
	}
}
