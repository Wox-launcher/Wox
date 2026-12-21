package wrappedui

import (
	"wox/common"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
	"wox/wrapped"
)

const (
	// DefaultWindowWidth and DefaultWindowHeight define the logical Wrapped window size.
	DefaultWindowWidth  float32 = 1040
	DefaultWindowHeight float32 = 660
	// FooterHeight is cropped from exported Postcard PNGs so share images stay clean.
	FooterHeight float32 = 56
)

// HandoffGeometry describes the computed start rectangle of the proxy search bar inside the Wrapped window.
type HandoffGeometry struct {
	Active bool
	Start  wrapped.Rect
	Target wrapped.Rect
}

// SessionDeps supplies host capabilities to one yearly UIEdition without exposing launcher internals.
type SessionDeps struct {
	Report        wrapped.YearReport
	Origin        wrapped.LaunchOrigin
	Handoff       HandoffGeometry
	ReducedMotion bool
	WindowWidth   float32
	WindowHeight  float32
	Invalidate    func()
	CloseWindow   func()
	SaveNote      func(year int, note string)
	CopyImage     func() bool
	SaveImage     func()
	Translate     func(key string) string
	ResolveImage  func(img common.WoxImage, size int) *woxui.Image
	Window        func() *woxui.Window
}

// ExportCropProvider allows an EditionSession to specify a logical export rectangle
// (e.g., portrait poster card vs full landscape postcard).
type ExportCropProvider interface {
	ExportCropRect(width, height float32) woxui.Rect
}

// EditionSession owns the interactive state and widget rendering for one Wrapped window session.
type EditionSession interface {
	Build(width, height float32) woxwidget.Widget
	HandleKey(event woxui.KeyEvent) bool
	OnTextInput(event woxui.TextInputEvent)
	Dispose()
}

// UIEdition builds an interactive UI session for a specific Wrapped year.
type UIEdition interface {
	Year() int
	NewSession(deps SessionDeps) EditionSession
}

var uiEditions = util.NewHashMap[int, UIEdition]()

// RegisterUIEdition registers a yearly UI presentation package.
func RegisterUIEdition(edition UIEdition) {
	if edition == nil {
		return
	}
	uiEditions.Store(edition.Year(), edition)
}

// GetUIEdition returns the registered UIEdition for year.
func GetUIEdition(year int) (UIEdition, bool) {
	return uiEditions.Load(year)
}
