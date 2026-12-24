package launcher

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"wox/common"
	"wox/common/icons"
	"wox/plugin"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// TestFolderPreviewScroll exercises both the old scan limit and the old twelve-row cap.
func TestFolderPreviewScroll(t *testing.T) {
	root := t.TempDir()
	for i := 519; i >= 0; i-- {
		if err := os.WriteFile(filepath.Join(root, fmt.Sprintf("item-%03d.txt", i)), []byte("test"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"zeta", "Projects", "assets"} {
		if err := os.Mkdir(filepath.Join(root, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	file := inspectPreviewFile(t.Context(), root, "", false)
	folder := file.Folder
	if file.Kind != filePreviewFolder || file.Path != root || len(file.Tags) != 0 || folder.Error != "" || folder.FolderCount != 3 || folder.FileCount != 520 || len(folder.Entries) != 523 {
		t.Fatalf("folder kind=%s, error=%q, counts=%d/%d, rows=%d", file.Kind, folder.Error, folder.FolderCount, folder.FileCount, len(folder.Entries))
	}
	for i, entry := range folder.Entries {
		want := fmt.Sprintf("item-%03d.txt", i-3)
		if i < 3 {
			want = []string{"assets", "Projects", "zeta"}[i]
		}
		if entry.Name != want || entry.IsDir != (i < 3) || entry.HasSize != (i >= 3) || (i >= 3 && entry.Size != 4) {
			t.Fatalf("row %d = %+v, want %q", i, entry, want)
		}
	}

	app := bindTestApp(&App{})
	app.appearance.densityMetrics = launcherDensityMetrics{scale: 1.2}
	var requests int
	var last, folderIcon, fallback bool
	app.previews.imageForSize = func(source woxImage, size int) *woxui.Image {
		requests++
		if size != 44 {
			t.Fatalf("icon size = %d, want 29 logical units at 1.5x", size)
		}
		switch source.ImageType {
		case common.WoxImageTypeFileIcon:
			last = last || source.ImageData == filepath.Join(root, "item-519.txt")
			return nil
		default:
			folderIcon = folderIcon || source == fromCoreImage(icons.Get(icons.PluginFolder))
			fallback = fallback || source == fromCoreImage(icons.Get(icons.PluginFile))
			return &woxui.Image{}
		}
	}
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 300, Height: 224}, Scale: 1.5, PixelSize: woxui.PixelSize{Width: 450, Height: 336}}
	host := woxwidget.NewHost(func(frame woxui.FrameInfo) woxwidget.Widget {
		return app.previews.buildFolderPreview("test", file, defaultPalette(), frame.Size.Width, frame.Size.Height, frame.Scale)
	})
	t.Cleanup(host.Dispose)
	host.AttachServices(formTableHostServices{})
	host.Frame(&woxui.DisplayList{}, frame)
	if !folderIcon || !fallback || last || requests > 24 {
		t.Fatalf("initial icon requests=%d folder=%v fallback=%v last=%v", requests, folderIcon, fallback, last)
	}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerScroll, Position: woxui.Point{X: 100, Y: 55}, Scroll: woxui.Point{Y: -30000}})
	host.Frame(&woxui.DisplayList{}, frame)
	for _, node := range host.Snapshot().Tree.Nodes {
		if node.AutomationID == "preview-list-row-522" && node.Label == "item-519.txt" && strings.HasSuffix(node.Description, "item-519.txt 4 B") && last && node.Bounds.Height == 43 && node.Bounds.Y+node.Bounds.Height <= frame.Size.Height {
			return
		}
	}
	t.Fatal("last folder child, path or size missing from the scrolled list")
}

// TestFolderPreviewVisibility changes policy without changing the cached path or reading the disk again.
func TestFolderPreviewVisibility(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".DS_Store", "report.pdf"} {
		if err := os.WriteFile(filepath.Join(root, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	app := bindTestApp(&App{language: languageCatalog{translations: map[string]string{
		"ui_file_preview_folder_folders_count": "{count} folders",
		"ui_file_preview_folder_files_count":   "{count} files",
	}}})
	app.filePreview.filePreviews = map[string]filePreviewContent{root: inspectPreviewFile(t.Context(), root, "", false)}
	base := plugin.WoxPreview{PreviewType: plugin.WoxPreviewTypeFile, PreviewData: root}
	original := fromCorePreview(base)
	for _, show := range []bool{false, true, false} {
		base.ShowHiddenFiles = show
		preview := fromCorePreview(base)
		if preview.equalContent(original) == show {
			t.Fatal("hidden-file changes must invalidate preview equality")
		}
		file := app.previews.displayFilePreview(preview)
		tags := app.previews.previewBodyTags(preview)
		if len(tags) != 3 || tags[2].Tooltip != root || !tags[2].MiddleEllipsis {
			t.Fatalf("path tag = %#v", tags)
		}
		rows := file.Folder.Entries
		if show {
			if len(rows) != 3 || rows[0].Name != ".git" || rows[1].Name != ".DS_Store" || tags[0].Label != "1 folders" || tags[1].Label != "2 files" {
				t.Fatalf("all entries=%+v tags=%+v", rows, tags)
			}
		} else if len(rows) != 1 || rows[0].Name != "report.pdf" || !rows[0].HasSize || rows[0].Size != 0 || tags[0].Label != "0 folders" || tags[1].Label != "1 files" {
			t.Fatalf("visible entries=%+v tags=%+v", rows, tags)
		}
	}
}

// TestFolderPreviewRefresh keeps a manually opened preview visible while the
// hidden-file action refreshes the same query and moves the selected result.
func TestFolderPreviewRefresh(t *testing.T) {
	root := t.TempDir()
	services := &sendQueryRecorderServices{Services: &recordingTooltipServices{}}
	app := newSendQueryTestApp(services, newInputQuery("cd "+root), showAppParams{MaxResultCount: 8})
	t.Cleanup(app.querySession.resetQueryLoadingLocked)
	app.filePreview.filePreviews = map[string]filePreviewContent{root: inspectPreviewFile(t.Context(), root, "", false)}
	row := queryResult{ID: "folder", Preview: queryPreview{PreviewType: plugin.WoxPreviewTypeFile, PreviewData: root, DefaultHidden: true}}
	app.applyResults(app.querySession.query.QueryID, []queryResult{row}, nil, nil, nil, 0, true)
	visible := func() bool {
		return launcherPreviewVisible(app.previews.selectedPreviewLayout(), row.Preview)
	}
	if visible() || !app.toggleSelectedPreview() || !visible() {
		t.Fatal("could not manually open the folder preview")
	}
	if err := app.RefreshQuery(t.Context(), common.RefreshQueryOptions{SelectedResultId: row.ID, PreserveSelectedIndex: true}); err != nil {
		t.Fatal(err)
	}
	if !visible() {
		t.Fatal("preview collapsed while waiting for refreshed results")
	}
	row.Preview.showHiddenFiles = true
	app.applyResults(app.querySession.query.QueryID, []queryResult{{ID: "hidden"}, row}, nil, nil, nil, 0, true)
	if app.resultList.selected != 1 || !visible() || !app.resultList.results[1].Preview.showHiddenFiles {
		t.Fatal("toggle did not retain the opened folder preview")
	}
}

// TestFolderPreviewFeedback keeps empty and unreadable directories visually distinct.
func TestFolderPreviewFeedback(t *testing.T) {
	root := t.TempDir()
	app := bindTestApp(&App{language: languageCatalog{translations: map[string]string{
		"ui_file_preview_folder_empty": "empty", "ui_file_preview_folder_read_failed": "failed",
	}}})
	file := inspectPreviewFile(t.Context(), root, "", false)
	if file.Kind != filePreviewFolder || len(file.Tags) != 0 || file.Folder.Error != "" || len(file.Folder.Entries) != 0 {
		t.Fatalf("empty folder = %+v", file)
	}
	for _, failed := range []bool{false, true} {
		want := "empty"
		if failed {
			file.Folder.Error = "permission denied"
			want = "failed"
			if len(app.previews.folderPreviewTags(file.Folder)) != 0 {
				t.Fatal("unreadable folder displayed counts")
			}
		}
		view := app.previews.buildFolderPreview("test", file, defaultPalette(), 280, 180, 2).(woxwidget.Align)
		message := view.Child
		if !failed {
			column, ok := view.Child.(woxwidget.Flex)
			if !ok || column.Axis != woxwidget.Vertical || column.CrossAxisAlignment != woxwidget.CrossAxisCenter || len(column.Children) != 2 {
				t.Fatalf("expected a centered icon above the message, got %#v", view.Child)
			}
			if icon, ok := column.Children[0].(woxwidget.Image); !ok || icon.Source == nil || icon.Width != 40 || icon.Height != 40 {
				t.Fatalf("empty folder icon = %#v", column.Children[0])
			}
			message = column.Children[1]
		}
		if label, ok := message.(woxwidget.TextBlock); !ok || view.Horizontal != 0.5 || view.Vertical != 0.5 || label.Value != want || !label.Centered {
			t.Fatalf("feedback = %+v, want %q", view, want)
		}
	}
}

// TestFolderPreviewCache ignores a late result and bounds the number of retained full listings.
func TestFolderPreviewCache(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	selected := first
	cache := filePreviewController{
		lifecycleCtx: t.Context(), isDestroyed: func() bool { return false },
		isSelected: func(path string) bool { return path == selected },
		runOnUI:    func(_ string, apply func()) error { apply(); return nil }, onReady: func() {},
		filePreviews: map[string]filePreviewContent{"readme": {Kind: filePreviewText}},
		fileRequests: map[string]bool{first: true, second: true},
	}
	cache.loadFilePreview(first, "", false)
	cache.loadFilePreview(second, "", false)
	if cache.filePreviewFor(first).Kind != filePreviewFolder || cache.fileRequests[second] {
		t.Fatal("late completion evicted the selected folder or prevented a future request")
	}
	selected = second
	cache.fileRequests[second] = true
	cache.loadFilePreview(second, "", false)
	if cache.filePreviewFor(second).Kind != filePreviewFolder || cache.fileRequests[first] || len(cache.filePreviews) != 2 || cache.filePreviews["readme"].Kind != filePreviewText {
		t.Fatal("expected only the current folder and the cached text file")
	}
}
