package clipboard

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation -framework Cocoa -framework ImageIO
#include <stdlib.h>

char* GetClipboardText();
char* GetAllClipboardFilePaths();
unsigned char *GetClipboardImage(size_t *length);
unsigned char *GetClipboardImageSnapshot(size_t *length, int *tiff);
int CaptureClipboardImageSnapshot(const char *stagePath, size_t spillThreshold, unsigned char **outData, size_t *outLength, int *outTIFF, int *outStaged, int *outWidth, int *outHeight);
int GetClipboardSnapshotDimensions(const unsigned char *data, size_t length, int *width, int *height);
unsigned char *DecodeClipboardSnapshot(const unsigned char *data, size_t length, size_t *outputLength);
_Bool WriteClipboardText(const char *text, _Bool concealed, _Bool transient);
void WriteClipboardFiles(const char **filePaths, int count);
void WriteClipboardImage(const char *imageData, int length);
void WriteClipboardAnimatedGIF(const char *filePath, const unsigned char *gifData, int gifLen);
_Bool hasClipboardChanged();
_Bool IsClipboardSensitive();
long long GetClipboardChangeCount();
int GetClipboardContentType();
char* GetAppDisplayName(const char *path);
*/
import "C"
import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"strings"
	"sync"
	"unsafe"

	"github.com/samber/lo"
)

// AppKit's NSPasteboard is not safe for concurrent multi-thread access.
var darwinPasteboardMu sync.Mutex

// readClipboardContentType detects the current clipboard content type.
func readClipboardContentType() Type {
	darwinPasteboardMu.Lock()
	defer darwinPasteboardMu.Unlock()

	t := C.GetClipboardContentType()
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
	darwinPasteboardMu.Lock()
	defer darwinPasteboardMu.Unlock()

	text := C.GetClipboardText()
	if text != nil {
		defer C.free(unsafe.Pointer(text))
		return C.GoString(text), nil
	}

	return "", noDataErr
}

func readFilePaths() ([]string, error) {
	darwinPasteboardMu.Lock()
	defer darwinPasteboardMu.Unlock()

	cstr := C.GetAllClipboardFilePaths()
	if cstr != nil {
		defer C.free(unsafe.Pointer(cstr))
		filePaths := strings.Split(C.GoString(cstr), "\n")
		filePaths = lo.Filter(filePaths, func(s string, _ int) bool {
			return s != ""
		})
		return filePaths, nil
	}

	return nil, noDataErr
}

func readImage() (image.Image, error) {
	darwinPasteboardMu.Lock()
	var length C.size_t
	imageData := C.GetClipboardImage(&length)
	if imageData == nil {
		darwinPasteboardMu.Unlock()
		return nil, noDataErr
	}
	pngBytes := C.GoBytes(unsafe.Pointer(imageData), C.int(length))
	C.free(unsafe.Pointer(imageData))
	darwinPasteboardMu.Unlock()

	imgReader := bytes.NewReader(pngBytes)
	img, _, err := image.Decode(imgReader)
	if err != nil {
		return nil, fmt.Errorf("failed to decode image: %v", err)
	}
	return img, nil
}

// readImageSnapshot captures native encoded data without NSImage rasterization.
func readImageSnapshot() (*ImageSnapshot, error) {
	darwinPasteboardMu.Lock()
	var length C.size_t
	var tiff C.int
	imageData := C.GetClipboardImageSnapshot(&length, &tiff)
	if imageData == nil {
		darwinPasteboardMu.Unlock()
		return nil, noDataErr
	}
	data := C.GoBytes(unsafe.Pointer(imageData), C.int(length))
	C.free(unsafe.Pointer(imageData))
	darwinPasteboardMu.Unlock()

	if tiff != 0 {
		// AppKit accepts TIFF variants outside Go's decoder. Only inspect dimensions here.
		var width, height C.int
		if len(data) == 0 || C.GetClipboardSnapshotDimensions((*C.uchar)(unsafe.Pointer(&data[0])), C.size_t(len(data)), &width, &height) == 0 {
			return nil, errors.New("clipboard: invalid TIFF dimensions")
		}
		return &ImageSnapshot{bounds: image.Rect(0, 0, int(width), int(height)), data: data, native: true}, nil
	}
	return encodedImageSnapshot(data)
}

// readWatchImageSnapshot spills large pasteboard images directly to disk so Go never allocates them.
func readWatchImageSnapshot() (*ImageSnapshot, error) {
	f, err := os.CreateTemp("", "wox-clip-stage-*")
	if err != nil {
		return readImageSnapshot()
	}
	stagePath := f.Name()
	_ = f.Close()
	cPath := C.CString(stagePath)
	defer C.free(unsafe.Pointer(cPath))

	darwinPasteboardMu.Lock()
	var cData *C.uchar
	var length C.size_t
	var tiff, staged, width, height C.int
	ok := C.CaptureClipboardImageSnapshot(cPath, C.size_t(directStageClipboardImageBytes), &cData, &length, &tiff, &staged, &width, &height)
	if ok == 0 {
		darwinPasteboardMu.Unlock()
		_ = os.Remove(stagePath)
		return nil, noDataErr
	}
	var data []byte
	if staged == 0 && cData != nil {
		data = C.GoBytes(unsafe.Pointer(cData), C.int(length))
		C.free(unsafe.Pointer(cData))
	}
	darwinPasteboardMu.Unlock()

	if staged == 0 {
		_ = os.Remove(stagePath)
		if tiff != 0 {
			return &ImageSnapshot{bounds: image.Rect(0, 0, int(width), int(height)), data: data, native: true}, nil
		}
		return encodedImageSnapshot(data)
	}

	if tiff != 0 {
		return &ImageSnapshot{bounds: image.Rect(0, 0, int(width), int(height)), stagedPath: stagePath, native: true}, nil
	}
	snap, err := encodedImageSnapshotFile(stagePath)
	if err != nil {
		_ = os.Remove(stagePath)
		return nil, err
	}
	return snap, nil
}

// Decode the captured TIFF rather than asking the pasteboard for the current image again.
func decodeNativeSnapshotWithPNG(data []byte) (image.Image, []byte, error) {
	if len(data) == 0 {
		return nil, nil, noDataErr
	}
	var length C.size_t
	output := C.DecodeClipboardSnapshot((*C.uchar)(unsafe.Pointer(&data[0])), C.size_t(len(data)), &length)
	if output == nil {
		return nil, nil, errors.New("clipboard: could not decode native image")
	}
	pngBytes := C.GoBytes(unsafe.Pointer(output), C.int(length))
	C.free(unsafe.Pointer(output))
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		return nil, nil, err
	}
	return img, pngBytes, nil
}

// clipboardSequenceMatchesLocked checks whether NSPasteboard still matches expectedSeq.
// An expectedSeq of 0 skips the check (unconditional write). Because macOS NSPasteboard
// lacks a cross-process exclusive lock like Windows OpenClipboard, this narrows the race
// window after encoding/file I/O rather than guaranteeing cross-process atomicity.
func clipboardSequenceMatchesLocked(expectedSeq uint64) bool {
	if expectedSeq == 0 {
		return true
	}
	count := C.GetClipboardChangeCount()
	return count >= 0 && uint64(count) == expectedSeq
}

func writeTextData(text string) error {
	return writeTextDataIfSequence(text, 0)
}

func writeTextDataIfSequence(text string, expectedSeq uint64) error {
	cText := C.CString(text)
	defer C.free(unsafe.Pointer(cText))
	darwinPasteboardMu.Lock()
	defer darwinPasteboardMu.Unlock()
	if !clipboardSequenceMatchesLocked(expectedSeq) {
		return errClipboardChanged
	}
	if !bool(C.WriteClipboardText(cText, false, false)) {
		return errors.New("clipboard: failed to publish text")
	}

	return nil
}

// writeMarkedText publishes all flavors in the same pasteboard item.
func writeMarkedText(text string, concealed, transient bool) error {
	if strings.ContainsRune(text, 0) {
		return errors.New("clipboard: invalid text")
	}
	cText := C.CString(text)
	defer C.free(unsafe.Pointer(cText))
	darwinPasteboardMu.Lock()
	defer darwinPasteboardMu.Unlock()
	if !bool(C.WriteClipboardText(cText, C._Bool(concealed), C._Bool(transient))) {
		return errors.New("clipboard: failed to publish private text")
	}
	return nil
}

func writeFilePaths(filePaths []string) error {
	return writeFilePathsIfSequence(filePaths, 0)
}

func writeFilePathsIfSequence(filePaths []string, expectedSeq uint64) error {
	cFilePaths := make([]*C.char, 0, len(filePaths))
	for _, filePath := range filePaths {
		trimmedPath := strings.TrimSpace(filePath)
		if trimmedPath == "" {
			continue
		}
		cFilePaths = append(cFilePaths, C.CString(trimmedPath))
	}

	for _, cFilePath := range cFilePaths {
		defer C.free(unsafe.Pointer(cFilePath))
	}

	if len(cFilePaths) == 0 {
		return errors.New("file paths are empty")
	}

	darwinPasteboardMu.Lock()
	defer darwinPasteboardMu.Unlock()
	if !clipboardSequenceMatchesLocked(expectedSeq) {
		return errClipboardChanged
	}
	C.WriteClipboardFiles((**C.char)(unsafe.Pointer(&cFilePaths[0])), C.int(len(cFilePaths)))
	return nil
}

func writeAnimatedGIFFile(filePath string) error {
	return writeAnimatedGIFFileIfSequence(filePath, 0)
}

func writeAnimatedGIFFileIfSequence(filePath string, expectedSeq uint64) error {
	filePath = strings.TrimSpace(filePath)
	if filePath == "" {
		return errors.New("clipboard: gif file path is empty")
	}

	gifData, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("clipboard: read gif file: %w", err)
	}
	if !isGIFBytes(gifData) {
		return errors.New("clipboard: file is not a GIF")
	}

	var cGIF *C.uchar
	cGIFLen := C.int(0)
	if len(gifData) > 0 {
		cGIF = (*C.uchar)(unsafe.Pointer(&gifData[0]))
		cGIFLen = C.int(len(gifData))
	}

	cPath := C.CString(filePath)
	defer C.free(unsafe.Pointer(cPath))
	darwinPasteboardMu.Lock()
	defer darwinPasteboardMu.Unlock()
	if !clipboardSequenceMatchesLocked(expectedSeq) {
		return errClipboardChanged
	}
	C.WriteClipboardAnimatedGIF(cPath, cGIF, cGIFLen)
	return nil
}

func writeImageData(img image.Image) error {
	return writeImageDataIfSequence(img, 0)
}

func writeImageDataIfSequence(img image.Image, expectedSeq uint64) error {
	buf := new(bytes.Buffer)
	err := png.Encode(buf, img)
	if err != nil {
		return err
	}

	data := buf.Bytes()
	darwinPasteboardMu.Lock()
	defer darwinPasteboardMu.Unlock()
	if !clipboardSequenceMatchesLocked(expectedSeq) {
		return errClipboardChanged
	}
	C.WriteClipboardImage((*C.char)(unsafe.Pointer(&data[0])), C.int(len(data)))
	return nil
}

func writeImageBytes(pngData []byte, dibData []byte) error {
	return writeImageBytesIfSequence(pngData, dibData, 0)
}

func writeImageBytesIfSequence(pngData []byte, dibData []byte, expectedSeq uint64) error {
	if len(pngData) == 0 {
		return errors.New("png data is empty")
	}

	darwinPasteboardMu.Lock()
	defer darwinPasteboardMu.Unlock()
	if !clipboardSequenceMatchesLocked(expectedSeq) {
		return errClipboardChanged
	}
	C.WriteClipboardImage((*C.char)(unsafe.Pointer(&pngData[0])), C.int(len(pngData)))
	return nil
}

func isClipboardChanged() bool {
	darwinPasteboardMu.Lock()
	defer darwinPasteboardMu.Unlock()
	return bool(C.hasClipboardChanged())
}

func isClipboardSensitive() bool {
	darwinPasteboardMu.Lock()
	defer darwinPasteboardMu.Unlock()
	return bool(C.IsClipboardSensitive())
}

func readClipboardSequenceNumber() uint64 {
	darwinPasteboardMu.Lock()
	defer darwinPasteboardMu.Unlock()
	count := C.GetClipboardChangeCount()
	if count < 0 {
		return 0
	}
	return uint64(count)
}

func platformRevisionSupported() bool {
	return true
}

func buildWatchSnapshot() string {
	return ""
}

func checkPlatformAfterWake() {}

type macDefaultIgnoredAppSpec struct {
	identity     string
	fallbackName string
	paths        []string
}

var macDefaultIgnoredAppSpecs = []macDefaultIgnoredAppSpec{
	{
		identity:     "com.apple.Passwords",
		fallbackName: "Passwords",
		paths:        []string{"/System/Applications/Passwords.app"},
	},
	{
		identity:     "com.apple.keychainaccess",
		fallbackName: "Keychain Access",
		paths: []string{
			"/System/Library/CoreServices/Applications/Keychain Access.app",
			"/System/Applications/Utilities/Keychain Access.app",
		},
	},
}

func resolveDefaultIgnoredApplications(specs []macDefaultIgnoredAppSpec, existsFn func(string) bool, displayNameFn func(string) string) []DefaultIgnoredApp {
	apps := make([]DefaultIgnoredApp, 0, len(specs))
	for _, spec := range specs {
		selectedPath := ""
		for _, path := range spec.paths {
			if existsFn(path) {
				selectedPath = path
				break
			}
		}
		if selectedPath == "" {
			continue
		}
		name := strings.TrimSpace(displayNameFn(selectedPath))
		if name == "" {
			name = spec.fallbackName
		}
		apps = append(apps, DefaultIgnoredApp{
			Name:     name,
			Identity: spec.identity,
			Path:     selectedPath,
		})
	}
	return apps
}

func defaultIgnoredApplications() []DefaultIgnoredApp {
	return resolveDefaultIgnoredApplications(
		macDefaultIgnoredAppSpecs,
		func(path string) bool {
			_, err := os.Stat(path)
			return err == nil
		},
		func(path string) string {
			cPath := C.CString(path)
			defer C.free(unsafe.Pointer(cPath))
			cName := C.GetAppDisplayName(cPath)
			if cName == nil {
				return ""
			}
			defer C.free(unsafe.Pointer(cName))
			return C.GoString(cName)
		},
	)
}
