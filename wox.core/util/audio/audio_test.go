package audio

import (
	"math"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIsBlockedIP(t *testing.T) {
	blocked := []string{
		"127.0.0.1",
		"10.0.0.1",
		"172.16.5.4",
		"192.168.1.10",
		"169.254.169.254",
		"100.64.0.1",
		"0.0.0.0",
		"::1",
		"fe80::1",
		"fc00::1",
	}
	for _, s := range blocked {
		assert.True(t, isBlockedIP(net.ParseIP(s)), "expected blocked IP: %s", s)
	}
	allowed := []string{
		"8.8.8.8",
		"1.1.1.1",
		"2606:4700:4700::1111",
	}
	for _, s := range allowed {
		assert.False(t, isBlockedIP(net.ParseIP(s)), "expected allowed IP: %s", s)
	}
}

func TestExtractPlaylistStreamURL(t *testing.T) {
	m3u := "#EXTM3U\n#EXTINF:-1,Radio Paradise\nhttps://stream.radioparadise.com/aac-320\n"
	assert.Equal(t, "https://stream.radioparadise.com/aac-320", extractPlaylistStreamURL(m3u, false))

	pls := "[playlist]\nNumberOfEntries=1\nFile1=http://ice1.somafm.com/groovesalad-128-mp3\nTitle1=SomaFM\n"
	assert.Equal(t, "http://ice1.somafm.com/groovesalad-128-mp3", extractPlaylistStreamURL(pls, true))

	assert.Equal(t, "", extractPlaylistStreamURL("file:///etc/passwd", false))
}

func TestSpectrumAnalyzerSineThrottleAndDecay(t *testing.T) {
	analyzer := NewSpectrumAnalyzer(8)
	sampleRate := 44100
	samples := make([]float32, 1024)
	for i := range samples {
		samples[i] = float32(0.5 * math.Sin(2.0*math.Pi*360.0*float64(i)/float64(sampleRate)))
	}

	t0 := time.Now()
	levels, ok := analyzer.PushPCM(samples, sampleRate, t0)
	require.True(t, ok)
	require.Len(t, levels, 8)
	// Band index 2 corresponds to 360Hz.
	assert.Greater(t, levels[2], levels[0])
	assert.Greater(t, levels[2], levels[7])

	// Throttled within 80ms.
	_, okTooSoon := analyzer.PushPCM(samples, sampleRate, t0.Add(30*time.Millisecond))
	assert.False(t, okTooSoon)

	// Silence after 100ms decays smoothly instead of dropping abruptly.
	silence := make([]float32, 1024)
	decayed, okDecay := analyzer.PushPCM(silence, sampleRate, t0.Add(100*time.Millisecond))
	require.True(t, okDecay)
	assert.Less(t, decayed[2], levels[2])
	assert.Greater(t, decayed[2], 0.0)
}
