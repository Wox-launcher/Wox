//go:build windows

package window

import (
	"image"
	"testing"

	"wox/ui/runtime/internal/graphics"
)

// A raster sized for fractional DPI may land one pixel narrower as it
// scrolls. Preserve exact stripes at 1:1 and interpolate the fractional edge.
func TestWindowsDisplaySizedImageSampling(t *testing.T) {
	_, draw := windowsTransformTarget(t, 80, 40)
	src := image.NewRGBA(image.Rect(0, 0, 64, 32))
	for i := 0; i < len(src.Pix); i += 4 {
		src.Pix[i], src.Pix[i+3] = byte(i/4%2)*255, 255
	}
	img, err := NewImage(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, scale := range []float32{1, 1.25, 2.5, 1.5, 1} {
		for _, width := range []float32{64, 63} {
			d := &DisplayList{RasterScale: scale}
			d.DrawImage(img, Rect{X: 2.1 / scale, Width: width / scale, Height: 32 / scale})
			frame := draw(d, scale)
			for x := 0; x < int(width); x++ {
				want := int((float32(x) + 0.5) * (64 - width) / width * 255)
				if x%2 == 1 {
					want = 255 - want
				}
				if got := int(frame.RGBAAt(2+x, 12).R); got < want-2 || got > want+2 {
					t.Fatalf("scale %g, width %g, pixel %d: red = %d, want %d", scale, width, x, got, want)
				}
			}
		}
	}
}

// TestWindowsSceneImageCache keeps several large atlases and the former medium-size gap warm.
func TestWindowsSceneImageCache(t *testing.T) {
	r, err := newWindowsOffscreenRenderer(64, 64)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.destroy)
	d := &DisplayList{}
	var bytes int64
	for _, size := range []image.Point{{128, 128}, {1024, 512}, {1536, 1024}, {1774, 887}, {1254, 1254}} {
		bitmap, err := NewImage(image.NewRGBA(image.Rect(0, 0, size.X, size.Y)))
		if err != nil {
			t.Fatal(err)
		}
		bytes += int64(size.X * size.Y * 4)
		d.DrawImage(bitmap, Rect{Width: 64, Height: 64})
	}
	for frame := 0; frame < 120; frame++ {
		if err := r.render(d, 1.5); err != nil {
			t.Fatal(err)
		}
		stats := r.resourceStats()
		wantUploads, wantHits := 0, 5
		if frame == 0 {
			wantUploads, wantHits = 5, 0
		}
		if stats.ImageUploads != wantUploads || stats.CacheHits != wantHits || stats.ResidentBytes != bytes {
			t.Fatalf("frame %d: %+v, want uploads=%d hits=%d bytes=%d", frame, stats, wantUploads, wantHits, bytes)
		}
	}
	if err := r.clearImageCache(); err != nil {
		t.Fatal(err)
	}
	if r.residentBytes() != 0 {
		t.Fatal("clearing cache retained scene textures")
	}
	if err := r.render(d, 2); err != nil {
		t.Fatal(err)
	}
	if r.resourceStats().ImageUploads != 5 {
		t.Fatal("cleared cache did not recreate textures")
	}
}

// TestWindowsImageCacheBudget ensures eviction stays bounded and preserves same-frame reuse.
func TestWindowsImageCacheBudget(t *testing.T) {
	r, err := newWindowsOffscreenRenderer(32, 32)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.destroy)
	d := &DisplayList{}
	var first *Image
	for i := 0; i < 12; i++ {
		bitmap, err := NewImage(image.NewRGBA(image.Rect(0, 0, 1024, 1024)))
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = bitmap
		}
		d.DrawImage(bitmap, Rect{Width: 32, Height: 32})
	}
	d.DrawImage(first, Rect{Width: 32, Height: 32})
	if err := r.render(d, 1); err != nil {
		t.Fatal(err)
	}
	stats := r.resourceStats()
	if stats.ImageUploads != 12 || stats.CacheHits != 1 || stats.CacheEvictions != 4 || stats.ResidentBytes != 32*1024*1024 {
		t.Fatalf("unexpected bounded cache activity: %+v", stats)
	}
}

// Idle trimming may discard blur scratch without changing the presented image.
func TestWindowsIdleBlurStorage(t *testing.T) {
	r, draw := windowsTransformTarget(t, 960, 600)
	var d DisplayList
	d.Clear(Color{B: 255, A: 255})
	d.FloatingMaterial(Rect{Width: 960, Height: 600}, 0, Color{}, Color{})
	draw(&d, 1)
	if !r.hasIdleResources() || r.residentBytes() != 960*600*4 {
		t.Fatalf("missing scratch: %d", r.residentBytes())
	}
	if err := r.releaseIdleResources(); err != nil {
		t.Fatal(err)
	}
	if r.hasIdleResources() || r.residentBytes() != 0 {
		t.Fatalf("retained scratch: %d", r.residentBytes())
	}
	draw(&d, 1)
	if !r.hasIdleResources() {
		t.Fatal("failed to recreate blur bitmap")
	}
}

// TestWindowsLargeImageCache retains up to two oversized screenshot bitmaps across frames without
// evicting normal textures or re-uploading every frame.
func TestWindowsLargeImageCache(t *testing.T) {
	r, err := newWindowsOffscreenRenderer(64, 64)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.destroy)

	const width, height = 4096, 2160
	const largeBytes = int64(width * height * 4)
	first, err := NewImage(image.NewRGBA(image.Rect(0, 0, width, height)))
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewImage(image.NewRGBA(image.Rect(0, 0, width, height)))
	if err != nil {
		t.Fatal(err)
	}
	third, err := NewImage(image.NewRGBA(image.Rect(0, 0, width, height)))
	if err != nil {
		t.Fatal(err)
	}

	d := &DisplayList{}
	d.DrawImage(first, Rect{Width: 64, Height: 64})
	d.DrawImage(second, Rect{Width: 64, Height: 64})
	if err := r.render(d, 1); err != nil {
		t.Fatal(err)
	}
	stats := r.resourceStats()
	if stats.ImageUploads != 2 || stats.CacheHits != 0 || stats.ResidentBytes != 2*largeBytes {
		t.Fatalf("frame 0: %+v, want uploads=2 hits=0 bytes=%d", stats, 2*largeBytes)
	}

	if err := r.render(d, 1); err != nil {
		t.Fatal(err)
	}
	stats = r.resourceStats()
	if stats.ImageUploads != 0 || stats.CacheHits != 2 || stats.ResidentBytes != 2*largeBytes {
		t.Fatalf("frame 1: %+v, want uploads=0 hits=2 bytes=%d", stats, 2*largeBytes)
	}

	d2 := &DisplayList{}
	d2.DrawImage(third, Rect{Width: 64, Height: 64})
	if err := r.render(d2, 1); err != nil {
		t.Fatal(err)
	}
	stats = r.resourceStats()
	if stats.ImageUploads != 1 || stats.CacheEvictions != 1 || stats.ResidentBytes != 2*largeBytes {
		t.Fatalf("frame 2: %+v, want uploads=1 evictions=1 bytes=%d", stats, 2*largeBytes)
	}

	// The complete third frame retired only the second image. A partial frame
	// cannot retire the third, and a partial hit protects the second again.
	partial := &DisplayList{}
	partial.SetNativeDamage(Rect{Width: 16, Height: 16})
	partial.DrawImage(second, Rect{Width: 64, Height: 64})
	if err := r.render(partial, 1); err != nil {
		t.Fatal(err)
	}
	if err := r.releaseIdleResources(); err != nil {
		t.Fatal(err)
	}
	if r.residentBytes() != 2*largeBytes {
		t.Fatal("partial redraw retired a live preview")
	}
	if err := r.render(d2, 1); err != nil {
		t.Fatal(err)
	}
	if !r.hasIdleResources() {
		t.Fatal("missing preview retirement")
	}
	if err := r.releaseIdleResources(); err != nil {
		t.Fatal(err)
	}
	if r.residentBytes() != largeBytes || r.hasIdleResources() {
		t.Fatal("idle trim should keep only the visible preview")
	}
	if err := r.render(d2, 1); err != nil {
		t.Fatal(err)
	}
	if r.resourceStats().CacheHits != 1 {
		t.Fatal("lost visible preview")
	}
	if err := r.clearImageCache(); err != nil {
		t.Fatal(err)
	}
	if r.residentBytes() != 0 {
		t.Fatalf("clearing cache retained large image: %d", r.residentBytes())
	}
}

// Replacing an uploaded pose must not overwrite earlier draws in the same
// frame. Retained display lists can also outlive any native upload.
func TestWindowsTransientBitmapReuse(t *testing.T) {
	r, draw := windowsTransformTarget(t, 32, 8)
	pose := func(g byte, transient bool) *Image {
		t.Helper()
		pixels := image.NewRGBA(image.Rect(0, 0, 8, 8))
		for i := 0; i < len(pixels.Pix); i += 4 {
			pixels.Pix[i+1], pixels.Pix[i+3] = g, 255
		}
		pack := graphics.NewSupersampledRGBA
		if transient {
			pack = graphics.NewSupersampledFrameRGBA
		}
		img, err := pack(pixels)
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	still := pose(55, false)
	scene := func(g byte) *DisplayList {
		a, b := pose(g, true), pose(255-g, true)
		list := &DisplayList{}
		for i, img := range []*Image{a, b, a, still} {
			list.DrawImage(img, Rect{X: float32(i * 8), Width: 8, Height: 8})
		}
		return list
	}
	original := scene(80)
	check := func(list *DisplayList, g byte, creates, uploads int) {
		t.Helper()
		frame := draw(list, 1)
		for i, want := range []byte{g, 255 - g, g, 55} {
			if got := frame.RGBAAt(i*8+4, 4).G; got != want {
				t.Fatalf("draw %d: green %d, want %d", i, got, want)
			}
		}
		stats := r.resourceStats()
		if stats.ImageCreates != creates || stats.ImageUploads != uploads || stats.ResidentBytes != 3*8*8*4 {
			t.Fatalf("creates=%d uploads=%d, got %+v", creates, uploads, stats)
		}
	}
	check(original, 80, 3, 3)
	check(original, 80, 0, 0)
	for i := range 140 {
		check(scene(byte(i)), byte(i), 0, 2)
	}
	check(original, 80, 0, 2)
	if err := r.clearImageCache(); err != nil || r.residentBytes() != 0 {
		t.Fatalf("clear returned %v, retained %d bytes", err, r.residentBytes())
	}
	check(original, 80, 3, 3)
}
