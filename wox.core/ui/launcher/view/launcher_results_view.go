package view

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"wox/i18n"
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

const launcherResultBoundaryKeyPrefix = "launcher-result-boundary-"

// LauncherResultBackgroundBoundaryKey returns the retained background Boundary key for one result.
func LauncherResultBackgroundBoundaryKey(id string) woxwidget.Key {
	return woxwidget.Key(launcherResultBoundaryKeyPrefix + id + "-background")
}

// LauncherResultIconBoundaryKey returns the retained icon Boundary key for one result.
func LauncherResultIconBoundaryKey(id string) woxwidget.Key {
	return woxwidget.Key(launcherResultBoundaryKeyPrefix + id + "-icon")
}

// LauncherResultTitleBoundaryKey returns the retained title Boundary key for one result.
func LauncherResultTitleBoundaryKey(id string) woxwidget.Key {
	return woxwidget.Key(launcherResultBoundaryKeyPrefix + id + "-title")
}

// LauncherResultSubtitleBoundaryKey returns the retained subtitle Boundary key for one result.
func LauncherResultSubtitleBoundaryKey(id string) woxwidget.Key {
	return woxwidget.Key(launcherResultBoundaryKeyPrefix + id + "-subtitle")
}

// LauncherResultTailsBoundaryKey returns the retained tails Boundary key for one result.
func LauncherResultTailsBoundaryKey(id string) woxwidget.Key {
	return woxwidget.Key(launcherResultBoundaryKeyPrefix + id + "-tails")
}

const (
	LauncherResultTitleTagKindAlias    = "alias"
	LauncherResultTitleTagKindHotkey   = "hotkey"
	LauncherResultTitleTagKindSnapshot = "snapshot"
)

// LauncherResultTitleTag is one chip rendered immediately after the result title.
type LauncherResultTitleTag struct {
	Text             string
	Kind             string
	Labels           []string
	Tooltip          string
	TooltipAgeFormat string
	TooltipSavedAt   time.Time
}

// LauncherResultTail contains one resolved result-tail visual and its measured width.
type LauncherResultTail struct {
	Text           string
	TextCategory   string
	TextColor      woxui.Color
	Tooltip        string
	Image          *woxui.Image
	ImageText      string
	ImageTextColor woxui.Color
	ImageTextSize  float32
	Width          float32
	Height         float32
}

// LauncherResultItem contains one visible list result and its controller callbacks.
type LauncherResultItem struct {
	ThemeTitle, ThemeSubtitle, ThemeBackground *woxui.Color
	ID                                         string
	Title                                      string
	Subtitle                                   string
	ListSubtitle                               string
	Group                                      bool
	Selected                                   bool
	SelectionInactive                          bool // The result stays selected while a panel owns keyboard focus.
	Hovered                                    bool
	Icon                                       *woxui.Image
	IconShowContainer                          bool
	Loading                                    bool
	TitleTags                                  []LauncherResultTitleTag
	Tails                                      []LauncherResultTail
	TailWidth                                  float32
	TailHeight                                 float32
	QuickSelectNumber                          string
	PreviewIcon                                *woxui.Image
	PreviewTooltip                             string
	OnOpenPreview                              func()                         `boundary:"stable"`
	OnHover                                    func(bool)                     `boundary:"stable"`
	OnSelect                                   func()                         `boundary:"stable"`
	OnSecondaryTapDown                         func()                         `boundary:"stable"`
	OnActivate                                 func()                         `boundary:"stable"`
	OnDragStart                                func()                         `boundary:"stable"`
	OnTooltip                                  func(bool, string, woxui.Rect) `boundary:"stable"`
}

func (item LauncherResultItem) ActiveSelection() bool {
	return item.Selected && !item.SelectionInactive
}

// LauncherResultsProps contains the prepared viewport slice and result-list geometry.
// Height and ContentHeight exclude the fixed vertical ContainerPadding; the view
// adds that padding outside the scroll surface. All dimensions are logical units.
type LauncherResultsProps struct {
	HomeDir           string
	Inline            bool // The homepage owns scrolling when widgets precede the result list.
	Width             float32
	Height            float32
	UnderlayHeight    float32
	ContentHeight     float32
	Offset            float32
	StartIndex        int
	StartOffset       float32
	RowHeight         float32
	GroupRowHeight    float32
	RowGap            float32
	ContainerPadding  woxwidget.Insets
	ItemPadding       woxwidget.Insets
	ItemRadius        float32
	TailColor         woxui.Color
	SelectedTailColor woxui.Color
	Theme             woxcomponent.Theme
	DensityScale      float32
	Window            *woxui.Window
	Complete          bool
	ScrollDetached    bool
	Items             []LauncherResultItem
	OnScroll          func(float32) `boundary:"stable"`
}

type launcherResultRowProps struct {
	HomeDir           string
	Item              LauncherResultItem
	RowWidth          float32
	RowHeight         float32
	GroupRowHeight    float32
	InnerRowWidth     float32
	BaseHeight        float32
	IconSize          float32
	IconGap           float32
	ItemPadding       woxwidget.Insets
	ItemRadius        float32
	TailColor         woxui.Color
	SelectedTailColor woxui.Color
	Theme             woxcomponent.Theme
	DensityScale      float32
	Window            *woxui.Window
	TitleStyle        woxui.TextStyle
	SubtitleStyle     woxui.TextStyle
}

type launcherResultBackgroundProps struct {
	Surface   *woxwidget.ImageSurface
	Indicator woxcomponent.ResultIndicatorStyle
	Width     float32
	Height    float32
	Radius    float32
	Color     woxui.Color
}

func (p launcherResultBackgroundProps) Equal(other launcherResultBackgroundProps) bool {
	return p == other
}

type launcherResultIconProps struct {
	ShowContainer bool
	Foreground    woxui.Color
	Image         *woxui.Image
	Size          float32
	Loading       bool
	Color         woxui.Color
}

func (p launcherResultIconProps) Equal(other launcherResultIconProps) bool {
	return p == other
}

type launcherResultEllipsisMode uint8

const (
	launcherResultEllipsisNone launcherResultEllipsisMode = iota
	launcherResultEllipsisEnd
	launcherResultEllipsisMiddle
)

type launcherResultTextProps struct {
	HomeDir            string
	Value              string
	DisplayValue       string
	Style              woxui.TextStyle
	Color              woxui.Color
	Width              float32
	Ellipsis           launcherResultEllipsisMode
	TooltipID          string
	OnHover            func(bool)                     `boundary:"stable"`
	OnSelect           func()                         `boundary:"stable"`
	OnSecondaryTapDown func()                         `boundary:"stable"`
	OnActivate         func()                         `boundary:"stable"`
	OnDragStart        func()                         `boundary:"stable"`
	OnTooltip          func(bool, string, woxui.Rect) `boundary:"stable"`
}

func (p launcherResultTextProps) Equal(other launcherResultTextProps) bool {
	return p.Value == other.Value && p.DisplayValue == other.DisplayValue && p.HomeDir == other.HomeDir && p.Style == other.Style && p.Color == other.Color &&
		p.Width == other.Width && p.Ellipsis == other.Ellipsis && p.TooltipID == other.TooltipID
}

// launcherResultSingleLineText keeps result titles and subtitles on one line.
// List rows only have a single-line slot, so hard breaks would wrap inside the
// row and look like a broken title instead of a compact label.
func launcherResultSingleLineText(value string) string {
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")
	value = strings.ReplaceAll(value, "\n", " ")
	return strings.Join(strings.Fields(value), " ")
}

type launcherResultTailsProps struct {
	ID                 string
	Items              []LauncherResultTail
	Width              float32
	Height             float32
	Foreground         woxui.Color
	Background         woxui.Color
	Metrics            woxcomponent.ResultTailMetrics
	DensityScale       float32
	OnHover            func(bool)                     `boundary:"stable"`
	OnSelect           func()                         `boundary:"stable"`
	OnSecondaryTapDown func()                         `boundary:"stable"`
	OnActivate         func()                         `boundary:"stable"`
	OnDragStart        func()                         `boundary:"stable"`
	OnTooltip          func(bool, string, woxui.Rect) `boundary:"stable"`
}

func (p launcherResultTailsProps) Equal(other launcherResultTailsProps) bool {
	if p.ID != other.ID || p.Width != other.Width || p.Height != other.Height || p.Foreground != other.Foreground || p.Background != other.Background || p.Metrics != other.Metrics || p.DensityScale != other.DensityScale || len(p.Items) != len(other.Items) {
		return false
	}
	for index := range p.Items {
		if p.Items[index] != other.Items[index] {
			return false
		}
	}
	return true
}

// launcherResultTextBoundary retains one independently updatable result label.
func launcherResultTextBoundary(key woxwidget.Key, label string, props launcherResultTextProps) woxwidget.Widget {
	return woxwidget.Boundary[launcherResultTextProps]{
		Key: key, Label: label, Props: props,
		Build: func(props launcherResultTextProps) woxwidget.Widget {
			if props.Ellipsis == launcherResultEllipsisNone {
				return woxwidget.Text{Value: props.Value, Style: props.Style, Color: props.Color}
			}
			return woxwidget.TextLayoutBuilder{Build: func(size woxui.Size, measurer woxwidget.TextMeasurer) woxwidget.Widget {
				maxWidth := props.Width
				if maxWidth <= 0 || (size.Width >= 0 && size.Width < maxWidth) {
					maxWidth = size.Width
				}
				value := props.Value
				if props.DisplayValue != "" {
					value = props.DisplayValue
				}
				var display string
				var truncated bool
				switch props.Ellipsis {
				case launcherResultEllipsisMiddle:
					// A parent directory or home abbreviation alone does not need a tooltip.
					path := abbreviateResultHome(value, props.HomeDir)
					display, truncated = woxwidget.EllipsizeMiddle(measurer, path, props.Style, maxWidth)
				case launcherResultEllipsisEnd:
					display, truncated = woxwidget.EllipsizeEnd(measurer, value, props.Style, maxWidth)
				}
				text := woxwidget.Text{Value: display, Style: props.Style, Color: props.Color}
				if truncated && props.OnTooltip != nil && props.TooltipID != "" {
					return launcherResultTextHover(props, display, text)
				}
				return text
			}}
		},
	}
}

func launcherResultEllipsizedTextProps(value string, style woxui.TextStyle, color woxui.Color, width float32, ellipsis launcherResultEllipsisMode, tooltipID string, item LauncherResultItem) launcherResultTextProps {
	return launcherResultTextProps{
		Value: value, Style: style, Color: color, Width: width, Ellipsis: ellipsis, TooltipID: tooltipID,
		OnHover: item.OnHover, OnSelect: item.OnSelect, OnSecondaryTapDown: item.OnSecondaryTapDown,
		OnActivate: item.OnActivate, OnDragStart: item.OnDragStart, OnTooltip: item.OnTooltip,
	}
}

// abbreviateResultHome matches a whole directory so /Users/alex never matches /Users/alexander.
func abbreviateResultHome(path, home string) string {
	if home == "" || len(path) < len(home) {
		return path
	}
	prefix, rest := path[:len(home)], path[len(home):]
	if rest != "" && !os.IsPathSeparator(rest[0]) {
		return path
	}
	if prefix == home || (runtime.GOOS == "windows" && strings.EqualFold(filepath.ToSlash(prefix), filepath.ToSlash(home))) {
		return "~" + rest
	}
	return path
}

// launcherResultLooksLikeFilePath reports whether a single-line subtitle looks like a filesystem path.
func launcherResultLooksLikeFilePath(value string) bool {
	if len(value) >= 3 && ((value[0] >= 'a' && value[0] <= 'z') || (value[0] >= 'A' && value[0] <= 'Z')) && value[1] == ':' && (value[2] == '\\' || value[2] == '/') {
		return true
	}
	if strings.HasPrefix(value, `\\`) && len(value) > 2 && strings.ContainsRune(value[2:], '\\') {
		return true
	}
	if (strings.HasPrefix(value, "~/") || strings.HasPrefix(value, `~\`)) && len(value) > 2 {
		return true
	}
	if strings.HasPrefix(value, "/") && len(value) > 1 && strings.ContainsRune(value[1:], '/') {
		return true
	}
	return false
}

// launcherResultTextHover attaches a full-text tooltip to truncated labels while preserving row actions.
func launcherResultTextHover(props launcherResultTextProps, display string, content woxwidget.Widget) woxwidget.Widget {
	return woxwidget.Semantics{
		Key: woxwidget.Key(props.TooltipID), AutomationID: props.TooltipID, Role: woxui.AccessibilityRoleText, Label: display, Description: props.Value,
		Child: woxwidget.Gesture{
			ID: props.TooltipID,
			OnHoverAt: func(inside bool, bounds woxui.Rect) {
				props.OnTooltip(inside, props.Value, bounds)
			},
			OnTap: props.OnSelect,
			OnSecondaryTapDown: func(woxui.Point) {
				if props.OnSecondaryTapDown != nil {
					props.OnSecondaryTapDown()
				}
			},
			OnDragStart: props.OnDragStart,
			OnDoubleTap: func() {
				if props.OnSelect != nil {
					props.OnSelect()
				}
				if props.OnActivate != nil {
					props.OnActivate()
				}
			},
			Child: content,
		},
	}
}

// LauncherSplitContentView places the result list beside a prepared preview.
// Each pane is capped to its allocated width so a loose horizontal flex cannot
// measure both children at the full content width and report a 1:1 overflow.
// Height is not filled: the launcher column is a sequential vertical flex, so
// available height is the window, not the remaining content slot.
func LauncherSplitContentView(resultsWidth float32, results woxwidget.Widget, previewWidth float32, preview woxwidget.Widget) woxwidget.Widget {
	return woxwidget.Flex{Axis: woxwidget.Horizontal, Children: []woxwidget.Widget{
		woxwidget.Constrained{MaxWidth: resultsWidth, FillWidth: true, Child: results},
		woxwidget.Constrained{MaxWidth: previewWidth, FillWidth: true, Child: preview},
	}}
}

// LauncherResultsView builds the virtualized result list.
func LauncherResultsView(props LauncherResultsProps) woxwidget.Widget {
	homeDir := strings.TrimRight(filepath.ToSlash(props.HomeDir), "/")
	baseHeight := scaledLauncherSize(50, props.DensityScale)
	iconSize := scaledLauncherSize(28, props.DensityScale)
	iconGap := scaledLauncherSize(10, props.DensityScale)
	titleStyle := woxui.TextStyle{Size: scaledLauncherSize(woxcomponent.ResultTitleFontSize, props.DensityScale), Weight: woxcomponent.ResultTitleFontWeight}
	subtitleStyle := woxui.TextStyle{Size: scaledLauncherSize(woxcomponent.ResultSubtitleFontSize, props.DensityScale)}
	rowWidth := max(float32(0), props.Width-props.ContainerPadding.Left-props.ContainerPadding.Right)
	innerRowWidth := max(float32(0), rowWidth-props.ItemPadding.Left-props.ItemPadding.Right)
	rows := make([]woxwidget.Widget, 0, len(props.Items))
	for itemOffset, item := range props.Items {
		key := item.ID
		if key == "" {
			key = fmt.Sprintf("index-%d", props.StartIndex+itemOffset)
		}
		item.ID = key
		rowProps := launcherResultRowProps{
			Item: item, HomeDir: homeDir, RowWidth: rowWidth, RowHeight: props.RowHeight, GroupRowHeight: props.GroupRowHeight, InnerRowWidth: innerRowWidth,
			BaseHeight: baseHeight, IconSize: iconSize, IconGap: iconGap, ItemPadding: props.ItemPadding, ItemRadius: props.ItemRadius,
			TailColor: props.TailColor, SelectedTailColor: props.SelectedTailColor, Theme: props.Theme, DensityScale: props.DensityScale,
			Window: props.Window, TitleStyle: titleStyle, SubtitleStyle: subtitleStyle,
		}
		rows = append(rows, launcherResultRow(rowProps))
	}
	visiblePadding := woxwidget.Insets{Left: props.ContainerPadding.Left, Right: props.ContainerPadding.Right}
	if props.StartOffset > 0 {
		visiblePadding.Top += props.StartOffset
	} else {
		visiblePadding.Top += float32(props.StartIndex) * (props.RowHeight + props.RowGap)
	}
	content := woxwidget.Container{
		Width: props.Width, Height: props.ContentHeight, Padding: visiblePadding,
		Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: props.RowGap, Children: rows},
	}
	if props.Inline {
		return WrapLauncherResultsStatus(props.Complete, woxwidget.Semantics{AutomationID: "launcher.results.viewport", Role: woxui.AccessibilityRoleList, Label: "Visible results",
			Child: woxwidget.Container{Width: props.Width, Height: props.Height + props.ContainerPadding.Top + props.ContainerPadding.Bottom,
				Padding: woxwidget.Insets{Top: props.ContainerPadding.Top, Bottom: props.ContainerPadding.Bottom}, Child: content}})
	}
	// Bottom padding reserves layout space while letting rows paint through for footer sampling.
	// The parent must allow the extended paint height; otherwise layout clamps the
	// scroller before the toolbar can sample the rows underneath it.
	return WrapLauncherResultsStatus(props.Complete, woxwidget.Container{
		Width: props.Width, Height: props.Height + props.ContainerPadding.Top + props.ContainerPadding.Bottom + props.UnderlayHeight,
		Padding: woxwidget.Insets{Top: props.ContainerPadding.Top},
		Child: woxwidget.Semantics{
			AutomationID: "launcher.results.viewport", Role: woxui.AccessibilityRoleList, Label: "Visible results",
			Child: woxcomponent.WoxScrollView(woxcomponent.ScrollViewProps{
				Key: "launcher-result-scroll", Content: content, Width: props.Width, Height: props.Height, UnderlayHeight: props.UnderlayHeight + props.ContainerPadding.Bottom, ContentHeight: props.ContentHeight, Offset: props.Offset,
				Theme: props.Theme.Controls, ThumbColor: props.Theme.ResultTitle, OnScroll: props.OnScroll,
			}),
		},
	})
}

// LauncherEmptyState carries the two text roles shared by list and grid queries.
type LauncherEmptyState struct {
	Title, SubTitle string
	Loading         bool
}

// Height returns the message height in logical units at normal density.
func (state LauncherEmptyState) Height() float32 {
	if state.Title == "" {
		return 0
	}
	if state.SubTitle == "" {
		return 44
	}
	return 72
}

// LauncherResultsMessage keeps feedback out of the result selection and action models.
func LauncherResultsMessage(state LauncherEmptyState, complete bool, width, height float32, theme woxcomponent.Theme) woxwidget.Widget {
	s := theme.Controls.Scaled
	var body woxwidget.Widget = woxwidget.Container{Width: width, Height: height}
	if state.Title == "" || height < s(36) || width <= s(32) {
		return WrapLauncherResultsStatus(complete, body)
	}
	text := woxwidget.TextBlock{
		Value: state.Title, Width: width - s(32), Centered: true, MaxLines: 2,
		Style: woxui.TextStyle{Size: s(woxcomponent.ResultSubtitleFontSize)}, LineHeight: s(18), Color: theme.ResultSubtitle,
	}
	var content woxwidget.Widget = text
	if state.Loading {
		content = woxwidget.Flex{
			Axis: woxwidget.Horizontal, MainAxisAlignment: woxwidget.MainAxisCenter, CrossAxisAlignment: woxwidget.CrossAxisCenter,
			Gap: s(8), Children: []woxwidget.Widget{
				woxcomponent.WoxLoadingIndicator(s(16), text.Color),
				woxwidget.Text{Value: text.Value, Style: text.Style, Color: text.Color},
			},
		}
	} else if state.SubTitle != "" && height >= s(42) {
		subtitle := text
		subtitle.Value = state.SubTitle
		if height < s(60) {
			subtitle.MaxLines = 1
		}
		text.Style = woxui.TextStyle{Size: s(woxcomponent.ResultTitleFontSize), Weight: woxcomponent.ResultTitleFontWeight}
		text.LineHeight, text.MaxLines, text.Color = s(20), 1, theme.ResultTitle
		content = woxwidget.Flex{
			Axis: woxwidget.Vertical, CrossAxisAlignment: woxwidget.CrossAxisCenter,
			Gap: s(4), Children: []woxwidget.Widget{text, subtitle},
		}
	}
	body = woxwidget.Align{
		Width: width, Height: height, Horizontal: 0.5, Vertical: 0.5,
		Child: woxwidget.Semantics{
			AutomationID: "launcher.results.message", Role: woxui.AccessibilityRoleText, Label: state.Title, Description: state.SubTitle,
			ReadOnly: true, LiveRegion: woxui.AccessibilityLiveRegionPolite, Child: content,
		},
	}
	return WrapLauncherResultsStatus(complete, body)
}

// WrapLauncherResultsStatus exposes query completion on every result surface, including grid and preview-only chat.
func WrapLauncherResultsStatus(complete bool, child woxwidget.Widget) woxwidget.Widget {
	state := "loading"
	if complete {
		state = "complete"
	}
	return woxwidget.Semantics{
		Key: "launcher-results-key", AutomationID: "launcher.results", Role: woxui.AccessibilityRoleList, Label: "Search results",
		Value: state, ReadOnly: true, Child: child,
	}
}

// hoverEnterOnPointerMove keeps layout refresh from highlighting a still pointer.
// Host re-hit-tests after rebuild; that OnHover(true) must not become a result
// hover. Leave still uses OnHover so the highlight clears when the pointer exits
// or the row is replaced.
func hoverEnterOnPointerMove(onHover func(bool)) (func(woxui.PointerEvent) bool, func(bool)) {
	if onHover == nil {
		return nil, nil
	}
	return func(event woxui.PointerEvent) bool {
			if event.Kind == woxui.PointerMove {
				onHover(true)
			}
			return false
		}, func(inside bool) {
			if !inside {
				onHover(false)
			}
		}
}

// launcherResultRow builds one pure row subtree from fully prepared props.
func launcherResultRow(props launcherResultRowProps) woxwidget.Widget {
	item := props.Item
	// UpdateResult changes row visuals independently; keep their Boundaries outside any enclosing row Boundary.
	background := woxui.Color{}
	title := props.Theme.ResultTitle
	subtitle := props.Theme.ResultSubtitle
	tailColor := props.TailColor
	active := item.ActiveSelection()
	if active {
		background = props.Theme.SelectedBackground
		title = props.Theme.SelectedTitle
		subtitle = props.Theme.SelectedSubtitle
		tailColor = props.SelectedTailColor
	} else if item.Selected || item.Hovered {
		background = props.Theme.ResultHoverColor()
	}
	if item.ThemeTitle != nil {
		title = *item.ThemeTitle
	}
	if item.ThemeSubtitle != nil {
		subtitle = *item.ThemeSubtitle
	}
	if item.ThemeBackground != nil {
		background = *item.ThemeBackground
	}
	titleValue := launcherResultSingleLineText(item.Title)
	if item.Group {
		titleProps := launcherResultTextProps{
			Value: titleValue, Color: props.Theme.ResultSubtitle,
			Style: woxui.TextStyle{Size: scaledLauncherSize(woxcomponent.ResultGroupFontSize, props.DensityScale), Weight: woxui.FontWeightSemibold},
		}
		groupHeight := props.GroupRowHeight
		if groupHeight <= 0 {
			groupHeight = props.RowHeight
		}
		return woxwidget.Container{
			Width: props.RowWidth, Height: groupHeight, Padding: woxwidget.Insets{Left: scaledLauncherSize(8, props.DensityScale)},
			Child: woxwidget.Align{Height: groupHeight, Vertical: 0.5, Child: launcherResultTextBoundary(LauncherResultTitleBoundaryKey(item.ID), "result-title:"+item.ID, titleProps)},
		}
	}
	var thumbnailForeground woxui.Color
	if item.IconShowContainer {
		thumbnailForeground = title
	}
	iconProps := launcherResultIconProps{ShowContainer: item.IconShowContainer, Foreground: thumbnailForeground, Image: item.Icon, Size: props.IconSize, Loading: item.Loading, Color: props.Theme.Cursor}
	icon := woxwidget.Boundary[launcherResultIconProps]{
		Key: LauncherResultIconBoundaryKey(item.ID), Label: "result-icon:" + item.ID, Props: iconProps,
		Build: func(props launcherResultIconProps) woxwidget.Widget {
			if props.Loading {
				return woxcomponent.WoxLoadingIndicator(props.Size, props.Color)
			}
			if props.ShowContainer {
				return woxwidget.PaintScope{Role: "Icon", Child: woxcomponent.WoxImageThumbnail(props.Image, props.Size, props.Foreground)}
			}
			if props.Image == nil {
				return woxwidget.Painter{Width: props.Size, Height: props.Size}
			}
			return woxwidget.Image{PaintRole: "Icon", Source: props.Image, Width: props.Size, Height: props.Size, Fit: woxwidget.ImageFitContain}
		},
	}
	quickSelectWidth := launcherQuickSelectSlotWidth(item.QuickSelectNumber, props.DensityScale)
	previewSize := float32(0)
	// Reserve the slot even before selection and while the icon is loading.
	if item.OnOpenPreview != nil {
		previewSize = scaledLauncherSize(28, props.DensityScale)
	}
	tagGap := scaledLauncherSize(6, props.DensityScale)
	labelWidth := props.InnerRowWidth - props.IconSize - props.IconGap - quickSelectWidth - previewSize
	tailGap := props.IconGap
	if quickSelectWidth+previewSize > 0 {
		// All trailing controls share a single outer gap with the label.
		labelWidth -= props.IconGap
		tailGap = 0
		if previewSize > 0 {
			tailGap = tagGap
		}
	}
	titleTags, tailWidth := launcherResultAccessories(props, tailColor, labelWidth, tagGap, tailGap)
	if tailWidth > 0 {
		labelWidth -= tailWidth + tailGap
	}
	labelWidth = max(float32(0), labelWidth)
	var tail woxwidget.Widget
	if len(item.Tails) > 0 && tailWidth > 0 {
		tailProps := launcherResultTailsProps{
			ID: item.ID, Items: item.Tails, Width: tailWidth, Height: item.TailHeight, Foreground: tailColor, DensityScale: props.DensityScale,
			Background: props.Theme.ResultTailBackground(tailColor, active), Metrics: props.Theme.ResultTailMetrics(props.DensityScale),
			OnHover: item.OnHover, OnSelect: item.OnSelect, OnSecondaryTapDown: item.OnSecondaryTapDown, OnActivate: item.OnActivate, OnDragStart: item.OnDragStart, OnTooltip: item.OnTooltip,
		}
		tail = woxwidget.Boundary[launcherResultTailsProps]{
			Key: LauncherResultTailsBoundaryKey(item.ID), Label: "result-tails:" + item.ID, Props: tailProps,
			Build: func(props launcherResultTailsProps) woxwidget.Widget {
				return launcherResultTailsWithDensity(props, woxwidget.Key("launcher-result-tails-"+props.ID))
			},
		}
	}
	if previewSize > 0 {
		var button woxwidget.Widget = woxwidget.Container{Width: previewSize, Height: previewSize}
		if item.Selected && item.PreviewIcon != nil {
			glyphSize := scaledLauncherSize(20, props.DensityScale)
			button = woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
				ID: "result-preview-" + item.ID, Label: item.PreviewTooltip,
				Width: previewSize, Height: previewSize, Radius: scaledLauncherSize(4, props.DensityScale),
				HoverBackground: props.Theme.ResultHoverColor(), FocusRingColor: props.Theme.Cursor,
				Icon:  woxwidget.Image{Source: item.PreviewIcon, Width: glyphSize, Height: glyphSize, Fit: woxwidget.ImageFitContain},
				OnTap: item.OnOpenPreview, OnHoverAt: func(inside bool, bounds woxui.Rect) {
					if item.OnTooltip != nil {
						item.OnTooltip(inside, item.PreviewTooltip, bounds)
					}
				},
			})
		}
		children := []woxwidget.Widget{button}
		if tail != nil {
			children = append(children, tail)
			tailWidth += tagGap
		}
		tailWidth += previewSize
		tail = woxwidget.Flex{Axis: woxwidget.Horizontal, CrossAxisAlignment: woxwidget.CrossAxisCenter, Gap: tagGap, Children: children}
	}
	labelContentWidth := max(props.BaseHeight, props.InnerRowWidth-props.IconSize-scaledLauncherSize(20, props.DensityScale))
	titleEllipsis := launcherResultEllipsisEnd
	// When the list shows just the parent directory, the title is the only
	// visible place to distinguish file revisions and extensions.
	if name, ok := strings.CutPrefix(item.Subtitle, item.ListSubtitle); item.ListSubtitle != "" && ok && name == item.Title {
		titleEllipsis = launcherResultEllipsisMiddle
	}
	titleProps := launcherResultEllipsizedTextProps(
		titleValue, props.TitleStyle, title, labelWidth, titleEllipsis, fmt.Sprintf("result-title-%s", item.ID), item,
	)
	titleText := launcherResultTextBoundary(LauncherResultTitleBoundaryKey(item.ID), "result-title:"+item.ID, titleProps)
	titleWidget := titleText
	if len(titleTags) > 0 {
		// Cap the title to leftover width so chips stay visible, but shrink-wrap
		// the text so tags sit immediately after it instead of the row's tail edge.
		// Capture titleText, not titleWidget: the later Flex assignment would
		// otherwise make this builder clip itself and overflow the stack.
		labelContentWidth = labelWidth
		titleChildren := []woxwidget.Widget{woxwidget.Flexible{Child: woxwidget.LayoutBuilder{Build: func(size woxui.Size) woxwidget.Widget {
			return woxwidget.Constrained{MaxWidth: max(float32(0), size.Width), Child: titleText}
		}}}}
		titleWidget = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: tagGap, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: append(titleChildren, titleTags...)}
	}
	labelChildren := []woxwidget.Widget{titleWidget}
	subtitleValue := item.Subtitle
	if item.ListSubtitle == "" {
		subtitleValue = launcherResultSingleLineText(subtitleValue)
	}
	labelGap := float32(0)
	if subtitleValue != "" {
		ellipsis := launcherResultEllipsisEnd
		if launcherResultLooksLikeFilePath(subtitleValue) || subtitleValue == props.HomeDir {
			ellipsis = launcherResultEllipsisMiddle
		}
		subtitleProps := launcherResultEllipsizedTextProps(
			subtitleValue, props.SubtitleStyle, subtitle, labelWidth, ellipsis, fmt.Sprintf("result-subtitle-%s", item.ID), item,
		)
		subtitleProps.HomeDir = props.HomeDir
		if item.ListSubtitle != "" {
			subtitleProps.DisplayValue = launcherResultSingleLineText(item.ListSubtitle)
		}
		labelChildren = append(labelChildren, launcherResultTextBoundary(LauncherResultSubtitleBoundaryKey(item.ID), "result-subtitle:"+item.ID, subtitleProps))
		labelGap = scaledLauncherSize(2, props.DensityScale)
	}
	labelContent := woxwidget.Container{Width: labelContentWidth, Height: props.BaseHeight, Child: woxwidget.Align{Width: labelContentWidth, Height: props.BaseHeight, Vertical: 0.5, Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: labelGap, Children: labelChildren}}}
	backgroundProps := launcherResultBackgroundProps{Width: props.RowWidth, Height: props.RowHeight, Radius: props.ItemRadius, Color: background}
	if active {
		// Paint on the background layer so selection never changes content geometry.
		backgroundProps.Indicator = props.Theme.ResultIndicator()
	}
	if item.Selected {
		backgroundProps.Surface = props.Theme.Surfaces.SelectedResult(active)
	}
	var front woxwidget.Widget
	backgroundProps.Surface, front = backgroundProps.Surface.SplitOverlay(props.RowWidth, props.RowHeight, props.ItemRadius)
	backgroundLayer := woxwidget.Boundary[launcherResultBackgroundProps]{
		Key: LauncherResultBackgroundBoundaryKey(item.ID), Label: "result-background:" + item.ID, Props: backgroundProps,
		Build: func(props launcherResultBackgroundProps) woxwidget.Widget {
			return woxcomponent.ResultIndicatorBackground(props.Width, props.Height, props.Radius, props.Color, props.Indicator, props.Surface)
		},
	}
	rowChildren := []woxwidget.Widget{
		woxwidget.Align{Width: props.IconSize, Height: props.BaseHeight, Vertical: 0.5, Child: icon},
		woxwidget.Clip{Width: labelWidth, Height: props.BaseHeight, Child: labelContent},
	}
	// Keep tails and the hold-to-number chip in one trailing cluster so every
	// row shares the same right edge. An extra flex gap here is what pushed
	// numbered rows with tags past the result padding.
	if trailing := launcherResultTrailing(tail, tailWidth, item.QuickSelectNumber, props.BaseHeight, quickSelectWidth, props.DensityScale, tailColor, props.Theme.Background); trailing != nil {
		rowChildren = append(rowChildren, trailing)
	}
	contentLayer := woxwidget.Container{
		Width: props.RowWidth, Height: props.RowHeight, Padding: props.ItemPadding,
		Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: props.IconGap, Children: rowChildren},
	}
	onPointer, onHover := hoverEnterOnPointerMove(item.OnHover)
	layers := []woxwidget.StackChild{{Child: backgroundLayer}, {Child: contentLayer}}
	if front != nil {
		layers = append(layers, woxwidget.StackChild{Child: front})
	}
	resultControl := woxwidget.Gesture{
		ID:         fmt.Sprintf("result-gesture-%s", item.ID),
		CoverHover: true,
		OnPointer:  onPointer,
		OnHover:    onHover,
		OnTap:      item.OnSelect,
		OnSecondaryTapDown: func(woxui.Point) {
			if item.OnSecondaryTapDown != nil {
				item.OnSecondaryTapDown()
			}
		},
		OnDragStart: item.OnDragStart,
		OnDoubleTap: func() {
			if item.OnSelect != nil {
				item.OnSelect()
			}
			if item.OnActivate != nil {
				item.OnActivate()
			}
		},
		Child: woxwidget.Stack{Width: props.RowWidth, Height: props.RowHeight, Children: layers},
	}
	return woxwidget.Semantics{
		Key: woxwidget.Key(fmt.Sprintf("launcher-result-key-%s", item.ID)), AutomationID: "launcher.result." + item.ID, Role: woxui.AccessibilityRoleListItem,
		Label: titleValue, Description: launcherResultSemanticsDescription(subtitleValue, item.TitleTags), Value: item.QuickSelectNumber, Selected: item.Selected, Hovered: item.Hovered,
		Actions: []woxui.AccessibilityAction{woxui.AccessibilityActionActivate},
		OnAction: func(action woxui.AccessibilityAction, _ string) error {
			if action == woxui.AccessibilityActionActivate {
				if item.OnSelect != nil {
					item.OnSelect()
				}
				if item.OnActivate != nil {
					item.OnActivate()
				}
			}
			return nil
		},
		Child: resultControl,
	}
}

// launcherResultAccessories protects the title before fitting whole shortcut
// groups and aliases. Short titles can share their line with more tags while
// the subtitle still gets at least seven em before a tail is admitted.
func launcherResultAccessories(props launcherResultRowProps, color woxui.Color, labelWidth, tagGap, tailGap float32) ([]woxwidget.Widget, float32) {
	minLabel := 7 * props.TitleStyle.Size
	remaining := labelWidth - minLabel
	if len(props.Item.TitleTags) > 0 && props.Window != nil {
		if metrics, err := props.Window.MeasureText(props.Item.Title, props.TitleStyle); err == nil {
			remaining = labelWidth - min(minLabel, metrics.Size.Width)
		}
	}
	var visible []woxwidget.Widget
	for _, tag := range props.Item.TitleTags {
		if remaining <= tagGap || strings.TrimSpace(tag.Text) == "" {
			continue
		}
		chip, width := launcherResultTitleTag(props.Item, tag, color, props.Theme, props.Window, props.DensityScale)
		if width+tagGap <= remaining {
			visible = append(visible, chip)
			remaining -= width + tagGap
		}
	}
	remaining = min(remaining, labelWidth-minLabel) - tailGap
	// Omit a fragment that cannot show more than padding and an ellipsis.
	if remaining < props.Item.TailWidth && remaining < 4*scaledLauncherSize(woxcomponent.TailFontSize, props.DensityScale) {
		return visible, 0
	}
	return visible, min(props.Item.TailWidth, remaining)
}

func launcherResultSemanticsDescription(subtitle string, tags []LauncherResultTitleTag) string {
	parts := make([]string, 0, 1+len(tags))
	if subtitle != "" {
		parts = append(parts, subtitle)
	}
	for _, tag := range tags {
		if text := strings.TrimSpace(tag.Text); text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, " ")
}

// launcherResultTitleTag draws result metadata chips with the shared keycap chrome.
func launcherResultTitleTag(item LauncherResultItem, tag LauncherResultTitleTag, foreground woxui.Color, theme woxcomponent.Theme, window *woxui.Window, densityScale float32) (woxwidget.Widget, float32) {
	labels := tag.Labels
	if len(labels) == 0 {
		labels = []string{tag.Text}
	} else {
		labels = append([]string(nil), labels...)
	}
	// Hotkey keys are already title-cased / uppercased. Keep alias on that
	// same glyph size so "sz" does not sit next to "S" at a smaller x-height.
	if tag.Kind == LauncherResultTitleTagKindAlias {
		for index, label := range labels {
			labels[index] = strings.ToUpper(label)
		}
	}
	content, width := woxcomponent.WoxHotkey(woxcomponent.HotkeyProps{
		Theme: &theme, Selected: item.ActiveSelection(), Labels: labels, Foreground: foreground, PlatformSymbols: tag.Kind == LauncherResultTitleTagKindHotkey,
		FontSize: woxcomponent.ResultTitleTagFontSize, Compact: true, Dense: true, DensityScale: densityScale, Window: window,
	})
	if tooltip := strings.TrimSpace(tag.Tooltip); tooltip != "" && item.OnTooltip != nil {
		content = launcherResultTitleTagHover(item, tag, tooltip, content)
	}
	return content, width
}

// launcherResultTitleTagHover keeps row activation on the title chip because a
// nested hover target would otherwise swallow select, actions, and drag.
func launcherResultTitleTagHover(item LauncherResultItem, tag LauncherResultTitleTag, tooltip string, content woxwidget.Widget) woxwidget.Widget {
	id := fmt.Sprintf("result-title-tag-%s-%s", item.ID, tag.Text)
	if tag.Kind == LauncherResultTitleTagKindSnapshot {
		id = "result-snapshot-" + item.ID
	}
	return woxwidget.Semantics{
		Key: woxwidget.Key(id), AutomationID: id, Role: woxui.AccessibilityRoleText, Label: tag.Text, Description: tooltip,
		Child: woxwidget.Gesture{
			ID: id, OnHoverAt: func(inside bool, bounds woxui.Rect) {
				text := tooltip
				if inside && tag.TooltipAgeFormat != "" && !tag.TooltipSavedAt.IsZero() {
					text = fmt.Sprintf(tag.TooltipAgeFormat, snapshotAgeText(time.Since(tag.TooltipSavedAt)))
				}
				item.OnTooltip(inside, text, bounds)
			}, OnTap: item.OnSelect, OnSecondaryTapDown: func(woxui.Point) {
				if item.OnSecondaryTapDown != nil {
					item.OnSecondaryTapDown()
				}
			}, OnDragStart: item.OnDragStart, OnDoubleTap: func() {
				if item.OnSelect != nil {
					item.OnSelect()
				}
				if item.OnActivate != nil {
					item.OnActivate()
				}
			}, Child: content,
		},
	}
}

// snapshotAgeText uses the largest applicable unit to keep the tooltip short.
func snapshotAgeText(age time.Duration) string {
	const day = 24 * time.Hour
	translations := i18n.GetI18nManager()
	ctx := context.Background()
	switch {
	case age < time.Second:
		return translations.TranslateWox(ctx, "i18n:snapshot_age_now")
	case age < time.Minute:
		return fmt.Sprintf(translations.TranslateWox(ctx, "i18n:snapshot_age_seconds"), age/time.Second)
	case age < time.Hour:
		return fmt.Sprintf(translations.TranslateWox(ctx, "i18n:snapshot_age_minutes"), age/time.Minute)
	case age < day:
		return fmt.Sprintf(translations.TranslateWox(ctx, "i18n:snapshot_age_hours"), age/time.Hour)
	default:
		return fmt.Sprintf(translations.TranslateWox(ctx, "i18n:snapshot_age_days"), age/day)
	}
}

// launcherResultTails renders compact metadata tags and image tails.
func launcherResultTails(tails []LauncherResultTail, width, height float32, foreground woxui.Color, selected bool) woxwidget.Widget {
	theme := woxcomponent.Theme{}
	return launcherResultTailsWithDensity(launcherResultTailsProps{
		Items: tails, Width: width, Height: height, Foreground: foreground, Background: theme.ResultTailBackground(foreground, selected), Metrics: theme.ResultTailMetrics(1), DensityScale: 1,
	}, "")
}

// launcherResultTailsWithDensity scales launcher-only tail geometry without changing fixed theme previews.
func launcherResultTailsWithDensity(props launcherResultTailsProps, scrollKey woxwidget.Key) woxwidget.Widget {
	itemLeftPadding := scaledLauncherSize(10, props.DensityScale)
	if len(props.Items) == 1 {
		// The row already separates the label from a single tail. Give up
		// the extra inset before shortening otherwise readable metadata.
		itemLeftPadding = min(itemLeftPadding, max(float32(0), props.Width-props.Items[0].Width))
	}
	children := make([]woxwidget.Widget, 0, len(props.Items))
	contentWidth := float32(0)
	for index, item := range props.Items {
		var content woxwidget.Widget
		if item.Image != nil {
			content = woxwidget.Image{PaintRole: "TailImage", Source: item.Image, Width: item.Width, Height: item.Height}
			if item.ImageText != "" && item.ImageTextSize > 0 {
				content = woxwidget.Stack{Width: item.Width, Height: item.Height, Children: []woxwidget.StackChild{
					{Child: content},
					{Child: woxwidget.Align{Width: item.Width, Height: item.Height, Horizontal: 0.5, Vertical: 0.5, Child: woxwidget.Text{
						Value: item.ImageText, Style: woxui.TextStyle{Size: item.ImageTextSize}, Color: item.ImageTextColor,
					}}},
				}}
			}
		} else {
			textColor, background := launcherResultTextTailStyle(item.TextCategory, props.Foreground, props.Background)
			if item.TextColor.A != 0 {
				textColor = item.TextColor
				background = textColor
				background.A /= 6
			}
			fontSize := scaledLauncherSize(woxcomponent.TailFontSize, props.DensityScale)
			if item.Width > props.Width-itemLeftPadding || strings.ContainsAny(item.Text, "\r\n") {
				item.Width = min(item.Width, props.Width-itemLeftPadding)
				if strings.TrimSpace(item.Tooltip) == "" {
					item.Tooltip = item.Text
				}
				content = woxwidget.TextLayoutBuilder{Build: func(_ woxui.Size, measurer woxwidget.TextMeasurer) woxwidget.Widget {
					width := item.Width - 2*props.Metrics.PaddingWithin(item.Width)
					display, _ := woxwidget.EllipsizeEnd(measurer, item.Text, woxui.TextStyle{Size: fontSize}, width)
					return props.Metrics.TextTag(display, item.Width, item.Height, fontSize, textColor, background)
				}}
			} else {
				content = props.Metrics.TextTag(item.Text, item.Width, item.Height, fontSize, textColor, background)
			}
		}
		if tooltip := strings.TrimSpace(item.Tooltip); tooltip != "" && props.OnTooltip != nil {
			content = launcherResultTailHover(props, index, tooltip, content)
		}
		itemWidth := itemLeftPadding + item.Width
		children = append(children, woxwidget.Container{
			Width: itemWidth, Height: props.Height,
			Padding: woxwidget.Insets{Left: itemLeftPadding},
			Child:   woxwidget.Align{Width: item.Width, Height: props.Height, Vertical: 0.5, Child: content},
		})
		contentWidth += itemWidth
	}
	content := woxwidget.Container{Width: contentWidth, Height: props.Height, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Children: children}}
	if contentWidth <= props.Width {
		return woxwidget.Align{Width: props.Width, Height: props.Height, Horizontal: 1, Vertical: 0.5, Child: content}
	}
	if scrollKey == "" {
		return woxwidget.Clip{Width: props.Width, Height: props.Height, Child: woxwidget.Align{Width: props.Width, Height: props.Height, Horizontal: 1, Child: content}}
	}
	return woxwidget.ScrollView{
		Key: scrollKey, Width: props.Width, Height: props.Height, ContentWidth: contentWidth, Horizontal: true,
		InitialOffset: contentWidth - props.Width, KeepVisible: &woxwidget.ScrollRange{Start: contentWidth - props.Width, End: contentWidth},
		Child: content,
	}
}

// launcherResultTailHover keeps row activation on the tail because a nested
// hover target wins hit-testing and would otherwise swallow select, actions, and drag.
func launcherResultTailHover(props launcherResultTailsProps, index int, tooltip string, content woxwidget.Widget) woxwidget.Widget {
	id := fmt.Sprintf("result-tail-%s-%d", props.ID, index)
	label := strings.TrimSpace(props.Items[index].Text)
	if label == "" {
		label = strings.TrimSpace(props.Items[index].ImageText)
	}
	return woxwidget.Semantics{
		Key: woxwidget.Key(id), AutomationID: id, Role: woxui.AccessibilityRoleText, Label: label, Description: tooltip,
		Child: woxwidget.Gesture{
			ID: id, OnHoverAt: func(inside bool, bounds woxui.Rect) {
				props.OnTooltip(inside, tooltip, bounds)
			}, OnTap: props.OnSelect, OnSecondaryTapDown: func(woxui.Point) {
				if props.OnSecondaryTapDown != nil {
					props.OnSecondaryTapDown()
				}
			}, OnDragStart: props.OnDragStart, OnDoubleTap: func() {
				if props.OnSelect != nil {
					props.OnSelect()
				}
				if props.OnActivate != nil {
					props.OnActivate()
				}
			}, Child: content,
		},
	}
}

// launcherResultTextTailStyle preserves status colors while keeping ordinary metadata quiet.
func launcherResultTextTailStyle(category string, foreground, background woxui.Color) (woxui.Color, woxui.Color) {
	semantic := woxui.Color{}
	switch category {
	case "danger":
		semantic = woxui.Color{R: 180, G: 35, B: 24, A: 255}
	case "warning":
		semantic = woxui.Color{R: 181, G: 71, B: 8, A: 255}
	case "success":
		semantic = woxui.Color{R: 2, G: 122, B: 72, A: 255}
	}
	if semantic.A != 0 {
		return woxui.Color{R: 255, G: 255, B: 255, A: 255}, semantic
	}
	return foreground, background
}

const (
	launcherQuickSelectSize          = float32(20)
	launcherQuickSelectRadius        = float32(4)
	launcherQuickSelectPaddingLeft   = float32(10)
	launcherQuickSelectPaddingRight  = float32(5)
	launcherQuickSelectBorderOpacity = float32(0.3)
)

func launcherQuickSelectSlotWidth(number string, densityScale float32) float32 {
	if number == "" {
		return 0
	}
	return scaledLauncherSize(launcherQuickSelectPaddingLeft+launcherQuickSelectSize+launcherQuickSelectPaddingRight, densityScale)
}

// launcherResultTrailing pins tags and the hold-to-number chip to the row's right edge.
func launcherResultTrailing(tail woxwidget.Widget, tailWidth float32, number string, height, badgeWidth, densityScale float32, fill, text woxui.Color) woxwidget.Widget {
	var children []woxwidget.Widget
	if tailWidth > 0 && tail != nil {
		children = append(children, woxwidget.Align{Width: tailWidth, Height: height, Vertical: 0.5, Child: tail})
	}
	if badgeWidth > 0 && number != "" {
		children = append(children, woxwidget.Align{
			Width: badgeWidth, Height: height, Vertical: 0.5,
			Child: launcherQuickSelectBadge(number, densityScale, fill, text),
		})
	}
	if len(children) == 0 {
		return nil
	}
	if len(children) == 1 {
		return children[0]
	}
	return woxwidget.Container{
		Width: tailWidth + badgeWidth, Height: height,
		Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Children: children},
	}
}

// launcherQuickSelectText keeps the digit readable. It is normally the window fill,
// so a light chip reads as a hole. Image themes author a fully transparent fill;
// a zero-alpha digit would disappear, so contrast it with the chip instead.
func launcherQuickSelectText(fill, text woxui.Color) woxui.Color {
	if text.A != 0 {
		return text
	}
	if 0.2126*float32(fill.R)+0.7152*float32(fill.G)+0.0722*float32(fill.B) < 128 {
		return woxui.Color{R: 255, G: 255, B: 255, A: 255}
	}
	return woxui.Color{A: 255}
}

// launcherQuickSelectBadge draws the hold-to-number chip with text that uses the
// window background so a light selected tail color cannot wash out the digit.
func launcherQuickSelectBadge(number string, densityScale float32, fill, text woxui.Color) woxwidget.Widget {
	text = launcherQuickSelectText(fill, text)
	size := scaledLauncherSize(launcherQuickSelectSize, densityScale)
	radius := scaledLauncherSize(launcherQuickSelectRadius, densityScale)
	left := scaledLauncherSize(launcherQuickSelectPaddingLeft, densityScale)
	right := scaledLauncherSize(launcherQuickSelectPaddingRight, densityScale)
	border := fill
	border.A = uint8(float32(fill.A)*launcherQuickSelectBorderOpacity + 0.5)
	return woxwidget.Container{
		Width: left + size + right, Height: size, Padding: woxwidget.Insets{Left: left, Right: right},
		Child: woxwidget.Container{
			Width: size, Height: size, Radius: radius, Color: fill, BorderColor: border, BorderWidth: 1,
			Child: woxwidget.Align{Width: size, Height: size, Horizontal: 0.5, Vertical: 0.5, Child: woxwidget.Text{
				Value: number, Style: woxui.TextStyle{Size: scaledLauncherSize(woxcomponent.TailFontSize, densityScale), Weight: woxui.FontWeightSemibold}, Color: text,
			}},
		},
	}
}
