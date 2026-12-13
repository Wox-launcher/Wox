package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	corehotkey "wox/hotkey"
	"wox/setting/definition"
	"wox/util"
	"wox/util/diagnostic"
	utilhotkey "wox/util/hotkey"

	"github.com/google/uuid"
)

type HotkeyKind string

const (
	HotkeyKindNormalCombo    HotkeyKind = "normalCombo"
	HotkeyKindDoubleModifier HotkeyKind = "doubleModifier"
	HotkeyKindCapsLockCombo  HotkeyKind = "capsLockCombo"
	HotkeyKindPressModifier  HotkeyKind = "pressModifier"
	HotkeyKindHoldModifier   HotkeyKind = "holdModifier"
	HotkeyKindHoldKey        HotkeyKind = "holdKey"
)

type HotkeyPhase string

const (
	HotkeyPhaseTriggered HotkeyPhase = "triggered"
	HotkeyPhaseStarted   HotkeyPhase = "started"
	HotkeyPhaseEnded     HotkeyPhase = "ended"
)

type HotkeyEndReason string

const (
	HotkeyEndReleased       HotkeyEndReason = "released"
	HotkeyEndInterrupted    HotkeyEndReason = "interrupted"
	HotkeyEndDisabled       HotkeyEndReason = "disabled"
	HotkeyEndBindingChanged HotkeyEndReason = "bindingChanged"
	HotkeyEndUnavailable    HotkeyEndReason = "unavailable"
)

type HotkeyEvent struct {
	SettingKey   string
	ItemID       string `json:",omitempty"`
	ColumnKey    string `json:",omitempty"`
	Kind         HotkeyKind
	Phase        HotkeyPhase
	Hotkey       string
	ActivationID string
	Timestamp    int64
	Env          *QueryEnv       `json:",omitempty"`
	EndReason    HotkeyEndReason `json:",omitempty"`
}
type OnHotkeyOption struct {
	Callback func(context.Context, HotkeyEvent) `json:"-"`
}
type OnHotkeyResult struct {
	Success bool
	ErrMsg  string
}

type HotkeyBindingApplier func(context.Context, string, []corehotkey.Entry, func() error) error

var hotkeyCapability struct {
	sync.RWMutex
	apply HotkeyBindingApplier
}

// SetHotkeyBindingApplier injects the shared registry without a plugin-to-UI dependency.
func SetHotkeyBindingApplier(apply HotkeyBindingApplier) {
	hotkeyCapability.Lock()
	hotkeyCapability.apply = apply
	hotkeyCapability.Unlock()
}

// hotkeySubscription owns one init cycle, immutable binding definitions and event delivery.
type hotkeySubscription struct {
	managed         bool
	runtimeCallback func(context.Context, HotkeyEvent)
	mu              sync.Mutex
	callback        func(context.Context, HotkeyEvent)
	enabled         bool
	closed          bool
	bindings        []*pluginHotkeyBinding
}
type pluginHotkeyBinding struct {
	event        HotkeyEvent
	description  string
	owner        *APIImpl
	subscription *hotkeySubscription
	mu           sync.Mutex
	activation   string
	endReason    HotkeyEndReason
	closed       bool
	queue        []HotkeyEvent
	wake         chan struct{}
	done         chan struct{}
}

// armProcessHotkeys installs static global bindings while the plugin sleeps. A press waits
// for Init to supply its callback before forwarding the original activation.
func (i *Instance) armProcessHotkeys(ctx context.Context) error {
	api, ok := i.API.(*APIImpl)
	if !ok || i.Setting == nil {
		return nil
	}
	if !i.Metadata.hasGlobalHotkeys() {
		return nil
	}
	api.hotkeyMu.Lock()
	defer api.hotkeyMu.Unlock()
	if api.hotkeys != nil {
		return nil
	}
	// Keep the sleeping subscription editable even if its initial binding conflicts.
	sub := &hotkeySubscription{managed: true, enabled: true}
	sub.callback = func(c context.Context, event HotkeyEvent) {
		done, err := GetPluginManager().UsePluginProcess(c, i)
		if err != nil {
			return
		}
		defer done()
		// Recovery can install a fresh subscription while this press is waking the interpreter.
		api.hotkeyMu.Lock()
		current := api.hotkeys
		api.hotkeyMu.Unlock()
		if current == nil {
			return
		}
		current.mu.Lock()
		callback := current.callback
		if current.managed {
			callback = current.runtimeCallback
		}
		closed := current.closed
		current.mu.Unlock()
		if !closed && callback != nil {
			callback(c, event)
		}
	}
	api.hotkeysStopped = false
	api.hotkeys = sub
	if err := api.applyHotkeys(ctx, nil, nil); err != nil {
		util.GetLogger().Warn(ctx, "register sleeping plugin hotkeys: "+err.Error())
		return err
	}
	return nil
}

// OnHotkey subscribes once per init cycle; global settings become live only after successful Init.
func (a *APIImpl) OnHotkey(ctx context.Context, option OnHotkeyOption) OnHotkeyResult {
	if a.pluginInstance == nil || option.Callback == nil {
		return OnHotkeyResult{ErrMsg: "hotkey callback is required"}
	}
	a.hotkeyMu.Lock()
	defer a.hotkeyMu.Unlock()
	if a.hotkeysStopped {
		return OnHotkeyResult{ErrMsg: "plugin is stopped"}
	}
	if sub := a.hotkeys; sub != nil && sub.managed {
		sub.mu.Lock()
		defer sub.mu.Unlock()
		if sub.runtimeCallback != nil {
			return OnHotkeyResult{ErrMsg: "OnHotkey is already subscribed"}
		}
		sub.runtimeCallback = option.Callback
		return OnHotkeyResult{Success: true}
	}
	if a.hotkeys != nil {
		return OnHotkeyResult{ErrMsg: "OnHotkey is already subscribed"}
	}
	a.hotkeys = &hotkeySubscription{callback: option.Callback}
	initialized, _ := a.pluginInstance.initStatus()
	if initialized {
		if err := a.activateHotkeysLocked(ctx); err != nil {
			a.hotkeys = nil
			return OnHotkeyResult{ErrMsg: err.Error()}
		}
	}
	return OnHotkeyResult{Success: true}
}

// collectHotkeys reads static metadata only; dynamic settings do not silently acquire global bindings.
func (a *APIImpl) collectHotkeys(ctx context.Context, overrides map[string]string) ([]*pluginHotkeyBinding, error) {
	var result []*pluginHotkeyBinding
	pluginName := a.pluginInstance.Metadata.GetName(ctx)
	add := func(settingKey, itemID, columnKey, hotkey, label string, allowed []string) error {
		hotkey = strings.TrimSpace(hotkey)
		if hotkey == "" {
			return nil
		}
		kind, err := utilhotkey.BindingKind(hotkey)
		if err != nil {
			return fmt.Errorf("%s: %w", settingKey, err)
		}
		if len(allowed) > 0 && !slices.Contains(allowed, string(kind)) {
			return fmt.Errorf("%s: hotkey kind %s is not allowed", settingKey, kind)
		}
		description := strings.TrimSpace(label)
		if description == "" {
			description = pluginName
		} else if pluginName != "" && description != pluginName {
			description = pluginName + " — " + description
		}
		result = append(result, &pluginHotkeyBinding{
			event:        HotkeyEvent{SettingKey: settingKey, ItemID: itemID, ColumnKey: columnKey, Hotkey: hotkey, Kind: HotkeyKind(kind)},
			description:  description,
			owner:        a,
			subscription: a.hotkeys,
			wake:         make(chan struct{}, 1),
			done:         make(chan struct{}),
		})
		if len(result) > 128 {
			return errors.New("at most 128 global hotkey bindings are supported per plugin")
		}
		return nil
	}
	for _, item := range a.pluginInstance.Metadata.SettingDefinitions {
		if item.Value == nil || slices.Contains(item.DisabledInPlatforms, util.Platform(util.GetCurrentPlatform())) {
			continue
		}
		settingKey := item.Value.GetKey()
		read := func() string {
			if value, ok := overrides[settingKey]; ok {
				return value
			}
			return a.GetSetting(ctx, settingKey)
		}
		switch v := item.Value.(type) {
		case *definition.PluginSettingValueHotkey:
			if v.Scope == definition.HotkeyScopeGlobal {
				if err := add(settingKey, "", "", read(), a.GetTranslation(ctx, v.Label), v.AllowedHotkeyKinds); err != nil {
					return nil, err
				}
			}
		case *definition.PluginSettingValueTable:
			globalColumns := 0
			for _, column := range v.Columns {
				if column.Type == definition.PluginSettingValueTableColumnTypeHotkey && column.Scope == definition.HotkeyScopeGlobal {
					globalColumns++
				}
			}
			if globalColumns == 0 {
				continue
			}
			tableTitle := a.GetTranslation(ctx, v.Title)
			raw := read()
			if raw == "" {
				raw = "[]"
			}
			var rows []map[string]json.RawMessage
			if err := json.Unmarshal([]byte(raw), &rows); err != nil {
				return nil, fmt.Errorf("%s: invalid hotkey table: %w", settingKey, err)
			}
			idField := v.HotkeyIdentityField
			if idField == "" {
				idField = "id"
			}
			seen := map[string]bool{}
			for _, row := range rows {
				var id string
				_ = json.Unmarshal(row[idField], &id)
				var disabled bool
				if v.HotkeyDisabledField != "" {
					if raw, ok := row[v.HotkeyDisabledField]; ok {
						if err := json.Unmarshal(raw, &disabled); err != nil {
							return nil, fmt.Errorf("%s: invalid disabled flag", settingKey)
						}
					}
				}
				if disabled {
					continue
				}
				var name string
				_ = json.Unmarshal(row["name"], &name)
				name = strings.TrimSpace(name)
				hasBinding := false
				for _, column := range v.Columns {
					if column.Type == definition.PluginSettingValueTableColumnTypeHotkey && column.Scope == definition.HotkeyScopeGlobal {
						var binding string
						if raw, ok := row[column.Key]; ok {
							if err := json.Unmarshal(raw, &binding); err != nil {
								return nil, fmt.Errorf("%s: invalid hotkey value", settingKey)
							}
						}
						if strings.TrimSpace(binding) == "" {
							continue
						}
						hasBinding = true
						if id == "" {
							return nil, fmt.Errorf("%s: global hotkey rows require stable %s", settingKey, idField)
						}
						label := name
						if label == "" {
							label = tableTitle
						}
						if name == "" || globalColumns > 1 {
							columnLabel := a.GetTranslation(ctx, column.Label)
							if label == "" {
								label = columnLabel
							} else if columnLabel != "" && columnLabel != label {
								label += " — " + columnLabel
							}
						}
						if err := add(settingKey, id, column.Key, binding, label, column.AllowedHotkeyKinds); err != nil {
							return nil, err
						}
					}
				}
				if hasBinding {
					if seen[id] {
						return nil, fmt.Errorf("%s: duplicate row ID %s", settingKey, id)
					}
					seen[id] = true
				}
			}
		}
	}
	return result, nil
}

// applyHotkeys keeps the last working registration when validation or persistence fails.
func (a *APIImpl) applyHotkeys(ctx context.Context, overrides map[string]string, persist func() error) error {
	next, err := a.collectHotkeys(ctx, overrides)
	if err != nil {
		return err
	}
	if len(next) == len(a.hotkeys.bindings) {
		unchanged := true
		for i := range next {
			if next[i].event != a.hotkeys.bindings[i].event || next[i].description != a.hotkeys.bindings[i].description {
				unchanged = false
				break
			}
		}
		if unchanged {
			if persist != nil {
				return persist()
			}
			return nil
		}
	}
	hotkeyCapability.RLock()
	apply := hotkeyCapability.apply
	hotkeyCapability.RUnlock()
	if apply == nil {
		if len(next) == 0 {
			if persist != nil {
				return persist()
			}
			return nil
		}
		return errors.New("global hotkey service unavailable")
	}
	// Reuse callback owners across label edits and changes to other bindings.
	reused := make(map[*pluginHotkeyBinding]bool, len(next))
	entries := make([]corehotkey.Entry, 0, len(next))
	for i, binding := range next {
		b := binding
		for _, old := range a.hotkeys.bindings {
			if !reused[old] && old.event == binding.event {
				b = old
				next[i] = old
				reused[old] = true
				break
			}
		}
		entry := corehotkey.Entry{
			ID:          b.event.SettingKey + "\x00" + b.event.ItemID + "\x00" + b.event.ColumnKey,
			CombineKey:  b.event.Hotkey,
			Description: binding.description,
			OnPress:     func() { b.enqueue(HotkeyPhaseTriggered, "") },
		}
		if b.event.Kind == HotkeyKindHoldModifier || b.event.Kind == HotkeyKindHoldKey {
			entry.OnPress = func() {}
			entry.OnRelease = func() {}
			entry.OnHoldTransition = func(t utilhotkey.HoldTransition) {
				if t.Started {
					b.enqueue(HotkeyPhaseStarted, "")
				} else {
					b.enqueue(HotkeyPhaseEnded, HotkeyEndReason(t.Reason))
				}
			}
		}
		entries = append(entries, entry)
	}
	// Native re-registration ends active holds; report the owning setting change.
	for _, old := range a.hotkeys.bindings {
		old.mu.Lock()
		old.endReason = HotkeyEndBindingChanged
		old.mu.Unlock()
	}
	err = apply(ctx, a.pluginInstance.Metadata.Id, entries, persist)
	for _, old := range a.hotkeys.bindings {
		old.mu.Lock()
		old.endReason = ""
		old.mu.Unlock()
	}
	if err != nil {
		return err
	}
	for _, old := range a.hotkeys.bindings {
		if !reused[old] {
			old.stop(HotkeyEndBindingChanged)
		}
	}
	a.hotkeys.bindings = next
	for i, binding := range next {
		binding.description = entries[i].Description
		if !reused[binding] {
			util.Go(ctx, "plugin hotkey events", binding.deliver)
		}
	}
	return nil
}

func (a *APIImpl) activateHotkeysLocked(ctx context.Context) error {
	if a.hotkeys == nil {
		return nil
	}
	if err := a.applyHotkeys(ctx, nil, nil); err != nil {
		return err
	}
	a.hotkeys.mu.Lock()
	a.hotkeys.enabled = true
	a.hotkeys.mu.Unlock()
	return nil
}

// ActivateHotkeys runs after Init; registration errors remain visible as plugin initialization errors.
func (a *APIImpl) ActivateHotkeys(ctx context.Context) error {
	a.hotkeyMu.Lock()
	defer a.hotkeyMu.Unlock()
	return a.activateHotkeysLocked(ctx)
}

// RefreshHotkeys reconciles externally persisted changes, such as Cloud Sync.
func (a *APIImpl) RefreshHotkeys(ctx context.Context) error {
	a.hotkeyMu.Lock()
	defer a.hotkeyMu.Unlock()
	if a.hotkeys == nil || !a.hotkeys.enabled {
		return nil
	}
	if err := a.applyHotkeys(ctx, nil, nil); err != nil {
		// The synchronized value is already persisted. Disable stale bindings, but
		// retain the subscription so a later corrected value can recover.
		for _, binding := range a.hotkeys.bindings {
			binding.stop(HotkeyEndUnavailable)
		}
		a.hotkeys.bindings = nil
		hotkeyCapability.RLock()
		apply := hotkeyCapability.apply
		hotkeyCapability.RUnlock()
		if apply != nil {
			err = errors.Join(err, apply(ctx, a.pluginInstance.Metadata.Id, nil, nil))
		}
		return err
	}
	return nil
}

// stopHotkeysLocked closes admission before touching the platform registry.
func (a *APIImpl) stopHotkeysLocked(ctx context.Context) {
	a.hotkeysStopped = true
	if a.hotkeys == nil {
		return
	}
	a.hotkeys.mu.Lock()
	a.hotkeys.closed = true
	a.hotkeys.enabled = false
	a.hotkeys.mu.Unlock()
	for _, binding := range a.hotkeys.bindings {
		binding.stop(HotkeyEndDisabled)
	}
	hotkeyCapability.RLock()
	apply := hotkeyCapability.apply
	hotkeyCapability.RUnlock()
	if apply != nil {
		if err := apply(ctx, a.pluginInstance.Metadata.Id, nil, nil); err != nil {
			util.GetLogger().Error(ctx, "remove plugin hotkeys: "+diagnostic.ErrorKind(err))
		}
	}
	a.hotkeys = nil
}
func (a *APIImpl) stopHotkeys() {
	a.hotkeyMu.Lock()
	defer a.hotkeyMu.Unlock()
	a.stopHotkeysLocked(util.NewTraceContext())
}

// enqueue is called on the native transition path: it only records state and wakes delivery.
func (b *pluginHotkeyBinding) enqueue(phase HotkeyPhase, reason HotkeyEndReason) {
	b.subscription.mu.Lock()
	enabled := b.subscription.enabled && !b.subscription.closed
	b.subscription.mu.Unlock()
	if !enabled {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	if phase != HotkeyPhaseEnded && len(b.queue) >= 256 {
		return
	}
	e := b.event
	e.Phase = phase
	e.Timestamp = time.Now().UnixMilli()
	if reason == HotkeyEndUnavailable && b.endReason != "" {
		reason = b.endReason
	}
	e.EndReason = reason
	if phase == HotkeyPhaseEnded {
		if b.activation == "" {
			return
		}
		e.ActivationID = b.activation
		b.activation = ""
	} else {
		if phase == HotkeyPhaseStarted && b.activation != "" {
			return
		}
		e.ActivationID = uuid.NewString()
		if phase == HotkeyPhaseStarted {
			b.activation = e.ActivationID
		}
	}
	b.queue = append(b.queue, e)
	select {
	case b.wake <- struct{}{}:
	default:
	}
}

// stop invalidates old native callbacks and wakes the dispatcher so it can finish its queue.
func (b *pluginHotkeyBinding) stop(reason HotkeyEndReason) {
	b.enqueue(HotkeyPhaseEnded, reason)
	b.mu.Lock()
	b.closed = true
	b.mu.Unlock()
	select {
	case b.wake <- struct{}{}:
	default:
	}
}

// deliver preserves per-binding event order; runtime hosts acknowledge dispatch without awaiting plugin promises.
func (b *pluginHotkeyBinding) deliver() {
	defer close(b.done)
	var env *QueryEnv
	for range b.wake {
		for {
			b.mu.Lock()
			if len(b.queue) == 0 {
				closed := b.closed
				b.mu.Unlock()
				if closed {
					return
				}
				break
			}
			event := b.queue[0]
			b.queue = b.queue[1:]
			b.mu.Unlock()
			b.subscription.mu.Lock()
			closed := b.subscription.closed
			callback := b.subscription.callback
			b.subscription.mu.Unlock()
			if closed {
				return
			}
			ctx := util.NewTraceContext()
			if event.Phase != HotkeyPhaseEnded {
				query := Query{}
				manager := GetPluginManager()
				// Global activation can happen without showing Wox, so the last query's
				// cached foreground window is not necessarily the current target.
				if ui := manager.GetUI(); ui != nil {
					if refresher, ok := ui.(interface{ RefreshActiveWindowSnapshot(context.Context) }); ok {
						refresher.RefreshActiveWindowSnapshot(ctx)
					}
				}
				if b.owner.pluginInstance.Metadata.IsSupportFeature(MetadataFeatureQueryEnv) {
					manager.fillResultBindingQueryEnv(ctx, &query)
				}
				query = manager.buildPluginQueryEnv(ctx, b.owner.pluginInstance, query)
				snapshot := query.Env
				env = &snapshot
			}
			event.Env = env
			callback(ctx, event)
		}
	}
}

// setHotkeySetting registers the proposed value before committing it to persisted settings.
func (a *APIImpl) setHotkeySetting(ctx context.Context, option SetSettingOption) SetSettingResult {
	a.hotkeyMu.Lock()
	defer a.hotkeyMu.Unlock()
	if a.hotkeys == nil || !a.hotkeys.enabled {
		return a.persistSetting(ctx, option)
	}
	if !a.isGlobalHotkeySetting(option.Key) {
		return a.persistSetting(ctx, option)
	}
	result := SetSettingResult{}
	err := a.applyHotkeys(ctx, map[string]string{option.Key: option.Value}, func() error {
		result = a.persistSetting(ctx, option)
		if !result.Success {
			return errors.New(result.ErrMsg)
		}
		return nil
	})
	if err != nil {
		return SetSettingResult{ErrMsg: err.Error()}
	}
	return result
}

// hasGlobalHotkeys identifies plugins that can contribute bindings during startup.
func (m Metadata) hasGlobalHotkeys() bool {
	return slices.ContainsFunc(m.SettingDefinitions, declaresGlobalHotkey)
}

func (a *APIImpl) isGlobalHotkeySetting(key string) bool {
	return slices.ContainsFunc(a.pluginInstance.Metadata.SettingDefinitions, func(item definition.PluginSettingDefinitionItem) bool {
		return item.Value != nil && item.Value.GetKey() == key && declaresGlobalHotkey(item)
	})
}

// Global bindings can be declared directly or in a table column.
func declaresGlobalHotkey(item definition.PluginSettingDefinitionItem) bool {
	switch v := item.Value.(type) {
	case *definition.PluginSettingValueHotkey:
		return v.Scope == definition.HotkeyScopeGlobal
	case *definition.PluginSettingValueTable:
		for _, c := range v.Columns {
			if c.Scope == definition.HotkeyScopeGlobal && c.Type == definition.PluginSettingValueTableColumnTypeHotkey {
				return true
			}
		}
	}
	return false
}
