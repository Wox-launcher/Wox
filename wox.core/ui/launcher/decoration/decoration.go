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
	NameKey          string
	PeriodStartingIn func(int, *time.Location) Period
	Height           float32 // Logical units at the default launcher density.
	New              func() Effect
}

// Each launcher gets its own effect, including any cached drawing resources.
type Effect interface {
	Draw(*ui.DisplayList, Frame) FrameResult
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
	Elapsed               time.Duration
	Density, CornerRadius float32
	LauncherHeight        float32       // Logical height of the owner, not the sky strip.
	VisibleDelta          time.Duration // Zero on the first frame after the accessory was hidden.
	JustOpened            bool          // Only the first decoration frame of a launcher opening.
}

var calendar []*Definition

// Effects register once during package initialization, then the calendar is read-only.
func register(d *Definition) { calendar = append(calendar, d) }

// Active returns the first registered decoration in season on this local date.
func Active(now time.Time) (*Definition, Period) {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	for _, d := range calendar {
		// A January occurrence can have started in the previous calendar year.
		for _, year := range [...]int{today.Year(), today.Year() - 1} {
			period := d.PeriodStartingIn(year, today.Location())
			if !today.Before(period.From) && !today.After(period.Through) {
				return d, period
			}
		}
	}
	return nil, Period{}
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
