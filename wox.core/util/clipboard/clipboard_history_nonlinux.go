//go:build !linux

package clipboard

func readPlatformHistory() (Data, error) { return readClipboardData(true) }
