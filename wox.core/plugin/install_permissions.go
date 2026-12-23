package plugin

import (
	"archive/zip"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"path"
	"slices"
	"strings"
	"wox/common"
	"wox/common/icons"
	"wox/i18n"
	"wox/util"
)

// effectivePermissions includes the two legacy features that also authorize privileged WASM APIs.
func (m *Metadata) effectivePermissions() MetadataPermissions {
	var p MetadataPermissions
	if m.Permissions != nil {
		p = *m.Permissions
		p.Capabilities = slices.Clone(p.Capabilities)
		p.URLSchemes = slices.Clone(p.URLSchemes)
		if normalizedExts, err := normalizeWriteExtensions(p.WriteExtensions); err == nil {
			p.WriteExtensions = normalizedExts
		} else {
			p.WriteExtensions = slices.Clone(p.WriteExtensions)
		}
	}
	if m.IsSupportFeature(MetadataFeatureAI) {
		p.Capabilities = append(p.Capabilities, PluginCapabilityAI)
	}
	if m.IsSupportFeature(MetadataFeatureQueryEnv) {
		p.Capabilities = append(p.Capabilities, PluginCapabilityQueryEnv)
	}
	return p
}

// addedPermissions compares effective grants. Narrower domains and ports retain the old approval.
func addedPermissions(previous, next MetadataPermissions) MetadataPermissions {
	var added MetadataPermissions
	for _, cap := range next.Capabilities {
		if !slices.ContainsFunc(previous.Capabilities, func(c PluginCapability) bool { return strings.EqualFold(string(c), string(cap)) }) {
			added.Capabilities = append(added.Capabilities, PluginCapability(strings.ToLower(string(cap))))
		}
	}
	if next.AllowCustomNetwork && !previous.AllowCustomNetwork {
		added.AllowCustomNetwork = true
	}
	if next.AllowCustomFilesystem && !previous.AllowCustomFilesystem {
		added.AllowCustomFilesystem = true
	}
	for _, raw := range next.URLSchemes {
		norm, err := normalizeCustomURLScheme(raw)
		if err != nil {
			continue
		}
		covered := slices.ContainsFunc(previous.URLSchemes, func(old string) bool {
			prevNorm, prevErr := normalizeCustomURLScheme(old)
			return prevErr == nil && prevNorm == norm
		})
		if !covered {
			added.URLSchemes = append(added.URLSchemes, norm)
		}
	}
	for _, raw := range next.Network {
		request, err := parseNetworkPattern(raw)
		covered := err == nil && slices.ContainsFunc(previous.Network, func(old string) bool {
			grant, err := parseNetworkPattern(old)
			if err != nil || (grant.port != 0 && grant.port != request.port) {
				return false
			}
			if grant.wildcard {
				return strings.HasSuffix(request.host, "."+grant.host) || (request.wildcard && grant.host == request.host)
			}
			return !request.wildcard && grant.host == request.host
		})
		if !covered {
			added.Network = append(added.Network, strings.ToLower(strings.TrimSpace(raw)))
		}
	}
	prevExts := normalizePermissionWriteExts(previous.WriteExtensions)
	nextExts := normalizePermissionWriteExts(next.WriteExtensions)
	for _, ext := range nextExts {
		if !slices.Contains(prevExts, ext) {
			added.WriteExtensions = append(added.WriteExtensions, ext)
		}
	}
	slices.Sort(added.Network)
	added.Network = slices.Compact(added.Network)
	slices.Sort(added.URLSchemes)
	added.URLSchemes = slices.Compact(added.URLSchemes)
	slices.Sort(added.WriteExtensions)
	added.WriteExtensions = slices.Compact(added.WriteExtensions)
	slices.Sort(added.Capabilities)
	added.Capabilities = slices.Compact(added.Capabilities)
	return added
}

func normalizePermissionWriteExts(raw []string) []string {
	if normalized, err := normalizeWriteExtensions(raw); err == nil {
		return normalized
	}
	out := make([]string, 0, len(raw))
	for _, entry := range raw {
		ext := strings.ToLower(strings.TrimSpace(entry))
		if ext != "" && !slices.Contains(out, ext) {
			out = append(out, ext)
		}
	}
	slices.Sort(out)
	return out
}

func (p MetadataPermissions) empty() bool {
	return len(p.Capabilities) == 0 && len(p.Network) == 0 && !p.AllowCustomNetwork && !p.AllowCustomFilesystem && len(p.URLSchemes) == 0 && len(p.WriteExtensions) == 0
}

func capabilityReviewLabel(ctx context.Context, cap PluginCapability) string {
	tr := func(key string) string { return i18n.GetI18nManager().TranslateWox(ctx, key) }
	key := "ui_plugin_privacy_capability_" + string(cap)
	if cap == PluginCapabilityAI {
		key = "ui_plugin_privacy_llm"
	}
	if cap == PluginCapabilityQueryEnv {
		key = "ui_plugin_install_query_environment"
	}
	label := tr(key)
	if label == key || label == "" {
		return string(cap)
	}
	return label
}

// reviewGroups organizes declared permission changes by category with the same labels used by the plugin privacy panel.
func (p MetadataPermissions) reviewGroups(ctx context.Context) []PermissionReviewGroup {
	tr := func(key string) string { return i18n.GetI18nManager().TranslateWox(ctx, key) }
	var capabilityEntries []string
	var filesystemEntries []string
	for _, cap := range p.Capabilities {
		label := capabilityReviewLabel(ctx, cap)
		switch cap {
		case PluginCapabilityFilesystemRead, PluginCapabilityFilesystemWrite, PluginCapabilityOpenFolder:
			filesystemEntries = append(filesystemEntries, label)
		default:
			capabilityEntries = append(capabilityEntries, label)
		}
	}
	if p.AllowCustomFilesystem {
		filesystemEntries = append(filesystemEntries, tr("ui_plugin_privacy_custom_filesystem"))
	}

	var groups []PermissionReviewGroup
	if len(capabilityEntries) > 0 {
		groups = append(groups, PermissionReviewGroup{
			Kind:    PermissionGroupCapabilities,
			Title:   tr("ui_plugin_install_group_capabilities"),
			Entries: capabilityEntries,
		})
	}
	if len(p.Network) > 0 || p.AllowCustomNetwork {
		note := tr("ui_plugin_install_custom_network_only_note")
		if !p.AllowCustomNetwork {
			note = ""
		} else if len(p.Network) > 0 {
			note = tr("ui_plugin_install_custom_network_note")
		}
		groups = append(groups, PermissionReviewGroup{
			Kind:    PermissionGroupNetwork,
			Title:   tr("ui_plugin_privacy_network"),
			Entries: slices.Clone(p.Network),
			Note:    note,
		})
	}
	if len(filesystemEntries) > 0 || len(p.WriteExtensions) > 0 {
		var fsNote string
		if len(p.WriteExtensions) > 0 {
			exts := strings.Join(normalizePermissionWriteExts(p.WriteExtensions), ", ")
			fsNote = strings.ReplaceAll(tr("ui_plugin_install_write_extensions_note"), "{extensions}", exts)
		}
		groups = append(groups, PermissionReviewGroup{
			Kind:    PermissionGroupFilesystem,
			Title:   tr("ui_plugin_install_group_filesystem"),
			Entries: filesystemEntries,
			Note:    fsNote,
		})
	}
	if len(p.URLSchemes) > 0 {
		groups = append(groups, PermissionReviewGroup{
			Kind:    PermissionGroupURLSchemes,
			Title:   tr("ui_plugin_privacy_url_schemes"),
			Entries: slices.Clone(p.URLSchemes),
		})
	}
	return groups
}

// summarizePermissionGroups builds a compact text fallback for callers and logs that inspect Reason directly.
func summarizePermissionGroups(groups []PermissionReviewGroup) string {
	var parts []string
	for _, group := range groups {
		var details []string
		details = append(details, group.Entries...)
		if group.Note != "" {
			details = append(details, group.Note)
		}
		if len(details) == 0 {
			if group.Title != "" {
				parts = append(parts, group.Title)
			}
			continue
		}
		detailText := strings.Join(details, ", ")
		if group.Title != "" {
			parts = append(parts, group.Title+": "+detailText)
		} else {
			parts = append(parts, detailText)
		}
	}
	return strings.Join(parts, " · ")
}

const maxPackageIconBytes = 2 << 20 // 2 MiB

// ResolvePackageIcon resolves a plugin manifest icon string, extracting relative: entries from a .wox zip package.
func ResolvePackageIcon(filePath string, iconStr string, fallback common.WoxImage) common.WoxImage {
	icon := common.ParseWoxImageOrDefault(iconStr, fallback)
	if icon.ImageType != common.WoxImageTypeRelativePath {
		return icon
	}
	iconBytes, err := readZipEntryLimited(filePath, icon.ImageData, maxPackageIconBytes)
	if err != nil {
		return fallback
	}
	ext := strings.ToLower(path.Ext(strings.ReplaceAll(icon.ImageData, "\\", "/")))
	if ext == ".svg" {
		return common.NewWoxImageSvg(string(iconBytes))
	}
	mimeType := mime.TypeByExtension(ext)
	if mimeType == "" {
		mimeType = "image/png"
	}
	return common.NewWoxImageBase64(fmt.Sprintf("data:%s;base64,%s", mimeType, base64.StdEncoding.EncodeToString(iconBytes)))
}

func readZipEntryLimited(filePath string, target string, maxBytes int64) ([]byte, error) {
	reader, err := zip.OpenReader(filePath)
	if err != nil {
		return nil, err
	}
	defer reader.Close()

	// Packages built on Windows may store backslash entry names (images\icon.png) while plugin.json uses forward slashes.
	normalizeZipPath := func(p string) string {
		return strings.TrimPrefix(path.Clean(strings.ReplaceAll(p, "\\", "/")), "/")
	}
	targetPath := normalizeZipPath(target)
	for _, file := range reader.File {
		if normalizeZipPath(file.Name) != targetPath {
			continue
		}
		rc, openErr := file.Open()
		if openErr != nil {
			return nil, openErr
		}
		data, readErr := io.ReadAll(io.LimitReader(rc, maxBytes+1))
		_ = rc.Close()
		if readErr != nil {
			return nil, readErr
		}
		if int64(len(data)) > maxBytes {
			return nil, fmt.Errorf("icon %s exceeds %d bytes", targetPath, maxBytes)
		}
		return data, nil
	}
	return nil, fmt.Errorf("file %s not found in archive", targetPath)
}

// requiresAutoUpgradePermissionReview reports whether a sandboxed WASM update
// requests any new permission compared to the currently installed WASM instance.
func requiresAutoUpgradePermissionReview(old *Instance, manifest StorePluginManifest) bool {
	if old == nil || !old.IsSandboxed() || ConvertToRuntime(string(manifest.Runtime)) != PLUGIN_RUNTIME_WASM {
		return true
	}
	previous := old.Metadata.effectivePermissions()
	var next MetadataPermissions
	if manifest.Permissions != nil {
		next = *manifest.Permissions
	}
	return !addedPermissions(previous, next).empty()
}

type installProcessChoice struct {
	Permission ProcessPermission
	Allow      bool
}

// pendingInstallProcessItems collects unapproved background or scheduled process permissions
// from staged plugin metadata so installation can review all permissions in a single prompt.
func pendingInstallProcessItems(ctx context.Context, manifest StorePluginManifest, metadata *Metadata, old *Instance, icon common.WoxImage) []ProcessReviewItem {
	if metadata == nil {
		return nil
	}
	backgroundAllowed := old != nil && old.backgroundAllowed()
	scheduledAllowed := old != nil && old.process != nil && processPermissionAllowed(old.process.scheduledPermission)
	pluginName := metadata.GetName(ctx)
	if pluginName == "" {
		pluginName = manifest.GetName(ctx)
	}

	var items []ProcessReviewItem
	d := metadata.Lifecycle
	if !backgroundAllowed && (slices.Contains(metadata.TriggerKeywords, "*") || (d != nil && d.Mode == LifecycleBackground)) {
		keywords := metadata.TriggerKeywords
		if old != nil {
			keywords = old.ConfiguredTriggerKeywords()
		}
		reason := wildcardPermissionReasonForKeywords(ctx, keywords)
		if d != nil && d.Mode == LifecycleBackground && strings.TrimSpace(d.Reason) != "" {
			reason = metadata.translate(ctx, common.I18nString(d.Reason))
		}
		items = append(items, ProcessReviewItem{
			PluginID:   manifest.Id,
			Name:       pluginName,
			Icon:       icon,
			Permission: PermissionBackground,
			Kind:       ProcessReviewPermission,
			Reason:     reason,
			Allowed:    false,
		})
	}
	if d != nil && d.Mode == LifecycleScheduled && !scheduledAllowed {
		items = append(items, ProcessReviewItem{
			PluginID:        manifest.Id,
			Name:            pluginName,
			Icon:            icon,
			Permission:      PermissionScheduled,
			Kind:            ProcessReviewPermission,
			Reason:          metadata.translate(ctx, common.I18nString(d.Reason)),
			IntervalSeconds: d.IntervalSeconds,
			Allowed:         true,
		})
	}
	return items
}

// lockReviewedInstall leaves the installed version live during user review, then verifies its identity
// under the transaction lock so approval cannot accidentally apply to a different upgrade.
func (s *Store) lockReviewedInstall(ctx context.Context, manifest StorePluginManifest, icon common.WoxImage, requireReview bool) error {
	_, _, err := s.lockReviewedInstallWithMetadata(ctx, manifest, nil, icon, requireReview)
	return err
}

func installRuntimeDisplayName(ctx context.Context, runtime Runtime) string {
	switch ConvertToRuntime(string(runtime)) {
	case PLUGIN_RUNTIME_NODEJS:
		return "Node.js"
	case PLUGIN_RUNTIME_PYTHON:
		return "Python"
	case PLUGIN_RUNTIME_SCRIPT:
		key := "ui_runtime_name_script"
		if label := i18n.GetI18nManager().TranslateWox(ctx, key); label != "" && label != key {
			return label
		}
		return "Script"
	case PLUGIN_RUNTIME_WASM:
		return "WASM"
	default:
		return string(runtime)
	}
}

// lockReviewedInstallWithMetadata reviews required install permissions together with any pending
// process permissions from metadata, then acquires installMu once the installed plugin identity is verified.
func (s *Store) lockReviewedInstallWithMetadata(ctx context.Context, manifest StorePluginManifest, metadata *Metadata, icon common.WoxImage, requireReview bool) ([]installProcessChoice, bool, error) {
	manager := GetPluginManager()
	old := manager.GetPluginInstanceById(manifest.Id)
	sandboxed := ConvertToRuntime(string(manifest.Runtime)) == PLUGIN_RUNTIME_WASM
	var processChoices []installProcessChoice
	processReviewed := false

	needsUnsandboxedReview := !sandboxed && ((requireReview && old == nil) || (old != nil && old.IsSandboxed()))
	needsSandboxedReview := sandboxed && (requireReview || old != nil)
	if needsUnsandboxedReview || needsSandboxedReview {
		var previous, next MetadataPermissions
		if old != nil && old.IsSandboxed() {
			previous = old.Metadata.effectivePermissions()
		}
		if metadata != nil {
			next = metadata.effectivePermissions()
		} else if manifest.Permissions != nil {
			next = *manifest.Permissions
		}
		var groups []PermissionReviewGroup
		if !sandboxed {
			tr := func(key string) string { return i18n.GetI18nManager().TranslateWox(ctx, key) }
			runtime := manifest.Runtime
			if runtime == "" && metadata != nil {
				runtime = ConvertToRuntime(metadata.Runtime)
			}
			groups = []PermissionReviewGroup{{
				Kind:  PermissionGroupRuntime,
				Title: tr("ui_plugin_install_group_runtime"),
				Note:  fmt.Sprintf(tr("ui_plugin_install_external_runtime"), installRuntimeDisplayName(ctx, runtime)),
			}}
		} else {
			groups = addedPermissions(previous, next).reviewGroups(ctx)
		}
		if len(groups) > 0 {
			if util.IsHeadlessSession(util.GetContextSessionId(ctx)) {
				return nil, false, util.ErrRequiresInteraction
			}
			resolvedIcon := resolveInstallReviewIcon(ctx, manifest, old, icon)
			var processItems []ProcessReviewItem
			if requireReview {
				processItems = pendingInstallProcessItems(ctx, manifest, metadata, old, resolvedIcon)
			}
			var err error
			processChoices, err = confirmInstallPermissions(ctx, manifest, resolvedIcon, groups, processItems)
			if err != nil {
				return nil, false, err
			}
			// Only suppress post-install process review when metadata was actually inspected in this prompt.
			processReviewed = requireReview && metadata != nil
		}
	}
	s.installMu.Lock()
	if manager.GetPluginInstanceById(manifest.Id) != old {
		s.installMu.Unlock()
		return nil, false, fmt.Errorf("installed plugin changed during permission review; retry installation")
	}
	return processChoices, processReviewed, nil
}

func resolveInstallReviewIcon(ctx context.Context, manifest StorePluginManifest, old *Instance, icon common.WoxImage) common.WoxImage {
	if icon.ImageData != "" {
		return icon
	}
	if trimmed := strings.TrimSpace(manifest.IconUrl); trimmed != "" {
		parsed := common.ParseWoxImageOrDefault(trimmed, common.NewWoxImageUrl(trimmed))
		if parsed.ImageType == common.WoxImageTypeUrl {
			if converted, err := common.ConvertPluginIcon(ctx, parsed, manifest.Id, "", common.IconConversion{}); err == nil && converted.ImageData != "" {
				return converted
			}
		} else if parsed.ImageData != "" {
			return parsed
		}
	}
	if old != nil && strings.TrimSpace(old.Metadata.Icon) != "" {
		return old.ConvertIcon(ctx, common.ParseWoxImageOrDefault(old.Metadata.Icon, icons.Get(icons.SettingsPlugins)))
	}
	return icons.Get(icons.SettingsPlugins)
}

// confirmInstallPermissions requires an explicit approval before promoting a staged plugin.
func confirmInstallPermissions(ctx context.Context, manifest StorePluginManifest, icon common.WoxImage, groups []PermissionReviewGroup, processItems []ProcessReviewItem) ([]installProcessChoice, error) {
	processReview.serial.Lock()
	defer processReview.serial.Unlock()
	processReview.RLock()
	present := processReview.present
	processReview.RUnlock()
	if present == nil {
		return nil, fmt.Errorf("plugin permission review unavailable")
	}
	if icon.ImageData == "" {
		icon = icons.Get(icons.SettingsPlugins)
	}
	items := make([]ProcessReviewItem, 0, 1+len(processItems))
	items = append(items, ProcessReviewItem{
		PluginID: manifest.Id,
		Name:     manifest.GetName(ctx),
		Icon:     icon,
		Kind:     ProcessReviewInstall,
		Reason:   summarizePermissionGroups(groups),
		Groups:   groups,
	})
	items = append(items, processItems...)
	choices, err := present(ctx, items)
	if err != nil {
		return nil, err
	}
	if len(choices) != len(items) || !choices[0] {
		return nil, fmt.Errorf("plugin permissions were not approved")
	}
	results := make([]installProcessChoice, len(processItems))
	for n, item := range processItems {
		results[n] = installProcessChoice{Permission: item.Permission, Allow: choices[n+1]}
	}
	return results, ctx.Err()
}

// applyInstallProcessChoices persists optional process permissions chosen in the install review dialog.
func applyInstallProcessChoices(ctx context.Context, pluginID string, choices []installProcessChoice) {
	if len(choices) == 0 {
		return
	}
	manager := GetPluginManager()
	for _, choice := range choices {
		if err := manager.SetProcessPermission(ctx, pluginID, choice.Permission, choice.Allow); err != nil {
			util.GetLogger().Warn(ctx, err.Error())
		}
	}
}
