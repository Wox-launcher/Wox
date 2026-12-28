//go:build darwin

package window

import (
	"bytes"
	"image"
	"testing"
	"time"
)

// A scene shares its upload across identical siblings. Other display
// lists can still use the untouched RGBA buffer.
func TestDarwinLayerTexture(t *testing.T) {
	pixels := image.NewRGBA(image.Rect(0, 0, 130, 128))
	copy(pixels.Pix, []byte{1, 2, 3, 4})
	copy(pixels.Pix[len(pixels.Pix)-4:], []byte{11, 12, 13, 255})
	img, err := NewImageFromPackedRGBA(pixels)
	if err != nil {
		t.Fatal(err)
	}
	scene := &LayerScene{items: []layerItem{{image: img}, {image: img}, {image: img, atlas: &LayerAtlas{}}}}
	scene.prepareTextures()
	tex := scene.items[0].texture
	if tex == nil || scene.items[1].texture != tex || scene.items[0].image != nil || scene.items[2].image != img {
		t.Fatal("texture ownership")
	}
	fallback, surface, release := tex.acquire()
	if fallback != nil || surface == nil || release == nil {
		t.Fatal("expected IOSurface upload")
	}
	if tex.image != nil || img.NativePixels()[0] != 1 {
		t.Fatal("retained or changed source")
	}
	if step := testDarwinLayerSurface(surface); step != 0 {
		release()
		t.Fatalf("native texture check %d", step)
	}
	// Closing the scene releases the texture idempotently while an active acquire keeps its retain alive.
	release()
	_, surface2, release2 := tex.acquire()
	if surface2 != surface || release2 == nil {
		t.Fatal("expected reused IOSurface")
	}
	scene.Close()
	scene.Close()
	release2()
	if fb, s, rel := tex.acquire(); fb != nil || s != nil || rel != nil {
		t.Fatal("closed texture must not upload or return a surface")
	}
	if scene.items[0].texture != nil || scene.items[2].image != nil {
		t.Fatal("scene.Close retained item references")
	}
}

// Retiring a scene during an asynchronous upload cannot invalidate either
// the texture or a small image until all queued readers have finished.
func TestDarwinLayerSceneRetirement(t *testing.T) {
	img, err := NewImageFromPackedRGBA(image.NewRGBA(image.Rect(0, 0, 144, 144)))
	if err != nil {
		t.Fatal(err)
	}
	scene := &LayerScene{items: []layerItem{{image: img}, {image: img, atlas: &LayerAtlas{}}}}
	scene.prepareTextures()
	frame := func() *darwinRenderFrame {
		return &darwinRenderFrame{displayList: &DisplayList{layers: []layerPresentation{{scene: scene}}}}
	}
	w := &platformWindow{}
	w.queueFrame(frame())
	w.queueFrame(frame())
	encoding := w.pendingFrame
	w.pendingFrame = nil
	w.queueFrame(frame())
	done := make(chan bool)
	go func() {
		tex := scene.items[0].texture
		if tex == nil {
			done <- false
			return
		}
		_, surface, release := tex.acquire()
		ok := surface != nil && scene.items[1].image == img
		if release != nil {
			release()
		}
		encoding.releaseScenes()
		done <- ok
	}()
	scene.Close()
	scene.Close()
	if !<-done || scene.items[0].texture == nil || scene.retain() {
		t.Fatal("retired scene lost an active reader or accepted a new one")
	}
	w.discardHiddenFrames()
	if scene.items[0].texture != nil || scene.items[1].image != nil {
		t.Fatal("last queued reader leaked the scene")
	}
}

// A busy retry keeps ownership until the frame is superseded. A failed
// acquisition must also roll back earlier layers in the same frame.
func TestDarwinLayerSceneRetry(t *testing.T) {
	w := &platformWindow{}
	scene := &LayerScene{items: []layerItem{{image: &Image{}}}}
	f := &darwinRenderFrame{displayList: &DisplayList{layers: []layerPresentation{{scene: scene}}}, surfaceRetriesLeft: 1}
	if !f.retainScenes() {
		t.Fatal("cannot retain new scene")
	}
	scene.Close()
	if !w.requeueBusyFrame(f) || scene.items[0].image == nil {
		t.Fatal("busy retry discarded the source")
	}
	other := &LayerScene{items: []layerItem{{image: &Image{}}}}
	w.queueFrame(&darwinRenderFrame{displayList: &DisplayList{layers: []layerPresentation{{scene: other}, {scene: scene}}}})
	other.Close()
	if other.items[0].image != nil || w.pendingFrame != f {
		t.Fatal("failed frame retained a partial scene set")
	}
	w.queueFrame(&darwinRenderFrame{displayList: &DisplayList{}})
	if scene.items[0].image != nil {
		t.Fatal("coalesced retry retained a source")
	}
}

// The native packet is valid only for identical immutable input.
func TestDarwinStationarySpriteIdentity(t *testing.T) {
	g := &movingSprites{SpriteTranslation: SpriteTranslation{Plane: SpriteAboveContent}, atlas: &Image{}, sprites: make([]AtlasSprite, 2), opacity: .5}
	slot := darwinSpriteSlot{current: g}
	copyGroup := *g
	if !slot.matches(&copyGroup) {
		t.Fatal("missed unchanged stationary batch")
	}
	for _, change := range []func(*movingSprites){
		func(m *movingSprites) { m.opacity = 1 },
		func(m *movingSprites) { m.Inset = 1 },
		func(m *movingSprites) { m.Duration = time.Second },
		func(m *movingSprites) { m.fill.A = 255 },
		func(m *movingSprites) { m.atlas = &Image{} },
		func(m *movingSprites) { m.sprites = make([]AtlasSprite, 2) },
		func(m *movingSprites) { m.sprites = m.sprites[:1] },
	} {
		next := *g
		change(&next)
		if slot.matches(&next) {
			t.Fatal("accepted stale native packet")
		}
	}
}

// Replay the identical packet across display changes, without a new Go scene.
func TestDarwinLayerDisplayScale(t *testing.T) {
	if step := testDarwinLayerDisplayScale(); step != 0 {
		t.Fatalf("native outline scale or reuse mismatch at step %d", step)
	}
}

// Inspect the installed animation, including its original timing and repeat mode.
func TestDarwinLayerCadence(t *testing.T) {
	if step := testDarwinLayerCadence(); step != 0 {
		t.Fatalf("unexpected native animation timing or frame rate preference at step %d", step)
	}
}

func TestDarwinLayerAtlas(t *testing.T) {
	if step := testDarwinLayerAtlas(); step != 0 {
		t.Fatalf("native atlas or plane mismatch at step %d", step)
	}
}

// Pause and resume must update the existing native layer in place.
func TestDarwinStationarySprites(t *testing.T) {
	if step := testDarwinStationarySprites(); step != 0 {
		t.Fatalf("native sprite pause failed at step %d", step)
	}
}

// Compare the transparent hole that exposes a native footer with an
// equivalent frame drawn without the occluded part of the scrolling row.
func TestDarwinLayerUnderlayClear(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2, 2.5} {
		size := Size{Width: 160, Height: 120}
		target, err := newDarwinOffscreenTarget(int(size.Width*scale), int(size.Height*scale))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(target.destroy)
		footer := Rect{Y: 80, Width: 160, Height: 40}
		row := Rect{X: 16, Y: 64, Width: 100, Height: 48}
		icon := Rect{X: 20, Y: 88, Width: 16, Height: 16}
		ink := Color{R: 111, A: 255}
		d := &DisplayList{layerCompositor: true, compositorSize: size, RasterScale: scale}
		d.FillRect(row, ink)
		d.FillRect(footer, Color{B: 120, A: 255})
		d.PushClipRect(footer)
		if !d.DrawLayerUnderlay(footer, 0, 1, time.Now(), func() *LayerScene { return &LayerScene{items: []layerItem{{rect: footer}}} }) {
			t.Fatal("footer was not promoted")
		}
		d.PopClipRect()
		d.FillRect(icon, ink)
		got, err := target.render(d, scale)
		if err != nil {
			t.Fatal(err)
		}
		row.Height = footer.Y - row.Y
		normal := &DisplayList{}
		normal.FillRect(row, ink)
		normal.FillRect(icon, ink)
		want, err := target.render(normal, scale)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("footer or icon changed at scale %v", scale)
		}
	}
}
