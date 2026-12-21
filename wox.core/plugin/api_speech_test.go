package plugin

import (
	"context"
	"sync"
	"testing"
	"wox/util/speech"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeSpeechBackend struct {
	mu      sync.Mutex
	voices  []speech.Voice
	started []string
	stopped []string
	cbs     map[string]speech.Callbacks
}

func (b *fakeSpeechBackend) Supported() bool { return true }

func (b *fakeSpeechBackend) ListVoices(_ context.Context, _ string) ([]speech.Voice, error) {
	return b.voices, nil
}

func (b *fakeSpeechBackend) Speak(_ context.Context, taskID string, _ speech.SpeakOptions, cb speech.Callbacks) error {
	b.mu.Lock()
	if b.cbs == nil {
		b.cbs = make(map[string]speech.Callbacks)
	}
	b.started = append(b.started, taskID)
	b.cbs[taskID] = cb
	b.mu.Unlock()
	if cb.OnEvent != nil {
		cb.OnEvent(speech.EventStarted, "")
	}
	return nil
}

func (b *fakeSpeechBackend) Stop(_ context.Context, taskID string) error {
	b.mu.Lock()
	b.stopped = append(b.stopped, taskID)
	b.mu.Unlock()
	return nil
}

func TestSpeechAPIPermissionsAndPreemption(t *testing.T) {
	ctx := context.Background()
	fake := &fakeSpeechBackend{
		voices: []speech.Voice{{ID: "v1", Name: "Voice 1", Language: "en-US", IsDefault: true}},
	}
	defer speech.SetBackendForTest(fake)()

	noCap := NewAPI(sandboxedInstance("speech-no-cap", nil))
	assert.Contains(t, noCap.SpeakText(ctx, SpeakTextOption{Text: "hi"}).ErrMsg, "permission denied")
	assert.Contains(t, noCap.StopSpeech(ctx, StopSpeechOption{}).ErrMsg, "permission denied")
	assert.Contains(t, noCap.ListSpeechVoices(ctx, ListSpeechVoicesOption{}).ErrMsg, "permission denied")

	p1 := sandboxedInstance("speech-p1", nil, PluginCapabilityAudio)
	p2 := sandboxedInstance("speech-p2", nil, PluginCapabilityAudio)
	api1 := NewAPI(p1)
	api2 := NewAPI(p2)
	t.Cleanup(func() {
		stopPluginSpeech(p1.Metadata.Id)
		stopPluginSpeech(p2.Metadata.Id)
	})

	voicesRes := api1.ListSpeechVoices(ctx, ListSpeechVoicesOption{})
	require.True(t, voicesRes.Success)
	require.True(t, voicesRes.Supported)
	require.Len(t, voicesRes.Voices, 1)

	var p1Events []SpeechEventType
	r1 := api1.SpeakText(ctx, SpeakTextOption{
		Text: "first",
		OnEvent: func(_ context.Context, ev SpeechEvent) {
			p1Events = append(p1Events, ev.Type)
		},
	})
	require.True(t, r1.Success, r1.ErrMsg)

	// Starting speech from p2 preempts p1 globally.
	var p2Events []SpeechEventType
	r2 := api2.SpeakText(ctx, SpeakTextOption{
		Text: "second",
		OnEvent: func(_ context.Context, ev SpeechEvent) {
			p2Events = append(p2Events, ev.Type)
		},
	})
	require.True(t, r2.Success, r2.ErrMsg)
	assert.Equal(t, []SpeechEventType{SpeechEventStarted, SpeechEventCanceled}, p1Events)
	assert.Equal(t, []SpeechEventType{SpeechEventStarted}, p2Events)

	// p1 cannot stop p2's active speech.
	stopOther := api1.StopSpeech(ctx, StopSpeechOption{})
	assert.True(t, stopOther.Success)
	assert.False(t, stopOther.Stopped)

	// p2 stops its own speech.
	stopOwn := api2.StopSpeech(ctx, StopSpeechOption{TaskID: r2.TaskID})
	assert.True(t, stopOwn.Success)
	assert.True(t, stopOwn.Stopped)
	assert.Equal(t, []SpeechEventType{SpeechEventStarted, SpeechEventCanceled}, p2Events)
}
