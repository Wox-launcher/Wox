package launcher

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"hash"
	"image"
	"image/color"
	"image/draw"
	"io"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"
	"wox/network"
	"wox/ui/launcher/decoration"

	"wox/common"
	"wox/common/icons"
	"wox/resource"
	woxui "wox/ui/runtime"
	"wox/util"
	"wox/util/diagnostic"
	woxsvg "wox/util/svg"

	"github.com/disintegration/imaging"
)

type woxImage struct {
	ImageType     string `json:"ImageType"`
	ImageData     string `json:"ImageData"`
	TemplateColor string `json:"-"`
}

var appIconImageSource = woxImage{ImageType: "appicon", ImageData: "embedded"}

// appIconTitleBarPixels is the decode size for the launcher title bar app icon (20 logical px).
const appIconTitleBarPixels = 64

// isLoadingIcon reports whether a result still shows the shared static loading SVG.
func isLoadingIcon(icon woxImage) bool {
	return icon.ImageType == icons.Get(icons.StatusLoading).ImageType && icon.ImageData == icons.Get(icons.StatusLoading).ImageData
}

// UnmarshalJSON accepts both the structured image DTO and legacy type:data strings.
func (w *woxImage) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		var value string
		if err := json.Unmarshal(data, &value); err != nil {
			return err
		}
		if value == "" {
			*w = woxImage{}
			return nil
		}
		imageType, imageData, ok := strings.Cut(value, ":")
		if !ok {
			return fmt.Errorf("invalid Wox image string")
		}
		w.ImageType = imageType
		w.ImageData = imageData
		return nil
	}
	type imageAlias woxImage
	var decoded imageAlias
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*w = woxImage(decoded)
	return nil
}

type lazyImagePayload struct {
	Token       string   `json:"token"`
	CacheKey    string   `json:"cacheKey"`
	QueryID     string   `json:"queryId"`
	Placeholder woxImage `json:"placeholder"`
}

type svgTextElement struct {
	X          float32 `xml:"x,attr"`
	FontSize   float32 `xml:"font-size,attr"`
	TextAnchor string  `xml:"text-anchor,attr"`
	Fill       string  `xml:"fill,attr"`
	Value      string  `xml:",chardata"`
}

type svgTextDocument struct {
	Width   string           `xml:"width,attr"`
	Height  string           `xml:"height,attr"`
	ViewBox string           `xml:"viewBox,attr"`
	Texts   []svgTextElement `xml:"text"`
}

type svgCenteredText struct {
	Value string
	Color woxui.Color
	Size  float32
}

const (
	launcherImageCacheLimit    = 512
	launcherImageCacheMaxBytes = 32 << 20
	hiddenImageCacheKeepCount  = 64
	hiddenImageCacheMaxBytes   = 8 << 20
)

// imageCacheBytes accounts for every decoded RGBA frame in the dual-budget LRU.
func imageCacheBytes(image *woxui.Image) int {
	return image.PixelBytes()
}

func (a *App) imageFor(source woxImage) *woxui.Image {
	return a.imageForTint(source, nil, 256)
}

// imageForSize resolves display images at a caller-selected resolution while sharing the image cache.
func (a *App) imageForSize(source woxImage, size int) *woxui.Image {
	return a.imageForTint(source, nil, size)
}

// imageForResult resolves opt-in SVG paints against the row label without tinting fixed colors.
// Icons that do not use the theme variable share one bitmap across selection. A separate
// selected-color entry would miss the cache and flash the light lazy placeholder.
func (a *App) imageForResult(source woxImage, size int, palette uiPalette, selected bool) *woxui.Image {
	baseKey := imageKey(source)
	if !a.imageStore.resultIconFollowsRowColor(source, baseKey) {
		return a.imageStore.imageForTintAppearanceWithBaseKey(source, baseKey, nil, size, size, a.appearance.palette.isDark(), nil, false)
	}
	color := palette.resultTitle
	if selected {
		color = palette.selectedTitle
		if palette.selectedIconColor != nil {
			color = *palette.selectedIconColor
		}
	}
	return a.imageStore.imageForTintAppearanceWithBaseKey(source, baseKey, nil, size, size, palette.isDark(), &color, false)
}

// imageForResultRow resolves one result icon and keeps the previous bitmap while a
// replacement is still decoding. UpdateResult swaps the source immediately, and a
// cache miss would otherwise paint an empty icon until the new SVG is ready.
// A cleared source drops the retained bitmap. A decode failure keeps it.
func (a *App) imageForResultRow(id string, source woxImage, size int, palette uiPalette, selected bool) *woxui.Image {
	if source.ImageType == "" || source.ImageData == "" {
		if id != "" {
			delete(a.resultList.retainedResultIcons, id)
		}
		return nil
	}
	image := a.imageForResult(source, size, palette, selected)
	if image != nil {
		if id != "" {
			if a.resultList.retainedResultIcons == nil {
				a.resultList.retainedResultIcons = map[string]*woxui.Image{}
			}
			a.resultList.retainedResultIcons[id] = image
		}
		return image
	}
	if id == "" {
		return nil
	}
	return a.resultList.retainedResultIcons[id]
}

// pruneRetainedResultIcons drops bitmaps for results that left the list.
// The results revision gates the scan so later frames of the same list do not rebuild it.
func (a *resultController) pruneRetainedResultIcons(results []queryResult, revision uint64) {
	if a.retainedResultIconsPruned && a.retainedResultIconRevision == revision {
		return
	}
	a.retainedResultIconsPruned = true
	a.retainedResultIconRevision = revision
	if len(a.retainedResultIcons) == 0 {
		return
	}
	live := make(map[string]struct{}, len(results))
	for index := range results {
		if id := results[index].ID; id != "" {
			live[id] = struct{}{}
		}
	}
	for id := range a.retainedResultIcons {
		if _, ok := live[id]; !ok {
			delete(a.retainedResultIcons, id)
		}
	}
}

// Use the same digest as the bitmap cache so a hit never hashes the Base64 payload twice.
func (s *imageStore) cachedSVGUsesThemeIconColor(source woxImage, baseKey string) bool {
	if source.ImageType != "base64" {
		return svgUsesThemeIconColor(source)
	}
	if themed, ok := s.base64SVGThemeColors[baseKey]; ok {
		return themed
	}
	if !common.IsSVGDataURI(source.ImageData) {
		return false
	}

	themed := svgUsesThemeIconColor(source)
	if s.base64SVGThemeColors == nil {
		s.base64SVGThemeColors = make(map[string]bool)
	}
	if len(s.base64SVGThemeColors) >= launcherImageCacheLimit {
		clear(s.base64SVGThemeColors)
	}
	s.base64SVGThemeColors[baseKey] = themed
	return themed
}

// svgUsesThemeIconColor inspects the authored SVG without applying the current appearance.
func svgUsesThemeIconColor(source woxImage) bool {
	switch source.ImageType {
	case "svg":
		return strings.Contains(source.ImageData, "var(--wox-theme-icon-color)")
	case "base64":
		if !common.IsSVGDataURI(source.ImageData) {
			return false
		}
		data, err := common.NewWoxImageBase64(source.ImageData).SVGSource()
		return err == nil && strings.Contains(data, "var(--wox-theme-icon-color)")
	default:
		return false
	}
}

// absoluteSVGThemeColorCache remembers which on-disk SVGs opt into the row label color.
var absoluteSVGThemeColorCache sync.Map

// resultIconFollowsRowColor reports whether the active row may repaint this icon.
// Remote results and ordinary rasters do not contain the theme variable, so selection
// must not allocate a second cache entry for them.
func (s *imageStore) resultIconFollowsRowColor(source woxImage, baseKey string) bool {
	switch source.ImageType {
	case "svg", "base64":
		return s.cachedSVGUsesThemeIconColor(source, baseKey)
	case "absolute":
		if !common.MayBeSVGPath(source.ImageData) {
			return false
		}
		if cached, ok := absoluteSVGThemeColorCache.Load(source.ImageData); ok {
			return cached.(bool)
		}
		local := common.NewWoxImageAbsolutePath(source.ImageData)
		if !local.IsSVG() {
			absoluteSVGThemeColorCache.Store(source.ImageData, false)
			return false
		}
		data, err := local.SVGSource()
		uses := err == nil && strings.Contains(data, "var(--wox-theme-icon-color)")
		absoluteSVGThemeColorCache.Store(source.ImageData, uses)
		return uses
	default:
		return false
	}
}

// imageForDimensions preserves non-square SVG geometry at the requested physical resolution.
func (a *App) imageForDimensions(source woxImage, width, height int) *woxui.Image {
	return a.imageForTintDimensions(source, nil, width, height)
}

// physicalImageSize keeps rasterized vector assets sharp at the window's current backing scale.
func physicalImageSize(logicalSize int, scale float32) int {
	if scale <= 0 {
		scale = 1
	}
	return max(1, int(math.Ceil(float64(float32(logicalSize)*scale))))
}

// previewImageRequestSize returns a bounded raster size for images displayed in a preview surface.
func previewImageRequestSize(width, height, scale float32) int {
	if scale <= 0 {
		scale = 1
	}
	return min(2048, max(1, int(math.Ceil(float64(max(width, height)*scale)))))

}

// centeredSVGText extracts a single centered label so the native text renderer can cover SVG text unsupported by the rasterizer.
func centeredSVGText(source woxImage, targetWidth, targetHeight float32) (svgCenteredText, bool) {
	if source.ImageType != "svg" || source.ImageData == "" || targetWidth <= 0 || targetHeight <= 0 {
		return svgCenteredText{}, false
	}
	var document svgTextDocument
	if err := xml.Unmarshal([]byte(source.ImageData), &document); err != nil || len(document.Texts) != 1 {
		return svgCenteredText{}, false
	}
	text := document.Texts[0]
	value := strings.TrimSpace(text.Value)
	if value == "" || !strings.EqualFold(strings.TrimSpace(text.TextAnchor), "middle") || text.FontSize <= 0 {
		return svgCenteredText{}, false
	}
	viewWidth, viewHeight, ok := svgDocumentSize(document)
	if !ok || math.Abs(float64(text.X-viewWidth/2)) > 0.01 {
		return svgCenteredText{}, false
	}
	scale := min(targetWidth/viewWidth, targetHeight/viewHeight)
	color, ok := decodeThemeColor(text.Fill)
	if !ok {
		color = woxui.Color{A: 255}
	}
	return svgCenteredText{Value: value, Color: color, Size: text.FontSize * scale}, true
}

// svgDocumentSize resolves the coordinate space used to scale an extracted text label.
func svgDocumentSize(document svgTextDocument) (float32, float32, bool) {
	parts := strings.Fields(document.ViewBox)
	if len(parts) == 4 {
		width, widthErr := strconv.ParseFloat(parts[2], 32)
		height, heightErr := strconv.ParseFloat(parts[3], 32)
		if widthErr == nil && heightErr == nil && width > 0 && height > 0 {
			return float32(width), float32(height), true
		}
	}
	width, widthErr := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(document.Width), "px"), 32)
	height, heightErr := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(document.Height), "px"), 32)
	if widthErr != nil || heightErr != nil || width <= 0 || height <= 0 {
		return 0, 0, false
	}
	return float32(width), float32(height), true
}

// imageForTint applies a source-in tint to SVG images and sets the resolution for core-resolved assets.
func (a *App) imageForTint(source woxImage, tint *woxui.Color, svgSize int) *woxui.Image {
	return a.imageForTintDimensions(source, tint, svgSize, svgSize)
}

// imageForTintDimensions keeps cache and decode dimensions aligned for rectangular SVGs.
func (a *App) imageForTintDimensions(source woxImage, tint *woxui.Color, svgWidth, svgHeight int) *woxui.Image {
	return a.imageStore.imageForTintAppearance(source, tint, svgWidth, svgHeight, a.appearance.palette.isDark(), nil, false)
}

// viewportPreviewPin identifies the single full-bleed preview image on screen.
type viewportPreviewPin struct {
	source woxImage
	size   int
	key    string
}

// imageForViewport resolves one picture that is currently inside a scroll viewport.
// The decoded entry stays pinned until releaseViewportImage, so cache pressure cannot drop it.
func (a *App) imageForViewport(source woxImage, size int) *woxui.Image {
	return a.imageStore.imageForTintAppearance(source, nil, size, size, a.appearance.palette.isDark(), nil, true)
}

// releaseViewportImage lets a picture that left the viewport be evicted again.
func (a *App) releaseViewportImage(source woxImage, size int) {
	if a == nil || source.ImageType == "" || source.ImageData == "" {
		return
	}
	size = max(1, size)
	key, _, _ := imageAppearanceCacheKey(source, nil, size, size, a.appearance.palette.isDark(), nil)
	a.imageStore.releaseViewportImageKey(key)
}

// retryPreviewImage evicts just the failed request. Rebuilding the pinned
// preview starts one new fetch through the regular image pipeline.
func (a *imageStore) retryPreviewImage(key string) {
	a.imageMu.Lock()
	if a.imageErrors[key] == "" || !a.imageViewportPinned(key) {
		a.imageMu.Unlock()
		return
	}
	a.removeImageLocked(key)
	a.imagesRevision.Add(1)
	a.imageMu.Unlock()
	a.invalidateAllWindows()
}

// releaseViewportImageKey uses the original appearance key and immediately retires oversized inactive images.
func (a *imageStore) releaseViewportImageKey(key string) {
	a.imageMu.Lock()
	defer a.imageMu.Unlock()
	if !a.imageViewportPinned(key) {
		return
	}
	delete(a.imageViewport, key)
	// Retry a failed preview when it is selected again, after transient file errors resolve.
	if a.imageErrors[key] != "" {
		a.removeImageLocked(key)
	}
	if imageCacheBytes(a.images[key]) > launcherImageCacheMaxBytes {
		a.removeImageLocked(key)
	}
	a.evictImagesToBudget("", launcherImageCacheLimit, launcherImageCacheMaxBytes)
}

// imageForSurface resolves only explicit SVG theme variables for the owning
// surface, preserving fixed brand colors and sharing the appearance-aware cache.
func (a *App) imageForSurface(source woxImage, size int, background woxui.Color) *woxui.Image {
	return a.imageStore.imageForTintAppearanceWithBaseKey(source, "", nil, size, size, themeColorIsDark(background), nil, false)
}

// imageForSurfaceWithKey reuses a caller-cached imageKey so repeated table frames
// avoid re-hashing large base64 PNG payloads on every scroll invalidation.
func (a *App) imageForSurfaceWithKey(source woxImage, baseKey string, size int, background woxui.Color) *woxui.Image {
	return a.imageStore.imageForTintAppearanceWithBaseKey(source, baseKey, nil, size, size, themeColorIsDark(background), nil, false)
}

// imageForTintAppearance captures appearance before asynchronous image decoding.
func (a *imageStore) imageForTintAppearance(source woxImage, tint *woxui.Color, svgWidth, svgHeight int, dark bool, themeIconColor *woxui.Color, viewport bool) *woxui.Image {
	return a.imageForTintAppearanceWithBaseKey(source, "", tint, svgWidth, svgHeight, dark, themeIconColor, viewport)
}

func (a *imageStore) imageForTintAppearanceWithBaseKey(source woxImage, baseKey string, tint *woxui.Color, svgWidth, svgHeight int, dark bool, themeIconColor *woxui.Color, viewport bool) *woxui.Image {
	if source.ImageType == "" || source.ImageData == "" {
		return nil
	}
	svgWidth = max(1, svgWidth)
	svgHeight = max(1, svgHeight)
	key, variantKey, dark := imageAppearanceCacheKeyWithBase(source, baseKey, tint, svgWidth, svgHeight, dark, themeIconColor)
	a.imageMu.Lock()
	if a.isDestroyed() {
		image := a.images[key]
		if image == nil {
			image = a.images[a.imageVariants[variantKey]]
		}
		a.imageMu.Unlock()
		return image
	}
	if viewport {
		if a.imageViewport == nil {
			a.imageViewport = map[string]struct{}{}
		}
		a.imageViewport[key] = struct{}{}
	}
	if a.imageVariants == nil {
		a.imageVariants = map[string]string{}
	}
	if a.imageVariantKeys == nil {
		a.imageVariantKeys = map[string]string{}
	}
	a.imageUseSequence++
	a.imageLastUsed[key] = a.imageUseSequence
	a.imageVariantKeys[key] = variantKey
	cachedImage := a.images[key]
	image := cachedImage
	if cachedImage == nil {
		image = a.images[a.imageVariants[variantKey]]
	}
	requestedSource, requested := a.imageRequested[key]
	retryLazy := false
	if source.ImageType == "lazyloadimage" && requested && a.imageErrors[key] != "" {
		var previous, current lazyImagePayload
		if json.Unmarshal([]byte(requestedSource), &previous) == nil && json.Unmarshal([]byte(source.ImageData), &current) == nil {
			// Tokens differ per row, so retry only for a new query, not every failed row.
			retryLazy = current.QueryID != "" && previous.QueryID != "" && current.QueryID != previous.QueryID
		}
	}
	if !retryLazy && (cachedImage != nil || requested && requestedSource == source.ImageData) {
		a.imageMu.Unlock()
		return image
	}
	a.imageRequested[key] = source.ImageData
	delete(a.imageErrors, key)
	a.imageMu.Unlock()
	util.Go(a.lifecycleCtx, "load launcher image", func() {
		a.loadImage(key, source, tint, svgWidth, svgHeight, dark, themeIconColor)
	})
	return image
}

func (a *imageStore) loadImage(key string, source woxImage, tint *woxui.Color, svgWidth, svgHeight int, dark bool, themeIconColor *woxui.Color) {
	if a.isDestroyed() {
		return
	}
	if source.ImageType == "lazyloadimage" {
		var payload lazyImagePayload
		if err := json.Unmarshal([]byte(source.ImageData), &payload); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, fmt.Sprintf("decode lazy result image payload failed: %s", diagnostic.ErrorKind(err)))
			a.storeImageError(key, err)
			return
		}
		if placeholder, err := decodeWoxImageWithTintDimensions(payload.Placeholder, tint, svgWidth, svgHeight, dark, themeIconColor); err == nil {
			a.storeImage(key, placeholder)
		}
		if payload.Token == "" {
			return
		}
		ctx, cancel := context.WithTimeout(a.lifecycleCtx, 10*time.Second)
		loaded, err := a.services.LoadLazyResultImage(ctx, a.sessionID, payload.Token)
		cancel()
		if err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, fmt.Sprintf("load lazy result image failed: %s", diagnostic.ErrorKind(err)))
			a.storeImageError(key, err)
			return
		}
		resolved := woxImage{ImageType: loaded.ImageType, ImageData: loaded.ImageData, TemplateColor: source.TemplateColor}
		image, err := decodeWoxImageWithTintDimensions(resolved, tint, svgWidth, svgHeight, dark, themeIconColor)
		if err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, fmt.Sprintf("decode resolved lazy result image failed: %s", diagnostic.ErrorKind(err)))
			a.storeImageError(key, err)
			return
		}
		a.storeImage(key, image)
		return
	}
	if source.ImageType == "url" || source.ImageType == "emoji" || source.ImageType == "fileicon" {
		ctx, cancel := context.WithTimeout(a.lifecycleCtx, 10*time.Second)
		loaded, err := a.services.ResolveImage(ctx, a.sessionID, common.WoxImage{ImageType: source.ImageType, ImageData: source.ImageData}, max(svgWidth, svgHeight))
		cancel()
		if err != nil {
			if !errors.Is(err, network.ErrOffline) {
				util.GetLogger().Warn(a.lifecycleCtx, fmt.Sprintf("resolve %s result image failed: %s", source.ImageType, diagnostic.ErrorKind(err)))
			}
			a.storeImageError(key, err)
			return
		}
		var image *woxui.Image
		if source.ImageType == "url" && loaded.ImageType == common.WoxImageTypeAbsolutePath && !loaded.IsSVG() && !loaded.IsAnimatedGif() {
			image, err = decodeRemoteRaster(a.lifecycleCtx, loaded, max(svgWidth, svgHeight), source.TemplateColor)
		} else {
			resolved := woxImage{ImageType: loaded.ImageType, ImageData: loaded.ImageData, TemplateColor: source.TemplateColor}
			image, err = decodeWoxImageWithTintDimensions(resolved, tint, svgWidth, svgHeight, dark, themeIconColor)
		}
		if err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, fmt.Sprintf("decode resolved %s result image failed: %s", source.ImageType, diagnostic.ErrorKind(err)))
			a.storeImageError(key, err)
			return
		}
		a.storeImage(key, image)
		return
	}

	image, err := decodeWoxImageWithTintDimensions(source, tint, svgWidth, svgHeight, dark, themeIconColor)
	if err != nil && source.ImageType == "absolute" && errors.Is(err, os.ErrNotExist) && a.services != nil {
		a.setImageDownloading(key, true)
		ctx, cancel := context.WithTimeout(a.lifecycleCtx, 30*time.Second)
		loaded, resolveErr := a.services.ResolveImage(ctx, a.sessionID, common.WoxImage{ImageType: source.ImageType, ImageData: source.ImageData}, max(svgWidth, svgHeight))
		cancel()
		if resolveErr == nil {
			resolved := woxImage{ImageType: loaded.ImageType, ImageData: loaded.ImageData, TemplateColor: source.TemplateColor}
			image, err = decodeWoxImageWithTintDimensions(resolved, tint, svgWidth, svgHeight, dark, themeIconColor)
		} else if !errors.Is(resolveErr, os.ErrNotExist) {
			err = resolveErr
		}
	}
	if err != nil {
		util.GetLogger().Warn(a.lifecycleCtx, fmt.Sprintf("decode %s result image failed: %s", source.ImageType, diagnostic.ErrorKind(err)))
		a.storeImageError(key, err)
		return
	}
	a.storeImage(key, image)
}

func (a *imageStore) storeImage(key string, image *woxui.Image) {
	if image == nil {
		return
	}
	if err := a.runOnUI("store launcher image", func() {
		if a.isDestroyed() {
			return
		}
		a.imageMu.Lock()
		a.insertImageLocked(key, image)
		if variantKey := a.imageVariantKeys[key]; variantKey != "" {
			if a.imageVariants == nil {
				a.imageVariants = map[string]string{}
			}
			a.imageVariants[variantKey] = key
		}
		a.imagesRevision.Add(1)
		delete(a.imageErrors, key)
		delete(a.imageDownloading, key)
		a.imageMu.Unlock()
		a.invalidateAllWindows()
	}); err != nil {
		util.GetLogger().Warn(a.lifecycleCtx, fmt.Sprintf("dispatch launcher image failed: %s", diagnostic.ErrorKind(err)))
	}
}

func (a *imageStore) setImageDownloading(key string, downloading bool) {
	if err := a.runOnUI("update launcher image downloading", func() {
		if a.isDestroyed() {
			return
		}
		a.imageMu.Lock()
		if downloading {
			if a.imageDownloading == nil {
				a.imageDownloading = map[string]bool{}
			}
			a.imageDownloading[key] = true
		} else {
			delete(a.imageDownloading, key)
		}
		a.imagesRevision.Add(1)
		a.imageMu.Unlock()
		a.invalidateAllWindows()
	}); err != nil {
		util.GetLogger().Warn(a.lifecycleCtx, fmt.Sprintf("dispatch launcher image downloading failed: %s", diagnostic.ErrorKind(err)))
	}
}

func (a *imageStore) storeImageError(key string, err error) {
	if dispatchErr := a.runOnUI("store launcher image error", func() {
		if a.isDestroyed() {
			return
		}
		a.imageMu.Lock()
		a.imageErrors[key] = err.Error()
		delete(a.imageDownloading, key)
		// Cached preview trees must rebuild when loading finishes with an error too.
		a.imagesRevision.Add(1)
		a.imageMu.Unlock()
		a.invalidateAllWindows()
	}); dispatchErr != nil {
		util.GetLogger().Warn(a.lifecycleCtx, fmt.Sprintf("dispatch launcher image error failed: %s", diagnostic.ErrorKind(dispatchErr)))
	}
}

// insertImageLocked stores one decoded image and evicts cold entries to the visible dual budget.
func (a *imageStore) insertImageLocked(key string, image *woxui.Image) {
	if a.images == nil {
		a.images = map[string]*woxui.Image{}
	}
	if existing, exists := a.images[key]; exists {
		a.imageCacheSize -= imageCacheBytes(existing)
		delete(a.images, key)
	}
	incoming := imageCacheBytes(image)
	if a.imageViewportPinned(key) {
		// Visible preview pixels are mandatory working memory, not evictable cache.
		// Charging them to the icon budget makes icons evict each other indefinitely.
		a.evictImagesToBudget(key, launcherImageCacheLimit, launcherImageCacheMaxBytes)
	} else if incoming > launcherImageCacheMaxBytes {
		a.clearImageCacheLocked(key)
	} else {
		a.evictImagesToBudget(key, launcherImageCacheLimit-1, launcherImageCacheMaxBytes-incoming)
	}
	a.images[key] = image
	a.imageCacheSize += incoming
}

// scheduleIdleImageTrim measures continuous hidden time and keeps one pending trim.
func (a *App) scheduleIdleImageTrim() {
	a.stopIdleImageTrim()
	ctx, cancel := context.WithCancel(a.lifecycleCtx)
	a.cancelIdleImageTrim = cancel
	util.Go(ctx, "trim hidden launcher images", func() {
		defer cancel()
		timer := time.NewTimer(10 * time.Second)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		if err := a.runOnUI("trim hidden launcher image cache", func() {
			if ctx.Err() == nil && !a.visible && !a.isDestroyed() {
				a.trimIdleImageCache()
			}
		}); err != nil {
			util.GetLogger().Warn(ctx, fmt.Sprintf("trim hidden launcher image cache: %v", err))
		}
	})
}

func (a *App) stopIdleImageTrim() {
	if a.cancelIdleImageTrim != nil {
		a.cancelIdleImageTrim()
		a.cancelIdleImageTrim = nil
	}
}

// trimIdleImageCache evicts cold decoded images while the launcher stays hidden.
// Must run on the UI thread like every other access to the image maps.
func (a *App) trimIdleImageCache() {
	if a.settingsWindow.open || a.onboarding.isOpen() {
		return
	}
	if !a.visible {
		a.motionPlan.releaseWarmPainter()
	}
	if !a.visible && !a.decoration.active && a.decoration.scene != nil {
		// The launcher edge also owns references to the accessory's textures.
		// The next show paints a full frame, so no hidden invalidation is needed.
		a.decoration.prepareGeneration++
		a.decoration.preparing = false
		a.decoration.edge = decoration.LauncherEdge{}
		a.decoration.scene.ReleaseImages()
		a.decoration.clearImageCache()
	}
	a.imageStore.trimIdle()
}

func (a *imageStore) imageCacheByteSizeLocked() int {
	if a.imageCacheSize < 0 {
		a.imageCacheSize = 0
	}
	return a.imageCacheSize
}

func (a *imageStore) clearImageCacheLocked(keepKey string) {
	for key := range a.images {
		if key == keepKey || a.imageViewportPinned(key) {
			continue
		}
		a.removeImageLocked(key)
	}
}

func (a *imageStore) imageViewportPinned(key string) bool {
	_, pinned := a.imageViewport[key]
	return pinned
}

// evictImagesToBudget drops the coldest images until both budgets fit, ordering candidates
// once instead of rescanning the map per eviction. Hiding the launcher can trim hundreds of
// entries in a single call, where the repeated-scan form degraded to O(k*n).
func (a *imageStore) evictImagesToBudget(keepKey string, maxCount, maxBytes int) {
	if len(a.images) <= maxCount && a.imageCacheSize <= maxBytes {
		return
	}
	count, bytes := len(a.images), a.imageCacheSize
	candidates := make([]string, 0, len(a.images))
	for key, image := range a.images {
		if a.imageViewportPinned(key) {
			count--
			bytes -= imageCacheBytes(image)
			continue
		}
		if key == keepKey {
			continue
		}
		candidates = append(candidates, key)
	}
	if count <= maxCount && bytes <= maxBytes {
		return
	}
	sort.Slice(candidates, func(first, second int) bool {
		return a.imageLastUsed[candidates[first]] < a.imageLastUsed[candidates[second]]
	})
	for _, key := range candidates {
		if count <= maxCount && bytes <= maxBytes {
			return
		}
		count--
		bytes -= imageCacheBytes(a.images[key])
		a.removeImageLocked(key)
	}
}

func (a *imageStore) removeImageLocked(key string) {
	if image, ok := a.images[key]; ok {
		a.imageCacheSize -= imageCacheBytes(image)
		if a.imageCacheSize < 0 {
			a.imageCacheSize = 0
		}
	}
	delete(a.images, key)
	if variantKey := a.imageVariantKeys[key]; variantKey != "" && a.imageVariants[variantKey] == key {
		delete(a.imageVariants, variantKey)
	}
	delete(a.imageVariantKeys, key)
	delete(a.imageRequested, key)
	delete(a.imageLastUsed, key)
	delete(a.imageErrors, key)
	delete(a.imageDownloading, key)
}

// imageDownloadingFor reports whether the viewport image request is currently downloading from cloud sync.
func (a *App) imageDownloadingFor(source woxImage, size int) bool {
	size = max(1, size)
	key, _, _ := imageAppearanceCacheKey(source, nil, size, size, a.appearance.palette.isDark(), nil)
	a.imageStore.imageMu.RLock()
	defer a.imageStore.imageMu.RUnlock()
	return a.imageStore.imageDownloading[key]
}

// imageErrorFor uses the same size and appearance as the viewport decode request.
func (a *App) imageErrorFor(source woxImage, size int) string {
	size = max(1, size)
	key, _, _ := imageAppearanceCacheKey(source, nil, size, size, a.appearance.palette.isDark(), nil)
	a.imageStore.imageMu.RLock()
	defer a.imageStore.imageMu.RUnlock()
	return a.imageStore.imageErrors[key]
}

// imageErrorForSurface mirrors imageForSurface so callers can stop loading indicators after fetch failures.
func (a *App) imageErrorForSurface(source woxImage, size int, background woxui.Color) string {
	size = max(1, size)
	key, _, _ := imageAppearanceCacheKey(source, nil, size, size, themeColorIsDark(background), nil)
	a.imageStore.imageMu.RLock()
	defer a.imageStore.imageMu.RUnlock()
	return a.imageStore.imageErrors[key]
}

func decodeWoxImage(source woxImage) (*woxui.Image, error) {
	return decodeWoxImageWithTint(source, nil, 256)
}

func decodeWoxImageWithTint(source woxImage, tint *woxui.Color, svgSize int) (*woxui.Image, error) {
	return decodeWoxImageWithTintDimensions(source, tint, svgSize, svgSize, false, nil)
}

// decodeWoxImageWithTintDimensions decodes vector sources at their requested width and height.
func decodeWoxImageWithTintDimensions(source woxImage, tint *woxui.Color, svgWidth, svgHeight int, dark bool, themeIconColor *woxui.Color) (*woxui.Image, error) {
	if source.TemplateColor != "" {
		if paint, ok := decodeThemeColor(source.TemplateColor); ok {
			// Explicit template paint wins over action-row tint. SVG artwork
			// retains fixed colors and only resolves opt-in theme paint.
			themeIconColor, tint = &paint, nil
		}
	}
	switch source.ImageType {
	case "absolute":
		local := common.NewWoxImageAbsolutePath(source.ImageData)
		if local.IsSVG() {
			data, err := local.SVGSource()
			if err != nil {
				return nil, err
			}
			return decodeSVGImage(data, svgWidth, svgHeight, tint, dark, themeIconColor)
		}
		file, err := os.Open(source.ImageData)
		if err != nil {
			return nil, err
		}
		defer file.Close()
		return decodeRasterIcon(file, max(svgWidth, svgHeight), source.TemplateColor)
	case "base64":
		encoded := source.ImageData
		if comma := strings.IndexByte(encoded, ','); comma >= 0 {
			encoded = encoded[comma+1:]
		}
		pixels, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return nil, err
		}
		if common.IsSVGDataURI(source.ImageData) || common.IsSVGBytes(pixels) {
			return decodeSVGImage(string(pixels), svgWidth, svgHeight, tint, dark, themeIconColor)
		}
		return decodeRasterIcon(bytes.NewReader(pixels), max(svgWidth, svgHeight), source.TemplateColor)
	case "svg":
		return decodeSVGImage(source.ImageData, svgWidth, svgHeight, tint, dark, themeIconColor)
	case "theme":
		return decodeThemeImage(source.ImageData)
	case "appicon":
		return decodeEmbeddedAppIcon(max(svgWidth, svgHeight))
	default:
		return nil, fmt.Errorf("unsupported Wox image type %q", source.ImageType)
	}
}

// decodeRemoteRaster preserves Lanczos filtering for store artwork without
// encoding the resized pixels as PNG and sending them back over RPC.
func decodeRemoteRaster(ctx context.Context, cached common.WoxImage, size int, template string) (*woxui.Image, error) {
	src, err := cached.ToImageWithContext(ctx)
	if err != nil {
		return nil, err
	}
	size = min(max(1, size), 2048)
	var decoded *woxui.Image
	if src.Bounds().Dx() > size || src.Bounds().Dy() > size {
		// Fit owns a packed NRGBA buffer. Premultiply in place before handing it
		// to the renderer so a large screenshot needs no second resized copy.
		fitted := imaging.Fit(src, size, size, imaging.Lanczos)
		rgba := &image.RGBA{Pix: fitted.Pix, Stride: fitted.Stride, Rect: fitted.Rect}
		draw.Draw(rgba, rgba.Bounds(), fitted, fitted.Rect.Min, draw.Src)
		decoded, err = woxui.NewImageFromPackedRGBA(rgba)
	} else {
		decoded, err = woxui.NewImage(src)
	}
	if err != nil {
		return nil, err
	}
	return applyRasterTemplate(decoded, template)
}

func decodeRasterIcon(reader io.Reader, size int, template string) (*woxui.Image, error) {
	decoded, err := woxui.DecodeImageMax(reader, size)
	if err != nil {
		return nil, err
	}
	return applyRasterTemplate(decoded, template)
}

// Paint through the alpha mask after resizing. Never mutate shared pixels or flatten animations.
func applyRasterTemplate(decoded *woxui.Image, template string) (*woxui.Image, error) {
	if template == "" || decoded.IsAnimated() {
		return decoded, nil
	}
	tint, ok := decodeThemeColor(template)
	if !ok {
		return decoded, nil
	}
	frame := image.NewRGBA(image.Rect(0, 0, decoded.Width, decoded.Height))
	copy(frame.Pix, decoded.NativePixels())
	tintPixels(frame.Pix, tint)
	return woxui.NewImageFromPackedRGBA(frame)
}

// decodeEmbeddedAppIcon keeps the caption-sized mark antialiased.
// The shared fast scaler stair-steps the rounded corners when 512 px becomes 20 px.
func decodeEmbeddedAppIcon(maxDimension int) (*woxui.Image, error) {
	decoded, _, err := image.Decode(bytes.NewReader(resource.GetAppIconPNG()))
	if err != nil {
		return nil, err
	}
	bounds := decoded.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if maxDimension > 0 && (width > maxDimension || height > maxDimension) {
		scale := float64(maxDimension) / float64(max(width, height))
		nextWidth := max(1, int(math.Round(float64(width)*scale)))
		nextHeight := max(1, int(math.Round(float64(height)*scale)))
		decoded = imaging.Resize(decoded, nextWidth, nextHeight, imaging.Lanczos)
	}
	return woxui.NewImage(decoded)
}

// tintPixels keeps antialiased edges in premultiplied RGBA.
func tintPixels(pixels []byte, tint woxui.Color) {
	for index := 0; index < len(pixels); index += 4 {
		alpha := uint8((uint16(pixels[index+3])*uint16(tint.A) + 127) / 255)
		pixels[index] = uint8((uint16(tint.R)*uint16(alpha) + 127) / 255)
		pixels[index+1] = uint8((uint16(tint.G)*uint16(alpha) + 127) / 255)
		pixels[index+2] = uint8((uint16(tint.B)*uint16(alpha) + 127) / 255)
		pixels[index+3] = alpha
	}
}

func decodeSVGImage(data string, width, height int, tint *woxui.Color, dark bool, themeIconColor *woxui.Color) (*woxui.Image, error) {
	// Resolve Wox's opt-in icon color without changing standard SVG currentColor semantics.
	iconColor := ""
	if themeIconColor != nil {
		iconColor = fmt.Sprintf("#%02x%02x%02x%02x", themeIconColor.R, themeIconColor.G, themeIconColor.B, themeIconColor.A)
	}
	data = common.ResolveSVGThemeColor(data, dark, iconColor)
	var currentColor color.Color
	if tint != nil {
		currentColor = color.NRGBA{R: tint.R, G: tint.G, B: tint.B, A: tint.A}
	}
	frames, delays, err := woxsvg.RenderFrames(data, width, height, currentColor)
	if err != nil {
		return nil, err
	}
	if tint != nil {
		for _, frame := range frames {
			tintPixels(frame.Pix, *tint)
		}
	}
	if len(frames) <= 1 {
		if len(frames) == 0 {
			return nil, fmt.Errorf("SVG produced no frames")
		}
		return woxui.NewImage(frames[0])
	}
	images := make([]image.Image, len(frames))
	for index, frame := range frames {
		images[index] = frame
	}
	return woxui.NewAnimatedImage(images, delays)
}

func decodeThemeImage(data string) (*woxui.Image, error) {
	var theme common.Theme
	if err := json.Unmarshal([]byte(data), &theme); err != nil {
		var legacy struct {
			AppBackgroundColor              string
			QueryBoxBackgroundColor         string
			ResultItemActiveBackgroundColor string
		}
		if legacyErr := json.Unmarshal([]byte(data), &legacy); legacyErr != nil {
			return nil, err
		}
		theme.AppBackgroundColor = legacy.AppBackgroundColor
		theme.QueryBoxBackgroundColor = legacy.QueryBoxBackgroundColor
		theme.ResultItemActiveBackgroundColor = legacy.ResultItemActiveBackgroundColor
	}
	return decodeSVGImage(common.ThemeSwatchSVG(theme), 128, 128, nil, false, nil)
}

// imageAppearanceCacheKey is the decoded-image cache id, including the appearance
// adjustments applied before decoding. dark is the value decode must use.
func imageAppearanceCacheKey(source woxImage, tint *woxui.Color, svgWidth, svgHeight int, dark bool, themeIconColor *woxui.Color) (string, string, bool) {
	return imageAppearanceCacheKeyWithBase(source, "", tint, svgWidth, svgHeight, dark, themeIconColor)
}

func imageAppearanceCacheKeyWithBase(source woxImage, baseKey string, tint *woxui.Color, svgWidth, svgHeight int, dark bool, themeIconColor *woxui.Color) (string, string, bool) {
	dark = tint == nil && dark
	switch source.ImageType {
	case "emoji", "fileicon", "appicon", "theme":
		dark = false
	case "absolute":
		// Extensionless sources are sniffed by the decoder, never on a frame cache lookup.
		dark = dark && common.MayBeSVGPath(source.ImageData)
	case "base64":
		dark = dark && common.IsSVGDataURI(source.ImageData)
	}
	if baseKey == "" {
		baseKey = imageKey(source)
	}
	if source.TemplateColor != "" {
		baseKey += "-template-" + source.TemplateColor
	}
	variantKey := imageVariantKeyForBase(baseKey, tint)
	key := baseKey
	if svgWidth == svgHeight {
		key += fmt.Sprintf("-svg-%d", svgWidth)
	} else {
		key += fmt.Sprintf("-svg-%dx%d", svgWidth, svgHeight)
	}
	if tint != nil {
		key += fmt.Sprintf("-tint-%02x%02x%02x%02x", tint.R, tint.G, tint.B, tint.A)
	}
	if dark {
		key += "-dark"
		variantKey += "-dark"
	}
	if themeIconColor != nil {
		colorKey := fmt.Sprintf("-icon-%02x%02x%02x%02x", themeIconColor.R, themeIconColor.G, themeIconColor.B, themeIconColor.A)
		key += colorKey
		variantKey += colorKey
	}
	return key, variantKey, dark
}

func writeHashString(h hash.Hash, value string) {
	if len(value) == 0 {
		return
	}
	// sha256.New does not implement io.StringWriter, so avoid copying large base64 strings.
	_, _ = h.Write(unsafe.Slice(unsafe.StringData(value), len(value)))
}

func imageKey(source woxImage) string {
	if source.ImageType == "lazyloadimage" {
		var payload lazyImagePayload
		if json.Unmarshal([]byte(source.ImageData), &payload) == nil && payload.CacheKey != "" {
			// Lazy authorization tokens change for every query and must not invalidate
			// an icon that was already resolved from the same stable source.
			return "lazy-" + payload.CacheKey
		}
	}
	hasher := sha256.New()
	writeHashString(hasher, source.ImageType)
	_, _ = hasher.Write([]byte{0})
	writeHashString(hasher, source.ImageData)
	var sum [sha256.Size]byte
	return hex.EncodeToString(hasher.Sum(sum[:0]))
}

// imageVariantKey identifies an image source and tint independently of its raster size.
func imageVariantKey(source woxImage, tint *woxui.Color) string {
	return imageVariantKeyForBase(imageKey(source), tint)
}

func imageVariantKeyForBase(baseKey string, tint *woxui.Color) string {
	if tint != nil {
		return baseKey + fmt.Sprintf("-tint-%02x%02x%02x%02x", tint.R, tint.G, tint.B, tint.A)
	}
	return baseKey
}
