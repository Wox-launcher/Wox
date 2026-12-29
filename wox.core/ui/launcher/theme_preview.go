package launcher

import (
	"bytes"
	"context"
	"hash/fnv"
	"image/png"
	"math"
	"math/rand/v2"
	"time"
	"wox/common"
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/util"
	"wox/util/osvariant"
)

// RenderThemePreview owns a private scene, clock, caches and synthetic content.
// No launcher, plugin query, installation, watcher, or sync transaction is involved.
func RenderThemePreview(ctx context.Context, t common.Theme, o common.ThemePreviewOptions) (common.ThemePreviewResult, error) {
	out := common.ThemePreviewResult{Diagnostics: []common.PreviewDiagnostic{}}
	if err := o.Validate(); err != nil {
		return out, err
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	t, err := t.ResolveForTarget(util.GetCurrentPlatform(), osvariant.GetCurrentPlatformVariant(), ui.ThemeCapabilities()...)
	if err != nil {
		return out, err
	}
	var set *component.ThemeSurfaceSet
	if t.V3 != nil && t.V3.Motion != nil && len(t.V3.Motion.Clips) > 0 {
		set = loadMotionSurfaces(t)
	} else {
		set = component.LoadThemeSurfaces(t.Surfaces, t.AssetFiles)
	}
	palette := paletteForTheme(themeWithSurfaces(t, set))
	frames := previewFrames(palette, o)
	final := frames[len(frames)-1]
	out.Replay = len(o.Events) > 0
	var m *themeMotion
	if set.UsesWoxView() {
		m = newThemeMotion(set, true, o.ReducedMotion, nil)
		defer m.stop()
		m.random = rand.New(rand.NewPCG(o.Seed, 1))
		for i, l := range m.layers {
			// Seeking one layer must not shift the random choices of another.
			if len(l.intervals) > 0 {
				l.intervalRandom = rand.New(rand.NewPCG(o.Seed, uint64(i)*2+2))
			}
			if l.shared == nil && l.def.Playback != nil {
				l.playback.random = rand.New(rand.NewPCG(o.Seed, uint64(i)*2+3))
			}
		}
		// Seeding by group keeps routes independent of layer order.
		for name, group := range m.groups {
			h := fnv.New64a()
			h.Write([]byte(name))
			group.route.random = rand.New(rand.NewPCG(o.Seed, h.Sum64()))
		}
		m.outerFilter = palette.effects.DemoFilter("App")
	}
	_, bounds := final.scene(m, nil)
	out.Width, out.Height = int(math.Ceil(float64(bounds.Width*o.Scale))), int(math.Ceil(float64(bounds.Height*o.Scale)))
	img, err := ui.RenderOffscreen(out.Width, out.Height, o.Scale, func(host *ui.Window, list *ui.DisplayList) {
		if m != nil {
			start := time.Unix(1, 0)
			m.sampleTime = start
			m.advanceSequence(start, "", false, false, false)
			m.update(start, "", "", "", final.demo.Theme.Controls, false)
			paint := func(f previewFrame, now time.Time) {
				f.advance(m, now)
				root, r := f.scene(m, host)
				scratch := ui.DisplayList{RasterScale: o.Scale}
				widget.PaintStateless(host, root, &scratch, r)
			}
			for i, f := range frames {
				if ctx.Err() != nil {
					return
				}
				at := start.Add(time.Duration(f.at) * time.Millisecond)
				if i > 0 && f.at > frames[i-1].at {
					paint(frames[i-1], at)
				}
				paint(f, at)
			}
			final.advance(m, start.Add(time.Duration(o.TimeMs)*time.Millisecond))
			m.inspection = &out
		}
		root, r := final.scene(m, host)
		widget.PaintStateless(host, root, list, r)
	})
	if err != nil {
		return out, err
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	if set != nil && set.Budget != nil {
		out.ImageBytes = set.Budget.Used()
		if out.ImageBytes*10 >= set.Budget.Limit*9 {
			out.Diagnostics = append(out.Diagnostics, common.PreviewDiagnostic{Code: common.PreviewBudget, Target: "Surfaces", Value: float64(out.ImageBytes)})
		}
	}
	inspectPreviewContrast(&out, final.demo.Theme)
	var buf bytes.Buffer
	err = png.Encode(&buf, img)
	out.PNG = buf.Bytes()
	return out, err
}

// Jump between deadlines, not presentation frames. The minimum interval is
// one second and the preview horizon is bounded to ten minutes.
func (l *motionLayer) seekPreviewIntervals(now time.Time) {
	if len(l.intervals) == 0 {
		return
	}
	for {
		var due time.Time
		if l.event != nil {
			due = l.eventAt.Add(l.event.Duration)
			if due.After(now) {
				return
			}
			l.endEvent()
		} else {
			for _, item := range l.intervals {
				if due.IsZero() || item.due.Before(due) {
					due = item.due
				}
			}
			if due.IsZero() || due.After(now) {
				return
			}
		}
		l.advanceIntervals(due)
		if l.event != nil {
			l.eventAt = due
		}
	}
}

// Keep preview fixtures independent of real results, history and localization.
func previewDemo(p uiPalette, o common.ThemePreviewOptions) component.LauncherDemoProps {
	theme := p.componentTheme()
	if o.Appearance != "" {
		theme.Controls.Dark = o.Appearance == common.PreviewDark
	}
	demo := component.LauncherDemoProps{
		Width: float32(o.Width), Height: 420, Theme: theme, Opacity: 1, ShowQuery: true, ShowToolbar: true,
		QueryHeight: 52, RowHeight: 48, ToolbarHeight: 40, QueryFontSize: 22, ResultTitleFontSize: 15, ResultSubtitleFontSize: 12,
		Geometry:      &component.LauncherDemoGeometry{AppPadding: p.appPadding, ResultPadding: p.resultContainerPadding, ItemPadding: p.resultItemPadding, ActionPadding: p.actionPadding, ToolbarPadding: p.toolbarPadding, ActionQueryRadius: p.actionQueryRadius},
		PrimaryAction: "Open", ActionCopy: "Copy", ActionMore: "More", PanelLabels: component.LauncherDemoPanelLabels{Header: "Actions", Search: "Search actions", Select: "Select", Close: "Close"},
	}
	if o.State == common.PreviewIdle {
		demo.ShowToolbar = false
		demo.Height = 52 + p.appPadding.Top + p.appPadding.Bottom + 2*theme.AppContentInset
		return demo
	}
	if o.State == common.PreviewWidgets || o.State == common.PreviewHomeMixed {
		rows := 3
		if o.State == common.PreviewHomeMixed {
			rows = 1
			demo.Height += previewGridHeight(rows) + p.resultContainerPadding.Top
		}
		demo.HomepageRowHeight = previewGridHeight(rows)
		demo.HomepageRow = func(width float32) widget.Widget { return previewCards(theme, width, rows) }
	}
	if !o.State.HasResults() {
		return demo
	}
	for i, title := range []string{"Paper notes", "Paper atlas", "Paper planes", "Paper lanterns", "Paper studies", "Paper archive"} {
		demo.Results = append(demo.Results, component.LauncherDemoResult{Title: title, Subtitle: "Sample document", Glyph: string(rune('A' + i)), GlyphColor: theme.ResultTitle, Selected: i == 0})
	}
	demo.Results[0].Tail = "TXT"
	return demo
}

// Ink bounds are conservative. Clipping can be intentional for repeating art.
func (l *motionLayer) inspectPaint(list *ui.DisplayList, r ui.Rect, start int) {
	m := l.owner
	target := "Surfaces." + string(l.region) + ".WoxView."
	switch {
	case l == m.exterior:
		target += "OuterDecoration"
	case m.source.Views[string(l.region)].WoxView.Foreground == l.def:
		target += "Foreground"
	default:
		target += "Background"
	}
	report := func(code common.PreviewDiagnosticCode) {
		m.inspection.Diagnostics = append(m.inspection.Diagnostics, common.PreviewDiagnostic{Code: code, Target: target})
	}
	if !l.active {
		report(common.PreviewHidden)
		return
	}
	if !m.reduced && !l.paused && l.steady != nil && (!l.steady.CanCompose() || l.def.Playback != nil) && l.next.After(m.sampleTime) {
		report(common.PreviewSampling)
		if r.Width*r.Height >= 180000 && l.opacity > 0 && l.opacity < 1 {
			report(common.PreviewOverdraw)
		}
	}
	b := list.RecordedInk(start, r)
	if b.Width <= 0 || b.Height <= 0 {
		return
	}
	if b.X >= r.X+r.Width || b.X+b.Width <= r.X || b.Y >= r.Y+r.Height || b.Y+b.Height <= r.Y {
		report(common.PreviewOutside)
	} else if b.X < r.X-1 || b.Y < r.Y-1 || b.X+b.Width > r.X+r.Width+1 || b.Y+b.Height > r.Y+r.Height+1 {
		report(common.PreviewClipped)
	}
}

// Estimate contrast from resolved theme colors. Artwork and system material
// are deliberately excluded, so the PNG remains the final visual check.
func inspectPreviewContrast(out *common.ThemePreviewResult, t component.Theme) {
	check := func(target, region string, text, bg ui.Color) {
		if t.DemoEffects != nil {
			if f := t.DemoEffects.DemoFilter(region); f != nil {
				text = f.Color("Text", text)
				bg = f.Color("Background", bg)
			}
		}
		bg = themeColorOver(bg, t.Background)
		a, b := themeLuminance(themeColorOver(text, bg)), themeLuminance(bg)
		ratio := (max(a, b) + .05) / (min(a, b) + .05)
		if ratio < 4.5 {
			out.Diagnostics = append(out.Diagnostics, common.PreviewDiagnostic{Code: common.PreviewLowContrast, Target: target, Value: math.Round(ratio*100) / 100})
		}
	}
	check("QueryBox", "QueryBox", t.QueryText, t.QueryBackground)
	check("ResultItem", "Results", t.ResultTitle, t.Background)
	check("ResultItem.Active", "Results", t.SelectedTitle, t.SelectedBackground)
}
