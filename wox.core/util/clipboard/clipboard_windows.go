package clipboard

/*
#cgo LDFLAGS: -luser32 -lkernel32 -lshell32 -lole32
#include <stdlib.h>
#include "clipboard_windows.h"
*/
import "C"
import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"wox/util"

	"golang.org/x/image/bmp"
)

const (
	clipboardDiagLogThrottleMs = 2000
)

// lastSeqNum is the sequence a poll has already observed. Writers advance it
// when they publish so an overlapping poll does not read a half-written
// clipboard. pendingOwnChange still lets history record that copy.
var lastSeqNum uint32
var lastClipboardDiagLogTs int64

// readClipboardContentType detects the current clipboard content type without reading data.
func readClipboardContentType() Type {
	t := C.clipboardGetContentType()
	switch int(t) {
	case 1:
		return ClipboardTypeText
	case 2:
		return ClipboardTypeImage
	case 3:
		return ClipboardTypeFile
	default:
		return ""
	}
}

func readText() (string, error) {
	var cText *C.wchar_t
	var cLen C.int
	ret := C.clipboardReadText(&cText, &cLen)
	C.clipboardReleaseDataCache()
	if ret != 0 {
		if ret == -1 {
			return "", noDataErr
		}
		return "", fmt.Errorf("clipboard: readText failed (code=%d)", int(ret))
	}
	defer C.free(unsafe.Pointer(cText))

	if cLen == 0 {
		return "", nil
	}

	// Convert wchar_t (UTF-16) to Go string
	length := int(cLen)
	u16 := make([]uint16, length)
	for i := 0; i < length; i++ {
		u16[i] = *(*uint16)(unsafe.Pointer(uintptr(unsafe.Pointer(cText)) + uintptr(i)*2))
	}

	return string(utf16Decode(u16)), nil
}

func readFilePaths() ([]string, error) {
	var cPaths *C.wchar_t
	var cLen C.int
	ret := C.clipboardReadFilePaths(&cPaths, &cLen)
	if ret != 0 {
		if ret == -1 {
			return nil, noDataErr
		}
		return nil, fmt.Errorf("clipboard: readFilePaths failed (code=%d)", int(ret))
	}
	defer C.free(unsafe.Pointer(cPaths))

	totalChars := int(cLen)
	if totalChars <= 0 {
		return nil, noDataErr
	}

	// Read all wchar_t into a slice
	u16 := make([]uint16, totalChars)
	for i := 0; i < totalChars; i++ {
		u16[i] = *(*uint16)(unsafe.Pointer(uintptr(unsafe.Pointer(cPaths)) + uintptr(i)*2))
	}

	// Parse null-separated, double-null-terminated strings
	var paths []string
	start := 0
	for i := 0; i < len(u16); i++ {
		if u16[i] == 0 {
			if i > start {
				paths = append(paths, string(utf16Decode(u16[start:i])))
			}
			start = i + 1
			// Double null = end of list
			if start < len(u16) && u16[start] == 0 {
				break
			}
		}
	}

	if len(paths) == 0 {
		return nil, noDataErr
	}

	return paths, nil
}

// readImage decodes directly from the native clipboard buffer to avoid an extra full-frame Go copy.
func readImage() (image.Image, error) {
	var cData *C.uchar
	var cLen C.int
	var cIsPNG C.int
	var cInfo C.BitmapInfo
	ret := C.clipboardReadImage(&cData, &cLen, &cIsPNG, &cInfo)
	if ret != 0 {
		if ret == -1 {
			return nil, noDataErr
		}
		return nil, fmt.Errorf("clipboard: readImage failed (code=%d)", int(ret))
	}
	defer C.free(unsafe.Pointer(cData))
	if cLen <= 0 {
		return nil, noDataErr
	}

	// raw stays valid until C.free runs on return; every decoder below produces an independent Go image.
	raw := unsafe.Slice((*byte)(unsafe.Pointer(cData)), int(cLen))
	if int(cIsPNG) != 0 {
		img, _, err := image.Decode(bytes.NewReader(raw))
		if err != nil {
			return nil, fmt.Errorf("decode image: %w", err)
		}
		return img, nil
	}
	if int(cInfo.bitCount) == 32 {
		return decode32bppDIB(raw, int(cInfo.headerSize), int(cInfo.width), int(cInfo.height), int(cInfo.compression))
	}
	return decodeNon32bppDIB(raw, int(cInfo.headerSize), int(cInfo.width), int(cInfo.height), int(cInfo.bitCount), int(cInfo.compression), int(cInfo.sizeImage), int(cInfo.clrUsed))
}

// readImageSnapshot copies native bytes while leaving pixel decoding to the caller.
func readImageSnapshot() (*ImageSnapshot, error) {
	var cData *C.uchar
	var cLen C.int
	var cIsPNG C.int
	var cInfo C.BitmapInfo
	ret := C.clipboardReadImage(&cData, &cLen, &cIsPNG, &cInfo)
	if ret != 0 {
		if ret == -1 {
			return nil, noDataErr
		}
		return nil, fmt.Errorf("clipboard: readImage failed (code=%d)", int(ret))
	}

	data := C.GoBytes(unsafe.Pointer(cData), cLen)
	C.free(unsafe.Pointer(cData))
	if int(cIsPNG) != 0 {
		return encodedImageSnapshot(data)
	}

	height := int(cInfo.height)
	if height < 0 {
		height = -height
	}
	return &ImageSnapshot{bounds: image.Rect(0, 0, int(cInfo.width), height), data: data, native: true}, nil
}

// readWatchImageSnapshot spills large clipboard images directly to disk without a Go heap copy.
func readWatchImageSnapshot() (*ImageSnapshot, error) {
	f, err := os.CreateTemp("", "wox-clip-stage-*")
	if err != nil {
		return readImageSnapshot()
	}
	stagePath := f.Name()
	_ = f.Close()
	stagePtr, err := syscall.UTF16PtrFromString(stagePath)
	if err != nil {
		_ = os.Remove(stagePath)
		return readImageSnapshot()
	}

	var cData *C.uchar
	var cLen, cIsPNG, cStaged C.int
	var cInfo C.BitmapInfo
	ret := C.clipboardReadImageSnapshot(
		(*C.wchar_t)(unsafe.Pointer(stagePtr)),
		C.int(directStageClipboardImageBytes),
		&cData,
		&cLen,
		&cIsPNG,
		&cStaged,
		&cInfo,
	)
	if ret != 0 {
		_ = os.Remove(stagePath)
		if ret == -1 {
			return nil, noDataErr
		}
		return nil, fmt.Errorf("clipboard: readWatchImageSnapshot failed (code=%d)", int(ret))
	}

	if int(cStaged) == 0 {
		_ = os.Remove(stagePath)
		data := C.GoBytes(unsafe.Pointer(cData), cLen)
		C.free(unsafe.Pointer(cData))
		if int(cIsPNG) != 0 {
			return encodedImageSnapshot(data)
		}
		height := int(cInfo.height)
		if height < 0 {
			height = -height
		}
		return &ImageSnapshot{bounds: image.Rect(0, 0, int(cInfo.width), height), data: data, native: true}, nil
	}

	if int(cIsPNG) != 0 {
		snap, err := encodedImageSnapshotFile(stagePath)
		if err != nil {
			_ = os.Remove(stagePath)
			return nil, err
		}
		return snap, nil
	}
	height := int(cInfo.height)
	if height < 0 {
		height = -height
	}
	return &ImageSnapshot{bounds: image.Rect(0, 0, int(cInfo.width), height), stagedPath: stagePath, native: true}, nil
}

// The snapshot keeps the full DIB header, including palette and signed row order.
func decodeNativeSnapshotWithPNG(data []byte) (image.Image, []byte, error) {
	if len(data) < 40 {
		return nil, nil, fmt.Errorf("clipboard: truncated DIB header")
	}
	u32 := binary.LittleEndian.Uint32
	headerSize, width, height := int(u32(data)), int(int32(u32(data[4:]))), int(int32(u32(data[8:])))
	bitCount, compression := int(binary.LittleEndian.Uint16(data[14:])), int(u32(data[16:]))
	if headerSize < 40 || headerSize > len(data) {
		return nil, nil, fmt.Errorf("clipboard: invalid DIB header")
	}
	if bitCount == 32 {
		img, err := decode32bppDIB(data, headerSize, width, height, compression)
		return img, nil, err
	}
	img, err := decodeNon32bppDIB(data, headerSize, width, height, bitCount, compression, int(u32(data[20:])), int(u32(data[32:])))
	return img, nil, err
}

// decode32bppDIB manually decodes a 32-bit per pixel DIB from raw data.
func decode32bppDIB(data []byte, headerSize, width, height, compression int) (image.Image, error) {
	isTopDown := height < 0
	if isTopDown {
		height = -height
	}

	if width <= 0 || height <= 0 || width > 32768 || height > 32768 {
		return nil, fmt.Errorf("clipboard: invalid 32bpp image dimensions: %dx%d", width, height)
	}

	// Calculate pixel data offset
	offset := headerSize
	// Handle BI_BITFIELDS (Compression=3) with BITMAPINFOHEADER (Size=40):
	// 3 DWORD color masks follow the header
	if compression == 3 && headerSize == 40 {
		offset += 12
	}

	if offset > len(data) {
		return nil, fmt.Errorf("clipboard: invalid 32bpp DIB pixel offset: offset=%d dataLen=%d", offset, len(data))
	}

	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	stride := width * 4
	pixelData := data[offset:]
	truncatedRows := 0

	for y := 0; y < height; y++ {
		destY := y
		if !isTopDown {
			destY = height - 1 - y
		}

		srcRow := y * stride
		destRow := destY * img.Stride

		if srcRow+width*4 > len(pixelData) {
			truncatedRows++
			continue
		}

		for x := 0; x < width; x++ {
			// Input is BGRA/BGRX
			b := pixelData[srcRow+x*4+0]
			g := pixelData[srcRow+x*4+1]
			r := pixelData[srcRow+x*4+2]
			a := pixelData[srcRow+x*4+3]

			// Output is NRGBA
			img.Pix[destRow+x*4+0] = r
			img.Pix[destRow+x*4+1] = g
			img.Pix[destRow+x*4+2] = b
			img.Pix[destRow+x*4+3] = a
		}
	}

	if truncatedRows > 0 {
		logClipboardDiagnostic(fmt.Sprintf("clipboard: decoded 32bpp image with truncated rows=%d width=%d height=%d pixelDataLen=%d",
			truncatedRows, width, height, len(pixelData)))
	}
	logClipboardDiagnostic(fmt.Sprintf("clipboard: decoded 32bpp image width=%d height=%d dataLen=%d",
		width, height, len(data)))
	return img, nil
}

// decodeNon32bppDIB constructs a BMP file header and uses the standard bmp.Decode.
func decodeNon32bppDIB(data []byte, headerSize, width, height, bitCount, compression, sizeImage, clrUsed int) (image.Image, error) {
	const fileHeaderLen = 14

	// Calculate image pixel data size if not specified
	if sizeImage == 0 && compression == 0 {
		absHeight := height
		if absHeight < 0 {
			absHeight = -absHeight
		}
		stride := (width*bitCount + 31) / 32 * 4
		sizeImage = stride * absHeight
	}

	// Calculate offset to pixel data
	offset := uint32(fileHeaderLen) + uint32(headerSize)
	if compression == 3 && headerSize == 40 {
		offset += 12
	}
	if bitCount <= 8 {
		colors := uint32(clrUsed)
		if colors == 0 {
			colors = 1 << uint(bitCount)
		}
		offset += colors * 4
	}

	fileSize := offset + uint32(sizeImage)

	// Build the 14-byte BMP file header on the stack and stream DIB bytes without copying them.
	var fileHeader [fileHeaderLen]byte
	fileHeader[0] = 'B'
	fileHeader[1] = 'M'
	binary.LittleEndian.PutUint32(fileHeader[2:6], fileSize)
	binary.LittleEndian.PutUint32(fileHeader[10:14], offset)

	dibSize := fileSize - fileHeaderLen
	if int(dibSize) > len(data) {
		dibSize = uint32(len(data))
	}

	decoded, decodeErr := bmp.Decode(io.MultiReader(bytes.NewReader(fileHeader[:]), bytes.NewReader(data[:dibSize])))
	if decodeErr != nil {
		return nil, fmt.Errorf("clipboard: failed to decode BMP (headerSize=%d bitCount=%d compression=%d): %w",
			headerSize, bitCount, compression, decodeErr)
	}
	logClipboardDiagnostic(fmt.Sprintf("clipboard: decoded non-32bpp image width=%d height=%d bitCount=%d dataLen=%d",
		decoded.Bounds().Dx(), decoded.Bounds().Dy(), bitCount, len(data)))
	return decoded, nil
}

func writeTextData(text string) error {
	return writeTextDataIfSequence(text, 0)
}

// writeTextDataIfSequence writes text to the clipboard. expectedSeq == 0 performs an unconditional write;
// otherwise Windows re-checks the sequence number after OpenClipboard and before EmptyClipboard.
func writeTextDataIfSequence(text string, expectedSeq uint64) error {
	return writeWindowsText(text, expectedSeq, false)
}

func writeMarkedText(text string, _, _ bool) error {
	return writeWindowsText(text, 0, true)
}

// writeWindowsText applies privacy markers while still owning the clipboard.
func writeWindowsText(text string, expectedSeq uint64, marked bool) error {
	start := time.Now()

	var emptyBuf [1]uint16
	cText := (*C.wchar_t)(unsafe.Pointer(&emptyBuf[0]))
	textLen := C.int(0)
	var u16 []uint16
	if len(text) > 0 {
		u16 = utf16Encode(text)
		cText = (*C.wchar_t)(unsafe.Pointer(&u16[0]))
		textLen = C.int(len(u16))
	}

	var ret C.int
	if marked {
		ret = C.clipboardWriteMarkedText(cText, textLen)
	} else if expectedSeq != 0 {
		ret = C.clipboardWriteTextIfSequence(cText, textLen, C.DWORD(expectedSeq))
	} else {
		ret = C.clipboardWriteText(cText, textLen)
	}

	if d := time.Since(start); len(u16) > 0 && d > 200*time.Millisecond {
		util.GetLogger().Warn(util.NewTraceContext(), fmt.Sprintf("clipboard: writeTextData took %s (chars=%d)", d.String(), len(u16)))
	}

	if ret == C.CLIPBOARD_ERR_CHANGED {
		return errClipboardChanged
	}
	if ret != 0 {
		if len(text) == 0 {
			return fmt.Errorf("clipboard: writeText(empty) failed (code=%d, %s)", int(ret), buildWatchSnapshot())
		}
		return fmt.Errorf("clipboard: writeText failed (code=%d, %s)", int(ret), buildWatchSnapshot())
	}

	lastSeqNum = uint32(C.clipboardGetSequenceNumber())
	return nil
}

func writeFilePaths(filePaths []string) error {
	return writeFilePathsIfSequence(filePaths, 0)
}

func writeFilePathsIfSequence(filePaths []string, expectedSeq uint64) error {
	trimmedPaths := make([]string, 0, len(filePaths))
	for _, filePath := range filePaths {
		trimmedPath := strings.TrimSpace(filePath)
		if trimmedPath == "" {
			continue
		}
		trimmedPaths = append(trimmedPaths, trimmedPath)
	}

	if len(trimmedPaths) == 0 {
		return fmt.Errorf("clipboard: file paths are empty")
	}

	buffer := make([]uint16, 0)
	for _, filePath := range trimmedPaths {
		encodedPath := utf16Encode(filePath)
		buffer = append(buffer, encodedPath...)
	}
	buffer = append(buffer, 0)

	var ret C.int
	if expectedSeq != 0 {
		ret = C.clipboardWriteFilePathsIfSequence((*C.wchar_t)(unsafe.Pointer(&buffer[0])), C.int(len(buffer)), C.DWORD(expectedSeq))
	} else {
		ret = C.clipboardWriteFilePaths((*C.wchar_t)(unsafe.Pointer(&buffer[0])), C.int(len(buffer)))
	}
	if ret == C.CLIPBOARD_ERR_CHANGED {
		return errClipboardChanged
	}
	if ret != 0 {
		return fmt.Errorf("clipboard: writeFilePaths failed (code=%d)", int(ret))
	}

	lastSeqNum = uint32(C.clipboardGetSequenceNumber())
	return nil
}

func writeAnimatedGIFFile(filePath string) error {
	return writeAnimatedGIFFileIfSequence(filePath, 0)
}

func writeAnimatedGIFFileIfSequence(filePath string, expectedSeq uint64) error {
	filePath = strings.TrimSpace(filePath)
	if filePath == "" {
		return fmt.Errorf("clipboard: gif file path is empty")
	}

	gifData, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("clipboard: read gif file: %w", err)
	}
	if !isGIFBytes(gifData) {
		return fmt.Errorf("clipboard: file is not a GIF")
	}

	buffer := utf16Encode(filePath)
	buffer = append(buffer, 0)

	var cGIF *C.uchar
	cGIFLen := C.int(0)
	if len(gifData) > 0 {
		cGIF = (*C.uchar)(unsafe.Pointer(&gifData[0]))
		cGIFLen = C.int(len(gifData))
	}

	var ret C.int
	if expectedSeq != 0 {
		ret = C.clipboardWriteAnimatedGIFIfSequence(
			(*C.wchar_t)(unsafe.Pointer(&buffer[0])),
			C.int(len(buffer)),
			cGIF,
			cGIFLen,
			C.DWORD(expectedSeq),
		)
	} else {
		ret = C.clipboardWriteAnimatedGIF(
			(*C.wchar_t)(unsafe.Pointer(&buffer[0])),
			C.int(len(buffer)),
			cGIF,
			cGIFLen,
		)
	}
	if ret == C.CLIPBOARD_ERR_CHANGED {
		return errClipboardChanged
	}
	if ret != 0 {
		return fmt.Errorf("clipboard: writeAnimatedGIF failed (code=%d)", int(ret))
	}

	lastSeqNum = uint32(C.clipboardGetSequenceNumber())
	return nil
}

func writeImageData(img image.Image) error {
	return writeImageDataIfSequence(img, 0)
}

// writePNGFile skips rasterization on a cache hit and only rebuilds the DIB on a miss.
func writePNGFile(path string, dib []byte) error {
	payload, err := loadEncodedPNG(path)
	if err != nil {
		return err
	}
	if len(dib) > 0 {
		return writeImageBytes(payload.png, dib)
	}
	img, err := png.Decode(bytes.NewReader(payload.png))
	if err != nil {
		return err
	}
	return writeImageWithPNG(img, payload.png, 0)
}

func writeImageDataIfSequence(img image.Image, expectedSeq uint64) error {
	// Encode outside clipboard lock
	var pngData []byte
	pngBuf := new(bytes.Buffer)
	if err := png.Encode(pngBuf, img); err == nil {
		pngData = pngBuf.Bytes()
	}

	return writeImageWithPNG(img, pngData, expectedSeq)
}

// writeImageWithPNG converts just the compatibility bitmap before opening the clipboard.
func writeImageWithPNG(img image.Image, pngData []byte, expectedSeq uint64) error {
	const fileHeaderLen = 14
	bmpBuf := new(bytes.Buffer)
	if err := bmp.Encode(bmpBuf, img); err != nil {
		return fmt.Errorf("clipboard: failed to encode image to BMP: %w", err)
	}
	bmpData := bmpBuf.Bytes()
	if len(bmpData) <= fileHeaderLen {
		return fmt.Errorf("clipboard: invalid BMP data: too short")
	}
	dibData := bmpData[fileHeaderLen:]

	return writeImageBytesIfSequence(pngData, dibData, expectedSeq)
}

func writeImageBytes(pngData []byte, dibData []byte) error {
	return writeImageBytesIfSequence(pngData, dibData, 0)
}

func writeImageBytesIfSequence(pngData []byte, dibData []byte, expectedSeq uint64) error {
	if len(dibData) == 0 {
		return fmt.Errorf("clipboard: DIB data is empty")
	}

	start := time.Now()

	var cPNG *C.uchar
	cPNGLen := C.int(0)
	if len(pngData) > 0 {
		cPNG = (*C.uchar)(unsafe.Pointer(&pngData[0]))
		cPNGLen = C.int(len(pngData))
	}
	cDIB := (*C.uchar)(unsafe.Pointer(&dibData[0]))
	cDIBLen := C.int(len(dibData))

	var ret C.int
	if expectedSeq != 0 {
		ret = C.clipboardWriteImageIfSequence(cPNG, cPNGLen, cDIB, cDIBLen, C.DWORD(expectedSeq))
	} else {
		ret = C.clipboardWriteImage(cPNG, cPNGLen, cDIB, cDIBLen)
	}

	if d := time.Since(start); d > 200*time.Millisecond {
		util.GetLogger().Warn(util.NewTraceContext(), fmt.Sprintf("clipboard: writeImageBytes took %s (pngBytes=%d dibBytes=%d)", d.String(), len(pngData), len(dibData)))
	}

	if ret == C.CLIPBOARD_ERR_CHANGED {
		return errClipboardChanged
	}
	if ret != 0 {
		return fmt.Errorf("clipboard: writeImage failed (code=%d)", int(ret))
	}

	lastSeqNum = uint32(C.clipboardGetSequenceNumber())
	return nil
}

func isClipboardChanged() bool {
	seqNum := uint32(C.clipboardGetSequenceNumber())
	if seqNum == 0 {
		return false
	}
	if seqNum != lastSeqNum {
		lastSeqNum = seqNum
		return true
	}
	return false
}

func isClipboardSensitive() bool {
	return C.clipboardIsSensitive() != 0
}

func readClipboardSequenceNumber() uint64 {
	return uint64(C.clipboardGetSequenceNumber())
}

func platformRevisionSupported() bool {
	return true
}

func buildWatchSnapshot() string {
	buf := make([]byte, 1024)
	n := C.clipboardGetDiagnosticInfo((*C.char)(unsafe.Pointer(&buf[0])), C.int(len(buf)))
	if n <= 0 {
		return ""
	}
	return string(buf[:int(n)])
}

func checkPlatformAfterWake() {}

func defaultIgnoredApplications() []DefaultIgnoredApp {
	return nil
}

func logClipboardDiagnostic(message string) {
	if !shouldEmitClipboardDiagLog() {
		return
	}
	util.GetLogger().Warn(util.NewTraceContext(), message)
}

func shouldEmitClipboardDiagLog() bool {
	now := time.Now().UnixMilli()
	last := atomic.LoadInt64(&lastClipboardDiagLogTs)
	if now-last < clipboardDiagLogThrottleMs {
		return false
	}
	return atomic.CompareAndSwapInt64(&lastClipboardDiagLogTs, last, now)
}

// utf16Decode converts a UTF-16 slice to a Go string.
func utf16Decode(s []uint16) string {
	runes := make([]rune, 0, len(s))
	for i := 0; i < len(s); {
		r := rune(s[i])
		if r >= 0xD800 && r <= 0xDBFF && i+1 < len(s) {
			r2 := rune(s[i+1])
			if r2 >= 0xDC00 && r2 <= 0xDFFF {
				r = (r-0xD800)*0x400 + (r2 - 0xDC00) + 0x10000
				i += 2
				runes = append(runes, r)
				continue
			}
		}
		runes = append(runes, r)
		i++
	}
	return string(runes)
}

// utf16Encode converts a Go string to a null-terminated UTF-16 slice.
func utf16Encode(s string) []uint16 {
	result := make([]uint16, 0, len(s)+1)
	for _, r := range s {
		if r >= 0x10000 {
			r -= 0x10000
			result = append(result, uint16(r/0x400+0xD800))
			result = append(result, uint16(r%0x400+0xDC00))
		} else {
			result = append(result, uint16(r))
		}
	}
	result = append(result, 0)
	return result
}
