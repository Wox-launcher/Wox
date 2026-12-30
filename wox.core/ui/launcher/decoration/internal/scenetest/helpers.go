// Package scenetest renders built-in scenes through WoxView in tests and benchmarks.
package scenetest

import (
	"testing"
	"time"

	"wox/ui/launcher/decoration"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/ui/woxview"
)

type SceneFrame struct {
	Edge    decoration.LauncherEdge
	Animate bool
}

// Exercise the same compiled nodes and painter as the launcher in software tests.
func Render(scene decoration.Scene, list *ui.DisplayList, frame decoration.Frame) SceneFrame {
	art, err := scene.Compile()
	if err != nil {
		panic(err)
	}
	edge := scene.Update(frame)
	wait := paintDocument(art.Outer, list, frame.Size, frame.Scale, frame.Elapsed)
	return SceneFrame{edge, wait > 0}
}

// RenderForeground samples the last pose without driving the outer clock.
func RenderForeground(scene decoration.Scene, list *ui.DisplayList, frame decoration.Frame) {
	art, err := scene.Compile()
	if err != nil {
		panic(err)
	}
	paintDocument(art.Foreground, list, ui.Size{Width: frame.Size.Width, Height: frame.LauncherHeight}, frame.Scale, 0)
}

// Actor compiles an isolated subtree once, then samples it solely by clock.
func Actor(t *testing.T, root *woxview.Node, size ui.Size) func(*ui.DisplayList, float64) {
	t.Helper()
	doc, err := woxview.NewDecoration(root)
	if err != nil {
		t.Fatal(err)
	}
	painter := woxview.NewDecorationPainter(nil, nil)
	t.Cleanup(painter.Close)
	return func(list *ui.DisplayList, t float64) {
		painter.Paint(doc, woxview.BuildProps{DisplayScale: 1}, list, ui.Rect{Width: size.Width, Height: size.Height}, time.Duration(t*float64(time.Second)), time.Second/60, 1)
	}
}

// Standalone snapshots have no running theme clock.
func paintDocument(doc *woxview.Decoration, list *ui.DisplayList, size ui.Size, scale float32, elapsed time.Duration) time.Duration {
	painter := woxview.NewDecorationPainter(nil, &widget.ImageBudget{Limit: 16 << 20})
	defer painter.Close()
	return painter.Paint(doc, woxview.BuildProps{DisplayScale: scale}, list, ui.Rect{Width: size.Width, Height: size.Height}, elapsed, time.Second/60, 1)
}

// Measure steady playback separately from compilation and initial layout.
func BenchmarkPlayer(b *testing.B, scene decoration.Scene) func(*ui.DisplayList, decoration.Frame) {
	b.Helper()
	art, err := scene.Compile()
	if err != nil {
		b.Fatal(err)
	}
	painter := woxview.NewDecorationPainter(nil, &widget.ImageBudget{Limit: 16 << 20})
	b.Cleanup(painter.Close)
	return func(list *ui.DisplayList, frame decoration.Frame) {
		scene.Update(frame)
		painter.Paint(art.Outer, woxview.BuildProps{DisplayScale: frame.Scale}, list, ui.Rect{Width: frame.Size.Width, Height: frame.Size.Height}, frame.Elapsed, time.Second/60, 1)
	}
}
