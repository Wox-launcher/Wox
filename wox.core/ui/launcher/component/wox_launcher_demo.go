package component

import (
	"runtime"

	"wox/common/icons"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// LauncherDemoQueryPart describes one styled segment in the simulated query.
type LauncherDemoQueryPart struct {
	Text       string
	Color      woxui.Color
	Background woxui.Color
	Selected   bool // A transparent selection still needs a discoverable locator target.
	Caret      bool
}

// LauncherDemoBorderWidth is the fallback outline shown before a draft overrides it.
const LauncherDemoBorderWidth = 1

// The preview treats tints within about 4% of full opacity as solid.
const demoOpaqueAlpha = 245

// LauncherDemoResult describes one simulated launcher result.
type LauncherDemoResult struct {
	Title      string
	Subtitle   string
	Tail       string
	Icon       *woxui.Image // When supplied, use the original artwork instead of the tinted glyph.
	Glyph      string
	GlyphColor woxui.Color
	Selected   bool
	Hovered    bool
}

// LauncherDemoHighlightTarget identifies one semantic surface inside the simulated launcher.
type LauncherDemoHighlightTarget uint8

const (
	LauncherDemoHighlightNone LauncherDemoHighlightTarget = iota
	LauncherDemoHighlightScrollbar
	LauncherDemoHighlightIndicator
	LauncherDemoHighlightSurface
	LauncherDemoHighlightContent
	LauncherDemoHighlightQueryBackground
	LauncherDemoHighlightQueryText
	LauncherDemoHighlightQueryCaret
	LauncherDemoHighlightQuerySelection
	LauncherDemoHighlightResultTitle
	LauncherDemoHighlightResultSubtitle
	LauncherDemoHighlightResultTail
	LauncherDemoHighlightSelectedBackground
	LauncherDemoHighlightSelectedTitle
	LauncherDemoHighlightSelectedTail
	LauncherDemoHighlightToolbarBackground
	LauncherDemoHighlightToolbarText
	LauncherDemoHighlightToolbarPrimaryText
	LauncherDemoHighlightToolbarPrimaryHotkey
	LauncherDemoHighlightActionBackground
	LauncherDemoHighlightActionHeader
	LauncherDemoHighlightActionText
	LauncherDemoHighlightActionSelectedBackground
	LauncherDemoHighlightActionSelectedText
	LauncherDemoHighlightActionQueryBackground
	LauncherDemoHighlightResultHover
	LauncherDemoHighlightActionDivider
	LauncherDemoHighlightHotkey
	LauncherDemoHighlightActionHotkey
	LauncherDemoHighlightActionActiveHotkey
)

// LauncherDemoPanelLabels localizes the panel and its keyboard actions together.
type LauncherDemoPanelLabels struct {
	Header, Search, Select, Close string
}

// LauncherDemoProps contains the complete simulated launcher state shared by previews.
type LauncherDemoProps struct {
	PreviewKey woxwidget.Key // Stable slot for multiple previews of the same theme.
	// Geometry supplies resolved editor spacing; nil retains compact catalog/onboarding layout.
	Geometry               *LauncherDemoGeometry
	Width, Height          float32
	Backdrop               *woxui.Image
	Query                  string
	QueryParts             []LauncherDemoQueryPart
	Results                []LauncherDemoResult
	HomepageRow            func(width float32) woxwidget.Widget
	HomepageRowHeight      float32
	Accent                 woxui.Color
	Theme                  Theme
	Opacity                float32
	ShowQuery, ShowToolbar bool
	TransparentToolbar     bool // Draw actions directly on the demo window without a separate material or divider.
	ToolbarPressed         bool
	ActionProgress         float32
	ActionCopy, ActionMore string
	PanelLabels            LauncherDemoPanelLabels
	FadeResults            bool
	ResultsOpacity         float32
	Background             woxui.Color
	ResultWidth            float32
	Preview                woxwidget.Widget
	// BuildPreview receives the bound playback surfaces and final pane size.
	BuildPreview           func(Theme, float32, float32) woxwidget.Widget
	PrimaryAction          string
	Window                 *woxui.Window
	QueryAccessory         woxwidget.Widget
	HighlightCorners       bool
	HighlightColor         woxui.Color
	HighlightTarget        LauncherDemoHighlightTarget
	QueryFontSize          float32
	ResultTitleFontSize    float32
	ResultSubtitleFontSize float32
	QueryHeight            float32
	RowHeight              float32
	RowGap                 float32
	ToolbarHeight          float32
}

// LauncherDemoGeometry carries logical theme spacing without changing demo typography or density.
type LauncherDemoGeometry struct {
	AppPadding        woxwidget.Insets
	ResultPadding     woxwidget.Insets
	ItemPadding       woxwidget.Insets
	ActionPadding     woxwidget.Insets
	ToolbarPadding    woxwidget.Insets
	ActionQueryRadius float32
}

// WoxLauncherDemo builds the complete query, results, preview, action panel, and toolbar demo.
func WoxLauncherDemo(props LauncherDemoProps) woxwidget.Widget {
	return LauncherDemoWindow(props)
}

// LauncherDemoWindow exposes the rendered bounds for split previews that draw shared chrome.
func LauncherDemoWindow(props LauncherDemoProps) woxwidget.Clip {
	if set := props.Theme.Surfaces; set != nil && set.Preview != nil {
		return set.Preview(props)
	}
	scope := func(region string, child woxwidget.Widget) woxwidget.Widget {
		if props.Theme.DemoEffects != nil && child != nil {
			if f := props.Theme.DemoEffects.DemoFilter(region); f != nil {
				return woxwidget.PaintScope{Filter: f, Child: child}
			}
		}
		return child
	}
	opacity := min(max(float32(0), props.Opacity), float32(1))
	alpha := demoAlpha(opacity)
	background := props.Background
	if background.A == 0 {
		background = props.Theme.Background
	}
	windowWidth := props.Width
	outerHeight := props.Height
	contentBounds := LauncherContentBounds(props.Width, props.Height, props.Theme.AppContentInset, props.Theme.Surfaces)
	props.Width, props.Height = contentBounds.Width, contentBounds.Height
	appPadding, queryHeight := demoAppPadding(props.Theme), demoQueryHeight(props)
	appInsets := woxwidget.UniformInsets(appPadding)
	resultInsets := woxwidget.Insets{Top: 8}
	if props.Geometry != nil {
		appInsets = props.Geometry.AppPadding
		resultInsets = props.Geometry.ResultPadding
	}
	windowRadius := float32(12)
	if props.Theme.AppWindowChrome {
		windowRadius = woxui.DefaultWindowCornerRadius
	}
	if props.Theme.AppBorderRadius != nil {
		windowRadius = float32(*props.Theme.AppBorderRadius)
	}
	rowHeight, rowGap, toolbarHeight := demoRowHeight(props), max(float32(0), props.RowGap), demoToolbarHeight(props)
	if props.Geometry != nil {
		rowHeight = max(float32(0), rowHeight-6+props.Geometry.ItemPadding.Top+props.Geometry.ItemPadding.Bottom)
	}
	resultTop := resultInsets.Top
	if props.ShowQuery {
		resultTop += appInsets.Top + queryHeight
	}
	homepageTop := resultTop
	if props.HomepageRow != nil {
		resultTop += props.HomepageRowHeight + resultInsets.Top
	}
	footerHeight := float32(0)
	if props.ShowToolbar {
		footerHeight = toolbarHeight
	}
	visibleResults := float32(len(props.Results))
	if props.FadeResults {
		// Welcome onboarding fades results in after the query appears. Shrink the
		// window with that opacity, otherwise the empty slots keep a tall hole of
		// the light blurred wallpaper between the query box and toolbar.
		visibleResults *= min(max(float32(0), props.ResultsOpacity), 1)
	}
	listHeight := min(demoResultListHeight(visibleResults, rowHeight, rowGap), max(float32(0), props.Height-resultTop-footerHeight))
	renderHeight := props.Height
	compactHeight := resultTop + listHeight + footerHeight
	if props.Geometry != nil {
		compactHeight += resultInsets.Bottom + appInsets.Bottom
	}
	hasPreview := props.Preview != nil || props.BuildPreview != nil
	if props.ShowToolbar || !props.ShowQuery {
		if !hasPreview {
			renderHeight = min(renderHeight, compactHeight)
		} else if props.FadeResults {
			// Preview would otherwise pin the window to the full slot while the
			// query is still being typed. Grow from the compact query chrome to
			// the preview pane as results fade in.
			fade := min(max(float32(0), props.ResultsOpacity), 1)
			renderHeight = min(renderHeight, compactHeight+(props.Height-compactHeight)*fade)
		}
	}
	resultWidth := props.Width
	if hasPreview && props.ResultWidth > 0 {
		resultWidth = min(props.ResultWidth, props.Width-120)
	}
	windowHeight := renderHeight + outerHeight - contentBounds.Height
	windowRadius = min(max(float32(0), windowRadius), min(windowWidth, windowHeight)/2)
	tint := demoMicaColor(background)
	if props.Theme.AppWindowChrome {
		// Custom chrome disables system glass, but retains authored alpha.
		tint = background
	}
	mica := woxwidget.Container{Width: windowWidth, Height: windowHeight, Radius: windowRadius, Color: tint}
	underlay := woxwidget.Widget(woxwidget.Container{Width: windowWidth, Height: windowHeight, Radius: windowRadius, Color: demoFallbackUnderlay(background)})
	if props.Backdrop != nil {
		underlay = woxwidget.Image{Source: props.Backdrop, Width: windowWidth, Height: windowHeight, Radius: windowRadius, Fit: woxwidget.ImageFitCover}
	}
	// Keep the glass chrome at rest opacity while content fades. Fading the mica
	// tint or dropping the underlay punches through to the scene behind the window.
	children := []woxwidget.StackChild{}
	if props.ShowQuery {
		query := scope("QueryBox", demoQuery(props, queryHeight, alpha))
		children = append(children, woxwidget.StackChild{Left: appInsets.Left, Top: appInsets.Top, Right: appInsets.Right, StretchWidth: true, Child: demoHighlight(query, max(float32(0), props.Width-appInsets.Left-appInsets.Right), queryHeight, demoQueryRadius(props.Theme), props.HighlightTarget == LauncherDemoHighlightQueryBackground, props.HighlightColor, props.HighlightCorners)})
		if color, thickness, padLeft, padRight := props.Theme.QuerySeparator(); len(props.Results) > 0 && thickness > 0 && color.A != 0 {
			lineWidth := max(float32(0), props.Width-padLeft-padRight)
			children = append(children, woxwidget.StackChild{Left: padLeft, Top: appInsets.Top + queryHeight - thickness, Child: woxwidget.Container{Width: lineWidth, Height: thickness, Color: demoColorOpacity(color, props.Opacity)}})
		}
	}
	if props.HomepageRow != nil {
		width := max(float32(0), props.Width-appInsets.Left-appInsets.Right)
		children = append(children, woxwidget.StackChild{Left: appInsets.Left, Top: homepageTop, Child: scope("Homepage", props.HomepageRow(width))})
	}
	showActionPanel := props.ActionProgress > .01
	for index, result := range props.Results {
		// Clipping the window still lays out rows behind the toolbar with too little room for their labels.
		rowTop := resultTop + float32(index)*(rowHeight+rowGap)
		if rowTop+rowHeight > props.Height-footerHeight {
			break
		}
		resultAlpha := alpha
		if props.FadeResults {
			resultAlpha = demoScaledAlpha(opacity*props.ResultsOpacity, 255)
		}
		rowWidth := max(float32(0), resultWidth-appInsets.Left-appInsets.Right-resultInsets.Left-resultInsets.Right)
		row := scope("Results", demoResultRow(props, result, rowWidth, rowHeight, resultAlpha))
		if footerHeight > 0 && rowTop+rowHeight > renderHeight-footerHeight {
			// During expansion a translucent toolbar cannot mask the unrevealed part of a row.
			row = woxwidget.Clip{Width: rowWidth, Height: max(float32(0), renderHeight-footerHeight-rowTop), Child: row}
		}
		children = append(children, woxwidget.StackChild{
			Left: appInsets.Left + resultInsets.Left, Top: rowTop, Right: max(appInsets.Right, props.Width-resultWidth+appInsets.Right+resultInsets.Right), StretchWidth: true,
			Child: row,
		})
	}
	if hasPreview && (!props.FadeResults || props.ResultsOpacity > .01) {
		previewTop := resultTop + 4
		// Live results keep AppPaddingBottom above the toolbar; the preview pane should too.
		previewBottom := footerHeight + appInsets.Bottom
		width, height := max(float32(0), props.Width-resultWidth-16), max(float32(0), renderHeight-previewBottom-previewTop)
		if props.BuildPreview != nil {
			props.Preview = props.BuildPreview(props.Theme, width, height)
		}
		children = append(children, woxwidget.StackChild{
			Left: resultWidth + 2, Top: previewTop,
			Child: woxwidget.Clip{
				Width: width, Height: height,
				Child: scope("Preview", props.Preview),
			},
		})
	}
	if props.ShowToolbar {
		footerRadius := windowRadius
		if props.Theme.AppContentInset > 0 || props.Theme.AppContentBorderRadius > 0 {
			footerRadius = props.Theme.AppContentBorderRadius
		}
		children = append(children, woxwidget.StackChild{Top: renderHeight - footerHeight, Child: scope("Toolbar", demoToolbar(props, footerHeight, footerRadius, alpha))})
	}
	if showActionPanel {
		panelWidth := min(float32(320), max(float32(0), props.Width-32))
		panelHeight := demoActionPanelHeight()
		if props.Geometry != nil {
			panelHeight += props.Geometry.ActionPadding.Top + props.Geometry.ActionPadding.Bottom - demoActionPanelPaddingTop
		}
		queryLimit := float32(0)
		if props.ShowQuery {
			queryLimit = queryHeight
		}
		// Keep the overlay below the query box, the same constraint the live action panel uses.
		panelHeight = min(panelHeight, max(float32(100), renderHeight-queryLimit-footerHeight-20))
		children = append(children, woxwidget.StackChild{
			Left: props.Width - panelWidth - 16 + 18*(1-props.ActionProgress), Top: renderHeight - footerHeight - panelHeight - 12 + 10*(1-props.ActionProgress),
			Child: scope("Actions", demoActionPanel(props, panelWidth, panelHeight, demoAlpha(props.ActionProgress))),
		})
	}
	surface, front := props.Theme.Surfaces.Get("App").SplitOverlay(windowWidth, windowHeight, windowRadius)
	var panel woxwidget.StackChild
	if front != nil && showActionPanel {
		panel = children[len(children)-1]
		children = children[:len(children)-1]
	}
	if props.Theme.Surfaces != nil || props.Theme.AppContentInset != 0 || props.Theme.AppContentBackground.A != 0 || props.Theme.AppContentBorderRadius != 0 || props.HighlightTarget == LauncherDemoHighlightContent {
		inner := demoHighlight(woxwidget.Stack{Width: props.Width, Height: renderHeight, Children: children}, props.Width, renderHeight, props.Theme.AppContentBorderRadius, props.HighlightTarget == LauncherDemoHighlightContent, props.HighlightColor, props.HighlightCorners)
		content := WoxLauncherContent(windowWidth, windowHeight, props.Theme, inner)
		children = []woxwidget.StackChild{{Child: content}}
	}
	if front != nil {
		children = append(children, woxwidget.StackChild{Child: front})
		if showActionPanel {
			children = append(children, woxwidget.StackChild{Left: contentBounds.X, Top: contentBounds.Y, Child: woxwidget.Clip{Width: props.Width, Height: renderHeight, Child: woxwidget.Stack{Width: props.Width, Height: renderHeight, Children: []woxwidget.StackChild{panel}}}})
		}
	}
	if surface != nil {
		children = append([]woxwidget.StackChild{{Child: woxwidget.Container{Width: windowWidth, Height: windowHeight, Radius: windowRadius, Surface: surface}}}, children...)
	}
	children = append([]woxwidget.StackChild{{Child: underlay}, {Child: mica}}, children...)
	borderColor, borderWidth := demoWindowBorderColor(props.Theme.PreviewSplit, opacity), float32(LauncherDemoBorderWidth)
	if props.Theme.AppBorderColor != nil {
		borderColor = *props.Theme.AppBorderColor
		borderColor.A = uint8(float32(borderColor.A) * opacity)
	}
	if props.Theme.AppBorderWidth != nil {
		borderWidth = float32(*props.Theme.AppBorderWidth)
	}
	if props.HighlightTarget == LauncherDemoHighlightSurface && !props.HighlightCorners {
		borderColor, borderWidth = props.HighlightColor, 2
	}
	children = append(children, woxwidget.StackChild{Child: woxwidget.Container{
		Width: windowWidth, Height: windowHeight, Radius: windowRadius, BorderColor: borderColor, BorderWidth: borderWidth,
	}})
	if props.HighlightTarget == LauncherDemoHighlightScrollbar {
		thumbWidth, radius := float32(6), float32(3)
		if props.Theme.ScrollbarWidth != nil {
			thumbWidth = max(float32(1), float32(*props.Theme.ScrollbarWidth))
		}
		if props.Theme.ScrollbarBorderRadius != nil {
			radius = float32(*props.Theme.ScrollbarBorderRadius)
		}
		children = append(children, woxwidget.StackChild{Left: windowWidth - thumbWidth - 2, Top: queryHeight + 8, Child: demoHighlight(woxwidget.Container{Width: thumbWidth, Height: 48, Radius: radius, Color: props.Theme.ResultSubtitle}, thumbWidth, 48, radius, true, props.HighlightColor, true)})
	}
	if props.HighlightTarget == LauncherDemoHighlightSurface && props.HighlightCorners {
		children = append(children, woxwidget.StackChild{Child: CornerRadiusHighlight(windowWidth, windowHeight, windowRadius, props.HighlightColor)})
	}
	return woxwidget.Clip{Width: windowWidth, Height: windowHeight, Child: scope("App", woxwidget.Stack{Width: windowWidth, Height: windowHeight, Children: children})}
}

func demoQuery(props LauncherDemoProps, height float32, alpha uint8) woxwidget.Widget {
	lineHeight := min(QueryLineHeight, max(float32(18), height-16))
	style := woxui.TextStyle{Size: demoQueryFontSize(props)}
	var query woxwidget.Widget
	if len(props.QueryParts) > 0 {
		parts := make([]woxwidget.Widget, 0, len(props.QueryParts))
		for _, part := range props.QueryParts {
			if part.Caret {
				caret := woxwidget.Widget(woxwidget.Container{Width: 2, Height: lineHeight, Color: withAlpha(part.Color, demoScaledAlpha(props.Opacity, part.Color.A))})
				if props.HighlightTarget == LauncherDemoHighlightQueryCaret {
					caret = demoHighlight(caret, 6, lineHeight, 2, true, props.HighlightColor, props.HighlightCorners)
				}
				parts = append(parts, caret)
				continue
			}
			text := woxwidget.Text{Value: part.Text, Style: style, Color: withAlpha(part.Color, demoScaledAlpha(props.Opacity, part.Color.A))}
			if !part.Selected && part.Background.A == 0 {
				parts = append(parts, demoInlineHighlight(text, lineHeight, 3, props.HighlightTarget == LauncherDemoHighlightQueryText, props.HighlightColor))
				continue
			}
			selection := woxwidget.Container{Height: lineHeight, Radius: 3, Color: demoColorOpacity(part.Background, props.Opacity), Child: text}
			parts = append(parts, demoInlineHighlight(selection, lineHeight, 3, props.HighlightTarget == LauncherDemoHighlightQuerySelection, props.HighlightColor))
		}
		query = woxwidget.Flex{Axis: woxwidget.Horizontal, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: parts}
	} else {
		query = demoInlineHighlight(woxwidget.Text{Value: props.Query, Style: style, Color: withAlpha(props.Theme.QueryText, alpha)}, lineHeight, 3, props.HighlightTarget == LauncherDemoHighlightQueryText, props.HighlightColor)
	}
	children := []woxwidget.Widget{woxwidget.Expanded{Child: woxwidget.Align{Height: height, Vertical: .5, Child: query}}}
	if props.QueryAccessory != nil {
		children = append(children, props.QueryAccessory)
	}
	row := woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 12, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: children}
	box := woxwidget.Container{Height: height, Radius: demoQueryRadius(props.Theme), Color: demoColorOpacity(props.Theme.QueryBackground, props.Opacity), Surface: props.Theme.Surfaces.Get("QueryBox"), Padding: woxwidget.Insets{Left: 8, Right: 6}, Child: row}
	if props.Theme.Surfaces.gapLayers("QueryBox") == nil {
		return box
	}
	// Preview text can include a selection, caret and placeholder. Measure
	// their actual widgets without the Expanded wrapper that fills the row.
	return woxwidget.TextLayoutBuilder{Build: func(size woxui.Size, measurer woxwidget.TextMeasurer) woxwidget.Widget {
		occupied := box.Padding
		if measurer == nil {
			occupied.Left = size.Width
		} else {
			occupied.Left += woxwidget.MeasureStateless(measurer, query, size.Width).Width
			if props.QueryAccessory != nil {
				occupied.Right += row.Gap + woxwidget.MeasureStateless(measurer, props.QueryAccessory, size.Width).Width
			}
		}
		local := box
		local.Surface = props.Theme.Surfaces.SurfaceWithFreeSpace("QueryBox", occupied)
		return local
	}}
}

func demoResultRow(props LauncherDemoProps, result LauncherDemoResult, width, height float32, alpha uint8) woxwidget.Widget {
	var surface *woxwidget.ImageSurface
	if result.Selected {
		active := props.ActionProgress <= .01
		surface = props.Theme.Surfaces.SelectedResult(active)
		// Only soften the local copy while the panel owns the selection.
		if !active {
			result.Selected, result.Hovered = false, true
		}
	}
	metrics := props.Theme.ResultTailMetrics(1)
	padding := woxwidget.Insets{Left: 13, Right: 13, Top: 3, Bottom: 3}
	if props.Geometry != nil {
		padding = props.Geometry.ItemPadding
	}
	baseHeight := max(float32(0), height-padding.Top-padding.Bottom)
	iconSize := min(float32(28), max(float32(18), baseHeight-8))
	iconGap := float32(10)
	if height < 50 {
		iconGap = 8
	}
	background := woxui.Color{}
	if result.Selected {
		background = demoColorOpacity(props.Theme.SelectedBackground, float32(alpha)/255)
	} else if result.Hovered {
		background = demoColorOpacity(props.Theme.ResultHoverColor(), float32(alpha)/255)
	}
	tailWidth := float32(0)
	if result.Tail != "" {
		const maxTailWidth = float32(140)
		textWidth := demoResultTailTextWidth(props.Window, result.Tail)
		tailWidth = min(maxTailWidth, textWidth+metrics.PaddingWithin(maxTailWidth)*2)
	}
	textWidth := max(float32(0), width-padding.Left-padding.Right-iconSize-iconGap)
	if tailWidth > 0 {
		textWidth = max(float32(0), textWidth-iconGap-tailWidth)
	}
	highlightTitle := props.HighlightTarget == LauncherDemoHighlightResultTitle && !result.Selected || props.HighlightTarget == LauncherDemoHighlightSelectedTitle && result.Selected
	titleLine, subtitleLine := float32(20), float32(16)
	if height < 50 {
		titleLine, subtitleLine = 18, 14
	}
	title := woxwidget.Text{Value: result.Title, Style: woxui.TextStyle{Size: demoResultTitleFontSize(props), Weight: ResultTitleFontWeight}, Color: withAlpha(demoResultColor(result.Selected, props.Theme.SelectedTitle, props.Theme.ResultTitle), alpha)}
	labels := []woxwidget.Widget{demoInlineHighlight(title, titleLine, 3, highlightTitle, props.HighlightColor)}
	if result.Subtitle != "" {
		subtitle := woxwidget.Text{Value: result.Subtitle, Style: woxui.TextStyle{Size: demoResultSubtitleFontSize(props)}, Color: withAlpha(demoResultColor(result.Selected, props.Theme.SelectedSubtitle, props.Theme.ResultSubtitle), alpha)}
		labels = append(labels, demoInlineHighlight(subtitle, subtitleLine, 3, props.HighlightTarget == LauncherDemoHighlightResultSubtitle && !result.Selected, props.HighlightColor))
	}
	var icon woxwidget.Widget
	if result.Icon != nil {
		icon = woxwidget.Image{PaintRole: "Icon", Source: result.Icon, Width: iconSize, Height: iconSize, Fit: woxwidget.ImageFitContain}
		if alpha < 255 {
			icon = woxwidget.Opacity{Value: float32(alpha) / 255, Child: icon}
		}
	} else {
		icon = woxwidget.Container{Width: iconSize, Height: iconSize, Radius: 7, Color: withAlpha(result.GlyphColor, demoScaledAlpha(float32(alpha)/255, 54)), Child: woxwidget.Align{
			Width: iconSize, Height: iconSize, Horizontal: .5, Vertical: .5, Child: woxwidget.Text{Value: result.Glyph, Style: woxui.TextStyle{Size: 15, Weight: woxui.FontWeightSemibold}, Color: withAlpha(result.GlyphColor, alpha)},
		}}
	}
	children := []woxwidget.Widget{
		woxwidget.Align{Width: iconSize, Height: baseHeight, Vertical: .5, Child: icon},
		woxwidget.Clip{Width: textWidth, Height: baseHeight, Child: woxwidget.Align{Width: textWidth, Height: baseHeight, Vertical: .5, Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 2, Children: labels}}},
	}
	if tailWidth > 0 {
		// Result tails have their own theme tokens. Reusing ResultSubtitle made the
		// theme editor look like subtitle edits also restyled the tail chips.
		tailColor := demoResultColor(result.Selected, props.Theme.SelectedTail, props.Theme.ResultTail)
		fill := props.Theme.ResultTailBackground(tailColor, result.Selected)
		opacity := float32(alpha) / 255
		tail := metrics.TextTag(result.Tail, tailWidth, min(metrics.Height, baseHeight), TailFontSize, demoColorOpacity(tailColor, opacity), demoColorOpacity(fill, opacity))
		highlightTail := props.HighlightTarget == LauncherDemoHighlightResultTail && !result.Selected || props.HighlightTarget == LauncherDemoHighlightSelectedTail && result.Selected
		children = append(children, woxwidget.Align{Width: tailWidth, Height: baseHeight, Vertical: .5, Child: demoHighlight(tail, tailWidth, tail.Height, tail.Radius, highlightTail, props.HighlightColor, props.HighlightCorners)})
	}
	row := woxwidget.Container{Width: width, Height: height, Radius: demoResultRadius(props.Theme), Color: background, Padding: padding, Child: woxwidget.Flex{
		Axis: woxwidget.Horizontal, Gap: iconGap, Children: children,
	}}
	if result.Selected {
		if props.Theme.ResultItemActiveIndicatorWidth != nil {
			indicator := props.Theme.ResultIndicator()
			indicator.Color = demoColorOpacity(indicator.Color, float32(alpha)/255)
			content := row
			content.Color = woxui.Color{}
			var contentWidget woxwidget.Widget = content
			if props.HighlightTarget == LauncherDemoHighlightIndicator {
				contentWidget = woxwidget.Stack{Width: width, Height: height, Children: []woxwidget.StackChild{{Child: content}, {Left: indicator.Left, Top: indicator.Top, Child: CornerRadiusHighlight(min(width, indicator.Width), max(float32(0), height-indicator.Top-indicator.Bottom), indicator.Radius, props.HighlightColor)}}}
			}
			base, front := surface.SplitOverlay(width, height, row.Radius)
			layers := []woxwidget.StackChild{{Child: ResultIndicatorBackground(width, height, row.Radius, background, indicator, base)}, {Child: contentWidget}}
			if front != nil {
				layers = append(layers, woxwidget.StackChild{Child: front})
			}
			return demoHighlight(woxwidget.Stack{Width: width, Height: height, Children: layers}, width, height, row.Radius, props.HighlightTarget == LauncherDemoHighlightSelectedBackground, props.HighlightColor, props.HighlightCorners)
		}
		row.LeftBorderWidth = max(float32(0), props.Theme.SelectedBorderLeftWidth)
		row.LeftBorderColor = demoColorOpacity(props.Theme.SelectedBorderLeftColor, float32(alpha)/255)
	}
	row.Surface = surface
	return demoHighlight(row, width, height, demoResultRadius(props.Theme), props.HighlightTarget == LauncherDemoHighlightSelectedBackground && result.Selected || props.HighlightTarget == LauncherDemoHighlightResultHover && result.Hovered && !result.Selected, props.HighlightColor, props.HighlightCorners)
}

// demoResultTailTextWidth estimates text width when no native window is available.
func demoResultTailTextWidth(window *woxui.Window, text string) float32 {
	if measured, err := window.MeasureText(text, woxui.TextStyle{Size: TailFontSize}); err == nil && measured.Size.Width > 0 {
		return measured.Size.Width
	}
	width := float32(0)
	for _, r := range text {
		if r > 0xFF {
			width += TailFontSize
			continue
		}
		width += 7
	}
	return width
}

// demoHotkey keeps preview effects outside the shared sizing and theme resolution.
func demoHotkey(props LauncherDemoProps, keys HotkeyProps, alpha uint8, highlight bool) (woxwidget.Widget, float32) {
	keys.Theme, keys.Window = &props.Theme, props.Window
	keys.DensityScale = props.Theme.Controls.DensityScale
	keys.Compact, keys.PlatformSymbols = true, true
	if highlight {
		keys.decorateKey = func(key woxwidget.Stack, radius float32) woxwidget.Widget {
			return demoHighlight(key, key.Width, key.Height, radius, true, props.HighlightColor, props.HighlightCorners)
		}
	}
	chip, width := WoxHotkey(keys)
	if alpha < 255 {
		chip = woxwidget.Opacity{Value: float32(alpha) / 255, Child: chip}
	}
	return chip, width
}

func demoToolbar(props LauncherDemoProps, height, windowRadius float32, alpha uint8) woxwidget.Widget {
	padding := woxwidget.Insets{Left: 12, Right: 12}
	if props.Geometry != nil {
		padding = props.Geometry.ToolbarPadding
	}
	primary := props.PrimaryAction
	if primary == "" {
		primary = "Execute"
	}
	more := props.ActionMore
	if more == "" {
		more = "Actions"
	}
	modifier := "Ctrl"
	if runtime.GOOS == "darwin" {
		modifier = "Cmd"
	}
	highlight := props.HighlightTarget == LauncherDemoHighlightHotkey
	enter, enterWidth := demoHotkey(props, HotkeyProps{
		Toolbar: true, Primary: true, Labels: []string{"Enter"}, Foreground: props.Theme.ToolbarText, Background: props.Theme.ToolbarBackground,
	}, alpha, highlight || props.HighlightTarget == LauncherDemoHighlightToolbarPrimaryHotkey)
	moreKeys := HotkeyProps{
		Toolbar: true, Labels: []string{modifier, "J"}, Foreground: props.Theme.ToolbarText, Background: props.Theme.ToolbarBackground,
	}
	if props.ActionProgress > .01 {
		primary, more = props.PanelLabels.Select, props.PanelLabels.Close
		moreKeys.Labels = FormatHotkeyLabels("esc")
	} else if props.ToolbarPressed {
		moreKeys.Border = withAlpha(props.Accent, 200)
		moreKeys.Background = withAlpha(props.Accent, 28)
	}
	shortcut, shortcutWidth := demoHotkey(props, moreKeys, alpha, highlight)
	primaryColor := props.Theme.ToolbarText
	if props.Theme.ToolbarPrimaryFontColor != nil {
		primaryColor = *props.Theme.ToolbarPrimaryFontColor
	}
	scale := props.Theme.Controls.Scaled
	gap := scale(8)
	// Reserve complete shortcuts before truncating localized action names.
	label := func(value string, color woxui.Color, flash bool) woxwidget.Widget {
		text := woxwidget.TextBlock{
			Value: value, Style: woxui.TextStyle{Size: scale(ToolbarFontSize)}, Color: demoColorOpacity(color, float32(alpha)/255),
			ShrinkWrap: true, MaxLines: 1, HardEllipsis: true, LineHeight: scale(20), AlignmentY: .5,
		}
		return woxwidget.Flexible{Child: demoInlineHighlight(text, scale(20), scale(3), flash, props.HighlightColor)}
	}
	highlightText := props.HighlightTarget == LauncherDemoHighlightToolbarText
	content := woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: gap, MainAxisAlignment: woxwidget.MainAxisEnd, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
		label(primary, primaryColor, highlightText || props.HighlightTarget == LauncherDemoHighlightToolbarPrimaryText),
		woxwidget.Container{Padding: woxwidget.Insets{Right: gap}, Child: enter},
		label(more, props.Theme.ToolbarText, highlightText),
		shortcut,
	}}
	actions := woxwidget.Container{Width: props.Width, Height: height, Padding: padding, Child: woxwidget.Align{
		Width: max(float32(0), props.Width-padding.Left-padding.Right), Height: height, Horizontal: 1, Vertical: .5, Child: content,
	}}
	if props.TransparentToolbar {
		return actions
	}
	if props.Theme.Surfaces.gapLayers("Toolbar") != nil {
		// The demo has no status. Use the same labels, keycaps and four
		// gaps as the right-aligned action row, including localized text.
		return woxwidget.TextLayoutBuilder{Build: func(_ woxui.Size, measurer woxwidget.TextMeasurer) woxwidget.Widget {
			occupied := padding
			occupied.Right += enterWidth + shortcutWidth + 4*gap
			for _, text := range []string{primary, more} {
				if measurer == nil {
					occupied.Right = props.Width
					break
				}
				metrics, err := measurer.MeasureText(text, woxui.TextStyle{Size: scale(ToolbarFontSize)})
				if err != nil {
					occupied.Right = props.Width
					break
				}
				occupied.Right += metrics.Size.Width
			}
			return demoToolbarSurface(props, height, windowRadius, actions, occupied)
		}}
	}
	return demoToolbarSurface(props, height, windowRadius, actions, padding)
}

// demoToolbarSurface paints decoration in the visible footer coordinates.
func demoToolbarSurface(props LauncherDemoProps, height, windowRadius float32, actions woxwidget.Container, occupied woxwidget.Insets) woxwidget.Widget {
	// The demo has already composited the blurred wallpaper into the window.
	// Sampling it again pushes even a near-clear toolbar toward its tint color.
	// Keep explicit material settings and custom window chrome on the live path.
	blendWithWindow := !props.Theme.AppWindowChrome && props.Theme.Background.A > 0 && props.Theme.Background.A < demoOpaqueAlpha &&
		props.Theme.ToolbarBackground.A <= 255-demoOpaqueAlpha && props.Theme.ToolbarMaterial == nil
	back, front := RoundedToolbarLayers(props.Theme.Surfaces.SurfaceWithFreeSpace("Toolbar", occupied), props.Width, height, windowRadius)
	actions.Surface = front
	fill := woxwidget.Container{
		Width: props.Width, Height: height + windowRadius, Radius: windowRadius,
		Color: demoColorOpacity(props.Theme.ToolbarBackground, props.Opacity), Surface: back,
		Floating: !blendWithWindow, Material: props.Theme.ToolbarMaterial,
	}
	toolbar := woxwidget.Container{Width: props.Width, Height: height, Child: woxwidget.Clip{
		Width: props.Width, Height: height,
		Child: woxwidget.Stack{Width: props.Width, Height: height, Children: []woxwidget.StackChild{
			{Top: -windowRadius, Child: fill},
			{Child: woxwidget.Painter{Width: props.Width, Height: min(height, max(float32(0), props.Theme.ToolbarBorderWidth)), Paint: func(displayList *woxui.DisplayList, bounds woxui.Rect) {
				if props.Theme.ToolbarBorderWidth > 0 {
					displayList.FillRect(bounds, demoColorOpacity(props.Theme.ToolbarBorder, props.Opacity))
				}
			}}},
			{Child: actions},
		}},
	}}
	return demoHighlight(toolbar, props.Width, height, windowRadius, props.HighlightTarget == LauncherDemoHighlightToolbarBackground, props.HighlightColor, props.HighlightCorners)
}

func demoActionPanel(props LauncherDemoProps, width, height float32, alpha uint8) woxwidget.Widget {
	padding := woxwidget.Insets{Left: 10, Right: 10, Top: demoActionPanelPaddingTop}
	queryRadius := float32(5)
	if props.Geometry != nil {
		padding = props.Geometry.ActionPadding
		queryRadius = props.Geometry.ActionQueryRadius
	}
	innerWidth := max(float32(0), width-padding.Left-padding.Right)
	copyLabel := props.ActionCopy
	if copyLabel == "" {
		copyLabel = "Copy"
	}
	moreLabel := props.ActionMore
	if moreLabel == "" {
		moreLabel = "More"
	}
	children := []woxwidget.Widget{
		demoInlineHighlight(woxwidget.Text{Value: props.PanelLabels.Header, Style: ActionHeaderStyle(props.PanelLabels.Header), Color: demoColorOpacity(props.Theme.ActionHeader, float32(alpha)/255)}, demoActionHeaderHeight, 3, props.HighlightTarget == LauncherDemoHighlightActionHeader, props.HighlightColor),
		woxwidget.Container{Width: innerWidth, Height: demoActionHeaderGap},
	}
	if props.HighlightTarget == LauncherDemoHighlightActionDivider {
		children[1] = woxwidget.Align{Width: innerWidth, Height: demoActionHeaderGap, Vertical: .5, Child: woxwidget.Container{Width: innerWidth, Height: 1, Color: demoColorOpacity(props.Theme.ActionDividerColor(), float32(alpha)/255)}}
		children[1] = demoHighlight(children[1], innerWidth, demoActionHeaderGap, 2, true, props.HighlightColor, props.HighlightCorners)
	}
	actions := []struct {
		label string
		icon  string
	}{
		{copyLabel, icons.ActionCopy},
		{moreLabel, icons.ActionContextMenu},
	}
	for index, action := range actions {
		background, foreground := woxui.Color{}, props.Theme.ActionText
		if index == 0 {
			background, foreground = props.Theme.ActionSelected, props.Theme.ActionSelectedText
		}
		textHighlight := props.HighlightTarget == LauncherDemoHighlightActionText && index > 0 || props.HighlightTarget == LauncherDemoHighlightActionSelectedText && index == 0
		iconColor := withAlpha(foreground, alpha)
		row := woxwidget.Container{Width: innerWidth, Height: demoActionRowHeight, Radius: props.Theme.ActionItemRadius, Color: withAlpha(background, demoScaledAlpha(float32(alpha)/255, background.A)), Child: woxwidget.Flex{
			Axis: woxwidget.Horizontal, Children: []woxwidget.Widget{
				ActionIconSlot(IconGlyph(action.icon, ActionIconSize, iconColor), ActionIconSlotSize, demoActionRowHeight),
				woxwidget.Align{Height: demoActionRowHeight, Vertical: .5, Child: demoInlineHighlight(woxwidget.Text{Value: action.label, Style: woxui.TextStyle{Size: 10}, Color: withAlpha(foreground, alpha)}, 16, 3, textHighlight, props.HighlightColor)},
			},
		}}
		label := "Enter"
		if index > 0 {
			label = "Ctrl"
		}
		flash := index == 0 && props.HighlightTarget == LauncherDemoHighlightActionActiveHotkey || index > 0 && props.HighlightTarget == LauncherDemoHighlightActionHotkey
		keycap, keyWidth := demoHotkey(props, HotkeyProps{
			Selected: index == 0, Labels: []string{label}, Foreground: foreground, Background: background,
		}, alpha, flash)
		// Reserve a trailing slot so the preview label cannot overlap its keycap.
		content := row.Child
		row.Child = woxwidget.Stack{Width: innerWidth, Height: demoActionRowHeight, Children: []woxwidget.StackChild{{Child: woxwidget.Clip{Width: max(float32(0), innerWidth-10-keyWidth), Height: demoActionRowHeight, Child: content}}, {Left: innerWidth - 5 - keyWidth, Child: woxwidget.Align{Width: keyWidth, Height: demoActionRowHeight, Vertical: .5, Child: keycap}}}}
		children = append(children, demoHighlight(row, innerWidth, demoActionRowHeight, props.Theme.ActionItemRadius, props.HighlightTarget == LauncherDemoHighlightActionSelectedBackground && index == 0, props.HighlightColor, props.HighlightCorners))
	}
	hintColor := demoColorOpacity(ActionSearchHintColor(props.Theme.ActionHeader), float32(alpha)/255)
	query := woxwidget.Container{
		Width: innerWidth, Height: 28, Radius: queryRadius, Color: demoColorOpacity(props.Theme.ActionQueryBackground, float32(alpha)/255),
		Child: woxwidget.Flex{Axis: woxwidget.Horizontal, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			ActionIconSlot(SearchGlyph(16, hintColor), ActionIconSlotSize, 28),
			woxwidget.Expanded{Child: woxwidget.TextBlock{Value: props.PanelLabels.Search, Style: woxui.TextStyle{Size: 10}, Color: hintColor, MaxLines: 1, HardEllipsis: true, AlignmentY: .5}},
		}},
	}

	children = append(children, woxwidget.Container{Width: innerWidth, Height: demoActionSearchHeight, Padding: woxwidget.Insets{Top: 8}, Child: demoHighlight(query, innerWidth, 28, queryRadius, props.HighlightTarget == LauncherDemoHighlightActionQueryBackground, props.HighlightColor, props.HighlightCorners)})
	panel := woxwidget.Container{Surface: props.Theme.Surfaces.Get("ActionContainer"), Width: width, Height: height, Radius: 8, Floating: true, Color: demoColorOpacity(props.Theme.ActionBackground, float32(alpha)/255), Padding: padding, Child: woxwidget.Flex{Axis: woxwidget.Vertical, Children: children}}
	panel.BorderColor = demoColorOpacity(props.Theme.ActionBorder, float32(alpha)/255)
	panel.BorderWidth = props.Theme.ActionBorderWidth
	panel.Radius = props.Theme.ActionContainerRadius
	return demoHighlight(panel, width, height, panel.Radius, props.HighlightTarget == LauncherDemoHighlightActionBackground, props.HighlightColor, props.HighlightCorners)
}

const (
	demoActionPanelPaddingTop = float32(10)
	demoActionHeaderHeight    = float32(18)
	// demoActionHeaderGap mirrors the live panel, which separates the title by spacing only.
	demoActionHeaderGap    = float32(8)
	demoActionRowHeight    = float32(38)
	demoActionSearchHeight = float32(36)
	demoActionCount        = 2
)

// demoActionPanelHeight sizes the overlay to the two demo actions, matching the live panel's row-driven height.
func demoActionPanelHeight() float32 {
	return demoActionPanelPaddingTop + demoActionHeaderHeight + demoActionHeaderGap + float32(demoActionCount)*demoActionRowHeight + demoActionSearchHeight
}

func demoAlpha(opacity float32) uint8 { return demoScaledAlpha(opacity, 255) }

// demoAppPadding uses the leading inset as the demo's uniform window padding.
func demoAppPadding(theme Theme) float32 {
	if theme.AppPadding.Left > 0 {
		return theme.AppPadding.Left
	}
	return 10
}

// demoQueryRadius keeps the previous 8-unit default when a Theme literal omits QueryRadius.
// An authored separator thickness, including zero, marks that radius as explicit.
func demoQueryRadius(theme Theme) float32 {
	if theme.QueryRadius > 0 || theme.QuerySeparatorThickness != nil {
		return theme.QueryRadius
	}
	return 8
}

func demoResultRadius(theme Theme) float32 {
	if theme.ResultItemRadius > 0 || theme.ResultItemActiveIndicatorWidth != nil {
		return theme.ResultItemRadius
	}
	return 8
}

func demoQueryFontSize(props LauncherDemoProps) float32 {
	if props.QueryFontSize > 0 {
		return props.QueryFontSize
	}
	return QueryFontSize
}

func demoResultTitleFontSize(props LauncherDemoProps) float32 {
	if props.ResultTitleFontSize > 0 {
		return props.ResultTitleFontSize
	}
	return ResultTitleFontSize
}

func demoResultSubtitleFontSize(props LauncherDemoProps) float32 {
	if props.ResultSubtitleFontSize > 0 {
		return props.ResultSubtitleFontSize
	}
	return ResultSubtitleFontSize
}

func demoQueryHeight(props LauncherDemoProps) float32 {
	if props.QueryHeight > 0 {
		return props.QueryHeight
	}
	return 55
}

func demoRowHeight(props LauncherDemoProps) float32 {
	if props.RowHeight > 0 {
		return props.RowHeight
	}
	return 56
}

func demoToolbarHeight(props LauncherDemoProps) float32 {
	if props.ToolbarHeight > 0 {
		return props.ToolbarHeight
	}
	return 40
}

func demoResultListHeight(count, rowHeight, rowGap float32) float32 {
	if count <= 0 {
		return 0
	}
	return count*rowHeight + max(float32(0), count-1)*rowGap
}

// demoWindowBorderMaxAlpha keeps opaque split colors as a quiet window edge.
// Glass themes already author a hairline around 0.16; replacing that alpha
// with a heavier overlay turns white splits into a bright outline.
const demoWindowBorderMaxAlpha uint8 = 56

// demoWindowBorderColor preserves translucent theme hairlines and caps opaque splits.
func demoWindowBorderColor(split woxui.Color, opacity float32) woxui.Color {
	alpha := split.A
	if alpha == 0 || alpha > demoWindowBorderMaxAlpha {
		alpha = demoWindowBorderMaxAlpha
	}
	return withAlpha(split, demoScaledAlpha(opacity, alpha))
}

func demoScaledAlpha(opacity float32, alpha uint8) uint8 {
	return uint8(min(max(float32(0), opacity), float32(1))*float32(alpha) + .5)
}

func demoColorOpacity(color woxui.Color, opacity float32) woxui.Color {
	color.A = demoScaledAlpha(opacity, color.A)
	return color
}

func demoFallbackUnderlay(background woxui.Color) woxui.Color {
	if .2126*float32(background.R)+.7152*float32(background.G)+.0722*float32(background.B) >= 127.5 {
		return woxui.Color{R: 234, G: 238, B: 242, A: 255}
	}
	return woxui.Color{A: 255}
}

func demoMicaColor(color woxui.Color) woxui.Color {
	if color.A >= demoOpaqueAlpha {
		color.A = 255
		return color
	}
	isLight := .2126*float32(color.R)+.7152*float32(color.G)+.0722*float32(color.B) >= 127.5
	tint := float32(32)
	if isLight {
		tint = 242
	}
	const mix = float32(.18)
	color.R = uint8(float32(color.R)*(1-mix) + tint*mix + .5)
	color.G = uint8(float32(color.G)*(1-mix) + tint*mix + .5)
	color.B = uint8(float32(color.B)*(1-mix) + tint*mix + .5)
	alpha := min(max(float32(.64)+float32(color.A)/255*.18, float32(.64)), float32(.86))
	if isLight {
		alpha = min(max(float32(.84)+float32(color.A)/255*.10, float32(.84)), float32(.94))
	}
	color.A = uint8(alpha*255 + .5)
	return color
}

func demoResultColor(selected bool, selectedColor, normalColor woxui.Color) woxui.Color {
	if selected {
		return selectedColor
	}
	return normalColor
}

func demoBoolFloat(value bool) float32 {
	if value {
		return 1
	}
	return 0
}

func demoHighlight(child woxwidget.Widget, width, height, radius float32, visible bool, color woxui.Color, corners ...bool) woxwidget.Widget {
	if !visible {
		return child
	}
	if len(corners) > 0 && corners[0] {
		return woxwidget.Stack{Width: width, Height: height, Children: []woxwidget.StackChild{{Child: child}, {Child: CornerRadiusHighlight(width, height, radius, color)}}}
	}
	fill := color
	fill.A = 42
	return woxwidget.Stack{Width: width, Height: height, Children: []woxwidget.StackChild{
		{Child: child},
		{Child: woxwidget.Container{Width: width, Height: height, Radius: radius, Color: fill, BorderColor: color, BorderWidth: 2}},
	}}
}

func demoInlineHighlight(child woxwidget.Widget, height, radius float32, visible bool, color woxui.Color) woxwidget.Widget {
	if !visible {
		return child
	}
	fill := color
	fill.A = 42
	return woxwidget.Container{Height: height, Radius: radius, Color: fill, BorderColor: color, BorderWidth: 2, Child: child}
}

// CornerRadiusHighlight draws only the corner segments in logical units, following the effective radius.
func CornerRadiusHighlight(width, height, radius float32, color woxui.Color) woxwidget.Widget {
	return woxwidget.Painter{Width: width, Height: height, Paint: func(dl *woxui.DisplayList, bounds woxui.Rect) {
		r := min(max(float32(0), radius), bounds.Width/2, bounds.Height/2)
		extent := min(max(float32(6), r+3), bounds.Width/2, bounds.Height/2)
		for _, x := range []float32{bounds.X, bounds.X + bounds.Width - extent} {
			for _, y := range []float32{bounds.Y, bounds.Y + bounds.Height - extent} {
				dl.PushClipRect(woxui.Rect{X: x, Y: y, Width: extent, Height: extent})
				dl.StrokeRoundedRect(bounds, r, 2, color)
				dl.PopClipRect()
			}
		}
	}}
}

// LauncherDemoPreviewPane shows the preview shell using synthetic content.
func LauncherDemoPreviewPane(t Theme, w, h float32) woxwidget.Widget {
	card := woxwidget.Container{Width: w, Height: h, Radius: 8, Padding: woxwidget.UniformInsets(12), Surface: t.Surfaces.Get("Preview"), Child: woxwidget.Text{Value: "Paper notes", Style: woxui.TextStyle{Size: 16}, Color: t.PreviewText}}
	if t.PreviewBackgroundColor != nil {
		card.Color = *t.PreviewBackgroundColor
	}
	if t.PreviewBorderColor != nil {
		card.BorderColor = *t.PreviewBorderColor
		card.BorderWidth = 1
	}
	if t.PreviewBorderRadius != nil {
		card.Radius = float32(*t.PreviewBorderRadius)
	}
	return card
}
