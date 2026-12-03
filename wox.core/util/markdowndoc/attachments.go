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
