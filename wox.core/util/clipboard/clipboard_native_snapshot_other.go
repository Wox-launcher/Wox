//go:build !windows && !darwin

package clipboard

import (
	"errors"
	"image"
)

func decodeNativeSnapshotWithPNG([]byte) (image.Image, []byte, error) {
	return nil, nil, errors.New("native image snapshots are unsupported")
}
