//go:build !darwin && !linux

package supervisor

func handleUnixTestChildMode(string) bool { return false }
