// Package decoration defines the scene contract for built-in holiday artwork.
package decoration

import (
	"time"

	ui "wox/ui/runtime"
)

// Period contains the first and last local calendar dates, both inclusive.
type Period struct{ From, Through time.Time }

// PeriodStartingIn returns the occurrence that begins in the given local year.
// A decoration can supply different Gregorian dates each year.
type Definition struct {
	ID               string
	NameKey          string
	PeriodStartingIn func(int, *time.Location) Period
	Audience         Audience
	Height           float32 // Logical units at the default launcher density.
	New              func() Scene
}

// A scene builds a retained WoxView tree once per launcher. Update samples
// the same instant for the outer artwork and the inner foreground.
type Scene interface {
	Compile() (*Artwork, error)
	Update(Frame) LauncherEdge
	ReleaseImages()
	// NeedsPrepare runs on the UI thread. Prepare builds only from immutable
	// inputs on a worker and returns a UI-thread commit.
	NeedsPrepare(PrepareRequest) bool
	Prepare(PrepareRequest) func()
}

// PrepareRequest captures immutable viewport inputs for off-UI-thread asset warm-up.
type PrepareRequest struct {
	Width, Scale, Density, CornerRadius float32
	DarkTheme                           bool
}

// LauncherEdge is an immutable, comparable foreground pose. Keeping it separate
// avoids repainting the launcher when only the exterior animation has changed.
type LauncherEdge struct {
	Image  *ui.Image
	Size   ui.Size // Destination in logical units, anchored at the launcher's top left.
	Detail LauncherDetail
}

// LauncherDetail is an immutable, comparable paint value. Its bounds let a
// moving detail repaint independently of the full-width edge.
type LauncherDetail interface {
	Bounds() ui.Rect
}

type Frame struct {
	ui.FrameInfo
	Now                   time.Time // Wall clock time for year-aware effects; falls back to time.Now() when zero.
	Elapsed               time.Duration
	Density, CornerRadius float32
	LauncherHeight        float32       // Logical height of the owner, not the sky strip.
	VisibleDelta          time.Duration // Zero on the first frame after the accessory was hidden.
	JustOpened            bool          // Only the first decoration frame of a launcher opening.
	QueryActive           bool          // True while the user has typed or composed text in the query box.
	DarkTheme             bool          // True when the launcher surface uses a dark palette.
	ReducedMotion         bool          // True when the OS requests reduced motion; the scene should hold a static pose.
	Translate             func(key string) string
	MeasureText           func(text string, style ui.TextStyle) (ui.TextMetrics, error)
}

// Annual includes both local dates, including ranges that wrap into January.
func Annual(fromMonth time.Month, fromDay int, throughMonth time.Month, throughDay int) func(int, *time.Location) Period {
	return func(year int, loc *time.Location) Period {
		from := time.Date(year, fromMonth, fromDay, 0, 0, 0, 0, loc)
		through := time.Date(year, throughMonth, throughDay, 0, 0, 0, 0, loc)
		if through.Before(from) {
			through = time.Date(year+1, throughMonth, throughDay, 0, 0, 0, 0, loc)
		}
		return Period{From: from, Through: through}
	}
}
