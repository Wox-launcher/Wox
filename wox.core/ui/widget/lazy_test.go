package widget

import (
	"fmt"
	"math"
	"testing"

	woxui "wox/ui/runtime"
)

func TestLazyListBuildsSameVisibleCountForGrowingItemSets(t *testing.T) {
	viewport := float32(100)
	extent := float32(20)
	var counts []int
	for _, itemCount := range []int{50, 500, 5000} {
		built := 0
		root := (ScrollView{
			Width: 80, Height: viewport, Offset: 0,
			Child: LazyList{
				Width: 80, ItemCount: itemCount, ItemExtent: extent,
				ItemKey: func(index int) Key { return Key(fmt.Sprintf("item-%d", index)) },
				ItemBuilder: func(int) Widget {
					built++
					return Container{Width: 80, Height: extent}
				},
			},
		}).layout(context{window: &fakeHostServices{}}, constraints{width: 80, height: viewport})
		if root.bounds.Height != viewport {
			t.Fatalf("%d items: viewport height = %.0f, want %.0f", itemCount, root.bounds.Height, viewport)
		}
		counts = append(counts, built)
	}
	if counts[0] == 0 || counts[0] != counts[1] || counts[1] != counts[2] {
		t.Fatalf("built item counts = %v, want identical non-zero visible windows", counts)
	}
}

// A changed target must reach lazy layout before it chooses which rows to build.
func TestLazyListKeepVisibleOnFirstFrame(t *testing.T) {
	controller := NewScrollController(0)
	target := &ScrollRange{Start: 0, End: 20}
	host := NewHost(func(woxui.FrameInfo) Widget {
		return ScrollView{
			Key: "list", Width: 80, Height: 40, Controller: controller, KeepVisible: target,
			Child: LazyList{
				Width: 80, ItemCount: 50, ItemExtent: 20, Overscan: NoLazyOverscan,
				ItemKey:     func(index int) Key { return Key(fmt.Sprintf("row-%d", index)) },
				ItemBuilder: func(int) Widget { return Container{Width: 80, Height: 20} },
			},
		}
	})
	host.AttachServices(&fakeHostServices{})
	defer host.Dispose()
	renderTestFrame(host)
	target = &ScrollRange{Start: 980, End: 1000}
	renderTestFrame(host)
	if row, ok := host.BoundsForKey("row-49"); !ok || row.Y != 20 {
		t.Fatalf("last row on first frame = %+v, found %v, want y=20", row, ok)
	}
	controller.ScrollBy(-100)
	renderTestFrame(host)
	if controller.Offset() != 860 {
		t.Fatalf("unchanged target overrode manual scroll: offset = %v, want 860", controller.Offset())
	}
	target = &ScrollRange{Start: 0, End: 20}
	renderTestFrame(host)
	if row, ok := host.BoundsForKey("row-0"); !ok || row.Y != 0 {
		t.Fatalf("first row after scrolling back = %+v, found %v, want y=0", row, ok)
	}
}

func TestLazyListVariableExtentsUsePrefixBinarySearch(t *testing.T) {
	extents := []float32{10, 40, 10, 80, 10, 10, 10}
	built := map[int]bool{}
	(ScrollView{
		Width: 80, Height: 50, Offset: 50,
		Child: LazyList{
			Key: "variable", Width: 80, ItemCount: len(extents), Overscan: NoLazyOverscan,
			ItemExtentAt: func(index int) float32 { return extents[index] },
			ItemKey:      func(index int) Key { return Key(fmt.Sprintf("v-%d", index)) },
			ItemBuilder: func(index int) Widget {
				built[index] = true
				return Container{Width: 80, Height: extents[index]}
			},
		},
	}).layout(context{window: &fakeHostServices{}}, constraints{width: 80, height: 50})

	if !built[3] || built[0] || built[6] {
		t.Fatalf("variable visible items = %v, want the 80px item at offset 50 and not the ends", built)
	}
}

func TestLazyListRebuildsPrefixWhenExtentsChangeWithoutRevision(t *testing.T) {
	extents := []float32{20, 20, 20, 20, 20}
	built := map[int]bool{}
	host := NewHost(func(woxui.FrameInfo) Widget {
		built = map[int]bool{}
		return ScrollView{
			Width: 80, Height: 40, Offset: 0,
			Child: LazyList{
				Key: "stale-extents", Width: 80, ItemCount: len(extents), Overscan: NoLazyOverscan,
				ItemExtentAt: func(index int) float32 { return extents[index] },
				ItemKey:      func(index int) Key { return Key(fmt.Sprintf("e-%d", index)) },
				ItemBuilder: func(index int) Widget {
					built[index] = true
					return Container{Width: 80, Height: extents[index]}
				},
			},
		}
	})
	host.AttachServices(&fakeHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 80, Height: 40}})
	if !built[0] || !built[1] || built[4] {
		t.Fatalf("first visible items = %v, want the first two 20px rows", built)
	}

	extents[0] = 80
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 80, Height: 40}})
	if !built[0] || built[1] || built[4] {
		t.Fatalf("grown first item visible set = %v, want only the 80px first row", built)
	}
}

func TestLazyGridBuildsOnlyVisibleRows(t *testing.T) {
	built := 0
	(ScrollView{
		Width: 90, Height: 40, Offset: 40,
		Child: LazyGrid{
			Width: 90, Columns: 3, ItemCount: 30, ItemExtent: 20, Overscan: NoLazyOverscan,
			ItemKey: func(index int) Key { return Key(fmt.Sprintf("cell-%d", index)) },
			ItemBuilder: func(int) Widget {
				built++
				return Container{Width: 30, Height: 20}
			},
		},
	}).layout(context{window: &fakeHostServices{}}, constraints{width: 90, height: 40})

	if built != 6 {
		t.Fatalf("built grid cells = %d, want 6 for two visible rows of 3", built)
	}
}

func TestLazyListDoesNotMaterializeAllItemsWhenViewportIsUnknown(t *testing.T) {
	built := 0
	(LazyList{
		Width: 80, ItemCount: 500, ItemExtent: 20,
		ItemBuilder: func(int) Widget {
			built++
			return Container{Width: 80, Height: 20}
		},
	}).layout(context{window: &fakeHostServices{}}, constraints{width: 80, height: math.MaxFloat32})
	if built != 0 {
		t.Fatalf("built %d items with unknown viewport, want 0", built)
	}
}

func TestLazyListStickToEndMovesParentOffset(t *testing.T) {
	itemCount := 5
	offset := float32(60)
	host := NewHost(func(woxui.FrameInfo) Widget {
		return ScrollView{
			Width: 80, Height: 40, Offset: offset,
			Child: LazyList{
				Key: "stick", Width: 80, ItemCount: itemCount, ItemExtent: 20, StickToEnd: true, Overscan: NoLazyOverscan,
				ItemKey:     func(index int) Key { return Key(fmt.Sprintf("s-%d", index)) },
				ItemBuilder: func(int) Widget { return Container{Width: 80, Height: 20} },
			},
		}
	})
	host.AttachServices(&fakeHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 80, Height: 40}})

	itemCount = 10
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 80, Height: 40}})
	if host.root == nil || len(host.root.children) == 0 {
		t.Fatal("expected a scrolled content child")
	}
	content := host.root.children[0]
	if content.bounds.Y != -160 {
		t.Fatalf("stick-to-end content Y = %.0f, want -160", content.bounds.Y)
	}
	list := findNodeByRole(host.root, woxui.AccessibilityRoleList)
	if list == nil || list.semantic == nil || list.semantic.value != "8-9/10" {
		t.Fatalf("stick-to-end visible range = %+v, want 8-9/10", list)
	}
}

func TestLazyListExposesVisibleRangeOnScrollContainer(t *testing.T) {
	root := (ScrollView{
		Width: 80, Height: 40, Offset: 0,
		Child: LazyList{
			Width: 80, ItemCount: 10, ItemExtent: 20, Overscan: NoLazyOverscan,
			ItemKey:     func(index int) Key { return Key(fmt.Sprintf("a11y-%d", index)) },
			ItemBuilder: func(int) Widget { return Container{Width: 80, Height: 20} },
		},
	}).layout(context{window: &fakeHostServices{}}, constraints{width: 80, height: 40})

	list := findNodeByRole(root, woxui.AccessibilityRoleList)
	if list == nil || list.semantic == nil || list.semantic.value != "0-1/10" {
		t.Fatalf("lazy list a11y value = %+v, want 0-1/10", list)
	}
}

func TestLazyListInsideHorizontalScrollUsesVerticalViewport(t *testing.T) {
	verticalOffset := float32(0)
	built := map[int]bool{}
	host := NewHost(func(woxui.FrameInfo) Widget {
		built = map[int]bool{}
		return ScrollView{
			Width: 200, Height: 60, Offset: verticalOffset,
			Child: ScrollView{
				Width: 200, Height: 400, Offset: 140, Horizontal: true, ContentWidth: 500,
				Child: LazyList{
					Key: "nested-lazy", Width: 500, ItemCount: 20, ItemExtent: 20, Overscan: NoLazyOverscan,
					ItemKey: func(index int) Key { return Key(fmt.Sprintf("nl-%d", index)) },
					ItemBuilder: func(index int) Widget {
						built[index] = true
						return Container{Width: 500, Height: 20}
					},
				},
			},
		}
	})
	host.AttachServices(&fakeHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 200, Height: 60}})
	if !built[0] || !built[2] || built[7] || built[10] {
		t.Fatalf("initial built rows = %v, want vertical slice 0-2 regardless of horizontal offset", built)
	}

	verticalOffset = 100
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 200, Height: 60}})
	if built[0] || !built[5] || !built[7] || built[10] {
		t.Fatalf("scrolled built rows = %v, want vertical slice 5-7", built)
	}
}

func TestViewportSlotInsideHorizontalScrollLoadsOnlyVisibleItem(t *testing.T) {
	loads := map[string]int{}
	slot := func(id string) ViewportSlot {
		return ViewportSlot{
			Key: Key(id), Overscan: -1,
			Build: func(visible bool, _ float32) (Widget, float32) {
				if visible {
					loads[id]++
				}
				return Painter{Width: 100, Height: 40}, 0
			},
		}
	}
	host := NewHost(func(woxui.FrameInfo) Widget {
		return ScrollView{
			Width: 100, Height: 40, Horizontal: true,
			Child: Flex{Axis: Horizontal, Children: []Widget{slot("left"), slot("right")}},
		}
	})
	host.AttachServices(&fakeHostServices{})
	renderTestFrame(host)
	renderTestFrame(host)
	if loads["left"] == 0 || loads["right"] != 0 {
		t.Fatalf("loads = %#v, want only the visible left item", loads)
	}
}

func TestLazyListVirtualizesBelowHeaderInOuterScroll(t *testing.T) {
	offset := float32(0)
	built := map[int]bool{}
	host := NewHost(func(woxui.FrameInfo) Widget {
		built = map[int]bool{}
		return ScrollView{
			Width: 200, Height: 200, Offset: offset,
			Child: Flex{
				Axis: Vertical,
				Children: []Widget{
					Container{Width: 200, Height: 300},
					LazyList{
						Key: "below-header", Width: 200, ItemCount: 40, ItemExtent: 20, Overscan: NoLazyOverscan,
						ItemKey: func(index int) Key { return Key(fmt.Sprintf("bh-%d", index)) },
						ItemBuilder: func(index int) Widget {
							built[index] = true
							return Container{Width: 200, Height: 20}
						},
					},
				},
			},
		}
	})
	host.AttachServices(&fakeHostServices{})
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 200, Height: 200}}
	host.Frame(&woxui.DisplayList{}, frame)
	if len(built) != 0 {
		t.Fatalf("built rows below viewport = %v, want none", built)
	}
	if bounds, ok := host.BoundsForKey("below-header"); ok && bounds.Height != 800 {
		t.Fatalf("lazy list height = %.0f, want 800", bounds.Height)
	}

	offset = 200
	host.Frame(&woxui.DisplayList{}, frame)
	if !built[0] || !built[4] || built[5] || built[39] {
		t.Fatalf("built rows at offset 200 = %v, want 0..4", built)
	}

	offset = 900
	host.Frame(&woxui.DisplayList{}, frame)
	if built[0] || !built[30] || !built[39] {
		t.Fatalf("built rows at offset 900 = %v, want 30..39", built)
	}

	shortBuilt := map[int]bool{}
	shortHost := NewHost(func(woxui.FrameInfo) Widget {
		shortBuilt = map[int]bool{}
		return ScrollView{
			Width: 200, Height: 200, Offset: 0,
			Child: Flex{
				Axis: Vertical,
				Children: []Widget{
					Container{Width: 200, Height: 120},
					ScrollView{
						Width: 200, Height: 60, Horizontal: true, ContentWidth: 400,
						Child: LazyList{
							Key: "short-below", Width: 400, ItemCount: 3, ItemExtent: 20, Overscan: NoLazyOverscan,
							ItemKey: func(index int) Key { return Key(fmt.Sprintf("sb-%d", index)) },
							ItemBuilder: func(index int) Widget {
								shortBuilt[index] = true
								return Container{Width: 400, Height: 20}
							},
						},
					},
				},
			},
		}
	})
	shortHost.AttachServices(&fakeHostServices{})
	shortHost.Frame(&woxui.DisplayList{}, frame)
	if !shortBuilt[0] || !shortBuilt[1] || !shortBuilt[2] {
		t.Fatalf("short table rows at Y=120 = %v, want all 3 rows materialized", shortBuilt)
	}
}

func findNodeByRole(root *node, role woxui.AccessibilityRole) *node {
	if root == nil {
		return nil
	}
	if root.semantic != nil && root.semantic.role == role {
		return root
	}
	for _, child := range root.children {
		if found := findNodeByRole(child, role); found != nil {
			return found
		}
	}
	return nil
}
