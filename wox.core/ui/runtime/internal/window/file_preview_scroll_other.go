//go:build !darwin

package window

// ScrollNativeFilePreview is only available for Quick Look surfaces.
func (w *Window) ScrollNativeFilePreview(generation uint64, forward bool) bool {
	return false
}
