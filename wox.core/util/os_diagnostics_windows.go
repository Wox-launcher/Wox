//go:build windows

package util

import (
	"context"
	"errors"
	"fmt"
	"runtime"

	"wox/util/diagnostic"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// WindowsBuild returns the coarse Windows kernel build number for shareable diagnostics.
func WindowsBuild() string {
	return fmt.Sprint(windows.RtlGetVersion().BuildNumber)
}

func windowsFullBuild() string {
	build := windows.RtlGetVersion().BuildNumber
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE)
	if err == nil {
		defer key.Close()
		if revision, _, err := key.GetIntegerValue("UBR"); err == nil {
			return fmt.Sprintf("%d.%d", build, revision)
		}
	}
	return fmt.Sprint(build)
}

// LogPlatformDiagnostics records coarse OS and adapter counts at INFO while keeping
// detailed build revision and display driver fingerprints at DEBUG.
func LogPlatformDiagnostics(ctx context.Context) {
	logger := GetLogger()
	version := windows.RtlGetVersion()
	logger.Info(ctx, fmt.Sprintf("windows system: version=%d.%d arch=%s", version.MajorVersion, version.MinorVersion, runtime.GOARCH))
	logger.Debug(ctx, fmt.Sprintf("windows system: version=%d.%d.%d arch=%s processors=%d fullBuild=%s", version.MajorVersion, version.MinorVersion, version.BuildNumber, runtime.GOARCH, runtime.NumCPU(), windowsFullBuild()))
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE)
	if err != nil {
		logger.Debug(ctx, fmt.Sprintf("windows system: read release details failed: %s", diagnostic.ErrorKind(err)))
	} else {
		for _, name := range []string{"DisplayVersion", "EditionID", "BuildLabEx"} {
			value, _, readErr := key.GetStringValue(name)
			if readErr != nil {
				logger.Debug(ctx, fmt.Sprintf("windows system: read %s failed: %s", name, diagnostic.ErrorKind(readErr)))
			} else {
				logger.Debug(ctx, fmt.Sprintf("windows system: %s=%q", name, value))
			}
		}
		key.Close()
	}

	displayClass := windows.GUID{Data1: 0x4d36e968, Data2: 0xe325, Data3: 0x11ce, Data4: [8]byte{0xbf, 0xc1, 0x08, 0x00, 0x2b, 0xe1, 0x03, 0x18}}
	devices, err := windows.SetupDiGetClassDevsEx(&displayClass, "", 0, windows.DIGCF_PRESENT, 0, "")
	if err != nil {
		logger.Warn(ctx, fmt.Sprintf("windows display: enumerate devices failed: %s", diagnostic.ErrorKind(err)))
		return
	}
	defer devices.Close()
	for index := 0; ; index++ {
		device, enumErr := devices.EnumDeviceInfo(index)
		if errors.Is(enumErr, windows.ERROR_NO_MORE_ITEMS) {
			logger.Info(ctx, fmt.Sprintf("windows display: presentAdapterCount=%d", index))
			return
		}
		if enumErr != nil {
			logger.Warn(ctx, fmt.Sprintf("windows display: enumerate adapter=%d failed: %s", index, diagnostic.ErrorKind(enumErr)))
			return
		}
		for _, property := range []struct {
			name string
			id   windows.SPDRP
		}{{"description", windows.SPDRP_DEVICEDESC}, {"hardwareIds", windows.SPDRP_HARDWAREID}} {
			value, readErr := devices.DeviceRegistryProperty(device, property.id)
			if readErr != nil {
				logger.Debug(ctx, fmt.Sprintf("windows display: adapter=%d read %s failed: %s", index, property.name, diagnostic.ErrorKind(readErr)))
			} else {
				logger.Debug(ctx, fmt.Sprintf("windows display: adapter=%d %s=%q", index, property.name, value))
			}
		}
		handle, openErr := devices.OpenDevRegKey(device, windows.DICS_FLAG_GLOBAL, 0, windows.DIREG_DRV, windows.KEY_QUERY_VALUE)
		if openErr != nil {
			logger.Debug(ctx, fmt.Sprintf("windows display: adapter=%d open driver details failed: %s", index, diagnostic.ErrorKind(openErr)))
			continue
		}
		driverKey := registry.Key(handle)
		for _, name := range []string{"DriverDesc", "ProviderName", "DriverVersion", "DriverDate", "InfPath"} {
			value, _, readErr := driverKey.GetStringValue(name)
			if readErr != nil {
				logger.Debug(ctx, fmt.Sprintf("windows display: adapter=%d read %s failed: %s", index, name, diagnostic.ErrorKind(readErr)))
			} else {
				logger.Debug(ctx, fmt.Sprintf("windows display: adapter=%d %s=%q", index, name, value))
			}
		}
		driverKey.Close()
	}
}
