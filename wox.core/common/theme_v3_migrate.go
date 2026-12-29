package common

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ConvertThemeToV3 is an explicit authoring operation. Parsing, applying and
// syncing a theme never call it. The caller chooses a separate output file.
func ConvertThemeToV3(data []byte) ([]byte, error) {
	var source Theme
	if err := json.Unmarshal(data, &source); err != nil {
		return nil, err
	}
	if source.SchemaVersion == 3 {
		return nil, fmt.Errorf("already v3")
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	legacy := source.SchemaVersion == 1
	if legacy {
		// Legacy aliases, missing integers and explicitly authored zero have their
		// original meanings only after decoding with the historical parser.
		normalized, err := json.Marshal(source)
		if err != nil {
			return nil, err
		}
		raw = nil
		if err = json.Unmarshal(normalized, &raw); err != nil {
			return nil, err
		}
		for base, value := range map[string]string{"BaseBackgroundColor": source.AppBackgroundColor, "BaseTextColor": source.ResultItemTitleColor, "BaseAccentColor": source.ResultItemActiveBackgroundColor} {
			if _, ok := ParseThemeColor(value); !ok {
				return nil, fmt.Errorf("cannot infer %s from legacy colors", base)
			}
			raw[base] = value
		}
	}
	// Root null means absent. Branch null still removes an inherited value.
	for key, value := range raw {
		if value == nil {
			delete(raw, key)
		}
	}
	out, err := convertV3Layer(raw, legacy)
	if err != nil {
		return nil, err
	}
	out["SchemaVersion"] = 3
	b, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	var check Theme
	if err = json.Unmarshal(b, &check); err != nil {
		return nil, err
	}
	return b, nil
}

// Copy sparse declarations rather than materializing v2 defaults. Surface
// trees and explicit nulls stay in their original platform branch.
func convertV3Layer(raw map[string]any, legacy bool) (map[string]any, error) {
	out := map[string]any{}
	for key, value := range raw {
		switch key {
		case "variants":
			variants := map[string]any{}
			for name, child := range v3Object(value) {
				branch, err := convertV3Layer(v3Object(child), legacy)
				if err != nil {
					return nil, fmt.Errorf("variants.%s: %w", name, err)
				}
				variants[name] = branch
			}
			out[key] = variants
			continue
		case "windows", "macos", "linux", themeBackgroundBlurField:
			if value == nil {
				continue
			}
			branch, err := convertV3Layer(v3Object(value), legacy)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", key, err)
			}
			out[key] = branch
			continue
		case "Surfaces", "I18n":
			out[key] = value
			continue
		}
		if themeIdentityFields[key] {
			out[key] = value
			continue
		}
		if legacy {
			if value == nil || value == "" {
				continue
			}
			switch key {
			case "ResultItemActiveBorderLeft", "ResultItemActiveBorderLeftWidth":
				key = "ResultItemActiveIndicatorWidth"
			case "ResultItemActiveBorderLeftColor":
				key = "ResultItemActiveIndicatorColor"
			case "ResultItemBorderLeft":
				key = "ResultItemBorderLeftWidth"
			}
		}
		if !legacy && !themeV2StyleFields[key] {
			continue
		}
		path, ok := themeV3Fields[key]
		if !ok {
			continue
		}
		parts := strings.Split(path, ".")
		parent := out
		for _, name := range parts[:len(parts)-1] {
			if parent[name] == nil {
				parent[name] = map[string]any{}
			}
			parent = v3Object(parent[name])
		}
		parent[parts[len(parts)-1]] = value
	}
	return out, nil
}
