package view

import (
	"math"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// StartPagePreviewKind selects which wireframe schematic a Start Page option card draws.
type StartPagePreviewKind string

const (
	StartPagePreviewBlank    StartPagePreviewKind = "blank"
	StartPagePreviewHomepage StartPagePreviewKind = "homepage"
)

// StartPageOptionID returns the stable automation and focus identifier for one Start Page card.
func StartPageOptionID(value string) string {
	return "setting-start-page-" + value
}

// StartPageOptionKey returns the widget focus key for one Start Page card.
func StartPageOptionKey(value string) woxwidget.Key {
	return woxwidget.Key(StartPageOptionID(value))
}

// StartPageSettingOption describes one visual choice in the Start Page selector.
type StartPageSettingOption struct {
	ID          string
	Value       string
	Label       string
	Description string
	Preview     StartPagePreviewKind
	Selected    bool
}

// StartPageSettingRowProps contains the heading, schematic options, and callbacks for Start Page.
type StartPageSettingRowProps struct {
	ID          string
	Title       string
	Description string
	Width       float32
	Disabled    bool
	Theme       woxcomponent.ControlTheme
	Window      *woxui.Window
	Options     []StartPageSettingOption
	OnSelect    func(value string)
}

// StartPageSettingRow builds the inline Start Page card selector with wireframe schematics.
func StartPageSettingRow(props StartPageSettingRowProps) woxwidget.Widget {
	key := props.ID
	if key == "" {
		key = "StartPage"
	}
	return woxwidget.Stateful{
		Key:         woxwidget.Key("start-page-setting-" + key),
		Type:        (*startPageSettingState)(nil),
		Widget:      props,
		CreateState: func() woxwidget.State { return &startPageSettingState{} },
	}
}

type startPageSettingState struct{}

func (*startPageSettingState) InitState(woxwidget.StateContext, any)            {}
func (*startPageSettingState) DidUpdateWidget(woxwidget.StateContext, any, any) {}
func (*startPageSettingState) Dispose()                                         {}

// Build lays out equal-height schematic cards with keyboard arrow navigation and shared list-item states.
func (*startPageSettingState) Build(ctx woxwidget.StateContext, value any) woxwidget.Widget {
	props := value.(StartPageSettingRowProps)
	theme := props.Theme
	innerWidth := max(float32(0), props.Width-2*settingRowHorizontalInset)
	labelStyle := woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightSemibold}
	helpStyle := woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsHelpFontSize)}
	helpLineHeight := theme.Scaled(16)

	headingColor := theme.Text
	if props.Disabled {
		headingColor = theme.TextSecondary
	}
	headingChildren := []woxwidget.Widget{
		woxwidget.TextBlock{Value: props.Title, Width: innerWidth, Style: labelStyle, Color: headingColor},
	}
	if props.Description != "" {
		headingChildren = append(headingChildren, woxwidget.TextBlock{
			Value: props.Description, Width: innerWidth, Style: helpStyle, MinLineHeight: helpLineHeight, Color: theme.TextSecondary,
		})
	}
	heading := woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 4, Children: headingChildren}

	cardGap := theme.Scaled(12)
	cardPadding := theme.Scaled(12)
	cardRadius := theme.Scaled(8)
	stageHeight := theme.Scaled(112)
	stageToHeaderGap := theme.Scaled(12)
	headerHeight := theme.Scaled(20)
	headerToDescGap := theme.Scaled(4)

	count := len(props.Options)
	cardWidth := innerWidth
	if count > 1 {
		cardWidth = max(float32(120), float32(math.Floor(float64((innerWidth-cardGap*float32(count-1))/float32(count)))))
	}
	// Measure every option's wrapped help text so sibling cards always share one painted height.
	sharedDescHeight := helpLineHeight
	for index, option := range props.Options {
		width := startPageOptionWidth(innerWidth, cardGap, cardWidth, count, index)
		textWidth := max(float32(1), width-cardPadding*2)
		if option.Description != "" {
			layout := woxwidget.LayoutTextBlock(props.Window, option.Description, helpStyle, textWidth, 0, helpLineHeight)
			sharedDescHeight = max(sharedDescHeight, layout.Size.Height)
		}
	}
	cardHeight := cardPadding*2 + stageHeight + stageToHeaderGap + headerHeight + headerToDescGap + sharedDescHeight

	optionIDs := make([]string, count)
	selectedLabel := ""
	for index, option := range props.Options {
		id := option.ID
		if id == "" {
			id = StartPageOptionID(option.Value)
		}
		optionIDs[index] = id
		if option.Selected {
			selectedLabel = option.Label
		}
	}

	cards := make([]woxwidget.Widget, 0, count)
	for index, option := range props.Options {
		option := option
		optionIndex := index
		id := optionIDs[index]
		width := startPageOptionWidth(innerWidth, cardGap, cardWidth, count, index)
		contentWidth := max(float32(0), width-cardPadding*2)

		cardBackground := theme.InputBackground
		borderColor := theme.Border
		titleColor := theme.Text
		if option.Selected {
			cardBackground = theme.SelectionBackground
			borderColor = settingsColorAlpha(theme.Focus, 180)
			titleColor = theme.SelectionText
		}
		if props.Disabled {
			titleColor = theme.TextSecondary
		}

		header := woxwidget.Flex{
			Axis:               woxwidget.Horizontal,
			Gap:                theme.Scaled(8),
			CrossAxisAlignment: woxwidget.CrossAxisCenter,
			Children: []woxwidget.Widget{
				woxwidget.Expanded{Child: woxwidget.Align{
					Height: headerHeight, Vertical: 0.5,
					Child: woxwidget.TextBlock{Value: option.Label, MaxLines: 1, Style: labelStyle, Color: titleColor},
				}},
				startPageSelectionBadge(option.Selected, props.Disabled, theme),
			},
		}

		bodyChildren := []woxwidget.Widget{
			woxwidget.Painter{
				Width: contentWidth, Height: stageHeight,
				Paint: func(dl *woxui.DisplayList, bounds woxui.Rect) {
					paintStartPageSchematic(dl, bounds, option.Preview, option.Selected, theme)
				},
			},
			woxwidget.Container{Width: contentWidth, Height: stageToHeaderGap},
			woxwidget.Container{Width: contentWidth, Height: headerHeight, Child: header},
			woxwidget.Container{Width: contentWidth, Height: headerToDescGap},
			woxwidget.Container{
				Width: contentWidth, Height: sharedDescHeight,
				Child: woxwidget.TextBlock{
					Value: option.Description, Width: contentWidth, Style: helpStyle, MinLineHeight: helpLineHeight, Color: theme.TextSecondary,
				},
			},
		}

		var onTap func()
		if props.OnSelect != nil && !props.Disabled {
			onTap = func() { props.OnSelect(option.Value) }
		}
		onKey := func(event woxui.KeyEvent) bool {
			if props.Disabled || !event.Down || event.Composing || event.Modifiers != 0 || count < 2 {
				return false
			}
			switch event.Key {
			case woxui.KeyArrowLeft:
				ctx.RequestFocus(woxwidget.Key(optionIDs[(optionIndex-1+count)%count]))
				return true
			case woxui.KeyArrowRight:
				ctx.RequestFocus(woxwidget.Key(optionIDs[(optionIndex+1)%count]))
				return true
			default:
				return false
			}
		}

		cards = append(cards, woxcomponent.WoxListItem(woxcomponent.ListItemProps{
			ID:          id,
			Label:       option.Label,
			Width:       width,
			Height:      cardHeight,
			Radius:      &cardRadius,
			Padding:     woxwidget.UniformInsets(cardPadding),
			Background:  &cardBackground,
			BorderColor: borderColor,
			BorderWidth: 1,
			Selected:    option.Selected,
			Disabled:    props.Disabled,
			Theme:       theme,
			OnTap:       onTap,
			OnKey:       onKey,
			Child:       woxwidget.Flex{Axis: woxwidget.Vertical, Children: bodyChildren},
		}))
	}

	groupID := "setting-choice-" + props.ID
	if props.ID == "" {
		groupID = "setting-choice-StartPage"
	}
	cardsRow := woxwidget.Semantics{
		AutomationID: groupID,
		Role:         woxui.AccessibilityRoleGroup,
		Label:        props.Title,
		Value:        selectedLabel,
		Child:        woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: cardGap, Children: cards},
	}

	return woxwidget.Container{
		Width:   props.Width,
		Padding: woxwidget.Insets{Left: settingRowHorizontalInset, Right: settingRowHorizontalInset, Bottom: theme.Scaled(12)},
		Child: woxwidget.Flex{
			Axis: woxwidget.Vertical,
			Gap:  theme.Scaled(12),
			Children: []woxwidget.Widget{
				heading,
				cardsRow,
			},
		},
	}
}

// startPageOptionWidth assigns any remainder pixel to the final card so the row stays flush with the form edge.
func startPageOptionWidth(totalWidth, gap, baseWidth float32, count, index int) float32 {
	if count <= 1 {
		return totalWidth
	}
	if index == count-1 {
		return max(baseWidth, totalWidth-gap*float32(count-1)-baseWidth*float32(count-1))
	}
	return baseWidth
}

// startPageSelectionBadge pairs a shape cue with selection fill so color alone never conveys the active card.
func startPageSelectionBadge(selected, disabled bool, theme woxcomponent.ControlTheme) woxwidget.Widget {
	size := theme.Scaled(16)
	radius := theme.Scaled(8)
	if !selected {
		return woxwidget.Container{
			Width: size, Height: size, Radius: radius, BorderColor: theme.Border, BorderWidth: 1,
		}
	}
	fill := theme.Accent
	check := theme.AccentText
	if disabled {
		fill = theme.TextSecondary
	}
	return woxwidget.Container{
		Width: size, Height: size, Radius: radius, Color: fill,
		Child: woxwidget.Align{
			Width: size, Height: size, Horizontal: 0.5, Vertical: 0.5,
			Child: woxcomponent.BadgeCheckGlyph(theme.Scaled(11), check),
		},
	}
}

// paintStartPageSchematic renders a resolution-independent wireframe comparing Blank Page and Homepage layouts.
func paintStartPageSchematic(dl *woxui.DisplayList, bounds woxui.Rect, kind StartPagePreviewKind, selected bool, theme woxcomponent.ControlTheme) {
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return
	}
	u := bounds.Height / 112
	stageRadius := 6 * u

	stageFill := settingsColorAlpha(theme.Background, 148)
	if !theme.Dark {
		stageFill = settingsColorAlpha(theme.Border, 28)
	}
	dl.FillRoundedRect(bounds, stageRadius, stageFill)
	dl.StrokeRoundedRect(bounds, stageRadius, 1, settingsColorAlpha(theme.Border, 28))

	launcherW := min(216*u, max(108*u, bounds.Width-24*u))
	if launcherW > bounds.Width-8*u {
		launcherW = max(float32(0), bounds.Width-8*u)
	}
	lx := bounds.X + (bounds.Width-launcherW)/2
	ly := bounds.Y + 12*u
	pad := 5 * u
	queryH := 18 * u
	windowRadius := 7 * u

	winFill := settingsColorAlpha(theme.Text, 16)
	winBorder := settingsColorAlpha(theme.Text, 52)
	queryFill := settingsColorAlpha(theme.Text, 14)
	caretColor := settingsColorAlpha(theme.Text, 130)
	placeholderColor := settingsColorAlpha(theme.Text, 36)
	if selected {
		winFill = settingsColorAlpha(theme.Text, 24)
		winBorder = settingsColorAlpha(theme.Text, 92)
		queryFill = settingsColorAlpha(theme.Text, 22)
		caretColor = settingsColorAlpha(theme.Text, 210)
		placeholderColor = settingsColorAlpha(theme.Text, 56)
	}
	if !theme.Dark {
		winFill = settingsColorAlpha(theme.Surface, 195)
		if selected {
			winFill = settingsColorAlpha(theme.Surface, 240)
		}
	}

	winH := queryH + pad*2
	if kind == StartPagePreviewHomepage {
		winH = max(winH, bounds.Height-24*u)
	}
	winRect := woxui.Rect{X: lx, Y: ly, Width: launcherW, Height: winH}
	dl.FillRoundedRect(winRect, windowRadius, winFill)
	dl.StrokeRoundedRect(winRect, windowRadius, 1, winBorder)

	// Both schematics place the query box at the same top Y so the difference reads immediately across cards.
	queryX := lx + pad
	queryY := ly + pad
	queryW := max(float32(0), launcherW-pad*2)
	dl.FillRoundedRect(woxui.Rect{X: queryX, Y: queryY, Width: queryW, Height: queryH}, 4*u, queryFill)
	dl.FillRoundedRect(woxui.Rect{X: queryX + 6*u, Y: queryY + 4*u, Width: max(float32(1.5), 1.5*u), Height: max(float32(2), queryH-8*u)}, 1, caretColor)
	dl.FillRoundedRect(woxui.Rect{X: queryX + 12*u, Y: queryY + (queryH-3*u)/2, Width: queryW * 0.30, Height: 3 * u}, 1.5*u, placeholderColor)

	if kind != StartPagePreviewHomepage {
		return
	}

	dividerColor := settingsColorAlpha(theme.Text, 26)
	cardFill := settingsColorAlpha(theme.Text, 13)
	cardBorder := settingsColorAlpha(theme.Text, 30)
	primaryBar := settingsColorAlpha(theme.Text, 92)
	secondaryBar := settingsColorAlpha(theme.Text, 44)
	selectedRowFill := settingsColorAlpha(theme.Text, 20)
	if selected {
		dividerColor = settingsColorAlpha(theme.Text, 38)
		cardFill = settingsColorAlpha(theme.Text, 20)
		cardBorder = settingsColorAlpha(theme.Text, 48)
		primaryBar = settingsColorAlpha(theme.Text, 144)
		secondaryBar = settingsColorAlpha(theme.Text, 64)
		selectedRowFill = settingsColorAlpha(theme.Text, 32)
	}

	sepY := queryY + queryH + 4*u
	dl.FillRect(woxui.Rect{X: lx + 1, Y: sepY, Width: max(float32(0), launcherW-2), Height: 1}, dividerColor)

	// Widget strip: three distinct mini cards (metric, bar sparkline, progress gauge) read as widgets at a glance.
	widgetY := sepY + 5*u
	widgetH := 22 * u
	widgetGap := 4 * u
	usableW := max(float32(0), queryW-widgetGap*2)
	w1 := usableW * 0.38
	w2 := usableW * 0.31
	w3 := max(float32(0), usableW-w1-w2)
	tiles := []struct {
		x, w float32
		kind int
	}{
		{x: queryX, w: w1, kind: 0},
		{x: queryX + w1 + widgetGap, w: w2, kind: 1},
		{x: queryX + w1 + widgetGap + w2 + widgetGap, w: w3, kind: 2},
	}
	for _, tile := range tiles {
		tileRect := woxui.Rect{X: tile.x, Y: widgetY, Width: tile.w, Height: widgetH}
		dl.FillRoundedRect(tileRect, 3.5*u, cardFill)
		dl.StrokeRoundedRect(tileRect, 3.5*u, 1, cardBorder)
		innerX := tile.x + 4*u
		innerW := max(float32(0), tile.w-8*u)
		// Tiny widget title bar along the top edge.
		dl.FillRoundedRect(woxui.Rect{X: innerX, Y: widgetY + 4*u, Width: innerW * 0.48, Height: 2 * u}, 1*u, secondaryBar)
		switch tile.kind {
		case 0:
			// Primary value + subtle subtitle line.
			dl.FillRoundedRect(woxui.Rect{X: innerX, Y: widgetY + 9*u, Width: innerW * 0.68, Height: 4 * u}, 1.5*u, primaryBar)
			dl.FillRoundedRect(woxui.Rect{X: innerX, Y: widgetY + 15.5*u, Width: innerW * 0.44, Height: 2 * u}, 1*u, secondaryBar)
		case 1:
			// Mini four-bar sparkline anchored at the card floor.
			barGap := 2 * u
			barW := max(float32(1.5), (innerW-barGap*3)/4)
			heights := []float32{4 * u, 7 * u, 5.5 * u, 9 * u}
			barBottom := widgetY + widgetH - 3.5*u
			for i, bh := range heights {
				color := secondaryBar
				if i == len(heights)-1 {
					color = primaryBar
				}
				dl.FillRoundedRect(woxui.Rect{X: innerX + float32(i)*(barW+barGap), Y: barBottom - bh, Width: barW, Height: bh}, 1*u, color)
			}
		case 2:
			// Compact progress bar / gauge track.
			trackY := widgetY + 12*u
			trackH := 3.5 * u
			dl.FillRoundedRect(woxui.Rect{X: innerX, Y: trackY, Width: innerW, Height: trackH}, 1.75*u, secondaryBar)
			dl.FillRoundedRect(woxui.Rect{X: innerX, Y: trackY, Width: innerW * 0.62, Height: trackH}, 1.75*u, primaryBar)
		}
	}

	// Results list: two compact result rows below the widgets, with the first row selected.
	resultsY := widgetY + widgetH + 4*u
	rowH := 12 * u
	rowGap := 2 * u
	iconSize := 7 * u
	for row := range 2 {
		ry := resultsY + float32(row)*(rowH+rowGap)
		if row == 0 {
			dl.FillRoundedRect(woxui.Rect{X: queryX, Y: ry, Width: queryW, Height: rowH}, 3*u, selectedRowFill)
			dl.FillRoundedRect(woxui.Rect{X: queryX + 1.5*u, Y: ry + (rowH-7*u)/2, Width: 1.5 * u, Height: 7 * u}, 0.75*u, caretColor)
		}
		iconX := queryX + 5*u
		iconY := ry + (rowH-iconSize)/2
		iconColor := secondaryBar
		titleW := queryW * 0.34
		subW := queryW * 0.21
		if row == 0 {
			iconColor = primaryBar
			titleW = queryW * 0.40
			subW = queryW * 0.25
		}
		dl.FillRoundedRect(woxui.Rect{X: iconX, Y: iconY, Width: iconSize, Height: iconSize}, 2*u, iconColor)
		textX := iconX + iconSize + 4*u
		dl.FillRoundedRect(woxui.Rect{X: textX, Y: ry + 2.5*u, Width: titleW, Height: 2.5 * u}, 1.25*u, iconColor)
		dl.FillRoundedRect(woxui.Rect{X: textX, Y: ry + 7*u, Width: subW, Height: 2 * u}, 1*u, secondaryBar)
		if row == 0 {
			pillW := 14 * u
			pillH := 5 * u
			dl.FillRoundedRect(woxui.Rect{X: queryX + queryW - pillW - 4*u, Y: ry + (rowH-pillH)/2, Width: pillW, Height: pillH}, 1.5*u, secondaryBar)
		}
	}
}
