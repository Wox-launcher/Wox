package plugin

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"wox/setting/definition"
	"wox/util"
	"wox/util/shell"
)

const (
	maxListDirEntries       = 10000
	defaultReadFileMaxBytes = 1 << 20 // 1 MiB
	hardReadFileMaxBytes    = 4 << 20 // 4 MiB
)

// ListDirOption specifies a directory to list within the plugin's user-configured folders.
type ListDirOption struct {
	Path string `json:"Path"`
}

// DirEntry describes a single entry returned by ListDir.
type DirEntry struct {
	Name        string `json:"Name"`
	Path        string `json:"Path"`
	IsDir       bool   `json:"IsDir"`
	IsSymlink   bool   `json:"IsSymlink"`
	Size        int64  `json:"Size"`
	ModTimeUnix int64  `json:"ModTimeUnix"`
}

// ListDirResult contains the directory entries returned by ListDir.
type ListDirResult struct {
	Success   bool       `json:"Success"`
	Path      string     `json:"Path,omitempty"`
	Entries   []DirEntry `json:"Entries,omitempty"`
	Truncated bool       `json:"Truncated,omitempty"`
	ErrMsg    string     `json:"ErrMsg,omitempty"`
}

// StatPathOption specifies a filesystem path to inspect.
type StatPathOption struct {
	Path string `json:"Path"`
}

// StatPathResult reports existence and metadata for a path inside an authorized directory.
type StatPathResult struct {
	Success          bool   `json:"Success"`
	Exists           bool   `json:"Exists"`
	Path             string `json:"Path,omitempty"`
	IsDir            bool   `json:"IsDir,omitempty"`
	IsSymlink        bool   `json:"IsSymlink,omitempty"`
	Size             int64  `json:"Size,omitempty"`
	ModTimeUnix      int64  `json:"ModTimeUnix,omitempty"`
	ModTimeUnixMilli int64  `json:"ModTimeUnixMilli,omitempty"`
	ErrMsg           string `json:"ErrMsg,omitempty"`
}

// ReadFileOption configures a bounded file read inside an authorized directory.
type ReadFileOption struct {
	Path      string `json:"Path"`
	Offset    int64  `json:"Offset,omitempty"`
	MaxBytes  int    `json:"MaxBytes,omitempty"`
	TailBytes int    `json:"TailBytes,omitempty"`
	Binary    bool   `json:"Binary,omitempty"`
}

// ReadFileResult returns file contents as UTF-8 text or base64 when Binary is true.
type ReadFileResult struct {
	Success          bool   `json:"Success"`
	Data             string `json:"Data,omitempty"`
	DataBase64       string `json:"DataBase64,omitempty"`
	Size             int64  `json:"Size,omitempty"`
	NextOffset       int64  `json:"NextOffset,omitempty"`
	EOF              bool   `json:"EOF,omitempty"`
	Version          string `json:"Version,omitempty"`
	ModTimeUnix      int64  `json:"ModTimeUnix,omitempty"`
	ModTimeUnixMilli int64  `json:"ModTimeUnixMilli,omitempty"`
	Truncated        bool   `json:"Truncated,omitempty"`
	ErrMsg           string `json:"ErrMsg,omitempty"`
}

// OpenFolderOption requests opening an authorized directory in the file manager or an allowlisted editor.
type OpenFolderOption struct {
	Path string `json:"Path"`
	App  string `json:"App,omitempty"`
}

// OpenFolderResult reports whether the folder launch succeeded.
type OpenFolderResult struct {
	Success bool   `json:"Success"`
	ErrMsg  string `json:"ErrMsg,omitempty"`
}

// AuthorizedDirectories returns the canonicalized directories currently authorized for this plugin
// via user-configured dirPath settings.
func (i *Instance) AuthorizedDirectories() []string {
	return authorizedDirs(i)
}

// expandFilesystemPath expands leading $CONFIG_DIR or ~ tokens and requires an absolute path.
func expandFilesystemPath(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("path is required")
	}

	var expanded string
	if trimmed == "$CONFIG_DIR" || strings.HasPrefix(trimmed, "$CONFIG_DIR/") || strings.HasPrefix(trimmed, `$CONFIG_DIR\`) {
		configDir, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		rest := strings.TrimPrefix(trimmed, "$CONFIG_DIR")
		rest = strings.TrimLeft(rest, `/\`)
		if rest == "" {
			expanded = configDir
		} else {
			expanded = filepath.Join(configDir, filepath.FromSlash(strings.ReplaceAll(rest, `\`, "/")))
		}
	} else {
		var err error
		expanded, err = util.ExpandHomeDir(trimmed)
		if err != nil {
			return "", err
		}
	}

	if !filepath.IsAbs(expanded) {
		return "", fmt.Errorf("path must be absolute")
	}
	return filepath.Clean(expanded), nil
}

// authorizedDirs collects existing, canonicalized directories explicitly persisted by the user
// in this plugin's dirPath or table dirPath settings (never from plugin.json DefaultValue).
func authorizedDirs(instance *Instance) []string {
	if instance == nil || instance.Setting == nil {
		return nil
	}
	platformSuffix := "@" + util.GetCurrentPlatform()
	seen := make(map[string]bool)
	var roots []string

	addCandidate := func(raw string) {
		absPath, err := expandFilesystemPath(raw)
		if err != nil {
			return
		}
		realPath, err := filepath.EvalSymlinks(absPath)
		if err != nil {
			return
		}
		info, err := os.Stat(realPath)
		if err != nil || !info.IsDir() {
			return
		}
		if !seen[realPath] {
			seen[realPath] = true
			roots = append(roots, realPath)
		}
	}

	readStored := func(key string) (string, bool) {
		if key == "" {
			return "", false
		}
		if val, ok := instance.Setting.GetStored(key + platformSuffix); ok {
			return val, true
		}
		return instance.Setting.GetStored(key)
	}

	for _, def := range instance.Metadata.SettingDefinitions {
		if def.Value == nil {
			continue
		}
		switch def.Type {
		case definition.PluginSettingDefinitionTypeDirPath:
			if val, ok := readStored(def.Value.GetKey()); ok {
				addCandidate(val)
			}
		case definition.PluginSettingDefinitionTypeTable:
			table, ok := def.Value.(*definition.PluginSettingValueTable)
			if !ok {
				continue
			}
			var dirCols []string
			for _, col := range table.Columns {
				if col.Type == definition.PluginSettingValueTableColumnTypeDirPath {
					dirCols = append(dirCols, col.Key)
				}
			}
			if len(dirCols) == 0 {
				continue
			}
			val, ok := readStored(table.GetKey())
			if !ok || strings.TrimSpace(val) == "" {
				continue
			}
			var rows []map[string]any
			if err := json.Unmarshal([]byte(val), &rows); err != nil {
				continue
			}
			disabledField := strings.TrimSpace(table.HotkeyDisabledField)
			if disabledField == "" {
				disabledField = "disabled"
			}
			for _, row := range rows {
				if isTruthySettingFlag(row[disabledField]) || (disabledField != "disabled" && isTruthySettingFlag(row["disabled"])) {
					continue
				}
				for _, colKey := range dirCols {
					if raw, ok := row[colKey].(string); ok {
						addCandidate(raw)
					}
				}
			}
		}
	}

	return roots
}

func isTruthySettingFlag(raw any) bool {
	switch v := raw.(type) {
	case bool:
		return v
	case string:
		return strings.EqualFold(strings.TrimSpace(v), "true")
	default:
		return false
	}
}

// authorizedRoots combines user-configured Settings directories with runtime-granted read and write paths.
func authorizedRoots(instance *Instance) []string {
	dirs := authorizedDirs(instance)
	if instance == nil {
		return dirs
	}
	grants := append(instance.GrantedFilesystemPaths(), instance.GrantedFilesystemWritePaths()...)
	if len(grants) == 0 {
		return dirs
	}
	seen := make(map[string]bool, len(dirs)+len(grants))
	roots := make([]string, 0, len(dirs)+len(grants))
	for _, d := range dirs {
		if !seen[d] {
			seen[d] = true
			roots = append(roots, d)
		}
	}
	for _, g := range grants {
		expanded, err := expandFilesystemPath(g)
		if err != nil {
			continue
		}
		realPath, err := filepath.EvalSymlinks(expanded)
		if err != nil {
			continue
		}
		if !seen[realPath] {
			seen[realPath] = true
			roots = append(roots, realPath)
		}
	}
	return roots
}

func isPathWithinAnyRoot(roots []string, target string) bool {
	for _, root := range roots {
		rel, err := filepath.Rel(root, target)
		if err != nil {
			continue
		}
		if rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
			return true
		}
	}
	return false
}

// resolveAuthorizedPath canonicalizes rawPath and enforces root confinement when enforceRoots is true.
// For missing targets, it resolves the nearest existing ancestor so unauthorized missing paths still
// return permission denied instead of leaking existence.
func resolveAuthorizedPath(roots []string, rawPath string, enforceRoots bool, allowNotExist bool) (realPath string, cleanedPath string, exists bool, err error) {
	if enforceRoots && len(roots) == 0 {
		if strings.TrimSpace(rawPath) == "" {
			return "", "", false, fmt.Errorf("path is required")
		}
		return "", "", false, fmt.Errorf("permission denied: no authorized directories configured in plugin settings")
	}

	cleaned, err := expandFilesystemPath(rawPath)
	if err != nil {
		return "", "", false, err
	}

	realTarget, evalErr := filepath.EvalSymlinks(cleaned)
	if evalErr == nil {
		if enforceRoots && !isPathWithinAnyRoot(roots, realTarget) {
			return "", cleaned, true, fmt.Errorf("permission denied: path is outside authorized directories")
		}
		return realTarget, cleaned, true, nil
	}
	if !os.IsNotExist(evalErr) {
		return "", cleaned, false, evalErr
	}

	// Walk up to the nearest existing ancestor so symlinked parents and root boundaries are still checked.
	cursor := cleaned
	var tail []string
	for {
		parent := filepath.Dir(cursor)
		tail = append([]string{filepath.Base(cursor)}, tail...)
		if parent == cursor {
			return "", cleaned, false, fmt.Errorf("permission denied: path is outside authorized directories")
		}
		if realParent, parentErr := filepath.EvalSymlinks(parent); parentErr == nil {
			candidate := filepath.Join(append([]string{realParent}, tail...)...)
			if enforceRoots && !isPathWithinAnyRoot(roots, candidate) {
				return "", cleaned, false, fmt.Errorf("permission denied: path is outside authorized directories")
			}
			if allowNotExist {
				return candidate, cleaned, false, nil
			}
			return "", cleaned, false, evalErr
		} else if !os.IsNotExist(parentErr) {
			return "", cleaned, false, parentErr
		}
		cursor = parent
	}
}

// ListDir lists entries of a directory inside this plugin's user-configured directories.
func (a *APIImpl) ListDir(ctx context.Context, option ListDirOption) ListDirResult {
	if a.pluginInstance == nil {
		return ListDirResult{ErrMsg: "plugin instance is not initialized"}
	}
	if !a.pluginInstance.HasCapability(PluginCapabilityFilesystemRead) {
		return ListDirResult{ErrMsg: "permission denied: filesystem_read capability not declared"}
	}

	enforceRoots := a.pluginInstance.IsSandboxed() && !a.pluginInstance.IsSystemPlugin
	var roots []string
	if enforceRoots {
		roots = authorizedRoots(a.pluginInstance)
	}
	realDir, _, _, err := resolveAuthorizedPath(roots, option.Path, enforceRoots, false)
	if err != nil {
		return ListDirResult{ErrMsg: err.Error()}
	}

	dirInfo, err := os.Stat(realDir)
	if err != nil {
		return ListDirResult{ErrMsg: err.Error()}
	}
	if !dirInfo.IsDir() {
		return ListDirResult{ErrMsg: "path is not a directory"}
	}

	dirEntries, err := os.ReadDir(realDir)
	if err != nil {
		return ListDirResult{ErrMsg: err.Error()}
	}

	truncated := false
	if len(dirEntries) > maxListDirEntries {
		dirEntries = dirEntries[:maxListDirEntries]
		truncated = true
	}

	entries := make([]DirEntry, 0, len(dirEntries))
	for _, entry := range dirEntries {
		isSymlink := entry.Type()&os.ModeSymlink != 0
		var size int64
		var modTimeUnix int64
		isDir := entry.IsDir()
		if info, infoErr := entry.Info(); infoErr == nil {
			size = info.Size()
			modTimeUnix = info.ModTime().Unix()
		}
		entries = append(entries, DirEntry{
			Name:        entry.Name(),
			Path:        filepath.Join(realDir, entry.Name()),
			IsDir:       isDir,
			IsSymlink:   isSymlink,
			Size:        size,
			ModTimeUnix: modTimeUnix,
		})
	}

	return ListDirResult{
		Success:   true,
		Path:      realDir,
		Entries:   entries,
		Truncated: truncated,
	}
}

type transientReadPathsContextKey struct{}

// WithTransientReadPaths grants temporary read access to specific paths (for example from a
// user selection or injected ResultAction payload) for the duration of the context.
func WithTransientReadPaths(ctx context.Context, paths []string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	existing := transientReadPaths(ctx)
	seen := make(map[string]struct{}, len(existing)+len(paths))
	merged := make([]string, 0, len(existing)+len(paths))
	for _, p := range existing {
		seen[p] = struct{}{}
		merged = append(merged, p)
	}
	for _, raw := range paths {
		cleaned, err := expandFilesystemPath(raw)
		if err != nil {
			continue
		}
		if realPath, evalErr := filepath.EvalSymlinks(cleaned); evalErr == nil {
			cleaned = realPath
		}
		if _, ok := seen[cleaned]; ok {
			continue
		}
		seen[cleaned] = struct{}{}
		merged = append(merged, cleaned)
	}
	if len(merged) == 0 {
		return ctx
	}
	return context.WithValue(ctx, transientReadPathsContextKey{}, merged)
}

func transientReadPaths(ctx context.Context) []string {
	if ctx == nil {
		return nil
	}
	paths, _ := ctx.Value(transientReadPathsContextKey{}).([]string)
	return paths
}

// resolveAuthorizedReadPath authorizes a readable path against transient user-selection paths
// or, when filesystem_read is declared, the plugin's user-configured directories.
func resolveAuthorizedReadPath(ctx context.Context, instance *Instance, rawPath string) (string, os.FileInfo, error) {
	if instance == nil {
		return "", nil, fmt.Errorf("plugin instance is not initialized")
	}
	enforceRoots := instance.IsSandboxed() && !instance.IsSystemPlugin
	if !enforceRoots {
		realPath, _, _, err := resolveAuthorizedPath(nil, rawPath, false, false)
		if err != nil {
			return "", nil, err
		}
		info, err := os.Stat(realPath)
		if err != nil {
			return "", nil, err
		}
		return realPath, info, nil
	}

	transient := transientReadPaths(ctx)
	if len(transient) > 0 {
		if realPath, _, _, err := resolveAuthorizedPath(transient, rawPath, true, false); err == nil {
			if info, statErr := os.Stat(realPath); statErr == nil {
				return realPath, info, nil
			}
		}
	}

	if !instance.HasCapability(PluginCapabilityFilesystemRead) {
		return "", nil, fmt.Errorf("permission denied: filesystem_read capability not declared")
	}
	roots := authorizedRoots(instance)
	realPath, _, _, err := resolveAuthorizedPath(roots, rawPath, true, false)
	if err != nil {
		return "", nil, err
	}
	info, err := os.Stat(realPath)
	if err != nil {
		return "", nil, err
	}
	return realPath, info, nil
}

// StatPath returns metadata for a path inside this plugin's user-configured directories or transient selection.
func (a *APIImpl) StatPath(ctx context.Context, option StatPathOption) StatPathResult {
	if a.pluginInstance == nil {
		return StatPathResult{ErrMsg: "plugin instance is not initialized"}
	}
	enforceRoots := a.pluginInstance.IsSandboxed() && !a.pluginInstance.IsSystemPlugin
	transient := transientReadPaths(ctx)
	hasCap := a.pluginInstance.HasCapability(PluginCapabilityFilesystemRead)
	if enforceRoots && !hasCap && len(transient) == 0 {
		return StatPathResult{ErrMsg: "permission denied: filesystem_read capability not declared"}
	}

	var roots []string
	if enforceRoots {
		if hasCap {
			roots = append(roots, authorizedRoots(a.pluginInstance)...)
		}
		roots = append(roots, transient...)
	}
	realPath, cleanedPath, exists, err := resolveAuthorizedPath(roots, option.Path, enforceRoots, true)
	if err != nil {
		return StatPathResult{ErrMsg: err.Error()}
	}
	if !exists {
		return StatPathResult{
			Success: true,
			Exists:  false,
			Path:    realPath,
		}
	}

	info, err := os.Stat(realPath)
	if err != nil {
		if os.IsNotExist(err) {
			return StatPathResult{Success: true, Exists: false, Path: realPath}
		}
		return StatPathResult{ErrMsg: err.Error()}
	}
	isSymlink := false
	if linfo, lerr := os.Lstat(cleanedPath); lerr == nil {
		isSymlink = linfo.Mode()&os.ModeSymlink != 0
	}

	return StatPathResult{
		Success:          true,
		Exists:           true,
		Path:             realPath,
		IsDir:            info.IsDir(),
		IsSymlink:        isSymlink,
		Size:             info.Size(),
		ModTimeUnix:      info.ModTime().Unix(),
		ModTimeUnixMilli: info.ModTime().UnixMilli(),
	}
}

// ReadFile reads a bounded regular file inside this plugin's user-configured directories or transient selection.
func (a *APIImpl) ReadFile(ctx context.Context, option ReadFileOption) ReadFileResult {
	if option.Offset < 0 {
		return ReadFileResult{ErrMsg: "Offset must not be negative"}
	}
	if option.Offset > 0 && option.TailBytes > 0 {
		return ReadFileResult{ErrMsg: "Offset and TailBytes cannot be used together"}
	}
	realPath, info, err := resolveAuthorizedReadPath(ctx, a.pluginInstance, option.Path)
	if err != nil {
		return ReadFileResult{ErrMsg: err.Error()}
	}
	if !info.Mode().IsRegular() {
		return ReadFileResult{ErrMsg: "path is not a regular file"}
	}

	f, err := os.Open(realPath)
	if err != nil {
		return ReadFileResult{ErrMsg: err.Error()}
	}
	defer f.Close()

	var buf []byte
	truncated := false
	nextOffset := info.Size()
	eof := true
	if option.TailBytes > 0 {
		tail := option.TailBytes
		if tail > hardReadFileMaxBytes {
			tail = hardReadFileMaxBytes
		}
		if info.Size() > int64(tail) {
			if _, seekErr := f.Seek(info.Size()-int64(tail), io.SeekStart); seekErr != nil {
				return ReadFileResult{ErrMsg: seekErr.Error()}
			}
			truncated = true
		}
		buf, err = io.ReadAll(io.LimitReader(f, int64(tail)))
		if err != nil {
			return ReadFileResult{ErrMsg: err.Error()}
		}
	} else if option.Offset >= info.Size() {
		// Reading at or past EOF returns an empty chunk with EOF set rather than an error.
		buf = nil
		nextOffset = info.Size()
		eof = true
	} else {
		if option.Offset > 0 {
			if _, seekErr := f.Seek(option.Offset, io.SeekStart); seekErr != nil {
				return ReadFileResult{ErrMsg: seekErr.Error()}
			}
		}
		limit := option.MaxBytes
		if limit <= 0 {
			limit = defaultReadFileMaxBytes
		}
		if limit > hardReadFileMaxBytes {
			limit = hardReadFileMaxBytes
		}
		buf, err = io.ReadAll(io.LimitReader(f, int64(limit)+1))
		if err != nil {
			return ReadFileResult{ErrMsg: err.Error()}
		}
		if len(buf) > limit {
			buf = buf[:limit]
			truncated = true
		}
		nextOffset = option.Offset + int64(len(buf))
		eof = !truncated
	}

	res := ReadFileResult{
		Success:          true,
		Size:             info.Size(),
		NextOffset:       nextOffset,
		EOF:              eof,
		ModTimeUnix:      info.ModTime().Unix(),
		ModTimeUnixMilli: info.ModTime().UnixMilli(),
		Truncated:        truncated,
	}
	// Only emit a Version token for complete reads starting at byte 0 so callers cannot mistake a chunk for the whole file.
	if !truncated && option.TailBytes == 0 && option.Offset == 0 {
		sum := sha256.Sum256(buf)
		res.Version = "sha256:" + hex.EncodeToString(sum[:])
	}
	if option.Binary {
		res.DataBase64 = base64.StdEncoding.EncodeToString(buf)
	} else {
		res.Data = string(buf)
	}
	return res
}

// OpenFolder opens an authorized directory in the system file manager or an allowlisted editor.
func (a *APIImpl) OpenFolder(ctx context.Context, option OpenFolderOption) OpenFolderResult {
	if a.pluginInstance == nil {
		return OpenFolderResult{ErrMsg: "plugin instance is not initialized"}
	}
	if !a.pluginInstance.HasCapability(PluginCapabilityOpenFolder) {
		return OpenFolderResult{ErrMsg: "permission denied: open_folder capability not declared"}
	}

	enforceRoots := a.pluginInstance.IsSandboxed() && !a.pluginInstance.IsSystemPlugin
	var roots []string
	if enforceRoots {
		roots = authorizedRoots(a.pluginInstance)
	}
	realDir, _, _, err := resolveAuthorizedPath(roots, option.Path, enforceRoots, false)
	if err != nil {
		return OpenFolderResult{ErrMsg: err.Error()}
	}

	info, err := os.Stat(realDir)
	if err != nil {
		return OpenFolderResult{ErrMsg: err.Error()}
	}
	if !info.IsDir() {
		return OpenFolderResult{ErrMsg: "path is not a directory"}
	}

	rawApp := strings.TrimSpace(option.App)
	if rawApp == "" {
		if err := shell.Open(realDir); err != nil {
			return OpenFolderResult{ErrMsg: err.Error()}
		}
		return OpenFolderResult{Success: true}
	}

	app, ok := shell.NormalizeFolderApp(rawApp)
	if !ok {
		return OpenFolderResult{ErrMsg: fmt.Sprintf("unsupported folder app %q", rawApp)}
	}
	if err := shell.OpenFolderWithApp(app, realDir); err != nil {
		return OpenFolderResult{ErrMsg: err.Error()}
	}
	return OpenFolderResult{Success: true}
}
