package plugin

import (
	"context"
	"errors"
	"slices"
	"strings"

	"wox/setting"
)

// PluginHotkeyTarget is a concrete row in an installed plugin's settings.
// Commands accept bindings for any of the plugin's keywords, but new ones use its primary keyword.
type PluginHotkeyTarget struct {
	Keyword  string
	Command  string
	Query    string
	Bindings []PluginHotkeyBinding
}

// PluginHotkeyBinding keeps the original record for optimistic edits, including duplicate queries.
type PluginHotkeyBinding struct {
	Index int
	Value setting.QueryHotkey
}

// directHotkeyParser resolves stored templates without expanding variables or executing plugins.
// A disabled plugin may share a keyword with an enabled owner. It must never rewrite that owner's bindings.
func (m *Manager) directHotkeyParser(ctx context.Context, instance *Instance, aliases []setting.QueryAlias) func(string) (Query, bool) {
	occupied := make(map[string]bool)
	for _, other := range m.pluginInstancesSnapshot() {
		if other == nil || other == instance || pluginInstanceDisabled(other) {
			continue
		}
		for _, keyword := range other.GetTriggerKeywords() {
			occupied[strings.TrimSpace(keyword)] = true
		}
	}
	return func(text string) (Query, bool) {
		q, owner := newQueryInputWithPlugins(text, []*Instance{instance})
		if owner == nil || q.TriggerKeyword == "*" || occupied[q.TriggerKeyword] {
			return Query{}, false
		}
		// Aliases have their own owner, even when they resolve to this plugin.
		return q, m.expandQueryAlias(ctx, text, aliases) == text
	}
}

// PluginHotkeyTargets groups direct, argument-free queries without merging independent keyword rows.
func (m *Manager) PluginHotkeyTargets(ctx context.Context, instance *Instance, aliases []setting.QueryAlias, items []setting.QueryHotkey) []PluginHotkeyTarget {
	aliases = slices.Clone(aliases)
	parse := m.directHotkeyParser(ctx, instance, aliases)
	var targets []PluginHotkeyTarget
	for _, keyword := range instance.GetTriggerKeywords() {
		if keyword == "" || keyword == "*" {
			continue
		}
		text := keyword + " "
		if q, ok := parse(text); ok && q.TriggerKeyword == keyword {
			targets = append(targets, PluginHotkeyTarget{Keyword: keyword, Query: text})
		}
	}
	if len(targets) == 0 {
		return nil
	}
	keywords := targets
	for _, cmd := range instance.GetQueryCommands() {
		for _, keyword := range keywords {
			text := keyword.Query + cmd.Command + " "
			if q, ok := parse(text); ok && q.Command == cmd.Command && q.Search == "" {
				targets = append(targets, PluginHotkeyTarget{Command: cmd.Command, Query: text})
				break
			}
		}
	}
	for i, item := range items {
		q, ok := parse(item.Query)
		if !ok || q.Search != "" {
			continue
		}
		for j := range targets {
			target := &targets[j]
			if q.Command == target.Command && (q.Command != "" || q.TriggerKeyword == target.Keyword) {
				target.Bindings = append(target.Bindings, PluginHotkeyBinding{Index: i, Value: item})
				break
			}
		}
	}
	return targets
}

// RenameHotkeyQueries also moves parameterized and disabled shortcuts, preserving the entire suffix.
func (m *Manager) RenameHotkeyQueries(ctx context.Context, instance *Instance, aliases []setting.QueryAlias, items []setting.QueryHotkey, oldKeyword, newKeyword string) ([]setting.QueryHotkey, error) {
	next := slices.Clone(items)
	aliases = slices.Clone(aliases)
	parse := m.directHotkeyParser(ctx, instance, aliases)
	for i, item := range items {
		if !strings.HasPrefix(item.Query, oldKeyword+" ") {
			continue
		}
		q, ok := parse(item.Query)
		if !ok || q.TriggerKeyword != oldKeyword {
			continue
		}
		text := newKeyword + item.Query[len(oldKeyword):]
		if m.expandQueryAlias(ctx, text, aliases) != text {
			return nil, errors.New("query alias shadows the new keyword")
		}
		next[i].Query = text
	}
	return next, nil
}
