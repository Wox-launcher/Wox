//go:build windows

package window

import (
	"bytes"
	"fmt"
	"testing"
	"time"
)

// renderTextFrame renders the list and returns the frame's resource counters and pixels.
func renderTextFrame(t *testing.T, r *nativeRenderer, d *DisplayList) (FrameRendererResourceMetrics, []byte) {
	t.Helper()
	if err := r.render(d, 1.5); err != nil {
		t.Fatal(err)
	}
	stats := r.resourceStats()
	pixels, err := readWindowsOffscreenPixels(r, 256, 96)
	if err != nil {
		t.Fatal(err)
	}
	return stats, pixels
}

// TestWindowsTextLayoutCache proves repeated labels skip shaping without changing pixels, and that
// the cache is released by image-cache clearing and font changes.
func TestWindowsTextLayoutCache(t *testing.T) {
	r, err := newWindowsOffscreenRenderer(256, 96)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.destroy)

	d := &DisplayList{}
	d.Clear(Color{R: 255, G: 255, B: 255, A: 255})
	const label = "Hello 世界 日本語 123"
	d.DrawText(label, Rect{X: 4, Y: 4, Width: 240, Height: 24}, TextStyle{Size: 16}, Color{A: 255})
	d.DrawText(label, Rect{X: 4, Y: 36, Width: 240, Height: 24}, TextStyle{Size: 16, Weight: FontWeightSemibold}, Color{A: 255})

	first, firstPixels := renderTextFrame(t, r, d)
	if first.TextRasterizations != 2 {
		t.Fatalf("first frame text rasterizations = %d, want 2", first.TextRasterizations)
	}
	second, secondPixels := renderTextFrame(t, r, d)
	if second.TextRasterizations != 0 {
		t.Fatalf("second frame text rasterizations = %d, want 0 (layout cache hit)", second.TextRasterizations)
	}
	if !bytes.Equal(firstPixels, secondPixels) {
		t.Fatal("cached text layouts rendered different pixels than fresh layouts")
	}

	if err := r.clearImageCache(); err != nil {
		t.Fatal(err)
	}
	if cleared, _ := renderTextFrame(t, r, d); cleared.TextRasterizations != 2 {
		t.Fatalf("frame after clearImageCache rasterizations = %d, want 2", cleared.TextRasterizations)
	}
	if rewarmed, _ := renderTextFrame(t, r, d); rewarmed.TextRasterizations != 0 {
		t.Fatalf("rewarmed frame rasterizations = %d, want 0", rewarmed.TextRasterizations)
	}

	if err := r.setFontFamily("Consolas"); err != nil {
		t.Fatal(err)
	}
	if changed, _ := renderTextFrame(t, r, d); changed.TextRasterizations != 2 {
		t.Fatalf("frame after setFontFamily rasterizations = %d, want 2", changed.TextRasterizations)
	}
}

// TestWindowsTextLayoutCacheEvictsBeyondBound renders more distinct labels than the cache holds in
// one frame, covering eviction while the frame is open and release when it ends.
func TestWindowsTextLayoutCacheEvictsBeyondBound(t *testing.T) {
	r, err := newWindowsOffscreenRenderer(256, 96)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.destroy)

	d := &DisplayList{}
	d.Clear(Color{R: 255, G: 255, B: 255, A: 255})
	for index := 0; index < 300; index++ {
		d.DrawText(fmt.Sprintf("label %03d", index), Rect{X: 4, Y: float32(index%4) * 20, Width: 200, Height: 18}, TextStyle{Size: 12}, Color{A: 255})
	}
	stats, _ := renderTextFrame(t, r, d)
	if stats.TextRasterizations != 300 {
		t.Fatalf("text rasterizations = %d, want 300 distinct layouts", stats.TextRasterizations)
	}
	for frame := 0; frame < 3; frame++ {
		if err := r.render(d, 1.5); err != nil {
			t.Fatalf("frame %d after eviction: %v", frame, err)
		}
	}
}

// TestWindowsClearRendererCacheCommandChecksFocusEpoch keeps a delayed clear from an earlier hide
// from wiping the warm cache of a later hide.
func TestWindowsClearRendererCacheCommandChecksFocusEpoch(t *testing.T) {
	r, err := newWindowsOffscreenRenderer(256, 96)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.destroy)

	d := &DisplayList{}
	d.Clear(Color{R: 255, G: 255, B: 255, A: 255})
	d.DrawText("epoch label", Rect{X: 4, Y: 4, Width: 240, Height: 24}, TextStyle{Size: 16}, Color{A: 255})
	if stats, _ := renderTextFrame(t, r, d); stats.TextRasterizations != 1 {
		t.Fatalf("warmup rasterizations = %d, want 1", stats.TextRasterizations)
	}

	w := &platformWindow{renderer: r, focus: focusRuntime{epoch: 2}}
	steps := []struct {
		name    string
		visible bool
		epoch   FocusEpoch
		want    int
	}{
		{"stale epoch keeps cache", false, 1, 0},
		{"visible window keeps cache", true, 2, 0},
		{"matching hidden epoch clears cache", false, 2, 1},
	}
	for _, step := range steps {
		w.focus.visible = step.visible
		if result := w.executeCommand(windowCommand{kind: windowCommandClearRendererCache, epoch: step.epoch}); result.err != nil {
			t.Fatalf("%s: %v", step.name, result.err)
		}
		if stats, _ := renderTextFrame(t, r, d); stats.TextRasterizations != step.want {
			t.Fatalf("%s: rasterizations = %d, want %d", step.name, stats.TextRasterizations, step.want)
		}
	}
}

// textInkColumns reports which pixel columns of a rendered row band contain dark ink.
func textInkColumns(pixels []byte, width, top, bottom int) []bool {
	ink := make([]bool, width)
	for y := top; y < bottom; y++ {
		for x := 0; x < width; x++ {
			offset := (y*width + x) * 4
			if pixels[offset+3] > 0 && pixels[offset] < 128 {
				ink[x] = true
			}
		}
	}
	return ink
}

func anyInk(ink []bool, from, to int) bool {
	for x := from; x < to; x++ {
		if ink[x] {
			return true
		}
	}
	return false
}

// TestWindowsTextLayoutCellWidthAlignment proves a fixed-pitch run keeps every glyph in its own
// column, including after runs of blanks, and that the pitch is part of the layout cache key.
func TestWindowsTextLayoutCellWidthAlignment(t *testing.T) {
	const width, height, cell = 360, 48, 8
	r, err := newWindowsOffscreenRenderer(width, height)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.destroy)

	const line = "d-----        2026/12/8     12:54      X"
	scene := func(cellWidth float32) *DisplayList {
		d := &DisplayList{}
		d.Clear(Color{R: 255, G: 255, B: 255, A: 255})
		d.DrawText(line, Rect{X: 0, Y: 4, Width: float32(len(line)) * cell, Height: 20}, TextStyle{Size: 13, Family: FontFamilyMonospace, CellWidth: cellWidth}, Color{A: 255})
		return d
	}
	render := func(d *DisplayList) (FrameRendererResourceMetrics, []bool) {
		if err := r.render(d, 1); err != nil {
			t.Fatal(err)
		}
		stats := r.resourceStats()
		pixels, err := readWindowsOffscreenPixels(r, width, height)
		if err != nil {
			t.Fatal(err)
		}
		return stats, textInkColumns(pixels, width, 0, 30)
	}

	first, ink := render(scene(cell))
	if first.TextRasterizations != 1 {
		t.Fatalf("first rasterizations = %d, want 1", first.TextRasterizations)
	}
	if !anyInk(ink, 14*cell, 15*cell) {
		t.Error("expected the '2' of 2026 in column 14")
	}
	if anyInk(ink, 7*cell, 13*cell) {
		t.Error("blank columns 7-12 must stay empty")
	}
	if !anyInk(ink, 39*cell, 40*cell) {
		t.Error("expected the trailing 'X' in column 39; blanks did not advance by the cell width")
	}
	if second, _ := render(scene(cell)); second.TextRasterizations != 0 {
		t.Errorf("repeat rasterizations = %d, want 0", second.TextRasterizations)
	}
	if natural, _ := render(scene(0)); natural.TextRasterizations != 1 {
		t.Errorf("natural-advance rasterizations = %d, want 1 (CellWidth must be part of the cache key)", natural.TextRasterizations)
	}
}

// TestWindowsRendererDamageCullingSkipsOutsideCommands checks that commands wholly outside the
// native damage rectangle never reach Direct2D while the damaged pixels match a full repaint.
func TestWindowsRendererDamageCullingSkipsOutsideCommands(t *testing.T) {
	const width, height = 256, 96
	damage := Rect{X: 0, Y: 56, Width: width, Height: 30}
	scene := func(withDamage bool) *DisplayList {
		d := &DisplayList{}
		d.Clear(Color{R: 255, G: 255, B: 255, A: 255})
		d.DrawText("outside", Rect{X: 4, Y: 4, Width: 200, Height: 20}, TextStyle{Size: 13}, Color{A: 255})
		d.DrawText("inside", Rect{X: 4, Y: 60, Width: 200, Height: 20}, TextStyle{Size: 13}, Color{A: 255})
		if withDamage {
			d.SetNativeDamage(damage)
		}
		return d
	}
	render := func(withDamage bool) (FrameRendererResourceMetrics, []byte) {
		r, err := newWindowsOffscreenRenderer(width, height)
		if err != nil {
			t.Fatal(err)
		}
		defer r.destroy()
		if err := r.render(scene(withDamage), 1); err != nil {
			t.Fatal(err)
		}
		stats := r.resourceStats()
		pixels, err := readWindowsOffscreenPixels(r, width, height)
		if err != nil {
			t.Fatal(err)
		}
		return stats, pixels
	}

	full, fullPixels := render(false)
	culled, culledPixels := render(true)
	if full.TextRasterizations != 2 || culled.TextRasterizations != 1 {
		t.Fatalf("rasterizations full=%d culled=%d, want 2 and 1", full.TextRasterizations, culled.TextRasterizations)
	}
	for y := int(damage.Y); y < int(damage.Y+damage.Height); y++ {
		row := y * width * 4
		if !bytes.Equal(fullPixels[row:row+width*4], culledPixels[row:row+width*4]) {
			t.Fatalf("damaged row %d differs from a full repaint", y)
		}
	}
}

// TestWindowsTerminalGridFrameCost logs the frame cost of a populated terminal grid drawn one
// glyph per command versus one fixed-pitch run per row, and checks the command counts.
func TestWindowsTerminalGridFrameCost(t *testing.T) {
	const columns, rows, cell, lineHeight = 65, 25, 8, 18
	r, err := newWindowsOffscreenRenderer(columns*cell, rows*lineHeight)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.destroy)
	line := "d-----        2026/12/9     18:06            Wox.Plugin.Draft"
	style := TextStyle{Size: 13, Family: FontFamilyMonospace}
	perGlyph, perRun := &DisplayList{}, &DisplayList{}
	for row := 0; row < rows; row++ {
		y := float32(row * lineHeight)
		for column, glyph := range line {
			if glyph != ' ' {
				perGlyph.DrawText(string(glyph), Rect{X: float32(column * cell), Y: y, Width: cell, Height: lineHeight}, style, Color{A: 255})
			}
		}
		runStyle := style
		runStyle.CellWidth = cell
		perRun.DrawText(line, Rect{X: 0, Y: y, Width: float32(len(line) * cell), Height: lineHeight}, runStyle, Color{A: 255})
	}
	if perRun.TextDrawCount() != rows || perGlyph.TextDrawCount() < rows*30 {
		t.Fatalf("draw counts run=%d glyph=%d", perRun.TextDrawCount(), perGlyph.TextDrawCount())
	}
	timeFrame := func(name string, d *DisplayList) {
		for warm := 0; warm < 2; warm++ {
			if err := r.render(d, 1); err != nil {
				t.Fatal(err)
			}
		}
		start := time.Now()
		for i := 0; i < 5; i++ {
			if err := r.render(d, 1); err != nil {
				t.Fatal(err)
			}
		}
		t.Logf("%s: %v per frame", name, time.Since(start)/5)
	}
	timeFrame("per glyph", perGlyph)
	timeFrame("per row run", perRun)
	perRun.SetNativeDamage(Rect{X: 0, Y: 5 * lineHeight, Width: columns * cell, Height: lineHeight})
	timeFrame("per row run, one damaged row", perRun)
}
