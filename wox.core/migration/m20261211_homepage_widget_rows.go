package migration

import (
	"context"
	"encoding/json"
	"errors"

	"wox/common/widget"
	"wox/setting"

	"gorm.io/gorm"
)

func init() { Register(&homepageWidgetRowsMigration{}) }

type homepageWidgetRowsMigration struct{}

func (*homepageWidgetRowsMigration) ID() string { return "20261211_homepage_widget_rows" }

func (*homepageWidgetRowsMigration) Description() string {
	return "Preserve homepage widget row boundaries."
}

// Rewrite only the row markers. Snapshots and plugin-defined settings can contain unknown fields.
func (*homepageWidgetRowsMigration) Up(ctx context.Context, tx *gorm.DB) error {
	const key = "HomepageWidgetLayout"
	store := setting.NewWoxSettingStore(tx.WithContext(ctx))
	var layout map[string]json.RawMessage
	err := store.Get(key, &layout)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, ok := layout["RowBreaks"]; ok {
		return nil
	}
	var instances []json.RawMessage
	if raw, ok := layout["Instances"]; ok {
		if err := json.Unmarshal(raw, &instances); err != nil {
			return err
		}
	}
	first := widget.CardsPerRow
	if raw, ok := layout["RowBreak"]; ok {
		if err := json.Unmarshal(raw, &first); err != nil {
			return err
		}
		delete(layout, "RowBreak")
	} else if len(instances) <= widget.CardsPerRow {
		return nil
	}
	if first <= 0 || first > widget.CardsPerRow || first >= len(instances) {
		first = widget.CardsPerRow
	}
	var breaks []int
	for next := first; next < len(instances); next += widget.CardsPerRow {
		breaks = append(breaks, next)
	}
	if len(breaks) > 0 {
		layout["RowBreaks"], err = json.Marshal(breaks)
		if err != nil {
			return err
		}
	}
	return store.Set(key, layout)
}
