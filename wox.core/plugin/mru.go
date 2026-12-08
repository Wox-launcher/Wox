package plugin

import (
	"context"
	"encoding/json"
	"wox/common"
	"wox/i18n"
	"wox/setting"
	"wox/util"
	"wox/util/diagnostic"
)

type MRUData struct {
	// RestoredResultID binds callbacks to an existing launcher row on a deferred restore.
	RestoredResultID string `json:"-"`
	PluginID         string
	Title            string
	SubTitle         string
	Icon             common.WoxImage
	ContextData      map[string]string
	Env              QueryEnv
	LastUsed         int64
	UseCount         int
}

// mruCacheTitleTag explains why the row came from cache and lets the view format its age on hover.
func mruCacheTitleTag(ctx context.Context, item setting.MRUItem, timedOut bool) QueryResultTitleTag {
	translations := i18n.GetI18nManager()
	tooltipKey, ageKey := "i18n:mru_cached_tooltip", "i18n:mru_cached_at_tooltip"
	if timedOut {
		tooltipKey, ageKey = "i18n:mru_cached_timeout_tooltip", "i18n:mru_cached_timeout_at_tooltip"
	}
	return QueryResultTitleTag{
		Text:             translations.TranslateWox(ctx, "i18n:mru_cached_tag"),
		Kind:             QueryResultTitleTagKindMRUCache,
		Tooltip:          translations.TranslateWox(ctx, tooltipKey),
		TooltipAgeFormat: translations.TranslateWox(ctx, ageKey),
		TooltipSavedAt:   item.SnapshotSavedAt,
	}
}

// encodeMRUTails saves display fields. Core generates its decorations and row-local IDs again on restore.
func encodeMRUTails(ctx context.Context, tails []QueryResultTail) string {
	var displayTails []QueryResultTail
	for _, tail := range tails {
		if tail.IsSystemTail || tail.Image.ImageType == common.WoxImageTypeLazyLoad {
			continue
		}
		tail.Id = ""
		tail.ContextData = nil
		displayTails = append(displayTails, tail)
	}
	if len(displayTails) == 0 {
		return ""
	}
	data, err := json.Marshal(displayTails)
	if err != nil {
		util.GetLogger().Warn(ctx, "encode MRU tails: "+diagnostic.ErrorKind(err))
		return ""
	}
	return string(data)
}

// saveMRUSnapshot refreshes the saved presentation without changing the record's usage history.
func saveMRUSnapshot(ctx context.Context, item setting.MRUItem, result QueryResult) {
	tailsJSON := encodeMRUTails(ctx, result.Tails)
	if result.Title == item.Title && result.SubTitle == item.SubTitle && result.Icon == item.Icon && tailsJSON == item.TailsJSON {
		return
	}
	item.Title = result.Title
	item.SubTitle = result.SubTitle
	item.Icon = result.Icon
	item.TailsJSON = tailsJSON
	if err := setting.GetSettingManager().UpdateMRUSnapshot(ctx, item); err != nil {
		util.GetLogger().Warn(ctx, "update MRU snapshot: "+diagnostic.ErrorKind(err))
	}
}
