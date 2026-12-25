package clipboard

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/image/bmp"
)

// TestNativeWritesSurviveOwnerCleanup checks every native writer after its temporary HWND is destroyed.
func TestNativeWritesSurviveOwnerCleanup(t *testing.T) {
	previous, err := Read()
	if err == nil {
		t.Cleanup(func() {
			if err := Write(previous); err != nil {
				t.Errorf("restore clipboard: %v", err)
			}
		})
	}

	text := "Wox 🤖"
	if err := WriteText(text); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadText(); err != nil || got != text {
		t.Fatalf("text after owner cleanup = %q, %v", got, err)
	}

	path := filepath.Join(t.TempDir(), "image.gif")
	img := image.NewPaletted(image.Rect(0, 0, 2, 2), color.Palette{color.White})
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	err = gif.Encode(file, img, nil)
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("create GIF: %v, %v", err, closeErr)
	}
	if err := Write(&FilePathData{FilePaths: []string{path}}); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadFilePaths(); err != nil || len(got) != 1 || got[0] != path {
		t.Fatalf("files after owner cleanup = %v, %v", got, err)
	}
	if err := WriteAnimatedGIF(path); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadFilePaths(); err != nil || len(got) != 1 || got[0] != path {
		t.Fatalf("GIF file after owner cleanup = %v, %v", got, err)
	}
	if err := Write(&ImageData{Image: img}); err != nil {
		t.Fatal(err)
	}
	snapshot, err := ReadImageSnapshot()
	if err != nil || snapshot == nil || snapshot.Bounds() != img.Bounds() {
		t.Fatalf("image after owner cleanup = %v, %v", snapshot, err)
	}
	defer snapshot.Release()
	decoded, err := snapshot.Decode(0)
	if err != nil || color.RGBAModel.Convert(decoded.At(0, 0)) != color.RGBAModel.Convert(img.At(0, 0)) {
		t.Fatalf("image pixels after owner cleanup: %v", err)
	}

	// Both cached and rebuilt DIBs must remain readable after the message-only owner exits.
	var encoded, bitmap bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	if err := bmp.Encode(&bitmap, img); err != nil {
		t.Fatal(err)
	}
	pngPath := filepath.Join(t.TempDir(), "cached.png")
	if err := os.WriteFile(pngPath, encoded.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	for _, dib := range [][]byte{bitmap.Bytes()[14:], nil} {
		if err := WriteText("clear previous image"); err != nil {
			t.Fatal(err)
		}
		if err := WritePNGFile(pngPath, dib); err != nil {
			t.Fatal(err)
		}
		got, err := ReadImageSnapshot()
		if err != nil || got == nil || got.Bounds() != img.Bounds() {
			t.Fatalf("restored PNG with %d cached DIB bytes: %v, %v", len(dib), got, err)
		}
		got.Release()
	}
}

// TestWindowsSensitiveClipboardMarkers verifies ExcludeClipboardContentFromMonitorProcessing
// and the DWORD semantics of CanIncludeInClipboardHistory (0=exclude, non-zero=allow).
func TestWindowsSensitiveClipboardMarkers(t *testing.T) {
	previous, err := Read()
	if err == nil {
		t.Cleanup(func() {
			_ = Write(previous)
		})
	}

	user32 := syscall.NewLazyDLL("user32.dll")
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	procOpenClipboard := user32.NewProc("OpenClipboard")
	procCloseClipboard := user32.NewProc("CloseClipboard")
	procEmptyClipboard := user32.NewProc("EmptyClipboard")
	procRegisterFormat := user32.NewProc("RegisterClipboardFormatW")
	procSetClipboardData := user32.NewProc("SetClipboardData")
	procGlobalAlloc := kernel32.NewProc("GlobalAlloc")
	procGlobalLock := kernel32.NewProc("GlobalLock")
	procGlobalUnlock := kernel32.NewProc("GlobalUnlock")
	procGlobalFree := kernel32.NewProc("GlobalFree")

	const (
		cfUnicodeText = 13
		gmemMoveable  = 0x0002
	)

	setFormatBytes := func(format uintptr, data []byte) {
		t.Helper()
		hMem, _, allocErr := procGlobalAlloc.Call(gmemMoveable, uintptr(len(data)))
		if hMem == 0 {
			t.Fatalf("GlobalAlloc failed: %v", allocErr)
		}
		ptr, _, lockErr := procGlobalLock.Call(hMem)
		if ptr == 0 {
			procGlobalFree.Call(hMem)
			t.Fatalf("GlobalLock failed: %v", lockErr)
		}
		dst := unsafe.Slice((*byte)(unsafe.Pointer(ptr)), len(data))
		copy(dst, data)
		procGlobalUnlock.Call(hMem)
		ret, _, setErr := procSetClipboardData.Call(format, hMem)
		if ret == 0 {
			procGlobalFree.Call(hMem)
			t.Fatalf("SetClipboardData failed: %v", setErr)
		}
	}

	registerFormat := func(name string) uintptr {
		t.Helper()
		p, ptrErr := syscall.UTF16PtrFromString(name)
		if ptrErr != nil {
			t.Fatal(ptrErr)
		}
		fmtID, _, callErr := procRegisterFormat.Call(uintptr(unsafe.Pointer(p)))
		if fmtID == 0 {
			t.Fatalf("RegisterClipboardFormatW(%q) failed: %v", name, callErr)
		}
		return fmtID
	}

	writeTextWithFormats := func(text string, extra map[uintptr][]byte) {
		t.Helper()
		ret, _, openErr := procOpenClipboard.Call(0)
		if ret == 0 {
			t.Fatalf("OpenClipboard failed: %v", openErr)
		}
		defer procCloseClipboard.Call()
		if r, _, emptyErr := procEmptyClipboard.Call(); r == 0 {
			t.Fatalf("EmptyClipboard failed: %v", emptyErr)
		}
		u16 := utf16Encode(text)
		textBytes := unsafe.Slice((*byte)(unsafe.Pointer(&u16[0])), len(u16)*2)
		setFormatBytes(cfUnicodeText, textBytes)
		for fmtID, payload := range extra {
			setFormatBytes(fmtID, payload)
		}
	}

	dwordBytes := func(v uint32) []byte {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], v)
		return b[:]
	}

	excludeFmt := registerFormat("ExcludeClipboardContentFromMonitorProcessing")
	canIncludeFmt := registerFormat("CanIncludeInClipboardHistory")

	writeTextWithFormats("normal", nil)
	if isClipboardSensitive() {
		t.Fatal("normal text must not be treated as sensitive")
	}

	writeTextWithFormats("excluded", map[uintptr][]byte{excludeFmt: {1}})
	if !isClipboardSensitive() {
		t.Fatal("ExcludeClipboardContentFromMonitorProcessing must be treated as sensitive")
	}
	if got, readErr := ReadText(); readErr != nil || got != "excluded" {
		t.Fatalf("ReadText on excluded clipboard = %q, %v", got, readErr)
	}

	writeTextWithFormats("history-off", map[uintptr][]byte{canIncludeFmt: dwordBytes(0)})
	if !isClipboardSensitive() {
		t.Fatal("CanIncludeInClipboardHistory=0 must be treated as sensitive")
	}

	writeTextWithFormats("history-on", map[uintptr][]byte{canIncludeFmt: dwordBytes(1)})
	if isClipboardSensitive() {
		t.Fatal("CanIncludeInClipboardHistory=1 must not be treated as sensitive")
	}

	writeTextWithFormats("both", map[uintptr][]byte{
		excludeFmt:    {1},
		canIncludeFmt: dwordBytes(1),
	})
	if !isClipboardSensitive() {
		t.Fatal("ExcludeClipboardContentFromMonitorProcessing must win over CanIncludeInClipboardHistory=1")
	}
}

func TestWindowsConditionalWriteChecksSequenceAfterOpenClipboard(t *testing.T) {
	previous, err := Read()
	if err == nil {
		t.Cleanup(func() {
			_ = Write(previous)
		})
	}

	if err := WriteText("initial"); err != nil {
		t.Fatalf("seed clipboard: %v", err)
	}
	seqBefore := readClipboardSequenceNumber()
	if seqBefore == 0 {
		t.Fatal("expected non-zero Windows clipboard sequence number")
	}

	// Stale sequence must skip without modifying clipboard contents or sequence.
	err = writeTextDataIfSequence("stale", seqBefore+1)
	if !errors.Is(err, errClipboardChanged) {
		t.Fatalf("expected errClipboardChanged, got %v", err)
	}
	if got, readErr := ReadText(); readErr != nil || got != "initial" {
		t.Fatalf("clipboard text changed on stale write: %q, %v", got, readErr)
	}
	if seqAfter := readClipboardSequenceNumber(); seqAfter != seqBefore {
		t.Fatalf("clipboard sequence changed on stale write: before=%d after=%d", seqBefore, seqAfter)
	}

	// Matching sequence succeeds and updates the clipboard.
	if err := writeTextDataIfSequence("updated", seqBefore); err != nil {
		t.Fatalf("expected matching sequence write to succeed, got %v", err)
	}
	if got, readErr := ReadText(); readErr != nil || got != "updated" {
		t.Fatalf("expected updated text, got %q, %v", got, readErr)
	}

	// Simulated concurrent write between WriteIfUnchanged check and ConditionalWriter write must skip.
	rev1, supported := Revision()
	if !supported {
		t.Fatal("expected clipboard revision support on Windows")
	}
	written, ok, rev2, err := WriteIfUnchanged(rev1, func(writer *ConditionalWriter) error {
		if writeErr := writeTextData("concurrent"); writeErr != nil {
			return writeErr
		}
		return writer.WriteText("stale-overwrite")
	})
	if err != nil || !ok || written {
		t.Fatalf("expected concurrent write to skip, got written=%v ok=%v err=%v", written, ok, err)
	}
	if rev2 == "" || rev2 == rev1 {
		t.Fatalf("expected revision to advance past %q, got %q", rev1, rev2)
	}
	if got, readErr := ReadText(); readErr != nil || got != "concurrent" {
		t.Fatalf("expected concurrent text preserved, got %q, %v", got, readErr)
	}
}
