package launcher

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"wox/common"
	"wox/common/icons"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// TestMalformedSVGPreviewFinishesWithError covers async decode and cached preview invalidation.
func TestMalformedSVGPreviewFinishesWithError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broken.svg")
	if err := os.WriteFile(path, []byte(`<svg xmlns=\"http://www.w3.org/2000/svg\"/>`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, shade := range []uint8{0, 255} {
		t.Run(fmt.Sprint(shade), func(t *testing.T) {
			applied := make(chan func(), 1)
			app := bindTestApp(&App{
				appearance: appearanceController{palette: uiPalette{background: woxui.Color{R: shade, G: shade, B: shade, A: 255}}},
				imageStore: imageStore{
					images:         map[string]*woxui.Image{},
					imageRequested: map[string]string{},
					imageLastUsed:  map[string]uint64{},
					imageErrors:    map[string]string{},
				},
				uiCall: func(fn func()) error { applied <- fn; return nil },
			})
			app.language.translations = map[string]string{"ui_preview_image_load_failed": "Image unavailable", "ui_preview_retry": "Retry"}
			source := app.filePreview.filePreviewFor(path).Image
			app.previews.buildPreviewImage(source, source, app.appearance.palette, 400, 300, 2)
			revision := app.imageStore.imagesRevision.Load()
			select {
			case apply := <-applied:
				app.uiCall = nil
				apply()
			case <-time.After(5 * time.Second):
				t.Fatal("SVG decode did not finish")
			}
			if app.imageStore.imagesRevision.Load() == revision {
				t.Fatal("decode failure did not invalidate the cached preview")
			}
			view := app.previews.buildPreviewImage(source, source, app.appearance.palette, 400, 300, 2)
			host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return view })
			defer host.Dispose()
			host.AttachServices(&chatEditorHostServices{})
			host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 400, Height: 300}, Scale: 1})
			found := false
			for _, node := range host.Snapshot().Tree.Nodes {
				if node.AutomationID == "preview.error" {
					found = node.Label == "Image unavailable"
				}
			}
			if !found {
				t.Fatal("missing localized image error")
			}
			key := app.previews.pinnedPreview.key
			app.imageStore.imageErrors["other"] = "unrelated"
			button, ok := host.BoundsForKey("preview.retry")
			if !ok {
				t.Fatal("missing retry button")
			}
			point := woxui.Point{X: button.X + button.Width/2, Y: button.Y + button.Height/2}
			host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: point})
			host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: point})
			if _, requested := app.imageStore.imageRequested[key]; requested || app.imageStore.imageErrors[key] != "" || app.imageStore.imageErrors["other"] == "" {
				t.Fatal("retry should clear only the failed request")
			}
		})
	}
}

func TestImageCacheConcurrentStoresAreSerialized(t *testing.T) {
	app := bindTestApp(&App{
		imageStore: imageStore{
			images:         map[string]*woxui.Image{},
			imageRequested: map[string]string{},
			imageLastUsed:  map[string]uint64{},
			imageErrors:    map[string]string{},
		},
	})
	image := &woxui.Image{Width: 1, Height: 1}

	var waitGroup sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		worker := worker
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			for index := 0; index < 128; index++ {
				app.imageStore.storeImage(fmt.Sprintf("image-%d-%d", worker, index), image)
			}
		}()
	}
	waitGroup.Wait()

	if len(app.imageStore.images) > launcherImageCacheLimit {
		t.Fatalf("image cache size = %d, want at most %d", len(app.imageStore.images), launcherImageCacheLimit)
	}
}

func TestEmbeddedAppIconCaptionSizeKeepsEdgeCoverage(t *testing.T) {
	image, err := decodeWoxImageWithTint(appIconImageSource, nil, 20)
	if err != nil {
		t.Fatalf("decode caption app icon: %v", err)
	}
	if image.Width != 20 || image.Height != 20 {
		t.Fatalf("caption app icon size = %dx%d, want 20x20", image.Width, image.Height)
	}
	partial := 0
	for y := 0; y < image.Height; y++ {
		for x := 0; x < image.Width; x++ {
			if alpha := image.RGBAAt(x, y).A; alpha > 0 && alpha < 255 {
				partial++
			}
		}
	}
	if partial < 100 {
		t.Fatalf("caption app icon partial-alpha pixels = %d, want antialiased edges", partial)
	}
}

func TestEmbeddedAppIconUsesHighResolutionPNG(t *testing.T) {
	image, err := decodeWoxImageWithTint(appIconImageSource, nil, 256)
	if err != nil {
		t.Fatalf("decode embedded app icon: %v", err)
	}
	if image.Width < 200 || image.Height < 200 || image.Width > 256 || image.Height > 256 {
		t.Fatalf("embedded app icon size = %dx%d, want both dimensions between 200 and 256", image.Width, image.Height)
	}
}

func TestDecodeWoxImagePreservesRectangularSVGDimensions(t *testing.T) {
	image, err := decodeWoxImageWithTintDimensions(woxImage{
		ImageType: "svg",
		ImageData: `<svg xmlns="http://www.w3.org/2000/svg" width="96" height="18" viewBox="0 0 96 18"><rect width="96" height="18" fill="#ffffff"/></svg>`,
	}, nil, 192, 36, false, nil)
	if err != nil {
		t.Fatalf("decode rectangular SVG: %v", err)
	}
	if image.Width != 192 || image.Height != 36 {
		t.Fatalf("decoded image size = %dx%d, want 192x36", image.Width, image.Height)
	}
}

func TestCenteredSVGTextExtractsBadgeLabel(t *testing.T) {
	text, ok := centeredSVGText(woxImage{
		ImageType: "svg",
		ImageData: `<svg xmlns="http://www.w3.org/2000/svg" width="96" height="18" viewBox="0 0 96 18"><rect width="96" height="18" fill="#ffffff"/><text x="48" y="12.4" text-anchor="middle" font-size="9.5" fill="#1f2937">周 --</text></svg>`,
	}, 96, 18)
	if !ok {
		t.Fatal("expected centered SVG badge text")
	}
	if text.Value != "周 --" || text.Size != 9.5 || text.Color != (woxui.Color{R: 31, G: 41, B: 55, A: 255}) {
		t.Fatalf("centered SVG text = %+v", text)
	}
}

func TestCenteredSVGTextExtractsAIQuotaProgressLabels(t *testing.T) {
	tests := []struct {
		name  string
		svg   string
		label string
	}{
		{
			name:  "session",
			label: "5H 100%",
			svg: `<svg xmlns="http://www.w3.org/2000/svg" width="96" height="18" viewBox="0 0 96 18">
  <rect x="0" y="0" width="96" height="18" rx="9" fill="#687084"/>
  <rect x="1" y="1" width="94" height="16" rx="8" fill="#ffffff"/>
  <path d="M 9 1 H 87 A 8 8 0 0 1 87 17 H 9 A 8 8 0 0 1 9 1 Z" fill="#9bc27d"/>
  <text x="48" y="12.4" text-anchor="middle" font-family="Arial, sans-serif" font-size="9.5" fill="#1f2937">5H 100%</text>
</svg>`,
		},
		{
			name:  "week",
			label: "Week 2%",
			svg: `<svg xmlns="http://www.w3.org/2000/svg" width="96" height="18" viewBox="0 0 96 18">
  <rect x="0" y="0" width="96" height="18" rx="9" fill="#687084"/>
  <rect x="1" y="1" width="94" height="16" rx="8" fill="#ffffff"/>
  <path d="M 3 3.71 L 3 14.29 A 8 8 0 0 1 3 3.71 Z" fill="#d95c5c"/>
  <text x="48" y="12.4" text-anchor="middle" font-family="Arial, sans-serif" font-size="9.5" fill="#1f2937">Week 2%</text>
</svg>`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			text, ok := centeredSVGText(woxImage{ImageType: "svg", ImageData: test.svg}, 96, 18)
			if !ok {
				t.Fatal("expected centered SVG badge text")
			}
			if text.Value != test.label || text.Size != 9.5 || text.Color != (woxui.Color{R: 31, G: 41, B: 55, A: 255}) {
				t.Fatalf("centered SVG text = %+v, want %q", text, test.label)
			}
		})
	}
}

func TestPhysicalImageSizeUsesBackingScale(t *testing.T) {
	tests := []struct {
		name    string
		logical int
		scale   float32
		want    int
	}{
		{name: "one x", logical: 15, scale: 1, want: 15},
		{name: "retina", logical: 15, scale: 2, want: 30},
		{name: "fractional scale", logical: 15, scale: 1.5, want: 23},
		{name: "missing scale", logical: 15, scale: 0, want: 15},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := physicalImageSize(test.logical, test.scale); got != test.want {
				t.Fatalf("physicalImageSize(%d, %v) = %d, want %d", test.logical, test.scale, got, test.want)
			}
		})
	}
}

func TestPreviewImageRequestSizeUsesPreviewSurfaceDimensions(t *testing.T) {
	tests := []struct {
		name   string
		width  float32
		height float32
		want   int
	}{
		{name: "wide preview", width: 400, height: 180, want: 800},
		{name: "tall preview", width: 320, height: 700, want: 1400},
		{name: "small preview", width: 120, height: 80, want: 240},
		{name: "maximum resolution", width: 1400, height: 1200, want: 2048},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := previewImageRequestSize(test.width, test.height, 2); got != test.want {
				t.Fatalf("previewImageRequestSize(%v, %v) = %d, want %d", test.width, test.height, got, test.want)
			}
		})
	}
}

func TestImageForSizeKeepsPreviousResolutionWhileLoadingNewOne(t *testing.T) {
	source := woxImage{ImageType: "svg", ImageData: `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16"><rect width="16" height="16" fill="#ffffff"/></svg>`}
	variantKey := imageVariantKey(source, nil)
	oldKey := variantKey + "-svg-32"
	newKey := variantKey + "-svg-48"
	oldImage := &woxui.Image{Width: 32, Height: 32}
	app := bindTestApp(&App{
		appearance: appearanceController{palette: uiPalette{background: woxui.Color{R: 255, G: 255, B: 255, A: 255}}},
		imageStore: imageStore{
			images:           map[string]*woxui.Image{oldKey: oldImage},
			imageRequested:   map[string]string{newKey: source.ImageData},
			imageVariants:    map[string]string{variantKey: oldKey},
			imageVariantKeys: map[string]string{},
			imageLastUsed:    map[string]uint64{},
			imageErrors:      map[string]string{},
		},
	})

	if got := app.imageForSize(source, 48); got != oldImage {
		t.Fatalf("imageForSize returned %p, want cached image %p while new resolution loads", got, oldImage)
	}
}

func TestImageCacheEvictsByItemAndByteBudget(t *testing.T) {
	app := bindTestApp(&App{
		imageStore: imageStore{
			images:        map[string]*woxui.Image{},
			imageLastUsed: map[string]uint64{},
		},
	})
	for index := 0; index < 8; index++ {
		app.imageStore.imageUseSequence++
		app.imageStore.imageLastUsed[fmt.Sprintf("small-%d", index)] = app.imageStore.imageUseSequence
		app.imageStore.insertImageLocked(fmt.Sprintf("small-%d", index), &woxui.Image{Width: 1, Height: 1})
	}
	if len(app.imageStore.images) != 8 {
		t.Fatalf("small cache size = %d, want 8", len(app.imageStore.images))
	}

	app.imageStore.imageUseSequence++
	app.imageStore.imageLastUsed["hot"] = app.imageStore.imageUseSequence
	app.imageStore.insertImageLocked("hot", &woxui.Image{Width: 1, Height: 1})
	wide := &woxui.Image{Width: 2048, Height: 2048}
	app.imageStore.imageUseSequence++
	app.imageStore.imageLastUsed["wide"] = app.imageStore.imageUseSequence
	app.imageStore.insertImageLocked("wide", wide)
	if _, ok := app.imageStore.images["wide"]; !ok {
		t.Fatal("expected the large in-use image to stay cached")
	}
	if app.imageStore.imageCacheByteSizeLocked() > launcherImageCacheMaxBytes && len(app.imageStore.images) != 1 {
		t.Fatalf("over-budget cache = %d items / %d bytes, want eviction down to the in-use image", len(app.imageStore.images), app.imageStore.imageCacheByteSizeLocked())
	}
}

func TestImageCacheOversizeImageMonopolizesCache(t *testing.T) {
	app := bindTestApp(&App{
		imageStore: imageStore{
			images:        map[string]*woxui.Image{"icon": {Width: 32, Height: 32}},
			imageLastUsed: map[string]uint64{"icon": 1},
		},
	})
	oversize := &woxui.Image{Width: 4096, Height: 4096}
	app.imageStore.imageLastUsed["preview"] = 2
	app.imageStore.insertImageLocked("preview", oversize)
	if len(app.imageStore.images) != 1 || app.imageStore.images["preview"] != oversize {
		t.Fatalf("oversize cache = %d items, want only the in-use preview", len(app.imageStore.images))
	}
}

func TestImageCacheReplaceAppliesByteBudget(t *testing.T) {
	app := bindTestApp(&App{
		imageStore: imageStore{
			images:        map[string]*woxui.Image{},
			imageLastUsed: map[string]uint64{},
		},
	})
	for index := 0; index < 8; index++ {
		key := fmt.Sprintf("small-%d", index)
		app.imageStore.imageUseSequence++
		app.imageStore.imageLastUsed[key] = app.imageStore.imageUseSequence
		app.imageStore.insertImageLocked(key, &woxui.Image{Width: 1, Height: 1})
	}
	app.imageStore.imageUseSequence++
	app.imageStore.imageLastUsed["photo"] = app.imageStore.imageUseSequence
	app.imageStore.insertImageLocked("photo", &woxui.Image{Width: 1, Height: 1})
	oversize := &woxui.Image{Width: 4096, Height: 4096}
	app.imageStore.insertImageLocked("photo", oversize)
	if len(app.imageStore.images) != 1 || app.imageStore.images["photo"] != oversize {
		t.Fatalf("replaced cache = %d items, want only the decoded photo", len(app.imageStore.images))
	}
}

func TestImageForViewportPinsUntilRelease(t *testing.T) {
	source := woxImage{ImageType: "svg", ImageData: `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16"><rect width="16" height="16" fill="#ffffff"/></svg>`}
	app := bindTestApp(&App{
		appearance: appearanceController{palette: uiPalette{background: woxui.Color{R: 255, G: 255, B: 255, A: 255}}},
		imageStore: imageStore{
			images:           map[string]*woxui.Image{},
			imageRequested:   map[string]string{},
			imageVariants:    map[string]string{},
			imageVariantKeys: map[string]string{},
			imageLastUsed:    map[string]uint64{},
			imageErrors:      map[string]string{},
		},
	})
	key, _, _ := imageAppearanceCacheKey(source, nil, 32, 32, false, nil)
	app.imageStore.images[key] = &woxui.Image{Width: 32, Height: 32}
	if app.imageForViewport(source, 32) == nil {
		t.Fatal("expected the cached viewport image")
	}
	if _, ok := app.imageStore.imageViewport[key]; !ok {
		t.Fatalf("viewport pin missing for %s", key)
	}
	app.releaseViewportImage(source, 32)
	if _, ok := app.imageStore.imageViewport[key]; ok {
		t.Fatal("release left the viewport pin in place")
	}
}

func TestImageCacheKeepsViewportImagesWhenBudgetIsExceeded(t *testing.T) {
	app := bindTestApp(&App{
		imageStore: imageStore{
			images:        map[string]*woxui.Image{},
			imageLastUsed: map[string]uint64{},
			imageViewport: map[string]struct{}{"shown": {}},
		},
	})
	app.imageStore.imageLastUsed["shown"] = 1
	app.imageStore.insertImageLocked("shown", &woxui.Image{Width: 3000, Height: 3000})
	app.imageStore.imageViewport["also"] = struct{}{}
	app.imageStore.imageLastUsed["also"] = 2
	app.imageStore.insertImageLocked("also", &woxui.Image{Width: 3000, Height: 3000})
	if _, ok := app.imageStore.images["shown"]; !ok {
		t.Fatal("viewport image was discarded to store another viewport image")
	}
	if _, ok := app.imageStore.images["also"]; !ok {
		t.Fatal("incoming viewport image was discarded")
	}
	app.imageStore.imageLastUsed["cold"] = 0
	app.imageStore.insertImageLocked("cold", &woxui.Image{Width: 8, Height: 8})
	if _, ok := app.imageStore.images["cold"]; !ok {
		t.Fatal("unpinned image was not stored")
	}
	if _, shown := app.imageStore.images["shown"]; !shown {
		t.Fatal("storing an unpinned image discarded a viewport image")
	}
	if _, also := app.imageStore.images["also"]; !also {
		t.Fatal("storing an unpinned image discarded the other viewport image")
	}
}

func TestImageCacheHiddenTrimEvictsSingleOversizeImage(t *testing.T) {
	app := bindTestApp(&App{
		imageStore: imageStore{
			images:        map[string]*woxui.Image{},
			imageLastUsed: map[string]uint64{"preview": 1},
		},
	})
	app.imageStore.insertImageLocked("preview", &woxui.Image{Width: 4096, Height: 4096})
	app.trimIdleImageCache()
	if len(app.imageStore.images) != 0 || app.imageStore.imageCacheByteSizeLocked() != 0 {
		t.Fatalf("hidden oversize cache = %d items / %d bytes, want empty", len(app.imageStore.images), app.imageStore.imageCacheByteSizeLocked())
	}
}

func TestImageCacheHiddenTrimUsesCountAndByteBudget(t *testing.T) {
	app := bindTestApp(&App{
		imageStore: imageStore{
			images:        map[string]*woxui.Image{},
			imageLastUsed: map[string]uint64{},
		},
	})
	for index := 0; index < 80; index++ {
		key := fmt.Sprintf("icon-%d", index)
		app.imageStore.imageLastUsed[key] = uint64(index + 1)
		app.imageStore.insertImageLocked(key, &woxui.Image{Width: 64, Height: 64})
	}
	app.trimIdleImageCache()
	if len(app.imageStore.images) > hiddenImageCacheKeepCount {
		t.Fatalf("hidden cache count = %d, want at most %d", len(app.imageStore.images), hiddenImageCacheKeepCount)
	}
	if app.imageStore.imageCacheByteSizeLocked() > hiddenImageCacheMaxBytes {
		t.Fatalf("hidden cache bytes = %d, want at most %d", app.imageStore.imageCacheByteSizeLocked(), hiddenImageCacheMaxBytes)
	}
	if got := app.imageStore.imageCacheByteSizeLocked(); got != len(app.imageStore.images)*imageCacheBytes(&woxui.Image{Width: 64, Height: 64}) {
		t.Fatalf("hidden cache byte counter = %d, want %d", got, len(app.imageStore.images)*imageCacheBytes(&woxui.Image{Width: 64, Height: 64}))
	}
	if _, ok := app.imageStore.images["icon-79"]; !ok {
		t.Fatal("expected the most recently used hidden image to be kept")
	}
}

func TestHiddenLauncherKeepsImagesUsedBySettings(t *testing.T) {
	app := bindTestApp(&App{
		settingsWindow: settingsWindowController{open: true},
		imageStore: imageStore{
			images:        map[string]*woxui.Image{},
			imageLastUsed: map[string]uint64{},
		},
	})
	for index := 0; index < hiddenImageCacheKeepCount+1; index++ {
		key := fmt.Sprintf("settings-icon-%d", index)
		app.imageStore.imageLastUsed[key] = uint64(index + 1)
		app.imageStore.insertImageLocked(key, &woxui.Image{Width: 64, Height: 64})
	}
	app.trimIdleImageCache()
	if got := len(app.imageStore.images); got != hiddenImageCacheKeepCount+1 {
		t.Fatalf("settings cache has %d images, want %d", got, hiddenImageCacheKeepCount+1)
	}
	app.settingsWindow.open = false
	app.trimIdleImageCache()
	if got := len(app.imageStore.images); got != hiddenImageCacheKeepCount {
		t.Fatalf("closed settings cache has %d images, want %d", got, hiddenImageCacheKeepCount)
	}
}

func TestImageCacheCountsAnimatedFrames(t *testing.T) {
	animated := decodeLauncherTestGIF(t)
	app := bindTestApp(&App{
		imageStore: imageStore{
			images:        map[string]*woxui.Image{},
			imageLastUsed: map[string]uint64{},
		},
	})
	app.imageStore.insertImageLocked("gif", animated)
	if got := app.imageStore.imageCacheByteSizeLocked(); got != animated.PixelBytes() {
		t.Fatalf("animated cache bytes = %d, want %d", got, animated.PixelBytes())
	}
	if animated.PixelBytes() <= animated.Width*animated.Height*4 {
		t.Fatal("expected GIF cache bytes to include every decoded frame")
	}
}

// Generate two distinct frames for both file and in-memory decoder tests.
func launcherTestGIFBytes(t *testing.T) []byte {
	t.Helper()
	red := image.NewPaletted(image.Rect(0, 0, 8, 8), color.Palette{color.RGBA{}, color.RGBA{R: 255, A: 255}})
	blue := image.NewPaletted(image.Rect(0, 0, 8, 8), color.Palette{color.RGBA{}, color.RGBA{B: 255, A: 255}})
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			red.Set(x, y, color.RGBA{R: 255, A: 255})
			blue.Set(x, y, color.RGBA{B: 255, A: 255})
		}
	}
	var encoded bytes.Buffer
	if err := gif.EncodeAll(&encoded, &gif.GIF{
		Image:     []*image.Paletted{red, blue},
		Delay:     []int{10, 10},
		LoopCount: 0,
		Config:    image.Config{ColorModel: red.Palette, Width: 8, Height: 8},
	}); err != nil {
		t.Fatalf("encode gif: %v", err)
	}
	return encoded.Bytes()
}

func decodeLauncherTestGIF(t *testing.T) *woxui.Image {
	t.Helper()
	decoded, err := woxui.DecodeImage(bytes.NewReader(launcherTestGIFBytes(t)))
	if err != nil || !decoded.IsAnimated() {
		t.Fatalf("decode gif: animated=%t err=%v", decoded != nil && decoded.IsAnimated(), err)
	}
	return decoded
}

func TestDecodeSVGImageCurrentColorDefaultsToBlack(t *testing.T) {
	source := woxImage{ImageType: "svg", ImageData: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10" fill="currentColor"/></svg>`}
	image, err := decodeWoxImageWithTintDimensions(source, nil, 10, 10, true, nil)
	if err != nil {
		t.Fatalf("decode currentColor SVG: %v", err)
	}
	pixel := image.RGBAAt(5, 5)
	if pixel.R != 0 || pixel.G != 0 || pixel.B != 0 || pixel.A != 255 {
		t.Fatalf("untinted currentColor pixel = %+v, want black", pixel)
	}

	tint := woxui.Color{R: 244, G: 247, B: 250, A: 255}
	tinted, err := decodeWoxImageWithTint(source, &tint, 10)
	if err != nil {
		t.Fatalf("decode tinted currentColor SVG: %v", err)
	}
	pixel = tinted.RGBAAt(5, 5)
	if pixel.R != tint.R || pixel.G != tint.G || pixel.B != tint.B || pixel.A != tint.A {
		t.Fatalf("tinted currentColor pixel = %+v, want %+v", pixel, tint)
	}
}

func TestIsLoadingIconMatchesSharedLoadingSVG(t *testing.T) {
	if !isLoadingIcon(fromCoreImage(icons.Get(icons.StatusLoading))) {
		t.Fatal("shared LoadingIcon should be recognized as a loading placeholder")
	}
	if isLoadingIcon(fromCoreImage(icons.Get(icons.ActionSearch))) {
		t.Fatal("a regular result icon should not be treated as loading")
	}
}

func TestImageCacheReplaceUpdatesByteCounter(t *testing.T) {
	app := bindTestApp(&App{
		imageStore: imageStore{
			images:        map[string]*woxui.Image{},
			imageLastUsed: map[string]uint64{},
		},
	})
	app.imageStore.insertImageLocked("photo", &woxui.Image{Width: 10, Height: 10})
	if got := app.imageStore.imageCacheByteSizeLocked(); got != 400 {
		t.Fatalf("initial cache bytes = %d, want 400", got)
	}
	app.imageStore.insertImageLocked("photo", &woxui.Image{Width: 20, Height: 20})
	if got := app.imageStore.imageCacheByteSizeLocked(); got != 1600 {
		t.Fatalf("replaced cache bytes = %d, want 1600", got)
	}
}

func mostOpaqueImagePixel(image *woxui.Image) (color.RGBA, bool) {
	var best color.RGBA
	found := false
	for y := 0; y < image.Height; y++ {
		for x := 0; x < image.Width; x++ {
			pixel := image.RGBAAt(x, y)
			if !found || pixel.A > best.A {
				best = pixel
				found = true
			}
		}
	}
	return best, found && best.A >= 200
}

func TestActionCopyIconFollowsRowTextTint(t *testing.T) {
	source := fromCoreImage(icons.Get(icons.ActionCopy))
	tint := woxui.Color{R: 255, G: 255, B: 255, A: 255}
	decoded, err := decodeWoxImageWithTint(source, &tint, 48)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := mostOpaqueImagePixel(decoded)
	if !ok {
		t.Fatal("tinted action.copy has no visible stroke")
	}
	if got.R != tint.R || got.G != tint.G || got.B != tint.B || got.A < 240 {
		t.Fatalf("tinted action.copy pixel = %+v, want selected-text white", got)
	}
}

func TestActionCopyIconFollowsAppearance(t *testing.T) {
	source := fromCoreImage(icons.Get(icons.ActionCopy))
	if !strings.Contains(source.ImageData, "var(--wox-theme-icon-color)") {
		t.Fatal("action.copy must use var(--wox-theme-icon-color)")
	}
	for _, dark := range []bool{false, true} {
		decoded, err := decodeWoxImageWithTintDimensions(source, nil, 48, 48, dark, nil)
		if err != nil {
			t.Fatal(err)
		}
		want := uint8(0)
		if dark {
			want = 255
		}
		got, ok := mostOpaqueImagePixel(decoded)
		if !ok {
			t.Fatalf("dark=%v: action.copy has no visible stroke", dark)
		}
		if got.R != want || got.G != want || got.B != want || got.A < 240 {
			t.Fatalf("dark=%v: action.copy pixel = %+v, want theme icon color", dark, got)
		}
	}
}

// TestSVGWoxThemeIconColorFollowsAppearance verifies opt-in paints without recoloring the brand fill.
func TestSVGWoxThemeIconColorFollowsAppearance(t *testing.T) {
	source := woxImage{ImageType: "svg", ImageData: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 10"><path fill="var(--wox-theme-icon-color)" d="M0 0h10v10H0z"/><path fill="#4D6BFE" d="M10 0h10v10H10z"/></svg>`}
	for _, dark := range []bool{false, true} {
		decoded, err := decodeWoxImageWithTintDimensions(source, nil, 20, 10, dark, nil)
		if err != nil {
			t.Fatal(err)
		}
		want := uint8(0)
		if dark {
			want = 255
		}
		if got := decoded.RGBAAt(5, 5); got.R != want || got.G != want || got.B != want || got.A != 255 {
			t.Fatalf("dark=%v: var(--wox-theme-icon-color) = %+v", dark, got)
		}
		if got := decoded.RGBAAt(15, 5); got.R != 0x4d || got.G != 0x6b || got.B != 0xfe || got.A != 255 {
			t.Fatalf("dark=%v: brand color = %+v", dark, got)
		}
	}
}

func TestDecodeThemeImageUsesRoundedSettingsSwatch(t *testing.T) {
	decoded, err := decodeWoxImageWithTint(woxImage{
		ImageType: "theme",
		ImageData: `{"AppBackgroundColor":"#112233","QueryBoxBackgroundColor":"#445566","ResultItemActiveBackgroundColor":"#778899"}`,
	}, nil, 128)
	if err != nil {
		t.Fatalf("decode theme image: %v", err)
	}
	if corner := decoded.RGBAAt(0, 0); corner.A != 0 {
		t.Fatalf("corner = %+v, want a transparent rounded catalog swatch", corner)
	}
	center := decoded.RGBAAt(64, 40)
	if center.A == 0 || center.R < 0x10 {
		t.Fatalf("swatch body = %+v, want the theme background or query bar", center)
	}
}

func TestImageCacheSeparatesAppearance(t *testing.T) {
	source := woxImage{ImageType: "svg", ImageData: `<svg fill="var(--wox-theme-icon-color)"/>`}
	key := imageKey(source) + "-svg-18"
	light, dark := &woxui.Image{}, &woxui.Image{}
	app := bindTestApp(&App{
		imageStore: imageStore{
			images:        map[string]*woxui.Image{key: light, key + "-dark": dark},
			imageLastUsed: map[string]uint64{},
		},
	})
	for _, isDark := range []bool{false, true, false} {
		app.appearance.palette.background = woxui.Color{R: 255, G: 255, B: 255, A: 255}
		want := light
		if isDark {
			app.appearance.palette.background = woxui.Color{A: 255}
			want = dark
		}
		if got := app.imageForSize(source, 18); got != want {
			t.Fatalf("dark=%v: reused the wrong appearance", isDark)
		}
	}
	// Image themes can have a transparent outer frame and an opaque light content panel.
	app.appearance.palette.background = woxui.Color{}
	app.appearance.palette.AppContentBackground = woxui.Color{R: 245, G: 241, B: 233, A: 255}
	if got := app.imageForSize(source, 18); got != light {
		t.Fatal("light content inside a transparent frame reused the dark icon")
	}
}

func TestPaletteAppearanceUsesVisibleContent(t *testing.T) {
	white := woxui.Color{R: 255, G: 255, B: 255, A: 255}
	black := woxui.Color{A: 255}
	for _, tc := range []struct {
		name                      string
		background, content, text woxui.Color
		dark                      bool
	}{
		{"light content", black, white, black, false},
		{"dark content", white, black, white, true},
		{"transparent content", white, woxui.Color{}, black, false},
		{"translucent light content", black, woxui.Color{R: 255, G: 255, B: 255, A: 240}, black, false},
		{"translucent dark content", white, woxui.Color{A: 240}, white, true},
		{"transparent frame", woxui.Color{}, white, black, false},
		{"unpainted light surface", woxui.Color{}, woxui.Color{}, black, false},
		{"unpainted dark surface", woxui.Color{}, woxui.Color{}, white, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			palette := uiPalette{background: tc.background, AppContentBackground: tc.content, resultTitle: tc.text}
			if got := palette.isDark(); got != tc.dark {
				t.Fatalf("dark = %v, want %v", got, tc.dark)
			}
		})
	}
}

// Different rows and action tints share one theme decision but keep their own raster variants.
func TestBase64SVGThemeColorSharedByRowsAndActions(t *testing.T) {
	palette := defaultPalette()
	palette.resultTitle, palette.selectedTitle = woxui.Color{R: 40, A: 255}, woxui.Color{G: 200, A: 255}
	palette.actionText, palette.actionSelectedText = palette.resultTitle, palette.selectedTitle
	app := bindTestApp(&App{appearance: appearanceController{palette: palette}, imageStore: imageStore{
		images: map[string]*woxui.Image{}, imageRequested: map[string]string{}, imageLastUsed: map[string]uint64{}, imageErrors: map[string]string{},
	}})
	for _, tc := range []struct {
		paint  string
		themed bool
	}{{"var(--wox-theme-icon-color)", true}, {"#ff0088", false}} {
		svg := `<svg viewBox="0 0 12 12"><rect width="12" height="12" fill="` + tc.paint + `"/></svg>`
		source := woxImage{ImageType: "base64", ImageData: "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))}
		cached := func(size int, tint, themeColor *woxui.Color) *woxui.Image {
			key, _, _ := imageAppearanceCacheKey(source, tint, size, size, palette.isDark(), themeColor)
			img := &woxui.Image{Width: size, Height: size}
			app.imageStore.images[key] = img
			return img
		}
		var idle, active *woxui.Color
		if tc.themed {
			idle, active = &palette.resultTitle, &palette.selectedTitle
		}
		row := cached(64, nil, idle)
		selected := row
		action := cached(40, idle, nil)
		selectedAction := action
		if tc.themed {
			selected = cached(64, nil, active)
			selectedAction = cached(40, active, nil)
		}
		if got := app.imageForResultRow("first", source, 64, palette, false); got != row {
			t.Fatalf("%s: wrong idle image", tc.paint)
		}
		if got, ok := app.imageStore.base64SVGThemeColors[imageKey(source)]; !ok || got != tc.themed {
			t.Fatalf("%s: cached decision = %v, present = %v", tc.paint, got, ok)
		}
		key := imageKey(source)
		if allocs := testing.AllocsPerRun(20, func() { app.imageStore.cachedSVGUsesThemeIconColor(source, key) }); allocs != 0 {
			t.Fatalf("%s: cached check made %g allocations", tc.paint, allocs)
		}
		if got := app.imageForResultRow("second", source, 64, palette, true); got != selected {
			t.Fatalf("%s: wrong selected image", tc.paint)
		}
		got, selectedGot := app.actionPanelIcons(actionPanelEntry{Icon: source}, palette, 40)
		if got != action || selectedGot != selectedAction {
			t.Fatalf("%s: wrong action images", tc.paint)
		}
	}
	if len(app.imageStore.base64SVGThemeColors) != 2 || len(app.imageStore.imageRequested) != 0 {
		t.Fatal("expected one decision per source and no new raster requests")
	}
}

// A run of unique plugin icons must not retain arbitrarily many source keys.
func TestBase64SVGThemeColorCacheBound(t *testing.T) {
	var store imageStore
	png := woxImage{ImageType: "base64", ImageData: "data:image/png;base64,iVBORw0KGgo="}
	store.cachedSVGUsesThemeIconColor(png, imageKey(png))
	if len(store.base64SVGThemeColors) != 0 {
		t.Fatal("raster populated the SVG cache")
	}
	for i := 0; i <= launcherImageCacheLimit; i++ {
		data := base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf(`<svg width="%d" height="1"/>`, i+1)))
		source := woxImage{ImageType: "base64", ImageData: "data:image/svg+xml;base64," + data}
		key := imageKey(source)
		themed := store.cachedSVGUsesThemeIconColor(source, key)
		if _, ok := store.base64SVGThemeColors[key]; !ok || themed || len(store.base64SVGThemeColors) > launcherImageCacheLimit {
			t.Fatalf("invalid cache at icon %d", i)
		}
	}
}

// TestResultIconColors verifies selection variants preserve authored brand paints.
func TestResultIconColors(t *testing.T) {
	source := woxImage{ImageType: "svg", ImageData: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 10"><path fill="var(--wox-theme-icon-color)" d="M0 0h10v10H0z"/><path fill="#4D6BFE" d="M10 0h10v10H10z"/></svg>`}
	palette := defaultPalette()
	palette.resultTitle = woxui.Color{R: 40, G: 60, B: 80, A: 255}
	palette.selectedTitle = woxui.Color{R: 255, G: 255, B: 255, A: 255}
	app := bindTestApp(&App{
		appearance: appearanceController{palette: palette},
		imageStore: imageStore{
			images:         map[string]*woxui.Image{},
			imageRequested: map[string]string{},
			imageLastUsed:  map[string]uint64{},
			imageErrors:    map[string]string{},
		},
	})
	for _, selected := range []bool{false, true, false} {
		want := palette.resultTitle
		if selected {
			want = palette.selectedTitle
		}
		key := imageKey(source) + fmt.Sprintf("-svg-20-icon-%02x%02x%02x%02x", want.R, want.G, want.B, want.A)
		if palette.isDark() {
			key = imageKey(source) + fmt.Sprintf("-svg-20-dark-icon-%02x%02x%02x%02x", want.R, want.G, want.B, want.A)
		}
		decoded, err := decodeWoxImageWithTintDimensions(source, nil, 20, 10, palette.isDark(), &want)
		if err != nil {
			t.Fatal(err)
		}
		app.imageStore.images[key] = decoded
		got := app.imageForResult(source, 20, palette, selected)
		if got != decoded {
			t.Fatal("result icon did not use its row-color cache entry")
		}
		if pixel := got.RGBAAt(5, 5); pixel != (color.RGBA{R: want.R, G: want.G, B: want.B, A: want.A}) {
			t.Fatalf("selected=%v: icon = %+v, want %+v", selected, pixel, want)
		}
		if pixel := got.RGBAAt(15, 5); pixel != (color.RGBA{R: 0x4d, G: 0x6b, B: 0xfe, A: 255}) {
			t.Fatalf("brand color changed: %+v", pixel)
		}
	}
}

// TestResultIconSelectionReusesRemoteBitmap verifies that moving the active result
// does not reload a remote icon through the light placeholder.
func TestDecodeSVGAnimationIsPlayback(t *testing.T) {
	const source = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10" fill="#fff"><animate attributeName="opacity" from="0" to="1" dur="1s" repeatCount="indefinite" fill="freeze"/></rect></svg>`
	decoded, err := decodeSVGImage(source, 10, 10, nil, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !decoded.IsAnimated() || decoded.FrameCount() < 2 {
		t.Fatalf("frames = %d, want an animated SVG", decoded.FrameCount())
	}
	if decoded.Frame(0).IsAnimated() {
		t.Fatal("a playback frame must not start another animation")
	}
	if decoded.Frame(0).RGBAAt(5, 5).A > 20 {
		t.Fatalf("first frame alpha = %d, want the transparent pose", decoded.Frame(0).RGBAAt(5, 5).A)
	}
}

func TestResultIconSelectionReusesRemoteBitmap(t *testing.T) {
	payload, err := json.Marshal(lazyImagePayload{
		Token: "token", CacheKey: "icon-cache",
		Placeholder: woxImage{ImageType: "svg", ImageData: `<svg xmlns="http://www.w3.org/2000/svg"/>`},
	})
	if err != nil {
		t.Fatal(err)
	}
	source := woxImage{ImageType: "lazyloadimage", ImageData: string(payload)}
	palette := defaultPalette()
	palette.resultTitle = woxui.Color{R: 40, G: 60, B: 80, A: 255}
	palette.selectedTitle = woxui.Color{R: 255, G: 255, B: 255, A: 255}
	app := bindTestApp(&App{
		appearance: appearanceController{palette: palette},
		imageStore: imageStore{
			images:         map[string]*woxui.Image{},
			imageRequested: map[string]string{},
			imageLastUsed:  map[string]uint64{},
			imageErrors:    map[string]string{},
		},
	})
	decoded := &woxui.Image{Width: 20, Height: 20}
	key, _, _ := imageAppearanceCacheKey(source, nil, 20, 20, palette.isDark(), nil)
	app.imageStore.images[key] = decoded

	if got := app.imageForResult(source, 20, palette, false); got != decoded {
		t.Fatal("idle remote icon missed its cached bitmap")
	}
	if got := app.imageForResult(source, 20, palette, true); got != decoded {
		t.Fatal("selecting a remote icon started a new decode")
	}
	if len(app.imageStore.imageRequested) != 0 {
		t.Fatalf("selection requested another image load: %+v", app.imageStore.imageRequested)
	}

	plain := woxImage{ImageType: "svg", ImageData: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><path fill="#111111" d="M0 0h10v10H0z"/></svg>`}
	plainKey, _, _ := imageAppearanceCacheKey(plain, nil, 20, 20, palette.isDark(), nil)
	plainImage := &woxui.Image{Width: 20, Height: 20}
	app.imageStore.images[plainKey] = plainImage
	if app.imageForResult(plain, 20, palette, true) != plainImage {
		t.Fatal("fixed-color SVG was keyed by the selected row color")
	}

	path := filepath.Join(t.TempDir(), "icon.svg")
	if err := os.WriteFile(path, []byte(`<svg xmlns="http://www.w3.org/2000/svg"><path fill="#111" d="M0 0h1v1H0z"/></svg>`), 0644); err != nil {
		t.Fatal(err)
	}
	fileIcon := woxImage{ImageType: "absolute", ImageData: path}
	fileKey, _, _ := imageAppearanceCacheKey(fileIcon, nil, 20, 20, palette.isDark(), nil)
	fileImage := &woxui.Image{Width: 20, Height: 20}
	app.imageStore.images[fileKey] = fileImage
	if app.imageForResult(fileIcon, 20, palette, true) != fileImage {
		t.Fatal("on-disk SVG without the theme variable was redecoded for selection")
	}
}

// TestResultIconKeepsPreviousBitmapWhileReplacementDecodes verifies that an
// UpdateResult icon swap does not blank the row before the new bitmap exists.
func TestResultIconKeepsPreviousBitmapWhileReplacementDecodes(t *testing.T) {
	palette := defaultPalette()
	app := bindTestApp(&App{
		appearance: appearanceController{palette: palette},
		imageStore: imageStore{
			images:         map[string]*woxui.Image{},
			imageRequested: map[string]string{},
			imageLastUsed:  map[string]uint64{},
			imageErrors:    map[string]string{},
		},
	})
	current := woxImage{ImageType: "svg", ImageData: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10" fill="#111111"/></svg>`}
	next := woxImage{ImageType: "svg", ImageData: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10" fill="#222222"/></svg>`}
	currentImage := &woxui.Image{Width: 20, Height: 20}
	nextImage := &woxui.Image{Width: 20, Height: 20}
	currentKey, _, _ := imageAppearanceCacheKey(current, nil, 20, 20, palette.isDark(), nil)
	nextKey, _, _ := imageAppearanceCacheKey(next, nil, 20, 20, palette.isDark(), nil)
	app.imageStore.images[currentKey] = currentImage

	if got := app.imageForResultRow("status", current, 20, palette, false); got != currentImage {
		t.Fatal("decoded icon was not shown")
	}
	// The replacement is already in flight and has no bitmap yet.
	app.imageStore.imageRequested[nextKey] = next.ImageData
	if got := app.imageForResultRow("status", next, 20, palette, false); got != currentImage {
		t.Fatal("in-flight replacement cleared the visible icon")
	}
	if got := app.imageForResultRow("other", next, 20, palette, false); got != nil {
		t.Fatal("another result reused the retained icon")
	}
	if got := app.imageForResultRow("", next, 20, palette, false); got != nil {
		t.Fatal("an empty result id reused a retained icon")
	}
	app.imageStore.imageErrors[nextKey] = "decode failed"
	if got := app.imageForResultRow("status", next, 20, palette, false); got != currentImage {
		t.Fatal("decode failure cleared the visible icon")
	}

	app.imageStore.images[nextKey] = nextImage
	if got := app.imageForResultRow("status", next, 20, palette, false); got != nextImage {
		t.Fatal("decoded replacement was not shown")
	}
	if got := app.imageForResultRow("status", woxImage{}, 20, palette, false); got != nil {
		t.Fatal("cleared icon kept the previous bitmap")
	}
	delete(app.imageStore.images, nextKey)
	if got := app.imageForResultRow("status", next, 20, palette, false); got != nil {
		t.Fatal("cleared icon was restored while its replacement was still decoding")
	}

	app.resultList.retainedResultIcons = map[string]*woxui.Image{"stay": currentImage, "gone": nextImage}
	app.resultList.pruneRetainedResultIcons([]queryResult{{ID: "stay"}, {ID: "group", IsGroup: true}}, 1)
	if app.resultList.retainedResultIcons["stay"] != currentImage {
		t.Fatal("prune dropped a result that is still listed")
	}
	if _, ok := app.resultList.retainedResultIcons["gone"]; ok {
		t.Fatal("prune kept a result that left the list")
	}
	app.resultList.retainedResultIcons["later"] = nextImage
	app.resultList.pruneRetainedResultIcons([]queryResult{{ID: "stay"}}, 1)
	if app.resultList.retainedResultIcons["later"] != nextImage {
		t.Fatal("prune scanned the same result revision again")
	}
}

// TestPinnedPreviewDoesNotEvictChrome covers the repeated Glance/menu reload loop.
func TestPinnedPreviewDoesNotEvictChrome(t *testing.T) {
	app := bindTestApp(&App{
		imageStore: imageStore{
			images:        map[string]*woxui.Image{},
			imageLastUsed: map[string]uint64{},
			imageViewport: map[string]struct{}{"preview": {}},
		},
	})
	icon := &woxui.Image{Width: 36, Height: 36}
	app.imageStore.insertImageLocked("glance", icon)
	app.imageStore.insertImageLocked("menu", icon)
	app.imageStore.insertImageLocked("preview", &woxui.Image{Width: 4096, Height: 4096})
	for round := 0; round < 3; round++ {
		for _, key := range []string{"glance", "menu"} {
			app.imageStore.imageUseSequence++
			app.imageStore.imageLastUsed[key] = app.imageStore.imageUseSequence
			app.imageStore.insertImageLocked(key, icon)
			if app.imageStore.images["glance"] != icon || app.imageStore.images["menu"] != icon {
				t.Fatalf("round %d: storing %s evicted static chrome", round, key)
			}
		}
	}
	app.imageStore.releaseViewportImageKey("preview")
	if app.imageStore.images["preview"] != nil || len(app.imageStore.imageViewport) != 0 {
		t.Fatal("inactive oversized preview remained cached or pinned")
	}
	if app.imageStore.images["glance"] != icon || app.imageStore.images["menu"] != icon || app.imageStore.imageCacheSize != 2*imageCacheBytes(icon) {
		t.Fatal("releasing preview discarded chrome or miscounted bytes")
	}
}

func TestFailedPreviewCanRetryAfterRelease(t *testing.T) {
	store := imageStore{
		imageViewport:  map[string]struct{}{"preview": {}},
		imageRequested: map[string]string{"preview": "photo.jpg"},
		imageErrors:    map[string]string{"preview": "cloud provider unavailable"},
	}
	store.releaseViewportImageKey("preview")
	if _, requested := store.imageRequested["preview"]; requested || store.imageErrors["preview"] != "" {
		t.Fatal("failed preview remained cached after release")
	}
}

// TestPinnedPreviewKeepsOrdinaryCacheBounded ensures the budget exemption does not disable LRU limits.
func TestPinnedPreviewKeepsOrdinaryCacheBounded(t *testing.T) {
	app := bindTestApp(&App{
		imageStore: imageStore{
			images:        map[string]*woxui.Image{},
			imageLastUsed: map[string]uint64{},
			imageViewport: map[string]struct{}{"preview": {}},
		},
	})
	app.imageStore.insertImageLocked("preview", &woxui.Image{Width: 4096, Height: 4096})
	for i := 0; i < launcherImageCacheLimit+8; i++ {
		key := fmt.Sprintf("icon-%d", i)
		app.imageStore.imageLastUsed[key] = uint64(i + 1)
		app.imageStore.insertImageLocked(key, &woxui.Image{Width: 1, Height: 1})
	}
	if len(app.imageStore.images) != launcherImageCacheLimit+1 || app.imageStore.images["icon-0"] != nil || app.imageStore.images["preview"] == nil {
		t.Fatal("ordinary item limit or pinned preview ownership was lost")
	}
	for i := 0; i < 4; i++ {
		key := fmt.Sprintf("large-%d", i)
		app.imageStore.imageLastUsed[key] = uint64(launcherImageCacheLimit + 100 + i)
		app.imageStore.insertImageLocked(key, &woxui.Image{Width: 2048, Height: 2048})
	}
	if got := app.imageStore.imageCacheSize - imageCacheBytes(app.imageStore.images["preview"]); got > launcherImageCacheMaxBytes {
		t.Fatalf("ordinary cache uses %d bytes, limit %d", got, launcherImageCacheMaxBytes)
	}
}

// TestPreviewImageRebuildKeepsOversizePin prevents redraws from unpinning and reloading the same picture.
func TestPreviewImageRebuildKeepsOversizePin(t *testing.T) {
	source := woxImage{ImageType: "absolute", ImageData: "/tmp/pinned-preview.png"}
	size := previewImageRequestSize(400, 300, 2)
	key, _, _ := imageAppearanceCacheKey(source, nil, size, size, false, nil)
	picture := &woxui.Image{Width: 4096, Height: 4096}
	app := bindTestApp(&App{
		appearance: appearanceController{palette: uiPalette{background: woxui.Color{R: 255, G: 255, B: 255, A: 255}}},
		imageStore: imageStore{
			images:        map[string]*woxui.Image{},
			imageLastUsed: map[string]uint64{},
			imageViewport: map[string]struct{}{key: {}},
		},
		previews: previewController{pinnedPreview: viewportPreviewPin{source: source, size: size, key: key}},
	})
	app.imageStore.insertImageLocked(key, picture)
	for i := 0; i < 3; i++ {
		app.previews.buildPreviewImage(source, source, app.appearance.palette, 400, 300, 2)
		if app.imageStore.images[key] != picture || !app.imageStore.imageViewportPinned(key) {
			t.Fatal("unchanged image was released during rebuild")
		}
	}
	if len(app.imageStore.imageRequested) != 0 {
		t.Fatal("cached preview scheduled a duplicate decode")
	}
}

type mockAbsoluteImageResolver struct {
	resolveFn func(context.Context, common.WoxImage) (common.WoxImage, error)
}

func (m *mockAbsoluteImageResolver) LoadLazyResultImage(context.Context, string, string) (common.WoxImage, error) {
	return common.WoxImage{}, errors.New("unused")
}

func (m *mockAbsoluteImageResolver) ResolveImage(ctx context.Context, _ string, source common.WoxImage, _ int) (common.WoxImage, error) {
	return m.resolveFn(ctx, source)
}

// Run image loading synchronously while exercising the production cache and error paths.
func newResolverTestStore(resolver imageResolver) imageStore {
	return imageStore{
		isDestroyed:          func() bool { return false },
		services:             resolver,
		lifecycleCtx:         context.Background(),
		runOnUI:              func(_ string, fn func()) error { fn(); return nil },
		invalidateAllWindows: func() {},
		images:               map[string]*woxui.Image{},
		imageRequested:       map[string]string{},
		imageLastUsed:        map[string]uint64{},
		imageErrors:          map[string]string{},
	}
}

// URL sources are decoded and resized from the original file in the requesting process.
func TestRemoteImageUsesLocalRasterAtRequestedSize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cached.png")
	src := image.NewNRGBA(image.Rect(0, 0, 180, 90))
	for i := 0; i < len(src.Pix); i += 4 {
		src.Pix[i], src.Pix[i+3] = 255, 128
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	store := newResolverTestStore(&mockAbsoluteImageResolver{resolveFn: func(context.Context, common.WoxImage) (common.WoxImage, error) {
		return common.NewWoxImageAbsolutePath(path), nil
	}})
	for _, tc := range []struct {
		size, width, height int
		template            string
		pixel               color.RGBA
	}{
		{60, 60, 30, "", color.RGBA{R: 128, A: 128}},
		{120, 120, 60, "#00ff00", color.RGBA{G: 128, A: 128}},
		{360, 180, 90, "", color.RGBA{R: 128, A: 128}},
	} {
		source := woxImage{ImageType: "url", ImageData: "https://example.invalid/preview.png", TemplateColor: tc.template}
		key, _, _ := imageAppearanceCacheKey(source, nil, tc.size, tc.size, false, nil)
		store.loadImage(key, source, nil, tc.size, tc.size, false, nil)
		img := store.images[key]
		if img == nil {
			t.Fatalf("load at %d: %s", tc.size, store.imageErrors[key])
		}
		if img.Width != tc.width || img.Height != tc.height || img.RGBAAt(0, 0) != tc.pixel {
			t.Fatalf("size %d: got %dx%d pixel %+v", tc.size, img.Width, img.Height, img.RGBAAt(0, 0))
		}
	}
}

// A cache filename may not identify a GIF. Keep both frames when sizing URL artwork.
func TestRemoteImagePreservesAnimationFromCache(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cached.png")
	if err := os.WriteFile(path, launcherTestGIFBytes(t), 0o600); err != nil {
		t.Fatal(err)
	}
	store := newResolverTestStore(&mockAbsoluteImageResolver{resolveFn: func(context.Context, common.WoxImage) (common.WoxImage, error) {
		return common.NewWoxImageAbsolutePath(path), nil
	}})
	source := woxImage{ImageType: "url", ImageData: "https://example.invalid/preview"}
	key, _, _ := imageAppearanceCacheKey(source, nil, 4, 4, false, nil)
	store.loadImage(key, source, nil, 4, 4, false, nil)
	if img := store.images[key]; img == nil || !img.IsAnimated() {
		t.Fatalf("lost animated GIF on cache load: %s", store.imageErrors[key])
	}
}

func TestAbsoluteImageMaterializesViaResolveImageOnNotExist(t *testing.T) {
	var pngBuf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}

	// 1. Missing absolute image materialized via ResolveImage decodes and caches cleanly.
	materializedPath := filepath.Join(t.TempDir(), "cloud.png")
	store := newResolverTestStore(&mockAbsoluteImageResolver{
		resolveFn: func(_ context.Context, source common.WoxImage) (common.WoxImage, error) {
			if err := os.WriteFile(materializedPath, pngBuf.Bytes(), 0o600); err != nil {
				return common.WoxImage{}, err
			}
			return common.WoxImage{ImageType: common.WoxImageTypeAbsolutePath, ImageData: source.ImageData}, nil
		},
	})
	src := woxImage{ImageType: "absolute", ImageData: materializedPath}
	key, _, _ := imageAppearanceCacheKey(src, nil, 256, 256, false, nil)
	store.loadImage(key, src, nil, 256, 256, false, nil)
	if store.images[key] == nil || store.imageErrors[key] != "" {
		t.Fatalf("expected materialized image cached without error, got img=%v err=%q", store.images[key], store.imageErrors[key])
	}

	// 2. Missing absolute image where ResolveImage returns os.ErrNotExist stores error cleanly.
	missingSrc := woxImage{ImageType: "absolute", ImageData: filepath.Join(t.TempDir(), "missing.png")}
	missingKey, _, _ := imageAppearanceCacheKey(missingSrc, nil, 256, 256, false, nil)
	storeNotExist := newResolverTestStore(&mockAbsoluteImageResolver{
		resolveFn: func(context.Context, common.WoxImage) (common.WoxImage, error) {
			return common.WoxImage{}, os.ErrNotExist
		},
	})
	storeNotExist.loadImage(missingKey, missingSrc, nil, 256, 256, false, nil)
	if storeNotExist.images[missingKey] != nil || storeNotExist.imageErrors[missingKey] == "" {
		t.Fatalf("expected error stored for missing image, got img=%v err=%q", storeNotExist.images[missingKey], storeNotExist.imageErrors[missingKey])
	}

	// 3. Transient download error stores error and retries after releaseViewportImageKey.
	attempts := 0
	transientPath := filepath.Join(t.TempDir(), "retry.png")
	transientSrc := woxImage{ImageType: "absolute", ImageData: transientPath}
	transientKey, _, _ := imageAppearanceCacheKey(transientSrc, nil, 256, 256, false, nil)
	storeRetry := newResolverTestStore(&mockAbsoluteImageResolver{
		resolveFn: func(_ context.Context, source common.WoxImage) (common.WoxImage, error) {
			attempts++
			if attempts == 1 {
				return common.WoxImage{}, errors.New("temporary network failure")
			}
			if err := os.WriteFile(transientPath, pngBuf.Bytes(), 0o600); err != nil {
				return common.WoxImage{}, err
			}
			return common.WoxImage{ImageType: common.WoxImageTypeAbsolutePath, ImageData: source.ImageData}, nil
		},
	})
	storeRetry.imageViewport = map[string]struct{}{transientKey: {}}
	storeRetry.imageRequested[transientKey] = transientSrc.ImageData
	storeRetry.loadImage(transientKey, transientSrc, nil, 256, 256, false, nil)
	if !strings.Contains(storeRetry.imageErrors[transientKey], "temporary network failure") {
		t.Fatalf("expected transient error stored, got %q", storeRetry.imageErrors[transientKey])
	}
	storeRetry.releaseViewportImageKey(transientKey)
	if storeRetry.imageErrors[transientKey] != "" {
		t.Fatalf("expected error cleared on viewport release, got %q", storeRetry.imageErrors[transientKey])
	}
	storeRetry.loadImage(transientKey, transientSrc, nil, 256, 256, false, nil)
	if storeRetry.images[transientKey] == nil || storeRetry.imageErrors[transientKey] != "" || attempts != 2 {
		t.Fatalf("expected retry to succeed on 2nd attempt, got img=%v err=%q attempts=%d", storeRetry.images[transientKey], storeRetry.imageErrors[transientKey], attempts)
	}
}

func TestAbsoluteImageMarksDownloadingWhileResolving(t *testing.T) {
	var pngBuf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{G: 255, A: 255})
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}

	entered := make(chan struct{})
	release := make(chan struct{})
	done := make(chan struct{})
	path := filepath.Join(t.TempDir(), "inflight.png")
	src := woxImage{ImageType: "absolute", ImageData: path}
	key, _, _ := imageAppearanceCacheKey(src, nil, 256, 256, false, nil)

	store := imageStore{
		isDestroyed:          func() bool { return false },
		lifecycleCtx:         context.Background(),
		runOnUI:              func(_ string, fn func()) error { fn(); return nil },
		invalidateAllWindows: func() {},
		images:               map[string]*woxui.Image{},
		imageRequested:       map[string]string{},
		imageLastUsed:        map[string]uint64{},
		imageErrors:          map[string]string{},
		imageDownloading:     map[string]bool{},
		services: &mockAbsoluteImageResolver{
			resolveFn: func(_ context.Context, source common.WoxImage) (common.WoxImage, error) {
				close(entered)
				<-release
				if err := os.WriteFile(path, pngBuf.Bytes(), 0o600); err != nil {
					return common.WoxImage{}, err
				}
				return common.WoxImage{ImageType: common.WoxImageTypeAbsolutePath, ImageData: source.ImageData}, nil
			},
		},
	}

	go func() {
		store.loadImage(key, src, nil, 256, 256, false, nil)
		close(done)
	}()

	<-entered
	store.imageMu.RLock()
	downloadingDuring := store.imageDownloading[key]
	store.imageMu.RUnlock()
	if !downloadingDuring {
		t.Fatal("expected imageDownloading[key] to be true while ResolveImage is in flight")
	}

	close(release)
	<-done
	store.imageMu.RLock()
	downloadingAfter := store.imageDownloading[key]
	cached := store.images[key]
	store.imageMu.RUnlock()
	if downloadingAfter {
		t.Fatal("expected imageDownloading[key] to be false after completion")
	}
	if cached == nil {
		t.Fatal("expected decoded image cached after completion")
	}
}

func TestIsBase64SVGImageDataChecksHeaderOnly(t *testing.T) {
	if !common.IsSVGDataURI("data:image/svg+xml;base64,PHN2Zz48L3N2Zz4=") {
		t.Fatal("expected svg data uri to match")
	}
	if !common.IsSVGDataURI("DATA:IMAGE/SVG+XML;BASE64,PHN2Zz48L3N2Zz4=") {
		t.Fatal("expected uppercase svg data uri to match")
	}
	if common.IsSVGDataURI("data:image/png;base64,image/svg+xml") {
		t.Fatal("expected png payload containing svg text after comma not to match")
	}
	if common.IsSVGDataURI("data:image/png;base64," + strings.Repeat("A", 200)) {
		t.Fatal("expected png data uri not to match")
	}
}

func TestImageKeyMatchesSHA256HexDigest(t *testing.T) {
	src := woxImage{ImageType: "base64", ImageData: "data:image/png;base64,iVBORw0KGgo="}
	want := fmt.Sprintf("%x", sha256.Sum256([]byte(src.ImageType+"\x00"+src.ImageData)))
	got := imageKey(src)
	if got != want {
		t.Fatalf("imageKey = %q, want %q", got, want)
	}
	keyA, varA, darkA := imageAppearanceCacheKey(src, nil, 24, 24, true, nil)
	keyB, varB, darkB := imageAppearanceCacheKeyWithBase(src, got, nil, 24, 24, true, nil)
	if keyA != keyB || varA != varB || darkA != darkB {
		t.Fatalf("precomputed key mismatch: (%q,%q,%v) vs (%q,%q,%v)", keyA, varA, darkA, keyB, varB, darkB)
	}
}

// TestTemplatePaintKeepsAlphaAndCacheIsolation exercises two rows sharing
// one asset, including the precomputed cache key used by lazy images.
func TestTemplatePaintKeepsAlphaAndCacheIsolation(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(0, 0, color.NRGBA{B: 255, A: 128})
	var data bytes.Buffer
	if err := png.Encode(&data, src); err != nil {
		t.Fatal(err)
	}
	source := fromCoreImage(common.WoxImage{ImageType: "base64", ImageData: base64.StdEncoding.EncodeToString(data.Bytes())})
	keys := map[string]bool{}
	variants := map[string]bool{}
	for paint, want := range map[string]color.RGBA{
		"": {B: 128, A: 128}, "#00ff00": {G: 128, A: 128}, "#ff000080": {R: 64, A: 64},
	} {
		source.TemplateColor = paint
		key, variant, _ := imageAppearanceCacheKeyWithBase(source, "shared", nil, 24, 24, true, nil)
		if keys[key] || variants[variant] {
			t.Fatalf("shared paint cache for %q", paint)
		}
		keys[key], variants[variant] = true, true
		img, err := decodeWoxImageWithTintDimensions(source, nil, 24, 24, true, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := img.RGBAAt(0, 0); got != want || img.RGBAAt(1, 0).A != 0 {
			t.Errorf("paint %q got %v want %v", paint, got, want)
		}
	}
}

// TestResultIconGrayscale isolates the filtered cache from previews and unfiltered themes.
func TestResultIconGrayscale(t *testing.T) {
	applied := make(chan func(), 4)
	app := bindTestApp(&App{
		imageStore: imageStore{
			images: map[string]*woxui.Image{}, imageRequested: map[string]string{},
			imageLastUsed: map[string]uint64{}, imageErrors: map[string]string{},
		},
		uiCall: func(fn func()) error { applied <- fn; return nil },
	})
	source := woxImage{ImageType: "svg", ImageData: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20"><rect width="20" height="20" fill="#ff0000"/></svg>`}
	load := func(p uiPalette, selected bool) *woxui.Image {
		if img := app.imageForResult(source, 20, p, selected); img != nil {
			return img
		}
		select {
		case apply := <-applied:
			apply()
		case <-time.After(5 * time.Second):
			t.Fatal("icon decode timed out")
		}
		img := app.imageForResult(source, 20, p, selected)
		if img == nil {
			t.Fatal("decoded image missing")
		}
		return img
	}
	normal := defaultPalette()
	var profile common.Theme
	if err := json.Unmarshal([]byte(`{"SchemaVersion":3,"ThemeName":"Sample","ThemeId":"test","Base":{"BackgroundColor":"#eeeeee","TextColor":"#222222","AccentColor":"#aaaaaa"},"Components":{"ResultItem":{"States":{"Active":{"IconColor":"#171717"}}}},"Effects":{"Regions":{"Results":{"Roles":{"Icon":{"Saturation":0}}}}}}`), &profile); err != nil {
		t.Fatal(err)
	}
	gray := paletteForTheme(fromCoreTheme(profile))
	filter := gray.effects.DemoFilter("Results")
	original := load(normal, false)
	filtered := filter.Image("Icon", load(gray, true))
	c := filtered.RGBAAt(10, 10)
	if c.R != c.G || c.G != c.B || c.A != 255 || c.R == 0 || c.R == 255 {
		t.Fatalf("gray red = %v", c)
	}
	if filter.Image("Icon", load(gray, false)) != filtered || gray.effects.DemoFilter("Preview").Image("Icon", original) != original || load(normal, true) != original || original.RGBAAt(10, 10).R != 255 || original.RGBAAt(10, 10).G != 0 {
		t.Fatal("selection or color mode polluted the icon cache")
	}
	source.ImageData = strings.Replace(source.ImageData, "#ff0000", "var(--wox-theme-icon-color)", 1)
	if got := load(gray, true).RGBAAt(10, 10); got.R != 23 || got.G != 23 || got.B != 23 {
		t.Fatalf("selected theme glyph = %v", got)
	}
}
