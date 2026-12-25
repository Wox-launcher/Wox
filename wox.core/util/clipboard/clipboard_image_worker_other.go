//go:build !linux

package clipboard

func tryPublishPNGOnWorker([]byte) (bool, error) {
	return false, nil
}

// ImageWriteRequiresFocus reports whether the clipboard owner must retain launcher focus.
func ImageWriteRequiresFocus() bool { return false }
