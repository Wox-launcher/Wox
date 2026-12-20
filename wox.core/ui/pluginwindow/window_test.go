package pluginwindow

import (
	"math"
	"runtime"
	"strings"
	"testing"
	"wox/plugin"
	ui "wox/ui/runtime"
	"wox/util/mouse"
	"wox/util/overlay"
)

// TestWindowPresentation preserves overlay defaults and explicit application-window options.
func TestWindowPresentation(t *testing.T) {
	for _, presentation := range []plugin.WindowPresentation{"", plugin.WindowPresentationOverlay} {
		options := plugin.WindowOptions{Presentation: presentation}
		role, err := normalizePresentation(&options)
		if err != nil || role != ui.WindowRoleUtility || options.Focusable != nil || options.Topmost != nil {
			t.Fatalf("overlay defaults changed: %+v, %v", options, err)
		}
	}
	options := plugin.WindowOptions{Presentation: plugin.WindowPresentationWindow}
	role, err := normalizePresentation(&options)
	if err != nil || role != ui.WindowRoleApplication || !boolValue(options.Focusable, false) || boolValue(options.Topmost, true) {
		t.Fatalf("application defaults: %+v, %v", options, err)
	}
	yes, no := true, false
	options.Focusable, options.Topmost = &no, &yes
	if _, err := normalizePresentation(&options); err != nil || *options.Focusable || !*options.Topmost {
		t.Fatal("explicit options overwritten")
	}
	if _, err := normalizePresentation(&plugin.WindowOptions{Presentation: "unknown"}); err == nil {
		t.Fatal("accepted unknown presentation")
	}
}

// TestWindowInputValidation checks untrusted geometry and content before native allocation.
func TestWindowInputValidation(t *testing.T) {
	for _, value := range []float64{0, -1, math.NaN(), math.Inf(1), 16385} {
		if validateGeometry(value, 100, plugin.WindowAnchorCenter, 0, 0) == nil {
			t.Fatalf("accepted width %v", value)
		}
	}
	if validateGeometry(360, 160, plugin.WindowAnchorCenter, -500, -80) != nil {
		t.Fatal("negative desktop offsets rejected")
	}
	if validateGeometry(360, 160, "unknown", 0, 0) == nil {
		t.Fatal("accepted unknown anchor")
	}
	if _, err := prepareContent(plugin.WindowContent{Type: plugin.WindowContentWoxView, Data: "https://example.com"}); err == nil {
		t.Fatal("accepted unsupported content")
	}
	if _, err := prepareContent(plugin.WindowContent{Type: plugin.WindowContentWoxView, Data: strings.Repeat("x", 4*1024*1024+1)}); err == nil {
		t.Fatal("accepted oversized content")
	}
	if _, err := prepareContent(plugin.WindowContent{Type: plugin.WindowContentWoxView, Data: `{"version":1,"root":{"type":"div"}}`}); err == nil {
		t.Fatal("accepted invalid woxview tree")
	}
}

// TestWoxViewUpdateValidation rejects malformed documents before dispatching to the UI thread.
func TestWoxViewUpdateValidation(t *testing.T) {
	if (&session{}).UpdateContent(plugin.WindowContentUpdateOption{Data: "{"}) == nil {
		t.Fatal("accepted malformed update")
	}
}

// TestWindowOnlyAcceptsWoxView rejects former shorthand content before native allocation or mutation.
func TestWindowOnlyAcceptsWoxView(t *testing.T) {
	for _, data := range []string{"", "plain text", "# Markdown", "<p>HTML</p>", `{"html":"<p>HTML</p>"}`} {
		t.Run(data, func(t *testing.T) {
			content := plugin.WindowContent{Type: plugin.WindowContentWoxView, Data: data}
			if _, err := Create("invalid", plugin.CreateWindowOption{Content: content}, nil); err == nil {
				t.Fatal("created window with non-WoxView content")
			}
			s := &session{document: "current", sequence: 7}
			if s.SetContent(content) == nil || s.UpdateContent(plugin.WindowContentUpdateOption{Data: data}) == nil {
				t.Fatal("accepted non-WoxView replacement or update")
			}
			if s.document != "current" || s.sequence != 7 {
				t.Fatal("invalid content mutated the document")
			}
		})
	}
}

// TestWindowRejectsUnsupportedContentTypes checks the discriminator even with a valid WoxView payload.
func TestWindowRejectsUnsupportedContentTypes(t *testing.T) {
	for _, kind := range []plugin.WindowContentType{"", "text", "markdown", "html", "unknown"} {
		t.Run(string(kind), func(t *testing.T) {
			content := plugin.WindowContent{Type: kind, Data: `{"version":1,"root":{"type":"text","props":{"text":"hello"}}}`}
			if _, err := Create("invalid", plugin.CreateWindowOption{Content: content}, nil); err == nil || err.Error() != "unsupported window content type" {
				t.Fatalf("unexpected creation result: %v", err)
			}
			if err := (&session{}).SetContent(content); err == nil || err.Error() != "unsupported window content type" {
				t.Fatalf("unexpected replacement result: %v", err)
			}
		})
	}
}

func TestUpdateRejectsStaleDocumentAndSequence(t *testing.T) {
	s := &session{document: "new", sequence: 3}
	for _, o := range []plugin.WindowContentUpdateOption{
		{DocumentID: "old", Sequence: 4}, {DocumentID: "new", Sequence: 3}, {DocumentID: "new", Sequence: 0},
	} {
		if s.validateUpdate(o) == nil {
			t.Fatalf("accepted stale update %+v", o)
		}
	}
	if err := s.validateUpdate(plugin.WindowContentUpdateOption{DocumentID: "new", Sequence: 4}); err != nil {
		t.Fatal(err)
	}
}

func TestWindowCenterInWorkArea(t *testing.T) {
	area := ui.Rect{X: -1600, Y: -100, Width: 1600, Height: 860}
	if !windowCenterInWorkArea(ui.Rect{X: -1000, Y: 100, Width: 200, Height: 100}, area) || windowCenterInWorkArea(ui.Rect{X: 100, Y: 100, Width: 200, Height: 100}, area) {
		t.Fatal("display containment did not use logical desktop coordinates")
	}
}

func TestHideChromeDoesNotChangeClosePermission(t *testing.T) {
	hidden := true
	s := session{options: plugin.WindowOptions{HideChrome: &hidden}}
	if s.chromeHeight() != 0 {
		t.Fatal("hidden chrome reserved space")
	}
	s.options.HideChrome = nil
	if s.chromeHeight() != 30 {
		t.Fatal("default chrome was not restored")
	}
}

// A two-pane window can raise its width floor and later release either dimension.
func TestWindowMinimumSize(t *testing.T) {
	width, zero := 716.0, 0.0
	size, err := minimumSize(&width, &zero)
	if err != nil || size.Width != 716 || size.Height != 0 {
		t.Fatalf("unexpected minimum: %+v, %v", size, err)
	}
	if size, err = minimumSize(nil, nil); err != nil || size != (ui.Size{}) {
		t.Fatalf("windows without resize limits changed: %+v, %v", size, err)
	}
	for _, invalid := range []float64{-1, 16385, math.NaN(), math.Inf(1)} {
		if _, err := minimumSize(&width, &invalid); err == nil {
			t.Errorf("accepted minimum height %v", invalid)
		}
	}
}

func TestFocusableOverlayPresentationPreservesTopmostAndRole(t *testing.T) {
	yes := true
	options := plugin.WindowOptions{
		Presentation: plugin.WindowPresentationOverlay,
		Focusable:    &yes,
		Topmost:      &yes,
	}
	role, err := normalizePresentation(&options)
	if err != nil {
		t.Fatalf("normalizePresentation failed: %v", err)
	}
	if role != ui.WindowRoleUtility || !boolValue(options.Focusable, false) || !boolValue(options.Topmost, false) {
		t.Fatalf("unexpected focusable overlay options: role=%v options=%+v", role, options)
	}
}

func TestSessionHandleKeyCloseShortcuts(t *testing.T) {
	primary := ui.KeyModifierControl
	if runtime.GOOS == "darwin" {
		primary = ui.KeyModifierMeta
	}

	s := &session{}
	closed := 0
	closeWindow := func() error {
		closed++
		return nil
	}

	if !s.handleKey(ui.KeyEvent{Key: "w", Modifiers: primary, Down: true}, closeWindow) || closed != 1 {
		t.Fatalf("expected primary+w to close window once, closed=%d", closed)
	}
	if !s.handleKey(ui.KeyEvent{Key: "w", Modifiers: primary, Down: true, Repeat: true}, closeWindow) || closed != 1 {
		t.Fatalf("expected repeated primary+w to be consumed without closing again, closed=%d", closed)
	}
	if s.handleKey(ui.KeyEvent{Key: "w", Modifiers: primary, Down: false}, closeWindow) || closed != 1 {
		t.Fatalf("expected key up primary+w not to close window, closed=%d", closed)
	}
	if s.handleKey(ui.KeyEvent{Key: "w", Modifiers: primary, Down: true, Composing: true}, closeWindow) || closed != 1 {
		t.Fatalf("expected composing primary+w not to close window, closed=%d", closed)
	}
	if s.handleKey(ui.KeyEvent{Key: "w", Modifiers: primary | ui.KeyModifierShift, Down: true}, closeWindow) || closed != 1 {
		t.Fatalf("expected primary+shift+w not to close window, closed=%d", closed)
	}
	if s.handleKey(ui.KeyEvent{Key: ",", Modifiers: primary, Down: true}, closeWindow) || closed != 1 {
		t.Fatalf("expected primary+, not to close window, closed=%d", closed)
	}
	if !s.handleKey(ui.KeyEvent{Key: ui.KeyEscape, Down: true}, closeWindow) || closed != 2 {
		t.Fatalf("expected escape to close window, closed=%d", closed)
	}
	if s.handleKey(ui.KeyEvent{Key: ui.KeyEscape, Down: true, Composing: true}, closeWindow) || closed != 2 {
		t.Fatalf("expected composing escape not to close window, closed=%d", closed)
	}

	no := false
	nonClosable := &session{options: plugin.WindowOptions{Closable: &no}}
	if nonClosable.handleKey(ui.KeyEvent{Key: "w", Modifiers: primary, Down: true}, closeWindow) || closed != 2 {
		t.Fatalf("expected primary+w not to close non-closable window, closed=%d", closed)
	}
	if nonClosable.handleKey(ui.KeyEvent{Key: ui.KeyEscape, Down: true}, closeWindow) || closed != 2 {
		t.Fatalf("expected escape not to close non-closable window, closed=%d", closed)
	}
}

func TestWindowAnchorCursorValidationAndPlacement(t *testing.T) {
	if err := validateGeometry(420, 180, plugin.WindowAnchorCursor, 18, 18); err != nil {
		t.Fatalf("validateGeometry rejected cursor anchor: %v", err)
	}

	origCursor := cursorPosition
	t.Cleanup(func() { cursorPosition = origCursor })

	area := ui.Rect{X: 0, Y: 0, Width: 1200, Height: 800}
	s := &session{
		options: plugin.WindowOptions{Anchor: plugin.WindowAnchorCursor},
		placement: overlay.WindowOptions{
			Width:    420,
			Height:   180,
			Anchor:   overlay.AnchorTopLeft,
			OffsetX:  18,
			OffsetY:  18,
			WorkArea: &area,
		},
	}

	// Normal placement near cursor.
	cursorPosition = func() (mouse.Point, bool) { return mouse.Point{X: 200, Y: 150}, true }
	_, got := s.resolvePlacementBounds(ui.Rect{}, false)
	if got.X != 218 || got.Y != 168 || got.Width != 420 || got.Height != 180 || !s.absolutePlacement {
		t.Fatalf("unexpected cursor bounds: %+v abs=%v", got, s.absolutePlacement)
	}

	// Clamped inside right/bottom edge.
	cursorPosition = func() (mouse.Point, bool) { return mouse.Point{X: 1100, Y: 750}, true }
	_, got = s.resolvePlacementBounds(ui.Rect{}, false)
	if got.X != 780 || got.Y != 620 {
		t.Fatalf("expected edge-clamped bounds (780,620), got (%v,%v)", got.X, got.Y)
	}

	// Relative offsets are not mutated across calls.
	if s.placement.OffsetX != 18 || s.placement.OffsetY != 18 {
		t.Fatalf("relative offsets mutated: (%v,%v)", s.placement.OffsetX, s.placement.OffsetY)
	}

	// Size-only update preserves position.
	current := ui.Rect{X: 300, Y: 250, Width: 420, Height: 180}
	s.placement.Height = 260
	_, got = s.resolvePlacementBounds(current, true)
	if got.X != 300 || got.Y != 250 || got.Height != 260 {
		t.Fatalf("preserve=true moved window: %+v", got)
	}

	// Unavailable cursor falls back to center.
	cursorPosition = func() (mouse.Point, bool) { return mouse.Point{}, false }
	_, got = s.resolvePlacementBounds(ui.Rect{}, false)
	wantX := (area.Width - 420) / 2
	wantY := (area.Height - 260) / 2
	if got.X != wantX || got.Y != wantY || s.absolutePlacement {
		t.Fatalf("expected centered fallback (%v,%v) abs=false, got (%v,%v) abs=%v", wantX, wantY, got.X, got.Y, s.absolutePlacement)
	}
}
