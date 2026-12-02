package woxview

import (
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// WindowTitleBarProps describes the title and two optional fixed-width action slots.
type WindowTitleBarProps struct {
	Styled
	Title string `json:"title,omitempty"`
}

// WindowCaption is supplied only by a host that owns native window controls.
type WindowCaption struct {
	LeadingInset, TrailingInset float32
	AlignLeading                bool
	OnDrag, OnZoom              func()
	Controls                    widget.Widget
}

// TitleBar returns the header at the top edge where native captions can be hosted.
func (t *Tree) TitleBar() *Node {
	if t == nil || t.Root == nil {
		return nil
	}
	root := t.Root
	// A full-bleed base layer can host native captions while sibling layers display modals.
	if root.Type == NodeStack && len(root.Children) > 0 {
		base := root.Children[0]
		style := styleOf(base)
		for _, edge := range []*Size{style.Left, style.Top, style.Right, style.Bottom} {
			if edge == nil || *edge != (Size{}) {
				return nil
			}
		}
		root = base
	}
	if root.Type == NodeWindowTitleBar {
		return root
	}
	if root.Type == NodeColumn && len(root.Children) > 0 && root.Children[0].Type == NodeWindowTitleBar {
		return root.Children[0]
	}
	return nil
}

// buildWindowTitleBar keeps the title centered between symmetric clearances on macOS.
// Caption geometry uses window logical units, independently of the editor's font scale.
func buildWindowTitleBar(b *builder, node *Node, id string) widget.Widget {
	p := node.Props.(*WindowTitleBarProps)
	theme := b.theme()
	caption := WindowCaption{}
	if b.props.Caption != nil && node == b.view.tree.TitleBar() {
		caption = *b.props.Caption
	}
	const h = component.TitleBarHeight
	return widget.LayoutBuilder{Build: func(available ui.Size) widget.Widget {
		width := available.Width
		left, right := caption.LeadingInset+6, caption.TrailingInset+6
		layers := []widget.StackChild{{Child: widget.Gesture{ID: id + "/drag", OnDragStart: caption.OnDrag, OnDoubleTap: caption.OnZoom, Child: widget.Container{Width: width, Height: h}}}}
		for i, slot := range node.Children {
			w := styleOf(slot).Width.resolve(theme)
			if w == 0 {
				continue
			}
			child := widget.Align{Width: w, Height: h, Vertical: .5, Child: b.node(slot, nodeID(id, slot, i))}
			if i == 0 {
				layers = append(layers, widget.StackChild{Left: left, Child: child})
				left += w
			} else {
				layers = append(layers, widget.StackChild{Right: right, AnchorRight: true, Child: child})
				right += w
			}
		}
		alignment := float32(0)
		if !caption.AlignLeading {
			left = max(left, right)
			right = left
			alignment = .5
		}
		if width > left+right+12 {
			title := b.translate(p.Title)
			layers = append(layers, widget.StackChild{Left: left + 6, Right: right + 6, StretchWidth: true, Child: widget.Align{Height: h, Horizontal: alignment, Vertical: .5, Child: widget.TextBlock{
				Value: title, MaxLines: 1, ShrinkWrap: true, Style: ui.TextStyle{Size: theme.Scaled(component.SidebarTitleFontSize), Weight: ui.FontWeightSemibold}, Color: theme.Text,
			}}})
		}
		if caption.Controls != nil {
			layers = append(layers, widget.StackChild{Child: caption.Controls})
		}
		return widget.Stack{Width: width, Height: h, Children: layers}
	}}
}
