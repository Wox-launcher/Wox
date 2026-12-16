package plugin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unicode"

	"wox/util"
	"wox/util/trash"
)

const hardWriteFileMaxBytes = 4 << 20 // 4 MiB

// moveToTrashFunc is overridable in tests so DeletePath tests can verify trash vs unsupported fallback without touching the real Trash.
var moveToTrashFunc = trash.MoveToTrash

// WriteFileOption configures an atomic bounded file write inside a write-authorized directory.
// Data and DataBase64 are pointers so missing fields fail validation instead of silently truncating files.
type WriteFileOption struct {
	Path            string  `json:"Path"`
	Data            *string `json:"Data,omitempty"`
	DataBase64      *string `json:"DataBase64,omitempty"`
	CreateParents   bool    `json:"CreateParents,omitempty"`
	CreateOnly      bool    `json:"CreateOnly,omitempty"`
	ExpectedVersion string  `json:"ExpectedVersion,omitempty"`
}

// WriteFileResult reports the persisted path, size, content version, timestamps, or conflict status.
type WriteFileResult struct {
	Success          bool                `json:"Success"`
	Path             string              `json:"Path,omitempty"`
	Size             int64               `json:"Size,omitempty"`
	Version          string              `json:"Version,omitempty"`
	ModTimeUnix      int64               `json:"ModTimeUnix,omitempty"`
	ModTimeUnixMilli int64               `json:"ModTimeUnixMilli,omitempty"`
	Conflict         bool                `json:"Conflict,omitempty"`
	ErrorCode        FilesystemErrorCode `json:"ErrorCode,omitempty"`
	ErrMsg           string              `json:"ErrMsg,omitempty"`
}

// CreateDirOption creates a directory (and missing parents when Recursive is true) inside a write-authorized directory.
type CreateDirOption struct {
	Path      string `json:"Path"`
	Recursive bool   `json:"Recursive,omitempty"`
}

// CreateDirResult reports whether the directory exists after creation.
type CreateDirResult struct {
	Success   bool                `json:"Success"`
	Path      string              `json:"Path,omitempty"`
	Created   bool                `json:"Created,omitempty"`
	ErrorCode FilesystemErrorCode `json:"ErrorCode,omitempty"`
	ErrMsg    string              `json:"ErrMsg,omitempty"`
}

// MovePathOption moves or renames a regular file within the same write-authorized directory.
type MovePathOption struct {
	SourcePath    string `json:"SourcePath"`
	DestPath      string `json:"DestPath"`
	Overwrite     bool   `json:"Overwrite,omitempty"`
	CreateParents bool   `json:"CreateParents,omitempty"`
}

// MovePathResult reports the resulting canonical path after move/rename.
type MovePathResult struct {
	Success   bool                `json:"Success"`
	Path      string              `json:"Path,omitempty"`
	ErrorCode FilesystemErrorCode `json:"ErrorCode,omitempty"`
	ErrMsg    string              `json:"ErrMsg,omitempty"`
}

// DeletePathOption removes a file or directory inside a write-authorized directory, preferring system Trash.
type DeletePathOption struct {
	Path string `json:"Path"`
}

// DeletePathResult reports whether the target was moved to Trash or permanently deleted when Trash is unsupported.
type DeletePathResult struct {
	Success   bool                `json:"Success"`
	Path      string              `json:"Path,omitempty"`
	Trashed   bool                `json:"Trashed,omitempty"`
	ErrorCode FilesystemErrorCode `json:"ErrorCode,omitempty"`
	ErrMsg    string              `json:"ErrMsg,omitempty"`
}

type fsPathLockEntry struct {
	mu   sync.Mutex
	refs int
}

var fsWritePathLocks = util.NewHashMap[string, *fsPathLockEntry]()

// lockFSWritePaths acquires per-path mutexes in deterministic sorted order to prevent deadlocks across MovePath/WriteFile/DeletePath.
func lockFSWritePaths(paths ...string) func() {
	keys := make([]string, 0, len(paths))
	seen := make(map[string]struct{}, len(paths))
	for _, p := range paths {
		key := filesystemPathKey(filepath.Clean(p))
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		keys = append(keys, key)
	}
	sort.Strings(keys)

	entries := make([]*fsPathLockEntry, 0, len(keys))
	for _, key := range keys {
		var entry *fsPathLockEntry
		fsWritePathLocks.Compute(key, func(existing *fsPathLockEntry, found bool) (*fsPathLockEntry, bool) {
			if found && existing != nil {
				existing.refs++
				entry = existing
				return existing, true
			}
			entry = &fsPathLockEntry{refs: 1}
			return entry, true
		})
		entry.mu.Lock()
		entries = append(entries, entry)
	}

	return func() {
		for idx := len(entries) - 1; idx >= 0; idx-- {
			key := keys[idx]
			entry := entries[idx]
			entry.mu.Unlock()
			fsWritePathLocks.Compute(key, func(cur *fsPathLockEntry, found bool) (*fsPathLockEntry, bool) {
				if !found || cur == nil {
					return nil, false
				}
				cur.refs--
				if cur.refs <= 0 {
					return nil, false
				}
				return cur, true
			})
		}
	}
}

var windowsReservedDeviceNames = map[string]struct{}{
	"CON": {}, "PRN": {}, "AUX": {}, "NUL": {},
	"COM1": {}, "COM2": {}, "COM3": {}, "COM4": {}, "COM5": {}, "COM6": {}, "COM7": {}, "COM8": {}, "COM9": {},
	"LPT1": {}, "LPT2": {}, "LPT3": {}, "LPT4": {}, "LPT5": {}, "LPT6": {}, "LPT7": {}, "LPT8": {}, "LPT9": {},
}

func validateRelativeWritePath(rel string) error {
	if rel == "" || rel == "." || rel == ".." || filepath.IsAbs(rel) {
		return fmt.Errorf("invalid relative path %q", rel)
	}
	segments := strings.Split(filepath.ToSlash(rel), "/")
	for _, seg := range segments {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("invalid path segment %q", seg)
		}
		if strings.HasPrefix(seg, ".") {
			return fmt.Errorf("hidden path segments are not allowed: %q", seg)
		}
		if strings.ContainsRune(seg, ':') {
			return fmt.Errorf("invalid character ':' in path segment %q", seg)
		}
		last := seg[len(seg)-1]
		if last == '.' || unicode.IsSpace(rune(last)) {
			return fmt.Errorf("path segment %q cannot end with '.' or whitespace", seg)
		}
		for _, r := range seg {
			if r == 0 || r < 0x20 {
				return fmt.Errorf("path segment %q contains control characters", seg)
			}
		}
		base := seg
		if dot := strings.IndexByte(base, '.'); dot >= 0 {
			base = base[:dot]
		}
		if _, reserved := windowsReservedDeviceNames[strings.ToUpper(base)]; reserved {
			return fmt.Errorf("reserved device name %q is not allowed", seg)
		}
	}
	return nil
}

type authorizedWriteTarget struct {
	Grant    FilesystemWriteGrant
	Root     *os.Root
	RelPath  string
	FullPath string
	Info     os.FileInfo
}

func (t *authorizedWriteTarget) Close() {
	if t != nil && t.Root != nil {
		_ = t.Root.Close()
		t.Root = nil
	}
}

func matchWriteGrant(grants []FilesystemWriteGrant, cleaned string) (FilesystemWriteGrant, bool) {
	var best FilesystemWriteGrant
	matched := false
	for _, g := range grants {
		switch g.Kind {
		case FilesystemGrantFile:
			if sameFilesystemPath(g.Path, cleaned) {
				if !matched || len(g.Path) >= len(best.Path) {
					best = g
					matched = true
				}
			}
		case FilesystemGrantDirectory:
			if pathMatchesOrInside(cleaned, g.Path) {
				if !matched || len(g.Path) > len(best.Path) {
					best = g
					matched = true
				}
			}
		}
	}
	return best, matched
}

func expandWriteFilesystemPath(raw string) (string, error) {
	if raw != strings.TrimSpace(raw) {
		return "", fmt.Errorf("path cannot have leading or trailing whitespace")
	}
	return expandFilesystemPath(raw)
}

// resolveAuthorizedWriteTarget enforces capability, write-grant matching, protected path checks,
// root identity verification, and strict non-symlink/non-special-file confinement under os.OpenRoot.
func resolveAuthorizedWriteTarget(instance *Instance, rawPath string, allowRootSelf bool) (*authorizedWriteTarget, FilesystemErrorCode, error) {
	if instance == nil {
		return nil, FilesystemErrorPermissionDenied, fmt.Errorf("plugin instance is not initialized")
	}
	if !instance.HasCapability(PluginCapabilityFilesystemWrite) {
		return nil, FilesystemErrorPermissionDenied, fmt.Errorf("permission denied: filesystem_write capability not declared")
	}

	cleaned, err := expandWriteFilesystemPath(rawPath)
	if err != nil {
		return nil, FilesystemErrorInvalidPath, err
	}

	var (
		grant   FilesystemWriteGrant
		openDir string
		relPath string
	)

	enforceRoots := instance.IsSandboxed() && !instance.IsSystemPlugin
	if enforceRoots {
		grants := instance.GrantedFilesystemWriteGrants()
		if len(grants) == 0 {
			return nil, FilesystemErrorPermissionDenied, fmt.Errorf("permission denied: no write-authorized directories or files")
		}
		var ok bool
		grant, ok = matchWriteGrant(grants, cleaned)
		if !ok {
			return nil, FilesystemErrorPermissionDenied, fmt.Errorf("permission denied: path is outside write-authorized directories")
		}
		if isProtectedWritePath(grant.Path) || isProtectedWritePath(cleaned) {
			return nil, FilesystemErrorProtectedPath, fmt.Errorf("permission denied: path is protected by security policy")
		}

		// Verify the granted root itself has not been replaced by a symlink or wrong type.
		grantLstat, lstatErr := os.Lstat(grant.Path)
		if lstatErr != nil && !os.IsNotExist(lstatErr) {
			return nil, classifyFSError(lstatErr), lstatErr
		}
		if lstatErr == nil {
			if grantLstat.Mode()&os.ModeSymlink != 0 {
				return nil, FilesystemErrorInvalidPath, fmt.Errorf("permission denied: write grant root is a symlink")
			}
			if grant.Kind == FilesystemGrantDirectory && !grantLstat.IsDir() {
				return nil, FilesystemErrorPermissionDenied, fmt.Errorf("permission denied: directory grant target is no longer a directory")
			}
			if grant.Kind == FilesystemGrantFile && grantLstat.IsDir() {
				return nil, FilesystemErrorPermissionDenied, fmt.Errorf("permission denied: file grant target cannot escalate to a directory")
			}
			if grant.Kind == FilesystemGrantFile && !grantLstat.Mode().IsRegular() {
				return nil, FilesystemErrorInvalidPath, fmt.Errorf("permission denied: file grant target is not a regular file")
			}
		} else if grant.Kind == FilesystemGrantDirectory {
			return nil, FilesystemErrorNotFound, lstatErr
		}

		if grant.Kind == FilesystemGrantFile {
			openDir = filepath.Dir(grant.Path)
			relPath = filepath.Base(grant.Path)
			if err := validateRelativeWritePath(relPath); err != nil {
				return nil, FilesystemErrorInvalidPath, err
			}
		} else {
			rel, relErr := filepath.Rel(grant.Path, cleaned)
			if relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return nil, FilesystemErrorPermissionDenied, fmt.Errorf("permission denied: path is outside write-authorized directory")
			}
			if rel == "." {
				if !allowRootSelf {
					return nil, FilesystemErrorPermissionDenied, fmt.Errorf("permission denied: cannot modify or delete the authorized root directory itself")
				}
			} else if err := validateRelativeWritePath(rel); err != nil {
				code := FilesystemErrorInvalidPath
				if strings.Contains(err.Error(), "hidden path segments") {
					code = FilesystemErrorProtectedPath
				}
				return nil, code, err
			}
			openDir = grant.Path
			relPath = rel
		}
	} else {
		openDir = filepath.Dir(cleaned)
		relPath = filepath.Base(cleaned)
		grant = FilesystemWriteGrant{Path: openDir, Kind: FilesystemGrantDirectory}
	}

	dirLstat, dirLstatErr := os.Lstat(openDir)
	if dirLstatErr != nil {
		return nil, classifyFSError(dirLstatErr), dirLstatErr
	}
	if dirLstat.Mode()&os.ModeSymlink != 0 || !dirLstat.IsDir() {
		return nil, FilesystemErrorInvalidPath, fmt.Errorf("write root %q is not a real directory", openDir)
	}
	if enforceRoots {
		realOpenDir, evalErr := filepath.EvalSymlinks(openDir)
		if evalErr != nil {
			return nil, classifyFSError(evalErr), evalErr
		}
		if !sameFilesystemPath(realOpenDir, openDir) {
			return nil, FilesystemErrorInvalidPath, fmt.Errorf("write root %q has a symlinked ancestor", openDir)
		}
		if isProtectedWritePath(realOpenDir) {
			return nil, FilesystemErrorProtectedPath, fmt.Errorf("permission denied: path is protected by security policy")
		}
	}

	root, openErr := os.OpenRoot(openDir)
	if openErr != nil {
		return nil, classifyFSError(openErr), openErr
	}

	// Verify OpenRoot resolved the exact directory inode we lstat'd to prevent root-swap races.
	rootStat, rootStatErr := root.Stat(".")
	if rootStatErr != nil || !os.SameFile(dirLstat, rootStat) {
		_ = root.Close()
		if rootStatErr != nil {
			return nil, classifyFSError(rootStatErr), rootStatErr
		}
		return nil, FilesystemErrorInvalidPath, fmt.Errorf("write root identity changed during open")
	}

	var targetInfo os.FileInfo
	if relPath != "." {
		segments := strings.Split(filepath.ToSlash(relPath), "/")
		prefix := ""
		for idx, seg := range segments {
			if prefix == "" {
				prefix = seg
			} else {
				prefix = prefix + "/" + seg
			}
			info, segErr := root.Lstat(filepath.FromSlash(prefix))
			if segErr != nil {
				if os.IsNotExist(segErr) {
					break
				}
				_ = root.Close()
				return nil, classifyFSError(segErr), segErr
			}
			if info.Mode()&os.ModeSymlink != 0 {
				_ = root.Close()
				return nil, FilesystemErrorInvalidPath, fmt.Errorf("symlinks are not allowed in write paths")
			}
			isLast := idx == len(segments)-1
			if !isLast {
				if !info.IsDir() {
					_ = root.Close()
					return nil, FilesystemErrorInvalidPath, fmt.Errorf("parent path %q is not a directory", prefix)
				}
			} else {
				if !info.IsDir() && !info.Mode().IsRegular() {
					_ = root.Close()
					return nil, FilesystemErrorInvalidPath, fmt.Errorf("special files (devices, pipes, sockets) are not allowed")
				}
				targetInfo = info
			}
		}
	} else {
		targetInfo = rootStat
	}

	return &authorizedWriteTarget{
		Grant:    grant,
		Root:     root,
		RelPath:  filepath.FromSlash(relPath),
		FullPath: cleaned,
		Info:     targetInfo,
	}, "", nil
}

func classifyFSError(err error) FilesystemErrorCode {
	if err == nil {
		return ""
	}
	if errors.Is(err, os.ErrNotExist) {
		return FilesystemErrorNotFound
	}
	if errors.Is(err, os.ErrExist) {
		return FilesystemErrorAlreadyExists
	}
	if errors.Is(err, os.ErrPermission) {
		return FilesystemErrorPermissionDenied
	}
	return FilesystemErrorIO
}

func computeVersionSHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func readRegularFileVersionAndInfo(root *os.Root, relPath string, expectedLstat os.FileInfo) (string, os.FileInfo, error) {
	f, err := root.Open(relPath)
	if err != nil {
		return "", nil, err
	}
	defer f.Close()

	finfo, err := f.Stat()
	if err != nil {
		return "", nil, err
	}
	if !finfo.Mode().IsRegular() || (expectedLstat != nil && !os.SameFile(expectedLstat, finfo)) {
		return "", nil, fmt.Errorf("target is not a matching regular file")
	}
	data, err := io.ReadAll(io.LimitReader(f, hardWriteFileMaxBytes+1))
	if err != nil {
		return "", finfo, err
	}
	if len(data) > hardWriteFileMaxBytes {
		return "", finfo, fmt.Errorf("existing file exceeds %d bytes", hardWriteFileMaxBytes)
	}
	return computeVersionSHA256(data), finfo, nil
}

func commitReplace(dir *os.Root, tmpName string, destName string) error {
	return dir.Rename(tmpName, destName)
}

func commitNoReplace(dir *os.Root, tmpName string, destName string) error {
	if err := dir.Link(tmpName, destName); err != nil {
		return err
	}
	if err := dir.Remove(tmpName); err != nil {
		// Destination now points to the committed file; best-effort cleanup of temp name.
		util.GetLogger().Warn(context.Background(), fmt.Sprintf("failed to remove temp link %q: %v", tmpName, err))
	}
	return nil
}

// WriteFile atomically writes UTF-8 text or base64 binary data inside a write-authorized directory.
func (a *APIImpl) WriteFile(_ context.Context, option WriteFileOption) WriteFileResult {
	if option.Data == nil && option.DataBase64 == nil {
		return WriteFileResult{
			ErrorCode: FilesystemErrorInvalidArgument,
			ErrMsg:    "either Data or DataBase64 must be provided",
		}
	}
	if option.Data != nil && option.DataBase64 != nil {
		return WriteFileResult{
			ErrorCode: FilesystemErrorInvalidArgument,
			ErrMsg:    "specify either Data or DataBase64, not both",
		}
	}
	if option.CreateOnly && option.ExpectedVersion != "" {
		return WriteFileResult{
			ErrorCode: FilesystemErrorInvalidArgument,
			ErrMsg:    "CreateOnly and ExpectedVersion cannot be combined",
		}
	}

	var payload []byte
	if option.DataBase64 != nil {
		decoded, decErr := base64.StdEncoding.DecodeString(*option.DataBase64)
		if decErr != nil {
			return WriteFileResult{
				ErrorCode: FilesystemErrorInvalidArgument,
				ErrMsg:    "DataBase64 is not valid base64",
			}
		}
		payload = decoded
	} else {
		payload = []byte(*option.Data)
	}
	if len(payload) > hardWriteFileMaxBytes {
		return WriteFileResult{
			ErrorCode: FilesystemErrorTooLarge,
			ErrMsg:    fmt.Sprintf("file exceeds %d bytes", hardWriteFileMaxBytes),
		}
	}

	cleanedPath, err := expandWriteFilesystemPath(option.Path)
	if err != nil {
		return WriteFileResult{ErrorCode: FilesystemErrorInvalidPath, ErrMsg: err.Error()}
	}
	unlock := lockFSWritePaths(cleanedPath)
	defer unlock()

	target, code, err := resolveAuthorizedWriteTarget(a.pluginInstance, cleanedPath, false)
	if err != nil {
		return WriteFileResult{ErrorCode: code, ErrMsg: err.Error()}
	}
	defer target.Close()

	if err := a.pluginInstance.AllowsWriteExtension(filepath.Base(target.RelPath)); err != nil {
		return WriteFileResult{ErrorCode: FilesystemErrorExtensionDenied, ErrMsg: err.Error()}
	}
	if target.Info != nil && target.Info.IsDir() {
		return WriteFileResult{ErrorCode: FilesystemErrorInvalidPath, ErrMsg: "path is a directory"}
	}

	parent := filepath.Dir(target.RelPath)
	if parent != "." {
		if _, pErr := target.Root.Lstat(parent); pErr != nil {
			if os.IsNotExist(pErr) {
				if !option.CreateParents {
					return WriteFileResult{ErrorCode: FilesystemErrorNotFound, ErrMsg: "parent directory does not exist"}
				}
				if target.Grant.Kind == FilesystemGrantFile {
					return WriteFileResult{ErrorCode: FilesystemErrorPermissionDenied, ErrMsg: "cannot create parent directories for a single-file grant"}
				}
				if mkErr := target.Root.MkdirAll(parent, 0o755); mkErr != nil {
					return WriteFileResult{ErrorCode: classifyFSError(mkErr), ErrMsg: mkErr.Error()}
				}
			} else {
				return WriteFileResult{ErrorCode: classifyFSError(pErr), ErrMsg: pErr.Error()}
			}
		}
	}

	existingInfo := target.Info
	if option.CreateOnly && existingInfo != nil {
		return WriteFileResult{
			Path:             target.FullPath,
			Size:             existingInfo.Size(),
			ModTimeUnix:      existingInfo.ModTime().Unix(),
			ModTimeUnixMilli: existingInfo.ModTime().UnixMilli(),
			Conflict:         true,
			ErrorCode:        FilesystemErrorAlreadyExists,
			ErrMsg:           "file already exists",
		}
	}

	if option.ExpectedVersion != "" {
		if existingInfo == nil {
			return WriteFileResult{
				Path:      target.FullPath,
				Conflict:  true,
				ErrorCode: FilesystemErrorConflict,
				ErrMsg:    "file does not exist for ExpectedVersion check",
			}
		}
		currentVersion, currentInfo, readErr := readRegularFileVersionAndInfo(target.Root, target.RelPath, existingInfo)
		if readErr != nil {
			res := WriteFileResult{
				Path:      target.FullPath,
				Conflict:  true,
				ErrorCode: FilesystemErrorConflict,
				ErrMsg:    readErr.Error(),
			}
			if currentInfo != nil {
				res.Size = currentInfo.Size()
				res.ModTimeUnix = currentInfo.ModTime().Unix()
				res.ModTimeUnixMilli = currentInfo.ModTime().UnixMilli()
			}
			return res
		}
		if currentVersion != option.ExpectedVersion {
			return WriteFileResult{
				Path:             target.FullPath,
				Size:             currentInfo.Size(),
				Version:          currentVersion,
				ModTimeUnix:      currentInfo.ModTime().Unix(),
				ModTimeUnixMilli: currentInfo.ModTime().UnixMilli(),
				Conflict:         true,
				ErrorCode:        FilesystemErrorConflict,
				ErrMsg:           "file was modified externally",
			}
		}
	}

	dir := target.Root
	if parent != "." {
		subDir, subErr := target.Root.OpenRoot(parent)
		if subErr != nil {
			return WriteFileResult{ErrorCode: classifyFSError(subErr), ErrMsg: subErr.Error()}
		}
		defer subDir.Close()
		dir = subDir
	}

	initialPerm := os.FileMode(0o644)
	if existingInfo != nil {
		// Keep temporary file private until it inherits the target file's non-executable mode.
		initialPerm = 0o600
	}
	tmpName := ".wox-tmp-" + rand.Text()
	f, createErr := dir.OpenFile(tmpName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, initialPerm)
	if createErr != nil {
		return WriteFileResult{ErrorCode: classifyFSError(createErr), ErrMsg: createErr.Error()}
	}
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = dir.Remove(tmpName)
		}
	}()

	if _, writeErr := f.Write(payload); writeErr != nil {
		_ = f.Close()
		return WriteFileResult{ErrorCode: classifyFSError(writeErr), ErrMsg: writeErr.Error()}
	}
	if existingInfo != nil {
		// Preserve existing POSIX mode without widening permissions and never grant execute bits.
		targetPerm := existingInfo.Mode().Perm() &^ 0o111
		if chmodErr := f.Chmod(targetPerm); chmodErr != nil {
			_ = f.Close()
			return WriteFileResult{ErrorCode: classifyFSError(chmodErr), ErrMsg: chmodErr.Error()}
		}
	}
	if syncErr := f.Sync(); syncErr != nil {
		_ = f.Close()
		return WriteFileResult{ErrorCode: classifyFSError(syncErr), ErrMsg: syncErr.Error()}
	}
	if closeErr := f.Close(); closeErr != nil {
		return WriteFileResult{ErrorCode: classifyFSError(closeErr), ErrMsg: closeErr.Error()}
	}

	baseName := filepath.Base(target.RelPath)
	var commitErr error
	if option.CreateOnly {
		commitErr = commitNoReplace(dir, tmpName, baseName)
		if errors.Is(commitErr, os.ErrExist) {
			return WriteFileResult{
				Path:      target.FullPath,
				Conflict:  true,
				ErrorCode: FilesystemErrorAlreadyExists,
				ErrMsg:    "file already exists",
			}
		}
	} else {
		commitErr = commitReplace(dir, tmpName, baseName)
	}
	if commitErr != nil {
		return WriteFileResult{ErrorCode: classifyFSError(commitErr), ErrMsg: commitErr.Error()}
	}
	cleanupTmp = false

	finalInfo, statErr := dir.Lstat(baseName)
	if statErr != nil {
		return WriteFileResult{ErrorCode: classifyFSError(statErr), ErrMsg: statErr.Error()}
	}
	return WriteFileResult{
		Success:          true,
		Path:             target.FullPath,
		Size:             finalInfo.Size(),
		Version:          computeVersionSHA256(payload),
		ModTimeUnix:      finalInfo.ModTime().Unix(),
		ModTimeUnixMilli: finalInfo.ModTime().UnixMilli(),
	}
}

// CreateDir creates a directory inside a write-authorized directory.
func (a *APIImpl) CreateDir(_ context.Context, option CreateDirOption) CreateDirResult {
	cleanedPath, err := expandWriteFilesystemPath(option.Path)
	if err != nil {
		return CreateDirResult{ErrorCode: FilesystemErrorInvalidPath, ErrMsg: err.Error()}
	}
	unlock := lockFSWritePaths(cleanedPath)
	defer unlock()

	target, code, err := resolveAuthorizedWriteTarget(a.pluginInstance, cleanedPath, false)
	if err != nil {
		return CreateDirResult{ErrorCode: code, ErrMsg: err.Error()}
	}
	defer target.Close()

	if target.Grant.Kind != FilesystemGrantDirectory {
		return CreateDirResult{
			ErrorCode: FilesystemErrorPermissionDenied,
			ErrMsg:    "permission denied: CreateDir requires a directory write grant",
		}
	}
	if target.Info != nil {
		if target.Info.IsDir() {
			return CreateDirResult{
				Success: true,
				Path:    target.FullPath,
				Created: false,
			}
		}
		return CreateDirResult{
			ErrorCode: FilesystemErrorAlreadyExists,
			ErrMsg:    "a file already exists at the target path",
		}
	}

	var mkErr error
	if option.Recursive {
		mkErr = target.Root.MkdirAll(target.RelPath, 0o755)
	} else {
		mkErr = target.Root.Mkdir(target.RelPath, 0o755)
	}
	if mkErr != nil {
		return CreateDirResult{ErrorCode: classifyFSError(mkErr), ErrMsg: mkErr.Error()}
	}
	return CreateDirResult{
		Success: true,
		Path:    target.FullPath,
		Created: true,
	}
}

// MovePath moves or renames a regular file within the same write-authorized directory.
func (a *APIImpl) MovePath(_ context.Context, option MovePathOption) MovePathResult {
	srcCleaned, err := expandWriteFilesystemPath(option.SourcePath)
	if err != nil {
		return MovePathResult{ErrorCode: FilesystemErrorInvalidPath, ErrMsg: err.Error()}
	}
	dstCleaned, err := expandWriteFilesystemPath(option.DestPath)
	if err != nil {
		return MovePathResult{ErrorCode: FilesystemErrorInvalidPath, ErrMsg: err.Error()}
	}

	unlock := lockFSWritePaths(srcCleaned, dstCleaned)
	defer unlock()

	srcTarget, code, err := resolveAuthorizedWriteTarget(a.pluginInstance, srcCleaned, false)
	if err != nil {
		return MovePathResult{ErrorCode: code, ErrMsg: err.Error()}
	}
	defer srcTarget.Close()

	if srcTarget.Info == nil {
		return MovePathResult{ErrorCode: FilesystemErrorNotFound, ErrMsg: "source path does not exist"}
	}
	if srcTarget.Info.IsDir() {
		return MovePathResult{ErrorCode: FilesystemErrorUnsupported, ErrMsg: "moving directories is not supported"}
	}

	dstTarget, code, err := resolveAuthorizedWriteTarget(a.pluginInstance, dstCleaned, false)
	if err != nil {
		return MovePathResult{ErrorCode: code, ErrMsg: err.Error()}
	}
	defer dstTarget.Close()

	if srcTarget.Grant.Kind != FilesystemGrantDirectory || dstTarget.Grant.Kind != FilesystemGrantDirectory {
		return MovePathResult{ErrorCode: FilesystemErrorPermissionDenied, ErrMsg: "MovePath requires a directory write grant"}
	}
	if !sameFilesystemPath(srcTarget.Grant.Path, dstTarget.Grant.Path) {
		return MovePathResult{ErrorCode: FilesystemErrorUnsupported, ErrMsg: "moving across different authorized directories is not supported"}
	}

	if err := a.pluginInstance.AllowsWriteExtension(filepath.Base(srcTarget.RelPath)); err != nil {
		return MovePathResult{ErrorCode: FilesystemErrorExtensionDenied, ErrMsg: err.Error()}
	}
	if err := a.pluginInstance.AllowsWriteExtension(filepath.Base(dstTarget.RelPath)); err != nil {
		return MovePathResult{ErrorCode: FilesystemErrorExtensionDenied, ErrMsg: err.Error()}
	}

	dstParent := filepath.Dir(dstTarget.RelPath)
	if dstParent != "." {
		if _, pErr := srcTarget.Root.Lstat(dstParent); pErr != nil {
			if os.IsNotExist(pErr) {
				if !option.CreateParents {
					return MovePathResult{ErrorCode: FilesystemErrorNotFound, ErrMsg: "destination parent directory does not exist"}
				}
				if mkErr := srcTarget.Root.MkdirAll(dstParent, 0o755); mkErr != nil {
					return MovePathResult{ErrorCode: classifyFSError(mkErr), ErrMsg: mkErr.Error()}
				}
			} else {
				return MovePathResult{ErrorCode: classifyFSError(pErr), ErrMsg: pErr.Error()}
			}
		}
	}

	// Exact same path string is a no-op; different casing on case-insensitive FS (e.g. Note.md -> note.md) must rename.
	if srcTarget.RelPath == dstTarget.RelPath {
		return MovePathResult{Success: true, Path: dstTarget.FullPath}
	}
	caseOnlyRename := dstTarget.Info != nil && os.SameFile(srcTarget.Info, dstTarget.Info)
	if dstTarget.Info != nil && !caseOnlyRename {
		if dstTarget.Info.IsDir() {
			return MovePathResult{ErrorCode: FilesystemErrorInvalidPath, ErrMsg: "destination path is a directory"}
		}
		if !option.Overwrite {
			return MovePathResult{ErrorCode: FilesystemErrorAlreadyExists, ErrMsg: "destination file already exists"}
		}
	}

	var moveErr error
	if option.Overwrite || caseOnlyRename {
		moveErr = srcTarget.Root.Rename(srcTarget.RelPath, dstTarget.RelPath)
	} else {
		moveErr = commitNoReplace(srcTarget.Root, srcTarget.RelPath, dstTarget.RelPath)
	}
	if moveErr != nil {
		return MovePathResult{ErrorCode: classifyFSError(moveErr), ErrMsg: moveErr.Error()}
	}
	return MovePathResult{Success: true, Path: dstTarget.FullPath}
}

// DeletePath removes a file or directory inside a write-authorized directory.
// It prefers moving to the system Trash and falls back to permanent deletion only when Trash is unsupported.
func (a *APIImpl) DeletePath(_ context.Context, option DeletePathOption) DeletePathResult {
	cleanedPath, err := expandWriteFilesystemPath(option.Path)
	if err != nil {
		return DeletePathResult{ErrorCode: FilesystemErrorInvalidPath, ErrMsg: err.Error()}
	}
	unlock := lockFSWritePaths(cleanedPath)
	defer unlock()

	target, code, err := resolveAuthorizedWriteTarget(a.pluginInstance, cleanedPath, false)
	if err != nil {
		return DeletePathResult{ErrorCode: code, ErrMsg: err.Error()}
	}
	defer target.Close()

	if target.Info == nil {
		return DeletePathResult{ErrorCode: FilesystemErrorNotFound, ErrMsg: "path does not exist"}
	}

	trashErr := moveToTrashFunc(target.FullPath)
	if trashErr == nil {
		return DeletePathResult{
			Success: true,
			Path:    target.FullPath,
			Trashed: true,
		}
	}
	if errors.Is(trashErr, trash.ErrTrashUnsupported) {
		var removeErr error
		if target.Info.IsDir() {
			removeErr = target.Root.RemoveAll(target.RelPath)
		} else {
			removeErr = target.Root.Remove(target.RelPath)
		}
		if removeErr != nil {
			return DeletePathResult{ErrorCode: classifyFSError(removeErr), ErrMsg: removeErr.Error()}
		}
		return DeletePathResult{
			Success: true,
			Path:    target.FullPath,
			Trashed: false,
		}
	}

	return DeletePathResult{
		ErrorCode: classifyFSError(trashErr),
		ErrMsg:    trashErr.Error(),
	}
}
