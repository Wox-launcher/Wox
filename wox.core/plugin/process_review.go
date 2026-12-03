package plugin

import (
	"context"
	"slices"
	"sort"
	"sync"
	"wox/common"
	"wox/common/icons"
	"wox/i18n"
	"wox/util"
)

// ProcessReviewKind separates the one-time upgrade prompt from ordinary permission requests.
type ProcessReviewKind string

const (
	ProcessReviewPermission ProcessReviewKind = "permission"
	ProcessReviewMigration  ProcessReviewKind = "migration"
)

// ProcessReviewItem is a Core-owned permission choice. Plugin code supplies only descriptive text.
type ProcessReviewItem struct {
	PluginID, Name, Reason string
	Icon                   common.WoxImage
	Permission             ProcessPermission
	Kind                   ProcessReviewKind
	Allowed                bool
}

type ProcessReviewPresenter func(context.Context, []ProcessReviewItem) ([]bool, error)

var processReview struct {
	sync.RWMutex
	present ProcessReviewPresenter
	serial  sync.Mutex
}

func SetProcessReviewPresenter(p ProcessReviewPresenter) {
	processReview.Lock()
	defer processReview.Unlock()
	processReview.present = p
}

// reviewPermissions runs outside plugin lifecycle/store locks while the user considers the request.
func (m *Manager) reviewPermissions(ctx context.Context, items []ProcessReviewItem) error {
	if len(items) == 0 {
		return nil
	}
	processReview.serial.Lock()
	defer processReview.serial.Unlock()
	processReview.RLock()
	present := processReview.present
	processReview.RUnlock()
	if present == nil {
		return nil
	}
	result, err := present(ctx, items)
	if err != nil || len(result) != len(items) {
		return err
	}
	for n, item := range items {
		if err := m.SetProcessPermission(ctx, item.PluginID, item.Permission, result[n]); err != nil {
			return err
		}
	}
	reloadSettingPlugins(ctx)
	return nil
}

// processReviewItem resolves the installed icon without starting a sleeping plugin.
func (i *Instance) processReviewItem(ctx context.Context, permission ProcessPermission, reason string, allowed bool) ProcessReviewItem {
	icon := common.ParseWoxImageOrDefault(i.Metadata.Icon, icons.Get(icons.SettingsPlugins))
	return ProcessReviewItem{PluginID: i.Metadata.Id, Name: i.GetName(ctx), Icon: i.ConvertIcon(ctx, icon), Permission: permission, Kind: ProcessReviewPermission, Reason: reason, Allowed: allowed}
}

// reviewPendingProcesses asks once after an upgrade which undeclared plugins should keep running.
// Every plugin starts unchecked so the default stays on-demand.
func (m *Manager) reviewPendingProcesses(ctx context.Context) {
	var items []ProcessReviewItem
	for _, i := range m.GetPluginInstances() {
		if p := i.process; p != nil && i.Metadata.Lifecycle == nil && p.policy.Get().ReviewPending {
			item := i.processReviewItem(ctx, PermissionBackground, "", false)
			item.Kind = ProcessReviewMigration
			items = append(items, item)
		}
	}
	sort.Slice(items, func(a, b int) bool {
		if items[a].Name != items[b].Name {
			return items[a].Name < items[b].Name
		}
		return items[a].PluginID < items[b].PluginID
	})
	if err := m.reviewPermissions(ctx, items); err != nil {
		util.GetLogger().Warn(ctx, err.Error())
	}
}

// ReviewWildcard requests the same local grant used by manifest global triggers.
func (m *Manager) ReviewWildcard(ctx context.Context, i *Instance) error {
	if i.process == nil || i.backgroundAllowed() {
		return nil
	}
	return m.reviewPermissions(ctx, []ProcessReviewItem{i.processReviewItem(ctx, PermissionBackground, i18n.GetI18nManager().TranslateWox(ctx, "ui_plugin_process_wildcard_reason"), false)})
}

func (m *Manager) reviewInstalledProcess(ctx context.Context, id string) {
	i := m.GetPluginInstanceById(id)
	if i == nil || i.process == nil {
		return
	}
	policy := i.process.policy.Get()
	var items []ProcessReviewItem
	d := i.Metadata.Lifecycle
	if !i.backgroundAllowed() && (slices.Contains(i.Metadata.TriggerKeywords, "*") || (d != nil && d.Mode == LifecycleBackground)) {
		reason := i18n.GetI18nManager().TranslateWox(ctx, "ui_plugin_process_wildcard_reason")
		if d != nil && d.Mode == LifecycleBackground {
			reason = i.TranslateMetadataText(ctx, common.I18nString(d.Reason))
		}
		items = append(items, i.processReviewItem(ctx, PermissionBackground, reason, false))
	}
	if !policy.Scheduled && d != nil && d.Mode == LifecycleScheduled {
		items = append(items, i.processReviewItem(ctx, PermissionScheduled, i.TranslateMetadataText(ctx, common.I18nString(d.Reason)), false))
	}
	if err := m.reviewPermissions(ctx, items); err != nil {
		util.GetLogger().Warn(ctx, err.Error())
	}
}
