//go:build darwin

package audio

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation -framework AVFoundation -framework CoreMedia -framework CoreVideo -framework MediaToolbox -framework AudioToolbox
#include <stdlib.h>
#include "audio_darwin.h"
*/
import "C"

import (
	"context"
	"fmt"
	"image"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
	"wox/util"
)

type darwinBackend struct{}

func newPlatformBackend() Backend {
	return &darwinBackend{}
}

var (
	darwinSessionSeq atomic.Uint64
	darwinSessions   = util.NewHashMap[uint64, *darwinMediaSession]()
)

type darwinMediaSession struct {
	id       uint64
	handle   unsafe.Pointer
	cb       BackendCallbacks
	analyzer *SpectrumAnalyzer
	mu       sync.Mutex
	closed   bool
}

func (b *darwinBackend) PlayEffect(_ context.Context, path string, volume float64) error {
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))

	errBuf := make([]byte, 256)
	rc := C.wox_darwin_play_effect(cPath, C.float(volume), (*C.char)(unsafe.Pointer(&errBuf[0])), C.int(len(errBuf)))
	if rc != 0 {
		return fmt.Errorf("%s", C.GoString((*C.char)(unsafe.Pointer(&errBuf[0]))))
	}
	return nil
}

func (b *darwinBackend) StartMedia(_ context.Context, opts MediaStartOptions, cb BackendCallbacks) (MediaHandle, error) {
	id := darwinSessionSeq.Add(1)
	var analyzer *SpectrumAnalyzer
	if opts.SpectrumBands > 0 {
		analyzer = NewSpectrumAnalyzer(opts.SpectrumBands)
	}
	sess := &darwinMediaSession{
		id:       id,
		cb:       cb,
		analyzer: analyzer,
	}
	darwinSessions.Store(id, sess)

	cSrc := C.CString(opts.Source)
	defer C.free(unsafe.Pointer(cSrc))
	loopInt := 0
	if opts.Loop {
		loopInt = 1
	}
	errBuf := make([]byte, 256)
	handle := C.wox_darwin_media_start(
		C.uint64_t(id),
		cSrc,
		C.float(opts.Volume),
		C.int(loopInt),
		C.float(opts.CrossfadeSeconds),
		C.int(opts.SpectrumBands),
		nativeFlag(opts.StartPaused), nativeFlag(opts.Video),
		(*C.char)(unsafe.Pointer(&errBuf[0])),
		C.int(len(errBuf)),
	)
	if handle == nil {
		darwinSessions.Delete(id)
		return nil, fmt.Errorf("%s", C.GoString((*C.char)(unsafe.Pointer(&errBuf[0]))))
	}

	sess.mu.Lock()
	sess.handle = handle
	sess.mu.Unlock()
	return sess, nil
}

func (s *darwinMediaSession) Pause() error {
	s.mu.Lock()
	h := s.handle
	closed := s.closed
	s.mu.Unlock()
	if !closed && h != nil {
		C.wox_darwin_media_pause(h)
	}
	return nil
}

func (s *darwinMediaSession) Resume() error {
	s.mu.Lock()
	h := s.handle
	closed := s.closed
	s.mu.Unlock()
	if !closed && h != nil {
		C.wox_darwin_media_resume(h)
	}
	return nil
}

func (s *darwinMediaSession) Stop() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	h := s.handle
	s.handle = nil
	s.mu.Unlock()

	darwinSessions.Delete(s.id)
	if h != nil {
		C.wox_darwin_media_stop(h)
	}
	return nil
}

func (s *darwinMediaSession) SetVolume(volume float64) error {
	s.mu.Lock()
	h := s.handle
	closed := s.closed
	s.mu.Unlock()
	if !closed && h != nil {
		C.wox_darwin_media_set_volume(h, C.float(volume))
	}
	return nil
}

func (s *darwinMediaSession) PositionSeconds() float64 {
	s.mu.Lock()
	h := s.handle
	closed := s.closed
	s.mu.Unlock()
	if closed || h == nil {
		return 0
	}
	return float64(C.wox_darwin_media_position(h))
}

func (s *darwinMediaSession) DurationSeconds() float64 {
	s.mu.Lock()
	h := s.handle
	closed := s.closed
	s.mu.Unlock()
	if closed || h == nil {
		return 0
	}
	return float64(C.wox_darwin_media_duration(h))
}

func mapDarwinState(code C.int) State {
	switch code {
	case C.WOX_AUDIO_STATE_CONNECTING:
		return StateConnecting
	case C.WOX_AUDIO_STATE_PLAYING:
		return StatePlaying
	case C.WOX_AUDIO_STATE_PAUSED:
		return StatePaused
	case C.WOX_AUDIO_STATE_ENDED:
		return StateEnded
	case C.WOX_AUDIO_STATE_ERROR:
		return StateError
	default:
		return StateStopped
	}
}

//export woxDarwinAudioOnState
func woxDarwinAudioOnState(sessionID C.uint64_t, stateCode C.int, errMsg *C.char) {
	sess, ok := darwinSessions.Load(uint64(sessionID))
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
	cb(mapDarwinState(stateCode), msg)
}

//export woxDarwinAudioOnPCM
func woxDarwinAudioOnPCM(sessionID C.uint64_t, samples *C.float, count C.int, sampleRate C.int) {
	if samples == nil || count <= 0 || sampleRate <= 0 {
		return
	}
	sess, ok := darwinSessions.Load(uint64(sessionID))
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

func classifyDarwinTestError(domain string, code int, nestedDomain string, nestedCode int, isHTTP bool) (bool, string) {
	cDomain := C.CString(domain)
	defer C.free(unsafe.Pointer(cDomain))
	var cNested *C.char
	if nestedDomain != "" {
		cNested = C.CString(nestedDomain)
		defer C.free(unsafe.Pointer(cNested))
	}
	httpFlag := C.int(0)
	if isHTTP {
		httpFlag = 1
	}
	buf := make([]byte, 512)
	rec := C.wox_darwin_classify_test_error(cDomain, C.int(code), cNested, C.int(nestedCode), httpFlag, (*C.char)(unsafe.Pointer(&buf[0])), C.int(len(buf)))
	return rec == 1, C.GoString((*C.char)(unsafe.Pointer(&buf[0])))
}

func darwinLiveRebufferTargetSeconds(stallStreak int) float64 {
	return float64(C.wox_darwin_live_rebuffer_target_seconds(C.int(stallStreak)))
}

func (s *darwinMediaSession) Seek(seconds float64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return seek(s.handle, seconds)
}

func (s *darwinMediaSession) VideoFrame() *image.RGBA {
	s.mu.Lock()
	defer s.mu.Unlock()
	return videoFrame(s.handle)
}
