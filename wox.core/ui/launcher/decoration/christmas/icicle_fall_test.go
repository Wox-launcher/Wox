package christmas

import (
	"testing"
	"time"

	"wox/ui/launcher/decoration"
	"wox/ui/launcher/decoration/internal/scenetest"
	ui "wox/ui/runtime"
)

// Exercise complete hide/show cycles against the real scene, including a display
// transition during the fall and an overdue event that must wait for another open.
func TestIcicleFallOnOpen(t *testing.T) {
	s := newSnowfall()
	if _, err := s.Compile(); err != nil {
		t.Fatal(err)
	}
	frame := decoration.Frame{FrameInfo: ui.FrameInfo{Size: ui.Size{Width: 750, Height: 90}, Scale: 1.25}, Density: 1.2, LauncherHeight: 180}
	draw := func(step time.Duration, first bool) decoration.LauncherEdge {
		frame.Elapsed += step
		frame.JustOpened = first
		frame.VisibleDelta = step
		if first {
			frame.VisibleDelta = 0
		}
		return s.Update(frame)
	}
	draw(snowFillTime/2, true)
	intact := draw(snowFillTime, false)
	if s.fall.active || intact.Detail == nil {
		t.Fatal("maturing during an open session should leave the crystal attached")
	}
	if got := draw(24*time.Hour, true); got != intact || !s.fall.active {
		t.Fatal("the first frame after a long absence must show the intact crystal")
	}
	for s.fall.age < icicleSettleTime+icicleCrackTime+icicleDropTime/2 {
		draw(20*time.Millisecond, false)
	}
	midair := draw(0, false)
	if midair.Detail.Bounds().Y <= intact.Size.Height {
		t.Fatalf("tip failed to detach: %+v", midair.Detail.Bounds())
	}
	if resumed := draw(24*time.Hour, true); resumed != midair {
		t.Fatal("reopening mid-fall skipped or replayed visible motion")
	}
	frame.LauncherHeight, frame.Scale = 320, 2
	for s.fall.age < icicleSettleTime+icicleCrackTime+icicleDropTime+icicleShatterTime/2 {
		draw(10*time.Millisecond, false)
	}
	draw(0, false)
	var list ui.DisplayList
	scenetest.RenderForeground(s, &list, frame)
	list.TransformScene(frame.Scale, ui.Point{})
	renderer, err := ui.NewSoftwareRenderer(int(frame.Size.Width*frame.Scale), int(frame.LauncherHeight*frame.Scale))
	if err != nil {
		t.Fatal(err)
	}
	if err := renderer.Render(&list); err != nil {
		t.Fatal(err)
	}
	pixels := renderer.RGBA()
	// The center tip has left its neighbors, and several separate shards are
	// visible close to the resized launcher's floor at the new backing scale.
	rootX := int((s.tip.rect.X + s.tip.rect.Width/2) * frame.Scale)
	if pixels.RGBAAt(rootX, int(intact.Size.Height*frame.Scale*0.7)).A != 0 {
		t.Fatal("the falling tip was also painted in its socket")
	}
	var runs int
	prev := false
	for x := 0; x < pixels.Bounds().Dx(); x++ {
		lit := false
		for y := pixels.Bounds().Dy() - int(34*frame.Scale*frame.Density); y < pixels.Bounds().Dy(); y++ {
			if pixels.RGBAAt(x, y).A > 30 {
				lit = true
				break
			}
		}
		if lit && !prev {
			runs++
		}
		prev = lit
	}
	if runs < 3 {
		t.Fatalf("expected distinct ice shards at impact, got %d runs", runs)
	}
	for range 24 {
		draw(10*time.Millisecond, false)
	}
	if s.fall.active || draw(0, false).Detail != nil {
		t.Fatal("the completed burst should leave only the broken edge")
	}
	half := draw(snowFillTime/2, true).Detail.Bounds()
	if s.fall.active || half.Height <= 0 || half.Height >= s.tip.rect.Height {
		t.Fatalf("expected a partially regrown tip, got %+v", half)
	}
	for range 20 {
		draw(time.Minute, true)
		if s.fall.active {
			t.Fatal("repeated opens bypassed the cooldown")
		}
	}
	draw(s.fall.lastShattered+4*time.Hour-time.Second-frame.Elapsed, true)
	if s.fall.active {
		t.Fatal("opening just before the four-hour cooldown expired triggered a fall")
	}
	draw(time.Second, false)
	if s.fall.active {
		t.Fatal("cooldown expiry alone triggered a fall")
	}
	draw(time.Second, true)
	if !s.fall.active || s.fall.age != 0 {
		t.Fatal("the next eligible open should start one new fall")
	}
}
