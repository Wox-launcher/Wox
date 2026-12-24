package preview

import (
	"testing"

	"wox/plugin/system/shell/interactive"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func TestTerminalOutputExposesCopyActions(t *testing.T) {
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return ShellPreviewView(ShellPreviewProps{
			Width: 240, Height: 180, CellWidth: 8, CellHeight: 16,
			SessionKey: "s",
			Frame: &interactive.Frame{
				Size:     interactive.Size{Columns: 30, Rows: 10},
				FullText: "hello output",
				Exited:   true,
				ReadOnly: true,
			},
			OnCopy: func() {}, OnSelectAll: func() {},
		})
	})
	host.AttachServices(terminalPreviewHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 240, Height: 180}, PixelSize: woxui.PixelSize{Width: 240, Height: 180}, Scale: 1})
	var found bool
	for _, node := range host.Snapshot().Tree.Nodes {
		if node.AutomationID != "launcher.preview.terminal.output" {
			continue
		}
		found = true
		if !node.HasTextSelection || node.Value != "hello output" {
			t.Fatalf("output semantics = %#v", node)
		}
		if !containsAction(node.Actions, woxui.AccessibilityActionCopy) || !containsAction(node.Actions, woxui.AccessibilityActionSelectAll) {
			t.Fatalf("output actions = %v", node.Actions)
		}
	}
	if !found {
		t.Fatal("terminal output semantics missing")
	}
}

func TestShellPreviewViewOmitsFooterWhenBarHeightZero(t *testing.T) {
	view := ShellPreviewView(ShellPreviewProps{
		Width: 320, Height: 240, Padding: 8, BarHeight: 0, CellWidth: 8, CellHeight: 16,
		SessionKey: "s", Footer: woxwidget.Text{Value: "Esc to return"},
		Frame: &interactive.Frame{Size: interactive.Size{Columns: 38, Rows: 14}, FullText: "prompt"},
	}).(woxwidget.Stack)
	if len(view.Children) != 1 {
		t.Fatalf("expected only terminal grid when BarHeight is 0, got %d stack children", len(view.Children))
	}
}

// renderTerminalToolbar exercises the real focus and semantic nodes after layout.
func renderTerminalToolbar(t *testing.T, p ShellOutputToolbarProps) (map[string]woxui.AccessibilityNode, float32) {
	t.Helper()
	toolbar, height := ShellOutputToolbar(p)
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return toolbar })
	host.AttachServices(terminalPreviewHostServices{})
	defer host.Dispose()
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: p.Width, Height: height}, PixelSize: woxui.PixelSize{Width: int(p.Width * 2), Height: int(height * 2)}, Scale: 2})
	snapshot := host.Snapshot()
	if len(snapshot.Diagnostics) != 0 {
		t.Fatalf("layout diagnostics: %v", snapshot.Diagnostics)
	}
	nodes := map[string]woxui.AccessibilityNode{}
	for _, node := range snapshot.Tree.Nodes {
		if node.AutomationID == "" {
			continue
		}
		if node.Bounds.X < 0 || node.Bounds.Y < 0 || node.Bounds.X+node.Bounds.Width > p.Width || node.Bounds.Y+node.Bounds.Height > height {
			t.Fatalf("%s beyond %.0fx%.0f: %+v", node.AutomationID, p.Width, height, node.Bounds)
		}
		nodes[node.AutomationID] = node
	}
	return nodes, height
}

func terminalToolbarFixture() ShellOutputToolbarProps {
	return ShellOutputToolbarProps{
		Width: 481, SessionID: "s", Status: "completed", StatusLabel: "Success",
		Labels: ShellOutputLabels{Find: "Find", FindInOutput: "Find in terminal", Matches: "Matches", NoMatches: "No matches", Previous: "Previous", Next: "Next", MatchCase: "Match case", Close: "Close", Fullscreen: "Fullscreen"},
	}
}

func TestShellOutputToolbarHidesPreviewOnlyActions(t *testing.T) {
	p := terminalToolbarFixture()
	p.HideActions = true
	if got, h := ShellOutputToolbar(p); got != nil || h != 0 {
		t.Fatal("preview-only shell reserved an idle footer")
	}
	p.SearchOpen = true
	nodes, h := renderTerminalToolbar(t, p)
	if h != 36 || nodes["terminal-search-input-s"].Label != p.Labels.FindInOutput || nodes["terminal-fullscreen-s"].AutomationID != "" || nodes["launcher.preview.terminal.status"].AutomationID != "" {
		t.Fatalf("preview-only Find: %v, %v", h, nodes)
	}
	p.SearchOpen, p.ShowStatus = false, true
	nodes, _ = renderTerminalToolbar(t, p)
	if nodes["launcher.preview.terminal.status"].Value != p.Status || nodes["terminal-search-open-s"].AutomationID != "" || nodes["terminal-fullscreen-s"].AutomationID != "" {
		t.Fatalf("preview-only status: %+v", nodes)
	}
}

func TestShellOutputToolbarTruncatesLongStatusWithoutOverflow(t *testing.T) {
	p := terminalToolbarFixture()
	p.ShowStatus = true
	p.StatusLabel = "Esc returns to query · Shift+Esc sends Esc to terminal"
	p.ReopenLabel = "Reopen Shell"
	p.OnReopen = func() {}
	nodes, h := renderTerminalToolbar(t, p)
	if h != 36 || nodes["shell-interactive-open"].Label != p.ReopenLabel || nodes["launcher.preview.terminal.status"].Label != p.StatusLabel {
		t.Fatal("missing status or recovery action")
	}
	p.SearchOpen = true
	search, expanded := renderTerminalToolbar(t, p)
	if expanded != 68 || search["shell-interactive-open"].Label != p.ReopenLabel || search["terminal-search-open-s"].AutomationID != "" {
		t.Fatal("Find must preserve recovery without repeating the opener")
	}
}

func TestShellOutputToolbarSearchStates(t *testing.T) {
	p := terminalToolbarFixture()
	p.ShowStatus = true
	idle, h := renderTerminalToolbar(t, p)
	p.ShowStatus, p.SearchOpen = false, true
	for _, tc := range []struct {
		query          string
		matches, index int
		want           string
	}{
		{"", 0, -1, ""}, {"  ", 2, 1, ""}, {"absent", 0, -1, "No matches"}, {"hit", 2, 1, "2/2"},
	} {
		p.SearchText, p.MatchCount, p.MatchIndex = tc.query, tc.matches, tc.index
		p.CaseSensitive = tc.query != ""
		nodes, searchHeight := renderTerminalToolbar(t, p)
		if h != searchHeight || idle["terminal-fullscreen-s"].Bounds != nodes["terminal-fullscreen-s"].Bounds || idle["terminal-search-open-s"].Bounds != nodes["terminal-search-close-s"].Bounds {
			t.Fatal("Find moved the fullscreen or close targets")
		}
		if nodes["launcher.preview.terminal.search.match-count"].Value != tc.want || nodes["terminal-search-case-s"].Selected != p.CaseSensitive {
			t.Fatalf("incorrect search feedback for %q", tc.query)
		}
		for _, id := range []string{"terminal-search-previous-s", "terminal-search-next-s"} {
			n := nodes[id]
			enabled := tc.want == "2/2"
			if n.AutomationID == "" || n.Enabled != enabled || containsAction(n.Actions, woxui.AccessibilityActionActivate) != enabled {
				t.Fatalf("navigation for %q: %+v", tc.query, n)
			}
		}
	}
}

func TestShellOutputToolbarReflowsLargeCounts(t *testing.T) {
	p := terminalToolbarFixture()
	p.SearchOpen, p.SearchText, p.MatchCount = true, "hit", 12345
	for _, density := range []float32{0.9, 1, 1.1, 1.2} {
		p.Theme.Controls.DensityScale = density
		size, gap := p.Theme.Controls.Scaled(28), p.Theme.Controls.Scaled(4)
		for _, width := range []float32{256, 560} {
			p.Width = width
			p.MatchIndex = 0
			first, _ := renderTerminalToolbar(t, p)
			p.MatchIndex = 12343
			last, h := renderTerminalToolbar(t, p)
			input := last["terminal-search-input-s"].Bounds
			count := last["launcher.preview.terminal.search.match-count"]
			closeButton := last["terminal-search-close-s"].Bounds
			if count.Value != "12344/12345" || count.Bounds.Width < 11*p.Theme.Controls.Scaled(11)/2 || input != first["terminal-search-input-s"].Bounds || closeButton.Width != size || closeButton.Height != input.Height {
				t.Fatalf("width %v density %v: field %+v count %+v close %+v", width, density, input, count, closeButton)
			}
			if width == 256 && (h != 2*size+3*gap || closeButton.Y < input.Y+input.Height) || width == 560 && (h != size+2*gap || closeButton.Y != input.Y) {
				t.Fatalf("width %v, density %v: unexpected Find height %v", width, density, h)
			}
		}
	}
}

func TestShellOutputToolbarFitsNarrowPanel(t *testing.T) {
	p := terminalToolbarFixture()
	p.Theme.Controls.DensityScale = 1.2
	p.SearchOpen, p.SearchText, p.MatchCount, p.Width = true, "hit", 3, 150
	nodes, _ := renderTerminalToolbar(t, p)
	var right float32
	for _, id := range []string{"terminal-search-previous-s", "terminal-search-next-s", "terminal-search-case-s", "terminal-search-close-s", "terminal-fullscreen-s"} {
		b := nodes[id].Bounds
		if b.X < right || b.Width < 24 || b.Y < nodes["terminal-search-input-s"].Bounds.Height {
			t.Fatalf("narrow action %s: %+v", id, b)
		}
		right = b.X + b.Width
	}
}

func containsAction(actions []woxui.AccessibilityAction, want woxui.AccessibilityAction) bool {
	for _, action := range actions {
		if action == want {
			return true
		}
	}
	return false
}

type terminalPreviewHostServices struct{}

func (terminalPreviewHostServices) MeasureText(text string, style woxui.TextStyle) (woxui.TextMetrics, error) {
	return woxui.TextMetrics{Size: woxui.Size{Width: float32(utf8RuneCount(text)) * max(style.Size/2, 1), Height: max(style.Size, 1)}}, nil
}

func (terminalPreviewHostServices) Invalidate() error { return nil }

func (terminalPreviewHostServices) InvalidateRect(woxui.Rect) error { return nil }

func (terminalPreviewHostServices) SetTextInputState(woxui.TextInputState) error { return nil }

func (terminalPreviewHostServices) SetPointerCursor(woxui.PointerCursor) error { return nil }

func (terminalPreviewHostServices) UpdateAccessibility(woxui.AccessibilityTree, woxui.AccessibilityActionHandler) error {
	return nil
}

func utf8RuneCount(value string) int {
	count := 0
	for range value {
		count++
	}
	return count
}
