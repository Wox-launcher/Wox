package plugin

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"wox/util"

	"github.com/google/uuid"
)

const (
	defaultArchiveEntryMaxBytes = 16 << 20
	hardArchiveEntryMaxBytes    = 24 << 20
	maxOpenArchivesPerPlugin    = 8
)

// OpenArchiveOption selects a downloaded archive and an optional entry name filter.
type OpenArchiveOption struct {
	CacheKey string `json:"CacheKey"`
	Prefix   string `json:"Prefix,omitempty"`
	Suffix   string `json:"Suffix,omitempty"`
}

// OpenArchiveResult returns a handle for sequential reading.
type OpenArchiveResult struct {
	Success      bool   `json:"Success"`
	Handle       string `json:"Handle,omitempty"`
	TotalEntries int    `json:"TotalEntries,omitempty"`
	ErrMsg       string `json:"ErrMsg,omitempty"`
}

// ReadNextArchiveEntryOption bounds how much of the next matching entry is returned.
type ReadNextArchiveEntryOption struct {
	Handle   string `json:"Handle"`
	MaxBytes int    `json:"MaxBytes,omitempty"`
	Binary   bool   `json:"Binary,omitempty"`
}

// ReadNextArchiveEntryResult carries one entry, or EOF when none remain.
type ReadNextArchiveEntryResult struct {
	Success    bool   `json:"Success"`
	EOF        bool   `json:"EOF,omitempty"`
	Name       string `json:"Name,omitempty"`
	Size       int64  `json:"Size,omitempty"`
	Data       string `json:"Data,omitempty"`
	DataBase64 string `json:"DataBase64,omitempty"`
	Truncated  bool   `json:"Truncated,omitempty"`
	ErrMsg     string `json:"ErrMsg,omitempty"`
}

// CloseArchiveOption identifies the handle to release.
type CloseArchiveOption struct {
	Handle string `json:"Handle"`
}

// CloseArchiveResult reports whether the handle was released.
type CloseArchiveResult struct {
	Success bool   `json:"Success"`
	ErrMsg  string `json:"ErrMsg,omitempty"`
}

type pluginArchiveHandle struct {
	owner  *Instance
	prefix string
	suffix string

	mu        sync.Mutex
	file      *os.File
	gzip      *gzip.Reader
	tarSource *archiveReader
	tar       *tar.Reader
	zip       *zip.ReadCloser
	zipFiles  []*zip.File
	zipIndex  int
}

// pluginArchives maps opaque handle IDs to open archives.
var pluginArchives = util.NewHashMap[string, *pluginArchiveHandle]()

func (h *pluginArchiveHandle) close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.gzip != nil {
		_ = h.gzip.Close()
		h.gzip = nil
		h.tar = nil
		h.tarSource = nil
	}
	if h.zip != nil {
		_ = h.zip.Close()
		h.zip = nil
	}
	if h.file != nil {
		_ = h.file.Close()
		h.file = nil
	}
}

// detachArchive checks ownership and removes the handle atomically. File I/O stays outside the map lock.
func detachArchive(key string, owner *Instance) {
	var removed *pluginArchiveHandle
	pluginArchives.Compute(key, func(h *pluginArchiveHandle, exists bool) (*pluginArchiveHandle, bool) {
		if exists && h.owner == owner {
			removed = h
			return nil, false
		}
		return h, exists
	})
	if removed != nil {
		removed.close()
	}
}

// ClosePluginArchives releases every archive owned by a plugin when it unloads.
func ClosePluginArchives(pluginID string) {
	for _, key := range pluginArchives.Keys() {
		if h, ok := pluginArchives.Load(key); ok && h.owner.Metadata.Id == pluginID {
			detachArchive(key, h.owner)
		}
	}
}

// archiveReader checks the current call even while tar.Next discards a large unmatched entry.
type archiveReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r *archiveReader) Read(buf []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(buf[:min(len(buf), 64*1024)])
}

// archiveEntryMatches keeps traversal-style names out and applies the caller's filter.
func archiveEntryMatches(name, prefix, suffix string) bool {
	normalized := strings.ReplaceAll(name, "\\", "/")
	if strings.HasPrefix(normalized, "/") {
		return false
	}
	for _, part := range strings.Split(normalized, "/") {
		if part == ".." {
			return false
		}
	}
	return strings.HasPrefix(normalized, prefix) && strings.HasSuffix(normalized, suffix)
}

func openTarGzip(path string) (*os.File, *gzip.Reader, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	gz, err := gzip.NewReader(bufio.NewReaderSize(file, 256*1024))
	if err != nil {
		_ = file.Close()
		return nil, nil, err
	}
	return file, gz, nil
}

// OpenArchive opens a downloaded .tar.gz or .zip for sequential reading of matching regular files.
func (a *APIImpl) OpenArchive(ctx context.Context, option OpenArchiveOption) OpenArchiveResult {
	if err := ctx.Err(); err != nil {
		return OpenArchiveResult{ErrMsg: err.Error()}
	}
	if err := validateCacheKey(option.CacheKey); err != nil {
		return OpenArchiveResult{ErrMsg: err.Error()}
	}
	dir, err := a.pluginDownloadsDir()
	if err != nil {
		return OpenArchiveResult{ErrMsg: err.Error()}
	}
	pluginID := a.pluginInstance.Metadata.Id
	open := 0
	pluginArchives.Range(func(_ string, h *pluginArchiveHandle) bool {
		if h.owner.Metadata.Id == pluginID {
			open++
		}
		return true
	})
	if open >= maxOpenArchivesPerPlugin {
		return OpenArchiveResult{ErrMsg: fmt.Sprintf("too many open archives (max %d)", maxOpenArchivesPerPlugin)}
	}

	path := filepath.Join(dir, option.CacheKey)
	magic := make([]byte, 4)
	probe, err := os.Open(path)
	if err != nil {
		return OpenArchiveResult{ErrMsg: err.Error()}
	}
	n, _ := io.ReadFull(probe, magic)
	_ = probe.Close()
	handle := &pluginArchiveHandle{owner: a.pluginInstance, prefix: option.Prefix, suffix: option.Suffix}
	total := 0
	switch {
	case n >= 2 && magic[0] == 0x1f && magic[1] == 0x8b:
		// Count in a separate pass so reading can stay strictly sequential afterwards.
		countFile, countGzip, err := openTarGzip(path)
		if err != nil {
			return OpenArchiveResult{ErrMsg: err.Error()}
		}
		countTar := tar.NewReader(&archiveReader{ctx: ctx, reader: countGzip})
		for {
			header, err := countTar.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				_ = countGzip.Close()
				_ = countFile.Close()
				return OpenArchiveResult{ErrMsg: err.Error()}
			}
			if header.Typeflag == tar.TypeReg && archiveEntryMatches(header.Name, option.Prefix, option.Suffix) {
				total++
			}
		}
		_ = countGzip.Close()
		_ = countFile.Close()
		handle.file, handle.gzip, err = openTarGzip(path)
		if err != nil {
			return OpenArchiveResult{ErrMsg: err.Error()}
		}
		handle.tarSource = &archiveReader{reader: handle.gzip}
		handle.tar = tar.NewReader(handle.tarSource)
	case n >= 4 && magic[0] == 'P' && magic[1] == 'K' && magic[2] == 3 && magic[3] == 4:
		reader, err := zip.OpenReader(path)
		if err != nil {
			return OpenArchiveResult{ErrMsg: err.Error()}
		}
		for _, file := range reader.File {
			if ctx.Err() != nil {
				break
			}
			if file.Mode().IsRegular() && archiveEntryMatches(file.Name, option.Prefix, option.Suffix) {
				handle.zipFiles = append(handle.zipFiles, file)
			}
		}
		handle.zip = reader
		total = len(handle.zipFiles)
	default:
		return OpenArchiveResult{ErrMsg: "unsupported archive format (expected .tar.gz or .zip)"}
	}

	if err := ctx.Err(); err != nil {
		handle.close()
		return OpenArchiveResult{ErrMsg: err.Error()}
	}
	id := uuid.NewString()
	pluginArchives.Store(id, handle)
	return OpenArchiveResult{Success: true, Handle: id, TotalEntries: total}
}

// readBounded reads up to limit bytes from r, pre-sizing the buffer from sizeHint when known so
// multi-megabyte archive entries do not trigger repeated io.ReadAll slice doublings.
func readBounded(r io.Reader, sizeHint int64, limit int) ([]byte, bool, error) {
	capHint := limit + 1
	if sizeHint >= 0 && sizeHint < int64(capHint) {
		capHint = int(sizeHint) + 1
	}
	buf := make([]byte, 0, capHint)
	for {
		if len(buf) == cap(buf) {
			if cap(buf) >= limit+1 {
				return buf[:limit], true, nil
			}
			nextCap := cap(buf) * 2
			if nextCap < 4096 {
				nextCap = 4096
			}
			if nextCap > limit+1 {
				nextCap = limit + 1
			}
			grown := make([]byte, len(buf), nextCap)
			copy(grown, buf)
			buf = grown
		}
		n, err := r.Read(buf[len(buf):cap(buf)])
		buf = buf[:len(buf)+n]
		if len(buf) > limit {
			return buf[:limit], true, nil
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return buf, false, nil
			}
			return nil, false, err
		}
	}
}

// ReadNextArchiveEntryRaw returns entry metadata plus the raw payload bytes without string or
// base64 conversion, allowing in-process hosts like WASM to copy directly into guest memory.
func (a *APIImpl) ReadNextArchiveEntryRaw(ctx context.Context, option ReadNextArchiveEntryOption) (ReadNextArchiveEntryResult, []byte) {
	handle, ok := pluginArchives.Load(option.Handle)
	if !ok || handle.owner != a.pluginInstance {
		return ReadNextArchiveEntryResult{ErrMsg: "unknown archive handle"}, nil
	}
	limit := option.MaxBytes
	if limit <= 0 {
		limit = defaultArchiveEntryMaxBytes
	}
	limit = min(limit, hardArchiveEntryMaxBytes)

	handle.mu.Lock()
	defer handle.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return ReadNextArchiveEntryResult{ErrMsg: err.Error()}, nil
	}
	var (
		name      string
		size      int64
		data      []byte
		truncated bool
		err       error
	)
	switch {
	case handle.tar != nil:
		// The open call and every subsequent read have independent cancellation scopes.
		handle.tarSource.ctx = ctx
		defer func() { handle.tarSource.ctx = nil }()
		for {
			header, nextErr := handle.tar.Next()
			if errors.Is(nextErr, io.EOF) {
				return ReadNextArchiveEntryResult{Success: true, EOF: true}, nil
			}
			if nextErr != nil {
				return ReadNextArchiveEntryResult{ErrMsg: nextErr.Error()}, nil
			}
			if header.Typeflag != tar.TypeReg || !archiveEntryMatches(header.Name, handle.prefix, handle.suffix) {
				continue
			}
			name, size = header.Name, header.Size
			data, truncated, err = readBounded(handle.tar, header.Size, limit)
			break
		}
	case handle.zip != nil:
		if handle.zipIndex >= len(handle.zipFiles) {
			return ReadNextArchiveEntryResult{Success: true, EOF: true}, nil
		}
		file := handle.zipFiles[handle.zipIndex]
		handle.zipIndex++
		name, size = file.Name, int64(file.UncompressedSize64)
		var reader io.ReadCloser
		if reader, err = file.Open(); err == nil {
			data, truncated, err = readBounded(&archiveReader{ctx: ctx, reader: reader}, int64(file.UncompressedSize64), limit)
			_ = reader.Close()
		}
	default:
		return ReadNextArchiveEntryResult{ErrMsg: "archive is closed"}, nil
	}
	if err != nil {
		return ReadNextArchiveEntryResult{ErrMsg: err.Error()}, nil
	}
	return ReadNextArchiveEntryResult{Success: true, Name: name, Size: size, Truncated: truncated}, data
}

// ReadNextArchiveEntry returns the next matching entry, bounded by MaxBytes.
func (a *APIImpl) ReadNextArchiveEntry(ctx context.Context, option ReadNextArchiveEntryOption) ReadNextArchiveEntryResult {
	result, data := a.ReadNextArchiveEntryRaw(ctx, option)
	if !result.Success || result.EOF || len(data) == 0 {
		return result
	}
	if option.Binary {
		result.DataBase64 = base64.StdEncoding.EncodeToString(data)
	} else {
		result.Data = string(data)
	}
	return result
}

// CloseArchive releases an open archive handle.
func (a *APIImpl) CloseArchive(_ context.Context, option CloseArchiveOption) CloseArchiveResult {
	detachArchive(option.Handle, a.pluginInstance)
	return CloseArchiveResult{Success: true}
}
