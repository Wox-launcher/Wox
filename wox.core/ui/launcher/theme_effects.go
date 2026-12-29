package launcher

import (
	"wox/common"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// A native final pass must never erase a more specific color exception.
// Grayscale is idempotent, including when the source was already gray.
func (p uiPalette) monochromeWindow() bool {
	if p.effects == nil || p.v3 == nil {
		return false
	}
	e := p.v3.Effects
	if e.Default["Saturation"] != float64(0) {
		return false
	}
	neutral := func(fields map[string]any) bool {
		if v, ok := fields["Saturation"]; ok && v != float64(0) {
			return false
		}
		if v, ok := fields["Sepia"]; ok && v != float64(0) {
			return false
		}
		palette, _ := fields["Palette"].([]any)
		for _, item := range palette {
			c, ok := common.ParseThemeColor(item.(string))
			if !ok || c.R != c.G || c.G != c.B {
				return false
			}
		}
		return true
	}
	check := func(scope *common.ThemeEffects) bool {
		if !neutral(scope.Default) {
			return false
		}
		for _, role := range scope.Roles {
			if !neutral(role) {
				return false
			}
		}
		return true
	}
	if !check(&e) {
		return false
	}
	for _, scope := range e.Regions {
		if !check(scope) {
			return false
		}
	}
	return true
}

// Each window palette owns a bounded cache. The same immutable source can
// therefore appear filtered in a card and in full color in a preview.
type effectSet struct {
	regions map[string]*regionEffects
	cache   effectImageCache
}
type regionEffects struct {
	effects    common.ThemeEffects
	region     string
	transforms map[string]common.ColorTransform
	cache      *effectImageCache
}

const effectImageBudget = 12 << 20

type effectImageCache struct {
	images map[effectImage]*ui.Image
	bytes  int
}
type effectImage struct {
	id           uint64
	role, region string
}

func newEffectSet(v *common.ThemeV3) *effectSet {
	if v == nil || len(v.Effects.Default)+len(v.Effects.Roles)+len(v.Effects.Regions) == 0 {
		return nil
	}
	set := &effectSet{regions: map[string]*regionEffects{}}
	set.cache.images = make(map[effectImage]*ui.Image)
	for _, name := range []string{"App", "Homepage", "Results", "QueryBox", "Preview", "Actions", "Refinement", "Toolbar"} {
		set.regions[name] = &regionEffects{effects: v.Effects, region: name, transforms: map[string]common.ColorTransform{}, cache: &set.cache}
	}
	return set
}

// Match the launcher regions inside the miniature without filtering the
// surrounding settings controls or tinting cached source images.
func (s *effectSet) DemoFilter(region string) ui.PaintFilter {
	if s == nil || s.regions[region] == nil {
		return nil
	}
	return s.regions[region]
}
func (p uiPalette) scope(region string, child widget.Widget) widget.Widget {
	if p.effects == nil || child == nil {
		return child
	}
	return widget.PaintScope{Child: child, Filter: p.effects.regions[region]}
}
func (f *regionEffects) transform(role string) common.ColorTransform {
	t, ok := f.transforms[role]
	if !ok {
		t = f.effects.Transform(f.region, role)
		f.transforms[role] = t
	}
	return t
}
func (f *regionEffects) Color(role string, c ui.Color) ui.Color {
	t := f.transform(role)
	if !t.Identity() {
		c.R, c.G, c.B = t.RGB(c.R, c.G, c.B, 0, 0)
	}
	return c
}

// Image receives the raster selected for the actual display scale and GIF frame.
func (f *regionEffects) Image(role string, src *ui.Image) *ui.Image {
	t := f.transform(role)
	if src == nil || t.Identity() {
		return src
	}
	key := effectImage{src.ID(), role, f.region}
	cache := f.cache
	if img := cache.images[key]; img != nil {
		return img
	}
	out := src.MapRGB(t.RGB)
	if out != nil && out.PixelBytes() <= effectImageBudget {
		if cache.bytes+out.PixelBytes() > effectImageBudget || len(cache.images) >= 1024 {
			clear(cache.images)
			cache.bytes = 0
		}
		cache.images[key] = out
		cache.bytes += out.PixelBytes()
	}
	return out
}
