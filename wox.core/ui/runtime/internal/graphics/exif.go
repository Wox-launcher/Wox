package graphics

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"image"
	"io"
)

const (
	jpegEXIFMaxPrefixBytes = 64 * 1024
	exifTagOrientation     = 0x0112
)

// readJPEGEXIFOrientation peeks into JPEG marker segments to read the EXIF Orientation tag
// while returning a reader that preserves the original stream for image.Decode.
func readJPEGEXIFOrientation(buffered *bufio.Reader) (int, io.Reader) {
	soi, err := buffered.Peek(2)
	if err != nil || len(soi) < 2 || soi[0] != 0xFF || soi[1] != 0xD8 {
		return 1, buffered
	}

	var prefix bytes.Buffer
	if _, err := io.CopyN(&prefix, buffered, 2); err != nil {
		return 1, io.MultiReader(bytes.NewReader(prefix.Bytes()), buffered)
	}

	orientation := 1
	for prefix.Len() < jpegEXIFMaxPrefixBytes {
		b, err := buffered.ReadByte()
		if err != nil {
			break
		}
		prefix.WriteByte(b)
		if b != 0xFF {
			break
		}

		// Skip JPEG 0xFF fill bytes before the marker identifier.
		var marker byte
		for {
			marker, err = buffered.ReadByte()
			if err != nil {
				return orientation, io.MultiReader(bytes.NewReader(prefix.Bytes()), buffered)
			}
			prefix.WriteByte(marker)
			if marker != 0xFF {
				break
			}
		}

		if marker == 0xDA || marker == 0xD9 || marker == 0x00 {
			break
		}
		if marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			continue
		}

		var lenBuf [2]byte
		if _, err := io.ReadFull(buffered, lenBuf[:]); err != nil {
			break
		}
		prefix.Write(lenBuf[:])
		segLen := int(binary.BigEndian.Uint16(lenBuf[:]))
		if segLen < 2 {
			break
		}
		payloadLen := segLen - 2
		if prefix.Len()+payloadLen > jpegEXIFMaxPrefixBytes {
			break
		}
		payload := make([]byte, payloadLen)
		if _, err := io.ReadFull(buffered, payload); err != nil {
			prefix.Write(payload[:])
			break
		}
		prefix.Write(payload)

		if marker == 0xE1 && bytes.HasPrefix(payload, []byte("Exif\x00\x00")) {
			orientation = parseEXIFOrientation(payload)
			break
		}
	}

	return orientation, io.MultiReader(bytes.NewReader(prefix.Bytes()), buffered)
}

// parseEXIFOrientation extracts the TIFF IFD0 Orientation value (1..8) from an APP1 EXIF payload.
func parseEXIFOrientation(app1 []byte) int {
	if len(app1) < 14 || !bytes.HasPrefix(app1, []byte("Exif\x00\x00")) {
		return 1
	}
	tiff := app1[6:]

	var bo binary.ByteOrder
	switch {
	case tiff[0] == 'I' && tiff[1] == 'I':
		bo = binary.LittleEndian
	case tiff[0] == 'M' && tiff[1] == 'M':
		bo = binary.BigEndian
	default:
		return 1
	}

	if bo.Uint16(tiff[2:4]) != 42 {
		return 1
	}
	ifdOffset := int(bo.Uint32(tiff[4:8]))
	if ifdOffset < 8 || ifdOffset+2 > len(tiff) {
		return 1
	}

	entryCount := int(bo.Uint16(tiff[ifdOffset : ifdOffset+2]))
	offset := ifdOffset + 2
	for i := 0; i < entryCount; i++ {
		if offset+12 > len(tiff) {
			break
		}
		tag := bo.Uint16(tiff[offset : offset+2])
		fieldType := bo.Uint16(tiff[offset+2 : offset+4])
		count := bo.Uint32(tiff[offset+4 : offset+8])
		if tag == exifTagOrientation && fieldType == 3 && count == 1 {
			val := int(bo.Uint16(tiff[offset+8 : offset+10]))
			if val >= 1 && val <= 8 {
				return val
			}
			return 1
		}
		offset += 12
	}
	return 1
}

// applyEXIFOrientation rotates or mirrors source pixels according to EXIF Orientation values 2..8.
func applyEXIFOrientation(source image.Image, orientation int) image.Image {
	if source == nil || orientation <= 1 || orientation > 8 {
		return source
	}
	bounds := source.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return source
	}

	dstW, dstH := w, h
	if orientation >= 5 {
		dstW, dstH = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var dx, dy int
			switch orientation {
			case 2:
				dx, dy = w-1-x, y
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dx, dy = x, h-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			dst.Set(dx, dy, source.At(bounds.Min.X+x, bounds.Min.Y+y))
		}
	}
	return dst
}
