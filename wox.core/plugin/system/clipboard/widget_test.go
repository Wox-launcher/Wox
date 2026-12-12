package system

import (
	"context"
	"encoding/json"
	"testing"
	"wox/common/widget"

	"github.com/stretchr/testify/require"
)

func TestFavoritesWidgetUsesCurrentFavoritesAndRank(t *testing.T) {
	ctx := context.Background()
	alias := "Release link"
	list, err := json.Marshal([]FavoriteClipboardItem{
		{ID: "file", Type: "file", FilePaths: []string{"/docs/design.md", "/docs/spec.md"}, Timestamp: 2},
		{ID: "text", Type: "text", Alias: &alias, Content: "https://example.test/private"},
		{ID: "note", Type: "text", Content: "First line\nSecond line", Timestamp: 1},
	})
	require.NoError(t, err)
	api := &clipboardFavoritesTestAPI{settings: map[string]string{favoritesSettingKey: string(list), favoriteRankStatsSettingKey: `{"text":{"useCount":8}}`}}
	c := &ClipboardPlugin{api: api}
	md := c.GetMetadata()
	require.NoError(t, md.ValidateWidgets())
	request := widget.Request{InstanceId: "clips", WidgetId: favoritesWidget}
	opt := widget.GetWidgetSnapshotsOption{Instances: []widget.Request{request}}
	result, err := c.GetWidgetSnapshots(ctx, opt)
	require.NoError(t, err)
	s := result.Snapshots[0]
	require.NoError(t, s.Validate(widget.List))
	var titles []string
	for _, item := range s.Items {
		titles = append(titles, item.Title)
	}
	require.Equal(t, []string{alias, "design.md (+1)", "First line"}, titles)
	for _, action := range s.Actions {
		require.Equal(t, "i18n:plugin_clipboard_copy", action.ToolbarTitle)
	}
	require.Equal(t, []string{"Copy " + alias}, s.Actions[0].SearchAliases)
	encoded, err := json.Marshal(s)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "example.test")
	require.NotContains(t, string(encoded), "Second line")
	delete(api.settings, favoritesSettingKey)
	action, err := c.RunWidgetAction(ctx, widget.RunWidgetActionOption{Request: request, ActionId: s.Items[0].ActionId})
	require.NoError(t, err)
	require.False(t, action.Success)
	require.Empty(t, api.notification)
	result, err = c.GetWidgetSnapshots(ctx, opt)
	require.NoError(t, err)
	require.NoError(t, result.Snapshots[0].Validate(widget.List))
	require.Empty(t, result.Snapshots[0].Items)
	require.NotEmpty(t, result.Snapshots[0].Title)
}
