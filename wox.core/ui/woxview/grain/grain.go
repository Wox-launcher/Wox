// Package grain compiles bounded, built-in vector marks in an isolated
// helper. No document-controlled shader source or file names cross the API.
package grain

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math"
	"wox/internal/selfexec"
)

const Task selfexec.Task = "drawing-grain"

type Layer struct {
	Seed                         uint32
	Count                        int
	RGBA                         [4]byte
	Width, Length, Angle, Spread float32
}

type Tile struct {
	Width, Height               int
	LogicalWidth, LogicalHeight int
	Layers                      []Layer
}

// The shader handles at most one wrap per axis. Bound instance count,
// readback, and fragment work independently of document validation.
func (t Tile) valid() bool {
	if min(t.Width, t.Height, t.LogicalWidth, t.LogicalHeight) < 8 || max(t.Width, t.Height) > 1024 || max(t.LogicalWidth, t.LogicalHeight) > 2048 || len(t.Layers) == 0 || len(t.Layers) > 32 {
		return false
	}
	sx, sy := float64(t.Width)/float64(t.LogicalWidth), float64(t.Height)/float64(t.LogicalHeight)
	instances, work := 0, 0.
	for _, l := range t.Layers {
		if !(l.Count > 0 && l.Count <= 65536 && l.Width > 0 && l.Width <= 16 && l.Length >= 0 && l.Length <= 32 && l.Angle >= -360 && l.Angle <= 360 && l.Spread >= 0 && l.Spread <= 180) {
			return false
		}
		side := math.Ceil(max(sx, sy)*float64(l.Length+l.Width) + 2)
		if side >= float64(min(t.Width, t.Height)) {
			return false
		}
		instances += l.Count
		work += float64(l.Count) * side * side
	}
	return instances <= 200000 && work <= 16<<20
}

// Compile returns nil for unsupported drivers and interrupted workers.
func (t Tile) Compile(ctx context.Context) []byte {
	if !t.valid() {
		return nil
	}
	cmd, err := selfexec.Command(ctx, Task)
	if err != nil {
		return nil
	}
	payload, err := json.Marshal(t)
	if err != nil {
		return nil
	}
	cmd.Stdin = bytes.NewReader(payload)
	result, err := cmd.Output()
	if err != nil || len(result) != 4*t.Width*t.Height {
		return nil
	}
	return result
}

// Run is only called in a short-lived helper. Avoid initializing a GPU
// context in the launcher for a texture it will sample for many frames.
func Run(in io.Reader, out io.Writer) int {
	var t Tile
	if json.NewDecoder(io.LimitReader(in, 16384)).Decode(&t) != nil || !t.valid() {
		return 2
	}
	pixels := render(t)
	if pixels == nil {
		return 1
	}
	n, err := out.Write(pixels)
	if n != len(pixels) || err != nil {
		return 1
	}
	return 0
}
