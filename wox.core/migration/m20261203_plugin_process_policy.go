package migration

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"wox/cloudsync"
	"wox/database"
	"wox/plugin"
	"wox/setting"
	"wox/util"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/Masterminds/semver/v3"
)

func init() { Register(&pluginProcessPolicyMigration{}) }

type pluginProcessPolicyMigration struct{}

func (*pluginProcessPolicyMigration) ID() string { return "20261203_plugin_process_policy" }
func (*pluginProcessPolicyMigration) Description() string {
	return "Grant background permission to installed Node.js and Python plugins that use wildcard triggers or known background/long-running tasks."
}

// Audited store plugins (Node.js / Python) without Lifecycle/KeepAlive declarations
// that rely on background listeners, polling timers, or long-running child tasks.
var legacyBackgroundStorePluginIDs = map[string]struct{}{
	// Background listeners, polling timers, and filesystem watchers
	"407fdbba-bdab-4bc1-aa09-b46e811155a6": {}, // LocalSend
	"9575a1fc-d81b-4947-bcce-bd075f118f3e": {}, // RSS Reader
	"e201dc19-34fb-4ad8-8829-bfb2b2eb25d0": {}, // Crypto Portfolio
	"074ff6c9-50d1-4c26-9583-c6e48b3c48f2": {}, // Stock
	"35e4296b-89e2-492e-977b-0120eccb5c95": {}, // GitHub
	"c6f8712d-18a5-46f2-92e1-603964f4dd00": {}, // Strava
	"0057ebd4-1a85-4653-8bfa-d51557c0c7a1": {}, // Unsplash
	"a1b2c3d4-e5f6-7a8b-9c0d-1e2f3a4b5c6d": {}, // Git Projects
	"c3a91e47-8d2b-4f65-a1c0-6e9b4d7f2a18": {}, // Games
	"ad468a1d-fdb5-4fb0-88a9-d6778bb11d96": {}, // Wox.Plugin.Manasikara
	// Long-running audio, awake, timers, hooks, downloads, vault sessions, and model warmup
	"2bc0acfb-88c9-49d1-9acf-7d93ab315a53": {}, // Radio
	"b5f1cd20-c38f-4c5f-8450-fdd066928e98": {}, // Moodist
	"6dd42f91-009d-4d14-909c-97f25454eea7": {}, // Awake
	"b7e2c4a1-8f3d-4e91-9c6a-2d5b1a0e8f47": {}, // Lock Keyboard
	"b18d674a-0ae0-4d20-bd11-c5268b069306": {}, // Timer
	"1a1827d1-63ef-463b-8741-1cb2bf0ad10e": {}, // Stopwatch
	"b8e3d1a4-6c2f-4a9e-8d71-3f5c0a2e9b16": {}, // Video Downloader
	"36fa2371-144c-4f53-98bb-874f77b21849": {}, // Mole
	"c9a4e17b-5d23-4f88-a612-8b3f19e4d20c": {}, // 1Password
	"ef529aa0-1288-4a8c-b061-b98389491b4e": {}, // TOTP Codes
	"eaadbcea-c907-4efe-b09b-dfc56e1dc758": {}, // Dictation
}

// Up grants Background: true only for undeclared external plugins that need residency
// (wildcard triggers, user-configured "*" triggers, active top-10 MRU items, or audited background/long-task plugins).
// All other undeclared plugins stay on-demand without a startup prompt.
func (*pluginProcessPolicyMigration) Up(ctx context.Context, tx *gorm.DB) error {
	return migrateLegacyBackgroundPlugins(ctx, tx, util.GetLocation().GetPluginDirectory(), util.GetLocation().GetUserSingleFilePluginsDirectory())
}

// migrateLegacyBackgroundPlugins takes directories as parameters so tests can use fixtures.
func migrateLegacyBackgroundPlugins(ctx context.Context, tx *gorm.DB, pluginDirectory, singleFileDirectory string) error {
	userWildcardIDs, err := loadUserWildcardPluginIDs(tx)
	if err != nil {
		return err
	}
	activeMRUIDs, err := loadActiveMRUPluginIDs(ctx, tx)
	if err != nil {
		return err
	}
	for _, id := range legacyBackgroundPluginIDs(ctx, pluginDirectory, singleFileDirectory, userWildcardIDs, activeMRUIDs) {
		row := database.WoxSetting{Key: cloudsync.PluginBackgroundSettingPrefix + id, Value: "true"}
		// The missing-key snapshot can publish this default without overriding a cloud choice.
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
			return err
		}
	}
	return nil
}

func loadActiveMRUPluginIDs(ctx context.Context, tx *gorm.DB) (map[string]bool, error) {
	result := map[string]bool{}
	if tx.Migrator().HasTable(&database.HomepageRecord{}) {
		items, err := setting.NewHomepageManager(tx).GetHomepageItems(ctx, 10)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			if id := strings.ToLower(strings.TrimSpace(item.PluginID)); id != "" {
				result[id] = true
			}
		}
		return result, nil
	}
	if !tx.Migrator().HasTable("mru_records") {
		return result, nil
	}
	var pluginIDs []string
	if err := tx.WithContext(ctx).Table("mru_records").Where("use_count >= ?", setting.HomepageMinUseCount).Order("last_used DESC, use_count DESC").Limit(10).Pluck("plugin_id", &pluginIDs).Error; err != nil {
		return nil, err
	}
	for _, pluginID := range pluginIDs {
		if id := strings.ToLower(strings.TrimSpace(pluginID)); id != "" {
			result[id] = true
		}
	}
	return result, nil
}

func loadUserWildcardPluginIDs(tx *gorm.DB) (map[string]bool, error) {
	result := map[string]bool{}
	if !tx.Migrator().HasTable(&database.PluginSetting{}) {
		return result, nil
	}
	var rows []database.PluginSetting
	if err := tx.Where("key = ?", "TriggerKeywords").Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		var keywords []string
		if json.Unmarshal([]byte(row.Value), &keywords) == nil && slices.Contains(keywords, "*") {
			if id := strings.ToLower(strings.TrimSpace(row.PluginID)); id != "" {
				result[id] = true
			}
		}
	}
	return result, nil
}

func isExternalProcessRuntime(runtime string) bool {
	return strings.EqualFold(runtime, string(plugin.PLUGIN_RUNTIME_NODEJS)) || strings.EqualFold(runtime, string(plugin.PLUGIN_RUNTIME_PYTHON))
}

func shouldDefaultToBackground(metadata plugin.Metadata, userWildcardIDs, activeMRUIDs map[string]bool) bool {
	id := strings.ToLower(strings.TrimSpace(metadata.Id))
	if slices.Contains(metadata.TriggerKeywords, "*") || userWildcardIDs[id] || activeMRUIDs[id] {
		return true
	}
	_, known := legacyBackgroundStorePluginIDs[id]
	return known
}

// legacyBackgroundPluginIDs resolves the active (highest-version) installed artifact per ID
// first, then returns IDs of undeclared Node.js/Python plugins that need background permission.
// If a user already has a newer local WASM build installed, its runtime takes precedence.
func legacyBackgroundPluginIDs(ctx context.Context, pluginDirectory, singleFileDirectory string, userWildcardIDs, activeMRUIDs map[string]bool) []string {
	activeByID := map[string]plugin.Metadata{}
	record := func(metadata plugin.Metadata) {
		id := strings.ToLower(strings.TrimSpace(metadata.Id))
		if id == "" {
			return
		}
		existing, exists := activeByID[id]
		if !exists {
			activeByID[id] = metadata
			return
		}
		existingVer, existingErr := semver.NewVersion(existing.Version)
		currentVer, currentErr := semver.NewVersion(metadata.Version)
		if currentErr == nil && (existingErr != nil || currentVer.GreaterThan(existingVer)) {
			activeByID[id] = metadata
		}
	}
	if entries, err := os.ReadDir(pluginDirectory); err == nil {
		for _, entry := range entries {
			if !entry.IsDir() || plugin.IsReservedUserPluginDirectory(entry.Name()) {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(pluginDirectory, entry.Name(), "plugin.json"))
			if err != nil {
				continue
			}
			var metadata plugin.Metadata
			if json.Unmarshal(raw, &metadata) == nil {
				record(metadata)
			}
		}
	}
	if entries, err := os.ReadDir(singleFileDirectory); err == nil {
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			if metadata, err := plugin.ParseSingleFilePluginMetadata(ctx, filepath.Join(singleFileDirectory, entry.Name())); err == nil {
				record(metadata)
			}
		}
	}

	var ids []string
	for id, metadata := range activeByID {
		if metadata.Lifecycle == nil && isExternalProcessRuntime(metadata.Runtime) && shouldDefaultToBackground(metadata, userWildcardIDs, activeMRUIDs) {
			ids = append(ids, id)
		}
	}
	return ids
}
