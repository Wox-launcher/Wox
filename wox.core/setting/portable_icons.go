package setting

import (
	"encoding/json"
	"strings"
	"wox/cloudsync"
	"wox/common"
)

// Only Wox-owned app pickers have a known schema. Third-party settings are opaque.
func isAppPickerSetting(pluginID, key string) bool {
	switch pluginID {
	case "":
		return key == "IgnoredHotkeyApps"
	case common.WindowManagerPluginID:
		return key == "windowGroups"
	case common.AppPluginID:
		return key == "IgnoreRules"
	case common.ClipboardPluginID:
		return key == "ignored_applications"
	case common.QuickJumpPluginID:
		return key == "ignoredApplications"
	}
	return false
}

// PortableSettingIcons strips device references from settings, snapshots and legacy uploads.
// An empty plugin ID denotes a core setting. Launch paths and restore data are not icons.
func PortableSettingIcons(pluginID, key, raw string) string {
	if base, _, ok := SplitPlatformSettingKey(key); ok {
		key = base
	}
	switch pluginID {
	case "":
		if key != "ResultBindings" && key != cloudsync.SharedHotkeyKey("ResultBindings") && key != "IgnoredHotkeyApps" && key != "TrayQueries" {
			return raw
		}
	case common.URLPluginID:
		if key != "recentUrls" {
			return raw
		}
	case common.WebSearchPluginID:
		if key != "webSearches" {
			return raw
		}
	case common.ClipboardPluginID:
		if key != "favorites" && !isAppPickerSetting(pluginID, key) {
			return raw
		}
	default:
		if !isAppPickerSetting(pluginID, key) {
			return raw
		}
	}
	return rewriteSettingIcons(raw, nil)
}

// ResolveAppPickerIcons fills a display copy from the local application index only.
func ResolveAppPickerIcons(pluginID, key, raw string, resolve func(identity, path string) common.WoxImage) string {
	if !isAppPickerSetting(pluginID, key) || raw == "" || raw == "[]" {
		return raw
	}
	return rewriteSettingIcons(raw, resolve)
}

// UseNumber keeps unknown numeric fields exact when rewriting a legacy record.
func rewriteSettingIcons(raw string, resolve func(string, string) common.WoxImage) string {
	// Most values already contain portable icons. Avoid decoding large clipboard
	// collections when no device type or escaped JSON member can be present.
	if resolve == nil && !strings.Contains(raw, "\\") && !strings.Contains(raw, common.WoxImageTypeAbsolutePath) && !strings.Contains(raw, common.WoxImageTypeFileIcon) && !strings.Contains(raw, common.WoxImageTypeLazyLoad) {
		return raw
	}
	if !json.Valid([]byte(raw)) {
		return raw
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	var value any
	if decoder.Decode(&value) != nil || !rewriteIconFields(value, resolve) {
		return raw
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return raw
	}
	return string(encoded)
}

// Follow only known containers. Actions and tails are JSON strings inside result bindings.
func rewriteIconFields(value any, resolve func(string, string) common.WoxImage) bool {
	changed := false
	switch node := value.(type) {
	case []any:
		for _, item := range node {
			if rewriteIconFields(item, resolve) {
				changed = true
			}
		}
	case map[string]any:
		for key, field := range node {
			switch strings.ToLower(key) {
			case "value", "screens", "assignments", "app", "apps":
				if rewriteIconFields(field, resolve) {
					changed = true
				}
			case "actionsjson", "tailsjson":
				if raw, ok := field.(string); ok {
					if clean := rewriteSettingIcons(raw, nil); clean != raw {
						node[key] = clean
						changed = true
					}
				}
			case "icon", "image", "icondata":
				if deviceIconField(field) {
					delete(node, key)
					changed = true
				}
			}
		}
		if resolve != nil && node["Icon"] == nil {
			identity, _ := node["Identity"].(string)
			path, _ := node["Path"].(string)
			if identity != "" || path != "" {
				if icon := resolve(identity, path); !icon.IsEmpty() {
					node["Icon"] = icon
					changed = true
				}
			}
		}
	}
	return changed
}

// Image objects and serialized clipboard icons use the same type discriminator.
func deviceIconField(field any) bool {
	switch icon := field.(type) {
	case map[string]any:
		for k, v := range icon {
			if strings.EqualFold(k, "ImageType") {
				kind, _ := v.(string)
				return (common.WoxImage{ImageType: kind}).IsDeviceLocal()
			}
		}
	case string:
		kind, _, ok := strings.Cut(icon, ":")
		return ok && (common.WoxImage{ImageType: kind}).IsDeviceLocal()
	}
	return false
}
