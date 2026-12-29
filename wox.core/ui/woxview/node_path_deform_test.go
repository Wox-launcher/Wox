package woxview

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"

	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// The second fill is a narrow band attached to the first. Both implicit
// closing edges span the bend and must follow the same centerline.
const ribbonJSON = `{"version":1,"root":{"type":"path-deform","props":{
 "style":{"width":100,"height":50},
 "layers":[
 {"color":"#0044ff","path":[{"op":"M","values":[0,0.38]},{"op":"L","values":[1,0.38]},{"op":"L","values":[1,0.62]},{"op":"L","values":[0,0.62]}]},
 {"color":"$accent","path":[{"op":"M","values":[0.45,0.39]},{"op":"L","values":[0.55,0.39]},{"op":"L","values":[0.55,0.61]},{"op":"L","values":[0.45,0.61]},{"op":"Z"}]}],
 "keyframes":[
 {"at":0,"points":[{"x":0.1,"y":0.5},{"x":0.5,"y":0.5},{"x":0.9,"y":0.5}]},
 {"at":1,"points":[{"x":0.1,"y":0.5},{"x":0.5,"y":0.2},{"x":0.9,"y":0.5}]}],
 "timeline":{"duration":1000,"keyframes":[{"at":0,"progress":0},{"at":1000,"progress":1}]}
}}}`

// Check absolute pixels, shared colors, immutable poses and deadlines in
// the immediate and retained renderers, including fractional monitor scale.
func TestPathDeformRibbon(t *testing.T) {
	d, err := ParseDecoration([]byte(ribbonJSON))
	if err != nil || !d.CanCompose() {
		t.Fatal(err, "expected composable deformation")
	}
	for _, dynamic := range []bool{false, true} {
		d.dynamicContent = dynamic
		budget := &widget.ImageBudget{Limit: 200 * 100 * 4}
		p := NewDecorationPainter(nil, budget)
		for _, scale := range []float32{1, 1.5, 2.5} {
			var lists []*ui.DisplayList
			for _, ms := range []int{0, 500, 1000} {
				props := BuildProps{DisplayScale: scale}
				props.Theme.Accent = ui.Color{R: 255, A: 255}
				list := &ui.DisplayList{RasterScale: scale}
				wait := p.Paint(d, props, list, ui.Rect{Width: 100, Height: 50}, time.Duration(ms)*time.Millisecond, time.Second/60, 1)
				if list.ImageDrawCount() != 1 || budget.Used() != budget.Limit || (ms == 1000) != (wait == 0) {
					t.Fatalf("dynamic=%v ms=%d draws=%d bytes=%d wait=%v", dynamic, ms, list.ImageDrawCount(), budget.Used(), wait)
				}
				list.TransformScene(scale, ui.Point{})
				lists = append(lists, list)
			}
			for i, list := range lists {
				r, err := ui.NewSoftwareRenderer(250, 125)
				if err != nil {
					t.Fatal(err)
				}
				if err = r.Render(list); err != nil {
					t.Fatal(err)
				}
				at := func(x, y float32) ui.Color {
					c := r.RGBA().RGBAAt(int(x*scale), int(y*scale))
					return ui.Color{R: c.R, B: c.B, A: c.A}
				}
				if at(50, 25-float32(i)*7.5).R < 240 || at(13, 24).B < 220 || i == 2 && at(50, 25).A != 0 {
					t.Fatalf("wrong bend or palette dynamic=%v pose=%d scale=%v", dynamic, i, scale)
				}
			}
		}
		p.Close()
		if budget.Used() != 0 {
			t.Fatal("leaked budget")
		}
	}
}

// Plugin trees render without the passive decoration painter or its scratch cache.
func TestPathDeformPluginTimeline(t *testing.T) {
	root := strings.TrimSuffix(strings.TrimPrefix(ribbonJSON, `{"version":1,"root":`), "}")
	v := NewView()
	v.SetTree(mustParse(t, `{"version":1,"root":{"type":"column","children":[`+strings.Replace(root, "$accent", "#ff0000", 1)+`]}}`))
	var events []recordedEvent
	host := layoutHost(v, &events)
	defer host.Dispose()
	start := time.Unix(123, 0)
	now := start
	host.SetAnimationClock(func() time.Time { return now })
	for i := range 3 {
		now = start.Add(time.Duration(i) * 500 * time.Millisecond)
		if pixel := statePixel(t, host, 1.5, 50, 25-float32(i)*7.5); pixel.R < 240 || pixel.B != 0 {
			t.Fatalf("pose %d: %v", i, pixel)
		}
	}
}

// A vertical leaf uses the normal in logical units, with a quadratic
// leading edge and a cubic return. A flat transform would double its width.
func TestPathDeformLeaf(t *testing.T) {
	raw := `{"version":1,"root":{"type":"path-deform","props":{"style":{"width":120,"height":40,"color":"#008800"},"progress":1,
 "layers":[{"path":[{"op":"M","values":[0,0.5]},{"op":"Q","values":[0.5,0.1,1,0.5]},{"op":"C","values":[0.7,0.8,0.3,0.8,0,0.5]}]}],
 "keyframes":[{"at":0,"points":[{"x":0.4,"y":0.5},{"x":0.6,"y":0.5}]},{"at":1,"points":[{"x":0.5,"y":0.1},{"x":0.5,"y":0.9}]}]}}}`
	d, err := ParseDecoration([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	p := NewDecorationPainter(nil, nil)
	defer p.Close()
	list := &ui.DisplayList{}
	if wait := p.Paint(d, BuildProps{}, list, ui.Rect{Width: 120, Height: 40}, 0, time.Second/60, 1); wait != 0 {
		t.Fatal(wait)
	}
	r, err := ui.NewSoftwareRenderer(120, 40)
	if err != nil {
		t.Fatal(err)
	}
	if err = r.Render(list); err != nil {
		t.Fatal(err)
	}
	if r.RGBA().RGBAAt(65, 20).G < 110 || r.RGBA().RGBAAt(70, 20).A != 0 || r.RGBA().RGBAAt(60, 8).G < 110 {
		t.Fatal("incorrect vertical normal")
	}
}

// Blend one moving path with a changing centerline without mutating source data.
func TestPathDeformProgressChannels(t *testing.T) {
	raw := strings.Replace(ribbonJSON, `"duration":1000`, `"duration":1000,"motionPath":{"points":[{},{"x":24}]}`, 1)
	raw = strings.Replace(raw, `"progress":1`, `"progress":1,"pathProgress":1`, 1)
	tree, err := Parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	p := tree.Root.Props.(*PathDeformProps)
	node := p.Timeline.sample(tree.Root, p.Style, 500, p.Timeline.resolvePath(200, 60))
	q := node.Props.(*PathDeformProps)
	if q.Progress != .5 || q.Style.TranslateX.Value != 12 || p.Progress != 0 || p.Style.TranslateX.Value != 0 {
		t.Fatal("motion and deformation were not independent")
	}
}

func TestPathDeformLimits(t *testing.T) {
	for _, pair := range [][2]string{{`"layers"`, `"invalid"`}, {`[0,0.38]`, `[-1,0.38]`}, {`"progress":1`, `"progress":2`}, {`"at":1,`, `"at":0.5,`}, {`{"x":0.5,"y":0.2},`, ``}, {`"x":0.9`, `"x":5`}} {
		if _, err := Parse([]byte(strings.Replace(ribbonJSON, pair[0], pair[1], 1))); err == nil {
			t.Errorf("accepted %s", pair[1])
		}
	}
	var points bytes.Buffer
	for i := range maxSpinePoints {
		if i > 0 {
			points.WriteByte(',')
		}
		fmt.Fprintf(&points, `{"x":%f,"y":0.5}`, float64(i)/(maxSpinePoints-1))
	}
	raw := strings.ReplaceAll(ribbonJSON, `{"x":0.1,"y":0.5},`, points.String()+",")
	if _, err := Parse([]byte(raw)); err == nil {
		t.Fatal("unbounded spine")
	}
	cmds := []PathCommand{{Op: PathMove, Values: []float64{0, .5}}}
	for i := range 80 {
		cmds = append(cmds, PathCommand{Op: PathLine, Values: []float64{float64(1 - i%2), .4}})
	}
	if _, err := flattenDeform(cmds, maxSpinePoints-1, maxDeformVertices); err == nil {
		t.Fatal("unbounded subdivision")
	}
}
