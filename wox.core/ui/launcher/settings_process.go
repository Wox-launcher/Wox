package launcher

import (
	"context"
	"fmt"

	"wox/cloudsync"
	"wox/internal/rpc"
	"wox/internal/selfexec"
	"wox/util"
)

const SettingsHelperTask selfexec.Task = "settings"

// Only editable text survives a Settings session. Images stay with the renderer that owns them.
type settingsThemeDraft struct {
	Key    string
	Values map[string]string
}

func RunSettingsHelper() int { return runManagementHelper(SettingsHelperTask) }
func (a *App) settingsPeer() *rpc.Peer {
	if task, p := a.managementPeer(); task == SettingsHelperTask {
		return p
	}
	return nil
}

// bindSettingsParent keeps live preview and unsaved text on the launcher side.
func (a *App) bindSettingsParent(p *rpc.Peer) {
	rpc.Bind(p, "themeDraft", func(_ context.Context, draft *settingsThemeDraft) (any, error) {
		if a.settingsPeer() == p {
			a.management.draft.Store(draft)
		}
		return nil, nil
	})
	rpc.Bind(p, "themePreview", func(_ context.Context, theme themeData) (any, error) {
		return nil, a.runOnUI("preview settings theme", func() {
			if a.settingsPeer() == p {
				theme.Surfaces = a.appearance.palette.Surfaces
				a.applyTheme(theme)
			}
		})
	})
	rpc.Bind(p, "onboarding", func(context.Context, bool) (any, error) { return nil, a.OpenOnboarding(a.lifecycleCtx) })
	rpc.Bind(p, "testQuery", func(_ context.Context, query plainQuery) (any, error) {
		return nil, a.runOnUI("test settings query", func() { a.runLauncherQueryTest(query) })
	})
}

// bindSettingsChild handles routes specific to Settings.
func (a *App) bindSettingsChild(p *rpc.Peer, draft *settingsThemeDraft) {
	a.themeSettings.resumeDraft = draft
	a.themeSettings.previewDraft = func(theme themeData) {
		// Acknowledgement keeps fast consecutive color edits in order.
		ctx, cancel := a.lifecycleContext()
		defer cancel()
		if err := p.Call(ctx, "themePreview", theme, nil); err != nil {
			util.GetLogger().Warn(ctx, "preview settings theme failed: "+err.Error())
		}
	}
	rpc.Bind(p, "shortcut", func(_ context.Context, id string) (any, error) {
		a.requestSettingsFromShortcut(id)
		return nil, nil
	})
	rpc.Bind(p, "focus", func(ctx context.Context, _ bool) (any, error) { return nil, a.FocusSetting(ctx) })
	rpc.Bind(p, "plugins", func(ctx context.Context, _ bool) (any, error) { return nil, a.ReloadSettingPlugins(ctx) })
	rpc.Bind(p, "cloud", func(ctx context.Context, v cloudsync.CloudSyncProgress) (any, error) {
		return nil, a.CloudSyncProgressChanged(ctx, v)
	})
	rpc.Bind(p, "account", func(ctx context.Context, _ bool) (any, error) { return nil, a.RefreshAccountStatus(ctx) })
}

// retainThemeDraft runs after user edits and asynchronous saves have settled.
func (a *App) retainThemeDraft(p *rpc.Peer) {
	var draft *settingsThemeDraft
	edited := false
	_ = a.runOnUI("collect settings draft", func() {
		if state := a.themeSettings.ThemeEditor(); state != nil {
			edited = true
			if themeEditorDirtyLocked(state) {
				draft = &settingsThemeDraft{Key: state.key, Values: copyStringMap(state.values)}
			}
		}
	})
	if edited {
		ctx, cancel := a.lifecycleContext()
		defer cancel()
		if err := p.Call(ctx, "themeDraft", draft, nil); err != nil {
			util.GetLogger().Warn(ctx, "retain settings theme draft failed: "+err.Error())
		}
	}
}

// Forward only from the parent. A reverse notification must never echo to its source.
func (a *App) sendSettingsEvent(name string, value any) {
	if p := a.settingsPeer(); p != nil {
		if err := p.Notify(a.lifecycleCtx, name, value); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, fmt.Sprintf("settings %s: %v", name, err))
		}
	}
}
