package launcher

import (
	"path/filepath"
	"testing"

	"wox/common"
	"wox/common/icons"
	woxui "wox/ui/runtime"
)

func TestListPreviewDefersIconsAndKeepsStatusRows(t *testing.T) {
	loading := fromCoreImage(icons.Get(icons.StatusLoading))
	ordinary := fromCoreImage(icons.Get(icons.ActionSearch))
	image := &woxui.Image{}
	loaded := 0
	controller := previewController{imageForSize: func(source woxImage, size int) *woxui.Image {
		if source != ordinary || size != 48 {
			t.Fatalf("unexpected image lookup: %+v at %d", source, size)
		}
		loaded++
		return image
	}}
	items := controller.listPreviewItems(previewListData{Items: []previewListItem{
		{Title: "loading", Icon: &loading, Subtitle: "same"},
		{Title: "image", Icon: &ordinary, Subtitle: "same", Tails: []resultTail{{Text: "done"}}},
		{Title: "no icon", Subtitle: "same"},
	}}, 48)
	if len(items) != 3 || !items[0].Loading || items[0].Icon != nil || items[2].Icon != nil || loaded != 0 {
		t.Fatalf("unexpected icons or early image lookup: %+v (%d)", items, loaded)
	}
	if items[1].Icon() != image || loaded != 1 || items[1].Subtitle != "same" || items[1].Tail != "done" {
		t.Fatalf("unresolved status row: %+v", items[1])
	}
}

// TestListPreviewFileLocations keeps shared parents quiet and same-name files distinguishable.
func TestListPreviewFileLocations(t *testing.T) {
	root := t.TempDir()
	file := func(dir, name string) previewListItem {
		path := filepath.Join(root, dir, name)
		icon := fromCoreImage(common.NewWoxImageFileIcon(path))
		return previewListItem{Title: name, Subtitle: filepath.Dir(path), Icon: &icon}
	}
	first := file("Desktop", "recording.mp4")
	second := file("Desktop", "recording_trimmed.mp4")
	controller := previewController{}
	items := controller.listPreviewItems(previewListData{Items: []previewListItem{first, second}}, 48)
	if len(items) != 3 || !items[0].Heading || items[0].FilePath != first.Subtitle || items[1].Subtitle != "" || items[2].Subtitle != "" || items[2].FilePath != second.Icon.ImageData {
		t.Fatalf("shared directory rows: %+v", items)
	}
	second = file("Downloads", first.Title)
	items = controller.listPreviewItems(previewListData{Items: []previewListItem{first, second}}, 48)
	if len(items) != 2 || items[0].Subtitle == "" || items[0].Subtitle == items[1].Subtitle {
		t.Fatalf("different locations collapsed: %+v", items)
	}
	custom := first
	custom.Title = "Downloading"
	items = controller.listPreviewItems(previewListData{Items: []previewListItem{first, custom}}, 48)
	if len(items) != 2 || items[1].Subtitle != custom.Subtitle || items[1].FilePath != "" {
		t.Fatalf("custom status misidentified as file row: %+v", items)
	}
}
