package window

import (
	"image"
	"math"
	"testing"
)

// A pulsing footer and a translated indicator leave the content between them intact.
func TestAnimationDamageSeparatesMovingPaint(t *testing.T) {
	icon, err := NewImage(image.NewRGBA(image.Rect(0, 0, 6, 6)))
	if err != nil {
		t.Fatal(err)
	}
	scene := func(offset, alpha float32) *DisplayList {
		d := &DisplayList{compositorSize: Size{Width: 240, Height: 160}}
		d.TrackAnimationDamage()
		d.PushTransform(ScaleTransform(2, 1).Then(TranslationTransform(offset, 20)))
		d.DrawRotatedImage(icon, Rect{Width: 6, Height: 12}, math.Pi/2)
		d.PopTransform()
		r := Rect{X: 190, Y: 126, Width: 22, Height: 16}
		d.BeginOpacity(r, alpha)
		d.FillRect(r, Color{R: 255, A: 255})
		d.EndOpacity(r, alpha)
		return d
	}
	start, end := scene(20, 0.7), scene(32, 0.709)
	var buf [16]Rect
	areas := end.animationDamage(start, 2, buf[:0])
	if len(areas) != 2 {
		t.Fatalf("damage = %v", areas)
	}
	for _, sample := range []struct {
		p    Point
		want bool
	}{
		{Point{X: 13, Y: 23}, true}, {Point{X: 50, Y: 28}, true},
		{Point{X: 191, Y: 135}, true}, {Point{X: 110, Y: 78}, false},
	} {
		p := sample.p
		covered := false
		for _, r := range areas {
			covered = covered || rectsOverlap(r, Rect{X: p.X, Y: p.Y, Width: 0.1, Height: 0.1})
		}
		if covered != sample.want {
			t.Errorf("damage %v, point %v covered = %t", areas, p, covered)
		}
	}
	if len(end.animationDamage(start, 2, buf[:0:1])) != 0 {
		t.Fatal("excess regions dropped a change")
	}
	if !end.canTrackAnimation() {
		t.Fatal("complete list rejected")
	}
	end.reset()
	if end.canTrackAnimation() {
		t.Fatal("recycled list retained animation tracking")
	}
}

// Unknown dependencies must keep the caller's damage, including changes after
// an otherwise eligible animation command.
func TestAnimationDamageFallback(t *testing.T) {
	r := Rect{Width: 32, Height: 16}
	scene := func(x float32) *DisplayList {
		d := &DisplayList{compositorSize: Size{Width: 240, Height: 160}}
		d.TrackAnimationDamage()
		d.FillRect(Rect{X: x, Width: 5, Height: 5}, Color{B: 255, A: 255})
		d.PushClipRect(r)
		d.DrawText("test", r, TextStyle{Size: 12}, Color{A: 255})
		d.PopClipRect()
		return d
	}
	for name, change := range map[string]func(*DisplayList){
		"changed clip": func(d *DisplayList) { d.commands[1].rect.X++ },
		"changed text outside animation": func(d *DisplayList) {
			d.SetNativeDamage(Rect{X: 1, Width: 5, Height: 5})
			d.commands[2].text = "updated"
		},
		"removed command":         func(d *DisplayList) { d.commands = d.commands[:3] },
		"sprite plane transition": func(d *DisplayList) { d.frontSprites = &movingSprites{} },
		"new clear color":         func(d *DisplayList) { d.clearColor.A = 88 },
		"invalid geometry":        func(d *DisplayList) { d.commands[0].rect.X = float32(math.NaN()) },
		"embedded overlay":        func(d *DisplayList) { d.BeginEmbeddedSurfaceOverlay(r) },
		"backdrop material":       func(d *DisplayList) { d.floatingMaterials = []Rect{r} },
		"partial list":            func(d *DisplayList) { d.SetDamage(r) },
	} {
		a, b := scene(1), scene(2)
		change(b)
		if b.canTrackAnimation() && len(b.animationDamage(a, 1.25, make([]Rect, 0, 16))) != 0 {
			t.Errorf("%s allowed an unsafe partial repaint", name)
		}
	}
}
