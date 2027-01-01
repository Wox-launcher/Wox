package preview

import (
	"strings"
	"testing"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// Exercise real layout and accessibility instead of depending on the widget nesting.
func renderFileDetails(t *testing.T, props LargeFilePreviewProps, scale float32) *woxwidget.Host {
	t.Helper()
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return LargeFilePreviewView(props) })
	t.Cleanup(host.Dispose)
	host.AttachServices(terminalPreviewHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{
		Size:      woxui.Size{Width: props.Width, Height: props.Height},
		PixelSize: woxui.PixelSize{Width: int(props.Width * scale), Height: int(props.Height * scale)}, Scale: scale,
	})
	return host
}

func TestLargeFilePreviewViewShowsDetailsAndLoadAction(t *testing.T) {
	for _, density := range []float32{0.9, 1, 1.2} {
		calls := 0
		props := LargeFilePreviewProps{
			Width: 452, Height: 440, Title: "自然语言期末一页纸.docx", Summary: "DOCX · 5.7 MB",
			Path: "/Documents/自然语言期末一页纸.docx",
			Properties: []LargeFilePreviewProperty{
				{ID: "modified", Label: "Modified", Value: "May 20, 2026, 07:56"},
				{ID: "location", Label: "Location", Value: "~/Documents", Tooltip: "/Users/me/Documents"},
			},
			Action: "Load Preview", Hotkey: "control+l", OnLoad: func() { calls++ },
			Theme: woxcomponent.Theme{Controls: woxcomponent.ControlTheme{DensityScale: density}},
		}
		host := renderFileDetails(t, props, 1.5)
		bottom := float32(0)
		for _, key := range []woxwidget.Key{"file-preview-icon", "file-preview-name", "file-preview-load", "file-preview-modified", "file-preview-location"} {
			rect, ok := host.BoundsForKey(key)
			if !ok || rect.Y < bottom || rect.Height <= 0 || rect.Y+rect.Height > props.Height {
				t.Fatalf("density %v: %s out of order or clipped: %+v", density, key, rect)
			}
			if key == "file-preview-icon" && rect.Width != props.Theme.Controls.Scaled(LargeFileIconSize) {
				t.Fatalf("icon size at density %v: %+v", density, rect)
			}
			if (key == "file-preview-load" || key == "file-preview-icon") && rect.X*2+rect.Width != props.Width {
				t.Fatalf("%s not centered: %+v", key, rect)
			}
			bottom = rect.Y + rect.Height
		}
		button, _ := host.BoundsForKey("file-preview-load")
		point := woxui.Point{X: button.X + button.Width/2, Y: button.Y + button.Height/2}
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: point})
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: point})
		if calls != 1 {
			t.Fatalf("load action calls=%d, want 1", calls)
		}
	}
}

func TestLargeFilePreviewViewShowsSizeLimitInShortPane(t *testing.T) {
	for _, density := range []float32{0.9, 1, 1.1, 1.2} {
		props := LargeFilePreviewProps{
			Width: 320, Height: 180, Title: "file.pdf", Summary: "PDF · 64.0 MB", Message: "This file is too large to preview.", Action: "Open File",
			Theme:      woxcomponent.Theme{Controls: woxcomponent.ControlTheme{DensityScale: density}},
			Properties: []LargeFilePreviewProperty{{ID: "location", Label: "Location", Value: "~/Documents"}},
		}
		host := renderFileDetails(t, props, 1.5)
		button, ok := host.BoundsForKey("file-preview-load")
		if !ok || button.Y+button.Height > props.Height || button.Height != props.Theme.Controls.Scaled(36) {
			t.Fatalf("density %g: clipped open action: %+v", density, button)
		}
		if rect, ok := host.BoundsForKey("file-preview-message"); !ok || rect.Y+rect.Height > button.Y {
			t.Fatalf("density %g: size limit is clipped: %+v", density, rect)
		}
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerScroll, Position: woxui.Point{X: 160, Y: 90}, Scroll: woxui.Point{Y: -300}})
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 320, Height: 180}, PixelSize: woxui.PixelSize{Width: 480, Height: 270}, Scale: 1.5})
		if rect, ok := host.BoundsForKey("file-preview-location"); !ok || rect.Y < 0 || rect.Y+rect.Height > props.Height {
			t.Fatalf("density %g: location not reachable by scrolling: %+v", density, rect)
		}
	}
}

// TestLargeFilePreviewLongError keeps recovery reachable even with a multiline native error.
func TestLargeFilePreviewLongError(t *testing.T) {
	props := LargeFilePreviewProps{
		Width: 212, Height: 160, Title: "file.pdf", Summary: "PDF · 64.0 MB", Message: strings.Repeat("Failed to read the file. ", 8), Action: "Open File",
		Theme: woxcomponent.Theme{Controls: woxcomponent.ControlTheme{DensityScale: 1.2}},
	}
	host := renderFileDetails(t, props, 2)
	button, ok := host.BoundsForKey("file-preview-load")
	message, hasMessage := host.BoundsForKey("file-preview-message")
	if !ok || button.Y+button.Height > props.Height || !hasMessage || message.Y < button.Y+button.Height || message.Height <= props.Height {
		t.Fatalf("expected a visible action and scrollable error: button=%+v message=%+v", button, message)
	}
}

// TestLargeFilePreviewActionWidth covers labels that need less padding or another line.
func TestLargeFilePreviewActionWidth(t *testing.T) {
	for _, tc := range []struct {
		label  string
		height float32
	}{
		{"Load full preview", 43}, {"Загрузить предпросмотр", 65},
	} {
		props := LargeFilePreviewProps{
			Width: 212, Height: 180, Title: "file.docx", Summary: "DOCX · 5.7 MB", Action: tc.label, Hotkey: "control+l",
			Theme: woxcomponent.Theme{Controls: woxcomponent.ControlTheme{DensityScale: 1.2}},
		}
		host := renderFileDetails(t, props, 2)
		button, ok := host.BoundsForKey("file-preview-load")
		scale := props.Theme.Controls.Scaled
		metrics, _ := (terminalPreviewHostServices{}).MeasureText(tc.label, woxui.TextStyle{Size: scale(woxcomponent.ButtonFontSize)})
		wantWidth := min(props.Width-scale(32), metrics.Size.Width+2*scale(8))
		if !ok || button.Y+button.Height > props.Height || button.Width != wantWidth || button.Height != tc.height {
			t.Fatalf("label %q: got %+v, want %gx%g in the first viewport", tc.label, button, wantWidth, tc.height)
		}
	}
}

func TestUnavailableFilePreviewFitsNarrowPane(t *testing.T) {
	props := LargeFilePreviewProps{
		Width: 212, Height: 440, Action: "Open File", Message: "Preview unavailable",
		Modified: PreviewTag{Label: "3 days ago", Tooltip: "Modified · 2026-12-29 14:35:12"},
		Title:    strings.Repeat("报告", 25) + ".docx", Summary: "DOCX · 5.7 MB",
		Properties: []LargeFilePreviewProperty{{ID: "location", Label: "Location", Value: strings.Repeat("/long", 12), Tooltip: "/Users/me/Documents"}},
	}
	var tooltip string
	props.OnHover = func(inside bool, value string, _ woxui.Rect) {
		if inside {
			tooltip = value
		}
	}
	host := renderFileDetails(t, props, 2)
	age, found := host.BoundsForKey("file-preview-age")
	if !found || age.Width <= 0 || age.X+age.Width > props.Width {
		t.Fatalf("age bounds: %+v", age)
	}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: woxui.Point{X: age.X + age.Width/2, Y: age.Y + age.Height/2}})
	if tooltip != props.Modified.Tooltip {
		t.Fatalf("age tooltip = %q", tooltip)
	}
	message, ok := host.BoundsForKey("file-preview-message")
	button, buttonOK := host.BoundsForKey("file-preview-load")
	location, locationOK := host.BoundsForKey("file-preview-location")
	if !ok || !buttonOK || !locationOK || message.Height < 18 || message.Y+message.Height > button.Y || button.Y+button.Height > location.Y || location.Y+location.Height > props.Height {
		t.Fatalf("message, action and metadata overlap: %+v %+v %+v", message, button, location)
	}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: woxui.Point{X: location.X + location.Width/2, Y: location.Y + location.Height/2}})
	if tooltip != props.Properties[0].Tooltip {
		t.Fatalf("location tooltip = %q", tooltip)
	}
	for _, node := range host.Snapshot().Tree.Nodes {
		if node.AutomationID == "file-preview-load" && (node.Label != props.Action || node.Description != "") {
			t.Fatalf("unexpected open action: %+v", node)
		}
		if node.AutomationID == "file-preview-name" && node.Label != props.Title {
			t.Fatalf("lost full title: %+v", node)
		}
	}
}

// Both actions must be clickable even if the details pane can only fit one per line.
func TestFilePreviewWindowActions(t *testing.T) {
	for _, width := range []float32{210, 452} {
		previews, opens := 0, 0
		props := LargeFilePreviewProps{Width: width, Height: 360, Title: "sample.other", Summary: "OTHER · 12 KB",
			Action: "Open File", OnLoad: func() { opens++ }, PreviewAction: "Preview", PreviewHotkey: "control+y", OnPreview: func() { previews++ },
			Theme: woxcomponent.Theme{Controls: woxcomponent.ControlTheme{DensityScale: 1}}}
		host := renderFileDetails(t, props, 1.5)
		preview, ok := host.BoundsForKey("file-preview-window")
		open, found := host.BoundsForKey("file-preview-load")
		if !ok || !found || (width > 400 && preview.Y != open.Y) || (width < 220 && preview.Y+preview.Height > open.Y) {
			t.Fatalf("width %g: preview=%+v open=%+v", width, preview, open)
		}
		for _, rect := range []woxui.Rect{preview, open} {
			if rect.X < 0 || rect.X+rect.Width > width || rect.Y+rect.Height > props.Height {
				t.Fatal(rect)
			}
			point := woxui.Point{X: rect.X + rect.Width/2, Y: rect.Y + rect.Height/2}
			host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: point})
			host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: point})
		}
		if previews != 1 || opens != 1 {
			t.Fatalf("previews %d opens %d", previews, opens)
		}
	}
}
