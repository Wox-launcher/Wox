package woxview

import (
	"image"
	"strings"
	"testing"
	"time"

	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// The same scene must be usable by bitmap and vector backends without
// retaining previous sizes, epochs or failed attempts.
func TestDeformLayerSceneBudget(t *testing.T) {
	raw := strings.NewReplacer(`"width":100,"height":50`, `"width":36,"height":18`, `"duration":1000`, `"duration":1000,"motionPath":{"points":[{},{"xPercent":50,"y":12},{"x":30}]}`, `"progress":1`, `"progress":1,"pathProgress":1`).Replace(ribbonJSON)
	d, err := ParseDecoration([]byte(raw))
	if err != nil || !d.CanCompose() {
		t.Fatalf("path scene: %v", err)
	}
	budget := &widget.ImageBudget{Limit: maxDeformAtlasBytes}
	painter := NewDecorationPainter(nil, budget)
	defer painter.Close()
	box := ui.Rect{Width: 120, Height: 55}
	for _, bitmap := range []bool{true, false} {
		for _, scale := range []float32{1, 1.25, 2.5} {
			props := BuildProps{DisplayScale: scale}
			scene := painter.recordBackdrop(d, props, box, bitmap)
			if scene == nil || painter.recordBackdrop(d, props, box, bitmap) != scene || budget.Used() <= 0 || budget.Used() > maxDeformAtlasBytes || painter.backdrops[d].bytes != budget.Used() {
				t.Fatalf("scale=%v bitmap=%v used=%d", scale, bitmap, budget.Used())
			}
			box.Width += 30
			if next := painter.recordBackdrop(d, props, box, bitmap); next == nil || next == scene {
				t.Fatal("stale canvas")
			}
		}
	}
	painter.ReleaseBackdrop(d)
	budget.Limit = 512
	if painter.recordBackdrop(d, BuildProps{DisplayScale: 2}, box, true) != nil || budget.Used() != 0 {
		t.Fatal("over-budget scene retained")
	}
	budget.Limit = maxDeformAtlasBytes
	list := &ui.DisplayList{RasterScale: 2}
	painter.Paint(d, BuildProps{DisplayScale: 2}, list, box, 250*time.Millisecond, time.Second/60, 1)
	if list.ImageDrawCount() != 1 {
		t.Fatal("missing fallback")
	}
	painter.Close()
	if budget.Used() != 0 {
		t.Fatal("budget leak")
	}
}

// Each strip fits on its own. The second must return the first strip's
// reservation even when the outer theme budget has space for both.
func TestDeformAtlasSharesSceneLimit(t *testing.T) {
	ribbon := strings.TrimSuffix(strings.TrimPrefix(ribbonJSON, `{"version":1,"root":`), "}")
	budget := &widget.ImageBudget{Limit: 4 * maxDeformAtlasBytes}
	painter := NewDecorationPainter(nil, budget)
	defer painter.Close()
	for _, count := range []int{1, 2} {
		raw := `{"version":1,"root":{"type":"stack","children":[` + strings.TrimSuffix(strings.Repeat(ribbon+",", count), ",") + `]}}`
		d, err := ParseDecoration([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		scene := painter.recordBackdrop(d, BuildProps{DisplayScale: 1.5}, ui.Rect{Width: 100, Height: 50}, true)
		if count == 1 && (scene == nil || budget.Used() <= maxDeformAtlasBytes/2) || count == 2 && (scene != nil || budget.Used() != 0) {
			t.Fatalf("strips=%d used=%d", count, budget.Used())
		}
		painter.ReleaseBackdrop(d)
	}
}

// Reversed and held poses share texture cells. Every playback retains the
// exact authored endpoint, including non-looping clips.
func TestDeformAtlasTiming(t *testing.T) {
	d, err := ParseDecoration([]byte(strings.Replace(ribbonJSON, `{"at":1000,"progress":1}`, `{"at":400,"progress":1},{"at":600},{"at":1000,"progress":0}`, 1)))
	if err != nil {
		t.Fatal(err)
	}
	p := d.tree.Root.Props.(*PathDeformProps)
	p.Timeline.Elapsed = 275
	a, poses := p.deformAtlas(100, 50, image.Pt(100, 50), maxDeformAtlasBytes)
	if len(a.Frames) != 61 || a.Step != time.Second/60 || a.Offset != 275*time.Millisecond || a.Loop || a.Frames[24] != a.Frames[36] || poses[a.Frames[24]] != 1 || a.Frames[60] != 0 || len(poses) >= len(a.Frames) {
		t.Fatalf("%v %v", a, poses)
	}
	*p.Timeline.Keyframes[3].Progress = .99
	a, poses = p.deformAtlas(100, 50, image.Pt(100, 50), maxDeformAtlasBytes)
	if len(a.Frames) != 61 || poses[a.Frames[60]] != .99 {
		t.Fatal("missing final pose")
	}
	p.Timeline.Loop = true
	a, _ = p.deformAtlas(100, 50, image.Pt(100, 50), maxDeformAtlasBytes)
	if len(a.Frames) != 60 || !a.Loop {
		t.Fatal(a)
	}
	for _, grid := range []image.Point{{X: 4100, Y: 2}, {X: 1000, Y: 500}, {}} {
		if _, poses := p.deformAtlas(100, 50, grid, maxDeformAtlasBytes); len(poses) != 0 {
			t.Fatal("unexpected strip", grid)
		}
	}
	p.Timeline.Paused = true
	if _, poses := p.deformAtlas(100, 50, image.Pt(100, 50), maxDeformAtlasBytes); len(poses) != 0 {
		t.Fatal("paused atlas")
	}
}

// Compare against the retained pose, never the previous clock sample.
// Many tiny changes must eventually generate a new image.
func TestDeformReuseTracksVisiblePose(t *testing.T) {
	for _, art := range []string{deformArtwork(), `{"type":"stack","children":[` + morphArtwork("#884422") + "," + deformArtwork() + "]}"} {
		d, err := ParseDecoration([]byte(`{"version":1,"root":` + art + "}"))
		if err != nil {
			t.Fatal(err)
		}
		p := NewDecorationPainter(nil, nil)
		paint := func(ms int) *ui.Image {
			p.Paint(d, BuildProps{DisplayScale: 2}, &ui.DisplayList{RasterScale: 2}, ui.Rect{Width: 60, Height: 40}, time.Duration(ms)*time.Millisecond, time.Second/60, 1)
			for _, e := range p.view.images.entries {
				return e.image
			}
			return nil
		}
		first := paint(0)
		if first == nil || paint(1) != first || paint(100) == first || len(p.view.images.entries) != 1 {
			t.Fatal("incorrect pose reuse")
		}
		p.Close()
	}
}
