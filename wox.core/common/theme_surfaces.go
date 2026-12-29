package common

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// ThemeInsets uses logical units, except when used as an image's source Slice.
type ThemeInsets struct{ Top, Right, Bottom, Left int }
type ThemeSize struct{ Width, Height int }
type ThemeOffset struct{ X, Y int }

// ThemeSurface decorates an existing launcher region without replacing its controls.
type ThemeSurface struct {
	WoxView       *ThemeViewLayers   `json:",omitempty"`
	InnerShadow   *ThemeInnerShadow  `json:",omitempty"`
	Background    *ThemeSurfaceImage `json:",omitempty"`
	Frame         *ThemeSurfaceImage `json:",omitempty"`
	Decorations   []ThemeDecoration  `json:",omitempty"`
	ContentInsets *ThemeInsets       `json:",omitempty"`
}

// ThemeInnerShadow shades inward from an inset rounded panel in logical units.
type ThemeInnerShadow struct {
	Color  string
	Width  int
	Radius int
	Insets ThemeInsets
}

// ThemeSurfaceImage separates source pixel slices from destination logical insets.
type ThemeRepeat struct {
	X string `json:",omitempty"`
	Y string `json:",omitempty"`
}

type ThemeSurfaceImage struct {
	Repeat *ThemeRepeat `json:",omitempty"`
	Source string
	Mode   string
	Slice  *ThemeInsets `json:",omitempty"`
	Insets *ThemeInsets `json:",omitempty"`
	Size   *ThemeSize   `json:",omitempty"`
}

type ThemeDecoration struct {
	Source string
	Anchor string
	Offset ThemeOffset
	Size   ThemeSize
}

type ThemeRegion string

const (
	ThemeRegionApp              ThemeRegion = "App"
	ThemeRegionQueryBox         ThemeRegion = "QueryBox"
	ThemeRegionResultItemActive ThemeRegion = "ResultItemActive"
	ThemeRegionToolbar          ThemeRegion = "Toolbar"
	ThemeRegionPreview          ThemeRegion = "Preview"
	ThemeRegionActionContainer  ThemeRegion = "ActionContainer"
)

// ThemeRegions lists the supported surfaces in launcher preparation order.
func ThemeRegions() []ThemeRegion {
	return []ThemeRegion{ThemeRegionApp, ThemeRegionQueryBox, ThemeRegionResultItemActive, ThemeRegionToolbar, ThemeRegionPreview, ThemeRegionActionContainer}
}

// ThemeSurfaces uses fixed names; a nil surface explicitly clears an inherited region.
type ThemeSurfaces map[string]*ThemeSurface

// ValidThemeAssetPath rejects aliases and paths that are unsafe on any supported OS.
func ValidThemeAssetPath(name string) bool {
	if !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, "\\:\x00*?\"<>|") {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if strings.TrimRight(part, " .") != part {
			return false
		}
		base := strings.ToUpper(strings.SplitN(part, ".", 2)[0])
		if base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" || (len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '0' && base[3] <= '9') {
			return false
		}
	}
	return true
}

// UnmarshalJSON catches misspelled nested fields before a theme silently loses decoration.
func (s *ThemeSurface) UnmarshalJSON(data []byte) error {
	type plain ThemeSurface
	var value plain
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&value); err != nil {
		return err
	}
	*s = ThemeSurface(value)
	return nil
}

func validThemeImagePath(source string) bool {
	ext := strings.ToLower(path.Ext(source))
	return ValidThemeAssetPath(source) && (ext == ".png" || ext == ".jpg" || ext == ".jpeg")
}

// Validate checks all geometry before it reaches layout or image allocation.
func (s ThemeSurfaces) Validate() error {
	validInsets := func(v *ThemeInsets) bool {
		return v == nil || (v.Top >= 0 && v.Right >= 0 && v.Bottom >= 0 && v.Left >= 0 && v.Top <= 4096 && v.Right <= 4096 && v.Bottom <= 4096 && v.Left <= 4096)
	}
	groups := map[string]*ThemeViewLayer{}
	particles := 0
	for name, surface := range s {
		region := ThemeRegion(name)
		if !slices.Contains(ThemeRegions(), region) {
			return fmt.Errorf("unknown theme surface %q", name)
		}
		if surface == nil {
			continue
		}
		if v := surface.WoxView; v != nil {
			if err := v.validatePlaybackGroups(groups); err != nil {
				return fmt.Errorf("Surfaces.%s: %w", name, err)
			}
			p, err := v.validate(region)
			if err != nil {
				return err
			}
			particles += p
			if particles > ThemeViewMaxParticles {
				return fmt.Errorf("Surfaces.%s.WoxView: total particle capacity exceeds %d", name, ThemeViewMaxParticles)
			}
		}
		if shadow := surface.InnerShadow; shadow != nil {
			if _, ok := ParseThemeColor(shadow.Color); !ok || shadow.Width < 0 || shadow.Width > 64 || shadow.Radius < 0 || shadow.Radius > 4096 || !validInsets(&shadow.Insets) {
				return fmt.Errorf("%s: invalid InnerShadow color, width (0..64), radius or insets", name)
			}
		}
		if !validInsets(surface.ContentInsets) || (surface.ContentInsets != nil && region != ThemeRegionApp) {
			return fmt.Errorf("%s: ContentInsets is only supported on App and must be 0..4096", name)
		}
		for _, layer := range []*ThemeSurfaceImage{surface.Background, surface.Frame} {
			if layer == nil {
				continue
			}
			if !validThemeImagePath(layer.Source) || !validInsets(layer.Slice) || !validInsets(layer.Insets) {
				return fmt.Errorf("%s: invalid image path or insets", name)
			}
			if layer.Repeat != nil {
				if layer.Mode != "nineSlice" {
					return fmt.Errorf("%s: Repeat requires nineSlice", name)
				}
				for _, mode := range []string{layer.Repeat.X, layer.Repeat.Y} {
					if mode != "" && mode != "stretch" && mode != "tile" {
						return fmt.Errorf("%s: invalid Repeat mode %q", name, mode)
					}
				}
			}
			switch layer.Mode {
			case "stretch", "tile":
				if layer.Slice != nil || layer.Insets != nil {
					return fmt.Errorf("%s: Slice/Insets require nineSlice", name)
				}
			case "nineSlice":
				if layer.Slice == nil || layer.Insets == nil {
					return fmt.Errorf("%s: nineSlice requires Slice and Insets", name)
				}
			default:
				return fmt.Errorf("%s: invalid image mode %q", name, layer.Mode)
			}
			if layer.Size != nil && (layer.Mode != "tile" || !validThemeSize(*layer.Size)) {
				return fmt.Errorf("%s: Size requires tile mode and positive dimensions up to 4096", name)
			}
		}
		if len(surface.Decorations) > 16 {
			return fmt.Errorf("%s: too many decorations", name)
		}
		for _, d := range surface.Decorations {
			if !validThemeImagePath(d.Source) || !validThemeSize(d.Size) || d.Offset.X < -4096 || d.Offset.X > 4096 || d.Offset.Y < -4096 || d.Offset.Y > 4096 {
				return fmt.Errorf("%s: invalid decoration", name)
			}
			switch d.Anchor {
			case "topLeft", "topCenter", "topRight", "centerLeft", "center", "centerRight", "bottomLeft", "bottomCenter", "bottomRight":
			default:
				return fmt.Errorf("%s: invalid anchor %q", name, d.Anchor)
			}
		}
	}
	return nil
}

func validThemeSize(size ThemeSize) bool {
	return size.Width > 0 && size.Height > 0 && size.Width <= 4096 && size.Height <= 4096
}
