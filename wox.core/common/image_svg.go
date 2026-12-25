package common

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"io"
	"math"
	"mime"
	"os"
	"path/filepath"
	"strings"

	woxsvg "wox/util/svg"
)

// IsSVGDataURI avoids scanning raster payloads. For untyped data URIs, decode only the header.
func IsSVGDataURI(data string) bool {
	header, _, found := strings.Cut(data[:min(len(data), 128)], ",")
	mediaType, _, _ := strings.Cut(header, ";")
	switch strings.ToLower(mediaType) {
	case "data:image/svg+xml", "data:image/svg":
		return true
	case "data:", "data:application/octet-stream":
		if found {
			payload := data[len(header)+1:]
			probe, err := base64.StdEncoding.DecodeString(payload[:min(len(payload), 1368)])
			return err == nil && IsSVGBytes(probe)
		}
	}
	return false
}

// isSvgContentType reports official SVG MIME types, including charset suffixes.
func isSvgContentType(contentType string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		mediaType = strings.TrimSpace(strings.Split(contentType, ";")[0])
	}
	switch strings.ToLower(mediaType) {
	case "image/svg+xml", "image/svg":
		return true
	default:
		return false
	}
}

// IsSVGBytes sniffs an SVG document from the payload so gist user-attachment
// URLs without a .svg suffix still render after download.
func IsSVGBytes(data []byte) bool {
	data = data[:min(len(data), 1024)]
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return false
	}

	lower := bytes.ToLower(trimmed)
	if bytes.HasPrefix(lower, []byte("<svg")) || bytes.HasPrefix(lower, []byte("<!doctype svg")) {
		return true
	}
	if !bytes.HasPrefix(lower, []byte("<?xml")) && !bytes.HasPrefix(lower, []byte("<!--")) {
		return false
	}

	return bytes.Contains(lower, []byte("<svg")) && !bytes.Contains(lower, []byte("<html"))
}

// fileLooksLikeSvg peeks the file header so extensionless cached SVGs still render.
func fileLooksLikeSvg(filePath string) bool {
	file, err := os.Open(filePath)
	if err != nil {
		return false
	}
	defer file.Close()

	header := make([]byte, 1024)
	n, err := io.ReadFull(file, header)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return false
	}
	return IsSVGBytes(header[:n])
}

// MayBeSVGPath keeps filesystem reads out of UI cache-key construction.
func MayBeSVGPath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".ico", ".bmp":
		return false
	default:
		return true
	}
}

// IsSVG recognizes local vector sources. Only ambiguous file names require a header probe.
func (w WoxImage) IsSVG() bool {
	switch w.ImageType {
	case WoxImageTypeSvg:
		return true
	case WoxImageTypeBase64:
		return IsSVGDataURI(w.ImageData)
	case WoxImageTypeAbsolutePath:
		return strings.EqualFold(filepath.Ext(w.ImageData), ".svg") || MayBeSVGPath(w.ImageData) && fileLooksLikeSvg(w.ImageData)
	}
	return false
}

// SVGSource reads a local SVG without resolving its theme or committing to a pixel size.
func (w WoxImage) SVGSource() (string, error) {
	switch w.ImageType {
	case WoxImageTypeSvg:
		return w.ImageData, nil
	case WoxImageTypeBase64:
		data, err := w.base64ImageBytes()
		return string(data), err
	case WoxImageTypeAbsolutePath:
		data, err := os.ReadFile(w.ImageData)
		return string(data), err
	}
	return "", fmt.Errorf("unsupported SVG source: %s", w.ImageType)
}

// ResolveSVGThemeColor changes only the Wox paint variable, preserving currentColor and brand colors.
func ResolveSVGThemeColor(data string, dark bool, override string) string {
	if override == "" {
		override = "#000000"
		if dark {
			override = "#ffffff"
		}
	}
	return strings.ReplaceAll(data, "var(--wox-theme-icon-color)", override)
}

// ParseSVG resolves the explicit theme paint at the point of use.
func ParseSVG(data string, dark bool) (*woxsvg.Icon, error) {
	return woxsvg.Parse(strings.NewReader(ResolveSVGThemeColor(data, dark, "")))
}

// renderSvgImage is the bitmap boundary for exports and compositing.
func renderSvgImage(data string, options WoxImageRenderOptions) (image.Image, error) {
	icon, err := ParseSVG(data, options.Dark)
	if err != nil {
		return nil, err
	}
	width, height := options.PixelWidth, options.PixelHeight
	if width == 0 || height == 0 {
		w, h := icon.IntrinsicSize()
		// Bound dimensions supplied by untrusted documents when there is no destination.
		switch {
		case width == 0 && height == 0:
			scale := min(1.0, 4096/max(w, h))
			width, height = max(1, int(math.Round(w*scale))), max(1, int(math.Round(h*scale)))
		case width == 0:
			width = max(1, int(math.Round(float64(height)*(w/h))))
		case height == 0:
			height = max(1, int(math.Round(float64(width)*(h/w))))
		}
	}
	// An extreme aspect ratio must not turn a one-axis request into an unbounded allocation.
	if width <= 0 || height <= 0 || width > 16384 || height > 16384 || width*height > 16*1024*1024 {
		return nil, fmt.Errorf("invalid SVG bitmap dimensions %dx%d", width, height)
	}
	img, err := icon.Render(width, height)
	if err != nil {
		return nil, err
	}
	return img, nil
}
