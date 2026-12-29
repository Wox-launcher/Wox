package launcher

import (
	"strconv"
	"time"
	"wox/common"
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// Each event can change the bounds of the launcher and the selected row.
// Keep one motion instance across all scratch paints in this request.
type previewFrame struct {
	at                    int
	demo                  component.LauncherDemoProps
	selected, composition string
}

// Resolve synthetic input before allocating the final bitmap. Only the last
// frame is submitted. Earlier frames initialize timers, masks and interrupts.
func previewFrames(p uiPalette, o common.ThemePreviewOptions) []previewFrame {
	home := o.State.Homepage()
	if len(o.Events) > 0 && o.Events[0].Action == common.PreviewShow {
		o.State = home
	}
	query, composition, index := "", "", 0
	if o.State != home {
		query = "paper"
	}
	frames := make([]previewFrame, 0, len(o.Events)+1)
	appendFrame := func(at int) {
		scene := o
		if query == "" && composition == "" {
			scene.State = home
		}
		d := previewDemo(p, scene)
		// Opening a panel must not convert an empty homepage to a search.
		if o.State == common.PreviewActions {
			d.ActionProgress = 1
		}
		if o.State == common.PreviewPane {
			d.ResultWidth = d.Width * .52
			d.BuildPreview = component.LauncherDemoPreviewPane
		}
		f := previewFrame{at: at, demo: d}
		if len(d.Results) > 0 {
			f.demo.Query = query + composition
			f.composition = composition
			f.selected = strconv.Itoa(index)
			if f.demo.Query == "" {
				f.selected = "home/" + f.selected
			}
			for i := range f.demo.Results {
				f.demo.Results[i].Selected = i == index
				// The synthetic glyph stands in for a real icon on both fills.
				if i == index {
					f.demo.Results[i].GlyphColor = d.Theme.SelectedTitle
				}
			}
		}
		frames = append(frames, f)
	}
	appendFrame(0)
	for _, e := range o.Events {
		if e.At > o.TimeMs {
			break
		}
		switch e.Action {
		case common.PreviewShow:
			continue
		case common.PreviewQuery, common.PreviewCompose, common.PreviewClear:
			o.State, query, composition, index = home, "", "", 0
			if e.Text != "" {
				o.State = common.PreviewSearching
				if e.Action == common.PreviewCompose {
					composition = e.Text
				} else {
					query = e.Text
				}
			}
		case common.PreviewSelect:
			index = *e.Index
		case common.PreviewOpenActions:
			o.State = common.PreviewActions
		case common.PreviewOpenPane:
			o.State = common.PreviewPane
		case common.PreviewCloseActions, common.PreviewClosePane:
			o.State = common.PreviewSearching
		}
		appendFrame(e.At)
	}
	return frames
}

// Use each frame's logical bounds, including insets, even if the final
// physical bitmap is smaller (for example after clearing a query).
func (f previewFrame) scene(m *themeMotion, host *ui.Window) (widget.Widget, ui.Rect) {
	d := f.demo
	d.Window = host
	if m != nil {
		d.Theme.Surfaces = m.surfaces
	}
	body := component.LauncherDemoWindow(d)
	r := ui.Rect{Width: body.Width, Height: body.Height}
	if m == nil || m.outer == nil {
		return body, r
	}
	i := m.outer.Insets
	r.Width += float32(i.Left + i.Right)
	r.Height += float32(i.Top + i.Bottom)
	return m.outerPreview(body, body.Width, r.Width, r.Height), r
}

// Seek interval clocks before an event can reset them. Sample once just
// before each transition to commit the outgoing pose, including paused layers.
func (f previewFrame) advance(m *themeMotion, now time.Time) {
	for _, l := range m.layers {
		if l.active {
			l.seekPreviewIntervals(now)
			l.next = time.Time{}
			l.triggerNext = time.Time{}
		}
	}
	d := f.demo
	m.sampleTime = now
	m.home = demoHomeContent(d)
	m.advanceSequence(now, f.selected, d.Query != "", d.ActionProgress > 0, d.BuildPreview != nil)
	text := d.Query
	if f.composition != "" {
		text = ""
	}
	m.update(now, text, f.composition, f.selected, d.Theme.Controls, false)
}

func previewGridHeight(rows int) float32 {
	return float32(rows*84 - 6)
}

// A synthetic homepage exercises card occlusion without querying installed widgets.
func previewCards(t component.Theme, width float32, rows int) widget.Widget {
	cols := 4
	if width < 560 {
		cols = 2
	}
	w := (width - float32(cols-1)*6) / float32(cols)
	grid := widget.Stack{Width: width, Height: previewGridHeight(rows)}
	for i := 0; i < rows*cols; i++ {
		card := widget.Container{Width: w, Height: 78, Radius: 8, Color: t.WidgetBackground, BorderWidth: 1, BorderColor: t.WidgetBorder,
			Padding: widget.UniformInsets(10), Child: widget.Text{Value: "Sample " + strconv.Itoa(i+1), Style: ui.TextStyle{Size: 14}, Color: t.ResultTitle}}
		grid.Children = append(grid.Children, widget.StackChild{Left: float32(i%cols) * (w + 6), Top: float32(i/cols) * 84, Child: card})
	}
	return grid
}
