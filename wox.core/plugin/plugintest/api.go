package plugintest

import (
	"context"
	"wox/common"
	"wox/plugin"
	"wox/setting/definition"
)

// StubAPI supplies default plugin API behavior for tests.
type StubAPI struct{}

var _ plugin.API = StubAPI{}

func (StubAPI) RegisterSettingPage(context.Context, plugin.RegisterSettingPageOption) plugin.RegisterSettingPageResult {
	return plugin.RegisterSettingPageResult{}
}
func (StubAPI) UnregisterSettingPage(context.Context, plugin.UnregisterSettingPageOption) plugin.UnregisterSettingPageResult {
	return plugin.UnregisterSettingPageResult{}
}
func (StubAPI) UpdateSettingPage(context.Context, plugin.UpdateSettingPageOption) plugin.UpdateSettingPageResult {
	return plugin.UpdateSettingPageResult{}
}

// QueryAPI

func (StubAPI) ShowApp(ctx context.Context) {}

func (StubAPI) HideApp(ctx context.Context) {}

func (StubAPI) IsVisible(ctx context.Context) bool {
	return false
}

func (StubAPI) ChangeQuery(ctx context.Context, query common.PlainQuery) {}

func (StubAPI) RefreshQuery(ctx context.Context, params plugin.RefreshQueryParam) {}

func (StubAPI) OnEnterPluginQuery(ctx context.Context, callback func(context.Context)) {}

func (StubAPI) OnLeavePluginQuery(ctx context.Context, callback func(context.Context)) {}

func (StubAPI) GetTriggerKeywords(context.Context, plugin.GetTriggerKeywordsOption) plugin.GetTriggerKeywordsResult {
	return plugin.GetTriggerKeywordsResult{TriggerKeywords: []string{}}
}

func (StubAPI) RegisterTriggerKeyword(context.Context, plugin.RegisterTriggerKeywordOption) plugin.RegisterTriggerKeywordResult {
	return plugin.RegisterTriggerKeywordResult{Success: true}
}

func (StubAPI) UnregisterTriggerKeyword(context.Context, plugin.UnregisterTriggerKeywordOption) plugin.UnregisterTriggerKeywordResult {
	return plugin.UnregisterTriggerKeywordResult{Success: true}
}

func (StubAPI) RegisterQueryCommands(ctx context.Context, commands []plugin.MetadataCommand) {}

func (StubAPI) MatchStrings(ctx context.Context, option plugin.MatchStringsOption) plugin.MatchStringsResult {
	return plugin.MatchStringsResult{}
}

// ResultAPI

func (StubAPI) PushResults(ctx context.Context, query plugin.Query, results []plugin.QueryResult) bool {
	return false
}

func (StubAPI) GetUpdatableResult(ctx context.Context, resultId string) *plugin.UpdatableResult {
	return nil
}

func (StubAPI) UpdateResult(ctx context.Context, result plugin.UpdatableResult) bool {
	return false
}

func (StubAPI) RemoveResult(ctx context.Context, option plugin.RemoveResultOption) plugin.RemoveResultResult {
	return plugin.RemoveResultResult{}
}

func (StubAPI) UpdatePluginPreview(context.Context, plugin.UpdatePluginPreviewOption) plugin.UpdatePluginPreviewResult {
	return plugin.UpdatePluginPreviewResult{}
}

func (StubAPI) UpdatePluginPreviewData(context.Context, plugin.UpdatePluginPreviewDataOption) plugin.UpdatePluginPreviewDataResult {
	return plugin.UpdatePluginPreviewDataResult{}
}

func (StubAPI) OnDragOut(ctx context.Context, option plugin.DragOutListenOption) plugin.DragOutListenResult {
	return plugin.DragOutListenResult{}
}

func (StubAPI) OnMRURestore(ctx context.Context, callback func(context.Context, plugin.MRUData) (*plugin.QueryResult, error)) {
}

func (StubAPI) RegisterResultAction(context.Context, plugin.RegisterResultActionOption) plugin.RegisterResultActionResult {
	return plugin.RegisterResultActionResult{}
}

func (StubAPI) UnregisterResultAction(context.Context, plugin.UnregisterResultActionOption) plugin.UnregisterResultActionResult {
	return plugin.UnregisterResultActionResult{}
}

// PresentationAPI

func (StubAPI) CreateWindow(ctx context.Context, option plugin.CreateWindowOption) plugin.CreateWindowResult {
	return plugin.CreateWindowResult{}
}

func (StubAPI) Confirm(context.Context, plugin.ConfirmOption) plugin.ConfirmResult {
	return plugin.ConfirmResult{}
}

func (StubAPI) ShowToastMsg(ctx context.Context, option plugin.ShowToastMsgOption) plugin.ShowToastMsgResult {
	return plugin.ShowToastMsgResult{Success: true}
}

func (StubAPI) MarkAttentionRead(context.Context, plugin.MarkAttentionReadOption) plugin.MarkAttentionReadResult {
	return plugin.MarkAttentionReadResult{}
}

func (StubAPI) PushAttention(ctx context.Context, request plugin.PushAttentionRequest) {}

func (StubAPI) ShowToolbarMsg(ctx context.Context, msg plugin.ToolbarMsg) {}

func (StubAPI) ClearToolbarMsg(ctx context.Context, toolbarMsgId string) {}

func (StubAPI) RefreshGlance(ctx context.Context, ids []string) {}

func (StubAPI) GetThemeColors(ctx context.Context, option plugin.GetThemeColorsOption) plugin.GetThemeColorsResult {
	return plugin.GetThemeColorsResult{}
}

// SettingAPI

func (StubAPI) GetSetting(ctx context.Context, key string) string {
	return ""
}

func (StubAPI) SetSetting(ctx context.Context, option plugin.SetSettingOption) plugin.SetSettingResult {
	return plugin.SetSettingResult{Success: true}
}

func (StubAPI) SaveSetting(ctx context.Context, key string, value string, isPlatformSpecific bool) {}

func (StubAPI) ListSettings(ctx context.Context, option plugin.ListSettingsOption) plugin.ListSettingsResult {
	return plugin.ListSettingsResult{Success: true}
}

func (StubAPI) SetSettings(ctx context.Context, option plugin.SetSettingsOption) plugin.SetSettingsResult {
	return plugin.SetSettingsResult{Success: true}
}

func (StubAPI) OnSettingChanged(ctx context.Context, callback func(context.Context, string, string)) {
}

func (StubAPI) OnGetDynamicSetting(
	context.Context,
	func(context.Context, string) definition.PluginSettingDefinitionItem,
) {
}

// RuntimeAPI

func (StubAPI) Log(ctx context.Context, level plugin.LogLevel, msg string) {}

func (StubAPI) GetTranslation(ctx context.Context, key string) string {
	return ""
}

func (StubAPI) GetPluginInfo(context.Context, plugin.GetPluginInfoOption) plugin.GetPluginInfoResult {
	return plugin.GetPluginInfoResult{TriggerKeywords: []string{}}
}

func (StubAPI) AcquireKeepAlive(context.Context, plugin.AcquireKeepAliveOption) plugin.AcquireKeepAliveResult {
	return plugin.AcquireKeepAliveResult{}
}

func (StubAPI) ReleaseKeepAlive(context.Context, plugin.ReleaseKeepAliveOption) plugin.ReleaseKeepAliveResult {
	return plugin.ReleaseKeepAliveResult{}
}

func (StubAPI) OnHotkey(ctx context.Context, option plugin.OnHotkeyOption) plugin.OnHotkeyResult {
	return plugin.OnHotkeyResult{Success: true}
}

func (StubAPI) OnDeepLink(ctx context.Context, callback func(context.Context, map[string]string)) {}

func (StubAPI) OnUnload(ctx context.Context, callback func(context.Context)) {}

// StorageAPI

func (StubAPI) GetDataFolder(ctx context.Context, option plugin.GetDataFolderOption) plugin.GetDataFolderResult {
	return plugin.GetDataFolderResult{Success: true}
}

func (StubAPI) ReadDataFile(ctx context.Context, option plugin.ReadDataFileOption) plugin.ReadDataFileResult {
	return plugin.ReadDataFileResult{}
}

func (StubAPI) WriteDataFile(ctx context.Context, option plugin.WriteDataFileOption) plugin.WriteDataFileResult {
	return plugin.WriteDataFileResult{}
}

func (StubAPI) DeleteDataFile(ctx context.Context, option plugin.DeleteDataFileOption) plugin.DeleteDataFileResult {
	return plugin.DeleteDataFileResult{}
}

func (StubAPI) ListDataFiles(ctx context.Context, option plugin.ListDataFilesOption) plugin.ListDataFilesResult {
	return plugin.ListDataFilesResult{}
}

func (StubAPI) CopyFileToData(ctx context.Context, option plugin.CopyFileToDataOption) plugin.CopyFileToDataResult {
	return plugin.CopyFileToDataResult{}
}

func (StubAPI) EnsureDataFile(ctx context.Context, option plugin.EnsureDataFileOption) plugin.EnsureDataFileResult {
	return plugin.EnsureDataFileResult{}
}

func (StubAPI) SyncDataFile(ctx context.Context, option plugin.SyncDataFileOption) plugin.SyncDataFileResult {
	return plugin.SyncDataFileResult{}
}

func (StubAPI) OpenDataFile(ctx context.Context, option plugin.OpenDataFileOption) plugin.OpenDataFileResult {
	return plugin.OpenDataFileResult{}
}

func (StubAPI) GetCacheFolder(ctx context.Context) string {
	return ""
}

func (StubAPI) ReadCache(ctx context.Context, option plugin.ReadCacheOption) plugin.ReadCacheResult {
	return plugin.ReadCacheResult{Success: true}
}

func (StubAPI) WriteCache(ctx context.Context, option plugin.WriteCacheOption) plugin.WriteCacheResult {
	return plugin.WriteCacheResult{Success: true}
}

func (StubAPI) DeleteCache(ctx context.Context, option plugin.DeleteCacheOption) plugin.DeleteCacheResult {
	return plugin.DeleteCacheResult{Success: true}
}

func (StubAPI) DBExec(context.Context, plugin.DBExecOption) plugin.DBExecResult {
	return plugin.DBExecResult{}
}

func (StubAPI) DBQuery(context.Context, plugin.DBQueryOption) plugin.DBQueryResult {
	return plugin.DBQueryResult{}
}

func (StubAPI) DBDelete(context.Context, plugin.DBDeleteOption) plugin.DBDeleteResult {
	return plugin.DBDeleteResult{}
}

func (StubAPI) DBRename(context.Context, plugin.DBRenameOption) plugin.DBRenameResult {
	return plugin.DBRenameResult{}
}

// FilesystemAPI

func (StubAPI) ListDir(context.Context, plugin.ListDirOption) plugin.ListDirResult {
	return plugin.ListDirResult{}
}

func (StubAPI) StatPath(context.Context, plugin.StatPathOption) plugin.StatPathResult {
	return plugin.StatPathResult{}
}

func (StubAPI) ReadFile(context.Context, plugin.ReadFileOption) plugin.ReadFileResult {
	return plugin.ReadFileResult{}
}

func (StubAPI) OpenFolder(context.Context, plugin.OpenFolderOption) plugin.OpenFolderResult {
	return plugin.OpenFolderResult{}
}

func (StubAPI) RequestFilesystemPermission(ctx context.Context, option plugin.FilesystemPermissionRequestOption) plugin.FilesystemPermissionRequestResult {
	return plugin.FilesystemPermissionRequestResult{}
}

func (StubAPI) ListFilesystemPermissions(ctx context.Context, option plugin.ListFilesystemPermissionsOption) plugin.ListFilesystemPermissionsResult {
	return plugin.ListFilesystemPermissionsResult{}
}

func (StubAPI) RevokeFilesystemPermission(ctx context.Context, option plugin.RevokeFilesystemPermissionOption) plugin.RevokeFilesystemPermissionResult {
	return plugin.RevokeFilesystemPermissionResult{}
}

func (StubAPI) WriteFile(ctx context.Context, option plugin.WriteFileOption) plugin.WriteFileResult {
	return plugin.WriteFileResult{}
}

func (StubAPI) CreateDir(ctx context.Context, option plugin.CreateDirOption) plugin.CreateDirResult {
	return plugin.CreateDirResult{}
}

func (StubAPI) MovePath(ctx context.Context, option plugin.MovePathOption) plugin.MovePathResult {
	return plugin.MovePathResult{}
}

func (StubAPI) DeletePath(ctx context.Context, option plugin.DeletePathOption) plugin.DeletePathResult {
	return plugin.DeletePathResult{}
}

// NetworkAPI

func (StubAPI) HttpFetch(ctx context.Context, option plugin.HttpFetchOption) plugin.HttpFetchResult {
	return plugin.HttpFetchResult{}
}

func (StubAPI) HttpFetchBatch(ctx context.Context, option plugin.HttpFetchBatchOption) plugin.HttpFetchBatchResult {
	return plugin.HttpFetchBatchResult{}
}

func (StubAPI) StartHttpRequest(context.Context, plugin.StartHttpRequestOption) plugin.StartHttpRequestResult {
	return plugin.StartHttpRequestResult{}
}

func (StubAPI) CancelHttpRequest(context.Context, plugin.CancelHttpRequestOption) plugin.CancelHttpRequestResult {
	return plugin.CancelHttpRequestResult{}
}

func (StubAPI) GetHttpRequestStatus(context.Context, plugin.GetHttpRequestStatusOption) plugin.GetHttpRequestStatusResult {
	return plugin.GetHttpRequestStatusResult{}
}

func (StubAPI) RequestNetworkPermission(ctx context.Context, option plugin.NetworkPermissionRequestOption) plugin.NetworkPermissionRequestResult {
	return plugin.NetworkPermissionRequestResult{}
}

func (StubAPI) ListNetworkPermissions(ctx context.Context, option plugin.ListNetworkPermissionsOption) plugin.ListNetworkPermissionsResult {
	return plugin.ListNetworkPermissionsResult{}
}

func (StubAPI) RevokeNetworkPermission(ctx context.Context, option plugin.RevokeNetworkPermissionOption) plugin.RevokeNetworkPermissionResult {
	return plugin.RevokeNetworkPermissionResult{}
}

func (StubAPI) StartDownload(context.Context, plugin.StartDownloadOption) plugin.StartDownloadResult {
	return plugin.StartDownloadResult{}
}

func (StubAPI) GetDownloadStatus(context.Context, plugin.GetDownloadStatusOption) plugin.GetDownloadStatusResult {
	return plugin.GetDownloadStatusResult{}
}

func (StubAPI) CancelDownload(context.Context, plugin.CancelDownloadOption) plugin.CancelDownloadResult {
	return plugin.CancelDownloadResult{}
}

func (StubAPI) DeleteDownloadCache(context.Context, plugin.DeleteDownloadCacheOption) plugin.DeleteDownloadCacheResult {
	return plugin.DeleteDownloadCacheResult{}
}

func (StubAPI) OpenArchive(context.Context, plugin.OpenArchiveOption) plugin.OpenArchiveResult {
	return plugin.OpenArchiveResult{}
}

func (StubAPI) ReadNextArchiveEntry(context.Context, plugin.ReadNextArchiveEntryOption) plugin.ReadNextArchiveEntryResult {
	return plugin.ReadNextArchiveEntryResult{}
}

func (StubAPI) CloseArchive(context.Context, plugin.CloseArchiveOption) plugin.CloseArchiveResult {
	return plugin.CloseArchiveResult{}
}

// SystemAPI

func (StubAPI) Copy(ctx context.Context, params plugin.CopyParams) {}

func (StubAPI) GetClipboardRevision(context.Context, plugin.GetClipboardRevisionOption) plugin.GetClipboardRevisionResult {
	return plugin.GetClipboardRevisionResult{}
}

func (StubAPI) CopyIfUnchanged(context.Context, plugin.CopyIfUnchangedOption) plugin.CopyIfUnchangedResult {
	return plugin.CopyIfUnchangedResult{}
}

func (StubAPI) Paste(context.Context, plugin.PasteOption) plugin.PasteResult {
	return plugin.PasteResult{}
}

func (StubAPI) Screenshot(ctx context.Context, option plugin.ScreenshotOption) plugin.ScreenshotResult {
	return plugin.ScreenshotResult{}
}

func (StubAPI) OpenURL(ctx context.Context, option plugin.OpenURLOption) plugin.OpenURLResult {
	return plugin.OpenURLResult{}
}

func (StubAPI) GetOSPermissionStatus(ctx context.Context, option plugin.OSPermissionOption) plugin.OSPermissionResult {
	return plugin.OSPermissionResult{}
}

func (StubAPI) RequestOSPermission(ctx context.Context, option plugin.OSPermissionOption) plugin.OSPermissionResult {
	return plugin.OSPermissionResult{}
}

func (StubAPI) ListQueryHotkeys(context.Context, plugin.ListQueryHotkeysOption) plugin.ListQueryHotkeysResult {
	return plugin.ListQueryHotkeysResult{Success: true}
}

func (StubAPI) PromptQueryHotkey(context.Context, plugin.PromptQueryHotkeyOption) plugin.PromptQueryHotkeyResult {
	return plugin.PromptQueryHotkeyResult{}
}

// AlarmAPI

func (StubAPI) CreateAlarm(context.Context, plugin.CreateAlarmOption) plugin.CreateAlarmResult {
	return plugin.CreateAlarmResult{}
}

func (StubAPI) ClearAlarm(context.Context, plugin.ClearAlarmOption) plugin.ClearAlarmResult {
	return plugin.ClearAlarmResult{}
}

func (StubAPI) ClearAllAlarms(context.Context, plugin.ClearAllAlarmsOption) plugin.ClearAllAlarmsResult {
	return plugin.ClearAllAlarmsResult{}
}

func (StubAPI) GetAlarm(context.Context, plugin.GetAlarmOption) plugin.GetAlarmResult {
	return plugin.GetAlarmResult{}
}

func (StubAPI) ListAlarms(context.Context, plugin.ListAlarmsOption) plugin.ListAlarmsResult {
	return plugin.ListAlarmsResult{}
}

// AudioAPI

func (StubAPI) PlayAudio(context.Context, plugin.PlayAudioOption) plugin.PlayAudioResult {
	return plugin.PlayAudioResult{}
}

func (StubAPI) ControlAudio(context.Context, plugin.ControlAudioOption) plugin.ControlAudioResult {
	return plugin.ControlAudioResult{}
}

func (StubAPI) GetAudioState(context.Context, plugin.GetAudioStateOption) plugin.GetAudioStateResult {
	return plugin.GetAudioStateResult{}
}

func (StubAPI) SpeakText(context.Context, plugin.SpeakTextOption) plugin.SpeakTextResult {
	return plugin.SpeakTextResult{}
}

func (StubAPI) StopSpeech(context.Context, plugin.StopSpeechOption) plugin.StopSpeechResult {
	return plugin.StopSpeechResult{}
}

func (StubAPI) ListSpeechVoices(context.Context, plugin.ListSpeechVoicesOption) plugin.ListSpeechVoicesResult {
	return plugin.ListSpeechVoicesResult{}
}

// PluginToolAPI

func (StubAPI) RegisterPluginTool(context.Context, plugin.RegisterPluginToolOption) plugin.RegisterPluginToolResult {
	return plugin.RegisterPluginToolResult{}
}

func (StubAPI) UnregisterPluginTool(context.Context, plugin.UnregisterPluginToolOption) plugin.UnregisterPluginToolResult {
	return plugin.UnregisterPluginToolResult{}
}

func (StubAPI) ListPluginTools(context.Context, plugin.ListPluginToolsOption) plugin.ListPluginToolsResult {
	return plugin.ListPluginToolsResult{}
}

func (StubAPI) InvokePluginTool(context.Context, plugin.InvokePluginToolOption) plugin.InvokePluginToolResult {
	return plugin.InvokePluginToolResult{}
}

// AIAPI

func (StubAPI) AIChatStream(ctx context.Context, model common.Model, conversations []common.Conversation, options common.ChatOptions, callback common.ChatStreamFunc) error {
	return nil
}
