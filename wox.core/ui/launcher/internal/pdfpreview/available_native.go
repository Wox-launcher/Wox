//go:build darwin || windows

package pdfpreview

// Available reports that the platform supplies its own PDF renderer.
func Available() bool { return true }
