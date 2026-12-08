//go:build linux

package util

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"wox/util/diagnostic"
)

// EnsureDeepLinkProtocolHandler registers the desktop entry as the wox URL
// handler and the default application for .wox plugin packages.
func EnsureDeepLinkProtocolHandler(ctx context.Context) bool {
	desktopFilePath, err := LinuxDesktopEntryPath()
	if err != nil {
		GetLogger().Error(ctx, fmt.Sprintf("failed to get Linux desktop entry path: %s", diagnostic.ErrorKind(err)))
		return false
	}

	if execPath, execErr := linuxDesktopExecPath(); execErr == nil && isEphemeralDebugExecutable(execPath) {
		GetLogger().Info(ctx, fmt.Sprintf("skipping Linux desktop entry update for debug executable: %s", diagnostic.PathKind(execPath)))
		return IsFileExists(desktopFilePath)
	}

	if homebrewAppImage().desktopEntry == "" {
		if err := WriteLinuxDesktopEntry(desktopFilePath, true, false); err != nil {
			GetLogger().Error(ctx, "failed to write Linux desktop entry: "+diagnostic.ErrorKind(err))
			return false
		}
	} else if !IsFileExists(desktopFilePath) {
		// Brew owns the entry from installation through uninstall.
		return false
	}

	if err := writeLinuxPluginPackageMimeType(); err != nil {
		GetLogger().Error(ctx, "failed to write plugin package MIME type: "+diagnostic.ErrorKind(err))
	}

	cmd := exec.Command("xdg-mime", "default", LinuxDesktopFileName(), pluginPackageURLMIME)
	if err := cmd.Run(); err != nil {
		GetLogger().Error(ctx, "failed to register protocol handler: "+diagnostic.ErrorKind(err))
	}

	cmd = exec.Command("xdg-mime", "default", LinuxDesktopFileName(), PluginPackageMIMEType)
	if err := cmd.Run(); err != nil {
		GetLogger().Error(ctx, "failed to register .wox file association: "+diagnostic.ErrorKind(err))
	}

	cmd = exec.Command("xdg-mime", "default", LinuxDesktopFileName(), ThemePackageMIMEType)
	if err := cmd.Run(); err != nil {
		GetLogger().Error(ctx, "register theme association failed: "+diagnostic.ErrorKind(err))
	}
	cmd = exec.Command("update-desktop-database", filepath.Dir(desktopFilePath))
	if err := cmd.Run(); err != nil {
		GetLogger().Warn(ctx, "failed to update desktop database: "+diagnostic.ErrorKind(err))
	}

	if mimeDir, mimeErr := linuxMimeDirectory(); mimeErr == nil {
		cmd = exec.Command("update-mime-database", mimeDir)
		if err := cmd.Run(); err != nil {
			GetLogger().Warn(ctx, "failed to update MIME database: "+diagnostic.ErrorKind(err))
		}
	}

	GetLogger().Info(ctx, fmt.Sprintf("Linux desktop entry registered successfully: %s", diagnostic.PathKind(desktopFilePath)))
	return true
}
