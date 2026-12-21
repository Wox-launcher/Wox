//go:build darwin

package speech

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework AVFoundation
#include <stdlib.h>
#include "speech_darwin.h"
*/
import "C"

import (
	"context"
	"fmt"
	"sync/atomic"
	"unsafe"
	"wox/util"
)

type darwinSpeechTask struct {
	taskID string
	cb     Callbacks
}

type darwinBackend struct{}

var (
	darwinSpeechSeq   atomic.Uint64
	darwinSpeechTasks = util.NewHashMap[uint64, *darwinSpeechTask]()
	darwinTaskSeqs    = util.NewHashMap[string, uint64]()
)

func newPlatformBackend() Backend {
	return &darwinBackend{}
}

func (b *darwinBackend) Supported() bool {
	return true
}

func (b *darwinBackend) ListVoices(_ context.Context, languagePrefix string) ([]Voice, error) {
	var cVoices *C.wox_speech_voice_t
	var cCount C.int
	if rc := C.wox_speech_list_voices(&cVoices, &cCount); rc != 0 {
		return nil, fmt.Errorf("speech: failed to list macOS voices (code=%d)", int(rc))
	}
	defer C.wox_speech_free_voices(cVoices, cCount)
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

func (b *darwinBackend) Speak(_ context.Context, taskID string, opts SpeakOptions, cb Callbacks) error {
	opts = normalizeOptions(opts)
	seq := darwinSpeechSeq.Add(1)
	darwinSpeechTasks.Store(seq, &darwinSpeechTask{taskID: taskID, cb: cb})
	darwinTaskSeqs.Store(taskID, seq)

	cText := C.CString(opts.Text)
	cLang := C.CString(opts.Language)
	cVoice := C.CString(opts.Voice)
	defer C.free(unsafe.Pointer(cText))
	defer C.free(unsafe.Pointer(cLang))
	defer C.free(unsafe.Pointer(cVoice))

	if rc := C.wox_speech_speak(C.uint64_t(seq), cText, cLang, cVoice, C.double(opts.Rate), C.double(opts.Pitch), C.double(opts.Volume)); rc != 0 {
		darwinSpeechTasks.Delete(seq)
		darwinTaskSeqs.Delete(taskID)
		return fmt.Errorf("speech: failed to start macOS utterance (code=%d)", int(rc))
	}
	return nil
}

func (b *darwinBackend) Stop(_ context.Context, taskID string) error {
	var seq uint64
	if taskID != "" {
		if s, ok := darwinTaskSeqs.Load(taskID); ok {
			seq = s
		} else {
			return nil
		}
	}
	C.wox_speech_stop(C.uint64_t(seq))
	return nil
}

//export goSpeechEventCallback
func goSpeechEventCallback(seq C.ulonglong, eventType C.int, errMsg *C.char) {
	id := uint64(seq)
	var ev EventType
	switch int(eventType) {
	case 1:
		ev = EventStarted
	case 2:
		ev = EventCompleted
	case 3:
		ev = EventCanceled
	default:
		ev = EventFailed
	}
	var task *darwinSpeechTask
	var ok bool
	if ev.IsTerminal() {
		task, ok = darwinSpeechTasks.LoadAndDelete(id)
		if ok {
			darwinTaskSeqs.Delete(task.taskID)
		}
	} else {
		task, ok = darwinSpeechTasks.Load(id)
	}
	if !ok || task.cb.OnEvent == nil {
		return
	}
	msg := ""
	if errMsg != nil {
		msg = C.GoString(errMsg)
	}
	task.cb.OnEvent(ev, msg)
}
