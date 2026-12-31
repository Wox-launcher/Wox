package plugin

import (
	"context"
	"strings"
	"wox/common"
)

// MatchQueryHint prefers a complete command, then a complete trigger; the source is returned solely
// for translating placeholders and is never attached to the hint or used for routing.
func MatchQueryHint(text string, instances []*Instance) (*common.QueryHint, *Instance) {
	// Both command and trigger templates require an explicit context separator.
	if !strings.HasSuffix(text, " ") {
		return nil, nil
	}
	// Even a plugin without a hint owns its keyword. Never decorate an ambiguous route.
	prefix := strings.SplitN(text, " ", 2)[0]
	owners := 0
	var triggerOwner *Instance
	for _, instance := range instances {
		for _, keyword := range instance.GetTriggerKeywords() {
			if keyword != "*" && keyword == prefix {
				owners++
				triggerOwner = instance
				break
			}
		}
	}
	if owners > 1 {
		return nil, nil
	}
	var matched *common.QueryHint
	var source *Instance
	for _, instance := range instances {
		if triggerOwner != nil && instance != triggerOwner {
			continue
		}
		for _, command := range instance.GetQueryCommands() {
			if command.QueryHint == nil || len(command.QueryHint.Elements) == 0 || command.QueryHint.Validate() != nil {
				continue
			}
			aliases := append([]string{command.Command}, command.Aliases...)
			found := false
			for _, trigger := range instance.GetTriggerKeywords() {
				if triggerOwner != nil && trigger == "*" {
					continue
				}
				for _, alias := range aliases {
					prefix := alias
					if trigger != "*" {
						prefix = trigger + " " + alias
					}
					if strings.EqualFold(strings.TrimRight(text, " "), prefix) {
						found = true
					}
				}
			}
			if !found {
				continue
			}
			if matched != nil {
				return nil, nil
			}
			matched = command.QueryHint.Clone()
			source = instance
			matched.Elements = append([]common.QueryElement{{Id: "command", Kind: common.QueryElementText, Text: strings.TrimRight(text, " ") + " "}}, matched.Elements...)
			if matched.Validate() != nil {
				return nil, nil
			}
		}
	}
	if matched != nil {
		return matched, source
	}
	for _, instance := range instances {
		for _, keyword := range instance.GetTriggerKeywords() {
			if keyword == "*" || strings.TrimRight(text, " ") != keyword {
				continue
			}
			hint := instance.triggerQueryHint(keyword)
			if hint == nil || len(hint.Elements) == 0 {
				if instance.Metadata.IsSupportFeature(MetadataFeatureDisableAutoCommandHint) {
					continue
				}
				// Explicit templates own the input. Only otherwise expose the current
				// command declarations, including runtime registrations, as suggestions.
				var suggestions []string
				seen := map[string]bool{}
				for _, command := range instance.GetQueryCommands() {
					key := strings.ToLower(command.Command)
					if strings.TrimSpace(key) != "" && !seen[key] {
						suggestions = append(suggestions, command.Command)
						seen[key] = true
					}
				}
				if len(suggestions) == 0 {
					continue
				}
				hint = &common.QueryHint{CommandSuggestions: true, Elements: []common.QueryElement{{Id: "command-suggestion", Kind: common.QueryElementArgument, Suggestions: suggestions}}}
			}
			if hint.Validate() != nil {
				return nil, nil
			}
			hint.Elements = append([]common.QueryElement{{Id: "command", Kind: common.QueryElementText, Text: keyword + " "}}, hint.Elements...)
			if hint.Validate() != nil {
				return nil, nil
			}
			return hint, instance
		}
	}
	return nil, nil
}

// ResolveQueryHint uses currently available plugins and translates the template once.
func (m *Manager) ResolveQueryHint(ctx context.Context, text string) *common.QueryHint {
	var available []*Instance
	for _, instance := range m.GetPluginInstances() {
		if instance.Setting != nil && !instance.Setting.Disabled.Get() {
			available = append(available, instance)
		}
	}
	structure, instance := MatchQueryHint(text, available)
	if structure != nil {
		for i := range structure.Elements {
			structure.Elements[i].Placeholder = common.I18nString(instance.TranslateMetadataText(ctx, structure.Elements[i].Placeholder))
		}
	}
	return structure
}

// ResolveQueryHighlights is independent of argument installation: pasted text,
// history and hotkeys can arrive with the entire query already present.
func (m *Manager) ResolveQueryHighlights(text string) []common.QueryHighlightSpan {
	return matchQueryHighlights(text, m.GetPluginInstances())
}

// An explicit trigger owns its suffix. Without one, only a named command
// on a global plugin can opt in; wildcard triggers never color global input.
func matchQueryHighlights(text string, instances []*Instance) []common.QueryHighlightSpan {
	keyword, tail, ok := strings.Cut(text, " ")
	if !ok || keyword == "" {
		return nil
	}
	var owner *Instance
	var global []*Instance
	for _, instance := range instances {
		if instance == nil || instance.Setting != nil && instance.Setting.Disabled.Get() {
			continue
		}
		for _, trigger := range instance.GetTriggerKeywords() {
			if trigger == "*" {
				if owner == nil {
					global = append(global, instance)
				}
			} else if trigger == keyword {
				if owner != nil && owner != instance {
					return nil
				}
				owner = instance
			}
		}
	}
	offset := 0
	if owner != nil {
		global = []*Instance{owner}
		offset = len(text) - len(tail)
	}
	var hint *common.QueryHint
	longest := 0
	ambiguous := false
	if strings.Contains(text[offset:], " ") {
		for _, instance := range global {
			// Read declarations without translating command descriptions on each keystroke.
			instance.runtimeQueryCommandsMu.RLock()
			for _, commands := range [][]MetadataCommand{instance.Metadata.Commands, instance.RuntimeQueryCommands} {
				for _, cmd := range commands {
					if cmd.QueryHint == nil || len(cmd.QueryHint.Highlights) == 0 {
						continue
					}
					consider := func(alias string) {
						end := offset + len(alias)
						if alias == "" || end >= len(text) || text[end] != ' ' || !strings.EqualFold(text[offset:end], alias) {
							return
						}
						if end > longest {
							hint = cmd.QueryHint
							longest = end
							ambiguous = false
						} else if end == longest && hint != cmd.QueryHint {
							ambiguous = true
						}
					}
					consider(cmd.Command)
					for _, alias := range cmd.Aliases {
						consider(alias)
					}
				}
			}
			instance.runtimeQueryCommandsMu.RUnlock()
		}
	}
	if ambiguous {
		return nil
	}
	if hint != nil {
		return hint.HighlightSpans(text, longest+1)
	}
	if owner == nil {
		return nil
	}
	return owner.triggerQueryHint(keyword).HighlightSpans(text, offset)
}
