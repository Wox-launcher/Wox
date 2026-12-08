package plugin

import (
	"context"
	"encoding/json"
	"maps"
	"wox/common"
	"wox/database"
	"wox/i18n"
	"wox/network"
	"wox/setting"
	"wox/util"
	"wox/util/diagnostic"
)

// RestoreQueryResultRequest carries persisted result state needed to reconstruct a QueryResult.
type RestoreQueryResultRequest struct {
	// RestoredResultID binds host callbacks to an existing launcher row during deferred restoration.
	RestoredResultID string `json:"-"`
	IdentityKey      string
	Data             map[string]string
	Title            string
	SubTitle         string
	Icon             common.WoxImage
	Env              QueryEnv
}

// MRUData is kept for legacy third-party OnMRURestore callback compatibility.
type MRUData struct {
	// RestoredResultID binds callbacks to an existing launcher row on a deferred restore.
	RestoredResultID string `json:"-"`
	PluginID         string
	Title            string
	SubTitle         string
	Icon             common.WoxImage
	ContextData      map[string]string
	Env              QueryEnv
	LastUsed         int64
	UseCount         int
}

type snapshotExpiredReason string

const (
	snapshotExpiredReasonFailed     snapshotExpiredReason = "failed"
	snapshotExpiredReasonManualStop snapshotExpiredReason = "stopped"
	snapshotExpiredReasonSuspended  snapshotExpiredReason = "suspended"
	snapshotExpiredReasonOffline    snapshotExpiredReason = "offline"
	snapshotExpiredReasonTimeout    snapshotExpiredReason = "timeout"
)

// snapshotExpiredTitleTag marks a dynamic or timed-out snapshot row as unrefreshed and formats its age on hover.
func snapshotExpiredTitleTag(ctx context.Context, item setting.HomepageItem, reason snapshotExpiredReason) QueryResultTitleTag {
	if reason == "" {
		reason = snapshotExpiredReasonFailed
	}
	translations := i18n.GetI18nManager()
	tooltipKey := "i18n:snapshot_expired_" + string(reason) + "_tooltip"
	ageKey := "i18n:snapshot_expired_" + string(reason) + "_at_tooltip"
	return QueryResultTitleTag{
		Text:             translations.TranslateWox(ctx, "i18n:snapshot_expired_tag"),
		Kind:             QueryResultTitleTagKindSnapshot,
		Tooltip:          translations.TranslateWox(ctx, tooltipKey),
		TooltipAgeFormat: translations.TranslateWox(ctx, ageKey),
		TooltipSavedAt:   item.SnapshotSavedAt,
	}
}

func (m *Manager) snapshotExpiredReasonFor(pluginInstance *Instance, hash string) snapshotExpiredReason {
	if pluginInstance != nil && pluginInstance.process != nil {
		if pluginInstance.process.suspended.Load() {
			return snapshotExpiredReasonSuspended
		}
		if pluginInstance.process.manualStop.Load() {
			return snapshotExpiredReasonManualStop
		}
	}
	if network.IsOffline() {
		return snapshotExpiredReasonOffline
	}
	if hash != "" {
		if state, ok := m.ensureSnapshotRefreshStates().Load(hash); ok && (state.consecutiveFailures > 0 || state.lastError != "") {
			return snapshotExpiredReasonFailed
		}
	}
	return snapshotExpiredReasonFailed
}

// encodeSnapshotTails saves display fields. Core generates its decorations and row-local IDs again on restore.
func encodeSnapshotTails(ctx context.Context, tails []QueryResultTail) string {
	var displayTails []QueryResultTail
	for _, tail := range tails {
		if tail.IsSystemTail || tail.Image.ImageType == common.WoxImageTypeLazyLoad {
			continue
		}
		tail.Id = ""
		tail.ContextData = nil
		displayTails = append(displayTails, tail)
	}
	if len(displayTails) == 0 {
		return ""
	}
	data, err := json.Marshal(displayTails)
	if err != nil {
		util.GetLogger().Warn(ctx, "encode snapshot tails: "+diagnostic.ErrorKind(err))
		return ""
	}
	return string(data)
}

// encodeSnapshotActions serializes plugin-owned action metadata (omitting system/injected actions and runtime callbacks)
// so saved results can render full action panels, toolbars, and hotkeys offline without waking the plugin.
func encodeSnapshotActions(ctx context.Context, actions []QueryResultAction) string {
	var snapshotActions []QueryResultAction
	for _, action := range actions {
		if action.IsSystemAction || action.IsInjectedAction || action.restoreDefault {
			continue
		}
		action.Action = nil
		action.OnSubmit = nil
		action.callbackOwner = nil
		action.HostCallbackId = ""
		action.ContextData = nil
		snapshotActions = append(snapshotActions, action)
	}
	if len(snapshotActions) == 0 {
		return ""
	}
	data, err := json.Marshal(snapshotActions)
	if err != nil {
		util.GetLogger().Warn(ctx, "encode snapshot actions: "+diagnostic.ErrorKind(err))
		return ""
	}
	return string(data)
}

// decodeSnapshotActions restores cached action metadata as deferred actions that wake/restore the plugin when executed.
func decodeSnapshotActions(ctx context.Context, raw string) []QueryResultAction {
	if raw == "" {
		return nil
	}
	var actions []QueryResultAction
	if err := json.Unmarshal([]byte(raw), &actions); err != nil {
		util.GetLogger().Warn(ctx, "decode snapshot actions: "+diagnostic.ErrorKind(err))
		return nil
	}
	decoded := make([]QueryResultAction, 0, len(actions))
	for _, action := range actions {
		if action.IsSystemAction || action.IsInjectedAction || action.restoreDefault {
			continue
		}
		if action.Type == "" {
			action.Type = QueryResultActionTypeExecute
		}
		action.Action = nil
		action.OnSubmit = nil
		action.callbackOwner = nil
		action.HostCallbackId = ""
		action.deferredRestore = true
		decoded = append(decoded, action)
	}
	return decoded
}

// saveHomepageSnapshot refreshes the saved presentation and restore metadata without changing usage history.
func saveHomepageSnapshot(ctx context.Context, item setting.HomepageItem, result QueryResult) {
	item.Title = result.Title
	item.SubTitle = result.SubTitle
	item.Icon = result.Icon
	item.TailsJSON = encodeSnapshotTails(ctx, result.Tails)
	item.ActionsJSON = encodeSnapshotActions(ctx, result.Actions)
	if result.IdentityKey != "" {
		item.IdentityKey = result.IdentityKey
	}
	if result.Restore != nil {
		item.IsDynamic = result.Restore.Dynamic
		if result.Restore.Data != nil {
			item.ContextData = maps.Clone(result.Restore.Data)
		}
	}
	if err := setting.GetSettingManager().UpdateHomepageSnapshot(ctx, item); err != nil {
		util.GetLogger().Warn(ctx, "update homepage snapshot: "+diagnostic.ErrorKind(err))
	}
}

// saveResultBindingSnapshot refreshes persisted ResultBinding snapshot fields locally without
// disturbing user-defined aliases/hotkeys or generating Cloud Sync oplogs.
func saveResultBindingSnapshot(ctx context.Context, hash string, result QueryResult) {
	if hash == "" || database.GetDB() == nil {
		return
	}
	woxSetting := setting.GetSettingManager().GetWoxSetting(ctx)
	if woxSetting == nil || woxSetting.ResultBindings == nil {
		return
	}
	bindings := setting.CloneResultBindings(woxSetting.ResultBindings.Get())
	index := -1
	for i := range bindings {
		if bindings[i].Hash == hash {
			index = i
			break
		}
	}
	if index < 0 {
		return
	}

	next := bindings[index]
	next.Title = result.Title
	next.SubTitle = result.SubTitle
	next.Icon = result.Icon
	next.TailsJSON = encodeSnapshotTails(ctx, result.Tails)
	next.ActionsJSON = encodeSnapshotActions(ctx, result.Actions)
	if result.IdentityKey != "" {
		next.IdentityKey = result.IdentityKey
	}
	if result.Restore != nil {
		next.IsDynamic = result.Restore.Dynamic
		if result.Restore.Data != nil {
			next.ContextData = maps.Clone(result.Restore.Data)
		}
	}
	if next.Title == bindings[index].Title &&
		next.SubTitle == bindings[index].SubTitle &&
		next.Icon == bindings[index].Icon &&
		next.IdentityKey == bindings[index].IdentityKey &&
		next.TailsJSON == bindings[index].TailsJSON &&
		next.ActionsJSON == bindings[index].ActionsJSON &&
		next.IsDynamic == bindings[index].IsDynamic &&
		maps.Equal(next.ContextData, bindings[index].ContextData) {
		return
	}
	bindings[index] = next
	if err := woxSetting.ResultBindings.SetLocal(bindings); err != nil {
		util.GetLogger().Warn(ctx, "update result binding snapshot: "+diagnostic.ErrorKind(err))
	}
}

func isLegacyDynamicMRUPlugin(pluginInstance *Instance) bool {
	if pluginInstance == nil {
		return false
	}
	params, err := pluginInstance.Metadata.GetFeatureParamsForMRU()
	return err == nil && params.Dynamic
}
