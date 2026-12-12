//go:build linux

package audio

/*
#cgo LDFLAGS: -ldl
#include <stdlib.h>
#include "audio_linux.h"
*/
import "C"

import (
	"context"
	"fmt"
	"image"
	"net/url"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
	"wox/util"
)

type linuxBackend struct{}

func newPlatformBackend() Backend {
	return &linuxBackend{}
}

var (
	linuxSessionSeq atomic.Uint64
	linuxSessions   = util.NewHashMap[uint64, *linuxMediaSession]()
)

type linuxMediaSession struct {
	id     uint64
	handle unsafe.Pointer
	cb     BackendCallbacks
	mu     sync.Mutex
	closed bool
}

func (b *linuxBackend) PlayEffect(ctx context.Context, path string, _ float64) error {
	var playerPath string
	for _, candidate := range []string{"pw-play", "paplay", "aplay"} {
		if resolved, err := exec.LookPath(candidate); err == nil {
			playerPath = resolved
			break
		}
	}
	if playerPath == "" {
		return fmt.Errorf("no supported audio player found (pw-play, paplay, aplay)")
	}
	playCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	cmd := exec.CommandContext(playCtx, playerPath, path)
	if err := cmd.Start(); err != nil {
		cancel()
		return err
	}
	util.Go(playCtx, "audio effect reap", func() {
		defer cancel()
		_ = cmd.Wait()
	})
	return nil
}

func (b *linuxBackend) StartMedia(_ context.Context, opts MediaStartOptions, cb BackendCallbacks) (MediaHandle, error) {
	id := linuxSessionSeq.Add(1)
	sess := &linuxMediaSession{id: id, cb: cb}
	linuxSessions.Store(id, sess)

	source := opts.Source
	if filepath.IsAbs(source) {
		source = (&url.URL{Scheme: "file", Path: source}).String()
	}
	cSrc := C.CString(source)
	defer C.free(unsafe.Pointer(cSrc))
	loopInt := 0
	if opts.Loop {
		loopInt = 1
	}
	errBuf := make([]byte, 256)
	handle := C.wox_linux_media_start(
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
		linuxSessions.Delete(id)
		return nil, fmt.Errorf("%s", C.GoString((*C.char)(unsafe.Pointer(&errBuf[0]))))
	}
	sess.mu.Lock()
	sess.handle = handle
	sess.mu.Unlock()
	return sess, nil
}

func (s *linuxMediaSession) Pause() error {
	s.mu.Lock()
	h := s.handle
	closed := s.closed
	s.mu.Unlock()
	if !closed && h != nil {
		C.wox_linux_media_pause(h)
	}
	return nil
}

func (s *linuxMediaSession) Resume() error {
	s.mu.Lock()
	h := s.handle
	closed := s.closed
	s.mu.Unlock()
	if !closed && h != nil {
		C.wox_linux_media_resume(h)
	}
	return nil
}

func (s *linuxMediaSession) Stop() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	h := s.handle
	s.handle = nil
	s.mu.Unlock()
	linuxSessions.Delete(s.id)
	if h != nil {
		C.wox_linux_media_stop(h)
	}
	return nil
}

func (s *linuxMediaSession) SetVolume(volume float64) error {
	s.mu.Lock()
	h := s.handle
	closed := s.closed
	s.mu.Unlock()
	if !closed && h != nil {
		C.wox_linux_media_set_volume(h, C.float(volume))
	}
	return nil
}

func (s *linuxMediaSession) PositionSeconds() float64 {
	s.mu.Lock()
	h := s.handle
	closed := s.closed
	s.mu.Unlock()
	if closed || h == nil {
		return 0
	}
	return float64(C.wox_linux_media_position(h))
}

func (s *linuxMediaSession) DurationSeconds() float64 {
	s.mu.Lock()
	h := s.handle
	closed := s.closed
	s.mu.Unlock()
	if closed || h == nil {
		return 0
	}
	return float64(C.wox_linux_media_duration(h))
}

//export woxLinuxAudioOnState
func woxLinuxAudioOnState(sessionID C.uint64_t, stateCode C.int, errMsg *C.char) {
	sess, ok := linuxSessions.Load(uint64(sessionID))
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
	case C.WOX_LINUX_AUDIO_CONNECTING:
		st = StateConnecting
	case C.WOX_LINUX_AUDIO_PLAYING:
		st = StatePlaying
	case C.WOX_LINUX_AUDIO_PAUSED:
		st = StatePaused
	case C.WOX_LINUX_AUDIO_ENDED:
		st = StateEnded
	case C.WOX_LINUX_AUDIO_ERROR:
		st = StateError
	default:
		st = StateStopped
	}
	cb(st, msg)
}

func (s *linuxMediaSession) Seek(seconds float64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return seek(s.handle, seconds)
}

func (s *linuxMediaSession) VideoFrame() *image.RGBA {
	s.mu.Lock()
	defer s.mu.Unlock()
	return videoFrame(s.handle)
}
