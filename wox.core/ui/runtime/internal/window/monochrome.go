package window

// SetMonochrome covers native descendants (such as embedded file previews)
// on platforms offering an interactive whole-window compositor filter.
func (w *Window) SetMonochrome(enabled bool) {
	if w == nil || w.native == nil {
		return
	}
	if host, ok := any(w.native).(interface{ setMonochrome(bool) }); ok {
		host.setMonochrome(enabled)
	}
}
