package util

import (
	"os"
	"strings"
)

const (
	TestWoxDataDirEnv       = "WOX_TEST_DATA_DIR"
	TestUserDataDirEnv      = "WOX_TEST_USER_DIR"
	TestDisableTelemetryEnv = "WOX_TEST_DISABLE_TELEMETRY"
	TestSkipOnboardingEnv   = "WOX_TEST_SKIP_ONBOARDING"
	// TestFlowUserDataEnv points launcher import at one fixture directory.
	// Smoke sets it so onboarding does not read a developer's real Flow install.
	TestFlowUserDataEnv = "WOX_TEST_FLOW_USER_DATA"
	// TestRaycastInstallEnv points Raycast migration at a fake install marker.
	// Smoke sets it so onboarding does not scan a developer's real Raycast install.
	TestRaycastInstallEnv = "WOX_TEST_RAYCAST_INSTALL"
	// TestRaycastFileEnv is an optional .rayconfig path the onboarding unlock step can prefill.
	TestRaycastFileEnv = "WOX_TEST_RAYCAST_FILE"
)

func GetTestWoxDataDirectoryOverride() string {
	return strings.TrimSpace(os.Getenv(TestWoxDataDirEnv))
}

func GetTestUserDataDirectoryOverride() string {
	return strings.TrimSpace(os.Getenv(TestUserDataDirEnv))
}

func IsTestMode() bool {
	return GetTestWoxDataDirectoryOverride() != "" ||
		GetTestUserDataDirectoryOverride() != ""
}

func ShouldDisableTelemetryForTest() bool {
	if !IsTestMode() {
		return false
	}

	return strings.EqualFold(strings.TrimSpace(os.Getenv(TestDisableTelemetryEnv)), "true")
}

// ShouldSkipOnboardingForTest keeps the bypass scoped to explicitly isolated test processes.
func ShouldSkipOnboardingForTest() bool {
	if !IsTestMode() {
		return false
	}

	return strings.EqualFold(strings.TrimSpace(os.Getenv(TestSkipOnboardingEnv)), "true")
}
