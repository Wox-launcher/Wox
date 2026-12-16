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

// FilesystemAccessMode defines the access level for custom filesystem grants.
type FilesystemAccessMode string

const (
	FilesystemAccessRead      FilesystemAccessMode = "read"
	FilesystemAccessReadWrite FilesystemAccessMode = "read_write"
)

// FilesystemGrantKind distinguishes single-file write grants from directory write grants
// so a deleted file replaced by a directory cannot escalate to directory-wide write access.
type FilesystemGrantKind string

const (
	FilesystemGrantFile      FilesystemGrantKind = "file"
	FilesystemGrantDirectory FilesystemGrantKind = "directory"
)

// FilesystemWriteGrant is a persisted, kind-tagged write authorization entry.
type FilesystemWriteGrant struct {
	Path string              `json:"Path"`
	Kind FilesystemGrantKind `json:"Kind"`
}

// FilesystemErrorCode provides structured machine-readable errors for filesystem operations.
type FilesystemErrorCode string

const (
	FilesystemErrorInvalidArgument  FilesystemErrorCode = "invalid_argument"
	FilesystemErrorPermissionDenied FilesystemErrorCode = "permission_denied"
	FilesystemErrorInvalidPath      FilesystemErrorCode = "invalid_path"
	FilesystemErrorExtensionDenied  FilesystemErrorCode = "extension_denied"
	FilesystemErrorProtectedPath    FilesystemErrorCode = "protected_path"
	FilesystemErrorNotFound         FilesystemErrorCode = "not_found"
	FilesystemErrorAlreadyExists    FilesystemErrorCode = "already_exists"
	FilesystemErrorConflict         FilesystemErrorCode = "conflict"
	FilesystemErrorTooLarge         FilesystemErrorCode = "too_large"
	FilesystemErrorUnsupported      FilesystemErrorCode = "unsupported"
	FilesystemErrorIO               FilesystemErrorCode = "io_error"
)

// FilesystemPermissionRequestOption asks the user to approve one or more host files or directories at runtime.
type FilesystemPermissionRequestOption struct {
	Paths  []string             `json:"Paths,omitempty"`
	Reason string               `json:"Reason,omitempty"`
	Access FilesystemAccessMode `json:"Access,omitempty"`
}

// FilesystemPermissionRequestResult reports which requested paths are now allowed and which remain denied.
type FilesystemPermissionRequestResult struct {
	Success           bool                 `json:"Success"`
	Access            FilesystemAccessMode `json:"Access,omitempty"`
	GrantedPaths      []string             `json:"GrantedPaths,omitempty"`
	GrantedWritePaths []string             `json:"GrantedWritePaths,omitempty"`
	DeniedPaths       []string             `json:"DeniedPaths,omitempty"`
	ErrorCode         FilesystemErrorCode  `json:"ErrorCode,omitempty"`
	ErrMsg            string               `json:"ErrMsg,omitempty"`
}

// ListFilesystemPermissionsOption configures listing the plugin's setting-configured directories and runtime-granted paths.
type ListFilesystemPermissionsOption struct{}

// ListFilesystemPermissionsResult returns both setting-configured directories and user-approved custom paths.
type ListFilesystemPermissionsResult struct {
	Success            bool                   `json:"Success"`
	SettingDirectories []string               `json:"SettingDirectories,omitempty"`
	GrantedPaths       []string               `json:"GrantedPaths,omitempty"`
	GrantedWritePaths  []string               `json:"GrantedWritePaths,omitempty"`
	WriteGrants        []FilesystemWriteGrant `json:"WriteGrants,omitempty"`
	ErrMsg             string                 `json:"ErrMsg,omitempty"`
}

// RevokeFilesystemPermissionOption specifies user-approved custom paths to revoke.
type RevokeFilesystemPermissionOption struct {
	Paths  []string             `json:"Paths,omitempty"`
	Access FilesystemAccessMode `json:"Access,omitempty"`
}

// RevokeFilesystemPermissionResult reports the remaining user-approved custom paths after revocation.
type RevokeFilesystemPermissionResult struct {
	Success           bool                   `json:"Success"`
	GrantedPaths      []string               `json:"GrantedPaths,omitempty"`
	GrantedWritePaths []string               `json:"GrantedWritePaths,omitempty"`
	WriteGrants       []FilesystemWriteGrant `json:"WriteGrants,omitempty"`
	ErrorCode         FilesystemErrorCode    `json:"ErrorCode,omitempty"`
	ErrMsg            string                 `json:"ErrMsg,omitempty"`
}

// FilesystemPermissionReviewRequest carries the plugin identity and path list to the Core review dialog.
type FilesystemPermissionReviewRequest struct {
	PluginID        string
	Name            string
	Reason          string
	Icon            common.WoxImage
	Paths           []string
	Access          FilesystemAccessMode
	WriteExtensions []string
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

func filesystemPathKey(p string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(p)
	}
	return p
}

func pathMatchesOrInside(target string, root string) bool {
	if strings.TrimSpace(root) == "" {
		return false
	}
	t := filepath.Clean(target)
	r := filepath.Clean(root)
	if runtime.GOOS == "windows" {
		t = strings.ToLower(t)
		r = strings.ToLower(r)
	}
	rel, err := filepath.Rel(r, t)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func hasHiddenPathComponent(cleaned string) bool {
	vol := filepath.VolumeName(cleaned)
	rest := strings.TrimPrefix(cleaned, vol)
	rest = strings.TrimLeft(rest, `/\`)
	if rest == "" {
		return false
	}
	for _, seg := range strings.FieldsFunc(rest, func(r rune) bool { return r == '/' || r == '\\' }) {
		if seg == "" || seg == "." || seg == ".." {
			continue
		}
		if strings.HasPrefix(seg, ".") {
			return true
		}
	}
	return false
}

// isProtectedWritePath enforces second-stage write boundaries at both grant time and every write operation.
// It rejects hidden ancestors/targets, $CONFIG_DIR, Wox's own runtime/plugin directories, and OS system/autostart trees,
// while preserving normal user cloud storage such as macOS ~/Library/Mobile Documents.
func isProtectedWritePath(candidate string) bool {
	cleaned := filepath.Clean(candidate)
	if hasHiddenPathComponent(cleaned) {
		return true
	}

	candidates := []string{cleaned}
	if realPath, err := filepath.EvalSymlinks(cleaned); err == nil && !sameFilesystemPath(realPath, cleaned) {
		if hasHiddenPathComponent(realPath) {
			return true
		}
		candidates = append(candidates, realPath)
	}

	checkTree := func(root string) bool {
		if strings.TrimSpace(root) == "" {
			return false
		}
		rootClean := filepath.Clean(root)
		roots := []string{rootClean}
		if realRoot, err := filepath.EvalSymlinks(rootClean); err == nil && !sameFilesystemPath(realRoot, rootClean) {
			roots = append(roots, realRoot)
		}
		for _, c := range candidates {
			for _, r := range roots {
				if pathMatchesOrInside(c, r) {
					return true
				}
			}
		}
		return false
	}

	checkExact := func(root string) bool {
		if strings.TrimSpace(root) == "" {
			return false
		}
		rootClean := filepath.Clean(root)
		roots := []string{rootClean}
		if realRoot, err := filepath.EvalSymlinks(rootClean); err == nil && !sameFilesystemPath(realRoot, rootClean) {
			roots = append(roots, realRoot)
		}
		for _, c := range candidates {
			for _, r := range roots {
				if sameFilesystemPath(c, r) {
					return true
				}
			}
		}
		return false
	}

	if cfgDir, err := os.UserConfigDir(); err == nil && checkTree(cfgDir) {
		return true
	}
	if loc := util.GetLocation(); loc != nil {
		if checkTree(loc.GetWoxDataDirectory()) || checkTree(loc.GetUserDataDirectory()) || checkTree(loc.GetPluginDirectory()) {
			return true
		}
	}

	homeDir, homeErr := os.UserHomeDir()
	switch runtime.GOOS {
	case "darwin":
		if homeErr == nil && strings.TrimSpace(homeDir) != "" {
			libDir := filepath.Join(homeDir, "Library")
			for _, sub := range []string{
				"LaunchAgents", "LaunchDaemons", "Preferences", "Keychains",
				"Application Scripts", "Services", "Workflows", "Caches",
			} {
				if checkTree(filepath.Join(libDir, sub)) {
					return true
				}
			}
			if checkExact(libDir) {
				return true
			}
		}
		for _, sysDir := range []string{"/System", "/Library", "/Applications", "/usr", "/bin", "/sbin", "/etc", "/private/etc"} {
			if checkTree(sysDir) {
				return true
			}
		}
	case "windows":
		for _, envKey := range []string{"WINDIR", "PROGRAMFILES", "PROGRAMFILES(X86)", "PROGRAMDATA"} {
			if checkTree(os.Getenv(envKey)) {
				return true
			}
		}
		if localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); localAppData != "" {
			if checkExact(localAppData) || checkTree(filepath.Join(localAppData, "Programs")) || checkTree(filepath.Join(localAppData, "Microsoft")) {
				return true
			}
		}
		if appData := strings.TrimSpace(os.Getenv("APPDATA")); appData != "" {
			if checkTree(filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "Startup")) {
				return true
			}
		}
	case "linux":
		for _, sysDir := range []string{"/etc", "/usr", "/bin", "/sbin", "/lib", "/lib64", "/boot", "/proc", "/sys", "/dev", "/root"} {
			if checkTree(sysDir) {
				return true
			}
		}
		if homeErr == nil && strings.TrimSpace(homeDir) != "" {
			if checkTree(filepath.Join(homeDir, ".local", "bin")) || checkTree(filepath.Join(homeDir, ".local", "share", "applications")) {
				return true
			}
		}
	}
	return false
}

// isForbiddenWriteGrantRoot rejects broad user directories in addition to all protected write paths at grant time.
func isForbiddenWriteGrantRoot(candidate string) bool {
	if isForbiddenBroadFilesystemRoot(candidate) || isProtectedWritePath(candidate) {
		return true
	}
	homeDir, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(homeDir) == "" {
		return false
	}
	cleaned := filepath.Clean(candidate)
	realTarget, evalErr := filepath.EvalSymlinks(cleaned)
	for _, sub := range []string{"Desktop", "Documents", "Downloads"} {
		broad := filepath.Join(homeDir, sub)
		if sameFilesystemPath(cleaned, broad) {
			return true
		}
		if realBroad, bErr := filepath.EvalSymlinks(broad); bErr == nil {
			if sameFilesystemPath(cleaned, realBroad) || (evalErr == nil && sameFilesystemPath(realTarget, realBroad)) {
				return true
			}
		}
	}
	return false
}

// NormalizeFilesystemWriteGrantPath validates a candidate write grant path, rejecting symlinks,
// special files, broad roots, and protected system/hidden/config paths.
func NormalizeFilesystemWriteGrantPath(raw string) (canonicalPath string, kind FilesystemGrantKind, exists bool, err error) {
	cleaned, err := expandFilesystemPath(raw)
	if err != nil {
		return "", "", false, err
	}
	if isForbiddenWriteGrantRoot(cleaned) {
		return "", "", false, fmt.Errorf("granting write access to %q is not allowed by security policy", cleaned)
	}
	linfo, lerr := os.Lstat(cleaned)
	if lerr != nil {
		if os.IsNotExist(lerr) {
			// Still check nearest existing ancestor so symlinked ancestors pointing into protected roots are rejected.
			cursor := filepath.Dir(cleaned)
			for cursor != "" && cursor != filepath.Dir(cursor) {
				if realParent, pErr := filepath.EvalSymlinks(cursor); pErr == nil {
					if isForbiddenWriteGrantRoot(realParent) {
						return "", "", false, fmt.Errorf("granting write access to %q is not allowed by security policy", cleaned)
					}
					break
				} else if !os.IsNotExist(pErr) {
					return "", "", false, pErr
				}
				cursor = filepath.Dir(cursor)
			}
			return cleaned, "", false, nil
		}
		return "", "", false, lerr
	}
	if linfo.Mode()&os.ModeSymlink != 0 {
		return "", "", true, fmt.Errorf("symlinks cannot be granted write access")
	}
	realPath, evalErr := filepath.EvalSymlinks(cleaned)
	if evalErr != nil {
		return "", "", true, evalErr
	}
	if isForbiddenWriteGrantRoot(realPath) {
		return "", "", true, fmt.Errorf("granting write access to %q is not allowed by security policy", realPath)
	}
	if linfo.IsDir() {
		return realPath, FilesystemGrantDirectory, true, nil
	}
	if linfo.Mode().IsRegular() {
		return realPath, FilesystemGrantFile, true, nil
	}
	return "", "", true, fmt.Errorf("only regular files or directories can be granted write access")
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

func normalizeAndSortFilesystemWriteGrants(grants []FilesystemWriteGrant) []FilesystemWriteGrant {
	byKey := make(map[string]FilesystemWriteGrant, len(grants))
	for _, g := range grants {
		kind := g.Kind
		if kind != FilesystemGrantFile && kind != FilesystemGrantDirectory {
			continue
		}
		cleaned, err := expandFilesystemPath(g.Path)
		if err != nil || isForbiddenWriteGrantRoot(cleaned) {
			continue
		}
		if realPath, evalErr := filepath.EvalSymlinks(cleaned); evalErr == nil {
			if isForbiddenWriteGrantRoot(realPath) {
				continue
			}
			cleaned = realPath
		}
		key := filesystemPathKey(cleaned)
		if prev, exists := byKey[key]; exists && prev.Kind == FilesystemGrantDirectory {
			continue
		}
		byKey[key] = FilesystemWriteGrant{Path: cleaned, Kind: kind}
	}
	normalized := make([]FilesystemWriteGrant, 0, len(byKey))
	for _, g := range byKey {
		normalized = append(normalized, g)
	}
	sort.Slice(normalized, func(a, b int) bool {
		return normalized[a].Path < normalized[b].Path
	})
	return normalized
}

func (i *Instance) loadFilesystemWriteGrantsLocked() {
	if i.fsWriteGrantsLoaded {
		return
	}
	if store := i.resolveFSGrantsStore(); store != nil {
		key := setting.PluginFilesystemWritePermissionPrefix + strings.ToLower(i.Metadata.Id)
		val := setting.NewLocalWoxSettingValue(store, key, []FilesystemWriteGrant{})
		i.fsWriteGrants = normalizeAndSortFilesystemWriteGrants(val.Get())
	}
	i.fsWriteGrantsLoaded = true
}

func (i *Instance) saveFilesystemWriteGrantsLocked(grants []FilesystemWriteGrant) error {
	normalized := normalizeAndSortFilesystemWriteGrants(grants)
	if store := i.resolveFSGrantsStore(); store != nil {
		key := setting.PluginFilesystemWritePermissionPrefix + strings.ToLower(i.Metadata.Id)
		val := setting.NewLocalWoxSettingValue(store, key, []FilesystemWriteGrant{})
		if err := val.Set(normalized); err != nil {
			return err
		}
	}
	i.fsWriteGrants = normalized
	i.fsWriteGrantsLoaded = true
	return nil
}

// GrantedFilesystemWriteGrants returns the structured write grants persisted in Core's local ledger.
func (i *Instance) GrantedFilesystemWriteGrants() []FilesystemWriteGrant {
	if i == nil {
		return nil
	}
	i.fsGrantsMu.Lock()
	defer i.fsGrantsMu.Unlock()
	i.loadFilesystemWriteGrantsLocked()
	return slices.Clone(i.fsWriteGrants)
}

// GrantedFilesystemWritePaths returns the sorted list of write-authorized paths for this plugin.
func (i *Instance) GrantedFilesystemWritePaths() []string {
	grants := i.GrantedFilesystemWriteGrants()
	if len(grants) == 0 {
		return nil
	}
	paths := make([]string, len(grants))
	for idx, g := range grants {
		paths[idx] = g.Path
	}
	return paths
}

// GrantFilesystemWriteGrants persists additional approved write grants into Core's local ledger.
func (i *Instance) GrantFilesystemWriteGrants(_ context.Context, grants []FilesystemWriteGrant) ([]FilesystemWriteGrant, error) {
	if i == nil {
		return nil, fmt.Errorf("plugin instance is nil")
	}
	validated := make([]FilesystemWriteGrant, 0, len(grants))
	for _, g := range grants {
		canonical, kind, exists, err := NormalizeFilesystemWriteGrantPath(g.Path)
		if err != nil {
			return nil, err
		}
		if !exists {
			return nil, fmt.Errorf("path %q does not exist", g.Path)
		}
		if g.Kind != "" && g.Kind != kind {
			return nil, fmt.Errorf("path %q kind mismatch: expected %s, got %s", g.Path, g.Kind, kind)
		}
		validated = append(validated, FilesystemWriteGrant{Path: canonical, Kind: kind})
	}
	i.fsGrantsMu.Lock()
	defer i.fsGrantsMu.Unlock()
	i.loadFilesystemWriteGrantsLocked()
	merged := append(slices.Clone(i.fsWriteGrants), validated...)
	if err := i.saveFilesystemWriteGrantsLocked(merged); err != nil {
		return nil, err
	}
	return slices.Clone(i.fsWriteGrants), nil
}

// RevokeFilesystemWritePaths removes the specified paths from the plugin's write ledger.
func (i *Instance) RevokeFilesystemWritePaths(_ context.Context, paths []string) ([]FilesystemWriteGrant, error) {
	if i == nil {
		return nil, fmt.Errorf("plugin instance is nil")
	}
	removeSet := make(map[string]struct{}, len(paths))
	for _, raw := range paths {
		if cleaned, err := expandFilesystemPath(raw); err == nil {
			removeSet[filesystemPathKey(cleaned)] = struct{}{}
			if realPath, evalErr := filepath.EvalSymlinks(cleaned); evalErr == nil {
				removeSet[filesystemPathKey(realPath)] = struct{}{}
			}
		}
	}
	i.fsGrantsMu.Lock()
	defer i.fsGrantsMu.Unlock()
	i.loadFilesystemWriteGrantsLocked()
	remaining := make([]FilesystemWriteGrant, 0, len(i.fsWriteGrants))
	for _, g := range i.fsWriteGrants {
		if _, remove := removeSet[filesystemPathKey(g.Path)]; !remove {
			remaining = append(remaining, g)
		}
	}
	if err := i.saveFilesystemWriteGrantsLocked(remaining); err != nil {
		return nil, err
	}
	return slices.Clone(i.fsWriteGrants), nil
}

// RevokeFilesystemWritePaths removes previously approved custom write paths for the given plugin ID.
func (m *Manager) RevokeFilesystemWritePaths(ctx context.Context, pluginID string, paths []string) ([]FilesystemWriteGrant, error) {
	i := m.GetPluginInstanceById(pluginID)
	if i == nil {
		return nil, fmt.Errorf("plugin %q not found", pluginID)
	}
	updated, err := i.RevokeFilesystemWritePaths(ctx, paths)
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

func mergeAndSortPaths(groups ...[]string) []string {
	seen := make(map[string]struct{})
	var merged []string
	for _, group := range groups {
		for _, p := range group {
			key := filesystemPathKey(p)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			merged = append(merged, p)
		}
	}
	sort.Strings(merged)
	return merged
}

func isPathCoveredByWriteGrants(grants []FilesystemWriteGrant, target string, kind FilesystemGrantKind) bool {
	for _, g := range grants {
		if g.Kind == FilesystemGrantFile {
			if kind == FilesystemGrantFile && sameFilesystemPath(g.Path, target) {
				return true
			}
			continue
		}
		if g.Kind == FilesystemGrantDirectory && pathMatchesOrInside(target, g.Path) {
			return true
		}
	}
	return false
}

// RequestFilesystemPermission asks the user to approve specific host files or directories during an interactive plugin flow.
func (a *APIImpl) RequestFilesystemPermission(ctx context.Context, option FilesystemPermissionRequestOption) FilesystemPermissionRequestResult {
	mode := FilesystemAccessMode(strings.ToLower(strings.TrimSpace(string(option.Access))))
	if mode == "" {
		mode = FilesystemAccessRead
	}
	if mode != FilesystemAccessRead && mode != FilesystemAccessReadWrite {
		return FilesystemPermissionRequestResult{
			ErrorCode: FilesystemErrorInvalidArgument,
			ErrMsg:    fmt.Sprintf("unsupported filesystem access mode %q", option.Access),
		}
	}
	if util.IsHeadlessSession(util.GetContextSessionId(ctx)) {
		return FilesystemPermissionRequestResult{
			Access:    mode,
			ErrorCode: FilesystemErrorPermissionDenied,
			ErrMsg:    util.ErrRequiresInteraction.Error(),
		}
	}
	i := a.pluginInstance
	if i == nil {
		return FilesystemPermissionRequestResult{
			Access:    mode,
			ErrorCode: FilesystemErrorPermissionDenied,
			ErrMsg:    "plugin instance is not initialized",
		}
	}
	if i.IsSandboxed() && !i.IsSystemPlugin {
		if !i.HasCapability(PluginCapabilityFilesystemRead) {
			return FilesystemPermissionRequestResult{
				Access:      mode,
				DeniedPaths: slices.Clone(option.Paths),
				ErrorCode:   FilesystemErrorPermissionDenied,
				ErrMsg:      "permission denied: filesystem_read capability not declared",
			}
		}
		if mode == FilesystemAccessReadWrite {
			if !i.HasCapability(PluginCapabilityFilesystemWrite) {
				return FilesystemPermissionRequestResult{
					Access:      mode,
					DeniedPaths: slices.Clone(option.Paths),
					ErrorCode:   FilesystemErrorPermissionDenied,
					ErrMsg:      "permission denied: filesystem_write capability not declared",
				}
			}
			if len(i.NormalizedWriteExtensions()) == 0 {
				return FilesystemPermissionRequestResult{
					Access:      mode,
					DeniedPaths: slices.Clone(option.Paths),
					ErrorCode:   FilesystemErrorPermissionDenied,
					ErrMsg:      "permission denied: Permissions.WriteExtensions is required for filesystem_write",
				}
			}
		}
		if i.Metadata.Permissions == nil || !i.Metadata.Permissions.AllowCustomFilesystem {
			return FilesystemPermissionRequestResult{
				Access:      mode,
				DeniedPaths: slices.Clone(option.Paths),
				ErrorCode:   FilesystemErrorPermissionDenied,
				ErrMsg:      "permission denied: plugin does not declare Permissions.AllowCustomFilesystem",
			}
		}
	}

	type normalizedEntry struct {
		raw       string
		canonical string
		kind      FilesystemGrantKind
		exists    bool
	}
	seen := make(map[string]struct{}, len(option.Paths))
	entries := make([]normalizedEntry, 0, len(option.Paths))
	for _, raw := range option.Paths {
		var (
			canonical string
			kind      FilesystemGrantKind
			exists    bool
			err       error
		)
		if mode == FilesystemAccessReadWrite {
			canonical, kind, exists, err = NormalizeFilesystemWriteGrantPath(raw)
			if err == nil && exists && kind == FilesystemGrantFile {
				if extErr := i.AllowsWriteExtension(filepath.Base(canonical)); extErr != nil {
					err = extErr
				}
			}
		} else {
			canonical, exists, err = NormalizeFilesystemGrantPath(raw)
		}
		if err != nil {
			code := FilesystemErrorInvalidPath
			if mode == FilesystemAccessReadWrite {
				if strings.Contains(err.Error(), "security policy") {
					code = FilesystemErrorProtectedPath
				} else if strings.Contains(err.Error(), "WriteExtensions") || strings.Contains(err.Error(), "extension") {
					code = FilesystemErrorExtensionDenied
				}
			}
			return FilesystemPermissionRequestResult{
				Access:    mode,
				ErrorCode: code,
				ErrMsg:    fmt.Sprintf("invalid path %q: %v", raw, err),
			}
		}
		key := filesystemPathKey(canonical)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		entries = append(entries, normalizedEntry{raw: raw, canonical: canonical, kind: kind, exists: exists})
	}
	if len(entries) == 0 {
		return FilesystemPermissionRequestResult{Success: true, Access: mode}
	}

	var existingReadRoots []string
	var existingWriteGrants []FilesystemWriteGrant
	if mode == FilesystemAccessReadWrite {
		existingWriteGrants = i.GrantedFilesystemWriteGrants()
	} else {
		existingReadRoots = authorizedRoots(i)
	}

	var alreadyAllowed []string
	var missingRaw []string
	var pendingEntries []normalizedEntry
	var pendingCanonical []string
	var pendingRaw []string

	for _, entry := range entries {
		if !entry.exists {
			// Keep the raw requested string for nonexistent paths so unapproved paths do not leak expanded home/config paths.
			missingRaw = append(missingRaw, entry.raw)
			continue
		}
		if mode == FilesystemAccessReadWrite {
			if isPathCoveredByWriteGrants(existingWriteGrants, entry.canonical, entry.kind) {
				alreadyAllowed = append(alreadyAllowed, entry.canonical)
				continue
			}
		} else if isPathWithinAnyRoot(existingReadRoots, entry.canonical) {
			alreadyAllowed = append(alreadyAllowed, entry.canonical)
			continue
		}
		pendingEntries = append(pendingEntries, entry)
		pendingCanonical = append(pendingCanonical, entry.canonical)
		pendingRaw = append(pendingRaw, entry.raw)
	}

	if len(pendingCanonical) == 0 {
		if len(alreadyAllowed) > 0 {
			res := FilesystemPermissionRequestResult{
				Success:      true,
				Access:       mode,
				GrantedPaths: alreadyAllowed,
				DeniedPaths:  missingRaw,
			}
			if mode == FilesystemAccessReadWrite {
				res.GrantedWritePaths = slices.Clone(alreadyAllowed)
			}
			return res
		}
		if len(missingRaw) > 0 {
			return FilesystemPermissionRequestResult{
				Access:      mode,
				DeniedPaths: missingRaw,
				ErrorCode:   FilesystemErrorNotFound,
				ErrMsg:      "requested paths do not exist",
			}
		}
		return FilesystemPermissionRequestResult{Success: true, Access: mode}
	}

	interactive, _ := ctx.Value(permissionInteractionKey{}).(bool)
	if isBackgroundSchedule(ctx) || (i.IsSandboxed() && !interactive) {
		res := FilesystemPermissionRequestResult{
			Access:       mode,
			GrantedPaths: alreadyAllowed,
			DeniedPaths:  append(slices.Clone(missingRaw), pendingRaw...),
			ErrorCode:    FilesystemErrorPermissionDenied,
			ErrMsg:       "filesystem permission requests require user interaction",
		}
		if mode == FilesystemAccessReadWrite {
			res.GrantedWritePaths = slices.Clone(alreadyAllowed)
		}
		return res
	}

	filesystemReview.RLock()
	present := filesystemReview.present
	filesystemReview.RUnlock()
	if present == nil {
		res := FilesystemPermissionRequestResult{
			Access:       mode,
			GrantedPaths: alreadyAllowed,
			DeniedPaths:  append(slices.Clone(missingRaw), pendingRaw...),
			ErrorCode:    FilesystemErrorUnsupported,
			ErrMsg:       "filesystem permission presenter is not available",
		}
		if mode == FilesystemAccessReadWrite {
			res.GrantedWritePaths = slices.Clone(alreadyAllowed)
		}
		return res
	}

	icon := common.ParseWoxImageOrDefault(i.Metadata.Icon, icons.Get(icons.SettingsPlugins))
	req := FilesystemPermissionReviewRequest{
		PluginID:        i.Metadata.Id,
		Name:            i.GetName(ctx),
		Reason:          i.TranslateMetadataText(ctx, common.I18nString(option.Reason)),
		Icon:            i.ConvertIcon(ctx, icon),
		Paths:           pendingCanonical,
		Access:          mode,
		WriteExtensions: i.NormalizedWriteExtensions(),
	}

	filesystemReview.serial.Lock()
	choices, err := present(ctx, req)
	filesystemReview.serial.Unlock()
	if err != nil {
		res := FilesystemPermissionRequestResult{
			Access:       mode,
			GrantedPaths: alreadyAllowed,
			DeniedPaths:  append(slices.Clone(missingRaw), pendingRaw...),
			ErrorCode:    FilesystemErrorIO,
			ErrMsg:       err.Error(),
		}
		if mode == FilesystemAccessReadWrite {
			res.GrantedWritePaths = slices.Clone(alreadyAllowed)
		}
		return res
	}
	if len(choices) != len(pendingCanonical) {
		res := FilesystemPermissionRequestResult{
			Success:      true,
			Access:       mode,
			GrantedPaths: alreadyAllowed,
			DeniedPaths:  append(slices.Clone(missingRaw), pendingRaw...),
		}
		if mode == FilesystemAccessReadWrite {
			res.GrantedWritePaths = slices.Clone(alreadyAllowed)
		}
		return res
	}

	var newlyGrantedPaths []string
	var newlyGrantedWrite []FilesystemWriteGrant
	denied := slices.Clone(missingRaw)
	for idx, entry := range pendingEntries {
		if choices[idx] {
			newlyGrantedPaths = append(newlyGrantedPaths, entry.canonical)
			newlyGrantedWrite = append(newlyGrantedWrite, FilesystemWriteGrant{Path: entry.canonical, Kind: entry.kind})
		} else {
			denied = append(denied, pendingRaw[idx])
		}
	}
	if len(newlyGrantedPaths) > 0 {
		var grantErr error
		if mode == FilesystemAccessReadWrite {
			_, grantErr = i.GrantFilesystemWriteGrants(ctx, newlyGrantedWrite)
		} else {
			_, grantErr = i.GrantFilesystemPaths(ctx, newlyGrantedPaths)
		}
		if grantErr != nil {
			res := FilesystemPermissionRequestResult{
				Access:       mode,
				GrantedPaths: alreadyAllowed,
				DeniedPaths:  append(slices.Clone(missingRaw), pendingRaw...),
				ErrorCode:    FilesystemErrorIO,
				ErrMsg:       grantErr.Error(),
			}
			if mode == FilesystemAccessReadWrite {
				res.GrantedWritePaths = slices.Clone(alreadyAllowed)
			}
			return res
		}
		reloadSettingPlugins(ctx)
	}
	granted := append(slices.Clone(alreadyAllowed), newlyGrantedPaths...)
	res := FilesystemPermissionRequestResult{
		Success:      true,
		Access:       mode,
		GrantedPaths: granted,
		DeniedPaths:  denied,
	}
	if mode == FilesystemAccessReadWrite {
		res.GrantedWritePaths = slices.Clone(granted)
	}
	return res
}

// ListFilesystemPermissions returns setting-configured directories, all custom paths, and write-authorized paths.
func (a *APIImpl) ListFilesystemPermissions(_ context.Context, _ ListFilesystemPermissionsOption) ListFilesystemPermissionsResult {
	i := a.pluginInstance
	if i == nil {
		return ListFilesystemPermissionsResult{ErrMsg: "plugin instance is not initialized"}
	}
	readPaths := i.GrantedFilesystemPaths()
	writeGrants := i.GrantedFilesystemWriteGrants()
	writePaths := i.GrantedFilesystemWritePaths()
	return ListFilesystemPermissionsResult{
		Success:            true,
		SettingDirectories: authorizedDirs(i),
		GrantedPaths:       mergeAndSortPaths(readPaths, writePaths),
		GrantedWritePaths:  writePaths,
		WriteGrants:        writeGrants,
	}
}

// RevokeFilesystemPermission removes user-approved custom paths from this plugin's read and/or write ledgers.
func (a *APIImpl) RevokeFilesystemPermission(ctx context.Context, option RevokeFilesystemPermissionOption) RevokeFilesystemPermissionResult {
	i := a.pluginInstance
	if i == nil {
		return RevokeFilesystemPermissionResult{
			ErrorCode: FilesystemErrorPermissionDenied,
			ErrMsg:    "plugin instance is not initialized",
		}
	}
	mode := FilesystemAccessMode(strings.ToLower(strings.TrimSpace(string(option.Access))))
	if mode != "" && mode != FilesystemAccessRead && mode != FilesystemAccessReadWrite {
		return RevokeFilesystemPermissionResult{
			ErrorCode: FilesystemErrorInvalidArgument,
			ErrMsg:    fmt.Sprintf("unsupported filesystem access mode %q", option.Access),
		}
	}

	if mode == "" || mode == FilesystemAccessRead {
		if _, err := i.RevokeFilesystemPaths(ctx, option.Paths); err != nil {
			return RevokeFilesystemPermissionResult{ErrorCode: FilesystemErrorIO, ErrMsg: err.Error()}
		}
	}
	if mode == "" || mode == FilesystemAccessReadWrite {
		if _, err := i.RevokeFilesystemWritePaths(ctx, option.Paths); err != nil {
			return RevokeFilesystemPermissionResult{ErrorCode: FilesystemErrorIO, ErrMsg: err.Error()}
		}
	}

	reloadSettingPlugins(ctx)
	readPaths := i.GrantedFilesystemPaths()
	writeGrants := i.GrantedFilesystemWriteGrants()
	writePaths := i.GrantedFilesystemWritePaths()
	return RevokeFilesystemPermissionResult{
		Success:           true,
		GrantedPaths:      mergeAndSortPaths(readPaths, writePaths),
		GrantedWritePaths: writePaths,
		WriteGrants:       writeGrants,
	}
}
