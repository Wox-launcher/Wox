package common

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/sync/singleflight"

	"wox/util"
	"wox/util/fileicon"
	"wox/util/imagecache"
	"wox/util/timetracking"
)

// Plugin image generations change output paths after invalidation, so every UI
// cache naturally misses without changing image identity or the wire protocol.
type pluginImageCache struct {
	mu         sync.Mutex
	generation uint64
	cachedGen  uint64
	cachedDir  string
}

type pluginImageCacheEntry struct {
	imageCacheDir string
	root          string
	state         *pluginImageCache
}

var pluginImageCaches sync.Map
var pluginImageCacheEntries = util.NewHashMap[string, pluginImageCacheEntry]()

// remoteIconFetches collapses concurrent downloads of one URL. Different URLs run together.
var remoteIconFetches singleflight.Group

type imageCacheDirectoryKey struct{}

type IconConversion struct {
	Size        int
	AllowLazy   bool
	Diagnostics timetracking.IconConversionDiagnostics
	// CacheScope pins deferred work to its original generation. Empty means current.
	CacheScope string
}

// pluginImageCacheFor uses the validated plugin ID, never an installation path.
func pluginImageCacheFor(pluginID string) (string, *pluginImageCache, error) {
	imageCacheDir := util.GetLocation().GetImageCacheDirectory()
	if entry, ok := pluginImageCacheEntries.Load(pluginID); ok && entry.imageCacheDir == imageCacheDir {
		return entry.root, entry.state, nil
	}
	directory, err := util.GetLocation().GetPluginCacheDirectory(pluginID)
	if err != nil {
		return "", nil, err
	}
	root := filepath.Join(imageCacheDir, "plugins", filepath.Base(directory))
	state, found := pluginImageCaches.Load(root)
	if !found {
		state, _ = pluginImageCaches.LoadOrStore(root, &pluginImageCache{generation: 1})
	}
	cacheState := state.(*pluginImageCache)
	pluginImageCacheEntries.Store(pluginID, pluginImageCacheEntry{
		imageCacheDir: imageCacheDir,
		root:          root,
		state:         cacheState,
	})
	return root, cacheState, nil
}

// ConvertPluginIcon owns all file artifacts produced for one plugin. The lock
// keeps deletion from racing cache writes; different plugins run independently.
// Remote bytes and native artwork are fetched before that lock. Slow sources
// must not block new lazy queries, and stale generations must not spend a request.
func ConvertPluginIcon(ctx context.Context, image WoxImage, pluginID, pluginDirectory string, config IconConversion) (WoxImage, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if pluginID == "" {
		return convertIconWithSize(ctx, image, pluginDirectory, config.Size, config.AllowLazy, config.Diagnostics), nil
	}
	root, state, err := pluginImageCacheFor(pluginID)
	if err != nil {
		return imageThumbnailPlaceholder, err
	}
	if !config.AllowLazy && image.ImageType == WoxImageTypeFileTypeIcon {
		if cached, hit, err := state.cachedFileTypeIcon(ctx, root, image, config); err != nil {
			return imageThumbnailPlaceholder, err
		} else if hit {
			return cached, nil
		}
	}
	if !config.AllowLazy && (image.ImageType == WoxImageTypeUrl || image.ImageType == WoxImageTypeFileIcon || image.ImageType == WoxImageTypeFileTypeIcon) {
		if config.CacheScope != "" && config.CacheScope != state.currentDirectory(root) {
			return imageThumbnailPlaceholder, fmt.Errorf("plugin image request is stale")
		}
		// Native extraction shares the URL path's lock boundary: a slow Shell
		// call must not hold the plugin artifact lock and stall newer lazy queries.
		var resolveErr error
		switch image.ImageType {
		case WoxImageTypeUrl:
			image, resolveErr = fetchRemoteIcon(ctx, image)
		case WoxImageTypeFileIcon, WoxImageTypeFileTypeIcon:
			var iconPath string
			if image.ImageType == WoxImageTypeFileTypeIcon {
				iconPath, resolveErr = fileicon.GetFileTypeIconWithSize(ctx, image.ImageData, config.Size)
			} else {
				iconPath, resolveErr = fileicon.GetFileIconByPathWithSize(ctx, image.ImageData, config.Size)
			}
			image = NewWoxImageAbsolutePath(iconPath)
		}
		if resolveErr != nil {
			return imageThumbnailPlaceholder, resolveErr
		}
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	directory := state.directoryLocked(root)
	if config.CacheScope != "" && config.CacheScope != directory {
		return imageThumbnailPlaceholder, fmt.Errorf("plugin image request is stale")
	}
	ctx = context.WithValue(ctx, imageCacheDirectoryKey{}, directory)
	converted := convertIconWithSize(ctx, image, pluginDirectory, config.Size, config.AllowLazy, config.Diagnostics)
	// Plugins such as Quick Jump may already return a core lazy candidate.
	// Attach ownership here so both incoming and newly-created candidates agree.
	if converted.ImageType == WoxImageTypeLazyLoad {
		payload, err := ParseWoxLazyLoadImagePayload(converted)
		if err != nil {
			return imageThumbnailPlaceholder, err
		}
		payload.CacheScope = directory
		data, _ := json.Marshal(payload)
		converted.ImageData = string(data)
	}
	// SVG and GIF files bypass resize. Copy those results too, including images
	// returned from GetCacheFolder, so their UI keys have the same ownership.
	if converted.ImageType == WoxImageTypeAbsolutePath && filepath.Dir(converted.ImageData) != directory {
		converted, err = copyPluginImage(ctx, converted, directory)
	}
	if err != nil {
		util.GetLogger().Warn(ctx, fmt.Sprintf("failed to cache plugin image: plugin=%s err=%v", pluginID, err))
		return imageThumbnailPlaceholder, err
	}
	return converted, nil
}

// cachedFileTypeIcon checks completed artifacts before touching the native
// source. Both possible resize keys are deterministic even if the original PNG
// or intermediate crop has been cleaned up. Generic fallbacks deliberately keep
// their separate source identity, preserving native lookup's retry lifetime.
func (s *pluginImageCache) cachedFileTypeIcon(ctx context.Context, root string, source WoxImage, config IconConversion) (WoxImage, bool, error) {
	if err := ctx.Err(); err != nil {
		return WoxImage{}, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	directory := s.directoryLocked(root)
	if config.CacheScope != "" && config.CacheScope != directory {
		return WoxImage{}, false, fmt.Errorf("plugin image request is stale")
	}
	size := config.Size
	if size <= 0 {
		size = ResultListIconSize
	}
	ctx = context.WithValue(ctx, imageCacheDirectoryKey{}, directory)
	native := NewWoxImageAbsolutePath(fileicon.FileTypeIconCachePath(source.ImageData, size))
	cropped := NewWoxImageAbsolutePath(cropPngTransparentPaddingCachePath(ctx, native))
	for _, input := range []WoxImage{native, cropped} {
		cachePath := resizeImageCachePath(ctx, input, size)
		// Verify the final file itself: a remembered intermediate path cannot
		// prove that the processed image survived independent cache cleanup.
		if info, err := os.Stat(cachePath); err == nil && !info.IsDir() {
			imagecache.Touch(ctx, cachePath, info)
			return NewWoxImageAbsolutePath(cachePath), true, nil
		}
	}
	return WoxImage{}, false, nil
}

// ClearPluginImageCache clears disk and memory together and retires deferred work.
func ClearPluginImageCache(pluginID string) error {
	root, state, err := pluginImageCacheFor(pluginID)
	if err != nil {
		return err
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	state.generation++
	err = imagecache.RemoveDirectory(root)
	for _, key := range transparentPaddingBypassCache.Keys() {
		if strings.HasPrefix(key, root+string(filepath.Separator)) {
			transparentPaddingBypassCache.Delete(key)
		}
	}
	return err
}

// directoryLocked caches the current generation folder under s.mu to avoid repeated filepath.Join calls.
func (s *pluginImageCache) directoryLocked(root string) string {
	if s.cachedGen != s.generation || s.cachedDir == "" {
		s.cachedGen = s.generation
		s.cachedDir = filepath.Join(root, strconv.FormatUint(s.generation, 10))
	}
	return s.cachedDir
}

// currentDirectory is the generation directory new artifacts must use.
func (s *pluginImageCache) currentDirectory(root string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.directoryLocked(root)
}

// fetchRemoteIcon stores the URL payload in the shared image cache. One URL is
// downloaded once; other URLs proceed at the same time. Call this before attaching
// a plugin generation directory, and do not hold that lock: a slow response must
// not block the rest of the grid. Raw bytes outlive one generation and are copied
// into the current directory after the download.
func fetchRemoteIcon(ctx context.Context, image WoxImage) (WoxImage, error) {
	if err := ctx.Err(); err != nil {
		return WoxImage{}, err
	}
	fetched, err, _ := remoteIconFetches.Do(image.ImageData, func() (any, error) {
		return image.MaterializeURLImage(ctx)
	})
	if err != nil {
		return WoxImage{}, err
	}
	localized, ok := fetched.(WoxImage)
	if !ok {
		return WoxImage{}, fmt.Errorf("remote icon fetch returned %T", fetched)
	}
	return localized, nil
}

func imageCacheDirectory(ctx context.Context) string {
	if directory, ok := ctx.Value(imageCacheDirectoryKey{}).(string); ok {
		return directory
	}
	return util.GetLocation().GetImageCacheDirectory()
}

// copyPluginImage preserves original SVG/GIF bytes instead of rasterizing them.
func copyPluginImage(ctx context.Context, source WoxImage, directory string) (WoxImage, error) {
	destination := filepath.Join(directory, "source_"+source.Hash()+filepath.Ext(source.ImageData))
	if info, err := os.Stat(destination); err == nil {
		imagecache.Touch(ctx, destination, info)
		return NewWoxImageAbsolutePath(destination), nil
	}
	input, err := os.Open(source.ImageData)
	if err != nil {
		return WoxImage{}, err
	}
	defer input.Close()
	if err := os.MkdirAll(directory, 0755); err != nil {
		return WoxImage{}, err
	}
	output, err := os.Create(destination)
	if err != nil {
		return WoxImage{}, err
	}
	_, copyErr := io.Copy(output, input)
	closeErr := output.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(destination)
		if copyErr != nil {
			return WoxImage{}, copyErr
		}
		return WoxImage{}, closeErr
	}
	return NewWoxImageAbsolutePath(destination), nil
}
