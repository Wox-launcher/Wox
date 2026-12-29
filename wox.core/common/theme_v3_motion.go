package common

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
)

type MotionEvent string
type MotionInterrupt string
type MotionLayer string
type MotionPathKind string

const (
	MotionShow         MotionEvent     = "Show"
	MotionSearch       MotionEvent     = "SearchStarted"
	MotionClear        MotionEvent     = "Clear"
	MotionSelect       MotionEvent     = "SelectionChanged"
	MotionDeselect     MotionEvent     = "SelectionCleared"
	MotionActionsOpen  MotionEvent     = "ActionsOpened"
	MotionActionsClose MotionEvent     = "ActionsClosed"
	MotionPreviewOpen  MotionEvent     = "PreviewOpened"
	MotionPreviewClose MotionEvent     = "PreviewClosed"
	MotionRestart      MotionInterrupt = "Restart"
	MotionContinue     MotionInterrupt = "Continue"
	MotionIgnore       MotionInterrupt = "Ignore"
	MotionQueueLatest  MotionInterrupt = "QueueLatest"
	MotionOuter        MotionLayer     = "OuterDecoration"
	MotionBelow        MotionLayer     = "BelowContent"
	MotionAbove        MotionLayer     = "AboveContent"
	MotionHelix        MotionPathKind  = "Helix"
	MotionContour      MotionPathKind  = "Contour"
)

type ThemeMotion struct {
	particles int
	Clips     map[string]MotionClip
	Rules     []MotionRule
}

type MotionClip struct {
	Region     ThemeRegion
	Layer      MotionLayer
	DurationMs int64
	View       json.RawMessage
	Path       *MotionPath
}
type MotionPath struct {
	Kind            MotionPathKind
	FrontLayer      MotionLayer
	Turns, Segments int
	Spacing, Size   float64
	Body, Tail      json.RawMessage
}

// Apply defaults before decoding to preserve explicitly authored zeroes.
func (p *MotionPath) UnmarshalJSON(data []byte) error {
	type wire MotionPath
	v := wire{Size: 16, Spacing: 5, Turns: 2, Segments: 1}
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = MotionPath(v)
	return nil
}

func canonicalMotionLayer(layer MotionLayer) MotionLayer {
	switch layer {
	case "Background":
		return MotionBelow
	case "Foreground":
		return MotionAbove
	}
	return layer
}

type MotionRule struct {
	On        MotionEvent
	Interrupt MotionInterrupt
	Run       MotionStep
}

// Steps are compiled once. Sampling uses elapsed time, never a backlog of timers.
type MotionChoice struct {
	Weight int
	Do     *MotionStep
}

type MotionStep struct {
	Choose             []MotionChoice `json:",omitempty"`
	weight             int
	Play               string
	DelayMs            *int64
	Parallel, Sequence []MotionStep
	Repeat             any
	Do                 *MotionStep
	Duration           int64 `json:"-"`
}

func (e MotionEvent) valid() bool {
	switch e {
	case MotionShow, MotionSearch, MotionClear, MotionSelect, MotionDeselect, MotionActionsOpen, MotionActionsClose, MotionPreviewOpen, MotionPreviewClose:
		return true
	}
	return false
}

func (m *ThemeMotion) Validate() error {
	if len(m.Clips) > 128 || len(m.Rules) > 128 {
		return fmt.Errorf("Motion: too many clips or rules")
	}
	costs := map[string]int{}
	for name, c := range m.Clips {
		if name == "" || !slices.Contains(ThemeRegions(), c.Region) || c.DurationMs < 1 || c.DurationMs > 600000 || len(c.View) == 0 {
			return fmt.Errorf("Motion.Clips.%s: invalid region, duration or view", name)
		}
		c.Layer = canonicalMotionLayer(c.Layer)
		if p := c.Path; p != nil && p.FrontLayer != "" {
			front := canonicalMotionLayer(p.FrontLayer)
			if c.Layer != "" && c.Layer != front {
				return fmt.Errorf("Motion.Clips.%s: Layer conflicts with Path.FrontLayer", name)
			}
			c.Layer = front
		}
		if c.Layer == "" {
			c.Layer = MotionBelow
		}
		if c.Layer != MotionBelow && c.Layer != MotionAbove && !(c.Layer == MotionOuter && c.Region == ThemeRegionApp) {
			return fmt.Errorf("Motion.Clips.%s.Layer", name)
		}
		n, err := inspectThemeTree(c.View, false)
		if err != nil {
			return fmt.Errorf("Motion.Clips.%s.View: %w", name, err)
		}
		if p := c.Path; p != nil {
			p.FrontLayer = c.Layer
			if p.Kind != MotionHelix && p.Kind != MotionContour || p.Turns < 1 || p.Turns > 16 || p.Segments < 1 || p.Segments > 128 || p.Spacing < 0 || p.Spacing > 256 || p.Size < 0 || p.Size > 512 {
				return fmt.Errorf("Motion.Clips.%s.Path: invalid trajectory", name)
			}
			for _, view := range []json.RawMessage{p.Body, p.Tail} {
				if len(view) > 0 {
					count, err := inspectThemeTree(view, false)
					if err != nil {
						return fmt.Errorf("Motion.Clips.%s.Path: %w", name, err)
					}
					n += count
				}
			}
			n *= p.Segments
		}
		m.Clips[name] = c
		costs[name] = n
	}
	total := 0
	for i := range m.Rules {
		r := &m.Rules[i]
		if !r.On.valid() {
			return fmt.Errorf("Motion.Rules[%d].On: unsupported event", i)
		}
		switch r.Interrupt {
		case "":
			r.Interrupt = MotionRestart
		case MotionRestart, MotionContinue, MotionIgnore, MotionQueueLatest:
		default:
			return fmt.Errorf("Motion.Rules[%d].Interrupt", i)
		}
		cost, err := m.compile(&r.Run, costs, 0)
		if err != nil {
			return fmt.Errorf("Motion.Rules[%d].Run: %w", i, err)
		}
		if r.Run.Duration < 0 && r.Interrupt == MotionQueueLatest {
			return fmt.Errorf("Motion.Rules[%d]: cannot queue behind infinite loop", i)
		}
		total += cost
	}
	m.particles = total
	if total > ThemeViewMaxParticles {
		return fmt.Errorf("Motion: particle budget exceeded")
	}
	return nil
}

// A negative duration means an explicitly repeating branch. Parallel siblings
// share a start time; a sequence sums durations and must be reachable.
func (m *ThemeMotion) compile(s *MotionStep, costs map[string]int, depth int) (int, error) {
	if depth > 24 {
		return 0, fmt.Errorf("animation nesting too deep")
	}
	count := 0
	for _, has := range []bool{s.Play != "", s.DelayMs != nil, s.Parallel != nil, s.Sequence != nil, s.Repeat != nil, s.Choose != nil} {
		if has {
			count++
		}
	}
	if count != 1 || (s.Do != nil) != (s.Repeat != nil) {
		return 0, fmt.Errorf("expected one playback operation")
	}
	switch {
	case s.Play != "":
		c, ok := m.Clips[s.Play]
		if !ok {
			return 0, fmt.Errorf("missing clip %q", s.Play)
		}
		s.Duration = c.DurationMs
		return costs[s.Play], nil
	case s.Choose != nil:
		// Reserve the longest branch so a repeat can seek directly to any
		// iteration without replaying a potentially unbounded random history.
		if len(s.Choose) < 2 || len(s.Choose) > 32 {
			return 0, fmt.Errorf("Choose requires 2..32 branches")
		}
		s.weight, s.Duration = 0, 0
		cost := 0
		for _, branch := range s.Choose {
			if branch.Do == nil || branch.Weight < 1 || branch.Weight > 10000 {
				return 0, fmt.Errorf("Choose requires Do and Weight 1..10000")
			}
			n, err := m.compile(branch.Do, costs, depth+1)
			if err != nil {
				return 0, err
			}
			if branch.Do.Duration <= 0 {
				return 0, fmt.Errorf("Choose requires finite, positive durations")
			}
			cost = max(cost, n)
			s.weight += branch.Weight
			s.Duration = max(s.Duration, branch.Do.Duration)
		}
		return cost, nil
	case s.DelayMs != nil:
		if *s.DelayMs < 0 || *s.DelayMs > 600000 {
			return 0, fmt.Errorf("invalid DelayMs")
		}
		s.Duration = *s.DelayMs
		return 0, nil
	case s.Do != nil:
		cost, err := m.compile(s.Do, costs, depth+1)
		if err != nil {
			return 0, err
		}
		if s.Do.Duration <= 0 {
			return 0, fmt.Errorf("invalid repeat duration")
		}
		if s.Repeat == "WhileVisible" {
			s.Duration = -1
			return cost, nil
		}
		n, ok := s.Repeat.(float64)
		if !ok || n < 1 || n > 10000 || math.Trunc(n) != n || float64(s.Do.Duration)*n > 86400000 {
			return 0, fmt.Errorf("invalid repeat count")
		}
		s.Duration = int64(n) * s.Do.Duration
		return cost, nil
	}
	children := s.Sequence
	if s.Parallel != nil {
		children = s.Parallel
	}
	if len(children) == 0 {
		return 0, fmt.Errorf("empty group")
	}
	cost := 0
	s.Duration = 0
	for i := range children {
		c := &children[i]
		n, err := m.compile(c, costs, depth+1)
		if err != nil {
			return 0, err
		}
		if s.Sequence != nil {
			if s.Duration < 0 {
				return 0, fmt.Errorf("unreachable step")
			}
			cost = max(cost, n)
			s.Duration += c.Duration
		} else {
			cost += n
			if s.Duration >= 0 {
				s.Duration = max(s.Duration, c.Duration)
			}
		}
		if c.Duration < 0 {
			s.Duration = -1
		}
		if s.Duration > 86400000 || cost > ThemeViewMaxParticles {
			return 0, fmt.Errorf("animation budget exceeded")
		}
	}
	return cost, nil
}

// Sample visits only the currently active leaves at local millisecond offsets.
func (s *MotionStep) Sample(ms int64, play func(string, int64)) {
	s.SampleSeeded(ms, 0, play)
}

// MotionSeed isolates sibling choices and repeat iterations from frame rate.
func MotionSeed(seed uint64, index int64) uint64 {
	return rand.NewPCG(seed, uint64(index)).Uint64()
}

// Choice selects the same branch for sampling and wake scheduling.
func (s *MotionStep) Choice(seed uint64) *MotionStep {
	ticket := rand.New(rand.NewPCG(seed, 1)).IntN(s.weight)
	for _, option := range s.Choose {
		ticket -= option.Weight
		if ticket < 0 {
			return option.Do
		}
	}
	return nil
}

// SampleSeeded derives choices only from the run and its location in the tree.
func (s *MotionStep) SampleSeeded(ms int64, seed uint64, play func(string, int64)) {
	if ms < 0 || s.Duration >= 0 && ms >= s.Duration {
		return
	}
	switch {
	case s.Play != "":
		play(s.Play, ms)
	case s.Do != nil:
		s.Do.SampleSeeded(ms%s.Do.Duration, MotionSeed(seed, ms/s.Do.Duration), play)
	case s.Choose != nil:
		s.Choice(seed).SampleSeeded(ms, MotionSeed(seed, 0), play)
	case s.Sequence != nil:
		for i := range s.Sequence {
			child := &s.Sequence[i]
			if child.Duration < 0 || ms < child.Duration {
				child.SampleSeeded(ms, MotionSeed(seed, int64(i)), play)
				return
			}
			ms -= child.Duration
		}
	default:
		for i := range s.Parallel {
			s.Parallel[i].SampleSeeded(ms, MotionSeed(seed, int64(i)), play)
		}
	}
}

// HasPlay is used only when a random choice has no current match. It
// prevents unrelated windows from waking at every iteration boundary.
func (s *MotionStep) HasPlay(matches func(string) bool) bool {
	if s.Play != "" {
		return matches(s.Play)
	}
	if s.Do != nil {
		return s.Do.HasPlay(matches)
	}
	for _, choice := range s.Choose {
		if choice.Do.HasPlay(matches) {
			return true
		}
	}
	for i := range s.Sequence {
		if s.Sequence[i].HasPlay(matches) {
			return true
		}
	}
	for i := range s.Parallel {
		if s.Parallel[i].HasPlay(matches) {
			return true
		}
	}
	return false
}

// AssetSources inspects only the clips resolved for the current display.
func (m *ThemeMotion) AssetSources() ([]string, error) { return themeAssetSources(m.Clips) }
