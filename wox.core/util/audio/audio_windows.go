//go:build windows

package audio

/*
// ksguid supplies the IEEE float format GUID used by WASAPI playback.
#cgo LDFLAGS: -lksguid -lmfuuid -lole32 -lwinmm
#include <stdlib.h>
#include "audio_windows.h"
*/
import "C"

import (
	"context"
	"fmt"
	"image"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
	"wox/util"
)

const (
	sndAsync     = 0x00000001
	sndNoDefault = 0x00000002
	sndFilename  = 0x00020000
)

var (
	winmm          = syscall.NewLazyDLL("winmm.dll")
	procPlaySoundW = winmm.NewProc("PlaySoundW")
)

type windowsBackend struct{}

func newPlatformBackend() Backend {
	return &windowsBackend{}
}

var (
	winSessionSeq atomic.Uint64
	winSessions   = util.NewHashMap[uint64, *windowsMediaSession]()
)

type windowsMediaSession struct {
	id       uint64
	handle   unsafe.Pointer
	cb       BackendCallbacks
	analyzer *SpectrumAnalyzer
	mu       sync.Mutex
	closed   bool
}

func (b *windowsBackend) PlayEffect(ctx context.Context, path string, volume float64) error {
	if strings.EqualFold(filepath.Ext(path), ".wav") {
		ptr, err := syscall.UTF16PtrFromString(path)
		if err != nil {
			return err
		}
		ret, _, callErr := procPlaySoundW.Call(uintptr(unsafe.Pointer(ptr)), 0, uintptr(sndFilename|sndAsync|sndNoDefault))
		if ret == 0 {
			if callErr != nil && callErr != syscall.Errno(0) {
				return callErr
			}
			return fmt.Errorf("PlaySoundW failed")
		}
		return nil
	}
	var handle MediaHandle
	var err error
	handle, err = b.StartMedia(ctx, MediaStartOptions{
		Source: path,
		Volume: volume,
	}, BackendCallbacks{
		OnState: func(st State, _ string) {
			if st == StateEnded || st == StateError {
				if handle != nil {
					_ = handle.Stop()
				}
			}
		},
	})
	return err
}

func (b *windowsBackend) StartMedia(_ context.Context, opts MediaStartOptions, cb BackendCallbacks) (MediaHandle, error) {
	id := winSessionSeq.Add(1)
	var analyzer *SpectrumAnalyzer
	if opts.SpectrumBands > 0 {
		analyzer = NewSpectrumAnalyzer(opts.SpectrumBands)
	}
	sess := &windowsMediaSession{
		id:       id,
		cb:       cb,
		analyzer: analyzer,
	}
	winSessions.Store(id, sess)

	cSrc := C.CString(opts.Source)
	defer C.free(unsafe.Pointer(cSrc))
	loopInt := 0
	if opts.Loop {
		loopInt = 1
	}
	errBuf := make([]byte, 256)
	handle := C.wox_win_media_start(
		C.uint64_t(id),
		cSrc,
		C.float(opts.Volume),
		C.int(loopInt),
		C.int(opts.SpectrumBands),
		nativeFlag(opts.StartPaused), nativeFlag(opts.Video),
		(*C.char)(unsafe.Pointer(&errBuf[0])),
		C.int(len(errBuf)),
	)
	if handle == nil {
		winSessions.Delete(id)
		return nil, fmt.Errorf("%s", C.GoString((*C.char)(unsafe.Pointer(&errBuf[0]))))
	}
	sess.mu.Lock()
	sess.handle = handle
	sess.mu.Unlock()
	return sess, nil
}

func (s *windowsMediaSession) Pause() error {
	s.mu.Lock()
	h := s.handle
	closed := s.closed
	s.mu.Unlock()
	if !closed && h != nil {
		C.wox_win_media_pause(h)
	}
	return nil
}

func (s *windowsMediaSession) Resume() error {
	s.mu.Lock()
	h := s.handle
	closed := s.closed
	s.mu.Unlock()
	if !closed && h != nil {
		C.wox_win_media_resume(h)
	}
	return nil
}

func (s *windowsMediaSession) Stop() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	h := s.handle
	s.handle = nil
	s.mu.Unlock()
	winSessions.Delete(s.id)
	if h != nil {
		C.wox_win_media_stop(h)
	}
	return nil
}

func (s *windowsMediaSession) SetVolume(volume float64) error {
	s.mu.Lock()
	h := s.handle
	closed := s.closed
	s.mu.Unlock()
	if !closed && h != nil {
		C.wox_win_media_set_volume(h, C.float(volume))
	}
	return nil
}

func (s *windowsMediaSession) PositionSeconds() float64 {
	s.mu.Lock()
	h := s.handle
	closed := s.closed
	s.mu.Unlock()
	if closed || h == nil {
		return 0
	}
	return float64(C.wox_win_media_position(h))
}

func (s *windowsMediaSession) DurationSeconds() float64 {
	s.mu.Lock()
	h := s.handle
	closed := s.closed
	s.mu.Unlock()
	if closed || h == nil {
		return 0
	}
	return float64(C.wox_win_media_duration(h))
}

//export woxWinAudioOnState
func woxWinAudioOnState(sessionID C.uint64_t, stateCode C.int, errMsg *C.char) {
	sess, ok := winSessions.Load(uint64(sessionID))
	if !ok {
		return
	}
	sess.mu.Lock()
	closed := sess.closed
	cb := sess.cb.OnState
	sess.mu.Unlock()
	if closed || cb == nil {
		return
	}
	msg := ""
	if errMsg != nil {
		msg = C.GoString(errMsg)
	}
	var st State
	switch stateCode {
	case C.WOX_WIN_AUDIO_CONNECTING:
		st = StateConnecting
	case C.WOX_WIN_AUDIO_PLAYING:
		st = StatePlaying
	case C.WOX_WIN_AUDIO_PAUSED:
		st = StatePaused
	case C.WOX_WIN_AUDIO_ENDED:
		st = StateEnded
	case C.WOX_WIN_AUDIO_ERROR:
		st = StateError
	default:
		st = StateStopped
	}
	cb(st, msg)
}

//export woxWinAudioOnPCM
func woxWinAudioOnPCM(sessionID C.uint64_t, samples *C.float, count C.int, sampleRate C.int) {
	if samples == nil || count <= 0 || sampleRate <= 0 {
		return
	}
	sess, ok := winSessions.Load(uint64(sessionID))
	if !ok {
		return
	}
	sess.mu.Lock()
	closed := sess.closed
	analyzer := sess.analyzer
	cb := sess.cb.OnSpectrum
	sess.mu.Unlock()
	if closed || analyzer == nil || cb == nil {
		return
	}
	src := unsafe.Slice((*float32)(unsafe.Pointer(samples)), int(count))
	if levels, emit := analyzer.PushPCM(src, int(sampleRate), time.Now()); emit {
		cb(levels)
	}
}

func (s *windowsMediaSession) Seek(seconds float64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return seek(s.handle, seconds)
}

func (s *windowsMediaSession) VideoFrame() *image.RGBA {
	s.mu.Lock()
	defer s.mu.Unlock()
	return videoFrame(s.handle)
}
