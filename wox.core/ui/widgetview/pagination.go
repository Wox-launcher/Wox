package widgetview

import "wox/common/widget"

// Pages describes a card's local viewport over one provider snapshot.
type Pages struct {
	Index int
	Size  int
	items int
}

// Paginate anchors the old page's first item when a layout changes width.
// Width is the card's share of the twelve-unit row, independent of display DPI.
func Paginate(kind widget.Template, s *widget.Snapshot, width, firstItem int) Pages {
	p := Pages{Size: 1}
	if s == nil {
		return p
	}
	switch kind {
	case widget.Stats, widget.Gauges:
		p.items = len(s.Stats)
		if kind == widget.Gauges {
			p.items = len(s.Gauges)
		}
		switch {
		case width >= 12:
			p.Size = 4
		case width >= 8:
			p.Size = 3
		case width >= 6 || (kind == widget.Stats && width >= 5):
			// Stats share any rings at the end of the row. Gauges need room for a dial or ring per reading.
			p.Size = 2
		}
	case widget.Charts, widget.List:
		p.Size = min(4, max(1, width/3))
		if kind == widget.Charts {
			if len(s.ChartPages) > 0 {
				p.Size, p.items = 1, len(s.ChartPages)
			} else {
				p.items = len(s.ChartItems())
			}
		} else {
			p.items = len(s.Items)
			if s.ListLayout != widget.ListTiles {
				p.Size = 3 * min(3, p.Size)
			}
		}
	}
	p.items = min(p.items, widget.MaxPageItems, 4*p.Size)
	p.Select(firstItem / p.Size)
	return p
}

func (p Pages) Count() int {
	return max(1, (p.items+p.Size-1)/max(1, p.Size))
}

func (p *Pages) Select(index int) { p.Index = min(max(0, index), p.Count()-1) }

func (p Pages) Range() (int, int) {
	first := p.Index * p.Size
	return first, min(p.items, first+p.Size)
}
