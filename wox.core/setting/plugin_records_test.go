package setting

import (
	"testing"

	"wox/database"
	"wox/util"

	"github.com/stretchr/testify/require"
)

func TestPluginRecordPagesAndConditionalBatch(t *testing.T) {
	db := openSettingSyncDB(t)
	settings := NewPluginSetting(NewPluginSettingStore(db, "note"), nil)
	other := NewPluginSetting(NewPluginSettingStore(db, "other"), nil)
	_, _, err := other.ApplyRecords([]PluginSettingEdit{{Key: "a%:1", Value: "other"}})
	require.NoError(t, err)
	_, _, err = settings.ApplyRecords([]PluginSettingEdit{{Key: "a%:1", IsLocal: true}, {Key: "a%:2", Value: "body"}, {Key: "abc"}})
	require.NoError(t, err)
	first, err := settings.ListRecords("a%:", "", 1)
	require.NoError(t, err)
	require.Equal(t, []StoredPluginSetting{{Key: "a%:1", IsLocal: true}}, first)
	second, err := settings.ListRecords("a%:", first[0].Key, 2)
	require.NoError(t, err)
	require.Equal(t, []StoredPluginSetting{{Key: "a%:2", Value: "body"}}, second)
	_, conflict, err := settings.ApplyRecords([]PluginSettingEdit{{Key: "abc", Delete: true}, {Key: "a%:1", ExpectMissing: true}})
	require.Error(t, err)
	require.Equal(t, "a%:1", conflict)
	_, exists := settings.Get("abc")
	require.True(t, exists)
	empty := ""
	_, _, err = settings.ApplyRecords([]PluginSettingEdit{{Key: "a%:1", ExpectedValue: &empty, Delete: true}})
	require.NoError(t, err)
	var count int64
	require.NoError(t, db.Model(&database.Oplog{}).Where("entity_id = ? AND key = ?", "note", "a%:1").Count(&count).Error)
	require.Zero(t, count)
	_, _, err = settings.ApplyRecords([]PluginSettingEdit{{Key: "pending", Value: "local-only after removal"}})
	require.NoError(t, err)
	_, _, err = settings.ApplyRecords([]PluginSettingEdit{{Key: "pending", Delete: true, IsLocal: true}})
	require.NoError(t, err)
	require.NoError(t, db.Model(&database.Oplog{}).Where("entity_id = ? AND key = ? AND cloud_sync_discarded = ?", "note", "pending", false).Count(&count).Error)
	require.Zero(t, count)
}

func TestListRecordsPrefixBoundsAndPlatformOverrideDelete(t *testing.T) {
	db := openSettingSyncDB(t)
	settings := NewPluginSetting(NewPluginSettingStore(db, "note"), nil)
	_, _, err := settings.ApplyRecords([]PluginSettingEdit{
		{Key: "a%:1", Value: "1"},
		{Key: "a%other", Value: "outside-colon"},
		{Key: "a_1", Value: "wildcard-like"},
		{Key: "笔记:1", Value: "cjk"},
		{Key: "笔记;2", Value: "after-cjk"},
		{Key: "📝:1", Value: "emoji"},
		{Key: "📝;2", Value: "after-emoji"},
		{Key: "\xff\xff:1", Value: "max-byte"},
		{Key: "\xff\xfe:1", Value: "before-max"},
		{Key: "theme", Value: "dark", PlatformSpecific: true},
	})
	require.NoError(t, err)

	asciiRows, err := settings.ListRecords("a%:", "", 10)
	require.NoError(t, err)
	require.Equal(t, []StoredPluginSetting{{Key: "a%:1", Value: "1"}}, asciiRows)

	cjkRows, err := settings.ListRecords("笔记:", "", 10)
	require.NoError(t, err)
	require.Equal(t, []StoredPluginSetting{{Key: "笔记:1", Value: "cjk"}}, cjkRows)

	emojiRows, err := settings.ListRecords("📝:", "", 10)
	require.NoError(t, err)
	require.Equal(t, []StoredPluginSetting{{Key: "📝:1", Value: "emoji"}}, emojiRows)

	maxByteRows, err := settings.ListRecords("\xff\xff", "", 10)
	require.NoError(t, err)
	require.Equal(t, []StoredPluginSetting{{Key: "\xff\xff:1", Value: "max-byte"}}, maxByteRows)

	changed, _, err := settings.ApplyRecords([]PluginSettingEdit{{Key: "theme", Value: "light"}})
	require.NoError(t, err)
	require.Len(t, changed, 1)
	_, hasOverride := settings.Get("theme@" + util.GetCurrentPlatform())
	require.False(t, hasOverride)
	val, exists := settings.Get("theme")
	require.True(t, exists)
	require.Equal(t, "light", val)
}
