//go:build linux && !cgo

package clipboard

func publishNativeImage(uintptr, *clipboardImage, *preparedImageNative) error { return notImplement }
func ReadNativeText(uintptr) (string, bool, error) { return "", false, notImplement }
func publishNativeText(uintptr, string) error      { return notImplement }
func flushNativeImage() error                                                 { return nil }
