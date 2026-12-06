package clipboard

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"io"
	"os"
	"path/filepath"
	"sync"

	_ "golang.org/x/image/tiff"
)

const directStageClipboardImageBytes = 2 * 1024 * 1024

var ErrImageTooManyPixels = errors.New("clipboard image exceeds pixel limit")

// ImageSnapshot owns the captured payload so decoding never rereads the live clipboard.
type ImageSnapshot struct {
	bounds      image.Rectangle
	data        []byte
	stagedPath  string
	native      bool
	releaseOnce sync.Once
}

func (s *ImageSnapshot) Bounds() image.Rectangle { return s.bounds }

// Release removes any watcher-owned staged file after all subscribers finish with the snapshot.
func (s *ImageSnapshot) Release() {
	if s == nil || s.stagedPath == "" {
		return
	}
	s.releaseOnce.Do(func() {
		_ = os.Remove(s.stagedPath)
	})
}

// Decode checks dimensions before allocating pixels. Zero preserves unrestricted legacy reads.
func (s *ImageSnapshot) Decode(maxPixels int64) (image.Image, error) {
	w, h := int64(s.bounds.Dx()), int64(s.bounds.Dy())
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("decode image: invalid dimensions")
	}
	if maxPixels > 0 && w > maxPixels/h {
		return nil, ErrImageTooManyPixels
	}
	if s.stagedPath != "" {
		return DecodeImageFile(s.stagedPath)
	}
	if s.native {
		img, _, err := decodeNativeSnapshotWithPNG(s.data)
		return img, err
	}
	img, _, err := image.Decode(bytes.NewReader(s.data))
	return img, err
}

// ReadImageSnapshot captures image bytes and dimensions without decoding the pixels.
func ReadImageSnapshot() (*ImageSnapshot, error) {
	snapshot, err := readImageSnapshot()
	if errors.Is(err, noDataErr) {
		return nil, nil
	}
	return snapshot, err
}

// encodedImageSnapshot keeps immutable encoded bytes until the worker decodes them.
func encodedImageSnapshot(data []byte) (*ImageSnapshot, error) {
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}
	return &ImageSnapshot{
		bounds: image.Rect(0, 0, config.Width, config.Height),
		data:   data,
	}, nil
}

// encodedImageSnapshotFile reads dimensions from a staged file without loading its bytes into Go heap.
func encodedImageSnapshotFile(path string) (*ImageSnapshot, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	config, _, err := image.DecodeConfig(f)
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}
	return &ImageSnapshot{
		bounds:     image.Rect(0, 0, config.Width, config.Height),
		stagedPath: path,
	}, nil
}

// Stage writes the captured bytes once so a worker never rereads the changing OS clipboard.
func (s *ImageSnapshot) Stage(dir string) (string, error) {
	pattern := "snapshot-*.image"
	if s.native {
		pattern = "snapshot-*.native"
	}
	f, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return "", err
	}
	dstPath := f.Name()
	if s.stagedPath != "" {
		_ = f.Close()
		_ = os.Remove(dstPath)
		if err := os.Link(s.stagedPath, dstPath); err == nil {
			return dstPath, nil
		}
		src, err := os.Open(s.stagedPath)
		if err != nil {
			return "", err
		}
		defer src.Close()
		dst, err := os.OpenFile(dstPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return "", err
		}
		_, copyErr := io.Copy(dst, src)
		if err = errors.Join(copyErr, dst.Close()); err != nil {
			_ = os.Remove(dstPath)
			return "", err
		}
		return dstPath, nil
	}
	_, writeErr := f.Write(s.data)
	if err = errors.Join(writeErr, f.Close()); err != nil {
		os.Remove(dstPath)
		return "", err
	}
	return dstPath, nil
}

// DecodeImageFile uses the same decoder for worker inputs and in-process clipboard snapshots.
func DecodeImageFile(path string) (image.Image, error) {
	img, _, err := DecodeImageFileWithPNG(path)
	return img, err
}

// DecodeImageFileWithPNG returns any PNG bytes produced by a native decoder so callers can avoid re-encoding.
func DecodeImageFileWithPNG(path string) (image.Image, []byte, error) {
	if filepath.Ext(path) == ".native" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, nil, err
		}
		return decodeNativeSnapshotWithPNG(data)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	return img, nil, err
}
