package migration

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"wox/common"
	"wox/database"
	"wox/setting"
	"wox/util"
	"wox/util/clipboard"

	"gorm.io/gorm"
)

const ignoredApplicationsSettingKey = "ignored_applications"

func init() { Register(&clipboardDefaultIgnoredAppsMigration{}) }

type clipboardDefaultIgnoredAppsMigration struct {
	resolveDefaults func() []clipboard.DefaultIgnoredApp
}

type migrationIgnoredClipboardApp struct {
	Name     string          `json:"Name"`
	Identity string          `json:"Identity"`
	Path     string          `json:"Path"`
	Icon     common.WoxImage `json:"Icon"`
}

type migrationIgnoredClipboardAppRow struct {
	App migrationIgnoredClipboardApp `json:"App"`
}

func (m *clipboardDefaultIgnoredAppsMigration) ID() string {
	return "20261222_clipboard_default_ignored_apps"
}

func (m *clipboardDefaultIgnoredAppsMigration) Description() string {
	return "Populate macOS default ignored clipboard applications when the saved list is still empty."
}

func (m *clipboardDefaultIgnoredAppsMigration) defaults() []clipboard.DefaultIgnoredApp {
	if m.resolveDefaults != nil {
		return m.resolveDefaults()
	}
	return clipboard.DefaultIgnoredApplications()
}

func ignoredApplicationsDarwinKey() string {
	return setting.PlatformSettingKey(ignoredApplicationsSettingKey, string(util.PlatformMacOS))
}

func isEmptyJSONList(raw string) bool {
	if strings.TrimSpace(raw) == "" {
		return true
	}
	var items []json.RawMessage
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return false
	}
	return len(items) == 0
}

func marshalDefaultIgnoredApps(apps []clipboard.DefaultIgnoredApp) (string, error) {
	rows := make([]migrationIgnoredClipboardAppRow, 0, len(apps))
	for _, app := range apps {
		rows = append(rows, migrationIgnoredClipboardAppRow{
			App: migrationIgnoredClipboardApp{
				Name:     app.Name,
				Identity: app.Identity,
				Path:     app.Path,
				Icon:     common.NewWoxImageFileIcon(app.Path),
			},
		})
	}
	encoded, err := json.Marshal(rows)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

// IsNeeded runs only when macOS default ignored apps exist and the profile already
// persisted an empty list. Profiles without a row pick up metadata DefaultValue.
func (m *clipboardDefaultIgnoredAppsMigration) IsNeeded(_ context.Context, db *gorm.DB) (bool, error) {
	if len(m.defaults()) == 0 {
		return false, nil
	}
	var row database.PluginSetting
	err := db.Where("plugin_id = ? AND key = ?", clipboardPluginID, ignoredApplicationsDarwinKey()).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return isEmptyJSONList(row.Value), nil
}

// Up fills an existing empty macOS ignored-app list while preserving sync locality.
func (m *clipboardDefaultIgnoredAppsMigration) Up(_ context.Context, tx *gorm.DB) error {
	defaults := m.defaults()
	if len(defaults) == 0 {
		return nil
	}
	key := ignoredApplicationsDarwinKey()
	var row database.PluginSetting
	err := tx.Where("plugin_id = ? AND key = ?", clipboardPluginID, key).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if !isEmptyJSONList(row.Value) {
		return nil
	}
	defaultJSON, err := marshalDefaultIgnoredApps(defaults)
	if err != nil {
		return err
	}
	store := setting.NewPluginSettingStore(tx, clipboardPluginID)
	return store.SetWithSync(key, defaultJSON, !row.IsLocal)
}
