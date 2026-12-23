//go:build linux && !cgo

package clipboard

import "errors"

type dataControlSelection struct {
	mimeType  string
	data      []byte
	sensitive bool
}

func readDataControlSelection() (dataControlSelection, error) {
	return readDataControlSelectionSkipSensitive(false)
}

func readDataControlSelectionSkipSensitive(bool) (dataControlSelection, error) {
	return dataControlSelection{}, errors.New("ext-data-control-v1 requires cgo")
}

func isDataControlSelectionSensitive() (bool, error) {
	return false, errors.New("ext-data-control-v1 requires cgo")
}

func writeDataControlSelection(string, []byte) error {
	return errors.New("ext-data-control-v1 requires cgo")
}

// CaptureNextWaylandCopy requires the native data-control client.
func CaptureNextWaylandCopy(trigger func() error) (Data, error) {
	return nil, errors.New("ext-data-control-v1 requires cgo")
}
