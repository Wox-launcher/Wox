package art

import (
	"bytes"
	"image"
	"testing"

	ui "wox/ui/runtime"
)

// Check every channel/alpha pair against the renderer's copying conversion.
func TestFreezeImage(t *testing.T) {
	canvas := image.NewNRGBA(image.Rect(0, 0, 256, 256))
	for i := 0; i < len(canvas.Pix); i += 4 {
		value := byte(i / 4)
		canvas.Pix[i], canvas.Pix[i+1], canvas.Pix[i+2], canvas.Pix[i+3] = value, 255-value, value^85, byte(i/1024)
	}
	want, err := ui.NewImage(canvas)
	if err != nil {
		t.Fatal(err)
	}
	got := FreezeImage(canvas)
	if got == nil || !bytes.Equal(got.NativePixels(), want.NativePixels()) {
		t.Fatal("in-place conversion changed premultiplied pixels")
	}
	if &got.NativePixels()[0] != &canvas.Pix[0] {
		t.Fatal("expected the renderer to reuse the canvas")
	}
	if !got.IsSupersampled() || got.IsTransient() {
		t.Fatalf("expected FreezeImage to be supersampled and non-transient, got supersampled=%t transient=%t", got.IsSupersampled(), got.IsTransient())
	}

	transient := FreezeTransientImage(image.NewRGBA(image.Rect(0, 0, 8, 8)))
	if transient == nil || !transient.IsSupersampled() || !transient.IsTransient() {
		t.Fatalf("expected FreezeTransientImage to be supersampled and transient, got %+v", transient)
	}
}
