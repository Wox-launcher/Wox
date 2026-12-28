package view

import (
	"time"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

const (
	settingsDemoWidth  = float32(680)
	settingsDemoHeight = float32(460)
	settingsDemoMargin = float32(12)
)

// Settings-only scenes share the desktop chrome with onboarding.
const (
	DemoAliases           OnboardingStepID = "queryAliases"
	DemoTray              OnboardingStepID = "trayQueries"
	DemoNormal            OnboardingStepID = "queryHotkeysNormal"
	DemoPreviewPanel      OnboardingStepID = "queryHotkeysWebPanel"
	DemoSilent            OnboardingStepID = "queryHotkeysSilent"
	DemoWebSearchFallback OnboardingStepID = "webSearchFallback"
)

// DemoPreview keeps the timeline in milliseconds so longer reading pauses never slow typing.
func DemoPreview(props OnboardingProps, step OnboardingStep, width, height float32) woxwidget.Widget {
	var scene func(OnboardingProps, OnboardingStep, float32, float32, float32) woxwidget.Widget
	var duration time.Duration
	switch step.ID {
	case DemoWebSearchFallback:
		scene, duration = settingsWebSearchDemo, 12*time.Second
	case StepQueryHotkeys:
		scene, duration = settingsQueryHotkeysDemo, 10*time.Second
	case DemoAliases, DemoTray:
		scene, duration = settingsQueryComparison, 12*time.Second
	case DemoNormal, DemoPreviewPanel, DemoSilent:
		scene, duration = settingsPresetDemo, 9*time.Second
	default:
		return onboardingPreview(props, step, width, height)
	}
	return woxwidget.LoopAnimation{
		Key: woxwidget.Key("settings-demo-" + step.ID), Duration: duration,
		Builder: func(progress float32) woxwidget.Widget {
			return scene(props, step, width, height, progress*float32(duration.Milliseconds()))
		},
	}
}

// SettingsDemoOverlay places one reusable animated demo beside its title trigger.
func SettingsDemoOverlay(props OnboardingProps, step OnboardingStep, anchor woxui.Rect, windowWidth, windowHeight float32, theme woxcomponent.ControlTheme, onHover func(bool)) (woxwidget.Widget, float32, float32) {
	width := min(settingsDemoWidth, max(float32(160), windowWidth-settingsDemoMargin*2))
	height := min(settingsDemoHeight, max(float32(140), windowHeight-settingsDemoMargin*2))
	left := min(max(settingsDemoMargin, anchor.X+anchor.Width-width), max(settingsDemoMargin, windowWidth-width-settingsDemoMargin))
	top := anchor.Y + anchor.Height + settingsDemoMargin
	if top+height+settingsDemoMargin > windowHeight {
		top = max(settingsDemoMargin, anchor.Y-height-settingsDemoMargin)
	}
	preview := woxwidget.Container{
		Width: width, Height: height, Radius: 8, Color: theme.Background,
		BorderColor: settingsColorAlpha(theme.Text, 31), BorderWidth: 1,
		Child: woxwidget.Clip{Width: width, Height: height, Child: DemoPreview(props, step, width, height)},
	}
	overlay := woxwidget.Semantics{
		Key: woxwidget.Key("settings-demo-overlay-" + string(step.ID)), AutomationID: "settings-demo-overlay-" + string(step.ID), Role: woxui.AccessibilityRoleGroup, Label: step.Title,
		Child: woxwidget.Gesture{ID: "settings-demo-overlay-hover-" + string(step.ID), OnHover: onHover, Child: preview},
	}
	return overlay, left, top
}

// settingsDemoCaption reserves a consistent reading area above the action.
func settingsDemoCaption(p OnboardingProps, width float32, content woxwidget.Widget) woxwidget.StackChild {
	card := woxwidget.Container{
		Width: width * .9, Height: 60, Radius: 12, Color: settingsColorAlpha(p.PreviewTheme.Background, 246),
		Child: woxwidget.Align{Width: width * .9, Height: 60, Horizontal: .5, Vertical: .5, Child: content},
	}
	return woxwidget.StackChild{Top: demoHintTop(), Child: woxwidget.Align{Width: width, Horizontal: .5, Child: card}}
}

// settingsQueryHotkeysDemo compares typing a trigger with opening the same picker directly.
func settingsQueryHotkeysDemo(props OnboardingProps, step OnboardingStep, width, height, elapsedMS float32) woxwidget.Widget {
	// Hold both lines at full opacity from 3225 ms until the manual scene fades.
	const fadeStart, shortcutStart = 6625, 7000
	keys := props.MainHotkeyLabels
	if len(keys) == 0 {
		keys = demoDefaultHotkey(false)
	}
	keyOpacity := demoEnterHoldExit(elapsedMS, 0, 375, 1400, 1600)
	pressed := elapsedMS >= 412.5 && elapsedMS < 862.5
	windowOpacity := demoEnterHoldExit(elapsedMS, 675, 1050, fadeStart, shortcutStart)
	const trigger = "emoji "
	const spacePress = 1800
	query := trigger[:int(demoInterval(elapsedMS, 900, spacePress)*float32(len(trigger)))]
	if elapsedMS >= shortcutStart {
		keys = woxcomponent.FormatHotkeyLabels("Alt+Shift+E")
		keyOpacity = demoEnterHoldExit(elapsedMS, shortcutStart, 7450, 9625, 10000)
		pressed = elapsedMS >= 7600 && elapsedMS < 8200
		windowOpacity = demoEnterHoldExit(elapsedMS, 7900, 8350, 9625, 10000)
		query = trigger
	} else if elapsedMS >= 1600 {
		// Show the delimiter as a separate keystroke only on the manual path.
		keys = []string{"Space"}
		keyOpacity = demoEnterHoldExit(elapsedMS, 1600, spacePress, 2325, 2575)
		pressed = elapsedMS >= spacePress && elapsedMS < 2225
	}
	children := []woxwidget.StackChild{{
		Top: demoHintTop(), Child: woxwidget.Align{Width: width, Horizontal: .5,
			Child: onboardingDemoHotkey(keys, step.Accent, props.PreviewTheme, pressed, keyOpacity)},
	}}
	if windowOpacity > 0 {
		// Reserve the expanded slot while typing so the input stays in place when the grid opens.
		available := onboardingDemoDesktopContentBottom(height) - onboardingDemoHintContentTop()
		props.Theme.DensityScale = min(1, max(.5, available/290))
		props.PreviewTheme.Controls.DensityScale = props.Theme.DensityScale
		scale := props.Theme.Scaled
		window := onboardingDemoWindowProps{
			Width: width * .84, Height: scale(290), Backdrop: props.WallpaperBlurred, Theme: props.PreviewTheme, Window: props.Window,
			Opacity: 1, ShowQuery: true, Query: query, QueryHeight: scale(48), QueryFontSize: scale(21),
			ShowToolbar: true, TransparentToolbar: true, ToolbarHeight: scale(38), ActionMore: props.ThemePreviewMore,
		}
		// Keep the caret visible after the space so both paths show where typing resumes.
		window.QueryParts = []onboardingDemoQueryPart{{Text: query, Color: window.Theme.QueryText}, {Caret: true, Color: window.Theme.Cursor}}
		if query == trigger {
			window.PrimaryAction = props.Labels["queryHotkeys.paste"]
			window.HomepageRowHeight = scale(148)
			window.HomepageRow = func(w float32) woxwidget.Widget {
				return demoEmojiGrid(props, w,
					demoEmojiGroup{props.Labels["queryHotkeys.faces"], []string{"😀", "😃", "😄", "😁", "😆", "😅", "😂", "🤣", "😊", "😇", "🙂", "🙃"}},
					demoEmojiGroup{props.Labels["queryHotkeys.animals"], []string{"🐶", "🐱", "🐭", "🐹", "🐰", "🦊", "🐻", "🐼", "🐨", "🐯", "🦁", "🐮"}},
				)
			}
		}
		live := woxwidget.Opacity{Value: windowOpacity, Child: onboardingDemoWindow(window)}
		children = append(children, onboardingPlaceExpandedWidget(width, onboardingDemoHintContentTop(), onboardingDemoDesktopContentBottom(height), live, window.Width, window.Height))
	}
	if opacity := demoEnterHoldExit(elapsedMS, 2475, 2850, fadeStart, shortcutStart); opacity > 0 {
		children = append(children, woxwidget.StackChild{Child: woxwidget.Opacity{Value: opacity, Child: settingsQueryPrompt(props, width, height, elapsedMS-2475)}})
	}
	return onboardingDemoDesktop(props, step, width, height, false, children)
}

// The cross and question appear together so the cue refers to repeated typing.
func settingsQueryPrompt(props OnboardingProps, width, height, elapsedMS float32) woxwidget.Widget {
	pop := demoEaseOutCubic(demoInterval(elapsedMS, 0, 450))
	white := woxui.Color{R: 255, G: 255, B: 255, A: 255}
	message := woxwidget.Flex{Axis: woxwidget.Vertical, CrossAxisAlignment: woxwidget.CrossAxisCenter, Gap: 10, Children: []woxwidget.Widget{
		woxwidget.Transform{OriginX: .5, OriginY: .5, Matrix: woxui.ScaleTransform(pop, pop), Child: woxcomponent.CloseGlyph(44, woxui.Color{R: 255, G: 102, B: 112, A: 255})},
		woxwidget.TextBlock{Value: props.Labels["demo.question"], Width: width * .9, Centered: true, Style: woxui.TextStyle{Size: 18}, Color: white},
		woxwidget.TextBlock{Value: props.Labels["demo.tip"], Width: width * .9, Centered: true,
			Style: woxui.TextStyle{Size: 23, Weight: woxui.FontWeightSemibold}, Color: settingsColorAlpha(white, demoAlpha(demoInterval(elapsedMS, 450, 750)))},
	}}
	return woxwidget.Container{Width: width, Height: height, Color: woxui.Color{A: 204},
		Child: woxwidget.Align{Width: width, Height: height, Horizontal: .5, Vertical: .5, Child: message}}
}
