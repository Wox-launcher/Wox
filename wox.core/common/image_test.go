package common

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"wox/util"

	"github.com/disintegration/imaging"
	"github.com/google/uuid"
)

func TestConvertIconWithSizeMaybeLazyDefersLargeRasterIcon(t *testing.T) {
	initConvertIconTestLocation(t)
	sourcePath := writeTestImage(t, 640, 640)

	converted := ConvertIconWithSizeMaybeLazy(context.Background(), NewWoxImageAbsolutePath(sourcePath), "", ResultListIconSize)

	if converted.ImageType != WoxImageTypeLazyLoad {
		t.Fatalf("expected lazyloadimage, got %+v", converted)
	}
	payload, err := ParseWoxLazyLoadImagePayload(converted)
	if err != nil {
		t.Fatalf("parse lazy payload: %v", err)
	}
	if payload.Source == nil || payload.Source.ImageType != WoxImageTypeAbsolutePath || payload.Source.ImageData != sourcePath {
		t.Fatalf("unexpected lazy source: %+v", payload.Source)
	}
	if payload.Token != "" {
		t.Fatalf("common lazy marker should not allocate token, got %q", payload.Token)
	}
}

func TestWoxImageIsGifDetectsPathAndBase64(t *testing.T) {
	tests := []struct {
		name  string
		image WoxImage
		want  bool
	}{
		{name: "absolute gif", image: NewWoxImageAbsolutePath(`C:\icons\loading.gif`), want: true},
		{name: "url with query", image: NewWoxImageUrl("https://example.com/icon.gif?size=32"), want: true},
		{name: "base64 gif", image: NewWoxImageBase64("data:image/gif;base64,R0lGODlh"), want: true},
		{name: "png path", image: NewWoxImageAbsolutePath(`C:\icons\app.png`), want: false},
		{name: "empty", image: WoxImage{}, want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.image.IsGif(); got != test.want {
				t.Fatalf("IsGif() = %t, want %t", got, test.want)
			}
		})
	}
}

func TestResolveAnimatedGIFPathAbsoluteFile(t *testing.T) {
	sourcePath := writeTestGIF(t)
	image := NewWoxImageAbsolutePath(sourcePath)

	path, cleanup, err := image.ResolveAnimatedGIFPath(context.Background())
	if err != nil {
		t.Fatalf("ResolveAnimatedGIFPath() error = %v", err)
	}
	defer cleanup()
	if path != sourcePath {
		t.Fatalf("expected %q, got %q", sourcePath, path)
	}
}

func TestConvertIconPreservesGifAbsolutePath(t *testing.T) {
	initConvertIconTestLocation(t)
	sourcePath := writeTestGIF(t)

	converted := ConvertIconWithSize(context.Background(), NewWoxImageAbsolutePath(sourcePath), "", ResultListIconSize)

	if converted.ImageType != WoxImageTypeAbsolutePath || converted.ImageData != sourcePath {
		t.Fatalf("expected original GIF path, got %+v", converted)
	}
}

func TestParseWoxImageRejectsRemovedLottieType(t *testing.T) {
	if _, err := ParseWoxImage("lottie:{}"); err == nil {
		t.Fatal("expected removed lottie image type to be rejected")
	}
}

func TestConvertIconWithSizeMaybeLazyKeepsSmallRasterSynchronous(t *testing.T) {
	initConvertIconTestLocation(t)
	sourcePath := writeTestImage(t, 64, 64)

	converted := ConvertIconWithSizeMaybeLazy(context.Background(), NewWoxImageAbsolutePath(sourcePath), "", ResultListIconSize)

	if converted.ImageType != WoxImageTypeAbsolutePath || converted.ImageData == "" {
		t.Fatalf("expected converted absolute icon, got %+v", converted)
	}
}

func TestConvertIconWithSizeMaybeLazyUsesWarmResizeCacheForLargeRaster(t *testing.T) {
	initConvertIconTestLocation(t)
	sourcePath := writeTestImage(t, 640, 640)
	woxImage := NewWoxImageAbsolutePath(sourcePath)
	warmConverted := ConvertIconWithSize(context.Background(), woxImage, "", ResultListIconSize)
	if warmConverted.ImageType != WoxImageTypeAbsolutePath || warmConverted.ImageData == "" {
		t.Fatalf("failed to warm resize cache: %+v", warmConverted)
	}

	converted := ConvertIconWithSizeMaybeLazy(context.Background(), woxImage, "", ResultListIconSize)

	if converted.ImageType == WoxImageTypeLazyLoad {
		t.Fatal("expected warm resize cache to bypass lazy loading")
	}
	if converted.ImageData != warmConverted.ImageData {
		t.Fatalf("expected warm resize cache path %q, got %q", warmConverted.ImageData, converted.ImageData)
	}
}

func TestConvertIconWithSizeMaterializesRemoteGIF(t *testing.T) {
	initConvertIconTestLocation(t)
	requestCount := 0
	gifBytes := encodedTestGIF(t)
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		requestCount++
		response.Header().Set("Content-Type", "image/gif")
		if _, err := response.Write(gifBytes); err != nil {
			t.Errorf("write remote gif: %v", err)
		}
	}))
	defer server.Close()

	converted := ConvertIconWithSize(context.Background(), NewWoxImageUrl(server.URL+"/doge.gif"), "", ResultListIconSize)

	if requestCount != 1 {
		t.Fatalf("remote GIF conversion made %d requests, want 1", requestCount)
	}
	if converted.ImageType != WoxImageTypeAbsolutePath || !converted.IsAnimatedGif() {
		t.Fatalf("expected cached GIF file, got %+v", converted)
	}
	if _, err := os.Stat(converted.ImageData); err != nil {
		t.Fatalf("cached GIF file missing: %v", err)
	}
}

func TestConvertIconWithSizeMaybeLazyDefersRemoteGIFWithoutRequest(t *testing.T) {
	initConvertIconTestLocation(t)
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		requestCount++
	}))
	defer server.Close()

	converted := ConvertIconWithSizeMaybeLazy(context.Background(), NewWoxImageUrl(server.URL+"/doge.gif"), "", ResultListIconSize)

	if requestCount != 0 {
		t.Fatalf("remote GIF polish made %d synchronous requests", requestCount)
	}
	if converted.ImageType != WoxImageTypeLazyLoad {
		t.Fatalf("expected remote GIF lazy marker, got %+v", converted)
	}
}

func TestConvertIconWithSizeMaybeLazyDefersRemoteURLWithoutRequest(t *testing.T) {
	initConvertIconTestLocation(t)
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		requestCount++
	}))
	defer server.Close()

	converted := ConvertIconWithSizeMaybeLazy(context.Background(), NewWoxImageUrl(server.URL+"/icon.png"), "", ResultListIconSize)

	if requestCount != 0 {
		t.Fatalf("remote URL conversion made %d synchronous requests", requestCount)
	}
	if converted.ImageType != WoxImageTypeLazyLoad {
		t.Fatalf("expected remote URL lazy marker, got %+v", converted)
	}
	payload, err := ParseWoxLazyLoadImagePayload(converted)
	if err != nil {
		t.Fatalf("parse lazy payload: %v", err)
	}
	if payload.Source == nil || payload.Source.ImageType != WoxImageTypeUrl || payload.Source.ImageData != server.URL+"/icon.png" {
		t.Fatalf("unexpected lazy URL source: %+v", payload.Source)
	}
}

func TestConvertIconWithSizeMaybeLazyUsesWarmResizeCacheForRemoteURL(t *testing.T) {
	initConvertIconTestLocation(t)
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		requestCount++
		response.Header().Set("Content-Type", "image/png")
		if err := png.Encode(response, image.NewRGBA(image.Rect(0, 0, 64, 64))); err != nil {
			t.Errorf("encode remote image: %v", err)
		}
	}))
	defer server.Close()
	source := NewWoxImageUrl(server.URL + "/icon.png")

	warmConverted := ConvertIconWithSize(context.Background(), source, "", ResultListIconSize)
	if warmConverted.ImageType != WoxImageTypeAbsolutePath {
		t.Fatalf("failed to warm remote resize cache: %+v", warmConverted)
	}
	converted := ConvertIconWithSizeMaybeLazy(context.Background(), source, "", ResultListIconSize)

	if converted.ImageType == WoxImageTypeLazyLoad {
		t.Fatal("warm remote resize cache should bypass lazy loading")
	}
	if converted.ImageData != warmConverted.ImageData {
		t.Fatalf("expected warm resize cache path %q, got %q", warmConverted.ImageData, converted.ImageData)
	}
	if requestCount != 1 {
		t.Fatalf("warm remote URL made %d requests, want 1", requestCount)
	}
}

func TestWoxImage_ToImage(t *testing.T) {
	errIcon := NewWoxImageBase64(`data:image/png;base64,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`)
	overlayIcon := NewWoxImageEmoji("🚫")
	icon := errIcon.OverlayFullPercentage(overlayIcon, 1)

	img, err := icon.ToImage()
	if err != nil {
		t.Errorf("Expected nil, got %v", err)
		return
	}

	util.GetLocation().Init()
	path := fmt.Sprintf("%s/%s.png", util.GetLocation().GetImageCacheDirectory(), uuid.NewString())
	imaging.Save(img, path)
	t.Log(path)
}

func TestWoxImage_Emoji(t *testing.T) {
	util.GetLocation().Init()
	emojiImg := NewWoxImageEmoji("😀")
	img, err := emojiImg.ToImage()
	if err != nil {
		t.Errorf("Expected nil, got %v", err)
		return
	}

	path := fmt.Sprintf("%s/%s.png", util.GetLocation().GetImageCacheDirectory(), uuid.NewString())
	imaging.Save(img, path)
	t.Log(path)
}

func TestWoxImageEmojiCodePointCandidates(t *testing.T) {
	tests := []struct {
		name  string
		emoji string
		want  []string
	}{
		{name: "variation selector fallback", emoji: "⚙️", want: []string{"2699-fe0f", "2699"}},
		{name: "single code point", emoji: "😀", want: []string{"1f600"}},
		{name: "ZWJ sequence", emoji: "👨‍👩‍👧‍👦", want: []string{"1f468-200d-1f469-200d-1f467-200d-1f466"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			icon := NewWoxImageEmoji(tt.emoji)
			got, err := icon.emojiImageCodePointCandidates(tt.emoji)
			if err != nil {
				t.Fatalf("emojiImageCodePointCandidates(%q): %v", tt.emoji, err)
			}
			if fmt.Sprint(got) != fmt.Sprint(tt.want) {
				t.Fatalf("emojiImageCodePointCandidates(%q) = %v, want %v", tt.emoji, got, tt.want)
			}
		})
	}
}

func TestWoxImage_ToImage_Base64JPEG(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 2, 2))
	src.Set(0, 0, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	src.Set(1, 0, color.RGBA{R: 0, G: 255, B: 0, A: 255})
	src.Set(0, 1, color.RGBA{R: 0, G: 0, B: 255, A: 255})
	src.Set(1, 1, color.RGBA{R: 255, G: 255, B: 0, A: 255})

	buf := bytes.NewBuffer(nil)
	if err := jpeg.Encode(buf, src, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("failed to encode jpeg: %v", err)
	}

	base64Jpeg := fmt.Sprintf("data:image/jpeg;base64,%s", base64.StdEncoding.EncodeToString(buf.Bytes()))
	woxImage := NewWoxImageBase64(base64Jpeg)
	img, err := woxImage.ToImage()
	if err != nil {
		t.Fatalf("expected jpeg base64 can be decoded, got err: %v", err)
	}

	if img.Bounds().Dx() != 2 || img.Bounds().Dy() != 2 {
		t.Fatalf("unexpected image size: %dx%d", img.Bounds().Dx(), img.Bounds().Dy())
	}
}

func TestIsSvgContentType(t *testing.T) {
	tests := []struct {
		contentType string
		want        bool
	}{
		{contentType: "image/svg+xml", want: true},
		{contentType: "image/svg+xml; charset=utf-8", want: true},
		{contentType: "IMAGE/SVG", want: true},
		{contentType: "image/png", want: false},
		{contentType: "text/html", want: false},
		{contentType: "", want: false},
	}
	for _, test := range tests {
		if got := isSvgContentType(test.contentType); got != test.want {
			t.Fatalf("isSvgContentType(%q) = %t, want %t", test.contentType, got, test.want)
		}
	}
}

func TestIsSvgBytes(t *testing.T) {
	tests := []struct {
		name string
		data string
		want bool
	}{
		{name: "svg tag", data: `<svg xmlns="http://www.w3.org/2000/svg"></svg>`, want: true},
		{name: "xml prolog", data: "<?xml version=\"1.0\"?>\n<svg xmlns=\"http://www.w3.org/2000/svg\"></svg>", want: true},
		{name: "doctype svg", data: "<!DOCTYPE svg PUBLIC \"-//W3C//DTD SVG 1.1//EN\" \"http://www.w3.org/Graphics/SVG/1.1/DTD/svg11.dtd\"><svg></svg>", want: true},
		{name: "bom prefix", data: "\ufeff<svg xmlns=\"http://www.w3.org/2000/svg\"></svg>", want: true},
		{name: "png bytes", data: "\x89PNG\r\n\x1a\n", want: false},
		{name: "html page", data: "<!DOCTYPE html><html><body>not svg</body></html>", want: false},
		{name: "empty", data: "", want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := IsSVGBytes([]byte(test.data)); got != test.want {
				t.Fatalf("IsSVGBytes() = %t, want %t", got, test.want)
			}
		})
	}
}

func TestWoxImage_URLSvgWithoutExtensionByContentType(t *testing.T) {
	initConvertIconTestLocation(t)
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16"><rect width="16" height="16" fill="#f59e0b"/></svg>`
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		response.Header().Set("Content-Type", "image/svg+xml")
		if _, err := response.Write([]byte(svg)); err != nil {
			t.Errorf("write remote svg: %v", err)
		}
	}))
	defer server.Close()

	image := NewWoxImageUrl(server.URL + "/user-attachments/assets/343c6c2d-78b5-4f36-8ca9-61f9cd0f6cd2")
	img, err := image.ToImage()
	if err != nil {
		t.Fatalf("expected extensionless SVG URL to decode, got %v", err)
	}
	if img.Bounds().Dx() != 16 || img.Bounds().Dy() != 16 {
		t.Fatalf("unexpected rendered svg size: %dx%d", img.Bounds().Dx(), img.Bounds().Dy())
	}

	cachePath, err := image.urlImageCachePath(context.Background(), image.ImageData)
	if err != nil {
		t.Fatalf("url cache path: %v", err)
	}
	svgCache := replaceImageCacheExt(cachePath, ".svg")
	if _, err := os.Stat(svgCache); err != nil {
		t.Fatalf("expected sniffed SVG to be cached as .svg, stat %q: %v", svgCache, err)
	}
}

func TestWoxImage_URLSvgWithoutExtensionByFileHeader(t *testing.T) {
	initConvertIconTestLocation(t)
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16"><rect width="16" height="16" fill="#f59e0b"/></svg>`
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		response.Header().Set("Content-Type", "application/octet-stream")
		if _, err := response.Write([]byte(svg)); err != nil {
			t.Errorf("write remote svg: %v", err)
		}
	}))
	defer server.Close()

	image := NewWoxImageUrl(server.URL + "/user-attachments/assets/droppy-icon")
	if _, err := image.ToImage(); err != nil {
		t.Fatalf("expected SVG file header to decode without Content-Type, got %v", err)
	}
}

func TestWoxImage_CachedImgSvgWithoutRefetch(t *testing.T) {
	initConvertIconTestLocation(t)
	rawURL := "https://gist.github.com/user-attachments/assets/already-cached"
	image := NewWoxImageUrl(rawURL)
	cachePath, err := image.urlImageCachePath(context.Background(), rawURL)
	if err != nil {
		t.Fatalf("url cache path: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(cachePath), 0755); err != nil {
		t.Fatalf("mkdir cache: %v", err)
	}
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16"><rect width="16" height="16" fill="#f59e0b"/></svg>`
	if err := os.WriteFile(cachePath, []byte(svg), 0644); err != nil {
		t.Fatalf("write cached svg: %v", err)
	}

	img, err := image.ToImageWithoutRemoteFetch()
	if err != nil {
		t.Fatalf("expected cached .img SVG to decode, got %v", err)
	}
	if img.Bounds().Dx() != 16 || img.Bounds().Dy() != 16 {
		t.Fatalf("unexpected rendered svg size: %dx%d", img.Bounds().Dx(), img.Bounds().Dy())
	}
}

func TestConvertIconWithSize_RemoteSvgWithoutExtension(t *testing.T) {
	initConvertIconTestLocation(t)
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16"><rect width="16" height="16" fill="#f59e0b"/></svg>`
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		response.Header().Set("Content-Type", "image/svg+xml")
		if _, err := response.Write([]byte(svg)); err != nil {
			t.Errorf("write remote svg: %v", err)
		}
	}))
	defer server.Close()

	converted := ConvertIconWithSize(context.Background(), NewWoxImageUrl(server.URL+"/assets/droppy"), "", ResultListIconSize)
	img, err := converted.ToImage()
	if err != nil {
		t.Fatalf("expected ConvertIcon to produce a usable SVG icon, got %+v err=%v", converted, err)
	}
	if img.Bounds().Empty() {
		t.Fatal("converted SVG icon is empty")
	}
}

func TestWoxImage_URLPngWithoutExtensionStillDecodes(t *testing.T) {
	initConvertIconTestLocation(t)
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		response.Header().Set("Content-Type", "image/png")
		if err := png.Encode(response, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
			t.Errorf("encode remote png: %v", err)
		}
	}))
	defer server.Close()

	image := NewWoxImageUrl(server.URL + "/user-attachments/assets/plain-png")
	img, err := image.ToImage()
	if err != nil {
		t.Fatalf("expected extensionless PNG URL to keep working, got %v", err)
	}
	if img.Bounds().Dx() != 8 || img.Bounds().Dy() != 8 {
		t.Fatalf("unexpected png size: %dx%d", img.Bounds().Dx(), img.Bounds().Dy())
	}
}

func TestWoxImage_AbsolutePathSvg(t *testing.T) {
	svgPath := fmt.Sprintf("%s/icon.svg", t.TempDir())
	svgContent := `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16"><rect width="16" height="16" fill="#ff0000"/></svg>`

	if err := os.WriteFile(svgPath, []byte(svgContent), 0644); err != nil {
		t.Fatalf("failed to write svg file: %v", err)
	}

	woxImage := NewWoxImageAbsolutePath(svgPath)

	img, err := woxImage.ToImage()
	if err != nil {
		t.Fatalf("expected svg absolute path can be decoded, got err: %v", err)
	}

	if img.Bounds().Dx() != 16 || img.Bounds().Dy() != 16 {
		t.Fatalf("unexpected rendered svg size: %dx%d", img.Bounds().Dx(), img.Bounds().Dy())
	}

	pngImg, err := woxImage.ToPng()
	if err != nil {
		t.Fatalf("expected svg absolute path can be converted to png, got err: %v", err)
	}

	if pngImg.Bounds().Dx() != 16 || pngImg.Bounds().Dy() != 16 {
		t.Fatalf("unexpected png svg size: %dx%d", pngImg.Bounds().Dx(), pngImg.Bounds().Dy())
	}
}

// Compare with the legacy PNG round trip, including a low byte of alpha that
// affects the crop even though conversion to an 8-bit icon rounds it down.
func TestIconResizeFromDecodedCrop(t *testing.T) {
	initConvertIconTestLocation(t)
	ctx := t.Context()
	for _, bits := range []int{8, 16} {
		t.Run(fmt.Sprint(bits), func(t *testing.T) {
			src := image.NewNRGBA64(image.Rect(0, 0, 89, 70))
			for y := 4; y < 57; y++ {
				for x := 7; x < 80; x++ {
					src.SetNRGBA64(x, y, color.NRGBA64{R: uint16(x * 719), G: uint16(y * 1033), B: 0xf7aa, A: uint16(1024 + x*y*12)})
				}
			}
			src.SetNRGBA64(3, 7, color.NRGBA64{A: 1})
			var input image.Image = src
			left := 3
			if bits == 8 {
				input = imaging.Clone(src)
				left = 7
			}
			file := filepath.Join(t.TempDir(), "icon.png")
			if err := savePngFast(input, file); err != nil {
				t.Fatal(err)
			}
			source := NewWoxImageAbsolutePath(file)
			icon := ConvertIconWithSize(ctx, source, "", 32)
			if icon.ImageData != resizeImageCachePath(ctx, source, 32) {
				t.Fatalf("unexpected resized icon: %+v", icon)
			}
			got, err := imaging.Open(icon.ImageData)
			if err != nil {
				t.Fatal(err)
			}
			cropPath := cropPngTransparentPaddingCachePath(ctx, source)
			if _, err := os.Stat(cropPath); !os.IsNotExist(err) {
				t.Fatalf("unexpected intermediate crop: %v", err)
			}
			if err := savePngFast(imaging.Crop(input, image.Rect(left, 4, 80, 57)), cropPath); err != nil {
				t.Fatal(err)
			}
			crop, err := imaging.Open(cropPath)
			if err != nil {
				t.Fatal(err)
			}
			want := imaging.Resize(crop, 32, 0, imaging.Lanczos)
			if got.Bounds() != want.Bounds() || !bytes.Equal(imaging.Clone(got).Pix, want.Pix) {
				t.Fatal("in-memory resize differs from the intermediate PNG")
			}
			if err := os.Remove(file); err != nil {
				t.Fatal(err)
			}
			ClearConvertIconPathExistenceCache()
			if reuse := ConvertIconWithSize(ctx, source, "", 32); reuse != icon {
				t.Fatal("direct cache miss after clearing in-memory cache")
			}
			legacy := ConvertIconWithSize(ctx, source, "", 48)
			if legacy.ImageData != resizeImageCachePath(ctx, NewWoxImageAbsolutePath(cropPath), 48) {
				t.Fatal("legacy crop was not reused for another size")
			}
		})
	}
}

func initConvertIconTestLocation(t *testing.T) {
	t.Helper()

	dataDir := t.TempDir()
	t.Setenv(util.TestWoxDataDirEnv, dataDir)
	t.Setenv(util.TestUserDataDirEnv, filepath.Join(dataDir, "user"))
	if err := util.GetLocation().Init(); err != nil {
		t.Fatalf("init test location: %v", err)
	}
	ClearConvertIconPathExistenceCache()
}

func writeTestImage(t *testing.T, width int, height int) string {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x % 255), G: uint8(y % 255), B: 128, A: 255})
		}
	}

	filePath := filepath.Join(t.TempDir(), fmt.Sprintf("image-%dx%d.png", width, height))
	if err := imaging.Save(img, filePath); err != nil {
		t.Fatalf("write test image: %v", err)
	}
	return filePath
}

func writeTestGIF(t *testing.T) string {
	t.Helper()

	frame := image.NewPaletted(image.Rect(0, 0, 8, 8), color.Palette{color.RGBA{R: 255, A: 255}})
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			frame.SetColorIndex(x, y, 0)
		}
	}
	filePath := filepath.Join(t.TempDir(), "icon.gif")
	file, err := os.Create(filePath)
	if err != nil {
		t.Fatalf("create gif: %v", err)
	}
	defer file.Close()
	if err := gif.EncodeAll(file, &gif.GIF{
		Image:     []*image.Paletted{frame, frame},
		Delay:     []int{10, 10},
		LoopCount: 0,
		Config:    image.Config{ColorModel: frame.Palette, Width: 8, Height: 8},
	}); err != nil {
		t.Fatalf("encode gif: %v", err)
	}
	return filePath
}

func encodedTestGIF(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(writeTestGIF(t))
	if err != nil {
		t.Fatalf("read test gif: %v", err)
	}
	return data
}

func buildTestICO(t *testing.T, width, height int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatalf("encode png for ico: %v", err)
	}
	payload := pngBuf.Bytes()
	out := make([]byte, 6+16)
	binary.LittleEndian.PutUint16(out[0:2], 0)
	binary.LittleEndian.PutUint16(out[2:4], 1)
	binary.LittleEndian.PutUint16(out[4:6], 1)
	if width < 256 {
		out[6] = byte(width)
	}
	if height < 256 {
		out[7] = byte(height)
	}
	binary.LittleEndian.PutUint16(out[10:12], 1)
	binary.LittleEndian.PutUint16(out[12:14], 32)
	binary.LittleEndian.PutUint32(out[14:18], uint32(len(payload)))
	binary.LittleEndian.PutUint32(out[18:22], uint32(len(out)))
	return append(out, payload...)
}

func TestConvertPluginIconRemoteICO(t *testing.T) {
	initConvertIconTestLocation(t)
	ctx := context.Background()
	wantColor := color.NRGBA{R: 30, G: 144, B: 255, A: 255}
	icoBytes := buildTestICO(t, 48, 48, color.RGBA{R: wantColor.R, G: wantColor.G, B: wantColor.B, A: wantColor.A})

	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		requestCount++
		response.Header().Set("Content-Type", "image/x-icon")
		if _, err := response.Write(icoBytes); err != nil {
			t.Errorf("write remote ico: %v", err)
		}
	}))
	defer server.Close()

	source := NewWoxImageUrl(server.URL + "/favicon.ico")
	lazy, err := ConvertPluginIcon(ctx, source, "ico-plugin", "", IconConversion{Size: ResultListIconSize, AllowLazy: true})
	if err != nil || lazy.ImageType != WoxImageTypeLazyLoad {
		t.Fatalf("cold remote ico conversion = (%+v, %v), want lazyloadimage", lazy, err)
	}
	if requestCount != 0 {
		t.Fatalf("lazy remote ico made %d requests, want 0", requestCount)
	}

	payload, err := ParseWoxLazyLoadImagePayload(lazy)
	if err != nil {
		t.Fatalf("parse lazy payload: %v", err)
	}
	resolved, err := ConvertPluginIcon(ctx, source, "ico-plugin", "", IconConversion{Size: payload.TargetSize, CacheScope: payload.CacheScope})
	if err != nil {
		t.Fatalf("hydrate remote ico error = %v", err)
	}
	if resolved.ImageType != WoxImageTypeAbsolutePath || filepath.Ext(resolved.ImageData) != ".png" {
		t.Fatalf("hydrated remote ico = %+v, want cached png path", resolved)
	}
	if requestCount != 1 {
		t.Fatalf("hydrate remote ico made %d requests, want 1", requestCount)
	}

	decodedFile, err := os.Open(resolved.ImageData)
	if err != nil {
		t.Fatalf("open cached png: %v", err)
	}
	defer decodedFile.Close()
	decoded, _, err := image.Decode(decodedFile)
	if err != nil {
		t.Fatalf("decode cached png: %v", err)
	}
	if decoded.Bounds().Dx() != 48 || decoded.Bounds().Dy() != 48 {
		t.Fatalf("cached png bounds = %v, want 48x48", decoded.Bounds())
	}
	got := color.NRGBAModel.Convert(decoded.At(0, 0)).(color.NRGBA)
	if got != wantColor {
		t.Fatalf("pixel = %+v, want %+v", got, wantColor)
	}

	warm, err := ConvertPluginIcon(ctx, source, "ico-plugin", "", IconConversion{Size: payload.TargetSize, CacheScope: payload.CacheScope})
	if err != nil || warm != resolved {
		t.Fatalf("warm remote ico = (%+v, %v), want %+v", warm, err, resolved)
	}
	if requestCount != 1 {
		t.Fatalf("warm remote ico made %d requests, want 1", requestCount)
	}
}

func TestWoxImageToImageSupportsICOSources(t *testing.T) {
	initConvertIconTestLocation(t)
	ctx := context.Background()
	wantColor := color.NRGBA{R: 220, G: 80, B: 40, A: 255}
	icoBytes := buildTestICO(t, 32, 32, color.RGBA{R: wantColor.R, G: wantColor.G, B: wantColor.B, A: wantColor.A})

	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		response.Header().Set("Content-Type", "application/octet-stream")
		if _, err := response.Write(icoBytes); err != nil {
			t.Errorf("write extensionless ico: %v", err)
		}
	}))
	defer server.Close()

	icoPath := filepath.Join(t.TempDir(), "local.ico")
	if err := os.WriteFile(icoPath, icoBytes, 0644); err != nil {
		t.Fatalf("write local ico: %v", err)
	}

	cases := []struct {
		name string
		img  WoxImage
	}{
		{name: "extensionless remote url", img: NewWoxImageUrl(server.URL + "/favicon")},
		{name: "absolute path", img: NewWoxImageAbsolutePath(icoPath)},
		{name: "base64", img: NewWoxImageBase64("data:image/x-icon;base64," + base64.StdEncoding.EncodeToString(icoBytes))},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			decoded, err := tc.img.ToImageWithContext(ctx)
			if err != nil {
				t.Fatalf("ToImageWithContext() error = %v", err)
			}
			if decoded.Bounds().Dx() != 32 || decoded.Bounds().Dy() != 32 {
				t.Fatalf("bounds = %v, want 32x32", decoded.Bounds())
			}
			got := color.NRGBAModel.Convert(decoded.At(0, 0)).(color.NRGBA)
			if got != wantColor {
				t.Fatalf("pixel = %+v, want %+v", got, wantColor)
			}
		})
	}
}

func TestCropTransparentPaddingsBounds(t *testing.T) {
	src := image.NewNRGBA64(image.Rect(-3, 2, 18, 15))
	if got := cropTransparentPaddings(src).Bounds().Size(); got != src.Bounds().Size() {
		t.Fatalf("fully transparent icon changed size to %v", got)
	}
	src.SetNRGBA64(17, 14, color.NRGBA64{A: 1})
	crop := cropTransparentPaddings(src)
	if crop.Bounds().Size() != image.Pt(1, 1) {
		t.Fatalf("lost single low-alpha edge pixel: %v", crop.Bounds())
	}
}
