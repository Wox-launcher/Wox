package woxui

import (
	window "wox/ui/runtime/internal/window"
)

var ErrPlatformUnsupported = window.ErrPlatformUnsupported

// Run initializes the platform, calls start on the UI thread, and owns that thread's event loop.
func Run(start func() error) error { return window.Run(start) }

// Call executes fn synchronously on the native UI thread owned by Run.
func Call(fn func()) error { return window.Call(fn) }

// Post queues fn on the native UI thread, even when called from that thread.
// Native callbacks can use it to defer teardown until their current dispatch returns.
func Post(fn func()) error { return window.Post(fn) }

// CursorPosition returns the pointer location in the runtime's logical virtual-desktop coordinate space.
func CursorPosition() (Point, bool) { return window.CursorPosition() }

// SetSystemWakeHandler routes native resume messages to the application.
func SetSystemWakeHandler(handler func()) { window.SetSystemWakeHandler(handler) }

// TakePendingProtocolURLs removes native launch URLs so startup can forward them across processes.
func TakePendingProtocolURLs() []string { return window.TakePendingProtocolURLs() }

// SetProtocolURLHandler installs the application-level handler and drains URLs received before startup finished.
func SetProtocolURLHandler(handler func(string)) { window.SetProtocolURLHandler(handler) }

// PrefersReducedMotion reports whether the OS requests reduced UI animations.
func PrefersReducedMotion() bool { return window.PrefersReducedMotion() }

// ReadFocusedClipboardText reads text directly from a focused Wayland UI window when available.
func ReadFocusedClipboardText() (string, bool, error) { return window.ReadFocusedClipboardText() }

// WriteFocusedClipboardText writes text directly through a focused Wayland UI window when available.
func WriteFocusedClipboardText(text string) (bool, error) { return window.WriteFocusedClipboardText(text) }
