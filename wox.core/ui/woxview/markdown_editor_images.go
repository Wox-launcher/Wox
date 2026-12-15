package woxview

import (
	"bytes"
	"context"
	"errors"
	"image"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"wox/common"
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/util"
	"wox/util/clipboard"
	"wox/util/markdowndoc"
	woxsvg "wox/util/svg"
)

const (
	editorImageCacheBudget   = 32 << 20
	editorImageMaxConcurrent = 4
)

type editorImageKey struct {
	source     string
	maxDim     int
	lightTheme bool
}

type editorImageEntry struct {
	image       *ui.Image
	bytes       int
	lastUsed    uint64
	pinned      bool
	loading     bool
	downloading bool
	failed      bool
}

// MarkdownEditorAttachmentEvent describes a local image or file added to attachmentDirectory.
type MarkdownEditorAttachmentEvent struct {
	ID       string `json:"id"`
	Path     string `json:"path"`
	Kind     string `json:"kind,omitempty"`
	FileName string `json:"fileName,omitempty"`
	Size     int64  `json:"size,omitempty"`
	Width    int    `json:"width,omitempty"`
	Height   int    `json:"height,omitempty"`
}

// MarkdownEditorAttachmentMissingEvent identifies a local attachment missing from attachmentDirectory.
type MarkdownEditorAttachmentMissingEvent struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

// MarkdownEditorAttachmentPressEvent identifies a user action on a file attachment card.
type MarkdownEditorAttachmentPressEvent struct {
	ID       string `json:"id"`
	Path     string `json:"path"`
	FileName string `json:"fileName,omitempty"`
	Size     int64  `json:"size,omitempty"`
	Action   string `json:"action"`
}

func (s *markdownEditorState) fileLocal(file markdowndoc.File) bool {
	id := markdowndoc.SanitizeNoteImageID(file.ID)
	dir := s.attachmentPath()
	if id == "" || dir == "" {
		return false
	}
	if cached, ok := s.fileLocalCache[id]; ok {
		return cached
	}
	info, err := os.Stat(filepath.Join(dir, id))
	exists := err == nil && info.Mode().IsRegular()
	if s.fileLocalCache != nil {
		s.fileLocalCache[id] = exists
	}
	return exists
}

func (s *markdownEditorState) emitAttachmentPress(blockIndex int, action string) {
	if s.config.attachmentPress == nil || blockIndex < 0 || blockIndex >= len(s.Document.Blocks) {
		return
	}
	block := s.Document.Blocks[blockIndex]
	if block.Type != markdowndoc.BlockFile || block.File == nil {
		return
	}
	relPath := s.attachmentRelativePath(block.File.ID)
	if relPath == "" {
		return
	}
	s.config.attachmentPress(MarkdownEditorAttachmentPressEvent{
		ID:       block.File.ID,
		Path:     relPath,
		FileName: block.File.FileName,
		Size:     block.File.Size,
		Action:   action,
	})
}

func (s *markdownEditorState) attachmentRelativePath(id string) string {
	dir := s.config.props.AttachmentDirectory
	if dir == "" || id == "" {
		return ""
	}
	sanitized := markdowndoc.SanitizeNoteImageID(id)
	if sanitized == "" || sanitized != id {
		return ""
	}
	return dir + "/" + id
}

// retryRecoveredAttachments clears failed local image entries once the underlying file appears on disk,
// allowing the editor to decode and display newly materialized attachments without resetting edit state.
func (s *markdownEditorState) retryRecoveredAttachments() {
	clear(s.fileLocalCache)
	if len(s.images) == 0 {
		return
	}
	for key, entry := range s.images {
		if !entry.failed || entry.loading {
			continue
		}
		if strings.HasPrefix(key.source, "http://") || strings.HasPrefix(key.source, "https://") {
			continue
		}
		if _, err := os.Stat(key.source); err == nil {
			delete(s.images, key)
			if relPath := s.attachmentRelativePath(filepath.Base(key.source)); relPath != "" {
				delete(s.missingNotified, relPath)
			}
		}
	}
}

func (s *markdownEditorState) attachmentPath() string {
	if s.config.host.DataFolder == "" || s.config.props.AttachmentDirectory == "" {
		return ""
	}
	return filepath.Join(s.config.host.DataFolder, s.config.props.AttachmentDirectory)
}

func (s *markdownEditorState) postToUI(fn func()) {
	if s.config.view != nil && s.config.view.postUI != nil {
		s.config.view.postUI(fn)
		return
	}
	_ = ui.Post(fn)
}

func (s *markdownEditorState) editorImageMaxDim() int {
	width := s.viewportWidth
	if width <= 0 {
		width = 720
	}
	height := component.MarkdownEditorImageMaxHeight * max(s.Zoom, 1)
	raw := int(math.Ceil(float64(2 * max(width, height))))
	bucket := ((raw + 255) / 256) * 256
	return max(512, min(maxSVGRasterSize, bucket))
}

func (s *markdownEditorState) resolveImageSource(img markdowndoc.Image) (source string, isRemote bool, ok bool) {
	if img.URL != "" {
		if !strings.HasPrefix(img.URL, "https://") && !strings.HasPrefix(img.URL, "http://") {
			return "", false, false
		}
		return img.URL, true, true
	}
	dir := s.attachmentPath()
	id := markdowndoc.SanitizeNoteImageID(img.ID)
	if dir == "" || id == "" || id != img.ID {
		return "", false, false
	}
	return filepath.Join(dir, id), false, true
}

func (s *markdownEditorState) imageDownloading(img markdowndoc.Image) bool {
	source, _, ok := s.resolveImageSource(img)
	if !ok || len(s.images) == 0 {
		return false
	}
	key := editorImageKey{source: source, maxDim: s.editorImageMaxDim(), lightTheme: !s.config.host.Theme.Dark}
	entry, exists := s.images[key]
	return exists && entry.downloading
}

// image serves preview-sized images from an LRU-bounded cache without blocking the UI thread.
func (s *markdownEditorState) image(img markdowndoc.Image) *ui.Image {
	source, isRemote, ok := s.resolveImageSource(img)
	if !ok {
		return nil
	}
	if s.images == nil {
		s.images = make(map[editorImageKey]*editorImageEntry)
	}
	key := editorImageKey{source: source, maxDim: s.editorImageMaxDim(), lightTheme: !s.config.host.Theme.Dark}
	if entry, exists := s.images[key]; exists {
		entry.pinned = true
		s.imageSeq++
		entry.lastUsed = s.imageSeq
		return entry.image
	}
	if s.imageInFlight >= editorImageMaxConcurrent {
		return nil
	}
	s.imageSeq++
	entry := &editorImageEntry{pinned: true, loading: true, lastUsed: s.imageSeq}
	s.images[key] = entry
	s.imageInFlight++

	ctx := s.ctx
	post := s.postToUI
	ensureAttachment := s.config.host.EnsureAttachment
	util.Go(ctx, "decode editor image", func() {
		decoded, err := decodeEditorImage(ctx, source, isRemote, key.maxDim, key.lightTheme)
		if !isRemote && errors.Is(err, os.ErrNotExist) && ensureAttachment != nil {
			post(func() {
				if ctx.Err() != nil || s.images[key] != entry {
					return
				}
				entry.downloading = true
				s.OnInvalidate()
			})
			ensureCtx, ensureCancel := context.WithTimeout(ctx, 30*time.Second)
			materialized, ok, matErr := ensureAttachment(ensureCtx, source)
			ensureCancel()
			if matErr == nil && ok && materialized != "" {
				decoded, err = decodeEditorImage(ctx, materialized, false, key.maxDim, key.lightTheme)
			} else if matErr != nil {
				err = matErr
			}
		}
		post(func() {
			if ctx.Err() != nil {
				return
			}
			s.imageInFlight = max(0, s.imageInFlight-1)
			entry.loading = false
			entry.downloading = false
			if s.images[key] != entry {
				return
			}
			if err != nil || decoded == nil {
				entry.failed = true
				if !entry.pinned {
					delete(s.images, key)
				}
				if !isRemote && errors.Is(err, os.ErrNotExist) && s.config.attachmentMissing != nil {
					if relPath := s.attachmentRelativePath(img.ID); relPath != "" && !s.missingNotified[relPath] {
						s.missingNotified[relPath] = true
						s.config.attachmentMissing(MarkdownEditorAttachmentMissingEvent{ID: img.ID, Path: relPath})
					}
				}
			} else {
				entry.image = decoded
				entry.bytes = decoded.PixelBytes()
				s.imageBytes += entry.bytes
				s.imageSeq++
				entry.lastUsed = s.imageSeq
				s.evictUnpinnedImages()
			}
			s.OnInvalidate()
		})
	})
	return nil
}

// releaseImage unpins scrolled-away images while retaining decoded previews inside the LRU budget.
func (s *markdownEditorState) releaseImage(img markdowndoc.Image) {
	source, _, ok := s.resolveImageSource(img)
	if !ok || len(s.images) == 0 {
		return
	}
	for key, entry := range s.images {
		if key.source != source {
			continue
		}
		entry.pinned = false
		if entry.failed && !entry.loading {
			delete(s.images, key)
		}
	}
	s.evictUnpinnedImages()
}

func (s *markdownEditorState) unpinImages() {
	for key, entry := range s.images {
		entry.pinned = false
		if entry.failed && !entry.loading {
			delete(s.images, key)
		}
	}
}

func (s *markdownEditorState) evictUnpinnedImages() {
	for s.imageBytes > editorImageCacheBudget {
		var oldestKey editorImageKey
		var oldestEntry *editorImageEntry
		for key, entry := range s.images {
			if entry.pinned || entry.loading {
				continue
			}
			if oldestEntry == nil || entry.lastUsed < oldestEntry.lastUsed {
				oldestKey, oldestEntry = key, entry
			}
		}
		if oldestEntry == nil {
			return
		}
		s.imageBytes -= oldestEntry.bytes
		delete(s.images, oldestKey)
	}
}

func decodeEditorImage(ctx context.Context, source string, isRemote bool, maxDim int, lightTheme bool) (*ui.Image, error) {
	path := source
	if isRemote {
		remote := common.WoxImage{ImageType: common.WoxImageTypeUrl, ImageData: source}
		localized, err := remote.MaterializeURLImage(ctx)
		if err != nil {
			return nil, err
		}
		path = localized.ImageData
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxImageSourceBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxImageSourceBytes {
		return nil, errors.New("image source exceeds 32 MiB")
	}
	if strings.EqualFold(filepath.Ext(path), ".svg") || bytes.Contains(data[:min(len(data), 512)], []byte("<svg")) {
		color := "#ffffff"
		if lightTheme {
			color = "#000000"
		}
		svgSource := strings.ReplaceAll(string(data), svgThemeIconColor, color)
		icon, err := woxsvg.Parse(strings.NewReader(svgSource))
		if err != nil {
			return nil, err
		}
		width, height := icon.ViewBoxSize()
		scale := float64(max(1, min(maxSVGRasterSize, maxDim))) / max(width, height)
		pixelWidth, pixelHeight := max(1, int(math.Round(width*scale))), max(1, int(math.Round(height*scale)))
		rgba, err := icon.Render(pixelWidth, pixelHeight)
		if err != nil {
			return nil, err
		}
		return ui.NewImageFromPackedRGBA(rgba)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 16384 || cfg.Height > 16384 || int64(cfg.Width)*int64(cfg.Height) > maxImagePixels {
		return nil, errors.New("image exceeds dimension or 16 megapixel limit")
	}
	return ui.DecodeImageMax(bytes.NewReader(data), maxDim)
}

// insertFiles preserves local images and <=10 MiB files as synced attachments, falling back to links otherwise.
func (s *markdownEditorState) insertFiles(paths []string) bool {
	if s.ReadOnly {
		return false
	}
	dir := s.attachmentPath()
	var blocks []markdowndoc.Block
	var addedImages []markdowndoc.Image
	var addedFiles []markdowndoc.File
	for _, path := range paths {
		if dir != "" {
			if _, _, err := markdowndoc.ReadImageConfig(path); err == nil {
				img, err := markdowndoc.ImportImageFile(dir, path)
				if err != nil {
					util.GetLogger().Error(context.Background(), "could not import editor attachment: "+err.Error())
					continue
				}
				blocks = append(blocks, markdowndoc.Block{Type: markdowndoc.BlockImage, Image: &img})
				addedImages = append(addedImages, img)
				continue
			}
			if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && info.Size() <= markdowndoc.MaxImportedFileBytes {
				file, err := markdowndoc.ImportAttachmentFile(dir, path)
				if err != nil {
					util.GetLogger().Error(context.Background(), "could not import editor file attachment: "+err.Error())
					continue
				}
				blocks = append(blocks, markdowndoc.Block{Type: markdowndoc.BlockFile, File: &file})
				addedFiles = append(addedFiles, file)
				continue
			}
		}
		name := filepath.Base(path)
		blocks = append(blocks, markdowndoc.Block{Type: markdowndoc.BlockParagraph, Text: name, Spans: []markdowndoc.Span{{Start: 0, End: len([]rune(name)), Link: path}}})
	}
	if len(blocks) == 0 || !s.InsertPastedDocument(markdowndoc.NormalizeDocument(markdowndoc.Document{Blocks: blocks})) {
		return false
	}
	if s.config.attachmentAdd != nil {
		for _, img := range addedImages {
			if relPath := s.attachmentRelativePath(img.ID); relPath != "" {
				s.config.attachmentAdd(MarkdownEditorAttachmentEvent{
					ID:       img.ID,
					Path:     relPath,
					Kind:     "image",
					FileName: img.FileName,
					Width:    img.Width,
					Height:   img.Height,
				})
			}
		}
		for _, file := range addedFiles {
			if relPath := s.attachmentRelativePath(file.ID); relPath != "" {
				s.config.attachmentAdd(MarkdownEditorAttachmentEvent{
					ID:       file.ID,
					Path:     relPath,
					Kind:     "file",
					FileName: file.FileName,
					Size:     file.Size,
				})
			}
		}
	}
	return true
}

// paste prefers actual prose over the bitmap preview supplied by office and browser clipboards.
func (s *markdownEditorState) paste(value string) bool {
	if s.ReadOnly {
		return false
	}
	if paths, err := clipboard.ReadFilePaths(); err == nil && len(paths) > 0 {
		return s.insertFiles(paths)
	}
	if value == "" {
		value, _ = clipboard.ReadText()
	}
	if dir := s.attachmentPath(); dir != "" && !strings.ContainsAny(strings.TrimSpace(value), " \t\n\r") {
		if img, err := clipboard.ReadImage(); err == nil && img != nil && (value == "" || img.Bounds().Dx() >= 64 && img.Bounds().Dy() >= 64) {
			ref, err := markdowndoc.ImportBitmap(dir, img, "clipboard.png")
			if err != nil {
				util.GetLogger().Error(context.Background(), "could not paste editor attachment: "+err.Error())
				return false
			}
			if !s.InsertPastedDocument(markdowndoc.NormalizeDocument(markdowndoc.Document{Blocks: []markdowndoc.Block{{Type: markdowndoc.BlockImage, Image: &ref}}})) {
				return false
			}
			if s.config.attachmentAdd != nil {
				if relPath := s.attachmentRelativePath(ref.ID); relPath != "" {
					s.config.attachmentAdd(MarkdownEditorAttachmentEvent{
						ID:       ref.ID,
						Path:     relPath,
						FileName: ref.FileName,
						Width:    ref.Width,
						Height:   ref.Height,
					})
				}
			}
			return true
		}
	}
	return value != "" && s.PasteDocument(value)
}
