// Package decoration selects and paints the holiday accessory for each launcher.
package decoration

import (
	"time"

	ui "wox/ui/runtime"
)

type monthDay struct {
	Month time.Month
	Day   int
}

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
	New              func() Effect
}

// Each launcher gets its own effect, including any cached drawing resources.
type Effect interface {
	Draw(*ui.DisplayList, Frame) FrameResult
	// ReleaseImages keeps the animation clock and one-shot event state intact.
	ReleaseImages()
}

// An effect paints above the launcher and can also hang an image from its inner top edge.
type FrameResult struct {
	Animate bool
	Edge    LauncherEdge
}

type LauncherEdge struct {
	Image  *ui.Image
	Size   ui.Size // Destination in logical units, anchored at the launcher's top left.
	Detail LauncherDetail
}

// LauncherDetail is an immutable, comparable paint value. Its bounds let a
// moving detail repaint independently of the full-width edge.
type LauncherDetail interface {
	Draw(*ui.DisplayList)
	Bounds() ui.Rect
}

func (e LauncherEdge) Draw(list *ui.DisplayList) {
	list.DrawImage(e.Image, ui.Rect{Width: e.Size.Width, Height: e.Size.Height})
	if e.Detail != nil {
		e.Detail.Draw(list)
	}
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
	Translate             func(key string) string
	MeasureText           func(text string, style ui.TextStyle) (ui.TextMetrics, error)
}

var calendar []*Definition

// Effects register once during package initialization, then the calendar is read-only.
func register(d *Definition) { calendar = append(calendar, d) }

// All returns a shallow copy of every registered holiday decoration in registration order.
func All() []*Definition {
	out := make([]*Definition, len(calendar))
	copy(out, calendar)
	return out
}

// ByID returns the registered decoration with the given ID, or nil if not found.
func ByID(id string) *Definition {
	if id == "" {
		return nil
	}
	for _, d := range calendar {
		if d.ID == id {
			return d
		}
	}
	return nil
}

// Active returns the first eligible decoration in season on this local date,
// preferring a matching regional decoration over a global fallback.
func Active(now time.Time, ctx Context) (*Definition, Period) {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	var globalDef *Definition
	var globalPeriod Period
	for _, d := range calendar {
		if !d.Audience.Matches(ctx) {
			continue
		}
		// A January occurrence can have started in the previous calendar year.
		for _, year := range [...]int{today.Year(), today.Year() - 1} {
			period := d.PeriodStartingIn(year, today.Location())
			if !today.Before(period.From) && !today.After(period.Through) {
				if !d.Audience.IsGlobal() {
					return d, period
				}
				if globalDef == nil {
					globalDef, globalPeriod = d, period
				}
				break
			}
		}
	}
	return globalDef, globalPeriod
}

// An annual period includes both endpoints and may wrap around New Year's Day.
type annualPeriod struct{ From, Through monthDay }

func (p annualPeriod) startingIn(year int, loc *time.Location) Period {
	from := time.Date(year, p.From.Month, p.From.Day, 0, 0, 0, 0, loc)
	through := time.Date(year, p.Through.Month, p.Through.Day, 0, 0, 0, 0, loc)
	if through.Before(from) {
		through = time.Date(year+1, p.Through.Month, p.Through.Day, 0, 0, 0, 0, loc)
	}
	return Period{From: from, Through: through}
}
