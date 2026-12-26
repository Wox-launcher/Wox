package browserbookmark

import (
	"context"
	"crypto/md5"
	"fmt"
	"os"
	"path"
	"testing"
	"wox/common"
	"wox/plugin"
	"wox/util"

	"github.com/stretchr/testify/require"
)

// A foreign icon must be ignored even if a different file exists at that path here.
func TestBookmarkRestoreUsesCurrentDeviceCache(t *testing.T) {
	t.Setenv(util.TestWoxDataDirEnv, t.TempDir())
	t.Setenv(util.TestUserDataDirEnv, t.TempDir())
	require.NoError(t, util.GetLocation().Init())
	const host = "https://bookmark.test"
	url := host + "/page"
	p := BrowserBookmarkPlugin{bookmarks: []Bookmark{{Name: "page", Url: url}}}
	foreign := path.Join(t.TempDir(), "other.png")
	require.NoError(t, os.WriteFile(foreign, []byte("other"), 0600))
	req := plugin.RestoreQueryResultRequest{IdentityKey: url, Icon: common.NewWoxImageAbsolutePath(foreign)}
	restore := func() common.WoxImage {
		r, err := p.RestoreQueryResult(context.Background(), req)
		require.NoError(t, err)
		return r.Icon
	}
	require.Equal(t, browserBookmarkIcon, restore())
	req.Icon = common.NewWoxImageBase64("embedded")
	require.Equal(t, req.Icon, restore())
	cache := path.Join(util.GetLocation().GetImageCacheDirectory(), fmt.Sprintf("website_icon_%x.png", md5.Sum([]byte(host))))
	require.NoError(t, os.WriteFile(cache, []byte("local"), 0600))
	require.Equal(t, common.NewWoxImageAbsolutePath(cache), restore())
}
