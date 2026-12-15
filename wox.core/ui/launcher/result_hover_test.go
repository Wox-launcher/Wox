package launcher

import (
	"testing"

	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func TestResultHoverAfterRebuildUnderStillPointerInvalidates(t *testing.T) {
	app := bindTestApp(&App{
		resultList: resultController{
			selected:      0,
			hoveredResult: -1,
		},
	})
	app.resultList.publishRows("q1", []queryResult{
		{ID: "first-a", Title: "First A"},
		{ID: "second-a", Title: "Second A"},
	})

	theme := paletteForTheme(themeData{}).componentTheme()

	services := &actionDamageServices{}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		items := make([]launcherview.LauncherResultItem, len(app.resultList.results))
		for index, result := range app.resultList.results {
			i := index
			items[i] = launcherview.LauncherResultItem{
				ID:       result.ID,
				Title:    result.Title,
				Selected: i == app.resultList.selected,
				Hovered:  i == app.resultList.hoveredResult,
				OnHover:  func(inside bool) { app.hoverResult(i, inside) },
			}
		}
		return launcherview.LauncherResultsView(launcherview.LauncherResultsProps{
			Width:         750,
			Height:        120,
			ContentHeight: 120,
			RowHeight:     56,
			Theme:         theme,
			DensityScale:  1,
			Items:         items,
		})
	})
	app.host = host
	host.AttachServices(services)

	renderFrame := func() {
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 750, Height: 120}, Scale: 1})
	}
	findRow := func(id string) (woxui.AccessibilityNode, bool) {
		for _, node := range host.Snapshot().Tree.Nodes {
			if node.AutomationID == "launcher.result."+id {
				return node, true
			}
		}
		return woxui.AccessibilityNode{}, false
	}

	// 1. Initial frame and real pointer move onto row 1.
	renderFrame()
	row1, found := findRow("second-a")
	if !found {
		t.Fatal("initial second row not found")
	}
	center := woxui.Point{X: row1.Bounds.X + row1.Bounds.Width/2, Y: row1.Bounds.Y + row1.Bounds.Height/2}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: center})
	renderFrame()
	row1, _ = findRow("second-a")
	if !row1.Hovered || app.resultList.hoveredResult != 1 {
		t.Fatalf("expected row 1 hovered after pointer move: hovered=%t hoveredResult=%d", row1.Hovered, app.resultList.hoveredResult)
	}

	// 2. Replace results under the still pointer; row 1 must not be hovered yet.
	app.resultList.publishRows("q2", []queryResult{
		{ID: "first-b", Title: "First B"},
		{ID: "second-b", Title: "Second B"},
	})
	renderFrame()
	row1, found = findRow("second-b")
	if !found {
		t.Fatal("rebuilt second row not found")
	}
	if row1.Hovered || app.resultList.hoveredResult != -1 {
		t.Fatalf("expected rebuilt row 1 unhovered under still pointer: hovered=%t hoveredResult=%d", row1.Hovered, app.resultList.hoveredResult)
	}

	// 3. Real PointerMove at the same position must update hoveredResult and invalidate the row.
	services.damage = woxui.Rect{}
	services.full = false
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: center})
	if app.resultList.hoveredResult != 1 {
		t.Fatalf("expected hoveredResult=1 after real pointer move, got %d", app.resultList.hoveredResult)
	}
	if services.damage.Width <= 0 && !services.full {
		t.Fatal("expected invalidation when rebuilt row becomes hovered on real PointerMove")
	}
	renderFrame()
	row1, _ = findRow("second-b")
	if !row1.Hovered {
		t.Fatal("expected rebuilt row 1 semantics Hovered=true after invalidation and frame")
	}

	// 4. Subsequent PointerMove on the already-hovered row must not cause redundant invalidation.
	services.damage = woxui.Rect{}
	services.full = false
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: center})
	if services.damage.Width > 0 || services.full {
		t.Fatalf("expected no redundant invalidation on repeated PointerMove, got damage=%+v full=%t", services.damage, services.full)
	}
}
