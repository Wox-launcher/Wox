//go:build !linux

package clipboard

func tryPublishPNGOnWorker([]byte) (bool, error) {
	return false, nil
}
