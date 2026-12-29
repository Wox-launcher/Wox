package common

import (
	"fmt"
	"image/color"
	"math"
)

// ThemeEffects separates inherited fields from explicit neutral values.
type ThemeEffects struct {
	Default map[string]any
	Roles   map[string]map[string]any
	Regions map[string]*ThemeEffects
}

type ColorTransform struct {
	Brightness, Contrast, HueRotate, Sepia, Invert, Saturation, Dither float64
	Posterize                                                          int
	Palette                                                            []color.NRGBA
}

var effectLimits = map[string]float64{"Brightness": 4, "Contrast": 4, "HueRotate": math.MaxFloat64, "Sepia": 1, "Invert": 1, "Saturation": 4, "Dither": 1, "Posterize": 256}

func decodeEffects(raw any, out *ThemeEffects) error {
	if raw == nil {
		return nil
	}
	return decodeEffectScope(raw, out, "Effects", true)
}

func decodeEffectScope(raw any, out *ThemeEffects, path string, root bool) error {
	m := v3Object(raw)
	if m == nil {
		return fmt.Errorf("%s: expected object", path)
	}
	for key, val := range m {
		p := path + "." + key
		switch key {
		case "Default":
			if err := validateEffectFields(val, p); err != nil {
				return err
			}
			out.Default = v3Object(val)
		case "Roles":
			if v3Object(val) == nil {
				return fmt.Errorf("%s: expected object", p)
			}
			out.Roles = map[string]map[string]any{}
			for role, fields := range v3Object(val) {
				if err := validateEffectFields(fields, p+"."+role); err != nil {
					return err
				}
				out.Roles[role] = v3Object(fields)
			}
		case "Regions":
			if !root || v3Object(val) == nil {
				return fmt.Errorf("%s: invalid regions", p)
			}
			out.Regions = map[string]*ThemeEffects{}
			for name, scope := range v3Object(val) {
				child := &ThemeEffects{}
				if err := decodeEffectScope(scope, child, p+"."+name, false); err != nil {
					return err
				}
				out.Regions[name] = child
			}
		}
	}
	return nil
}

func validateEffectFields(raw any, path string) error {
	if v3Object(raw) == nil {
		return fmt.Errorf("%s: expected object", path)
	}
	for k, v := range v3Object(raw) {
		if k == "Palette" {
			values, ok := v.([]any)
			if !ok || len(values) == 1 || len(values) > 256 {
				return fmt.Errorf("%s.Palette needs 0 or 2..256 colors", path)
			}
			for i, value := range values {
				css, _ := value.(string)
				if c, ok := ParseThemeColor(css); !ok || c.A != 255 {
					return fmt.Errorf("%s.Palette[%d]: expected opaque color", path, i)
				}
			}
		} else if limit, known := effectLimits[k]; known {
			n, ok := v.(float64)
			if !ok || n > limit || k != "HueRotate" && n < 0 || k == "Posterize" && (n == 1 || math.Trunc(n) != n) {
				return fmt.Errorf("%s.%s: invalid value", path, k)
			}
		}
	}
	return nil
}

// Transform resolves a target once, without filtering an already tinted parent.
func (e ThemeEffects) Transform(region, role string) ColorTransform {
	t := ColorTransform{Brightness: 1, Contrast: 1, Saturation: 1}
	for _, scope := range []*ThemeEffects{&e, e.Regions[region]} {
		if scope == nil {
			continue
		}
		for _, layer := range []map[string]any{scope.Default, scope.Roles[role]} {
			for k, v := range layer {
				n, _ := v.(float64)
				switch k {
				case "Brightness":
					t.Brightness = n
				case "Contrast":
					t.Contrast = n
				case "HueRotate":
					t.HueRotate = math.Mod(n, 360)
				case "Sepia":
					t.Sepia = n
				case "Invert":
					t.Invert = n
				case "Saturation":
					t.Saturation = n
				case "Posterize":
					t.Posterize = int(n)
				case "Dither":
					t.Dither = n
				case "Palette":
					t.Palette = nil
					for _, value := range v.([]any) {
						c, _ := ParseThemeColor(value.(string))
						t.Palette = append(t.Palette, c)
					}
				}
			}
		}
	}
	return t
}

func (t ColorTransform) Identity() bool {
	return t.Brightness == 1 && t.Contrast == 1 && t.HueRotate == 0 && t.Sepia == 0 && t.Invert == 0 && t.Saturation == 1 && t.Posterize == 0 && len(t.Palette) == 0
}

// RGB operates on straight sRGB. The caller owns alpha and premultiplication.
func (t ColorTransform) RGB(red, green, blue uint8, x, y int) (uint8, uint8, uint8) {
	r, g, b := float64(red), float64(green), float64(blue)
	scale := t.Brightness * t.Contrast
	offset := 127.5 * (1 - t.Contrast)
	r, g, b = r*scale+offset, g*scale+offset, b*scale+offset
	if t.HueRotate != 0 {
		s, c := math.Sincos(t.HueRotate * math.Pi / 180)
		l := .213*r + .715*g + .072*b
		r, g, b = l+(r-l)*c+(b-l)*s, l+(g-l)*c+(.143*r+.140*g-.283*b)*s, l+(b-l)*c+(l-r)*s
	}
	if q := t.Sepia; q > 0 {
		r, g, b = r+q*(-.607*r+.769*g+.189*b), g+q*(.349*r-.314*g+.168*b), b+q*(.272*r+.534*g-.869*b)
	}
	if q := t.Invert; q > 0 {
		r, g, b = r+q*(255-2*r), g+q*(255-2*g), b+q*(255-2*b)
	}
	l := .2126*r + .7152*g + .0722*b
	clamp := func(v float64) float64 { return min(255, max(0, l+(v-l)*t.Saturation)) }
	r, g, b = clamp(r), clamp(g), clamp(b)
	d := t.Dither * (float64([16]int{0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5}[(y&3)*4+(x&3)]) - 7.5) / 16
	if len(t.Palette) > 0 {
		best, second := math.MaxFloat64, math.MaxFloat64
		var a, z color.NRGBA
		for _, p := range t.Palette {
			dr, dg, db := r-float64(p.R), g-float64(p.G), b-float64(p.B)
			dist := dr*dr + dg*dg + db*db
			if dist < best {
				second, z = best, a
				best, a = dist, p
			} else if dist < second {
				second, z = dist, p
			}
		}
		if best > 0 && d > .5-math.Sqrt(best)/(math.Sqrt(best)+math.Sqrt(second)) {
			a = z
		}
		return a.R, a.G, a.B
	}
	quant := func(v float64) uint8 {
		if t.Posterize > 1 {
			step := 255 / float64(t.Posterize-1)
			v = math.Round(v/step+d) * step
		}
		return uint8(min(255, max(0, math.Round(v))))
	}
	return quant(r), quant(g), quant(b)
}
