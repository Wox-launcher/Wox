package woxview

import (
	"image"
	"image/color"
	"strings"
	"testing"
	"time"

	"wox/common/animation"
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// A held pose and an accelerated one must use the same origin on both paths.
func TestArtworkTiming(t *testing.T) {
	const doc = `{"version":1,"root":{"type":"view","props":{"style":{"width":20,"height":20,"transformOriginX":0,"transformOriginY":1,"backgroundColor":"#ff0000"},"timeline":{"duration":1000,"keyframes":[{"at":0},{"at":500,"curve":"step","scale":0.5},{"at":1000,"curve":"easeIn","translateX":16}]}}}}`
	d, err := ParseDecoration([]byte(doc))
	if err != nil || !d.CanCompose() {
		t.Fatal(err)
	}
	node := d.tree.Root
	tl := node.Props.(interface{ commonProps() CommonProps }).commonProps().Timeline
	group := tl.layer(widget.Container{}, &ui.LayerRecorder{}, styleOf(node), component.ControlTheme{}, 0).(widget.KeyframeLayer)
	frames := group.Animation.Frames
	if group.Origin != (ui.Point{Y: 1}) || len(frames) != 4 || frames[1].Scale != 1 || frames[2].Scale != .5 || !frames[3].Cubic || frames[3].ControlY1 != 0 || frames[3].ControlY2 != 0 {
		t.Fatal(group)
	}
	if tl.NextChange(200*time.Millisecond, time.Second/60) != 300*time.Millisecond {
		t.Fatal("held segment polled")
	}
	for _, dynamic := range []bool{false, true} {
		d.dynamicContent = dynamic
		p := NewDecorationPainter(nil, nil)
		defer p.Close()
		bounds := ui.Rect{Width: 20, Height: 20}
		if p.backdropFor(d, BuildProps{DisplayScale: 1}, bounds) == nil {
			t.Fatal("native scene rejected")
		}
		for ms, first := range map[int]int{499: 0, 500: 0, 750: 2, 1000: 16} {
			list := &ui.DisplayList{RasterScale: 1}
			p.Paint(d, BuildProps{}, list, bounds, time.Duration(ms)*time.Millisecond, time.Second/60, 1)
			r, _ := ui.NewSoftwareRenderer(20, 20)
			if err := r.Render(list); err != nil {
				t.Fatal(err)
			}
			img := r.RGBA()
			if img.RGBAAt(first, 18).R != 255 || first > 0 && img.RGBAAt(first-1, 18).R != 0 || (ms >= 500) != (img.RGBAAt(first, 5).R == 0) {
				t.Fatal(dynamic, ms, first)
			}
		}
	}
	for _, bad := range []string{strings.Replace(doc, "easeIn", "easeUnknown", 1), strings.Replace(doc, `OriginY":1`, `OriginY":1.1`, 1)} {
		if _, err := ParseDecoration([]byte(bad)); err == nil {
			t.Fatal("invalid transform accepted")
		}
	}
	if animation.EaseOutBack.Sample(.7) <= 1 || animation.EaseOut.Sample(.5) != .875 || animation.EaseInOut.Sample(.5) != .5 {
		t.Fatal("curve shape")
	}
}

const rampDocument = `{"version":1,"root":{"type":"drawing","props":{"width":40,"height":20,"items":[
 {"kind":"circle","x":10,"y":10,"radius":10,"linearGradient":{"x2":20,"stops":[{"offset":0,"color":"#ff0000"},{"offset":1,"color":"#0000ff"}]}},
 {"kind":"ellipse","x":30,"y":10,"radiusX":9,"radiusY":8,"radialGradient":{"x":30,"y":10,"radius":9,"stops":[{"offset":0,"color":"#00ff00"},{"offset":1,"color":"#00000000"}]}}
 ]}}}`

// Test both canvas-relative direction and premultiplied transparent stops.
func TestDrawingGradientPixels(t *testing.T) {
	d, err := ParseDecoration([]byte(rampDocument))
	if err != nil {
		t.Fatal(err)
	}
	for _, density := range []float64{1, 1.25, 2} {
		painter := drawingPainter{density: density}
		img := painter.render(d.tree.Root.Props.(*DrawingProps))
		at := func(x, y int) color.RGBA { return img.RGBAAt(int(float64(x)*density), int(float64(y)*density)) }
		if at(2, 10).R < 210 || at(17, 10).B < 207 || at(30, 10).G < 220 || at(36, 10).A > 95 || at(36, 10).G != at(36, 10).A || at(0, 0).A != 0 {
			t.Fatal(density, at(2, 10), at(17, 10), at(30, 10), at(36, 10))
		}
	}
	for _, pair := range [][2]string{{`"offset":1`, `"offset":0`}, {`"x2":20`, `"x2":0`}, {`"radius":9`, `"radius":0`}, {`"linearGradient"`, `"fill":"#fff","linearGradient"`}} {
		if _, err := ParseDecoration([]byte(strings.Replace(rampDocument, pair[0], pair[1], 1))); err == nil {
			t.Fatal(pair)
		}
	}
}

// A temporary animation starts its own clip and leaves the steady sprite unchanged.
func TestTemporarySpriteClip(t *testing.T) {
	d, err := ParseDecoration([]byte(`{"version":1,"root":{"key":"player","type":"sprite","props":{"source":{"imageType":"asset","imageData":"atlas.png"},"columns":2,"rows":1,"clips":[{"name":"idle","frames":[0],"fps":1},{"name":"alert","frames":[1,0],"fps":5}],"clip":"idle"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	atlas := image.NewRGBA(image.Rect(0, 0, 2, 1))
	atlas.SetRGBA(0, 0, color.RGBA{R: 255, A: 255})
	atlas.SetRGBA(1, 0, color.RGBA{B: 255, A: 255})
	img, _ := ui.NewImageFromPackedRGBA(atlas)
	p := NewDecorationPainter(map[string]*ui.Image{"atlas.png": img}, nil)
	defer p.Close()
	for _, ms := range []int{0, 210, -1} {
		var poses map[string]NodeAnimation
		if ms >= 0 {
			frame, next := d.SpriteClip("player", "alert").FrameAt(time.Duration(ms) * time.Millisecond)
			if ms == 0 && next != 200*time.Millisecond || ms == 210 && next != 0 {
				t.Fatal("unexpected clip deadline", next)
			}
			poses = map[string]NodeAnimation{"player": {SpriteFrame: frame, OverrideSprite: true, Elapsed: ms, Timeline: &Timeline{Duration: 500, Keyframes: []TimelineKeyframe{{}, {At: 500}}}}}
		}
		list := &ui.DisplayList{RasterScale: 1}
		p.PaintWithAnimations(d, BuildProps{}, list, ui.Rect{Width: 32, Height: 32}, time.Second, time.Second/60, 1, poses)
		r, _ := ui.NewSoftwareRenderer(32, 32)
		if err := r.Render(list); err != nil {
			t.Fatal(err)
		}
		c := r.RGBA().RGBAAt(14, 14)
		if (ms == 0) != (c.B > 200) || c.A == 0 {
			t.Fatal(ms, c)
		}
	}
}

// Compare hot timeline paths without including image decoding or window work.
func BenchmarkArtworkCurve(b *testing.B) {
	for _, curve := range []animation.Curve{animation.Linear, animation.EaseInOut, animation.Step} {
		b.Run(string(curve), func(b *testing.B) {
			x := float32(42)
			tl := Timeline{Keyframes: []TimelineKeyframe{{}, {At: 1000, Curve: curve, TranslateX: &x}}}
			b.ReportAllocs()
			for b.Loop() {
				tl.interpolate(Style{}, 0, 350)
			}
		})
	}
}
