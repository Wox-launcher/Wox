package plugin

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"

	"wox/common"
	"wox/common/icons"
	"wox/database"
	"wox/setting"
	"wox/util"
)

// FilesystemPermissionRequestOption asks the user to approve one or more host files or directories at runtime.
type FilesystemPermissionRequestOption struct {
	Paths  []string
	Reason string
}

// FilesystemPermissionRequestResult reports which requested paths are now allowed and which remain denied.
type FilesystemPermissionRequestResult struct {
	Success      bool
	GrantedPaths []string
	DeniedPaths  []string
	ErrMsg       string
}

// ListFilesystemPermissionsOption configures listing the plugin's setting-configured directories and runtime-granted paths.
type ListFilesystemPermissionsOption struct{}

// ListFilesystemPermissionsResult returns both setting-configured directories and user-approved custom paths.
type ListFilesystemPermissionsResult struct {
	Success            bool
	SettingDirectories []string
	GrantedPaths       []string
	ErrMsg             string
}

// RevokeFilesystemPermissionOption specifies user-approved custom paths to revoke.
type RevokeFilesystemPermissionOption struct {
	Paths []string
}

// RevokeFilesystemPermissionResult reports the remaining user-approved custom paths after revocation.
type RevokeFilesystemPermissionResult struct {
	Success      bool
	GrantedPaths []string
	ErrMsg       string
}

// FilesystemPermissionReviewRequest carries the plugin identity and path list to the Core review dialog.
type FilesystemPermissionReviewRequest struct {
	PluginID string
	Name     string
	Reason   string
	Icon     common.WoxImage
	Paths    []string
}

// FilesystemPermissionReviewPresenter prompts the user for runtime path approval and returns one choice per path.
type FilesystemPermissionReviewPresenter func(context.Context, FilesystemPermissionReviewRequest) ([]bool, error)

var filesystemReview struct {
	sync.RWMutex
	present FilesystemPermissionReviewPresenter
	serial  sync.Mutex
}

// SetFilesystemPermissionReviewPresenter registers the UI presenter used for runtime filesystem path approvals.
func SetFilesystemPermissionReviewPresenter(p FilesystemPermissionReviewPresenter) {
	filesystemReview.Lock()
	defer filesystemReview.Unlock()
	filesystemReview.present = p
}

func (i *Instance) resolveFSGrantsStore() *setting.WoxSettingStore {
	if i.fsGrantsStore != nil {
		return i.fsGrantsStore
	}
	if db := database.GetDB(); db != nil {
		return setting.NewWoxSettingStore(db)
	}
	return nil
}

func sameFilesystemPath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func isForbiddenBroadFilesystemRoot(candidate string) bool {
	cleaned := filepath.Clean(candidate)
	if filepath.Dir(cleaned) == cleaned {
		return true
	}
	checkDir := func(dir string, err error) bool {
		if err != nil || strings.TrimSpace(dir) == "" {
			return false
		}
		dirClean := filepath.Clean(dir)
		if sameFilesystemPath(cleaned, dirClean) {
			return true
		}
		if realDir, evalErr := filepath.EvalSymlinks(dirClean); evalErr == nil && sameFilesystemPath(cleaned, realDir) {
			return true
		}
		return false
	}
	if checkDir(os.UserHomeDir()) {
		return true
	}
	if checkDir(os.UserConfigDir()) {
		return true
	}
	return false
}

// NormalizeFilesystemGrantPath expands $CONFIG_DIR and ~, rejects overly broad roots
// (filesystem root, home directory, config root), and resolves symlinks when the path exists.
func NormalizeFilesystemGrantPath(raw string) (canonicalPath string, exists bool, err error) {
	cleaned, err := expandFilesystemPath(raw)
	if err != nil {
		return "", false, err
	}
	if isForbiddenBroadFilesystemRoot(cleaned) {
		return "", false, fmt.Errorf("granting filesystem root, home directory, or config root is not allowed")
	}
	realPath, evalErr := filepath.EvalSymlinks(cleaned)
	if evalErr == nil {
		if isForbiddenBroadFilesystemRoot(realPath) {
			return "", true, fmt.Errorf("granting filesystem root, home directory, or config root is not allowed")
		}
		return realPath, true, nil
	}
	if os.IsNotExist(evalErr) {
		return cleaned, false, nil
	}
	return "", false, evalErr
}

func normalizeAndSortFilesystemPaths(paths []string) []string {
	seen := make(map[string]struct{}, len(paths))
	normalized := make([]string, 0, len(paths))
	for _, raw := range paths {
		canonical, _, err := NormalizeFilesystemGrantPath(raw)
		if err != nil {
			continue
		}
		key := canonical
		if runtime.GOOS == "windows" {
			key = strings.ToLower(canonical)
		}
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		normalized = append(normalized, canonical)
	}
	sort.Strings(normalized)
	return normalized
}

// GrantedFilesystemPaths returns the sorted list of user-approved custom paths persisted in Core's local ledger.
func (i *Instance) GrantedFilesystemPaths() []string {
	if i == nil {
		return nil
	}
	i.fsGrantsMu.Lock()
	defer i.fsGrantsMu.Unlock()
	if !i.fsGrantsLoaded {
		if store := i.resolveFSGrantsStore(); store != nil {
			key := setting.PluginFilesystemPermissionPrefix + strings.ToLower(i.Metadata.Id)
			val := setting.NewLocalWoxSettingValue(store, key, []string{})
			i.fsGrants = normalizeAndSortFilesystemPaths(val.Get())
		}
		i.fsGrantsLoaded = true
	}
	return slices.Clone(i.fsGrants)
}

func (i *Instance) saveFilesystemGrantsLocked(paths []string) error {
	normalized := normalizeAndSortFilesystemPaths(paths)
	if store := i.resolveFSGrantsStore(); store != nil {
		key := setting.PluginFilesystemPermissionPrefix + strings.ToLower(i.Metadata.Id)
		val := setting.NewLocalWoxSettingValue(store, key, []string{})
		if err := val.Set(normalized); err != nil {
			return err
		}
	}
	i.fsGrants = normalized
	i.fsGrantsLoaded = true
	return nil
}

// GrantFilesystemPaths persists additional approved custom paths into the plugin's Core-owned ledger.
func (i *Instance) GrantFilesystemPaths(_ context.Context, paths []string) ([]string, error) {
	if i == nil {
		return nil, fmt.Errorf("plugin instance is nil")
	}
	normalized := make([]string, 0, len(paths))
	for _, raw := range paths {
		canonical, _, err := NormalizeFilesystemGrantPath(raw)
		if err != nil {
			return nil, err
		}
		normalized = append(normalized, canonical)
	}
	i.fsGrantsMu.Lock()
	defer i.fsGrantsMu.Unlock()
	if !i.fsGrantsLoaded {
		if store := i.resolveFSGrantsStore(); store != nil {
			key := setting.PluginFilesystemPermissionPrefix + strings.ToLower(i.Metadata.Id)
			val := setting.NewLocalWoxSettingValue(store, key, []string{})
			i.fsGrants = normalizeAndSortFilesystemPaths(val.Get())
		}
		i.fsGrantsLoaded = true
	}
	merged := append(slices.Clone(i.fsGrants), normalized...)
	if err := i.saveFilesystemGrantsLocked(merged); err != nil {
		return nil, err
	}
	return slices.Clone(i.fsGrants), nil
}

// RevokeFilesystemPaths removes the specified custom paths from the plugin's Core-owned ledger.
func (i *Instance) RevokeFilesystemPaths(_ context.Context, paths []string) ([]string, error) {
	if i == nil {
		return nil, fmt.Errorf("plugin instance is nil")
	}
	removeSet := make(map[string]struct{}, len(paths))
	for _, raw := range paths {
		if canonical, _, err := NormalizeFilesystemGrantPath(raw); err == nil {
			key := canonical
			if runtime.GOOS == "windows" {
				key = strings.ToLower(canonical)
			}
			removeSet[key] = struct{}{}
		}
	}
	i.fsGrantsMu.Lock()
	defer i.fsGrantsMu.Unlock()
	if !i.fsGrantsLoaded {
		if store := i.resolveFSGrantsStore(); store != nil {
			key := setting.PluginFilesystemPermissionPrefix + strings.ToLower(i.Metadata.Id)
			val := setting.NewLocalWoxSettingValue(store, key, []string{})
			i.fsGrants = normalizeAndSortFilesystemPaths(val.Get())
		}
		i.fsGrantsLoaded = true
	}
	remaining := make([]string, 0, len(i.fsGrants))
	for _, p := range i.fsGrants {
		key := p
		if runtime.GOOS == "windows" {
			key = strings.ToLower(p)
		}
		if _, remove := removeSet[key]; !remove {
			remaining = append(remaining, p)
		}
	}
	if err := i.saveFilesystemGrantsLocked(remaining); err != nil {
		return nil, err
	}
	return slices.Clone(i.fsGrants), nil
}

// GetGrantedFilesystemPaths returns the user-approved custom paths for the given plugin ID.
func (m *Manager) GetGrantedFilesystemPaths(pluginID string) []string {
	i := m.GetPluginInstanceById(pluginID)
	if i == nil {
		return nil
	}
	return i.GrantedFilesystemPaths()
}

// GrantFilesystemPaths approves additional custom paths for the given plugin ID.
func (m *Manager) GrantFilesystemPaths(ctx context.Context, pluginID string, paths []string) ([]string, error) {
	i := m.GetPluginInstanceById(pluginID)
	if i == nil {
		return nil, fmt.Errorf("plugin %q not found", pluginID)
	}
	updated, err := i.GrantFilesystemPaths(ctx, paths)
	if err == nil {
		reloadSettingPlugins(ctx)
	}
	return updated, err
}

// RevokeFilesystemPaths removes previously approved custom paths for the given plugin ID.
func (m *Manager) RevokeFilesystemPaths(ctx context.Context, pluginID string, paths []string) ([]string, error) {
	i := m.GetPluginInstanceById(pluginID)
	if i == nil {
		return nil, fmt.Errorf("plugin %q not found", pluginID)
	}
	updated, err := i.RevokeFilesystemPaths(ctx, paths)
	if err == nil {
		reloadSettingPlugins(ctx)
	}
	return updated, err
}

// RequestFilesystemPermission asks the user to approve specific host files or directories during an interactive plugin flow.
func (a *APIImpl) RequestFilesystemPermission(ctx context.Context, option FilesystemPermissionRequestOption) FilesystemPermissionRequestResult {
	if util.IsHeadlessSession(util.GetContextSessionId(ctx)) {
		return FilesystemPermissionRequestResult{ErrMsg: util.ErrRequiresInteraction.Error()}
	}
	i := a.pluginInstance
	if i == nil {
		return FilesystemPermissionRequestResult{ErrMsg: "plugin instance is not initialized"}
	}
	if i.IsSandboxed() && !i.IsSystemPlugin {
		if !i.HasCapability(PluginCapabilityFilesystemRead) {
			return FilesystemPermissionRequestResult{
				DeniedPaths: slices.Clone(option.Paths),
				ErrMsg:      "permission denied: filesystem_read capability not declared",
			}
		}
		if i.Metadata.Permissions == nil || !i.Metadata.Permissions.AllowCustomFilesystem {
			return FilesystemPermissionRequestResult{
				DeniedPaths: slices.Clone(option.Paths),
				ErrMsg:      "permission denied: plugin does not declare Permissions.AllowCustomFilesystem",
			}
		}
	}

	type normalizedEntry struct {
		raw       string
		canonical string
		exists    bool
	}
	seen := make(map[string]struct{}, len(option.Paths))
	entries := make([]normalizedEntry, 0, len(option.Paths))
	for _, raw := range option.Paths {
		canonical, exists, err := NormalizeFilesystemGrantPath(raw)
		if err != nil {
			return FilesystemPermissionRequestResult{ErrMsg: fmt.Sprintf("invalid path %q: %v", raw, err)}
		}
		key := canonical
		if runtime.GOOS == "windows" {
			key = strings.ToLower(canonical)
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		entries = append(entries, normalizedEntry{raw: raw, canonical: canonical, exists: exists})
	}
	if len(entries) == 0 {
		return FilesystemPermissionRequestResult{Success: true}
	}

	existingRoots := authorizedRoots(i)
	var alreadyAllowed []string
	var missingRaw []string
	var pendingCanonical []string
	var pendingRaw []string

	for _, entry := range entries {
		if !entry.exists {
			// Keep the raw requested string for nonexistent paths so unapproved paths do not leak expanded home/config paths.
			missingRaw = append(missingRaw, entry.raw)
			continue
		}
		if isPathWithinAnyRoot(existingRoots, entry.canonical) {
			alreadyAllowed = append(alreadyAllowed, entry.canonical)
		} else {
			pendingCanonical = append(pendingCanonical, entry.canonical)
			pendingRaw = append(pendingRaw, entry.raw)
		}
	}

	if len(pendingCanonical) == 0 {
		if len(alreadyAllowed) > 0 {
			return FilesystemPermissionRequestResult{
				Success:      true,
				GrantedPaths: alreadyAllowed,
				DeniedPaths:  missingRaw,
			}
		}
		if len(missingRaw) > 0 {
			return FilesystemPermissionRequestResult{
				DeniedPaths: missingRaw,
				ErrMsg:      "requested paths do not exist",
			}
		}
		return FilesystemPermissionRequestResult{Success: true}
	}

	interactive, _ := ctx.Value(permissionInteractionKey{}).(bool)
	if isBackgroundSchedule(ctx) || (i.IsSandboxed() && !interactive) {
		return FilesystemPermissionRequestResult{
			GrantedPaths: alreadyAllowed,
			DeniedPaths:  append(slices.Clone(missingRaw), pendingRaw...),
			ErrMsg:       "filesystem permission requests require user interaction",
		}
	}

	filesystemReview.RLock()
	present := filesystemReview.present
	filesystemReview.RUnlock()
	if present == nil {
		return FilesystemPermissionRequestResult{
			GrantedPaths: alreadyAllowed,
			DeniedPaths:  append(slices.Clone(missingRaw), pendingRaw...),
			ErrMsg:       "filesystem permission presenter is not available",
		}
	}

	icon := common.ParseWoxImageOrDefault(i.Metadata.Icon, icons.Get(icons.SettingsPlugins))
	req := FilesystemPermissionReviewRequest{
		PluginID: i.Metadata.Id,
		Name:     i.GetName(ctx),
		Reason:   i.TranslateMetadataText(ctx, common.I18nString(option.Reason)),
		Icon:     i.ConvertIcon(ctx, icon),
		Paths:    pendingCanonical,
	}

	filesystemReview.serial.Lock()
	choices, err := present(ctx, req)
	filesystemReview.serial.Unlock()
	if err != nil {
		return FilesystemPermissionRequestResult{
			GrantedPaths: alreadyAllowed,
			DeniedPaths:  append(slices.Clone(missingRaw), pendingRaw...),
			ErrMsg:       err.Error(),
		}
	}
	if len(choices) != len(pendingCanonical) {
		return FilesystemPermissionRequestResult{
			Success:      true,
			GrantedPaths: alreadyAllowed,
			DeniedPaths:  append(slices.Clone(missingRaw), pendingRaw...),
		}
	}

	var newlyGranted []string
	denied := slices.Clone(missingRaw)
	for idx, canonical := range pendingCanonical {
		if choices[idx] {
			newlyGranted = append(newlyGranted, canonical)
		} else {
			denied = append(denied, pendingRaw[idx])
		}
	}
	if len(newlyGranted) > 0 {
		if _, err := i.GrantFilesystemPaths(ctx, newlyGranted); err != nil {
			return FilesystemPermissionRequestResult{
				GrantedPaths: alreadyAllowed,
				DeniedPaths:  append(slices.Clone(missingRaw), pendingRaw...),
				ErrMsg:       err.Error(),
			}
		}
		reloadSettingPlugins(ctx)
	}
	granted := append(slices.Clone(alreadyAllowed), newlyGranted...)
	return FilesystemPermissionRequestResult{
		Success:      true,
		GrantedPaths: granted,
		DeniedPaths:  denied,
	}
}

// ListFilesystemPermissions returns both setting-configured directories and user-approved custom paths for this plugin.
func (a *APIImpl) ListFilesystemPermissions(_ context.Context, _ ListFilesystemPermissionsOption) ListFilesystemPermissionsResult {
	i := a.pluginInstance
	if i == nil {
		return ListFilesystemPermissionsResult{ErrMsg: "plugin instance is not initialized"}
	}
	return ListFilesystemPermissionsResult{
		Success:            true,
		SettingDirectories: authorizedDirs(i),
		GrantedPaths:       i.GrantedFilesystemPaths(),
	}
}

// RevokeFilesystemPermission removes user-approved custom paths from this plugin's permission ledger.
func (a *APIImpl) RevokeFilesystemPermission(ctx context.Context, option RevokeFilesystemPermissionOption) RevokeFilesystemPermissionResult {
	i := a.pluginInstance
	if i == nil {
		return RevokeFilesystemPermissionResult{ErrMsg: "plugin instance is not initialized"}
	}
	remaining, err := i.RevokeFilesystemPaths(ctx, option.Paths)
	if err != nil {
		return RevokeFilesystemPermissionResult{ErrMsg: err.Error()}
	}
	reloadSettingPlugins(ctx)
	return RevokeFilesystemPermissionResult{
		Success:      true,
		GrantedPaths: remaining,
	}
}
