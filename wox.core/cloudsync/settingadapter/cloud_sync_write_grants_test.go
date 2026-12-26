package settingadapter

import (
	"context"
	"testing"

	"wox/cloudsync"
	"wox/setting"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFilesystemWritePermissionExcludedFromCloudSync(t *testing.T) {
	key := setting.PluginFilesystemWritePermissionPrefix + "notebook"
	assert.False(t, allowsWoxUpload(map[string]bool{}, key))

	applier := &LocalSettingApplier{}
	err := applier.ApplyWoxSetting(context.Background(), key, cloudsync.OpUpsert, `[{"Path":"/tmp/vault","Kind":"directory"}]`)
	require.NoError(t, err)
}
