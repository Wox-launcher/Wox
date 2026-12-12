package fileicon

import (
	"context"
	"errors"
	"fmt"
	"image"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
	"wox/util"

	"github.com/go-ole/go-ole"
	win "github.com/lxn/win"
)

var fileTypeIconWorker = newShellFileTypeIconWorker(readShellFileTypeIcon)

// shellFileTypeIconWorker keeps Shell type queries on one COM STA thread.
// Unbuffered requests bound native work; buffered replies let callers cancel
// without leaving the worker blocked when a Windows call eventually returns.
type shellFileTypeIconWorker struct {
	start    sync.Once
	requests chan shellFileTypeIconRequest
	done     chan struct{}
	read     func(context.Context, string, int) (image.Image, error)
}

type shellFileTypeIconRequest struct {
	ctx      context.Context
	ext      string
	size     int
	response chan shellFileTypeIconResponse
}

type shellFileTypeIconResponse struct {
	image image.Image
	err   error
}

func newShellFileTypeIconWorker(read func(context.Context, string, int) (image.Image, error)) *shellFileTypeIconWorker {
	return &shellFileTypeIconWorker{requests: make(chan shellFileTypeIconRequest), done: make(chan struct{}), read: read}
}

// load waits for the Shell result or cancellation, including while work is queued.
// Windows calls already in progress cannot be interrupted by context cancellation.
func (w *shellFileTypeIconWorker) load(ctx context.Context, ext string, size int) (image.Image, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	w.start.Do(func() { util.Go(context.Background(), "Shell file-type icon worker", w.run) })
	request := shellFileTypeIconRequest{ctx: ctx, ext: ext, size: size, response: make(chan shellFileTypeIconResponse, 1)}
	select {
	case w.requests <- request:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-w.done:
		return nil, errors.New("Shell file-type icon worker stopped")
	}
	select {
	case response := <-request.response:
		return response.image, response.err
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-w.done:
		return nil, errors.New("Shell file-type icon worker stopped")
	}
}

// run initializes COM once and owns all native type-icon operations on its thread.
func (w *shellFileTypeIconWorker) run() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// Release callers if COM initialization fails or a recoverable bridge panic occurs.
	defer close(w.done)
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		if oleErr, ok := err.(*ole.OleError); !ok || oleErr.Code() != 1 {
			util.GetLogger().Warn(context.Background(), fmt.Sprintf("Shell file-type icon COM initialization failed: %v", err))
			return
		}
	}
	defer ole.CoUninitialize()
	for request := range w.requests {
		var response shellFileTypeIconResponse
		if err := request.ctx.Err(); err != nil {
			response.err = err
		} else {
			response.image, response.err = w.read(request.ctx, request.ext, request.size)
		}
		request.response <- response
	}
}

// readShellFileTypeIcon queries the Shell using only a file extension.
// size is a physical-pixel budget; Shell flags select system small/large artwork,
// whose actual dimensions are preserved for the existing image sizing pipeline.
func readShellFileTypeIcon(ctx context.Context, ext string, size int) (image.Image, error) {
	path, err := syscall.UTF16PtrFromString(ext)
	if err != nil {
		return nil, err
	}
	shellIconMu.Lock()
	defer shellIconMu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	flags := SHGFI_ICON | SHGFI_USEFILEATTRIBUTES | SHGFI_LARGEICON
	if size <= 16 {
		flags |= SHGFI_SMALLICON
	}
	var info shFileInfo
	result, _, _ := shGetFileInfo.Call(uintptr(unsafe.Pointer(path)), FILE_ATTRIBUTE_NORMAL, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info), uintptr(flags))
	if info.HIcon != 0 {
		defer win.DestroyIcon(info.HIcon)
	}
	// SHGetFileInfo reports success through its return value, not last-error.
	if result == 0 || info.HIcon == 0 {
		return nil, fmt.Errorf("SHGetFileInfoW returned no icon for %q", ext)
	}
	return convertIconToImage(ctx, info.HIcon)
}
