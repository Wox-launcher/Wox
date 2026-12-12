package audio

import (
	"math"
	"sync"
	"time"
)

var defaultBandFrequencies = []float64{60, 180, 360, 720, 1400, 2800, 5000, 8500}

// SpectrumAnalyzer computes smoothed, throttled logarithmic frequency band levels from mono PCM.
type SpectrumAnalyzer struct {
	mu          sync.Mutex
	bands       int
	freqs       []float64
	ceilingDB   float64
	prevLevels  []float64
	lastEmitted time.Time
}

// NewSpectrumAnalyzer creates an analyzer clamped to 1..32 bands.
func NewSpectrumAnalyzer(bands int) *SpectrumAnalyzer {
	if bands <= 0 {
		bands = 8
	}
	if bands > 32 {
		bands = 32
	}
	freqs := make([]float64, bands)
	if bands == len(defaultBandFrequencies) {
		copy(freqs, defaultBandFrequencies)
	} else {
		minLog := math.Log10(60)
		maxLog := math.Log10(8500)
		for i := 0; i < bands; i++ {
			t := 0.5
			if bands > 1 {
				t = float64(i) / float64(bands-1)
			}
			freqs[i] = math.Pow(10, minLog+t*(maxLog-minLog))
		}
	}
	return &SpectrumAnalyzer{
		bands:     bands,
		freqs:     freqs,
		ceilingDB: -24,
	}
}

// PushPCM ingests mono float32 PCM samples and returns normalized [0..1] band levels when the 80ms throttle elapses.
func (s *SpectrumAnalyzer) PushPCM(samples []float32, sampleRate int, now time.Time) ([]float64, bool) {
	if len(samples) == 0 || sampleRate <= 0 {
		return nil, false
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.lastEmitted.IsZero() && now.Sub(s.lastEmitted) < 80*time.Millisecond {
		return nil, false
	}
	elapsedMs := 80.0
	if !s.lastEmitted.IsZero() {
		elapsedMs = math.Max(1, float64(now.Sub(s.lastEmitted).Milliseconds()))
	}
	s.lastEmitted = now

	n := len(samples)
	if n > 1024 {
		samples = samples[n-1024:]
		n = 1024
	}

	decibels := make([]float64, s.bands)
	maxDB := -120.0
	for b, freq := range s.freqs {
		if freq >= float64(sampleRate)*0.49 {
			decibels[b] = -96
			continue
		}
		omega := 2.0 * math.Pi * freq / float64(sampleRate)
		coeff := 2.0 * math.Cos(omega)
		var q0, q1, q2 float64
		for i := 0; i < n; i++ {
			// Hann window reduces spectral leakage across adjacent bands.
			w := 0.5 * (1.0 - math.Cos(2.0*math.Pi*float64(i)/float64(max(1, n-1))))
			x := float64(samples[i]) * w
			q0 = coeff*q1 - q2 + x
			q2 = q1
			q1 = q0
		}
		power := q1*q1 + q2*q2 - q1*q2*coeff
		if power < 1e-18 {
			decibels[b] = -96
		} else {
			rms := math.Sqrt(power) / (float64(n) * 0.5)
			db := 20.0 * math.Log10(math.Max(rms, 1e-9))
			decibels[b] = db
		}
		if decibels[b] > maxDB {
			maxDB = decibels[b]
		}
	}

	s.ceilingDB = math.Max(-24, math.Max(maxDB+7, s.ceilingDB-0.55))
	levels := make([]float64, s.bands)
	release := math.Exp(-elapsedMs / 230.0)
	for i, db := range decibels {
		norm := math.Max(0, (db+66.0)/(s.ceilingDB+66.0))
		level := math.Min(1.0, math.Pow(norm, 1.65))
		if s.prevLevels != nil && i < len(s.prevLevels) {
			level = level + math.Max(0, s.prevLevels[i]-level)*release
			if level > 1.0 {
				level = 1.0
			}
		}
		levels[i] = level
	}
	s.prevLevels = append([]float64(nil), levels...)
	return levels, true
}
