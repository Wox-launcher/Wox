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
	woxui "wox/ui/runtime"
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
		got := inspectPreviewFile(path, extension, false)
		if got.Kind != "media" || got.MediaKind != want || got.Path != path {
			t.Fatalf("%s: unexpected preview %+v", extension, got)
		}
	}
}

func TestInspectPreviewFileKeepsMissingMP4AsError(t *testing.T) {
	content := inspectPreviewFile(filepath.Join(t.TempDir(), "missing.mp4"), ".mp4", false)
	if content.Kind != "error" {
		t.Fatalf("missing MP4 preview kind = %q, want error", content.Kind)
	}
}

func TestInspectPreviewFileUsesNativeHandlerForOffice(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "document.docx")
	if err := os.WriteFile(filePath, []byte("office"), 0o600); err != nil {
		t.Fatalf("failed to write test Office file: %v", err)
	}

	content := inspectPreviewFile(filePath, ".docx", false)
	if content.Kind != "native_file" {
		t.Fatalf("Office preview kind = %q, want native_file", content.Kind)
	}
	if content.NativeFilePath != filePath {
		t.Fatalf("native Office preview path = %q, want %q", content.NativeFilePath, filePath)
	}
	if !content.NativeFileAutoLoad {
		t.Fatal("small Office preview should start automatically after the deferred delay")
	}
}

func TestInspectPreviewFileDefersLargeOfficeHandlerUntilRequested(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "large-document.docx")
	if err := os.WriteFile(filePath, nil, 0o600); err != nil {
		t.Fatalf("failed to create large Office file: %v", err)
	}
	if err := os.Truncate(filePath, int64(officePreviewManualLoadBytes+1)); err != nil {
		t.Fatalf("failed to size large Office file: %v", err)
	}

	content := inspectPreviewFile(filePath, ".docx", false)
	if content.Kind != "large" {
		t.Fatalf("large Office preview kind = %q, want large", content.Kind)
	}
	if content.Text != "" {
		t.Fatal("deferred Office preview should not read document bytes")
	}

	loaded := inspectPreviewFile(filePath, ".docx", true)
	if loaded.Kind != "native_file" || !loaded.NativeFileAutoLoad {
		t.Fatalf("requested Office preview = kind %q autoLoad %v, want native_file auto-load", loaded.Kind, loaded.NativeFileAutoLoad)
	}
}

func TestInspectPreviewFileAutomaticallyBoundsLargeText(t *testing.T) {
	for _, extension := range []string{".js", ".txt", ".md"} {
		t.Run(extension, func(t *testing.T) {
			filePath := writeSizedPreviewFile(t, "large"+extension, 6*1024*1024, 'a')
			content := inspectPreviewFile(filePath, extension, false)
			want := map[string]string{".js": "code", ".txt": "text", ".md": "markdown"}[extension]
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
			content := inspectPreviewFile(path, filepath.Ext(path), false)
			want := "code"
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
	content := inspectPreviewFile(filePath, ".txt", false)
	if content.Kind != "text" || !strings.Contains(content.Text, "bbb") {
		t.Fatalf("small text preview = kind %q text %q, want autoloaded text", content.Kind, content.Text)
	}
}

func TestInspectPreviewFileDefersLargePDFUntilRequested(t *testing.T) {
	filePath := writeSizedPreviewFile(t, "manual.pdf", officePreviewManualLoadBytes+1, '%')
	content := inspectPreviewFile(filePath, ".pdf", false)
	if content.Kind != "large" {
		t.Fatalf("large PDF preview kind = %q, want large", content.Kind)
	}

	loaded := inspectPreviewFile(filePath, ".pdf", true)
	if loaded.Kind != "media" || loaded.MediaKind != filePDF {
		t.Fatalf("requested PDF preview kind = %q, want native PDF", loaded.Kind)
	}
}

func TestInspectPreviewFileRejectsHugeOfficePreview(t *testing.T) {
	filePath := writeSizedPreviewFile(t, "huge.docx", 0, 0)
	if err := os.Truncate(filePath, int64(tooLargePreviewBytes+1)); err != nil {
		t.Fatalf("failed to size huge Office file: %v", err)
	}
	content := inspectPreviewFile(filePath, ".docx", true)
	if content.Kind != "too_large" {
		t.Fatalf("huge Office preview kind = %q, want too_large", content.Kind)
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
	filePath := writeSizedPreviewFile(t, "large.docx", officePreviewManualLoadBytes+1, 'x')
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
	app.filePreview.loadFilePreview(filePath, ".docx", false)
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
	if content := app.filePreview.filePreviewFor(filePath); content.Kind != "native_file" || !content.NativeFileAutoLoad {
		t.Fatal("manual preview did not enable the Office preview")
	}
}

func TestInspectPreviewFilePreservesUTF8AndMarkdown(t *testing.T) {
	for _, test := range []struct {
		name, source, kind string
		limited            bool
	}{
		{"unicode.txt", strings.Repeat("中", 6000), "text", true},
		{"invalid.txt", "\xff" + strings.Repeat("中", 6000), "info", false},
		{"link.md", "[link](https://example.com/" + strings.Repeat("a", 300) + ")", "markdown", false},
		{"table.md", "| Title | Value |\n| --- | --- |\n| " + strings.Repeat("a", 300) + " | value |", "markdown", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), test.name)
			if err := os.WriteFile(path, []byte(test.source), 0o600); err != nil {
				t.Fatal(err)
			}
			content := inspectPreviewFile(path, filepath.Ext(path), false)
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
	app.filePreview.filePreviews[codePath] = inspectPreviewFile(codePath, ".go", false)
	app.filePreview.filePreviews[subDir] = inspectPreviewFile(subDir, "", false)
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
	app.filePreview.filePreviews[errDir] = filePreviewContent{Kind: "folder", Path: errDir, Folder: folderPreviewContent{Path: errDir, Error: "permission denied"}}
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
