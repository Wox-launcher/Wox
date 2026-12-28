package launcher

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"wox/ui/contract"
	"wox/ui/launcher/component"
	v "wox/ui/launcher/view"
	ui "wox/ui/runtime"
	w "wox/ui/widget"
	"wox/util"
	"wox/util/diagnostic"
	"wox/util/fuzzymatch"
)

// The catalog lives for one row edit. The menu is absent after dismissal,
// while composing, or when the text has no useful completions.
type queryHotkeySuggestions struct {
	index    int
	plugins  []contract.QueryHotkeyPlugin
	pending  bool
	menu     *queryHotkeyMenu
	autoIcon string
}

type queryHotkeyMenu struct {
	field       int
	items       []queryHotkeyChoice
	selected    int
	showHotkeys bool
}

type queryHotkeyChoice struct {
	label, query, hotkey string
	icon                 woxImage
	score                int64
	more                 bool
}

type commonQueryHotkey struct{ name, label, command string }

var commonQueryHotkeys = []commonQueryHotkey{
	{"i18n:plugin_clipboard_plugin_name", "i18n:ui_query_hotkeys_open_clipboard", ""},
	{"i18n:plugin_emoji_plugin_name", "i18n:ui_query_hotkeys_open_emoji", ""},
	{"i18n:plugin_screenshot_plugin_name", "i18n:ui_query_hotkeys_open_screenshots", ""},
	{"i18n:plugin_file_plugin_name", "i18n:ui_query_hotkeys_search_files", ""},
	{"i18n:plugin_wpm_plugin_name", "i18n:ui_query_hotkeys_search_plugins", "install"},
}

// Load once, off the UI thread. A late response must not reopen a dismissed
// menu or populate another row after a cancel, clone or preset change.
func (c *formTableController) loadQueryHotkeySuggestions(state *formTableEditorState) {
	service, ok := c.services.(contract.QueryHotkeySuggestionServices)
	if !ok || state != c.settingsEditor || (state.definition.Value.Key != "QueryHotkeys" && state.definition.queryEditor == noGeneralQueryEditor) {
		return
	}
	index := slices.IndexFunc(state.rowForm.definitions, func(d formDefinition) bool { return d.Value.Key == "Query" })
	if index < 0 {
		return
	}
	s := &queryHotkeySuggestions{index: index}
	state.suggestions = s
	util.Go(c.lifecycleCtx, "load query hotkey suggestions", func() {
		plugins, err := service.QueryHotkeyPlugins(c.lifecycleCtx)
		if err != nil {
			util.GetLogger().Warn(c.lifecycleCtx, "load query hotkey suggestions: "+diagnostic.ErrorKind(err))
		}
		_ = c.runOnUI("apply query hotkey suggestions", func() {
			if state != c.settingsEditor || state.suggestions != s {
				return
			}
			if len(plugins) == 0 {
				state.suggestions = nil
				c.invalidateFormTableWindow()
				return
			}
			s.plugins = plugins
			if s.pending {
				c.updateQueryHotkeySuggestions(state, index)
				c.invalidateFormTableWindow()
			}
		})
	})
}

// Resolve a common task against the plugin's actual routes. The store's
// bare trigger lists management commands, so use its catalog command.
func commonHotkeyChoice(p contract.QueryHotkeyPlugin) (queryHotkeyChoice, string) {
	for i, feature := range commonQueryHotkeys {
		if p.SystemNameKey != feature.name {
			continue
		}
		for _, entry := range p.Entries {
			if entry.Command != feature.command {
				continue
			}
			query := entry.Query
			if feature.command == "install" && query == "wpm install " && slices.ContainsFunc(p.Entries, func(t contract.QueryHotkeyEntry) bool { return t.Query == "store " }) {
				query = "store install "
			}
			return queryHotkeyChoice{query: query, label: feature.label, hotkey: entry.Hotkey, icon: fromCoreImage(p.Icon), score: int64(len(commonQueryHotkeys) - i)}, entry.Query
		}
	}
	return queryHotkeyChoice{}, ""
}

// A keyword followed by a space scopes completion to that plugin's commands.
// Free-form searches, completed commands and variable expressions stay literal.
func queryHotkeyChoices(plugins []contract.QueryHotkeyPlugin, text string, all bool, tr func(string) string) []queryHotkeyChoice {
	if strings.ContainsAny(text, "{}\t\n") || strings.Contains(text, "://") || strings.HasPrefix(text, " ") {
		return nil
	}
	keyword, arg, hasSpace := strings.Cut(text, " ")
	// Only an exact trigger consumes the first word. Other multi-word input
	// can still match an English display name.
	scoped := false
	if hasSpace {
		for _, p := range plugins {
			if slices.ContainsFunc(p.Entries, func(e contract.QueryHotkeyEntry) bool { return e.Command == "" && e.Query == keyword+" " }) {
				if strings.Contains(arg, " ") {
					return nil
				}
				plugins = []contract.QueryHotkeyPlugin{p}
				scoped = true
				break
			}
		}
	}
	var choices []queryHotkeyChoice
	for _, p := range plugins {
		if len(p.Entries) == 0 {
			continue
		}
		primary := p.Entries[0].Query
		common, route := commonHotkeyChoice(p)
		if route != "" {
			common.label = tr(common.label)
		}
		if text == "" && !all {
			if route != "" {
				choices = append(choices, common)
			}
			continue
		}
		for _, e := range p.Entries {
			item := queryHotkeyChoice{label: p.Name, query: e.Query, hotkey: e.Hotkey, icon: fromCoreImage(p.Icon)}
			if e.Query == route {
				item = common
			} else if e.Command != "" {
				item.label = p.Name + " · " + firstNonEmpty(e.Description, e.Command)
			}
			switch {
			case scoped:
				if e.Command == "" {
					continue
				}
				item.query = keyword + " " + e.Command + " "
				if arg != "" {
					item.score = hotkeySuggestionScore(arg, e.Command, e.Description)
					if item.score == 0 {
						continue
					}
				}
			case text != "":
				if e.Command != "" {
					item.score = hotkeySuggestionScore(text, e.Command, e.Description, item.label)
				} else {
					item.score = hotkeySuggestionScore(text, strings.TrimSpace(e.Query))
					if e.Query == primary {
						item.score = max(item.score, hotkeySuggestionScore(text, item.label, p.Name, p.NameEn))
					}
				}
				if item.score == 0 {
					continue
				}
			case e.Command == "" && e.Query != primary:
				continue
			}
			choices = append(choices, item)
		}
	}
	slices.SortStableFunc(choices, func(a, b queryHotkeyChoice) int {
		return cmp.Or(cmp.Compare(b.score, a.score), strings.Compare(a.label, b.label))
	})
	if text == "" && !all && len(plugins) > 0 {
		choices = append(choices, queryHotkeyChoice{label: tr("i18n:ui_query_hotkeys_more_commands"), more: true})
	}
	return choices
}

// Keep exact trigger matches ahead of fuzzy command descriptions.
func hotkeySuggestionScore(text string, labels ...string) int64 {
	var best int64
	for _, label := range labels {
		if strings.EqualFold(text, label) {
			return 1 << 32
		}
		if m := fuzzymatch.FuzzyMatch(label, text, true); m.IsMatch {
			best = max(best, 1, m.Score)
		}
	}
	return best
}

// Refresh only after focus or committed text changes, never on caret movement.
func (c *formTableController) updateQueryHotkeySuggestions(state *formTableEditorState, index int) {
	s := state.suggestions
	if s == nil {
		return
	}
	s.menu = nil
	s.pending = false
	row := state.rowForm
	if s.index != index || row == nil || !row.active || row.focused != index || row.editor == nil || state.queryVariable != nil || state.saving {
		return
	}
	input := row.editor.State()
	if input.Composition != "" {
		return
	}
	if s.plugins == nil {
		s.pending = true
		return
	}
	items := queryHotkeyChoices(s.plugins, input.Text, false, c.language.translate)
	if len(items) > 0 {
		// Browsing an empty field should not turn Enter into an accidental binding.
		selected := -1
		if input.Text != "" {
			selected = 0
		}
		s.menu = &queryHotkeyMenu{field: index, items: items, selected: selected, showHotkeys: state.definition.queryEditor == noGeneralQueryEditor}
	}
}

// Closing a pending request prevents a late response from stealing focus.
func (c *formTableController) closeHotkeySuggestions() {
	state := c.settingsEditor
	if state == nil || state.suggestions == nil {
		return
	}
	s := state.suggestions
	s.pending = false
	if s.menu != nil {
		s.menu = nil
		c.invalidateFormTableWindow()
	}
}

// A click on blank dialog space does not move text focus. Close the popup
// there too, and let a second click on the field reopen it after Escape.
func (c *formTableController) hotkeySuggestionPointer(event ui.PointerEvent) {
	state := c.settingsEditor
	if state == nil || state.suggestions == nil || (event.Kind != ui.PointerDown && event.Kind != ui.PointerScroll) {
		return
	}
	s := state.suggestions
	inside := func(key w.Key) bool {
		b, ok := c.settings.host.BoundsForKey(key)
		p := event.Position
		return ok && p.X >= b.X && p.X < b.X+b.Width && p.Y >= b.Y && p.Y < b.Y+b.Height
	}
	if inside(v.HotkeySuggestionMenuKey) {
		return
	}
	if event.Kind == ui.PointerDown && inside(querySuggestionFieldKey(s.index)) {
		if s.menu == nil && event.Button == ui.PointerButtonPrimary {
			c.updateQueryHotkeySuggestions(state, s.index)
			c.invalidateFormTableWindow()
		}
		return
	}
	c.closeHotkeySuggestions()
}

// Acceptance is the only path that replaces the draft. One undo restores
// the exact previous text, including any manually typed spaces.
func (c *formTableController) chooseHotkeySuggestion(index int) {
	state := c.settingsEditor
	if state == nil || state.saving || state.queryVariable != nil || state.suggestions == nil || state.suggestions.menu == nil {
		return
	}
	s := state.suggestions
	row := state.rowForm
	if row == nil || !row.active || row.focused != s.index || row.editor == nil || row.editor.State().Composition != "" || index < 0 || index >= len(s.menu.items) {
		return
	}
	item := s.menu.items[index]
	if item.more {
		s.menu = &queryHotkeyMenu{field: s.index, items: queryHotkeyChoices(s.plugins, "", true, c.language.translate), selected: -1, showHotkeys: s.menu.showHotkeys}
	} else {
		switch state.definition.queryEditor {
		case aliasQueryEditor:
			// The user's space after the alias survives expansion.
			item.query = strings.TrimSuffix(item.query, " ")
		case trayQueryEditor:
			// Only replace an icon supplied by this edit, never a saved or hand-picked one.
			if row.values["Icon"] == s.autoIcon {
				if icon := formTableWoxImageValue(item.icon); icon != "" {
					s.autoIcon = icon
					row.values["Icon"] = icon
				}
			}
		}
		row.editor.SelectAll()
		row.editor.InsertTextSeparate(item.query)
		syncFormFieldsEditorLocked(row)
		clearFormTableRowValidationLocked(state)
		s.menu = nil
	}
	c.invalidateFormTableWindow()
}

// Enter accepts the highlighted match. Empty lists and unselected rows leave it to the form.
func (c *formTableController) hotkeySuggestionKey(state *formTableEditorState, event ui.KeyEvent) bool {
	s := state.suggestions
	if s == nil || state.saving || event.Modifiers != 0 || state.rowForm == nil || !state.rowForm.active || state.rowForm.focused != s.index {
		return false
	}
	if event.Key == ui.KeyEscape && (s.pending || s.menu != nil) {
		c.closeHotkeySuggestions()
		return true
	}
	menu := s.menu
	if menu == nil {
		return false
	}
	n := len(menu.items)
	switch event.Key {
	case ui.KeyArrowDown:
		menu.selected = (menu.selected + 1) % n
	case ui.KeyArrowUp:
		menu.selected = (max(0, menu.selected) + n - 1) % n
	case ui.KeyEnter:
		if menu.selected < 0 {
			return false
		}
		if !event.Repeat {
			c.chooseHotkeySuggestion(menu.selected)
		}
		return true
	default:
		return false
	}
	c.invalidateFormTableWindow()
	return true
}

func querySuggestionFieldKey(index int) w.Key {
	return w.Key(fmt.Sprintf("form-table-row-field-%d", index))
}

// Resolve images lazily, so browsing a large catalog only loads visible icons.
func (c *formTableController) buildHotkeySuggestions(menu *queryHotkeyMenu, theme component.ControlTheme, width, height, scale float32) w.Widget {
	host := c.formTableHost()
	if host == nil {
		return nil
	}
	anchor, ok := host.BoundsForKey(querySuggestionFieldKey(menu.field))
	if !ok || anchor.Width <= 0 {
		return nil
	}
	return v.HotkeySuggestions(v.HotkeySuggestionProps{
		Anchor: anchor, Width: width, Height: height, Theme: theme, Window: c.formTableNativeWindow(), Selected: menu.selected, Count: len(menu.items),
		Item: func(index int) v.HotkeySuggestion {
			item := menu.items[index]
			result := v.HotkeySuggestion{Label: item.label, Query: strings.TrimSpace(item.query), More: item.more}
			if item.hotkey != "" && menu.showHotkeys {
				result.Keys = formatHotkeyLabels(item.hotkey)
			}
			if !item.more {
				result.Icon = c.imageForSurface(item.icon, physicalImageSize(20, scale), theme.Surface)
			}
			return result
		},
		OnChoose: c.chooseHotkeySuggestion,
		OnHover: func(index int) {
			if state := c.settingsEditor; state != nil && state.suggestions != nil {
				active := state.suggestions.menu
				if active == nil || active.selected == index || index >= len(active.items) {
					return
				}
				active.selected = index
				c.invalidateFormTableWindow()
			}
		},
	})
}
