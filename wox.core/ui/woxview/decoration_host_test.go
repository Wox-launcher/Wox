package woxview

import (
	"image"
	"image/color"
	"testing"
	"time"

	"wox/common/animation"
	ui "wox/ui/runtime"
)

// Go artwork uses the same passive tree and packaged asset rules as themes.
func TestNewDecorationGoTree(t *testing.T) {
	src := &ImageSource{ImageType: "asset", ImageData: "sample.png"}
	root := &Node{Type: NodeStack, Children: []*Node{
		{Type: NodeSprite, Props: &SpriteProps{Source: src, Columns: 2, Rows: 1}},
		{Type: NodeImage, Props: &ImageProps{Source: src}},
	}}
	if _, err := NewDecoration(root); err != nil {
		t.Fatal(err)
	}
	if _, err := NewTree(&Node{Type: NodeImage, Props: &ImageProps{Source: src}}); err == nil {
		t.Fatal("theme assets escaped into a producer tree")
	}
	for _, node := range []*Node{
		nil, {Type: NodeText}, {Type: NodeDrawing, Props: &ImageProps{}},
		{Type: NodeStack, Children: []*Node{{Type: NodeView, Key: "same"}, {Type: NodeView, Key: "same"}}},
		{Type: NodeImage, Props: &ImageProps{Source: &ImageSource{ImageType: "file", ImageData: "sample.png"}}},
	} {
		if _, err := NewDecoration(node); err == nil {
			t.Fatalf("accepted invalid node %+v", node)
		}
	}
	if _, err := ParseDecoration([]byte(`{"version":1,"root":{"type":"sprite","props":{"pose":{}}}}`)); err == nil {
		t.Fatal("wire input created a host binding")
	}
}

// A two-color atlas exposes both the selected cell and any clipping bleed.
func sampleAtlas(t *testing.T) *ui.Image {
	t.Helper()
	pixels := image.NewRGBA(image.Rect(0, 0, 16, 8))
	for y := range 8 {
		for x := range 8 {
			pixels.SetRGBA(x, y, color.RGBA{R: 255, A: 255})
			pixels.SetRGBA(x+8, y, color.RGBA{B: 255, A: 255})
		}
	}
	img, err := ui.NewImageFromPackedRGBA(pixels)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// A moving gauge and a fixed indicator share a clip without sharing positions.
func TestDecorationSampledClips(t *testing.T) {
	source := MemoryImage(sampleAtlas(t))
	props := SpriteProps{Source: source, Columns: 2, Rows: 1, Clip: "state", Clips: []SpriteClip{{Name: "state", Frames: []int{0, 1}, FPS: 2, Loop: true}}}
	moving := SampledSprite(props, func(at time.Duration) SpritePose {
		return SpritePose{Bounds: ui.Rect{X: float32(at.Seconds())*4 - 2, Y: 10, Width: 12, Height: 8}, Clip: ui.Rect{X: 3, Y: 10, Width: 5, Height: 8}}
	})
	props.Style = Style{Width: Size{Value: 8}, Height: Size{Value: 8}}
	var labelTime time.Duration
	label := SampledLabel("42", ui.TextStyle{Size: 10}, func(at time.Duration) LabelPose {
		labelTime = at
		return LabelPose{Bounds: ui.Rect{X: 12, Width: 16, Height: 12}, Clip: ui.Rect{X: 12, Width: 8, Height: 12}, Color: ui.Color{A: 255}}
	})
	doc, err := NewDecoration(&Node{Type: NodeStack, Children: []*Node{{Type: NodeSprite, Props: &props}, moving, label}})
	if err != nil {
		t.Fatal(err)
	}
	if doc.dynamicContent || doc.CanCompose() {
		t.Fatal("sampled actors must retain their layout on the host")
	}
	painter := NewDecorationPainter(nil, nil)
	defer painter.Close()
	for i, at := range []time.Duration{0, time.Second / 2, time.Second} {
		var list ui.DisplayList
		if i == 2 {
			doc.Seek(time.Second / 2)
		}
		wait := painter.Paint(doc, BuildProps{DisplayScale: 1.5}, &list, ui.Rect{X: 2, Y: 1, Width: 32, Height: 20}, at, time.Second/60, 1)
		if (wait == 0) != (i == 2) || labelTime != min(at, time.Second/2) {
			t.Fatalf("clock %v, label %v, wait %v", at, labelTime, wait)
		}
		r, _ := ui.NewSoftwareRenderer(36, 24)
		if err := r.Render(&list); err != nil {
			t.Fatal(err)
		}
		for _, pt := range []image.Point{{6, 4}, {7, 14}} {
			c := r.RGBA().RGBAAt(pt.X, pt.Y)
			if c.A == 0 || (c.B > 200) != (i != 0) {
				t.Fatalf("sample %d at %v: %v", i, pt, c)
			}
		}
		if r.RGBA().RGBAAt(4, 14).A != 0 || r.RGBA().RGBAAt(10, 14).A != 0 {
			t.Fatal("sprite escaped clip")
		}
	}
}

// A rotating marker and a falling trail exercise the two particle motions.
func TestDecorationAtlasMotions(t *testing.T) {
	atlas := ParticleAtlas{Image: sampleAtlas(t), Variants: 1, Levels: 3}
	if _, err := NewDecoration(SampledParticles(atlas, func(time.Duration, *ParticleEmitter) {})); err == nil {
		t.Fatal("accepted partial cells")
	}
	src := image.NewRGBA(image.Rect(0, 0, 8, 16))
	for y := range 8 {
		for x := range 8 {
			src.SetRGBA(x, y, color.RGBA{R: 255, A: 255})
			src.SetRGBA(x, y+8, color.RGBA{B: 255, A: 255})
		}
	}
	img, _ := ui.NewImageFromPackedRGBA(src)
	atlas = ParticleAtlas{Image: img, Variants: 2, Levels: 1}
	gain := 1.0
	marker := DriftingParticles(atlas, DriftField{Frames: 2, Width: 32, Height: 24, Particles: []DriftParticle{{X: 6, Period: 1, Spin: 1, Radius: 2, Opacity: 1}}}, func() float64 { return gain })
	path := ParticlePath{Origin: ui.Point{X: 14, Y: 4}, Travel: ui.Point{X: 16}, Curve: animation.EaseOut, Gravity: 16}
	trail := SampledParticles(atlas, func(at time.Duration, emit *ParticleEmitter) {
		emit.Trail(path, at.Seconds(), 0.5, []TrailPoint{{Variant: 1, Radius: 2, Opacity: 1}, {Radius: 2, Opacity: 1}})
	})
	doc, err := NewDecoration(&Node{Type: NodeStack, Children: []*Node{marker, trail}})
	if err != nil {
		t.Fatal(err)
	}
	painter := NewDecorationPainter(nil, nil)
	defer painter.Close()
	for _, value := range []float64{1, 0} {
		gain = value
		var list ui.DisplayList
		painter.Paint(doc, BuildProps{}, &list, ui.Rect{Width: 32, Height: 24}, time.Second/2, time.Second/60, 1)
		r, _ := ui.NewSoftwareRenderer(32, 24)
		if err := r.Render(&list); err != nil {
			t.Fatal(err)
		}
		if (r.RGBA().RGBAAt(6, 12).B > 200) != (gain > 0) || r.RGBA().RGBAAt(28, 8).B < 200 || r.RGBA().RGBAAt(14, 4).R < 200 {
			t.Fatal("unexpected drift, gravity or trail spacing")
		}
	}
}
