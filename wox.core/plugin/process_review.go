package plugin

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"wox/common"
	"wox/common/icons"
	"wox/i18n"
	"wox/util"
)

// ProcessReviewKind separates the one-time upgrade prompt from ordinary permission requests.
type ProcessReviewKind string

const (
	ProcessReviewInstall    ProcessReviewKind = "install"
	ProcessReviewPermission ProcessReviewKind = "permission"
	ProcessReviewMigration  ProcessReviewKind = "migration"
)

// PermissionGroupKind categorizes permissions shown together during installation review.
type PermissionGroupKind string

const (
	PermissionGroupRuntime      PermissionGroupKind = "runtime"
	PermissionGroupCapabilities PermissionGroupKind = "capabilities"
	PermissionGroupNetwork      PermissionGroupKind = "network"
	PermissionGroupFilesystem   PermissionGroupKind = "filesystem"
	PermissionGroupURLSchemes   PermissionGroupKind = "url_schemes"
)

// PermissionReviewGroup represents one labeled permission category in an install review prompt.
type PermissionReviewGroup struct {
	Kind    PermissionGroupKind
	Title   string
	Entries []string
	Note    string
}

// ProcessReviewItem is a Core-owned permission choice. Plugin code supplies only descriptive text.
type ProcessReviewItem struct {
	PluginID, Name, Reason string
	Icon                   common.WoxImage
	Permission             ProcessPermission
	Kind                   ProcessReviewKind
	Allowed                bool
	IntervalSeconds        int
	Groups                 []PermissionReviewGroup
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
	if util.IsHeadlessSession(util.GetContextSessionId(ctx)) {
		return util.ErrRequiresInteraction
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

// ReviewWildcard requests the same background grant used by manifest global triggers.
func (m *Manager) ReviewWildcard(ctx context.Context, i *Instance) error {
	if i.process == nil || i.backgroundAllowed() {
		return nil
	}
	return m.reviewPermissions(ctx, []ProcessReviewItem{i.processReviewItem(ctx, PermissionBackground, wildcardPermissionReason(ctx, i), false)})
}

// wildcardPermissionReason explains why the global trigger needs background running and, when the
// plugin also has explicit keywords, tells the user those keep working if the permission is declined.
func wildcardPermissionReason(ctx context.Context, i *Instance) string {
	return wildcardPermissionReasonForKeywords(ctx, i.ConfiguredTriggerKeywords())
}

// wildcardPermissionReasonForKeywords formats the global-trigger background rationale from trigger keywords.
func wildcardPermissionReasonForKeywords(ctx context.Context, rawKeywords []string) string {
	var keywords []string
	for _, keyword := range rawKeywords {
		keyword = strings.TrimSpace(keyword)
		if keyword != "" && keyword != "*" && !slices.Contains(keywords, keyword) {
			keywords = append(keywords, keyword)
		}
	}
	if len(keywords) > 0 {
		return fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "ui_plugin_process_wildcard_reason_with_keywords"), strings.Join(keywords, ", "))
	}
	return i18n.GetI18nManager().TranslateWox(ctx, "ui_plugin_process_wildcard_reason")
}

func (m *Manager) reviewInstalledProcess(ctx context.Context, id string) {
	i := m.GetPluginInstanceById(id)
	if i == nil || i.process == nil {
		return
	}
	var items []ProcessReviewItem
	d := i.Metadata.Lifecycle
	if !i.backgroundAllowed() && (slices.Contains(i.Metadata.TriggerKeywords, "*") || (d != nil && d.Mode == LifecycleBackground)) {
		reason := wildcardPermissionReason(ctx, i)
		if d != nil && d.Mode == LifecycleBackground && strings.TrimSpace(d.Reason) != "" {
			reason = i.TranslateMetadataText(ctx, common.I18nString(d.Reason))
		}
		items = append(items, i.processReviewItem(ctx, PermissionBackground, reason, false))
	}
	if d != nil && d.Mode == LifecycleScheduled && !processPermissionAllowed(i.process.scheduledPermission) {
		item := i.processReviewItem(ctx, PermissionScheduled, i.TranslateMetadataText(ctx, common.I18nString(d.Reason)), false)
		item.IntervalSeconds = d.IntervalSeconds
		items = append(items, item)
	}
	if err := m.reviewPermissions(ctx, items); err != nil {
		util.GetLogger().Warn(ctx, err.Error())
	}
}
