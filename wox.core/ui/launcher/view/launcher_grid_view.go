package view

import (
	"fmt"
	"math"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// LauncherGridResult contains one resolved grid result and its controller callbacks.
type LauncherGridResult struct {
	ID                          string
	Title                       string
	ThemeTitle, ThemeBackground *woxui.Color
	Group                       bool
	Selected                    bool
	SelectionInactive           bool
	Hovered                     bool
	Icon                        *woxui.Image
	Loading                     bool
	QuickSelectNumber           string
	OnHover                     func(bool) `boundary:"stable"`
	OnSelect                    func()     `boundary:"stable"`
	OnSecondaryTapDown          func()     `boundary:"stable"`
	OnActivate                  func()     `boundary:"stable"`
	OnDragStart                 func()     `boundary:"stable"`
}

func (result LauncherGridResult) ActiveSelection() bool {
	return result.Selected && !result.SelectionInactive
}

// LauncherGridProps contains the normalized grid geometry and resolved result visuals.
type LauncherGridProps struct {
	Width             float32
	Height            float32
	UnderlayHeight    float32
	ContentHeight     float32
	Offset            float32
	Columns           int
	SidePadding       float32
	ItemPadding       float32
	ItemMargin        float32
	FrameWidth        float32
	FullBleed         bool
	ShowTitle         bool
	CellWidth         float32
	CellHeight        float32
	VisualWidth       float32
	VisualHeight      float32
	GroupHeaderHeight float32
	TitleHeight       float32
	DensityScale      float32
	Theme             woxcomponent.Theme
	TailColor         woxui.Color
	SelectedTailColor woxui.Color
	ScrollDetached    bool
	Complete          bool
	ExtentRevision    uint64
	Results           []LauncherGridResult
	OnScroll          func(float32) `boundary:"stable"`
}

type launcherGridFrameProps struct {
	Width       float32
	Height      float32
	Radius      float32
	Fill        woxui.Color
	Surface     *woxwidget.ImageSurface
	BorderColor woxui.Color
	BorderWidth float32
}

func (p launcherGridFrameProps) Equal(other launcherGridFrameProps) bool {
	return p == other
}

type launcherGridIconProps struct {
	Image   *woxui.Image
	Width   float32
	Height  float32
	Fit     woxwidget.ImageFit
	Radius  float32
	Loading bool
	Color   woxui.Color
}

func (p launcherGridIconProps) Equal(other launcherGridIconProps) bool {
	return p == other
}

// launcherGridVisualRow is one painted row: a group header or a wrapped cell line.
type launcherGridVisualRow struct {
	isHeader bool
	header   LauncherGridResult
	cells    []LauncherGridResult
}

// launcherGridVisualRows folds results into header and cell rows so LazyList can virtualize mixed extents.
func launcherGridVisualRows(results []LauncherGridResult, columns int) []launcherGridVisualRow {
	if columns <= 0 {
		columns = 1
	}
	rows := make([]launcherGridVisualRow, 0)
	for index := 0; index < len(results); {
		if results[index].Group {
			rows = append(rows, launcherGridVisualRow{isHeader: true, header: results[index]})
			index++
			continue
		}
		rowStart := index
		for index < len(results) && !results[index].Group && index-rowStart < columns {
			index++
		}
		rows = append(rows, launcherGridVisualRow{cells: results[rowStart:index]})
	}
	return rows
}

// LauncherGridView builds wrapped grid rows and group headers.
func LauncherGridView(props LauncherGridProps) woxwidget.Widget {
	rows := launcherGridVisualRows(props.Results, props.Columns)
	innerWidth := max(float32(0), props.Width-2*props.SidePadding)
	content := woxwidget.Container{
		Width: props.Width, Height: props.ContentHeight, Padding: woxwidget.Insets{Left: props.SidePadding, Right: props.SidePadding},
		Child: woxwidget.LazyList{
			Key: "launcher-grid-rows", Width: innerWidth, Viewport: props.Height + props.UnderlayHeight, ItemCount: len(rows),
			ExtentRevision: props.ExtentRevision,
			ItemExtentAt: func(index int) float32 {
				if rows[index].isHeader {
					return props.GroupHeaderHeight
				}
				return props.CellHeight
			},
			ItemKey: func(index int) woxwidget.Key {
				if rows[index].isHeader {
					return woxwidget.Key("grid-row-header:" + rows[index].header.ID)
				}
				return woxwidget.Key("grid-row-cells:" + rows[index].cells[0].ID)
			},
			ItemBuilder: func(index int) woxwidget.Widget { return launcherGridVisualRowView(rows[index], props) },
		},
	}
	return WrapLauncherResultsStatus(props.Complete, woxcomponent.WoxScrollView(woxcomponent.ScrollViewProps{
		Key: "launcher-result-scroll", Content: content, Width: props.Width, Height: props.Height, UnderlayHeight: props.UnderlayHeight, ContentHeight: props.ContentHeight, Offset: props.Offset,
		Theme: props.Theme.Controls, ThumbColor: props.Theme.ResultTitle, OnScroll: props.OnScroll,
	}))
}

// launcherGridVisualRowView builds one header or one wrapped cell row.
func launcherGridVisualRowView(row launcherGridVisualRow, props LauncherGridProps) woxwidget.Widget {
	if row.isHeader {
		result := row.header
		titleProps := launcherResultTextProps{Value: result.Title, Style: woxui.TextStyle{Size: scaledLauncherSize(woxcomponent.ResultGroupFontSize, props.DensityScale), Weight: woxui.FontWeightSemibold}, Color: props.Theme.ResultSubtitle}
		left := props.ItemMargin
		if props.FullBleed {
			left += props.ItemPadding
		}
		return woxwidget.Container{
			Width: props.Width - 2*props.SidePadding, Height: props.GroupHeaderHeight, Padding: woxwidget.Insets{Left: left},
			Child: woxwidget.Align{Height: props.GroupHeaderHeight, Vertical: 0.5, Child: launcherResultTextBoundary(LauncherResultTitleBoundaryKey(result.ID), "grid-title:"+result.ID, titleProps)},
		}
	}
	cells := make([]woxwidget.Widget, 0, props.Columns)
	for _, result := range row.cells {
		cells = append(cells, launcherGridResultView(result, props))
	}
	for len(cells) < props.Columns {
		cells = append(cells, woxwidget.Painter{Width: props.CellWidth, Height: props.CellHeight})
	}
	return woxwidget.Flex{Axis: woxwidget.Horizontal, Children: cells}
}

// launcherGridFrame keeps photo gutters transparent and the selected outline
// legible even when the theme uses a faint translucent list highlight.
func launcherGridFrame(result LauncherGridResult, props LauncherGridProps) launcherGridFrameProps {
	frame := launcherGridFrameProps{
		Width: props.VisualWidth + 2*props.ItemPadding, Height: props.VisualHeight + 2*props.ItemPadding,
		Radius: scaledLauncherSize(8, props.DensityScale), BorderWidth: props.FrameWidth,
	}
	if props.FullBleed {
		frame.Radius += props.ItemPadding
	}
	active := result.ActiveSelection()
	if result.Selected && !props.FullBleed {
		frame.Surface = props.Theme.Surfaces.SelectedResult(active)
	}
	if active {
		frame.BorderColor = props.Theme.SelectedBackground
		if indicator := props.Theme.ResultIndicator(); indicator.Width > 0 && indicator.Color.A != 0 {
			frame.BorderColor = indicator.Color
		}
		frame.BorderColor.A = 255
		if !props.FullBleed {
			frame.Fill = props.Theme.SelectedBackground
			frame.Fill.A = min(frame.Fill.A, 56)
		}
	} else if result.Selected || result.Hovered {
		hover := props.Theme.ResultHoverColor()
		// Respect intentionally invisible hover. Glass themes need more
		// contrast on a narrow outline than on a filled tile.
		if result.ThemeBackground != nil {
			hover = *result.ThemeBackground
		}
		if hover.A == 0 {
			return frame
		}
		if props.FullBleed {
			frame.BorderColor = hover
			frame.BorderColor.A = max(hover.A, 72)
		} else {
			frame.Fill = hover
			frame.Fill.A = max(hover.A, 16)
		}
	}
	if result.ThemeBackground != nil {
		if !props.FullBleed {
			frame.Fill = *result.ThemeBackground
		}
		if props.FullBleed || active {
			frame.BorderColor = *result.ThemeBackground
		}
	}
	return frame
}

// launcherGridResultView builds one interactive grid cell.
func launcherGridResultView(result LauncherGridResult, props LauncherGridProps) woxwidget.Widget {
	frameProps := launcherGridFrame(result, props)
	fit := woxwidget.ImageFitCover
	if math.Abs(float64(props.VisualWidth/props.VisualHeight-1)) < 0.01 {
		fit = woxwidget.ImageFitContain
	}
	iconProps := launcherGridIconProps{Image: result.Icon, Width: props.VisualWidth, Height: props.VisualHeight, Fit: fit, Loading: result.Loading, Color: props.Theme.Cursor}
	if props.FullBleed {
		iconProps.Radius = scaledLauncherSize(8, props.DensityScale)
	}
	icon := woxwidget.Boundary[launcherGridIconProps]{
		Key: LauncherResultIconBoundaryKey(result.ID), Label: "grid-icon:" + result.ID, Props: iconProps,
		Build: func(props launcherGridIconProps) woxwidget.Widget {
			if props.Loading {
				spinner := min(props.Width, props.Height) * 0.55
				return woxwidget.Align{Width: props.Width, Height: props.Height, Horizontal: 0.5, Vertical: 0.5, Child: woxcomponent.WoxLoadingIndicator(spinner, props.Color)}
			}
			if props.Image == nil {
				return woxwidget.Painter{Width: props.Width, Height: props.Height}
			}
			return woxwidget.Image{PaintRole: "Icon", Source: props.Image, Width: props.Width, Height: props.Height, Fit: props.Fit, Radius: props.Radius}
		},
	}
	visualWidth, visualHeight := frameProps.Width, frameProps.Height
	var front woxwidget.Widget
	frameProps.Surface, front = frameProps.Surface.SplitOverlay(visualWidth, visualHeight, frameProps.Radius)
	visualChildren := []woxwidget.StackChild{
		{Child: woxwidget.Boundary[launcherGridFrameProps]{
			Key: LauncherResultBackgroundBoundaryKey(result.ID), Label: "grid-frame:" + result.ID, Props: frameProps,
			Build: func(props launcherGridFrameProps) woxwidget.Widget {
				return woxwidget.Container{Width: props.Width, Height: props.Height, Radius: props.Radius, Color: props.Fill, Surface: props.Surface, BorderColor: props.BorderColor, BorderWidth: props.BorderWidth}
			},
		}},
		{Left: props.ItemPadding, Top: props.ItemPadding, Child: icon},
	}
	if front != nil {
		visualChildren = append(visualChildren, woxwidget.StackChild{Child: front})
	}
	if result.QuickSelectNumber != "" {
		fill := props.TailColor
		if result.ActiveSelection() {
			fill = props.SelectedTailColor
		}
		badge := launcherQuickSelectBadge(result.QuickSelectNumber, props.DensityScale, fill, props.Theme.Background)
		inset := scaledLauncherSize(4, props.DensityScale)
		visualChildren = append(visualChildren, woxwidget.StackChild{Child: woxwidget.Align{
			Width: visualWidth, Height: visualHeight, Horizontal: 1, Vertical: 0,
			Child: woxwidget.Container{Padding: woxwidget.Insets{Top: inset, Right: inset}, Child: badge},
		}})
	}
	visual := woxwidget.Stack{Width: visualWidth, Height: visualHeight, Children: visualChildren}
	children := []woxwidget.Widget{visual}
	if props.ShowTitle {
		titleProps := launcherResultTextProps{Value: result.Title, Style: woxui.TextStyle{Size: scaledLauncherSize(woxcomponent.GridItemTitleFontSize, props.DensityScale)}, Color: props.Theme.ResultTitle}
		if result.ThemeTitle != nil {
			titleProps.Color = *result.ThemeTitle
		}
		children = append(children, woxwidget.Align{
			Width: visualWidth, Height: props.TitleHeight, Horizontal: 0.5,
			Child: woxwidget.Container{Padding: woxwidget.Insets{Top: scaledLauncherSize(4, props.DensityScale)}, Child: launcherResultTextBoundary(LauncherResultTitleBoundaryKey(result.ID), "grid-title:"+result.ID, titleProps)},
		})
	}
	onPointer, onHover := hoverEnterOnPointerMove(result.OnHover)
	return woxwidget.Semantics{
		Key: woxwidget.Key(fmt.Sprintf("launcher-result-key-%s", result.ID)), AutomationID: "launcher.result." + result.ID, Role: woxui.AccessibilityRoleListItem,
		Label: result.Title, Value: result.QuickSelectNumber, Selected: result.Selected, Hovered: result.Hovered,
		Actions: []woxui.AccessibilityAction{woxui.AccessibilityActionActivate},
		OnAction: func(action woxui.AccessibilityAction, _ string) error {
			if action == woxui.AccessibilityActionActivate {
				if result.OnSelect != nil {
					result.OnSelect()
				}
				if result.OnActivate != nil {
					result.OnActivate()
				}
			}
			return nil
		},
		Child: woxwidget.Gesture{
			ID:        fmt.Sprintf("grid-result-%s", result.ID),
			OnPointer: onPointer,
			OnHover:   onHover,
			OnTap:     result.OnSelect,
			OnSecondaryTapDown: func(woxui.Point) {
				if result.OnSecondaryTapDown != nil {
					result.OnSecondaryTapDown()
				}
			},
			OnDragStart: result.OnDragStart,
			OnDoubleTap: func() {
				if result.OnSelect != nil {
					result.OnSelect()
				}
				if result.OnActivate != nil {
					result.OnActivate()
				}
			},
			Child: woxwidget.Container{
				Width: props.CellWidth, Height: props.CellHeight, Padding: woxwidget.UniformInsets(props.ItemMargin),
				Child: woxwidget.Flex{Axis: woxwidget.Vertical, Children: children},
			},
		},
	}
}
