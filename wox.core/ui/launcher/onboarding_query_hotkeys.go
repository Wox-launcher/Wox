package launcher

import (
	"context"
	"encoding/json"
	"runtime"
	"strings"
	"time"

	"wox/common/icons"
	launcherview "wox/ui/launcher/view"
	"wox/util"
)

// The recorder edits one field at a time. A draft only becomes a binding on opt-in.
type onboardingQueryExample struct {
	kind                    launcherview.OnboardingQueryKind
	query, icon, suggestion string
	savedHotkey             string
	tried                   bool
}

type onboardingQueryHotkeyState struct {
	form        formFieldsState
	examples    []onboardingQueryExample
	preview     int
	pending     int
	cancelCheck context.CancelFunc
	saving      bool
	error       string
}

// Cancel revokes the pending opt-in even if the platform finishes its probe later.
func (s *onboardingQueryHotkeyState) cancelAvailability() {
	if s != nil && s.cancelCheck != nil {
		s.cancelCheck()
		s.cancelCheck = nil
	}
}

// Pick a clipboard suggestion appropriate for the current desktop.
func defaultOnboardingQueryHotkey() string {
	switch runtime.GOOS {
	case "darwin":
		return "CapsLock+V"
	case "linux":
		// Ctrl+Shift+V pastes in Linux terminals and many apps.
		return "Ctrl+Alt+V"
	default:
		return "Ctrl+Shift+V"
	}
}

// Prefer an active binding if multiple shortcuts point at the same query.
func newOnboardingQueryHotkeys(current []queryHotkeySetting) *onboardingQueryHotkeyState {
	s := &onboardingQueryHotkeyState{examples: []onboardingQueryExample{
		{kind: launcherview.OnboardingClipboard, query: "cb ", icon: icons.PluginClipboard, suggestion: defaultOnboardingQueryHotkey()},
		{kind: launcherview.OnboardingEmoji, query: "emoji rocket", icon: icons.PluginEmoji, suggestion: "Alt+Shift+E"},
		{kind: launcherview.OnboardingPlugins, query: launcherview.OnboardingAwakeQuery, icon: icons.PluginWPM, suggestion: "Alt+Shift+P"},
	}}
	values := make(map[string]string, len(s.examples))
	var fields []formDefinition
	for i := range s.examples {
		example := &s.examples[i]
		fields = append(fields, formDefinition{Type: "hotkey", Value: formDefinitionValue{Key: example.query, HotkeyScope: "global"}})
		var disabled string
		for _, item := range current {
			if !example.matches(item.Query) || strings.TrimSpace(item.Hotkey) == "" {
				continue
			}
			if item.Disabled {
				if disabled == "" {
					disabled = item.Hotkey
				}
				continue
			}
			example.savedHotkey = item.Hotkey
			break
		}
		values[example.query] = firstNonEmpty(example.savedHotkey, disabled, example.suggestion)
	}
	s.form = newFormFieldsState(fields, values, true)
	return s
}

func (e onboardingQueryExample) matches(query string) bool {
	query = strings.TrimSpace(query)
	// Older setups saved the same example with the wpm alias. Keep the stored query intact.
	if e.kind == launcherview.OnboardingPlugins && strings.EqualFold(query, "wpm install awake") {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(e.query), query)
}

func (c *onboardingController) prepareOnboardingQueryHotkey() {
	if c.queryHotkey == nil {
		c.queryHotkey = newOnboardingQueryHotkeys(c.generalSettings().Data().QueryHotkeys)
	}
}

// Previewing an example never changes the field being checked or persisted.
func (c *onboardingController) previewOnboardingQueryHotkey(index int) {
	s := c.queryHotkey
	if !c.open || c.finishing || s == nil || index < 0 || index >= len(s.examples) {
		return
	}
	c.stopHotkeyRecording()
	s.preview = index
	s.error = ""
	if s.examples[index].kind == launcherview.OnboardingPlugins {
		c.loadOnboardingPlugins()
	}
	c.invalidateOnboardingWindow()
}

// Recording edits only the chosen example and leaves its existing binding active.
func (c *onboardingController) recordOnboardingQueryHotkey(index int) {
	s := c.queryHotkey
	if !c.open || c.finishing || s == nil || s.saving || s.cancelCheck != nil || index < 0 || index >= len(s.examples) {
		return
	}
	s.preview = index
	s.error = ""
	c.startHotkeyRecording("onboarding-query-hotkey", &s.form, index, "", defaultHotkeyRecordingKinds, nil)
}

// Serialize checks and writes because QueryHotkeys is persisted as a single collection.
func (c *onboardingController) toggleOnboardingQueryHotkey(index int, enabled bool) {
	s := c.queryHotkey
	if !c.open || c.finishing || s == nil || s.saving || index < 0 || index >= len(s.examples) {
		return
	}
	if s.cancelCheck != nil {
		if s.pending == index && !enabled {
			s.cancelAvailability()
			c.invalidateOnboardingWindow()
		}
		return
	}
	example := s.examples[index]
	if enabled == (example.savedHotkey != "") {
		return
	}
	c.stopHotkeyRecording()
	s.error = ""
	if !enabled {
		c.saveOnboardingQueryHotkey(index, "")
		return
	}
	s.pending = index
	hotkey := s.form.values[example.query]
	request, cancel := context.WithCancel(c.lifecycleCtx)
	s.cancelCheck = cancel
	c.invalidateOnboardingWindow()
	util.Go(c.lifecycleCtx, "check onboarding query hotkey", func() {
		ctx, timeout := context.WithTimeout(request, 8*time.Second)
		defer timeout()
		availability, err := c.services.CheckHotkeyAvailability(ctx, c.sessionID, hotkey)
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		_ = c.runOnUI("apply onboarding query hotkey availability", func() {
			defer cancel()
			if !c.open || c.finishing || c.queryHotkey != s || request.Err() != nil {
				return
			}
			s.cancelCheck = nil
			if err != nil {
				s.error = err.Error()
			} else if !availability.Available {
				s.error = c.hotkeyConflictMessage(availability.ConflictType, availability.ConflictValue)
			} else {
				c.saveOnboardingQueryHotkey(index, hotkey)
				return
			}
			s.preview = index
			c.invalidateOnboardingWindow()
		})
	})
}

// Match the displayed binding only. Another shortcut may intentionally run the same query.
func (e onboardingQueryExample) update(current []queryHotkeySetting, hotkey string) []queryHotkeySetting {
	items := append(make([]queryHotkeySetting, 0, len(current)), current...)
	for i, item := range items {
		if !e.matches(item.Query) || strings.TrimSpace(item.Hotkey) == "" {
			continue
		}
		if e.savedHotkey != "" {
			if item.Disabled || item.Hotkey != e.savedHotkey {
				continue
			}
		} else if !item.Disabled {
			continue
		}
		if hotkey == "" {
			return append(items[:i], items[i+1:]...)
		}
		items[i].Hotkey = hotkey
		items[i].Disabled = false
		return items
	}
	if hotkey != "" {
		items = append(items, queryHotkeySetting{Hotkey: hotkey, Query: e.query})
	}
	return items
}

// An empty hotkey removes this binding. Keep the draft for an immediate undo.
func (c *onboardingController) saveOnboardingQueryHotkey(index int, hotkey string) {
	s := c.queryHotkey
	if !c.open || c.finishing || s == nil || s.saving {
		return
	}
	example := &s.examples[index]
	items := example.update(c.generalSettings().Data().QueryHotkeys, hotkey)
	raw, err := json.Marshal(items)
	if err != nil {
		s.error = err.Error()
		c.invalidateOnboardingWindow()
		return
	}
	s.pending = index
	s.saving = true
	s.error = ""
	c.invalidateOnboardingWindow()
	c.runSave(c.lifecycleCtx, "save onboarding query hotkey", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		err := c.services.UpdateGeneralSetting(ctx, c.sessionID, "QueryHotkeys", string(raw))
		cancel()
		// A failed refresh must not undo a successful registration or lose it on the next edit.
		var refreshErr error
		if err == nil {
			refreshErr = c.reloadSettings()
		}
		_ = c.runOnUI("apply onboarding query hotkey", func() {
			if c.queryHotkey != s {
				return
			}
			s.saving = false
			if err != nil {
				s.preview = index
				s.error = err.Error()
				if example.savedHotkey != "" {
					s.form.values[example.query] = example.savedHotkey
				}
			} else {
				if refreshErr != nil {
					c.generalSettings().Update(func(data *settingsData) { data.QueryHotkeys = items })
					s.error = refreshErr.Error()
				}
				example.savedHotkey = hotkey
				example.tried = false
			}
			c.invalidateOnboardingWindow()
		})
	})
}
