package plugin

import (
	"context"
	"strings"
	"sync"
	"wox/util"
	"wox/util/speech"

	"github.com/google/uuid"
)

// SpeechEventType identifies a TTS lifecycle event delivered to SpeakTextOption.OnEvent.
type SpeechEventType string

const (
	SpeechEventStarted   SpeechEventType = "started"
	SpeechEventCompleted SpeechEventType = "completed"
	SpeechEventCanceled  SpeechEventType = "canceled"
	SpeechEventFailed    SpeechEventType = "failed"
)

// IsTerminal reports whether no further events will follow for this speech task.
func (t SpeechEventType) IsTerminal() bool {
	return t == SpeechEventCompleted || t == SpeechEventCanceled || t == SpeechEventFailed
}

// SpeechEvent carries a lifecycle update for one TTS task.
type SpeechEvent struct {
	TaskID string          `json:"TaskID"`
	Type   SpeechEventType `json:"Type"`
	ErrMsg string          `json:"ErrMsg,omitempty"`
}

// SpeechVoice describes one available system TTS voice.
type SpeechVoice struct {
	ID        string `json:"ID"`
	Name      string `json:"Name"`
	Language  string `json:"Language"`
	Gender    string `json:"Gender,omitempty"`
	IsDefault bool   `json:"IsDefault,omitempty"`
}

// SpeakTextOption configures a system TTS utterance.
type SpeakTextOption struct {
	Text     string   `json:"Text"`
	Language string   `json:"Language,omitempty"`
	Voice    string   `json:"Voice,omitempty"`
	Rate     *float64 `json:"Rate,omitempty"`
	Pitch    *float64 `json:"Pitch,omitempty"`
	Volume   *float64 `json:"Volume,omitempty"`
	// OnEvent receives started, completed, canceled, or failed updates.
	OnEvent func(context.Context, SpeechEvent) `json:"-"`
}

// SpeakTextResult reports whether speech synthesis started and its task identifier.
type SpeakTextResult struct {
	Success bool   `json:"Success"`
	TaskID  string `json:"TaskID,omitempty"`
	ErrMsg  string `json:"ErrMsg,omitempty"`
}

// StopSpeechOption identifies a speech task to stop. Empty TaskID stops the caller plugin's active task.
type StopSpeechOption struct {
	TaskID string `json:"TaskID,omitempty"`
}

// StopSpeechResult reports whether an active speech task was stopped.
type StopSpeechResult struct {
	Success bool   `json:"Success"`
	Stopped bool   `json:"Stopped,omitempty"`
	ErrMsg  string `json:"ErrMsg,omitempty"`
}

// ListSpeechVoicesOption optionally filters voices by language prefix (e.g. "en", "zh-CN").
type ListSpeechVoicesOption struct {
	Language string `json:"Language,omitempty"`
}

// ListSpeechVoicesResult returns installed system TTS voices when supported.
type ListSpeechVoicesResult struct {
	Success   bool          `json:"Success"`
	Supported bool          `json:"Supported"`
	Voices    []SpeechVoice `json:"Voices,omitempty"`
	ErrMsg    string        `json:"ErrMsg,omitempty"`
}

type managedSpeechTask struct {
	id            string
	pluginID      string
	onEvent       func(context.Context, SpeechEvent)
	releaseActive func()
	mu            sync.Mutex
	finished      bool
}

func (t *managedSpeechTask) finish(ev SpeechEventType, errMsg string) {
	t.mu.Lock()
	if t.finished {
		t.mu.Unlock()
		return
	}
	t.finished = true
	release := t.releaseActive
	t.releaseActive = nil
	cb := t.onEvent
	t.mu.Unlock()
	if release != nil {
		release()
	}
	if cb != nil {
		cb(util.NewTraceContext(), SpeechEvent{TaskID: t.id, Type: ev, ErrMsg: errMsg})
	}
}

func (t *managedSpeechTask) emitStarted() {
	t.mu.Lock()
	finished := t.finished
	cb := t.onEvent
	t.mu.Unlock()
	if !finished && cb != nil {
		cb(util.NewTraceContext(), SpeechEvent{TaskID: t.id, Type: SpeechEventStarted})
	}
}

type coreSpeechManager struct {
	mu     sync.Mutex
	active *managedSpeechTask
}

var speechManager = &coreSpeechManager{}

// stopPluginSpeech cancels the active speech task if it belongs to pluginID.
func stopPluginSpeech(pluginID string) {
	speechManager.mu.Lock()
	task := speechManager.active
	if task == nil || task.pluginID != pluginID {
		speechManager.mu.Unlock()
		return
	}
	speechManager.active = nil
	speechManager.mu.Unlock()
	_ = speech.DefaultBackend().Stop(context.Background(), task.id)
	task.finish(SpeechEventCanceled, "")
}

// SpeakText synthesizes text using the operating system's native TTS engine.
// Global single-channel preemption: starting a new utterance cancels any currently playing speech.
func (a *APIImpl) SpeakText(ctx context.Context, option SpeakTextOption) SpeakTextResult {
	if a.pluginInstance == nil || !a.pluginInstance.HasCapability(PluginCapabilityAudio) {
		return SpeakTextResult{ErrMsg: "permission denied: audio capability not declared"}
	}
	text := strings.TrimSpace(option.Text)
	if text == "" {
		return SpeakTextResult{ErrMsg: "Text is required"}
	}
	backend := speech.DefaultBackend()
	if !backend.Supported() {
		return SpeakTextResult{ErrMsg: speech.ErrUnsupported.Error()}
	}

	opts := speech.SpeakOptions{
		Text:     text,
		Language: strings.TrimSpace(option.Language),
		Voice:    strings.TrimSpace(option.Voice),
		Rate:     1.0,
		Pitch:    1.0,
		Volume:   1.0,
	}
	if option.Rate != nil {
		opts.Rate = *option.Rate
	}
	if option.Pitch != nil {
		opts.Pitch = *option.Pitch
	}
	if option.Volume != nil {
		opts.Volume = *option.Volume
	}

	task := &managedSpeechTask{
		id:            uuid.NewString(),
		pluginID:      a.pluginInstance.Metadata.Id,
		onEvent:       option.OnEvent,
		releaseActive: a.pluginInstance.TrackProcessActivityWithReason(ProcessPinPlayingAudio),
	}

	speechManager.mu.Lock()
	prev := speechManager.active
	speechManager.active = task
	speechManager.mu.Unlock()

	if prev != nil {
		_ = backend.Stop(ctx, prev.id)
		prev.finish(SpeechEventCanceled, "")
	}

	err := backend.Speak(ctx, task.id, opts, speech.Callbacks{
		OnEvent: func(ev speech.EventType, errMsg string) {
			switch ev {
			case speech.EventStarted:
				task.emitStarted()
			case speech.EventCompleted:
				speechManager.clearIfActive(task)
				task.finish(SpeechEventCompleted, "")
			case speech.EventCanceled:
				speechManager.clearIfActive(task)
				task.finish(SpeechEventCanceled, errMsg)
			case speech.EventFailed:
				speechManager.clearIfActive(task)
				task.finish(SpeechEventFailed, errMsg)
			}
		},
	})
	if err != nil {
		speechManager.clearIfActive(task)
		if task.releaseActive != nil {
			task.releaseActive()
			task.releaseActive = nil
		}
		return SpeakTextResult{ErrMsg: err.Error()}
	}

	return SpeakTextResult{Success: true, TaskID: task.id}
}

func (m *coreSpeechManager) clearIfActive(task *managedSpeechTask) {
	m.mu.Lock()
	if m.active == task {
		m.active = nil
	}
	m.mu.Unlock()
}

// StopSpeech stops the active speech task owned by the calling plugin.
func (a *APIImpl) StopSpeech(ctx context.Context, option StopSpeechOption) StopSpeechResult {
	if a.pluginInstance == nil || !a.pluginInstance.HasCapability(PluginCapabilityAudio) {
		return StopSpeechResult{ErrMsg: "permission denied: audio capability not declared"}
	}
	targetID := strings.TrimSpace(option.TaskID)
	speechManager.mu.Lock()
	task := speechManager.active
	if task == nil || task.pluginID != a.pluginInstance.Metadata.Id || (targetID != "" && task.id != targetID) {
		speechManager.mu.Unlock()
		return StopSpeechResult{Success: true, Stopped: false}
	}
	speechManager.active = nil
	speechManager.mu.Unlock()

	_ = speech.DefaultBackend().Stop(ctx, task.id)
	task.finish(SpeechEventCanceled, "")
	return StopSpeechResult{Success: true, Stopped: true}
}

// ListSpeechVoices returns the available system TTS voices.
func (a *APIImpl) ListSpeechVoices(ctx context.Context, option ListSpeechVoicesOption) ListSpeechVoicesResult {
	if a.pluginInstance == nil || !a.pluginInstance.HasCapability(PluginCapabilityAudio) {
		return ListSpeechVoicesResult{ErrMsg: "permission denied: audio capability not declared"}
	}
	backend := speech.DefaultBackend()
	if !backend.Supported() {
		return ListSpeechVoicesResult{Success: true, Supported: false, Voices: []SpeechVoice{}}
	}
	voices, err := backend.ListVoices(ctx, option.Language)
	if err != nil {
		return ListSpeechVoicesResult{Success: false, Supported: true, ErrMsg: err.Error()}
	}
	out := make([]SpeechVoice, 0, len(voices))
	for _, v := range voices {
		out = append(out, SpeechVoice{
			ID:        v.ID,
			Name:      v.Name,
			Language:  v.Language,
			Gender:    v.Gender,
			IsDefault: v.IsDefault,
		})
	}
	return ListSpeechVoicesResult{Success: true, Supported: true, Voices: out}
}
