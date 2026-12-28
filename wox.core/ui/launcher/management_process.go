package launcher

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"wox/common"
	"wox/i18n"
	"wox/internal/rpc"
	"wox/internal/rpcprocess"
	"wox/internal/selfexec"
	"wox/network"
	"wox/ui/contract"
	woxui "wox/ui/runtime"
	"wox/ui/settingsrpc"
	"wox/util"
	"wox/util/mainthread"
	"wox/util/overlay"
	"wox/util/overlay/imageoverlay"
)

// Settings and Onboarding replace each other, sharing a single management slot.
type managementWindows struct {
	core    settingsrpc.Services
	process rpcprocess.Manager
	draft   atomic.Pointer[settingsThemeDraft]
}

type managementBootstrap struct {
	Session, Proxy string
	Dev, Offline   bool
	Draft          *settingsThemeDraft
	OverlayTheme   *managementOverlayTheme
}

// Send resolved colors directly. common.Theme serializes the authored schema,
// which can omit inherited values or include large launcher artwork.
type managementOverlayTheme struct {
	AppBackgroundColor, OverlayBackgroundColor, OverlayFontColor string
	ActionItemFontColor, ToolbarFontColor, PreviewSplitLineColor string
}

type managementChild struct {
	task   selfexec.Task
	peer   *rpc.Peer
	closed chan struct{}
	once   sync.Once
}

func (c *managementChild) finish() { c.once.Do(func() { close(c.closed) }) }

// EnableManagementProcesses is wired only on the primary launcher.
func (a *App) EnableManagementProcesses(core settingsrpc.Services) {
	a.management = &managementWindows{core: core}
}

func (a *App) managementPeer() (selfexec.Task, *rpc.Peer) {
	if a.management == nil {
		return "", nil
	}
	return a.management.process.Current()
}

// openManagementWindow routes subsequent opens to the active helper. Never wait for a
// previous process to flush callbacks while holding the launcher's native event loop.
func (a *App) openManagementWindow(task selfexec.Task, route settingWindowContext) error {
	if previous, _ := a.managementPeer(); previous != "" && previous != task && route.Source != automationSettingsSource {
		util.Go(a.lifecycleCtx, "switch management windows", func() {
			if err := a.startManagementWindow(task, route); err != nil {
				util.GetLogger().Warn(a.lifecycleCtx, fmt.Sprintf("open %s: %v", task, err))
			}
		})
		return nil
	}
	return a.startManagementWindow(task, route)
}

// startManagementWindow keeps all application policies outside the transport.
func (a *App) startManagementWindow(task selfexec.Task, route settingWindowContext) error {
	m := a.management
	init := managementBootstrap{Dev: a.isDev, Session: a.sessionID, Proxy: util.CurrentHTTPProxyURL(), Offline: network.IsOffline()}
	if task == SettingsHelperTask {
		init.Draft = m.draft.Load()
		theme := overlay.CurrentTheme()
		init.OverlayTheme = &managementOverlayTheme{
			AppBackgroundColor: theme.AppBackgroundColor, OverlayBackgroundColor: theme.OverlayBackgroundColor,
			ActionItemFontColor: theme.ActionItemFontColor, ToolbarFontColor: theme.ToolbarFontColor,
			PreviewSplitLineColor: theme.PreviewSplitLineColor, OverlayFontColor: theme.OverlayFontColor,
		}
	}
	var boundPeer *rpc.Peer
	p, started, err := m.process.Open(a.lifecycleCtx, rpcprocess.Spec{
		Task: task, Init: init,
		Bind: func(p *rpc.Peer) {
			boundPeer = p
			settingsrpc.ServeCore(p, m.core)
			rpc.Bind(p, "changed", func(_ context.Context, key string) (any, error) { a.publishSettingsChanged(key); return nil, nil })
			if task == SettingsHelperTask {
				a.bindSettingsParent(p)
			} else {
				a.bindOnboardingParent(p)
			}
		},
		Retire: func(ctx context.Context, p *rpc.Peer) error { return p.Call(ctx, "close", true, nil) },
		Disconnected: func() {
			// A detached guide already released its window and must not reset a newer session.
			if _, active := m.process.Current(); active != boundPeer {
				return
			}
			if task == SettingsHelperTask {
				_ = a.notifySettingViewChanged(false)
				if w, ok := a.services.(contract.WidgetServices); ok {
					w.Widgets().ObservePreview(nil)
				}
			} else {
				_ = a.onboarding.notifyOnboardingViewChanged(false)
			}
			if a.isDestroyed() {
				return
			}
			util.Go(a.lifecycleCtx, "finish management window", func() {
				_ = a.runOnUI("finish management window", func() {
					_, peer := a.managementPeer()
					if !a.visible && (peer == nil || peerClosed(peer)) {
						_ = a.notifyHidden()
					}
				})
				a.glance.refreshGlance("settingsChanged", "", nil)
			})
		},
	})
	if err != nil {
		return err
	}
	if task == OnboardingHelperTask && !started {
		return p.Notify(a.lifecycleCtx, "focus", true)
	}
	// Automation can immediately act on the new route, including an already open window.
	if route.Source == automationSettingsSource {
		ctx, cancel := context.WithTimeout(a.lifecycleCtx, 10*time.Second)
		defer cancel()
		return p.Call(ctx, "open", route, nil)
	}
	return p.Notify(a.lifecycleCtx, "open", route)
}

// A disconnect callback can run just before the manager clears its current peer.
func peerClosed(p *rpc.Peer) bool {
	select {
	case <-p.Done():
		return true
	default:
		return false
	}
}

// runManagementHelper starts a window event loop without the database, plugins or launcher host.
func runManagementHelper(task selfexec.Task) int {
	var boot managementBootstrap
	p, err := rpcprocess.Connect(&boot)
	if err != nil {
		return 1
	}
	defer p.Close()
	if err = util.GetLocation().Init(); err != nil {
		return 1
	}
	i18n.GetI18nManager().ConfigurePacks(filepath.Join(util.GetLocation().GetCacheDirectory(), "languages"))
	network.Default.SetOffline(boot.Offline)
	if boot.Proxy != "" {
		util.UpdateHTTPProxy(context.Background(), boot.Proxy)
	}
	mainthread.SetDispatcher(func(fn func()) {
		if err := woxui.Call(fn); err != nil {
			panic(err)
		}
	})
	defer mainthread.SetDispatcher(nil)
	woxui.ConfigureSoftwareRendering(util.IsWindows())
	SetClipboardProvider(NewUtilClipboardProvider())
	err = woxui.RunTask(func() error {
		client := settingsrpc.NewClient(p)
		client.SessionID = boot.Session
		app := New(boot.Dev, client)
		defer app.cancel()
		app.helper = &managementChild{task: task, peer: p, closed: make(chan struct{})}
		overlay.SetWindowManager(app.windows)
		defer overlay.SetWindowManager(nil)
		if colors := boot.OverlayTheme; colors != nil {
			imageoverlay.SetThemeProvider(func() common.Theme {
				return common.Theme{
					AppBackgroundColor: colors.AppBackgroundColor, OverlayBackgroundColor: colors.OverlayBackgroundColor,
					ActionItemFontColor: colors.ActionItemFontColor, ToolbarFontColor: colors.ToolbarFontColor,
					PreviewSplitLineColor: colors.PreviewSplitLineColor, OverlayFontColor: colors.OverlayFontColor,
				}
			})
			defer imageoverlay.SetThemeProvider(nil)
		}
		app.bindManagementChild(p)
		if task == SettingsHelperTask {
			app.bindSettingsChild(p, boot.Draft)
		} else {
			app.bindOnboardingChild(p)
		}
		go p.Serve()
		select {
		case <-p.Done():
			return nil
		case <-app.helper.closed:
			// Keep pumping native events until the last edit has reached Core.
			app.settingsWindow.pendingSaves.Wait()
			if task == SettingsHelperTask {
				app.retainThemeDraft(p)
			}
			return nil
		}
	})
	if err != nil {
		util.GetLogger().Error(context.Background(), fmt.Sprintf("%s helper: %v", task, err))
		return 1
	}
	return 0
}

// bindManagementChild keeps native window setup serialized with route changes.
func (a *App) bindManagementChild(p *rpc.Peer) {
	var navigation sync.Mutex
	ready := make(chan struct{})
	var firstOpen sync.Once
	rpc.Bind(p, "open", func(ctx context.Context, route settingWindowContext) (any, error) {
		navigation.Lock()
		defer navigation.Unlock()
		if err := a.reloadTranslations(); err != nil {
			util.GetLogger().Warn(ctx, "load management translations: "+err.Error())
		}
		var err error
		if a.helper.task == SettingsHelperTask {
			err = a.openSettings(route)
		} else {
			err = a.openOnboarding()
		}
		if err != nil {
			util.GetLogger().Error(ctx, fmt.Sprintf("open %s: %v", a.helper.task, err))
			p.Close()
			return nil, err
		}
		firstOpen.Do(func() { close(ready) })
		if route.Source == automationSettingsSource {
			// A reused host can still expose the previous route until the next frame.
			generation := a.AutomationSnapshot().Tree.Generation
			if err := a.RequestAutomationFrame(); err != nil {
				return nil, err
			}
			_, err = a.WaitForAutomationChange(ctx, generation)
		}
		return nil, err
	})
	// The next command can arrive while native window creation is still in progress.
	rpc.Bind(p, "close", func(ctx context.Context, _ bool) (any, error) {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ready:
		}
		navigation.Lock()
		defer navigation.Unlock()
		if a.helper.task == OnboardingHelperTask {
			return nil, a.onboarding.closeForReplacement()
		}
		return nil, a.closeSettings()
	})
	rpc.Bind(p, "hotkey", func(ctx context.Context, v recordedHotkeyPayload) (any, error) {
		return nil, a.RecordHotkey(ctx, v.Hotkey, v.Kind)
	})
	rpc.Bind(p, "reload", func(ctx context.Context, _ bool) (any, error) { return nil, a.ReloadSetting(ctx) })
	a.bindManagementAutomation(p)
}

// Forward shared state changes to whichever management window owns the session.
func (a *App) sendManagementEvent(name string, value any) {
	if _, p := a.managementPeer(); p != nil {
		if err := p.Notify(a.lifecycleCtx, name, value); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, fmt.Sprintf("management %s: %v", name, err))
		}
	}
}
