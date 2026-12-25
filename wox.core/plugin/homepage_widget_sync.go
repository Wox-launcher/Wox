package plugin

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"wox/common/widget"
	"wox/setting/definition"
)

// filterWidgetSettings applies the installed declaration in either direction.
// A missing provider is expected while Cloud Sync is installing plugins.
func (h *Widgets) filterWidgetSettings(pluginID, widgetID string, values map[string]string, excluded map[string]struct{}) bool {
	if _, blocked := excluded[strings.ToLower(pluginID)]; blocked {
		clear(values)
		return true
	}
	inst := h.manager.GetPluginInstanceById(pluginID)
	if inst == nil {
		return false
	}
	for _, d := range inst.Metadata.Widgets {
		if d.Id != widgetID {
			continue
		}
		var allowed []string
		for _, field := range d.SettingDefinitions {
			if field.Value == nil || field.IsPlatformSpecific {
				continue
			}
			switch field.Type {
			case definition.PluginSettingDefinitionTypeTextBox, definition.PluginSettingDefinitionTypeSelect, definition.PluginSettingDefinitionTypeCheckBox:
				allowed = append(allowed, field.Value.GetKey())
			}
		}
		maps.DeleteFunc(values, func(key, _ string) bool { return !slices.Contains(allowed, key) })
		return true
	}
	return false
}

// HomepageUpload filters both full snapshots and previously queued edits using
// today's plugin exclusions, even when a provider has since been uninstalled.
func (h *Widgets) HomepageUpload(raw string, excluded map[string]struct{}) (string, error) {
	return widget.HomepageConfigJSON(raw, func(id, pluginID, widgetID string, values map[string]string) {
		if len(values) == 0 || h.filterWidgetSettings(pluginID, widgetID, values, excluded) {
			return
		}
		// Only forward known cloud fields for the same unavailable instance.
		layout := h.Layout()
		var allowed []string
		if i := layout.Index(id); i >= 0 {
			card := layout.Instances[i]
			if card.PluginId == pluginID && card.WidgetId == widgetID {
				allowed = card.SyncedSettingKeys
			}
		}
		maps.DeleteFunc(values, func(key, _ string) bool { return !slices.Contains(allowed, key) })
	})
}

// ApplySyncedHomepage replaces configuration under the same lock as batch
// commits. The caller holds the sync mutation lock until oplog reconciliation.
func (h *Widgets) ApplySyncedHomepage(layout widget.Layout, deleted bool, excluded map[string]struct{}) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	old := h.Layout()
	desktop := h.DesktopLayout()
	for n := range layout.Instances {
		card := &layout.Instances[n]
		if desktop.Index(card.Id) >= 0 {
			return errors.New("widget ID conflicts with a desktop instance")
		}
		h.filterWidgetSettings(card.PluginId, card.WidgetId, card.Settings, excluded)
		card.SyncedSettingKeys = slices.Sorted(maps.Keys(card.Settings))
		i := old.Index(card.Id)
		if i < 0 {
			continue
		}
		prev := old.Instances[i]
		if prev.PluginId != card.PluginId || prev.WidgetId != card.WidgetId {
			continue
		}
		// Omitted settings may be local to this device or unknown on the sender.
		settings := maps.Clone(prev.Settings)
		if settings == nil {
			settings = card.Settings
		} else {
			maps.Copy(settings, card.Settings)
		}
		card.Settings = settings
		if card.SameProviderInput(prev) {
			card.Snapshot, card.UpdatedAt = prev.Snapshot, prev.UpdatedAt
		}
	}
	if deleted {
		if err := h.store().DeleteLocal(); err != nil {
			return err
		}
	} else if err := h.store().SetLocal(layout); err != nil {
		return err
	}
	h.invalidateRequestsLocked()
	for _, prev := range old.Instances {
		i := layout.Index(prev.Id)
		if i < 0 || !layout.Instances[i].SameProviderInput(prev) {
			h.attempts.Delete(prev.Id)
		}
	}
	return nil
}

// NotifySyncedHomepage runs outside the sync mutation lock, since the UI
// may be editing settings while waiting for a remote update to finish.
func (h *Widgets) NotifySyncedHomepage() {
	defer h.manager.lifecycle.wakePeriodic()
	h.mu.Lock()
	cb := h.notifyObserversLocked()
	h.mu.Unlock()
	if cb != nil {
		cb()
	}
	h.refreshSurface(widgetSurfaceHomepage, widget.Open, nil, "")
}
