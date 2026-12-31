package plugin

import (
	"fmt"
	"wox/updater"
	"wox/util"

	"github.com/Masterminds/semver/v3"
)

const defaultMinWoxVersion = "2.0.0"

// SingleFilePluginMinWoxVersion is the first Wox release that can load
// single-file SDK plugins. Store manifests and CI reject older floors so
// previous Wox builds never attempt to install this artifact type.
const SingleFilePluginMinWoxVersion = "2.4.2"

// WasmPluginMinWoxVersion is the first Wox release that can load sandboxed WASM plugins.
const WasmPluginMinWoxVersion = "2.5.2"

// SettingPageMinWoxVersion is the first release that recognizes woxview settings.
const SettingPageMinWoxVersion = "2.5.5"

// UnifiedRefreshMinWoxVersion protects older hosts that require a named schedule handler.
const UnifiedRefreshMinWoxVersion = "2.5.5"

// Check the package floor independently of the running build, including in development.
func validateRefreshVersion(value string) error {
	version, err := semver.NewVersion(value)
	if err != nil || version.LessThan(semver.MustParse(UnifiedRefreshMinWoxVersion)) {
		return fmt.Errorf("unifiedRefresh requires MinWoxVersion >= %s", UnifiedRefreshMinWoxVersion)
	}
	return nil
}

func normalizeMinWoxVersion(minWoxVersion string) string {
	if minWoxVersion == "" {
		return defaultMinWoxVersion
	}
	return minWoxVersion
}

func ensureWoxVersionSupported(pluginName string, minWoxVersion string) error {
	return ensureWoxVersionSupportedForCurrent(pluginName, minWoxVersion, updater.CURRENT_VERSION)
}

func ensureWoxVersionSupportedForCurrent(pluginName string, minWoxVersion string, currentVersionText string) error {
	requiredVersionText := normalizeMinWoxVersion(minWoxVersion)
	currentVersion, currentErr := semver.NewVersion(currentVersionText)
	if currentErr != nil {
		return fmt.Errorf("current Wox version %q is invalid: %w", currentVersionText, currentErr)
	}

	requiredVersion, requiredErr := semver.NewVersion(requiredVersionText)
	if requiredErr != nil {
		return fmt.Errorf("plugin %s requires an invalid MinWoxVersion %q: %w", pluginName, requiredVersionText, requiredErr)
	}

	// Development builds may contain unreleased APIs even when their version has not been bumped.
	if util.IsProd() && requiredVersion.GreaterThan(currentVersion) {
		sameBasePrerelease := requiredVersion.Prerelease() == "" &&
			currentVersion.Prerelease() != "" &&
			currentVersion.Major() == requiredVersion.Major() &&
			currentVersion.Minor() == requiredVersion.Minor() &&
			currentVersion.Patch() == requiredVersion.Patch()
		if !sameBasePrerelease {
			return fmt.Errorf("plugin %s requires Wox %s or later, current Wox version is %s", pluginName, requiredVersion.String(), currentVersion.String())
		}
	}

	return nil
}
