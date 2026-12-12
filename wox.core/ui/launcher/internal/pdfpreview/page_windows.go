package pdfpreview

import (
	"bytes"
	"context"
	"image"
	"image/draw"
	"image/png"
	"math"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The WinRT PDF API is available to desktop processes. Use its ABI directly
// so builds with MinGW do not need C++/WinRT or a bundled PDF engine.
var (
	pngEncoderID    = guid("{27949969-876A-41D7-9447-568F6A35A4DC}")
	combase         = windows.NewLazySystemDLL("combase.dll")
	shcore          = windows.NewLazySystemDLL("shcore.dll")
	roInit          = combase.NewProc("RoInitialize")
	roUninit        = combase.NewProc("RoUninitialize")
	createString    = combase.NewProc("WindowsCreateString")
	deleteString    = combase.NewProc("WindowsDeleteString")
	getFactory      = combase.NewProc("RoGetActivationFactory")
	activate        = combase.NewProc("RoActivateInstance")
	fileStream      = shcore.NewProc("CreateRandomAccessStreamOnFile")
	asStream        = shcore.NewProc("CreateStreamOverRandomAccessStream")
	randomAccessID  = guid("{905A0FE1-BC53-11DF-8C49-001E4FC686DA}")
	streamID        = guid("{0000000C-0000-0000-C000-000000000046}")
	staticsID       = guid("{433A0B5F-C007-4788-90F2-08143D922599}")
	renderOptionsID = guid("{3C98056F-B7CF-4C29-9A04-52D90267F425}")
	asyncInfoID     = guid("{00000036-0000-0000-C000-000000000046}")
)

func guid(id string) *windows.GUID {
	value, err := windows.GUIDFromString(id)
	if err != nil {
		panic(err)
	}
	return &value
}

type object struct{ table *[18]uintptr }

// COM entry points use HRESULT and native out parameters. Retain Go buffers
// for the whole syscall even if the goroutine's stack grows.
//
//go:uintptrescapes
func (o *object) call(slot int, args ...uintptr) bool {
	hr, _, _ := syscall.SyscallN(o.table[slot], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return int32(hr) >= 0
}

func (o *object) release() { o.call(2) }

// Resolve a WinRT activation factory, or instantiate and query its default object.
func create(class string, iid *windows.GUID, factory bool) *object {
	chars, err := windows.UTF16FromString(class)
	if err != nil {
		return nil
	}
	var name uintptr
	hr, _, _ := createString.Call(uintptr(unsafe.Pointer(&chars[0])), uintptr(len(chars)-1), uintptr(unsafe.Pointer(&name)))
	if int32(hr) < 0 {
		return nil
	}
	defer deleteString.Call(name)
	var out *object
	if factory {
		hr, _, _ = getFactory.Call(name, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
		if int32(hr) < 0 {
			return nil
		}
	} else {
		var instance *object
		hr, _, _ = activate.Call(name, uintptr(unsafe.Pointer(&instance)))
		if int32(hr) < 0 {
			return nil
		}
		defer instance.release()
		if !instance.call(0, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out))) {
			return nil
		}
	}
	return out
}

// IAsyncInfo is an IInspectable interface with Status at slot 7. Poll only on
// the rendering worker and ask WinRT to cancel when the selection changes.
func (op *object) wait(ctx context.Context) bool {
	var info *object
	if !op.call(0, uintptr(unsafe.Pointer(asyncInfoID)), uintptr(unsafe.Pointer(&info))) {
		return false
	}
	defer info.release()
	for {
		var status int32
		if !info.call(7, uintptr(unsafe.Pointer(&status))) {
			return false
		}
		if status != 0 {
			return status == 1
		}
		if ctx.Err() != nil {
			info.call(9)
			return false
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Render into an in-memory stream on the worker's apartment. Keep the page,
// document and source alive until the asynchronous renderer has finished.
func render(ctx context.Context, path string, index int) (*image.RGBA, int, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, 0, err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := roInit.Call(1)
	if int32(hr) < 0 {
		return nil, 0, errPage
	}
	defer roUninit.Call()
	var input, load, doc, page, action, stream *object
	hr, _, _ = fileStream.Call(uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(randomAccessID)), uintptr(unsafe.Pointer(&input)))
	if int32(hr) < 0 {
		return nil, 0, errPage
	}
	defer input.release()
	factory := create("Windows.Data.Pdf.PdfDocument", staticsID, true)
	if factory == nil {
		return nil, 0, errPage
	}
	defer factory.release()
	// IPdfDocumentStatics.LoadFromStreamAsync and IAsyncOperation.GetResults.
	if !factory.call(8, uintptr(unsafe.Pointer(input)), uintptr(unsafe.Pointer(&load))) {
		return nil, 0, errPage
	}
	defer load.release()
	if !load.wait(ctx) || !load.call(8, uintptr(unsafe.Pointer(&doc))) {
		return nil, 0, errPage
	}
	defer doc.release()
	var count uint32
	if !doc.call(7, uintptr(unsafe.Pointer(&count))) || index > int(count) || !doc.call(6, uintptr(index-1), uintptr(unsafe.Pointer(&page))) {
		return nil, 0, errPage
	}
	defer page.release()
	output := create("Windows.Storage.Streams.InMemoryRandomAccessStream", randomAccessID, false)
	if output == nil {
		return nil, 0, errPage
	}
	defer output.release()
	opts := create("Windows.Data.Pdf.PdfPageRenderOptions", renderOptionsID, false)
	if opts == nil {
		return nil, 0, errPage
	}
	defer opts.release()
	var size [2]float32
	if !page.call(10, uintptr(unsafe.Pointer(&size))) || !(size[0] > 0 && size[1] > 0) {
		return nil, 0, errPage
	}
	scale := MaxEdge / float64(max(size[0], size[1]))
	if scale == 0 {
		return nil, 0, errPage
	}
	width := max(1, int(math.Round(float64(size[0])*scale)))
	height := max(1, int(math.Round(float64(size[1])*scale)))
	// Explicitly choose the Windows PNG encoder. On the supported 64-bit
	// Windows ABIs the 16-byte GUID argument is passed by reference.
	if !opts.call(17, uintptr(unsafe.Pointer(pngEncoderID))) || !opts.call(9, uintptr(width)) || !opts.call(11, uintptr(height)) || !page.call(7, uintptr(unsafe.Pointer(output)), uintptr(unsafe.Pointer(opts)), uintptr(unsafe.Pointer(&action))) {
		return nil, 0, errPage
	}
	defer action.release()
	if !action.wait(ctx) || !action.call(8) {
		return nil, 0, errPage
	}
	hr, _, _ = asStream.Call(uintptr(unsafe.Pointer(output)), uintptr(unsafe.Pointer(streamID)), uintptr(unsafe.Pointer(&stream)))
	if int32(hr) < 0 {
		return nil, 0, errPage
	}
	defer stream.release()
	var length uint64
	if !stream.call(5, 0, 2, uintptr(unsafe.Pointer(&length))) || length == 0 || length > 32<<20 || !stream.call(5, 0, 0, 0) {
		return nil, 0, errPage
	}
	data := make([]byte, length)
	var n uint32
	if !stream.call(3, uintptr(unsafe.Pointer(&data[0])), uintptr(length), uintptr(unsafe.Pointer(&n))) || uint64(n) != length {
		return nil, 0, errPage
	}
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, 0, err
	}
	if rgba, ok := decoded.(*image.RGBA); ok {
		return rgba, int(count), nil
	}
	img := image.NewRGBA(decoded.Bounds())
	draw.Draw(img, img.Bounds(), decoded, image.Point{}, draw.Src)
	return img, int(count), nil
}
