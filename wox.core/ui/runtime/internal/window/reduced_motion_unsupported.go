//go:build !darwin && !windows && !linux

package window

// PrefersReducedMotion defaults to false on unsupported platforms.
func PrefersReducedMotion() bool {
	return false
}
