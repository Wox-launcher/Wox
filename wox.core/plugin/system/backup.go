package system

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"wox/common"
	"wox/common/icons"
	"wox/i18n"
	"wox/plugin"
	"wox/setting"
	"wox/ui"
	"wox/util"
	"wox/util/shell"
)

var backupIcon = icons.Get(icons.PluginBackup)

func init() {
	plugin.AllSystemPlugin = append(plugin.AllSystemPlugin, &BackupPlugin{})
}

type BackupPlugin struct {
	api plugin.API
}

func (c *BackupPlugin) GetMetadata() plugin.Metadata {
	return plugin.Metadata{
		Id:            common.BackupPluginID,
		Name:          "i18n:plugin_backup_plugin_name",
		Author:        "Wox Launcher",
		Website:       plugin.SystemPluginGuideBaseURL + "/guide/plugins/system/backup.html",
		Version:       "1.0.0",
		MinWoxVersion: "2.0.0",
		Runtime:       "Go",
		Description:   "i18n:plugin_backup_plugin_description",
		Icon:          backupIcon.String(),
		Entry:         "",
		TriggerKeywords: []string{
			"restore",
			"backup",
		},
		Commands: []plugin.MetadataCommand{},
		SupportedOS: []string{
			"Windows",
			"Macos",
			"Linux",
		},
	}
}

func (c *BackupPlugin) Init(ctx context.Context, initParams plugin.InitParams) {
	c.api = initParams.API
}

func (c *BackupPlugin) Query(ctx context.Context, query plugin.Query) plugin.QueryResponse {
	if query.TriggerKeyword == "restore" {
		return c.restore(ctx, query)
	}
	return plugin.NewQueryResponse(c.backup(ctx, query))
}

func (c *BackupPlugin) backup(ctx context.Context, query plugin.Query) []plugin.QueryResult {
	return []plugin.QueryResult{
		{
			Title:       "i18n:plugin_backup_now",
			SubTitle:    "i18n:plugin_backup_subtitle",
			IdentityKey: "backup:now",
			Icon:        backupIcon,
			Actions: []plugin.QueryResultAction{
				{
					Name:                   "i18n:plugin_backup_action",
					Icon:                   icons.Get(icons.ActionInstall),
					PreventHideAfterAction: true,
					Action: func(ctx context.Context, actionContext plugin.ActionContext) {
						backupErr := setting.GetSettingManager().Backup(ctx, setting.BackupTypeManual)
						if backupErr != nil {
							c.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: backupErr.Error()})
						} else {
							c.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: i18n.GetI18nManager().TranslateWox(ctx, "plugin_backup_success")})
						}
					},
				},
			},
		},
	}
}

func (c *BackupPlugin) restore(ctx context.Context, query plugin.Query) plugin.QueryResponse {
	backups, err := setting.GetSettingManager().FindAllBackups(ctx)
	if err != nil {
		return plugin.QueryResponse{EmptyState: &plugin.QueryEmptyState{
			Title: "i18n:plugin_backup_error", SubTitle: err.Error(),
		}}
	}
	if len(backups) == 0 && strings.TrimSpace(query.Search) == "" {
		return plugin.QueryResponse{EmptyState: &plugin.QueryEmptyState{
			Title:    "i18n:plugin_backup_no_backups",
			SubTitle: "i18n:plugin_backup_create_hint",
		}}
	}

	slices.SortFunc(backups, func(i, j setting.Backup) int {
		return int(j.Timestamp - i.Timestamp)
	})

	var results []plugin.QueryResult
	for index, backup := range backups {
		results = append(results, plugin.QueryResult{
			Title:       fmt.Sprintf("#%d", index+1),
			SubTitle:    fmt.Sprintf("%s - %s", backup.Type, util.FormatTimestamp(backup.Timestamp)),
			IdentityKey: backup.Id,
			Icon:        backupIcon,
			Actions: []plugin.QueryResultAction{
				{
					Name:                   "i18n:plugin_backup_restore",
					Icon:                   icons.Get(icons.ActionUpdate),
					PreventHideAfterAction: true,
					Action: func(ctx context.Context, actionContext plugin.ActionContext) {
						if !c.api.Confirm(ctx, plugin.ConfirmOption{
							Title:        "i18n:plugin_backup_confirm_restore",
							Message:      util.FormatTimestamp(backup.Timestamp) + "\n" + c.api.GetTranslation(ctx, "i18n:plugin_backup_restore_warning"),
							ConfirmLabel: "i18n:plugin_backup_restore",
							Destructive:  true,
						}).Confirmed {
							return
						}
						restoreErr := ui.RequestUserDataRestore(ctx, backup.Id)
						if restoreErr != nil {
							c.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: restoreErr.Error()})
						}
					},
				},
				{
					Name: "i18n:plugin_backup_open_backup_folder",
					Icon: icons.Get(icons.ActionOpenContainingFolder),
					Action: func(ctx context.Context, actionContext plugin.ActionContext) {
						openErr := shell.Open(backup.Path)
						if openErr != nil {
							c.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: openErr.Error()})
						}
					},
				},
			},
		})
	}

	return plugin.NewQueryResponse(results)
}
