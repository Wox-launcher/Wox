//go:build darwin

package sys

import (
	"testing"
)

func TestShowDesktopCommandAvailableOnDarwin(t *testing.T) {
	if !isShowDesktopCommandAvailable() {
		t.Fatal("expected CoreDockSendNotification to be available on darwin")
	}
}

func TestShowDesktopCommandRegistered(t *testing.T) {
	p := &SysPlugin{}
	for _, cmd := range p.buildCommands() {
		if cmd.ID == "show-desktop" {
			if cmd.Action == nil {
				t.Fatal("show-desktop command action must not be nil")
			}
			if cmd.IsAvailable == nil || !cmd.IsAvailable() {
				t.Fatal("show-desktop command must be available on darwin")
			}
			return
		}
	}
	t.Fatal("show-desktop command is missing")
}

func TestListActiveDisplaySpacesOnDarwin(t *testing.T) {
	spaces, activeID, ok := listActiveDisplaySpaces()
	if !ok {
		t.Fatal("expected listActiveDisplaySpaces to succeed on darwin")
	}
	if activeID == 0 {
		t.Fatal("expected non-zero activeSpaceID")
	}
	hasDesktop := false
	for _, s := range spaces {
		if s.Type == macOSDesktopSpaceType {
			hasDesktop = true
			break
		}
	}
	if !hasDesktop {
		t.Fatalf("expected at least one desktop space (type %d), got %#v", macOSDesktopSpaceType, spaces)
	}
}

func TestPlanMacOSShowDesktopSpaceSwitch(t *testing.T) {
	tests := []struct {
		name     string
		spaces   []macOSSpaceInfo
		activeID uint64
		want     macOSSpaceSwitchPlan
	}{
		{
			name: "already desktop",
			spaces: []macOSSpaceInfo{
				{ID: 10, Type: 4},
				{ID: 1, Type: 0},
			},
			activeID: 1,
			want: macOSSpaceSwitchPlan{
				AlreadyDesktop: true,
				HasDesktop:     true,
				TargetSpaceID:  1,
			},
		},
		{
			name: "fullscreen left of desktop",
			spaces: []macOSSpaceInfo{
				{ID: 10, Type: 4},
				{ID: 1, Type: 0},
				{ID: 20, Type: 4},
			},
			activeID: 10,
			want: macOSSpaceSwitchPlan{
				HasDesktop:     true,
				TargetSpaceID:  1,
				DesktopOrdinal: 1,
				Delta:          1,
			},
		},
		{
			name: "fullscreen right of desktop",
			spaces: []macOSSpaceInfo{
				{ID: 1, Type: 0},
				{ID: 10, Type: 4},
				{ID: 20, Type: 4},
			},
			activeID: 20,
			want: macOSSpaceSwitchPlan{
				HasDesktop:     true,
				TargetSpaceID:  1,
				DesktopOrdinal: 1,
				Delta:          -2,
			},
		},
		{
			name: "multiple desktops choose nearest",
			spaces: []macOSSpaceInfo{
				{ID: 1, Type: 0},
				{ID: 10, Type: 4},
				{ID: 20, Type: 4},
				{ID: 2, Type: 0},
			},
			activeID: 20,
			want: macOSSpaceSwitchPlan{
				HasDesktop:     true,
				TargetSpaceID:  2,
				DesktopOrdinal: 2,
				Delta:          1,
			},
		},
		{
			name: "no desktop space",
			spaces: []macOSSpaceInfo{
				{ID: 10, Type: 4},
				{ID: 20, Type: 4},
			},
			activeID: 10,
			want:     macOSSpaceSwitchPlan{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := planMacOSShowDesktopSpaceSwitch(tc.spaces, tc.activeID)
			if got != tc.want {
				t.Fatalf("planMacOSShowDesktopSpaceSwitch() = %+v, want %+v", got, tc.want)
			}
		})
	}
}
