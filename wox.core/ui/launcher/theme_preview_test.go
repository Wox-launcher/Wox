//go:build darwin || windows

package launcher

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"strings"
	"testing"
	"wox/common"
)

// A private bitmap must keep the complete exterior, real glyphs and
// identical animation phases across independent requests at fractional DPI.
func TestThemeBitmap(t *testing.T) {
	data, err := os.ReadFile("testdata/glacier-rim.json")
	if err != nil {
		t.Fatal(err)
	}
	theme := parseThemeMotionExample(t, data)
	for _, state := range []common.PreviewState{common.PreviewIdle, common.PreviewSearching, common.PreviewActions, common.PreviewPane} {
		opts := common.ThemePreviewOptions{State: state, Width: 640, Scale: 1.25, TimeMs: 300, Seed: 91}
		first, err := RenderThemePreview(context.Background(), theme, opts)
		if err != nil {
			t.Fatal(err)
		}
		second, err := RenderThemePreview(context.Background(), theme, opts)
		if err != nil || !bytes.Equal(first.PNG, second.PNG) {
			t.Fatalf("unstable snapshot %s: %v", state, err)
		}
		img, err := png.Decode(bytes.NewReader(first.PNG))
		if err != nil || img.Bounds().Dx() != 830 || img.Bounds().Dy() != first.Height {
			t.Fatalf("dimensions: %d x %d, %v", first.Width, first.Height, err)
		}
		if _, _, _, a := img.At(6, first.Height/2).RGBA(); a == 0 {
			t.Fatal("missing left strip")
		}
	}
}

// Repeated requests seek directly to the same choice. A different time
// moves the visible clip, while reduced motion leaves the strips empty.
func TestThemePreviewMotion(t *testing.T) {
	theme := parseThemeMotionExample(t, []byte(strings.Replace(orbitScene, "#ffffff", "#101820", 1)))
	o := common.ThemePreviewOptions{State: common.PreviewIdle, Width: 400, Scale: 1.5, TimeMs: 100}
	render := func() []byte {
		out, err := RenderThemePreview(context.Background(), theme, o)
		if err != nil {
			t.Fatal(err)
		}
		for _, issue := range out.Diagnostics {
			if issue.Code == common.PreviewLowContrast && issue.Value < 4.5 {
				return out.PNG
			}
		}
		t.Fatalf("missing contrast diagnostic: %+v", out.Diagnostics)
		return nil
	}
	o.ReducedMotion = true
	still := render()
	o.ReducedMotion = false
	var active, idle bool
	for o.Seed = 0; o.Seed < 32 && !(active && idle); o.Seed++ {
		frame := render()
		if bytes.Equal(still, frame) {
			idle = true
			continue
		}
		if !bytes.Equal(frame, render()) {
			t.Fatal("same time and seed produced different frames")
		}
		o.TimeMs += 250
		if bytes.Equal(frame, render()) {
			t.Fatal("exterior path did not move")
		}
		o.TimeMs -= 250
		active = true
	}
	if !idle || !active {
		t.Fatal("expected both weighted alternatives", idle, active)
	}
}

// Compare a moving mark at the same logical time on two selected rows.
// Rebuilding from the final selection alone would restart a Restart rule.
// Compare the same authored marker across query boundaries and row changes.
// Checking pixels catches clock resets even if the final selection is correct.
func TestPreviewReplay(t *testing.T) {
	data, err := os.ReadFile("../../../.agents/skills/wox-theme-creator/examples/continuity.json")
	if err != nil {
		t.Fatal(err)
	}
	render := func(input []byte, o common.ThemePreviewOptions) common.ThemePreviewResult {
		r, err := RenderThemePreview(context.Background(), parseThemeMotionExample(t, input), o)
		if err != nil {
			t.Fatal(err)
		}
		if !r.Replay {
			t.Fatal("missing replay acknowledgement")
		}
		return r
	}
	mark := func(r common.ThemePreviewResult) (int, int) {
		img, err := png.Decode(bytes.NewReader(r.PNG))
		if err != nil {
			t.Fatal(err)
		}
		for y := 0; y < img.Bounds().Dy(); y++ {
			for x := 0; x < img.Bounds().Dx(); x++ {
				c, g, b, _ := img.At(x, y).RGBA()
				if c>>8 == 247 && g>>8 == 153 && b>>8 == 100 {
					return x, y
				}
			}
		}
		return -1, -1
	}
	o := common.ThemePreviewOptions{Width: 720, Scale: 1, State: common.PreviewWidgets, TimeMs: 1750, Events: []common.ThemePreviewEvent{{Action: common.PreviewShow}, {At: 500, Action: common.PreviewQuery, Text: "demo"}}}
	a := render(data, o)
	x, y := mark(a)
	index := 2
	o.Events = append(o.Events, common.ThemePreviewEvent{At: 1750, Action: common.PreviewSelect, Index: &index})
	b := render(data, o)
	u, v := mark(b)
	if x < 0 || x != u || v <= y {
		t.Fatalf("expected continuous motion across rows: %d,%d to %d,%d", x, y, u, v)
	}
	if !bytes.Equal(b.PNG, render(data, o).PNG) {
		t.Fatal("replay not deterministic")
	}
	restart := bytes.Replace(data, []byte("Continue"), []byte("Restart"), 1)
	if x, _ := mark(render(restart, o)); x >= 0 {
		t.Fatal("selection did not restart delayed clip")
	}
	o.Events = append(o.Events, common.ThemePreviewEvent{At: 1900, Action: common.PreviewClear})
	if !bytes.Equal(b.PNG, render(data, o).PNG) {
		t.Fatal("future event affected frame")
	}
	o.TimeMs = 1900
	cards := render(data, o)
	home := o
	home.TimeMs = 500
	if x, y := mark(cards); x < 0 || y >= 60 || cards.Height < 246 {
		t.Errorf("clear did not restore homepage %d,%d", x, y)
	}
	home.Events = []common.ThemePreviewEvent{{Action: common.PreviewShow}}
	idle := render(data, home)
	if !bytes.Equal(cards.PNG, idle.PNG) {
		t.Errorf("clear did not resume the paused pose immediately")
	}
	home.TimeMs = 0
	if bytes.Equal(idle.PNG, render(data, home).PNG) {
		t.Fatal("idle marker never moved")
	}
	home.TimeMs = 500
	home.Events = append(home.Events, common.ThemePreviewEvent{At: 500, Action: common.PreviewCompose, Text: "sh"})
	if x, _ := mark(render(data, home)); x >= 0 {
		t.Fatal("composition did not hide the idle marker immediately")
	}
	o.ReducedMotion = true
	o.TimeMs = 1750
	if x, _ := mark(render(data, o)); x >= 0 {
		t.Fatal("motion played with reduced motion enabled")
	}
}

// Exercise selection with no input and restore the exact home layout on Clear.
func TestPreviewReplayHomepageLayouts(t *testing.T) {
	i := 1
	for _, state := range []common.PreviewState{common.PreviewIdle, common.PreviewWidgets, common.PreviewHomeResults, common.PreviewHomeMixed} {
		cards := state == common.PreviewWidgets || state == common.PreviewHomeMixed
		results := state == common.PreviewHomeResults || state == common.PreviewHomeMixed
		o := common.ThemePreviewOptions{Width: 800, Scale: 1, State: state, TimeMs: 1000, Events: []common.ThemePreviewEvent{{Action: common.PreviewShow}}}
		if results {
			o.Events = append(o.Events, common.ThemePreviewEvent{At: 50, Action: common.PreviewSelect, Index: &i}, common.ThemePreviewEvent{At: 80, Action: common.PreviewOpenActions}, common.ThemePreviewEvent{At: 85, Action: common.PreviewCloseActions})
		}
		o.Events = append(o.Events, common.ThemePreviewEvent{At: 100, Action: common.PreviewCompose, Text: "sh"}, common.ThemePreviewEvent{At: 120, Action: common.PreviewQuery, Text: "doc"}, common.ThemePreviewEvent{At: 300, Action: common.PreviewClear})
		if err := o.Validate(); err != nil {
			t.Fatal(err)
		}
		for _, f := range previewFrames(uiPalette{}, o) {
			searching := f.at >= 100 && f.at < 300
			if (f.demo.Query != "") != searching || (f.demo.HomepageRow != nil) != (cards && !searching) || (f.selected != "") != (results || searching) || (f.demo.ActionProgress > 0) != (f.at == 80) {
				t.Fatalf("%s at %d: query=%q selected=%q cards=%t", state, f.at, f.demo.Query, f.selected, f.demo.HomepageRow != nil)
			}
		}
	}
}
