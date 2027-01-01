package launcher

import (
	"fmt"
	"strings"
	"time"
)

// The retained preview only needs to change when the displayed unit or count changes.
type filePreviewAge struct {
	key   string
	count int64
}

// previewAge uses elapsed time with approximate months for compact metadata.
func previewAge(age time.Duration) filePreviewAge {
	const day = 24 * time.Hour
	switch {
	case age < time.Second:
		return filePreviewAge{key: "i18n:snapshot_age_now"}
	case age < time.Minute:
		return filePreviewAge{"i18n:snapshot_age_seconds", int64(age / time.Second)}
	case age < time.Hour:
		return filePreviewAge{"i18n:snapshot_age_minutes", int64(age / time.Minute)}
	case age < day:
		return filePreviewAge{"i18n:snapshot_age_hours", int64(age / time.Hour)}
	case age < 7*day:
		return filePreviewAge{"i18n:snapshot_age_days", int64(age / day)}
	case age < 30*day:
		return filePreviewAge{"i18n:snapshot_age_weeks", int64(age / (7 * day))}
	case age < 365*day:
		return filePreviewAge{"i18n:snapshot_age_months", int64(age / (30 * day))}
	default:
		return filePreviewAge{"i18n:snapshot_age_years", int64(age / (365 * day))}
	}
}

// fileModifiedTag resolves the age at display time so cached files keep their original timestamp.
func (a *previewController) fileModifiedTag(modified, now time.Time) previewTag {
	age := previewAge(now.Sub(modified))
	label := a.language.translate(age.key)
	if age.count > 0 {
		if strings.Contains(label, "%d") {
			label = fmt.Sprintf(label, age.count)
		} else {
			label = modified.Local().Format(time.DateOnly)
		}
	}
	return previewTag{Label: label, Tooltip: a.language.translate("i18n:ui_file_preview_property_modified") + " · " + modified.Local().Format(time.DateTime)}
}
