package woxview

import (
	"image"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"wox/common"
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

func (p *DecorationPainter) backdropFor(d *Decoration, props BuildProps, bounds ui.Rect) *ui.LayerScene {
	return p.recordBackdrop(d, props, bounds, false)
}

// A bitmap-only compositor must advance progress independently of the parent
// transform. An oversized or paused strip must not freeze at one pose.
func TestBitmapMorphTimingAndBounds(t *testing.T) {
	d, err := ParseDecoration([]byte(meterDocument()))
	if err != nil {
		t.Fatal(err)
	}
	p := d.tree.Root.Props.(*MorphPathProps)
	p.Timeline.Elapsed = 250
	a, ok := morphAtlas(p, 32, 32)
	if !ok || !a.Loop || a.Offset != 250*time.Millisecond || len(a.Frames) != 60 ||
		a.Frames[0] != 0 || a.Frames[24] != a.Rows-1 || a.Frames[36] != a.Rows-1 {
		t.Fatalf("missing progress or hold in %+v", a)
	}
	p.Timeline.Loop = false
	a, ok = morphAtlas(p, 32, 32)
	if !ok || a.Loop || len(a.Frames) != 61 || a.Frames[60] != 0 {
		t.Fatal("one-shot must hold the last pose")
	}
	if _, ok := morphAtlas(p, 150, 150); ok {
		t.Fatal("large motion exceeded the pose bound")
	}
	p.Timeline.Paused = true
	if _, ok := morphAtlas(p, 32, 32); ok {
		t.Fatal("paused motion started a native clock")
	}
}

// At 250% the compact and expanded launcher have different artwork bounds.
// Failure to record even one morph pushes the entire background to the host.
func TestBitmapLayerDisplayChanges(t *testing.T) {
	data, err := os.ReadFile("../launcher/testdata/moonwake.json")
	if err != nil {
		t.Fatal(err)
	}
	theme, err := common.ParseThemeDocument(data, "2.5.5")
	if err != nil {
		t.Fatal(err)
	}
	d, err := ParseDecoration(theme.Surfaces["App"].WoxView.Background.View)
	if err != nil {
		t.Fatal(err)
	}
	budget := &widget.ImageBudget{Limit: common.ThemeImageCacheBytes}
	p := NewDecorationPainter(nil, budget)
	for _, scale := range []float32{1, 1.25, 1.5, 2.5, 1} {
		for _, height := range []float32{78, 570} {
			props := BuildProps{DisplayScale: scale}
			box := ui.Rect{Width: 750, Height: height}
			scene := p.recordBackdrop(d, props, box, true)
			if scene == nil || p.recordBackdrop(d, props, box, true) != scene || budget.Used() <= 0 || budget.Used() != p.backdrops[d].bytes {
				t.Fatalf("scale %g height %g retained %d bytes", scale, height, budget.Used())
			}
		}
	}
	p.Close()
	if budget.Used() != 0 {
		t.Fatal("closed bitmap scene retained a reservation")
	}
}

// The compositor must see the same sparse channels and elapsed offset as
// the ordinary timeline, including angles larger than one full turn.
func TestDecorationLayerTimeline(t *testing.T) {
	x, y, angle, alpha, scale := float32(9), float32(7), float32(450), float32(.3), float32(1.5)
	timeline := &Timeline{Duration: 1200, Elapsed: 80, Loop: true, Keyframes: []TimelineKeyframe{
		{At: 0, TranslateX: &x}, {At: 250, Rotate: &angle, Opacity: &alpha}, {At: 1200, TranslateY: &y, Scale: &scale},
	}}
	theme := component.ControlTheme{}
	base := Style{TranslateY: Offset{Value: 3}}
	group := timeline.layer(widget.Container{}, &ui.LayerRecorder{}, base, theme, 0).(widget.KeyframeLayer)
	a := group.Animation
	if !a.Loop || a.Offset != 80*time.Millisecond || len(a.Frames) != 3 {
		t.Fatal("lost timeline")
	}
	for i, k := range a.Frames {
		s, _ := timeline.interpolate(base, 0, timeline.Keyframes[i].At)
		matrix := ui.ScaleTransform(k.Scale, k.Scale).Then(ui.RotationTransform(k.Rotation)).Then(ui.TranslationTransform(k.X, k.Y))
		want := s.boxTransform(theme)
		if math.Abs(float64(matrix.B-want.B)) > 1e-5 || matrix.TX != want.TX || matrix.TY != want.TY {
			t.Fatalf("key %d: got %+v, want %+v", i, matrix, want)
		}
	}
	if a.Frames[2].Opacity != alpha || a.Frames[2].Rotation < 2*math.Pi || a.Frames[2].At != 1200*time.Millisecond {
		t.Fatal("held channels were reset or wrapped")
	}
}

// Foreground cache sweeps must not discard the backdrop or uncharge its
// images. Replacement, fallback and close must return their reservations.
func TestDecorationLayerOwnership(t *testing.T) {
	d, err := ParseDecoration([]byte(`{"version":1,"root":{"type":"morph-path","props":{"style":{"width":23,"height":31},"timeline":{"duration":600,"loop":true,"keyframes":[{"at":0},{"at":600,"translateY":9}]},"keyframes":[{"at":0,"path":` + morphFrom + `},{"at":1,"path":` + morphTo + `}]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	other, err := ParseDecoration([]byte(`{"version":1,"root":{"type":"view"}}`))
	if err != nil {
		t.Fatal(err)
	}
	const cost = 46 * 62 * 4
	budget := &widget.ImageBudget{Limit: cost}
	p := NewDecorationPainter(nil, budget)
	r := ui.Rect{Width: 70, Height: 50}
	props := BuildProps{DisplayScale: 1.5}
	first := p.backdropFor(d, props, r)
	if first == nil || budget.Used() != cost {
		t.Fatalf("missing backdrop, bytes %d", budget.Used())
	}
	for range 2 {
		p.nextSweep = time.Time{}
		p.Paint(other, props, &ui.DisplayList{}, r, 0, time.Second/60, 1)
	}
	r.X = 25
	if p.backdropFor(d, props, r) != first || budget.Used() != cost {
		t.Fatal("foreground paint rebuilt the backdrop")
	}
	p.ReleaseBackdrop(d)
	if budget.Used() != 0 || len(p.backdrops) != 0 {
		t.Fatal("finished playback retained the composed texture")
	}
	first = p.backdropFor(d, props, r)
	props.DisplayScale = 2
	second := p.backdropFor(d, props, r)
	if second == nil || second == first || budget.Used() != cost {
		t.Fatal("display transition retained the previous backdrop")
	}
	r.Width++
	if next := p.backdropFor(d, props, r); next == nil || next == second || budget.Used() != cost {
		t.Fatal("resize did not replace the scene")
	}
	list := &ui.DisplayList{}
	p.Paint(d, props, list, r, time.Second, time.Second/60, 1)
	if p.backdrops[d].scene != nil || list.ImageDrawCount() != 1 || budget.Used() != cost {
		t.Fatal("ordinary playback lost its raster on fallback")
	}
	p.Close()
	if budget.Used() != 0 {
		t.Fatal("close retained the scene")
	}
	small := NewDecorationPainter(nil, &widget.ImageBudget{Limit: cost - 1})
	defer small.Close()
	if small.backdropFor(d, props, r) != nil || small.view.images.budget.Used() != 0 {
		t.Fatal("incomplete backdrop accepted under pressure")
	}
}

// Small stacks stay as individual outlines. Dense art can exceed the
// item limit but still fit in a single texture under the same parent.
func TestDecorationLayerVectorStack(t *testing.T) {
	const tile = `{"type":"path","props":{"style":{"width":30,"height":20,"color":"#778899"},"path":[{"op":"M","values":[0,0]},{"op":"L","values":[1,0]},{"op":"L","values":[0,1]},{"op":"Z"}]}}`
	const prefix = `{"version":1,"root":{"type":"stack","props":{"style":{"width":30,"height":20},"timeline":{"duration":600,"loop":true,"keyframes":[{"at":0},{"at":600,"translateY":9}]}},"children":[`
	const cost = 60 * 40 * 4
	// The fixed morph uses a raster even in the first (vector) pass.
	fixed := `{"type":"morph-path","props":{"style":{"width":30,"height":20},"keyframes":[{"at":0,"path":` + morphFrom + `},{"at":1,"path":` + morphTo + `}]}},`
	for _, tc := range []struct {
		extra              string
		count, limit, used int
		accepted           bool
	}{
		{"", 2, 1, 0, true},
		{"", 270, cost, cost, true},
		{"", 270, cost - 1, 0, false},
		{fixed, 270, 2 * cost, 2 * cost, true},
		{fixed, 270, 2*cost - 1, 0, false},
	} {
		d, err := ParseDecoration([]byte(prefix + tc.extra + strings.Repeat(tile+",", tc.count-1) + tile + `]}}`))
		if err != nil {
			t.Fatal(err)
		}
		budget := &widget.ImageBudget{Limit: tc.limit}
		p := NewDecorationPainter(nil, budget)
		scene := p.backdropFor(d, BuildProps{DisplayScale: 1.25}, ui.Rect{Width: 40, Height: 40})
		if (scene != nil) != tc.accepted || budget.Used() != tc.used {
			t.Fatalf("%d tiles, limit %d, accepted %t, bytes %d", tc.count, tc.limit, scene != nil, budget.Used())
		}
		next := p.DetachBatchedArtwork(d)
		p.Close()
		if (next != nil) != (tc.accepted && tc.count == 270) {
			t.Fatal("only successful raster retries should survive a hide")
		}
		if next != nil {
			r := ui.Rect{Width: 40, Height: 40}
			if next.backdropFor(d, BuildProps{DisplayScale: 1.25}, r) != scene || budget.Used() != tc.used {
				t.Fatal("warm show lost the scene or its reservation")
			}
			if replacement := next.backdropFor(d, BuildProps{DisplayScale: 2}, r); replacement == nil || replacement == scene || budget.Used() != tc.used {
				t.Fatal("scale change failed to replace the scene within the budget")
			}
			next.Close()
			if next.assets != nil || len(next.backdrops) != 0 {
				t.Fatal("close retained assets or backdrop entries")
			}
		}
		if p.assets != nil || len(p.backdrops) != 0 {
			t.Fatal("close retained assets or backdrop entries")
		}
		if budget.Used() != 0 {
			t.Fatal("retained a batched texture after close")
		}
	}
}

// Cropped sprites require a dedicated discrete channel. Flipped and paused
// sprites must continue through the ordinary sampling path.
func TestDecorationSpriteComposition(t *testing.T) {
	img, err := ui.NewImageFromPackedRGBA(image.NewRGBA(image.Rect(0, 0, 16, 8)))
	if err != nil {
		t.Fatal(err)
	}
	for _, flags := range []string{"", `"flipX":true,`, `"paused":true,`} {
		d, err := ParseDecoration([]byte(`{"version":1,"root":{"type":"sprite","props":{` + flags + `
			"source":{"imageType":"asset","imageData":"assets/cells.png"},"columns":2,"rows":2,
			"clips":[{"name":"pulse","frames":[0,3,2],"fps":6,"loop":true}],"clip":"pulse"}}}`))
		if err != nil {
			t.Fatal(err)
		}
		p := NewDecorationPainter(map[string]*ui.Image{"assets/cells.png": img}, nil)
		r := ui.Rect{Width: 40, Height: 40}
		if d.composable != (flags == "") || d.composable && p.backdropFor(d, BuildProps{DisplayScale: 2}, r) == nil {
			t.Fatalf("unexpected compositor eligibility for %q", flags)
		}
		var list ui.DisplayList
		p.Paint(d, BuildProps{}, &list, r, time.Second, time.Second/60, 1)
		if list.ImageDrawCount() != 1 {
			t.Fatal("sprite lost in raster fallback")
		}
		p.Close()
	}
}

// A meter uses different geometry than decorative motion. Holds and
// omitted progress values must survive both recording and fallback.
func TestDecorationLayerProgress(t *testing.T) {
	d, err := ParseDecoration([]byte(meterDocument()))
	if err != nil {
		t.Fatal(err)
	}
	p := NewDecorationPainter(nil, &widget.ImageBudget{})
	defer p.Close()
	bounds := ui.Rect{Width: 100, Height: 100}
	if !d.composable || p.backdropFor(d, BuildProps{DisplayScale: 1.5}, bounds) == nil {
		t.Fatal("linear meter failed to record")
	}
	props := d.tree.Root.Props.(*MorphPathProps)
	group := props.Timeline.layer(widget.Container{}, &ui.LayerRecorder{}, props.Style, component.ControlTheme{}, .25).(widget.KeyframeLayer)
	for i, k := range group.Animation.Frames {
		_, want := props.Timeline.interpolate(props.Style, .25, props.Timeline.Keyframes[i].At)
		if k.Progress != want {
			t.Fatalf("key %d has progress %v, want %v", i, k.Progress, want)
		}
	}
	cubic := strings.Replace(meterDocument(), `{"at":1,"path":`, `{"at":0.5,"path":`+morphFrom+`},{"at":1,"path":`, 1)
	curved, err := ParseDecoration([]byte(cubic))
	if err != nil {
		t.Fatal(err)
	}
	if curved.composable || curved.dynamicContent {
		t.Fatal("cubic interpolation should use a retained host layout")
	}
	// Bypass the eligibility check: a recording must never silently
	// approximate a cubic morph with its first two outlines or one pose.
	if p.backdropFor(curved, BuildProps{DisplayScale: 1.5}, bounds) != nil {
		t.Fatal("recorded an unsupported cubic morph")
	}
}

// Exercise the layered theme fixture without opening a window. A single
// unsupported leaf would put the whole surface back on the host timer.
func TestDecorationLayerIndependentSurfaces(t *testing.T) {
	data, err := os.ReadFile("../launcher/testdata/moonwake.json")
	if err != nil {
		t.Fatal(err)
	}
	theme, err := common.ParseThemeDocument(data, "2.5.5")
	if err != nil {
		t.Fatal(err)
	}
	budget := &widget.ImageBudget{Limit: common.ThemeImageCacheBytes}
	p := NewDecorationPainter(nil, budget)
	props := BuildProps{DisplayScale: 2}
	shapes := []struct {
		name          string
		width, height float32
	}{{"App", 900, 738}, {"QueryBox", 643.219, 55}, {"Toolbar", 216, 40}, {"ResultItemActive", 876, 56}}
	var docs []*Decoration
	for _, s := range shapes {
		d, err := ParseDecoration(theme.Surfaces[s.name].WoxView.Background.View)
		if err != nil {
			t.Fatal(err)
		}
		docs = append(docs, d)
		if !d.composable || p.backdropFor(d, props, ui.Rect{Width: s.width, Height: s.height}) == nil {
			t.Fatalf("fallback for %s", s.name)
		}
	}
	top := theme.Surfaces["App"].WoxView.OuterDecoration
	header, err := ParseDecoration(top.View)
	if err != nil {
		t.Fatal(err)
	}
	if p.backdropFor(header, props, ui.Rect{Width: 900, Height: float32(top.Insets.Top)}) == nil {
		t.Fatal("accessory fell back to host painting")
	}
	original := p.backdrops[docs[0]]
	if used := budget.Used(); used != 0 {
		t.Fatalf("vector surfaces retained %d raster bytes", used)
	}
	p.ReleaseBackdrop(docs[1])
	if len(p.backdrops) != len(docs) || p.backdropFor(docs[0], props, ui.Rect{Width: 900, Height: 738}) != original.scene {
		t.Fatal("dropping the header evicted a sibling")
	}
	for _, h := range []float32{96, 210, 738} {
		if p.backdropFor(docs[0], props, ui.Rect{Width: 900, Height: h}) == nil {
			t.Errorf("compact surface height %v fell back to host painting", h)
		}
	}
	p.Close()
	if budget.Used() != 0 {
		t.Fatal("close retained a backdrop")
	}
}
