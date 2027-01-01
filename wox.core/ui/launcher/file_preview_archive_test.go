package launcher

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"wox/common/icons"
	"wox/plugin"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func writeTestZip(t *testing.T, name string, writeEntries func(*zip.Writer)) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	writeEntries(writer)
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeTestTar(t *testing.T, name string, compressed bool, writeEntries func(*tar.Writer)) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	var tarWriter *tar.Writer
	var gzWriter *gzip.Writer
	if compressed {
		gzWriter = gzip.NewWriter(file)
		tarWriter = tar.NewWriter(gzWriter)
	} else {
		tarWriter = tar.NewWriter(file)
	}
	writeEntries(tarWriter)
	if err := tarWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if gzWriter != nil {
		if err := gzWriter.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestArchivePreviewZipTreeOrderAndLegacyNames(t *testing.T) {
	gbkName, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte("文档/说明.txt"))
	if err != nil {
		t.Fatal(err)
	}
	path := writeTestZip(t, "bundle.zip", func(w *zip.Writer) {
		add := func(name string, nonUTF8 bool, body string) {
			hdr := &zip.FileHeader{Name: name, Method: zip.Deflate, NonUTF8: nonUTF8}
			f, err := w.CreateHeader(hdr)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.Write([]byte(body)); err != nil {
				t.Fatal(err)
			}
		}
		add("README.md", false, "hello")
		add("src/main.go", false, "package main")
		add("assets/logo.png", false, "123456")
		add(string(gbkName), true, "ok")
	})

	content := resolveFilePreview(t.Context(), path, ".zip", false, func(string) string {
		t.Fatal("zip preview queried native handler")
		return ""
	})
	if content.Kind != filePreviewArchive || content.TypeLabel != "ZIP" || content.Archive.Truncated || content.Archive.PartialScan {
		t.Fatalf("zip preview = %+v", content)
	}
	if content.Archive.FolderCount != 3 || content.Archive.FileCount != 4 {
		t.Fatalf("counts = %d folders / %d files, want 3 / 4", content.Archive.FolderCount, content.Archive.FileCount)
	}
	wantPaths := []string{
		"assets/",
		"assets/logo.png",
		"src/",
		"src/main.go",
		"文档/",
		"文档/说明.txt",
		"README.md",
	}
	if len(content.Archive.Entries) != len(wantPaths) {
		t.Fatalf("entries = %+v, want %d rows", content.Archive.Entries, len(wantPaths))
	}
	for i, want := range wantPaths {
		got := content.Archive.Entries[i]
		if got.Path != want || got.IsDir != strings.HasSuffix(want, "/") {
			t.Fatalf("row %d = %+v, want %q", i, got, want)
		}
	}
	if !content.Archive.Entries[1].HasSize || content.Archive.Entries[1].Size != 6 {
		t.Fatalf("file size = %+v, want 6", content.Archive.Entries[1])
	}
}

func TestArchivePreviewTarAndTarGz(t *testing.T) {
	for _, tc := range []struct {
		name       string
		compressed bool
		wantType   string
	}{
		{"release.tar", false, "TAR"},
		{"release.tar.gz", true, "TAR.GZ"},
		{"release.tgz", true, "TAR.GZ"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writeTestTar(t, tc.name, tc.compressed, func(w *tar.Writer) {
				if err := w.WriteHeader(&tar.Header{Name: "bin/", Typeflag: tar.TypeDir, Mode: 0o755}); err != nil {
					t.Fatal(err)
				}
				body := []byte("binary-payload")
				if err := w.WriteHeader(&tar.Header{Name: "bin/wox", Typeflag: tar.TypeReg, Mode: 0o755, Size: int64(len(body))}); err != nil {
					t.Fatal(err)
				}
				if _, err := w.Write(body); err != nil {
					t.Fatal(err)
				}
				note := []byte("notes")
				if err := w.WriteHeader(&tar.Header{Name: "./README.txt", Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(note))}); err != nil {
					t.Fatal(err)
				}
				if _, err := w.Write(note); err != nil {
					t.Fatal(err)
				}
			})
			content := inspectPreviewFile(t.Context(), path, filepath.Ext(path), false)
			if content.Kind != filePreviewArchive || content.TypeLabel != tc.wantType {
				t.Fatalf("%s preview = %+v", tc.name, content)
			}
			if content.Archive.FolderCount != 1 || content.Archive.FileCount != 2 || len(content.Archive.Entries) != 3 {
				t.Fatalf("%s archive = %+v", tc.name, content.Archive)
			}
			if content.Archive.Entries[0].Path != "bin/" || content.Archive.Entries[1].Path != "bin/wox" || content.Archive.Entries[2].Path != "README.txt" {
				t.Fatalf("%s entries = %+v", tc.name, content.Archive.Entries)
			}
		})
	}
}

func TestArchivePreviewTruncationAndTags(t *testing.T) {
	zipPath := writeTestZip(t, "many.zip", func(w *zip.Writer) {
		for i := 0; i < maxArchivePreviewEntries+25; i++ {
			f, err := w.Create(fmt.Sprintf("item-%04d.txt", i))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.Write([]byte("x")); err != nil {
				t.Fatal(err)
			}
		}
	})
	zipContent := inspectPreviewFile(t.Context(), zipPath, ".zip", false)
	if !zipContent.Archive.Truncated || zipContent.Archive.PartialScan || len(zipContent.Archive.Entries) != maxArchivePreviewEntries || zipContent.Archive.FileCount != maxArchivePreviewEntries+25 {
		t.Fatalf("zip truncation = %+v", zipContent.Archive)
	}

	tarGzPath := writeTestTar(t, "many.tar.gz", true, func(w *tar.Writer) {
		for i := 0; i < maxArchivePreviewEntries+10; i++ {
			if err := w.WriteHeader(&tar.Header{Name: fmt.Sprintf("f-%04d.txt", i), Typeflag: tar.TypeReg, Size: 1}); err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write([]byte("a")); err != nil {
				t.Fatal(err)
			}
		}
	})
	tarContent := inspectPreviewFile(t.Context(), tarGzPath, ".gz", false)
	if !tarContent.Archive.Truncated || !tarContent.Archive.PartialScan || len(tarContent.Archive.Entries) != maxArchivePreviewEntries {
		t.Fatalf("tar.gz truncation = %+v", tarContent.Archive)
	}

	app := bindTestApp(&App{
		filePreview: filePreviewController{filePreviews: map[string]filePreviewContent{
			zipPath:   zipContent,
			tarGzPath: tarContent,
		}},
		language: languageCatalog{translations: map[string]string{
			"ui_file_preview_folder_folders_count":       "{count} folders",
			"ui_file_preview_folder_files_count":         "{count} files",
			"ui_file_preview_folder_items_count_limited": "{count}+ items",
		}},
	})
	zipTags := app.previews.previewBodyTags(queryPreview{PreviewType: plugin.WoxPreviewTypeFile, PreviewData: zipPath})
	if len(zipTags) != 6 || zipTags[0].Label != "ZIP" || zipTags[3].Label != "0 folders" || zipTags[4].Label != "525 files" || zipTags[5].Tooltip != zipPath {
		t.Fatalf("zip tags = %+v", zipTags)
	}
	tarTags := app.previews.previewBodyTags(queryPreview{PreviewType: plugin.WoxPreviewTypeFile, PreviewData: tarGzPath})
	if len(tarTags) != 5 || tarTags[0].Label != "TAR.GZ" || tarTags[3].Label != "500+ items" || tarTags[4].Tooltip != tarGzPath {
		t.Fatalf("tar.gz tags = %+v", tarTags)
	}
}

func TestArchivePreviewEmptyCorruptAndRender(t *testing.T) {
	emptyZip := writeTestZip(t, "empty.zip", func(*zip.Writer) {})
	emptyContent := inspectPreviewFile(t.Context(), emptyZip, ".zip", false)
	if emptyContent.Kind != filePreviewArchive || len(emptyContent.Archive.Entries) != 0 {
		t.Fatalf("empty zip = %+v", emptyContent)
	}
	app := bindTestApp(&App{language: languageCatalog{translations: map[string]string{
		"ui_file_preview_archive_empty": "This archive is empty",
	}}})
	view := app.previews.buildArchivePreview("empty", emptyContent, defaultPalette(), 280, 180, 2).(woxwidget.Align)
	column, ok := view.Child.(woxwidget.Flex)
	if !ok || len(column.Children) != 2 {
		t.Fatalf("expected icon + label for empty archive, got %#v", view.Child)
	}
	if label, ok := column.Children[1].(woxwidget.TextBlock); !ok || label.Value != "This archive is empty" {
		t.Fatalf("empty archive message = %#v", column.Children[1])
	}

	corruptZip := writeSizedPreviewFile(t, "broken.zip", 32, 0xAB)
	corruptContent := inspectPreviewFile(t.Context(), corruptZip, ".zip", false)
	if corruptContent.Kind != filePreviewError || corruptContent.Text != "i18n:ui_file_preview_archive_read_failed" {
		t.Fatalf("corrupt zip = %+v", corruptContent)
	}

	// Archive rows must use catalog folder/file icons rather than OS fileicon lookups.
	sampleZip := writeTestZip(t, "render.zip", func(w *zip.Writer) {
		f, err := w.Create("docs/guide.md")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte("guide")); err != nil {
			t.Fatal(err)
		}
	})
	sampleContent := inspectPreviewFile(t.Context(), sampleZip, ".zip", false)
	var sawFolder, sawFile bool
	app.previews.imageForSize = func(source woxImage, _ int) *woxui.Image {
		if source.ImageType == "fileicon" {
			t.Fatalf("archive preview queried OS fileicon: %+v", source)
		}
		sawFolder = sawFolder || source == fromCoreImage(icons.Get(icons.ResultFolder))
		sawFile = sawFile || source == fromCoreImage(icons.Get(icons.ResultFile))
		return &woxui.Image{}
	}
	host := woxwidget.NewHost(func(frame woxui.FrameInfo) woxwidget.Widget {
		return app.previews.buildArchivePreview("render", sampleContent, defaultPalette(), frame.Size.Width, frame.Size.Height, frame.Scale)
	})
	t.Cleanup(host.Dispose)
	host.AttachServices(formTableHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 300, Height: 200}, Scale: 1, PixelSize: woxui.PixelSize{Width: 300, Height: 200}})
	if !sawFolder || !sawFile {
		t.Fatalf("expected catalog folder and file icons, got folder=%v file=%v", sawFolder, sawFile)
	}
}

func TestArchivePreviewCacheRetainsOnlyLatestArchive(t *testing.T) {
	first := writeTestZip(t, "first.zip", func(w *zip.Writer) { _, _ = w.Create("a.txt") })
	second := writeTestZip(t, "second.zip", func(w *zip.Writer) { _, _ = w.Create("b.txt") })
	selected := first
	cache := filePreviewController{
		lifecycleCtx: t.Context(), isDestroyed: func() bool { return false },
		isSelected: func(path string) bool { return path == selected },
		runOnUI:    func(_ string, apply func()) error { apply(); return nil }, onReady: func() {},
		filePreviews: map[string]filePreviewContent{"readme": {Kind: filePreviewText}},
		fileRequests: map[string]bool{first: true, second: true},
	}
	cache.loadFilePreview(first, ".zip", false)
	cache.loadFilePreview(second, ".zip", false)
	if cache.filePreviewFor(first).Kind != filePreviewArchive || cache.fileRequests[second] {
		t.Fatal("unselected archive evicted the current archive or stayed requested")
	}
	selected = second
	cache.fileRequests[second] = true
	cache.loadFilePreview(second, ".zip", false)
	if cache.filePreviewFor(second).Kind != filePreviewArchive || cache.fileRequests[first] || len(cache.filePreviews) != 2 || cache.filePreviews["readme"].Kind != filePreviewText {
		t.Fatalf("expected only latest archive and text preview, got %d entries", len(cache.filePreviews))
	}
}
