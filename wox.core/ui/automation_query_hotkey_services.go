//go:build wox_automation

package ui

import (
	"context"
	"fmt"
	"strings"

	"wox/setting"
)

// AutomationUpsertQueryHotkey seeds or updates a query hotkey after the OS hotkey-recording boundary
// so cross-platform smoke cases can exercise Settings editing and runtime trigger paths without Accessibility prompts.
func (s *CoreServices) AutomationUpsertQueryHotkey(ctx context.Context, sessionID string, entry setting.QueryHotkey) error {
	ctx = uiServiceContext(ctx, sessionID)
	entry.Name = strings.TrimSpace(entry.Name)
	entry.Hotkey = strings.TrimSpace(entry.Hotkey)
	want := normalizeHotkeyForCompare(entry.Hotkey)
	if want == "" {
		return fmt.Errorf("query hotkey is required")
	}
	if entry.Position == "" {
		entry.Position = setting.QueryHotkeyPositionSystemDefault
	}
	woxSetting := setting.GetSettingManager().GetWoxSetting(ctx)
	existing := append([]setting.QueryHotkey(nil), woxSetting.QueryHotkeys.Get()...)
	replaced := false
	for i := range existing {
		if normalizeHotkeyForCompare(existing[i].Hotkey) == want {
			existing[i] = entry
			replaced = true
			break
		}
	}
	if !replaced {
		existing = append(existing, entry)
	}
	return woxSetting.QueryHotkeys.Set(existing)
}

// AutomationTriggerQueryHotkey invokes a persisted query hotkey through the production trigger path.
func (s *CoreServices) AutomationTriggerQueryHotkey(ctx context.Context, sessionID, hotkey string) error {
	ctx = uiServiceContext(ctx, sessionID)
	want := normalizeHotkeyForCompare(hotkey)
	if want == "" {
		return fmt.Errorf("query hotkey is required")
	}
	for _, entry := range setting.GetSettingManager().GetWoxSetting(ctx).QueryHotkeys.Get() {
		if entry.Disabled {
			continue
		}
		if normalizeHotkeyForCompare(entry.Hotkey) == want {
			return GetUIManager().triggerQueryHotkey(ctx, entry)
		}
	}
	return fmt.Errorf("query hotkey %q was not found", hotkey)
}
