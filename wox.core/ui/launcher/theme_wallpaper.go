package launcher

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/png"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/disintegration/imaging"
	woxui "wox/ui/runtime"
	"wox/util"
	"wox/util/diagnostic"
	"wox/util/wallpaper"
)

const (
	demoWallpaperCacheVersion  = "v4-rounded-stage-1440x672-702x344"
	demoWallpaperWidth         = 1440
	demoWallpaperHeight        = 672
	demoWallpaperBlurredWidth  = 702
	demoWallpaperBlurredHeight = 344
	demoWallpaperCornerRadius  = 8
)

// preloadDemoWallpaper loads the shared desktop image only while a preview-owning window is open.
func (c *themeSettingsController) preloadDemoWallpaper(includeBlurred bool) {
	if (c.ThemeWallpaperImage() != nil && (!includeBlurred || c.ThemeWallpaperBlurred() != nil)) || c.ThemeWallpaperLoading() {
		return
	}
	c.SetThemeWallpaperLoading(true)
	c.SetThemeWallpaperLoadID(c.ThemeWallpaperLoadID() + 1)
	loadID := c.ThemeWallpaperLoadID()
	path := c.ThemeWallpaperPath()
	util.Go(c.lifecycleCtx, "load demo wallpaper", func() {
		c.loadDemoWallpaper(loadID, path, includeBlurred)
	})
}

// loadDemoWallpaper resolves and decodes the desktop image without blocking UI rendering.
func (c *themeSettingsController) loadDemoWallpaper(loadID uint64, path string, includeBlurred bool) {
	var err error
	if path == "" {
		path, err = wallpaper.GetSystemWallpaperPath()
	}
	if err == nil {
		if _, statErr := os.Stat(path); statErr != nil {
			err = statErr
		}
	}
	var wallpaperImage *woxui.Image
	var wallpaperBlurred *woxui.Image
	if err == nil {
		wallpaperImage, wallpaperBlurred, err = decodeDemoWallpaper(path, includeBlurred)
	}
	settingsOpen := false
	onboardingOpen := false
	_ = c.runOnUI("apply demo wallpaper", func() {
		if c.ThemeWallpaperLoadID() != loadID {
			return
		}
		c.SetThemeWallpaperLoading(false)
		settingsOpen = c.settings.open
		onboardingOpen = c.onboarding.isOpen()
		if err == nil && (settingsOpen || onboardingOpen) {
			c.SetThemeWallpaperPath(path)
			c.SetThemeWallpaperImage(wallpaperImage)
			c.SetThemeWallpaperBlurred(wallpaperBlurred)
		}
		if err == nil && settingsOpen {
			c.settings.invalidateSettingsWindow()
		}
		if err == nil && onboardingOpen {
			c.onboarding.invalidateOnboardingWindow()
		}
	})
	if err != nil {
		util.GetLogger().Error(c.lifecycleCtx, "load demo wallpaper failed: "+diagnostic.ErrorKind(err))
		return
	}
}

// releaseDemoWallpaperLocked prevents an in-flight load from restoring image memory after its window closes.
func (c *themeSettingsController) releaseDemoWallpaperLocked() {
	c.SetThemeWallpaperLoadID(c.ThemeWallpaperLoadID() + 1)
	c.SetThemeWallpaperPath("")
	c.SetThemeWallpaperImage(nil)
	c.SetThemeWallpaperBlurred(nil)
	c.SetThemeWallpaperLoading(false)
}

// decodeDemoWallpaper prepares the desktop image and optionally a blurred preview crop.
func decodeDemoWallpaper(path string, includeBlurred bool) (*woxui.Image, *woxui.Image, error) {
	return decodeDemoWallpaperWithCache(path, includeBlurred, util.GetLocation().GetImageCacheDirectory())
}

// decodeDemoWallpaperWithCache loads processed previews first and generates them only on a cache miss.
func decodeDemoWallpaperWithCache(path string, includeBlurred bool, cacheDirectory string) (*woxui.Image, *woxui.Image, error) {
	cacheKey, err := demoWallpaperCacheKey(path)
	if err != nil {
		return nil, nil, err
	}
	wallpaperCachePath := filepath.Join(cacheDirectory, "demo_wallpaper_"+cacheKey+".png")
	blurredCachePath := filepath.Join(cacheDirectory, "demo_wallpaper_blurred_"+cacheKey+".png")
	if wallpaperImage, wallpaperBlurred, ok := loadDemoWallpaperCache(wallpaperCachePath, blurredCachePath, includeBlurred); ok {
		return wallpaperImage, wallpaperBlurred, nil
	}

	path, err = prepareWallpaperDecodePath(path, cacheDirectory, cacheKey)
	if err != nil {
		return nil, nil, err
	}

	file, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer file.Close()
	const previewWidth = 2048
	source, err := wallpaper.DecodePreview(file, previewWidth)
	if err != nil {
		return nil, nil, err
	}
	bounds := source.Bounds()
	if bounds.Dx() > previewWidth {
		source = imaging.Resize(source, previewWidth, 0, imaging.CatmullRom)
	}
	stage := imaging.Fill(source, demoWallpaperWidth, demoWallpaperHeight, imaging.Center, imaging.Lanczos)
	maskDemoWallpaperRoundedCorners(stage, demoWallpaperCornerRadius)
	wallpaperImage, err := woxui.NewImage(stage)
	if err != nil {
		return nil, nil, err
	}
	if !includeBlurred {
		persistDemoWallpaperCache(cacheDirectory, wallpaperCachePath, stage)
		return wallpaperImage, nil, nil
	}
	logicalStage := imaging.Resize(stage, 900, 420, imaging.Lanczos)
	blurredStage := imaging.Blur(logicalStage, 24)
	blurredWindow := imaging.CropCenter(blurredStage, demoWallpaperBlurredWidth, demoWallpaperBlurredHeight)
	maskDemoWallpaperRoundedCorners(blurredWindow, demoWallpaperCornerRadius)
	wallpaperBlurred, err := woxui.NewImage(blurredWindow)
	if err != nil {
		return nil, nil, err
	}
	persistDemoWallpaperCache(cacheDirectory, wallpaperCachePath, stage)
	persistDemoWallpaperCache(cacheDirectory, blurredCachePath, blurredWindow)
	return wallpaperImage, wallpaperBlurred, nil
}

// prepareWallpaperDecodePath converts wallpaper formats that Go cannot decode directly into a cached PNG.
func prepareWallpaperDecodePath(path, cacheDirectory, cacheKey string) (string, error) {
	if !strings.EqualFold(filepath.Ext(path), ".jxl") {
		return path, nil
	}

	transcodedPath := filepath.Join(cacheDirectory, "demo_wallpaper_source_"+cacheKey+".png")
	if _, err := os.Stat(transcodedPath); err == nil {
		return transcodedPath, nil
	}
	if err := os.MkdirAll(cacheDirectory, 0755); err != nil {
		return "", err
	}

	if err := transcodeWallpaperToPNG(path, transcodedPath); err != nil {
		return "", err
	}
	return transcodedPath, nil
}

// transcodeWallpaperToPNG uses a local JXL decoder when the wallpaper format is not supported by image.Decode.
func transcodeWallpaperToPNG(sourcePath, targetPath string) error {
	if err := runWallpaperTranscoder("djxl", sourcePath, targetPath); err == nil {
		return nil
	}
	_ = os.Remove(targetPath)
	if err := runWallpaperTranscoder("magick", sourcePath, targetPath); err == nil {
		return nil
	}
	_ = os.Remove(targetPath)
	return errors.New("desktop wallpaper is in a format that could not be transcoded")
}

func runWallpaperTranscoder(command, sourcePath, targetPath string) error {
	if _, err := exec.LookPath(command); err != nil {
		return err
	}
	cmd := exec.Command(command, sourcePath, targetPath)
	return cmd.Run()
}

// demoWallpaperCacheKey invalidates processed previews when the source or rendering contract changes.
func demoWallpaperCacheKey(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	_, _ = io.WriteString(hash, demoWallpaperCacheVersion+"|")
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)[:12]), nil
}

// loadDemoWallpaperCache requires the complete cache pair before replacing the lightweight placeholder.
func loadDemoWallpaperCache(wallpaperPath, blurredPath string, includeBlurred bool) (*woxui.Image, *woxui.Image, bool) {
	wallpaperImage, err := decodeDemoWallpaperCacheFile(wallpaperPath)
	if err != nil {
		return nil, nil, false
	}
	if !includeBlurred {
		return wallpaperImage, nil, true
	}
	wallpaperBlurred, err := decodeDemoWallpaperCacheFile(blurredPath)
	if err != nil {
		return nil, nil, false
	}
	return wallpaperImage, wallpaperBlurred, true
}

// decodeDemoWallpaperCacheFile loads one bounded processed preview instead of the original desktop image.
func decodeDemoWallpaperCacheFile(path string) (*woxui.Image, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	decoded, err := woxui.DecodeImage(file)
	if err == nil {
		now := time.Now()
		_ = os.Chtimes(path, now, now)
	}
	return decoded, err
}

// persistDemoWallpaperCache keeps disk failures from hiding the already-generated in-memory preview.
func persistDemoWallpaperCache(cacheDirectory, path string, source image.Image) {
	if err := os.MkdirAll(cacheDirectory, 0755); err != nil {
		util.GetLogger().Warn(context.Background(), "create demo wallpaper cache directory failed: "+diagnostic.ErrorKind(err))
		return
	}
	if err := writeDemoWallpaperCache(path, source); err != nil {
		util.GetLogger().Warn(context.Background(), "write demo wallpaper cache failed: "+diagnostic.ErrorKind(err))
	}
}

// writeDemoWallpaperCache publishes a complete PNG without exposing partial files to readers.
func writeDemoWallpaperCache(path string, source image.Image) error {
	temporary, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := png.Encode(temporary, source); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryPath, path)
}

// maskDemoWallpaperRoundedCorners keeps preprocessed wallpaper layers inside the same rounded bounds as Flutter's clips.
func maskDemoWallpaperRoundedCorners(source *image.NRGBA, radius int) {
	if source == nil || radius <= 0 {
		return
	}
	bounds := source.Bounds()
	radius = min(radius, min(bounds.Dx(), bounds.Dy())/2)
	center := float64(radius)
	for y := 0; y < radius; y++ {
		for x := 0; x < radius; x++ {
			distance := math.Hypot(float64(x)+0.5-center, float64(y)+0.5-center)
			coverage := min(float64(1), max(float64(0), center+0.5-distance))
			if coverage >= 1 {
				continue
			}
			for _, point := range [][2]int{{x, y}, {bounds.Dx() - 1 - x, y}, {x, bounds.Dy() - 1 - y}, {bounds.Dx() - 1 - x, bounds.Dy() - 1 - y}} {
				offset := source.PixOffset(point[0], point[1])
				source.Pix[offset+3] = uint8(float64(source.Pix[offset+3])*coverage + 0.5)
			}
		}
	}
}
