//go:build !windows

package util

import "context"

func LogPlatformDiagnostics(context.Context) {}

func WindowsBuild() string { return "" }
