package extension

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"gorm.io/gorm"
	"wox/cloudsync"
	"wox/database"
	"wox/setting"
)

// ImportPreferences restricts the backup to declared fields and reports incompatible keys without values.
func (d Descriptor) ImportPreferences(raw map[string]json.RawMessage) (map[string]string, []string) {
	values := map[string]string{}
	var skipped []string
	read := func(prefs []Preference, prefix string) {
		for _, pref := range prefs {
			key := prefix + pref.Name
			value, present := raw[key]
			if !present || strings.TrimSpace(string(value)) == "null" {
				continue
			}
			var decoded any
			if json.Unmarshal(value, &decoded) == nil {
				if text, ok := pref.settingText(decoded); ok {
					// A backup path that no longer exists must not replace a valid local default.
					if pref.pathType() && text != "" && text != "[]" {
						check := pref
						required := true
						check.Required = &required
						if _, valid := check.runtimeValue(text); !valid {
							skipped = append(skipped, key)
							continue
						}
					}
					values[key] = text
					continue
				}
			}
			skipped = append(skipped, key)
		}
	}
	read(d.Manifest.Preferences, "preference:")
	for _, c := range d.Commands {
		read(c.Preferences, "command:"+c.Name+":")
	}
	return values, skipped
}

// LocalSetting uses the same policy as the native setting definitions, including skipped commands.
func (d Descriptor) LocalSetting(key string) bool {
	key, _, _ = strings.Cut(key, "@")
	prefs := d.Manifest.Preferences
	name, ok := strings.CutPrefix(key, "preference:")
	if !ok {
		command, field, exists := strings.Cut(strings.TrimPrefix(key, "command:"), ":")
		if !exists || !strings.HasPrefix(key, "command:") {
			return false
		}
		name = field
		prefs = nil
		for _, c := range d.Manifest.Commands {
			if c.Name == command {
				prefs = c.Preferences
				break
			}
		}
	}
	for _, p := range prefs {
		if p.Name == name {
			return p.Type == prefPassword || p.pathType()
		}
	}
	return false
}

// saveImportedPreferences commits values and sync records together. Existing Wox overrides win on replacement.
func (d Descriptor) saveImportedPreferences(ctx context.Context, values map[string]string) error {
	if len(values) == 0 {
		return nil
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	// Acquire the sync lock before opening the transaction, as ordinary setting writes do.
	return cloudsync.WithLocalSyncMutation(func() error {
		return database.GetDB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			store := setting.NewPluginSettingStore(tx, d.Metadata.Id)
			for _, key := range keys {
				var existing string
				if err := store.Get(key, &existing); err == nil {
					continue
				} else if !errors.Is(err, gorm.ErrRecordNotFound) {
					return fmt.Errorf("cannot read Raycast preference %q", key)
				}
				if err := store.SetWithSync(key, values[key], !d.LocalSetting(key)); err != nil {
					return fmt.Errorf("cannot save Raycast preference %q", key)
				}
			}
			return nil
		})
	})
}
