package speech

import (
	"context"
	"errors"
	"strings"
	"sync"
)

// ErrUnsupported indicates that no native TTS backend is available on this system.
var ErrUnsupported = errors.New("system speech synthesis is not supported on this platform")

// EventType identifies a speech synthesis lifecycle event.
type EventType string

const (
	EventStarted   EventType = "started"
	EventCompleted EventType = "completed"
	EventCanceled  EventType = "canceled"
	EventFailed    EventType = "failed"
)

// IsTerminal reports whether no further events will be delivered for the utterance.
func (t EventType) IsTerminal() bool {
	return t == EventCompleted || t == EventCanceled || t == EventFailed
}

// Voice describes one installed system TTS voice.
type Voice struct {
	ID        string `json:"ID"`
	Name      string `json:"Name"`
	Language  string `json:"Language"`
	Gender    string `json:"Gender,omitempty"`
	IsDefault bool   `json:"IsDefault,omitempty"`
}

// SpeakOptions configures a single TTS utterance.
type SpeakOptions struct {
	Text     string
	Language string
	Voice    string
	// Rate is a multiplier around normal speed (1.0 default, clamped to 0.25..4.0).
	Rate float64
	// Pitch is a multiplier around normal pitch (1.0 default, clamped to 0.5..2.0).
	Pitch float64
	// Volume is in [0.0, 1.0] (1.0 default).
	Volume float64
}

// Callbacks receives lifecycle notifications for a speech utterance.
type Callbacks struct {
	OnEvent func(event EventType, errMsg string)
}

// Backend implements platform-native text-to-speech synthesis.
type Backend interface {
	Supported() bool
	ListVoices(ctx context.Context, languagePrefix string) ([]Voice, error)
	Speak(ctx context.Context, taskID string, opts SpeakOptions, cb Callbacks) error
	Stop(ctx context.Context, taskID string) error
}

var (
	backendMu sync.RWMutex
	backend   Backend
)

// DefaultBackend returns the platform speech backend (or a test override).
func DefaultBackend() Backend {
	backendMu.RLock()
	b := backend
	backendMu.RUnlock()
	if b != nil {
		return b
	}
	backendMu.Lock()
	defer backendMu.Unlock()
	if backend == nil {
		backend = newPlatformBackend()
	}
	return backend
}

// SetBackendForTest swaps the global speech backend and returns a restore function.
func SetBackendForTest(b Backend) func() {
	backendMu.Lock()
	prev := backend
	backend = b
	backendMu.Unlock()
	return func() {
		backendMu.Lock()
		backend = prev
		backendMu.Unlock()
	}
}

func filterVoicesByLanguage(voices []Voice, languagePrefix string) []Voice {
	prefix := strings.ToLower(strings.TrimSpace(languagePrefix))
	if prefix == "" {
		return voices
	}
	out := make([]Voice, 0, len(voices))
	for _, v := range voices {
		lang := strings.ToLower(v.Language)
		if lang == prefix || strings.HasPrefix(lang, prefix+"-") || strings.HasPrefix(lang, prefix+"_") || strings.HasPrefix(lang, prefix) {
			out = append(out, v)
		}
	}
	return out
}

func normalizeOptions(opts SpeakOptions) SpeakOptions {
	if opts.Rate <= 0 {
		opts.Rate = 1.0
	}
	opts.Rate = max(0.25, min(4.0, opts.Rate))
	if opts.Pitch <= 0 {
		opts.Pitch = 1.0
	}
	opts.Pitch = max(0.5, min(2.0, opts.Pitch))
	if opts.Volume < 0 {
		opts.Volume = 0
	}
	opts.Volume = min(1.0, opts.Volume)
	return opts
}
