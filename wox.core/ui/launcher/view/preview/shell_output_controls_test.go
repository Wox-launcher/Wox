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
		SessionKey: "s", Help: "Esc to return",
		Frame: &interactive.Frame{Size: interactive.Size{Columns: 38, Rows: 14}, FullText: "prompt"},
	}).(woxwidget.Stack)
	if len(view.Children) != 1 {
		t.Fatalf("expected only terminal grid when BarHeight is 0, got %d stack children", len(view.Children))
	}
}

func TestShellOutputToolbarRespectsZeroRowHeightAndHideActions(t *testing.T) {
	if got := ShellOutputToolbar(ShellOutputToolbarProps{Width: 300, RowHeight: 0, SearchOpen: false}); got != nil {
		t.Fatalf("expected nil toolbar when row hidden and search closed, got %#v", got)
	}
	searchOnly := ShellOutputToolbar(ShellOutputToolbarProps{Width: 300, RowHeight: 0, SearchHeight: 58, SearchOpen: true, SessionID: "s"})
	if _, ok := searchOnly.(woxwidget.Container); !ok {
		t.Fatalf("expected search bar container alone when RowHeight is 0, got %T", searchOnly)
	}
	statusOnly := ShellOutputToolbar(ShellOutputToolbarProps{Width: 300, RowHeight: 34, HideActions: true, SessionID: "s", StatusLabel: "Exited"}).(woxwidget.Stack)
	if len(statusOnly.Children) != 1 {
		t.Fatalf("expected only status child when HideActions is true, got %d children", len(statusOnly.Children))
	}
}

func TestShellOutputToolbarTruncatesLongStatusWithoutOverflow(t *testing.T) {
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return ShellOutputToolbar(ShellOutputToolbarProps{
			Width:       481,
			RowHeight:   34,
			SessionID:   "s",
			Status:      "exited",
			StatusLabel: "Esc returns to query · Shift+Esc sends Esc to terminal",
			ReopenLabel: "Reopen Shell",
			OnReopen:    func() {},
		})
	})
	host.AttachServices(terminalPreviewHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 481, Height: 34}, PixelSize: woxui.PixelSize{Width: 481, Height: 34}, Scale: 1})
	if len(host.Snapshot().Diagnostics) != 0 {
		t.Fatalf("expected no layout diagnostics, got %v", host.Snapshot().Diagnostics)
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
