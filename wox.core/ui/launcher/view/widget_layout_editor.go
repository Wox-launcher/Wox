package view

import (
	"fmt"
	"math"
	"slices"
	"time"

	"wox/common/icons"
	widgetmodel "wox/common/widget"
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/ui/widgetview"
)

type widgetDragSource string

const (
	widgetLibrarySource widgetDragSource = "library"
	widgetPinnedSource  widgetDragSource = "pinned"
	widgetPreviewRow                     = "widget-layout-preview"
	widgetEditorSurface                  = "widget-layout-surface"
)

// The draft exists only for the captured gesture. A provider delivery can repaint
// the preview without overwriting a drag or persisting intermediate widths.
type widgetLayoutEditor struct {
	libraryQuery string
	scope        widget.DragScope
	firstItems   map[string]int
	scroll       *widget.ScrollController
	dragID       string
	pointer      ui.Point
	resize       *widgetDividerDraft
}

type widgetDividerDraft struct {
	index, delta      int
	startX            float32
	original, preview widgetmodel.Layout
}

func (s *widgetLayoutEditor) InitState(widget.StateContext, any) {
	s.scroll = widget.NewScrollController(0)
	s.firstItems = make(map[string]int)
}

// Release page anchors and a captured divider if another edit removes their instances.
func (s *widgetLayoutEditor) DidUpdateWidget(_ widget.StateContext, _, next any) {
	p := next.(WidgetManagerProps)
	for id := range s.firstItems {
		if _, ok := p.dragEntry(id); !ok {
			delete(s.firstItems, id)
		}
	}
	if d := s.resize; d != nil && (p.WindowInactive || !p.Row.SameCardWidths(d.original)) {
		s.resize = nil
	}
}
func (*widgetLayoutEditor) Dispose() {}

// dragSource lets normal clicks and keyboard activation keep their existing targets.
func (s *widgetLayoutEditor) dragSource(ctx widget.StateContext, item WidgetManagerEntry, kind widgetDragSource, child widget.Widget) widget.DragRegion {
	return widget.DragRegion{Key: widget.Key(item.ID + "-drag"), Scope: &s.scope, SourceKey: item.ID, SourceType: string(kind), Child: child,
		OnDragFeedback: func(point ui.Point, active bool) {
			if active {
				s.dragID, s.pointer = item.ID, point
			} else {
				s.dragID = ""
			}
			ctx.Invalidate()
		}}
}

func (p WidgetManagerProps) dragEntry(id string) (WidgetManagerEntry, bool) {
	for _, list := range [][]WidgetManagerEntry{p.Pinned, p.Available} {
		for _, entry := range list {
			if entry.ID == id {
				return entry, true
			}
		}
	}
	return WidgetManagerEntry{}, false
}

// dragSurface accepts removals anywhere on the editor outside the preview. Its
// floating label contains only paint so it never intercepts the underlying drop.
func (s *widgetLayoutEditor) dragSurface(ctx widget.StateContext, p WidgetManagerProps, page widget.Widget) widget.Widget {
	root := widget.DragRegion{Key: widgetEditorSurface, Scope: &s.scope, Child: page, ScrollController: s.scroll, ScrollEdge: p.Theme.Scaled(64), ScrollStep: p.Theme.Scaled(12),
		Positions: func(kind string) []widget.DropPosition {
			if kind == string(widgetPinnedSource) {
				return []widget.DropPosition{widget.DropInside}
			}
			return nil
		}, OnDrop: func(source string, _ widget.DropPosition) {
			if item, ok := p.dragEntry(source); ok && item.Remove != nil {
				item.Remove()
			}
		}}
	stack := widget.Stack{Width: p.Width, Height: p.Height, Children: []widget.StackChild{{Child: root}}}
	item, ok := p.dragEntry(s.dragID)
	if !ok {
		return stack
	}
	t := p.Theme
	origin, _ := ctx.HostBoundsForKey(widgetEditorSurface)
	row, _ := ctx.HostBoundsForKey(widgetPreviewRow)
	at := s.pointer
	if at.X < origin.X || at.X > origin.X+origin.Width || at.Y < origin.Y || at.Y > origin.Y+origin.Height {
		return stack
	}
	label, glyph, border := item.Name, icons.ControlAdd, t.Focus
	if item.Remove != nil {
		glyph = icons.ControlArrowRight
		if at.X < row.X || at.X > row.X+row.Width || at.Y < row.Y || at.Y > row.Y+row.Height {
			label, glyph, border = p.DropRemove, icons.ActionDelete, t.Error
		}
	}
	width, height := min(p.Width, t.Scaled(164)), t.Scaled(component.SettingsControlHeight)
	x := max(0, min(p.Width-width, at.X-origin.X+t.Scaled(12)))
	y := max(0, min(p.Height-height, at.Y-origin.Y+t.Scaled(12)))
	badge := widget.Container{Width: width, Height: height, Radius: t.Scaled(8), Color: t.Surface, BorderColor: border, BorderWidth: 1, Padding: widget.Insets{Left: t.Scaled(8), Right: t.Scaled(8)},
		Child: widget.Flex{Axis: widget.Horizontal, Gap: t.Scaled(6), CrossAxisAlignment: widget.CrossAxisCenter, Children: []widget.Widget{component.IconGlyph(glyph, t.Scaled(14), border),
			widget.Expanded{Child: cardText(label, width, t.Scaled(component.SettingsHelpFontSize), t.Text)}}}}
	stack.Children = append(stack.Children, widget.StackChild{Left: x, Top: y, Child: badge})
	return stack
}

// previewRow lays out the same twelve columns as the launcher. Animation keys
// belong to instances so their positions interpolate across inserts and reorders.
func (s *widgetLayoutEditor) previewRow(ctx widget.StateContext, p WidgetManagerProps, width float32) widget.Widget {
	t, count := p.Theme, len(p.Pinned)
	height, gap := t.Scaled(WidgetCardHeight(widgetmodel.Declaration{})), t.Scaled(12)
	for _, item := range p.Pinned {
		height = max(height, t.Scaled(WidgetCardHeight(item.Card.Declaration)))
	}
	unit := max(1, (width-float32(max(0, count-1))*gap)/widgetmodel.RowColumns)
	stack := widget.Stack{Width: width, Height: height}
	if count > 0 {
		// Paint the same preview theme beneath translucent cards.
		theme := p.PreviewTheme
		radius := t.Scaled(8)
		stack.Children = append(stack.Children, widget.StackChild{Child: widget.Container{
			Width: width, Height: height, Radius: radius, Color: theme.Background, Surface: theme.Surfaces.Get("App"),
			Child: widget.Container{Width: width, Height: height, Radius: radius, Color: theme.AppContentBackground},
		}})
	}
	var handles []widget.StackChild
	var x float32
	row := p.Row
	if s.resize != nil {
		row = s.resize.preview
	}
	position := 0
	for i, item := range p.Pinned {
		columns := row.Instances[i].Width
		position += columns
		slotWidth := float32(columns) * unit
		slot := widget.AnimatedFloat{Key: widget.Key(item.ID + "-x"), Target: x, Duration: 160 * time.Millisecond, Curve: widget.AnimationEaseInOutCubic, Builder: func(left float32) widget.Widget {
			size := widget.AnimatedFloat{Key: widget.Key(item.ID + "-width"), Target: slotWidth, Duration: 135 * time.Millisecond, Curve: widget.AnimationEaseInOutCubic, Builder: func(w float32) widget.Widget {
				return s.previewSlot(ctx, p, item, i == p.Selected, columns, w, height)
			}}
			return widget.Stack{Width: width, Height: height, Children: []widget.StackChild{{Left: left, Child: size}}}
		}}
		stack.Children = append(stack.Children, widget.StackChild{Child: slot})
		x += slotWidth
		if i+1 < count && count < widgetmodel.MaxCards {
			handles = append(handles, widget.StackChild{Left: x, Child: s.divider(ctx, p, i, position, unit, gap, height)})
		}
		x += gap
	}
	stack.Children = append(stack.Children, handles...)
	if count == 0 {
		stack.Children = append(stack.Children, widget.StackChild{Child: widget.Container{Width: width, Height: height, Radius: t.Scaled(8), Color: t.InputBackground, BorderColor: t.Border, BorderWidth: 1,
			Child: widget.Align{Width: width, Height: height, Horizontal: .5, Vertical: .5, Child: widget.Flex{Axis: widget.Vertical, Gap: t.Scaled(6), CrossAxisAlignment: widget.CrossAxisCenter, Children: []widget.Widget{
				component.IconGlyph(icons.ControlAdd, t.Scaled(18), t.TextSecondary), widget.Text{Value: p.Empty, Color: t.TextSecondary, Style: ui.TextStyle{Size: t.Scaled(component.SettingsHelpFontSize)}}}}}}})
	}
	return widget.Semantics{Key: widgetPreviewRow, AutomationID: widgetPreviewRow, Role: ui.AccessibilityRoleGroup, Label: p.Layout,
		Child: widget.DragRegion{Key: widgetPreviewRow, Scope: &s.scope, Indicator: t.Focus, Child: stack, Positions: func(kind string) []widget.DropPosition {
			if kind == string(widgetLibrarySource) && count < widgetmodel.MaxCards {
				return []widget.DropPosition{widget.DropInside}
			}
			return nil
		}, OnDrop: func(id string, _ widget.DropPosition) {
			if item, ok := p.dragEntry(id); ok && item.Place != nil {
				item.Place("", false)
			}
		}}}
}

func (s *widgetLayoutEditor) previewSlot(ctx widget.StateContext, p WidgetManagerProps, item WidgetManagerEntry, selected bool, columns int, width, height float32) widget.Widget {
	t := p.Theme
	card := item.Card
	card.Width, card.Height = width, height
	card.Pages = widgetview.Paginate(card.Declaration.Template, card.Instance.Snapshot, columns, s.firstItems[item.ID])
	// The transparent selector sits above the preview, including plugin charts.
	// Pointer and keyboard interaction here always edits layout.
	transparent := ui.Color{}
	border := transparent
	if selected {
		border = t.Focus
	}
	selector := component.WoxListItem(component.ListItemProps{ID: item.ID, Label: item.Name, Theme: t, Width: width, Height: height, Selected: selected, BorderWidth: 1, BorderColor: border, Background: &transparent, HoverBackground: &transparent, OnTap: item.Activate})
	children := []widget.StackChild{{Child: WidgetCard(card)}, {Child: selector}}
	if card.Pages.Count() > 1 {
		// Keep page buttons above the layout selector; previewing another page only changes this editor.
		card.OnPage = func(index int) {
			pages := card.Pages
			pages.Select(index)
			s.firstItems[item.ID], _ = pages.Range()
			ctx.Invalidate()
		}
		card.OnScrollPage = func(step int) {
			pages := widgetview.Paginate(card.Declaration.Template, card.Instance.Snapshot, columns, s.firstItems[item.ID])
			card.OnPage(pages.Index + step)
		}
		dotWidth := card.Theme.Scaled(widgetCardPagerWidth)
		children = append(children, widget.StackChild{AnchorRight: true, Child: widget.Align{Width: dotWidth, Height: height, Vertical: .5, Child: widgetPageDots(card, dotWidth)}})
	}
	if s.resize != nil && columns != item.Card.Instance.Width {
		label := fmt.Sprintf("%.0f%%", float64(columns)*100/widgetmodel.RowColumns)
		children = append(children, widget.StackChild{AnchorRight: true, AnchorBottom: true, Right: t.Scaled(6), Bottom: t.Scaled(6),
			Child: widget.Container{Padding: widget.Insets{Left: t.Scaled(6), Right: t.Scaled(6), Top: t.Scaled(2), Bottom: t.Scaled(2)}, Radius: t.Scaled(4), Color: t.SelectionBackground, Child: widget.Text{Value: label, Color: t.SelectionText, Style: ui.TextStyle{Size: t.Scaled(component.SettingsHelpFontSize)}}}})
	}
	opacity := float32(1)
	if s.dragID == item.ID {
		opacity = .55
	}
	source := s.dragSource(ctx, item, widgetPinnedSource, widget.AnimatedFloat{Key: widget.Key(item.ID + "-opacity"), Target: opacity, Initial: new(float32), Duration: 150 * time.Millisecond,
		Builder: func(v float32) widget.Widget {
			return widget.Opacity{Value: v, Child: widgetScrollPager(card, widget.Stack{Width: width, Height: height, Children: children})}
		}})
	source.Horizontal, source.Indicator = true, t.Focus
	source.Positions = func(kind string) []widget.DropPosition {
		if kind == string(widgetPinnedSource) || kind == string(widgetLibrarySource) && len(p.Pinned) < widgetmodel.MaxCards {
			return []widget.DropPosition{widget.DropBefore, widget.DropAfter}
		}
		return nil
	}
	source.OnDrop = func(id string, pos widget.DropPosition) {
		if entry, ok := p.dragEntry(id); ok && entry.Place != nil {
			entry.Place(item.InstanceID, pos == widget.DropAfter)
		}
	}
	return source
}

// divider converts the captured pointer to window-local logical units as the handle
// moves. Only release commits a snapped width; Escape, blur and pointer exit discard it.
func (s *widgetLayoutEditor) divider(ctx widget.StateContext, p WidgetManagerProps, index, position int, unit, width, height float32) widget.Widget {
	t := p.Theme
	left, right := p.Pinned[index], p.Pinned[index+1]
	id := "widget-divider-" + left.InstanceID
	cancel := func() {
		if s.resize != nil && s.resize.index == index {
			s.resize = nil
			ctx.Invalidate()
		}
	}
	drag := func(e ui.PointerEvent) bool {
		b, ok := ctx.HostBoundsForKey(widget.Key(id))
		if !ok {
			return false
		}
		x := b.X + e.Position.X
		if e.Kind == ui.PointerDown && e.Button == ui.PointerButtonPrimary {
			preview := p.Row
			preview.Instances = slices.Clone(preview.Instances)
			s.resize = &widgetDividerDraft{index: index, startX: x, original: p.Row, preview: preview}
			ctx.Invalidate()
			return true
		}
		d := s.resize
		if d == nil || d.index != index {
			// Consume the release of a capture cancelled by Escape or focus loss.
			return e.Kind == ui.PointerUp && e.Button == ui.PointerButtonPrimary
		}
		switch e.Kind {
		case ui.PointerMove, ui.PointerUp:
			delta := int(math.Round(float64((x - d.startX) / unit)))
			if delta != d.delta {
				// Recompute from the press so reversing a drag restores the original distribution.
				copy(d.preview.Instances, d.original.Instances)
				d.preview.MoveDivider(index, delta)
				d.delta = delta
			}
			if e.Kind == ui.PointerUp {
				s.resize = nil
				if !d.preview.SameCardWidths(d.original) {
					p.OnResize(index, delta)
				}
			}
			ctx.Invalidate()
			return true
		case ui.PointerLeave:
			cancel()
		}
		return false
	}
	color := t.TextSecondary
	if s.resize != nil && s.resize.index == index {
		color = t.Focus
	}
	key := widget.Key(id)
	grip := widget.Gesture{ID: id, Cursor: ui.PointerCursorResizeHorizontal, OnPointer: drag, Child: widget.Align{Width: width, Height: height, Horizontal: .5, Vertical: .5,
		Child: widget.Container{Width: t.Scaled(4), Height: t.Scaled(28), Radius: t.Scaled(2), Color: color}}}
	canDecrease := position > (index+1)*widgetmodel.MinWidth
	canIncrease := position < widgetmodel.RowColumns-(len(p.Pinned)-1-index)*widgetmodel.MinWidth
	step := func(delta int) {
		if (delta < 0 && canDecrease) || (delta > 0 && canIncrease) {
			p.OnResize(index, delta)
		}
	}
	var actions []ui.AccessibilityAction
	if canDecrease {
		actions = append(actions, ui.AccessibilityActionDecrement)
	}
	if canIncrease {
		actions = append(actions, ui.AccessibilityActionIncrement)
	}
	return widget.Semantics{Key: key, AutomationID: id, Role: ui.AccessibilityRoleSlider, Label: p.WidthLabel + " · " + left.Name + " / " + right.Name, Value: fmt.Sprintf("%.0f%%", float64(position)*100/widgetmodel.RowColumns),
		Actions: actions, OnAction: func(action ui.AccessibilityAction, _ string) error {
			switch action {
			case ui.AccessibilityActionIncrement:
				step(1)
			case ui.AccessibilityActionDecrement:
				step(-1)
			}
			return nil
		}, Child: widget.Focusable{Key: key, FocusRingColor: t.Focus, OnFocusChange: func(focused bool) {
			if !focused {
				cancel()
			}
		}, OnKey: func(e ui.KeyEvent) bool {
			if !e.Down {
				return false
			}
			switch e.Key {
			case ui.KeyEscape:
				if s.resize != nil {
					cancel()
					return true
				}
			case ui.KeyArrowLeft:
				step(-1)
				return true
			case ui.KeyArrowRight:
				step(1)
				return true
			}
			return false
		}, Child: grip}}
}
