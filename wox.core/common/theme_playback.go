package common

import (
	"fmt"
	"strings"
)

// ThemeViewPlayback routes one persistent layer through ranges of its shared
// timeline. Labels belong to the theme and describe compatible boundary poses.
type ThemeViewPlayback struct {
	Start    string
	Segments []ThemeViewSegment
}

type ThemeViewSegment struct {
	From          string
	To            string
	StartMs       int
	EndMs         int
	Weight        int
	MinDurationMs int `json:",omitempty"`
	MaxDurationMs int `json:",omitempty"`
}

// Bound both scheduling work and the total weight on 32-bit targets.
// Every destination needs an exit, including destinations of self-loops.
func (p *ThemeViewPlayback) validate() error {
	if len(p.Segments) < 1 || len(p.Segments) > 128 {
		return fmt.Errorf("expected 1..128 segments")
	}
	exits := make(map[string]bool)
	for i, s := range p.Segments {
		if strings.TrimSpace(s.From) == "" || len(s.From) > 64 {
			return fmt.Errorf("Segments[%d].From: expected a nonblank label of at most 64 bytes", i)
		}
		if s.StartMs < 0 || s.StartMs > 599900 || s.EndMs > 600000 || s.EndMs < s.StartMs+100 {
			return fmt.Errorf("Segments[%d]: expected a range of at least 100 ms within 0..600000", i)
		}
		if s.Weight < 1 || s.Weight > 10000 {
			return fmt.Errorf("Segments[%d].Weight: expected 1..10000", i)
		}
		if (s.MinDurationMs != 0 || s.MaxDurationMs != 0) && (s.MinDurationMs < 100 || s.MaxDurationMs < s.MinDurationMs || s.MaxDurationMs > 600000) {
			return fmt.Errorf("Segments[%d]: expected 100 <= MinDurationMs <= MaxDurationMs <= 600000", i)
		}
		exits[s.From] = true
	}
	if !exits[p.Start] {
		return fmt.Errorf("Start: missing outgoing segment")
	}
	for i, s := range p.Segments {
		if !exits[s.To] {
			return fmt.Errorf("Segments[%d].To: missing outgoing segment", i)
		}
	}
	return nil
}
