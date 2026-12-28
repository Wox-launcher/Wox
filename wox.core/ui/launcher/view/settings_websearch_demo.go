package view

import (
	c "wox/ui/launcher/component"
	ui "wox/ui/runtime"
	w "wox/ui/widget"
)

// settingsWebSearchDemo keeps the query in place while the recommendation
// changes. Only the simulated Enter press opens the example search page.
func settingsWebSearchDemo(p OnboardingProps, step OnboardingStep, width, height, ms float32) w.Widget {
	const enableAt, pressAt, openAt = 5000, 9000, 9600
	enabled := ms >= enableAt
	pressed := ms >= pressAt && ms < pressAt+420
	tip := p.Labels["demo.off"]
	if enabled {
		tip = p.Labels["demo.on"]
	}
	theme := p.PreviewTheme
	caption := w.Flex{Axis: w.Horizontal, Gap: 10, CrossAxisAlignment: w.CrossAxisCenter, Children: []w.Widget{
		c.WoxCheckbox(c.CheckboxProps{Value: enabled, Theme: theme.Controls}),
		w.TextBlock{Value: tip, Width: width*.84 - 28, ShrinkWrap: true, Centered: true, MaxLines: 3,
			Style: ui.TextStyle{Size: 15, Weight: ui.FontWeightSemibold}, Color: theme.ResultTitle},
	}}
	layers := []w.StackChild{settingsDemoCaption(p, width, caption)}
	top, bottom := onboardingDemoHintContentTop(), onboardingDemoDesktopContentBottom(height)
	if fade := demoEnterHoldExit(ms, 0, 250, openAt-180, openAt); fade > 0 {
		target := []rune(p.Labels["demo.query"])
		query := string(target[:int(demoInterval(ms, 350, 1350)*float32(len(target)))])
		window := onboardingDemoWindowProps{
			Theme: theme, Window: p.Window, Backdrop: p.WallpaperBlurred, Width: width * .8, Height: 170,
			Query: query, ShowQuery: true, QueryHeight: 48, QueryFontSize: 20, Opacity: fade,
			QueryParts: []onboardingDemoQueryPart{{Text: query, Color: theme.QueryText}, {Caret: true, Color: theme.Cursor}},
			RowHeight:  54, ToolbarHeight: 36, ActionMore: p.ThemePreviewMore, Accent: step.Accent,
		}
		if enabled {
			window.Results = []onboardingDemoResult{{Title: p.Labels["demo.result"], Icon: p.WebSearchIcon, Selected: true}}
			window.ShowToolbar = true
			window.PrimaryAction = p.Labels["demo.search"]
			if pressed {
				window.HighlightTarget = c.LauncherDemoHighlightToolbarPrimaryHotkey
			}
		} else if ms >= 1350 {
			window.HomepageRowHeight = 54
			window.HomepageRow = func(wd float32) w.Widget {
				return w.Align{Width: wd, Height: 54, Horizontal: .5, Vertical: .5,
					Child: w.Text{Value: p.Labels["demo.empty"], Style: ui.TextStyle{Size: 15}, Color: theme.ResultSubtitle}}
			}
		}
		layers = append(layers, onboardingPlaceExpandedWidget(width, top, bottom-68, onboardingDemoWindow(window), window.Width, window.Height))
	}
	if fade := demoEnterHoldExit(ms, pressAt-1100, pressAt-850, openAt-180, openAt); fade > 0 {
		layers = append(layers, w.StackChild{Top: bottom - 66, Child: w.Align{Width: width, Horizontal: .5,
			Child: onboardingDemoHotkey([]string{"Enter"}, step.Accent, theme, pressed, fade)}})
	}
	if fade := demoEnterHoldExit(ms, openAt, openAt+220, 11750, 12000); fade > 0 {
		page := settingsWebSearchPage(p, width*.8, step.Accent)
		layers = append(layers, w.StackChild{Top: top, Child: w.Align{Width: width, Height: bottom - top, Horizontal: .5, Vertical: .5,
			Child: w.Opacity{Value: fade, Child: page}}})
	}
	return onboardingDemoDesktop(p, step, width, height, false, layers)
}

// settingsWebSearchPage illustrates the destination without making a request.
func settingsWebSearchPage(p OnboardingProps, width float32, accent ui.Color) w.Widget {
	ink := p.PreviewTheme.ResultTitle
	rows := []w.Widget{w.Flex{Axis: w.Horizontal, Gap: 12, CrossAxisAlignment: w.CrossAxisCenter, Children: []w.Widget{
		w.Image{Source: p.WebSearchIcon, Width: 26, Height: 26},
		w.Expanded{Child: w.Container{Radius: 18, Color: settingsColorAlpha(ink, 24), Padding: w.Insets{Left: 14, Top: 8, Right: 14, Bottom: 8},
			Child: w.Text{Value: p.Labels["demo.query"], Style: ui.TextStyle{Size: 16}, Color: ink}}},
	}}}
	for _, length := range []float32{.54, .4} {
		rows = append(rows, w.Flex{Axis: w.Vertical, Gap: 8, Children: []w.Widget{
			w.Container{Width: (width - 36) * length, Height: 10, Radius: 5, Color: accent},
			w.Container{Width: (width - 36) * .92, Height: 7, Radius: 4, Color: settingsColorAlpha(ink, 72)},
			w.Container{Width: (width - 36) * (length + .18), Height: 7, Radius: 4, Color: settingsColorAlpha(ink, 72)},
		}})
	}
	return w.Container{Width: width, Radius: 12, Color: settingsColorAlpha(p.PreviewTheme.Background, 250),
		Padding: w.UniformInsets(18), Child: w.Flex{Axis: w.Vertical, Gap: 18, Children: rows}}
}
