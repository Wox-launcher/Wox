//go:build darwin || linux

package launcher

import (
	"os"
	"syscall"
	"testing"
	"time"

	ui "wox/ui/runtime"
)

// TestRainPacedCPU measures only the two full-window layers in a standalone
// process. Opt in explicitly so routine tests never spend minutes sampling CPU.
func TestRainPacedCPU(t *testing.T) {
	var rates []int
	switch os.Getenv("WOX_RAIN_CPU") {
	case "1":
		rates = []int{0, 60}
	case "30":
		rates = []int{30}
	case "15":
		rates = []int{15}
	default:
		t.Skip("set WOX_RAIN_CPU=1 for paired idle/60 fps or 30 or 15 for a paced comparison")
	}
	cpu := func() time.Duration {
		var usage syscall.Rusage
		if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
			t.Fatal(err)
		}
		return time.Duration(usage.Utime.Nano() + usage.Stime.Nano())
	}
	for trial := 1; trial <= 3; trial++ {
		for _, fps := range rates {
			m := rainMotion(t, fps == 0)
			renderer, err := ui.NewSoftwareRenderer(800, 400)
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now()
			m.update(now, "", "", "", m.controls, false)
			render := func() {
				list := &ui.DisplayList{RasterScale: 1}
				list.Clear(ui.Color{R: 16, G: 33, B: 48, A: 255})
				// Preserve the actual background/foreground ordering.
				surface := m.surfaces.Get("App")
				r := ui.Rect{Width: 800, Height: 400}
				surface.Underlay(list, r, 20)
				surface.Overlay(list, r, 20)
				if err := renderer.Render(list); err != nil {
					t.Fatal(err)
				}
			}
			for range 10 {
				render()
			}
			before, start := cpu(), time.Now()
			frames := 0
			for time.Since(start) < 30*time.Second {
				if fps == 0 {
					time.Sleep(time.Until(start.Add(30 * time.Second)))
					break
				}
				render()
				frames++
				time.Sleep(time.Until(start.Add(time.Duration(frames) * time.Second / time.Duration(fps))))
			}
			t.Logf("trial=%d fps=%d frames=%d process=%.3f%%", trial, fps, frames, 100*float64(cpu()-before)/float64(time.Since(start)))
			m.stop()
		}
	}
}
