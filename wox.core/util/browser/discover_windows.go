//go:build windows

package browser

import (
	"os"
	"strings"
	"wox/util"

	"golang.org/x/sys/windows/registry"
)

type windowsRegistryRoot struct {
	root registry.Key
	path string
}

var startMenuInternetRoots = []windowsRegistryRoot{
	{root: registry.CURRENT_USER, path: `SOFTWARE\Clients\StartMenuInternet`},
	{root: registry.LOCAL_MACHINE, path: `SOFTWARE\Clients\StartMenuInternet`},
	{root: registry.LOCAL_MACHINE, path: `SOFTWARE\WOW6432Node\Clients\StartMenuInternet`},
}

// discoverPlatformBrowsers enumerates registered StartMenuInternet browsers on
// Windows and supplements them with known canonical install locations.
func discoverPlatformBrowsers() []browserLaunchTarget {
	var entries []windowsRegistryBrowser
	for _, location := range startMenuInternetRoots {
		parent, err := registry.OpenKey(location.root, location.path, registry.ENUMERATE_SUB_KEYS|registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		subkeys, err := parent.ReadSubKeyNames(-1)
		parent.Close()
		if err != nil {
			continue
		}
		for _, subkey := range subkeys {
			entry, ok := readWindowsStartMenuBrowser(location.root, location.path+`\`+subkey, subkey)
			if ok {
				entries = append(entries, entry)
			}
		}
	}
	return buildWindowsDiscoveredBrowsers(entries, util.IsFileExists, os.Getenv, getWindowsBrowserCandidateExecutables)
}

func readWindowsStartMenuBrowser(root registry.Key, keyPath string, subkeyName string) (windowsRegistryBrowser, bool) {
	key, err := registry.OpenKey(root, keyPath, registry.QUERY_VALUE)
	if err != nil {
		return windowsRegistryBrowser{}, false
	}
	defer key.Close()

	cmdKey, err := registry.OpenKey(key, `shell\open\command`, registry.QUERY_VALUE)
	if err != nil {
		return windowsRegistryBrowser{}, false
	}
	command, _, err := cmdKey.GetStringValue("")
	cmdKey.Close()
	if err != nil || strings.TrimSpace(command) == "" {
		return windowsRegistryBrowser{}, false
	}

	displayName, _, _ := key.GetStringValue("")
	displayName = strings.TrimSpace(displayName)
	if displayName == "" || strings.HasPrefix(displayName, "@") {
		if capKey, capErr := registry.OpenKey(key, `Capabilities`, registry.QUERY_VALUE); capErr == nil {
			if appName, _, nameErr := capKey.GetStringValue("ApplicationName"); nameErr == nil {
				trimmed := strings.TrimSpace(appName)
				if trimmed != "" && !strings.HasPrefix(trimmed, "@") {
					displayName = trimmed
				}
			}
			capKey.Close()
		}
	}
	return windowsRegistryBrowser{
		SubkeyName:  subkeyName,
		DisplayName: displayName,
		Command:     command,
	}, true
}

// detectDefaultBrowserTarget resolves the Windows default https browser's real
// executable from UserChoice -> ProgId -> shell\open\command so extension URLs
// and private launches work for Nightly, Zen, Vivaldi, and custom installs.
func detectDefaultBrowserTarget() (browserLaunchTarget, bool) {
	choiceKey, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\Shell\Associations\UrlAssociations\https\UserChoice`, registry.QUERY_VALUE)
	if err != nil {
		return browserLaunchTarget{}, false
	}
	progID, _, err := choiceKey.GetStringValue("ProgId")
	choiceKey.Close()
	if err != nil || strings.TrimSpace(progID) == "" {
		return browserLaunchTarget{}, false
	}

	if cmd, ok := readWindowsProgIDOpenCommand(progID); ok {
		exePath := extractWindowsCommandExecutable(cmd, os.Getenv)
		if exePath != "" && util.IsFileExists(exePath) {
			id := browserIDFromWindowsProgID(progID)
			if id == "" {
				id = "win:" + strings.ToLower(strings.TrimSpace(progID))
			}
			privateFamily := inferPrivateFamily(progID, exePath)
			if opt, isCanonical := canonicalBrowserOption(matchWindowsCanonicalBrowserID("", exePath)); isCanonical {
				privateFamily = opt.ID
			}
			return browserLaunchTarget{
				ID:            id,
				Executable:    exePath,
				PrivateFamily: privateFamily,
			}, true
		}
	}

	if canonicalID := browserIDFromWindowsProgID(progID); canonicalID != "" {
		return resolveBrowserLaunchTarget(canonicalID)
	}
	return browserLaunchTarget{}, false
}

func readWindowsProgIDOpenCommand(progID string) (string, bool) {
	subpath := `Software\Classes\` + strings.TrimSpace(progID) + `\shell\open\command`
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		key, err := registry.OpenKey(root, subpath, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		command, _, err := key.GetStringValue("")
		key.Close()
		if err == nil && strings.TrimSpace(command) != "" {
			return command, true
		}
	}
	return "", false
}
