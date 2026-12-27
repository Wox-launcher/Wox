package raycast

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"wox/plugin"
	"wox/plugin/thirdparty/migrate"
	"wox/plugin/thirdparty/raycast/extension"
	"wox/setting"
)

// commandBinding retains source identity until the installed plugin's actual trigger is known.
type commandBinding struct {
	id      string
	command string
	alias   string
	hotkey  string
}

// commandBindings gives each shortcut and alias its own selectable row without copying private command metadata.
func commandBindings(index int, name string, command Command) []commandBinding {
	id := "binding:" + strconv.Itoa(index) + ":"
	var rows []commandBinding
	if alias := firstAliasWord(command.Alias); alias != "" {
		rows = append(rows, commandBinding{id: id + "alias", command: name, alias: alias})
	}
	if key, _, _, ok := mapHotkey(commandHotkey(command)); ok {
		rows = append(rows, commandBinding{id: id + "hotkey", command: name, hotkey: key})
	}
	return rows
}

// bindingSnapshot only reads shortcut state. Re-scanning clipboard, notes and files per binding would be wasteful.
func bindingSnapshot(ctx context.Context) woxSnapshot {
	if snapshotForTest != nil {
		return *snapshotForTest
	}
	current := woxSnapshot{}
	if !pluginsQueryable() {
		return current
	}
	settings := setting.GetSettingManager().GetWoxSetting(ctx)
	if settings == nil {
		return current
	}
	if settings.MainHotkey != nil {
		current.MainHotkey = settings.MainHotkey.Get()
	}
	if settings.QueryHotkeys != nil {
		for _, key := range settings.QueryHotkeys.Get() {
			current.QueryHotkeys = append(current.QueryHotkeys, queryRow{Hotkey: key.Hotkey, Query: key.Query})
		}
	}
	if settings.QueryAliases != nil {
		for _, a := range settings.QueryAliases.Get() {
			current.QueryAliases = append(current.QueryAliases, queryRow{Alias: a.Alias, Query: a.Query})
		}
	}
	if settings.ResultBindings != nil {
		current.ResultAliases = settings.ResultBindings.Get()
	}
	return current
}

// bindingStatus is checked at preview and again after installation so retries cannot overwrite newer choices.
func (b commandBinding) bindingStatus(query string, current woxSnapshot) string {
	fields := strings.Fields(query)
	if len(fields) == 0 {
		return statusConflict
	}
	var previous queryRow
	var found bool
	if b.alias != "" {
		if !aliasAllowed(b.alias, query, current.ResultAliases) || strings.EqualFold(b.alias, fields[0]) {
			return statusConflict
		}
		previous, found = aliasMatch(current.QueryAliases, b.alias)
	} else {
		if sameHotkey(current.MainHotkey, b.hotkey) {
			return statusConflict
		}
		for _, result := range current.ResultAliases {
			if result.Hotkey != "" && sameHotkey(result.Hotkey, b.hotkey) {
				return statusConflict
			}
		}
		previous, found = hotkeyMatch(current.QueryHotkeys, b.hotkey)
	}
	if !found {
		return ""
	}
	if strings.TrimSpace(previous.Query) == strings.TrimSpace(query) {
		return statusExists
	}
	return statusConflict
}

// bindingItems shows the planned target only for supported commands. Unavailable siblings never borrow a sole command's route.
func (c localExtension) bindingItems(current woxSnapshot) []migrate.Item {
	if c.descriptor == nil {
		return nil
	}
	var items []migrate.Item
	d := c.descriptor
	for _, b := range c.bindings {
		for _, command := range d.Commands {
			if b.command != command.Name {
				continue
			}
			query := d.Manifest.Name + " "
			if len(c.Keywords) > 0 {
				query = c.Keywords[0] + " "
			}
			if len(d.Commands) > 1 {
				query += command.Name + " "
			}
			label := b.alias
			if b.hotkey != "" {
				label = hotkeyLabel(b.hotkey)
			}
			status := b.bindingStatus(query, current)
			item := migrate.Item{ID: b.id, Kind: migrate.ItemKindPluginBinding, Title: command.Title, Detail: label + "  →  " + query, Icon: c.Icon, Status: status, Selectable: status == ""}
			if c.Status != migrate.PluginImported {
				item.RequiresItemID = "plugin:" + c.ID
			}
			items = append(items, item)
			break
		}
	}
	return items
}

// installedBindingQuery checks the actual command set and reuses the same conflict-aware resolver as plugin settings.
func installedBindingQuery(ctx context.Context, ref ExportExtension, b commandBinding, current woxSnapshot) string {
	owner := ref.Owner
	if owner == "" {
		owner = ref.Author
	}
	manager := plugin.GetPluginManager()
	instance := manager.GetPluginInstanceById("raycast." + strings.ToLower(owner) + "." + strings.ToLower(ref.Name))
	if instance == nil || instance.Metadata.Runtime != string(extension.Runtime) || instance.Setting == nil || instance.Setting.Disabled.Get() {
		return ""
	}
	if !strings.EqualFold(instance.Metadata.Author, ref.Author) {
		return ""
	}
	command, ok := extension.CommandRoute(instance, b.command)
	if !ok {
		return ""
	}
	aliases := make([]setting.QueryAlias, 0, len(current.QueryAliases))
	for _, row := range current.QueryAliases {
		aliases = append(aliases, setting.QueryAlias{Alias: row.Alias, Query: row.Query})
	}
	for _, target := range manager.PluginHotkeyTargets(ctx, instance, aliases, nil) {
		if target.Command == command {
			return target.Query
		}
	}
	return ""
}

// extensionBindingWrites runs after successful plugin activation, including when the UI imports one row at a time.
func extensionBindingWrites(ctx context.Context, refs []ExportExtension, ids []string) []migrate.SettingWrite {
	selected := make(map[string]bool)
	for _, id := range ids {
		if strings.HasPrefix(id, "binding:") {
			selected[id] = true
		}
	}
	if len(selected) == 0 || !pluginsQueryable() {
		return nil
	}
	current := bindingSnapshot(ctx)
	var writes []migrate.SettingWrite
	for _, ref := range refs {
		for _, b := range ref.bindings {
			if !selected[b.id] || ctx.Err() != nil {
				continue
			}
			query := installedBindingQuery(ctx, ref, b, current)
			if query == "" || b.bindingStatus(query, current) != "" {
				continue
			}
			write := migrate.SettingWrite{ItemIDs: []string{b.id}}
			var raw []byte
			if b.alias != "" {
				write.Key = "QueryAliases"
				raw, _ = json.Marshal([]setting.QueryAlias{{Alias: b.alias, Query: query}})
				current.QueryAliases = append(current.QueryAliases, queryRow{Alias: b.alias, Query: query})
			} else {
				write.Key = "QueryHotkeys"
				raw, _ = json.Marshal([]setting.QueryHotkey{{Hotkey: b.hotkey, Query: query}})
				current.QueryHotkeys = append(current.QueryHotkeys, queryRow{Hotkey: b.hotkey, Query: query})
			}
			write.Value = string(raw)
			writes = append(writes, write)
			delete(selected, b.id)
		}
	}
	return writes
}
