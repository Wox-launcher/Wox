//go:build !darwin && !windows

package clipboard

import "errors"

func writeMarkedText(_ string, _, _ bool) error {
	return errors.New("clipboard privacy markers are unavailable on this platform")
}
