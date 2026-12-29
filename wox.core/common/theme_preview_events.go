package common

import "fmt"

// PreviewAction is a synthetic launcher event. No event dispatches a real query.
type PreviewAction string

const (
	PreviewShow         PreviewAction = "Show"
	PreviewQuery        PreviewAction = "Query"
	PreviewCompose      PreviewAction = "Compose"
	PreviewSelect       PreviewAction = "Select"
	PreviewClear        PreviewAction = "Clear"
	PreviewOpenActions  PreviewAction = "OpenActions"
	PreviewCloseActions PreviewAction = "CloseActions"
	PreviewOpenPane     PreviewAction = "OpenPreview"
	PreviewClosePane    PreviewAction = "ClosePreview"
	PreviewResultCount                = 6
)

// At is absolute time from opening in milliseconds. Index is zero-based.
type ThemePreviewEvent struct {
	At     int           `json:"at"`
	Action PreviewAction `json:"action"`
	Text   string        `json:"text,omitempty"`
	Index  *int          `json:"index,omitempty"`
}

// An empty query can still select a result. Preserve the configured
// homepage when clearing a search or opening from a replay.
func (s PreviewState) Homepage() PreviewState {
	switch s {
	case PreviewWidgets, PreviewHomeResults, PreviewHomeMixed:
		return s
	default:
		return PreviewIdle
	}
}

func (s PreviewState) HasResults() bool {
	return s != PreviewIdle && s != PreviewWidgets
}

// Bound the number of paint passes per request. Future events are validated
// too, so the same script can be sampled at any point without changing it.
func (p ThemePreviewOptions) validateEvents() error {
	if len(p.Events) > 32 {
		return fmt.Errorf("at most 32 preview events")
	}
	homeResults := p.State.Homepage().HasResults()
	results := p.State.HasResults()
	for i, e := range p.Events {
		if e.At < 0 || e.At > 600000 || i > 0 && e.At < p.Events[i-1].At || len(e.Text) > 512 {
			return fmt.Errorf("events[%d]: expected ordered times 0..600000 and up to 512 bytes of text", i)
		}
		if e.Index != nil && e.Action != PreviewSelect || e.Text != "" && e.Action != PreviewQuery && e.Action != PreviewCompose {
			return fmt.Errorf("events[%d]: unexpected text or index", i)
		}
		switch e.Action {
		case PreviewShow:
			if i != 0 || e.At != 0 {
				return fmt.Errorf("events[%d]: Show must be first at 0", i)
			}
			results = homeResults
		case PreviewQuery, PreviewCompose:
			results = e.Text != "" || homeResults
		case PreviewClear:
			results = homeResults
		case PreviewSelect:
			if !results || e.Index == nil || *e.Index < 0 || *e.Index >= PreviewResultCount {
				return fmt.Errorf("events[%d]: select an existing result 0..5", i)
			}
		case PreviewOpenActions, PreviewCloseActions, PreviewOpenPane, PreviewClosePane:
			if !results {
				return fmt.Errorf("events[%d]: panel requires results", i)
			}
		default:
			return fmt.Errorf("events[%d]: unknown action", i)
		}
	}
	return nil
}
