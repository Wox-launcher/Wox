package extension

import (
	"context"
	"encoding/json"
	"strings"
	"wox/i18n"
	"wox/plugin"
)

// CommandRoute resolves only an enabled command from the live generation. A sole command has an implicit route.
func CommandRoute(instance *plugin.Instance, name string) (string, bool) {
	p, ok := instance.Implementation().(*extensionPlugin)
	if !ok {
		return "", false
	}
	for _, c := range p.descriptor.Commands {
		if c.Name == name {
			if len(p.descriptor.Commands) == 1 {
				return "", true
			}
			return c.Name, true
		}
	}
	return "", false
}

// Preview describes the static checks only. No source code is run and no paths or setting values are disclosed.
func (d *Descriptor) Preview(ctx context.Context, raw map[string]json.RawMessage) string {
	describe := func(key string) string { return i18n.GetI18nManager().TranslateWox(ctx, "plugin_raycast_"+key) }
	var lines []string
	values, skipped := d.ImportPreferences(raw)
	needsSetup := func(prefs []Preference, prefix string) bool {
		for _, p := range prefs {
			if p.Required == nil || !*p.Required || p.Type == prefCheckbox {
				continue
			}
			text, found := values[prefix+p.Name]
			if !found {
				if p.confirmDefault() {
					return true
				}
				text = p.defaultText()
			}
			if _, valid := p.runtimeValue(text); !valid || strings.TrimSpace(text) == "" {
				return true
			}
		}
		return false
	}
	var ready, setup []string
	missing := needsSetup(d.Manifest.Preferences, "preference:")
	for _, c := range d.Commands {
		if missing || needsSetup(c.Preferences, "command:"+c.Name+":") {
			setup = append(setup, c.Title)
		} else {
			ready = append(ready, c.Title)
		}
	}
	if len(ready) > 0 {
		lines = append(lines, describe("unverified")+" · "+strings.Join(ready, ", "))
	}
	if len(setup) > 0 {
		lines = append(lines, describe("setup")+" · "+strings.Join(setup, ", "))
	}
	for _, issue := range d.Issues {
		lines = append(lines, issue.Command+" · "+describe(string(issue.Reason)))
	}
	if missing := d.missingDependencies(); len(missing) > 0 {
		lines = append(lines, describe("dependency")+" · "+strings.Join(missing, ", "))
	}
	if len(skipped) > 0 {
		for _, key := range skipped {
			reason := "invalid_value"
			if d.LocalSetting(key) {
				reason = "invalid_local"
			}
			lines = append(lines, describe("skipped")+" · "+key+" · "+describe(reason))
		}
	}
	for key := range values {
		if d.LocalSetting(key) {
			lines = append(lines, describe("local"))
			break
		}
	}
	return strings.Join(lines, "\n")
}
