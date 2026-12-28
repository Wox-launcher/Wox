package view

import (
	"wox/common/icons"
	c "wox/ui/launcher/component"
	ui "wox/ui/runtime"
	w "wox/ui/widget"
)

const demoPasteText = "https://example.com/design"

// settingsPresetDemo leaves the explanation visible throughout the nine-second
// loop. Only the example document and its overlays change during playback.
func settingsPresetDemo(p OnboardingProps, step OnboardingStep, width, height, ms float32) w.Widget {
	top, bottom := onboardingDemoHintContentTop(), onboardingDemoDesktopContentBottom(height)
	tip := w.TextBlock{Value: p.Labels["demo.tip"], Width: width * .84, Centered: true, MaxLines: 3,
		Style: ui.TextStyle{Size: 15, Weight: ui.FontWeightSemibold}, Color: p.PreviewTheme.ResultTitle}
	layers := []w.StackChild{
		settingsDemoCaption(p, width, tip),
		settingsDemoEditor(p, step, width, top, bottom, ms),
	}
	// The keycaps occupy their own strip below the list or webpage.
	keys := func(labels []string, start, press, end float32) {
		if fade := demoEnterHoldExit(ms, start, start+240, end-230, end); fade > 0 {
			layers = append(layers, w.StackChild{Top: bottom - 66, Child: w.Align{Width: width, Horizontal: .5,
				Child: onboardingDemoHotkey(labels, step.Accent, p.PreviewTheme, ms >= press && ms < press+420, fade)}})
		}
	}
	switch step.ID {
	case DemoNormal:
		keys(c.FormatHotkeyLabels("Alt+V"), 850, 1550, 2180)
		if fade := demoEnterHoldExit(ms, 2180, 2520, 5620, 5950); fade > 0 {
			entries := []onboardingDemoResult{
				{Title: "team@example.com", Selected: ms < 3650},
				{Title: demoPasteText, Selected: ms >= 3650},
				{Title: "#14B8A6", Glyph: "■", GlyphColor: ui.Color{R: 20, G: 184, B: 166, A: 255}},
			}
			textIcon := c.IconImage(icons.ActionText, 22, p.PreviewTheme.ResultTitle)
			entries[0].Icon, entries[1].Icon = textIcon, textIcon
			area := bottom - top - 68
			panel := onboardingDemoWindowProps{
				Theme: p.PreviewTheme, Window: p.Window, Backdrop: p.WallpaperBlurred, Width: width * .72, Height: area,
				Query: "cb ", ShowQuery: true, QueryHeight: 42, QueryFontSize: 18, ShowToolbar: true, ToolbarHeight: 32, ActionMore: p.ThemePreviewMore,
				PrimaryAction: p.Labels["queryHotkeys.paste"], Results: entries, RowHeight: min(float32(44), max(float32(26), (area-108)/3)), Opacity: fade,
				QueryParts: []onboardingDemoQueryPart{{Text: "cb ", Color: p.PreviewTheme.QueryText}, {Caret: true, Color: p.PreviewTheme.Cursor}},
			}
			layers = append(layers, onboardingPlaceLauncher(width, top, bottom-68, panel))
		}
		keys([]string{"↓"}, 3050, 3650, 4300)
		keys([]string{"Enter"}, 4750, 5400, 6050)
	case DemoPreviewPanel:
		keys(c.FormatHotkeyLabels("Alt+S"), 900, 1600, 2260)
		if fade := demoEnterHoldExit(ms, 2260, 2600, 6520, 6880); fade > 0 {
			layers = append(layers, w.StackChild{Top: top, Child: w.Align{Width: width, Height: bottom - top - 68, Horizontal: .5, Vertical: .5,
				Child: w.Opacity{Value: fade, Child: settingsStatusPage(p, width*.65)}}})
		}
		keys([]string{"Esc"}, 5650, 6300, 6950)
	case DemoSilent:
		keys(c.FormatHotkeyLabels("Ctrl+Shift+T"), 1800, 2550, 3200)
	}
	return onboardingDemoDesktop(p, step, width, height, false, layers)
}

// settingsDemoEditor is a passive document. Selection and paste are visual only.
func settingsDemoEditor(p OnboardingProps, step OnboardingStep, width, top, bottom, ms float32) w.StackChild {
	panelWidth := width * .88
	ink := p.PreviewTheme.ResultTitle
	dim := settingsColorAlpha(ink, 44)
	filename := "draft.md"
	var content []w.Widget
	if step.ID == DemoPreviewPanel {
		filename = "main.go"
		for i, line := range []string{"package main", "func main() {", "    server := newServer()", "    server.Start()", "}"} {
			// Pause editing while the status panel is open, then resume on the next line.
			switch i {
			case 2:
				line = line[:int(demoInterval(ms, 100, 1300)*float32(len(line)))]
			case 3:
				line = line[:int(demoInterval(ms, 7000, 8400)*float32(len(line)))]
			}
			color := ink
			if i < 2 {
				color = ui.Color{R: 125, G: 211, B: 252, A: 255}
			}
			content = append(content, w.Text{Value: line, Style: ui.TextStyle{Size: 15, Family: ui.FontFamilyMonospace}, Color: color})
		}
	} else {
		for _, length := range []float32{.38, .78, .61} {
			content = append(content, w.Container{Width: panelWidth * length, Height: 7, Radius: 3, Color: dim})
		}
		text := ""
		selected := false
		switch step.ID {
		case DemoNormal:
			if ms >= 5950 {
				text = demoPasteText
			}
		case DemoSilent:
			text = p.Labels["demo.source"]
			selected = ms >= 1100 && ms < 5100
			if ms >= 5100 {
				text = p.Labels["demo.translation"]
			}
		case DemoTray:
			const date = "2026-08-08"
			text = date[:int(demoInterval(ms, 0, 670)*float32(len(date)))]
		}
		line := w.Container{Radius: 3, Color: settingsColorAlpha(step.Accent, boolAlpha(selected, 105, 0)), Child: w.Text{Value: text, Style: ui.TextStyle{Size: 18}, Color: ink}}
		content = append(content, w.Flex{Axis: w.Horizontal, CrossAxisAlignment: w.CrossAxisCenter, Children: []w.Widget{
			line, w.Container{Width: 2, Height: 23, Color: settingsColorAlpha(ink, boolAlpha(selected, 0, 230))},
		}})
		content = append(content, w.Container{Width: panelWidth * .47, Height: 7, Radius: 3, Color: dim})
	}
	header := w.Flex{Axis: w.Horizontal, Gap: 9, CrossAxisAlignment: w.CrossAxisCenter, Children: []w.Widget{
		c.ArticleGlyph(16, p.PreviewTheme.ResultSubtitle),
		w.Text{Value: filename, Style: ui.TextStyle{Size: 13, Weight: ui.FontWeightSemibold}, Color: p.PreviewTheme.ResultSubtitle},
	}}
	editor := w.Container{Width: panelWidth, Height: min(float32(280), bottom-top-16), Radius: 13, Color: settingsColorAlpha(p.PreviewTheme.Background, 243), BorderWidth: 1, BorderColor: dim,
		Padding: w.Insets{Left: 22, Top: 16, Right: 22, Bottom: 16}, Child: w.Flex{Axis: w.Vertical, Gap: 15, Children: []w.Widget{
			header, w.Container{Width: panelWidth - 44, Height: 1, Color: dim}, w.Flex{Axis: w.Vertical, Gap: 12, Children: content},
		}}}
	stack := w.Stack{Width: panelWidth, Height: editor.Height, Children: []w.StackChild{{Child: editor}}}
	if step.ID == DemoSilent && ms >= 450 && ms < 5100 {
		x := demoLerp(24, min(panelWidth-35, 245), demoEaseInOutCubic(demoInterval(ms, 550, 1150)))
		stack.Children = append(stack.Children, w.StackChild{Left: x, Top: 134, Child: onboardingDemoCursor(demoInterval(ms, 450, 650))})
		if fade := demoEnterHoldExit(ms, 3200, 3500, 4850, 5100); fade > 0 {
			notice := w.Container{Radius: 9, Color: settingsColorAlpha(p.PreviewTheme.Background, 255), BorderColor: dim, BorderWidth: 1,
				Padding: w.Insets{Left: 12, Top: 8, Right: 12, Bottom: 8}, Child: w.Flex{Axis: w.Horizontal, Gap: 8, CrossAxisAlignment: w.CrossAxisCenter, Children: []w.Widget{
					c.SparklesGlyph(16, step.Accent), w.Text{Value: p.Labels["demo.translating"], Style: ui.TextStyle{Size: 14}, Color: ink},
				}}}
			stack.Children = append(stack.Children, w.StackChild{Top: 150, Child: w.Align{Width: panelWidth, Horizontal: .5, Child: w.Opacity{Value: fade, Child: notice}}})
		}
	}
	return w.StackChild{Top: top, Child: w.Align{Width: width, Height: bottom - top, Horizontal: .5, Vertical: .5, Child: stack}}
}

// settingsStatusPage shows a compact, read-only service dashboard without launcher chrome.
func settingsStatusPage(p OnboardingProps, width float32) w.Widget {
	green := ui.Color{R: 52, G: 211, B: 153, A: 255}
	ink := ui.Color{R: 236, G: 250, B: 248, A: 255}
	rows := []w.Widget{w.Flex{Axis: w.Horizontal, Gap: 10, CrossAxisAlignment: w.CrossAxisCenter, Children: []w.Widget{
		c.CheckCircleGlyph(22, green), w.TextBlock{Value: p.Labels["demo.status"], Width: width - 72, MaxLines: 2, Style: ui.TextStyle{Size: 16, Weight: ui.FontWeightSemibold}, Color: ink},
	}}}
	for i, service := range []string{"API", "CDN", "DNS"} {
		bars := []w.Widget{}
		for j := 0; j < 20; j++ {
			bars = append(bars, w.Expanded{Child: w.Container{Height: 18, Radius: 2, Color: settingsColorAlpha(green, uint8(155+(i*27+j*19)%100))}})
		}
		rows = append(rows, w.Flex{Axis: w.Horizontal, Gap: 12, CrossAxisAlignment: w.CrossAxisCenter, Children: []w.Widget{
			w.Align{Width: 44, Height: 20, Vertical: .5, Child: w.Text{Value: service, Style: ui.TextStyle{Size: 13}, Color: ink}},
			w.Expanded{Child: w.Flex{Axis: w.Horizontal, Gap: 3, Children: bars}},
			w.Text{Value: []string{"43 ms", "18 ms", "12 ms"}[i], Style: ui.TextStyle{Size: 12}, Color: ink},
		}})
	}
	return w.Container{Width: width, Radius: 12, BorderWidth: 1, BorderColor: settingsColorAlpha(green, 110), Color: ui.Color{R: 13, G: 34, B: 42, A: 255},
		Padding: w.UniformInsets(18), Child: w.Flex{Axis: w.Vertical, Gap: 15, Children: rows}}
}
