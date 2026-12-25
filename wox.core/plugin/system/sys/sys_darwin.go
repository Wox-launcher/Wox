//go:build darwin

package sys

/*
#cgo darwin LDFLAGS: -framework ApplicationServices -framework CoreFoundation -framework CoreGraphics
#include "sys_darwin.h"
*/
import "C"

import (
	"fmt"
	"os/exec"
	"time"
	"wox/util/shell"
)

const (
	macOSDesktopSpaceType           = 0
	macOSSymbolicHotKeyMoveLeft     = 79
	macOSSymbolicHotKeyMoveRight    = 81
	macOSSymbolicHotKeyDesktop1     = 118
	macOSSpacePollInterval          = 30 * time.Millisecond
	macOSSpacePollMaxIterations     = 50
	macOSSpaceSwitchSettleDelay     = 150 * time.Millisecond
	macOSSpaceSwitchPreDispatchWait = 30 * time.Millisecond
	macOSSpaceStepBetweenDelay      = 100 * time.Millisecond
	macOSSpaceStepMaxCount          = 16
	macOSMaxListedSpaces            = 64
)

type macOSSpaceInfo struct {
	ID   uint64
	Type int32
}

type macOSSpaceSwitchPlan struct {
	AlreadyDesktop bool
	HasDesktop     bool
	TargetSpaceID  uint64
	DesktopOrdinal int
	Delta          int
}

func runAppleScript(script string) (*exec.Cmd, error) {
	return shell.Run("osascript", "-e", script)
}

func isVolumeCommandAvailable() bool {
	return true
}

func runSetVolumeCommand(percent int) (*exec.Cmd, error) {
	return runAppleScript(fmt.Sprintf("set volume output volume %d", percent))
}

func runVolumeUpCommand() (*exec.Cmd, error) {
	return runAppleScript(`set currentVolume to output volume of (get volume settings)
set nextVolume to currentVolume + 6
if nextVolume > 100 then set nextVolume to 100
set volume output volume nextVolume`)
}

func runVolumeDownCommand() (*exec.Cmd, error) {
	return runAppleScript(`set currentVolume to output volume of (get volume settings)
set nextVolume to currentVolume - 6
if nextVolume < 0 then set nextVolume to 0
set volume output volume nextVolume`)
}

func runToggleMuteCommand() (*exec.Cmd, error) {
	return runAppleScript(`set currentMute to output muted of (get volume settings)
set volume output muted (not currentMute)`)
}

func isSleepCommandAvailable() bool {
	return true
}

func runSleepCommand() (*exec.Cmd, error) {
	return shell.Run("pmset", "sleepnow")
}

// isHibernateCommandAvailable always reports false: macOS has no user-facing
// hibernate distinct from sleep, because the hibernate image is written
// automatically when a sleeping Mac enters standby. There is no safe
// hibernate command to expose.
func isHibernateCommandAvailable() bool {
	return false
}

func runHibernateCommand() (*exec.Cmd, error) {
	return nil, fmt.Errorf("hibernate is not supported on macOS")
}

func isSleepDisplaysCommandAvailable() bool {
	return true
}

func runSleepDisplaysCommand() (*exec.Cmd, error) {
	return shell.Run("pmset", "displaysleepnow")
}

func isLogoutCommandAvailable() bool {
	return true
}

func runLogoutCommand() (*exec.Cmd, error) {
	return runAppleScript(`tell application "System Events" to log out`)
}

func isEjectAllDisksCommandAvailable() bool {
	return true
}

func runEjectAllDisksCommand() (*exec.Cmd, error) {
	return runAppleScript(`tell application "Finder" to eject (every disk whose ejectable is true)`)
}

func isShowDesktopCommandAvailable() bool {
	return C.wox_sys_has_core_dock_send_notification() != 0
}

// planMacOSShowDesktopSpaceSwitch picks the nearest normal desktop Space (type 0)
// relative to activeSpaceID so fullscreen Spaces can exit to a desktop before Show Desktop.
func planMacOSShowDesktopSpaceSwitch(spaces []macOSSpaceInfo, activeSpaceID uint64) macOSSpaceSwitchPlan {
	activeIdx := -1
	for i, s := range spaces {
		if s.ID == activeSpaceID {
			activeIdx = i
			if s.Type == macOSDesktopSpaceType {
				return macOSSpaceSwitchPlan{
					AlreadyDesktop: true,
					HasDesktop:     true,
					TargetSpaceID:  activeSpaceID,
				}
			}
			break
		}
	}
	if activeIdx < 0 {
		return macOSSpaceSwitchPlan{}
	}

	var best macOSSpaceSwitchPlan
	bestDist := len(spaces) + 1
	ordinal := 0
	for i, s := range spaces {
		if s.Type != macOSDesktopSpaceType {
			continue
		}
		ordinal++
		dist := i - activeIdx
		if dist < 0 {
			dist = -dist
		}
		if dist < bestDist {
			bestDist = dist
			best = macOSSpaceSwitchPlan{
				HasDesktop:     true,
				TargetSpaceID:  s.ID,
				DesktopOrdinal: ordinal,
				Delta:          i - activeIdx,
			}
		}
	}
	return best
}

func listActiveDisplaySpaces() ([]macOSSpaceInfo, uint64, bool) {
	var raw [macOSMaxListedSpaces]C.wox_sys_space_info
	var activeID C.uint64_t
	count := int(C.wox_sys_list_active_display_spaces(&raw[0], macOSMaxListedSpaces, &activeID))
	if count < 0 {
		return nil, 0, false
	}
	spaces := make([]macOSSpaceInfo, count)
	for i := 0; i < count; i++ {
		spaces[i] = macOSSpaceInfo{
			ID:   uint64(raw[i].id),
			Type: int32(raw[i]._type),
		}
	}
	return spaces, uint64(activeID), true
}

func isCurrentSpaceDesktop() bool {
	spaces, activeID, ok := listActiveDisplaySpaces()
	if !ok {
		return false
	}
	return planMacOSShowDesktopSpaceSwitch(spaces, activeID).AlreadyDesktop
}

// switchFromFullscreenToDesktopSpace uses macOS's native Space-switching symbolic hotkeys
// rather than CGSManagedDisplaySetCurrentSpace, which leaves fullscreen sub-spaces leaked on top.
func switchFromFullscreenToDesktopSpace(plan macOSSpaceSwitchPlan) error {
	time.Sleep(macOSSpaceSwitchPreDispatchWait)

	// Fast path: jump directly via Mission Control's "Switch to Desktop N" shortcut if enabled.
	if plan.DesktopOrdinal >= 1 && plan.DesktopOrdinal <= 10 {
		hotkeyID := C.int32_t(macOSSymbolicHotKeyDesktop1 + plan.DesktopOrdinal - 1)
		if C.wox_sys_post_symbolic_hotkey(hotkeyID) == 0 {
			for i := 0; i < macOSSpacePollMaxIterations; i++ {
				time.Sleep(macOSSpacePollInterval)
				if isCurrentSpaceDesktop() {
					return nil
				}
			}
		}
	}

	hotkeyID := C.int32_t(macOSSymbolicHotKeyMoveRight)
	steps := plan.Delta
	if steps < 0 {
		hotkeyID = C.int32_t(macOSSymbolicHotKeyMoveLeft)
		steps = -steps
	}
	if steps > macOSSpaceStepMaxCount {
		steps = macOSSpaceStepMaxCount
	}

	for step := 0; step < steps; step++ {
		if isCurrentSpaceDesktop() {
			return nil
		}
		prevSpace := uint64(C.wox_sys_get_active_space())
		rc := C.wox_sys_post_symbolic_hotkey(hotkeyID)
		if rc == 1 {
			return fmt.Errorf("macOS Mission Control space-switching shortcut is disabled")
		}
		if rc != 0 {
			return fmt.Errorf("failed to post macOS space-switching shortcut (status %d)", int(rc))
		}

		changed := false
		for i := 0; i < macOSSpacePollMaxIterations; i++ {
			time.Sleep(macOSSpacePollInterval)
			if cur := uint64(C.wox_sys_get_active_space()); cur != 0 && cur != prevSpace {
				changed = true
				break
			}
		}
		if !changed {
			return fmt.Errorf("timed out switching away from fullscreen space")
		}
		if isCurrentSpaceDesktop() {
			return nil
		}
		time.Sleep(macOSSpaceStepBetweenDelay)
	}

	if !isCurrentSpaceDesktop() {
		return fmt.Errorf("failed to reach a normal desktop space")
	}
	return nil
}

// Call CoreDockSendNotification directly in-process instead of executing Mission Control's binary
// (AMFI terminates direct exec with Launch Constraint Violation) or simulating System Events key
// code 103 (lacks the Fn modifier flag, depends on the F11 binding, and needs Accessibility).
// When invoked from a fullscreen Space, switch to the nearest desktop Space first because macOS
// ignores com.apple.showdesktop.awake on fullscreen Spaces.
func runShowDesktopCommand() (*exec.Cmd, error) {
	if spaces, activeSpaceID, ok := listActiveDisplaySpaces(); ok {
		plan := planMacOSShowDesktopSpaceSwitch(spaces, activeSpaceID)
		if !plan.AlreadyDesktop && plan.HasDesktop {
			if err := switchFromFullscreenToDesktopSpace(plan); err != nil {
				return nil, err
			}
			time.Sleep(macOSSpaceSwitchSettleDelay)
			// Avoid toggling Show Desktop off if that desktop Space is already revealed.
			if C.wox_sys_is_show_desktop_overlay_active() != 0 {
				return nil, nil
			}
		}
	}
	if rc := C.wox_sys_show_desktop(); rc != 0 {
		return nil, fmt.Errorf("CoreDockSendNotification(com.apple.showdesktop.awake) failed with status %d", int(rc))
	}
	return nil, nil
}

func isShowTaskViewCommandAvailable() bool {
	return false
}

func runShowTaskViewCommand() (*exec.Cmd, error) {
	return nil, fmt.Errorf("task view is not supported on macOS")
}

func isShowScreenSaverCommandAvailable() bool {
	return true
}

func runShowScreenSaverCommand() (*exec.Cmd, error) {
	return shell.Run("open", "/System/Library/CoreServices/ScreenSaverEngine.app")
}

func isQuitAllApplicationsCommandAvailable() bool {
	return true
}

func runQuitAllApplicationsCommand() (*exec.Cmd, error) {
	return runAppleScript(`tell application "System Events"
	set visibleApps to name of every application process whose visible is true and name is not "Finder" and name is not "Wox"
end tell
repeat with appName in visibleApps
	try
		tell application appName to quit
	end try
end repeat`)
}

func runHideAllAppsExceptFrontmostCommand() (*exec.Cmd, error) {
	return runAppleScript(`tell application "System Events"
	set frontApp to name of first application process whose frontmost is true
	set visible of every application process whose visible is true and name is not frontApp to false
end tell`)
}

func runUnhideAllHiddenAppsCommand() (*exec.Cmd, error) {
	return runAppleScript(`tell application "System Events" to set visible of every application process to true`)
}

func isToggleSystemAppearanceCommandAvailable() bool {
	return true
}

func runToggleSystemAppearanceCommand() (*exec.Cmd, error) {
	return runAppleScript(`tell application "System Events" to tell appearance preferences to set dark mode to not dark mode`)
}

func isToggleHiddenFilesCommandAvailable() bool {
	return true
}

func runToggleHiddenFilesCommand() (*exec.Cmd, error) {
	return shell.Run("sh", "-c", `current=$(defaults read com.apple.finder AppleShowAllFiles 2>/dev/null || echo false); if [ "$current" = "1" ] || [ "$current" = "TRUE" ] || [ "$current" = "true" ]; then defaults write com.apple.finder AppleShowAllFiles -bool false; else defaults write com.apple.finder AppleShowAllFiles -bool true; fi; killall Finder`)
}

func runLockCommand() (*exec.Cmd, error) {
	return runAppleScript(`tell application "System Events" to keystroke "q" using {control down, command down}`)
}

func runEmptyTrashCommand() (*exec.Cmd, error) {
	return runAppleScript(`tell application "Finder" to empty trash`)
}

func isOpenSystemSettingsCommandAvailable() bool {
	return true
}

func runOpenSystemSettingsCommand() (*exec.Cmd, error) {
	return shell.Run("open", "x-apple.systempreferences:")
}

func runPlatformShutdownCommand() (*exec.Cmd, error) {
	return runAppleScript(`tell application "System Events" to shut down`)
}

func runPlatformRestartCommand() (*exec.Cmd, error) {
	return runAppleScript(`tell application "System Events" to restart`)
}
