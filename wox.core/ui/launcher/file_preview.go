package launcher

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	previewview "wox/ui/launcher/view/preview"
	woxui "wox/ui/runtime"
	"wox/util"
)

// Text previews read only a bounded prefix; only Office/PDF handlers need a size gate.
// Layout is also bounded so minified one-line files cannot stall DirectWrite wrapping.
const (
	maxFilePreviewDisplayBytes   = 16 * 1024
	maxFilePreviewDisplayLines   = 200
	maxFilePreviewLineRunes      = 240
	officePreviewManualLoadBytes = 5 * 1024 * 1024
	tooLargePreviewBytes         = 50 * 1024 * 1024
	filePreviewAutoLoadDelay     = 180 * time.Millisecond
)

type filePreviewContent struct {
	// Assigned on publication, including a manual reload of the same path.
	revision           uint64
	Kind               string
	Text               string
	CodeTokens         []previewview.CodeToken
	Image              woxImage
	MediaKind          fileMediaKind
	NativeFilePath     string
	NativeFileAutoLoad bool
	Tags               []previewTag
	Path               string
	Size               int64
	Modified           time.Time
	TypeLabel          string
	Limited            bool
	DisplayLines       int
	Folder             folderPreviewContent
}

// folderPreviewContent is a shallow directory peek used by the folder file-preview kind.
type folderPreviewContent struct {
	Name        string
	Path        string
	Modified    time.Time
	FolderCount int
	FileCount   int
	CountedAll  bool
	Entries     []folderPreviewEntry
	Error       string
}

// folderPreviewEntry is one child shown in the folder preview list.
type folderPreviewEntry struct {
	Name    string
	IsDir   bool
	Size    int64
	HasSize bool
}

// filePreviewFor returns cached file content without starting I/O from the frame builder.
func (a *filePreviewController) filePreviewFor(path string) filePreviewContent {
	path = strings.TrimSpace(path)
	if path == "" {
		return filePreviewContent{Kind: "error", Text: "File preview path is empty"}
	}
	if strings.HasPrefix(strings.ToLower(path), "http://") || strings.HasPrefix(strings.ToLower(path), "https://") {
		return filePreviewContent{Kind: "info", Text: path}
	}
	extension := strings.ToLower(filepath.Ext(path))
	if isImagePreviewExtension(extension) {
		return inspectImagePreview(path, extension)
	}
	if content, ok := a.filePreviews[path]; ok {
		return content
	}
	return filePreviewContent{Kind: "loading"}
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
	content := inspectPreviewFile(path, extension, forceLoad)
	if err := a.runOnUI("apply file preview", func() {
		if a.isDestroyed() {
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
		a.contentRevision++
		content.revision = a.contentRevision
		a.filePreviews[path] = content
		a.onReady()
	}); err != nil {
		util.GetLogger().Error(a.lifecycleCtx, "dispatch file preview result: "+err.Error())
	}
}

// inspectPreviewFile reads metadata first and only opens content within the preview budget.
func inspectPreviewFile(path, extension string, forceLoad bool) filePreviewContent {
	info, err := os.Stat(path)
	if err != nil {
		return filePreviewContent{Kind: "error", Text: fmt.Sprintf("Unable to inspect file:\n%s\n\n%v", path, err)}
	}
	if info.IsDir() {
		return inspectFolderPreview(path, info)
	}
	typeLabel, tags := previewFileTypeAndTags(extension, info.Size())
	base := filePreviewMetadata(path, typeLabel, info, tags)
	if !forceLoad {
		if deferred, ok := deferredFilePreview(base, extension, info.Size()); ok {
			return deferred
		}
	}
	switch {
	case isPDFPreviewExtension(extension):
		if isTooLargeFilePreview(extension, info.Size()) {
			base.Kind = "too_large"
			return base
		}
		base.MediaKind = filePDF
	case isVideoPreviewExtension(extension):
		base.MediaKind = fileVideo
	case isAudioPreviewExtension(extension):
		base.MediaKind = fileAudio
	}
	if base.MediaKind != "" {
		if !info.Mode().IsRegular() {
			base.Kind = "info"
			base.Text = path
			return base
		}
		base.Kind = "media"
		return base
	}
	if isOfficePreviewExtension(extension) {
		if isTooLargeFilePreview(extension, info.Size()) {
			base.Kind = "too_large"
			return base
		}
		base.Kind = "native_file"
		base.NativeFilePath = path
		base.NativeFileAutoLoad = true
		return base
	}
	file, err := os.Open(path)
	if err != nil {
		base.Kind = "error"
		base.Text = fmt.Sprintf("Unable to open file:\n%s\n\n%v", path, err)
		return base
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxFilePreviewDisplayBytes+1))
	if err != nil {
		base.Kind = "error"
		base.Text = fmt.Sprintf("Unable to read file:\n%s\n\n%v", path, err)
		return base
	}
	truncated := len(data) > maxFilePreviewDisplayBytes
	if truncated {
		data = data[:maxFilePreviewDisplayBytes]
		// Drop only an incomplete final rune; malformed bytes elsewhere still fail validation.
		start := len(data) - 1
		for start > 0 && !utf8.RuneStart(data[start]) {
			start--
		}
		if !utf8.FullRune(data[start:]) {
			data = data[:start]
		}
	}
	if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		base.Kind = "info"
		base.Text = fmt.Sprintf("%s preview is not available yet.\n\n%s", typeLabel, path)
		return base
	}
	if extension == ".md" || extension == ".markdown" {
		// Preserve Markdown syntax; visual wrapping belongs to its renderer.
		lines := strings.SplitAfterN(string(data), "\n", maxFilePreviewDisplayLines+1)
		base.Kind = "markdown"
		base.Text = strings.Join(lines[:min(len(lines), maxFilePreviewDisplayLines)], "")
		base.DisplayLines = min(len(lines), maxFilePreviewDisplayLines)
		base.Limited = truncated || len(lines) > maxFilePreviewDisplayLines
		return base
	}
	if previewview.IsCodePreviewFile(filepath.Base(path)) {
		// Keep source line numbers intact and tokenize once, off the UI thread.
		base.Kind = "code"
		base.Text, base.DisplayLines, base.Limited = boundFilePreviewCode(string(data))
		base.Limited = base.Limited || truncated
		base.CodeTokens = previewview.TokenizeCode(filepath.Base(path), base.Text)
		return base
	}
	text, lines, limited := boundFilePreviewText(string(data))
	base.Kind = "text"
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

// deferredFilePreview keeps expensive text layout and native handlers off the automatic selection path.
func deferredFilePreview(base filePreviewContent, extension string, size int64) (filePreviewContent, bool) {
	if isTooLargeFilePreview(extension, size) {
		base.Kind = "too_large"
		return base, true
	}
	if shouldDeferFilePreview(extension, size) {
		base.Kind = "large"
		return base, true
	}
	return filePreviewContent{}, false
}

func shouldDeferFilePreview(extension string, size int64) bool {
	return (isOfficePreviewExtension(extension) || isPDFPreviewExtension(extension)) && size > officePreviewManualLoadBytes
}

func isTooLargeFilePreview(extension string, size int64) bool {
	if !isOfficePreviewExtension(extension) && !isPDFPreviewExtension(extension) {
		return false
	}
	return size > tooLargePreviewBytes
}

// inspectImagePreview keeps decode on the image pipeline and only stats the file for type/size tags.
func inspectImagePreview(path, extension string) filePreviewContent {
	image := woxImage{ImageType: "absolute", ImageData: path}
	info, err := os.Stat(path)
	if err != nil {
		typeLabel := strings.TrimPrefix(strings.ToUpper(extension), ".")
		return filePreviewContent{Kind: "image", Image: image, TypeLabel: typeLabel, Tags: []previewTag{{Label: typeLabel}}}
	}
	typeLabel, tags := previewFileTypeAndTags(extension, info.Size())
	content := filePreviewMetadata(path, typeLabel, info, tags)
	content.Kind = "image"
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
	case ".png", ".jpg", ".jpeg", ".gif", ".svg":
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

// isOfficePreviewExtension identifies the Office formats delegated to a Windows shell preview handler.
func isOfficePreviewExtension(extension string) bool {
	switch strings.ToLower(extension) {
	case ".doc", ".docx", ".xls", ".xlsx", ".ppt", ".pptx":
		return true
	default:
		return false
	}
}

func formatFileSize(size int64) string {
	if size < 1024 {
		return fmt.Sprintf("%d B", size)
	}
	if size < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(size)/1024)
	}
	if size < 1024*1024*1024 {
		return fmt.Sprintf("%.1f MB", float64(size)/(1024*1024))
	}
	return fmt.Sprintf("%.1f GB", float64(size)/(1024*1024*1024))
}

func formatFileSizeMegabytes(size int64) string {
	return fmt.Sprintf("%.1f", float64(size)/(1024*1024))
}

// onFilePreviewKey handles local media controls and the large-file load shortcut.
func (a *App) onFilePreviewKey(event woxui.KeyEvent) bool {
	if !a.actions.actionPanel && a.filePreview.media != nil && a.filePreview.onMediaKey(event) {
		return true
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
	case "large":
		a.filePreview.requestManualFilePreview(preview.PreviewData)
		return true
	case "too_large":
		return true
	case "native_file":
		if content.NativeFileAutoLoad || a.nativeFile.nativeFilePreviewManualPath == content.NativeFilePath {
			return false
		}
		a.nativeFile.requestManualNativeFilePreview(content.NativeFilePath)
		return true
	default:
		return false
	}
}
