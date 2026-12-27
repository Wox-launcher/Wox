package extension

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"howett.net/plist"
	"wox/util"
)

// Application is the shape consumed by Raycast bundles, including appPicker values.
type Application struct {
	Name         string `json:"name"`
	Path         string `json:"path"`
	BundleID     string `json:"bundleId,omitempty"`
	WindowsAppID string `json:"windowsAppId,omitempty"`
}

// validApplicationPath prevents an arbitrary document from satisfying an appPicker requirement.
func validApplicationPath(path string, info os.FileInfo) bool {
	ext := strings.ToLower(filepath.Ext(path))
	switch {
	case util.IsMacOS():
		return ext == ".app" && info.IsDir()
	case util.IsWindows():
		return (ext == ".exe" || ext == ".lnk") && info.Mode().IsRegular()
	default:
		return info.Mode().IsRegular() && (ext == ".desktop" || info.Mode().Perm()&0111 != 0)
	}
}

// applicationAt resolves identity from the installed application, not from untrusted backup metadata.
func applicationAt(path string) Application {
	name := filepath.Base(path)
	app := Application{Name: strings.TrimSuffix(name, filepath.Ext(name)), Path: path}
	if util.IsMacOS() && strings.HasSuffix(strings.ToLower(path), ".app") {
		var info struct {
			ID          string `plist:"CFBundleIdentifier"`
			DisplayName string `plist:"CFBundleDisplayName"`
		}
		if data, err := os.ReadFile(filepath.Join(path, "Contents", "Info.plist")); err == nil {
			if _, err := plist.Unmarshal(data, &info); err == nil {
				app.BundleID = info.ID
				if info.DisplayName != "" {
					app.Name = info.DisplayName
				}
			}
		}
	}
	return app
}

func (p Preference) pathType() bool {
	return p.Type == prefApplication || p.Type == prefDirectory || p.Type == prefFile
}

// defaultText resolves platform dictionaries once at the Wox metadata boundary.
func (p Preference) defaultText() string {
	value := p.Default
	if byPlatform, ok := value.(map[string]any); ok && byPlatform["path"] == nil {
		value = nil
		for key, v := range byPlatform {
			if strings.EqualFold(key, util.GetCurrentPlatform()) || (util.IsMacOS() && strings.EqualFold(key, "macOS")) {
				value = v
				break
			}
		}
	}
	if value == nil {
		return ""
	}
	text, _ := p.settingText(value)
	return text
}

type pickerRow struct {
	Path string `json:"path"`
}

// pickerPath accepts a serialized application object or a native path.
func pickerPath(value any) (string, bool) {
	if app, ok := value.(map[string]any); ok {
		value = app["path"]
	}
	path, ok := value.(string)
	if !ok || strings.ContainsRune(path, 0) {
		return "", false
	}
	if path == "~" || strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, strings.TrimPrefix(path[1:], "/"))
		}
	}
	return path, path == "" || filepath.IsAbs(path)
}

// settingText translates source defaults and exported values to the same Wox controls.
func (p Preference) settingText(value any) (string, bool) {
	if p.pathType() {
		if !p.Multiple {
			return pickerPath(value)
		}
		list, ok := value.([]any)
		if !ok {
			return "", false
		}
		rows := make([]pickerRow, 0, len(list))
		for _, item := range list {
			path, ok := pickerPath(item)
			if !ok || path == "" {
				return "", false
			}
			rows = append(rows, pickerRow{Path: path})
		}
		raw, _ := json.Marshal(rows)
		return string(raw), true
	}
	if p.Type == prefCheckbox {
		checked, ok := value.(bool)
		return strconv.FormatBool(checked), ok
	}
	text, ok := value.(string)
	if !ok {
		return "", false
	}
	switch p.Type {
	case prefDropdown:
		for _, o := range p.Data {
			if o.Value == text {
				return text, true
			}
		}
	case prefText, prefTextfield, prefPassword:
		return text, true
	}
	return "", false
}

// runtimeValue converts editor values back into JS values. Missing optional pickers are omitted.
func (p Preference) runtimeValue(text string) (any, bool) {
	required := p.Required != nil && *p.Required
	if p.Type == prefCheckbox {
		return text == "true", text == "true" || text == "false" || text == ""
	}
	if text == "" {
		// Omitting an unset dropdown lets JS destructuring apply the command's own default.
		if p.pathType() || p.Type == prefDropdown {
			return nil, !required
		}
		return "", !required
	}
	if !p.pathType() {
		return p.settingText(text)
	}
	rows := []pickerRow{{Path: text}}
	if p.Multiple && json.Unmarshal([]byte(text), &rows) != nil {
		return nil, false
	}
	if len(rows) == 0 && required {
		return nil, false
	}
	paths := make([]string, 0, len(rows))
	apps := make([]Application, 0, len(rows))
	for _, row := range rows {
		if !filepath.IsAbs(row.Path) {
			// Optional application defaults can be bundle IDs or display names, not local paths.
			if p.Type == prefApplication && !p.Multiple && !required && text == p.defaultText() {
				for _, app := range installedApplications() {
					if strings.EqualFold(app.BundleID, text) || strings.EqualFold(app.Name, text) {
						return app, true
					}
				}
				continue
			}
			return nil, false
		}
		stat, err := os.Stat(row.Path)
		if err != nil || p.Type == prefDirectory && !stat.IsDir() || p.Type == prefFile && !stat.Mode().IsRegular() || p.Type == prefApplication && !validApplicationPath(row.Path, stat) {
			if required {
				return nil, false
			}
			continue
		}
		if p.Type == prefApplication {
			apps = append(apps, applicationAt(row.Path))
		} else {
			paths = append(paths, row.Path)
		}
	}
	if p.Multiple {
		if p.Type == prefApplication {
			return apps, true
		}
		return paths, true
	}
	if len(apps) > 0 {
		return apps[0], true
	}
	if len(paths) > 0 {
		return paths[0], true
	}
	return nil, !required
}
