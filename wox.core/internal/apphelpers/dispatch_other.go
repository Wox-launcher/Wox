//go:build !darwin && !windows

package apphelpers

import "wox/internal/selfexec"

func registerPlatform(map[selfexec.Task]func() int) {}
