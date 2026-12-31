package launcher

import (
	"context"
	"fmt"

	"wox/cloudsync"
	"wox/common"
	"wox/internal/rpc"
	"wox/internal/selfexec"
	"wox/util"
	"wox/util/notifier"
	"wox/util/shell"
)

const SettingsHelperTask selfexec.Task = "settings"

func RunSettingsHelper() int { return runManagementHelper(SettingsHelperTask) }
func (a *App) settingsPeer() *rpc.Peer {
	if task, p := a.managementPeer(); task == SettingsHelperTask {
		return p
	}
	return nil
}

// bindSettingsParent registers launcher callbacks invoked by the Settings helper process.
func (a *App) bindSettingsParent(p *rpc.Peer) {
	rpc.Bind(p, "onboarding", func(context.Context, bool) (any, error) { return nil, a.OpenOnboarding(a.lifecycleCtx) })
	rpc.Bind(p, "testQuery", func(_ context.Context, query plainQuery) (any, error) {
		return nil, a.runOnUI("test settings query", func() { a.runLauncherQueryTest(query) })
	})
}

// bindSettingsChild handles routes specific to Settings.
func (a *App) bindSettingsChild(p *rpc.Peer) {
	// Some Settings actions reveal paths locally instead of going through Core.
	shell.SetFileManagerProvider(func() shell.FileManager { return a.generalSettings.Data().FileManager }, func(error) {
		_ = a.runOnUI("file manager fallback", func() {
			notifier.ShowToast(notifier.Toast{Status: common.ToastStatusWarning, Message: a.language.translate("i18n:ui_file_manager_fallback")})
		})
	})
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

// Forward only from the parent. A reverse notification must never echo to its source.
func (a *App) sendSettingsEvent(name string, value any) {
	if p := a.settingsPeer(); p != nil {
		if err := p.Notify(a.lifecycleCtx, name, value); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, fmt.Sprintf("settings %s: %v", name, err))
		}
	}
}
