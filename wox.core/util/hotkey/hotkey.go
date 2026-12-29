package hotkey

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"time"
	"wox/util"
	"wox/util/diagnostic"
	"wox/util/keyboard"
)

// addModifierKeyListener lets Windows replace an owned Win release with a masked
// release. Native code preserves physical releases after ordinary keys, so
// system Win combinations keep their original input sequence.
func addModifierKeyListener(handler keyboard.RawKeyHandler, ownsKey func(keyboard.Key) bool) (keyboard.RawKeySubscription, error) {
	return addRawKeyListener(func(event keyboard.RawKeyEvent) bool {
		// Inspect the gesture before the handler clears release state.
		mask := runtime.GOOS == "windows" && event.Type == keyboard.EventTypeKeyUp && (event.Key == keyboard.KeyLeftSuper || event.Key == keyboard.KeyRightSuper) && ownsKey(event.Key)
		consume := handler(event)
		if mask {
			return true
		}
		return consume
	})
}

// platformHotkeyAvailableCheck is a platform hook that can short-circuit the
// standard register-test-unregister availability check. If non-nil, it is called
// first. When the returned `handled` flag is true the returned `available` value
// is used directly and the standard check is skipped. Platforms that have a
// fundamentally different hotkey model (e.g. Wayland's portal-based registration)
// should set this in their init() to avoid incorrect or harmful probe behaviour.
var (
	platformHotkeyAvailableCheck func(ctx context.Context, hotkeyStr string) (available bool, handled bool, err error)
	availabilityProbeMu          sync.Mutex
	addRawKeyListener            = keyboard.AddRawKeyListener
	registerStandaloneHold       = startStandaloneHold
	registerGlobalHotkey         = keyboard.RegisterGlobalHotkey
	tryRegisterGlobalHotkey      = keyboard.TryRegisterGlobalHotkey
)

const (
	availabilityProbeMaxAttempts = 3
	availabilityProbeRetryDelay  = 75 * time.Millisecond
)

type Hotkey struct {
	// combineKey is the original hotkey string used for registration, e.g. "Ctrl+Shift+A".
	combineKey   string
	kind         hotkeyKind
	registration keyboard.HotkeyRegistration
	key          keyboard.Key
	modifierKeys []keyboard.Key
	holdKey      *standaloneHold
}

// HoldEndReason distinguishes normal release from an interrupted gesture.
type HoldEndReason string

const (
	HoldEndReleased    HoldEndReason = "released"
	HoldEndInterrupted HoldEndReason = "interrupted"
	HoldEndUnavailable HoldEndReason = "unavailable"
)

// HoldTransition is delivered synchronously to a short, nonblocking enqueue callback.
type HoldTransition struct {
	Started bool
	Reason  HoldEndReason
}

type Spec struct {
	// AllowShared permits a provisional OS listener when exclusive ownership is unavailable.
	AllowShared      bool
	OnHoldTransition func(HoldTransition)
	CombineKey       string
	Description      string
	Callback         func() // onPress; required
	// CanTriggerBeforeRelease opts safe Windows Caps callbacks out of the synthetic-input release guard.
	// It runs on the callback goroutine, never on the keyboard hook thread.
	CanTriggerBeforeRelease func() bool
	// OnRelease, when non-nil, marks this spec as hold-mode: Callback fires on
	// press and OnRelease fires on release. Hold supports modifier chords and
	// standalone Delete, Insert, and function keys on supported platforms.
	OnRelease func()
}

type Group struct {
	combineKeys  []string
	registration keyboard.HotkeyRegistration
	hotkeys      []*Hotkey
}

// DeliveryPending reports a live registration that still needs a real key press to prove delivery.
func (g *Group) DeliveryPending(combineKey string) bool {
	for _, hk := range g.hotkeys {
		if hk.combineKey == combineKey {
			return hk.deliveryPending()
		}
	}
	return false
}

func (h *Hotkey) deliveryPending() bool {
	pending, ok := h.registration.(interface{ DeliveryPending() bool })
	return ok && pending.DeliveryPending()
}

// PruneStaleShortcuts lets a desktop with persistent bindings reconcile its
// saved actions against the live registration that owns the complete group.
func (g *Group) PruneStaleShortcuts(ctx context.Context) error {
	if owner, ok := g.registration.(interface{ PruneStaleShortcuts(context.Context) error }); ok {
		return owner.PruneStaleShortcuts(ctx)
	}
	return nil
}

// RegisteredCombineKeys returns the combine-key strings that this group
// successfully registered, including both normal (portal/native) hotkeys and
// special hotkeys (double-modifier / CapsLock combos). Callers can use this to
// reconcile their tracked state after a RegisterGroup call in which some
// special hotkeys were skipped due to platform limitations.
func (g *Group) RegisteredCombineKeys() []string {
	keys := make([]string, 0, len(g.combineKeys)+len(g.hotkeys))
	keys = append(keys, g.combineKeys...)
	for _, hk := range g.hotkeys {
		if hk.combineKey != "" {
			keys = append(keys, hk.combineKey)
		}
	}
	return keys
}

func (h *Hotkey) Register(ctx context.Context, combineKey string, callback func()) error {
	return h.register(ctx, combineKey, callback, nil, registerOptions{})
}

// RegisterWithModifierPress registers a press-only hotkey and allows a pure
// left/right modifier chord to be resolved as pressModifier. This is intentionally
// narrow and is currently used by dictation toggle mode only.
func (h *Hotkey) RegisterWithModifierPress(ctx context.Context, combineKey string, callback func()) error {
	return h.register(ctx, combineKey, callback, nil, registerOptions{allowModifierPress: true})
}

// RegisterWithRelease registers a hotkey with an optional release callback. When
// onRelease is non-nil, the hotkey operates in "hold" mode: onPress fires when
// the key combination is pressed, and onRelease fires when the main key is
// released. This is used by the dictation plugin's hold trigger mode.
//
// Hold mode supports exact modifier chords and supported standalone keys.
func (h *Hotkey) RegisterWithRelease(ctx context.Context, combineKey string, onPress func(), onRelease func()) error {
	return h.register(ctx, combineKey, onPress, onRelease, registerOptions{})
}

func (h *Hotkey) register(ctx context.Context, combineKey string, onPress func(), onRelease func(), options registerOptions) error {
	spec, parseErr := h.parseCombineKey(combineKey)
	if parseErr != nil {
		return parseErr
	}
	if validateErr := validateHotkeySpec(spec); validateErr != nil {
		return validateErr
	}
	kind, kindErr := resolveHotkeyKind(spec, onRelease != nil, options)
	if kindErr != nil {
		return kindErr
	}

	// Raw gestures share callback tables, not OS hotkey registrations. A temporary
	// registration could overwrite the owner and then remove it during probe cleanup.
	if options.probe && kind != hotkeyKindNormalCombo {
		var occupied bool
		switch kind {
		case hotkeyKindDoubleModifier:
			_, occupied = doubleKeyCallbacks.Load(spec.doubleModifierKey)
		case hotkeyKindPressModifier:
			_, occupied = pressModifierCallbacks.Load(holdModifierComboString(canonicalHoldModifierKeys(spec.modifierChordKeys)))
		case hotkeyKindCapsLockCombo:
			capsLockComboMu.Lock()
			_, occupied = capsLockComboCallbacks[spec.key]
			capsLockComboMu.Unlock()
		}
		if occupied {
			return keyboard.ErrHotkeyConflict
		}
		return nil
	}

	h.Unregister(ctx)
	h.combineKey = combineKey
	h.kind = kind

	switch kind {
	case hotkeyKindHoldKey:
		hold, err := registerStandaloneHold(spec.key, onPress, onRelease, options.onHoldTransition)
		h.holdKey = hold
		return err
	case hotkeyKindHoldModifier:
		util.GetLogger().Info(ctx, fmt.Sprintf("register hold-modifier hotkey: %s", combineKey))
		h.modifierKeys = canonicalHoldModifierKeys(spec.modifierChordKeys)
		return startHoldModifierTrackingWithEvents(h.modifierKeys, onPress, onRelease, options.onHoldTransition)
	case hotkeyKindPressModifier:
		util.GetLogger().Info(ctx, fmt.Sprintf("register press-modifier hotkey: %s", combineKey))
		h.modifierKeys = canonicalHoldModifierKeys(spec.modifierChordKeys)
		return startPressModifierTracking(h.modifierKeys, onPress)
	case hotkeyKindDoubleModifier:
		util.GetLogger().Info(ctx, fmt.Sprintf("register double hotkey: %s", combineKey))
		h.key = spec.doubleModifierKey
		return registerDoubleHotKey(spec.doubleModifierKey, onPress)
	case hotkeyKindCapsLockCombo:
		util.GetLogger().Info(ctx, fmt.Sprintf("register caps lock hotkey: %s", combineKey))
		h.key = spec.key
		return registerCapsLockComboHotKey(spec.key, onPress, options.canTriggerBeforeRelease)
	}

	registerFn := registerGlobalHotkey
	if options.probe {
		registerFn = tryRegisterGlobalHotkey
	}
	registration, err := registerFn(spec.modifiers, spec.key, onPress)
	if err != nil {
		return err
	}

	util.GetLogger().Info(ctx, fmt.Sprintf("register normal hotkey: %s", combineKey))
	h.registration = registration
	return nil
}

// RegisterGroup registers Linux normal hotkeys as one platform group. On other
// platforms, normal hotkeys are registered independently so one unavailable
// shortcut does not disable unrelated shortcuts.
//
// Special hotkeys (double-modifier and CapsLock combos) are registered
// individually and isolated from the rest of the group: if one of them fails to
// parse, validate, or register (e.g. because evdev read access is unavailable on
// Wayland), it is skipped with a warning instead of aborting the whole group.
// This way a single unsupported special hotkey does not take down unrelated
// portal-registered hotkeys (e.g. alt+space) that share the same Wayland portal
// session. Normal hotkeys are still registered together and a portal-level
// failure there aborts the group.
func RegisterGroup(ctx context.Context, specs []Spec) (*Group, error) {
	group := &Group{}
	keyboardSpecs := make([]keyboard.GlobalHotkeySpec, 0, len(specs))

	parser := &Hotkey{}
	registeredSpecial := map[string]bool{}
	for _, spec := range specs {
		parsed, parseErr := parser.parseCombineKey(spec.CombineKey)
		if parseErr != nil {
			if isSpecialHotkeySpec(spec.CombineKey, parser) {
				util.GetLogger().Warn(ctx, fmt.Sprintf("skip special hotkey in group, parse failed: %s: %s", spec.CombineKey, parseErr.Error()))
				continue
			}
			group.Unregister(ctx)
			return nil, parseErr
		}
		if validateErr := validateHotkeySpec(parsed); validateErr != nil {
			if parsed.isDoubleModifier() || parsed.isCapsLockKey() || parsed.isModifierChord() {
				util.GetLogger().Warn(ctx, fmt.Sprintf("skip special hotkey in group, validation failed: %s: %s", spec.CombineKey, validateErr.Error()))
				continue
			}
			group.Unregister(ctx)
			return nil, validateErr
		}

		if parsed.isDoubleModifier() || parsed.isCapsLockKey() || parsed.isModifierChord() || spec.OnRelease != nil {
			// Synced or older settings may bypass validation; keep the first owner.
			binding, _ := BindingKey(spec.CombineKey)
			if registeredSpecial[binding] {
				util.GetLogger().Warn(ctx, fmt.Sprintf("skip duplicate special hotkey: %s", spec.CombineKey))
				continue
			}
			hk := &Hotkey{}
			var err error
			if spec.OnRelease != nil {
				// Hold-mode registration tracks both press and release events.
				err = hk.register(ctx, spec.CombineKey, spec.Callback, spec.OnRelease, registerOptions{onHoldTransition: spec.OnHoldTransition})
			} else if parsed.isModifierChord() {
				// Press-only modifier chord needs RegisterWithModifierPress so the
				// chord is resolved as a press trigger, not a normal combo.
				err = hk.RegisterWithModifierPress(ctx, spec.CombineKey, spec.Callback)
			} else {
				err = hk.register(ctx, spec.CombineKey, spec.Callback, nil, registerOptions{canTriggerBeforeRelease: spec.CanTriggerBeforeRelease})
			}
			if err != nil {
				util.GetLogger().Warn(ctx, fmt.Sprintf("skip special hotkey in group, register failed: %s: %s", spec.CombineKey, err.Error()))
				continue
			}
			registeredSpecial[binding] = true
			group.hotkeys = append(group.hotkeys, hk)
			continue
		}

		if util.IsLinux() {
			keyboardSpecs = append(keyboardSpecs, keyboard.GlobalHotkeySpec{
				Modifiers:   parsed.modifiers,
				Key:         parsed.key,
				Description: spec.Description,
				Callback:    spec.Callback,
			})
			group.combineKeys = append(group.combineKeys, spec.CombineKey)
			continue
		}

		// Windows and macOS expose independent native registrations. Preserve
		// successful shortcuts when another application owns one of the others.
		hk := &Hotkey{}
		if err := hk.Register(ctx, spec.CombineKey, spec.Callback); err != nil {
			util.GetLogger().Warn(ctx, fmt.Sprintf("skip unavailable normal hotkey in group: %s: %s", spec.CombineKey, err.Error()))
			continue
		}
		if !spec.AllowShared && hk.deliveryPending() {
			hk.Unregister(ctx)
			continue
		}
		group.hotkeys = append(group.hotkeys, hk)
	}

	if len(keyboardSpecs) > 0 {
		registration, err := keyboard.RegisterGlobalHotkeys(keyboardSpecs)
		if err != nil {
			group.Unregister(ctx)
			return nil, err
		}
		group.registration = registration
		for _, combineKey := range group.combineKeys {
			util.GetLogger().Info(ctx, fmt.Sprintf("register normal hotkey: %s", combineKey))
		}
	}

	return group, nil
}

// isSpecialHotkeySpec reports whether combineKey parses as a double-modifier or
// CapsLock combo hotkey. Used to decide whether a parse failure should be
// isolated (special hotkeys) or propagated (normal hotkeys). A parse error
// means we cannot classify the hotkey, so this falls back to false to keep the
// historical fail-fast behavior for malformed normal hotkeys.
func isSpecialHotkeySpec(combineKey string, parser *Hotkey) bool {
	spec, err := parser.parseCombineKey(combineKey)
	if err != nil {
		return false
	}
	return spec.isDoubleModifier() || spec.isCapsLockKey() || spec.isModifierChord()
}

func (g *Group) Unregister(ctx context.Context) {
	if g == nil {
		return
	}

	if g.registration != nil {
		for _, combineKey := range g.combineKeys {
			util.GetLogger().Info(ctx, fmt.Sprintf("unregister normal hotkey: %s", combineKey))
		}
		if err := g.registration.Unregister(); err != nil {
			util.GetLogger().Error(ctx, fmt.Sprintf("failed to unregister hotkey group: %s", err.Error()))
		}
		g.registration = nil
		g.combineKeys = nil
	}

	for _, hk := range g.hotkeys {
		hk.Unregister(ctx)
	}
	g.hotkeys = nil
}

func (h *Hotkey) Unregister(ctx context.Context) {
	_ = h.unregister(ctx)
}

// unregister releases the active registration and returns the native failure for callers that need probe diagnostics.
func (h *Hotkey) unregister(ctx context.Context) error {
	// Stop hold-mode release tracking first so the release callback does not
	// fire while we are tearing down the press registration.
	switch h.kind {
	case hotkeyKindHoldKey:
		if h.holdKey != nil {
			h.holdKey.close()
			h.holdKey = nil
		}
		h.kind = hotkeyKindUnknown
	case hotkeyKindHoldModifier:
		stopHoldModifierTracking(h.modifierKeys)
		h.modifierKeys = nil
		h.kind = hotkeyKindUnknown
	case hotkeyKindPressModifier:
		stopPressModifierTracking(h.modifierKeys)
		h.modifierKeys = nil
		h.kind = hotkeyKindUnknown
	case hotkeyKindDoubleModifier:
		util.GetLogger().Info(ctx, fmt.Sprintf("unregister double hotkey: %s", h.combineKey))
		unregisterDoubleHotKey(h.key)
		h.key = keyboard.KeyUnknown
		h.kind = hotkeyKindUnknown
		return nil
	case hotkeyKindCapsLockCombo:
		util.GetLogger().Info(ctx, fmt.Sprintf("unregister caps lock hotkey: %s", h.combineKey))
		unregisterCapsLockComboHotKey(h.key)
		h.key = keyboard.KeyUnknown
		h.kind = hotkeyKindUnknown
		return nil
	}

	if h.registration == nil {
		return nil
	}

	util.GetLogger().Info(ctx, fmt.Sprintf("unregister normal hotkey: %s", h.combineKey))
	if err := h.registration.Unregister(); err != nil {
		util.GetLogger().Error(ctx, fmt.Sprintf("failed to unregister hotkey: %s", err.Error()))
		h.registration = nil
		return err
	}
	h.registration = nil
	h.kind = hotkeyKindUnknown
	return nil
}

// IsHotkeyAvailable preserves the bool API for callers that do not display failure reasons.
func IsHotkeyAvailable(ctx context.Context, hotkeyStr string) bool {
	available, _ := CheckHotkeyAvailability(ctx, hotkeyStr)
	return available
}

// CheckHotkeyAvailability preserves backend errors so unreadable configuration is not a conflict.
func CheckHotkeyAvailability(ctx context.Context, hotkeyStr string) (bool, error) {
	// Allow platforms to override the availability check with their own logic.
	// On Wayland the XDG GlobalShortcuts portal does not have a "is this key
	// taken" concept, so we cannot probe availability the same way we do on X11
	// or macOS/Windows.
	if platformHotkeyAvailableCheck != nil {
		if available, handled, err := platformHotkeyAvailableCheck(ctx, hotkeyStr); handled {
			return available, err
		}
	}

	// The probe uses a single-attempt registration. Windows RegisterHotKey
	// otherwise retries a taken combo (Ctrl+Shift+P, etc.) as if Wox had just
	// released it, which delayed the recorder error by more than a second.
	// Serialize and retry the one-shot probe briefly so rapid validation cannot
	// observe a hotkey the previous probe has just released.
	availabilityProbeMu.Lock()
	defer availabilityProbeMu.Unlock()

	var lastRegisterErr error
	for attempt := 1; attempt <= availabilityProbeMaxAttempts; attempt++ {
		hk := Hotkey{}
		registerErr := hk.register(ctx, hotkeyStr, func() {}, nil, registerOptions{probe: true})
		if registerErr == nil {
			if unregisterErr := hk.unregister(ctx); unregisterErr != nil {
				util.GetLogger().Warn(ctx, fmt.Sprintf("hotkey availability probe failed to unregister: err=%s", diagnostic.ErrorKind(unregisterErr)))
				return false, nil
			}
			if attempt > 1 {
				util.GetLogger().Info(ctx, fmt.Sprintf("hotkey availability probe recovered after retry: attempt=%d", attempt))
			}
			return true, nil
		}

		if errors.Is(registerErr, keyboard.ErrHotkeyNeedsConfirmation) {
			return false, registerErr
		}
		lastRegisterErr = registerErr
		if attempt < availabilityProbeMaxAttempts {
			util.GetLogger().Warn(ctx, fmt.Sprintf("hotkey availability probe register failed, retrying: attempt=%d err=%s", attempt, diagnostic.ErrorKind(registerErr)))
			time.Sleep(availabilityProbeRetryDelay)
		}
	}

	if lastRegisterErr != nil {
		util.GetLogger().Warn(ctx, fmt.Sprintf("hotkey availability probe unavailable after retries: attempts=%d err=%s", availabilityProbeMaxAttempts, diagnostic.ErrorKind(lastRegisterErr)))
	}
	return false, nil
}

// ProbeHotkeyAvailability performs a quiet single-attempt availability check for
// background polling without retries, sleep delays, or conflict warning logs.
func ProbeHotkeyAvailability(ctx context.Context, hotkeyStr string) (bool, error) {
	if platformHotkeyAvailableCheck != nil {
		if available, handled, err := platformHotkeyAvailableCheck(ctx, hotkeyStr); handled {
			return available, err
		}
	}

	availabilityProbeMu.Lock()
	defer availabilityProbeMu.Unlock()

	hk := Hotkey{}
	if err := hk.register(ctx, hotkeyStr, func() {}, nil, registerOptions{probe: true}); err != nil {
		if errors.Is(err, keyboard.ErrGlobalHotkeysUnavailable) || errors.Is(err, keyboard.ErrHotkeyNeedsConfirmation) {
			return false, err
		}
		return false, nil
	}
	if unregisterErr := hk.unregister(ctx); unregisterErr != nil {
		util.GetLogger().Warn(ctx, fmt.Sprintf("hotkey quiet probe failed to unregister: err=%s", diagnostic.ErrorKind(unregisterErr)))
		return false, nil
	}
	return true, nil
}
