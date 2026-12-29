package woxview

import (
	"encoding/json"
	"testing"
	"time"
	ui "wox/ui/runtime"
)

// Compare both rendering paths against known logical positions on resized canvases.
func TestRelativeTransformPixels(t *testing.T) {
	d, err := ParseDecoration([]byte(`{"version":1,"root":{"type":"stack","children":[{"type":"stack","key":"flag","props":{"style":{"width":20,"height":20,"translateX":5,"translateYPercent":25,"scaleY":0.5},"timeline":{"duration":1000,"keyframes":[{"at":0,"translateXPercent":0},{"at":500,"translateXPercent":50,"flipX":true,"scaleX":2},{"at":1000,"translateXPercent":100,"flipX":false}]}},"children":[{"type":"view","props":{"style":{"width":10,"height":20,"backgroundColor":"#f00"}}}]}]}}`))
	if err != nil || d.CanCompose() {
		t.Fatal("invalid compositor fallback", err)
	}
	painter := NewDecorationPainter(nil, nil)
	defer painter.Close()
	for _, dynamic := range []bool{false, true} {
		d.dynamicContent = dynamic
		for _, scale := range []float32{1, 1.5, 2} {
			w := float32(80) * scale
			for _, ms := range []int{499, 500, 501} {
				list := &ui.DisplayList{RasterScale: scale}
				painter.Paint(d, BuildProps{DisplayScale: scale}, list, ui.Rect{Width: w, Height: 80}, time.Duration(ms)*time.Millisecond, time.Second/60, 1)
				list.TransformScene(scale, ui.Point{})
				r, err := ui.NewSoftwareRenderer(400, 200)
				if err != nil {
					t.Fatal(err)
				}
				if err = r.Render(list); err != nil {
					t.Fatal(err)
				}
				red := func(dx, y float32) bool { return r.RGBA().RGBAAt(int((w/2+15+dx)*scale), int(y*scale)).R > 200 }
				if red(-14, 30) != (ms < 500) || red(14, 30) != (ms >= 500) || red(14, 22) || red(-14, 38) {
					t.Fatalf("wrong mirror or scale at %d, dynamic %t, DPI %g", ms, dynamic, scale)
				}
			}
		}
	}
}

// A transient pose can multiply the same channels the base timeline just wrote.
func TestDecorationFactorStorage(t *testing.T) {
	zero, half, two := float32(0), float32(.5), float32(2)
	base := Timeline{Keyframes: []TimelineKeyframe{{}, {At: 100, Scale: &two, ScaleX: &zero, ScaleY: &half, Opacity: &zero}}}
	event := NodeAnimation{Timeline: &base, Elapsed: 50}
	theme := BuildProps{}.Theme
	var got [4]float32
	allocs := testing.AllocsPerRun(100, func() {
		var factors timelineFactors
		style, _ := base.interpolateInto(Style{}, 0, 50, &factors)
		pose := event.applyInto(style, theme, &factors)
		got = [4]float32{*pose.Scale, *pose.ScaleX, *pose.ScaleY, *pose.Opacity}
	})
	if got != [4]float32{2.25, .25, .5625, .25} || zero != 0 || half != .5 || two != 2 {
		t.Fatalf("composed factors %v or keyframe values changed", got)
	}
	if allocs != 0 {
		t.Fatalf("retained factor sampling allocated %g objects", allocs)
	}
}

func TestNodeAnimationComposition(t *testing.T) {
	var tl Timeline
	if err := json.Unmarshal([]byte(`{"duration":200,"keyframes":[{"at":0},{"at":200,"translateXPercent":10,"scaleY":2,"rotate":40,"flipY":true,"opacity":0.2}]}`), &tl); err != nil {
		t.Fatal(err)
	}
	sy := float32(2)
	base := Style{ScaleY: &sy, TranslateX: Offset{Value: 3}, TranslateXPercent: 20, Rotate: 2, FlipY: true}
	props := BuildProps{Width: 200}
	pose := NodeAnimation{Timeline: &tl, Elapsed: 100}.apply(base, props.Theme).inCanvas(props)
	if pose.TranslateX.Value != 53 || *pose.ScaleY != 3 || pose.Rotate != 22 || !pose.FlipY || *pose.Opacity != .6 || sy != 2 {
		t.Fatal(pose)
	}
	if (NodeAnimation{Timeline: &tl, Elapsed: 200}).apply(base, props.Theme).FlipY {
		t.Fatal("mirrors must cancel")
	}
	for _, bad := range []string{`"scaleX":-1`, `"scaleY":101`, `"flipX":1`, `"translateYPercent":17000`} {
		if _, err := ParseDecoration([]byte(`{"version":1,"root":{"type":"view","props":{"style":{` + bad + `}}}}`)); err == nil {
			t.Fatal(bad)
		}
	}
}
