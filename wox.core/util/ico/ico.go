package ico

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"sort"
)

const maxICOBytes = 16 << 20

var pngSignature = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

func init() {
	image.RegisterFormat("ico", "\x00\x00\x01\x00", Decode, DecodeConfig)
}

type icoEntry struct {
	width    int
	height   int
	bitCount int
	size     int
	offset   int
}

// IsICO reports whether data starts with a valid Windows ICO directory header.
func IsICO(data []byte) bool {
	if len(data) < 6 {
		return false
	}
	reserved := binary.LittleEndian.Uint16(data[0:2])
	imgType := binary.LittleEndian.Uint16(data[2:4])
	count := int(binary.LittleEndian.Uint16(data[4:6]))
	return reserved == 0 && imgType == 1 && count > 0 && len(data) >= 6+count*16
}

// Decode reads an ICO stream up to maxICOBytes and decodes its highest-resolution valid entry.
func Decode(r io.Reader) (image.Image, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxICOBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxICOBytes {
		return nil, fmt.Errorf("ICO exceeds %d bytes", maxICOBytes)
	}
	return DecodeBytes(data)
}

// DecodeConfig returns the dimensions and color model of the highest-resolution valid ICO entry.
func DecodeConfig(r io.Reader) (image.Config, error) {
	var header [6]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return image.Config{}, err
	}
	reserved := binary.LittleEndian.Uint16(header[0:2])
	imgType := binary.LittleEndian.Uint16(header[2:4])
	count := int(binary.LittleEndian.Uint16(header[4:6]))
	if reserved != 0 || imgType != 1 || count <= 0 {
		return image.Config{}, errors.New("invalid ICO header")
	}

	dir := make([]byte, count*16)
	if _, err := io.ReadFull(r, dir); err != nil {
		return image.Config{}, err
	}
	entries := parseICOEntries(dir, count, -1)
	if len(entries) == 0 {
		return image.Config{}, errors.New("ICO contains no valid image entries")
	}
	return image.Config{
		ColorModel: color.NRGBAModel,
		Width:      entries[0].width,
		Height:     entries[0].height,
	}, nil
}

// DecodeBytes decodes the highest-resolution valid icon image from an ICO container.
func DecodeBytes(data []byte) (image.Image, error) {
	if !IsICO(data) {
		return nil, errors.New("invalid ICO header")
	}

	count := int(binary.LittleEndian.Uint16(data[4:6]))
	entries := parseICOEntries(data[6:6+count*16], count, len(data))
	if len(entries) == 0 {
		return nil, errors.New("ICO contains no valid image entries")
	}

	var lastErr error
	for _, entry := range entries {
		payload := data[entry.offset : entry.offset+entry.size]
		img, err := decodeICOEntry(payload)
		if err == nil {
			return img, nil
		}
		lastErr = err
	}
	return nil, fmt.Errorf("decode ICO entries: %w", lastErr)
}

// parseICOEntries parses and sorts directory entries by area and bit depth descending.
// A non-negative totalLen also rejects entries whose payload extends past the buffer.
func parseICOEntries(dir []byte, count int, totalLen int) []icoEntry {
	headerLen := 6 + count*16
	entries := make([]icoEntry, 0, count)
	for i := 0; i < count; i++ {
		off := i * 16
		w := int(dir[off])
		if w == 0 {
			w = 256
		}
		h := int(dir[off+1])
		if h == 0 {
			h = 256
		}
		bitCount := int(binary.LittleEndian.Uint16(dir[off+6 : off+8]))
		size := int(binary.LittleEndian.Uint32(dir[off+8 : off+12]))
		imgOffset := int(binary.LittleEndian.Uint32(dir[off+12 : off+16]))
		if size <= 0 || imgOffset < headerLen {
			continue
		}
		if totalLen >= 0 && uint64(imgOffset)+uint64(size) > uint64(totalLen) {
			continue
		}
		entries = append(entries, icoEntry{
			width:    w,
			height:   h,
			bitCount: bitCount,
			size:     size,
			offset:   imgOffset,
		})
	}
	sort.SliceStable(entries, func(i, j int) bool {
		areaI := entries[i].width * entries[i].height
		areaJ := entries[j].width * entries[j].height
		if areaI != areaJ {
			return areaI > areaJ
		}
		return entries[i].bitCount > entries[j].bitCount
	})
	return entries
}

func decodeICOEntry(payload []byte) (image.Image, error) {
	if bytes.HasPrefix(payload, pngSignature) {
		return png.Decode(bytes.NewReader(payload))
	}
	return decodeICOBitmap(payload)
}

func decodeICOBitmap(payload []byte) (image.Image, error) {
	if len(payload) < 40 {
		return nil, errors.New("ICO DIB header too short")
	}
	headerSize := int(binary.LittleEndian.Uint32(payload[0:4]))
	if headerSize < 40 || headerSize > len(payload) {
		return nil, fmt.Errorf("unsupported ICO DIB header size: %d", headerSize)
	}

	w := int(int32(binary.LittleEndian.Uint32(payload[4:8])))
	rawH := int(int32(binary.LittleEndian.Uint32(payload[8:12])))
	planes := binary.LittleEndian.Uint16(payload[12:14])
	bpp := int(binary.LittleEndian.Uint16(payload[14:16]))
	compression := binary.LittleEndian.Uint32(payload[16:20])
	colorsUsed := int(binary.LittleEndian.Uint32(payload[32:36]))

	if planes != 1 || compression != 0 {
		return nil, fmt.Errorf("unsupported ICO DIB format: planes=%d compression=%d", planes, compression)
	}
	topDown := rawH < 0
	if rawH < 0 {
		rawH = -rawH
	}
	// ICO DIB height doubles the icon height because XOR pixels are followed by the 1-bit AND mask.
	h := rawH / 2
	if w <= 0 || h <= 0 || w > 4096 || h > 4096 {
		return nil, fmt.Errorf("invalid ICO DIB dimensions: %dx%d", w, h)
	}

	var palette []color.NRGBA
	paletteBytes := 0
	switch bpp {
	case 1, 4, 8:
		numColors := colorsUsed
		if numColors <= 0 || numColors > (1<<bpp) {
			numColors = 1 << bpp
		}
		paletteBytes = numColors * 4
		if headerSize+paletteBytes > len(payload) {
			return nil, errors.New("ICO DIB palette truncated")
		}
		palette = make([]color.NRGBA, numColors)
		for i := 0; i < numColors; i++ {
			off := headerSize + i*4
			palette[i] = color.NRGBA{
				R: payload[off+2],
				G: payload[off+1],
				B: payload[off],
				A: 255,
			}
		}
	case 24, 32:
	default:
		return nil, fmt.Errorf("unsupported ICO DIB bit depth: %d", bpp)
	}

	xorOffset := headerSize + paletteBytes
	xorStride := ((w*bpp + 31) / 32) * 4
	xorSize := xorStride * h
	if xorOffset+xorSize > len(payload) {
		return nil, errors.New("ICO DIB pixel data truncated")
	}
	xorData := payload[xorOffset : xorOffset+xorSize]

	andOffset := xorOffset + xorSize
	andStride := ((w + 31) / 32) * 4
	var andData []byte
	if andOffset+andStride*h <= len(payload) {
		andData = payload[andOffset : andOffset+andStride*h]
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	hasNonZeroAlpha := false

	for row := 0; row < h; row++ {
		y := h - 1 - row
		if topDown {
			y = row
		}
		srcRow := xorData[row*xorStride : (row+1)*xorStride]
		for x := 0; x < w; x++ {
			var c color.NRGBA
			switch bpp {
			case 32:
				off := x * 4
				c = color.NRGBA{R: srcRow[off+2], G: srcRow[off+1], B: srcRow[off], A: srcRow[off+3]}
				if c.A != 0 {
					hasNonZeroAlpha = true
				}
			case 24:
				off := x * 3
				c = color.NRGBA{R: srcRow[off+2], G: srcRow[off+1], B: srcRow[off], A: 255}
			case 8:
				idx := int(srcRow[x])
				if idx < len(palette) {
					c = palette[idx]
				}
			case 4:
				b := srcRow[x/2]
				var idx int
				if x%2 == 0 {
					idx = int(b >> 4)
				} else {
					idx = int(b & 0x0f)
				}
				if idx < len(palette) {
					c = palette[idx]
				}
			case 1:
				idx := int((srcRow[x/8] >> (7 - uint(x%8))) & 1)
				if idx < len(palette) {
					c = palette[idx]
				}
			}

			if bpp != 32 && andData != nil {
				if andMaskBit(andData, andStride, row, x) {
					c.A = 0
				}
			}
			img.SetNRGBA(x, y, c)
		}
	}

	// Some 32-bit ICO DIBs leave the alpha channel zeroed and rely on the 1-bit AND mask.
	if bpp == 32 && !hasNonZeroAlpha {
		for row := 0; row < h; row++ {
			y := h - 1 - row
			if topDown {
				y = row
			}
			for x := 0; x < w; x++ {
				c := img.NRGBAAt(x, y)
				if andData != nil && andMaskBit(andData, andStride, row, x) {
					c.A = 0
				} else {
					c.A = 255
				}
				img.SetNRGBA(x, y, c)
			}
		}
	}

	return img, nil
}

func andMaskBit(andData []byte, andStride, row, x int) bool {
	b := andData[row*andStride+x/8]
	return (b>>(7-uint(x%8)))&1 != 0
}
