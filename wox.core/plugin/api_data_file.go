package plugin

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"wox/util"
)

const (
	maxDataFileBytes   = 16 << 20 // 16 MiB
	maxDataCopyBytes   = 32 << 20 // 32 MiB
	maxDataListEntries = 5000
)

// ReadDataFileOption identifies a file relative to the plugin's persistent DataFolder.
type ReadDataFileOption struct {
	Path   string `json:"Path"`
	Binary bool   `json:"Binary,omitempty"`
}

// ReadDataFileResult returns the contents of a file inside the plugin's DataFolder.
type ReadDataFileResult struct {
	Success    bool   `json:"Success"`
	Found      bool   `json:"Found"`
	Data       string `json:"Data,omitempty"`
	DataBase64 string `json:"DataBase64,omitempty"`
	Path       string `json:"Path,omitempty"`
	Size       int64  `json:"Size,omitempty"`
	ErrMsg     string `json:"ErrMsg,omitempty"`
}

// WriteDataFileOption writes UTF-8 text or base64 binary data to a file inside the plugin's DataFolder.
type WriteDataFileOption struct {
	Path       string `json:"Path"`
	Data       string `json:"Data,omitempty"`
	DataBase64 string `json:"DataBase64,omitempty"`
}

// WriteDataFileResult reports the persisted file location and size.
type WriteDataFileResult struct {
	Success bool   `json:"Success"`
	Path    string `json:"Path,omitempty"`
	Size    int64  `json:"Size,omitempty"`
	ErrMsg  string `json:"ErrMsg,omitempty"`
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
	Path        string `json:"Path"`
	Size        int64  `json:"Size"`
	ModTimeUnix int64  `json:"ModTimeUnix"`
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
}

// CopyFileToDataResult reports the copied file location and size inside the plugin's DataFolder.
type CopyFileToDataResult struct {
	Success bool   `json:"Success"`
	Path    string `json:"Path,omitempty"`
	Size    int64  `json:"Size,omitempty"`
	ErrMsg  string `json:"ErrMsg,omitempty"`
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
	return realRoot, fullPath, cleanRel, err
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
func (a *APIImpl) ReadDataFile(_ context.Context, option ReadDataFileOption) ReadDataFileResult {
	directory, fullPath, relative, err := a.resolvePluginDataFile(option.Path)
	if err != nil {
		return ReadDataFileResult{ErrMsg: err.Error()}
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return ReadDataFileResult{ErrMsg: err.Error()}
	}
	defer root.Close()
	info, err := root.Stat(relative)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ReadDataFileResult{Success: true, Found: false, Path: fullPath}
		}
		return ReadDataFileResult{ErrMsg: err.Error()}
	}
	if !info.Mode().IsRegular() {
		return ReadDataFileResult{ErrMsg: "path is not a regular file"}
	}
	if info.Size() > maxDataFileBytes {
		return ReadDataFileResult{ErrMsg: fmt.Sprintf("data file exceeds %d bytes", maxDataFileBytes)}
	}
	file, err := root.Open(relative)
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
		Success: true,
		Found:   true,
		Path:    fullPath,
		Size:    int64(len(data)),
	}
	if option.Binary {
		res.DataBase64 = base64.StdEncoding.EncodeToString(data)
	} else {
		res.Data = string(data)
	}
	return res
}

// WriteDataFile atomically writes UTF-8 text or base64 binary data inside this plugin's persistent DataFolder.
func (a *APIImpl) WriteDataFile(_ context.Context, option WriteDataFileOption) WriteDataFileResult {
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
	if _, err := writeRootedFile(directory, relative, bytes.NewReader(payload), maxDataFileBytes, 0o600); err != nil {
		return WriteDataFileResult{ErrMsg: err.Error()}
	}
	return WriteDataFileResult{
		Success: true,
		Path:    fullPath,
		Size:    int64(len(payload)),
	}
}

// DeleteDataFile removes a file inside this plugin's persistent DataFolder.
func (a *APIImpl) DeleteDataFile(_ context.Context, option DeleteDataFileOption) DeleteDataFileResult {
	directory, _, relative, err := a.resolvePluginDataFile(option.Path)
	if err != nil {
		return DeleteDataFileResult{ErrMsg: err.Error()}
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return DeleteDataFileResult{ErrMsg: err.Error()}
	}
	defer root.Close()
	if err := root.Remove(relative); err != nil && !errors.Is(err, os.ErrNotExist) {
		return DeleteDataFileResult{ErrMsg: err.Error()}
	}
	return DeleteDataFileResult{Success: true}
}

// ListDataFiles lists relative file paths stored under this plugin's persistent DataFolder.
func (a *APIImpl) ListDataFiles(_ context.Context, option ListDataFilesOption) ListDataFilesResult {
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
		})
		return nil
	})
	if walkErr != nil && !errors.Is(walkErr, errStop) {
		return ListDataFilesResult{ErrMsg: walkErr.Error()}
	}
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

	written, err := writeRootedFile(directory, relative, srcFile, maxDataCopyBytes, 0o600)
	if err != nil {
		return CopyFileToDataResult{ErrMsg: err.Error()}
	}
	return CopyFileToDataResult{
		Success: true,
		Path:    destFull,
		Size:    written,
	}
}
