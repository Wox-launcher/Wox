package woxview

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"wox/common/animation"
	ui "wox/ui/runtime"
)

// Exercise mixed units, the path's own progress and additive bank angle
// independently of shape interpolation and channel inheritance.
func TestMotionPathPose(t *testing.T) {
	var tl Timeline
	if err := json.Unmarshal([]byte(`{"duration":1000,"motionPath":{"points":[{"x":2},{"x":2,"xPercent":50,"y":50}],"orientToPath":true},"keyframes":[{"at":0,"pathProgress":0,"progress":1},{"at":500,"pathProgress":1,"progress":0},{"at":1000,"rotate":20}]}`), &tl); err != nil {
		t.Fatal(err)
	}
	if err := tl.validate(NodeMorphPath); err != nil {
		t.Fatal(err)
	}
	for _, width := range []float32{100, 200} {
		path := tl.resolvePath(width, 80)
		base := Style{TranslateX: Offset{Value: 3}, Rotate: 12}
		s, p := tl.interpolateInto(base, 0, 250, nil, path)
		angle := float32(math.Atan2(50, float64(width/2)) * 180 / math.Pi)
		if s.TranslateX.Value != 5+width/4 || s.TranslateY.Value != 25 || math.Abs(float64(s.Rotate-12-angle)) > 1e-4 || p != .5 {
			t.Fatalf("width %g: %v %v", width, s, p)
		}
		s, p = tl.interpolateInto(base, 0, 750, nil, path)
		if s.TranslateX.Value != 5+width/2 || p != 0 || math.Abs(float64(s.Rotate-16-angle)) > 1e-4 {
			t.Fatal("wrong held position", s, p)
		}
	}
}

// Pacing changes segment timing. Closed paths must agree at the loop
// boundary, including heading, and collapsed waypoints must stay finite.
func TestMotionPathPacing(t *testing.T) {
	source := &animation.MotionPath{Points: []animation.MotionPoint{{}, {X: 30}, {X: 100}}}
	tl := Timeline{MotionPath: source}
	var s Style
	tl.resolvePath(0, 0).apply(&s, .5)
	if s.TranslateX.Value != 30 {
		t.Fatal(s)
	}
	source.Paced = true
	path := tl.resolvePath(0, 0)
	if n := testing.AllocsPerRun(100, func() { s = Style{}; path.apply(&s, .5) }); n != 0 || math.Abs(float64(s.TranslateX.Value-50)) > .15 {
		t.Fatal(s, n)
	}
	source.Closed, source.OrientToPath = true, true
	source.Points[2].Y = 50
	path = tl.resolvePath(0, 0)
	var start, end Style
	path.apply(&start, 0)
	path.apply(&end, 1)
	if start != end || start.Rotate == 0 {
		t.Fatal(start, end)
	}
	clear(source.Points)
	s = Style{Rotate: 15}
	tl.resolvePath(0, 0).apply(&s, .45)
	if s.Rotate != 15 || s.TranslateX.Value != 0 {
		t.Fatal(s)
	}
}

// Compare a moving marker and a temporary path on a keyed ancestor in both
// host painters. Resizing must rebuild the path without restarting its phase.
func TestDecorationMotionPath(t *testing.T) {
	d, err := ParseDecoration([]byte(`{"version":1,"root":{"type":"stack","key":"group","children":[{"type":"view","props":{"style":{"width":8,"height":8,"backgroundColor":"#f00"},"timeline":{"duration":1000,"motionPath":{"points":[{},{"xPercent":50,"y":10},{"xPercent":75}]},"keyframes":[{"at":0},{"at":1000,"pathProgress":1}]}}}]}}`))
	if err != nil || !d.CanCompose() {
		t.Fatal(err, "expected composable path")
	}
	p := NewDecorationPainter(nil, nil)
	defer p.Close()
	var event Timeline
	if err := json.Unmarshal([]byte(`{"duration":100,"motionPath":{"points":[{},{"yPercent":50}]},"keyframes":[{"at":0},{"at":100,"pathProgress":1}]}`), &event); err != nil {
		t.Fatal(err)
	}
	events := map[string]NodeAnimation{"group": {Timeline: &event, Elapsed: 50}}
	const tick = time.Second / 60
	for _, dynamic := range []bool{false, true} {
		d.dynamicContent = dynamic
		for _, scale := range []float32{1, 1.5, 2.5} {
			for _, w := range []float32{80, 150} {
				list := &ui.DisplayList{RasterScale: scale}
				wait := p.PaintWithAnimations(d, BuildProps{DisplayScale: scale}, list, ui.Rect{Width: w, Height: 80}, 500*time.Millisecond, tick, 1, events)
				list.TransformScene(scale, ui.Point{})
				r, err := ui.NewSoftwareRenderer(400, 200)
				if err != nil {
					t.Fatal(err)
				}
				if err = r.Render(list); err != nil {
					t.Fatal(err)
				}
				if wait != tick || r.RGBA().RGBAAt(int((w/2+4)*scale), int(34*scale)).R < 240 {
					t.Fatalf("dynamic=%t scale=%g width=%g wait=%v", dynamic, scale, w, wait)
				}
			}
		}
	}
}

// A separate path channel prevents a transform from driving a morph or
// consuming the progress field on nodes where it was previously illegal.
func TestMotionPathValidation(t *testing.T) {
	for _, s := range []string{
		`{"keyframes":[{"at":0},{"at":10,"pathProgress":1}]}`,
		`{"motionPath":{"points":[{}]},"keyframes":[{"at":0},{"at":10,"pathProgress":1}]}`,
		`{"motionPath":{"closed":true,"points":[{},{}]},"keyframes":[{"at":0},{"at":10,"pathProgress":1}]}`,
		`{"motionPath":{"points":[{},{"x":18000}]},"keyframes":[{"at":0},{"at":10,"pathProgress":1}]}`,
		`{"motionPath":{"points":[{},{}]},"keyframes":[{"at":0},{"at":10,"pathProgress":1.1}]}`,
		`{"motionPath":{"points":[{},{}]},"keyframes":[{"at":0},{"at":10}]}`,
	} {
		tl := Timeline{Duration: 10}
		if err := json.Unmarshal([]byte(s), &tl); err != nil {
			t.Fatal(err)
		}
		if err := tl.validate(NodeStack); err == nil {
			t.Fatal("accepted", s)
		}
	}
}

// Native samples follow the same paced path, including the tangent seam,
// inherited style factors and a rotation authored beyond one full turn.
func TestMotionPathLayerFrames(t *testing.T) {
	var tl Timeline
	if err := json.Unmarshal([]byte(`{"duration":1600,"loop":true,"elapsed":75,"motionPath":{"points":[{"xPercent":70,"y":30},{"xPercent":35,"y":50},{"y":30}],"orientToPath":true,"paced":true},"keyframes":[{"at":0,"pathProgress":0,"scale":0.8},{"at":1200,"pathProgress":1,"rotate":720,"opacity":0.4,"curve":"easeInOut"},{"at":1600,"pathProgress":0,"curve":"step"}]}`), &tl); err != nil {
		t.Fatal(err)
	}
	for _, width := range []float32{120, 330} {
		props := BuildProps{Width: width, Height: 60}
		path := tl.resolvePath(width, 60)
		keys := tl.motionFrames(Style{}, 0, props)
		if len(keys) < 4 || keys[len(keys)-2].At != 1600*time.Millisecond-time.Nanosecond || keys[len(keys)-1].At != 1600*time.Millisecond {
			t.Fatalf("lost step: %v", keys)
		}
		for i, k := range keys {
			s, _ := tl.interpolateInto(Style{}, 0, int(k.At/time.Millisecond), nil, path)
			if k.X != s.TranslateX.Value || k.Y != s.TranslateY.Value || unit(s.Scale) != k.Scale || math.Abs(float64(unit(s.Opacity)-k.Opacity)) > 1e-6 || math.Abs(math.Remainder(float64(k.Rotation)-float64(s.Rotate)*math.Pi/180, 2*math.Pi)) > 1e-5 {
				t.Fatalf("wrong pose at %v: %+v", k.At, k)
			}
			if i > 0 && math.Abs(float64(k.Rotation-keys[i-1].Rotation)) > math.Pi {
				t.Fatalf("tangent seam at %v", k.At)
			}
		}
		if keys[len(keys)-2].Rotation < 4*math.Pi {
			t.Fatal("lost authored turns")
		}
	}
	tl.Duration, tl.Keyframes[1].At, tl.Keyframes[2].At = 60500, 60000, 60500
	if frames := tl.motionFrames(Style{}, 0, BuildProps{}); frames != nil {
		t.Fatal("oversized path recorded")
	}
}
