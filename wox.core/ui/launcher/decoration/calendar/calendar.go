// Package calendar selects a built-in decoration for a local date and audience.
package calendar

import (
	"time"

	"wox/ui/launcher/decoration"
	"wox/ui/launcher/decoration/christmas"
	"wox/ui/launcher/decoration/lunarnewyear"
	"wox/ui/launcher/decoration/newyear"
)

// Keep this order stable in the settings picker and for global fallback.
var builtins = []*decoration.Definition{&christmas.Definition, &lunarnewyear.Definition, &newyear.Definition}

// All returns a copy of the built-in list in picker order.
func All() []*decoration.Definition {
	out := make([]*decoration.Definition, len(builtins))
	copy(out, builtins)
	return out
}

// ByID returns the registered decoration with the given ID, or nil if not found.
func ByID(id string) *decoration.Definition {
	if id == "" {
		return nil
	}
	for _, d := range builtins {
		if d.ID == id {
			return d
		}
	}
	return nil
}

// Active returns the first eligible decoration in season on this local date,
// preferring a matching regional decoration over a global fallback.
func Active(now time.Time, ctx decoration.Context) (*decoration.Definition, decoration.Period) {
	return active(builtins, now, ctx)
}

// Regional holidays take priority over the first matching global entry.
func active(builtins []*decoration.Definition, now time.Time, ctx decoration.Context) (*decoration.Definition, decoration.Period) {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	var globalDef *decoration.Definition
	var globalPeriod decoration.Period
	for _, d := range builtins {
		if !d.Audience.Matches(ctx) {
			continue
		}
		// A January occurrence can have started in the previous builtins year.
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
