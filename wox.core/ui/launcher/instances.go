package launcher

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
	"wox/util/diagnostic"

	"wox/ui/contract"
	woxui "wox/ui/runtime"
	"wox/util"
)

type appInstanceRegistry struct {
	mu sync.Mutex

	primary       *App
	bySessionID   map[string]*App
	sessionByName map[string]string

	isLiveHook func(*App) bool
	hideHook   func(*App) error
	focusHook  func(*App) (bool, error)
}

// newAppInstanceRegistry creates the process-local launcher session index.
func newAppInstanceRegistry() *appInstanceRegistry {
	return &appInstanceRegistry{bySessionID: map[string]*App{}, sessionByName: map[string]string{}}
}

func (r *appInstanceRegistry) registerPrimary(app *App) {
	if r == nil || app == nil {
		return
	}
	r.mu.Lock()
	r.primary = app
	r.bySessionID[app.sessionID] = app
	r.mu.Unlock()
}

// open creates or reuses a named secondary session and applies its query before presentation.
func (r *appInstanceRegistry) open(ctx context.Context, options contract.OpenInstanceOptions) error {
	if r == nil {
		return errors.New("launcher instance registry is not initialized")
	}
	if options.Role != string(woxInstanceRoleSecondary) {
		r.mu.Lock()
		primary := r.primary
		r.mu.Unlock()
		if primary == nil {
			return errors.New("primary launcher instance is unavailable")
		}
		return openAppInstance(ctx, primary, options)
	}

	r.mu.Lock()
	if sessionID := r.sessionByName[options.InstanceName]; options.InstanceName != "" && sessionID != "" {
		if existing := r.bySessionID[sessionID]; existing != nil && existing.isLive() {
			r.mu.Unlock()
			return openAppInstance(ctx, existing, options)
		}
		delete(r.sessionByName, options.InstanceName)
		delete(r.bySessionID, sessionID)
	}
	primary := r.primary
	if primary == nil {
		r.mu.Unlock()
		return errors.New("primary launcher instance is unavailable")
	}
	newWindow := newApp(primary.isDev, primary.services, primary.windows, r, primary, false, options.InstanceName, "")
	if options.Show.WindowWidth > 0 {
		newWindow.show.WindowWidth = options.Show.WindowWidth
	}
	var startErr error
	if err := newWindow.runOnUI("start secondary launcher", func() {
		startErr = newWindow.start()
	}); err != nil {
		startErr = err
	}
	if startErr != nil {
		r.mu.Unlock()
		_ = newWindow.Close()
		return startErr
	}
	r.bySessionID[newWindow.sessionID] = newWindow
	if options.InstanceName != "" {
		r.sessionByName[options.InstanceName] = newWindow.sessionID
	}
	r.mu.Unlock()
	if err := openAppInstance(ctx, newWindow, options); err != nil {
		_ = newWindow.Close()
		return err
	}
	return nil
}

func openAppInstance(ctx context.Context, app *App, options contract.OpenInstanceOptions) error {
	if app == nil {
		return errors.New("launcher instance is unavailable")
	}
	app.prepareInstanceShow(options.Show)
	if err := app.ChangeQuery(ctx, options.Query); err != nil {
		return err
	}
	return app.Show(ctx, options.Show)
}

// prepareInstanceShow makes early query frames use the target window layout before presentation.
func (a *App) prepareInstanceShow(options contract.ShowOptions) {
	params := fromCoreShowOptions(options)
	if params.WindowWidth <= 0 {
		params.WindowWidth = defaultWidth
	}
	if params.MaxResultCount <= 0 {
		params.MaxResultCount = defaultMaxResult
	}
	_ = a.runOnUI("prepare launcher instance show", func() {
		a.show = params
		a.querySession.editedSinceShow = false
		// Seed the bottom edge as well. Results can arrive before Show runs, and without
		// this the first layout takes the nextAnchor == 0 branch and anchors the launcher
		// to the bounds it happened to be created with rather than the caller's position.
		if params.QueryBoxAtBottom && params.PositionHeight > 0 {
			a.bottomAnchorY = float32(params.Position.Y + params.PositionHeight)
		}
	})
}

func (r *appInstanceRegistry) remove(app *App) {
	if r == nil || app == nil {
		return
	}
	r.mu.Lock()
	if r.bySessionID[app.sessionID] == app {
		delete(r.bySessionID, app.sessionID)
	}
	if app.instanceName != "" && r.sessionByName[app.instanceName] == app.sessionID {
		delete(r.sessionByName, app.instanceName)
	}
	r.mu.Unlock()
}

func (a *App) isLive() bool {
	var launcher *woxui.ManagedWindow
	if err := a.runOnUI("inspect launcher lifecycle", func() {
		launcher = a.launcher
	}); err != nil {
		return false
	}
	if launcher == nil || a.destroyed.Load() {
		return false
	}
	lifecycle := launcher.Lifecycle()
	return lifecycle != woxui.WindowLifecycleClosing && lifecycle != woxui.WindowLifecycleClosed
}

func (a *App) isDestroyed() bool {
	return a.destroyed.Load()
}

// OpenInstance implements primary handoff and named secondary launcher reuse.
func (a *App) OpenInstance(ctx context.Context, options contract.OpenInstanceOptions) error {
	if a.instances == nil {
		return errors.New("launcher instance registry is unavailable")
	}
	return a.instances.open(ctx, options)
}

// ToggleVisibleInstance hides a focused named secondary or raises an unfocused one in place.
func (a *App) ToggleVisibleInstance(ctx context.Context, instanceName string, focusIfUnfocused bool) (contract.InstanceToggleResult, error) {
	if a.instances == nil {
		return contract.InstanceToggleResultOpen, errors.New("launcher instance registry is unavailable")
	}
	return a.instances.toggleVisible(ctx, instanceName, focusIfUnfocused)
}

// toggleVisible checks a named secondary instance without holding the registry lock across UI or close calls.
func (r *appInstanceRegistry) toggleVisible(_ context.Context, instanceName string, focusIfUnfocused bool) (contract.InstanceToggleResult, error) {
	if r == nil || strings.TrimSpace(instanceName) == "" {
		return contract.InstanceToggleResultOpen, nil
	}
	r.mu.Lock()
	sessionID := r.sessionByName[instanceName]
	var existing *App
	if sessionID != "" {
		existing = r.bySessionID[sessionID]
	}
	isLiveHook := r.isLiveHook
	hideHook := r.hideHook
	focusHook := r.focusHook
	r.mu.Unlock()
	if existing == nil {
		return contract.InstanceToggleResultOpen, nil
	}

	live := false
	if isLiveHook != nil {
		live = isLiveHook(existing)
	} else {
		live = existing.isLive()
	}
	if !live {
		r.mu.Lock()
		if r.sessionByName[instanceName] == sessionID {
			delete(r.sessionByName, instanceName)
		}
		if r.bySessionID[sessionID] == existing {
			delete(r.bySessionID, sessionID)
		}
		r.mu.Unlock()
		return contract.InstanceToggleResultOpen, nil
	}

	visible := false
	blurred := false
	if err := existing.runOnUI("inspect secondary toggle state", func() {
		visible = existing.visible
		blurred = existing.blurredSinceShow
	}); err != nil || !visible {
		return contract.InstanceToggleResultOpen, nil
	}

	if blurred {
		if !focusIfUnfocused {
			return contract.InstanceToggleResultOpen, nil
		}
		var focused bool
		var err error
		if focusHook != nil {
			focused, err = focusHook(existing)
		} else {
			focused, err = existing.focusVisibleInstance()
		}
		if err != nil {
			return contract.InstanceToggleResultOpen, err
		}
		if !focused {
			return contract.InstanceToggleResultOpen, nil
		}
		return contract.InstanceToggleResultFocused, nil
	}

	var hideErr error
	if hideHook != nil {
		hideErr = hideHook(existing)
	} else {
		hideErr = existing.hideWindow(true)
	}
	return contract.InstanceToggleResultHidden, hideErr
}

// focusVisibleInstance raises an already-visible unfocused secondary window and restores preview focus.
func (a *App) focusVisibleInstance() (bool, error) {
	focused := false
	var showErr error
	if err := a.runOnUI("focus visible launcher instance", func() {
		if !a.visible || a.launcher == nil || a.isDestroyed() {
			return
		}
		wasBlurred := a.blurredSinceShow
		a.blurredSinceShow = false
		if _, showErr = a.launcher.Show(); showErr != nil {
			a.blurredSinceShow = wasBlurred
			return
		}
		focused = true
		if a.webView.isWebViewFullPreviewWindow() && a.webView.isGlobalWebViewPreview() {
			a.webView.beginWebViewKeyboardFocus()
		} else if a.isPreviewOnlyWindow() && a.shellPreviewHasLiveInput() && !a.shellPreview.searchOpen {
			a.focusLiveShellPreview()
		}
	}); err != nil {
		return false, err
	}
	return focused, showErr
}

// destroySecondary releases session subscriptions, core caches, and transport ownership exactly once.
func (a *App) destroySecondary() {
	if a == nil || a.isPrimary {
		return
	}
	a.destroyOnce.Do(func() {
		a.destroyed.Store(true)
		cancel := a.cancel
		if cancel != nil {
			cancel()
		}
		if err := a.runOnUI("dispose secondary controllers", a.disposeControllers); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "dispose secondary controllers: "+diagnostic.ErrorKind(err))
		}
		a.shellPreview.detachRun()
		a.unsubscribeAll()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		if err := a.services.DestroyInstance(ctx, a.sessionID); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "destroy secondary Wox instance failed: "+diagnostic.ErrorKind(err))
		}
		cancel()
		if a.instances != nil {
			a.instances.remove(a)
		}
	})
}

func (a *App) unsubscribeAll() {
	a.unsubscribersMu.Lock()
	unsubscribers := a.unsubscribers
	a.unsubscribers = nil
	a.unsubscribersMu.Unlock()
	for _, unsubscribe := range unsubscribers {
		if unsubscribe != nil {
			unsubscribe()
		}
	}
}

func (a *App) onSharedSettingsChanged(message woxui.WindowMessage) {
	util.Go(a.lifecycleCtx, "reload shared settings", func() {
		if err := a.reloadSettings(); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "reload shared settings failed: "+diagnostic.ErrorKind(err))
		}
		if a.isDestroyed() {
			return
		}
		if err := a.reloadTranslations(); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "reload shared translations failed: "+diagnostic.ErrorKind(err))
		}
		if a.isDestroyed() {
			return
		}
		if err := a.appearance.reloadTheme(); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "reload shared theme failed: "+diagnostic.ErrorKind(err))
		}
		if kind, ok := message.Payload.(string); ok && kind == "plugins" {
			a.reloadGlanceCatalogFromCore()
		}
	})
}

type woxInstanceRole string

const woxInstanceRoleSecondary woxInstanceRole = "secondary"
