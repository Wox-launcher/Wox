package preview

import (
	"math"
	"strings"
	"testing"
	"time"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

type previewWorkHostServices struct {
	terminalPreviewHostServices
	work woxui.FrameWorkMetrics
}

func (*previewWorkHostServices) RecordFramePhase(uint64, woxui.FrameMetricPhase, time.Duration) {}

func (*previewWorkHostServices) RecordFrameCounts(uint64, int, int, int, woxui.Rect) {}

func (s *previewWorkHostServices) RecordFrameWork(_ uint64, work woxui.FrameWorkMetrics) {
	s.work = work
}

func TestMarkdownPreviewViewReusesBoundaryAcrossScrollFrames(t *testing.T) {
	doc := woxcomponent.ParseMarkdown("# Title\n\nParagraph one.\n\nParagraph two.")
	doc2 := woxcomponent.ParseMarkdown("# Updated\n\nDifferent content.")
	width := float32(400)
	imageScale := float32(1)
	imageRevision := uint64(1)
	activeDoc := doc

	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return MarkdownPreviewView(MarkdownPreviewProps{
			ID: "preview", Document: activeDoc, Width: width, Height: 200,
			ImageScale: imageScale, ImageRevision: imageRevision,
		})
	})
	defer host.Dispose()
	services := &previewWorkHostServices{}
	host.AttachServices(services)
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 400, Height: 200}, Scale: 1}
	runFrame := func(id uint64) {
		list := &woxui.DisplayList{}
		list.AttachFrameMetricsID(id)
		host.Frame(list, frame)
	}

	runFrame(1)
	if services.work.BoundaryBuilds != 1 || services.work.BoundaryReuses != 0 {
		t.Fatalf("first frame work = %+v, want 1 build, 0 reuses", services.work)
	}

	runFrame(2)
	if services.work.BoundaryBuilds != 0 || services.work.BoundaryReuses != 1 {
		t.Fatalf("second frame work = %+v, want 0 builds, 1 reuse", services.work)
	}

	width = 360
	runFrame(3)
	if services.work.BoundaryBuilds != 1 {
		t.Fatalf("width change work = %+v, want 1 build", services.work)
	}

	imageScale = 2
	runFrame(4)
	if services.work.BoundaryBuilds != 1 {
		t.Fatalf("imageScale change work = %+v, want 1 build", services.work)
	}

	imageRevision = 2
	runFrame(5)
	if services.work.BoundaryBuilds != 1 {
		t.Fatalf("imageRevision change work = %+v, want 1 build", services.work)
	}

	activeDoc = doc2
	runFrame(6)
	if services.work.BoundaryBuilds != 1 {
		t.Fatalf("document change work = %+v, want 1 build", services.work)
	}
}

// TestMarkdownPreviewScroll keeps bottom-anchored previews scrollable and resets a new document to the top.
func TestMarkdownPreviewScroll(t *testing.T) {
	props := MarkdownPreviewProps{ID: "first", Document: woxcomponent.ParseMarkdown(strings.Repeat("A paragraph.\n\n", 60)), Width: 320, Height: 200, InitialOffset: math.MaxFloat32}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return MarkdownPreviewView(props) })
	defer host.Dispose()
	host.AttachServices(&previewWorkHostServices{})
	frame := woxui.FrameInfo{Size: woxui.Size{Width: props.Width, Height: props.Height}, PixelSize: woxui.PixelSize{Width: 480, Height: 300}, Scale: 1.5}
	offset := func() float32 {
		t.Helper()
		// The shared scroller publishes measured content geometry after its first frame.
		for range 2 {
			host.Frame(&woxui.DisplayList{}, frame)
		}
		rect, ok := host.BoundsForKey(woxwidget.Key("markdown-content-" + props.ID))
		if !ok {
			t.Fatal("missing markdown content")
		}
		return 20 - rect.Y
	}
	bottom := offset()
	if bottom <= 0 {
		t.Fatalf("initial offset=%v, want bottom", bottom)
	}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerScroll, Position: woxui.Point{X: 160, Y: 100}, Scroll: woxui.Point{Y: 20}})
	if moved := offset(); moved >= bottom || moved <= 0 {
		t.Fatalf("wheel moved from %v to %v", bottom, moved)
	}
	props.ID = "second"
	props.InitialOffset = 0
	if got := offset(); got != 0 {
		t.Fatalf("new document inherited offset %v", got)
	}
}
