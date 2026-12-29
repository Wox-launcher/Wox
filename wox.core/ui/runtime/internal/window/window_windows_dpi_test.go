//go:build windows

package window

import (
	"testing"
	"unsafe"

	"github.com/lxn/win"
)

func TestWindowsSuggestedDPIBounds(t *testing.T) {
	tests := []struct {
		name   string
		bounds win.RECT
		valid  bool
	}{
		{name: "valid", bounds: win.RECT{Left: 100, Top: 200, Right: 900, Bottom: 700}, valid: true},
		{name: "zero width", bounds: win.RECT{Left: 100, Top: 200, Right: 100, Bottom: 700}},
		{name: "zero height", bounds: win.RECT{Left: 100, Top: 200, Right: 900, Bottom: 200}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, valid := windowsSuggestedDPIBounds(uintptr(unsafe.Pointer(&test.bounds)))
			if valid != test.valid {
				t.Fatalf("valid = %t, want %t", valid, test.valid)
			}
			if got != test.bounds {
				t.Fatalf("bounds = %+v, want %+v", got, test.bounds)
			}
		})
	}

	if _, valid := windowsSuggestedDPIBounds(0); valid {
		t.Fatal("nil suggested bounds should be invalid")
	}
}

func TestWindowsScaledRectForDisplayChange(t *testing.T) {
	tests := []struct {
		name     string
		current  win.RECT
		oldScale float32
		newScale float32
		want     win.RECT
		changed  bool
	}{
		{
			name:     "100% to 250% RDP to 5K",
			current:  win.RECT{Left: 100, Top: 80, Right: 340, Bottom: 200},
			oldScale: 1.0,
			newScale: 2.5,
			want:     win.RECT{Left: 100, Top: 80, Right: 700, Bottom: 380},
			changed:  true,
		},
		{
			name:     "250% to 100% 5K to RDP",
			current:  win.RECT{Left: 100, Top: 80, Right: 700, Bottom: 380},
			oldScale: 2.5,
			newScale: 1.0,
			want:     win.RECT{Left: 100, Top: 80, Right: 340, Bottom: 200},
			changed:  true,
		},
		{
			name:     "125% to 150% mixed DPI",
			current:  win.RECT{Left: 200, Top: 100, Right: 500, Bottom: 250},
			oldScale: 1.25,
			newScale: 1.5,
			want:     win.RECT{Left: 200, Top: 100, Right: 560, Bottom: 280},
			changed:  true,
		},
		{
			name:     "negative desktop origin preserved",
			current:  win.RECT{Left: -1920, Top: -400, Right: -1560, Bottom: -220},
			oldScale: 1.5,
			newScale: 2.0,
			want:     win.RECT{Left: -1920, Top: -400, Right: -1440, Bottom: -160},
			changed:  true,
		},
		{
			name:     "same scale no-op",
			current:  win.RECT{Left: 100, Top: 80, Right: 580, Bottom: 320},
			oldScale: 2.0,
			newScale: 2.0,
			want:     win.RECT{Left: 100, Top: 80, Right: 580, Bottom: 320},
			changed:  false,
		},
		{
			name:     "zero old scale",
			current:  win.RECT{Left: 0, Top: 0, Right: 240, Bottom: 120},
			oldScale: 0,
			newScale: 2.0,
			want:     win.RECT{Left: 0, Top: 0, Right: 240, Bottom: 120},
			changed:  false,
		},
		{
			name:     "empty rect",
			current:  win.RECT{Left: 10, Top: 10, Right: 10, Bottom: 100},
			oldScale: 1.0,
			newScale: 2.0,
			want:     win.RECT{Left: 10, Top: 10, Right: 10, Bottom: 100},
			changed:  false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, changed := windowsScaledRectForDisplayChange(tc.current, tc.oldScale, tc.newScale)
			if changed != tc.changed {
				t.Fatalf("changed = %t, want %t", changed, tc.changed)
			}
			if got != tc.want {
				t.Fatalf("rect = %+v, want %+v", got, tc.want)
			}
		})
	}
}
