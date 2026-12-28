//go:build !cgo || (!darwin && !linux && !windows)

package grain

func render(Tile) []byte { return nil }
