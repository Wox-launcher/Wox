package wrapped

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"wox/common"
	"wox/setting"

	"gorm.io/gorm"
)

// YearNote holds a user's cross-year message persisted in plugin settings for Cloud Sync.
type YearNote struct {
	Text      string `json:"text"`
	UpdatedAt string `json:"updatedAt"`
}

func noteSettingKey(year int) string {
	return fmt.Sprintf("wrapped_note_%d", year)
}

// LoadNote reads the synced note written for year (stored on the sys plugin namespace).
func LoadNote(db *gorm.DB, year int) (YearNote, error) {
	if db == nil {
		return YearNote{}, nil
	}
	store := setting.NewPluginSettingStore(db, common.SysPluginID)
	var raw string
	err := store.Get(noteSettingKey(year), &raw)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return YearNote{}, nil
		}
		return YearNote{}, err
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return YearNote{}, nil
	}
	var note YearNote
	if unmarshalErr := json.Unmarshal([]byte(raw), &note); unmarshalErr != nil {
		return YearNote{Text: raw}, nil
	}
	return note, nil
}

// SaveNote persists the user's cross-year note via PluginSettingStore so Cloud Sync picks it up.
func SaveNote(db *gorm.DB, year int, text string, now time.Time) error {
	if db == nil {
		return errors.New("database is not initialized")
	}
	store := setting.NewPluginSettingStore(db, common.SysPluginID)
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return store.DeleteWithSync(noteSettingKey(year), true)
	}
	payload := YearNote{
		Text:      trimmed,
		UpdatedAt: now.Local().Format("2006-01-02"),
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return store.SetWithSync(noteSettingKey(year), string(encoded), true)
}
