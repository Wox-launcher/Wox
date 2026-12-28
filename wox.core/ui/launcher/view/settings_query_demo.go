package view

import (
	"runtime"
	"strings"

	"wox/common/icons"
	c "wox/ui/launcher/component"
	ui "wox/ui/runtime"
	w "wox/ui/widget"
)

// settingsQueryComparison keeps the original result behind the prompt, then
// repeats the same task with either a shorter prefix or a tray click.
func settingsQueryComparison(p OnboardingProps, step OnboardingStep, width, height, ms float32) w.Widget {
	const promptStart, fadeStart, repeat = 3000, 7600, 8000
	top, bottom := onboardingDemoDesktopChromeTop(), onboardingDemoDesktopContentBottom(height)
	children := []w.StackChild{}
	target := OnboardingAwakeQuery
	start := float32(350)
	result := onboardingDemoResult{Title: "Awake", Subtitle: p.Labels["queryHotkeys.awake"], Selected: true,
		Icon: c.IconImage(icons.SymbolStore, 26, p.PreviewTheme.ResultTitle)}
	if step.ID == DemoTray {
		target = "weather "
		start = 850
		result = onboardingDemoResult{Title: "24 °C", Subtitle: p.Labels["demo.weather"], Selected: true,
			Icon: c.IconImage(icons.SymbolSun, 28, ui.Color{R: 255, G: 190, B: 52, A: 255})}
		children = append(children, settingsDemoEditor(p, step, width, top, bottom, ms))
		if ms >= repeat {
			children = append(children, settingsTrayClick(p, step, width, height, ms-repeat, result)...)
			return onboardingDemoDesktop(p, step, width, height, false, children)
		}
	} else if ms >= repeat {
		target, start = "si "+onboardingStoreSearch, repeat+1150
		style := ui.TextStyle{Size: 19, Weight: ui.FontWeightSemibold}
		mapping := w.Flex{Axis: w.Horizontal, Gap: 14, CrossAxisAlignment: w.CrossAxisCenter, Children: []w.Widget{
			w.Text{Value: "si", Style: style, Color: step.Accent},
			c.ArrowRightGlyph(20, p.PreviewTheme.ResultSubtitle),
			w.Text{Value: onboardingStoreInstall, Style: style, Color: p.PreviewTheme.ResultTitle},
		}}
		children = append(children, settingsDemoCaption(p, width, mapping))
		top = onboardingDemoHintContentTop()
	}

	// Preserve the text the user typed: alias expansion happens only in routing.
	query := target[:min(len(target), int(max(float32(0), ms-start)/100))]
	prefix, suffix, hasSpace := strings.Cut(query, " ")
	parts := []onboardingDemoQueryPart{{Text: prefix, Color: p.PreviewTheme.QueryText}}
	if ms >= repeat {
		parts[0].Color = step.Accent
	}
	if hasSpace {
		parts = append(parts, onboardingDemoQueryPart{Text: " " + suffix, Color: p.PreviewTheme.QueryText})
	}
	parts = append(parts, onboardingDemoQueryPart{Caret: true, Color: p.PreviewTheme.Cursor})
	done := start + float32(len(target))*100
	window := onboardingDemoWindowProps{
		Width: width * .78, Height: 210, Theme: p.PreviewTheme, Window: p.Window, Backdrop: p.WallpaperBlurred,
		Query: query, QueryParts: parts, ShowQuery: true, ShowToolbar: true, ActionMore: p.ThemePreviewMore, Opacity: 1,
		Results: []onboardingDemoResult{result}, FadeResults: true, ResultsOpacity: demoEaseOutCubic(demoInterval(ms, done, done+220)),
	}
	if step.ID == DemoAliases {
		window.PrimaryAction = p.Labels["plugins.install"]
	} else {
		window.PrimaryAction = p.ThemePreviewOpen
	}
	opacity := demoEnterHoldExit(ms, start-250, start, fadeStart, repeat)
	if ms >= repeat {
		opacity = demoEnterHoldExit(ms, start-350, start, 11650, 12000)
	}
	if opacity > 0 {
		slot := onboardingPlaceLauncher(width, top, bottom, window)
		slot.Child = w.Opacity{Value: opacity, Child: slot.Child}
		children = append(children, slot)
	}
	// The second line finishes fading in at 3750 ms, leaving 3850 ms for reading.
	if fade := demoEnterHoldExit(ms, promptStart, promptStart+375, fadeStart, repeat); fade > 0 {
		children = append(children, w.StackChild{Child: w.Opacity{Value: fade, Child: settingsQueryPrompt(p, width, height, ms-promptStart)}})
	}
	return onboardingDemoDesktop(p, step, width, height, false, children)
}

// settingsTrayClick moves the cursor back into the document before dismissing the anchored panel.
func settingsTrayClick(p OnboardingProps, step OnboardingStep, width, height, ms float32, result onboardingDemoResult) []w.StackChild {
	x, y := width-88, float32(14)
	if runtime.GOOS != "darwin" {
		x, y = width-184, height-23
	}
	press := demoEnterHoldExit(ms, 950, 1050, 1250, 1450)
	icon := w.Container{Width: 22, Height: 22, Radius: 6, Color: settingsColorAlpha(step.Accent, demoScaledAlpha(press, 180)),
		Child: w.Align{Width: 22, Height: 22, Horizontal: .5, Vertical: .5, Child: c.IconGlyph(icons.SymbolSun, 18, p.PreviewTheme.ResultTitle)}}
	children := []w.StackChild{{Left: x - 11, Top: y - 11, Child: w.Opacity{Value: demoInterval(ms, 0, 280), Child: icon}}}
	if fade := demoEnterHoldExit(ms, 1100, 1400, 3200, 3450); fade > 0 {
		slot := onboardingPlaceTrayLauncher(width, height, x, onboardingDemoWindowProps{
			Width: min(float32(280), width*.65), Height: 110, Theme: p.PreviewTheme, Window: p.Window, Backdrop: p.WallpaperBlurred,
			// Keep the compact popup height while reserving both insets without a toolbar.
			RowHeight: 48,
			Geometry: &c.LauncherDemoGeometry{
				ResultPadding: w.Insets{Left: 10, Top: 8, Right: 10, Bottom: 8},
				ItemPadding:   w.Insets{Left: 13, Top: 3, Right: 13, Bottom: 3},
			},
			Results: []onboardingDemoResult{result}, Opacity: fade,
		})
		children = append(children, slot)
	}
	move := demoEaseInOutCubic(demoInterval(ms, 250, 1000)) - demoEaseInOutCubic(demoInterval(ms, 2450, 3180))
	left, top := demoLerp(width*.22, x, move), demoLerp(height*.56, y, move)
	if click := demoInterval(ms, 3180, 3520); click > 0 && click < 1 {
		r := 6 + click*14
		children = append(children, w.StackChild{Left: left - r, Top: top - r, Child: w.Container{Width: 2 * r, Height: 2 * r, Radius: r, BorderWidth: 2, BorderColor: settingsColorAlpha(step.Accent, demoAlpha(1-click))}})
	}
	children = append(children, w.StackChild{Left: left - 2, Top: top - 2, Child: onboardingDemoCursor(demoEnterHoldExit(ms, 0, 200, 3700, 4000))})
	return children
}
