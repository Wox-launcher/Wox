package launcher

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	maxArchivePreviewEntries   = 500
	maxArchiveCentralDirCount  = 50000
	maxArchivePreviewScanBytes = 32 * 1024 * 1024
)

type archiveFormat string

const (
	archiveFormatNone  archiveFormat = ""
	archiveFormatZip   archiveFormat = "ZIP"
	archiveFormatTar   archiveFormat = "TAR"
	archiveFormatTarGz archiveFormat = "TAR.GZ"
)

// archivePreviewContent holds a bounded, tree-ordered listing of an archive.
type archivePreviewContent struct {
	Entries     []archivePreviewEntry
	FolderCount int
	FileCount   int
	Truncated   bool
	PartialScan bool
}

type archivePreviewEntry struct {
	Path    string
	Size    int64
	IsDir   bool
	HasSize bool
}

// detectArchiveFormat identifies archive formats supported by the built-in
// listing preview, matching compound .tar.gz suffixes on the full file name.
func detectArchiveFormat(path string) archiveFormat {
	name := strings.ToLower(filepath.Base(path))
	switch {
	case strings.HasSuffix(name, ".tar.gz"), strings.HasSuffix(name, ".tgz"):
		return archiveFormatTarGz
	case strings.HasSuffix(name, ".tar"):
		return archiveFormatTar
	case strings.HasSuffix(name, ".zip"):
		return archiveFormatZip
	default:
		return archiveFormatNone
	}
}

// inspectArchivePreview reads archive metadata off the UI thread with bounded
// entry and decompression caps so large or hostile archives cannot stall Wox.
func inspectArchivePreview(ctx context.Context, path string, info os.FileInfo, format archiveFormat) filePreviewContent {
	typeLabel := string(format)
	tags := []previewTag{{Label: typeLabel}, {Label: formatFileSize(info.Size())}}
	content := filePreviewMetadata(path, typeLabel, info, tags)
	var (
		listing archivePreviewContent
		err     error
	)
	switch format {
	case archiveFormatZip:
		listing, err = inspectZipArchive(ctx, path)
	case archiveFormatTar:
		listing, err = inspectTarArchive(ctx, path, false)
	case archiveFormatTarGz:
		listing, err = inspectTarArchive(ctx, path, true)
	default:
		return filePreviewContent{Kind: filePreviewError, Path: path, Text: "i18n:ui_file_preview_archive_read_failed"}
	}
	if ctx.Err() != nil {
		return filePreviewContent{}
	}
	if err != nil {
		return filePreviewContent{Kind: filePreviewError, Path: path, Text: "i18n:ui_file_preview_archive_read_failed"}
	}
	content.Kind = filePreviewArchive
	content.Archive = listing
	return content
}

func inspectZipArchive(ctx context.Context, path string) (archivePreviewContent, error) {
	reader, err := zip.OpenReader(path)
	if err != nil {
		return archivePreviewContent{}, err
	}
	defer reader.Close()

	collector := newArchiveCollector()
	partialScan := len(reader.File) > maxArchiveCentralDirCount
	limit := min(len(reader.File), maxArchiveCentralDirCount)
	for index := 0; index < limit; index++ {
		if ctx.Err() != nil {
			return archivePreviewContent{}, ctx.Err()
		}
		file := reader.File[index]
		name := decodeArchiveEntryName(file.Name)
		isDir := file.FileInfo().IsDir() || strings.HasSuffix(name, "/") || strings.HasSuffix(name, `\`)
		collector.add(name, int64(file.UncompressedSize64), isDir, !isDir)
	}
	return collector.finish(partialScan), nil
}

func inspectTarArchive(ctx context.Context, path string, compressed bool) (archivePreviewContent, error) {
	file, err := os.Open(path)
	if err != nil {
		return archivePreviewContent{}, err
	}
	defer file.Close()

	var (
		stream  io.Reader = file
		limited *boundedArchiveReader
	)
	if compressed {
		gz, err := gzip.NewReader(file)
		if err != nil {
			return archivePreviewContent{}, err
		}
		defer gz.Close()
		limited = &boundedArchiveReader{reader: gz, remaining: maxArchivePreviewScanBytes}
		stream = limited
	}

	tarReader := tar.NewReader(stream)
	collector := newArchiveCollector()
	partialScan := false
	for {
		if ctx.Err() != nil {
			return archivePreviewContent{}, ctx.Err()
		}
		header, err := tarReader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			if limited != nil && limited.hitLimit {
				partialScan = true
				break
			}
			return archivePreviewContent{}, err
		}
		switch header.Typeflag {
		case tar.TypeDir, tar.TypeReg, tar.TypeRegA, tar.TypeSymlink, tar.TypeLink:
		default:
			continue
		}
		if len(collector.items) >= maxArchivePreviewEntries {
			// Stop scanning once another visible entry confirms truncation so large tarballs stay responsive.
			partialScan = true
			break
		}
		isDir := header.Typeflag == tar.TypeDir || strings.HasSuffix(header.Name, "/") || strings.HasSuffix(header.Name, `\`)
		hasSize := !isDir && (header.Typeflag == tar.TypeReg || header.Typeflag == tar.TypeRegA)
		collector.add(decodeArchiveEntryName(header.Name), header.Size, isDir, hasSize)
	}
	return collector.finish(partialScan), nil
}

// boundedArchiveReader caps decompressed bytes scanned from streaming archives
// and records whether EOF/UnexpectedEOF was caused by our safety budget.
type boundedArchiveReader struct {
	reader    io.Reader
	remaining int64
	hitLimit  bool
}

func (r *boundedArchiveReader) Read(p []byte) (int, error) {
	if r.remaining <= 0 {
		r.hitLimit = true
		return 0, io.EOF
	}
	if int64(len(p)) > r.remaining {
		p = p[:r.remaining]
	}
	n, err := r.reader.Read(p)
	r.remaining -= int64(n)
	if r.remaining <= 0 && err == nil {
		r.hitLimit = true
	}
	return n, err
}

type archiveCollectedItem struct {
	entry    archivePreviewEntry
	segments []string
}

type archiveCollector struct {
	items     []archiveCollectedItem
	seenDirs  map[string]struct{}
	seenFiles map[string]struct{}
	folders   int
	files     int
}

func newArchiveCollector() *archiveCollector {
	return &archiveCollector{
		seenDirs:  map[string]struct{}{},
		seenFiles: map[string]struct{}{},
	}
}

func (c *archiveCollector) add(rawPath string, size int64, isDir, hasSize bool) {
	segments := normalizeArchiveSegments(rawPath)
	if len(segments) == 0 {
		return
	}
	// Synthesize missing parent directories so flat ZIPs still read in tree order.
	for depth := 1; depth < len(segments); depth++ {
		dirKey := strings.Join(segments[:depth], "/")
		if _, exists := c.seenDirs[dirKey]; exists {
			continue
		}
		c.seenDirs[dirKey] = struct{}{}
		c.folders++
		c.items = append(c.items, archiveCollectedItem{
			entry:    archivePreviewEntry{Path: dirKey + "/", IsDir: true},
			segments: append([]string(nil), segments[:depth]...),
		})
	}
	fullKey := strings.Join(segments, "/")
	if isDir {
		if _, exists := c.seenDirs[fullKey]; exists {
			return
		}
		c.seenDirs[fullKey] = struct{}{}
		c.folders++
		c.items = append(c.items, archiveCollectedItem{
			entry:    archivePreviewEntry{Path: fullKey + "/", IsDir: true},
			segments: segments,
		})
		return
	}
	if _, exists := c.seenFiles[fullKey]; exists {
		return
	}
	c.seenFiles[fullKey] = struct{}{}
	c.files++
	c.items = append(c.items, archiveCollectedItem{
		entry:    archivePreviewEntry{Path: fullKey, Size: max(int64(0), size), IsDir: false, HasSize: hasSize},
		segments: segments,
	})
}

func (c *archiveCollector) finish(partialScan bool) archivePreviewContent {
	sort.Slice(c.items, func(i, j int) bool {
		return compareArchiveItems(c.items[i], c.items[j])
	})
	truncated := partialScan || len(c.items) > maxArchivePreviewEntries
	limit := min(len(c.items), maxArchivePreviewEntries)
	entries := make([]archivePreviewEntry, limit)
	for index := 0; index < limit; index++ {
		entries[index] = c.items[index].entry
	}
	return archivePreviewContent{
		Entries:     entries,
		FolderCount: c.folders,
		FileCount:   c.files,
		Truncated:   truncated,
		PartialScan: partialScan,
	}
}

func normalizeArchiveSegments(raw string) []string {
	normalized := strings.ReplaceAll(raw, `\`, "/")
	parts := strings.Split(normalized, "/")
	segments := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		segments = append(segments, part)
	}
	return segments
}

// compareArchiveItems orders entries in tree order: parent folders precede
// their children, and within each folder subdirectories precede files.
func compareArchiveItems(a, b archiveCollectedItem) bool {
	shared := min(len(a.segments), len(b.segments))
	for index := 0; index < shared; index++ {
		if a.segments[index] == b.segments[index] {
			continue
		}
		aDir := index < len(a.segments)-1 || a.entry.IsDir
		bDir := index < len(b.segments)-1 || b.entry.IsDir
		if aDir != bDir {
			return aDir
		}
		aLower := strings.ToLower(a.segments[index])
		bLower := strings.ToLower(b.segments[index])
		if aLower != bLower {
			return aLower < bLower
		}
		return a.segments[index] < b.segments[index]
	}
	if len(a.segments) != len(b.segments) {
		return len(a.segments) < len(b.segments)
	}
	return a.entry.IsDir && !b.entry.IsDir
}
