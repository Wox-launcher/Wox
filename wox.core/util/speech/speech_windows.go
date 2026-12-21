//go:build windows

package speech

/*
#cgo LDFLAGS: -lole32 -lsapi
#include <stdlib.h>
#include "speech_windows.h"
*/
import "C"

import (
	"context"
	"fmt"
	"math"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

type winSpeechCmdKind int

const (
	winSpeechCmdSpeak winSpeechCmdKind = iota
	winSpeechCmdStop
)

type winSpeechCmd struct {
	kind   winSpeechCmdKind
	taskID string
	opts   SpeakOptions
	cb     Callbacks
	reply  chan error
}

type windowsBackend struct {
	startOnce sync.Once
	cmdCh     chan winSpeechCmd
}

func newPlatformBackend() Backend {
	return &windowsBackend{
		cmdCh: make(chan winSpeechCmd, 16),
	}
}

func (b *windowsBackend) ensureWorker() {
	b.startOnce.Do(func() {
		go b.runSTAWorker()
	})
}

// runSTAWorker owns the single COM STA apartment and ISpVoice instance so all
// speak, stop, and status calls run on the same OS thread.
func (b *windowsBackend) runSTAWorker() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	initErr := error(nil)
	if rc := C.wox_win_speech_init_thread(); rc != 0 {
		initErr = fmt.Errorf("speech: failed to initialize Windows SAPI (code=%d)", int(rc))
	}

	var activeID string
	var activeCB Callbacks
	var pollTicker *time.Ticker
	var pollCh <-chan time.Time

	stopPolling := func() {
		if pollTicker != nil {
			pollTicker.Stop()
			pollTicker = nil
			pollCh = nil
		}
	}
	defer stopPolling()

	for {
		select {
		case cmd := <-b.cmdCh:
			switch cmd.kind {
			case winSpeechCmdSpeak:
				if initErr != nil {
					cmd.reply <- initErr
					continue
				}
				wText, err := syscall.UTF16PtrFromString(cmd.opts.Text)
				if err != nil {
					cmd.reply <- err
					continue
				}
				var wVoice *uint16
				if cmd.opts.Voice != "" {
					wVoice, _ = syscall.UTF16PtrFromString(cmd.opts.Voice)
				}
				// Map multiplier [0.25..4.0] to SAPI rate [-10..10].
				sapiRate := int32(math.Round((cmd.opts.Rate - 1.0) * 5.0))
				sapiRate = max(-10, min(10, sapiRate))
				sapiVol := uint16(math.Round(cmd.opts.Volume * 100.0))

				prevCB := activeCB
				activeID = ""
				activeCB = Callbacks{}
				stopPolling()
				if prevCB.OnEvent != nil {
					go prevCB.OnEvent(EventCanceled, "")
				}

				rc := C.wox_win_speech_speak((*C.wchar_t)(unsafe.Pointer(wText)), (*C.wchar_t)(unsafe.Pointer(wVoice)), C.long(sapiRate), C.ushort(sapiVol))
				if rc != 0 {
					cmd.reply <- fmt.Errorf("speech: failed to start Windows speech (code=%d)", int(rc))
					continue
				}
				activeID = cmd.taskID
				activeCB = cmd.cb
				pollTicker = time.NewTicker(80 * time.Millisecond)
				pollCh = pollTicker.C
				cmd.reply <- nil
				if cmd.cb.OnEvent != nil {
					go cmd.cb.OnEvent(EventStarted, "")
				}

			case winSpeechCmdStop:
				if cmd.taskID != "" && activeID != cmd.taskID {
					cmd.reply <- nil
					continue
				}
				cb := activeCB
				activeID = ""
				activeCB = Callbacks{}
				stopPolling()
				if initErr == nil {
					C.wox_win_speech_stop()
				}
				cmd.reply <- nil
				if cb.OnEvent != nil {
					go cb.OnEvent(EventCanceled, "")
				}
			}

		case <-pollCh:
			if activeID != "" && C.wox_win_speech_is_speaking() == 0 {
				cb := activeCB
				activeID = ""
				activeCB = Callbacks{}
				stopPolling()
				if cb.OnEvent != nil {
					go cb.OnEvent(EventCompleted, "")
				}
			}
		}
	}
}

func (b *windowsBackend) Supported() bool {
	return true
}

func (b *windowsBackend) ListVoices(_ context.Context, languagePrefix string) ([]Voice, error) {
	var cVoices *C.wox_win_speech_voice_t
	var cCount C.int
	if rc := C.wox_win_speech_list_voices(&cVoices, &cCount); rc != 0 {
		return nil, fmt.Errorf("speech: failed to list Windows voices (code=%d)", int(rc))
	}
	defer C.wox_win_speech_free_voices(cVoices, cCount)
	count := int(cCount)
	if count == 0 || cVoices == nil {
		return []Voice{}, nil
	}
	slice := unsafe.Slice(cVoices, count)
	voices := make([]Voice, 0, count)
	for _, v := range slice {
		voices = append(voices, Voice{
			ID:        C.GoString(v.id),
			Name:      C.GoString(v.name),
			Language:  C.GoString(v.language),
			Gender:    C.GoString(v.gender),
			IsDefault: v.is_default != 0,
		})
	}
	return filterVoicesByLanguage(voices, languagePrefix), nil
}

func (b *windowsBackend) Speak(ctx context.Context, taskID string, opts SpeakOptions, cb Callbacks) error {
	b.ensureWorker()
	reply := make(chan error, 1)
	cmd := winSpeechCmd{
		kind:   winSpeechCmdSpeak,
		taskID: taskID,
		opts:   normalizeOptions(opts),
		cb:     cb,
		reply:  reply,
	}
	select {
	case b.cmdCh <- cmd:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case err := <-reply:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (b *windowsBackend) Stop(ctx context.Context, taskID string) error {
	b.ensureWorker()
	reply := make(chan error, 1)
	cmd := winSpeechCmd{
		kind:   winSpeechCmdStop,
		taskID: taskID,
		reply:  reply,
	}
	select {
	case b.cmdCh <- cmd:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case err := <-reply:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}
