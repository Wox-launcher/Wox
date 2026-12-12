package woxview

import (
	"errors"
	"slices"

	"wox/ui/widget"
)

type DropPosition widget.DropPosition

func (DropPosition) enumValues() []string {
	return []string{string(widget.DropBefore), string(widget.DropInside), string(widget.DropAfter)}
}

type DropRule struct {
	Type      string         `json:"type"`
	Positions []DropPosition `json:"positions,omitempty"`
}
type DropTarget struct {
	Accept        []DropRule `json:"accept"`
	Horizontal    bool       `json:"horizontal,omitempty"`
	OnHoverInside *Handler   `json:"onHoverInside,omitempty"`
	OnDrop        *Handler   `json:"onDrop"`
}

// validateDrag rejects ambiguous type rules and requires stable source identity.
func validateDrag(key string, p CommonProps) error {
	if p.DragType != "" && (key == "" || len(p.DragType) > 128) {
		return errors.New("dragType requires a key and at most 128 bytes")
	}
	d := p.DropTarget
	if d == nil {
		return nil
	}
	if len(d.Accept) == 0 || len(d.Accept) > 128 || d.OnDrop == nil {
		return errors.New("dropTarget requires accept rules and onDrop")
	}
	seen := map[string]bool{}
	for _, r := range d.Accept {
		if r.Type == "" || len(r.Type) > 128 || seen[r.Type] {
			return errors.New("invalid or duplicate drop type")
		}
		seen[r.Type] = true
		for i, pos := range r.Positions {
			if !slices.Contains(pos.enumValues(), string(pos)) || slices.Contains(r.Positions[:i], pos) {
				return errors.New("invalid or duplicate drop position")
			}
		}
	}
	return nil
}

func (b *builder) dragRegion(n *Node, p CommonProps, child widget.Widget) widget.Widget {
	w := widget.DragRegion{Key: b.nodeOwner.stateKey + "/drag-drop", Scope: &b.view.dragScope, SourceKey: n.Key, SourceType: p.DragType, Indicator: b.theme().Focus, Child: child}
	if d := p.DropTarget; d != nil {
		w.Horizontal = d.Horizontal
		rules := make(map[string][]widget.DropPosition, len(d.Accept))
		for _, r := range d.Accept {
			positions := []widget.DropPosition{widget.DropInside}
			if len(r.Positions) > 0 {
				positions = nil
				for _, v := range r.Positions {
					positions = append(positions, widget.DropPosition(v))
				}
			}
			rules[r.Type] = positions
		}
		w.Positions = func(kind string) []widget.DropPosition { return rules[kind] }
		if hover := b.emit(d.OnHoverInside); hover != nil {
			w.OnHoverInside = func(source string) { hover(source) }
		}
		emit := b.emitAction(d.OnDrop)
		w.OnDrop = func(key string, pos widget.DropPosition) {
			if emit != nil {
				emit(key, pos)
			}
		}
	}
	return w
}
