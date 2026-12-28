package view

import (
	"fmt"

	c "wox/ui/launcher/component"
	ui "wox/ui/runtime"
	w "wox/ui/widget"
)

const HotkeySuggestionMenuKey w.Key = "query-hotkey-suggestions"

type HotkeySuggestion struct {
	Label, Query string
	More         bool
	Keys         []string
	Icon         *ui.Image
}

type HotkeySuggestionProps struct {
	Anchor          ui.Rect
	Width, Height   float32
	Theme           c.ControlTheme
	Window          *ui.Window
	Selected, Count int
	Item            func(int) HotkeySuggestion
	OnChoose        func(int)
	OnHover         func(int)
}

// HotkeySuggestions stays outside the scrolling editor. No modal backdrop
// intercepts caret placement, the variable button or a click on another field.
func HotkeySuggestions(p HotkeySuggestionProps) w.Widget {
	const inset, margin, gap = 6, 12, 4
	width := min(p.Anchor.Width, p.Width-2*margin)
	rowHeight := p.Theme.Scaled(36)
	above, below := p.Anchor.Y, p.Height-p.Anchor.Y-p.Anchor.Height
	space := max(above, below) - margin - gap - 2*inset
	if space < rowHeight || width < 100 || p.Count == 0 {
		return nil
	}
	viewport := min(float32(p.Count), 6, float32(int(space/rowHeight))) * rowHeight
	var keep *w.ScrollRange
	if p.Selected >= 0 {
		keep = &w.ScrollRange{Start: float32(p.Selected) * rowHeight, End: float32(p.Selected+1) * rowHeight}
	}
	inner := width - 2*inset
	list := w.LazyList{Width: inner, ItemCount: p.Count, ItemExtent: rowHeight, ItemBuilder: func(index int) w.Widget {
		return hotkeySuggestionRow(p, index, inner, rowHeight)
	}}
	scroll := c.WoxScrollView(c.ScrollViewProps{Key: "query-hotkey-suggestion-scroll", Theme: p.Theme, Width: inner, Height: viewport,
		ContentHeight: float32(p.Count) * rowHeight, Content: list, KeepVisible: keep, ThumbColor: p.Theme.Text})
	menu := w.Semantics{Key: HotkeySuggestionMenuKey, AutomationID: string(HotkeySuggestionMenuKey), Role: ui.AccessibilityRoleMenu,
		Child: w.Container{Width: width, Height: viewport + 2*inset, Radius: 6, Floating: true, Color: p.Theme.Surface, BorderColor: p.Theme.Border, BorderWidth: 1,
			Padding: w.UniformInsets(inset), Child: scroll}}
	return w.AnchoredOverlay{Anchor: p.Anchor, Gap: gap, Margin: margin, Child: menu}
}

// Keep the query visible even when a long localized name needs truncation.
func hotkeySuggestionRow(p HotkeySuggestionProps, index int, width, height float32) w.Widget {
	item := p.Item(index)
	id := fmt.Sprintf("query-hotkey-suggestion-%d", index)
	selected := p.Selected == index
	fg, bg, secondary := p.Theme.Text, ui.Color{}, p.Theme.TextSecondary
	if selected {
		fg, bg, secondary = p.Theme.SelectionText, p.Theme.SelectionBackground, p.Theme.SelectionText
	}
	var children []w.Widget
	if !item.More {
		children = append(children, w.Image{Source: item.Icon, Width: 20, Height: 20})
	}
	children = append(children, w.Expanded{Child: w.TextBlock{Value: item.Label, Style: ui.TextStyle{Size: p.Theme.Scaled(13)}, Color: fg, MaxLines: 1, HardEllipsis: true}})
	if item.More {
		children = append(children, c.KeyboardArrowRightGlyph(16, secondary))
	} else {
		if len(item.Keys) > 0 {
			keys, size := c.WoxSettingsHotkey(item.Keys, p.Theme, p.Window)
			if size < width*.36 {
				children = append(children, keys)
			}
		}
		children = append(children, w.TextBlock{Value: item.Query, Width: width * .32, ShrinkWrap: true, Style: ui.TextStyle{Size: p.Theme.Scaled(12)}, Color: secondary, MaxLines: 1, HardEllipsis: true})
	}
	row := w.Flex{Axis: w.Horizontal, Gap: 8, CrossAxisAlignment: w.CrossAxisCenter, Children: children}
	content := w.Container{Width: width, Height: height, Radius: 4, Color: bg, Padding: w.Insets{Left: 10, Right: 12},
		Child: w.Align{Height: height, Vertical: .5, Child: row}}
	choose := func() { p.OnChoose(index) }
	return w.Semantics{AutomationID: id, Role: ui.AccessibilityRoleMenuItem, Label: item.Label, Description: item.Query, Selected: selected,
		Actions: []ui.AccessibilityAction{ui.AccessibilityActionActivate}, OnAction: func(action ui.AccessibilityAction, _ string) error {
			if action != ui.AccessibilityActionActivate {
				return fmt.Errorf("unsupported suggestion action %q", action)
			}
			choose()
			return nil
		}, Child: w.Gesture{ID: id, Cursor: ui.PointerCursorHand, OnTap: choose, OnPointer: func(event ui.PointerEvent) bool {
			if event.Kind == ui.PointerMove && p.OnHover != nil {
				p.OnHover(index)
			}
			return false
		}, Child: content}}
}
