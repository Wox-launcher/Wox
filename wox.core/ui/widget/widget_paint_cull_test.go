package widget

import (
	"testing"

	woxui "wox/ui/runtime"
)

type cullTestBoundaryProps struct {
	id string
}

func (p cullTestBoundaryProps) Equal(other cullTestBoundaryProps) bool {
	return p == other
}

func TestDrawCulledSkipsOffscreenScrolledChildren(t *testing.T) {
	painted := make([]int, 0, 5)
	offset := float32(150)
	host := NewHost(func(woxui.FrameInfo) Widget {
		children := make([]Widget, 0, 5)
		for i := 0; i < 5; i++ {
			idx := i
			children = append(children, Painter{
				Width: 100, Height: 60,
				Paint: func(_ *woxui.DisplayList, _ woxui.Rect) {
					painted = append(painted, idx)
				},
			})
		}
		return ScrollView{
			Width: 100, Height: 100, ContentHeight: 300, Offset: offset,
			Child: Flex{Axis: Vertical, Children: children},
		}
	})
	defer host.Dispose()
	host.AttachServices(&fakeHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 100, Height: 100}, Scale: 1})

	// Offset 150 with viewport 100 covers [150, 250]: items 2 ([120,180]), 3 ([180,240]), 4 ([240,300]).
	if len(painted) != 3 || painted[0] != 2 || painted[1] != 3 || painted[2] != 4 {
		t.Fatalf("painted items = %v, want [2 3 4]", painted)
	}
}

func TestDrawCulledKeepsOverflowTransformAndSnapshotSubtrees(t *testing.T) {
	var transformPainted, snapshotPainted bool
	host := NewHost(func(woxui.FrameInfo) Widget {
		return ScrollView{
			Width: 100, Height: 100, ContentHeight: 340,
			Child: Stack{
				Width: 100, Height: 340,
				Children: []StackChild{
					{
						Left: 0, Top: 120,
						Child: BoxShadow{
							Sigma: 20, Offset: woxui.Point{Y: -10}, Color: woxui.Color{A: 128},
							Child: Container{Width: 40, Height: 20},
						},
					},
					{
						Left: 0, Top: 200,
						Child: Transform{
							Matrix: woxui.TranslationTransform(0, -150),
							Child:  Painter{Width: 40, Height: 20, Paint: func(_ *woxui.DisplayList, _ woxui.Rect) { transformPainted = true }},
						},
					},
					{
						Left: 0, Top: 300,
						Child: CapturePaint{
							OnCapture: func(*woxui.PaintSnapshot) {},
							Child:     Painter{Width: 40, Height: 20, Paint: func(_ *woxui.DisplayList, _ woxui.Rect) { snapshotPainted = true }},
						},
					},
				},
			},
		}
	})
	defer host.Dispose()
	host.AttachServices(&fakeHostServices{})
	list := &woxui.DisplayList{RasterScale: 1}
	host.Frame(list, woxui.FrameInfo{Size: woxui.Size{Width: 100, Height: 100}, Scale: 1})

	// Only the shadow reaches the clip. Its offscreen child can be culled independently.
	renderer, err := woxui.NewSoftwareRenderer(100, 100)
	if err != nil {
		t.Fatal(err)
	}
	if err := renderer.Render(list); err != nil {
		t.Fatal(err)
	}
	if renderer.RGBA().RGBAAt(20, 98).A == 0 {
		t.Fatal("visible shadow was culled")
	}
	if !transformPainted {
		t.Fatal("transformed child was culled")
	}
	if !snapshotPainted {
		t.Fatal("CapturePaint child was culled")
	}
}

func TestViewportSlotInsideCachedBoundaryStillUpdatesOnScroll(t *testing.T) {
	var seen []bool
	offset := float32(0)
	host := NewHost(func(woxui.FrameInfo) Widget {
		return ScrollView{
			Width: 100, Height: 100, ContentHeight: 400, Offset: offset,
			Child: Boundary[cullTestBoundaryProps]{
				Key:   "vp-boundary",
				Props: cullTestBoundaryProps{id: "doc"},
				Build: func(cullTestBoundaryProps) Widget {
					return Flex{
						Axis: Vertical,
						Children: []Widget{
							Container{Width: 100, Height: 250},
							ViewportSlot{
								Key:      "vp-slot",
								Overscan: -1,
								Build: func(visible bool, _ float32) (Widget, float32) {
									seen = append(seen, visible)
									return Container{Width: 100, Height: 60}, 0
								},
							},
						},
					}
				},
			},
		}
	})
	defer host.Dispose()
	host.AttachServices(&fakeHostServices{})
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 100, Height: 100}, Scale: 1}
	host.Frame(&woxui.DisplayList{}, frame)
	offset = 220
	host.Frame(&woxui.DisplayList{}, frame)
	// Scroll frames hit the Boundary cache; ViewportSlot must still learn it became visible
	// and schedule a rebuild via SetState/Invalidate.
	host.Frame(&woxui.DisplayList{}, frame)
	if len(seen) < 2 || !seen[len(seen)-1] {
		t.Fatalf("ViewportSlot visibility history = %v, want final true", seen)
	}
}
