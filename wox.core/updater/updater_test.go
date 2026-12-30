package updater

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"
	"wox/network"
	"wox/setting"
	"wox/util"

	"github.com/Masterminds/semver/v3"
	"github.com/stretchr/testify/assert"
)

func TestCheckUpdate(t *testing.T) {
	version1, v1Err := semver.NewVersion("2.0.0-beta.2")
	version2, v2Err := semver.NewVersion("2.0.0")

	assert.Nil(t, v1Err)
	assert.Nil(t, v2Err)
	assert.True(t, version1.LessThan(version2), true)
}

func TestManifestURLForReleaseChannel(t *testing.T) {
	assert.Equal(t, stableVersionManifestUrl, manifestURLForReleaseChannel(setting.ReleaseChannelStable))
	assert.Equal(t, betaVersionManifestUrl, manifestURLForReleaseChannel(setting.ReleaseChannelBeta))
	assert.Equal(t, stableVersionManifestUrl, manifestURLForReleaseChannel(setting.ReleaseChannel("nightly")))
}

func TestBuildUpdateInfoStableChannelIgnoresPrereleaseManifest(t *testing.T) {
	info := buildUpdateInfoFromManifest(context.Background(), "2.1.1", setting.ReleaseChannelStable, testVersionManifest("2.2.0-beta.1"))

	assert.False(t, info.HasUpdate)
	assert.Equal(t, UpdateStatusNone, info.Status)
	assert.Equal(t, "2.1.1", info.LatestVersion)
	assert.Equal(t, string(setting.ReleaseChannelStable), info.ReleaseChannel)
	assert.Empty(t, info.DownloadUrl)
}

func TestBuildUpdateInfoBetaChannelAcceptsPrereleaseManifest(t *testing.T) {
	info := buildUpdateInfoFromManifest(context.Background(), "2.1.1", setting.ReleaseChannelBeta, testVersionManifest("2.2.0-beta.1"))

	assert.True(t, info.HasUpdate)
	assert.Equal(t, UpdateStatusAvailable, info.Status)
	assert.Equal(t, "2.2.0-beta.1", info.LatestVersion)
	assert.Equal(t, string(setting.ReleaseChannelBeta), info.ReleaseChannel)
	assert.NotEmpty(t, info.DownloadUrl)
}

func TestBuildUpdateInfoBetaChannelAcceptsStableManifest(t *testing.T) {
	info := buildUpdateInfoFromManifest(context.Background(), "2.2.0-beta.1", setting.ReleaseChannelBeta, testVersionManifest("2.2.0"))

	assert.True(t, info.HasUpdate)
	assert.Equal(t, UpdateStatusAvailable, info.Status)
	assert.Equal(t, "2.2.0", info.LatestVersion)
	assert.Equal(t, string(setting.ReleaseChannelBeta), info.ReleaseChannel)
}

func TestResetCurrentUpdateInfoWhenReleaseChannelChanges(t *testing.T) {
	original := getCurrentUpdateInfo()
	defer func() {
		setCurrentUpdateInfo(original)
	}()

	setCurrentUpdateInfo(UpdateInfo{
		ReleaseChannel: string(setting.ReleaseChannelStable),
		Status:         UpdateStatusReady,
		HasUpdate:      true,
		DownloadedPath: "/tmp/wox-2.2.0",
	})

	resetCurrentUpdateInfoForReleaseChannel(setting.ReleaseChannelStable)
	got := getCurrentUpdateInfo()
	assert.Equal(t, UpdateStatusReady, got.Status)
	assert.Equal(t, "/tmp/wox-2.2.0", got.DownloadedPath)

	resetCurrentUpdateInfoForReleaseChannel(setting.ReleaseChannelBeta)
	got = getCurrentUpdateInfo()
	assert.Equal(t, string(setting.ReleaseChannelBeta), got.ReleaseChannel)
	assert.Equal(t, UpdateStatusNone, got.Status)
	assert.False(t, got.HasUpdate)
	assert.Empty(t, got.DownloadedPath)
}

func TestRemoveBackupFile(t *testing.T) {
	backupPath := filepath.Join(t.TempDir(), "wox.exe.old")
	if err := os.WriteFile(backupPath, []byte("old version"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := removeBackupFile(backupPath); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(backupPath); !os.IsNotExist(err) {
		t.Fatalf("backup still exists after cleanup: %v", err)
	}
	if err := removeBackupFile(backupPath); err != nil {
		t.Fatalf("missing backup cleanup should be idempotent: %v", err)
	}
}

func TestGetUpdateChannelVersionsReturnsStableAndBetaVersions(t *testing.T) {
	versions := getUpdateChannelVersions(context.Background(), nil, func(ctx context.Context, releaseChannel setting.ReleaseChannel) (VersionManifest, error) {
		switch releaseChannel {
		case setting.ReleaseChannelStable:
			return testVersionManifest("2.1.2"), nil
		case setting.ReleaseChannelBeta:
			return testVersionManifest("2.2.0-beta.1"), nil
		default:
			return VersionManifest{}, errors.New("unexpected release channel")
		}
	})

	assert.Len(t, versions, 2)
	assert.Equal(t, UpdateChannelVersion{Channel: "stable", LatestVersion: "2.1.2"}, versions[0])
	assert.Equal(t, UpdateChannelVersion{Channel: "beta", LatestVersion: "2.2.0-beta.1"}, versions[1])
}

func TestGetUpdateChannelVersionsKeepsOtherChannelWhenOneManifestFails(t *testing.T) {
	versions := getUpdateChannelVersions(context.Background(), nil, func(ctx context.Context, releaseChannel setting.ReleaseChannel) (VersionManifest, error) {
		if releaseChannel == setting.ReleaseChannelStable {
			return VersionManifest{}, errors.New("network unavailable")
		}
		return testVersionManifest("2.2.0-beta.1"), nil
	})

	assert.Len(t, versions, 2)
	assert.Equal(t, "stable", versions[0].Channel)
	assert.Empty(t, versions[0].LatestVersion)
	assert.Contains(t, versions[0].Error, "network unavailable")
	assert.Equal(t, UpdateChannelVersion{Channel: "beta", LatestVersion: "2.2.0-beta.1"}, versions[1])
}

func TestGetUpdateChannelVersionsDoesNotExposePrereleaseAsStableLatest(t *testing.T) {
	versions := getUpdateChannelVersions(context.Background(), nil, func(ctx context.Context, releaseChannel setting.ReleaseChannel) (VersionManifest, error) {
		if releaseChannel == setting.ReleaseChannelStable {
			return testVersionManifest("2.2.0-beta.1"), nil
		}
		return testVersionManifest("2.2.0-beta.1"), nil
	})

	assert.Len(t, versions, 2)
	assert.Equal(t, "stable", versions[0].Channel)
	assert.Empty(t, versions[0].LatestVersion)
	assert.Contains(t, versions[0].Error, "stable update channel ignored prerelease manifest version")
	assert.Equal(t, UpdateChannelVersion{Channel: "beta", LatestVersion: "2.2.0-beta.1"}, versions[1])
}

func TestVersionManifestUnmarshalLocalizedReleaseNotes(t *testing.T) {
	var manifest VersionManifest
	err := json.Unmarshal([]byte(`{
		"Version": "2.4.3",
		"ReleaseNotes": "English notes",
		"ReleaseNotes.zh_CN": "中文说明"
	}`), &manifest)
	assert.NoError(t, err)
	assert.Equal(t, "English notes", manifest.ReleaseNotes)
	assert.Equal(t, "中文说明", manifest.ReleaseNotesByLang["zh_CN"])

	encoded, encodeErr := json.Marshal(manifest)
	assert.NoError(t, encodeErr)
	var raw map[string]string
	assert.NoError(t, json.Unmarshal(encoded, &raw))
	assert.Equal(t, "English notes", raw["ReleaseNotes"])
	assert.Equal(t, "中文说明", raw["ReleaseNotes.zh_CN"])
}

func TestReleaseNotesForLangFallsBackToEnglish(t *testing.T) {
	localized := map[string]string{"zh_CN": "中文说明"}

	assert.Equal(t, "English notes", ReleaseNotesForLang("English notes", localized, "en_US"))
	assert.Equal(t, "English notes", ReleaseNotesForLang("English notes", localized, ""))
	assert.Equal(t, "中文说明", ReleaseNotesForLang("English notes", localized, "zh_CN"))
	assert.Equal(t, "English notes", ReleaseNotesForLang("English notes", localized, "ja_JP"))
	assert.Equal(t, "English notes", ReleaseNotesForLang("English notes", nil, "zh_CN"))
	assert.Equal(t, "English notes", ReleaseNotesForLang("English notes", map[string]string{"zh_CN": "   "}, "zh_CN"))
}

func TestBuildUpdateInfoCopiesLocalizedReleaseNotes(t *testing.T) {
	manifest := testVersionManifest("2.4.4")
	manifest.ReleaseNotesByLang = map[string]string{"zh_CN": "中文说明"}

	info := buildUpdateInfoFromManifest(context.Background(), "2.4.3", setting.ReleaseChannelStable, manifest)
	assert.True(t, info.HasUpdate)
	assert.Equal(t, "release notes", info.ReleaseNotes)
	assert.Equal(t, "中文说明", info.LocalizedReleaseNotes["zh_CN"])
	assert.Equal(t, "中文说明", info.ReleaseNotesForLang("zh_CN"))
	assert.Equal(t, "release notes", info.ReleaseNotesForLang("en_US"))
}

func TestBuildUpdateInfoStablePrereleaseClearsLocalizedReleaseNotes(t *testing.T) {
	manifest := testVersionManifest("2.5.0-beta.1")
	manifest.ReleaseNotesByLang = map[string]string{"zh_CN": "中文说明"}

	info := buildUpdateInfoFromManifest(context.Background(), "2.4.3", setting.ReleaseChannelStable, manifest)
	assert.False(t, info.HasUpdate)
	assert.Empty(t, info.ReleaseNotes)
	assert.Empty(t, info.LocalizedReleaseNotes)
}

func testVersionManifest(version string) VersionManifest {
	return VersionManifest{
		Version:               version,
		MacArm64DownloadUrl:   "https://example.com/wox-mac-arm64.dmg",
		MacArm64Checksum:      "mac-arm64-md5",
		MacAmd64DownloadUrl:   "https://example.com/wox-mac-amd64.dmg",
		MacAmd64Checksum:      "mac-amd64-md5",
		WindowsDownloadUrl:    "https://example.com/wox-windows-amd64.exe",
		WindowsChecksum:       "windows-md5",
		LinuxDownloadUrl:      "https://example.com/wox-linux-amd64",
		LinuxChecksum:         "linux-md5",
		LinuxArm64DownloadUrl: "https://example.com/wox-linux-arm64",
		LinuxArm64Checksum:    "linux-arm64-md5",
		ReleaseNotes:          "release notes",
	}
}

// TestUpdatePreviewRecoversManifestFailure simulates a failed startup check followed by a healthy query.
func TestUpdatePreviewRecoversManifestFailure(t *testing.T) {
	ctx := context.Background()
	failed := parseLatestVersion(ctx, setting.ReleaseChannelBeta, func(context.Context, setting.ReleaseChannel) (VersionManifest, error) {
		return VersionManifest{}, &net.DNSError{Err: "network unreachable", Name: "raw.githubusercontent.com"}
	})
	assert.Error(t, failed.UpdateError)
	assert.True(t, failed.ManifestFetchFailed)
	preview := failed
	var requests []setting.ReleaseChannel
	versions := getUpdateChannelVersions(ctx, &preview, func(_ context.Context, channel setting.ReleaseChannel) (VersionManifest, error) {
		requests = append(requests, channel)
		if channel == setting.ReleaseChannelStable {
			return testVersionManifest(CURRENT_VERSION), nil
		}
		return testVersionManifest("999.0.0-beta.1"), nil
	})
	assert.Equal(t, []setting.ReleaseChannel{setting.ReleaseChannelStable, setting.ReleaseChannelBeta}, requests)
	assert.Len(t, versions, 2)
	assert.NoError(t, preview.UpdateError)
	assert.False(t, preview.ManifestFetchFailed)
	assert.Equal(t, UpdateStatusAvailable, preview.Status)
	assert.Equal(t, "999.0.0-beta.1", preview.LatestVersion)
	assert.Equal(t, "release notes", preview.ReleaseNotes)
	assert.NotEmpty(t, preview.DownloadUrl)

	preview = failed
	getUpdateChannelVersions(ctx, &preview, func(_ context.Context, channel setting.ReleaseChannel) (VersionManifest, error) {
		if channel == setting.ReleaseChannelBeta {
			return VersionManifest{}, errors.New("still offline")
		}
		return testVersionManifest(CURRENT_VERSION), nil
	})
	assert.Equal(t, failed, preview)
}

// TestUpdatePreviewPreservesDownloadError protects errors that a manifest refresh cannot resolve.
func TestUpdatePreviewPreservesDownloadError(t *testing.T) {
	failed := UpdateInfo{ReleaseChannel: "stable", Status: UpdateStatusError, UpdateError: errors.New("checksum verification failed")}
	preview := failed
	getUpdateChannelVersions(context.Background(), &preview, func(context.Context, setting.ReleaseChannel) (VersionManifest, error) {
		return testVersionManifest(CURRENT_VERSION), nil
	})
	assert.Equal(t, failed, preview)
}

// TestRecoverManifestFetchFailureSyncsGlobalState ensures preview recovery clears matching manifest errors without clobbering other states.
func TestRecoverManifestFetchFailureSyncsGlobalState(t *testing.T) {
	original := getCurrentUpdateInfo()
	defer func() {
		setCurrentUpdateInfo(original)
	}()

	failed := UpdateInfo{
		ReleaseChannel:      string(setting.ReleaseChannelBeta),
		Status:              UpdateStatusError,
		UpdateError:         errors.New("dns timeout"),
		ManifestFetchFailed: true,
	}
	recovered := UpdateInfo{
		ReleaseChannel: string(setting.ReleaseChannelBeta),
		Status:         UpdateStatusAvailable,
		LatestVersion:  "999.0.0-beta.1",
		HasUpdate:      true,
	}

	setCurrentUpdateInfo(failed)
	assert.True(t, recoverManifestFetchFailure(recovered))
	assert.Equal(t, recovered, getCurrentUpdateInfo())

	// Channel mismatch must not overwrite.
	setCurrentUpdateInfo(failed)
	wrongChannel := recovered
	wrongChannel.ReleaseChannel = string(setting.ReleaseChannelStable)
	assert.False(t, recoverManifestFetchFailure(wrongChannel))
	assert.Equal(t, failed, getCurrentUpdateInfo())

	// Active download, ready, and non-manifest error states must not be overwritten.
	for _, preserved := range []UpdateInfo{
		{ReleaseChannel: string(setting.ReleaseChannelBeta), Status: UpdateStatusDownloading},
		{ReleaseChannel: string(setting.ReleaseChannelBeta), Status: UpdateStatusReady, DownloadedPath: "/tmp/wox.exe"},
		{ReleaseChannel: string(setting.ReleaseChannelBeta), Status: UpdateStatusError, UpdateError: errors.New("checksum mismatch")},
	} {
		setCurrentUpdateInfo(preserved)
		assert.False(t, recoverManifestFetchFailure(recovered))
		assert.Equal(t, preserved, getCurrentUpdateInfo())
	}
}

// TestNextAutoUpdateCheckDelay verifies retry backoff on manifest failures and resets on recovery or offline mode.
func TestNextAutoUpdateCheckDelay(t *testing.T) {
	manifestErr := UpdateInfo{Status: UpdateStatusError, ManifestFetchFailed: true}

	delay, failures := nextAutoUpdateCheckDelay(manifestErr, false, 0)
	assert.Equal(t, 30*time.Second, delay)
	assert.Equal(t, 1, failures)

	delay, failures = nextAutoUpdateCheckDelay(manifestErr, false, failures)
	assert.Equal(t, 2*time.Minute, delay)
	assert.Equal(t, 2, failures)

	delay, failures = nextAutoUpdateCheckDelay(manifestErr, false, failures)
	assert.Equal(t, 10*time.Minute, delay)
	assert.Equal(t, 3, failures)

	delay, failures = nextAutoUpdateCheckDelay(manifestErr, false, failures)
	assert.Equal(t, 30*time.Minute, delay)
	assert.Equal(t, 4, failures)

	delay, failures = nextAutoUpdateCheckDelay(manifestErr, false, failures)
	assert.Equal(t, autoUpdateCheckInterval, delay)
	assert.Equal(t, 4, failures)

	// Recovery resets backoff.
	delay, failures = nextAutoUpdateCheckDelay(UpdateInfo{Status: UpdateStatusNone}, false, failures)
	assert.Equal(t, autoUpdateCheckInterval, delay)
	assert.Equal(t, 0, failures)

	// Offline mode pauses fast retries and resets backoff.
	delay, failures = nextAutoUpdateCheckDelay(manifestErr, true, 2)
	assert.Equal(t, autoUpdateCheckInterval, delay)
	assert.Equal(t, 0, failures)
}

// TestParseLatestVersionClassifiesManifestErrors ensures only transient network or upstream errors set ManifestFetchFailed.
func TestParseLatestVersionClassifiesManifestErrors(t *testing.T) {
	ctx := context.Background()

	transientCases := []struct {
		name string
		err  error
	}{
		{name: "dns error", err: &net.DNSError{Err: "i/o timeout", Name: "raw.githubusercontent.com", IsTimeout: true}},
		{name: "http 503", err: &util.HTTPStatusError{Method: http.MethodGet, URL: "https://example.com", StatusCode: http.StatusServiceUnavailable}},
		{name: "http 429", err: &util.HTTPStatusError{Method: http.MethodGet, URL: "https://example.com", StatusCode: http.StatusTooManyRequests}},
		{name: "deadline exceeded", err: context.DeadlineExceeded},
	}
	for _, tc := range transientCases {
		t.Run(tc.name, func(t *testing.T) {
			info := parseLatestVersion(ctx, setting.ReleaseChannelBeta, func(context.Context, setting.ReleaseChannel) (VersionManifest, error) {
				return VersionManifest{}, tc.err
			})
			assert.Equal(t, UpdateStatusError, info.Status)
			assert.True(t, info.ManifestFetchFailed)
		})
	}

	nonTransientCases := []struct {
		name string
		err  error
	}{
		{name: "unmarshal error", err: errors.New("failed to unmarshal version manifest: invalid character")},
		{name: "http 404", err: &util.HTTPStatusError{Method: http.MethodGet, URL: "https://example.com", StatusCode: http.StatusNotFound}},
		{name: "offline error", err: network.ErrOffline},
		{name: "canceled url error", err: &url.Error{Op: "Get", URL: "https://example.com", Err: context.Canceled}},
	}
	for _, tc := range nonTransientCases {
		t.Run(tc.name, func(t *testing.T) {
			info := parseLatestVersion(ctx, setting.ReleaseChannelBeta, func(context.Context, setting.ReleaseChannel) (VersionManifest, error) {
				return VersionManifest{}, tc.err
			})
			assert.Equal(t, UpdateStatusError, info.Status)
			assert.False(t, info.ManifestFetchFailed)
		})
	}
}

// TestUpdateDownloadStateIgnoresStaleChannelOrVersion protects new channel/version state from stale download completions.
func TestUpdateDownloadStateIgnoresStaleChannelOrVersion(t *testing.T) {
	original := getCurrentUpdateInfo()
	defer func() {
		setCurrentUpdateInfo(original)
	}()

	betaSnapshot := UpdateInfo{
		ReleaseChannel: string(setting.ReleaseChannelBeta),
		LatestVersion:  "2.6.0-beta.1",
		DownloadUrl:    "https://example.com/wox-beta.exe",
		Checksum:       "beta-md5",
		Status:         UpdateStatusDownloading,
	}

	// Matching target applies update.
	setCurrentUpdateInfo(betaSnapshot)
	updated, applied := updateDownloadState(betaSnapshot, func(current *UpdateInfo) {
		current.Status = UpdateStatusReady
		current.DownloadedPath = "/tmp/wox-beta.exe"
	})
	assert.True(t, applied)
	assert.Equal(t, UpdateStatusReady, updated.Status)
	assert.Equal(t, "/tmp/wox-beta.exe", getCurrentUpdateInfo().DownloadedPath)

	// After switching channels, stale beta download completion must be ignored.
	setCurrentUpdateInfo(betaSnapshot)
	ResetUpdateInfoForReleaseChannel(setting.ReleaseChannelStable)
	stableState := getCurrentUpdateInfo()
	_, applied = updateDownloadState(betaSnapshot, func(current *UpdateInfo) {
		current.Status = UpdateStatusReady
		current.DownloadedPath = "/tmp/wox-beta.exe"
	})
	assert.False(t, applied)
	assert.Equal(t, stableState, getCurrentUpdateInfo())

	// After a newer version/URL replaces the target on the same channel, stale completion must be ignored.
	newerBeta := betaSnapshot
	newerBeta.LatestVersion = "2.6.0-beta.2"
	newerBeta.DownloadUrl = "https://example.com/wox-beta-2.exe"
	setCurrentUpdateInfo(newerBeta)
	_, applied = updateDownloadState(betaSnapshot, func(current *UpdateInfo) {
		current.Status = UpdateStatusReady
		current.DownloadedPath = "/tmp/wox-beta.exe"
	})
	assert.False(t, applied)
	assert.Equal(t, newerBeta, getCurrentUpdateInfo())
}
