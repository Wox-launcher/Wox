package common

import (
	"encoding/json"
	"fmt"
)

// Expand local fragments only in paint sections, before platform merging,
// variable substitution, asset discovery and the normal WoxView checks.
// The sparse source document retained for export is never modified.
func expandThemeDefinitions(doc map[string]any) error {
	raw, ok := doc["Definitions"]
	if !ok {
		return nil
	}
	defs := v3Object(raw)
	if defs == nil || len(defs) > 512 {
		return fmt.Errorf("Definitions: expected an object with at most 512 entries")
	}
	r := themeDefinitions{defs: defs, sizes: make(map[string]fragmentSize), visiting: make(map[string]bool)}
	for name, value := range defs {
		if !themeVarName.MatchString(name) || len(name) > 64 {
			return fmt.Errorf("Definitions: invalid name %q", name)
		}
		switch value.(type) {
		case map[string]any, []any:
		default:
			return fmt.Errorf("Definitions.%s: expected an object or array", name)
		}
	}
	// Check unused definitions too. Memoize expanded sizes to bound fan-out
	// before materializing potentially exponential trees.
	for name := range defs {
		if _, err := r.resolve(name, 0); err != nil {
			return err
		}
	}
	delete(doc, "Definitions")
	remaining := ThemeViewMaxBytes
	sections := func(branch map[string]any) error {
		for _, key := range []string{"Motion", "Surfaces"} {
			if value, exists := branch[key]; exists {
				expanded, size, err := r.expand(value, 0)
				if err != nil {
					return fmt.Errorf("%s: %w", key, err)
				}
				remaining -= size.bytes
				if remaining < 0 {
					return fmt.Errorf("expanded theme exceeds 4 MiB")
				}
				branch[key] = expanded
			}
		}
		return nil
	}
	if err := sections(doc); err != nil {
		return err
	}
	for _, platform := range v3Platforms {
		branch := v3Object(doc[platform])
		if err := sections(branch); err != nil {
			return err
		}
		for _, variant := range v3Object(branch["variants"]) {
			if err := sections(v3Object(variant)); err != nil {
				return err
			}
			if err := sections(v3Object(v3Object(variant)[themeBackgroundBlurField])); err != nil {
				return err
			}
		}
	}
	data, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	if len(data) > ThemeViewMaxBytes {
		return fmt.Errorf("expanded theme exceeds 4 MiB")
	}
	return checkThemeViewDocument(data)
}

// Cache both bounds so a shared subtree cannot avoid the depth limit
// depending on which definition happened to be visited first.
type fragmentSize struct {
	bytes, depth int
}

type themeDefinitions struct {
	defs     map[string]any
	sizes    map[string]fragmentSize
	visiting map[string]bool
}

// The dependency graph shares immutable fragments. Variable resolution later
// copies each occurrence with its own destination path and context.
func (r *themeDefinitions) resolve(name string, depth int) (fragmentSize, error) {
	if size, ok := r.sizes[name]; ok {
		return size, nil
	}
	v, ok := r.defs[name]
	if !ok {
		return fragmentSize{}, fmt.Errorf("undefined theme reference %q", name)
	}
	if r.visiting[name] {
		return fragmentSize{}, fmt.Errorf("cyclic theme reference %q", name)
	}
	r.visiting[name] = true
	expanded, size, err := r.expand(v, depth+1)
	if err != nil {
		return fragmentSize{}, fmt.Errorf("Definitions.%s: %w", name, err)
	}
	delete(r.visiting, name)
	size.depth++
	r.sizes[name] = size
	if size.depth > 96 {
		return fragmentSize{}, fmt.Errorf("theme reference nesting exceeds 96")
	}
	r.defs[name] = expanded
	return size, nil
}

// Count the JSON bytes of every occurrence, even when the value is shared.
func (r *themeDefinitions) expand(value any, depth int) (any, fragmentSize, error) {
	if depth > 96 {
		return nil, fragmentSize{}, fmt.Errorf("theme reference nesting exceeds 96")
	}
	size := fragmentSize{bytes: 2}
	switch v := value.(type) {
	case map[string]any:
		if len(v) > 0 {
			size.bytes--
		} // No trailing comma.
		if ref, ok := v["$ref"]; ok {
			name, ok := ref.(string)
			if !ok || len(v) != 1 {
				return nil, fragmentSize{}, fmt.Errorf("$ref requires a single local name and no other fields")
			}
			n, err := r.resolve(name, depth)
			if err == nil && depth+n.depth > 96 {
				return nil, fragmentSize{}, fmt.Errorf("theme reference nesting exceeds 96")
			}
			return r.defs[name], n, err
		}
		for k, item := range v {
			child, n, err := r.expand(item, depth+1)
			if err != nil {
				return nil, fragmentSize{}, err
			}
			v[k] = child
			key, _ := json.Marshal(k)
			size.bytes += len(key) + 2 + n.bytes
			size.depth = max(size.depth, n.depth+1)
			if size.bytes > ThemeViewMaxBytes {
				return nil, fragmentSize{}, fmt.Errorf("expanded theme exceeds 4 MiB")
			}
		}
	case []any:
		if len(v) > 0 {
			size.bytes--
		}
		for i, item := range v {
			child, n, err := r.expand(item, depth+1)
			if err != nil {
				return nil, fragmentSize{}, err
			}
			v[i] = child
			size.bytes += n.bytes + 1
			size.depth = max(size.depth, n.depth+1)
			if size.bytes > ThemeViewMaxBytes {
				return nil, fragmentSize{}, fmt.Errorf("expanded theme exceeds 4 MiB")
			}
		}
	default:
		data, _ := json.Marshal(v)
		size.bytes = len(data)
	}
	return value, size, nil
}
