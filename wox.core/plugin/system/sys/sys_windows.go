//go:build windows

package sys

/*
#cgo LDFLAGS: -lole32
#include "sys_windows.h"
*/
import "C"

import (
	"fmt"
	"os/exec"
	"sync"
	"unsafe"
	"wox/util/shell"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	user32Sys               = windows.NewLazySystemDLL("user32.dll")
	shell32Sys              = windows.NewLazySystemDLL("shell32.dll")
	procSendMessageW        = user32Sys.NewProc("SendMessageW")
	procSendMessageTimeoutW = user32Sys.NewProc("SendMessageTimeoutW")
	procSHChangeNotify      = shell32Sys.NewProc("SHChangeNotify")
	powrprofSys             = windows.NewLazySystemDLL("powrprof.dll")
	procGetPwrCapabilities  = powrprofSys.NewProc("GetPwrCapabilities")
	procSetSuspendState     = powrprofSys.NewProc("SetSuspendState")
)

func runPowerShellScript(script string) (*exec.Cmd, error) {
	return shell.Run("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", script)
}

func isVolumeCommandAvailable() bool {
	return true
}

func runSetVolumeCommand(percent int) (*exec.Cmd, error) {
	return runWindowsAudioAction("set master volume", C.wox_sys_set_master_volume(C.float(float32(percent)/100)))
}

func runVolumeUpCommand() (*exec.Cmd, error) {
	return runWindowsAudioAction("volume step up", C.wox_sys_volume_step_up())
}

func runVolumeDownCommand() (*exec.Cmd, error) {
	return runWindowsAudioAction("volume step down", C.wox_sys_volume_step_down())
}

func runToggleMuteCommand() (*exec.Cmd, error) {
	return runWindowsAudioAction("toggle mute", C.wox_sys_toggle_mute())
}

func runWindowsAudioAction(action string, hr C.HRESULT) (*exec.Cmd, error) {
	if hresultFailed(hr) {
		return nil, formatHRESULTError(action, hr)
	}
	return nil, nil
}

func hresultFailed(hr C.HRESULT) bool {
	return int32(hr) < 0
}

func formatHRESULTError(action string, hr C.HRESULT) error {
	return fmt.Errorf("%s failed: HRESULT 0x%08x", action, uint32(hr))
}

func isSleepCommandAvailable() bool {
	return true
}

// runSetSuspendState calls powrprof.SetSuspendState directly with real
// BOOLEAN arguments (hibernate, forceCritical, disableWakeEvents). It must
// not go through rundll32: rundll32 invokes entry points as
// (HWND, HINSTANCE, LPSTR, int), so a "0,1,0" tail would be passed as a
// string pointer while the booleans came from handle low bytes — which made
// the previous Sleep invocation hibernate with wake events disabled.
func runSetSuspendState(hibernate bool) (*exec.Cmd, error) {
	if err := procSetSuspendState.Find(); err != nil {
		return nil, err
	}
	var hibernateArg uintptr
	if hibernate {
		hibernateArg = 1
	}
	ret, _, err := procSetSuspendState.Call(hibernateArg, 1, 0)
	if ret == 0 {
		if err != nil {
			return nil, fmt.Errorf("SetSuspendState failed: %w", err)
		}
		return nil, fmt.Errorf("SetSuspendState failed")
	}
	return nil, nil
}

func runSleepCommand() (*exec.Cmd, error) {
	return runSetSuspendState(false)
}

// systemPowerCapabilities mirrors SYSTEM_POWER_CAPABILITIES (winnt.h /
// ntpoapi.h) through HiberFileType at offset 22, followed by spare space for
// the remaining fields this check does not read. GetPwrCapabilities takes no
// size parameter and writes the full native structure, so the buffer must
// stay oversized. HiberFilePresent (offset 8) and HiberFileType (offset 22)
// are asserted by TestSystemPowerCapabilitiesOffsets.
type systemPowerCapabilities struct {
	PowerButtonPresent        byte
	SleepButtonPresent        byte
	LidPresent                byte
	SystemS1                  byte
	SystemS2                  byte
	SystemS3                  byte
	SystemS4                  byte
	SystemS5                  byte
	HiberFilePresent          byte
	FullWake                  byte
	VideoDimPresent           byte
	ApmPresent                byte
	UpsPresent                byte
	ThermalControl            byte
	ProcessorThrottle         byte
	ProcessorMinThrottle      byte
	ProcessorMaxThrottle      byte
	FastSystemS4              byte
	Hiberboot                 byte
	WakeAlarmPresent          byte
	AoAc                      byte
	DiskSpinDown              byte
	HiberFileType             byte
	AoAcConnectivitySupported byte

	reserved [128]byte
}

// hiberFileTypeReduced is the HiberFileType value of a reduced hiberfile
// (powercfg /h /type reduced), which exists only for Fast Startup: the file
// is present, but the machine cannot hibernate into it.
const hiberFileTypeReduced = 1

var (
	hibernateAvailableOnce sync.Once
	hibernateAvailable     bool
)

// isHibernateCommandAvailable reports whether Windows has hibernation enabled.
// GetPwrCapabilities sets HiberFilePresent only when the hiberfile exists, so
// machines with hibernation turned off stay hidden instead of offering a
// command SetSuspendState could not fulfill. A reduced hiberfile (Fast
// Startup only) also sets HiberFilePresent but rejects hibernation, so type
// hiberFileTypeReduced is excluded explicitly; kernels predating the field
// leave it 0 and stay accepted. Cached for the Wox run, matching the
// commandExists cache. LazyProc.Find guards the Call (which panics when the
// export cannot be resolved), and the call's last-error is ignored: a
// successful capability query can still leave it set.
func isHibernateCommandAvailable() bool {
	hibernateAvailableOnce.Do(func() {
		if err := procGetPwrCapabilities.Find(); err != nil {
			return
		}
		var capabilities systemPowerCapabilities
		ret, _, _ := procGetPwrCapabilities.Call(uintptr(unsafe.Pointer(&capabilities)))
		hibernateAvailable = ret != 0 && capabilities.HiberFilePresent != 0 && capabilities.HiberFileType != hiberFileTypeReduced
	})
	return hibernateAvailable
}

func runHibernateCommand() (*exec.Cmd, error) {
	return runSetSuspendState(true)
}

func isSleepDisplaysCommandAvailable() bool {
	return true
}

func runSleepDisplaysCommand() (*exec.Cmd, error) {
	const (
		hwndBroadcast  = 0xffff
		wmSysCommand   = 0x0112
		scMonitorPower = 0xf170
		monitorOff     = 2
	)
	procSendMessageW.Call(hwndBroadcast, wmSysCommand, scMonitorPower, monitorOff)
	return nil, nil
}

func isLogoutCommandAvailable() bool {
	return true
}

func runLogoutCommand() (*exec.Cmd, error) {
	return shell.Run("shutdown.exe", "/l")
}

func isEjectAllDisksCommandAvailable() bool {
	return commandExists("powershell.exe")
}

func runEjectAllDisksCommand() (*exec.Cmd, error) {
	return runPowerShellScript(`$shell = New-Object -ComObject Shell.Application; Get-CimInstance Win32_LogicalDisk -Filter "DriveType=2" | ForEach-Object { $item = $shell.Namespace(17).ParseName($_.DeviceID); if ($item -ne $null) { $item.InvokeVerb("Eject") } }`)
}

func isShowDesktopCommandAvailable() bool {
	return commandExists("powershell.exe")
}

func runShowDesktopCommand() (*exec.Cmd, error) {
	return runPowerShellScript(`(New-Object -ComObject Shell.Application).ToggleDesktop()`)
}

func isShowTaskViewCommandAvailable() bool {
	return true
}

func runShowTaskViewCommand() (*exec.Cmd, error) {
	hr := C.wox_sys_show_task_view()
	if hresultFailed(hr) {
		return nil, formatHRESULTError("show task view", hr)
	}
	return nil, nil
}

func isShowScreenSaverCommandAvailable() bool {
	return commandExists("powershell.exe")
}

func runShowScreenSaverCommand() (*exec.Cmd, error) {
	return runPowerShellScript(`$path = (Get-ItemProperty "HKCU:\Control Panel\Desktop")."SCRNSAVE.EXE"; if ([string]::IsNullOrWhiteSpace($path)) { rundll32.exe user32.dll,LockWorkStation } else { Start-Process $path }`)
}

func isQuitAllApplicationsCommandAvailable() bool {
	return commandExists("powershell.exe")
}

func runQuitAllApplicationsCommand() (*exec.Cmd, error) {
	return runPowerShellScript(`$current = $PID; Get-Process | Where-Object { $_.MainWindowHandle -ne 0 -and $_.Id -ne $current -and $_.ProcessName -notin @("explorer","Wox","wox") } | ForEach-Object { try { $_.CloseMainWindow() | Out-Null } catch {} }`)
}

func runHideAllAppsExceptFrontmostCommand() (*exec.Cmd, error) {
	return nil, fmt.Errorf("hide all apps except frontmost is not supported on Windows")
}

func runUnhideAllHiddenAppsCommand() (*exec.Cmd, error) {
	return nil, fmt.Errorf("unhide all hidden apps is not supported on Windows")
}

func isToggleSystemAppearanceCommandAvailable() bool {
	return true
}

func runToggleSystemAppearanceCommand() (*exec.Cmd, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return nil, err
	}
	defer key.Close()

	current, _, err := key.GetIntegerValue("AppsUseLightTheme")
	if err != nil {
		current = 1
	}
	next := uint32(0)
	if current == 0 {
		next = 1
	}
	if err := key.SetDWordValue("AppsUseLightTheme", next); err != nil {
		return nil, err
	}
	if err := key.SetDWordValue("SystemUsesLightTheme", next); err != nil {
		return nil, err
	}
	broadcastWindowsSettingChange("ImmersiveColorSet")
	return nil, nil
}

func isToggleHiddenFilesCommandAvailable() bool {
	return true
}

func runToggleHiddenFilesCommand() (*exec.Cmd, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return nil, err
	}
	defer key.Close()

	current, _, err := key.GetIntegerValue("Hidden")
	if err != nil {
		current = 2
	}
	nextHidden := uint32(1)
	nextSuperHidden := uint32(1)
	if current == 1 {
		nextHidden = 2
		nextSuperHidden = 0
	}
	if err := key.SetDWordValue("Hidden", nextHidden); err != nil {
		return nil, err
	}
	if err := key.SetDWordValue("ShowSuperHidden", nextSuperHidden); err != nil {
		return nil, err
	}

	procSHChangeNotify.Call(0x08000000, 0, 0, 0)
	return runPowerShellScript(`(New-Object -ComObject Shell.Application).Windows() | ForEach-Object { try { $_.Refresh() } catch {} }`)
}

func runLockCommand() (*exec.Cmd, error) {
	return shell.Run("rundll32.exe", "user32.dll,LockWorkStation")
}

func runEmptyTrashCommand() (*exec.Cmd, error) {
	return shell.Run("powershell.exe", "-NoProfile", "-Command", "Clear-RecycleBin -Force")
}

func isOpenSystemSettingsCommandAvailable() bool {
	return true
}

func runOpenSystemSettingsCommand() (*exec.Cmd, error) {
	return shell.Run("explorer.exe", "ms-settings:")
}

func runPlatformShutdownCommand() (*exec.Cmd, error) {
	return shell.Run("shutdown.exe", "/s", "/t", "0")
}

func runPlatformRestartCommand() (*exec.Cmd, error) {
	return shell.Run("shutdown.exe", "/r", "/t", "0")
}

func broadcastWindowsSettingChange(area string) {
	areaPtr, err := windows.UTF16PtrFromString(area)
	if err != nil {
		return
	}
	const (
		hwndBroadcast    = 0xffff
		wmSettingChange  = 0x001a
		smtoAbortIfHung  = 0x0002
		settingTimeoutMs = 100
	)
	procSendMessageTimeoutW.Call(hwndBroadcast, wmSettingChange, 0, uintptr(unsafe.Pointer(areaPtr)), smtoAbortIfHung, settingTimeoutMs, 0)
}
