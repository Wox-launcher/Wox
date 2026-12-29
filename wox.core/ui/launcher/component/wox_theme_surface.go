package component

import (
	"bytes"
	"context"
	"image"
	"image/draw"
	"strings"
	"wox/common"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
	"wox/util/diagnostic"
)

// ThemeSurfaceSet is prepared once when the palette changes, never inside a Boundary build.
type ThemeSurfaceSet struct {
	// Keep encoded package files available for drafts that replace drawings.
	SourceFiles    map[string][]byte
	Motion         *common.ThemeMotion
	Views          common.ThemeSurfaces
	Assets         map[string]*woxui.Image
	Budget         *woxwidget.ImageBudget
	Preview        func(LauncherDemoProps) woxwidget.Clip
	Items          map[string]*woxwidget.ImageSurface
	InactiveResult *woxwidget.ImageSurface
	ContentInsets  woxwidget.Insets
	hasImages      bool
}

func (s *ThemeSurfaceSet) UsesWoxView() bool { return s != nil && s.Views != nil }

// UsesImages also recognizes packaged images from inactive platform variants.
func (s *ThemeSurfaceSet) UsesImages() bool { return s != nil && s.hasImages }

func (s *ThemeSurfaceSet) Get(name string) *woxwidget.ImageSurface {
	if s == nil {
		return nil
	}
	return s.Items[name]
}

// SelectedResult keeps the source row recognizable while the action panel
// owns the focus indicator and active colors. Hovered rows never call this.
func (s *ThemeSurfaceSet) SelectedResult(active bool) *woxwidget.ImageSurface {
	if s == nil {
		return nil
	}
	if !active {
		return s.InactiveResult
	}
	return s.Get("ResultItemActive")
}

// Only opted-in WoxView layers follow the space left by controls.
// Packaged textures, borders and full-width layers keep the original bounds.
func (s *ThemeSurfaceSet) gapLayers(region string) *common.ThemeViewLayers {
	if s == nil || s.Views[region] == nil {
		return nil
	}
	v := s.Views[region].WoxView
	if v != nil && (v.Background != nil && v.Background.MinFreeWidth > 0 || v.Foreground != nil && v.Foreground.MinFreeWidth > 0) {
		return v
	}
	return nil
}

// SurfaceWithFreeSpace binds the measured insets to this layout only. The shared
// theme can be visible at another width in a preview at the same time.
func (s *ThemeSurfaceSet) SurfaceWithFreeSpace(region string, occupied woxwidget.Insets) *woxwidget.ImageSurface {
	surface := s.Get(region)
	layers := s.gapLayers(region)
	if surface == nil || layers == nil {
		return surface
	}
	fit := func(layer *common.ThemeViewLayer, paint woxwidget.SurfacePaint) woxwidget.SurfacePaint {
		if layer == nil || layer.MinFreeWidth == 0 || paint == nil {
			return paint
		}
		return func(list *woxui.DisplayList, r woxui.Rect, _ float32) {
			free := max(0, r.Width-occupied.Left-occupied.Right)
			if width := float32(layer.MinFreeWidth); layer.PreferCenter && free >= width {
				// Anchor to the whole surface so unrelated label changes cannot
				// move the decoration. Keep triggers on the same canvas.
				centered := (r.Width - width) / 2
				r.X += max(occupied.Left, min(centered, r.Width-occupied.Right-width))
				r.Width = width
			} else {
				r.X += occupied.Left
				r.Width = free
			}
			paint(list, r, 0)
		}
	}
	local := *surface
	local.Underlay = fit(layers.Background, local.Underlay)
	local.Overlay = fit(layers.Foreground, local.Overlay)
	return &local
}

// RoundedToolbarLayers keeps WoxView coordinates relative to the visible toolbar.
// Only the rounded material extends above it to hide the top corners.
func RoundedToolbarLayers(surface *woxwidget.ImageSurface, width, height, radius float32) (*woxwidget.ImageSurface, *woxwidget.ImageSurface) {
	back, front := surface.SplitOverlay(width, height, 0)
	if back != nil && back.Underlay != nil {
		local := *back
		underlay := back.Underlay
		local.Underlay = func(list *woxui.DisplayList, r woxui.Rect, corner float32) {
			list.PushClipRoundedRect(r, corner)
			r.Y += radius
			r.Height -= radius
			underlay(list, r, 0)
			list.PopClipRect()
		}
		back = &local
	}
	var foreground *woxwidget.ImageSurface
	if front != nil {
		foreground = &woxwidget.ImageSurface{Overlay: func(list *woxui.DisplayList, r woxui.Rect, _ float32) {
			list.PushClipRoundedRect(woxui.Rect{X: r.X, Y: r.Y - radius, Width: r.Width, Height: r.Height + radius}, radius)
			woxwidget.PaintStateless(nil, front, list, r)
			list.PopClipRect()
		}}
	}
	return back, foreground
}

// LoadThemeSurfaces decodes shared resources once and keeps invalid assets on the color fallback.
func LoadThemeSurfaces(definitions common.ThemeSurfaces, assets map[string][]byte, motions ...*common.ThemeMotion) *ThemeSurfaceSet {
	if len(definitions) == 0 && len(assets) == 0 {
		return nil
	}
	set := &ThemeSurfaceSet{SourceFiles: assets, Items: map[string]*woxwidget.ImageSurface{}, hasImages: len(assets) > 0}
	decoded := map[string]*image.RGBA{}
	images := map[string]*woxui.Image{}
	load := func(source string) *image.RGBA {
		if img, ok := decoded[source]; ok {
			return img
		}
		data := assets[source]
		config, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || config.Width <= 0 || config.Height <= 0 || int64(config.Width)*int64(config.Height) > 16<<20 {
			decoded[source] = nil
			return nil
		}
		size := config.Width * config.Height * 4
		if !set.Budget.Resize(0, size) {
			decoded[source] = nil
			return nil
		}
		img, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			set.Budget.Resize(size, 0)
			util.GetLogger().Warn(context.Background(), "decode theme image failed: "+diagnostic.ErrorKind(err))
			decoded[source] = nil
			return nil
		}
		// Tile layers and runtime images share one immutable packed source buffer.
		raster, ok := img.(*image.RGBA)
		if !ok {
			raster = image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
			draw.Draw(raster, raster.Bounds(), img, img.Bounds().Min, draw.Src)
		}
		decoded[source] = raster
		images[source], _ = woxui.NewImageFromPackedRGBA(raster)
		return raster
	}
	layer := func(def *common.ThemeSurfaceImage) *woxwidget.SurfaceImage {
		if def == nil {
			return nil
		}
		img := load(def.Source)
		if img == nil {
			return nil
		}
		result := &woxwidget.SurfaceImage{Budget: set.Budget}
		switch def.Mode {
		case "stretch":
			result.Image = images[def.Source]
		case "tile":
			result.Tile = img
			result.TileSize = woxui.Size{Width: float32(img.Bounds().Dx()), Height: float32(img.Bounds().Dy())}
			if def.Size != nil {
				result.TileSize = woxui.Size{Width: float32(def.Size.Width), Height: float32(def.Size.Height)}
			}
		case "nineSlice":
			if def.Slice == nil || def.Insets == nil {
				return nil
			}
			s := def.Slice
			w, h := img.Bounds().Dx(), img.Bounds().Dy()
			if s.Left+s.Right >= w || s.Top+s.Bottom >= h {
				util.GetLogger().Warn(context.Background(), "theme nineSlice exceeds source image")
				return nil
			}
			// Surfaces sharing a source keep one decoded raster; display-density slices are
			// derived at paint time instead of copying source pixels per surface.
			result.Source = img
			result.SliceColumns = [4]int{0, s.Left, w - s.Right, w}
			result.SliceRows = [4]int{0, s.Top, h - s.Bottom, h}
			result.Insets = themeSurfaceInsets(*def.Insets)
			if def.Repeat != nil {
				result.RepeatX = def.Repeat.X == "tile"
				result.RepeatY = def.Repeat.Y == "tile"
			}
			// The center uses the first nonzero authored border density as its pixel scale.
			result.PixelScale = 1
			for _, pair := range [][2]int{{s.Top, def.Insets.Top}, {s.Bottom, def.Insets.Bottom}, {s.Left, def.Insets.Left}, {s.Right, def.Insets.Right}} {
				if pair[0] > 0 && pair[1] > 0 {
					result.PixelScale = float32(pair[1]) / float32(pair[0])
					break
				}
			}
		}
		return result
	}
	if definitions.HasViews() {
		set.Views = definitions
		set.Budget = &woxwidget.ImageBudget{Limit: common.ThemeImageCacheBytes}
		set.Assets = images
		// The loader owns the packed image for all consumers, including sprite cells.
		if len(assets) > 0 {
			sources, err := definitions.AssetSources()
			if len(motions) > 0 && motions[0] != nil {
				var extra []string
				if err == nil {
					extra, err = motions[0].AssetSources()
				}
				sources = append(sources, extra...)
			}
			if err != nil {
				util.GetLogger().Warn(context.Background(), "read theme sources: "+diagnostic.ErrorKind(err))
			}
			for _, name := range sources {
				load(name)
			}
		}
	}
	for name, def := range definitions {
		if def == nil {
			continue
		}
		if def.Background != nil || def.Frame != nil || len(def.Decorations) > 0 {
			set.hasImages = true
		}
		surface := &woxwidget.ImageSurface{Background: layer(def.Background), Frame: layer(def.Frame)}
		if shadow := def.InnerShadow; shadow != nil {
			color, _ := common.ParseThemeColor(shadow.Color)
			surface.InnerShadow = &woxwidget.SurfaceInnerShadow{Color: woxui.Color{R: color.R, G: color.G, B: color.B, A: color.A}, Width: float32(shadow.Width), Radius: float32(shadow.Radius), Insets: themeSurfaceInsets(shadow.Insets)}
		}
		for _, d := range def.Decorations {
			if load(d.Source) == nil {
				continue
			}
			h, v := float32(.5), float32(.5)
			if strings.HasSuffix(d.Anchor, "Left") {
				h = 0
			}
			if strings.HasSuffix(d.Anchor, "Right") {
				h = 1
			}
			if strings.HasPrefix(d.Anchor, "top") {
				v = 0
			}
			if strings.HasPrefix(d.Anchor, "bottom") {
				v = 1
			}
			surface.Decorations = append(surface.Decorations, woxwidget.SurfaceDecoration{Image: images[d.Source], Horizontal: h, Vertical: v, Offset: woxui.Point{X: float32(d.Offset.X), Y: float32(d.Offset.Y)}, Size: woxui.Size{Width: float32(d.Size.Width), Height: float32(d.Size.Height)}})
		}
		if name == "App" && def.ContentInsets != nil {
			set.ContentInsets = themeSurfaceInsets(*def.ContentInsets)
		}
		set.Items[name] = surface
	}
	return set
}

func themeSurfaceInsets(v common.ThemeInsets) woxwidget.Insets {
	return woxwidget.Insets{Top: float32(v.Top), Right: float32(v.Right), Bottom: float32(v.Bottom), Left: float32(v.Left)}
}
