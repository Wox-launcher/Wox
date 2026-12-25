package websiteicon

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strings"
	"wox/common"
	"wox/util"
	"wox/util/ico"

	"github.com/disintegration/imaging"
	_ "golang.org/x/image/webp"
)

const (
	imageSniffLen       = 512
	maxDirectImageBytes = 8 << 20
)

// ErrNotAnImage is returned when the URL resolved to a non-image payload such as HTML.
var ErrNotAnImage = errors.New("url is not a direct image")

// FetchDirectImage downloads a URL only when the response itself is an image.
func FetchDirectImage(ctx context.Context, imageURL string) (common.WoxImage, error) {
	data, err := fetchImageBytes(ctx, imageURL)
	if err != nil {
		return common.WoxImage{}, err
	}

	decoded, err := decodeImageBytes(data)
	if err != nil {
		return common.WoxImage{}, err
	}
	return decoded.embedded()
}

func fetchImageBytes(ctx context.Context, imageURL string) ([]byte, error) {
	resp, err := util.HttpOpenWithHeaders(ctx, imageURL, imageRequestHeaders(imageURL))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	limited := io.LimitReader(resp.Body, maxDirectImageBytes+1)
	peek := make([]byte, imageSniffLen)
	n, readErr := io.ReadFull(limited, peek)
	if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
		return nil, readErr
	}
	peek = peek[:n]
	if !isImagePayload(resp.Header.Get("Content-Type"), peek) {
		return nil, ErrNotAnImage
	}
	if resp.ContentLength > maxDirectImageBytes {
		return nil, fmt.Errorf("image exceeds %d bytes", maxDirectImageBytes)
	}

	rest, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	data := append(peek, rest...)
	if len(data) > maxDirectImageBytes {
		return nil, fmt.Errorf("image exceeds %d bytes", maxDirectImageBytes)
	}
	return data, nil
}

// IsDirectImageURL reports whether the path looks like a pasted image address.
func IsDirectImageURL(rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	switch strings.ToLower(path.Ext(parsed.Path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".ico", ".bmp", ".avif", ".jfif", ".tif", ".tiff":
		return true
	default:
		return false
	}
}

// imageRequestHeaders mimic a browser image request so signed CDNs such as GitHub accept the GET.
func imageRequestHeaders(rawURL string) map[string]string {
	headers := map[string]string{
		"Accept": "image/avif,image/webp,image/apng,image/svg+xml,image/*,*/*;q=0.8",
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" {
		return headers
	}
	host := strings.ToLower(parsed.Hostname())
	if strings.HasSuffix(host, "githubusercontent.com") || strings.HasSuffix(host, "github.com") {
		headers["Referer"] = "https://github.com/"
		return headers
	}
	headers["Referer"] = parsed.Scheme + "://" + parsed.Host + "/"
	return headers
}

// isImagePayload accepts image Content-Type, sniffed raster bytes, ICO, or SVG markup.
func isImagePayload(contentType string, peek []byte) bool {
	if common.IsSVGBytes(peek) || ico.IsICO(peek) {
		return true
	}
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err == nil && strings.HasPrefix(mediaType, "image/") {
		return true
	}
	return strings.HasPrefix(http.DetectContentType(peek), "image/")
}

// siteImage retains the authored SVG for both the disk cache and embedded settings.
type siteImage struct {
	svg    string
	raster image.Image
}

func (img siteImage) embedded() (common.WoxImage, error) {
	if img.svg != "" {
		return common.NewWoxImageSvg(img.svg), nil
	}
	return common.NewWoxImage(img.raster)
}

// Validate vector candidates before accepting them so malformed icons still fall through.
func decodeImageBytes(data []byte) (siteImage, error) {
	if common.IsSVGBytes(data) {
		source := string(data)
		if _, err := common.ParseSVG(source, false); err != nil {
			return siteImage{}, err
		}
		return siteImage{svg: source}, nil
	}
	var raster image.Image
	var err error
	if ico.IsICO(data) {
		raster, err = ico.DecodeBytes(data)
	} else {
		raster, err = imaging.Decode(bytes.NewReader(data))
	}
	if err != nil {
		return siteImage{}, err
	}
	if raster == nil || raster.Bounds().Empty() {
		return siteImage{}, ErrNotAnImage
	}
	return siteImage{raster: raster}, nil
}
