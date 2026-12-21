package speech

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSpeechNormalizeAndFilterVoices(t *testing.T) {
	opts := normalizeOptions(SpeakOptions{Text: "hello"})
	assert.Equal(t, 1.0, opts.Rate)
	assert.Equal(t, 1.0, opts.Pitch)
	assert.Equal(t, 0.0, opts.Volume)

	clamped := normalizeOptions(SpeakOptions{Text: "hello", Rate: 10.0, Pitch: 0.1, Volume: 2.5})
	assert.Equal(t, 4.0, clamped.Rate)
	assert.Equal(t, 0.5, clamped.Pitch)
	assert.Equal(t, 1.0, clamped.Volume)

	voices := []Voice{
		{ID: "en1", Name: "Samantha", Language: "en-US"},
		{ID: "zh1", Name: "Tingting", Language: "zh-CN"},
		{ID: "en2", Name: "Daniel", Language: "en_GB"},
	}
	en := filterVoicesByLanguage(voices, "en")
	require.Len(t, en, 2)
	assert.Equal(t, "en1", en[0].ID)
	assert.Equal(t, "en2", en[1].ID)

	all := filterVoicesByLanguage(voices, "")
	assert.Len(t, all, 3)
}

func TestDarwinOrPlatformListVoices(t *testing.T) {
	b := DefaultBackend()
	if !b.Supported() {
		t.Skip("speech backend unsupported in this environment")
	}
	voices, err := b.ListVoices(context.Background(), "")
	require.NoError(t, err)
	assert.NotNil(t, voices)
}
