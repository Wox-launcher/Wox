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
)

// effectivePermissions includes the two legacy features that also authorize privileged WASM APIs.
func (m *Metadata) effectivePermissions() MetadataPermissions {
	var p MetadataPermissions
	if m.Permissions != nil {
		p = *m.Permissions
		p.Capabilities = slices.Clone(p.Capabilities)
		p.URLSchemes = slices.Clone(p.URLSchemes)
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
	slices.Sort(added.Network)
	added.Network = slices.Compact(added.Network)
	slices.Sort(added.URLSchemes)
	added.URLSchemes = slices.Compact(added.URLSchemes)
	slices.Sort(added.Capabilities)
	added.Capabilities = slices.Compact(added.Capabilities)
	return added
}

func (p MetadataPermissions) empty() bool {
	return len(p.Capabilities) == 0 && len(p.Network) == 0 && !p.AllowCustomNetwork && !p.AllowCustomFilesystem && len(p.URLSchemes) == 0
}

// Describe the actual changes with the same labels used by the plugin privacy panel.
func (p MetadataPermissions) reviewLabels(ctx context.Context) []string {
	tr := func(key string) string { return i18n.GetI18nManager().TranslateWox(ctx, key) }
	var labels []string
	for _, cap := range p.Capabilities {
		key := "ui_plugin_privacy_capability_" + string(cap)
		if cap == PluginCapabilityAI {
			key = "ui_plugin_privacy_llm"
		}
		if cap == PluginCapabilityQueryEnv {
			key = "ui_plugin_install_query_environment"
		}
		label := tr(key)
		if label == key || label == "" {
			label = string(cap)
		}
		labels = append(labels, label)
	}
	if len(p.Network) > 0 {
		labels = append(labels, tr("ui_plugin_privacy_network")+" · "+strings.Join(p.Network, ", "))
	}
	if p.AllowCustomNetwork {
		labels = append(labels, tr("ui_plugin_privacy_custom_network"))
	}
	if p.AllowCustomFilesystem {
		labels = append(labels, tr("ui_plugin_privacy_custom_filesystem"))
	}
	if len(p.URLSchemes) > 0 {
		labels = append(labels, tr("ui_plugin_privacy_url_schemes")+" · "+strings.Join(p.URLSchemes, ", "))
	}
	return labels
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

// lockReviewedInstall leaves the installed version live during user review, then verifies its identity
// under the transaction lock so approval cannot accidentally apply to a different upgrade.
func (s *Store) lockReviewedInstall(ctx context.Context, manifest StorePluginManifest, icon common.WoxImage, requireReview bool) error {
	manager := GetPluginManager()
	old := manager.GetPluginInstanceById(manifest.Id)
	sandboxed := ConvertToRuntime(string(manifest.Runtime)) == PLUGIN_RUNTIME_WASM
	if (requireReview || old != nil) && (sandboxed || (old != nil && old.IsSandboxed())) {
		var previous, next MetadataPermissions
		if old != nil && old.IsSandboxed() {
			previous = old.Metadata.effectivePermissions()
		}
		if manifest.Permissions != nil {
			next = *manifest.Permissions
		}
		added := addedPermissions(previous, next).reviewLabels(ctx)
		if !sandboxed {
			added = []string{fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "ui_plugin_install_external_runtime"), manifest.Runtime)}
		}
		if len(added) > 0 {
			resolvedIcon := resolveInstallReviewIcon(ctx, manifest, old, icon)
			if err := confirmInstallPermissions(ctx, manifest, resolvedIcon, added); err != nil {
				return err
			}
		}
	}
	s.installMu.Lock()
	if manager.GetPluginInstanceById(manifest.Id) != old {
		s.installMu.Unlock()
		return fmt.Errorf("installed plugin changed during permission review; retry installation")
	}
	return nil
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
func confirmInstallPermissions(ctx context.Context, manifest StorePluginManifest, icon common.WoxImage, added []string) error {
	processReview.serial.Lock()
	defer processReview.serial.Unlock()
	processReview.RLock()
	present := processReview.present
	processReview.RUnlock()
	if present == nil {
		return fmt.Errorf("plugin permission review unavailable")
	}
	if icon.ImageData == "" {
		icon = icons.Get(icons.SettingsPlugins)
	}
	items := []ProcessReviewItem{{PluginID: manifest.Id, Name: manifest.GetName(ctx), Icon: icon, Kind: ProcessReviewInstall, Reason: strings.Join(added, " · ")}}
	choices, err := present(ctx, items)
	if err != nil {
		return err
	}
	if len(choices) != 1 || !choices[0] {
		return fmt.Errorf("plugin permissions were not approved")
	}
	return ctx.Err()
}
