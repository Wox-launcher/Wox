package system

import (
	"context"
	"fmt"
	"strings"
	"wox/common/icons"
	"wox/common/widget"
	"wox/i18n"
	"wox/plugin"
	"wox/util"
	"wox/util/clipboard"
)

const favoritesWidget = "favorites"

// GetWidgetSnapshots builds a compact list from the same ranked favorites as cb fav.
func (c *ClipboardPlugin) GetWidgetSnapshots(ctx context.Context, option widget.GetWidgetSnapshotsOption) (widget.GetWidgetSnapshotsResult, error) {
	favorites, err := c.getFavoriteItems(ctx)
	if err != nil {
		return widget.GetWidgetSnapshotsResult{}, err
	}
	sortFavoritesByRank(favorites)
	s := widget.Snapshot{Items: []widget.Item{}}
	for _, favorite := range favorites {
		title := c.favoriteWidgetTitle(ctx, favorite)
		if favorite.ID == "" || title == "" {
			continue
		}
		action := "copy/" + favorite.ID
		s.Items = append(s.Items, widget.Item{Id: favorite.ID, Title: title, ActionId: action})
		s.Actions = append(s.Actions, widget.Action{
			Id:            action,
			PanelIconName: icons.ActionCopy,
			Title:         fmt.Sprintf(c.api.GetTranslation(ctx, "plugin_clipboard_widget_copy"), title),
			ToolbarTitle:  "i18n:plugin_clipboard_copy",
			SearchAliases: []string{fmt.Sprintf(i18n.GetI18nManager().TranslateWoxEnUs(ctx, "plugin_clipboard_widget_copy"), title)},
		})
		if len(s.Items) == widget.MaxPageItems {
			break
		}
	}
	if len(s.Items) == 0 {
		s.Title = c.api.GetTranslation(ctx, "plugin_clipboard_widget_no_favorites")
	}
	result := widget.GetWidgetSnapshotsResult{}
	for _, request := range option.Instances {
		if request.WidgetId == favoritesWidget {
			s.InstanceId = request.InstanceId
			result.Snapshots = append(result.Snapshots, s)
		}
	}
	return result, nil
}

// favoriteWidgetTitle keeps aliases and limits the preview stored in the homepage cache.
func (c *ClipboardPlugin) favoriteWidgetTitle(ctx context.Context, favorite FavoriteClipboardItem) string {
	title := ""
	if favorite.Alias != nil {
		title = strings.TrimSpace(*favorite.Alias)
	}
	if title == "" {
		switch favorite.Type {
		case string(clipboard.ClipboardTypeText):
			title = strings.TrimSpace(favorite.Content)
			if title == "" {
				title = c.api.GetTranslation(ctx, "plugin_clipboard_refinement_type_text")
			}
		case string(clipboard.ClipboardTypeFile):
			title = c.buildClipboardFileRecordContent(clipboardFavoriteFilePaths(favorite))
		case string(clipboard.ClipboardTypeImage):
			title = c.api.GetTranslation(ctx, "plugin_clipboard_refinement_type_image")
			if favorite.Width != nil && favorite.Height != nil {
				title += fmt.Sprintf(" · %d × %d", *favorite.Width, *favorite.Height)
			}
		}
	}
	if i := strings.IndexAny(title, "\r\n"); i >= 0 {
		title = title[:i]
	}
	return util.EllipsisMiddle(title, 80)
}

// RunWidgetAction re-reads the favorite so a removed entry can't be copied from a stale snapshot.
func (c *ClipboardPlugin) RunWidgetAction(ctx context.Context, option widget.RunWidgetActionOption) (widget.RunWidgetActionResult, error) {
	id, ok := strings.CutPrefix(option.ActionId, "copy/")
	if !ok || id == "" || option.WidgetId != favoritesWidget {
		return widget.RunWidgetActionResult{}, nil
	}
	favorites, err := c.getFavoriteItems(ctx)
	if err != nil {
		return widget.RunWidgetActionResult{}, err
	}
	for _, item := range favorites {
		if item.ID == id {
			record := c.convertFavoriteToRecord(ctx, item)
			if err := c.writeRecordToClipboard(ctx, record); err != nil {
				return widget.RunWidgetActionResult{}, err
			}
			c.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: "i18n:toolbar_copied"})
			c.recordUsed(ctx, record)
			return widget.RunWidgetActionResult{Success: true}, nil
		}
	}
	return widget.RunWidgetActionResult{}, nil
}
