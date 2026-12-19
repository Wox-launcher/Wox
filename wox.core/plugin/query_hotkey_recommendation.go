package plugin

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"wox/common"
	"wox/setting"
	"wox/util"
)

// QueryHotkeyRecommendation carries only the reusable query prefix, never the user's search.
type QueryHotkeyRecommendation struct {
	Entrance            setting.QueryEntrance
	Icon                common.WoxImage
	Name, Query, Hotkey string
}

// Qualify the actual result before counting either navigation or action dispatch.
func recommendationUsage(row *QueryResultCache) (setting.QueryEntrance, bool) {
	q, r := &row.Query, &row.Result
	if !q.UserEdited || q.Type != QueryTypeInput || q.TriggerKeyword == "" || q.TriggerKeyword == "*" || q.HasScope() || len(q.ContextData) > 0 {
		return setting.QueryEntrance{}, false
	}
	if row.PluginInstance == nil || !slices.Contains(row.PluginInstance.GetTriggerKeywords(), q.TriggerKeyword) {
		return setting.QueryEntrance{}, false
	}
	if r.isFallback || r.isHomepageHighlight || r.isSnapshotPlaceholder || row.AliasMatchKind != aliasMatchNone ||
		strings.TrimSpace(r.IdentityKey) == "" || r.Restore == nil || len(r.Actions) == 0 {
		return setting.QueryEntrance{}, false
	}
	return setting.QueryEntrance{PluginID: row.PluginInstance.Metadata.Id, Command: strings.Clone(q.Command)}, true
}

// RecordQuerySelection runs only for explicit navigation, never automatic selection or hover.
func (m *Manager) RecordQuerySelection(ctx context.Context, sessionID, queryID, resultID string) {
	if queryID == "" {
		return
	}
	row, ok := m.resultStore.findInSession(sessionID, queryID, resultID)
	if !ok || row.Query.Id != queryID {
		return
	}
	key, ok := recommendationUsage(row)
	if !ok {
		return
	}
	direct := strings.TrimSpace(row.Query.Search) == ""
	now := time.Now()
	util.Go(ctx, "record query selection", func() { recordEntrance(ctx, key, now, direct) })
}

// Persist only evidence of use, without retaining the result or its search string.
func recordEntrance(ctx context.Context, key setting.QueryEntrance, now time.Time, direct bool) {
	if err := setting.GetSettingManager().GetWoxSetting(ctx).UpdateQueryUsage(key, now, direct, false); err != nil {
		util.GetLogger().Warn(ctx, "could not save local query activity: "+err.Error())
	}
}

// Resolve stored queries without capturing live clipboard or selection variables.
func (m *Manager) boundEntrances(ctx context.Context, items []setting.QueryHotkey) map[setting.QueryEntrance]bool {
	bound := make(map[setting.QueryEntrance]bool)
	instances := m.GetPluginInstances()
	aliases := slices.Clone(setting.GetSettingManager().GetWoxSetting(ctx).QueryAliases.Get())
	for _, item := range items {
		text := m.expandQueryAlias(ctx, item.Query, aliases)
		q, owner := newQueryInputWithPlugins(text, instances)
		if owner == nil || q.TriggerKeyword == "" {
			continue
		}
		key := setting.QueryEntrance{PluginID: owner.Metadata.Id, Command: q.Command}
		bound[key] = bound[key] || !item.Disabled
	}
	return bound
}

// Only explicit local edits imply rejection. Remote synchronization bypasses this hook.
func (m *Manager) DismissRemovedQueryHotkeys(ctx context.Context, before, after []setting.QueryHotkey) {
	old := m.boundEntrances(ctx, before)
	current := m.boundEntrances(ctx, after)
	for key, enabled := range old {
		if active, exists := current[key]; !exists || enabled && !active {
			if err := setting.GetSettingManager().GetWoxSetting(ctx).UpdateQueryUsage(key, time.Now(), false, true); err != nil {
				util.GetLogger().Warn(ctx, "could not dismiss removed query shortcut: "+err.Error())
			}
		}
	}
}

// Re-resolve dynamic commands and customized triggers before offering or saving an entrance.
func (m *Manager) queryShortcutCandidate(ctx context.Context, key setting.QueryEntrance) (QueryHotkeyRecommendation, bool) {
	instance := m.getPluginInstance(key.PluginID)
	if instance == nil || pluginInstanceDisabled(instance) {
		return QueryHotkeyRecommendation{}, false
	}
	keyword := instance.PrimaryTriggerKeyword()
	if keyword == "" {
		return QueryHotkeyRecommendation{}, false
	}
	prefix := keyword + " "
	name := instance.GetName(ctx)
	if key.Command != "" {
		prefix += key.Command + " "
		label := key.Command
		for _, cmd := range instance.GetQueryCommands() {
			if cmd.Command == key.Command && cmd.Description != "" {
				label = string(cmd.Description)
				break
			}
		}
		name += " · " + label
	}
	s := setting.GetSettingManager().GetWoxSetting(ctx)
	if m.expandQueryAlias(ctx, prefix, slices.Clone(s.QueryAliases.Get())) != prefix {
		return QueryHotkeyRecommendation{}, false
	}
	q, owner := newQueryInputWithPlugins(prefix, m.GetPluginInstances())
	if owner != instance || q.Command != key.Command || q.Search != "" || !m.canOperateQuery(ctx, instance, q) {
		return QueryHotkeyRecommendation{}, false
	}
	if _, conflict := m.findTriggerKeywordConflict(keyword); conflict {
		return QueryHotkeyRecommendation{}, false
	}
	return QueryHotkeyRecommendation{Entrance: key, Name: name, Query: prefix, Icon: instance.Metadata.GetIconOrDefault(instance.PluginDirectory, common.WoxImage{})}, true
}

// Prefer active days over event counts so scrolling cannot dominate ranking.
func (m *Manager) QueryShortcutCandidates(ctx context.Context, now time.Time) []QueryHotkeyRecommendation {
	s := setting.GetSettingManager().GetWoxSetting(ctx)
	if s.DisableQueryHotkeySuggestions.Get() {
		return nil
	}
	type rank struct {
		key    setting.QueryEntrance
		days   int
		latest string
	}
	var ranked []rank
	bound := m.boundEntrances(ctx, s.QueryHotkeys.Get())
	for _, u := range s.QueryHotkeyUsage.Get() {
		if _, exists := bound[u.QueryEntrance]; exists {
			continue
		}
		if days, latest := u.Eligible(now); days > 0 {
			ranked = append(ranked, rank{u.QueryEntrance, days, latest})
		}
	}
	slices.SortFunc(ranked, func(a, b rank) int {
		return cmp.Or(
			cmp.Compare(b.days, a.days), cmp.Compare(b.latest, a.latest),
			cmp.Compare(a.key.PluginID, b.key.PluginID), cmp.Compare(a.key.Command, b.key.Command),
		)
	})
	var out []QueryHotkeyRecommendation
	for _, entry := range ranked {
		if candidate, ok := m.queryShortcutCandidate(ctx, entry.key); ok {
			out = append(out, candidate)
		}
	}
	return out
}
