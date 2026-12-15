//go:build !linux

package app

func resetPlatformIconLookupCache() {}

func hasPendingPlatformIcon(string) bool { return false }
