package graphics

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"
	"time"

	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
)

type failingImageReader struct{ err error }

func (r failingImageReader) Read([]byte) (int, error) { return 0, r.err }

// TestNewImageRejectsNilSources covers interfaces containing nil standard image pointers.
func TestNewImageRejectsNilSources(t *testing.T) {
	for _, source := range []image.Image{nil, (*image.RGBA)(nil), (*image.NRGBA)(nil), (*image.Gray)(nil), (*image.YCbCr)(nil)} {
		img, err := NewImage(source)
		if err == nil || img != nil {
			t.Fatalf("NewImage(%T) = (%v, %v), want (nil, error)", source, img, err)
		}
	}
}

func TestDecodeImagePreservesInitialReadError(t *testing.T) {
	want := errors.New("cloud file provider is not running")
	_, err := DecodeImage(failingImageReader{err: want})
	if !errors.Is(err, want) {
		t.Fatalf("decode error = %v, want %v", err, want)
	}
}

func TestDecodeImageMaxDownscalesLargeRasters(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 80, 40))
	source.SetRGBA(0, 0, color.RGBA{R: 128, G: 64, A: 192})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, source); err != nil {
		t.Fatalf("encode: %v", err)
	}
	full, err := DecodeImage(bytes.NewReader(encoded.Bytes()))
	if err != nil || full.Width != 80 || full.Height != 40 {
		t.Fatalf("full decode = %#v %v", full, err)
	}
	limited, err := DecodeImageMax(bytes.NewReader(encoded.Bytes()), 20)
	if err != nil {
		t.Fatalf("limited decode: %v", err)
	}
	if limited.Width != 20 || limited.Height != 10 {
		t.Fatalf("limited size = %dx%d, want 20x10", limited.Width, limited.Height)
	}
	decoded, err := png.Decode(bytes.NewReader(encoded.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	want, err := NewImage(constrainDecodedImage(decoded, 20))
	if err != nil || !bytes.Equal(limited.pixels, want.pixels) {
		t.Fatalf("limited pixels differ from the copied RGBA result: %v", err)
	}
}

func TestDecodeImageKeepsSingleFrameGIFStatic(t *testing.T) {
	encoded := encodeTestGIF(t, []*image.Paletted{solidPaletted(8, 8, color.RGBA{R: 255, A: 255})}, []int{10})
	decoded, err := DecodeImage(bytes.NewReader(encoded))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if decoded.IsAnimated() || decoded.FrameCount() != 1 {
		t.Fatalf("single-frame gif animated = %t count = %d", decoded.IsAnimated(), decoded.FrameCount())
	}
}

func TestDecodeImageCompositesAnimatedGIFFrames(t *testing.T) {
	red := solidPaletted(8, 8, color.RGBA{R: 255, A: 255})
	blue := image.NewPaletted(image.Rect(0, 0, 4, 4), color.Palette{color.RGBA{}, color.RGBA{B: 255, A: 255}})
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			blue.Set(x, y, color.RGBA{B: 255, A: 255})
		}
	}
	encoded := encodeTestGIF(t, []*image.Paletted{red, blue}, []int{10, 10})
	decoded, err := DecodeImage(bytes.NewReader(encoded))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !decoded.IsAnimated() || decoded.FrameCount() != 2 {
		t.Fatalf("animated gif count = %d, want 2", decoded.FrameCount())
	}
	if pixel := decoded.Frame(0).RGBAAt(0, 0); pixel.R != 255 || pixel.B != 0 {
		t.Fatalf("frame 0 origin = %+v, want red", pixel)
	}
	if pixel := decoded.Frame(1).RGBAAt(0, 0); pixel.B != 255 || pixel.R != 0 {
		t.Fatalf("frame 1 origin = %+v, want blue", pixel)
	}
	if pixel := decoded.Frame(1).RGBAAt(7, 7); pixel.R != 255 || pixel.B != 0 {
		t.Fatalf("frame 1 corner = %+v, want preserved red", pixel)
	}
	if decoded.PixelBytes() <= decoded.Width*decoded.Height*4 {
		t.Fatalf("animated pixel bytes = %d, want both frames", decoded.PixelBytes())
	}
}

func TestDecodeImageMaxDownscalesAnimatedGIF(t *testing.T) {
	encoded := encodeTestGIF(t, []*image.Paletted{
		solidPaletted(80, 40, color.RGBA{R: 255, A: 255}),
		solidPaletted(80, 40, color.RGBA{B: 255, A: 255}),
	}, []int{10, 10})
	decoded, err := DecodeImageMax(bytes.NewReader(encoded), 20)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if decoded.Width != 20 || decoded.Height != 10 {
		t.Fatalf("limited size = %dx%d, want 20x10", decoded.Width, decoded.Height)
	}
	if decoded.Frame(1).Width != 20 || decoded.Frame(1).Height != 10 {
		t.Fatalf("limited frame 1 size = %dx%d, want 20x10", decoded.Frame(1).Width, decoded.Frame(1).Height)
	}
}

func TestDecodeImageSamplesLongGIFWithoutShorteningPlayback(t *testing.T) {
	frames := make([]*image.Paletted, gifMaxRetainedFrames+9)
	delays := make([]int, len(frames))
	for index := range frames {
		frames[index] = solidPaletted(8, 8, color.RGBA{R: uint8(index + 1), A: 255})
		delays[index] = index%3 + 2
	}
	decoded, err := DecodeImage(bytes.NewReader(encodeTestGIF(t, frames, delays)))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if decoded.FrameCount() != gifMaxRetainedFrames {
		t.Fatalf("retained frames = %d, want %d", decoded.FrameCount(), gifMaxRetainedFrames)
	}
	var got time.Duration
	for _, delay := range decoded.FrameDelays() {
		got += delay
	}
	var want time.Duration
	for _, delay := range delays {
		want += gifFrameDelay(delay)
	}
	if got != want {
		t.Fatalf("sampled duration = %v, want %v", got, want)
	}
}

func TestGIFRetainedFrameCountBudgetsLargeCanvases(t *testing.T) {
	cases := []struct {
		name                  string
		available             int
		width, height, expect int
	}{
		{name: "icon keeps every sampled frame", available: 64, width: 40, height: 40, expect: gifMaxRetainedFrames},
		{name: "short animation keeps its own frames", available: 5, width: 40, height: 40, expect: 5},
		{name: "preview canvas trades frames for bytes", available: 64, width: 1024, height: 1024, expect: 2},
		{name: "single oversized frame falls back to one", available: 64, width: 4096, height: 4096, expect: 1},
		{name: "degenerate size keeps the frame cap", available: 64, width: 0, height: 0, expect: gifMaxRetainedFrames},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got := gifRetainedFrameCount(testCase.available, testCase.width, testCase.height)
			if got != testCase.expect {
				t.Fatalf("retained frames = %d, want %d", got, testCase.expect)
			}
		})
	}
}

func TestDecodeImageBudgetsLargeGIFWithoutShorteningPlayback(t *testing.T) {
	frames := make([]*image.Paletted, 4)
	delays := make([]int, len(frames))
	for index := range frames {
		frames[index] = solidPaletted(1024, 1024, color.RGBA{R: uint8(index + 1), A: 255})
		delays[index] = index%3 + 2
	}
	decoded, err := DecodeImage(bytes.NewReader(encodeTestGIF(t, frames, delays)))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	// The frame cap would have kept all four frames for 16 MB; the byte budget keeps two.
	if decoded.FrameCount() != 2 {
		t.Fatalf("retained frames = %d, want 2", decoded.FrameCount())
	}
	if decoded.PixelBytes() > gifMaxRetainedFrameBytes {
		t.Fatalf("retained bytes = %d, want at most %d", decoded.PixelBytes(), gifMaxRetainedFrameBytes)
	}
	var got time.Duration
	for _, delay := range decoded.FrameDelays() {
		got += delay
	}
	var want time.Duration
	for _, delay := range delays {
		want += gifFrameDelay(delay)
	}
	if got != want {
		t.Fatalf("budgeted duration = %v, want %v", got, want)
	}
}

func TestDecodeImageKeepsGIFStaticWhenOneFrameExceedsTheBudget(t *testing.T) {
	encoded := encodeTestGIF(t, []*image.Paletted{
		solidPaletted(1600, 1600, color.RGBA{R: 255, A: 255}),
		solidPaletted(1600, 1600, color.RGBA{B: 255, A: 255}),
	}, []int{10, 10})
	decoded, err := DecodeImage(bytes.NewReader(encoded))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if decoded.IsAnimated() || decoded.FrameCount() != 1 {
		t.Fatalf("oversized gif animated = %t count = %d, want a static frame", decoded.IsAnimated(), decoded.FrameCount())
	}
	if decoded.PixelBytes() != 1600*1600*4 {
		t.Fatalf("retained bytes = %d, want one frame", decoded.PixelBytes())
	}
}

func TestDecodeImageMaxBudgetsFramesAtTheStoredSize(t *testing.T) {
	frames := make([]*image.Paletted, 8)
	delays := make([]int, len(frames))
	for index := range frames {
		frames[index] = solidPaletted(1024, 1024, color.RGBA{R: uint8(index + 1), A: 255})
		delays[index] = 5
	}
	encoded := encodeTestGIF(t, frames, delays)
	// Downscaling shrinks the retained frame, so the same source keeps more frames than it would
	// at full size. This is what makes the budget depend on the requested size, not the file.
	decoded, err := DecodeImageMax(bytes.NewReader(encoded), 256)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if decoded.Width != 256 || decoded.Height != 256 {
		t.Fatalf("stored size = %dx%d, want 256x256", decoded.Width, decoded.Height)
	}
	if decoded.FrameCount() != len(frames) {
		t.Fatalf("retained frames = %d, want %d", decoded.FrameCount(), len(frames))
	}
}

func encodeTestGIF(t *testing.T, frames []*image.Paletted, delays []int) []byte {
	t.Helper()
	if len(frames) == 0 {
		t.Fatal("gif needs at least one frame")
	}
	var encoded bytes.Buffer
	document := &gif.GIF{
		Image:     frames,
		Delay:     delays,
		LoopCount: 0,
		Config: image.Config{
			ColorModel: frames[0].Palette,
			Width:      frames[0].Bounds().Dx(),
			Height:     frames[0].Bounds().Dy(),
		},
	}
	if err := gif.EncodeAll(&encoded, document); err != nil {
		t.Fatalf("encode gif: %v", err)
	}
	return encoded.Bytes()
}

func solidPaletted(width, height int, fill color.RGBA) *image.Paletted {
	img := image.NewPaletted(image.Rect(0, 0, width, height), color.Palette{color.RGBA{}, fill})
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, fill)
		}
	}
	return img
}

func TestDecodeImageHonorsJPEGEXIFOrientation(t *testing.T) {
	// Use a 32x16 image (16x8 quadrants aligned with JPEG 4:2:0 MCUs) so colors stay pure across compression.
	src := image.NewRGBA(image.Rect(0, 0, 32, 16))
	fill := func(x0, y0, x1, y1 int, c color.RGBA) {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				src.SetRGBA(x, y, c)
			}
		}
	}
	red := color.RGBA{R: 255, G: 0, B: 0, A: 255}
	green := color.RGBA{R: 0, G: 255, B: 0, A: 255}
	blue := color.RGBA{R: 0, G: 0, B: 255, A: 255}
	yellow := color.RGBA{R: 255, G: 255, B: 0, A: 255}
	fill(0, 0, 16, 8, red)
	fill(16, 0, 32, 8, green)
	fill(0, 8, 16, 16, blue)
	fill(16, 8, 32, 16, yellow)

	var raw bytes.Buffer
	if err := jpeg.Encode(&raw, src, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}

	injectEXIF := func(base []byte, orientation uint16, bo binary.ByteOrder) []byte {
		var app1 bytes.Buffer
		app1.WriteString("Exif\x00\x00")
		if bo == binary.LittleEndian {
			app1.WriteString("II")
		} else {
			app1.WriteString("MM")
		}
		_ = binary.Write(&app1, bo, uint16(42))
		_ = binary.Write(&app1, bo, uint32(8)) // IFD0 offset
		_ = binary.Write(&app1, bo, uint16(1)) // entry count
		_ = binary.Write(&app1, bo, uint16(exifTagOrientation))
		_ = binary.Write(&app1, bo, uint16(3)) // SHORT
		_ = binary.Write(&app1, bo, uint32(1)) // count
		_ = binary.Write(&app1, bo, orientation)
		_ = binary.Write(&app1, bo, uint16(0)) // padding
		_ = binary.Write(&app1, bo, uint32(0)) // next IFD

		payload := app1.Bytes()
		var out bytes.Buffer
		out.Write(base[:2]) // SOI
		out.Write([]byte{0xFF, 0xE1})
		_ = binary.Write(&out, binary.BigEndian, uint16(len(payload)+2))
		out.Write(payload)
		out.Write(base[2:])
		return out.Bytes()
	}

	dominant := func(img *Image, x, y int) string {
		off := (y*img.Width + x) * 4
		r, g, b := int(img.pixels[off]), int(img.pixels[off+1]), int(img.pixels[off+2])
		switch {
		case r > 180 && g > 180 && b < 80:
			return "yellow"
		case r > 180 && g < 80 && b < 80:
			return "red"
		case g > 180 && r < 80 && b < 80:
			return "green"
		case b > 180 && r < 80 && g < 80:
			return "blue"
		default:
			return "other"
		}
	}

	cases := []struct {
		name        string
		orientation uint16
		bo          binary.ByteOrder
		wantW       int
		wantH       int
		wantTL      string
		wantTR      string
	}{
		{name: "normal", orientation: 1, bo: binary.LittleEndian, wantW: 32, wantH: 16, wantTL: "red", wantTR: "green"},
		{name: "rotate180_LE", orientation: 3, bo: binary.LittleEndian, wantW: 32, wantH: 16, wantTL: "yellow", wantTR: "blue"},
		{name: "rotate90CW_BE", orientation: 6, bo: binary.BigEndian, wantW: 16, wantH: 32, wantTL: "blue", wantTR: "red"},
		{name: "rotate270CW_LE", orientation: 8, bo: binary.LittleEndian, wantW: 16, wantH: 32, wantTL: "green", wantTR: "yellow"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := injectEXIF(raw.Bytes(), tc.orientation, tc.bo)
			decoded, err := DecodeImage(bytes.NewReader(data))
			if err != nil {
				t.Fatalf("DecodeImage: %v", err)
			}
			if decoded.Width != tc.wantW || decoded.Height != tc.wantH {
				t.Fatalf("size = %dx%d, want %dx%d", decoded.Width, decoded.Height, tc.wantW, tc.wantH)
			}
			if got := dominant(decoded, 0, 0); got != tc.wantTL {
				t.Fatalf("top-left color = %s, want %s", got, tc.wantTL)
			}
			if got := dominant(decoded, decoded.Width-1, 0); got != tc.wantTR {
				t.Fatalf("top-right color = %s, want %s", got, tc.wantTR)
			}
		})
	}
}

func TestDecodeImageAndMaxSupportICO(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 64, 64))
	want := color.RGBA{R: 15, G: 135, B: 215, A: 255}
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			src.SetRGBA(x, y, want)
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, src); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	payload := pngBuf.Bytes()
	icoBytes := make([]byte, 6+16)
	binary.LittleEndian.PutUint16(icoBytes[0:2], 0)
	binary.LittleEndian.PutUint16(icoBytes[2:4], 1)
	binary.LittleEndian.PutUint16(icoBytes[4:6], 1)
	icoBytes[6] = 64
	icoBytes[7] = 64
	binary.LittleEndian.PutUint16(icoBytes[10:12], 1)
	binary.LittleEndian.PutUint16(icoBytes[12:14], 32)
	binary.LittleEndian.PutUint32(icoBytes[14:18], uint32(len(payload)))
	binary.LittleEndian.PutUint32(icoBytes[18:22], uint32(len(icoBytes)))
	icoBytes = append(icoBytes, payload...)

	full, err := DecodeImage(bytes.NewReader(icoBytes))
	if err != nil {
		t.Fatalf("DecodeImage() error = %v", err)
	}
	if full.Width != 64 || full.Height != 64 {
		t.Fatalf("full size = %dx%d, want 64x64", full.Width, full.Height)
	}
	if got := full.RGBAAt(0, 0); got != want {
		t.Fatalf("full pixel = %+v, want %+v", got, want)
	}

	limited, err := DecodeImageMax(bytes.NewReader(icoBytes), 32)
	if err != nil {
		t.Fatalf("DecodeImageMax() error = %v", err)
	}
	if limited.Width != 32 || limited.Height != 32 {
		t.Fatalf("limited size = %dx%d, want 32x32", limited.Width, limited.Height)
	}
	if got := limited.RGBAAt(0, 0); got != want {
		t.Fatalf("limited pixel = %+v, want %+v", got, want)
	}
}

// TestGrayscaleFrames keeps transparent edges and GIF delays intact.
func TestGrayscaleFrames(t *testing.T) {
	a, b := image.NewRGBA(image.Rect(0, 0, 2, 1)), image.NewRGBA(image.Rect(0, 0, 2, 1))
	a.SetRGBA(0, 0, color.RGBA{R: 128, A: 128})
	b.SetRGBA(0, 0, color.RGBA{G: 255, A: 255})
	original, err := NewAnimatedImage([]image.Image{a, b}, []time.Duration{time.Second, 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	gray := original.Grayscale()
	if gray.FrameCount() != 2 || gray.Frame(0).IsAnimated() || gray.FrameDelays()[1] != 2*time.Second || gray.Frame(1).RGBAAt(0, 0).R != 150 {
		t.Fatal("animation changed")
	}
	if gray.RGBAAt(0, 0) != (color.RGBA{38, 38, 38, 128}) || gray.RGBAAt(1, 0) != (color.RGBA{}) || original.RGBAAt(0, 0).R != 128 {
		t.Fatal("incorrect alpha or mutated source")
	}
}

func TestMapRGBRetainsAnimation(t *testing.T) {
	frame := func(red uint8) image.Image {
		f := image.NewRGBA(image.Rect(0, 0, 1, 1))
		f.SetRGBA(0, 0, color.RGBA{R: red, A: 255})
		return f
	}
	src, err := NewAnimatedImage([]image.Image{frame(33), frame(72)}, []time.Duration{100 * time.Millisecond, 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	got := src.MapRGB(func(r, g, b uint8, x, y int) (uint8, uint8, uint8) { return b, g, r })
	if got.FrameCount() != 2 || got.FrameDelays()[1] != 200*time.Millisecond || got.RGBAAt(0, 0).B != 33 || got.Frame(1).RGBAAt(0, 0).B != 72 || src.Frame(1).RGBAAt(0, 0).R != 72 {
		t.Fatal("lost timing, poster, frame or source")
	}
}

// A cache hint may change on reuse without changing the image identity
// or the pixels held by outstanding display lists.
func TestTransientImageReuse(t *testing.T) {
	if img, err := NewSupersampledFrameRGBA(nil); err == nil || img != nil {
		t.Fatal("accepted a missing frame")
	}
	src := image.NewRGBA(image.Rect(0, 0, 32, 16))
	frame, err := NewSupersampledFrameRGBA(src)
	if err != nil {
		t.Fatal(err)
	}
	reused := frame.ForReuse()
	if !frame.IsTransient() || !reused.IsSupersampled() || reused.IsTransient() || reused.ID() != frame.ID() || reused.ForReuse() != reused {
		t.Fatal("reuse changed the original hint or image identity")
	}
	if &reused.NativePixels()[0] != &src.Pix[0] || &frame.NativePixels()[0] != &src.Pix[0] {
		t.Fatal("reusing a frame copied its pixels")
	}
}

func TestDecodeImageSupportsBMPAndTIFFAndWebPAndICO(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 16, 8))
	want := color.RGBA{R: 32, G: 144, B: 224, A: 255}
	for y := 0; y < 8; y++ {
		for x := 0; x < 16; x++ {
			source.SetRGBA(x, y, want)
		}
	}

	var bmpBuf bytes.Buffer
	if err := bmp.Encode(&bmpBuf, source); err != nil {
		t.Fatalf("encode bmp: %v", err)
	}
	var tiffBuf bytes.Buffer
	if err := tiff.Encode(&tiffBuf, source, nil); err != nil {
		t.Fatalf("encode tiff: %v", err)
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, source); err != nil {
		t.Fatalf("encode png for ico: %v", err)
	}
	icoBytes := make([]byte, 22+pngBuf.Len())
	binary.LittleEndian.PutUint16(icoBytes[2:4], 1)
	binary.LittleEndian.PutUint16(icoBytes[4:6], 1)
	icoBytes[6], icoBytes[7] = 16, 8
	binary.LittleEndian.PutUint16(icoBytes[12:14], 32)
	binary.LittleEndian.PutUint32(icoBytes[14:18], uint32(pngBuf.Len()))
	binary.LittleEndian.PutUint32(icoBytes[18:22], 22)
	copy(icoBytes[22:], pngBuf.Bytes())

	// Minimal valid 1x1 lossless WebP (VP8L) fixture.
	webpBytes := []byte{
		'R', 'I', 'F', 'F', 0x1A, 0x00, 0x00, 0x00,
		'W', 'E', 'B', 'P', 'V', 'P', '8', 'L',
		0x0D, 0x00, 0x00, 0x00, 0x2F, 0x00, 0x00, 0x00,
		0x00, 0x07, 0x10, 0x11, 0x11, 0x88, 0x88, 0xFE,
		0x07, 0x00,
	}

	for _, tc := range []struct {
		name         string
		payload      []byte
		wantW, wantH int
		checkColor   bool
	}{
		{name: "bmp", payload: bmpBuf.Bytes(), wantW: 16, wantH: 8, checkColor: true},
		{name: "tiff", payload: tiffBuf.Bytes(), wantW: 16, wantH: 8, checkColor: true},
		{name: "ico", payload: icoBytes, wantW: 16, wantH: 8, checkColor: true},
		{name: "webp", payload: webpBytes, wantW: 1, wantH: 1, checkColor: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			decoded, err := DecodeImage(bytes.NewReader(tc.payload))
			if err != nil {
				t.Fatalf("DecodeImage(%s): %v", tc.name, err)
			}
			if decoded.Width != tc.wantW || decoded.Height != tc.wantH {
				t.Fatalf("%s size = %dx%d, want %dx%d", tc.name, decoded.Width, decoded.Height, tc.wantW, tc.wantH)
			}
			if tc.checkColor && decoded.RGBAAt(0, 0) != want {
				t.Fatalf("%s pixel = %+v, want %+v", tc.name, decoded.RGBAAt(0, 0), want)
			}
			limited, err := DecodeImageMax(bytes.NewReader(tc.payload), 8)
			if err != nil {
				t.Fatalf("DecodeImageMax(%s): %v", tc.name, err)
			}
			if limited.Width > 8 || limited.Height > 8 {
				t.Fatalf("%s limited size = %dx%d, want <= 8", tc.name, limited.Width, limited.Height)
			}
		})
	}
}
