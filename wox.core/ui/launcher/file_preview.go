package launcher

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"wox/ui/launcher/internal/pdfpreview"
	previewview "wox/ui/launcher/view/preview"
	woxui "wox/ui/runtime"
	"wox/util"
	"wox/util/shell"
)

// Text previews read only a bounded prefix; only native and PDF handlers need a size gate.
// Layout is also bounded so minified one-line files cannot stall DirectWrite wrapping.
const (
	maxFilePreviewDisplayBytes     = 16 * 1024
	maxFilePreviewDisplayLines     = 200
	maxFilePreviewLineRunes        = 240
	documentPreviewManualLoadBytes = 5 * 1024 * 1024
	tooLargePreviewBytes           = 50 * 1024 * 1024
	filePreviewAutoLoadDelay       = 180 * time.Millisecond
)

type filePreviewKind string

const (
	filePreviewImage    filePreviewKind = "image"
	filePreviewError    filePreviewKind = "error"
	filePreviewLoading  filePreviewKind = "loading"
	filePreviewInfo     filePreviewKind = "info"
	filePreviewMarkdown filePreviewKind = "markdown"
	filePreviewCode     filePreviewKind = "code"
	filePreviewText     filePreviewKind = "text"
	filePreviewMedia    filePreviewKind = "media"
	filePreviewNative   filePreviewKind = "native_file"
	filePreviewLarge    filePreviewKind = "large"
	filePreviewTooLarge filePreviewKind = "too_large"
	filePreviewFolder   filePreviewKind = "folder"
	filePreviewArchive  filePreviewKind = "archive"
	filePreviewSeparate filePreviewKind = "separate"
	filePreviewOpenOnly filePreviewKind = "open_only"
)

type filePreviewContent struct {
	// Assigned on publication, including a manual reload of the same path.
	revision           uint64
	Kind               filePreviewKind
	Text               string
	CodeTokens         []previewview.CodeToken
	Image              woxImage
	MediaKind          fileMediaKind
	NativeFilePath     string
	NativeHandler      string
	NativeFileAutoLoad bool
	Tags               []previewTag
	Path               string
	Size               int64
	Modified           time.Time
	TypeLabel          string
	Limited            bool
	DisplayLines       int
	Folder             folderPreviewContent
	Archive            archivePreviewContent
}

// filePreviewFor returns cached file content without starting I/O from the frame builder.
func (a *filePreviewController) filePreviewFor(path string) filePreviewContent {
	path = strings.TrimSpace(path)
	if path == "" {
		return filePreviewContent{Kind: filePreviewError, Text: "i18n:ui_file_preview_missing"}
	}
	if strings.HasPrefix(strings.ToLower(path), "http://") || strings.HasPrefix(strings.ToLower(path), "https://") {
		return filePreviewContent{Kind: filePreviewInfo, Text: path}
	}
	extension := strings.ToLower(filepath.Ext(path))
	if isImagePreviewExtension(extension) {
		return inspectImagePreview(path, extension)
	}
	if content, ok := a.filePreviews[path]; ok {
		return content
	}
	return filePreviewContent{Kind: filePreviewLoading}
}

// prepareFilePreview inspects the selected file without starting obsolete I/O during rapid selection.
func (a *filePreviewController) prepareFilePreview(path string) {
	if a.isDestroyed() {
		return
	}
	path = strings.TrimSpace(path)
	if path == "" || strings.HasPrefix(strings.ToLower(path), "http://") || strings.HasPrefix(strings.ToLower(path), "https://") {
		a.cancelScheduledFilePreview()
		return
	}
	extension := strings.ToLower(filepath.Ext(path))
	if isImagePreviewExtension(extension) {
		a.cancelScheduledFilePreview()
		return
	}
	if _, loaded := a.filePreviews[path]; loaded {
		if a.filePreviewPendingPath != path {
			a.cancelScheduledFilePreview()
		}
		return
	}
	if a.fileRequests[path] {
		return
	}
	if a.filePreviewManualPaths[path] {
		a.cancelScheduledFilePreview()
		a.startFilePreviewLoad(path, extension, true)
		return
	}
	a.scheduleFilePreviewLoad(path, extension)
}

// scheduleFilePreviewLoad waits for selection to settle, matching Flutter's delayed file preview.
func (a *filePreviewController) scheduleFilePreviewLoad(path, extension string) {
	if a.isDestroyed() || path == "" || a.filePreviewPendingPath == path {
		return
	}
	a.cancelScheduledFilePreview()
	a.filePreviewPendingPath = path
	a.filePreviewLoadGeneration++
	generation := a.filePreviewLoadGeneration
	a.filePreviewTimer = time.AfterFunc(filePreviewAutoLoadDelay, func() {
		if err := a.runOnUI("start delayed file preview", func() {
			a.startScheduledFilePreview(path, extension, generation)
		}); err != nil {
			util.GetLogger().Error(a.lifecycleCtx, "dispatch delayed file preview: "+err.Error())
		}
	})
}

// startScheduledFilePreview starts a delayed read only when that selection is still current.
func (a *filePreviewController) startScheduledFilePreview(path, extension string, generation uint64) {
	if a.isDestroyed() || a.filePreviewLoadGeneration != generation || a.filePreviewPendingPath != path {
		return
	}
	a.filePreviewTimer = nil
	a.filePreviewPendingPath = ""
	if !a.isSelected(path) {
		return
	}
	if _, loaded := a.filePreviews[path]; loaded || a.fileRequests[path] {
		return
	}
	a.startFilePreviewLoad(path, extension, false)
}

// startFilePreviewLoad keeps both metadata inspection and content reads off the UI thread.
func (a *filePreviewController) startFilePreviewLoad(path, extension string, forceLoad bool) {
	if a.isDestroyed() {
		return
	}
	if a.fileRequests[path] {
		return
	}
	a.fileRequests[path] = true
	util.Go(a.lifecycleCtx, "load file preview", func() {
		a.loadFilePreview(path, extension, forceLoad)
	})
}

// cancelScheduledFilePreview drops a pending automatic load when the user has already moved on.
func (a *filePreviewController) cancelScheduledFilePreview() {
	if a.filePreviewTimer != nil {
		a.filePreviewTimer.Stop()
		a.filePreviewTimer = nil
	}
	if a.filePreviewPendingPath == "" {
		return
	}
	a.filePreviewLoadGeneration++
	a.filePreviewPendingPath = ""
}

// openSelectedFile only hands a local file to the system after an explicit
// action. A delayed click from an obsolete preview must never open another file.
func (a *filePreviewController) openSelectedFile(path string) {
	if !filepath.IsAbs(path) || !a.isSelected(path) {
		return
	}
	ctx := a.lifecycleCtx
	util.Go(ctx, "open selected file", func() {
		if err := shell.Open(path); err != nil {
			util.GetLogger().Warn(ctx, "default file opener failed")
		}
	})
}

// retryFilePreview rechecks the file without opting a replacement document into manual loading.
func (a *filePreviewController) retryFilePreview(path string) {
	if a.isDestroyed() || !a.isSelected(path) || a.filePreviews[path].Kind != filePreviewError {
		return
	}
	// A completed request stays registered for the query lifetime, including failures.
	delete(a.fileRequests, path)
	delete(a.filePreviews, path)
	a.startFilePreviewLoad(path, strings.ToLower(filepath.Ext(path)), false)
	a.invalidate()
}

// requestManualFilePreview loads a deferred preview after the user asks for the full contents.
func (a *filePreviewController) requestManualFilePreview(path string) {
	if a.isDestroyed() {
		return
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return
	}
	if a.filePreviewManualPaths == nil {
		a.filePreviewManualPaths = map[string]bool{}
	}
	a.filePreviewManualPaths[path] = true
	delete(a.filePreviews, path)
	delete(a.fileRequests, path)
	a.prepareFilePreview(path)
	a.invalidate()
}

// loadFilePreview applies every inspection result through the same bounded cache.
func (a *filePreviewController) loadFilePreview(path, extension string, forceLoad bool) {
	if a.isDestroyed() {
		return
	}
	content := inspectPreviewFile(a.lifecycleCtx, path, extension, forceLoad)
	if err := a.runOnUI("apply file preview", func() {
		if a.isDestroyed() {
			return
		}
		// A slow directory or archive must not evict the item selected while it was loading.
		if (content.Kind == filePreviewFolder || content.Kind == filePreviewArchive) && !a.isSelected(path) {
			delete(a.fileRequests, path)
			return
		}
		if len(a.filePreviews) >= 128 {
			// File previews are immutable during one query session; reset keeps ownership obvious.
			a.filePreviews = map[string]filePreviewContent{}
			a.fileRequests = map[string]bool{path: true}
			if a.filePreviewManualPaths[path] {
				a.filePreviewManualPaths = map[string]bool{path: true}
			} else {
				a.filePreviewManualPaths = map[string]bool{}
			}
		}
		// Directory and archive listings can hold hundreds of rows. Retain only the latest of each alongside small file previews.
		if content.Kind == filePreviewFolder || content.Kind == filePreviewArchive {
			for key, previous := range a.filePreviews {
				if previous.Kind == content.Kind && key != path {
					delete(a.filePreviews, key)
					delete(a.fileRequests, key)
				}
			}
		}
		a.contentRevision++
		content.revision = a.contentRevision
		a.filePreviews[path] = content
		a.onReady()
	}); err != nil {
		util.GetLogger().Error(a.lifecycleCtx, "dispatch file preview result: "+err.Error())
	}
}

// Cache a translation key instead of repeating the path from the preview tags in an OS error.
func filePreviewFailure(err error) string {
	switch {
	case errors.Is(err, os.ErrNotExist):
		return "i18n:ui_file_preview_missing"
	case errors.Is(err, os.ErrPermission):
		return "i18n:ui_file_preview_denied"
	default:
		return "i18n:ui_file_preview_read_failed"
	}
}

func inspectPreviewFile(ctx context.Context, path, extension string, forceLoad bool) filePreviewContent {
	return resolveFilePreview(ctx, path, extension, forceLoad, woxui.NativeFilePreviewHandler)
}

// resolveFilePreview checks for a native handler only for regular local files
// without a built-in renderer, before offering to load a large document.
func resolveFilePreview(ctx context.Context, path, extension string, forceLoad bool, handlerFor func(string) string) filePreviewContent {
	info, err := os.Stat(path)
	if err != nil {
		return filePreviewContent{Kind: filePreviewError, Text: filePreviewFailure(err), Path: path}
	}
	if info.IsDir() {
		return inspectFolderPreview(ctx, path, info)
	}
	typeLabel, tags := previewFileTypeAndTags(extension, info.Size())
	base := filePreviewMetadata(path, typeLabel, info, tags)
	if !info.Mode().IsRegular() {
		base.Kind = filePreviewInfo
		base.Text = path
		return base
	}
	nativePreview := func() filePreviewContent {
		var handler string
		if filepath.IsAbs(path) {
			handler = handlerFor(path)
			base.NativeHandler = handler
		}
		if handler != "" && base.Size <= tooLargePreviewBytes && !inlineFilePreview(extension, handler) {
			// Browsing results must never start an unfamiliar provider. forceLoad
			// only bypasses the size prompt, so keep the separate Preview action.
			base.Kind = filePreviewSeparate
			return base
		}
		return documentPreview(base, extension, forceLoad, handler != "")
	}
	switch {
	case isPDFPreviewExtension(extension):
		return documentPreview(base, extension, forceLoad, pdfpreview.Available())
	case isOfficePreviewExtension(extension):
		// Even a damaged or empty Office file must not be mistaken for plain text.
		return nativePreview()
	case isVideoPreviewExtension(extension):
		base.Kind, base.MediaKind = filePreviewMedia, fileVideo
		return base
	case isAudioPreviewExtension(extension):
		base.Kind, base.MediaKind = filePreviewMedia, fileAudio
		return base
	}
	if archiveFormat := detectArchiveFormat(path); archiveFormat != archiveFormatNone {
		return inspectArchivePreview(ctx, path, info, archiveFormat)
	}
	file, err := os.Open(path)
	if err != nil {
		base.Kind = filePreviewError
		base.Text = filePreviewFailure(err)
		return base
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxFilePreviewDisplayBytes+1))
	if err != nil {
		base.Kind = filePreviewError
		base.Text = filePreviewFailure(err)
		return base
	}
	truncated := len(data) > maxFilePreviewDisplayBytes
	if truncated {
		data = data[:maxFilePreviewDisplayBytes]
	}
	decodedText, encoding, ok := decodeFilePreviewText(data, truncated)
	if !ok {
		return nativePreview()
	}
	if encoding != textEncodingUTF8 {
		base.Tags = append(base.Tags, previewTag{Label: string(encoding)})
	}
	if extension == ".md" || extension == ".markdown" {
		// Preserve Markdown syntax; visual wrapping belongs to its renderer.
		lines := strings.SplitAfterN(decodedText, "\n", maxFilePreviewDisplayLines+1)
		base.Kind = filePreviewMarkdown
		base.Text = strings.Join(lines[:min(len(lines), maxFilePreviewDisplayLines)], "")
		base.DisplayLines = min(len(lines), maxFilePreviewDisplayLines)
		base.Limited = truncated || len(lines) > maxFilePreviewDisplayLines
		return base
	}
	if previewview.IsCodePreviewFile(filepath.Base(path)) {
		// Keep source line numbers intact and tokenize once, off the UI thread.
		base.Kind = filePreviewCode
		base.Text, base.DisplayLines, base.Limited = boundFilePreviewCode(decodedText)
		base.Limited = base.Limited || truncated
		base.CodeTokens = previewview.TokenizeCode(filepath.Base(path), base.Text)
		return base
	}
	text, lines, limited := boundFilePreviewText(decodedText)
	base.Kind = filePreviewText
	base.Text = text
	base.DisplayLines = lines
	base.Limited = truncated || limited
	return base
}

// boundFilePreviewCode keeps a source prefix instead of inserting synthetic numbered lines.
func boundFilePreviewCode(text string) (string, int, bool) {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	if text == "" {
		return "", 0, false
	}
	lines := strings.SplitN(text, "\n", maxFilePreviewDisplayLines+1)
	limited := len(lines) > maxFilePreviewDisplayLines
	lines = lines[:min(len(lines), maxFilePreviewDisplayLines)]
	for index, line := range lines {
		if runes := []rune(line); len(runes) > maxFilePreviewLineRunes {
			// Bound shaping work for minified files without changing subsequent line numbers.
			lines[index] = string(runes[:maxFilePreviewLineRunes])
			lines = lines[:index+1]
			limited = true
			break
		}
	}
	return strings.Join(lines, "\n"), len(lines), limited
}

// boundFilePreviewText hard-wraps minified lines before the preview measurer sees them.
func boundFilePreviewText(text string) (string, int, bool) {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	if text == "" {
		return "", 0, false
	}
	var builder strings.Builder
	builder.Grow(min(len(text), maxFilePreviewDisplayBytes))
	lines := 0
	limited := false
	for index, paragraph := range strings.Split(text, "\n") {
		remaining := []rune(paragraph)
		if len(remaining) == 0 {
			if lines >= maxFilePreviewDisplayLines {
				limited = true
				break
			}
			if lines > 0 || index > 0 {
				builder.WriteByte('\n')
			}
			lines++
			continue
		}
		for len(remaining) > 0 {
			if lines >= maxFilePreviewDisplayLines {
				limited = true
				break
			}
			chunk := remaining
			if len(chunk) > maxFilePreviewLineRunes {
				chunk = remaining[:maxFilePreviewLineRunes]
				remaining = remaining[maxFilePreviewLineRunes:]
			} else {
				remaining = nil
			}
			if lines > 0 {
				builder.WriteByte('\n')
			}
			builder.WriteString(string(chunk))
			lines++
		}
		if limited {
			break
		}
	}
	return builder.String(), lines, limited
}

// Check renderer support before the size gate so an unsupported document
// never advertises a load action or schedules a native handler.
func documentPreview(file filePreviewContent, extension string, forceLoad, supported bool) filePreviewContent {
	switch {
	case !supported:
		file.Kind = filePreviewOpenOnly
	case file.Size > tooLargePreviewBytes:
		file.Kind = filePreviewTooLarge
	case !forceLoad && file.Size > documentPreviewManualLoadBytes:
		file.Kind = filePreviewLarge
	case isPDFPreviewExtension(extension):
		file.Kind = filePreviewMedia
		file.MediaKind = filePDF
	default:
		file.Kind = filePreviewNative
		file.NativeFilePath = file.Path
		file.NativeFileAutoLoad = true
	}
	return file
}

// inspectImagePreview keeps decode on the image pipeline and only stats the file for type/size tags.
func inspectImagePreview(path, extension string) filePreviewContent {
	image := woxImage{ImageType: "absolute", ImageData: path}
	info, err := os.Stat(path)
	if err != nil {
		typeLabel := strings.TrimPrefix(strings.ToUpper(extension), ".")
		return filePreviewContent{Kind: filePreviewImage, Image: image, TypeLabel: typeLabel, Tags: []previewTag{{Label: typeLabel}}}
	}
	typeLabel, tags := previewFileTypeAndTags(extension, info.Size())
	content := filePreviewMetadata(path, typeLabel, info, tags)
	content.Kind = filePreviewImage
	content.Image = image
	return content
}

func previewFileTypeAndTags(extension string, size int64) (string, []previewTag) {
	typeLabel := strings.TrimPrefix(strings.ToUpper(extension), ".")
	if typeLabel == "" {
		typeLabel = "FILE"
	}
	return typeLabel, []previewTag{{Label: typeLabel}, {Label: formatFileSize(size)}}
}

func filePreviewMetadata(path, typeLabel string, info os.FileInfo, tags []previewTag) filePreviewContent {
	return filePreviewContent{Path: path, Size: info.Size(), Modified: info.ModTime(), TypeLabel: typeLabel, Tags: tags}
}

// isImagePreviewExtension identifies still images decoded by the launcher image pipeline.
func isImagePreviewExtension(extension string) bool {
	switch strings.ToLower(extension) {
	case ".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp", ".bmp", ".ico", ".tif", ".tiff":
		return true
	default:
		return false
	}
}

// isVideoPreviewExtension identifies the formats decoded by the platform media player.
func isVideoPreviewExtension(extension string) bool {
	switch strings.ToLower(extension) {
	case ".mp4", ".m4v", ".mov", ".webm":
		return true
	default:
		return false
	}
}

// isPDFPreviewExtension identifies PDF files rendered by the local page renderer.
func isPDFPreviewExtension(extension string) bool {
	return strings.EqualFold(extension, ".pdf")
}

// isAudioPreviewExtension identifies the audio formats supported by the native media player.
func isAudioPreviewExtension(extension string) bool {
	switch strings.ToLower(extension) {
	case ".mp3", ".wav", ".m4a", ".aac", ".flac", ".ogg", ".opus":
		return true
	default:
		return false
	}
}

// Registration tells us a preview is available. Inline preview also needs to
// tolerate repeated selection in the long-lived launcher. Quick Look retained
// text layouts for binary plists while BMP stayed stable in the same test.
// See wox.core/performance/2026-12-30-quick-look-memory.md before widening this list.
func inlineFilePreview(extension, handler string) bool {
	if handler == "quicklook" {
		return isOfficePreviewExtension(extension)
	}
	// Windows lets another Shell handler take over a familiar extension.
	// Only the matching Office CLSID qualifies for automatic preview.
	switch extension {
	case ".doc", ".docx":
		return strings.EqualFold(handler, "{84F66100-FF7C-4FB4-B0C0-02CD7FB668FE}")
	case ".xls", ".xlsx":
		return strings.EqualFold(handler, "{00020827-0000-0000-C000-000000000046}")
	case ".ppt", ".pptx":
		return strings.EqualFold(handler, "{65235197-874B-4A07-BDC5-E65EA825B718}")
	}
	return false
}

// isOfficePreviewExtension identifies the Office formats rendered by platform file preview handlers.
func isOfficePreviewExtension(extension string) bool {
	switch strings.ToLower(extension) {
	case ".doc", ".docx", ".xls", ".xlsx", ".ppt", ".pptx":
		return true
	default:
		return false
	}
}

// formatFileSize picks the unit from the value as it is shown, so 1048575
// bytes (1023.999 KB) reads "1.0 MB" and not "1024.0 KB".
func formatFileSize(size int64) string {
	if size < 1024 {
		return fmt.Sprintf("%d B", size)
	}
	kb := float64(size) / 1024
	if math.Round(kb*10) < 1024*10 {
		return fmt.Sprintf("%.1f KB", kb)
	}
	mb := kb / 1024
	if math.Round(mb*10) < 1024*10 {
		return fmt.Sprintf("%.1f MB", mb)
	}
	return fmt.Sprintf("%.1f GB", mb/1024)
}

// onFilePreviewKey handles local media controls and the large-file load shortcut.
func (a *App) onFilePreviewKey(event woxui.KeyEvent) bool {
	if !a.actions.actionPanel && a.filePreview.media != nil && a.filePreview.onMediaKey(event) {
		return true
	}
	if runtime.GOOS == "darwin" && !a.actions.actionPanel && a.nativeFile.nativeFilePreviewPath != "" && a.nativeFile.nativeFilePreviewError == "" {
		forward := hotkeyMatches(primaryHotkey("alt+right"), event)
		if forward || hotkeyMatches(primaryHotkey("alt+left"), event) {
			return a.nativeFile.scrollPage(a.nativeFile.nativeFilePreviewGeneration, forward)
		}
	}
	if !hotkeyMatches(primaryHotkey("l"), event) {
		return false
	}
	_, preview, visible := a.previews.selectedPreviewForLifecycle()
	preview = a.remotePreview.resolvePreview(preview)
	if !visible || preview.PreviewType != "file" {
		return false
	}
	content := a.filePreview.filePreviewFor(preview.PreviewData)
	switch content.Kind {
	case filePreviewLarge:
		a.filePreview.requestManualFilePreview(preview.PreviewData)
		return true
	case filePreviewTooLarge:
		return true
	case filePreviewNative:
		if content.NativeFileAutoLoad || a.nativeFile.nativeFilePreviewManualPath == content.NativeFilePath {
			return false
		}
		a.nativeFile.requestManualNativeFilePreview(content.NativeFilePath)
		return true
	default:
		return false
	}
}
