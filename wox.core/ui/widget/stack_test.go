package widget

import (
	"math"
	"testing"

	woxui "wox/ui/runtime"
)

func TestStackSizeToFirstChildAndAnchorRightAbove(t *testing.T) {
	stack := Stack{
		SizeToFirstChild: true,
		Children: []StackChild{
			{
				Child: Flex{
					Axis: Vertical,
					Children: []Widget{
						Container{Width: 400, Height: 100},
						Keyed{Key: "table", Child: Container{Width: 300, Height: 60}},
						Container{Width: 400, Height: 80},
					},
				},
			},
			{
				AnchorKey:   "table",
				AnchorGap:   6,
				AnchorRight: true,
				Child:       Container{Width: 120, Height: 30},
			},
		},
	}
	n := stack.layout(context{}, constraints{width: 400, height: math.MaxFloat32})
	if n.bounds.Width != 400 || n.bounds.Height != 240 {
		t.Fatalf("stack bounds = %#v, want 400x240", n.bounds)
	}
	if len(n.children) != 2 {
		t.Fatalf("stack children = %d, want 2", len(n.children))
	}
	overlay := n.children[1].bounds
	// Anchor is at (0, 100, 300, 60); overlay (120x30) should be right-aligned at x=180, above at y=100-6-30=64.
	want := woxui.Rect{X: 180, Y: 64, Width: 120, Height: 30}
	if overlay != want {
		t.Fatalf("overlay bounds = %#v, want %#v", overlay, want)
	}
}

func TestStackAnchorFlipsBelowWhenClippedAtTop(t *testing.T) {
	// Anchor at document top (y=10) has no room above for a 30px overlay + 6px gap.
	stack := Stack{
		SizeToFirstChild: true,
		Children: []StackChild{
			{
				Child: Flex{
					Axis: Vertical,
					Children: []Widget{
						Container{Width: 300, Height: 10},
						Keyed{Key: "target", Child: Container{Width: 280, Height: 50}},
					},
				},
			},
			{
				AnchorKey:   "target",
				AnchorGap:   6,
				AnchorRight: true,
				Child:       Container{Width: 100, Height: 30},
			},
		},
	}
	n := stack.layout(context{}, constraints{width: 300, height: math.MaxFloat32})
	overlay := n.children[1].bounds
	want := woxui.Rect{X: 180, Y: 66, Width: 100, Height: 30}
	if overlay != want {
		t.Fatalf("flipped overlay = %#v, want %#v", overlay, want)
	}
	// Stack bounds should expand to cover the flipped overlay for pointer hit-testing.
	if n.bounds.Height != 96 {
		t.Fatalf("stack height = %g, want 96 to cover flipped overlay", n.bounds.Height)
	}
}

func TestStackAnchorFlipsBelowWhenScrolledToTop(t *testing.T) {
	stack := Stack{
		SizeToFirstChild: true,
		Children: []StackChild{
			{
				Child: Flex{
					Axis: Vertical,
					Children: []Widget{
						Container{Width: 300, Height: 200},
						Keyed{Key: "target", Child: Container{Width: 280, Height: 60}},
						Container{Width: 300, Height: 200},
					},
				},
			},
			{
				AnchorKey:   "target",
				AnchorGap:   6,
				AnchorRight: true,
				Child:       Container{Width: 100, Height: 30},
			},
		},
	}
	// Viewport is [190, 390]; anchor is [200, 260], so above (164) is above minTop (194).
	scroll := &scrollLayoutEnv{offset: 190, viewport: 200}
	n := stack.layout(context{scroll: scroll}, constraints{width: 300, height: math.MaxFloat32})
	overlay := n.children[1].bounds
	want := woxui.Rect{X: 180, Y: 266, Width: 100, Height: 30}
	if overlay != want {
		t.Fatalf("scroll-flipped overlay = %#v, want %#v", overlay, want)
	}
}

func TestStackAnchorPinsInsideVisibleBandForTallAnchor(t *testing.T) {
	stack := Stack{
		SizeToFirstChild: true,
		Children: []StackChild{
			{
				Child: Flex{
					Axis: Vertical,
					Children: []Widget{
						Container{Width: 300, Height: 100},
						Keyed{Key: "tall", Child: Container{Width: 280, Height: 400}},
					},
				},
			},
			{
				AnchorKey:   "tall",
				AnchorGap:   6,
				AnchorRight: true,
				Child:       Container{Width: 100, Height: 30},
			},
		},
	}
	// Viewport is [200, 350] entirely inside anchor [100, 500].
	scroll := &scrollLayoutEnv{offset: 200, viewport: 150}
	n := stack.layout(context{scroll: scroll}, constraints{width: 300, height: math.MaxFloat32})
	overlay := n.children[1].bounds
	// minTop = 200+4 = 204; pinned inside visible anchor band at y=204.
	want := woxui.Rect{X: 180, Y: 204, Width: 100, Height: 30}
	if overlay != want {
		t.Fatalf("pinned overlay = %#v, want %#v", overlay, want)
	}
}

func TestStackAnchorPointerHitTestClicksOverlay(t *testing.T) {
	clicked := false
	host := NewHost(func(woxui.FrameInfo) Widget {
		return ScrollView{
			Width:  300,
			Height: 240,
			Child: Stack{
				SizeToFirstChild: true,
				Children: []StackChild{
					{
						Child: Flex{
							Axis: Vertical,
							Children: []Widget{
								Container{Width: 300, Height: 80},
								Keyed{Key: "table", Child: Container{Width: 280, Height: 60}},
							},
						},
					},
					{
						AnchorKey:   "table",
						AnchorGap:   6,
						AnchorRight: true,
						Child: Gesture{
							ID:    "overlay-btn",
							OnTap: func() { clicked = true },
							Child: Container{Width: 80, Height: 28},
						},
					},
				},
			},
		}
	})
	defer host.Dispose()
	host.AttachServices(&fakeHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 300, Height: 240}, Scale: 1})
	// Overlay is right-aligned to 280px anchor at x=200..280, above y=80 at y=46..74.
	point := woxui.Point{X: 240, Y: 60}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: point})
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: point})
	if !clicked {
		t.Fatal("expected click on anchored floating overlay to trigger OnTap")
	}
}
