package launcher

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"wox/ui/launcher/component"
	"wox/ui/launcher/internal/pdfpreview"
	previewview "wox/ui/launcher/view/preview"
	woxui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/util/screen"

	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/encoding/unicode"
)

func TestFilePreviewForUsesLoadingKindBeforeContentArrives(t *testing.T) {
	app := bindTestApp(&App{})
	content := app.filePreview.filePreviewFor(filepath.Join(t.TempDir(), "notes.txt"))
	if content.Kind != "loading" {
		t.Fatalf("uncached file preview kind = %q, want loading", content.Kind)
	}
}

func TestFilePreviewForImageIncludesSizeTag(t *testing.T) {
	filePath := filepath.Join(t.TempDir(), "preview.jpeg")
	payload := bytes.Repeat([]byte{0x11}, 4096)
	if err := os.WriteFile(filePath, payload, 0o600); err != nil {
		t.Fatalf("write image: %v", err)
	}

	content := (bindTestApp(&App{})).filePreview.filePreviewFor(filePath)
	wantSize := formatFileSize(int64(len(payload)))
	if content.Kind != "image" || len(content.Tags) != 2 || content.Tags[0].Label != "JPEG" || content.Tags[1].Label != wantSize {
		t.Fatalf("image preview = %#v, want JPEG and %s", content, wantSize)
	}
}

// TestFilePreviewForSVGUsesImagePipeline guards against treating SVG markup as source code.
func TestFilePreviewForSVGUsesImagePipeline(t *testing.T) {
	for _, extension := range []string{".svg", ".SVG"} {
		t.Run(extension, func(t *testing.T) {
			filePath := filepath.Join(t.TempDir(), "preview"+extension)
			payload := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect width="24" height="24" fill="#ff0000"/></svg>`)
			if err := os.WriteFile(filePath, payload, 0o600); err != nil {
				t.Fatal(err)
			}
			app := bindTestApp(&App{})
			app.filePreview.prepareFilePreview(filePath)
			defer app.filePreview.cancelScheduledFilePreview()
			content := app.filePreview.filePreviewFor(filePath)
			if content.Kind != "image" || content.Image.ImageType != "absolute" || content.Image.ImageData != filePath {
				t.Fatalf("SVG preview = %#v, want image file", content)
			}
			if app.filePreview.filePreviewTimer != nil || app.filePreview.fileRequests[filePath] {
				t.Fatal("SVG preview scheduled a text file read")
			}
			decoded, err := decodeWoxImage(content.Image)
			if err != nil {
				t.Fatalf("decode SVG preview: %v", err)
			}
			if decoded.Width <= 0 || decoded.Height <= 0 {
				t.Fatal("SVG preview decoded an empty image")
			}
		})
	}
}

func TestInspectImagePreviewAddsTypeAndSizeTags(t *testing.T) {
	filePath := filepath.Join(t.TempDir(), "theme.jpg")
	payload := bytes.Repeat([]byte{0xFF}, 2048)
	if err := os.WriteFile(filePath, payload, 0o600); err != nil {
		t.Fatalf("write image: %v", err)
	}

	content := inspectImagePreview(filePath, ".jpg")
	if content.Kind != "image" || content.Image.ImageData != filePath {
		t.Fatalf("image preview = %#v, want the still-image path", content)
	}
	wantSize := formatFileSize(int64(len(payload)))
	if len(content.Tags) != 2 || content.Tags[0].Label != "JPG" || content.Tags[1].Label != wantSize {
		t.Fatalf("image tags = %#v, want JPG and %s", content.Tags, wantSize)
	}
}

func TestInspectPreviewFileUsesNativeMedia(t *testing.T) {
	for extension, want := range map[string]fileMediaKind{".mp4": fileVideo, ".webm": fileVideo, ".mov": fileVideo, ".m4v": fileVideo, ".pdf": filePDF, ".mp3": fileAudio, ".wav": fileAudio, ".flac": fileAudio, ".m4a": fileAudio, ".ogg": fileAudio, ".opus": fileAudio, ".aac": fileAudio} {
		path := filepath.Join(t.TempDir(), "a # b"+extension)
		if err := os.WriteFile(path, []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
		got := resolveFilePreview(t.Context(), path, extension, false, func(string) string {
			t.Fatalf("built-in %s preview queried the system", extension)
			return "quicklook"
		})
		if want == filePDF && !pdfpreview.Available() {
			if got.Kind != filePreviewOpenOnly {
				t.Fatalf("missing PDF renderer: %+v", got)
			}
			continue
		}
		if got.Kind != "media" || got.MediaKind != want || got.Path != path {
			t.Fatalf("%s: unexpected preview %+v", extension, got)
		}
	}
}

func TestInspectPreviewFileKeepsMissingMP4AsError(t *testing.T) {
	content := inspectPreviewFile(t.Context(), filepath.Join(t.TempDir(), "missing.mp4"), ".mp4", false)
	if content.Kind != "error" {
		t.Fatalf("missing MP4 preview kind = %q, want error", content.Kind)
	}
}

// The same source file must never offer a dead shortcut on a platform without Office support.
func TestOfficeDocumentPreviewAvailability(t *testing.T) {
	for _, tc := range []struct {
		size  int64
		force bool
		want  filePreviewKind
	}{
		{1024, false, filePreviewNative},
		{documentPreviewManualLoadBytes, false, filePreviewNative},
		{documentPreviewManualLoadBytes + 1, false, filePreviewLarge},
		{documentPreviewManualLoadBytes + 1, true, filePreviewNative},
		{tooLargePreviewBytes + 1, true, filePreviewTooLarge},
	} {
		path := writeSizedPreviewFile(t, "document.docx", 0, 0)
		if err := os.Truncate(path, tc.size); err != nil {
			t.Fatal(err)
		}
		unsupported := resolveFilePreview(t.Context(), path, ".docx", tc.force, func(string) string { return "" })
		if unsupported.Kind != filePreviewOpenOnly || unsupported.NativeFilePath != "" || unsupported.NativeFileAutoLoad {
			t.Fatalf("unsupported Office preview scheduled a handler: %+v", unsupported)
		}
		supported := resolveFilePreview(t.Context(), path, ".docx", tc.force, func(string) string { return "quicklook" })
		if supported.Kind != tc.want || (tc.want == filePreviewNative && (supported.NativeFilePath != path || !supported.NativeFileAutoLoad)) {
			t.Fatalf("size=%d force=%t: got %+v, want %s", tc.size, tc.force, supported, tc.want)
		}
		if supported.Path != path || supported.Size != tc.size || supported.Text != "" {
			t.Fatalf("unexpected inspected file: %+v", supported)
		}
	}
}

// A missing PDF renderer must bypass manual loading even on a large file.
func TestFilePreviewWithoutPDFRenderer(t *testing.T) {
	base := filePreviewContent{Size: documentPreviewManualLoadBytes + 1}
	if file := documentPreview(base, ".pdf", false, false); file.Kind != filePreviewOpenOnly || file.MediaKind != "" {
		t.Fatalf("unexpected load action: %+v", file)
	}
	if runtime.GOOS == "linux" {
		t.Setenv("PATH", t.TempDir())
		if pdfpreview.Available() {
			t.Fatal("Poppler found on empty PATH")
		}
	}
}

// Exercise the actual action, artwork resolution and metadata routing on any test host.
func TestFileDetailsActionsAndTags(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.docx")
	preview := queryPreview{PreviewType: "file", PreviewData: path}
	app := bindTestApp(&App{filePreview: filePreviewController{filePreviews: map[string]filePreviewContent{}}})
	app.language.translations = map[string]string{"ui_file_preview_open_file": "Open File", "ui_file_preview_load_full_preview": "Load Preview"}
	app.appearance.densityMetrics.scale = 1.2
	var pixels int
	app.previews.imageForSize = func(src woxImage, size int) *woxui.Image {
		if src.ImageType != "fileicon" || src.ImageData != path {
			t.Fatalf("unexpected preview icon: %+v", src)
		}
		pixels = size
		return &woxui.Image{Width: 1, Height: 1}
	}
	for _, tc := range []struct {
		kind   filePreviewKind
		label  string
		hotkey bool
	}{
		{filePreviewOpenOnly, "Open File", false},
		{filePreviewLarge, "Load Preview", true},
		{filePreviewTooLarge, "Open File", false},
	} {
		app.filePreview.filePreviews[path] = filePreviewContent{Path: path, Kind: tc.kind, Size: 6000000, TypeLabel: "DOCX", Tags: []previewTag{{Label: "DOCX"}}}
		if tags := app.previews.previewBodyTags(preview); len(tags) > 0 {
			t.Fatalf("duplicate footer: %+v", tags)
		}
		view := app.buildPreviewBody(queryResult{}, "doc", preview, uiPalette{}, 452, 440, 1.5, false)
		if want := physicalImageSize(int(app.appearance.densityMetrics.scaled(previewview.LargeFileIconSize)), 1.5); pixels != want {
			t.Fatalf("icon requested at %dpx, want %d", pixels, want)
		}
		host := widget.NewHost(func(woxui.FrameInfo) widget.Widget { return view })
		host.AttachServices(formTableHostServices{})
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 452, Height: 440}, PixelSize: woxui.PixelSize{Width: 678, Height: 660}, Scale: 1.5})
		found := false
		for _, node := range host.Snapshot().Tree.Nodes {
			if node.AutomationID == "file-preview-load" && node.Label == tc.label && (node.Description != "") == tc.hotkey {
				found = true
			}
		}
		host.Dispose()
		if !found {
			t.Fatalf("missing %s action for %s", tc.label, tc.kind)
		}
	}
}

func TestInspectPreviewFileAutomaticallyBoundsLargeText(t *testing.T) {
	for _, extension := range []string{".js", ".txt", ".md"} {
		t.Run(extension, func(t *testing.T) {
			filePath := writeSizedPreviewFile(t, "large"+extension, 6*1024*1024, 'a')
			content := inspectPreviewFile(t.Context(), filePath, extension, false)
			want := map[string]filePreviewKind{".js": "code", ".txt": "text", ".md": "markdown"}[extension]
			if content.Kind != want || !strings.Contains(content.Text, "aaa") {
				t.Fatalf("automatic preview = kind %q, want %q with contents", content.Kind, want)
			}
			if !content.Limited || len(content.Text) > maxFilePreviewDisplayBytes+maxFilePreviewDisplayLines {
				t.Fatalf("preview exceeds budget: limited=%v bytes=%d", content.Limited, len(content.Text))
			}
		})
	}
}

func TestInspectPreviewCodeKeepsSourceAndFallsBackForPlainText(t *testing.T) {
	for _, name := range []string{"main.go", "main.py", "main.js", "data.json", "notes.txt", "file.unknown"} {
		t.Run(name, func(t *testing.T) {
			const source = "// 中文\r\n\r\npackage main\r\n"
			path := filepath.Join(t.TempDir(), name)
			if err := os.WriteFile(path, []byte(source), 0600); err != nil {
				t.Fatal(err)
			}
			content := inspectPreviewFile(t.Context(), path, filepath.Ext(path), false)
			want := filePreviewCode
			if name == "notes.txt" || name == "file.unknown" {
				want = "text"
			}
			if content.Kind != want || content.Text != strings.ReplaceAll(source, "\r\n", "\n") || content.Limited {
				t.Fatalf("unexpected file preview: %#v", content)
			}
			if want == "code" && len(content.CodeTokens) == 0 {
				t.Fatal("recognized code should have cached syntax tokens")
			}
		})
	}
}

func TestBoundFilePreviewCodeKeepsOriginalLineNumbers(t *testing.T) {
	for _, test := range []struct {
		source, want string
		lines        int
		limited      bool
	}{
		{"", "", 0, false},
		{"one\r\n\r\ntwo\n", "one\n\ntwo\n", 4, false},
		{strings.Repeat("x\n", 201), strings.TrimSuffix(strings.Repeat("x\n", 200), "\n"), 200, true},
		{"first\n" + strings.Repeat("界", 241) + "\nlast", "first\n" + strings.Repeat("界", 240), 2, true},
	} {
		value, lines, limited := boundFilePreviewCode(test.source)
		if value != test.want || lines != test.lines || limited != test.limited {
			t.Fatalf("bounded code = %q, %d, %v; want %q, %d, %v", value, lines, limited, test.want, test.lines, test.limited)
		}
	}
}

func TestBoundFilePreviewTextHardWrapsMinifiedLine(t *testing.T) {
	text, lines, limited := boundFilePreviewText(strings.Repeat("x", maxFilePreviewLineRunes*3+10))
	if limited {
		t.Fatal("wrapping a short minified line within the display budget should not report a limit")
	}
	if lines != 4 {
		t.Fatalf("wrapped lines = %d, want 4", lines)
	}
	for _, line := range strings.Split(text, "\n") {
		if len([]rune(line)) > maxFilePreviewLineRunes {
			t.Fatalf("wrapped line has %d runes, want at most %d", len([]rune(line)), maxFilePreviewLineRunes)
		}
	}
}

func TestBoundFilePreviewTextStopsAtLineBudget(t *testing.T) {
	source := strings.Repeat("line\n", maxFilePreviewDisplayLines+25)
	text, lines, limited := boundFilePreviewText(source)
	if !limited || lines != maxFilePreviewDisplayLines {
		t.Fatalf("line budget = limited %v lines %d, want limited at %d", limited, lines, maxFilePreviewDisplayLines)
	}
	if strings.Count(text, "\n")+1 != maxFilePreviewDisplayLines {
		t.Fatalf("bounded text has %d lines, want %d", strings.Count(text, "\n")+1, maxFilePreviewDisplayLines)
	}
}

func TestInspectPreviewFileStillAutoloadsSmallText(t *testing.T) {
	filePath := writeSizedPreviewFile(t, "notes.txt", 32, 'b')
	content := inspectPreviewFile(t.Context(), filePath, ".txt", false)
	if content.Kind != "text" || !strings.Contains(content.Text, "bbb") {
		t.Fatalf("small text preview = kind %q text %q, want autoloaded text", content.Kind, content.Text)
	}
}

func TestInspectPreviewFileDefersLargePDFUntilRequested(t *testing.T) {
	filePath := writeSizedPreviewFile(t, "manual.pdf", documentPreviewManualLoadBytes+1, '%')
	content := inspectPreviewFile(t.Context(), filePath, ".pdf", false)
	if !pdfpreview.Available() {
		if content.Kind != filePreviewOpenOnly {
			t.Fatalf("PDF without a renderer must open directly: %+v", content)
		}
		return
	}
	if content.Kind != "large" {
		t.Fatalf("large PDF preview kind = %q, want large", content.Kind)
	}

	loaded := inspectPreviewFile(t.Context(), filePath, ".pdf", true)
	if loaded.Kind != "media" || loaded.MediaKind != filePDF {
		t.Fatalf("requested PDF preview kind = %q, want native PDF", loaded.Kind)
	}
}

func TestPrepareFilePreviewDelaysSmallTextUntilSelectionSettles(t *testing.T) {
	app := bindTestApp(&App{
		filePreview: filePreviewController{
			filePreviews:           map[string]filePreviewContent{},
			fileRequests:           map[string]bool{},
			filePreviewManualPaths: map[string]bool{},
		},
	})
	filePath := writeSizedPreviewFile(t, "notes.js", 32, 'd')
	app.filePreview.prepareFilePreview(filePath)
	if app.filePreview.fileRequests[filePath] {
		t.Fatal("small file preview should wait for the Flutter-style settle delay")
	}
	if app.filePreview.filePreviewPendingPath != filePath || app.filePreview.filePreviewTimer == nil {
		t.Fatal("small file preview should schedule one delayed load")
	}
	app.filePreview.cancelScheduledFilePreview()
}

func TestPrepareFilePreviewCancelsObsoleteDelayedLoad(t *testing.T) {
	app := bindTestApp(&App{
		filePreview: filePreviewController{
			filePreviews:           map[string]filePreviewContent{},
			fileRequests:           map[string]bool{},
			filePreviewManualPaths: map[string]bool{},
		},
	})
	first := writeSizedPreviewFile(t, "first.js", 32, 'e')
	second := writeSizedPreviewFile(t, "second.js", 32, 'f')
	app.filePreview.prepareFilePreview(first)
	generation := app.filePreview.filePreviewLoadGeneration
	app.filePreview.prepareFilePreview(second)
	if app.filePreview.filePreviewPendingPath != second {
		t.Fatalf("pending preview = %q, want the latest selection", app.filePreview.filePreviewPendingPath)
	}
	app.filePreview.startScheduledFilePreview(first, ".js", generation)
	if app.filePreview.fileRequests[first] {
		t.Fatal("obsolete delayed preview started a read")
	}
	app.filePreview.cancelScheduledFilePreview()
}

func TestStartScheduledFilePreviewLoadsCurrentSelection(t *testing.T) {
	for _, remote := range []bool{false, true} {
		t.Run(fmt.Sprintf("remote=%v", remote), func(t *testing.T) {
			filePath := writeSizedPreviewFile(t, "ready.js", 32, 'g')
			applied := make(chan func(), 1)
			app := bindTestApp(&App{
				uiCall:       func(fn func()) error { applied <- fn; return nil },
				visible:      true,
				querySession: queryController{query: plainQuery{QueryID: "q"}},
				resultList: resultController{
					resultsQueryID: "q",
					selected:       0,
					results:        []queryResult{{Preview: queryPreview{PreviewType: "file", PreviewData: filePath}}},
				},
				filePreview: filePreviewController{
					filePreviews:              map[string]filePreviewContent{},
					fileRequests:              map[string]bool{},
					filePreviewManualPaths:    map[string]bool{},
					filePreviewPendingPath:    filePath,
					filePreviewLoadGeneration: 4,
				},
			})
			if remote {
				app.remotePreview.remotePreviews = map[string]queryPreview{"/preview?id=file": app.resultList.results[0].Preview}
				app.resultList.results[0].Preview = queryPreview{PreviewType: "remote", PreviewData: "/preview?id=file"}
			}
			app.filePreview.startScheduledFilePreview(filePath, ".js", 4)
			if !app.filePreview.fileRequests[filePath] {
				t.Fatal("settled file preview did not start its delayed read")
			}
			select {
			case apply := <-applied:
				apply()
			case <-time.After(5 * time.Second):
				t.Fatal("file inspection did not finish")
			}
			if app.filePreview.filePreviewFor(filePath).Kind != "code" {
				t.Fatal("selected file was not loaded")
			}
		})
	}
}

func TestPrepareFilePreviewDelaysLargeTextInspection(t *testing.T) {
	app := bindTestApp(&App{
		filePreview: filePreviewController{
			filePreviews:           map[string]filePreviewContent{},
			fileRequests:           map[string]bool{},
			filePreviewManualPaths: map[string]bool{},
		},
	})
	filePath := writeSizedPreviewFile(t, "vendor.js", 6*1024*1024, 'c')
	app.filePreview.prepareFilePreview(filePath)
	defer app.filePreview.cancelScheduledFilePreview()
	content := app.filePreview.filePreviewFor(filePath)
	if content.Kind != "loading" || app.filePreview.fileRequests[filePath] || app.filePreview.filePreviewPendingPath != filePath {
		t.Fatal("large files must wait for background inspection")
	}
	if content.Text != "" {
		t.Fatal("selection scheduling should not read contents during prepare")
	}
}

func TestDeferredFilePreviewUsesBoundedCacheAndRemoteLoadHotkey(t *testing.T) {
	if !pdfpreview.Available() {
		t.Skip("no manual PDF load shortcut without a renderer")
	}
	filePath := writeSizedPreviewFile(t, "large.pdf", documentPreviewManualLoadBytes+1, 'x')
	app := bindTestApp(&App{
		filePreview: filePreviewController{
			filePreviews: map[string]filePreviewContent{},
			fileRequests: map[string]bool{},
		},
	})
	for i := 0; i < 128; i++ {
		path := fmt.Sprint(i)
		app.filePreview.filePreviews[path] = filePreviewContent{Kind: "large"}
		app.filePreview.fileRequests[path] = true
	}
	app.filePreview.loadFilePreview(filePath, ".pdf", false)
	if len(app.filePreview.filePreviews) != 1 || len(app.filePreview.fileRequests) != 1 || app.filePreview.filePreviewFor(filePath).Kind != "large" {
		t.Fatal("deferred previews must use the bounded cache")
	}
	app.visible, app.resultList.selected = true, 0
	app.querySession.query.QueryID, app.resultList.resultsQueryID = "q", "q"
	app.resultList.results = []queryResult{{Preview: queryPreview{PreviewType: "remote", PreviewData: "/preview?id=file"}}}
	app.remotePreview.remotePreviews = map[string]queryPreview{"/preview?id=file": {PreviewType: "file", PreviewData: filePath}}
	applied := make(chan func(), 1)
	app.uiCall = func(fn func()) error { applied <- fn; return nil }
	modifier := woxui.KeyModifierControl
	if runtime.GOOS == "darwin" {
		modifier = woxui.KeyModifierMeta
	}
	if !app.onFilePreviewKey(woxui.KeyEvent{Key: "l", Modifiers: modifier, Down: true}) {
		t.Fatal("remote file preview did not handle its load hotkey")
	}
	select {
	case apply := <-applied:
		apply()
	case <-time.After(5 * time.Second):
		t.Fatal("manual preview did not finish")
	}
	if content := app.filePreview.filePreviewFor(filePath); content.Kind != filePreviewMedia || content.MediaKind != filePDF {
		t.Fatal("manual preview did not enable the PDF preview")
	}
}

func TestInspectPreviewFilePreservesUTF8AndMarkdown(t *testing.T) {
	for _, test := range []struct {
		name, source string
		kind         filePreviewKind
		limited      bool
	}{
		{"unicode.txt", strings.Repeat("中", 6000), "text", true},
		{"sample.db-shm", "\x00\x01", filePreviewOpenOnly, false},
		{"invalid.txt", "\xff" + strings.Repeat("中", 6000), filePreviewOpenOnly, false},
		{"link.md", "[link](https://example.com/" + strings.Repeat("a", 300) + ")", "markdown", false},
		{"table.md", "| Title | Value |\n| --- | --- |\n| " + strings.Repeat("a", 300) + " | value |", "markdown", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), test.name)
			if err := os.WriteFile(path, []byte(test.source), 0o600); err != nil {
				t.Fatal(err)
			}
			probed := false
			content := resolveFilePreview(t.Context(), path, filepath.Ext(path), false, func(string) string {
				probed = true
				return ""
			})
			if probed != (test.kind == filePreviewOpenOnly) {
				t.Fatalf("unexpected system lookup for %s: %v", test.name, probed)
			}
			if test.kind == filePreviewOpenOnly {
				native := resolveFilePreview(t.Context(), path, filepath.Ext(path), false, func(string) string { return "quicklook" })
				if native.Kind != filePreviewSeparate || native.NativeFilePath != "" || native.NativeFileAutoLoad {
					t.Fatalf("missing native fallback for %s: %+v", test.name, native)
				}
			}
			if content.Kind != test.kind || content.Limited != test.limited || !utf8.ValidString(content.Text) {
				t.Fatalf("kind=%s limited=%v, want %s limited=%v", content.Kind, content.Limited, test.kind, test.limited)
			}
			if test.kind == "markdown" && content.Text != test.source {
				t.Fatal("Markdown source was changed before parsing")
			}
		})
	}
}

func TestPreviewBodyTagsIncludeFullPathTagForFilesAndFolders(t *testing.T) {
	dir := t.TempDir()
	codePath := writeSizedPreviewFile(t, "main.go", 128, 'a')
	imgPath := writeSizedPreviewFile(t, "shot.png", 256, 0x89)
	subDir := filepath.Join(dir, "workspace")
	if err := os.Mkdir(subDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "note.txt"), []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}

	app := bindTestApp(&App{
		filePreview: filePreviewController{
			filePreviews: map[string]filePreviewContent{},
		},
		language: languageCatalog{
			translations: map[string]string{
				"ui_file_preview_folder_folders_count": "{count} folders",
				"ui_file_preview_folder_files_count":   "{count} files",
			},
		},
	})
	app.filePreview.filePreviews[codePath] = inspectPreviewFile(t.Context(), codePath, ".go", false)
	app.filePreview.filePreviews[subDir] = inspectPreviewFile(t.Context(), subDir, "", false)
	missingPath := filepath.Join(dir, "missing.txt")

	assertLastPathTag := func(name string, tags []previewTag, wantPath string) {
		t.Helper()
		if len(tags) == 0 {
			t.Fatalf("%s: expected path tag, got empty tags", name)
		}
		last := tags[len(tags)-1]
		if last.Label != wantPath || last.Tooltip != wantPath || !last.MiddleEllipsis {
			t.Fatalf("%s: last tag = %+v, want full path %q with MiddleEllipsis=true", name, last, wantPath)
		}
	}

	assertLastPathTag("loaded file", app.previews.previewBodyTags(queryPreview{PreviewType: "file", PreviewData: codePath}), codePath)
	assertLastPathTag("image file", app.previews.previewBodyTags(queryPreview{PreviewType: "file", PreviewData: imgPath}), imgPath)
	assertLastPathTag("loading file", app.previews.previewBodyTags(queryPreview{PreviewType: "file", PreviewData: missingPath}), missingPath)
	assertLastPathTag("folder", app.previews.previewBodyTags(queryPreview{PreviewType: "file", PreviewData: subDir}), subDir)

	errDir := filepath.Join(dir, "unreadable")
	app.filePreview.filePreviews[errDir] = filePreviewContent{Kind: filePreviewError, Path: errDir, Text: "i18n:ui_file_preview_folder_read_failed"}
	errTags := app.previews.previewBodyTags(queryPreview{PreviewType: "file", PreviewData: errDir})
	if len(errTags) != 1 {
		t.Fatalf("unreadable folder tags = %#v, want only the path tag", errTags)
	}
	assertLastPathTag("unreadable folder", errTags, errDir)
}

func writeSizedPreviewFile(t *testing.T, name string, size int, fill byte) string {
	t.Helper()
	filePath := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(filePath, bytes.Repeat([]byte{fill}, size), 0o600); err != nil {
		t.Fatalf("failed to write %s: %v", name, err)
	}
	return filePath
}

// A local Markdown file can reference its siblings but cannot trigger an
// automatic network image fetch. Plugin Markdown retains its URL resolver.
func TestFilePreviewMarkdownKeepsImagesLocal(t *testing.T) {
	app := bindTestApp(&App{})
	var requested []woxImage
	app.previews.imageForViewport = func(source woxImage, _ int) *woxui.Image {
		requested = append(requested, source)
		return nil
	}
	app.previews.imageErrorFor = func(woxImage, int) string { return "" }
	base := t.TempDir()
	local := app.previews.markdownPropsWithDocument("local", component.MarkdownDocument{}, base, uiPalette{}, 300, 1)
	local.ResolveImage("https://example.invalid/remote.png")
	local.ResolveImage("http://127.0.0.1/remote.png")
	if len(requested) != 0 {
		t.Fatalf("auto-loaded network image: %v", requested)
	}
	local.ResolveImage("cover.jpg")
	if len(requested) != 1 || requested[0].ImageData != filepath.Join(base, "cover.jpg") {
		t.Fatalf("missing local image: %v", requested)
	}
	plugin := app.previews.markdownPropsWithDocument("plugin", component.MarkdownDocument{}, "", uiPalette{}, 300, 1)
	plugin.ResolveImage("https://example.invalid/remote.png")
	if len(requested) != 2 || requested[1].ImageType != "url" {
		t.Fatalf("plugin URL resolver changed: %v", requested)
	}
}

func TestMarkdownFileURLToPath(t *testing.T) {
	cases := []struct {
		name      string
		raw       string
		isWindows bool
		want      string
		wantOK    bool
	}{
		{
			name:      "windows drive path",
			raw:       "file:///C:/Users/qianl/.wox/wox-user/plugin-data/id/attachments/pic.png",
			isWindows: true,
			want:      `C:\Users\qianl\.wox\wox-user\plugin-data\id\attachments\pic.png`,
			wantOK:    true,
		},
		{
			name:      "windows localhost and encoded space",
			raw:       "file://localhost/C:/Users/demo/my%20pic.png",
			isWindows: true,
			want:      `C:\Users\demo\my pic.png`,
			wantOK:    true,
		},
		{
			name:      "windows literal percent is not double-unescaped",
			raw:       "file:///C:/Users/100%25.png",
			isWindows: true,
			want:      `C:\Users\100%.png`,
			wantOK:    true,
		},
		{
			name:      "uppercase scheme",
			raw:       "FILE:///C:/Users/pic.png",
			isWindows: true,
			want:      `C:\Users\pic.png`,
			wantOK:    true,
		},
		{
			name:      "reject remote host",
			raw:       "file://evil-host/share/pic.png",
			isWindows: true,
			wantOK:    false,
		},
		{
			name:      "unix path",
			raw:       "file:///Users/demo/my%20pic.png",
			isWindows: false,
			want:      "/Users/demo/my pic.png",
			wantOK:    true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := markdownFileURLToPath(tc.raw, tc.isWindows)
			if ok != tc.wantOK || got != tc.want {
				t.Fatalf("markdownFileURLToPath(%q, %v) = (%q, %v), want (%q, %v)", tc.raw, tc.isWindows, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestMarkdownPreviewImageErrorIsLocalized(t *testing.T) {
	app := bindTestApp(&App{
		language: languageCatalog{
			translations: map[string]string{
				"ui_preview_image_load_failed": "图片加载失败",
			},
		},
	})
	app.previews.imageForViewport = func(woxImage, int) *woxui.Image { return nil }
	app.previews.imageErrorFor = func(woxImage, int) string {
		return `open C:\Users\demo\missing.png: The system cannot find the file specified.`
	}

	props := app.previews.markdownPropsWithDocument("note", component.MarkdownDocument{}, "", uiPalette{}, 300, 1)
	img, errText := props.ResolveImage("file:///C:/Users/demo/missing.png")
	if img != nil {
		t.Fatalf("expected nil image, got %v", img)
	}
	if errText != "图片加载失败" {
		t.Fatalf("errText = %q, want localized label without raw path", errText)
	}

	_, unsupportedErr := props.ResolveImage("file://evil-host/share/pic.png")
	if unsupportedErr != "图片加载失败" {
		t.Fatalf("unsupportedErr = %q, want localized label", unsupportedErr)
	}
}

// TestFilePreviewRetry restores a missing file without refreshing the query or starting a second read.
func TestFilePreviewRetry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.txt")
	selected := false
	applied := make(chan func(), 2)
	controller := filePreviewController{
		lifecycleCtx: t.Context(), isDestroyed: func() bool { return false },
		isSelected: func(candidate string) bool { return selected && candidate == path },
		runOnUI:    func(_ string, apply func()) error { applied <- apply; return nil },
		invalidate: func() {}, onReady: func() {},
		filePreviews: map[string]filePreviewContent{}, fileRequests: map[string]bool{path: true},
	}
	controller.loadFilePreview(path, ".txt", false)
	(<-applied)()
	if file := controller.filePreviewFor(path); file.Kind != filePreviewError || file.Path != path || file.Text != "i18n:ui_file_preview_missing" {
		t.Fatalf("missing file = %+v", file)
	}
	if msg := filePreviewFailure(&os.PathError{Op: "open", Path: path, Err: os.ErrPermission}); msg != "i18n:ui_file_preview_denied" {
		t.Fatalf("unexpected permission message: %s", msg)
	}
	if err := os.WriteFile(path, []byte("restored"), 0600); err != nil {
		t.Fatal(err)
	}
	controller.retryFilePreview(path)
	if controller.filePreviewFor(path).Kind != filePreviewError {
		t.Fatal("stale retry changed another selection")
	}
	selected = true
	controller.retryFilePreview(path)
	controller.retryFilePreview(path)
	if controller.filePreviewFor(path).Kind != filePreviewLoading {
		t.Fatal("retry did not enter loading state")
	}
	select {
	case apply := <-applied:
		apply()
	case <-time.After(3 * time.Second):
		t.Fatal("retry did not complete")
	}
	if file := controller.filePreviewFor(path); file.Kind != filePreviewText || file.Text != "restored" || controller.filePreviewManualPaths[path] {
		t.Fatalf("retry = %+v", file)
	}
}

// Verify that replacing the default Office provider cannot opt a third-party handler into auto-load.
func TestFilePreviewHandlerPolicy(t *testing.T) {
	for _, tc := range []struct {
		ext, handler string
		want         filePreviewKind
	}{
		{".docx", "{84f66100-ff7c-4fb4-b0c0-02cd7fb668fe}", filePreviewNative},
		{".xlsx", "{00020827-0000-0000-C000-000000000046}", filePreviewNative},
		{".pptx", "{65235197-874B-4A07-BDC5-E65EA825B718}", filePreviewNative},
		{".docx", "{00020827-0000-0000-C000-000000000046}", filePreviewSeparate},
		{".docx", "quicklook", filePreviewNative},
		{".plist", "quicklook", filePreviewSeparate},
		{".other", "custom", filePreviewSeparate},
		{".other", "", filePreviewOpenOnly},
	} {
		path := writeSizedPreviewFile(t, "sample"+tc.ext, 5, 0)
		file := resolveFilePreview(t.Context(), path, tc.ext, true, func(string) string { return tc.handler })
		if file.Kind != tc.want || file.NativeHandler != tc.handler || file.NativeFileAutoLoad != (tc.want == filePreviewNative) {
			t.Fatalf("%s / %q: %+v", tc.ext, tc.handler, file)
		}
	}
	path := writeSizedPreviewFile(t, "sample.other", 16, 'a')
	file := resolveFilePreview(t.Context(), path, ".other", false, func(string) string { t.Fatal("text queried a native provider"); return "" })
	if file.Kind != filePreviewText {
		t.Fatal(file.Kind)
	}
}

// The preview shortcut must not capture editor redo while the preview action is absent.
func TestFilePreviewWindowShortcut(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
		if filePreviewWindowHotkey() != "" {
			t.Fatal("unsupported platform advertised a preview hotkey")
		}
		return
	}
	path := filepath.Join(t.TempDir(), "sample.other")
	app := bindTestApp(&App{visible: true})
	app.querySession.query.QueryID, app.resultList.resultsQueryID = "q", "q"
	app.resultList.selected = 0
	app.resultList.results = []queryResult{{Preview: queryPreview{PreviewType: "remote", PreviewData: "/preview?id=sample"}}}
	app.remotePreview.remotePreviews = map[string]queryPreview{"/preview?id=sample": {PreviewType: "file", PreviewData: path}}
	app.filePreview.filePreviews = map[string]filePreviewContent{path: {Kind: filePreviewSeparate, Path: path}}
	calls := 0
	app.filePreview.openWindow = func(selected string) {
		if selected != path {
			t.Fatal(selected)
		}
		calls++
	}
	event := woxui.KeyEvent{Key: "y", Modifiers: woxui.KeyModifierControl, Down: true}
	if runtime.GOOS == "darwin" {
		event.Modifiers = woxui.KeyModifierMeta
	}
	if !app.onFileWindowKey(event) || calls != 1 {
		t.Fatal("preview shortcut did not open the selected file")
	}
	event.Repeat = true
	if !app.onFileWindowKey(event) || calls != 1 {
		t.Fatal("repeat launched another window")
	}
	event.Repeat = false
	app.actions.actionPanel = true
	if app.onFileWindowKey(event) {
		t.Fatal("preview overrode an action panel")
	}
	app.actions.actionPanel = false
	app.filePreview.filePreviews[path] = filePreviewContent{Kind: filePreviewOpenOnly, Path: path}
	if app.onFileWindowKey(event) || calls != 1 {
		t.Fatal("preview stole redo")
	}
}

// The source and destination share logical units even on negative-origin mixed-DPI desktops.
func TestFilePreviewWindowBounds(t *testing.T) {
	for _, display := range []screen.Display{
		{Scale: 1.5, WorkArea: screen.Rect{X: -1280, Y: -100, Width: 1280, Height: 800}},
		{Scale: 2, WorkArea: screen.Rect{X: 100, Y: 24, Width: 1920, Height: 1000}},
	} {
		area := display.WorkArea
		owner := woxui.Rect{X: float32(area.X + area.Width - 650), Y: float32(area.Y + 12), Width: 650, Height: 450}
		icon := woxui.Rect{X: 540, Y: 12, Width: 80, Height: 80}
		target, source := filePreviewBounds(owner, icon, display)
		if target.X < float32(area.X) || target.Y < float32(area.Y) || target.X+target.Width > float32(area.Right()) || target.Y+target.Height > float32(area.Bottom()) || source.X < 0 || source.Y < 0 || source.X+source.Width > target.Width || source.Y+source.Height > target.Height || target.X+source.X != owner.X+icon.X || target.Y+source.Y != owner.Y+icon.Y {
			t.Fatalf("misplaced animation on %+v: target=%+v source=%+v", display, target, source)
		}
	}
}

// A stale helper exit must never cancel a newer session or clear its selection.
func TestFilePreviewWindowFocusHandoff(t *testing.T) {
	app := bindTestApp(&App{visible: true})
	app.show.HideOnBlur = true
	current := &filePreviewSession{handoff: true}
	app.fileWindow = current
	app.onFocus(woxui.FocusEvent{})
	app.finishFilePreviewWindow(&filePreviewSession{}, true, "sample")
	if !app.visible || app.fileWindow != current {
		t.Fatal("focus transfer hid the query or replaced the active session")
	}
	canceled := false
	current.cancel = func() { canceled = true }
	app.cancelFilePreviewWindow()
	if !canceled || app.fileWindow != nil {
		t.Fatal("closing the launcher must cancel the helper")
	}
}

// A successful BoundsDisplay call on macOS returns an empty native hint.
func TestFilePreviewWindowResolvesLauncherDisplay(t *testing.T) {
	secondary := screen.Display{ID: "external", Scale: 1.5, Bounds: screen.Rect{X: -1600, Y: -100, Width: 1600, Height: 900}, WorkArea: screen.Rect{X: -1600, Y: -76, Width: 1600, Height: 876}}
	primary := screen.Display{ID: "main", Scale: 2, Primary: true, Bounds: screen.Rect{Width: 1440, Height: 900}}
	displays := []screen.Display{primary, secondary}
	owner := woxui.Rect{X: -1060, Y: 24, Width: 760, Height: 460}
	display, ok := filePreviewDisplay(owner, screen.Display{}, displays)
	if !ok || display != secondary {
		t.Fatalf("missing display for launcher's logical bounds: %+v", display)
	}
	target, _ := filePreviewBounds(owner, woxui.Rect{}, display)
	if target.Width <= 0 || target.Height <= 0 || target.X+target.Width > 0 || target.Y < float32(secondary.WorkArea.Y) {
		t.Fatalf("invalid preview window %+v", target)
	}
	// A Windows native monitor hint wins even when logical monitor rectangles overlap.
	primary.Bounds = secondary.Bounds
	if got, ok := filePreviewDisplay(owner, primary, displays); !ok || got != primary {
		t.Fatal("native display was overridden")
	}
	if _, ok := filePreviewDisplay(owner, screen.Display{}, nil); ok {
		t.Fatal("no displays should not launch a zero-sized helper")
	}
}

// A failed launch must leave Preview accessible for the next attempt on the same result.
func TestFilePreviewWindowCanRetry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.psd")
	app := bindTestApp(&App{visible: true, window: &woxui.Window{}})
	app.querySession.query.QueryID, app.resultList.resultsQueryID = "q", "q"
	app.resultList.selected = 0
	app.resultList.results = []queryResult{{Preview: queryPreview{PreviewType: "file", PreviewData: path}}}
	app.filePreview.filePreviews = map[string]filePreviewContent{path: {Kind: filePreviewSeparate, NativeHandler: "quicklook", Path: path}}
	app.fileWindow = &filePreviewSession{}
	app.finishFilePreviewWindow(app.fileWindow, true, path)
	failed := app.filePreview.filePreviewFor(path)
	if failed.Kind != filePreviewSeparate || failed.Text == "" || failed.NativeHandler != "quicklook" {
		t.Fatalf("lost retry after failure: %+v", failed)
	}
	app.fileWindow = &filePreviewSession{handoff: true}
	app.finishFilePreviewWindow(app.fileWindow, false, path)
	retried := app.filePreview.filePreviewFor(path)
	if retried.Kind != filePreviewSeparate || retried.Text != "" || retried.revision <= failed.revision {
		t.Fatalf("stale failure after retry: %+v", retried)
	}
}

func TestFilePreviewForAdditionalImageFormats(t *testing.T) {
	for _, ext := range []string{".webp", ".WEBP", ".bmp", ".ico", ".tif", ".tiff"} {
		t.Run(ext, func(t *testing.T) {
			path := writeSizedPreviewFile(t, "sample"+ext, 128, 0x00)
			app := bindTestApp(&App{})
			app.filePreview.prepareFilePreview(path)
			defer app.filePreview.cancelScheduledFilePreview()
			content := app.filePreview.filePreviewFor(path)
			wantType := strings.TrimPrefix(strings.ToUpper(ext), ".")
			if content.Kind != filePreviewImage || content.Image.ImageData != path || content.TypeLabel != wantType {
				t.Fatalf("%s preview = %+v, want image type %s", ext, content, wantType)
			}
			if app.filePreview.filePreviewTimer != nil || app.filePreview.fileRequests[path] {
				t.Fatalf("%s scheduled a background text read", ext)
			}
		})
	}
}

func TestFilePreviewTextEncodings(t *testing.T) {
	encode := func(t *testing.T, raw string, transformFunc func(string) ([]byte, error)) []byte {
		t.Helper()
		out, err := transformFunc(raw)
		if err != nil {
			t.Fatalf("encode %q: %v", raw, err)
		}
		return out
	}

	t.Run("utf8 bom stripped before markdown", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "readme.md")
		if err := os.WriteFile(path, append([]byte{0xEF, 0xBB, 0xBF}, []byte("# Title\nHello")...), 0o600); err != nil {
			t.Fatal(err)
		}
		content := inspectPreviewFile(t.Context(), path, ".md", false)
		if content.Kind != filePreviewMarkdown || content.Text != "# Title\nHello" || len(content.Tags) != 2 {
			t.Fatalf("utf8 bom markdown = %+v", content)
		}
	})

	t.Run("utf16 le and be with bom", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			endian unicode.Endianness
			want   textPreviewEncoding
		}{
			{"le", unicode.LittleEndian, textEncodingUTF16LE},
			{"be", unicode.BigEndian, textEncodingUTF16BE},
		} {
			t.Run(tc.name, func(t *testing.T) {
				payload := encode(t, "你好 Wox\r\n第二行", func(s string) ([]byte, error) {
					return unicode.UTF16(tc.endian, unicode.UseBOM).NewEncoder().Bytes([]byte(s))
				})
				path := filepath.Join(t.TempDir(), "notes.txt")
				if err := os.WriteFile(path, payload, 0o600); err != nil {
					t.Fatal(err)
				}
				content := inspectPreviewFile(t.Context(), path, ".txt", false)
				if content.Kind != filePreviewText || content.Text != "你好 Wox\n第二行" {
					t.Fatalf("utf16 %s = %+v", tc.name, content)
				}
				if len(content.Tags) != 3 || content.Tags[2].Label != string(tc.want) {
					t.Fatalf("utf16 %s tags = %+v, want %s", tc.name, content.Tags, tc.want)
				}
			})
		}

		// Truncated UTF-16 LE at an odd byte or split surrogate pair still decodes cleanly.
		full := encode(t, "Hi 😀!", func(s string) ([]byte, error) {
			return unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewEncoder().Bytes([]byte(s))
		})
		// BOM(2) + "Hi "(6) + high surrogate(2) + first byte of low surrogate(1)
		text, enc, ok := decodeFilePreviewText(full[:11], true)
		if !ok || enc != textEncodingUTF16LE || text != "Hi " {
			t.Fatalf("truncated surrogate = (%q, %q, %v)", text, enc, ok)
		}

		// UTF-32 LE BOM must not be misread as UTF-16 LE.
		if _, _, ok := decodeFilePreviewText([]byte{0xFF, 0xFE, 0x00, 0x00, 'A', 0, 0, 0}, false); ok {
			t.Fatal("UTF-32 LE payload was misclassified as UTF-16 text")
		}
	})

	t.Run("legacy cjk encodings", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			source string
			enc    textPreviewEncoding
			bytes  []byte
		}{
			{
				name:   "gb18030",
				source: "中文测试：GBK编码文本\n第二行",
				enc:    textEncodingGB18030,
				bytes:  encode(t, "中文测试：GBK编码文本\n第二行", func(s string) ([]byte, error) { return simplifiedchinese.GB18030.NewEncoder().Bytes([]byte(s)) }),
			},
			{
				name:   "big5",
				source: "繁體中文測試內容",
				enc:    textEncodingBig5,
				bytes:  encode(t, "繁體中文測試內容", func(s string) ([]byte, error) { return traditionalchinese.Big5.NewEncoder().Bytes([]byte(s)) }),
			},
			{
				name:   "shift_jis",
				source: "日本語テスト文字列",
				enc:    textEncodingShiftJIS,
				bytes:  encode(t, "日本語テスト文字列", func(s string) ([]byte, error) { return japanese.ShiftJIS.NewEncoder().Bytes([]byte(s)) }),
			},
			{
				name:   "euc_kr",
				source: "한국어 텍스트 미리보기",
				enc:    textEncodingEUCKR,
				bytes:  encode(t, "한국어 텍스트 미리보기", func(s string) ([]byte, error) { return korean.EUCKR.NewEncoder().Bytes([]byte(s)) }),
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				text, gotEnc, ok := decodeFilePreviewTextWithOrder(tc.bytes, false, legacyEncodingOrderForTag(tc.enc))
				if !ok || gotEnc != tc.enc || text != tc.source {
					t.Fatalf("%s decoded = (%q, %q, %v), want (%q, %q, true)", tc.name, text, gotEnc, ok, tc.source, tc.enc)
				}
				// Truncated mid-character tail still decodes cleanly.
				truncatedText, truncatedEnc, truncatedOK := decodeFilePreviewTextWithOrder(tc.bytes[:len(tc.bytes)-1], true, legacyEncodingOrderForTag(tc.enc))
				if !truncatedOK || truncatedEnc != tc.enc || !strings.HasPrefix(tc.source, truncatedText) || truncatedText == "" {
					t.Fatalf("%s truncated = (%q, %q, %v)", tc.name, truncatedText, truncatedEnc, truncatedOK)
				}
			})
		}

		// End-to-end GBK file inspection adds the encoding tag.
		gbkBytes := encode(t, "中文日志内容\r\n状态正常", func(s string) ([]byte, error) {
			return simplifiedchinese.GB18030.NewEncoder().Bytes([]byte(s))
		})
		path := filepath.Join(t.TempDir(), "gbk.log")
		if err := os.WriteFile(path, gbkBytes, 0o600); err != nil {
			t.Fatal(err)
		}
		content := inspectPreviewFile(t.Context(), path, ".log", false)
		if content.Kind != filePreviewText || content.Text != "中文日志内容\n状态正常" {
			t.Fatalf("gbk file preview = %+v", content)
		}
		if len(content.Tags) != 3 || content.Tags[2].Label != string(textEncodingGB18030) {
			t.Fatalf("gbk tags = %+v", content.Tags)
		}

		// Non-NUL binary payload with control bytes must still be rejected.
		if _, _, ok := decodeFilePreviewText([]byte{0x81, 0x40, 0x07, 0x1B, 0x82, 0x50}, false); ok {
			t.Fatal("control-character binary payload was misclassified as legacy text")
		}
	})
}
