package markdowndoc

import (
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
)

// ImportImageFile copies an image into the editor attachment directory.
// Bytes stay on disk so Cloud Sync only transports the attachment id in note JSON.
func ImportImageFile(directory, src string) (Image, error) {
	src = strings.TrimSpace(src)
	if src == "" {
		return Image{}, fmt.Errorf("image path is required")
	}
	source, err := os.Open(src)
	if err != nil {
		return Image{}, fmt.Errorf("open image: %w", err)
	}
	defer source.Close()

	if err := os.MkdirAll(directory, 0700); err != nil {
		return Image{}, err
	}

	id := uuid.NewString() + noteImageExtension(src)
	destPath := filepath.Join(directory, id)
	dest, err := os.Create(destPath)
	if err != nil {
		return Image{}, fmt.Errorf("create attachment: %w", err)
	}
	if _, err := io.Copy(dest, source); err != nil {
		dest.Close()
		_ = os.Remove(destPath)
		return Image{}, fmt.Errorf("copy attachment: %w", err)
	}
	if err := dest.Close(); err != nil {
		_ = os.Remove(destPath)
		return Image{}, err
	}

	imported := Image{ID: id, FileName: filepath.Base(src)}
	if config, _, err := ReadImageConfig(destPath); err == nil {
		imported.Width = config.Width
		imported.Height = config.Height
	}
	return imported, nil
}

// ImportBitmap persists a decoded clipboard bitmap as a PNG attachment.
func ImportBitmap(directory string, img image.Image, fileName string) (Image, error) {
	if img == nil {
		return Image{}, fmt.Errorf("image is required")
	}

	if err := os.MkdirAll(directory, 0700); err != nil {
		return Image{}, err
	}
	fileName = strings.TrimSpace(fileName)
	if fileName == "" {
		fileName = "clipboard.png"
	}
	id := uuid.NewString() + noteImageExtension(fileName)
	destPath := filepath.Join(directory, id)
	dest, err := os.Create(destPath)
	if err != nil {
		return Image{}, fmt.Errorf("create attachment: %w", err)
	}
	if err := png.Encode(dest, img); err != nil {
		dest.Close()
		_ = os.Remove(destPath)
		return Image{}, fmt.Errorf("encode attachment: %w", err)
	}
	if err := dest.Close(); err != nil {
		_ = os.Remove(destPath)
		return Image{}, err
	}
	bounds := img.Bounds()
	return Image{
		ID: id, FileName: filepath.Base(fileName), Width: bounds.Dx(), Height: bounds.Dy(),
	}, nil
}

func noteImageExtension(path string) string {
	switch ext := strings.ToLower(filepath.Ext(path)); ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".tif", ".tiff", ".heic", ".heif":
		return ext
	default:
		return ".png"
	}
}

func ReadImageConfig(path string) (image.Config, string, error) {
	file, err := os.Open(path)
	if err != nil {
		return image.Config{}, "", err
	}
	defer file.Close()
	return image.DecodeConfig(file)
}

// MaxImportedFileBytes caps non-image attachment imports at the Cloud Blob single-file limit (10 MiB).
const MaxImportedFileBytes = 10 * 1024 * 1024

// ImportAttachmentFile copies a regular file (up to MaxImportedFileBytes) into the editor attachment directory.
func ImportAttachmentFile(directory, src string) (File, error) {
	src = strings.TrimSpace(src)
	if src == "" {
		return File{}, fmt.Errorf("file path is required")
	}
	info, err := os.Stat(src)
	if err != nil {
		return File{}, fmt.Errorf("stat attachment: %w", err)
	}
	if !info.Mode().IsRegular() {
		return File{}, fmt.Errorf("attachment path is not a regular file")
	}
	if info.Size() > MaxImportedFileBytes {
		return File{}, fmt.Errorf("attachment exceeds %d bytes", MaxImportedFileBytes)
	}
	source, err := os.Open(src)
	if err != nil {
		return File{}, fmt.Errorf("open attachment: %w", err)
	}
	defer source.Close()

	if err := os.MkdirAll(directory, 0700); err != nil {
		return File{}, err
	}
	id := uuid.NewString() + noteFileExtension(src)
	destPath := filepath.Join(directory, id)
	dest, err := os.Create(destPath)
	if err != nil {
		return File{}, fmt.Errorf("create attachment: %w", err)
	}
	written, err := io.Copy(dest, io.LimitReader(source, MaxImportedFileBytes+1))
	if err != nil {
		dest.Close()
		_ = os.Remove(destPath)
		return File{}, fmt.Errorf("copy attachment: %w", err)
	}
	if written > MaxImportedFileBytes {
		dest.Close()
		_ = os.Remove(destPath)
		return File{}, fmt.Errorf("attachment exceeds %d bytes", MaxImportedFileBytes)
	}
	if err := dest.Close(); err != nil {
		_ = os.Remove(destPath)
		return File{}, err
	}
	return File{
		ID:       id,
		FileName: filepath.Base(src),
		Size:     written,
	}, nil
}

func noteFileExtension(path string) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	if ext == "" || len(ext) > 12 {
		return ""
	}
	for i := 0; i < len(ext); i++ {
		c := ext[i]
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')) {
			return ""
		}
	}
	return "." + ext
}
