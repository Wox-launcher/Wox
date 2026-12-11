package view

import (
	"fmt"
	"math"
	"slices"

	"wox/common/icons"
	widgetmodel "wox/common/widget"
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/ui/widgetview"
)

const (
	widgetPreviewRow    = "widget-layout-preview"
	widgetEditorSurface = "widget-layout-surface"
)

// The draft exists only for the captured gesture. A provider delivery can repaint
// the preview without overwriting a drag or persisting intermediate widths.
type widgetLayoutEditor struct {
	libraryQuery      string
	selectedLibraryID string
	scope             widget.DragScope
	firstItems        map[string]int
	scroll            *widget.ScrollController
	drag              widget.DragFeedback
	resize            *widgetDividerDraft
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

func (p WidgetManagerProps) dragEntry(id string) (WidgetManagerEntry, bool) {
	for _, list := range [][]WidgetManagerEntry{p.Pinned, p.Available} {
		for _, entry := range list {
			if entry.ID == id || id != "" && entry.InstanceID == id {
				return entry, true
			}
		}
	}
	return WidgetManagerEntry{}, false
}

// dragSurface accepts removals anywhere on the editor outside the preview. Its
// preview and drop hints contain only paint so the underlying targets remain reachable.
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
	stack := widget.Stack{Width: p.Width, Height: p.Height, Children: []widget.StackChild{{Child: WidgetCardDragOverlay(root, s.drag, p.PreviewTheme)}}}
	item, ok := p.dragEntry(s.drag.SourceKey)
	if !ok {
		return stack
	}
	t := p.Theme
	origin, _ := ctx.HostBoundsForKey(widgetEditorSurface)
	at := s.drag.Position
	if at.X < origin.X || at.X > origin.X+origin.Width || at.Y < origin.Y || at.Y > origin.Y+origin.Height {
		return stack
	}
	label, glyph, border := item.Name, icons.ControlAdd, t.Focus
	width, height := min(p.Width, t.Scaled(164)), t.Scaled(component.SettingsControlHeight)
	x, y := at.X-origin.X+t.Scaled(12), at.Y-origin.Y+t.Scaled(12)
	if item.Remove != nil {
		// Show removal only where releasing the pointer will actually remove the card.
		if s.drag.TargetKey != widgetEditorSurface {
			return stack
		}
		label, glyph, border = p.DropRemove, icons.ActionDelete, t.Error
		// Put the removal hint beyond the lifted card so its contents stay visible.
		b := s.drag.PreviewBounds
		y = b.Y + b.Height - origin.Y + t.Scaled(4)
		if y+height > p.Height {
			y = b.Y - origin.Y - height - t.Scaled(4)
		}
	}
	x, y = max(0, min(p.Width-width, x)), max(0, min(p.Height-height, y))
	badge := widgetDragHint(t, width, height, label, glyph, border)
	stack.Children = append(stack.Children, widget.StackChild{Left: x, Top: y, Child: badge})
	return stack
}

// The full-height line gives the measured text and the adjacent icon the same centerline.
func widgetDragHint(t component.ControlTheme, width, height float32, label, glyph string, border ui.Color) widget.Widget {
	return widget.Container{
		Width: width, Height: height, Radius: t.Scaled(8), Color: t.Surface, BorderColor: border, BorderWidth: 1,
		Padding: widget.Insets{Left: t.Scaled(8), Right: t.Scaled(8)},
		Child: widget.Flex{Axis: widget.Horizontal, Gap: t.Scaled(6), CrossAxisAlignment: widget.CrossAxisCenter, Children: []widget.Widget{
			component.IconGlyph(glyph, t.Scaled(14), border),
			widget.Expanded{Child: widget.TextBlock{Value: label, MaxLines: 1, LineHeight: height, AlignmentY: .5,
				Style: ui.TextStyle{Size: t.Scaled(component.SettingsHelpFontSize)}, Color: t.Text}},
		}},
	}
}

// Keep the gap between rows inside the preview so dropping there never removes a card.
func (s *widgetLayoutEditor) previewLayout(ctx widget.StateContext, p WidgetManagerProps, width float32, onDrag func(widget.DragFeedback)) widget.Widget {
	t := p.Theme
	gap := t.Scaled(12)
	row := p.Row
	if s.resize != nil {
		row = s.resize.preview
	}
	grid := WidgetCardGridProps{Width: width, Gap: gap, RowGap: t.Scaled(8), Layout: row, Scope: &s.scope, Drag: s.drag, OnDrag: onDrag,
		Cards: make(map[string]WidgetGridCard, len(p.Pinned)+1), AcceptLibrary: len(p.Pinned) < widgetmodel.MaxCards,
		Place: func(source, target string, after bool) {
			if entry, ok := p.dragEntry(source); ok && entry.Place != nil {
				entry.Place(target, after)
			}
		}, RowBackground: func(width, height float32) widget.Widget {
			theme, radius := p.PreviewTheme, t.Scaled(8)
			return widget.Container{Width: width, Height: height, Radius: radius, Color: theme.Background, Surface: theme.Surfaces.Get("App"),
				Child: widget.Container{Width: width, Height: height, Radius: radius, Color: theme.AppContentBackground}}
		}, Divider: func(index int, height float32) widget.Widget {
			start, end := row.RowBounds(index)
			count := end - start
			if count == widgetmodel.CardsPerRow {
				return widget.Container{Width: gap, Height: height}
			}
			position := 0
			for _, c := range row.Instances[start : index+1] {
				position += c.Width
			}
			unit := max(1, (width-float32(count-1)*gap)/widgetmodel.RowColumns)
			return s.divider(ctx, p, index, position, unit, gap, height)
		}}
	for index, item := range p.Pinned {
		grid.Cards[item.InstanceID] = WidgetGridCard{Height: t.Scaled(WidgetCardHeight(item.Card.Declaration)), Build: func(width, height float32, columns int) widget.Widget {
			return s.previewSlot(ctx, p, item, index == p.Selected, columns, width, height)
		}}
	}
	if s.drag.SourceKey != "" {
		if item, ok := p.dragEntry(s.drag.SourceKey); ok && item.InstanceID == "" {
			grid.Cards[item.ID] = WidgetGridCard{Height: t.Scaled(WidgetCardHeight(item.Card.Declaration))}
		}
	}
	var content widget.Widget
	if len(p.Pinned) > 0 {
		content = WidgetCardGrid(grid)
	} else {
		height := t.Scaled(WidgetCardHeight(widgetmodel.Declaration{}))
		content = widget.Container{Width: width, Height: height, Radius: t.Scaled(8), Color: t.InputBackground, BorderColor: t.Border, BorderWidth: 1,
			Child: widget.Align{Width: width, Height: height, Horizontal: .5, Vertical: .5, Child: widget.Flex{Axis: widget.Vertical, Gap: t.Scaled(6), CrossAxisAlignment: widget.CrossAxisCenter, Children: []widget.Widget{
				component.IconGlyph(icons.ControlAdd, t.Scaled(18), t.TextSecondary), widget.Text{Value: p.Empty, Color: t.TextSecondary, Style: ui.TextStyle{Size: t.Scaled(component.SettingsHelpFontSize)}}}}}}
	}
	// Keep the target in a fixed position during the drag so releasing over it
	// cannot accidentally hit the editor's background removal action.
	if item, ok := p.dragEntry(s.drag.SourceKey); ok && item.NewRow != nil && len(p.Pinned) > 0 && row.RowCount() < widgetmodel.MaxRows {
		start, end := row.RowBounds(max(0, row.Index(item.InstanceID)))
		if item.InstanceID == "" || end-start > 1 || end < len(row.Instances) {
			const key = "widget-drop-new-row"
			border := t.Border
			if s.drag.TargetKey == key {
				border = t.Focus
			}
			h := t.Scaled(component.SettingsControlHeight)
			target := widget.DragRegion{Key: key, Scope: &s.scope, Positions: func(kind string) []widget.DropPosition {
				if kind == string(widgetPinnedSource) || kind == string(widgetLibrarySource) {
					return []widget.DropPosition{widget.DropInside}
				}
				return nil
			}, OnDrop: func(id string, _ widget.DropPosition) {
				if entry, ok := p.dragEntry(id); ok && entry.NewRow != nil {
					entry.NewRow()
				}
			}, Child: widget.Container{Width: width, Height: h, Radius: t.Scaled(8), BorderWidth: 1, BorderColor: border,
				Child: widget.Align{Width: width, Height: h, Horizontal: .5, Vertical: .5, Child: widget.Text{Value: p.NewRow, Color: t.TextSecondary, Style: ui.TextStyle{Size: t.Scaled(component.SettingsHelpFontSize)}}}}}
			content = widget.Flex{Axis: widget.Vertical, Gap: t.Scaled(8), Children: []widget.Widget{content, target}}
		}
	}
	return widget.Semantics{Key: widgetPreviewRow, AutomationID: widgetPreviewRow, Role: ui.AccessibilityRoleGroup, Label: p.Layout,
		Child: widget.DragRegion{Key: widgetPreviewRow, Scope: &s.scope, Child: content, Positions: func(kind string) []widget.DropPosition {
			if kind == string(widgetLibrarySource) && len(p.Pinned) == 0 {
				return []widget.DropPosition{widget.DropInside}
			}
			// An unaccepted preview gap still stops hit testing before the outer removal target.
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
	selector := component.WoxListItem(component.ListItemProps{
		ID: item.ID, Label: item.Name, Theme: t, Width: width, Height: height, Selected: selected,
		BorderWidth: 1, BorderColor: border, Background: &transparent, HoverBackground: &transparent, OnTap: item.Activate,
		OnKey: func(e ui.KeyEvent) bool {
			if !selected || item.Remove == nil || e.Key != ui.KeyBackspace || e.Modifiers != 0 || e.Composing {
				return false
			}
			if e.Down && !e.Repeat {
				item.Remove()
			}
			return true
		},
	})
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
	return widgetScrollPager(card, widget.Stack{Width: width, Height: height, Children: children})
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
	start, end := p.Row.RowBounds(index)
	preceding, following := index-start+1, end-index-1
	canDecrease := position > preceding*widgetmodel.MinWidth
	canIncrease := position < widgetmodel.RowColumns-following*widgetmodel.MinWidth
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
