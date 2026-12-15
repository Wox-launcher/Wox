package plugin

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"wox/cloudsync"
	"wox/util"
	"wox/util/shell"
)

var (
	openDataFileFn         = shell.Open
	openDataFileInFolderFn = shell.OpenFileInFolder
)

const (
	maxDataFileBytes     = 16 << 20 // 16 MiB
	maxDataCopyBytes     = 32 << 20 // 32 MiB
	maxDataListEntries   = 5000
	blobFileSettingPrefx = "__wox_blob_file:"
)

// DataFileSyncStatus reports the cloud sync state of a plugin DataFolder file.
type DataFileSyncStatus string

const (
	DataFileSyncStatusLocalOnly     DataFileSyncStatus = "local_only"
	DataFileSyncStatusPendingUpload DataFileSyncStatus = "pending_upload"
	DataFileSyncStatusSynced        DataFileSyncStatus = "synced"
	DataFileSyncStatusCloudOnly     DataFileSyncStatus = "cloud_only"
	DataFileSyncStatusSyncError     DataFileSyncStatus = "sync_error"
)

// BlobLocalFileState classifies the local disk state relative to any synced cloud BlobRef.
type BlobLocalFileState string

const (
	BlobLocalMissing   BlobLocalFileState = "missing"
	BlobLocalCurrent   BlobLocalFileState = "current"
	BlobLocalStale     BlobLocalFileState = "stale"
	BlobLocalModified  BlobLocalFileState = "modified"
	BlobLocalUntracked BlobLocalFileState = "untracked"
)

var dataFilePathLocks = util.NewHashMap[string, *sync.Mutex]()

func lockDataFilePath(fullPath string) func() {
	mu, _ := dataFilePathLocks.LoadOrStore(fullPath, &sync.Mutex{})
	mu.Lock()
	return mu.Unlock
}

// ReadDataFileOption identifies a file relative to the plugin's persistent DataFolder.
type ReadDataFileOption struct {
	Path   string `json:"Path"`
	Binary bool   `json:"Binary,omitempty"`
}

// ReadDataFileResult returns the contents of a file inside the plugin's DataFolder.
type ReadDataFileResult struct {
	Success    bool               `json:"Success"`
	Found      bool               `json:"Found"`
	Data       string             `json:"Data,omitempty"`
	DataBase64 string             `json:"DataBase64,omitempty"`
	Path       string             `json:"Path,omitempty"`
	Size       int64              `json:"Size,omitempty"`
	SyncStatus DataFileSyncStatus `json:"SyncStatus,omitempty"`
	ErrMsg     string             `json:"ErrMsg,omitempty"`
}

// WriteDataFileOption writes UTF-8 text or base64 binary data to a file inside the plugin's DataFolder.
type WriteDataFileOption struct {
	Path       string `json:"Path"`
	Data       string `json:"Data,omitempty"`
	DataBase64 string `json:"DataBase64,omitempty"`
	Sync       bool   `json:"Sync,omitempty"`
}

// WriteDataFileResult reports the persisted file location and size.
type WriteDataFileResult struct {
	Success    bool               `json:"Success"`
	Path       string             `json:"Path,omitempty"`
	Size       int64              `json:"Size,omitempty"`
	SyncStatus DataFileSyncStatus `json:"SyncStatus,omitempty"`
	ErrMsg     string             `json:"ErrMsg,omitempty"`
}

// DeleteDataFileOption identifies a file relative to the plugin's DataFolder to delete.
type DeleteDataFileOption struct {
	Path string `json:"Path"`
}

// DeleteDataFileResult reports whether the file deletion succeeded.
type DeleteDataFileResult struct {
	Success bool   `json:"Success"`
	ErrMsg  string `json:"ErrMsg,omitempty"`
}

// DataFileEntry describes one file inside the plugin's DataFolder.
type DataFileEntry struct {
	Path        string             `json:"Path"`
	Size        int64              `json:"Size"`
	ModTimeUnix int64              `json:"ModTimeUnix"`
	SyncStatus  DataFileSyncStatus `json:"SyncStatus,omitempty"`
}

// ListDataFilesOption enumerates files inside the plugin's DataFolder, optionally filtered by relative prefix.
type ListDataFilesOption struct {
	Prefix string `json:"Prefix,omitempty"`
}

// ListDataFilesResult lists relative file paths inside the plugin's DataFolder.
type ListDataFilesResult struct {
	Success   bool            `json:"Success"`
	RootPath  string          `json:"RootPath,omitempty"`
	Files     []DataFileEntry `json:"Files,omitempty"`
	Truncated bool            `json:"Truncated,omitempty"`
	ErrMsg    string          `json:"ErrMsg,omitempty"`
}

// CopyFileToDataOption copies an authorized host file into the plugin's persistent DataFolder.
type CopyFileToDataOption struct {
	SourcePath string `json:"SourcePath"`
	DestPath   string `json:"DestPath"`
	Sync       bool   `json:"Sync,omitempty"`
}

// CopyFileToDataResult reports the copied file location and size inside the plugin's DataFolder.
type CopyFileToDataResult struct {
	Success    bool               `json:"Success"`
	Path       string             `json:"Path,omitempty"`
	Size       int64              `json:"Size,omitempty"`
	SyncStatus DataFileSyncStatus `json:"SyncStatus,omitempty"`
	ErrMsg     string             `json:"ErrMsg,omitempty"`
}

// EnsureDataFileOption requests local availability of a synced file in the plugin's DataFolder.
type EnsureDataFileOption struct {
	Path string `json:"Path"`
}

// EnsureDataFileResult reports the local path and sync state of an ensured DataFolder file.
type EnsureDataFileResult struct {
	Success    bool               `json:"Success"`
	Found      bool               `json:"Found"`
	Path       string             `json:"Path,omitempty"`
	Size       int64              `json:"Size,omitempty"`
	SyncStatus DataFileSyncStatus `json:"SyncStatus,omitempty"`
	ErrMsg     string             `json:"ErrMsg,omitempty"`
}

// SyncDataFileOption requests cloud blob sync for an existing file in the plugin's DataFolder.
type SyncDataFileOption struct {
	Path string `json:"Path"`
}

// SyncDataFileResult reports the resolved local path, size, and sync state of a synced DataFolder file.
type SyncDataFileResult struct {
	Success    bool               `json:"Success"`
	Path       string             `json:"Path,omitempty"`
	Size       int64              `json:"Size,omitempty"`
	SyncStatus DataFileSyncStatus `json:"SyncStatus,omitempty"`
	ErrMsg     string             `json:"ErrMsg,omitempty"`
}

// OpenDataFileOption opens or reveals a regular file inside the plugin's DataFolder.
type OpenDataFileOption struct {
	Path   string `json:"Path"`
	Reveal bool   `json:"Reveal,omitempty"`
}

// OpenDataFileResult reports whether opening or revealing the DataFolder file succeeded.
type OpenDataFileResult struct {
	Success  bool   `json:"Success"`
	Revealed bool   `json:"Revealed,omitempty"`
	ErrMsg   string `json:"ErrMsg,omitempty"`
}

func validateRelativeDataPath(raw string) (string, error) {
	if strings.ContainsRune(raw, '\x00') {
		return "", fmt.Errorf("path contains null byte")
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("path is required")
	}
	if strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, `\`) {
		return "", fmt.Errorf("path must be relative to plugin data folder")
	}
	if len(trimmed) >= 2 && trimmed[1] == ':' {
		return "", fmt.Errorf("path must not contain a drive letter")
	}
	slashed := strings.ReplaceAll(trimmed, `\`, "/")
	segments := strings.Split(slashed, "/")
	cleanSegments := make([]string, 0, len(segments))
	for _, seg := range segments {
		if seg == "" || seg == "." {
			continue
		}
		if seg == ".." {
			return "", fmt.Errorf("path must not escape plugin data folder")
		}
		cleanSegments = append(cleanSegments, seg)
	}
	if len(cleanSegments) == 0 {
		return "", fmt.Errorf("path is required")
	}
	return strings.Join(cleanSegments, "/"), nil
}

func normalizeBlobRelPath(rel string) string {
	return filepath.ToSlash(strings.ReplaceAll(rel, `\`, "/"))
}

func blobSettingKey(relPath string) string {
	return blobFileSettingPrefx + normalizeBlobRelPath(relPath)
}

var blobPluginAPIRegistry = util.NewHashMap[string, *APIImpl]()

func resolvePluginAPIImpl(pluginID string) *APIImpl {
	if pluginID == "" {
		return nil
	}
	if apiImpl, ok := blobPluginAPIRegistry.Load(pluginID); ok && apiImpl != nil {
		return apiImpl
	}
	if mgr := GetPluginManager(); mgr != nil {
		if inst := mgr.GetPluginInstanceById(pluginID); inst != nil {
			if impl, castOK := inst.API.(*APIImpl); castOK {
				blobPluginAPIRegistry.Store(pluginID, impl)
				return impl
			}
		}
	}
	return nil
}

// RegisterBlobUploadCommitHandler registers the startup handler that persists uploaded BlobRefs
// into synced plugin settings, resolving plugins either from active API instances or PluginManager.
func RegisterBlobUploadCommitHandler(blobSvc *cloudsync.BlobSyncService) {
	if blobSvc == nil {
		return
	}
	blobSvc.SetUploadCommitHandler(func(ctx context.Context, pluginID, relSlash string, ref cloudsync.BlobRef) (string, string, int64, cloudsync.BlobCommitOutcome) {
		apiImpl := resolvePluginAPIImpl(pluginID)
		if apiImpl == nil || apiImpl.pluginInstance == nil || apiImpl.pluginInstance.Setting == nil {
			return "", "", 0, cloudsync.BlobCommitNotReady
		}
		prevRef, hadPrev := apiImpl.loadBlobFileRef(ctx, relSlash)
		rawRef, err := json.Marshal(ref)
		if err != nil {
			return "", "", 0, cloudsync.BlobCommitFailed
		}
		key := blobSettingKey(relSlash)
		writeTs := util.GetSystemTimestamp()
		res := apiImpl.SetSetting(ctx, SetSettingOption{
			Key:   key,
			Value: string(rawRef),
		})
		if !res.Success {
			return "", "", 0, cloudsync.BlobCommitFailed
		}
		prevRefID := ""
		if hadPrev && prevRef.RefID != "" {
			prevRefID = prevRef.RefID
		}
		return key, prevRefID, writeTs, cloudsync.BlobCommitSucceeded
	})
}

func (a *APIImpl) resolvePluginDataFile(relPath string) (rootDir, fullPath, cleanRel string, err error) {
	if a.pluginInstance == nil {
		return "", "", "", fmt.Errorf("plugin instance is not initialized")
	}
	cleanRel, err = validateRelativeDataPath(relPath)
	if err != nil {
		return "", "", "", err
	}
	rootDir, err = util.GetLocation().GetPluginDataDirectory(a.pluginInstance.Metadata.Id)
	if err != nil {
		return "", "", "", err
	}
	if err := os.MkdirAll(rootDir, 0o700); err != nil {
		return "", "", "", err
	}
	realRoot, err := filepath.EvalSymlinks(rootDir)
	if err != nil {
		return "", "", "", err
	}
	fullPath, _, _, err = resolveAuthorizedPath([]string{realRoot}, filepath.Join(realRoot, filepath.FromSlash(cleanRel)), true, true)
	if err != nil {
		return "", "", "", err
	}
	cleanRel, err = filepath.Rel(realRoot, fullPath)
	return realRoot, fullPath, normalizeBlobRelPath(cleanRel), err
}

// writeAtomicFile writes a file selected by the native save dialog.
func writeAtomicFile(destPath string, content []byte, perm os.FileMode) error {
	dir := filepath.Dir(destPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	_, err := writeRootedFile(dir, filepath.Base(destPath), bytes.NewReader(content), int64(len(content)), perm)
	return err
}

// writeRootedFile keeps directory creation, staging and rename under the same directory handle.
func writeRootedFile(directory, relative string, source io.Reader, limit int64, perm os.FileMode) (int64, error) {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return 0, err
	}
	defer root.Close()
	parent := filepath.Dir(relative)
	if err := root.MkdirAll(parent, 0o700); err != nil {
		return 0, err
	}
	dir, err := root.OpenRoot(parent)
	if err != nil {
		return 0, err
	}
	defer dir.Close()
	tmp := ".tmp-" + rand.Text()
	f, err := dir.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return 0, err
	}
	defer dir.Remove(tmp)
	written, err := io.Copy(f, io.LimitReader(source, limit+1))
	closeErr := f.Close()
	if err != nil {
		return 0, err
	}
	if closeErr != nil {
		return 0, closeErr
	}
	if written > limit {
		return 0, fmt.Errorf("source file exceeds %d bytes", limit)
	}
	return written, dir.Rename(tmp, filepath.Base(relative))
}

// ReadDataFile reads a UTF-8 or binary file inside this plugin's persistent DataFolder.
func (a *APIImpl) ReadDataFile(ctx context.Context, option ReadDataFileOption) ReadDataFileResult {
	directory, fullPath, relative, err := a.resolvePluginDataFile(option.Path)
	if err != nil {
		return ReadDataFileResult{ErrMsg: err.Error()}
	}
	osRel := filepath.FromSlash(relative)
	root, err := os.OpenRoot(directory)
	if err != nil {
		return ReadDataFileResult{ErrMsg: err.Error()}
	}
	info, err := root.Stat(osRel)
	root.Close()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if _, hasRef := a.loadBlobFileRef(ctx, relative); hasRef {
				ensured := a.EnsureDataFile(ctx, EnsureDataFileOption{Path: option.Path})
				if !ensured.Success {
					return ReadDataFileResult{ErrMsg: ensured.ErrMsg, SyncStatus: ensured.SyncStatus}
				}
				if !ensured.Found {
					return ReadDataFileResult{Success: true, Found: false, Path: fullPath, SyncStatus: ensured.SyncStatus}
				}
			} else {
				return ReadDataFileResult{Success: true, Found: false, Path: fullPath, SyncStatus: a.resolveDataFileSyncStatus(ctx, relative, false)}
			}
		} else {
			return ReadDataFileResult{ErrMsg: err.Error()}
		}
	} else if _, hasRef, state := a.classifyLocalFileState(ctx, relative, info, nil); hasRef && (state == BlobLocalMissing || state == BlobLocalStale) {
		ensured := a.EnsureDataFile(ctx, EnsureDataFileOption{Path: option.Path})
		if !ensured.Success {
			return ReadDataFileResult{ErrMsg: ensured.ErrMsg, SyncStatus: ensured.SyncStatus}
		}
	}
	syncStatus := a.resolveDataFileSyncStatus(ctx, relative, true)

	root, err = os.OpenRoot(directory)
	if err != nil {
		return ReadDataFileResult{ErrMsg: err.Error()}
	}
	defer root.Close()
	info, err = root.Stat(osRel)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ReadDataFileResult{Success: true, Found: false, Path: fullPath, SyncStatus: syncStatus}
		}
		return ReadDataFileResult{ErrMsg: err.Error()}
	}
	if !info.Mode().IsRegular() {
		return ReadDataFileResult{ErrMsg: "path is not a regular file"}
	}
	if info.Size() > maxDataFileBytes {
		return ReadDataFileResult{ErrMsg: fmt.Sprintf("data file exceeds %d bytes", maxDataFileBytes)}
	}
	file, err := root.Open(osRel)
	if err != nil {
		return ReadDataFileResult{ErrMsg: err.Error()}
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxDataFileBytes+1))
	if len(data) > maxDataFileBytes {
		return ReadDataFileResult{ErrMsg: "data file exceeds size limit"}
	}
	if err != nil {
		return ReadDataFileResult{ErrMsg: err.Error()}
	}
	res := ReadDataFileResult{
		Success:    true,
		Found:      true,
		Path:       fullPath,
		Size:       int64(len(data)),
		SyncStatus: syncStatus,
	}
	if option.Binary {
		res.DataBase64 = base64.StdEncoding.EncodeToString(data)
	} else {
		res.Data = string(data)
	}
	return res
}

// WriteDataFile atomically writes UTF-8 text or base64 binary data inside this plugin's persistent DataFolder.
func (a *APIImpl) WriteDataFile(ctx context.Context, option WriteDataFileOption) WriteDataFileResult {
	directory, fullPath, relative, err := a.resolvePluginDataFile(option.Path)
	if err != nil {
		return WriteDataFileResult{ErrMsg: err.Error()}
	}
	var payload []byte
	if option.DataBase64 != "" {
		decoded, decErr := base64.StdEncoding.DecodeString(option.DataBase64)
		if decErr != nil {
			return WriteDataFileResult{ErrMsg: "DataBase64 is not valid base64"}
		}
		payload = decoded
	} else {
		payload = []byte(option.Data)
	}
	if len(payload) > maxDataFileBytes {
		return WriteDataFileResult{ErrMsg: fmt.Sprintf("data file exceeds %d bytes", maxDataFileBytes)}
	}
	unlock := lockDataFilePath(fullPath)
	defer unlock()
	if _, err := writeRootedFile(directory, filepath.FromSlash(relative), bytes.NewReader(payload), maxDataFileBytes, 0o600); err != nil {
		return WriteDataFileResult{ErrMsg: err.Error()}
	}
	syncStatus := DataFileSyncStatusLocalOnly
	if option.Sync {
		syncStatus = a.enqueueDataFileBlobUpload(ctx, relative, fullPath)
	} else {
		if svc := cloudsync.GetService(); svc != nil && svc.BlobService != nil && a.pluginInstance != nil {
			svc.BlobService.ClearLocalMaterialization(ctx, a.pluginInstance.Metadata.Id, relative)
		}
		if a.hasBlobFileRef(ctx, relative) {
			a.releaseDataFileBlobRef(ctx, relative)
		} else if svc := cloudsync.GetService(); svc != nil && svc.BlobService != nil && a.pluginInstance != nil {
			svc.BlobService.CancelFileSyncAndRelease(ctx, a.pluginInstance.Metadata.Id, relative, "", "", 0)
		}
	}
	return WriteDataFileResult{
		Success:    true,
		Path:       fullPath,
		Size:       int64(len(payload)),
		SyncStatus: syncStatus,
	}
}

// DeleteDataFile removes a file inside this plugin's persistent DataFolder.
func (a *APIImpl) DeleteDataFile(ctx context.Context, option DeleteDataFileOption) DeleteDataFileResult {
	directory, _, relative, err := a.resolvePluginDataFile(option.Path)
	if err != nil {
		return DeleteDataFileResult{ErrMsg: err.Error()}
	}
	unlock := lockDataFilePath(filepath.Join(directory, filepath.FromSlash(relative)))
	defer unlock()
	root, err := os.OpenRoot(directory)
	if err != nil {
		return DeleteDataFileResult{ErrMsg: err.Error()}
	}
	defer root.Close()
	if err := root.Remove(filepath.FromSlash(relative)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return DeleteDataFileResult{ErrMsg: err.Error()}
	}
	a.releaseDataFileBlobRef(ctx, relative)
	return DeleteDataFileResult{Success: true}
}

// ListDataFiles lists relative file paths stored under this plugin's persistent DataFolder.
func (a *APIImpl) ListDataFiles(ctx context.Context, option ListDataFilesOption) ListDataFilesResult {
	if a.pluginInstance == nil {
		return ListDataFilesResult{ErrMsg: "plugin instance is not initialized"}
	}
	prefix := ""
	if strings.TrimSpace(option.Prefix) != "" {
		var err error
		prefix, err = validateRelativeDataPath(option.Prefix)
		if err != nil {
			return ListDataFilesResult{ErrMsg: err.Error()}
		}
	}
	rootDir, err := util.GetLocation().GetPluginDataDirectory(a.pluginInstance.Metadata.Id)
	if err != nil {
		return ListDataFilesResult{ErrMsg: err.Error()}
	}
	if err := os.MkdirAll(rootDir, 0o700); err != nil {
		return ListDataFilesResult{ErrMsg: err.Error()}
	}
	realRoot, err := filepath.EvalSymlinks(rootDir)
	if err != nil {
		realRoot = filepath.Clean(rootDir)
	}

	var entries []DataFileEntry
	truncated := false
	errStop := errors.New("stop walk")
	walkErr := filepath.WalkDir(realRoot, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(realRoot, p)
		if relErr != nil {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		if prefix != "" && relSlash != prefix && !strings.HasPrefix(relSlash, prefix+"/") {
			return nil
		}
		if len(entries) >= maxDataListEntries {
			truncated = true
			return errStop
		}
		var size int64
		var modUnix int64
		if info, infoErr := d.Info(); infoErr == nil {
			size = info.Size()
			modUnix = info.ModTime().Unix()
		}
		entries = append(entries, DataFileEntry{
			Path:        relSlash,
			Size:        size,
			ModTimeUnix: modUnix,
			SyncStatus:  a.localEntrySyncStatus(ctx, relSlash),
		})
		return nil
	})
	if walkErr != nil && !errors.Is(walkErr, errStop) {
		return ListDataFilesResult{ErrMsg: walkErr.Error()}
	}
	entries = a.mergeCloudOnlyDataFiles(ctx, prefix, entries)
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	return ListDataFilesResult{
		Success:   true,
		RootPath:  realRoot,
		Files:     entries,
		Truncated: truncated,
	}
}

// CopyFileToData copies an authorized host file into this plugin's persistent DataFolder.
func (a *APIImpl) CopyFileToData(ctx context.Context, option CopyFileToDataOption) CopyFileToDataResult {
	realSrc, info, err := resolveAuthorizedReadPath(ctx, a.pluginInstance, option.SourcePath)
	if err != nil {
		return CopyFileToDataResult{ErrMsg: err.Error()}
	}
	if !info.Mode().IsRegular() {
		return CopyFileToDataResult{ErrMsg: "source path is not a regular file"}
	}
	if info.Size() > maxDataCopyBytes {
		return CopyFileToDataResult{ErrMsg: fmt.Sprintf("source file exceeds %d bytes", maxDataCopyBytes)}
	}
	directory, destFull, relative, err := a.resolvePluginDataFile(option.DestPath)
	if err != nil {
		return CopyFileToDataResult{ErrMsg: err.Error()}
	}
	srcFile, err := os.Open(realSrc)
	if err != nil {
		return CopyFileToDataResult{ErrMsg: err.Error()}
	}
	defer srcFile.Close()

	unlock := lockDataFilePath(destFull)
	defer unlock()
	written, err := writeRootedFile(directory, filepath.FromSlash(relative), srcFile, maxDataCopyBytes, 0o600)
	if err != nil {
		return CopyFileToDataResult{ErrMsg: err.Error()}
	}
	syncStatus := DataFileSyncStatusLocalOnly
	if option.Sync {
		syncStatus = a.enqueueDataFileBlobUpload(ctx, relative, destFull)
	} else {
		if svc := cloudsync.GetService(); svc != nil && svc.BlobService != nil && a.pluginInstance != nil {
			svc.BlobService.ClearLocalMaterialization(ctx, a.pluginInstance.Metadata.Id, relative)
		}
		if a.hasBlobFileRef(ctx, relative) {
			a.releaseDataFileBlobRef(ctx, relative)
		} else if svc := cloudsync.GetService(); svc != nil && svc.BlobService != nil && a.pluginInstance != nil {
			svc.BlobService.CancelFileSyncAndRelease(ctx, a.pluginInstance.Metadata.Id, relative, "", "", 0)
		}
	}
	return CopyFileToDataResult{
		Success:    true,
		Path:       destFull,
		Size:       written,
		SyncStatus: syncStatus,
	}
}

// EnsureDataFile ensures a synced DataFolder file is locally available, lazy-downloading from wox-blob if needed.
func (a *APIImpl) EnsureDataFile(ctx context.Context, option EnsureDataFileOption) EnsureDataFileResult {
	directory, fullPath, relative, err := a.resolvePluginDataFile(option.Path)
	if err != nil {
		return EnsureDataFileResult{ErrMsg: err.Error()}
	}

	unlock := lockDataFilePath(fullPath)
	root, err := os.OpenRoot(directory)
	if err != nil {
		unlock()
		return EnsureDataFileResult{ErrMsg: err.Error()}
	}
	info, statErr := root.Stat(filepath.FromSlash(relative))
	root.Close()
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		unlock()
		return EnsureDataFileResult{ErrMsg: statErr.Error()}
	}
	if statErr == nil && !info.Mode().IsRegular() {
		unlock()
		return EnsureDataFileResult{ErrMsg: "path is not a regular file"}
	}

	ref, hasRef, state := a.classifyLocalFileState(ctx, relative, info, statErr)
	switch state {
	case BlobLocalCurrent, BlobLocalModified, BlobLocalUntracked:
		unlock()
		if statErr != nil {
			return EnsureDataFileResult{Success: true, Found: false, Path: fullPath, SyncStatus: DataFileSyncStatusLocalOnly}
		}
		return EnsureDataFileResult{
			Success:    true,
			Found:      true,
			Path:       fullPath,
			Size:       info.Size(),
			SyncStatus: a.resolveDataFileSyncStatus(ctx, relative, true),
		}
	case BlobLocalMissing, BlobLocalStale:
		if !hasRef {
			unlock()
			return EnsureDataFileResult{Success: true, Found: false, Path: fullPath, SyncStatus: DataFileSyncStatusLocalOnly}
		}
	}

	expectedBlobID := ref.BlobID
	existedBefore := state == BlobLocalStale
	var prevSize int64
	var prevModTimeNs int64
	if existedBefore && info != nil {
		prevSize = info.Size()
		prevModTimeNs = info.ModTime().UnixNano()
	}
	unlock()

	svc := cloudsync.GetService()
	if svc == nil || svc.BlobService == nil {
		return EnsureDataFileResult{ErrMsg: "cloud blob sync is not available", SyncStatus: DataFileSyncStatusCloudOnly}
	}
	cachedPath, err := svc.BlobService.EnsureCached(ctx, ref)
	if err != nil {
		return EnsureDataFileResult{ErrMsg: err.Error(), SyncStatus: DataFileSyncStatusSyncError}
	}

	// Re-acquire path lock and verify neither local disk state nor synced BlobRef changed during network download.
	unlockCommit := lockDataFilePath(fullPath)
	defer unlockCommit()

	curRef, curOK := a.loadBlobFileRef(ctx, relative)
	if !curOK || curRef.BlobID != expectedBlobID {
		if curInfo, curErr := os.Stat(fullPath); curErr == nil && curInfo.Mode().IsRegular() {
			return EnsureDataFileResult{
				Success:    true,
				Found:      true,
				Path:       fullPath,
				Size:       curInfo.Size(),
				SyncStatus: a.resolveDataFileSyncStatus(ctx, relative, true),
			}
		}
		return EnsureDataFileResult{Success: true, Found: false, Path: fullPath, SyncStatus: a.resolveDataFileSyncStatus(ctx, relative, false)}
	}
	if a.pluginInstance != nil && svc.BlobService.HasPendingUpload(ctx, a.pluginInstance.Metadata.Id, relative) {
		if curInfo, curErr := os.Stat(fullPath); curErr == nil && curInfo.Mode().IsRegular() {
			return EnsureDataFileResult{
				Success:    true,
				Found:      true,
				Path:       fullPath,
				Size:       curInfo.Size(),
				SyncStatus: DataFileSyncStatusPendingUpload,
			}
		}
	}

	curInfo, curStatErr := os.Stat(fullPath)
	if curStatErr == nil {
		if !existedBefore || curInfo.Size() != prevSize || curInfo.ModTime().UnixNano() != prevModTimeNs {
			util.GetLogger().Warn(ctx, fmt.Sprintf("aborting remote refresh for %s: local file modified during download", relative))
			return EnsureDataFileResult{
				Success:    true,
				Found:      true,
				Path:       fullPath,
				Size:       curInfo.Size(),
				SyncStatus: DataFileSyncStatusLocalOnly,
			}
		}
	} else if !errors.Is(curStatErr, os.ErrNotExist) {
		return EnsureDataFileResult{ErrMsg: curStatErr.Error(), SyncStatus: DataFileSyncStatusSyncError}
	}

	if err := cloudsync.CopyFileAtomic(cachedPath, fullPath); err != nil {
		return EnsureDataFileResult{ErrMsg: err.Error(), SyncStatus: DataFileSyncStatusSyncError}
	}
	ensuredInfo, err := os.Stat(fullPath)
	if err != nil {
		return EnsureDataFileResult{ErrMsg: err.Error(), SyncStatus: DataFileSyncStatusSyncError}
	}
	if a.pluginInstance != nil {
		svc.BlobService.RecordLocalMaterialization(ctx, a.pluginInstance.Metadata.Id, relative, ref.BlobID, ensuredInfo.Size(), ensuredInfo.ModTime().UnixNano())
	}
	return EnsureDataFileResult{
		Success:    true,
		Found:      true,
		Path:       fullPath,
		Size:       ensuredInfo.Size(),
		SyncStatus: a.resolveDataFileSyncStatus(ctx, relative, true),
	}
}

// EnsurePluginDataFileByAbsolutePath lazily materializes a cloud_only plugin DataFolder file
// addressed by an absolute path (for example, a file:// image in a Markdown preview or editor).
func EnsurePluginDataFileByAbsolutePath(ctx context.Context, absPath string) (string, bool, error) {
	trimmed := strings.TrimSpace(absPath)
	if trimmed == "" || !filepath.IsAbs(trimmed) {
		return "", false, nil
	}
	userDataDir := util.GetLocation().GetUserDataDirectory()
	if userDataDir == "" {
		return "", false, nil
	}
	pluginDataRoot := filepath.Join(userDataDir, "plugin-data")
	normRoot := normalizeAbsPathForCompare(evalSymlinksExistingPrefix(pluginDataRoot))
	normTarget := normalizeAbsPathForCompare(evalSymlinksExistingPrefix(trimmed))

	rel, err := filepath.Rel(normRoot, normTarget)
	if err != nil || rel == "" || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false, nil
	}
	pluginID, relPath, ok := strings.Cut(filepath.ToSlash(rel), "/")
	if !ok || pluginID == "" || relPath == "" {
		return "", false, nil
	}
	cleanRel, err := validateRelativeDataPath(relPath)
	if err != nil {
		return "", false, nil
	}
	apiImpl := resolvePluginAPIImpl(pluginID)
	if apiImpl == nil {
		return "", false, nil
	}
	if !apiImpl.hasBlobFileRef(ctx, cleanRel) {
		return "", false, nil
	}
	res := apiImpl.EnsureDataFile(ctx, EnsureDataFileOption{Path: cleanRel})
	if !res.Success {
		return "", false, errors.New(res.ErrMsg)
	}
	if !res.Found || res.Path == "" {
		return "", false, nil
	}
	return res.Path, true, nil
}

// evalSymlinksExistingPrefix resolves symlinks on the deepest existing ancestor so missing
// cloud_only files still normalize identically to pluginDataRoot (e.g. /var -> /private/var on macOS).
func evalSymlinksExistingPrefix(p string) string {
	clean := filepath.Clean(p)
	var suffix []string
	cur := clean
	for {
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			for i := len(suffix) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, suffix[i])
			}
			return resolved
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return clean
		}
		suffix = append(suffix, filepath.Base(cur))
		cur = parent
	}
}

func normalizeAbsPathForCompare(p string) string {
	clean := filepath.Clean(p)
	if runtime.GOOS == "windows" && len(clean) >= 2 && clean[1] == ':' {
		if clean[0] >= 'a' && clean[0] <= 'z' {
			clean = string(clean[0]-('a'-'A')) + clean[1:]
		}
	}
	return clean
}

// SyncDataFile enqueues an existing regular file inside this plugin's DataFolder for cloud blob sync.
func (a *APIImpl) SyncDataFile(ctx context.Context, option SyncDataFileOption) SyncDataFileResult {
	directory, fullPath, relative, err := a.resolvePluginDataFile(option.Path)
	if err != nil {
		return SyncDataFileResult{ErrMsg: err.Error()}
	}
	unlock := lockDataFilePath(fullPath)
	defer unlock()

	root, err := os.OpenRoot(directory)
	if err != nil {
		return SyncDataFileResult{ErrMsg: err.Error()}
	}
	defer root.Close()

	info, err := root.Stat(filepath.FromSlash(relative))
	if err != nil {
		return SyncDataFileResult{ErrMsg: err.Error()}
	}
	if !info.Mode().IsRegular() {
		return SyncDataFileResult{ErrMsg: "path is not a regular file"}
	}
	if info.Size() > maxDataCopyBytes {
		return SyncDataFileResult{ErrMsg: fmt.Sprintf("data file exceeds %d bytes", maxDataCopyBytes)}
	}

	syncStatus := a.enqueueDataFileBlobUpload(ctx, relative, fullPath)
	return SyncDataFileResult{
		Success:    true,
		Path:       fullPath,
		Size:       info.Size(),
		SyncStatus: syncStatus,
	}
}

func isExecutableDataFileExt(ext string) bool {
	switch strings.ToLower(strings.TrimSpace(ext)) {
	case ".app", ".exe", ".bat", ".cmd", ".com", ".msi", ".ps1",
		".sh", ".bash", ".zsh", ".command", ".vbs", ".vbe", ".js", ".jse",
		".wsf", ".wsh", ".jar", ".scr", ".lnk", ".desktop", ".dmg", ".pkg", ".run", ".appimage":
		return true
	default:
		return false
	}
}

// OpenDataFile opens a regular file inside this plugin's DataFolder, or reveals it in the file manager
// when Reveal is true or the file extension is executable/script-like.
func (a *APIImpl) OpenDataFile(_ context.Context, option OpenDataFileOption) OpenDataFileResult {
	directory, fullPath, relative, err := a.resolvePluginDataFile(option.Path)
	if err != nil {
		return OpenDataFileResult{ErrMsg: err.Error()}
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return OpenDataFileResult{ErrMsg: err.Error()}
	}
	defer root.Close()

	info, err := root.Stat(filepath.FromSlash(relative))
	if err != nil {
		return OpenDataFileResult{ErrMsg: err.Error()}
	}
	if !info.Mode().IsRegular() {
		return OpenDataFileResult{ErrMsg: "path is not a regular file"}
	}

	reveal := option.Reveal || isExecutableDataFileExt(filepath.Ext(relative))
	if reveal {
		if err := openDataFileInFolderFn(fullPath); err != nil {
			return OpenDataFileResult{ErrMsg: err.Error()}
		}
		return OpenDataFileResult{Success: true, Revealed: true}
	}
	if err := openDataFileFn(fullPath); err != nil {
		return OpenDataFileResult{ErrMsg: err.Error()}
	}
	return OpenDataFileResult{Success: true, Revealed: false}
}

func (a *APIImpl) loadBlobFileRef(ctx context.Context, relSlash string) (cloudsync.BlobRef, bool) {
	if a.pluginInstance == nil || a.pluginInstance.Setting == nil {
		return cloudsync.BlobRef{}, false
	}
	raw := strings.TrimSpace(a.GetSetting(ctx, blobSettingKey(relSlash)))
	if raw == "" {
		return cloudsync.BlobRef{}, false
	}
	var ref cloudsync.BlobRef
	if err := json.Unmarshal([]byte(raw), &ref); err != nil || ref.BlobID == "" {
		return cloudsync.BlobRef{}, false
	}
	return ref, true
}

func (a *APIImpl) hasBlobFileRef(ctx context.Context, relSlash string) bool {
	_, ok := a.loadBlobFileRef(ctx, relSlash)
	return ok
}

// classifyLocalFileState distinguishes missing, current, stale, locally modified, and untracked files
// so untracked or modified local files are never overwritten silently by a remote BlobRef.
func (a *APIImpl) classifyLocalFileState(ctx context.Context, relSlash string, info os.FileInfo, statErr error) (cloudsync.BlobRef, bool, BlobLocalFileState) {
	normRel := normalizeBlobRelPath(relSlash)
	ref, hasRef := a.loadBlobFileRef(ctx, normRel)
	if errors.Is(statErr, os.ErrNotExist) || info == nil {
		return ref, hasRef, BlobLocalMissing
	}
	if !hasRef {
		return cloudsync.BlobRef{}, false, BlobLocalCurrent
	}
	svc := cloudsync.GetService()
	if svc == nil || svc.BlobService == nil || a.pluginInstance == nil {
		return ref, true, BlobLocalUntracked
	}
	pluginID := a.pluginInstance.Metadata.Id
	if svc.BlobService.HasPendingUpload(ctx, pluginID, normRel) {
		return ref, true, BlobLocalModified
	}
	mat, hasMat := svc.BlobService.GetLocalMaterialization(ctx, pluginID, normRel)
	if !hasMat {
		return ref, true, BlobLocalUntracked
	}
	edited := info.Size() != mat.FileSize || info.ModTime().UnixNano() != mat.ModTimeUnixNs
	if edited {
		return ref, true, BlobLocalModified
	}
	if mat.BlobID == ref.BlobID {
		return ref, true, BlobLocalCurrent
	}
	return ref, true, BlobLocalStale
}

// resolveDataFileSyncStatus computes consistent sync status across ReadDataFile, EnsureDataFile, and ListDataFiles.
func (a *APIImpl) resolveDataFileSyncStatus(ctx context.Context, relSlash string, existsLocally bool) DataFileSyncStatus {
	normRel := normalizeBlobRelPath(relSlash)
	if svc := cloudsync.GetService(); svc != nil && svc.BlobService != nil && a.pluginInstance != nil {
		pluginID := a.pluginInstance.Metadata.Id
		if svc.BlobService.LastFileError(ctx, pluginID, normRel) != "" {
			return DataFileSyncStatusSyncError
		}
		if svc.BlobService.HasPendingUpload(ctx, pluginID, normRel) {
			return DataFileSyncStatusPendingUpload
		}
	}
	if ref, ok := a.loadBlobFileRef(ctx, normRel); ok {
		if existsLocally {
			if svc := cloudsync.GetService(); svc != nil && svc.BlobService != nil && a.pluginInstance != nil {
				mat, hasMat := svc.BlobService.GetLocalMaterialization(ctx, a.pluginInstance.Metadata.Id, normRel)
				if !hasMat {
					return DataFileSyncStatusLocalOnly
				}
				if mat.BlobID != ref.BlobID {
					return DataFileSyncStatusCloudOnly
				}
				return DataFileSyncStatusSynced
			}
			return DataFileSyncStatusLocalOnly
		}
		return DataFileSyncStatusCloudOnly
	}
	return DataFileSyncStatusLocalOnly
}

func (a *APIImpl) localEntrySyncStatus(ctx context.Context, relSlash string) DataFileSyncStatus {
	return a.resolveDataFileSyncStatus(ctx, relSlash, true)
}

func (a *APIImpl) mergeCloudOnlyDataFiles(ctx context.Context, prefix string, entries []DataFileEntry) []DataFileEntry {
	if a.pluginInstance == nil || a.pluginInstance.Setting == nil {
		return entries
	}
	listRes := a.ListSettings(ctx, ListSettingsOption{Prefix: blobFileSettingPrefx, Limit: maxDataListEntries})
	if !listRes.Success {
		return entries
	}
	existing := make(map[string]bool, len(entries))
	for _, entry := range entries {
		existing[entry.Path] = true
	}
	for _, item := range listRes.Items {
		if !strings.HasPrefix(item.Key, blobFileSettingPrefx) || strings.TrimSpace(item.Value) == "" {
			continue
		}
		relSlash := strings.TrimPrefix(item.Key, blobFileSettingPrefx)
		if existing[relSlash] {
			continue
		}
		if prefix != "" && relSlash != prefix && !strings.HasPrefix(relSlash, prefix+"/") {
			continue
		}
		var ref cloudsync.BlobRef
		if err := json.Unmarshal([]byte(item.Value), &ref); err != nil || ref.BlobID == "" {
			continue
		}
		entries = append(entries, DataFileEntry{
			Path:       relSlash,
			Size:       ref.RawSize,
			SyncStatus: DataFileSyncStatusCloudOnly,
		})
	}
	return entries
}

// enqueueDataFileBlobUpload persists an encrypted upload task for relSlash.
// The upload worker commits the BlobRef into plugin settings only if the path version is still current,
// then waits for main oplog sync completion before confirming the provisional ref on wox-blob.
func (a *APIImpl) enqueueDataFileBlobUpload(ctx context.Context, relSlash string, fullPath string) DataFileSyncStatus {
	svc := cloudsync.GetService()
	if svc == nil || svc.BlobService == nil || svc.KeyManager == nil || !svc.KeyManager.GetStatus(ctx).Available || a.pluginInstance == nil || a.pluginInstance.Setting == nil {
		return DataFileSyncStatusLocalOnly
	}
	pluginID := a.pluginInstance.Metadata.Id
	blobPluginAPIRegistry.Store(pluginID, a)
	RegisterBlobUploadCommitHandler(svc.BlobService)
	normRel := normalizeBlobRelPath(relSlash)
	if !svc.BlobService.EnqueueFileUpload(ctx, pluginID, normRel, fullPath, cloudsync.BlobRetentionDurable, filepath.Base(normRel)) {
		return DataFileSyncStatusLocalOnly
	}
	return DataFileSyncStatusPendingUpload
}

// releaseDataFileBlobRef cancels any in-flight upload for relSlash, clears its synced setting mapping,
// and queues a durable ref-release task gated on the delete oplog push.
func (a *APIImpl) releaseDataFileBlobRef(ctx context.Context, relSlash string) {
	normRel := normalizeBlobRelPath(relSlash)
	ref, ok := a.loadBlobFileRef(ctx, normRel)
	settingKey := blobSettingKey(normRel)
	var deleteWriteTs int64
	if ok {
		deleteWriteTs = util.GetSystemTimestamp()
		_ = a.SetSetting(ctx, SetSettingOption{
			Key:   settingKey,
			Value: "",
		})
	}
	svc := cloudsync.GetService()
	if svc != nil && svc.BlobService != nil && a.pluginInstance != nil {
		svc.BlobService.ClearLocalMaterialization(ctx, a.pluginInstance.Metadata.Id, normRel)
		svc.BlobService.CancelFileSyncAndRelease(ctx, a.pluginInstance.Metadata.Id, normRel, ref.RefID, settingKey, deleteWriteTs)
	}
}
