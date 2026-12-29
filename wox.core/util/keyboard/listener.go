package keyboard

import (
	"errors"
	"fmt"
)

// ErrGlobalHotkeysUnavailable distinguishes a missing registration backend from a key conflict.
var ErrGlobalHotkeysUnavailable = errors.New("global hotkey registration is unavailable in this desktop session")

// ErrHotkeyConflict indicates a confirmed existing binding, rather than a backend failure.
var ErrHotkeyConflict = errors.New("hotkey is already configured")

// ErrHotkeyNeedsConfirmation means a shared listener is possible but a probe cannot prove delivery.
var ErrHotkeyNeedsConfirmation = errors.New("hotkey requires delivery confirmation")

// RawKeyboardDiagnostics snapshots backend health without collecting typed text.
// Native counters are cumulative; compare snapshots around a recording session.
var RawKeyboardDiagnostics = func() string { return "backend diagnostics unavailable" }

var reconcileRawKeyListenerAccessWithPermissionStatusPlatform = func(accessibilityGranted bool) error { return nil }

// ReconcileRawKeyListenerAccessWithPermissionStatus applies a freshly probed macOS permission state to pending listeners.
func ReconcileRawKeyListenerAccessWithPermissionStatus(accessibilityGranted bool) error {
	return reconcileRawKeyListenerAccessWithPermissionStatusPlatform(accessibilityGranted)
}

type Modifier uint32

const (
	// ModifierCtrl is Control on all supported platforms.
	ModifierCtrl Modifier = 1 << iota
	// ModifierShift is Shift on all supported platforms.
	ModifierShift
	// ModifierAlt is Alt on Windows and Linux, Option on macOS.
	ModifierAlt
	// ModifierSuper is the platform primary meta modifier:
	// Command on macOS, Win/Super on Windows and Linux.
	ModifierSuper
)

type Key uint16

const (
	KeyUnknown Key = iota
	KeyA
	KeyB
	KeyC
	KeyD
	KeyE
	KeyF
	KeyG
	KeyH
	KeyI
	KeyJ
	KeyK
	KeyL
	KeyM
	KeyN
	KeyO
	KeyP
	KeyQ
	KeyR
	KeyS
	KeyT
	KeyU
	KeyV
	KeyW
	KeyX
	KeyY
	KeyZ
	Key0
	Key1
	Key2
	Key3
	Key4
	Key5
	Key6
	Key7
	Key8
	Key9
	KeySpace
	KeyReturn
	KeyEscape
	KeyTab
	KeyDelete
	KeyLeft
	KeyRight
	KeyUp
	KeyDown
	KeyF1
	KeyF2
	KeyF3
	KeyF4
	KeyF5
	KeyF6
	KeyF7
	KeyF8
	KeyF9
	KeyF10
	KeyF11
	KeyF12
	KeyF13
	KeyF14
	KeyF15
	KeyF16
	KeyF17
	KeyF18
	KeyF19
	KeyF20
	KeyF21
	KeyF22
	KeyF23
	KeyF24
	KeyCapsLock
	// KeyBackquote represents the backquote/tilde key (` ~).
	KeyBackquote
	// KeyCtrl is Control on all supported platforms.
	KeyCtrl
	// KeyShift is Shift on all supported platforms.
	KeyShift
	// KeyAlt is Alt on Windows and Linux, Option on macOS.
	KeyAlt
	// KeySuper represents the platform primary meta key:
	// Command on macOS, Win/Super on Windows and Linux.
	KeySuper
	// Left/right specific modifier keys. Used by hold-mode hotkeys that
	// need to distinguish which physical modifier key is pressed.
	KeyLeftCtrl
	KeyRightCtrl
	KeyLeftShift
	KeyRightShift
	KeyLeftAlt
	KeyRightAlt
	KeyLeftSuper
	KeyRightSuper
	// Punctuation keys use the unshifted US-layout character as their identity.
	KeyMinus
	KeyEqual
	KeyLeftBracket
	KeyRightBracket
	KeyBackslash
	KeySemicolon
	KeyApostrophe
	KeyComma
	KeyPeriod
	KeySlash
	KeyInsert
	KeyNumpad0
	KeyNumpad1
	KeyNumpad2
	KeyNumpad3
	KeyNumpad4
	KeyNumpad5
	KeyNumpad6
	KeyNumpad7
	KeyNumpad8
	KeyNumpad9
)

func ParseKey(token string) (Key, error) {
	name := normalizeKeyAlias(token)
	switch name {
	case "numpad0", "numpad1", "numpad2", "numpad3", "numpad4", "numpad5", "numpad6", "numpad7", "numpad8", "numpad9":
		return KeyNumpad0 + Key(name[len("numpad")]-'0'), nil
	case "a":
		return KeyA, nil
	case "b":
		return KeyB, nil
	case "c":
		return KeyC, nil
	case "d":
		return KeyD, nil
	case "e":
		return KeyE, nil
	case "f":
		return KeyF, nil
	case "g":
		return KeyG, nil
	case "h":
		return KeyH, nil
	case "i":
		return KeyI, nil
	case "j":
		return KeyJ, nil
	case "k":
		return KeyK, nil
	case "l":
		return KeyL, nil
	case "m":
		return KeyM, nil
	case "n":
		return KeyN, nil
	case "o":
		return KeyO, nil
	case "p":
		return KeyP, nil
	case "q":
		return KeyQ, nil
	case "r":
		return KeyR, nil
	case "s":
		return KeyS, nil
	case "t":
		return KeyT, nil
	case "u":
		return KeyU, nil
	case "v":
		return KeyV, nil
	case "w":
		return KeyW, nil
	case "x":
		return KeyX, nil
	case "y":
		return KeyY, nil
	case "z":
		return KeyZ, nil
	case "0":
		return Key0, nil
	case "1":
		return Key1, nil
	case "2":
		return Key2, nil
	case "3":
		return Key3, nil
	case "4":
		return Key4, nil
	case "5":
		return Key5, nil
	case "6":
		return Key6, nil
	case "7":
		return Key7, nil
	case "8":
		return Key8, nil
	case "9":
		return Key9, nil
	case "space":
		return KeySpace, nil
	case "return", "enter":
		return KeyReturn, nil
	case "escape", "esc":
		return KeyEscape, nil
	case "tab":
		return KeyTab, nil
	case "delete", "del":
		return KeyDelete, nil
	case "insert":
		return KeyInsert, nil
	case "left":
		return KeyLeft, nil
	case "right":
		return KeyRight, nil
	case "up":
		return KeyUp, nil
	case "down":
		return KeyDown, nil
	case "f1":
		return KeyF1, nil
	case "f2":
		return KeyF2, nil
	case "f3":
		return KeyF3, nil
	case "f4":
		return KeyF4, nil
	case "f5":
		return KeyF5, nil
	case "f6":
		return KeyF6, nil
	case "f7":
		return KeyF7, nil
	case "f8":
		return KeyF8, nil
	case "f9":
		return KeyF9, nil
	case "f10":
		return KeyF10, nil
	case "f11":
		return KeyF11, nil
	case "f12":
		return KeyF12, nil
	case "f13":
		return KeyF13, nil
	case "f14":
		return KeyF14, nil
	case "f15":
		return KeyF15, nil
	case "f16":
		return KeyF16, nil
	case "f17":
		return KeyF17, nil
	case "f18":
		return KeyF18, nil
	case "f19":
		return KeyF19, nil
	case "f20":
		return KeyF20, nil
	case "f21":
		return KeyF21, nil
	case "f22":
		return KeyF22, nil
	case "f23":
		return KeyF23, nil
	case "f24":
		return KeyF24, nil
	case "capslock", "caps_lock", "caps lock":
		return KeyCapsLock, nil
	case "backquote", "tilde", "~", "`":
		return KeyBackquote, nil
	case "-":
		return KeyMinus, nil
	case "=":
		return KeyEqual, nil
	case "[":
		return KeyLeftBracket, nil
	case "]":
		return KeyRightBracket, nil
	case "\\":
		return KeyBackslash, nil
	case ";":
		return KeySemicolon, nil
	case "'":
		return KeyApostrophe, nil
	case ",":
		return KeyComma, nil
	case ".":
		return KeyPeriod, nil
	case "/":
		return KeySlash, nil
	case "left_ctrl", "left control", "left_control":
		return KeyLeftCtrl, nil
	case "right_ctrl", "right control", "right_control":
		return KeyRightCtrl, nil
	case "left_shift":
		return KeyLeftShift, nil
	case "right_shift":
		return KeyRightShift, nil
	case "left_alt", "left_option":
		return KeyLeftAlt, nil
	case "right_alt", "right_option":
		return KeyRightAlt, nil
	case "left_cmd", "left_win", "left_super":
		return KeyLeftSuper, nil
	case "right_cmd", "right_win", "right_super":
		return KeyRightSuper, nil
	default:
		return KeyUnknown, fmt.Errorf("invalid key: %s", token)
	}
}

func (k Key) Character() string {
	if k >= KeyNumpad0 && k <= KeyNumpad9 {
		return fmt.Sprintf("numpad%d", k-KeyNumpad0)
	}
	switch k {
	case KeyA:
		return "a"
	case KeyB:
		return "b"
	case KeyC:
		return "c"
	case KeyD:
		return "d"
	case KeyE:
		return "e"
	case KeyF:
		return "f"
	case KeyG:
		return "g"
	case KeyH:
		return "h"
	case KeyI:
		return "i"
	case KeyJ:
		return "j"
	case KeyK:
		return "k"
	case KeyL:
		return "l"
	case KeyM:
		return "m"
	case KeyN:
		return "n"
	case KeyO:
		return "o"
	case KeyP:
		return "p"
	case KeyQ:
		return "q"
	case KeyR:
		return "r"
	case KeyS:
		return "s"
	case KeyT:
		return "t"
	case KeyU:
		return "u"
	case KeyV:
		return "v"
	case KeyW:
		return "w"
	case KeyX:
		return "x"
	case KeyY:
		return "y"
	case KeyZ:
		return "z"
	case Key0:
		return "0"
	case Key1:
		return "1"
	case Key2:
		return "2"
	case Key3:
		return "3"
	case Key4:
		return "4"
	case Key5:
		return "5"
	case Key6:
		return "6"
	case Key7:
		return "7"
	case Key8:
		return "8"
	case Key9:
		return "9"
	case KeyF1:
		return "f1"
	case KeyF2:
		return "f2"
	case KeyF3:
		return "f3"
	case KeyF4:
		return "f4"
	case KeyF5:
		return "f5"
	case KeyF6:
		return "f6"
	case KeyF7:
		return "f7"
	case KeyF8:
		return "f8"
	case KeyF9:
		return "f9"
	case KeyF10:
		return "f10"
	case KeyF11:
		return "f11"
	case KeyF12:
		return "f12"
	case KeyF13:
		return "f13"
	case KeyF14:
		return "f14"
	case KeyF15:
		return "f15"
	case KeyF16:
		return "f16"
	case KeyF17:
		return "f17"
	case KeyF18:
		return "f18"
	case KeyF19:
		return "f19"
	case KeyF20:
		return "f20"
	case KeyF21:
		return "f21"
	case KeyF22:
		return "f22"
	case KeyF23:
		return "f23"
	case KeyF24:
		return "f24"
	case KeyBackquote:
		return "~"
	case KeyMinus:
		return "-"
	case KeyEqual:
		return "="
	case KeyLeftBracket:
		return "["
	case KeyRightBracket:
		return "]"
	case KeyBackslash:
		return "\\"
	case KeySemicolon:
		return ";"
	case KeyApostrophe:
		return "'"
	case KeyComma:
		return ","
	case KeyPeriod:
		return "."
	case KeySlash:
		return "/"
	case KeyLeftCtrl:
		return "left_ctrl"
	case KeyRightCtrl:
		return "right_ctrl"
	case KeyLeftShift:
		return "left_shift"
	case KeyRightShift:
		return "right_shift"
	case KeyLeftAlt:
		return "left_alt"
	case KeyRightAlt:
		return "right_alt"
	case KeyLeftSuper:
		return "left_cmd"
	case KeyRightSuper:
		return "right_cmd"
	default:
		return ""
	}
}

type EventType int

const (
	EventTypeKeyDown EventType = iota
	EventTypeKeyUp
)

type RawKeyEvent struct {
	Type      EventType
	Key       Key
	Character string
	// Text is the character produced by this event when the backend can resolve it.
	Text                         string
	Modifiers                    Modifier
	NativeKeyCode                uint32
	NativeScanCode               uint32
	NativeEventType              int
	NativeFlags                  uint64
	NativeExtraInfo              uint64
	NativeCapsLockStateAvailable bool
	NativeCapsLockPressed        bool
	// UndoCapsLockToggle requests a tap after this Caps Lock release is forwarded.
	// Call it synchronously from the raw handler when a Caps Lock combo matched.
	UndoCapsLockToggle func()
}

type RawKeyHandler func(event RawKeyEvent) bool

// IsModifier reports whether the key represents a generic or side-specific modifier.
func (k Key) IsModifier() bool {
	switch k {
	case KeyCtrl, KeyShift, KeyAlt, KeySuper,
		KeyLeftCtrl, KeyRightCtrl,
		KeyLeftShift, KeyRightShift,
		KeyLeftAlt, KeyRightAlt,
		KeyLeftSuper, KeyRightSuper:
		return true
	default:
		return false
	}
}

type RawKeySubscription interface {
	Close() error
}

// UinputAccessStatus describes why /dev/uinput is not writable, so doctor
// diagnostics can tell the user the exact remediation step instead of a
// generic "join the uinput group" message.
type UinputAccessStatus string

const (
	UinputAccessOK              UinputAccessStatus = "ok"
	UinputAccessNotInGroup      UinputAccessStatus = "notInGroup"
	UinputAccessInGroupNoDevice UinputAccessStatus = "inGroupNoDevicePermission"
)

type HotkeyRegistration interface {
	Unregister() error
}

type GlobalHotkeySpec struct {
	Modifiers   Modifier
	Key         Key
	Description string // Optional label for the desktop's global shortcuts settings.
	Callback    func()
}

var registerGlobalHotkeysPlatform func(specs []GlobalHotkeySpec) (registration HotkeyRegistration, handled bool, err error)
var isWaylandGlobalShortcutsPortalAvailablePlatform func() bool
var isHyprlandGlobalHotkeyAvailablePlatform func(modifiers Modifier, key Key) (bool, error)

var isCosmicGlobalHotkeyAvailablePlatform func(modifiers Modifier, key Key) (bool, error)

// IsCosmicGlobalHotkeyAvailable checks the COSMIC desktop's effective shortcut configuration.
func IsCosmicGlobalHotkeyAvailable(modifiers Modifier, key Key) (bool, error) {
	if isCosmicGlobalHotkeyAvailablePlatform == nil {
		return false, ErrGlobalHotkeysUnavailable
	}
	return isCosmicGlobalHotkeyAvailablePlatform(modifiers, key)
}

type globalHotkeyGroupRegistration struct {
	registrations []HotkeyRegistration
}

// IsWaylandGlobalShortcutsPortalAvailable reports whether the Wayland
// GlobalShortcuts portal is available as the active global-hotkey backend.
func IsWaylandGlobalShortcutsPortalAvailable() bool {
	if isWaylandGlobalShortcutsPortalAvailablePlatform == nil {
		return false
	}
	return isWaylandGlobalShortcutsPortalAvailablePlatform()
}

// IsHyprlandGlobalHotkeyAvailable reports whether the active Hyprland config
// already owns the requested key combination.
func IsHyprlandGlobalHotkeyAvailable(modifiers Modifier, key Key) (bool, error) {
	if isHyprlandGlobalHotkeyAvailablePlatform == nil {
		return true, nil
	}
	return isHyprlandGlobalHotkeyAvailablePlatform(modifiers, key)
}

func RegisterGlobalHotkeys(specs []GlobalHotkeySpec) (HotkeyRegistration, error) {
	if registerGlobalHotkeysPlatform != nil {
		if registration, handled, err := registerGlobalHotkeysPlatform(specs); handled {
			return registration, err
		}
	}

	group := &globalHotkeyGroupRegistration{}
	for _, spec := range specs {
		registration, err := RegisterGlobalHotkey(spec.Modifiers, spec.Key, spec.Callback)
		if err != nil {
			_ = group.Unregister()
			return nil, err
		}
		group.registrations = append(group.registrations, registration)
	}
	return group, nil
}

func (g *globalHotkeyGroupRegistration) Unregister() error {
	if g == nil {
		return nil
	}

	var firstErr error
	for _, registration := range g.registrations {
		if registration == nil {
			continue
		}
		if err := registration.Unregister(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	g.registrations = nil
	return firstErr
}
