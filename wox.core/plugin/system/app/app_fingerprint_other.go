//go:build !linux && !darwin && !windows

package app

import "os"

func populatePlatformFileFingerprint(_ *appFileFingerprint, _ string, _ os.FileInfo) {}
