package view

import (
	"reflect"
	"slices"
	"testing"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func TestSettingsDemoOverlayClampsAndForwardsHover(t *testing.T) {
	var hoverStates []bool
	overlay, left, top := SettingsDemoOverlay(
		OnboardingProps{Labels: map[string]string{}, PreviewTheme: woxcomponent.Theme{}},
		OnboardingStep{ID: "queryHotkeys", Title: "Query Hotkeys"},
		woxui.Rect{X: 1080, Y: 700, Width: 18, Height: 18},
		1152,
		768,
		woxcomponent.ControlTheme{},
		func(inside bool) { hoverStates = append(hoverStates, inside) },
	)
	semantics := overlay.(woxwidget.Semantics)
	if semantics.AutomationID != "settings-demo-overlay-queryHotkeys" {
		t.Fatalf("overlay automation ID = %q", semantics.AutomationID)
	}
	if left != 418 || top != 228 {
		t.Fatalf("overlay placement = (%v, %v), want (418, 228)", left, top)
	}
	gesture := semantics.Child.(woxwidget.Gesture)
	panel := gesture.Child.(woxwidget.Container)
	if panel.Width != 680 || panel.Height != 460 {
		t.Fatalf("overlay size = %vx%v, want 680x460", panel.Width, panel.Height)
	}
	gesture.OnHover(true)
	gesture.OnHover(false)
	if len(hoverStates) != 2 || !hoverStates[0] || hoverStates[1] {
		t.Fatalf("overlay hover states = %v, want [true false]", hoverStates)
	}
}

// The settings overview must end with the same picker, without replaying typing or switching to WebView.
func TestSettingsQueryHotkeysDemo(t *testing.T) {
	var launcher woxcomponent.LauncherDemoProps
	props := OnboardingProps{
		MainHotkeyLabels: []string{"F8"},
		Labels:           map[string]string{"demo.question": "Repeated query?", "demo.tip": "Set a hotkey."},
		PreviewTheme: woxcomponent.Theme{Surfaces: &woxcomponent.ThemeSurfaceSet{Preview: func(p woxcomponent.LauncherDemoProps) woxwidget.Clip {
			launcher = p
			return woxwidget.Clip{}
		}}},
	}
	demo := DemoPreview(props, OnboardingStep{ID: StepQueryHotkeys}, settingsDemoWidth, settingsDemoHeight).(woxwidget.LoopAnimation)
	frame := func(ms float32) []woxwidget.StackChild {
		launcher = woxcomponent.LauncherDemoProps{}
		return demo.Builder(ms / float32(demo.Duration.Milliseconds())).(woxwidget.Clip).Child.(woxwidget.Stack).Children
	}
	typing := frame(1275)
	if !dataWidgetHasText(typing[len(typing)-2].Child, "F8") || launcher.Query != "em" || launcher.HomepageRow != nil {
		t.Fatal("the main hotkey should open Wox before the trigger finishes typing")
	}
	frame(1799)
	if launcher.Query != "emoji" || launcher.HomepageRow != nil {
		t.Fatal("the keyword alone should not open the picker")
	}
	hasTrailingSpace := func() bool {
		parts := launcher.QueryParts
		return launcher.Query == "emoji " && len(parts) == 2 && parts[0].Text == launcher.Query && parts[1].Caret
	}
	space := frame(1800)
	if !dataWidgetHasText(space[len(space)-2].Child, "Space") || !hasTrailingSpace() || launcher.HomepageRow == nil {
		t.Fatal("pressing Space should open the picker and leave the caret after the delimiter")
	}
	manualGrid := launcher.HomepageRow(520)
	for _, ms := range []float32{3250, 4900, 6600} {
		middle := frame(ms)
		prompt, ok := middle[len(middle)-1].Child.(woxwidget.Opacity)
		if !ok || prompt.Value != 1 || !dataWidgetHasText(prompt.Child, "Repeated query?") || !dataWidgetHasText(prompt.Child, "Set a hotkey.") {
			t.Fatalf("expected the full prompt at %.0f ms", ms)
		}
		dataWalkWidget(prompt.Child, func(node woxwidget.Widget) bool {
			if line, ok := node.(woxwidget.TextBlock); ok && line.Color.A != 255 {
				t.Fatalf("prompt text not fully visible at %.0f ms", ms)
			}
			return true
		})
	}
	shortcut := frame(7750)
	if !dataWidgetHasText(shortcut[len(shortcut)-1].Child, "E") || launcher.ShowQuery {
		t.Fatal("show the query hotkey before opening the picker")
	}
	for _, ms := range []float32{8000, 9000, 9700} {
		frame(ms)
		if !hasTrailingSpace() || launcher.HomepageRow == nil || !reflect.DeepEqual(manualGrid, launcher.HomepageRow(520)) {
			t.Fatalf("expected the same complete picker at %.0f ms", ms)
		}
	}
}

// Read visible labels through composited layers, ignoring hidden and fading text.
func settingsDemoText(frame woxwidget.Widget) []string {
	var text []string
	dataWalkWidget(frame, func(node woxwidget.Widget) bool {
		switch item := node.(type) {
		case woxwidget.Clip:
			text = append(text, settingsDemoText(item.Child)...)
		case woxwidget.Opacity:
			if item.Value == 1 {
				text = append(text, settingsDemoText(item.Child)...)
			}
		case woxwidget.Text:
			if item.Color.A == 255 {
				text = append(text, item.Value)
			}
		case woxwidget.TextBlock:
			if item.Color.A == 255 {
				text = append(text, item.Value)
			}
		}
		return true
	})
	return text
}

// Sample real elapsed time so a faster loop cannot silently shorten reading time.
func TestSettingsQueryDemoScenarios(t *testing.T) {
	for _, id := range []OnboardingStepID{DemoAliases, DemoTray, DemoNormal, DemoPreviewPanel, DemoSilent} {
		t.Run(string(id), func(t *testing.T) {
			var window woxcomponent.LauncherDemoProps
			white := woxui.Color{R: 255, G: 255, B: 255, A: 255}
			props := OnboardingProps{Labels: map[string]string{
				"demo.question": "Question", "demo.tip": "Hint", "demo.status": "Operational",
				"demo.source": "Hello", "demo.translating": "Translating", "demo.translation": "你好",
			}, PreviewTheme: woxcomponent.Theme{ResultTitle: white, Surfaces: &woxcomponent.ThemeSurfaceSet{Preview: func(p woxcomponent.LauncherDemoProps) woxwidget.Clip {
				// The second render measures the expanded slot, even while typing.
				if window.Width == 0 {
					window = p
				}
				return woxwidget.Clip{Width: p.Width, Height: p.Height}
			}}}}
			demo := DemoPreview(props, OnboardingStep{ID: id, Accent: white}, settingsDemoWidth, settingsDemoHeight).(woxwidget.LoopAnimation)
			frame := func(ms int64, want ...string) {
				t.Helper()
				window = woxcomponent.LauncherDemoProps{}
				if ms >= demo.Duration.Milliseconds() {
					t.Fatalf("loop ended before %d ms", ms)
				}
				root := demo.Builder(float32(ms) / float32(demo.Duration.Milliseconds()))
				labels := settingsDemoText(root)
				for _, value := range want {
					if !slices.Contains(labels, value) {
						t.Fatalf("%d ms: missing %q in %q", ms, value, labels)
					}
				}
			}
			if id == DemoAliases || id == DemoTray {
				for ms := int64(3800); ms <= 7500; ms += 100 {
					frame(ms, "Question", "Hint")
				}
				frame(1200)
				if window.ResultsOpacity != 0 {
					t.Fatal("results appeared before the query was complete")
				}
				frame(2750)
				if window.ResultsOpacity != 1 || len(window.Results) != 1 {
					t.Fatal("missing original result")
				}
				original := window.Results[0].Title
				if id == DemoAliases {
					if window.Query != "store install awake" {
						t.Fatalf("full query: %q", window.Query)
					}
					frame(8500, "si", "store install")
					frame(10600)
					if window.Query != "si awake" || window.ResultsOpacity != 1 {
						t.Fatal("alias should stay visible after expansion")
					}
				} else {
					if window.Query != "weather " {
						t.Fatalf("weather query: %q", window.Query)
					}
					frame(10000)
					if window.ShowToolbar || window.ShowQuery {
						t.Fatal("tray popup should only show weather")
					}
				}
				if len(window.Results) != 1 || window.Results[0].Title != original {
					t.Fatal("shortcut must show the same result")
				}
				frame(11800)
				if id == DemoTray && len(window.Results) > 0 {
					t.Fatal("outside click should close the popup")
				}
				return
			}
			for ms := int64(0); ms < 9000; ms += 250 {
				frame(ms, "Hint")
				if id != DemoNormal && window.Width != 0 {
					t.Fatal("preview and silent modes should not open the launcher")
				}
			}
			switch id {
			case DemoNormal:
				frame(2750)
				if window.Query != "cb " || len(window.Results) < 2 || !window.Results[0].Selected {
					t.Fatal("clipboard did not open on the first entry")
				}
				frame(4000, "↓")
				if !window.Results[1].Selected || window.Results[0].Selected {
					t.Fatal("down arrow did not change the selection")
				}
				paste := window.Results[1].Title
				frame(5550, "Enter")
				frame(6300, paste)
				if window.ShowQuery {
					t.Fatal("clipboard should close on paste")
				}
			case DemoPreviewPanel:
				frame(2850, "Operational", "API")
				frame(6350, "Esc")
				frame(8550, "    server.Start()")
			case DemoSilent:
				frame(2500, "Hello", "T")
				frame(3950, "Translating", "Hello")
				frame(5350, "你好")
			}
		})
	}
}

// Keep the query identical on both sides of the comparison and give the user
// time to read the recommendation before the simulated search starts.
func TestSettingsWebSearchFallbackDemo(t *testing.T) {
	var window woxcomponent.LauncherDemoProps
	white := woxui.Color{R: 255, G: 255, B: 255, A: 255}
	props := OnboardingProps{Labels: map[string]string{
		"demo.off": "Disabled", "demo.on": "Enabled", "demo.query": "京都攻略", "demo.result": "Google · 京都攻略",
		"demo.empty": "Nothing found", "demo.search": "Search",
	}, PreviewTheme: woxcomponent.Theme{ResultTitle: white, ResultSubtitle: white, Surfaces: &woxcomponent.ThemeSurfaceSet{
		Preview: func(p woxcomponent.LauncherDemoProps) woxwidget.Clip {
			window = p
			return woxwidget.Clip{Width: p.Width, Height: p.Height}
		},
	}}}
	demo := DemoPreview(props, OnboardingStep{ID: DemoWebSearchFallback}, settingsDemoWidth, settingsDemoHeight).(woxwidget.LoopAnimation)
	frame := func(ms int64) []string {
		window = woxcomponent.LauncherDemoProps{}
		return settingsDemoText(demo.Builder(float32(ms) / float32(demo.Duration.Milliseconds())))
	}
	frame(900)
	if window.Query != "京都" || window.HomepageRow != nil || len(window.Results) != 0 {
		t.Fatal("expected a partially typed query without results")
	}
	for ms := int64(1400); ms <= 4900; ms += 100 {
		if !slices.Contains(frame(ms), "Disabled") || window.Query != "京都攻略" || len(window.Results) != 0 || window.HomepageRow == nil ||
			!slices.Contains(settingsDemoText(window.HomepageRow(400)), "Nothing found") {
			t.Fatalf("missing empty state at %d ms", ms)
		}
	}
	for ms := int64(5000); ms < 9000; ms += 100 {
		if !slices.Contains(frame(ms), "Enabled") || window.Query != "京都攻略" || window.HomepageRow != nil ||
			len(window.Results) != 1 || !window.Results[0].Selected || window.Results[0].Title != "Google · 京都攻略" ||
			!window.ShowToolbar || window.PrimaryAction != "Search" || window.HighlightTarget != woxcomponent.LauncherDemoHighlightNone {
			t.Fatalf("missing selectable search result at %d ms", ms)
		}
	}
	frame(9200)
	if window.HighlightTarget != woxcomponent.LauncherDemoHighlightToolbarPrimaryHotkey {
		t.Fatal("expected Enter before showing the website")
	}
	if labels := frame(10500); window.Width != 0 || !slices.Contains(labels, "京都攻略") {
		t.Fatalf("expected the website to show the same query, got %q", labels)
	}
}
