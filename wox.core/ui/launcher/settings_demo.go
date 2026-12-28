package launcher

import (
	"strings"
	"time"

	"wox/common/icons"
	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
)

const webSearchFallbackDemo = "websearch-fallback"

type settingsDemoState struct {
	kind   string
	anchor woxui.Rect
}

// setSettingsDemoHover shows a shared animated preview after the hover dwell
// and delays dismissal while the pointer crosses into it.
func (a *App) setSettingsDemoHover(kind string, inside bool, anchor woxui.Rect) {
	if inside {
		revision := a.settingsWindow.demoRevision.Add(1)
		util.Go(a.lifecycleCtx, "show settings demo after dwell", func() {
			if !a.tooltips.waitHoverTooltipDelay(&a.settingsWindow.demoRevision, revision) {
				return
			}
			apply := func() {
				if revision != a.settingsWindow.demoRevision.Load() {
					return
				}
				if current := a.settingsWindow.demo; current != nil && current.kind == kind && current.anchor == anchor {
					return
				}
				a.settingsWindow.demo = &settingsDemoState{kind: kind, anchor: anchor}
				a.themeSettings.preloadDemoWallpaper(true)
				a.settingsWindow.invalidateSettingsWindow()
			}
			if err := a.runOnUI("show settings demo", apply); err != nil {
				util.GetLogger().Warn(a.lifecycleCtx, err.Error())
			}
		})
		return
	}
	a.scheduleSettingsDemoHide(kind)
}

// scheduleSettingsDemoHide leaves time for the pointer to cross the popover gap.
func (a *App) scheduleSettingsDemoHide(kind string) {
	revision := a.settingsWindow.demoRevision.Add(1)
	util.Go(a.lifecycleCtx, "hide settings demo", func() {
		timer := time.NewTimer(160 * time.Millisecond)
		defer timer.Stop()
		select {
		case <-a.lifecycleCtx.Done():
			return
		case <-timer.C:
		}
		_ = a.runOnUI("hide settings demo", func() {
			if revision != a.settingsWindow.demoRevision.Load() || a.settingsWindow.demo == nil || a.settingsWindow.demo.kind != kind {
				return
			}
			a.settingsWindow.demo = nil
			a.settingsWindow.invalidateSettingsWindow()
		})
	})
}

// keepSettingsDemoHover cancels target-exit dismissal while the preview owns the pointer.
func (a *App) keepSettingsDemoHover(kind string, inside bool) {
	if inside {
		a.settingsWindow.demoRevision.Add(1)
		return
	}
	a.scheduleSettingsDemoHide(kind)
}

// buildSettingsDemoOverlay maps each title affordance to the shared onboarding demo component.
func (a *App) buildSettingsDemoOverlay(snapshot settingsSnapshot, width, height, scale float32) (woxwidget.Widget, float32, float32) {
	if a.settingsWindow.demo == nil {
		return nil, 0, 0
	}
	step := launcherview.OnboardingStep{ID: launcherview.StepQueryHotkeys, Title: a.language.translate("i18n:ui_query_hotkeys"), Accent: woxui.Color{R: 244, G: 63, B: 94, A: 255}}
	props := launcherview.OnboardingProps{
		Wallpaper: snapshot.theme.ThemeWallpaperImage, WallpaperBlurred: snapshot.theme.ThemeWallpaperBlurred,
		Labels: a.onboarding.onboardingLabels(), Theme: snapshot.palette, PreviewTheme: glassPreviewTheme(),
	}
	props.ThemePreviewMore = props.Labels["preview.more"]
	kind := a.settingsWindow.demo.kind
	switch kind {
	case webSearchFallbackDemo:
		props.WebSearchIcon = a.imageForSurface(fromCoreImage(icons.Get(icons.BrandGoogle)), physicalImageSize(26, scale), props.PreviewTheme.Background)
		step = launcherview.OnboardingStep{ID: launcherview.DemoWebSearchFallback, Title: a.language.translate("i18n:plugin_websearch_is_fallback"), Accent: woxui.Color{R: 59, G: 130, B: 246, A: 255}}
		props.Labels["demo.query"] = a.language.translate("i18n:ui_query_demo_websearch_query")
		props.Labels["demo.off"] = a.language.translate("i18n:ui_query_demo_websearch_off")
		props.Labels["demo.on"] = a.language.translate("i18n:ui_query_demo_websearch_on")
		props.Labels["demo.result"] = strings.ReplaceAll(a.language.translate("i18n:ui_query_demo_websearch_result"), "{query}", props.Labels["demo.query"])
		props.Labels["demo.empty"] = a.language.translate("i18n:ui_no_matches")
		props.Labels["demo.search"] = a.language.translate("i18n:plugin_websearch_search")
	case "query-hotkey-preset-normal":
		step = launcherview.OnboardingStep{ID: launcherview.DemoNormal, Title: a.language.translate("i18n:ui_query_hotkeys_preset_normal"), Accent: woxui.Color{R: 59, G: 130, B: 246, A: 255}}
		props.Labels["demo.tip"] = a.language.translate("i18n:ui_query_demo_normal_tip")
	case "query-hotkey-preset-web-panel":
		step = launcherview.OnboardingStep{ID: launcherview.DemoPreviewPanel, Title: a.language.translate("i18n:ui_query_hotkeys_preset_web_panel"), Accent: woxui.Color{R: 244, G: 63, B: 94, A: 255}}
		props.Labels["demo.tip"] = a.language.translate("i18n:ui_query_demo_preview_tip")
		props.Labels["demo.status"] = a.language.translate("i18n:ui_query_demo_status")
	case "query-hotkey-preset-silent":
		step = launcherview.OnboardingStep{ID: launcherview.DemoSilent, Title: a.language.translate("i18n:ui_query_hotkeys_preset_silent"), Accent: woxui.Color{R: 34, G: 197, B: 94, A: 255}}
		props.Labels["demo.tip"] = a.language.translate("i18n:ui_query_demo_silent_tip")
		props.Labels["demo.translating"] = a.language.translate("i18n:ui_query_demo_translating")
		props.Labels["demo.source"] = a.language.translate("i18n:ui_query_demo_source")
		props.Labels["demo.translation"] = a.language.translate("i18n:ui_query_demo_translation")
	case "query-aliases":
		step = launcherview.OnboardingStep{ID: launcherview.DemoAliases, Title: a.language.translate("i18n:ui_query_shortcuts"), Accent: woxui.Color{R: 167, G: 139, B: 250, A: 255}}
		props.Labels["demo.question"] = a.language.translate("i18n:ui_query_demo_alias_question")
		props.Labels["demo.tip"] = a.language.translate("i18n:ui_query_demo_alias_tip")
	case "tray-queries":
		step = launcherview.OnboardingStep{ID: launcherview.DemoTray, Title: a.language.translate("i18n:ui_tray_queries"), Accent: woxui.Color{R: 34, G: 197, B: 94, A: 255}}
		props.Labels["demo.question"] = a.language.translate("i18n:ui_query_demo_tray_question")
		props.Labels["demo.tip"] = a.language.translate("i18n:ui_query_demo_tray_tip")
		props.ThemePreviewOpen = a.language.translate("i18n:ui_theme_preview_open")
		props.Labels["demo.weather"] = a.language.translate("i18n:ui_query_demo_weather")
	case "query-hotkeys":
		props.MainHotkeyLabels = formatHotkeyLabels(snapshot.general.Data.MainHotkey)
		props.Labels["demo.question"] = a.language.translate("i18n:ui_query_hotkeys_demo_question")
		props.Labels["demo.tip"] = a.language.translate("i18n:ui_query_hotkeys_demo_tip")
		props.Labels["queryHotkeys.faces"] = a.language.translate("i18n:ui_select_emoji_group_faces")
		props.Labels["queryHotkeys.animals"] = a.language.translate("i18n:ui_select_emoji_group_animals")
	}
	return launcherview.SettingsDemoOverlay(props, step, a.settingsWindow.demo.anchor, width, height, snapshot.palette, func(inside bool) {
		a.keepSettingsDemoHover(kind, inside)
	})
}
