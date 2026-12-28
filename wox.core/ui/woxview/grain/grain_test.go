package grain

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

// Invalid requests must fail before allocating textures or opening a context.
func TestCompileLimits(t *testing.T) {
	tile := Tile{Width: 192, Height: 192, LogicalWidth: 96, LogicalHeight: 96, Layers: []Layer{{Width: .7, Length: 3, Count: 8192}}}
	if !tile.valid() {
		t.Fatal("valid tile rejected")
	}
	tile.Layers[0].Count = 65536
	tile.Layers[0].Length = 32
	if tile.valid() {
		t.Fatal("excess fragment work accepted")
	}
	if Run(strings.NewReader("{}"), io.Discard) != 2 || Run(bytes.NewReader(make([]byte, 20000)), io.Discard) != 2 {
		t.Fatal("invalid helper input")
	}
}
