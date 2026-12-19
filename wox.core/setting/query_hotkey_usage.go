package setting

import (
	"slices"
	"sync"
	"time"
)

// QueryEntrance stays stable when a plugin's trigger keywords are customized.
type QueryEntrance struct {
	PluginID string
	Command  string
}

// QueryHotkeyUsage never stores search text or the identity of a selected result.
type QueryHotkeyUsage struct {
	QueryEntrance
	Dismissed bool
	Days      []QueryActiveDay
}

type QueryActiveDay struct {
	Date   string
	Direct bool
}

// Serialize read/modify/write of the local setting, publishing immutable snapshots.
var queryUsageMu sync.Mutex

// Eligible returns zero until both rolling calendar-day thresholds are met.
func (u QueryHotkeyUsage) Eligible(now time.Time) (active int, latest string) {
	if u.Dismissed {
		return 0, ""
	}
	first, last := now.AddDate(0, 0, -6).Format(time.DateOnly), now.Format(time.DateOnly)
	direct := 0
	for _, day := range u.Days {
		if day.Date < first || day.Date > last {
			continue
		}
		active++
		latest = max(latest, day.Date)
		if day.Direct {
			direct++
		}
	}
	if active < 3 || direct < 2 {
		return 0, ""
	}
	return active, latest
}

// updateQueryUsage upgrades a search-only day even if the first event was a search.
func updateQueryUsage(rows []QueryHotkeyUsage, key QueryEntrance, now time.Time, direct, dismiss bool) ([]QueryHotkeyUsage, bool) {
	today, first := now.Format(time.DateOnly), now.AddDate(0, 0, -6).Format(time.DateOnly)
	idx := slices.IndexFunc(rows, func(u QueryHotkeyUsage) bool { return u.QueryEntrance == key })
	var days []QueryActiveDay
	if idx >= 0 {
		if rows[idx].Dismissed {
			return rows, false
		}
		days = rows[idx].Days
		for _, d := range days {
			if d.Date == today && !dismiss && (d.Direct || !direct) {
				return rows, false
			}
		}
	}
	out := make([]QueryHotkeyUsage, 0, len(rows)+1)
	for _, u := range rows {
		if u.QueryEntrance == key {
			continue
		}
		if !u.Dismissed {
			u.Days = slices.DeleteFunc(slices.Clone(u.Days), func(d QueryActiveDay) bool { return d.Date < first })
			if len(u.Days) == 0 {
				continue
			}
		}
		out = append(out, u)
	}
	next := QueryHotkeyUsage{QueryEntrance: key, Dismissed: dismiss}
	if !dismiss {
		for _, d := range days {
			if d.Date >= first && d.Date != today {
				next.Days = append(next.Days, d)
			}
		}
		next.Days = append(next.Days, QueryActiveDay{today, direct})
	}
	return append(out, next), true
}

// UpdateQueryUsage bypasses sync mutation locks, including when called during a local hotkey edit.
func (s *WoxSetting) UpdateQueryUsage(key QueryEntrance, now time.Time, direct, dismiss bool) error {
	// Keep explicit dismissals even when activity tracking is paused.
	if !dismiss && s.DisableQueryHotkeySuggestions.Get() {
		return nil
	}
	queryUsageMu.Lock()
	defer queryUsageMu.Unlock()
	rows, changed := updateQueryUsage(s.QueryHotkeyUsage.Get(), key, now, direct, dismiss)
	if !changed {
		return nil
	}
	return s.QueryHotkeyUsage.SetLocal(rows)
}
