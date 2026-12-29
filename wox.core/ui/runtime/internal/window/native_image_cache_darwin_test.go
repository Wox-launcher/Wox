//go:build darwin

package window

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"testing"

	"wox/ui/runtime/internal/graphics"
)

// A sprite must have the same edge filtering as its standalone source, even when
// neighboring tiles are opaque and the destination falls between device pixels.
func TestDarwinAtlasMatchesStandaloneImage(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 1536, 48))
	for y := 0; y < 48; y++ {
		for x := 0; x < 1536; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: uint8(255 * (x % 2)), B: uint8(y * 5), A: uint8(255 - (x+y)%7*40)})
		}
	}
	atlas, err := NewImage(src)
	if err != nil {
		t.Fatal(err)
	}
	_, draw := nativeTransformTarget(t, 128, 128)
	for _, tile := range []image.Rectangle{image.Rect(0, 0, 24, 24), image.Rect(480, 0, 504, 24), image.Rect(1512, 24, 1536, 48)} {
		sprite, err := NewImage(src.SubImage(tile))
		if err != nil {
			t.Fatal(err)
		}
		region := Rect{X: float32(tile.Min.X), Y: float32(tile.Min.Y), Width: 24, Height: 24}
		for _, scale := range []float32{1, 1.25, 1.5, 2, 2.5} {
			for _, size := range []float32{3.75, 11, 24, 36.5} {
				dst := Rect{X: 5.25, Y: 7.125, Width: size, Height: size}
				var actual, reference DisplayList
				actual.DrawRoundedImageRegion(atlas, region, dst, 1.5)
				reference.DrawRoundedImageRegion(sprite, Rect{Width: 24, Height: 24}, dst, 1.5)
				if !bytes.Equal(draw(&actual, scale).Pix, draw(&reference, scale).Pix) {
					t.Fatalf("tile %v differs from standalone sprite at scale %g, size %g", tile, scale, size)
				}
			}
		}
	}
}

// Packed entries share the normal cache budget. Fractional samples still need
// the original atlas and must not collide with a packed entry at the origin.
func TestDarwinAtlasCacheKeysAndBytes(t *testing.T) {
	atlas, err := NewImage(image.NewRGBA(image.Rect(0, 0, 1536, 48)))
	if err != nil {
		t.Fatal(err)
	}
	target, err := newDarwinOffscreenTarget(128, 128)
	if err != nil {
		t.Fatal(err)
	}
	defer target.destroy()
	dst := Rect{Width: 10, Height: 10}
	var d DisplayList
	for _, x := range []float32{0, 24, 0} {
		d.DrawImageRegion(atlas, Rect{X: x, Width: 24, Height: 24}, dst)
	}
	if _, err := target.render(&d, 2); err != nil {
		t.Fatal(err)
	}
	if stats := target.resourceStats(); stats.ImageCreates != 2 || stats.CacheHits != 1 || stats.ResidentBytes != 2*24*24*4 {
		t.Fatalf("unexpected sprite cache usage: %+v", stats)
	}
	var fractional DisplayList
	fractional.DrawImageRegion(atlas, Rect{X: 0.5, Width: 24, Height: 24}, dst)
	if _, err := target.render(&fractional, 1.25); err != nil {
		t.Fatal(err)
	}
	if stats := target.resourceStats(); stats.ResidentBytes != 1536*48*4+2*24*24*4 {
		t.Fatalf("fractional tile should use the original atlas: %+v", stats)
	}
	var mixed DisplayList
	mixed.DrawImage(atlas, dst)
	mixed.DrawImageRegion(atlas, Rect{Width: 24, Height: 24}, dst)
	if _, err := target.render(&mixed, 1.25); err != nil {
		t.Fatal(err)
	}
	if stats := target.resourceStats(); stats.ResidentBytes != 1536*48*4+2*24*24*4 {
		t.Fatalf("unexpected mixed cache usage: %+v", stats)
	}
}

// A hot atlas should survive a full frame of small sprites. Admitting a
// standalone image at capacity must still displace two least-recent tiles.
func TestDarwinAtlasCacheBudget(t *testing.T) {
	atlas, err := NewImage(image.NewRGBA(image.Rect(0, 0, 64*32, 32)))
	if err != nil {
		t.Fatal(err)
	}
	target, err := newDarwinOffscreenTarget(64, 64)
	if err != nil {
		t.Fatal(err)
	}
	defer target.destroy()
	dst := Rect{Width: 8, Height: 8}
	var tiles DisplayList
	for i := range 64 {
		tiles.DrawImageRegion(atlas, Rect{X: float32(i * 32), Width: 32, Height: 32}, dst)
	}
	for range 2 {
		if _, err := target.render(&tiles, 1); err != nil {
			t.Fatal(err)
		}
	}
	if stats := target.resourceStats(); stats.ImageCreates != 64 || stats.CacheHits != 64 || stats.CacheEvictions != 0 {
		t.Fatalf("small atlas tiles churned: %+v", stats)
	}
	var mixed DisplayList
	mixed.DrawImage(atlas, dst)
	mixed.DrawImageRegion(atlas, Rect{X: 64, Width: 32, Height: 32}, dst)
	if _, err := target.render(&mixed, 1); err != nil {
		t.Fatal(err)
	}
	if stats := target.resourceStats(); stats.CacheEvictions != 2 || stats.CacheHits != 65 || stats.ResidentBytes != (64+62)*4096 {
		t.Fatalf("unexpected mixed cache usage: %+v", stats)
	}
}

// Only small packed regions get extra capacity. Full images still obey both original limits.
func TestDarwinFullImageCacheLimits(t *testing.T) {
	for _, size := range []int{32, 512} {
		target, err := newDarwinOffscreenTarget(64, 64)
		if err != nil {
			t.Fatal(err)
		}
		defer target.destroy()
		limit := min(32, (8<<20)/(size*size*4))
		var d DisplayList
		for range limit + 1 {
			img, err := NewImage(image.NewRGBA(image.Rect(0, 0, size, size)))
			if err != nil {
				t.Fatal(err)
			}
			d.DrawImage(img, Rect{Width: 32, Height: 32})
		}
		if _, err := target.render(&d, 1); err != nil {
			t.Fatal(err)
		}
		if stats := target.resourceStats(); stats.CacheEvictions != 1 || stats.ResidentBytes != int64(limit*size*size*4) {
			t.Fatalf("size %d: unexpected full image usage: %+v", size, stats)
		}
	}
}

// A small source tile must stay independent of the oversized preview slot,
// including after the full atlas has qualified for repeated reuse.
func TestDarwinAtlasWithCachedPreview(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 1024, 512))
	src.SetRGBA(1023, 511, color.RGBA{G: 255, A: 255})
	atlas, err := NewImage(src)
	if err != nil {
		t.Fatal(err)
	}
	target, err := newDarwinOffscreenTarget(64, 64)
	if err != nil {
		t.Fatal(err)
	}
	defer target.destroy()
	dst := Rect{Width: 32, Height: 32}
	var full, tile DisplayList
	full.DrawImage(atlas, dst)
	tile.DrawImageRegion(atlas, Rect{X: 1023, Y: 511, Width: 1, Height: 1}, dst)
	for range 3 {
		if _, err := target.render(&full, 2); err != nil {
			t.Fatal(err)
		}
	}
	pixels, err := target.render(&tile, 2)
	if err != nil {
		t.Fatal(err)
	}
	if pixels[(32*64+32)*4+1] != 255 || target.resourceStats().ResidentBytes != 1024*512*4+4 {
		t.Fatal("bottom-right tile and full preview did not retain independent pixels")
	}
}

// Only an idle full repaint without the preview may evict its mapped pixels.
func TestDarwinPreviewRetirement(t *testing.T) {
	if result := testDarwinPreviewRetirement(); result != 0 {
		t.Fatalf("preview retirement failed at native checkpoint %d", result)
	}
}

func TestDarwinClearCachedImagesEmptiesCaches(t *testing.T) {
	target, err := newDarwinOffscreenTarget(64, 64)
	if err != nil {
		t.Fatal(err)
	}
	defer target.destroy()

	small, err := NewImage(image.NewRGBA(image.Rect(0, 0, 32, 32)))
	if err != nil {
		t.Fatal(err)
	}
	large, err := NewImage(image.NewRGBA(image.Rect(0, 0, 600, 600)))
	if err != nil {
		t.Fatal(err)
	}
	var d DisplayList
	d.DrawImage(small, Rect{Width: 32, Height: 32})
	d.DrawImage(large, Rect{Width: 64, Height: 64})
	for range 3 {
		if _, err := target.render(&d, 1); err != nil {
			t.Fatal(err)
		}
	}
	if got := target.resourceStats().ResidentBytes; got <= 0 {
		t.Fatalf("expected cached resident bytes > 0 before clear, got %d", got)
	}
	target.clearImageCache()
	if _, err := target.render(&DisplayList{}, 1); err != nil {
		t.Fatal(err)
	}
	if got := target.resourceStats().ResidentBytes; got != 0 {
		t.Fatalf("expected cached resident bytes == 0 after clear, got %d", got)
	}
}

func TestCachedCGImageOwnsNativePixels(t *testing.T) {
	if result := testCachedCGImageOwnsNativePixels(); result != 0 {
		t.Fatalf("cached CGImage still depended on the source buffer, status=%d", result)
	}
}

func TestLargeImageAdmissionRequiresCurrentCandidate(t *testing.T) {
	if result := testLargeImageAdmission(); result != 0 {
		t.Fatalf("large-image slot admission was not bound to the current candidate, status=%d", result)
	}
}

// BenchmarkDarwinAtlas includes native encoding and readback for a frame of
// downscaled sprites. Go allocation counts exclude Quartz.
func BenchmarkDarwinAtlas(b *testing.B) {
	src := image.NewRGBA(image.Rect(0, 0, 1536, 48))
	for i := range src.Pix {
		src.Pix[i] = uint8(i / 4)
	}
	atlas, err := NewImage(src)
	if err != nil {
		b.Fatal(err)
	}
	// Quartz can reuse a scaled atlas when only a few destination sizes repeat.
	for _, sizes := range []int{1, 13, 42} {
		b.Run(fmt.Sprintf("%d-sizes", sizes), func(b *testing.B) {
			target, err := newDarwinOffscreenTarget(320, 140)
			if err != nil {
				b.Fatal(err)
			}
			defer target.destroy()
			var d DisplayList
			for i := 0; i < 42; i++ {
				size := 1.75 + float32(i%sizes)*6.5/float32(sizes)
				d.DrawImageRegion(atlas,
					Rect{X: float32(i%12) * 24, Y: float32(i%2) * 24, Width: 24, Height: 24},
					Rect{X: float32(i%14)*11 + 0.25, Y: float32(i/14)*21 + 0.75, Width: size, Height: size})
			}
			for b.Loop() {
				if _, err := target.render(&d, 2); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportMetric(float64(target.resourceStats().ResidentBytes), "cached-B")
		})
	}
}

// A large image starts as borrowed RGBA and becomes owned BGRA on the third
// draw. A small atlas tile is owned immediately, even at the last source row.
func TestDarwinCachedPremultipliedChannels(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 768, 512))
	want := []byte{117, 77, 19, 135}
	for i := 0; i < len(src.Pix); i += 4 {
		copy(src.Pix[i:], want)
	}
	img, err := NewImage(src)
	if err != nil {
		t.Fatal(err)
	}
	target, err := newDarwinOffscreenTarget(48, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer target.destroy()
	var d DisplayList
	d.DrawImage(img, Rect{Width: 24, Height: 24})
	d.DrawImageRegion(img, Rect{X: 744, Y: 488, Width: 24, Height: 24}, Rect{X: 24, Width: 24, Height: 24})
	for i := range 4 {
		pixels, err := target.render(&d, 1)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range []int{12, 36} {
			pos := (12*48 + x) * 4
			if got := pixels[pos : pos+4]; !bytes.Equal(got, want) {
				t.Fatalf("draw %d x=%d: got RGBA %v, want %v", i, x, got, want)
			}
		}
	}
}

// Animated poses can outnumber all cache slots in one frame. Replaying
// their display lists must preserve pixels without evicting a static image.
func TestDarwinTransientImageCache(t *testing.T) {
	target, err := newDarwinOffscreenTarget(96, 64)
	if err != nil {
		t.Fatal(err)
	}
	defer target.destroy()
	src := image.NewRGBA(image.Rect(0, 0, 48, 32))
	for y := range 32 {
		for x := range 48 {
			src.SetRGBA(x, y, color.RGBA{R: uint8(x * 3), G: uint8(y * 4), B: 64, A: 168})
		}
	}
	static, err := NewImage(src)
	if err != nil {
		t.Fatal(err)
	}
	draw := func(img *Image) []byte {
		t.Helper()
		var d DisplayList
		d.DrawImage(img, Rect{X: 1.5, Y: 2.25, Width: 30, Height: 20})
		d.DrawRoundedImageRegion(img, Rect{X: 36, Y: 24, Width: 12, Height: 8}, Rect{X: 32, Y: 2, Width: 12, Height: 8}, 2)
		pixels, err := target.render(&d, 1.5)
		if err != nil {
			t.Fatal(err)
		}
		return pixels
	}
	want := draw(static)
	before := target.resourceStats()
	for range 64 {
		pose, err := graphics.NewSupersampledFrameRGBA(src)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(draw(pose), want) {
			t.Fatal("transient and static pixels differ")
		}
	}
	draw(static)
	after := target.resourceStats()
	if after.ResidentBytes != before.ResidentBytes || after.CacheEvictions != 0 || after.CacheHits != before.CacheHits+2 {
		t.Fatalf("transient images displaced cached content: before=%+v after=%+v", before, after)
	}
}

// Large images normally need repeated draws before acquiring a preview slot.
// An animated frame must leave that slot available, even on display-list replay.
func TestDarwinLargeTransientImage(t *testing.T) {
	target, err := newDarwinOffscreenTarget(32, 32)
	if err != nil {
		t.Fatal(err)
	}
	defer target.destroy()
	src := image.NewRGBA(image.Rect(0, 0, 768, 512))
	want := []byte{119, 78, 16, 156}
	for i := 0; i < len(src.Pix); i += 4 {
		copy(src.Pix[i:], want)
	}
	frame, err := graphics.NewSupersampledFrameRGBA(src)
	if err != nil {
		t.Fatal(err)
	}
	var list DisplayList
	list.DrawImage(frame, Rect{Width: 32, Height: 32})
	for range 4 {
		pixels, err := target.render(&list, 1)
		if err != nil {
			t.Fatal(err)
		}
		offset := (16*32 + 16) * 4
		if !bytes.Equal(pixels[offset:offset+4], want) {
			t.Fatal("transient frame lost premultiplied colors")
		}
	}
	if stats := target.resourceStats(); stats.ResidentBytes != 0 || stats.CacheHits != 0 {
		t.Fatalf("transient frame entered the preview cache: %+v", stats)
	}
}
