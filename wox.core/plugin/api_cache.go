package plugin

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"wox/util"
)

const (
	maxCacheKeyLength  = 128
	maxCacheEntryBytes = 4 << 20 // 4 MiB per cache entry
)

// ReadCacheOption identifies a machine-local cache entry to read.
type ReadCacheOption struct {
	Key string
}

// ReadCacheResult returns the cached payload when present.
type ReadCacheResult struct {
	Success bool
	Found   bool
	Data    string
	ErrMsg  string
}

// WriteCacheOption identifies a machine-local cache entry and its payload.
type WriteCacheOption struct {
	Key  string
	Data string
}

// WriteCacheResult reports whether the cache write succeeded.
type WriteCacheResult struct {
	Success bool
	ErrMsg  string
}

// DeleteCacheOption identifies a machine-local cache entry to delete.
type DeleteCacheOption struct {
	Key string
}

// DeleteCacheResult reports whether the cache deletion succeeded.
type DeleteCacheResult struct {
	Success bool
	ErrMsg  string
}

func validateCacheKey(key string) error {
	if key == "" || len(key) > maxCacheKeyLength {
		return fmt.Errorf("cache key must be 1..%d characters", maxCacheKeyLength)
	}
	if key == "." || key == ".." {
		return fmt.Errorf("invalid cache key %q", key)
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		isValid := (c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') ||
			c == '.' || c == '_' || c == '-'
		if !isValid {
			return fmt.Errorf("cache key %q contains invalid character %q", key, c)
		}
	}
	return nil
}

func (a *APIImpl) pluginCacheEntryPath(key string) (kvDir string, entryPath string, err error) {
	if err := validateCacheKey(key); err != nil {
		return "", "", err
	}
	if a.pluginInstance == nil {
		return "", "", errors.New("plugin instance is not initialized")
	}
	cacheDir, err := util.GetLocation().EnsurePluginCacheDirectory(a.pluginInstance.Metadata.Id)
	if err != nil {
		return "", "", err
	}
	kvDir = filepath.Join(cacheDir, "kv")
	return kvDir, filepath.Join(kvDir, key), nil
}

// ReadCache reads a machine-local cache entry scoped to the calling plugin.
func (a *APIImpl) ReadCache(_ context.Context, option ReadCacheOption) ReadCacheResult {
	_, entryPath, err := a.pluginCacheEntryPath(option.Key)
	if err != nil {
		return ReadCacheResult{Success: false, ErrMsg: err.Error()}
	}
	data, err := os.ReadFile(entryPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ReadCacheResult{Success: true, Found: false}
		}
		return ReadCacheResult{Success: false, ErrMsg: err.Error()}
	}
	return ReadCacheResult{Success: true, Found: true, Data: string(data)}
}

// WriteCache atomically writes a machine-local cache entry scoped to the calling plugin.
func (a *APIImpl) WriteCache(_ context.Context, option WriteCacheOption) WriteCacheResult {
	if len(option.Data) > maxCacheEntryBytes {
		return WriteCacheResult{
			Success: false,
			ErrMsg:  fmt.Sprintf("cache entry exceeds %d bytes", maxCacheEntryBytes),
		}
	}
	kvDir, entryPath, err := a.pluginCacheEntryPath(option.Key)
	if err != nil {
		return WriteCacheResult{Success: false, ErrMsg: err.Error()}
	}
	if err := os.MkdirAll(kvDir, 0o755); err != nil {
		return WriteCacheResult{Success: false, ErrMsg: err.Error()}
	}
	tmp, err := os.CreateTemp(kvDir, ".tmp-*")
	if err != nil {
		return WriteCacheResult{Success: false, ErrMsg: err.Error()}
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.WriteString(option.Data); err != nil {
		_ = tmp.Close()
		return WriteCacheResult{Success: false, ErrMsg: err.Error()}
	}
	if err := tmp.Close(); err != nil {
		return WriteCacheResult{Success: false, ErrMsg: err.Error()}
	}
	if err := os.Rename(tmpPath, entryPath); err != nil {
		return WriteCacheResult{Success: false, ErrMsg: err.Error()}
	}
	cleanup = false
	return WriteCacheResult{Success: true}
}

// DeleteCache removes a machine-local cache entry scoped to the calling plugin.
func (a *APIImpl) DeleteCache(_ context.Context, option DeleteCacheOption) DeleteCacheResult {
	_, entryPath, err := a.pluginCacheEntryPath(option.Key)
	if err != nil {
		return DeleteCacheResult{Success: false, ErrMsg: err.Error()}
	}
	if err := os.Remove(entryPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return DeleteCacheResult{Success: false, ErrMsg: err.Error()}
	}
	return DeleteCacheResult{Success: true}
}
