package audio

import (
	"context"
	"sync"
)

// Kind distinguishes concurrent short sound effects from exclusive media playback.
type Kind string

const (
	KindEffect  Kind = "effect"
	KindMedia   Kind = "media"
	KindAmbient Kind = "ambient"
)

// State represents the playback lifecycle of an audio session.
type State string

const (
	StateStopped    State = "stopped"
	StateConnecting State = "connecting"
	StatePlaying    State = "playing"
	StatePaused     State = "paused"
	StateEnded      State = "ended"
	StateError      State = "error"
)

// MediaStartOptions configures a media playback session on a platform backend.
type MediaStartOptions struct {
	// StartPaused prepares the decoder without emitting audio. Video delivers
	// frames to the caller instead of opening an operating-system video window.
	StartPaused      bool
	Video            bool
	Source           string
	Volume           float64
	Loop             bool
	CrossfadeSeconds float64 // > 0 enables equal-power crossfade across loop boundaries for local files
	SpectrumBands    int
}

// BackendCallbacks delivers asynchronous state transitions and spectrum frames from a backend.
type BackendCallbacks struct {
	OnState    func(state State, errMsg string)
	OnSpectrum func(levels []float64)
}

// MediaHandle controls an active media playback session.
type MediaHandle interface {
	Pause() error
	Resume() error
	Stop() error
	SetVolume(volume float64) error
	PositionSeconds() float64
	DurationSeconds() float64
}

// Backend implements platform-native audio effect and media stream playback.
type Backend interface {
	PlayEffect(ctx context.Context, path string, volume float64) error
	StartMedia(ctx context.Context, opts MediaStartOptions, cb BackendCallbacks) (MediaHandle, error)
}

var (
	backendMu       sync.RWMutex
	overrideBackend Backend
)

// DefaultBackend returns the active audio backend (test override or platform native).
func DefaultBackend() Backend {
	backendMu.RLock()
	b := overrideBackend
	backendMu.RUnlock()
	if b != nil {
		return b
	}
	return newPlatformBackend()
}

// SetBackendForTest overrides the audio backend for unit tests and returns a restore function.
func SetBackendForTest(b Backend) func() {
	backendMu.Lock()
	prev := overrideBackend
	overrideBackend = b
	backendMu.Unlock()
	return func() {
		backendMu.Lock()
		overrideBackend = prev
		backendMu.Unlock()
	}
}
