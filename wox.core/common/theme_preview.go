package common

import "fmt"

type PreviewState string
type PreviewAppearance string
type PreviewDiagnosticCode string

const (
	PreviewIdle        PreviewState          = "idle"
	PreviewWidgets     PreviewState          = "widgets"
	PreviewHomeResults PreviewState          = "home-results"
	PreviewHomeMixed   PreviewState          = "home-mixed"
	PreviewSearching   PreviewState          = "searching"
	PreviewActions     PreviewState          = "actions"
	PreviewPane        PreviewState          = "preview"
	PreviewLight       PreviewAppearance     = "light"
	PreviewDark        PreviewAppearance     = "dark"
	PreviewLowContrast PreviewDiagnosticCode = "lowContrast"
	PreviewOutside     PreviewDiagnosticCode = "outsideCanvas"
	PreviewClipped     PreviewDiagnosticCode = "clipped"
	PreviewSampling    PreviewDiagnosticCode = "hostAnimation"
	PreviewBudget      PreviewDiagnosticCode = "imageBudget"
	PreviewOverdraw    PreviewDiagnosticCode = "largeAnimatedLayer"
	PreviewHidden      PreviewDiagnosticCode = "hiddenLayer"
)

// ThemePreviewOptions contains only synthetic scene controls, with no live session identity.
type ThemePreviewOptions struct {
	Events        []ThemePreviewEvent `json:"events,omitempty"`
	State         PreviewState        `json:"state"`
	Width         int                 `json:"width"`
	Scale         float32             `json:"scale"`
	TimeMs        int                 `json:"timeMs"`
	Seed          uint64              `json:"seed"`
	Appearance    PreviewAppearance   `json:"appearance"`
	ReducedMotion bool                `json:"reducedMotion"`
}

// Reject oversized or ambiguous requests before loading resources.
func (p ThemePreviewOptions) Validate() error {
	switch p.State {
	case PreviewIdle, PreviewWidgets, PreviewHomeResults, PreviewHomeMixed, PreviewSearching, PreviewActions, PreviewPane:
	default:
		return fmt.Errorf("invalid preview state")
	}
	if p.Appearance != "" && p.Appearance != PreviewLight && p.Appearance != PreviewDark {
		return fmt.Errorf("invalid appearance")
	}
	if p.Width < 320 || p.Width > 1600 || !(p.Scale >= 1 && p.Scale <= 3) || p.TimeMs < 0 || p.TimeMs > 600000 {
		return fmt.Errorf("expected width 320..1600, scale 1..3 and timeMs 0..600000")
	}
	return p.validateEvents()
}

type PreviewDiagnostic struct {
	Code   PreviewDiagnosticCode `json:"code"`
	Target string                `json:"target"`
	Value  float64               `json:"value,omitempty"`
}

type ThemePreviewResult struct {
	Replay      bool                `json:"replay,omitempty"`
	PNG         []byte              `json:"png"`
	Width       int                 `json:"width"`
	Height      int                 `json:"height"`
	ImageBytes  int                 `json:"imageBytes"`
	Diagnostics []PreviewDiagnostic `json:"diagnostics"`
}
