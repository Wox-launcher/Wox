package ui

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"wox/cloudsync"
	"wox/plugin"
	"wox/setting"
	"wox/ui/contract"
)

// assignShortcutLetters stops probing as soon as the hint is full.
func assignShortcutLetters(items []plugin.QueryHotkeyRecommendation, available func(string) bool) []plugin.QueryHotkeyRecommendation {
	tried := map[string]bool{}
	var out []plugin.QueryHotkeyRecommendation
	for _, item := range items {
		letters := item.Entrance.Command
		if letters == "" {
			letters = strings.TrimSpace(item.Query)
		}
		for _, r := range strings.ToUpper(letters) {
			if r < 'A' || r > 'Z' {
				continue
			}
			combo := "Ctrl+Alt+" + string(r)
			if tried[combo] {
				continue
			}
			tried[combo] = true
			if available(combo) {
				item.Hotkey = combo
				out = append(out, item)
				if len(out) == contract.MaxQueryShortcuts {
					return out
				}
				break
			}
		}
	}
	return out
}

// QueryShortcuts is called on a worker only when the hotkey settings page is opened.
func (*CoreServices) QueryShortcuts(ctx context.Context) []plugin.QueryHotkeyRecommendation {
	items := plugin.GetPluginManager().QueryShortcutCandidates(ctx, time.Now())
	return assignShortcutLetters(items, func(combo string) bool {
		return ctx.Err() == nil && GetUIManager().CheckHotkeyAvailability(ctx, combo).Available
	})
}

func (*CoreServices) DismissQueryShortcut(ctx context.Context, key setting.QueryEntrance) error {
	return setting.GetSettingManager().GetWoxSetting(ctx).UpdateQueryUsage(key, time.Now(), false, true)
}

// Append to the current configuration under the same lock as settings edits and sync.
// A stale recommendation must never replace a newly edited binding.
func (*CoreServices) AddQueryShortcut(ctx context.Context, item plugin.QueryHotkeyRecommendation) ([]setting.QueryHotkey, error) {
	s := setting.GetSettingManager().GetWoxSetting(ctx)
	var saved []setting.QueryHotkey
	err := cloudsync.WithLocalSyncMutation(func() error {
		candidates := plugin.GetPluginManager().QueryShortcutCandidates(ctx, time.Now())
		if item.Hotkey == "" || !slices.ContainsFunc(candidates, func(c plugin.QueryHotkeyRecommendation) bool {
			return c.Entrance == item.Entrance && c.Query == item.Query
		}) ||
			!GetUIManager().CheckHotkeyAvailability(ctx, item.Hotkey).Available {
			return errors.New("shortcut no longer available")
		}
		next := append(slices.Clone(s.QueryHotkeys.Get()), setting.QueryHotkey{Name: item.Name, Hotkey: item.Hotkey, Query: item.Query, Position: setting.QueryHotkeyPositionSystemDefault})
		raw, err := json.Marshal(next)
		if err != nil {
			return err
		}
		if err = updateLocalHotkeySetting(ctx, s, "QueryHotkeys", string(raw)); err != nil {
			return err
		}
		saved = slices.Clone(s.QueryHotkeys.Get())
		return nil
	})
	return saved, err
}
