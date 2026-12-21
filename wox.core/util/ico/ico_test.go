package ico

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func buildPNGWithColor(t *testing.T, width, height int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func buildICOWithPayloads(entries []struct {
	w, h, bpp int
	payload   []byte
}) []byte {
	headerLen := 6 + len(entries)*16
	out := make([]byte, headerLen)
	binary.LittleEndian.PutUint16(out[0:2], 0)
	binary.LittleEndian.PutUint16(out[2:4], 1)
	binary.LittleEndian.PutUint16(out[4:6], uint16(len(entries)))

	offset := headerLen
	for i, e := range entries {
		off := 6 + i*16
		wByte := byte(e.w)
		if e.w >= 256 {
			wByte = 0
		}
		hByte := byte(e.h)
		if e.h >= 256 {
			hByte = 0
		}
		out[off] = wByte
		out[off+1] = hByte
		binary.LittleEndian.PutUint16(out[off+4:off+6], 1)
		binary.LittleEndian.PutUint16(out[off+6:off+8], uint16(e.bpp))
		binary.LittleEndian.PutUint32(out[off+8:off+12], uint32(len(e.payload)))
		binary.LittleEndian.PutUint32(out[off+12:off+16], uint32(offset))
		out = append(out, e.payload...)
		offset += len(e.payload)
	}
	return out
}

func buildDIB32Payload(w, h int, c color.NRGBA) []byte {
	xorStride := w * 4
	andStride := ((w + 31) / 32) * 4
	payload := make([]byte, 40+xorStride*h+andStride*h)
	binary.LittleEndian.PutUint32(payload[0:4], 40)
	binary.LittleEndian.PutUint32(payload[4:8], uint32(w))
	binary.LittleEndian.PutUint32(payload[8:12], uint32(h*2))
	binary.LittleEndian.PutUint16(payload[12:14], 1)
	binary.LittleEndian.PutUint16(payload[14:16], 32)
	for row := 0; row < h; row++ {
		for x := 0; x < w; x++ {
			off := 40 + row*xorStride + x*4
			payload[off] = c.B
			payload[off+1] = c.G
			payload[off+2] = c.R
			payload[off+3] = c.A
		}
	}
	return payload
}

func buildDIB24WithMaskPayload(w, h int, c color.RGBA, transparentTopLeft bool) []byte {
	xorStride := ((w*24 + 31) / 32) * 4
	andStride := ((w + 31) / 32) * 4
	payload := make([]byte, 40+xorStride*h+andStride*h)
	binary.LittleEndian.PutUint32(payload[0:4], 40)
	binary.LittleEndian.PutUint32(payload[4:8], uint32(w))
	binary.LittleEndian.PutUint32(payload[8:12], uint32(h*2))
	binary.LittleEndian.PutUint16(payload[12:14], 1)
	binary.LittleEndian.PutUint16(payload[14:16], 24)
	for row := 0; row < h; row++ {
		for x := 0; x < w; x++ {
			off := 40 + row*xorStride + x*3
			payload[off] = c.B
			payload[off+1] = c.G
			payload[off+2] = c.R
		}
	}
	if transparentTopLeft {
		// Top row in bottom-up DIB is row = h - 1; bit 0x80 masks x = 0.
		andOffset := 40 + xorStride*h + (h-1)*andStride
		payload[andOffset] = 0x80
	}
	return payload
}

func TestDecodeICOVariantsAndErrors(t *testing.T) {
	t.Run("multi-entry chooses largest PNG", func(t *testing.T) {
		small := buildPNGWithColor(t, 16, 16, color.RGBA{R: 255, A: 255})
		large := buildPNGWithColor(t, 64, 64, color.RGBA{G: 200, A: 255})
		icoBytes := buildICOWithPayloads([]struct {
			w, h, bpp int
			payload   []byte
		}{
			{16, 16, 32, small},
			{64, 64, 32, large},
		})
		img, err := DecodeBytes(icoBytes)
		if err != nil {
			t.Fatalf("DecodeBytes() error = %v", err)
		}
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("bounds = %v, want 64x64", img.Bounds())
		}
	})

	t.Run("32-bit BGRA DIB", func(t *testing.T) {
		icoBytes := buildICOWithPayloads([]struct {
			w, h, bpp int
			payload   []byte
		}{
			{4, 4, 32, buildDIB32Payload(4, 4, color.NRGBA{R: 10, G: 20, B: 30, A: 200})},
		})
		img, err := DecodeBytes(icoBytes)
		if err != nil {
			t.Fatalf("DecodeBytes() error = %v", err)
		}
		got := color.NRGBAModel.Convert(img.At(1, 1)).(color.NRGBA)
		if got != (color.NRGBA{R: 10, G: 20, B: 30, A: 200}) {
			t.Fatalf("pixel = %+v", got)
		}
	})

	t.Run("24-bit BGR DIB with AND mask", func(t *testing.T) {
		icoBytes := buildICOWithPayloads([]struct {
			w, h, bpp int
			payload   []byte
		}{
			{4, 4, 24, buildDIB24WithMaskPayload(4, 4, color.RGBA{R: 12, G: 34, B: 56, A: 255}, true)},
		})
		img, err := DecodeBytes(icoBytes)
		if err != nil {
			t.Fatalf("DecodeBytes() error = %v", err)
		}
		topLeft := color.NRGBAModel.Convert(img.At(0, 0)).(color.NRGBA)
		opaque := color.NRGBAModel.Convert(img.At(1, 0)).(color.NRGBA)
		if topLeft.A != 0 || opaque.A != 255 || opaque.R != 12 || opaque.G != 34 || opaque.B != 56 {
			t.Fatalf("topLeft=%+v opaque=%+v", topLeft, opaque)
		}
	})

	t.Run("malformed ICO does not panic", func(t *testing.T) {
		for _, bad := range [][]byte{
			nil,
			{0, 0, 1, 0, 1, 0},
			{0, 0, 1, 0, 1, 0, 16, 16, 0, 0, 1, 0, 32, 0, 200, 0, 0, 0, 22, 0, 0, 0},
		} {
			if _, err := DecodeBytes(bad); err == nil {
				t.Fatalf("expected error for malformed ICO len=%d", len(bad))
			}
		}
	})
}

func TestImageFormatRegistration(t *testing.T) {
	small := buildPNGWithColor(t, 16, 16, color.RGBA{R: 255, A: 255})
	large := buildPNGWithColor(t, 256, 256, color.RGBA{R: 20, G: 120, B: 220, A: 255})
	icoBytes := buildICOWithPayloads([]struct {
		w, h, bpp int
		payload   []byte
	}{
		{16, 16, 32, small},
		{256, 256, 32, large},
	})

	cfg, format, err := image.DecodeConfig(bytes.NewReader(icoBytes))
	if err != nil {
		t.Fatalf("image.DecodeConfig() error = %v", err)
	}
	if format != "ico" || cfg.Width != 256 || cfg.Height != 256 || cfg.ColorModel != color.NRGBAModel {
		t.Fatalf("DecodeConfig() = (%+v, %q), want 256x256 NRGBAModel \"ico\"", cfg, format)
	}

	img, format, err := image.Decode(bytes.NewReader(icoBytes))
	if err != nil {
		t.Fatalf("image.Decode() error = %v", err)
	}
	if format != "ico" || img.Bounds().Dx() != 256 || img.Bounds().Dy() != 256 {
		t.Fatalf("Decode() = (%v, %q), want 256x256 \"ico\"", img.Bounds(), format)
	}
	got := color.NRGBAModel.Convert(img.At(0, 0)).(color.NRGBA)
	if got != (color.NRGBA{R: 20, G: 120, B: 220, A: 255}) {
		t.Fatalf("pixel = %+v, want {20 120 220 255}", got)
	}
}

func TestDecodeRejectsOversizedInput(t *testing.T) {
	oversized := make([]byte, maxICOBytes+1)
	if _, err := Decode(bytes.NewReader(oversized)); err == nil {
		t.Fatal("expected error for oversized ICO input")
	}
}
