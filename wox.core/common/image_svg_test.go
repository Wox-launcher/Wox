package common

import (
	"context"
	"encoding/base64"
	"image/color"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// TestWoxImageSVGThemeColors covers every SVG source used by local notification conversion.
func TestWoxImageSVGThemeColors(t *testing.T) {
	initConvertIconTestLocation(t)
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32" color="#112233"><path fill="var(--wox-theme-icon-color)" d="M0 0h8v32H0z"/><path stroke="var(--wox-theme-icon-color)" stroke-width="8" d="M12 0v32"/><path fill="#4D6BFE" d="M16 0h8v32h-8z"/><path fill="currentColor" d="M24 0h8v32h-8z"/></svg>`
	filePath := filepath.Join(t.TempDir(), "icon.svg")
	if err := os.WriteFile(filePath, []byte(svg), 0600); err != nil {
		t.Fatal(err)
	}
	cachedURL := NewWoxImageUrl("https://example.invalid/icon")
	cachePath, err := cachedURL.urlImageCachePath(t.Context(), cachedURL.ImageData)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(replaceImageCacheExt(cachePath, ".svg"), []byte(svg), 0600); err != nil {
		t.Fatal(err)
	}
	sources := []struct {
		name  string
		image WoxImage
	}{
		{"inline", NewWoxImageSvg(svg)},
		{"file", NewWoxImageAbsolutePath(filePath)},
		{"base64", NewWoxImageBase64("data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg)))},
		{"cached URL", cachedURL},
	}
	for _, source := range sources {
		t.Run(source.name, func(t *testing.T) {
			for _, dark := range []bool{false, true} {
				img, err := source.image.ToImageWithOptions(t.Context(), WoxImageRenderOptions{LocalOnly: true, Dark: dark})
				if err != nil {
					t.Fatalf("dark=%v: %v", dark, err)
				}
				iconColor := color.RGBA{A: 255}
				if dark {
					iconColor = color.RGBA{R: 255, G: 255, B: 255, A: 255}
				}
				want := []color.RGBA{iconColor, iconColor, {R: 77, G: 107, B: 254, A: 255}, {R: 17, G: 34, B: 51, A: 255}}
				for index, expected := range want {
					if got := color.RGBAModel.Convert(img.At(index*8+4, 16)); got != expected {
						t.Errorf("dark=%v region=%d: pixel=%v, want %v", dark, index, got, expected)
					}
				}
			}
		})
	}
	if _, err := sources[0].image.ToImageWithoutRemoteFetch(); err != nil {
		t.Fatalf("legacy local conversion: %v", err)
	}
}

// TestWoxImageSVGFailureReturnsNil prevents a failed SVG from hiding a nil pointer in image.Image.
func TestWoxImageSVGFailureReturnsNil(t *testing.T) {
	for _, svg := range []string{
		`<svg><path fill="var(--missing-color)" d="M0 0h8v8H0z"/></svg>`,
		`<svg><path d="M invalid"/></svg>`,
		`<svg><path`,
	} {
		img, err := NewWoxImageSvg(svg).ToImageWithoutRemoteFetch()
		if err == nil || img != nil {
			t.Fatalf("failed SVG conversion = (%T, %v), want (nil, error)", img, err)
		}
	}
}

// TestWoxImageLocalOnlyCacheMiss keeps notification conversion independent of remote availability.
func TestWoxImageLocalOnlyCacheMiss(t *testing.T) {
	initConvertIconTestLocation(t)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests.Add(1) }))
	defer server.Close()
	for _, source := range []WoxImage{NewWoxImageUrl(server.URL + "/missing.svg"), NewWoxImageEmoji("🧪")} {
		img, err := source.ToImageWithOptions(t.Context(), WoxImageRenderOptions{LocalOnly: true, Dark: true})
		if err == nil || img != nil {
			t.Fatalf("local-only cache miss = (%T, %v), want (nil, error)", img, err)
		}
		if !strings.Contains(err.Error(), "image cache miss") {
			t.Fatalf("expected a local cache miss, got %v", err)
		}
	}
	if requests.Load() != 0 {
		t.Fatalf("local-only conversion made %d remote requests", requests.Load())
	}
}

// TestSVGConversionKeepsSource checks that list conversion never pins the resolution of later uses.
func TestSVGConversionKeepsSource(t *testing.T) {
	initConvertIconTestLocation(t)
	const svg = `<svg width="36px" height="18" viewBox="0 0 12 6"><rect width="12" height="6" fill="var(--wox-theme-icon-color)"/></svg>`
	dir := t.TempDir()
	for _, name := range []string{"icon.SVG", "asset", "old.img"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(svg), 0600); err != nil {
			t.Fatal(err)
		}
	}
	encoded := base64.StdEncoding.EncodeToString([]byte(svg))
	sources := []WoxImage{
		NewWoxImageSvg(svg),
		NewWoxImageBase64("data:image/svg+xml;charset=utf-8;base64," + encoded),
		NewWoxImageBase64("data:application/octet-stream;base64," + encoded),
		NewWoxImageAbsolutePath(filepath.Join(dir, "icon.SVG")),
		NewWoxImageAbsolutePath(filepath.Join(dir, "asset")),
		NewWoxImageAbsolutePath(filepath.Join(dir, "old.img")),
	}
	for _, source := range sources {
		for _, convert := range []func(context.Context, WoxImage, string, int) WoxImage{ConvertIconWithSize, ConvertIconWithSizeMaybeLazy} {
			got := convert(t.Context(), source, dir, 32)
			if got != source {
				t.Fatalf("conversion replaced %s with %s", source.ImageType, got.ImageType)
			}
		}
		for _, tc := range []struct{ width, height, wantWidth, wantHeight int }{{0, 0, 36, 18}, {108, 0, 108, 54}, {0, 72, 144, 72}, {144, 144, 144, 144}} {
			img, err := source.ToImageWithOptions(t.Context(), WoxImageRenderOptions{LocalOnly: true, Dark: true, PixelWidth: tc.width, PixelHeight: tc.height})
			if err != nil {
				t.Fatal(err)
			}
			if img.Bounds().Dx() != tc.wantWidth || img.Bounds().Dy() != tc.wantHeight {
				t.Fatalf("%s: dimensions %v, request %+v", source.ImageType, img.Bounds(), tc)
			}
			if got := color.RGBAModel.Convert(img.At(tc.wantWidth/2, tc.wantHeight/2)); got != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
				t.Fatalf("center = %v", got)
			}
		}
	}
}

// TestRemoteSVGConversion checks the lazy generation, generic conversion and local-only export path.
func TestRemoteSVGConversion(t *testing.T) {
	initConvertIconTestLocation(t)
	const svg = `<svg width="100%" height="100%" viewBox="0 0 24 12"><rect width="24" height="12"/></svg>`
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write([]byte(svg))
	}))
	defer server.Close()
	source := NewWoxImageUrl(server.URL + "/asset")
	lazy := ConvertIconWithSizeMaybeLazy(t.Context(), source, "", 32)
	if lazy.ImageType != WoxImageTypeLazyLoad || requests.Load() != 0 {
		t.Fatal("cold URL should stay lazy")
	}
	for _, size := range []int{32, 144} {
		converted := ConvertIconWithSize(t.Context(), source, "", size)
		if !converted.IsSVG() {
			t.Fatalf("flattened source: %+v", converted)
		}
		data, err := converted.SVGSource()
		if err != nil || data != svg {
			t.Fatalf("SVG changed: %q, %v", data, err)
		}
	}
	converted, err := ConvertPluginIcon(t.Context(), source, "test-svg", "", IconConversion{Size: 32})
	if err != nil || !converted.IsSVG() {
		t.Fatalf("plugin source = %+v, err=%v", converted, err)
	}
	for _, img := range []WoxImage{source, converted} {
		raster, err := img.ToImageWithOptions(t.Context(), WoxImageRenderOptions{LocalOnly: true, PixelHeight: 72})
		if err != nil || raster.Bounds().Dx() != 144 || raster.Bounds().Dy() != 72 {
			t.Fatalf("bad remote export: %v", err)
		}
	}
	if requests.Load() != 1 {
		t.Fatalf("downloads = %d", requests.Load())
	}
}

// TestSVGIntrinsicViewport exercises authored units, viewBox fallback and bounded exports.
func TestSVGIntrinsicViewport(t *testing.T) {
	for _, tc := range []struct {
		attributes    string
		width, height int
	}{
		{`width="1in"`, 96, 48}, {`width="1em" height="100%"`, 24, 12}, {`width="80000" height="20"`, 4096, 1},
	} {
		source := NewWoxImageSvg(`<svg viewBox="0 0 24 12" ` + tc.attributes + `/>`)
		img, err := source.ToImage()
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Dx() != tc.width || img.Bounds().Dy() != tc.height {
			t.Fatalf("intrinsic size for %s: %v (err=%v)", tc.attributes, img.Bounds(), err)
		}
	}
	bad := NewWoxImageSvg(`<svg viewBox="0 0 1000000 1"/>`)
	if img, err := bad.ToImageWithOptions(t.Context(), WoxImageRenderOptions{PixelHeight: 128}); err == nil || img != nil {
		t.Fatal("accepted oversized inferred bitmap")
	}
}
