package launcher

import (
	"wox/common"
	"wox/plugin"
	"wox/ui/desktopwidget"
	woxui "wox/ui/runtime"
	"wox/util/notifier"
)

const desktopWidgetParamPrefix = "desktop:"

func (a *App) bindDesktopWidgets() {
	if !a.isPrimary {
		return
	}
	a.desktopWidgets = desktopwidget.NewController(desktopwidget.Deps{
		Widgets: a.widgetService(),
		Windows: a.windows,
		RunOnUI: a.runOnUI,
		Theme: func() desktopwidget.ThemeSnapshot {
			palette := a.appearance.palette
			scale := a.appearance.densityMetrics.normalized().scale
			radius := 12 * scale
			if palette.AppBorderRadius != nil && *palette.AppBorderRadius > 0 {
				radius = float32(*palette.AppBorderRadius) * scale
			}
			return desktopwidget.ThemeSnapshot{
				Theme:        palette.componentTheme(),
				Dark:         palette.isDark(),
				FontFamily:   a.generalSettings.Data().AppFontFamily,
				CornerRadius: radius,
				DensityScale: scale,
			}
		},
		Translate: func(key string) string {
			return a.language.translate(key)
		},
		Image: func(src string, pixels int, surface woxui.Color) *woxui.Image {
			source, ok := parsePreviewImage(src)
			if !ok {
				return nil
			}
			if surface.A == 0 {
				return a.imageForTint(source, nil, pixels)
			}
			return a.imageForSurface(source, pixels, surface)
		},
		TintedImage: func(src string, pixels int, tint *woxui.Color) *woxui.Image {
			source, ok := parsePreviewImage(src)
			if !ok {
				return nil
			}
			return a.imageForTint(source, tint, pixels)
		},
		OpenSettings: func(instanceID string) error {
			return a.openSettings(settingWindowContext{
				Path:  widgetSettingsPath,
				Param: desktopWidgetParamPrefix + instanceID,
			})
		},
		RunPluginSettings: func(action *plugin.QueryResultAction) {
			if action != nil {
				action.Action(a.lifecycleCtx, plugin.ActionContext{ResultActionId: action.Id})
			}
		},
		ShowToast: func(message string) {
			notifier.ShowToastAsync(a.lifecycleCtx, notifier.Toast{
				Status:         common.ToastStatusError,
				Message:        message,
				DisplaySeconds: 8,
			})
		},
	})
}
