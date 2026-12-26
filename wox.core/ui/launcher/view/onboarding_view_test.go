package view

import (
	"runtime"
	"strings"
	"testing"
	"time"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func TestOnboardingViewExposesWindowAndChoiceOverlay(t *testing.T) {
	management := woxcomponent.ControlTheme{Background: woxui.Color{R: 22, G: 22, B: 26, A: 255}, Surface: woxui.Color{R: 37, G: 40, B: 48, A: 255}}
	view := OnboardingView(OnboardingProps{
		Width: 1040, Height: 800, ActiveStep: 0, ChoiceKind: "language",
		Steps:   []OnboardingStep{{ID: "welcome", Title: "Welcome", Accent: woxui.Color{G: 200, A: 255}}},
		Labels:  map[string]string{"title": "Set up Wox", "subtitle": "Quick setup", "back": "Back", "next": "Next"},
		Choices: []SettingsChoice{{Value: "en_US", Label: "English"}},
		Theme:   management, PreviewTheme: woxcomponent.Theme{Background: woxui.Color{R: 255, G: 255, B: 255, A: 255}},
	})
	root, ok := view.(woxwidget.Semantics)
	if !ok || root.AutomationID != "onboarding.window" {
		t.Fatalf("root = %#v, want onboarding window semantics", view)
	}
	stack, ok := root.Child.(woxwidget.Stack)
	if !ok || len(stack.Children) != 2 {
		t.Fatalf("root child = %#v, want body plus choice overlay", root.Child)
	}
	if body := stack.Children[0].Child.(woxwidget.Container); body.Color != management.Background {
		t.Fatal("preview theme restyled onboarding background")
	}
	dropdown, ok := stack.Children[1].Child.(woxwidget.Stateful)
	if !ok {
		t.Fatalf("choice overlay = %#v, want shared SettingsChoiceView", stack.Children[1].Child)
	}
	dropdownProps, ok := dropdown.Widget.(SettingsChoiceProps)
	if dropdownProps.Theme != management {
		t.Fatal("preview theme restyled onboarding popup")
	}
	if !ok || dropdownProps.ID != "onboarding-choice-picker" {
		t.Fatalf("choice props = %#v, want onboarding shared dropdown", dropdown.Widget)
	}
}

func TestOnboardingMainHotkeyPageLayout(t *testing.T) {
	page := onboardingPage(OnboardingProps{
		Width: 1040, MainHotkeyLabels: []string{"Alt", "Space"}, HotkeyStatus: "Available",
		Labels: map[string]string{"mainHotkey.body": "Choose a hotkey.", "hotkey.change": "Click to record", "hotkey.exercise": "Try {query}, then press {esc}."}, Theme: woxcomponent.ControlTheme{},
	}, OnboardingStep{ID: "mainHotkey", Title: "Set hotkey"}, 660).(woxwidget.Container)
	content := page.Child.(woxwidget.Flex)
	title := content.Children[1].(woxwidget.TextBlock)
	if !title.Centered || title.Width != 880 {
		t.Fatalf("title = %#v, want centered 880-wide title", title)
	}
	gap := content.Children[2].(woxwidget.Container)
	if gap.Height != 8 {
		t.Fatalf("title gap = %v, want 8", gap.Height)
	}
	if content.CrossAxisAlignment != woxwidget.CrossAxisCenter {
		t.Fatal("feature visual must be centered with the heading")
	}
	hotkeyVisual := content.Children[len(content.Children)-1].(woxwidget.Flex)
	if len(hotkeyVisual.Children) != 4 {
		t.Fatalf("main hotkey children = %d, want keys, status, preview and exercise", len(hotkeyVisual.Children))
	}
	tooltip := hotkeyVisual.Children[0].(woxwidget.Stateful).Widget.(woxcomponent.TooltipProps)
	if tooltip.Message != "Click to record" {
		t.Fatalf("main hotkey tooltip = %q, want %q", tooltip.Message, "Click to record")
	}
	preview := hotkeyVisual.Children[2].(woxwidget.Stack)
	grid := preview.Children[0].Child.(woxwidget.Painter)
	window := preview.Children[1].Child.(woxwidget.Align).Child.(woxwidget.Clip)
	if grid.Height != preview.Height || preview.Height != 238 || window.Width != 520 || window.Height+preview.Children[1].Top > grid.Height {
		t.Fatalf("calculator should fit the full grid, got %vx%v on %v", window.Width, window.Height, grid.Height)
	}
}

func TestOnboardingFinishQueryChrome(t *testing.T) {
	queryPreview := onboardingQueryPreview(OnboardingProps{Theme: woxcomponent.ControlTheme{
		Surface: woxui.Color{R: 35, G: 35, B: 38, A: 255}, Border: woxui.Color{R: 255, G: 255, B: 255, A: 40}, Text: woxui.Color{R: 245, G: 245, B: 247, A: 255},
	}, PreviewTheme: woxcomponent.Theme{
		ActionBackground: woxui.Color{R: 35, G: 35, B: 38, A: 255}, PreviewSplit: woxui.Color{R: 255, G: 255, B: 255, A: 40}, ResultTitle: woxui.Color{R: 245, G: 245, B: 247, A: 255},
	}}, 480, "setting").(woxwidget.Stack)
	if queryPreview.Width != 544 || queryPreview.Height != 104 {
		t.Fatalf("query preview = %vx%v, want 544x104 chrome", queryPreview.Width, queryPreview.Height)
	}
	chrome := queryPreview.Children[0].Child.(woxwidget.Painter)
	displayList := &woxui.DisplayList{}
	chrome.Paint(displayList, woxui.Rect{Width: chrome.Width, Height: chrome.Height})
	if displayList.CommandCount() != 10 {
		t.Fatalf("query preview chrome commands = %d, want ambient shadow, contact shadow, surface, and border", displayList.CommandCount())
	}
	if _, ok := DemoPreview(OnboardingProps{Theme: woxcomponent.ControlTheme{}}, OnboardingStep{ID: "welcome"}, 640, 360).(woxwidget.LoopAnimation); !ok {
		t.Fatal("settings DemoPreview no longer exposes the preserved animated demo")
	}
}

func TestOnboardingWelcomeShowsAppAfterTyping(t *testing.T) {
	props := OnboardingProps{
		WelcomeAppIcon:   &woxui.Image{Width: 48, Height: 48},
		Labels:           map[string]string{"welcome.app": "Google Chrome", "welcome.appType": "应用程序"},
		ThemePreviewOpen: "打开", ThemePreviewMore: "操作",
	}
	complete := onboardingLauncherDemoProps(props, 640, StepWelcome)
	if !complete.ShowToolbar || !complete.TransparentToolbar {
		t.Fatal("welcome actions should sit directly on the launcher background")
	}
	if len(complete.QueryParts) != 2 || complete.QueryParts[0].Text != "chr" || !complete.QueryParts[1].Caret {
		t.Fatalf("welcome query = %+v, want chr with a caret", complete.QueryParts)
	}
	if complete.ResultsOpacity != 1 || complete.PrimaryAction != "打开" || complete.ActionMore != "操作" {
		t.Fatalf("settled welcome demo = %+v", complete)
	}
	if len(complete.Results) != 1 || complete.Results[0].Title != "Google Chrome" || complete.Results[0].Icon != props.WelcomeAppIcon || complete.Results[0].Subtitle != "应用程序" || !complete.Results[0].Selected {
		t.Fatalf("welcome demo should show the selected app, got %+v", complete.Results)
	}
	props.motion = &onboardingMotion{elapsedMS: 480}
	typing := onboardingLauncherDemoProps(props, 640, StepWelcome)
	if typing.QueryParts[0].Text != "ch" || typing.ResultsOpacity != 0 {
		t.Fatal("result should wait until the last key")
	}
	if woxcomponent.LauncherDemoWindow(typing).Height >= woxcomponent.LauncherDemoWindow(complete).Height {
		t.Fatal("the launcher should grow down to reveal the result")
	}
}

func TestOnboardingQueryPreviewUsesConfiguredGlance(t *testing.T) {
	props := OnboardingProps{
		GlanceEnabled: true, GlanceValue: "62%", Theme: woxcomponent.ControlTheme{},
	}
	preview := onboardingQueryPreview(props, 480, "setting").(woxwidget.Stack)
	query := preview.Children[1].Child.(woxwidget.Container).Child.(woxwidget.Flex)
	trailing := query.Children[len(query.Children)-1].(woxwidget.Expanded).Child.(woxwidget.Align).Child
	measurer := &glanceTestMeasurer{}
	woxwidget.MeasureStateless(measurer, trailing, 480)
	if measurer.line != "62%" {
		t.Fatalf("query glance value = %q, want configured value", measurer.line)
	}

	props.GlanceEnabled = false
	preGlance := onboardingQueryPreview(props, 480, "setting").(woxwidget.Stack)
	preQuery := preGlance.Children[1].Child.(woxwidget.Container).Child.(woxwidget.Flex)
	if _, ok := preQuery.Children[len(preQuery.Children)-1].(woxwidget.Expanded).Child.(woxwidget.Align).Child.(woxwidget.Image); !ok {
		t.Fatalf("disabled Glance query trailing = %T, want search glyph Image", preQuery.Children[len(preQuery.Children)-1].(woxwidget.Expanded).Child.(woxwidget.Align).Child)
	}
}

func TestOnboardingHotkeyButtonDoesNotConsumeRecordedCombos(t *testing.T) {
	for _, recording := range []bool{false, true} {
		activated := false
		visual := onboardingMainHotkeyVisual(OnboardingProps{
			MainHotkeyLabels: []string{"Alt", "Space"}, HotkeyRecording: recording,
			OnRecordHotkey: func() { activated = true },
		}, 660, woxui.Color{}).(woxwidget.Flex)
		button := visual.Children[0].(woxwidget.Semantics).Child.(woxwidget.Focusable)
		for _, key := range []woxui.Key{woxui.KeySpace, woxui.KeyEnter} {
			if button.OnKey(woxui.KeyEvent{Key: key, Down: true, Modifiers: woxui.KeyModifierAlt}) || activated {
				t.Fatalf("button consumed Alt+%s while recording=%v", key, recording)
			}
		}
		if handled := button.OnKey(woxui.KeyEvent{Key: woxui.KeySpace, Down: true}); handled != !recording || activated != !recording {
			t.Fatalf("plain Space activation while recording=%v: handled=%v activated=%v", recording, handled, activated)
		}
	}
}

func TestOnboardingHotkeyConflictDisablesNext(t *testing.T) {
	footer := onboardingFooter(OnboardingProps{
		Width: 1040, NextDisabled: true, Steps: []OnboardingStep{{ID: "mainHotkey", Title: "Hotkey"}, {ID: "finish", Title: "Finish"}},
		Labels: map[string]string{"next": "Next", "finish": "Finish"}, Theme: woxcomponent.ControlTheme{},
	}, 0).(woxwidget.Container)
	stack := footer.Child.(woxwidget.Align).Child.(woxwidget.Stack)
	next := stack.Children[len(stack.Children)-1].Child.(woxwidget.Semantics)
	if !next.Disabled || len(next.Actions) != 0 {
		t.Fatalf("next semantics = %#v, want disabled while hotkey conflicts", next)
	}
	dots := stack.Children[0].Child.(woxwidget.Align).Child.(woxwidget.Flex)
	future := dots.Children[1].(woxwidget.Stateful).Widget.(woxcomponent.TooltipProps).Child.(woxwidget.Semantics)
	if !future.Disabled || len(future.Actions) != 0 {
		t.Fatalf("future progress dot = %#v, want disabled while hotkey conflicts", future)
	}
}

func TestOnboardingQueryHotkeysPreviewIndependently(t *testing.T) {
	selected := -1
	p := OnboardingProps{QueryHotkeys: []OnboardingQueryHotkey{
		{Kind: OnboardingClipboard, Name: "Clipboard history", Query: "cb", Keys: []string{"Ctrl", "V"}, Enabled: true},
		{Kind: OnboardingEmoji, Name: "Emoji", Query: "emoji rocket", Keys: []string{"Alt", "E"}, Preview: true},
		{Kind: OnboardingPlugins, Name: "Plugins", Query: OnboardingAwakeQuery, Keys: []string{"Alt", "P"}},
	}, OnPreviewQueryHotkey: func(i int) { selected = i }}
	visual := onboardingQueryHotkeysVisual(p, 860, woxui.Color{}).(woxwidget.Flex)
	split := visual.Children[0].(woxwidget.Flex)
	rows := split.Children[0].(woxwidget.Flex).Children
	if len(visual.Children) != 1 || len(rows) != 3 || len(split.Children) != 2 {
		t.Fatal("expected just three examples and a launcher preview")
	}
	for i, row := range rows {
		example := row.(woxwidget.Flex).Children[0].(woxwidget.Semantics)
		if example.Selected != (i == 1) {
			t.Fatal("selection followed opt-in")
		}
		if err := example.OnAction(woxui.AccessibilityActionActivate, ""); err != nil || selected != i {
			t.Fatal("wrong example preview")
		}
	}
	if p.QueryHotkeys[1].Enabled || !p.QueryHotkeys[0].Enabled {
		t.Fatal("preview modified the enabled shortcuts")
	}
	p.Theme.DensityScale = 1.2
	p.QueryHotkeys[1].Keys = []string{"Ctrl", "Shift", "Alt", "Backspace"}
	p.QueryHotkeys[1].Error = true
	p.QueryHotkeys[1].Status = "Conflict"
	visual = onboardingQueryHotkeysVisual(p, 760, woxui.Color{}).(woxwidget.Flex)
	if visual.Children[0].(woxwidget.Flex).Axis != woxwidget.Vertical || visual.Children[1].(woxwidget.TextBlock).Value != "Conflict" {
		t.Fatal("narrow preview or error feedback missing")
	}
}

func TestOnboardingQueryPreviewsMatchPluginLayouts(t *testing.T) {
	icon := &woxui.Image{Width: 32, Height: 32}
	p := OnboardingProps{Labels: map[string]string{"queryHotkeys.travel": "Travel & Places", "queryHotkeys.ai": "AI Matches", "queryHotkeys.paste": "Paste", "plugins.install": "Install"}}
	emoji := onboardingQueryDemo(p, OnboardingQueryHotkey{Kind: OnboardingEmoji, Query: "emoji rocket", Icon: icon}, 420)
	if emoji.Query != "emoji rocket" || len(emoji.Results) > 0 || emoji.HomepageRow == nil || emoji.QueryAccessory.(woxwidget.Image).Source != icon || emoji.PrimaryAction != "Paste" {
		t.Fatal("emoji needs a grid, plugin icon and paste action")
	}
	groups := emoji.HomepageRow(400).(woxwidget.Container).Child.(woxwidget.Flex).Children
	rocket := groups[0].(woxwidget.Flex).Children[1].(woxwidget.Flex).Children[0].(woxwidget.Container)
	related := groups[1].(woxwidget.Flex).Children[1].(woxwidget.Flex)
	if rocket.BorderWidth != 2 || rocket.Child.(woxwidget.Align).Child.(woxwidget.Text).Value != "🚀" || len(related.Children) < 4 {
		t.Fatal("missing selected rocket or related grid")
	}
	cb := onboardingQueryDemo(p, OnboardingQueryHotkey{Kind: OnboardingClipboard, Query: "cb"}, 420)
	p.Plugins = []OnboardingPlugin{{ID: OnboardingAwakeID, Name: "Focus"}}
	plugins := onboardingQueryDemo(p, OnboardingQueryHotkey{Kind: OnboardingPlugins, Query: OnboardingAwakeQuery}, 420)
	if len(cb.Results) != 3 || !cb.Results[0].Selected || plugins.Results[0].Title != "Focus" || plugins.PrimaryAction != "Install" || !cb.TransparentToolbar || !emoji.TransparentToolbar {
		t.Fatal("unexpected launcher results or actions")
	}
}

func TestOnboardingHotkeyRecordingHighlightsKeyBorders(t *testing.T) {
	accent := woxui.Color{G: 184, A: 255}
	main := onboardingMainHotkeyVisual(OnboardingProps{
		MainHotkeyLabels: []string{"Alt", "Space"}, HotkeyRecording: true, Labels: map[string]string{}, Theme: woxcomponent.ControlTheme{},
	}, 640, accent).(woxwidget.Flex)
	mainStateful := main.Children[0].(woxwidget.Semantics).Child.(woxwidget.Focusable).Child.(woxwidget.Stateful)
	mainState := mainStateful.CreateState().(*onboardingHotkeyButtonState)
	mainGesture := mainState.Build(woxwidget.StateContext{}, mainStateful.Widget).(woxwidget.Gesture)
	if mainGesture.Cursor != woxui.PointerCursorHand {
		t.Fatalf("main hotkey cursor = %v, want PointerCursorHand", mainGesture.Cursor)
	}
	mainKey := mainGesture.Child.(woxwidget.Wrap).Children[0].(woxwidget.Stack).Children[1].Child.(woxwidget.Container)
	recordingBorder := onboardingHotkeyRecordingBorder(woxcomponent.ControlTheme{})
	if mainKey.Width != 68 || mainKey.Height != 55 || mainKey.Radius != 10 || mainKey.BorderColor != recordingBorder || mainKey.BorderWidth != 2 {
		t.Fatalf("main recording key = %#v", mainKey)
	}

}

func TestOnboardingMainHotkeyHoverAndScaledKeycaps(t *testing.T) {
	props := OnboardingProps{
		MainHotkeyLabels: []string{"Alt", "Right Shift"},
		GlanceEnabled:    true,
		GlanceValue:      "175.8 MB",
		Labels:           map[string]string{"finish.query": "setting", "hotkey.copy": "复制"},
		CalculatorIcon:   &woxui.Image{Width: 56, Height: 56},
		Theme: woxcomponent.ControlTheme{
			Text:            woxui.Color{R: 240, G: 240, B: 240, A: 255},
			TextSecondary:   woxui.Color{R: 160, G: 160, B: 160, A: 255},
			Border:          woxui.Color{R: 255, G: 255, B: 255, A: 80},
			InputBackground: woxui.Color{R: 28, G: 28, B: 30, A: 255},
			Hover:           woxui.Color{R: 48, G: 48, B: 52, A: 255},
		},
	}
	visual := onboardingMainHotkeyVisual(props, 640, woxui.Color{G: 184, A: 255}).(woxwidget.Flex)
	stateful := visual.Children[0].(woxwidget.Semantics).Child.(woxwidget.Focusable).Child.(woxwidget.Stateful)
	state := stateful.CreateState().(*onboardingHotkeyButtonState)
	idleGesture := state.Build(woxwidget.StateContext{}, stateful.Widget).(woxwidget.Gesture)
	if idleGesture.Cursor != woxui.PointerCursorHand {
		t.Fatalf("idle hotkey cursor = %v, want PointerCursorHand", idleGesture.Cursor)
	}
	idleKeys := idleGesture.Child.(woxwidget.Wrap)
	altKey := idleKeys.Children[0].(woxwidget.Stack).Children[1].Child.(woxwidget.Container)
	backspaceKey := idleKeys.Children[1].(woxwidget.Flex).Children[1].(woxwidget.Stack).Children[1].Child.(woxwidget.Container)
	if backspaceKey.Width <= altKey.Width {
		t.Fatalf("Right Shift width %v should exceed Alt width %v", backspaceKey.Width, altKey.Width)
	}

	state.hovered = true
	hoverGesture := state.Build(woxwidget.StateContext{}, stateful.Widget).(woxwidget.Gesture)
	hoverAlt := hoverGesture.Child.(woxwidget.Wrap).Children[0].(woxwidget.Stack).Children[1].Child.(woxwidget.Container)
	if hoverAlt.Color == altKey.Color || hoverAlt.BorderColor == altKey.BorderColor {
		t.Fatalf("hover state did not update keycap appearance: idle=(%#v,%#v) hover=(%#v,%#v)",
			altKey.Color, altKey.BorderColor, hoverAlt.Color, hoverAlt.BorderColor)
	}

	scaledProps := props
	scaledProps.Theme.DensityScale = 1.2
	scaledVisual := onboardingMainHotkeyVisual(scaledProps, 640, woxui.Color{G: 184, A: 255}).(woxwidget.Flex)
	scaledStateful := scaledVisual.Children[0].(woxwidget.Semantics).Child.(woxwidget.Focusable).Child.(woxwidget.Stateful)
	scaledState := scaledStateful.CreateState().(*onboardingHotkeyButtonState)
	scaledAlt := scaledState.Build(woxwidget.StateContext{}, scaledStateful.Widget).(woxwidget.Gesture).Child.(woxwidget.Wrap).Children[0].(woxwidget.Stack).Children[1].Child.(woxwidget.Container)
	if scaledAlt.Width <= altKey.Width || scaledAlt.Height <= altKey.Height {
		t.Fatalf("scaled keycap did not grow: normal=%vx%v scaled=%vx%v", altKey.Width, altKey.Height, scaledAlt.Width, scaledAlt.Height)
	}

	demo := onboardingLauncherDemoProps(props, 640, StepMainHotkey)
	if len(demo.QueryParts) != 1 || demo.QueryParts[0].Text != "1+1" || demo.QueryAccessory != nil || !demo.TransparentToolbar {
		t.Fatal("the hotkey example should show the calculation without a resting caret or Glance")
	}
	if len(demo.Results) != 1 || demo.Results[0].Title != "2" || demo.Results[0].Icon != props.CalculatorIcon || demo.PrimaryAction != "复制" {
		t.Fatalf("hotkey exercise should offer to copy the calculator result, got %+v", demo)
	}
	finish := onboardingFinishVisual(props, 640, woxui.Color{G: 184, A: 255}).(woxwidget.Flex)
	finishQuery := finish.Children[0].(woxwidget.Stack).Children[1].Child.(woxwidget.Align).Child.(woxwidget.Stack)
	finishFlex := finishQuery.Children[1].Child.(woxwidget.Container).Child.(woxwidget.Flex)
	accessory := finishFlex.Children[len(finishFlex.Children)-1].(woxwidget.Expanded).Child.(woxwidget.Align).Child
	measurer := &glanceTestMeasurer{}
	woxwidget.MeasureStateless(measurer, accessory, finishQuery.Width)
	if measurer.line != props.GlanceValue {
		t.Fatalf("finish preview Glance value = %q, want %q", measurer.line, props.GlanceValue)
	}
}

// Keep the exercise visible on smaller screens without resizing the launcher text.
func TestOnboardingMainHotkeyCompactLayout(t *testing.T) {
	props := OnboardingProps{Width: 760, Height: 680, Theme: woxcomponent.ControlTheme{DensityScale: 1.2}, Labels: map[string]string{"hotkey.exercise": "Type {query}, then press {esc}."}}
	height := props.Height - props.Theme.Scaled(OnboardingHeaderHeight) - props.Theme.Scaled(OnboardingFooterHeight)
	page := onboardingPage(props, OnboardingStep{ID: StepMainHotkey}, height).(woxwidget.Container).Child.(woxwidget.Flex)
	visual := page.Children[5].(woxwidget.Flex)
	stage := visual.Children[2].(woxwidget.Stack)
	window := stage.Children[1].Child.(woxwidget.Align).Child.(woxwidget.Clip)
	if window.Height+stage.Children[1].Top > stage.Height || window.Width != props.Theme.Scaled(520) {
		t.Fatal("large calculator should fit the compact stage at its natural scale")
	}
	size := woxwidget.MeasureStateless(&glanceTestMeasurer{}, page, props.Width)
	if size.Height > height {
		t.Fatalf("exercise extends beyond viewport: %v > %v", size.Height, height)
	}
}

// Only key faces use the platform symbols. Assistive technology still reads key names.
func TestOnboardingMainHotkeyPlatformLabels(t *testing.T) {
	props := OnboardingProps{MainHotkeyLabels: []string{"Cmd", "Space"}}
	visual := onboardingMainHotkeyVisual(props, 640, woxui.Color{}).(woxwidget.Flex)
	control := visual.Children[0].(woxwidget.Semantics)
	if control.Label != "Cmd + Space" {
		t.Fatalf("accessible shortcut = %q", control.Label)
	}
	stateful := control.Child.(woxwidget.Focusable).Child.(woxwidget.Stateful)
	gesture := stateful.CreateState().Build(woxwidget.StateContext{}, stateful.Widget).(woxwidget.Gesture)
	keys := gesture.Child.(woxwidget.Wrap).Children
	first := keys[0].(woxwidget.Stack).Children[1].Child.(woxwidget.Container)
	label := first.Child.(woxwidget.Align).Child.(woxwidget.Text).Value
	want := "Cmd"
	if runtime.GOOS == "darwin" {
		want = "⌘"
	}
	if label != want || keys[1].(woxwidget.Flex).Children[1].(woxwidget.Stack).Width != 119 {
		t.Fatalf("expected %q and wide space bar, got %q", want, label)
	}
}

func TestOnboardingHotkeyTryAndTriedVisualFeedback(t *testing.T) {
	accent := woxui.Color{R: 20, G: 184, B: 166, A: 255}
	secondary := woxui.Color{R: 160, G: 160, B: 160, A: 255}
	props := OnboardingProps{
		MainHotkeyLabels: []string{"Alt", "Space"},
		Steps:            []OnboardingStep{{ID: "mainHotkey", Title: "Main hotkey", Accent: accent}},
		Labels: map[string]string{
			"hotkey.exercise": "Try typing {query} in Wox, then press {esc} to return.",
			"hotkey.change":   "Click to change",
		},
		Theme: woxcomponent.ControlTheme{
			Text:          woxui.Color{R: 240, G: 240, B: 240, A: 255},
			TextSecondary: secondary,
			Border:        woxui.Color{R: 255, G: 255, B: 255, A: 80},
		},
	}

	mainIdle := onboardingMainHotkeyVisual(props, 640, accent).(woxwidget.Flex)
	idleTooltip := mainIdle.Children[0].(woxwidget.Stateful).Widget.(woxcomponent.TooltipProps)
	if idleTooltip.Message != "Click to change" || !idleTooltip.PreferAbove || !idleTooltip.CenterX {
		t.Fatalf("main hotkey tooltip = %#v, want centered above 'Click to change'", idleTooltip)
	}
	idleStatusIcon := mainIdle.Children[1].(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Image)
	wantKeyboard := woxcomponent.KeyboardGlyph(16, secondary).(woxwidget.Image)
	if idleStatusIcon.Source != wantKeyboard.Source {
		t.Fatal("main hotkey status icon before try should be keyboard glyph")
	}
	if len(mainIdle.Children) != 4 {
		t.Fatal("the initial exercise must explain how to try a calculation")
	}
	recordingProps := props
	recordingProps.HotkeyRecording = true
	mainRecording := onboardingMainHotkeyVisual(recordingProps, 640, accent).(woxwidget.Flex)
	if _, ok := mainRecording.Children[0].(woxwidget.Semantics); !ok {
		t.Fatalf("recording main hotkey child = %T, want Semantics without tooltip", mainRecording.Children[0].(woxwidget.Align).Child)
	}

	triedProps := props
	triedProps.MainHotkeyTried = true

	mainTried := onboardingMainHotkeyVisual(triedProps, 640, accent).(woxwidget.Flex)
	triedStatusIcon := mainTried.Children[1].(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Image)
	wantCheck := woxcomponent.CheckCircleGlyph(16, accent).(woxwidget.Image)
	if triedStatusIcon.Source != wantCheck.Source {
		t.Fatal("main hotkey status icon after try should be check circle glyph")
	}
	if len(mainTried.Children) != 4 {
		t.Fatal("opening Wox alone must not complete the calculation")
	}
	for _, state := range []OnboardingProps{{FirstSearchDone: true}, {HotkeyRecording: true}, {HotkeyError: true}} {
		state.Labels = props.Labels
		state.MainHotkeyTried = true
		visual := onboardingMainHotkeyVisual(state, 640, accent).(woxwidget.Flex)
		if len(visual.Children) != 3 {
			t.Fatal("exercise should be hidden while recording, blocked or complete")
		}
		status := visual.Children[1].(woxwidget.Container).Child.(woxwidget.Flex).Children[1].(woxwidget.TextBlock)
		if (status.Color == accent) != state.FirstSearchDone {
			t.Fatal("recording or error must override earlier success")
		}
	}
}

// Plugin cards show an example keyword and keep the store hint as passive text.
func TestOnboardingPluginsVisualUsesStoreMetadataAndInstallActions(t *testing.T) {
	icon := &woxui.Image{Width: 144, Height: 144}
	clickedID := ""
	props := OnboardingProps{
		Plugins: []OnboardingPlugin{
			{ID: "focus", Name: "Focus", Keyword: "focus", Description: "Help you focus", Icon: icon},
			{ID: "gallery", Name: "Gallery", Description: "Search images", Installed: true},
			{ID: "ip", Name: "Region Demo", Keyword: "ip", Installing: true},
		},
		Labels: map[string]string{"plugins.install": "Install", "plugins.installing": "Installing", "plugins.installed": "Installed", "plugins.more": "More in Store"},
		Theme:  woxcomponent.ControlTheme{Success: woxui.Color{G: 222, A: 255}}, OnInstallPlugin: func(id string) { clickedID = id },
	}
	visual := onboardingPluginsVisual(props, 880).(woxwidget.Flex)
	grid := visual.Children[0].(woxwidget.Grid)
	if grid.Columns != 3 || len(grid.Children) != 3 || visual.Children[1].(woxwidget.TextBlock).Value != "More in Store" {
		t.Fatal("expected three cards and the original non-interactive store hint")
	}
	first := grid.Children[0].(woxwidget.Container).Child.(woxwidget.Flex).Children
	image := first[0].(woxwidget.Align).Child.(woxwidget.Image)
	keyword := first[6].(woxwidget.Container).Child.(woxwidget.TextBlock)
	button := first[len(first)-1].(woxwidget.Semantics)
	if image.Source != icon || image.Width != OnboardingPluginIconSize || image.Height != image.Width || keyword.Value != "focus" || button.Label != "Install" {
		t.Fatalf("plugin card = icon %#v keyword %q button %#v", image.Source, keyword.Value, button)
	}
	focusedControlGesture(button).OnTap()
	if clickedID != "focus" {
		t.Fatalf("install action id = %q", clickedID)
	}
	second := grid.Children[1].(woxwidget.Container).Child.(woxwidget.Flex).Children
	status := second[len(second)-1].(woxwidget.Align).Child.(woxwidget.Flex).Children[1].(woxwidget.Text)
	if status.Value != "Installed" || status.Color != props.Theme.Success || second[6].(woxwidget.Container).Child != nil {
		t.Fatal("installed card should show success and omit the missing keyword")
	}
	third := grid.Children[2].(woxwidget.Container).Child.(woxwidget.Flex).Children
	busy := third[len(third)-1].(woxwidget.Semantics)
	if !busy.Disabled || busy.Label != "Installing" || focusedControlGesture(busy).OnTap != nil {
		t.Fatal("installing card must prevent duplicate installs")
	}
}

// Verify the real scroll layout and keyboard targets with both platform recommendation counts.
func TestOnboardingPluginCardsLayout(t *testing.T) {
	for _, tc := range []struct {
		width, density float32
		count, columns int
	}{
		{1040, 1, 3, 3}, {1040, 1, 4, 4}, {760, 1.2, 3, 3}, {760, 1.2, 4, 2},
	} {
		props := OnboardingProps{
			Width: tc.width, Height: 800, ReducedMotion: true, Theme: woxcomponent.ControlTheme{DensityScale: tc.density},
			Steps:  []OnboardingStep{{ID: StepPlugins, Title: "Extend Wox with plugins"}},
			Labels: map[string]string{"plugins.install": "インストール", "plugins.more": "You can install more later from the plugin store"},
		}
		clicked := ""
		props.OnInstallPlugin = func(id string) { clicked = id }
		names := []string{"Focus", "Gallery", "Region Demo", "Windows Demo"}
		for _, name := range names[:tc.count] {
			props.Plugins = append(props.Plugins, OnboardingPlugin{ID: name, Name: name, Description: "Help you focus during long tasks."})
		}
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return OnboardingView(props) })
		host.AttachServices(actionSearchHostServices{})
		frame := func() {
			host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: props.Width, Height: props.Height}, Scale: 1.5})
		}
		frame()
		var first, prev woxui.Rect
		for index, name := range names[:tc.count] {
			rect, ok := host.BoundsForKey(woxwidget.Key("onboarding-plugin-install-" + name))
			if !ok || rect.Height != props.Theme.Scaled(woxcomponent.SettingsControlHeight) || rect.X < 0 || rect.X+rect.Width > props.Width {
				t.Fatalf("%+v: invalid button bounds for %s: %+v", tc, name, rect)
			}
			if index == 0 {
				first = rect
			} else if index%tc.columns == 0 {
				if rect.X != first.X || rect.Y <= prev.Y+prev.Height {
					t.Fatalf("%+v: expected new row at %s: %+v", tc, name, rect)
				}
			} else if rect.Y != prev.Y || rect.X < prev.X+prev.Width {
				t.Fatalf("%+v: misaligned %s: %+v after %+v", tc, name, rect, prev)
			}
			prev = rect
		}
		last := names[tc.count-1]
		if !host.FocusAutomationID("onboarding-plugin-install-"+last) || !host.Key(woxui.KeyEvent{Key: woxui.KeyEnter, Down: true}) || clicked != last {
			t.Fatalf("%+v: keyboard installed %q, want %q", tc, clicked, last)
		}
		frame()
		props.Plugins[0].Installed = true
		frame()
		if _, ok := host.BoundsForKey("onboarding-plugin-install-Focus"); ok {
			t.Fatal("installed card still exposes an install action")
		}
		host.Dispose()
	}
}

func TestOnboardingThemesUseLeftListAndSettingsPreviewStage(t *testing.T) {
	selectedID := ""
	wallpaper := &woxui.Image{Width: 64, Height: 32}
	blurred := &woxui.Image{Width: 64, Height: 32}
	glass := woxcomponent.Theme{
		Background:        woxui.Color{R: 22, G: 22, B: 26, A: 148},
		ToolbarBackground: woxui.Color{R: 22, G: 22, B: 26, A: 4},
	}
	accent := woxui.Color{R: 20, G: 184, B: 166, A: 255}
	props := OnboardingProps{
		Width: 1040, Height: 800, Steps: []OnboardingStep{{ID: StepTheme, Title: "Personalize Wox", Accent: accent}},
		Labels: map[string]string{"glance.enable": "Enable Glance", "glance.enable.body": "Show the time or memory usage on the right side of the search box."},
		Themes: []OnboardingTheme{
			{ID: "glass", Name: "Wox Glass", Selected: true, PreviewTheme: glass},
			{ID: "dark", Name: "Wox Dark"},
			{ID: "light", Name: "Wox Light"},
			{ID: "jade", Name: "Wox Jade"},
		},
		Wallpaper:         wallpaper,
		WallpaperBlurred:  blurred,
		ThemePreviewTitle: "wox",
		GlanceEnabled:     true, GlanceLabel: "Time", GlanceValue: "12:00", OnToggleGlance: func(bool) {},
		ThemePreviewTexts: []string{"Wox", "Wox Settings", "Wox Plugins"},
		ThemePreviewSubs:  []string{"Launcher", "Settings", "Plugins"},
		ThemePreviewOpen:  "Open",
		ThemePreviewMore:  "动作",
		Theme:             woxcomponent.ControlTheme{},
		OnSelectTheme:     func(id string) { selectedID = id },
	}
	visual := onboardingFeatureVisual(props, props.Steps[0], 880, 516).(woxwidget.Flex)
	split := visual.Children[0].(woxwidget.Flex)
	if split.Axis != woxwidget.Horizontal || len(split.Children) != 2 {
		t.Fatalf("theme layout = axis %v children %d, want horizontal list + preview", split.Axis, len(split.Children))
	}
	column := split.Children[0].(woxwidget.Align)
	list := column.Child.(woxwidget.Flex)
	if list.Axis != woxwidget.Vertical || len(list.Children) != 4 {
		t.Fatalf("theme list = axis %v items %d, want just the four themes", list.Axis, len(list.Children))
	}
	stage := split.Children[1].(woxwidget.Stack)
	glance := visual.Children[2].(woxwidget.Align)
	if stage.Height != column.Height || glance.Width != column.Width+split.Gap+stage.Width || visual.Children[1].(woxwidget.Container).Width != glance.Width {
		t.Fatal("Glance must span both aligned theme columns")
	}
	row := glance.Child.(woxwidget.Flex)
	if !row.Children[3].(woxwidget.Semantics).Checked || row.Children[2].(woxwidget.Semantics).Value != "Time" {
		t.Fatal("theme page did not reflect the configured Glance")
	}
	firstItem := list.Children[0].(woxwidget.Semantics)
	if !firstItem.Selected {
		t.Fatal("selected theme row does not expose selected semantics")
	}
	firstContainer := focusedControlGesture(firstItem).Child.(woxwidget.Container)
	if firstContainer.BorderColor != (woxui.Color{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("selected theme border = %#v, want white", firstContainer.BorderColor)
	}
	firstRow := firstContainer.Child.(woxwidget.Align).Child.(woxwidget.Flex)
	if len(firstRow.Children) != 3 {
		t.Fatalf("selected theme row children = %d, want swatch, title, and check badge", len(firstRow.Children))
	}
	assertOnboardingCheck(t, firstRow.Children[2], 16, accent)
	secondItem := list.Children[1].(woxwidget.Semantics)
	focusedControlGesture(secondItem).OnTap()
	if selectedID != "dark" {
		t.Fatalf("selected theme id = %q, want dark", selectedID)
	}

	if stageWallpaper := stage.Children[1].Child.(woxwidget.Image); stageWallpaper.Source != wallpaper {
		t.Fatal("onboarding theme preview stage did not forward sharp wallpaper")
	}
	demo := stage.Children[2].Child.(woxwidget.Align).Child.(woxwidget.Clip)
	if demo.Height != themeCatalogDemoWindow(ThemeSettingsProps{PreviewResults: make([]woxcomponent.LauncherDemoResult, len(props.ThemePreviewTexts))}, props.Themes[0].PreviewTheme, demo.Width, 500).Height {
		t.Fatal("the compact theme stage clipped the launcher demo")
	}
	if demoBackdrop := demo.Child.(woxwidget.Stack).Children[0].Child.(woxwidget.Image); demoBackdrop.Source != blurred {
		t.Fatal("onboarding theme preview demo did not forward blurred wallpaper")
	}
	children := demo.Child.(woxwidget.Stack).Children
	toolbar := children[len(children)-2].Child.(woxwidget.Container).Child.(woxwidget.Clip).Child.(woxwidget.Stack)
	if fill := toolbar.Children[0].Child.(woxwidget.Container); fill.Floating || fill.Color != glass.ToolbarBackground {
		t.Fatalf("Glass should tint the existing blurred backdrop once, got floating=%t color=%v", fill.Floating, fill.Color)
	}

	loading := props
	loading.Themes, loading.ThemesLoading = nil, true
	waiting := onboardingThemesVisual(loading, glance.Width, 516, accent).(woxwidget.Flex)
	if waiting.Children[0].(woxwidget.Align).Height != stage.Height || waiting.Children[2].(woxwidget.Align).Width != glance.Width {
		t.Fatal("loading themes moved the Glance row")
	}

	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return OnboardingView(props) })
	defer host.Dispose()
	host.AttachServices(actionSearchHostServices{})
	for _, density := range []float32{0.9, 1, 1.1, 1.2} {
		props.Theme.DensityScale = density
		var enabledSwitch woxui.Rect
		for _, enabled := range []bool{true, false} {
			props.GlanceEnabled = enabled
			host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: props.Width, Height: props.Height}, Scale: 1.5})
			last, hasLast := host.BoundsForKey("onboarding-theme-jade")
			toggle, hasToggle := host.BoundsForKey("onboarding-glance-enable")
			picker, hasPicker := host.BoundsForKey("onboarding-glance-choice")
			if !hasLast || !hasToggle || toggle.Y <= last.Y+last.Height || toggle.Y+toggle.Height > props.Height-props.Theme.Scaled(OnboardingFooterHeight) || toggle.X+toggle.Width != props.Width-last.X {
				t.Fatalf("density %v: last theme %+v, Glance switch %+v outside its row", density, last, toggle)
			}
			if hasPicker != enabled || enabled && (picker.X+picker.Width >= toggle.X || picker.Y+picker.Height/2 != toggle.Y+toggle.Height/2) {
				t.Fatalf("density %v: picker %+v, switch %+v, enabled %v", density, picker, toggle, enabled)
			}
			if enabled {
				enabledSwitch = toggle
			} else if toggle != enabledSwitch {
				t.Fatalf("density %v: Glance switch moved from %+v to %+v", density, enabledSwitch, toggle)
			}
		}
	}
}

func TestOnboardingThemeStepUsesContinueLabel(t *testing.T) {
	footer := onboardingFooter(OnboardingProps{
		Width: 1040, Steps: []OnboardingStep{{ID: "themeInstall", Title: "Theme"}, {ID: "finish", Title: "Finish"}},
		Labels: map[string]string{"next": "Continue"}, Theme: woxcomponent.ControlTheme{},
	}, 0).(woxwidget.Container)
	button := footer.Child.(woxwidget.Align).Child.(woxwidget.Stack).Children[1].Child.(woxwidget.Semantics)
	if button.Label != "Continue" {
		t.Fatalf("theme step action = %q", button.Label)
	}
	dots := footer.Child.(woxwidget.Align).Child.(woxwidget.Stack).Children[0].Child.(woxwidget.Align).Child.(woxwidget.Flex)
	active := dots.Children[0].(woxwidget.Stateful).Widget.(woxcomponent.TooltipProps).Child.(woxwidget.Semantics)
	next := dots.Children[1].(woxwidget.Stateful).Widget.(woxcomponent.TooltipProps).Child.(woxwidget.Semantics)
	if !active.Selected || next.Selected {
		t.Fatal("active onboarding step dot is not the selected step")
	}
}

func TestOnboardingFinishVisualShowsSettingQueryAndConfiguredSummary(t *testing.T) {
	cursor := woxui.Color{R: 128, B: 255, A: 255}
	visual := onboardingFinishVisual(OnboardingProps{
		PreviewTheme:     woxcomponent.Theme{Cursor: cursor},
		MainHotkeyLabels: []string{"Alt", "Space"}, GlanceEnabled: true, GlanceLabel: "Current time",
		QueryHotkeys: []OnboardingQueryHotkey{{Name: "Clipboard", Enabled: true, Keys: []string{"Ctrl", "Shift", "V"}}, {Name: "Emoji"}},
		Plugins:      []OnboardingPlugin{{Name: "Focus", Installed: true}, {Name: "Windows Demo", Installed: true}},
		Labels: map[string]string{
			"finish.query": "setting", "finish.hotkey": "Open hotkey", "finish.glance": "Glance",
			"finish.plugins": "Starter plugin", "finish.hint": "Change more in Settings",
		},
		Theme: woxcomponent.ControlTheme{},
	}, 640, woxui.Color{G: 184, A: 255}).(woxwidget.Flex)
	queryStage := visual.Children[0].(woxwidget.Stack)
	if queryStage.Height != 132 {
		t.Fatalf("finish query stage height = %.0f, want 132", queryStage.Height)
	}
	if _, ok := queryStage.Children[0].Child.(woxwidget.Painter); !ok {
		t.Fatalf("finish query backdrop = %T, want fading grid painter", queryStage.Children[0].Child)
	}
	queryPreview := queryStage.Children[1].Child.(woxwidget.Align).Child.(woxwidget.Stack)
	query := queryPreview.Children[1].Child.(woxwidget.Container).Child.(woxwidget.Flex)
	if text := query.Children[0].(woxwidget.Text); text.Value != "setting" {
		t.Fatalf("finish query = %q", text.Value)
	}
	if caret := query.Children[1].(woxwidget.Container); caret.Width != 2 || caret.Height != 24 || caret.Color != cursor {
		t.Fatalf("finish caret = %#v", caret)
	}
	rows := visual.Children[1].(woxwidget.Flex)
	if len(rows.Children) != 7 {
		t.Fatalf("finish summary children = %d, want four rows and three dividers", len(rows.Children))
	}
	for index := 0; index < len(rows.Children); index += 2 {
		row := rows.Children[index].(woxwidget.Container).Child.(woxwidget.Flex)
		assertOnboardingCheck(t, row.Children[0], 16, woxui.Color{G: 184, A: 255})
	}
	clipboard := rows.Children[2].(woxwidget.Container).Child.(woxwidget.Flex).Children[2].(woxwidget.Expanded).Child.(woxwidget.Align).Child.(woxwidget.Text)
	if clipboard.Value != "Ctrl + Shift + V" {
		t.Fatalf("clipboard shortcut = %q", clipboard.Value)
	}
	pluginRow := rows.Children[6].(woxwidget.Container).Child.(woxwidget.Flex)
	pluginIcons := pluginRow.Children[2].(woxwidget.Expanded).Child.(woxwidget.Align).Child.(woxwidget.Flex)
	if len(pluginIcons.Children) != 2 {
		t.Fatalf("finish plugin icons = %d, want all two installed plugins", len(pluginIcons.Children))
	}
}

func TestOnboardingGlanceVisualIncludesLiveQueryBox(t *testing.T) {
	props := OnboardingProps{
		GlanceEnabled: true, GlanceValue: "09:41",
		Labels: map[string]string{
			"glance.query": "wox", "glance.enable": "Enable Glance", "glance.enable.body": "Show useful information", "glance.primary": "Primary Glance",
		},
		Theme: woxcomponent.ControlTheme{
			InputBackground: woxui.Color{R: 20, G: 21, B: 24, A: 255},
			Text:            woxui.Color{R: 240, G: 240, B: 240, A: 255},
			TextSecondary:   woxui.Color{R: 160, G: 160, B: 160, A: 255},
		}, PreviewTheme: woxcomponent.Theme{
			QueryBackground: woxui.Color{R: 20, G: 21, B: 24, A: 255},
			ResultTitle:     woxui.Color{R: 240, G: 240, B: 240, A: 255},
			ResultSubtitle:  woxui.Color{R: 160, G: 160, B: 160, A: 255},
		},
	}
	visual := onboardingGlanceVisual(props, 640).(woxwidget.Flex)
	queryStage := visual.Children[0].(woxwidget.Stack)
	backdrop, ok := queryStage.Children[0].Child.(woxwidget.Painter)
	if !ok {
		t.Fatalf("glance query backdrop = %T, want fading grid painter", queryStage.Children[0].Child)
	}
	if queryStage.Children[0].Top != -176 || backdrop.Height != 332 {
		t.Fatalf("glance query backdrop = top %.0f height %.0f, want extended fade above QueryBox", queryStage.Children[0].Top, backdrop.Height)
	}
	queryBox := queryStage.Children[1].Child.(woxwidget.Align).Child.(woxwidget.Stack)
	if queryBox.Width != 616 || queryBox.Height != 96 {
		t.Fatalf("query box = %#v, want elevated 560-wide preview", queryBox)
	}
	query := queryBox.Children[1].Child.(woxwidget.Container).Child.(woxwidget.Flex)
	if len(query.Children) != 2 {
		t.Fatalf("query children = %d, want query and Glance value without a divider", len(query.Children))
	}
	if divider := visual.Children[1].(woxwidget.Container); divider.Color.A != 48 {
		t.Fatalf("divider alpha = %d, want 48", divider.Color.A)
	}
	glanceRow := visual.Children[3].(woxwidget.Align).Child.(woxwidget.Flex)
	if icon := glanceRow.Children[0].(woxwidget.Container); icon.Width != 40 || icon.Height != 40 || icon.Color != settingsColorAlpha(props.Theme.Text, 14) {
		t.Fatalf("glance row icon = %#v", icon)
	}

	props.GlanceEnabled = false
	disabledStage := onboardingGlanceVisual(props, 640).(woxwidget.Flex).Children[0].(woxwidget.Stack)
	disabledBox := disabledStage.Children[1].Child.(woxwidget.Align).Child.(woxwidget.Stack)
	disabled := disabledBox.Children[1].Child.(woxwidget.Container).Child.(woxwidget.Flex)
	if len(disabled.Children) != 1 {
		t.Fatalf("disabled query children = %d, want Glance value hidden", len(disabled.Children))
	}
}

func TestOnboardingPermissionsCenterCopyAndUseMonochromeIcons(t *testing.T) {
	card := onboardingPermissions(OnboardingProps{
		Theme: woxcomponent.ControlTheme{Text: woxui.Color{R: 240, G: 240, B: 240, A: 255}, TextSecondary: woxui.Color{R: 160, G: 160, B: 160, A: 255}}, PreviewTheme: woxcomponent.Theme{ResultTitle: woxui.Color{R: 240, G: 240, B: 240, A: 255}, ResultSubtitle: woxui.Color{R: 160, G: 160, B: 160, A: 255}},
		Permissions: []OnboardingPermission{
			{ID: "accessibility", Title: "Accessibility", Description: "Read selected text."},
			{ID: "fullDiskAccess", Title: "Full Disk Access", Description: "Search protected folders."},
		},
		Labels: map[string]string{"permission.authorize": "Authorize"},
	}, 720, 172, woxui.Color{}).(woxwidget.Container)
	row := card.Child.(woxwidget.Flex).Children[0].(woxwidget.Container)
	if row.Padding.Top != row.Padding.Bottom {
		t.Fatalf("permission row padding = %#v, want equal vertical inset so title and subtitle can center", row.Padding)
	}
	content := row.Child.(woxwidget.Flex)
	if content.CrossAxisAlignment != woxwidget.CrossAxisCenter {
		t.Fatal("permission row does not center title and subtitle")
	}
	icon := content.Children[0].(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Image)
	if icon.Source == nil {
		t.Fatal("permission icon is empty, want a monochrome SVG")
	}
	column := content.Children[1].(woxwidget.Expanded).Child.(woxwidget.Flex)
	if column.Axis != woxwidget.Vertical {
		t.Fatalf("permission copy = %#v, want a naturally sized vertical stack", column)
	}
	if _, ok := column.Children[1].(woxwidget.TextBlock); !ok {
		t.Fatal("permission subtitle is missing from the centered copy stack")
	}
	color := woxui.Color{R: 240, G: 240, B: 240, A: 255}
	access := permissionIcon("accessibility", 20, color).(woxwidget.Image)
	disk := permissionIcon("fullDiskAccess", 20, color).(woxwidget.Image)
	folder := woxcomponent.FolderGlyph(20, color).(woxwidget.Image)
	if access.Source == nil || disk.Source == nil || access.Source == disk.Source {
		t.Fatal("permission icons should be distinct monochrome SVGs")
	}
	if disk.Source == folder.Source {
		t.Fatal("disk permission still uses the folder glyph")
	}
	status := content.Children[2].(woxwidget.Align)
	if status.Vertical != .5 {
		t.Fatalf("permission status align = %#v, want vertically centered in the row", status)
	}
}

func TestOnboardingHeaderAndFooterUseCompactChrome(t *testing.T) {
	accent := woxui.Color{R: 20, G: 184, B: 166, A: 255}
	props := OnboardingProps{
		Width: 1040, Height: 800, ActiveStep: 0,
		Steps:  []OnboardingStep{{ID: "welcome", Title: "Welcome", Accent: accent}, {ID: "finish", Title: "Finish", Accent: accent}},
		Labels: map[string]string{"title": "Set up Wox", "subtitle": "Quick setup", "back": "Back", "next": "Next"},
		Theme:  woxcomponent.ControlTheme{Focus: woxui.Color{R: 240, G: 240, B: 240, A: 255}}, PreviewTheme: woxcomponent.Theme{Cursor: woxui.Color{R: 240, G: 240, B: 240, A: 255}},
	}
	header := onboardingHeader(props).(woxwidget.Container)
	if header.Height != OnboardingHeaderHeight {
		t.Fatalf("header height = %v, want %v", header.Height, OnboardingHeaderHeight)
	}
	footer := onboardingFooter(props, 0).(woxwidget.Container)
	stack := footer.Child.(woxwidget.Align).Child.(woxwidget.Stack)
	if len(stack.Children) != 2 {
		t.Fatalf("first-step footer children = %d, want progress and continue only", len(stack.Children))
	}
	progress := stack.Children[0].Child.(woxwidget.Align).Child.(woxwidget.Flex)
	tip := progress.Children[0].(woxwidget.Stateful).Widget.(woxcomponent.TooltipProps)
	if tip.Message != "Welcome" {
		t.Fatalf("step tooltip = %q", tip.Message)
	}
	activeDot := tip.Child.(woxwidget.Semantics)
	if !activeDot.Selected || activeDot.OnAction == nil {
		t.Fatal("active step should expose selection and activation")
	}
}

func TestOnboardingHeaderStartsWindowDragging(t *testing.T) {
	dragged := false
	props := OnboardingProps{
		Width: 1040, Height: 800, ActiveStep: 0, OnDrag: func() { dragged = true },
		Steps:  []OnboardingStep{{ID: "welcome", Title: "Welcome"}},
		Labels: map[string]string{"title": "Set up Wox", "subtitle": "Quick setup"},
		Theme:  woxcomponent.ControlTheme{},
	}
	header := onboardingHeader(props).(woxwidget.Stack)
	drag := header.Children[0].Child.(woxwidget.Gesture)
	drag.OnDragStart()
	if !dragged {
		t.Fatal("rail header did not start window dragging")
	}
	if drag.ID != "onboarding-header-drag" {
		t.Fatalf("header drag id = %q, want onboarding-header-drag", drag.ID)
	}
	if target := drag.Child.(woxwidget.Container); target.Width != 1040 || target.Height != OnboardingHeaderHeight {
		t.Fatalf("header drag size = %vx%v", target.Width, target.Height)
	}
}

func TestOnboardingDemoTimelinesMatchFlutterPhases(t *testing.T) {
	if got := onboardingDemoDuration("queryHotkeys"); got != 9200*time.Millisecond {
		t.Fatalf("query hotkey duration = %v, want 9.2s Flutter showcase", got)
	}
	for _, mode := range []string{"queryHotkeysNormal", "queryHotkeysWebPanel", "queryHotkeysSilent"} {
		if got := onboardingDemoDuration(mode); got != 4600*time.Millisecond {
			t.Fatalf("%s duration = %v, want 4.6s Flutter preset demo", mode, got)
		}
	}
	if got := onboardingSelectionWindowProgress(.96); got >= 1 || got <= 0 {
		t.Fatalf("selection window exit progress = %v, want in-flight exit", got)
	}
}

func TestOnboardingHotkeyDemosDoNotOverlapWindows(t *testing.T) {
	for progress := float32(0); progress <= 1; progress += .01 {
		if onboardingMainHotkeyProgress(progress) > .01 && onboardingMainWindowProgress(progress) > .01 {
			t.Fatalf("main hotkey and launcher both visible at %.2f", progress)
		}
		if onboardingSelectionHotkeyProgress(progress) > .01 && onboardingSelectionWindowProgress(progress) > .01 {
			t.Fatalf("selection hotkey and launcher both visible at %.2f", progress)
		}
		if onboardingSelectionCursorOpacity(progress) > .01 && onboardingSelectionWindowProgress(progress) > .01 {
			t.Fatalf("selection cursor and launcher both visible at %.2f", progress)
		}
		if onboardingQueryHotkeyExample1Shortcut(progress) > .01 && onboardingQueryHotkeyExample1Window(progress) > .01 {
			t.Fatalf("query hotkey example 1 shortcut and launcher both visible at %.2f", progress)
		}
		if onboardingQueryHotkeyExample2Shortcut(progress) > .01 && onboardingQueryHotkeyExample2Window(progress) > .01 {
			t.Fatalf("query hotkey example 2 shortcut and window both visible at %.2f", progress)
		}
		if onboardingQueryHotkeySilentShortcut(progress) > .01 && onboardingQueryHotkeySilentToast(progress) > .01 {
			t.Fatalf("silent query hotkey and toast both visible at %.2f", progress)
		}
	}
}

func TestOnboardingSelectionWindowMirrorsLiveSelectionQuery(t *testing.T) {
	window := onboardingSelectionWindow(OnboardingProps{
		Theme: woxcomponent.ControlTheme{InputText: woxui.Color{A: 255}}, PreviewTheme: woxcomponent.Theme{QueryText: woxui.Color{A: 255}},
		Labels: map[string]string{"demo.selection.preview": "Preview"},
	}, OnboardingStep{}, 640, 330, 1).(woxwidget.Clip)
	children := window.Child.(woxwidget.Stack).Children
	query := children[2].Child.(woxwidget.Container).Child.(woxwidget.Flex)
	querySlot := query.Children[0].(woxwidget.Expanded).Child.(woxwidget.Align).Child.(woxwidget.Flex)
	if len(querySlot.Children) != 1 {
		t.Fatalf("selection query parts = %d, want a caret only", len(querySlot.Children))
	}
	row := children[3].Child.(woxwidget.Container).Child.(woxwidget.Flex)
	if len(row.Children) != 2 {
		t.Fatalf("selected result children = %d, want icon and text without a hotkey tail", len(row.Children))
	}
	preview := children[len(children)-3]
	if preview.Left <= 10 {
		t.Fatalf("selection preview left = %v, want a right-hand preview pane", preview.Left)
	}
}

func TestOnboardingSelectionPreviewKeepsGapBelowTags(t *testing.T) {
	const width, height float32 = 280, 180
	preview := onboardingSelectionPreview(OnboardingProps{}, width, height, 1, "Quarterly plan.pdf", "/tmp/file.pdf").(woxwidget.Container)
	if preview.BorderWidth != 0 {
		t.Fatal("tags belong below the preview surface, not inside its border")
	}
	if preview.Padding.Bottom != 10 {
		t.Fatalf("padding below tags = %v, want 10", preview.Padding.Bottom)
	}
	flex := preview.Child.(woxwidget.Flex)
	if flex.Gap != 8 || len(flex.Children) != 2 {
		t.Fatalf("preview body/tags = gap %v children %d, want an 8px gap and two children", flex.Gap, len(flex.Children))
	}
	surface := flex.Children[0].(woxwidget.Container)
	if surface.BorderWidth != 1 {
		t.Fatalf("file surface border = %v, want a bordered preview body", surface.BorderWidth)
	}
	if got, want := surface.Height+flex.Gap+22+preview.Padding.Top+preview.Padding.Bottom, height; got != want {
		t.Fatalf("preview vertical layout = %v, want %v so tags keep 10px below them", got, want)
	}
}

func TestOnboardingTypedQueryDemosShowResultsAfterQuery(t *testing.T) {
	labels := map[string]string{
		"demo.finish.settings":        "Open Wox Settings",
		"demo.finish.system_settings": "Open System Settings",
	}
	cases := []struct {
		name     string
		query    string
		start    float32
		duration time.Duration
		build    func(progress float32) woxwidget.Clip
	}{
		{"welcome", "store install everything", .28, onboardingDemoDuration("welcome"), func(progress float32) woxwidget.Clip {
			return onboardingWelcomeDemo(OnboardingProps{Theme: woxcomponent.ControlTheme{}}, OnboardingStep{ID: "welcome"}, 640, 360, progress).(woxwidget.Clip)
		}},
		{"queryAliases", "gh repo", .18, onboardingDemoDuration("queryAliases"), func(progress float32) woxwidget.Clip {
			return onboardingQueryAliasesDemo(OnboardingProps{Theme: woxcomponent.ControlTheme{}, Labels: labels}, OnboardingStep{ID: "queryAliases"}, 640, 360, progress).(woxwidget.Clip)
		}},
		{"wpmInstall", "store install", .50, onboardingDemoDuration("wpmInstall"), func(progress float32) woxwidget.Clip {
			return onboardingPluginStoreDemo(OnboardingProps{Theme: woxcomponent.ControlTheme{}}, OnboardingStep{ID: "wpmInstall"}, 640, 360, progress).(woxwidget.Clip)
		}},
		{"themeInstall", "theme ocean dark", .08, onboardingDemoDuration("themeInstall"), func(progress float32) woxwidget.Clip {
			return onboardingThemeInstallDemo(OnboardingProps{Theme: woxcomponent.ControlTheme{}}, OnboardingStep{ID: "themeInstall"}, 640, 360, progress).(woxwidget.Clip)
		}},
		{"finish", "setting", .16, onboardingDemoDuration("finish"), func(progress float32) woxwidget.Clip {
			return onboardingFinishDemo(OnboardingProps{Theme: woxcomponent.ControlTheme{}, Labels: labels}, OnboardingStep{ID: "finish"}, 640, 360, progress).(woxwidget.Clip)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			done := demoTypedQueryDoneProgress(tc.query, tc.start, tc.duration)
			mid := (tc.start + done) / 2
			typing := tc.build(mid)
			_, _, typingWindow := onboardingPlacedLauncherSlot(typing)
			if typingWindow.Height != 113 {
				t.Fatalf("height while typing = %.0f at %.2f, want query plus toolbar before results", typingWindow.Height, mid)
			}
			resultsProgress := min(float32(1), done+.08)
			doneDemo := tc.build(resultsProgress)
			_, _, doneWindow := onboardingPlacedLauncherSlot(doneDemo)
			if doneWindow.Height <= typingWindow.Height {
				t.Fatalf("height after query = %.0f at %.2f, want results to grow the window", doneWindow.Height, resultsProgress)
			}
		})
	}
}

func TestOnboardingMainHotkeyDemoShowsCompletedQueryWithResults(t *testing.T) {
	demo := onboardingMainHotkeyDemo(OnboardingProps{Theme: woxcomponent.ControlTheme{}}, OnboardingStep{ID: "mainHotkey"}, 640, 360, .72).(woxwidget.Clip)
	_, _, window := onboardingPlacedLauncherSlot(demo)
	query := window.Child.(woxwidget.Stack).Children[2].Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Expanded).Child.(woxwidget.Align).Child.(woxwidget.Text)
	if query.Value != "app" {
		t.Fatalf("main hotkey query = %q, want a completed app query with no typing", query.Value)
	}
	if window.Height <= 113 {
		t.Fatalf("main hotkey height = %.0f, want results already visible when the window opens", window.Height)
	}
}

func TestOnboardingDemoQueriesUseSharedFastTypingSpeed(t *testing.T) {
	const start = float32(.2)
	for _, duration := range []time.Duration{4400 * time.Millisecond, 5600 * time.Millisecond, 7000 * time.Millisecond} {
		progress := start + float32(175*time.Millisecond)/float32(duration)
		if got := demoTypedQuery("abcdef", progress, start, duration); got != "abc" {
			t.Fatalf("typed query after 175ms with %v timeline = %q, want three characters", duration, got)
		}
	}
	if demoQueryTypingInterval > 65*time.Millisecond {
		t.Fatalf("query typing interval = %v, want no slower than the Flutter fast reference", demoQueryTypingInterval)
	}
}

func TestOnboardingDemoDesktopUsesLoadedWallpaper(t *testing.T) {
	wallpaper := &woxui.Image{Width: 1800, Height: 840}
	desktop := onboardingDemoDesktop(OnboardingProps{Wallpaper: wallpaper}, OnboardingStep{}, 640, 360, false, nil)
	clip := desktop.(woxwidget.Clip)
	stack := clip.Child.(woxwidget.Stack)
	if clip.Width != 640 || clip.Height != 360 {
		t.Fatalf("desktop clip = %v x %v, want demo bounds", clip.Width, clip.Height)
	}
	background := stack.Children[0].Child.(woxwidget.Container)
	if background.Radius != 8 {
		t.Fatalf("desktop base radius = %v, want 8", background.Radius)
	}
	image, ok := stack.Children[1].Child.(woxwidget.Image)
	if !ok || image.Source != wallpaper || image.Radius != 8 {
		t.Fatalf("desktop wallpaper = %#v, want loaded image", stack.Children[1].Child)
	}
	overlay := stack.Children[2].Child.(woxwidget.Container)
	if overlay.Radius != 8 {
		t.Fatalf("desktop wallpaper overlay radius = %v, want 8", overlay.Radius)
	}
}

func TestOnboardingDemoDesktopUsesBlackBeforeWallpaperLoads(t *testing.T) {
	desktop := onboardingDemoDesktop(OnboardingProps{}, OnboardingStep{}, 640, 360, false, nil)
	clip := desktop.(woxwidget.Clip)
	stack := clip.Child.(woxwidget.Stack)
	background, ok := stack.Children[0].Child.(woxwidget.Container)
	if !ok || background.Color != (woxui.Color{A: 255}) || background.Radius != 8 {
		t.Fatalf("desktop background = %#v, want opaque black", stack.Children[0].Child)
	}
	chrome := stack.Children[len(stack.Children)-1].Child
	if runtime.GOOS == "darwin" {
		menuBar, ok := chrome.(woxwidget.Clip)
		if !ok || menuBar.Width != 640 || menuBar.Height != 28 {
			t.Fatalf("macOS menu bar = %#v, want a 28px clip of the rounded desktop", chrome)
		}
		return
	}
	container, ok := chrome.(woxwidget.Container)
	if !ok || container.Radius != 8 {
		t.Fatalf("desktop chrome = %#v, want radius 8 to match wallpaper corners", chrome)
	}
}

func TestOnboardingWindowsTaskbarUsesCenteredAppsAndSystemTray(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("Windows taskbar only")
	}
	desktop := onboardingDemoDesktop(OnboardingProps{}, OnboardingStep{}, 640, 360, false, nil).(woxwidget.Clip)
	stack := desktop.Child.(woxwidget.Stack)
	taskbar := stack.Children[len(stack.Children)-1].Child.(woxwidget.Container)
	if taskbar.Height != 42 || taskbar.Radius != 8 || taskbar.Color.A != 198 {
		t.Fatalf("taskbar surface = %#v, want translucent 42px rounded bar", taskbar)
	}
	content := taskbar.Child.(woxwidget.Stack)
	if len(content.Children) != 2 || !content.Children[1].AnchorRight {
		t.Fatalf("taskbar layout = %#v, want centered apps plus right tray", content.Children)
	}
	center := content.Children[0].Child.(woxwidget.Container).Child.(woxwidget.Flex)
	if len(center.Children) != 6 || content.Children[0].Left <= 0 {
		t.Fatalf("centered taskbar apps = %d at left %v, want six centered icons without the Wox pin", len(center.Children), content.Children[0].Left)
	}
	tray := content.Children[1].Child.(woxwidget.Align)
	if tray.Width != 180 || tray.Horizontal != 1 {
		t.Fatalf("system tray = %#v, want right-aligned 180px tray", tray)
	}
}

func TestOnboardingTrayQueriesWindowSitsAgainstTrayChrome(t *testing.T) {
	demo := onboardingTrayQueriesDemo(OnboardingProps{Theme: woxcomponent.ControlTheme{}}, OnboardingStep{}, 640, 360, .80).(woxwidget.Clip)
	desktop := demo.Child.(woxwidget.Stack)
	slot := desktop.Children[len(desktop.Children)-1]
	window := slot.Child.(woxwidget.Clip)
	trayX := float32(640 - 88)
	if runtime.GOOS != "darwin" {
		trayX = 640 - 120
	}
	left, top := onboardingTrayWindowOrigin(640, 360, window.Width, window.Height, trayX)
	if slot.Left != left || slot.Top != top {
		t.Fatalf("tray window origin = %v/%v, want %v/%v against the tray chrome", slot.Left, slot.Top, left, top)
	}
	if runtime.GOOS == "darwin" && slot.Top != onboardingDemoDesktopChromeTop()+onboardingTrayWindowGap {
		t.Fatalf("tray window top = %v, want below the menu bar", slot.Top)
	}
	if runtime.GOOS != "darwin" && slot.Top+window.Height+onboardingTrayWindowGap != 360-onboardingDemoDesktopChromeBottom() {
		t.Fatalf("tray window bottom = %v, want above the taskbar", slot.Top+window.Height)
	}
}

func TestOnboardingWelcomeDemoGrowsDownIntoCenteredSlot(t *testing.T) {
	collapsed := onboardingWelcomeDemo(OnboardingProps{Theme: woxcomponent.ControlTheme{}}, OnboardingStep{ID: "welcome"}, 640, 360, .40).(woxwidget.Clip)
	expanded := onboardingWelcomeDemo(OnboardingProps{Theme: woxcomponent.ControlTheme{}}, OnboardingStep{ID: "welcome"}, 640, 360, 1).(woxwidget.Clip)
	collapsedSlot, collapsedFrame, collapsedWindow := onboardingPlacedLauncherSlot(collapsed)
	expandedSlot, expandedFrame, expandedWindow := onboardingPlacedLauncherSlot(expanded)
	contentTop := onboardingDemoDesktopChromeTop()
	contentHeight := float32(360) - contentTop - onboardingDemoDesktopChromeBottom()

	if collapsedSlot.Top != contentTop || expandedSlot.Top != contentTop {
		t.Fatalf("welcome launcher chrome top = %v/%v, want %v", collapsedSlot.Top, expandedSlot.Top, contentTop)
	}
	collapsedAlign := collapsedSlot.Child.(woxwidget.Align)
	if collapsedAlign.Width != 640 || collapsedAlign.Height != contentHeight || collapsedAlign.Horizontal != .5 || collapsedAlign.Vertical != .5 {
		t.Fatalf("welcome launcher desktop align = %#v, want centered in the desktop below chrome", collapsedAlign)
	}
	if collapsedFrame.Height != expandedFrame.Height || collapsedFrame.Vertical != 0 || expandedFrame.Vertical != 0 {
		t.Fatalf("welcome launcher frame = %#v / %#v, want a stable top-aligned expanded slot", collapsedFrame, expandedFrame)
	}
	if collapsedWindow.Height != 113 {
		t.Fatalf("welcome demo height before results = %.0f, want query plus toolbar only", collapsedWindow.Height)
	}
	if expandedWindow.Height != expandedFrame.Height || expandedWindow.Height <= collapsedWindow.Height {
		t.Fatalf("welcome demo height after results = %.0f in frame %.0f, want to fill the reserved slot by growing downward", expandedWindow.Height, expandedFrame.Height)
	}
}

func TestOnboardingWelcomeDemoFadesConceptCardAsLauncherAppears(t *testing.T) {
	demo := onboardingWelcomeDemo(OnboardingProps{Theme: woxcomponent.ControlTheme{}}, OnboardingStep{ID: "welcome"}, 640, 360, .24).(woxwidget.Clip)
	desktop := demo.Child.(woxwidget.Stack)
	card := desktop.Children[len(desktop.Children)-2]
	_, _, window := onboardingPlacedLauncherSlot(demo)
	if card.Top != 360*.24 {
		t.Fatalf("concept card top = %v, want a stationary fade at 24%% of desktop height", card.Top)
	}
	if window.Height != 113 {
		t.Fatalf("launcher during concept fade = %.0f, want query plus toolbar while the card fades out", window.Height)
	}
}

func TestOnboardingLauncherDemosShareCenteredDownwardSlot(t *testing.T) {
	demos := []woxwidget.Clip{
		onboardingPermissionsDemo(OnboardingProps{Theme: woxcomponent.ControlTheme{}}, OnboardingStep{}, 640, 360).(woxwidget.Clip),
		onboardingFinishDemo(OnboardingProps{Theme: woxcomponent.ControlTheme{}, Labels: map[string]string{}}, OnboardingStep{}, 640, 360, 1).(woxwidget.Clip),
		onboardingQueryAliasesDemo(OnboardingProps{Theme: woxcomponent.ControlTheme{}, Labels: map[string]string{}}, OnboardingStep{}, 640, 360, 1).(woxwidget.Clip),
	}
	for _, demo := range demos {
		slot, frame, window := onboardingPlacedLauncherSlot(demo)
		align := slot.Child.(woxwidget.Align)
		if align.Horizontal != .5 || align.Vertical != .5 || frame.Vertical != 0 || window.Height != frame.Height {
			t.Fatalf("launcher placement = slot %#v frame %#v height %.0f, want a centered expanded slot with downward growth", align, frame, window.Height)
		}
	}
}

func onboardingPlacedLauncherSlot(demo woxwidget.Clip) (woxwidget.StackChild, woxwidget.Align, woxwidget.Clip) {
	desktop := demo.Child.(woxwidget.Stack)
	slot := desktop.Children[len(desktop.Children)-1]
	frame := slot.Child.(woxwidget.Align).Child.(woxwidget.Align)
	return slot, frame, frame.Child.(woxwidget.Clip)
}

func TestOnboardingDemoPreservesThemeTransparency(t *testing.T) {
	transparent := woxui.Color{R: 255, G: 255, B: 255, A: 0}
	backdrop := &woxui.Image{Width: 702, Height: 344}
	window := onboardingDemoWindow(onboardingDemoWindowProps{
		Width: 400, Height: 260, Backdrop: backdrop, Opacity: 1, ShowQuery: true,
		Theme:   woxcomponent.Theme{Background: woxui.Color{R: 22, G: 22, B: 26, A: 133}, QueryBackground: transparent, SelectedBackground: woxui.Color{R: 255, G: 255, B: 255, A: 36}},
		Results: []onboardingDemoResult{{Title: "Windows Demo", Selected: true}},
	})
	stack := window.(woxwidget.Clip).Child.(woxwidget.Stack)
	if image := stack.Children[0].Child.(woxwidget.Image); image.Source != backdrop || image.Fit != woxwidget.ImageFitCover {
		t.Fatal("demo window did not cover the blurred wallpaper")
	}
	if query := stack.Children[2].Child.(woxwidget.Container); query.Color.A != 0 {
		t.Fatalf("rendered query alpha = %d, want theme alpha 0", query.Color.A)
	}
	if result := stack.Children[3].Child.(woxwidget.Container); result.Color.A != 36 {
		t.Fatalf("rendered selected result alpha = %d, want theme alpha 36", result.Color.A)
	}
}

func TestOnboardingDemoHintCardTextIsCentered(t *testing.T) {
	card := onboardingDemoHintCard(
		OnboardingProps{Theme: woxcomponent.ControlTheme{}},
		OnboardingStep{},
		"Query Hotkeys",
		"Cmd+Shift+G",
		"github repo",
		580,
		255,
	).(woxwidget.Container)
	content := card.Child.(woxwidget.Flex)
	title := content.Children[0].(woxwidget.Expanded).Child.(woxwidget.Align)
	badge := content.Children[1].(woxwidget.Container)
	expansion := badge.Child.(woxwidget.Align)
	label := expansion.Child.(woxwidget.TextBlock)

	if title.Vertical != .5 || expansion.Vertical != .5 || badge.Padding.Top != 0 {
		t.Fatalf("hint alignment: title=%#v expansion=%#v padding=%#v", title, expansion, badge.Padding)
	}
	if expansion.Horizontal != .5 || expansion.Width != badge.Width-20 || !label.Centered || label.Width != expansion.Width {
		t.Fatalf("hint badge text = align %#v label %#v, want horizontally centered in the badge", expansion, label)
	}
}

func TestOnboardingPluginStoreUsesSharedWindowMetrics(t *testing.T) {
	window := onboardingPluginStoreWindow(OnboardingProps{Theme: woxcomponent.ControlTheme{}}, OnboardingStep{}, 700, 320, "store install", "Install", 1, 1).(woxwidget.Clip)
	children := window.Child.(woxwidget.Stack).Children
	query := children[2].Child.(woxwidget.Container)
	result := children[3].Child.(woxwidget.Container)
	toolbar := children[len(children)-2].Child.(woxwidget.Container)

	if query.Height != 55 || result.Height != 56 || toolbar.Height != 40 {
		t.Fatalf("plugin store metrics = query %v, result %v, toolbar %v", query.Height, result.Height, toolbar.Height)
	}
}

func TestOnboardingPluginStorePreviewFillsToToolbar(t *testing.T) {
	window := onboardingPluginStoreWindow(OnboardingProps{Theme: woxcomponent.ControlTheme{}}, OnboardingStep{}, 700, 320, "store install", "Install", 1, 1).(woxwidget.Clip)
	children := window.Child.(woxwidget.Stack).Children
	preview := children[len(children)-3]
	toolbar := children[len(children)-2]
	previewClip := preview.Child.(woxwidget.Clip)
	detail := previewClip.Child.(woxwidget.Container)

	if detail.Height != previewClip.Height {
		t.Fatalf("plugin store preview height = %v, want %v to fill the live preview pane", detail.Height, previewClip.Height)
	}
	if gap := toolbar.Top - (preview.Top + previewClip.Height); gap != 10 {
		t.Fatalf("plugin store preview/toolbar gap = %.0f, want 10px app padding above the toolbar", gap)
	}
}

func TestOnboardingPluginStoreWindowFitsAboveDesktopChrome(t *testing.T) {
	const width, height = float32(640), float32(360)
	demo := onboardingPluginStoreDemo(OnboardingProps{Theme: woxcomponent.ControlTheme{}}, OnboardingStep{ID: "wpmInstall"}, width, height, 1).(woxwidget.Clip)
	slot, frame, window := onboardingPlacedLauncherSlot(demo)
	areaTop := onboardingDemoHintContentTop()
	areaHeight := onboardingDemoDesktopContentBottom(height) - areaTop

	if slot.Top != areaTop {
		t.Fatalf("plugin store slot top = %v, want %v below the hint card", slot.Top, areaTop)
	}
	align := slot.Child.(woxwidget.Align)
	if align.Height != areaHeight {
		t.Fatalf("plugin store desktop align height = %v, want %v above the desktop chrome", align.Height, areaHeight)
	}
	if window.Height > areaHeight || frame.Height > areaHeight {
		t.Fatalf("plugin store window %v overflows the %v desktop content area", window.Height, areaHeight)
	}
	if toolbarTop := window.Height - 40; toolbarTop+40 > areaHeight {
		t.Fatalf("plugin store toolbar bottom = %v, want at or above the desktop chrome", toolbarTop+40)
	}
}

func TestOnboardingFinishDemoTypesSettingToOpenSettings(t *testing.T) {
	labels := map[string]string{
		"demo.finish.settings":        "Open Wox Settings",
		"demo.finish.system_settings": "Open System Settings",
	}
	step := OnboardingStep{ID: "finish"}
	typing := onboardingFinishDemo(OnboardingProps{Theme: woxcomponent.ControlTheme{}, Labels: labels}, step, 640, 360, .20).(woxwidget.Clip)
	_, _, typingWindow := onboardingPlacedLauncherSlot(typing)
	typingQuery := typingWindow.Child.(woxwidget.Stack).Children[2].Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Expanded).Child.(woxwidget.Align).Child.(woxwidget.Text)
	if typingQuery.Value == "" || typingQuery.Value == "setting" {
		t.Fatalf("finish query while typing = %q, want a partial setting", typingQuery.Value)
	}
	if typingWindow.Height != 113 {
		t.Fatalf("finish height while typing = %.0f, want query plus toolbar before results", typingWindow.Height)
	}

	demo := onboardingFinishDemo(OnboardingProps{Theme: woxcomponent.ControlTheme{}, Labels: labels}, step, 640, 360, 1).(woxwidget.Clip)
	_, _, window := onboardingPlacedLauncherSlot(demo)
	children := window.Child.(woxwidget.Stack).Children
	query := children[2].Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Expanded).Child.(woxwidget.Align).Child.(woxwidget.Text)
	if query.Value != "setting" {
		t.Fatalf("finish query = %q, want setting", query.Value)
	}
	if window.Height <= typingWindow.Height {
		t.Fatalf("finish height after typing = %.0f, want results to grow the window", window.Height)
	}

	var titles []string
	for _, child := range children[3 : len(children)-2] {
		row := child.Child.(woxwidget.Container)
		rowLabels := row.Child.(woxwidget.Flex).Children[1].(woxwidget.Clip).Child.(woxwidget.Align).Child.(woxwidget.Flex)
		if len(rowLabels.Children) != 1 {
			t.Fatalf("finish result labels = %#v, want title only", rowLabels.Children)
		}
		titles = append(titles, rowLabels.Children[0].(woxwidget.Text).Value)
	}
	if len(titles) != 2 || titles[0] != "Open Wox Settings" || titles[1] != "Open System Settings" {
		t.Fatalf("finish titles = %v, want Wox and system settings", titles)
	}
}

func TestOnboardingMacDesktopUsesNativeMenuAndCursorGeometry(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS menu bar only")
	}
	desktop := onboardingDemoDesktop(OnboardingProps{Theme: woxcomponent.ControlTheme{}}, OnboardingStep{}, 640, 360, false, nil).(woxwidget.Clip)
	menuBar := desktop.Child.(woxwidget.Stack).Children[1].Child.(woxwidget.Clip)
	menu := menuBar.Child.(woxwidget.Stack).Children[1].Child.(woxwidget.Container).Child.(woxwidget.Stack)
	search := menu.Children[1].Child.(woxwidget.Image)
	timeSlot := menu.Children[2]
	cursor := onboardingDemoCursor(1).(woxwidget.Painter)

	if menuBar.Width != 640 || menuBar.Height != 28 {
		t.Fatalf("macOS menu bar clip = %vx%v, want a 28px strip clipped to the desktop", menuBar.Width, menuBar.Height)
	}
	if search.Source == nil || search.Width != 16 || timeSlot.Left-(menu.Children[1].Left+search.Width) != 12 || cursor.Width != 22 || cursor.Height != 30 {
		t.Fatalf("mac desktop geometry = search %#v, time left %v, cursor %#v", search, timeSlot.Left, cursor)
	}
}

func TestOnboardingMacMenuBarFillStaysInsideDesktopCorners(t *testing.T) {
	const width, height = 64, 28
	color := woxui.Color{R: 220, G: 40, B: 40, A: 255}
	fill := onboardingDemoMacMenuBarFill(width, height, color).(woxwidget.Painter)
	displayList := &woxui.DisplayList{}
	displayList.Clear(woxui.Color{})
	displayList.PushClipRect(woxui.Rect{Width: width, Height: height})
	fill.Paint(displayList, woxui.Rect{Width: width, Height: height})
	displayList.PopClipRect()

	renderer, err := woxui.NewSoftwareRenderer(width, height)
	if err != nil {
		t.Fatal(err)
	}
	if err := renderer.Render(displayList); err != nil {
		t.Fatal(err)
	}
	img := renderer.RGBA()
	alphaAt := func(x, y int) uint8 { return img.Pix[y*img.Stride+x*4+3] }
	redAt := func(x, y int) uint8 { return img.Pix[y*img.Stride+x*4] }
	if got := alphaAt(0, 0); got != 0 {
		t.Fatalf("top-left desktop corner alpha = %d, want empty outside the rounded clip", got)
	}
	if got := redAt(width/2, height/2); got < 200 {
		t.Fatalf("menu bar interior red = %d, want the filled bar", got)
	}
	if got := redAt(0, height-1); got < 200 {
		t.Fatalf("menu bar bottom-left red = %d, want a square bottom edge", got)
	}
}

func TestOnboardingGlanceRendersQueryAccessoryWhenEnabled(t *testing.T) {
	demo := onboardingGlanceDemo(OnboardingProps{
		GlanceEnabled: true,
		GlanceLabel:   "CPU",
		GlanceValue:   "62%",
		Labels:        map[string]string{"demo.glance.value": "当前时间", "glance.body": "Status", "demo.glance.provider": "Provider", "glance.enable.body": "Body", "glance.primary": "Glance item"},
		Theme:         woxcomponent.ControlTheme{},
	}, OnboardingStep{}, 640, 360).(woxwidget.Clip)
	_, frame, windowClip := onboardingPlacedLauncherSlot(demo)
	window := windowClip.Child.(woxwidget.Stack)
	query := window.Children[2].Child.(woxwidget.Container).Child.(woxwidget.Flex)

	if frame.Vertical != 0 {
		t.Fatalf("glance launcher frame vertical = %v, want top-aligned downward growth", frame.Vertical)
	}
	if len(query.Children) != 2 {
		t.Fatalf("glance query children = %d, want query text plus accessory", len(query.Children))
	}
	measurer := actionSearchHostServices{}
	accessoryBox := query.Children[1].(woxwidget.TextLayoutBuilder).Build(woxui.Size{Width: 480}, measurer).(woxwidget.Container)
	metrics, _ := measurer.MeasureText("62%", woxui.TextStyle{Size: woxcomponent.GlanceFontSize})
	wantWidth := GlanceWidth(metrics.Size.Width, true, 1)
	if accessoryBox.Width != wantWidth {
		t.Fatalf("glance accessory width = %v, want content-sized slot %v", accessoryBox.Width, wantWidth)
	}
	if wantWidth >= 100 {
		t.Fatalf("glance accessory width = %v, want tighter than the old 100px minimum", wantWidth)
	}
	if accessoryBox.Padding != (woxwidget.Insets{Left: 8, Right: 8}) {
		t.Fatalf("glance accessory padding = %+v, want 8px horizontal insets", accessoryBox.Padding)
	}
	accessoryAlign := accessoryBox.Child.(woxwidget.Align)
	accessoryFlex := accessoryAlign.Child.(woxwidget.Flex)
	if accessoryFlex.MainAxisAlignment != woxwidget.MainAxisEnd || accessoryAlign.Vertical != .5 {
		t.Fatal("glance accessory should be right-aligned and vertically centered")
	}
	accessoryText := accessoryFlex.Children[1].(woxwidget.Flexible).Child.(woxwidget.TextBlock)
	if accessoryText.Value != "62%" {
		t.Fatalf("glance accessory text = %q, want live glance value", accessoryText.Value)
	}
	if accessoryText.Style.Size != woxcomponent.GlanceFontSize {
		t.Fatalf("glance accessory font = %v, want GlanceFontSize", accessoryText.Style.Size)
	}
}

func TestOnboardingGlanceAccessoryWidthStaysContentSized(t *testing.T) {
	measure := func(text string) float32 {
		return woxwidget.MeasureStateless(actionSearchHostServices{}, onboardingGlanceQueryAccessory(text, nil, woxui.Color{}), 480).Width
	}
	width := measure("21:24")
	if width >= 100 || width > measure("62%")+30 {
		t.Fatalf("time glance width = %v, want a short content-sized slot", width)
	}
}

func TestOnboardingGlanceUsesCompactInlineSettings(t *testing.T) {
	props := OnboardingProps{
		GlanceEnabled: true, GlanceLabel: "CPU", GlanceValue: "62%", GlanceIcon: &woxui.Image{Width: 18, Height: 18},
		Labels: map[string]string{"glance.enable": "Glance", "glance.enable.body": "Status", "glance.primary": "Primary"},
		Theme:  woxcomponent.ControlTheme{},
	}
	settings := onboardingGlanceVisual(props, 640).(woxwidget.Flex).Children[3].(woxwidget.Align)
	row := settings.Child.(woxwidget.Flex)
	semantics := row.Children[2].(woxwidget.Semantics)
	trigger := focusedControlGesture(semantics).Child.(woxwidget.Container)
	content := trigger.Child.(woxwidget.Flex)
	if trigger.Width != 220 || content.Children[0].(woxwidget.Align).Child.(woxwidget.Image).Source != props.GlanceIcon {
		t.Fatal("Glance picker must show the selected provider icon at the compact width")
	}
	props.GlanceEnabled = false
	disabled := onboardingGlanceVisual(props, 640).(woxwidget.Flex).Children[3].(woxwidget.Align).Child.(woxwidget.Flex)
	if len(disabled.Children) != len(row.Children) {
		t.Fatal("the standalone Glance page must keep the picker available when disabled")
	}
}

func TestOnboardingMigrationUnlockShowsOnlyTheVersion(t *testing.T) {
	panel := onboardingMigrationUnlock(OnboardingProps{
		MigrationSources: []OnboardingMigrationSource{{
			ID: "raycast", Name: "Raycast", Version: "2.8.2.0", Location: `C:\Program Files\Raycast\Raycast.exe`,
		}},
		Labels: map[string]string{
			"migrate.help": "Export", "migrate.file": "Choose", "migrate.passphrase": "Passphrase", "migrate.continue": "Continue",
		},
		MigrationPassphrase: woxwidget.NewTextEditingController(""),
		Theme:               woxcomponent.ControlTheme{},
	}, 640).(woxwidget.Flex)
	title := panel.Children[0].(woxwidget.Container).Child.(woxwidget.Flex).Children[1].(woxwidget.Expanded).Child.(woxwidget.Flex)
	version := title.Children[1].(woxwidget.TextBlock)
	if version.Value != "v2.8.2.0" || strings.Contains(version.Value, `Program`) {
		t.Fatalf("version = %q", version.Value)
	}
}

func TestOnboardingMigrationUnlockShowsBusyState(t *testing.T) {
	panel := onboardingMigrationUnlock(OnboardingProps{
		MigrationLoading: true,
		MigrationSources: []OnboardingMigrationSource{{ID: "raycast", Name: "Raycast", Version: "2.8.2.0"}},
		Labels: map[string]string{
			"migrate.help": "Export", "migrate.file": "Choose", "migrate.passphrase": "Passphrase",
			"migrate.continue": "Continue", "migrate.unlocking": "Decrypting…",
		},
		MigrationPassphrase: woxwidget.NewTextEditingController(""),
		Theme: woxcomponent.ControlTheme{
			Text:          woxui.Color{R: 245, G: 245, B: 247, A: 255},
			TextSecondary: woxui.Color{R: 168, G: 168, B: 179, A: 255},
		},
	}, 640).(woxwidget.Flex)
	field := panel.Children[3].(woxwidget.Stateful).Widget.(woxcomponent.TextFieldProps)
	if !field.Disabled || field.Autofocus || field.Background.A == 0 || field.TextColor.A == 0 {
		t.Fatalf("field disabled=%v autofocus=%v background=%v text=%v", field.Disabled, field.Autofocus, field.Background, field.TextColor)
	}
	button := panel.Children[4].(woxwidget.Semantics)
	if button.AutomationID != "onboarding-migrate-unlock" || button.Label != "Decrypting…" || !button.Disabled {
		t.Fatalf("button = %#v", button)
	}
	file := panel.Children[2].(woxwidget.Semantics)
	if !file.Disabled {
		t.Fatalf("file button stays enabled while unlocking")
	}
}

func TestOnboardingMigrationChooserListsLaunchers(t *testing.T) {
	chosen := ""
	chooser := onboardingMigrationChooser(OnboardingProps{
		MigrationSources: []OnboardingMigrationSource{{ID: "flow", Name: "Flow Launcher", Version: "2.1.4", Location: `C:\Flow`}, {ID: "other", Name: "Other", Location: `C:\Other`}},
		Labels:           map[string]string{"migrate.import": "Import"},
		Theme:            woxcomponent.ControlTheme{}, OnChooseMigration: func(id string) { chosen = id },
	}, 640).(woxwidget.Container)
	rows := chooser.Child.(woxwidget.Flex)
	first := rows.Children[0].(woxwidget.Semantics)
	if first.AutomationID != "onboarding-migrate-source-flow" || first.Label != "Flow Launcher" {
		t.Fatalf("source row = %#v", first)
	}
	title := first.Child.(woxwidget.Gesture).Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[1].(woxwidget.Expanded).Child.(woxwidget.Flex)
	version := title.Children[1].(woxwidget.TextBlock)
	if version.Value != "v2.1.4" || strings.Contains(version.Value, `C:\`) {
		t.Fatalf("version = %q", version.Value)
	}
	button := first.Child.(woxwidget.Gesture).Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[2].(woxwidget.Semantics)
	if button.AutomationID != "onboarding-migrate-import-flow" || button.Label != "Import" || button.Role != woxui.AccessibilityRoleButton {
		t.Fatalf("import button = %#v", button)
	}
	if err := first.OnAction(woxui.AccessibilityActionActivate, ""); err != nil || chosen != "flow" {
		t.Fatalf("choose = %q err=%v", chosen, err)
	}
	secondRow := rows.Children[1].(woxwidget.Semantics).Child.(woxwidget.Gesture).Child.(woxwidget.Container).Child.(woxwidget.Flex)
	secondTitle := secondRow.Children[1].(woxwidget.Expanded).Child.(woxwidget.Flex)
	if len(secondTitle.Children) != 1 {
		t.Fatalf("launcher without a version shows %d lines", len(secondTitle.Children))
	}
	second := secondRow.Children[2].(woxwidget.Semantics)
	if second.AutomationID != "onboarding-migrate-import-other" || second.Label != "Import" {
		t.Fatalf("second import button = %#v", second)
	}
}

func TestOnboardingMigrationItemRowUsesCheckboxUntilImported(t *testing.T) {
	toggled := false
	rows := onboardingMigrationRows(OnboardingProps{
		MigrationCategories: []OnboardingMigrationCategory{{
			ID: "plugins", Title: "Plugins",
			Items: []OnboardingMigrationItem{
				{ID: "plugin:hello", Title: "Hello", Detail: "Says hello", Selected: true, Selectable: true, ShowIcon: true},
				{ID: "plugin:old", Title: "Old", Status: "Not supported", ShowIcon: true},
			},
		}},
		Theme: woxcomponent.ControlTheme{}, OnToggleMigrationItem: func(id string, selected bool) {
			toggled = id == "plugin:hello" && !selected
		},
	}, 640)
	header := rows[0].(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Text)
	if header.Value != "Plugins" {
		t.Fatalf("header = %q", header.Value)
	}
	ready := rows[1].(woxwidget.Keyed).Child.(woxwidget.Container).Child.(woxwidget.Flex)
	checkbox := ready.Children[0].(woxwidget.Semantics)
	if checkbox.AutomationID != "onboarding-migrate-item-plugin:hello" || !checkbox.Checked {
		t.Fatalf("checkbox = %#v", checkbox)
	}
	if err := checkbox.OnAction(woxui.AccessibilityActionToggle, ""); err != nil || !toggled {
		t.Fatalf("toggle = %v err=%v", toggled, err)
	}
	name := ready.Children[2].(woxwidget.Expanded).Child.(woxwidget.Flex).Children[0].(woxwidget.Text)
	if name.Value != "Hello" {
		t.Fatalf("name = %q", name.Value)
	}
	unsupported := rows[2].(woxwidget.Keyed).Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Text)
	if unsupported.Value != "Not supported" {
		t.Fatalf("status = %q", unsupported.Value)
	}
}

func TestOnboardingMigrationCloseLauncherStaysChecked(t *testing.T) {
	toggled := false
	rows := onboardingMigrationRows(OnboardingProps{
		MigrationCategories: []OnboardingMigrationCategory{{
			ID: "prepare", Title: "Before import",
			Items: []OnboardingMigrationItem{{
				ID: "prepare:close_launcher", Title: "Quit Raycast",
				Detail:      "Raycast is holding the global shortcuts in this import.",
				DetailLines: 2, Selected: true, Required: true,
			}},
		}},
		Theme: woxcomponent.ControlTheme{}, OnToggleMigrationItem: func(string, bool) { toggled = true },
	}, 640)
	row := rows[1].(woxwidget.Keyed).Child.(woxwidget.Container)
	if row.Height != 88 {
		t.Fatalf("height = %v", row.Height)
	}
	checkbox := row.Child.(woxwidget.Flex).Children[0].(woxwidget.Semantics)
	if !checkbox.Checked || !checkbox.Disabled || len(checkbox.Actions) != 0 {
		t.Fatalf("checkbox = %#v", checkbox)
	}
	if err := checkbox.OnAction(woxui.AccessibilityActionToggle, ""); err != nil || toggled {
		t.Fatalf("toggle = %v err=%v", toggled, err)
	}
	detail := row.Child.(woxwidget.Flex).Children[1].(woxwidget.Expanded).Child.(woxwidget.Flex).Children[1].(woxwidget.TextBlock)
	if detail.MaxLines != 2 {
		t.Fatalf("lines = %d", detail.MaxLines)
	}
}

func TestOnboardingMigrationFailureShowsTheReason(t *testing.T) {
	rows := onboardingMigrationRows(OnboardingProps{
		MigrationCategories: []OnboardingMigrationCategory{{
			ID: "hotkeys", Title: "Hotkeys",
			Items: []OnboardingMigrationItem{{
				ID: "setting:query_hotkey:0", Title: "Query hotkey", Detail: "Ctrl + Alt + V",
				Error: "This shortcut is still in use.", Selectable: true,
			}},
		}},
		Theme: woxcomponent.ControlTheme{},
	}, 640)
	row := rows[1].(woxwidget.Keyed).Child.(woxwidget.Container)
	if row.Height != 104 {
		t.Fatalf("failed row height = %v", row.Height)
	}
	lines := row.Child.(woxwidget.Flex).Children[1].(woxwidget.Expanded).Child.(woxwidget.Flex)
	reason := lines.Children[2].(woxwidget.TextBlock)
	if reason.Value != "This shortcut is still in use." {
		t.Fatalf("reason = %q", reason.Value)
	}
}

func TestOnboardingMigrationFooterKeepsSkipBesideImport(t *testing.T) {
	skipped := false
	footer := onboardingFooter(OnboardingProps{
		Width: 1040, NextLabel: "Import", SkipLabel: "Skip", OnSkip: func() { skipped = true },
		Steps:  []OnboardingStep{{ID: "theme", Title: "Theme"}, {ID: "migrate", Title: "Migrate"}, {ID: "finish", Title: "Finish"}},
		Labels: map[string]string{"next": "Next", "finish": "Finish", "back": "Back"}, Theme: woxcomponent.ControlTheme{},
	}, 1).(woxwidget.Container)
	stack := footer.Child.(woxwidget.Align).Child.(woxwidget.Stack)
	cluster := stack.Children[len(stack.Children)-1].Child.(woxwidget.Flex)
	skip := cluster.Children[0].(woxwidget.Semantics)
	next := cluster.Children[1].(woxwidget.Semantics)
	if skip.Label != "Skip" || next.Label != "Import" {
		t.Fatalf("actions = %q %q", skip.Label, next.Label)
	}
	focusedControlGesture(skip).OnTap()
	if !skipped {
		t.Fatal("skip did not advance")
	}
}

// Verify both the tinted vector and its logical size across onboarding pages.
func assertOnboardingCheck(t *testing.T, mark woxwidget.Widget, size float32, accent woxui.Color) {
	t.Helper()
	got, ok := mark.(woxwidget.Image)
	want := woxcomponent.CheckCircleGlyph(size, accent).(woxwidget.Image)
	if !ok || got.Source != want.Source || got.Width != size || got.Height != size {
		t.Fatalf("got %T (%v x %v), want accent check circle of size %v", mark, got.Width, got.Height, size)
	}
}

func TestOnboardingPermissionsUseSharedTypographyAndVectorCheck(t *testing.T) {
	props := OnboardingProps{
		Width: 1040,
		Theme: woxcomponent.ControlTheme{
			Text:          woxui.Color{R: 240, G: 240, B: 240, A: 255},
			TextSecondary: woxui.Color{R: 160, G: 160, B: 160, A: 255},
			Border:        woxui.Color{R: 255, G: 255, B: 255, A: 80},
		},
		Permissions: []OnboardingPermission{
			{ID: "accessibility", Title: "Accessibility", Description: "Read selected text.", Ready: true},
			{ID: "fullDiskAccess", Title: "Full Disk Access", Description: "Search protected folders.", Ready: false},
		},
		Labels: map[string]string{"permission.authorize": "Authorize", "permissions.body": "Grant permissions."},
	}
	accent := woxui.Color{R: 20, G: 184, B: 166, A: 255}
	card := onboardingPermissions(props, 720, 172, accent).(woxwidget.Container)
	if card.Radius != 10 || card.BorderWidth != 1 {
		t.Fatalf("permission card = radius %v border %v, want 10 and 1", card.Radius, card.BorderWidth)
	}
	rows := card.Child.(woxwidget.Flex).Children
	firstRow := rows[0].(woxwidget.Container)
	lastRow := rows[1].(woxwidget.Container)
	if firstRow.BorderWidth != 0 || firstRow.BottomBorderWidth != 1 || lastRow.BorderWidth != 0 || lastRow.BottomBorderWidth != 0 {
		t.Fatalf("row borders = first(%v,%v) last(%v,%v), want bottom divider only between rows",
			firstRow.BorderWidth, firstRow.BottomBorderWidth, lastRow.BorderWidth, lastRow.BottomBorderWidth)
	}
	firstContent := firstRow.Child.(woxwidget.Flex)
	copyStack := firstContent.Children[1].(woxwidget.Expanded).Child.(woxwidget.Flex)
	title := copyStack.Children[0].(woxwidget.Text)
	if title.Style.Size != woxcomponent.SettingsLabelFontSize || title.Style.Weight != woxui.FontWeightSemibold {
		t.Fatalf("permission title style = %+v, want %v semibold", title.Style, woxcomponent.SettingsLabelFontSize)
	}
	desc := copyStack.Children[1].(woxwidget.TextBlock)
	if desc.Style.Size != woxcomponent.SettingsHelpFontSize || desc.LineHeight != 16 {
		t.Fatalf("permission description = size %v lineHeight %v, want %v with a 16-unit line height",
			desc.Style.Size, desc.LineHeight, woxcomponent.SettingsHelpFontSize)
	}
	assertOnboardingCheck(t, firstContent.Children[2].(woxwidget.Align).Child, 16, accent)

	scaledProps := props
	scaledProps.Theme.DensityScale = 1.2
	scaledCard := onboardingPermissions(scaledProps, 720, 172, accent).(woxwidget.Container)
	scaledRow := scaledCard.Child.(woxwidget.Flex).Children[0].(woxwidget.Container).Child.(woxwidget.Flex)
	assertOnboardingCheck(t, scaledRow.Children[2].(woxwidget.Align).Child, scaledProps.Theme.Scaled(16), accent)
	if scaledCard.Height <= card.Height {
		t.Fatalf("scaled permission card height = %v, want greater than normal %v", scaledCard.Height, card.Height)
	}
	normalPage := onboardingPage(props, OnboardingStep{ID: "permissions", Title: "Permissions"}, 660).(woxwidget.Container)
	scaledPage := onboardingPage(scaledProps, OnboardingStep{ID: "permissions", Title: "Permissions"}, 660).(woxwidget.Container)
	normalTitle := normalPage.Child.(woxwidget.Flex).Children[1].(woxwidget.TextBlock)
	scaledTitle := scaledPage.Child.(woxwidget.Flex).Children[1].(woxwidget.TextBlock)
	normalBody := normalPage.Child.(woxwidget.Flex).Children[3].(woxwidget.TextBlock)
	scaledBody := scaledPage.Child.(woxwidget.Flex).Children[3].(woxwidget.TextBlock)
	if normalTitle.Style.Size != woxcomponent.SettingsPageTitleFontSize || normalBody.Style.Size != woxcomponent.SettingsPageDescriptionFontSize {
		t.Fatal("onboarding should use shared page typography")
	}
	if scaledTitle.LineHeight <= normalTitle.LineHeight || scaledBody.LineHeight <= normalBody.LineHeight {
		t.Fatalf("scaled heading boxes did not grow: title %v->%v body %v->%v",
			normalTitle.LineHeight, scaledTitle.LineHeight, normalBody.LineHeight, scaledBody.LineHeight)
	}
}

func TestOnboardingHeaderShowsSkipSetupBeforeFinish(t *testing.T) {
	skipped := false
	steps := []OnboardingStep{
		{ID: "welcome", Title: "Welcome"},
		{ID: "permissions", Title: "Permissions"},
		{ID: "finish", Title: "Finish"},
	}
	props := OnboardingProps{
		Width:            1040,
		Height:           800,
		ActiveStep:       1,
		Steps:            steps,
		Labels:           map[string]string{"language": "Language", "skipOnboarding": "Skip setup"},
		Language:         "English",
		Theme:            woxcomponent.ControlTheme{},
		OnSkipOnboarding: func() { skipped = true },
	}
	header := onboardingHeader(props).(woxwidget.Container)
	row := header.Child.(woxwidget.Align).Child.(woxwidget.Flex)
	trailing := row.Children[1].(woxwidget.Flex)
	skipButton := trailing.Children[0].(woxwidget.Semantics)
	if skipButton.AutomationID != "onboarding-skip-setup" || skipButton.Label != "Skip setup" || skipButton.Disabled {
		t.Fatalf("skip button = %#v, want enabled onboarding-skip-setup", skipButton)
	}
	dropdown := trailing.Children[1].(woxwidget.Semantics)
	if dropdown.AutomationID != "onboarding-language" {
		t.Fatalf("trailing dropdown = %#v, want onboarding-language", dropdown)
	}
	focusedControlGesture(skipButton).OnTap()
	if !skipped {
		t.Fatal("skip setup button did not invoke OnSkipOnboarding")
	}

	disabledProps := props
	disabledProps.SkipOnboardingDisabled = true
	disabledHeader := onboardingHeader(disabledProps).(woxwidget.Container)
	disabledSkip := disabledHeader.Child.(woxwidget.Align).Child.(woxwidget.Flex).Children[1].(woxwidget.Flex).Children[0].(woxwidget.Semantics)
	if !disabledSkip.Disabled || len(disabledSkip.Actions) != 0 {
		t.Fatalf("disabled skip button = %#v, want disabled with no actions", disabledSkip)
	}

	lastProps := props
	lastProps.ActiveStep = len(steps) - 1
	lastHeader := onboardingHeader(lastProps).(woxwidget.Container)
	lastTrailing, ok := lastHeader.Child.(woxwidget.Align).Child.(woxwidget.Flex).Children[1].(woxwidget.Semantics)
	if !ok || lastTrailing.AutomationID != "onboarding-language" {
		t.Fatalf("last step header trailing = %#v, want language dropdown without skip button", lastHeader.Child.(woxwidget.Align).Child.(woxwidget.Flex).Children[1])
	}
}

func TestOnboardingQueryConceptVisualShowsAnatomyAndExamples(t *testing.T) {
	var tried string
	props := OnboardingProps{
		OnTryQuery: func(text string) { tried = text },
		Width:      1040,
		Labels: map[string]string{
			"queryConcept.try":                   "Try it",
			"queryConcept.body":                  "A query combines an optional trigger keyword, an optional command, and a search term.",
			"queryConcept.trigger":               "Trigger Keyword",
			"queryConcept.command":               "Command",
			"queryConcept.search":                "Search Term",
			"queryConcept.optional":              "(Optional)",
			"queryConcept.example.global.title":  "Global search",
			"queryConcept.example.global.desc":   "Search apps and files directly.",
			"queryConcept.example.trigger.title": "Target a plugin",
			"queryConcept.example.trigger.desc":  "Search for a rocket in the Emoji plugin.",
			"queryConcept.example.command.title": "Run a plugin command",
			"queryConcept.example.command.desc":  "Find Focus in the plugin store.",
		},
		Theme: woxcomponent.ControlTheme{
			Text:            woxui.Color{R: 240, G: 240, B: 240, A: 255},
			TextSecondary:   woxui.Color{R: 160, G: 160, B: 160, A: 255},
			Border:          woxui.Color{R: 255, G: 255, B: 255, A: 80},
			InputBackground: woxui.Color{R: 28, G: 28, B: 30, A: 255},
		},
	}

	page := onboardingPage(props, OnboardingStep{ID: "queryConcept", Title: "How Wox queries work"}, 660).(woxwidget.Container)
	content := page.Child.(woxwidget.Flex)
	visual := content.Children[len(content.Children)-1].(woxwidget.Flex)
	if len(visual.Children) != 2 {
		t.Fatalf("queryConcept visual children = %d, want anatomy breakdown and examples card", len(visual.Children))
	}

	anatomy := visual.Children[0].(woxwidget.Flex)
	labelRow := anatomy.Children[1].(woxwidget.Container).Child.(woxwidget.Flex)
	// Columns sit at indices 0 (trigger), 2 (command), 4 (search), separated by 1px spacers at 1 and 3.
	triggerCol := labelRow.Children[0].(woxwidget.Container).Child.(woxwidget.Flex)
	commandCol := labelRow.Children[2].(woxwidget.Container).Child.(woxwidget.Flex)
	searchCol := labelRow.Children[4].(woxwidget.Container).Child.(woxwidget.Flex)
	if len(triggerCol.Children) != 3 || triggerCol.Children[2].(woxwidget.TextBlock).Value != "(Optional)" {
		t.Fatalf("trigger column = %#v, want optional badge", triggerCol.Children)
	}
	if len(commandCol.Children) != 3 || commandCol.Children[2].(woxwidget.TextBlock).Value != "(Optional)" {
		t.Fatalf("command column = %#v, want optional badge", commandCol.Children)
	}
	if len(searchCol.Children) != 2 {
		t.Fatalf("search column = %#v, want connector and label without optional badge", searchCol.Children)
	}

	examplesCard := visual.Children[1].(woxwidget.Container).Child.(woxwidget.Flex)
	if len(examplesCard.Children) != 3 {
		t.Fatalf("examples card rows = %d, want 3", len(examplesCard.Children))
	}
	wantRows := []struct {
		tokens []string
		title  string
		desc   string
	}{
		{[]string{"", "", "1+1"}, "Global search", "Search apps and files directly."},
		{[]string{"emoji", "", "rocket"}, "Target a plugin", "Search for a rocket in the Emoji plugin."},
		{[]string{"store", "install", onboardingStoreSearch}, "Run a plugin command", "Find Focus in the plugin store."},
	}
	for index, want := range wantRows {
		row := examplesCard.Children[index].(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex)
		pillFlex := row.Children[0].(woxwidget.Container).Child.(woxwidget.Flex)
		if len(pillFlex.Children) != len(want.tokens) {
			t.Fatalf("row %d pills = %d, want %d", index, len(pillFlex.Children), len(want.tokens))
		}
		for pillIndex, wantToken := range want.tokens {
			pill := pillFlex.Children[pillIndex].(woxwidget.Container)
			if pill.Width <= 0 || pill.Width*3+2*pillFlex.Gap != row.Children[0].(woxwidget.Container).Width {
				t.Fatalf("row %d column %d has incorrect width %v", index, pillIndex, pill.Width)
			}
			if wantToken == "" {
				if pill.Child != nil || pill.Color.A != 0 || pill.BorderWidth != 0 {
					t.Fatalf("row %d column %d should be blank", index, pillIndex)
				}
				continue
			}
			label := pill.Child.(woxwidget.TextBlock)
			if !label.Centered || label.ShrinkWrap {
				t.Fatalf("row %d column %d should center its label", index, pillIndex)
			}
			gotToken := label.Value
			if gotToken != wantToken {
				t.Fatalf("row %d pill %d = %q, want %q", index, pillIndex, gotToken, wantToken)
			}
		}
		button := row.Children[2].(woxwidget.Semantics)
		if button.Label != "Try it" || button.Disabled {
			t.Fatalf("row %d has no active example button", index)
		}
		focusedControlGesture(button).OnTap()
		if expected := []string{"1+1", "emoji rocket", OnboardingAwakeQuery}[index]; tried != expected {
			t.Fatalf("row %d tried %q, want %q", index, tried, expected)
		}
		textCol := row.Children[1].(woxwidget.Expanded).Child.(woxwidget.Flex)
		if gotTitle := textCol.Children[0].(woxwidget.Text).Value; gotTitle != want.title {
			t.Fatalf("row %d title = %q, want %q", index, gotTitle, want.title)
		}
		if gotDesc := textCol.Children[1].(woxwidget.TextBlock).Value; gotDesc != want.desc {
			t.Fatalf("row %d desc = %q, want %q", index, gotDesc, want.desc)
		}
	}
}

// Measure the actual button center against each full row, including wrapped descriptions.
func TestOnboardingQueryExampleRowCenters(t *testing.T) {
	for _, density := range []float32{0.9, 1, 1.2} {
		props := OnboardingProps{
			Theme: woxcomponent.ControlTheme{DensityScale: density},
			Labels: map[string]string{
				"queryConcept.try":                   "Try it",
				"queryConcept.example.global.title":  "Global search",
				"queryConcept.example.global.desc":   "Calculate an expression directly in Wox.",
				"queryConcept.example.trigger.title": "Target a plugin",
				"queryConcept.example.trigger.desc":  "Search for a rocket\nin the Emoji plugin.",
				"queryConcept.example.command.title": "Run a plugin command",
				"queryConcept.example.command.desc":  "Find Focus in the plugin store.",
			},
			OnTryQuery: func(string) {},
		}
		card := onboardingQueryConceptVisual(props, 660).(woxwidget.Flex).Children[1].(woxwidget.Container)
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return card })
		host.AttachServices(actionSearchHostServices{})
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: card.Width, Height: card.Height}, Scale: 1.5})
		for i, id := range []woxwidget.Key{"onboarding-try-global", "onboarding-try-trigger", "onboarding-try-command"} {
			bounds, ok := host.BoundsForKey(id)
			center := bounds.Y + bounds.Height/2
			want := (float32(i) + 0.5) * (card.Height / 3)
			if !ok || center < want-0.5 || center > want+0.5 {
				t.Errorf("density %v: %s center = %v, want %v (bounds %+v)", density, id, center, want, bounds)
			}
		}
		host.Dispose()
	}
}

// Keep both navigation bars stationary while tabbing through a page taller than its viewport.
func TestOnboardingScrollKeepsActionsVisible(t *testing.T) {
	props := OnboardingProps{
		Width: 800, Height: 480, ReducedMotion: true, ActiveStep: 1,
		Steps: []OnboardingStep{{ID: StepWelcome, Title: "Welcome"}, {ID: StepQueryConcept, Title: "了解 Wox 的查询结构"}, {ID: StepFinish, Title: "Finish"}},
		Labels: map[string]string{
			"title": "Set up Wox", "language": "Language", "skipOnboarding": "Skip setup", "next": "Continue", "back": "Back",
			"queryConcept.body": strings.Repeat("A longer translated description. ", 12), "queryConcept.try": "试一试",
		},
		Language: "English", OnSkipOnboarding: func() {}, OnTryQuery: func(string) {}, OnNext: func() {}, OnBack: func() {},
	}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return OnboardingView(props) })
	defer host.Dispose()
	host.AttachServices(actionSearchHostServices{})
	frame := func() {
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: props.Width, Height: props.Height}, Scale: 1.5})
	}
	bounds := func(key woxwidget.Key) woxui.Rect {
		t.Helper()
		rect, ok := host.BoundsForKey(key)
		if !ok {
			t.Fatalf("missing %s", key)
		}
		return rect
	}
	for _, density := range []float32{0.9, 1, 1.1, 1.2} {
		props.Theme.DensityScale = density
		props.ActiveStep = 0
		frame()
		props.ActiveStep = 1
		frame()
		frame()
		language, next := bounds("onboarding-language"), bounds("onboarding-next")
		for _, key := range []woxwidget.Key{"onboarding-language", "onboarding-skip-setup", "onboarding-try-global", "onboarding-back", "onboarding-next", "onboarding-step-queryConcept"} {
			if got, want := bounds(key).Height, props.Theme.Scaled(woxcomponent.SettingsControlHeight); got != want {
				t.Errorf("%s height at %.1f = %v, want %v", key, density, got, want)
			}
		}
		before := bounds("onboarding-try-command")
		if !host.FocusAutomationID("onboarding-try-trigger") || !host.Key(woxui.KeyEvent{Key: woxui.KeyTab, Down: true}) {
			t.Fatal("Tab should focus the final example")
		}
		frame()
		after := bounds("onboarding-try-command")
		if after.Y >= before.Y || after.Y+after.Height > props.Height-props.Theme.Scaled(OnboardingFooterHeight)+0.5 || !host.HasFocus("onboarding-try-command") {
			t.Fatalf("density %v, focused example did not scroll into view: %+v -> %+v", density, before, after)
		}
		if bounds("onboarding-next") != next || bounds("onboarding-language") != language {
			t.Fatal("scrolling moved the fixed controls")
		}
	}
}

// A long skip label used to cover the final progress targets on the import page.
func TestOnboardingNarrowMigrationFooter(t *testing.T) {
	props := OnboardingProps{
		Width: 760, Height: 680, ActiveStep: 2, ReducedMotion: true, Theme: woxcomponent.ControlTheme{DensityScale: 1.2},
		NextLabel: "Импорт", SkipLabel: "Не импортировать", OnSkip: func() {}, OnNext: func() {}, OnBack: func() {},
		Labels: map[string]string{"title": "Wox", "language": "Language", "back": "Назад"},
	}
	for _, id := range []OnboardingStepID{StepWelcome, StepPermissions, StepMigrate, StepMainHotkey, StepQueryConcept, StepQueryHotkeys, StepTheme, StepPlugins, StepFinish} {
		props.Steps = append(props.Steps, OnboardingStep{ID: id, Title: string(id)})
	}
	selected := -1
	props.OnStep = func(index int) { selected = index }
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return OnboardingView(props) })
	defer host.Dispose()
	host.AttachServices(actionSearchHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: props.Width, Height: props.Height}, Scale: 2})
	last, hasLast := host.BoundsForKey("onboarding-step-finish")
	skip, hasSkip := host.BoundsForKey("onboarding-skip")
	if !hasLast || !hasSkip || last.X+last.Width > skip.X || last.Width <= 0 {
		t.Fatalf("last step %+v must remain clear of Skip %+v", last, skip)
	}
	point := woxui.Point{X: last.X + last.Width/2, Y: last.Y + last.Height/2}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: point})
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: point})
	if selected != len(props.Steps)-1 {
		t.Fatalf("click on the last step selected %d", selected)
	}
}

// Verify actual hit testing, including nested record/checkbox targets and the tooltip overlay.
func TestOnboardingQueryHotkeyPointerTargets(t *testing.T) {
	for _, density := range []float32{.9, 1, 1.2} {
		var preview, edit, toggle int
		p := OnboardingProps{Width: 1040, Height: 800, ReducedMotion: true, Theme: woxcomponent.ControlTheme{DensityScale: density},
			Steps:  []OnboardingStep{{ID: StepQueryHotkeys, Title: "Query hotkeys"}},
			Labels: map[string]string{"queryHotkeys.change": "Edit keys", "queryHotkeys.body": "Choose your shortcuts"},
			QueryHotkeys: []OnboardingQueryHotkey{
				{Kind: OnboardingClipboard, Name: "Clipboard history", Query: "cb", Keys: []string{"Caps Lock", "V"}, Preview: true},
				{Kind: OnboardingEmoji, Name: "Find an emoji", Query: "emoji rocket", Keys: []string{"Alt", "Shift", "E"}},
				{Kind: OnboardingPlugins, Name: "Search plugins", Query: OnboardingAwakeQuery, Keys: []string{"Alt", "Shift", "P"}},
			},
			OnPreviewQueryHotkey: func(i int) { preview += i + 1 },
			OnRecordQueryHotkey:  func(i int) { edit += i + 1 },
			OnToggleQueryHotkey: func(i int, value bool) {
				if value {
					toggle += i + 1
				}
			},
		}
		h := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return OnboardingView(p) })
		h.AttachServices(actionSearchHostServices{})
		h.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: p.Width, Height: p.Height}, Scale: 2})
		click := func(key woxwidget.Key) {
			t.Helper()
			b, ok := h.BoundsForKey(key)
			if !ok || b.Width <= 0 || b.Height <= 0 || b.Y < 0 || b.Y+b.Height > p.Height-p.Theme.Scaled(OnboardingFooterHeight) {
				t.Fatalf("unreachable %s at %v: %+v", key, density, b)
			}
			point := woxui.Point{X: b.X + b.Width/2, Y: b.Y + b.Height/2}
			h.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: point})
			h.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: point})
		}
		click("onboarding-query-clipboard")
		click("onboarding-query-emoji-keys")
		click("onboarding-query-plugins-enabled")
		h.Dispose()
		if preview != 1 || edit != 2 || toggle != 3 {
			t.Fatalf("density %.1f got preview=%d edit=%d toggle=%d", density, preview, edit, toggle)
		}
	}
}
