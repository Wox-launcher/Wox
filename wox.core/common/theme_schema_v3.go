package common

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/klauspost/compress/s2"
)

// ThemeV3 is immutable after loading. Keep the sparse authored document
// separate from the resolved settings for the current display.
type ThemeV3 struct {
	source     *themeV3Source
	target     themeV3Target
	Components map[string]any
	Effects    ThemeEffects
	Motion     *ThemeMotion
}

// Keep the authored JSON for export and retargeting. A decoded drawing can
// contain hundreds of thousands of boxed coordinates, even when inactive.
type themeV3Source struct {
	document     map[string]themeV3Section
	assetSources []string
}

// Only export and display changes need the original artwork. Keep the
// resolved drawings directly accessible to animation and query code.
type themeV3Section struct {
	data   []byte
	packed bool
}

// MarshalJSON also restores the exact authored values for retargeting.
func (s themeV3Section) MarshalJSON() ([]byte, error) {
	if s.packed {
		return s2.Decode(nil, s.data)
	}
	return s.data, nil
}

// The zero target represents the base shared by all displays without overrides.
type themeV3Target struct {
	platform, variant string
	backgroundBlur    bool
}

func init() {
	registerThemeSchema(3, themeSchema{parse: parseThemeV3, marshal: marshalThemeV3, resolve: resolveThemeV3, colors: themeV2Colors})
}

var themeVarName = regexp.MustCompile("^[A-Za-z][A-Za-z0-9_]*$")
var v3Sections = map[string]bool{"Vars": true, "Base": true, "Components": true, "Effects": true, "Motion": true, "Surfaces": true}
var v3Platforms = []string{"windows", "macos", "linux"}

// parseThemeV3 validates the base and every selectable branch, including
// platforms the machine doing the installation cannot display.
func parseThemeV3(data []byte) (Theme, error) {
	var doc map[string]any
	if len(data) > ThemeViewMaxBytes {
		return Theme{}, fmt.Errorf("v3 document exceeds 4 MiB")
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return Theme{}, err
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, data); err != nil {
		return Theme{}, err
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(compact.Bytes(), &raw); err != nil {
		return Theme{}, err
	}
	if err := expandThemeDefinitions(doc); err != nil {
		return Theme{}, err
	}
	if err := checkThemeViewDocument(data); err != nil {
		return Theme{}, err
	}
	source := &themeV3Source{assetSources: collectThemeAssetSources(doc)}
	t, err := compileV3(source, doc)
	if err != nil {
		return Theme{}, err
	}
	for _, platform := range v3Platforms {
		if doc[platform] == nil {
			continue
		}
		if err := validateThemePlatformOverride(raw, platform, v3Sections); err != nil {
			return Theme{}, err
		}
		branch := v3Object(doc[platform])
		base := mergeV3(doc, branch, "")
		if _, err := compileV3(source, base); err != nil {
			return Theme{}, fmt.Errorf("%s: %w", platform, err)
		}
		for name, variant := range v3Object(branch["variants"]) {
			layer := mergeV3(base, v3Object(variant), "")
			if _, err := compileV3(source, layer); err != nil {
				return Theme{}, fmt.Errorf("%s.variants.%s: %w", platform, name, err)
			}
			if cap := v3Object(variant)[themeBackgroundBlurField]; cap != nil {
				if _, err := compileV3(source, mergeV3(layer, v3Object(cap), "")); err != nil {
					return Theme{}, fmt.Errorf("%s.variants.%s.backgroundBlur: %w", platform, name, err)
				}
			}
		}
	}
	// RawMessage owns each section, so the compacting buffer is now free
	// scratch. Copy just the compressed bytes to avoid pinning that buffer.
	source.document = make(map[string]themeV3Section, len(raw))
	scratch := compact.Bytes()
	for key, data := range raw {
		section := themeV3Section{data: data}
		if len(data) >= 64<<10 {
			scratch = s2.Encode(scratch[:0], data)
			if len(scratch) < len(data) {
				section = themeV3Section{data: bytes.Clone(scratch), packed: true}
			}
		}
		source.document[key] = section
	}
	return t, nil
}

func v3Object(v any) map[string]any { m, _ := v.(map[string]any); return m }

// mergeV3 copies only changed branches. A surface is a complete drawing;
// combining arbitrary subtrees would change node identity and animation timing.
func mergeV3(base, patch map[string]any, path string) map[string]any {
	out := maps.Clone(base)
	if out == nil {
		out = map[string]any{}
	}
	for key, value := range patch {
		if path == "" && !v3Sections[key] {
			continue
		}
		if value == nil {
			delete(out, key)
			continue
		}
		if child := v3Object(value); child != nil && path != "Surfaces" {
			next := key
			if path != "" {
				next = path + "." + key
			}
			value = mergeV3(v3Object(out[key]), child, next)
		}
		out[key] = value
	}
	return out
}

// resolveThemeV3 always starts from the original document, even after another target.
func resolveThemeV3(t Theme, platform, variant string, caps ...string) (Theme, error) {
	if t.V3 == nil || t.V3.source == nil {
		return Theme{}, fmt.Errorf("missing v3 document")
	}
	if platform == "darwin" {
		platform = "macos"
	}
	source := t.V3.source
	// The manager and the view can resolve the same selection in succession.
	// A different target must always start from the authored base.
	var target themeV3Target
	if layer := source.document[platform]; len(layer.data) > 0 && (layer.packed || string(layer.data) != "null") {
		target = themeV3Target{platform: platform, variant: variant, backgroundBlur: slices.Contains(caps, themeBackgroundBlurField)}
	}
	if t.V3.target == target {
		return t, nil
	}
	doc := make(map[string]any, len(source.document))
	for key, section := range source.document {
		if !v3Sections[key] && key != platform && key != "Definitions" {
			continue
		}
		raw, err := section.MarshalJSON()
		if err != nil {
			return Theme{}, err
		}
		var value any
		if err := json.Unmarshal(raw, &value); err != nil {
			return Theme{}, err
		}
		doc[key] = value
	}
	if err := expandThemeDefinitions(doc); err != nil {
		return Theme{}, err
	}
	layer := v3Object(doc[platform])
	merged := mergeV3(doc, layer, "")
	v := v3Object(v3Object(layer["variants"])[variant])
	merged = mergeV3(merged, v, "")
	if target.backgroundBlur {
		merged = mergeV3(merged, v3Object(v[themeBackgroundBlurField]), "")
	}
	v3Metadata(merged, t)
	result, err := compileV3(source, merged)
	if err != nil {
		return Theme{}, err
	}
	result.V3.target = target
	result.AssetFiles = t.AssetFiles
	return result, nil
}

// Only host-managed metadata changes when saving an installed or renamed theme.
func v3Metadata(doc map[string]any, t Theme) {
	for k, v := range map[string]any{"SchemaVersion": 3, "ThemeId": t.ThemeId, "ThemeName": t.ThemeName, "ThemeAuthor": t.ThemeAuthor, "ThemeUrl": t.ThemeUrl, "Version": t.Version, "MinWoxVersion": t.MinWoxVersion, "Description": t.Description, "IsSystem": t.IsSystem, "IsInstalled": t.IsInstalled, "IsAutoAppearance": t.IsAutoAppearance, "DarkThemeId": t.DarkThemeId, "LightThemeId": t.LightThemeId} {
		if v == "" || v == false {
			delete(doc, k)
		} else {
			doc[k] = v
		}
	}
	if t.I18n == nil {
		delete(doc, "I18n")
	} else {
		doc["I18n"] = t.I18n
	}
}

func marshalThemeV3(t Theme) ([]byte, error) {
	if t.V3 == nil {
		return nil, fmt.Errorf("missing v3 document")
	}
	doc := map[string]any{}
	if t.V3.source != nil {
		for k, v := range t.V3.source.document {
			doc[k] = v
		}
	}
	v3Metadata(doc, t)
	return json.Marshal(doc)
}

// compileV3 translates validated nested declarations to the existing default
// resolver. Only registered paths participate; flat legacy keys have no effect.
func compileV3(source *themeV3Source, merged map[string]any) (Theme, error) {
	var t Theme
	vars := v3Object(merged["Vars"])
	for key, v := range vars {
		if !themeVarName.MatchString(key) {
			return t, fmt.Errorf("Vars.%s: invalid name", key)
		}
		if _, ok := v.(float64); ok {
			continue
		}
		color, _ := v.(string)
		if _, ok := ParseThemeColor(color); !ok {
			return t, fmt.Errorf("Vars.%s: expected color or number", key)
		}
	}
	resolved := map[string]any{}
	for key := range v3Sections {
		value, ok := merged[key]
		if !ok {
			continue
		}
		if v3Object(value) == nil {
			return t, fmt.Errorf("%s must be an object", key)
		}
		if key == "Vars" {
			continue
		}
		v, err := substituteV3(value, vars, key, key, 0)
		if err != nil {
			return t, err
		}
		resolved[key] = v
	}
	flat := map[string]any{}
	for k, v := range merged {
		if themeIdentityFields[k] && k != "windows" && k != "macos" && k != "linux" {
			flat[k] = v
		}
	}
	flat["SchemaVersion"] = 3
	if v, ok := merged["I18n"]; ok {
		flat["I18n"] = v
	}
	for field, path := range themeV3Fields {
		if !themeV2StyleFields[field] {
			continue
		}
		var cur any = resolved
		for _, part := range strings.Split(path, ".") {
			cur = v3Object(cur)[part]
		}
		if cur != nil {
			flat[field] = cur
		}
	}
	for _, name := range []string{"BackgroundColor", "TextColor", "AccentColor"} {
		value, _ := flat["Base"+name].(string)
		if _, ok := ParseThemeColor(value); !ok {
			return t, fmt.Errorf("Base.%s: required color", name)
		}
	}
	profile := &ThemeV3{source: source, Components: v3Object(resolved["Components"])}
	if err := validateComponentTree(profile.Components, "Components", true); err != nil {
		return t, err
	}
	if err := decodeEffects(resolved["Effects"], &profile.Effects); err != nil {
		return t, err
	}
	if v := resolved["Motion"]; v != nil {
		b, err := json.Marshal(v)
		if err != nil {
			return t, err
		}
		if err = json.Unmarshal(b, &profile.Motion); err != nil {
			return t, fmt.Errorf("Motion: %w", err)
		}
		if err = profile.Motion.Validate(); err != nil {
			return t, err
		}
	}
	encoded, err := json.Marshal(flat)
	if err != nil {
		return t, err
	}
	// This projection contains only shared fields. Never dispatch a v3
	// document through the v2 parser or its override handling.
	type scalarStyles ThemeSchemaV2
	var styles scalarStyles
	if err = json.Unmarshal(encoded, &styles); err == nil {
		err = resolveThemeStyles(ThemeSchemaV2(styles), &t)
	}
	if err != nil {
		msg := v3FieldName.ReplaceAllStringFunc(err.Error(), func(field string) string {
			if path, ok := themeV3Fields[field]; ok {
				return path
			}
			return field
		})
		return Theme{}, fmt.Errorf("v3: %s", msg)
	}
	// Surface drawings never enter the frozen v2 surface decoder.
	if value, ok := resolved["Surfaces"]; ok {
		data, err := json.Marshal(value)
		if err != nil {
			return Theme{}, err
		}
		if err = json.Unmarshal(data, &t.Surfaces); err != nil {
			return Theme{}, fmt.Errorf("Surfaces: %w", err)
		}
		if err = t.Surfaces.Validate(); err != nil {
			return Theme{}, err
		}
	}
	if profile.Motion != nil {
		app := t.Surfaces["App"]
		for name, clip := range profile.Motion.Clips {
			if clip.Layer == MotionOuter && (app == nil || app.WoxView == nil || app.WoxView.OuterDecoration == nil) {
				return Theme{}, fmt.Errorf("Motion.Clips.%s requires Surfaces.App.WoxView.OuterDecoration", name)
			}
		}
	}
	applyV3ResultStyles(&t, profile)
	if profile.Motion != nil && profile.Motion.particles > 0 {
		total := profile.Motion.particles
		for name, surface := range t.Surfaces {
			if surface == nil || surface.WoxView == nil {
				continue
			}
			count, err := surface.WoxView.validate(ThemeRegion(name))
			if err != nil {
				return Theme{}, err
			}
			total += count
		}
		if total > ThemeViewMaxParticles {
			return Theme{}, fmt.Errorf("Motion and Surfaces exceed %d particles", ThemeViewMaxParticles)
		}
	}
	t.V3 = profile
	return t, nil
}

// Resolve v3-only leaves after the shared color and geometry defaults.
// Reading the active layer directly avoids inheriting a normal tail fill.
func applyV3ResultStyles(t *Theme, profile *ThemeV3) {
	normal := v3Object(profile.Components["ResultItem"])
	active := v3Object(v3Object(normal["States"])["Active"])
	geometry := func(key string) *int {
		if value, ok := normal[key].(float64); ok {
			n := int(value)
			return &n
		}
		return nil
	}
	t.ResultItemTailBorderRadius = geometry("TailBorderRadius")
	t.ResultItemTailPaddingHorizontal = geometry("TailPaddingHorizontal")
	t.ResultItemTailPaddingVertical = geometry("TailPaddingVertical")
	colors := t.source.(*themeV2Source).colors
	for key, value := range map[string]any{
		"ResultItemActiveIconColor":           active["IconColor"],
		"ResultItemTailBackgroundColor":       normal["TailBackgroundColor"],
		"ResultItemActiveTailBackgroundColor": active["TailBackgroundColor"],
	} {
		if css, ok := value.(string); ok {
			parsed, _ := ParseThemeColor(css)
			colors[key] = themeColorOpacity(parsed, 1)
		}
	}
	t.ResultItemActiveIconColor = colors["ResultItemActiveIconColor"]
}

// Only translate complete identifiers, including overlapping field names.
var v3FieldName = regexp.MustCompile(`\b[A-Za-z][A-Za-z0-9_]*\b`)

// Targeted styles bypass v2 decoding. Derive their numeric types from the
// same projection, including leaves nested in state declarations.
var v3NumericProperties = func() map[string]string {
	fields := map[string]string{}
	for field, path := range themeV3Fields {
		if !strings.HasPrefix(path, "Components.") || strings.HasSuffix(path, "Color") {
			continue
		}
		parts := strings.Split(path, ".")
		fields[parts[1]+"."+parts[len(parts)-1]] = field
	}
	return fields
}()

// Unknown optional declarations stay in the source but do not participate
// in reference resolution. WoxView validates its own drawing properties.
var v3KnownLeaves = func() map[string]bool {
	out := map[string]bool{}
	for _, path := range themeV3Fields {
		if !strings.HasPrefix(path, "Effects.") {
			out[path[strings.LastIndexByte(path, '.')+1:]] = true
		}
	}
	for _, k := range strings.Fields("CoverRadius LineWidth LineStyle TextColor AccentColor FocusRingColor SuccessColor ErrorColor ChangeColor LabelColor ValueColor ProgressColor TrackColor PageDotColor ActivePageDotColor ButtonColor ButtonBackgroundColor ButtonHoverBackgroundColor LineColor FillColor") {
		out[k] = true
	}
	return out
}()

// References are whole values, never interpolated into strings or asset paths.
func substituteV3(v any, vars map[string]any, path, key string, depth int) (any, error) {
	if depth > 96 {
		return nil, fmt.Errorf("%s: too deeply nested", path)
	}
	switch x := v.(type) {
	case map[string]any:
		if _, unresolved := x["$ref"]; unresolved {
			return nil, fmt.Errorf("%s: unresolved $ref, use a local definition in Surfaces or Motion", path)
		}
		out := make(map[string]any, len(x))
		for k, val := range x {
			item, err := substituteV3(val, vars, path+"."+k, k, depth+1)
			if err != nil {
				return nil, err
			}
			out[k] = item
		}
		return out, nil
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			item, err := substituteV3(val, vars, fmt.Sprintf("%s[%d]", path, i), key, depth+1)
			if err != nil {
				return nil, err
			}
			out[i] = item
		}
		return out, nil
	case string:
		if !strings.HasPrefix(x, "$vars.") {
			return x, nil
		}
		switch strings.ToLower(key) {
		case "text", "label", "source", "imagedata", "type", "id", "on", "play", "region", "layer", "name", "key", "interrupt", "frontlayer", "linestyle", "imagetype":
			return x, nil
		}
		if strings.HasPrefix(path, "Effects.") {
			if _, ok := effectLimits[key]; !ok && key != "Palette" {
				return x, nil
			}
		} else if !v3KnownLeaves[key] && (strings.HasPrefix(path, "Components.") || strings.HasPrefix(path, "Base.")) {
			return x, nil
		}
		val, ok := vars[strings.TrimPrefix(x, "$vars.")]
		if !ok {
			return nil, fmt.Errorf("%s: undefined %s", path, x)
		}
		return val, nil
	}
	return v, nil
}

// HasPluginResultStyle allows grid cells to retain their native selection
// treatment when a theme only supplies generic list colors.
func (p *ThemeV3) HasPluginResultStyle(id string) bool {
	if p == nil || id == "" {
		return false
	}
	return len(v3Object(v3Object(v3Object(p.Components["Plugins"])[id])["ResultItem"])) > 0
}

// ComponentsFor overlays declarations within each state before applying the
// next state. Widget IDs are keys, never split on punctuation.
func (p *ThemeV3) ComponentsFor(component, pluginID, widgetID string, states ...string) map[string]any {
	if p == nil {
		return nil
	}
	return p.ComponentGroupsFor([]string{component}, pluginID, widgetID, states...)
}

// Resolve generic and template styles per specificity, then per state.
func (p *ThemeV3) ComponentGroupsFor(groups []string, pluginID, widgetID string, states ...string) map[string]any {
	if p == nil {
		return nil
	}
	plugin := v3Object(v3Object(p.Components["Plugins"])[pluginID])
	card := v3Object(v3Object(plugin["Widgets"])[widgetID])
	var layers []map[string]any
	for _, group := range []map[string]any{p.Components, plugin, card} {
		for _, name := range groups {
			if layer := v3Object(group[name]); layer != nil {
				layers = append(layers, layer)
			}
		}
	}
	var out map[string]any
	for _, state := range append([]string{""}, states...) {
		for _, fields := range layers {
			if state != "" {
				fields = v3Object(v3Object(fields["States"])[state])
			}
			for k, v := range fields {
				if k != "States" {
					if out == nil {
						out = map[string]any{}
					}
					out[k] = v
				}
			}
		}
	}
	return out
}

// validateComponentTree checks the same typed leaves in global and targeted styles.
func validateComponentTree(tree map[string]any, path string, allowPlugins bool) error {
	for name, raw := range tree {
		full := path + "." + name
		group := v3Object(raw)
		if name == "Plugins" && allowPlugins || name == "Widgets" && !allowPlugins && strings.HasPrefix(path, "Components.Plugins.") && !strings.Contains(path, ".Widgets.") {
			if group == nil {
				return fmt.Errorf("%s must be an object", full)
			}
			for id, item := range group {
				if id == "" || v3Object(item) == nil {
					return fmt.Errorf("%s: invalid target %q", full, id)
				}
				if err := validateComponentTree(v3Object(item), full+"."+id, false); err != nil {
					return err
				}
			}
			continue
		}
		known := false
		for _, p := range themeV3Fields {
			if strings.HasPrefix(p, "Components."+name+".") {
				known = true
				break
			}
		}
		switch name {
		case "WidgetCharts", "WidgetGauges", "WidgetTimer", "WidgetList", "WidgetStats", "WidgetStatus", "WidgetMedia":
			known = true
		}
		if !known {
			continue
		}
		if group == nil {
			return fmt.Errorf("%s must be an object", full)
		}
		if err := validateV3Properties(group, name, full, true); err != nil {
			return err
		}
	}
	return nil
}

func validateV3Properties(group map[string]any, name, path string, states bool) error {
	for k, v := range group {
		full := path + "." + k
		if k == "States" && states {
			if v3Object(v) == nil {
				return fmt.Errorf("%s must be an object", full)
			}
			for state, patch := range v3Object(v) {
				switch state {
				case "Positive", "Negative", "Neutral", "Hover", "Active", "ActiveHover", "Pressed", "Focus", "Disabled":
				default:
					continue
				}
				if v3Object(patch) == nil {
					return fmt.Errorf("%s.%s must be an object", full, state)
				}
				if err := validateV3Properties(v3Object(patch), name, full+"."+state, false); err != nil {
					return err
				}
			}
		} else if strings.HasSuffix(k, "Color") && v3KnownLeaves[k] {
			c, _ := v.(string)
			if _, ok := ParseThemeColor(c); !ok {
				return fmt.Errorf("%s: invalid color", full)
			}
		} else if field, known := v3NumericProperties[name+"."+k]; known {
			n, ok := v.(float64)
			if limit, material := ThemeMaterialFieldLimit(field); material {
				if !ok || n < 0 || n > limit {
					return fmt.Errorf("%s: expected [0,%g]", full, limit)
				}
			} else if !ok || n < 0 || n >= float64(math.MaxInt64) || math.Trunc(n) != n {
				return fmt.Errorf("%s: expected a non-negative integer", full)
			}
		} else if k == "CoverRadius" {
			n, ok := v.(float64)
			if !ok || n < 0 || n > 512 {
				return fmt.Errorf("%s: expected [0,512]", full)
			}
		} else if k == "LineWidth" {
			n, ok := v.(float64)
			if !ok || n <= 0 || n > 64 {
				return fmt.Errorf("%s: expected (0,64]", full)
			}
		} else if k == "LineStyle" && v != "Solid" && v != "Dashed" && v != "Dotted" {
			return fmt.Errorf("%s: invalid line style", full)
		}
	}
	return nil
}
