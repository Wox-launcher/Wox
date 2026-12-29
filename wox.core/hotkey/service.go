package hotkey

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"wox/i18n"
	"wox/setting"
	"wox/util"
	utilhotkey "wox/util/hotkey"
	"wox/util/selection"
)

// Callbacks routes Wox-owned hotkey triggers back to their owning subsystem.
type Callbacks struct {
	OnMain                       func(combineKey string)
	OnSelection                  func(combineKey string)
	OnQuery                      func(combineKey string, queryHotkey setting.QueryHotkey)
	QueryCanTriggerBeforeRelease func(queryHotkey setting.QueryHotkey) bool
	OnResult                     func(combineKey string, binding setting.ResultBinding)
}

// WoxConfig is the hotkey subset of Wox settings used by the service.
type WoxConfig struct {
	MainHotkey      string
	SelectionHotkey string
	QueryHotkeys    []setting.QueryHotkey
	ResultBindings  []setting.ResultBinding
}

// Service is the Wox business-layer registry for global hotkeys.
type Service struct {
	callbacks Callbacks
	collector *collector

	mu                sync.Mutex
	group             *utilhotkey.Group
	registeredSpecs   []utilhotkey.Spec
	registered        []Entry
	collectingPlugins bool
	shuttingDown      bool
}

// ErrRestoreFailed indicates the previous native group could not be reinstated.
var ErrRestoreFailed = errors.New("failed to restore previous hotkeys")

var errHotkeyServiceShuttingDown = errors.New("hotkey service is shutting down")

// NewService creates a Wox hotkey service with the given trigger callbacks.
func NewService(callbacks Callbacks) *Service {
	return &Service{
		callbacks: callbacks,
		collector: newCollector(),
	}
}

// WoxConfigFromSetting snapshots the hotkey fields from Wox settings.
func WoxConfigFromSetting(woxSetting *setting.WoxSetting) WoxConfig {
	return WoxConfig{
		MainHotkey:      woxSetting.MainHotkey.Get(),
		SelectionHotkey: woxSetting.SelectionHotkey.Get(),
		QueryHotkeys:    cloneQueryHotkeys(woxSetting.QueryHotkeys.Get()),
		ResultBindings:  resultBindingsFromSetting(woxSetting),
	}
}

// CollectWoxSettings collects startup Wox-setting hotkeys before plugins load.
func (s *Service) CollectWoxSettings(ctx context.Context, config WoxConfig, batchPlugins bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.collectingPlugins = batchPlugins
	s.collectWoxConfig(ctx, config)
}

// RegisterAll binds all collected hotkeys to the platform in one pass.
func (s *Service) RegisterAll(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.collectingPlugins = false
	return s.registerAllLocked(ctx)
}

// UpdateWoxConfig registers a pending Wox hotkey config and optionally restores
// the collector if registration fails before the caller persists the setting.
func (s *Service) UpdateWoxConfig(ctx context.Context, config WoxConfig, restoreCollectorOnFailure bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shuttingDown {
		return errHotkeyServiceShuttingDown
	}

	previousEntries := s.collector.snapshot()
	s.collectWoxConfig(ctx, config)
	if restoreCollectorOnFailure {
		if err := validateHotkeyConflicts(s.collector.snapshot()); err != nil {
			s.collector.restore(previousEntries)
			return err
		}
	}
	if err := s.registerAllLocked(ctx); err != nil {
		if restoreCollectorOnFailure {
			s.collector.restore(previousEntries)
		}
		return err
	}
	return nil
}

// PruneStaleShortcuts serializes cleanup with group replacement. A partial
// registration cannot tell us which shortcuts have actually been retired.
func (s *Service) PruneStaleShortcuts(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shuttingDown || s.collectingPlugins || s.group == nil || len(s.registered) != len(s.collector.entries) {
		return nil
	}
	return s.group.PruneStaleShortcuts(ctx)
}

// BeginShutdown keeps the current group intact while plugins close their callbacks.
// Rebinding a shrinking group can make KDE forget configured plugin shortcuts.
func (s *Service) BeginShutdown() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shuttingDown = true
}

// UnregisterAll unregisters all hotkeys managed by this service.
func (s *Service) UnregisterAll(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unregisterLocked(ctx)
}

// Snapshot returns a copy of all collected Wox hotkey entries.
func (s *Service) Snapshot() []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.collector.snapshot()
}

// IsRegistered reports whether one collected hotkey entry currently owns a platform registration.
func (s *Service) IsRegistered(source EntrySource, id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, entry := range s.registered {
		if entry.Source == source && entry.ID == id {
			return true
		}
	}
	return false
}

// MainHotkeyDeliveryPending distinguishes an unverified listener from an exclusive binding.
func (s *Service) MainHotkeyDeliveryPending() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, entry := range s.registered {
		if entry.Source == SourceMain && s.group != nil {
			return s.group.DeliveryPending(entry.CombineKey)
		}
	}
	return false
}

// EffectiveSelectionHotkeyForRuntime returns the runtime selection hotkey.
func EffectiveSelectionHotkeyForRuntime(selectionHotkey string) string {
	if !selection.SupportsSelectionQuery() {
		return ""
	}
	return strings.TrimSpace(selectionHotkey)
}

func (s *Service) registerAllLocked(ctx context.Context) error {
	if s.shuttingDown {
		return errHotkeyServiceShuttingDown
	}
	entries := usableResultHotkeys(ctx, s.collector.snapshot())
	specs, specsErr := buildHotkeySpecs(entries)
	if specsErr != nil {
		return specsErr
	}

	if len(specs) == 0 {
		s.unregisterLocked(ctx)
		return nil
	}

	return s.registerSpecsLocked(ctx, entries, specs)
}

func buildHotkeySpecs(entries []Entry) ([]utilhotkey.Spec, error) {
	specs := make([]utilhotkey.Spec, 0, len(entries))
	for _, e := range entries {
		combineKey := e.CombineKey
		parsed, parseErr := utilhotkey.ParseBinding(combineKey)
		if parseErr != nil {
			return nil, fmt.Errorf("invalid hotkey binding: source=%s id=%s key=%s: %w", e.Source, e.ID, combineKey, parseErr)
		}
		if parsed.CombineKey == "" {
			continue
		}
		if e.OnPress == nil {
			return nil, fmt.Errorf("hotkey callback is required: source=%s id=%s key=%s", e.Source, e.ID, combineKey)
		}

		spec := utilhotkey.Spec{
			AllowShared:             e.Source == SourceMain || e.Source == SourceSelection,
			CombineKey:              parsed.CombineKey,
			Description:             e.Description,
			Callback:                e.OnPress,
			CanTriggerBeforeRelease: e.CanTriggerBeforeRelease,
			OnHoldTransition:        e.OnHoldTransition,
		}
		if parsed.Trigger == utilhotkey.TriggerHold {
			if _, err := utilhotkey.BindingKind(combineKey); err != nil {
				return nil, fmt.Errorf("invalid hold hotkey: source=%s id=%s key=%s: %w", e.Source, e.ID, combineKey, err)
			}
			if e.OnRelease == nil {
				return nil, fmt.Errorf("hold hotkey release callback is required: source=%s id=%s key=%s", e.Source, e.ID, combineKey)
			}
			spec.OnRelease = e.OnRelease
		}
		specs = append(specs, spec)
	}
	return specs, nil
}

func (s *Service) registerSpecsLocked(ctx context.Context, entries []Entry, specs []utilhotkey.Spec) error {
	previousSpecs := cloneHotkeySpecs(s.registeredSpecs)
	previousRegistered := cloneEntries(s.registered)
	if s.group != nil {
		s.group.Unregister(ctx)
		s.group = nil
		s.registeredSpecs = nil
		s.registered = nil
	}

	group, err := utilhotkey.RegisterGroup(ctx, specs)
	if err != nil {
		if len(previousSpecs) > 0 {
			restoreGroup, restoreErr := utilhotkey.RegisterGroup(ctx, previousSpecs)
			if restoreErr != nil {
				return fmt.Errorf("failed to register hotkeys: %w; %w: %v", err, ErrRestoreFailed, restoreErr)
			}
			s.group = restoreGroup
			s.registeredSpecs, s.registered = registeredHotkeyState(previousSpecs, previousRegistered, restoreGroup.RegisteredCombineKeys())
		}
		return err
	}

	// A settings edit can activate the group while startup is still collecting.
	// Subsequent plugin unloads must then release their live callbacks immediately.
	s.collectingPlugins = false
	s.group = group
	s.registeredSpecs, s.registered = registeredHotkeyState(specs, entries, group.RegisteredCombineKeys())
	return nil
}

func (s *Service) unregisterLocked(ctx context.Context) {
	if s.group != nil {
		s.group.Unregister(ctx)
		s.group = nil
	}
	s.registeredSpecs = nil
	s.registered = nil
}

// registeredHotkeyState reconciles partial non-Linux registrations with their owning entries.
func registeredHotkeyState(specs []utilhotkey.Spec, entries []Entry, registeredCombineKeys []string) ([]utilhotkey.Spec, []Entry) {
	remaining := make(map[string]int, len(registeredCombineKeys))
	for _, combineKey := range registeredCombineKeys {
		remaining[combineKey]++
	}

	registeredSpecs := make([]utilhotkey.Spec, 0, len(registeredCombineKeys))
	registeredEntries := make([]Entry, 0, len(registeredCombineKeys))
	specIndex := 0
	for _, entry := range entries {
		binding, err := utilhotkey.ParseBinding(entry.CombineKey)
		if err != nil || binding.CombineKey == "" {
			continue
		}
		spec := specs[specIndex]
		specIndex++
		// Registered keys omit the persisted hold: prefix, as do the native specs.
		if remaining[spec.CombineKey] == 0 {
			continue
		}
		remaining[spec.CombineKey]--
		registeredSpecs = append(registeredSpecs, spec)
		registeredEntries = append(registeredEntries, entry)
	}
	return registeredSpecs, registeredEntries
}

func cloneHotkeySpecs(specs []utilhotkey.Spec) []utilhotkey.Spec {
	if len(specs) == 0 {
		return nil
	}
	return append([]utilhotkey.Spec(nil), specs...)
}

func cloneEntries(entries []Entry) []Entry {
	if len(entries) == 0 {
		return nil
	}
	return append([]Entry(nil), entries...)
}

func (s *Service) collectWoxConfig(ctx context.Context, config WoxConfig) {
	translations := i18n.GetI18nManager()
	mainHotkey := strings.TrimSpace(config.MainHotkey)
	if mainHotkey != "" {
		combineKey := mainHotkey
		s.collector.set(SourceMain, "main", Entry{
			CombineKey:  combineKey,
			Description: translations.TranslateWox(ctx, "i18n:ui_hotkey_overview_open_wox"),
			OnPress: func() {
				s.callbacks.OnMain(combineKey)
			},
		})
	} else {
		s.collector.remove(SourceMain, "main")
	}

	selectionHotkey := EffectiveSelectionHotkeyForRuntime(config.SelectionHotkey)
	if selectionHotkey != "" {
		combineKey := selectionHotkey
		s.collector.set(SourceSelection, "selection", Entry{
			CombineKey:  combineKey,
			Description: translations.TranslateWox(ctx, "i18n:ui_hotkey_overview_search_selection"),
			OnPress: func() {
				s.callbacks.OnSelection(combineKey)
			},
		})
	} else {
		s.collector.remove(SourceSelection, "selection")
	}

	queryEntries := make([]Entry, 0, len(config.QueryHotkeys))
	for _, qh := range config.QueryHotkeys {
		if qh.Disabled || strings.TrimSpace(qh.Hotkey) == "" {
			continue
		}
		queryHotkey := qh
		combineKey := strings.TrimSpace(queryHotkey.Hotkey)
		// The query itself can contain private text. Only export the explicit display name.
		description := strings.TrimSpace(queryHotkey.Name)
		if description == "" {
			description = translations.TranslateWox(ctx, "i18n:onboarding_migrate_item_query_hotkey")
		}
		queryEntries = append(queryEntries, Entry{
			ID:          combineKey,
			CombineKey:  combineKey,
			Description: description,
			CanTriggerBeforeRelease: func() bool {
				return s.callbacks.QueryCanTriggerBeforeRelease != nil && s.callbacks.QueryCanTriggerBeforeRelease(queryHotkey)
			},
			OnPress: func() {
				s.callbacks.OnQuery(combineKey, queryHotkey)
			},
		})
	}
	s.collector.replaceSource(SourceQuery, queryEntries)

	s.collectResultBindings(ctx, config.ResultBindings)
}

func cloneQueryHotkeys(queryHotkeys []setting.QueryHotkey) []setting.QueryHotkey {
	if len(queryHotkeys) == 0 {
		return nil
	}
	return append([]setting.QueryHotkey(nil), queryHotkeys...)
}

// resultBindingsFromSetting copies platform bindings when the setting exists.
func resultBindingsFromSetting(woxSetting *setting.WoxSetting) []setting.ResultBinding {
	if woxSetting == nil || woxSetting.ResultBindings == nil {
		return nil
	}
	return setting.CloneResultBindings(woxSetting.ResultBindings.Get())
}

// validateHotkeyConflicts checks all owners before
// native registration can silently skip or overwrite a duplicate chord.
func validateHotkeyConflicts(entries []Entry) error {
	seen := make(map[string]Entry, len(entries))
	for _, entry := range entries {
		key, err := utilhotkey.BindingKey(entry.CombineKey)
		if err != nil {
			if entry.Source == SourceResult {
				return err
			}
			continue
		}
		if key == "" {
			continue
		}
		if previous, found := seen[key]; found {
			if entry.Source == SourceResult || previous.Source == SourceResult || entry.Source == SourcePlugin || previous.Source == SourcePlugin {
				return fmt.Errorf("i18n:plugin_manager_result_hotkey_conflict")
			}
			if entry.Source == SourceMain || previous.Source == SourceMain {
				return fmt.Errorf("i18n:ui_hotkey_conflict_main")
			}
		}
		seen[key] = entry
	}
	return nil
}

// missingResultHotkey checks actual native ownership, not just group success.
func missingResultHotkey(entries, registered []Entry) error {
	for _, entry := range entries {
		if entry.Source != SourceResult {
			continue
		}
		found := false
		for _, active := range registered {
			if active.Source == SourceResult && active.ID == entry.ID && active.CombineKey == entry.CombineKey {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("result hotkey was not registered: %s (%s)", entry.CombineKey, entry.ID)
		}
	}
	return nil
}

// ResultBindingRegistrationError reports partial registrations after startup or sync.
func (s *Service) ResultBindingRegistrationError() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return missingResultHotkey(s.collector.snapshot(), s.registered)
}

// ApplyResultBindings keeps registration and persistence in one serialized change.
// Existing unrelated unavailable hotkeys retain the service's partial-success policy.
func (s *Service) ApplyResultBindings(ctx context.Context, bindings []setting.ResultBinding, persist func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shuttingDown {
		return errHotkeyServiceShuttingDown
	}
	previousEntries := s.collector.snapshot()
	previousSpecs := cloneHotkeySpecs(s.registeredSpecs)
	previousRegistered := cloneEntries(s.registered)
	s.collectResultBindings(ctx, bindings)
	pending := s.collector.snapshot()
	if err := validateHotkeyConflicts(pending); err != nil {
		s.collector.restore(previousEntries)
		return err
	}
	specs, err := buildHotkeySpecs(pending)
	if err != nil {
		s.collector.restore(previousEntries)
		return err
	}
	err = s.registerSpecsLocked(ctx, pending, specs)
	if err == nil {
		err = missingResultHotkey(pending, s.registered)
	}
	if err == nil {
		err = persist()
	}
	if err == nil {
		return nil
	}
	s.collector.restore(previousEntries)
	// Restore the exact previously active registrations, not unavailable saved keys.
	rollbackErr := s.registerSpecsLocked(ctx, previousRegistered, previousSpecs)
	if rollbackErr != nil {
		return errors.Join(err, fmt.Errorf("restore previous hotkeys: %w", rollbackErr))
	}
	return err
}

func hasHotkey(entries []Entry, entry Entry) bool {
	for _, other := range entries {
		if other.Source == entry.Source && other.ID == entry.ID && other.CombineKey == entry.CombineKey {
			return true
		}
	}
	return false
}

// collectResultBindings snapshots callback data for the registered hotkeys.
func (s *Service) collectResultBindings(ctx context.Context, bindings []setting.ResultBinding) {
	entries := make([]Entry, 0, len(bindings))
	for _, binding := range setting.CloneResultBindings(bindings) {
		if strings.TrimSpace(binding.Hotkey) == "" {
			continue
		}
		description := strings.TrimSpace(binding.Title)
		if description == "" {
			description = i18n.GetI18nManager().TranslateWox(ctx, "i18n:plugin_manager_result_hotkey_tag_tooltip")
		}
		entries = append(entries, Entry{
			ID:          binding.Hash,
			CombineKey:  strings.TrimSpace(binding.Hotkey),
			Description: description,
			OnPress: func() {
				if s.callbacks.OnResult != nil {
					s.callbacks.OnResult(binding.Hotkey, binding)
				}
			},
		})
	}
	s.collector.replaceSource(SourceResult, entries)
}

// usableResultHotkeys isolates invalid or conflicting synced bindings so they
// cannot disable main, selection, query, or plugin hotkeys on this device.
func usableResultHotkeys(ctx context.Context, entries []Entry) []Entry {
	used := make(map[string]bool, len(entries))
	for _, entry := range entries {
		if entry.Source != SourceResult {
			key, _ := utilhotkey.BindingKey(entry.CombineKey)
			if key != "" {
				used[key] = true
			}
		}
	}
	usable := entries[:0]
	for _, entry := range entries {
		if entry.Source == SourceResult {
			key, err := utilhotkey.BindingKey(entry.CombineKey)
			_, specErr := buildHotkeySpecs([]Entry{entry})
			if err != nil || specErr != nil || key == "" || used[key] {
				util.GetLogger().Warn(ctx, fmt.Sprintf("skip unavailable result hotkey: %s (%s)", entry.CombineKey, entry.ID))
				continue
			}
			used[key] = true
		}
		usable = append(usable, entry)
	}
	return usable
}
