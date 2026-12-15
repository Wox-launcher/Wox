package markdowndoc

import (
	"path/filepath"
	"strconv"
	"strings"
)

const (
	notesImageRefPrefix = "notes-image:"
	notesFileRefPrefix  = "notes-file:"
)

// ParseNoteFileRef parses a portable notes-file:<id>?size=<bytes> destination.
func ParseNoteFileRef(dest string) (string, int64) {
	dest = strings.TrimSpace(dest)
	dest, rawQuery, _ := strings.Cut(dest, "?")
	value, ok := strings.CutPrefix(dest, notesFileRefPrefix)
	if !ok {
		return "", 0
	}
	id := SanitizeNoteImageID(value)
	if id == "" {
		return "", 0
	}
	var size int64
	for _, part := range strings.Split(rawQuery, "&") {
		key, val, hasEq := strings.Cut(part, "=")
		if !hasEq || key != "size" || val == "" {
			continue
		}
		if parsed, err := strconv.ParseInt(val, 10, 64); err == nil && parsed > 0 {
			size = parsed
		}
	}
	return id, size
}

// NoteImageRemoteURL returns a safe http(s) picture address when the block is not a local attachment.
func NoteImageRemoteURL(image Image) string {
	if SanitizeNoteImageID(image.ID) != "" {
		return ""
	}
	return safeNoteImageURL(image.URL)
}

// SanitizeNoteImageID keeps attachment ids as a single filename so notes cannot escape the attachments directory.
func SanitizeNoteImageID(id string) string {
	id = filepath.Base(strings.TrimSpace(id))
	if id == "." || id == ".." || id == string(filepath.Separator) || strings.ContainsAny(id, `/\`) {
		return ""
	}
	return id
}

// ParseNoteImageRef accepts the portable notes-image: id used in Markdown and HTML export.
func ParseNoteImageRef(dest string) string {
	return parseNoteImageDestination(dest).ID
}

// parsedNoteImageRef is the portable attachment pointer stored in Markdown and HTML.
type parsedNoteImageRef struct {
	ID     string
	Scale  int
	Width  int
	Height int
}

func parseNoteImageDestination(dest string) parsedNoteImageRef {
	dest = strings.TrimSpace(dest)
	dest, rawQuery, _ := strings.Cut(dest, "?")
	id := ""
	if value, ok := strings.CutPrefix(dest, notesImageRefPrefix); ok {
		id = SanitizeNoteImageID(value)
	} else if value, ok := strings.CutPrefix(dest, "attachments/"); ok {
		id = SanitizeNoteImageID(value)
	}
	return parseNoteImageQuery(id, rawQuery)
}

// parseNoteImageQuery reads optional scale and intrinsic pixel size from a notes-image URL.
func parseNoteImageQuery(id, query string) parsedNoteImageRef {
	ref := parsedNoteImageRef{ID: id}
	for _, part := range strings.Split(query, "&") {
		key, value, ok := strings.Cut(part, "=")
		if !ok || value == "" {
			continue
		}
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed <= 0 {
			continue
		}
		switch key {
		case "scale":
			ref.Scale = ClampNoteImageScale(parsed)
		case "width":
			ref.Width = parsed
		case "height":
			ref.Height = parsed
		}
	}
	return ref
}

// ClampNoteImageScale keeps a persisted display scale in the 20-100 percent range.
func ClampNoteImageScale(scale int) int {
	if scale <= 0 {
		return 0
	}
	if scale < 20 {
		return 20
	}
	if scale > 100 {
		return 100
	}
	return scale
}

// NoteImageScaleOrDefault treats 0 as full width.
func NoteImageScaleOrDefault(scale int) int {
	if scale <= 0 {
		return 100
	}
	return ClampNoteImageScale(scale)
}

// AdjustNoteImageScale steps the display scale while keeping the aspect ratio.
func AdjustNoteImageScale(scale, delta int) int {
	next := ClampNoteImageScale(NoteImageScaleOrDefault(scale) + delta)
	if next == 100 {
		return 0
	}
	return next
}
