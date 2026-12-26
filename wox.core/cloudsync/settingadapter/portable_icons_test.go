package settingadapter

import (
	"context"
	"testing"
	"wox/cloudsync"
	"wox/common"
	"wox/database"
	"wox/plugin"
	"wox/setting"
	"wox/util"

	"github.com/stretchr/testify/require"
)

// Simulate pre-upgrade rows and an older client sending an app picker after migration.
func TestPortableIconsInSnapshotsAndLegacySync(t *testing.T) {
	initSnapshotterTestDatabase(t)
	ctx := t.Context()
	db := database.GetDB()
	key := setting.PlatformSettingKey("ResultBindings", util.GetCurrentPlatform())
	const raw = `[{"Hash":"h","Icon":{"ImageType":"absolute","ImageData":"/old"},"Alias":"go"}]`
	const clean = `[{"Hash":"h","Alias":"go"}]`
	require.NoError(t, db.Create(&database.WoxSetting{Key: key, Value: raw}).Error)
	const apps = `[{"App":{"Identity":"app","Icon":{"ImageType":"absolute","ImageData":"/old"}}}]`
	const portable = `[{"App":{"Identity":"app"}}]`
	appKey := setting.PlatformSettingKey("ignoredApplications", util.GetCurrentPlatform())
	require.NoError(t, db.Create(&database.PluginSetting{PluginID: common.QuickJumpPluginID, Key: appKey, Value: apps}).Error)
	ops, err := NewLocalSnapshotter().collectLocalSnapshotOplogs(ctx)
	require.NoError(t, err)
	found := map[string]string{}
	for _, op := range ops {
		found[op.Key] = op.Value
	}
	require.JSONEq(t, clean, found[key])
	require.JSONEq(t, portable, found[appKey])

	allowed, _, err := PrepareUploads(ctx, []database.Oplog{{EntityType: cloudsync.EntityWoxSetting, Key: key, Operation: cloudsync.OpUpsert, Value: raw}})
	require.NoError(t, err)
	require.Len(t, allowed, 1)
	require.JSONEq(t, clean, allowed[0].Value)

	applier := NewLocalSettingApplier()
	applier.instance = func(string) *plugin.Instance { return &plugin.Instance{} }
	original := dispatchPluginSettingChange
	t.Cleanup(func() { dispatchPluginSettingChange = original })
	var notified string
	dispatchPluginSettingChange = func(_ context.Context, _, _, value string) { notified = value }
	require.NoError(t, applier.ApplyPluginSetting(ctx, common.QuickJumpPluginID, appKey, cloudsync.OpUpsert, apps))
	applier.DeliverDeferredPluginSettingNotification(ctx, common.QuickJumpPluginID, appKey, apps)
	require.JSONEq(t, portable, notified)
	var stored string
	require.NoError(t, setting.NewPluginSettingStore(db, common.QuickJumpPluginID).Get(appKey, &stored))
	require.JSONEq(t, portable, stored)
}
