//go:build !linux && !darwin

package app

import "os"

func populatePlatformFileFingerprint(_ *appFileFingerprint, _ os.FileInfo) {}
