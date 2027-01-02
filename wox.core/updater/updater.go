package updater

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"wox/network"
	"wox/setting"
	"wox/util/diagnostic"

	"wox/util"

	"github.com/Masterminds/semver/v3"
)

type UpdateStatus string

const (
	UpdateStatusNone        UpdateStatus = "none"        // No update available or checked
	UpdateStatusAvailable   UpdateStatus = "available"   // Update is available but not downloaded
	UpdateStatusDownloading UpdateStatus = "downloading" // Update is being downloaded
	UpdateStatusReady       UpdateStatus = "ready"       // Update is downloaded and ready to install
	UpdateStatusError       UpdateStatus = "error"       // Error occurred during update
)

var (
	updateInfoMu      sync.RWMutex
	currentUpdateInfo = UpdateInfo{Status: UpdateStatusNone} // global variable to store update info

	autoUpdateCheckInterval      = 6 * time.Hour
	autoUpdateManifestRetryDelay = []time.Duration{
		30 * time.Second,
		2 * time.Minute,
		10 * time.Minute,
		30 * time.Minute,
	}
)

const stableVersionManifestUrl = "https://raw.githubusercontent.com/Wox-launcher/Wox/master/updater.json"
const betaVersionManifestUrl = "https://raw.githubusercontent.com/Wox-launcher/Wox/master/updater.beta.json"

type VersionManifest struct {
	Version string

	MacArm64DownloadUrl string
	MacArm64Checksum    string

	MacAmd64DownloadUrl string
	MacAmd64Checksum    string

	WindowsDownloadUrl string
	WindowsChecksum    string

	LinuxDownloadUrl      string
	LinuxChecksum         string
	LinuxArm64DownloadUrl string
	LinuxArm64Checksum    string

	ReleaseNotes string // newline separated with \n
	// ReleaseNotesByLang holds optional "ReleaseNotes.{lang}" values such as ReleaseNotes.zh_CN.
	ReleaseNotesByLang map[string]string `json:"-"`
}

type UpdateInfo struct {
	CurrentVersion string
	LatestVersion  string
	ReleaseChannel string
	ReleaseNotes   string
	// LocalizedReleaseNotes keeps optional per-language notes so the UI can switch language without refetching.
	LocalizedReleaseNotes map[string]string
	DownloadUrl           string
	Checksum              string // Checksum for verification
	Status                UpdateStatus
	UpdateError           error
	// ManifestFetchFailed marks transient network or upstream errors while fetching the remote version manifest (not manifest format, download, or checksum errors).
	ManifestFetchFailed bool
	DownloadedPath      string
	HasUpdate           bool // Whether there is an update available
}

type versionManifestJSON struct {
	Version             string
	MacArm64DownloadUrl string
	MacArm64Checksum    string
	MacAmd64DownloadUrl string
	MacAmd64Checksum    string
	WindowsDownloadUrl  string
	WindowsChecksum     string
	LinuxDownloadUrl      string
	LinuxChecksum         string
	LinuxArm64DownloadUrl string
	LinuxArm64Checksum    string
	ReleaseNotes          string
}

const releaseNotesLangPrefix = "ReleaseNotes."

// UnmarshalJSON reads the standard manifest fields plus optional ReleaseNotes.{lang} keys.
func (m *VersionManifest) UnmarshalJSON(data []byte) error {
	var fields versionManifestJSON
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	*m = VersionManifest{
		Version:             fields.Version,
		MacArm64DownloadUrl: fields.MacArm64DownloadUrl,
		MacArm64Checksum:    fields.MacArm64Checksum,
		MacAmd64DownloadUrl: fields.MacAmd64DownloadUrl,
		MacAmd64Checksum:    fields.MacAmd64Checksum,
		WindowsDownloadUrl:  fields.WindowsDownloadUrl,
		WindowsChecksum:     fields.WindowsChecksum,
		LinuxDownloadUrl:      fields.LinuxDownloadUrl,
		LinuxChecksum:         fields.LinuxChecksum,
		LinuxArm64DownloadUrl: fields.LinuxArm64DownloadUrl,
		LinuxArm64Checksum:    fields.LinuxArm64Checksum,
		ReleaseNotes:        fields.ReleaseNotes,
		ReleaseNotesByLang:  parseLocalizedReleaseNotes(data),
	}
	return nil
}

// MarshalJSON writes the standard manifest fields plus optional ReleaseNotes.{lang} keys.
func (m VersionManifest) MarshalJSON() ([]byte, error) {
	payload, err := json.Marshal(versionManifestJSON{
		Version:             m.Version,
		MacArm64DownloadUrl: m.MacArm64DownloadUrl,
		MacArm64Checksum:    m.MacArm64Checksum,
		MacAmd64DownloadUrl: m.MacAmd64DownloadUrl,
		MacAmd64Checksum:    m.MacAmd64Checksum,
		WindowsDownloadUrl:  m.WindowsDownloadUrl,
		WindowsChecksum:     m.WindowsChecksum,
		LinuxDownloadUrl:      m.LinuxDownloadUrl,
		LinuxChecksum:         m.LinuxChecksum,
		LinuxArm64DownloadUrl: m.LinuxArm64DownloadUrl,
		LinuxArm64Checksum:    m.LinuxArm64Checksum,
		ReleaseNotes:        m.ReleaseNotes,
	})
	if err != nil || len(m.ReleaseNotesByLang) == 0 {
		return payload, err
	}

	var raw map[string]json.RawMessage
	if unmarshalErr := json.Unmarshal(payload, &raw); unmarshalErr != nil {
		return nil, unmarshalErr
	}
	for lang, notes := range m.ReleaseNotesByLang {
		if strings.TrimSpace(lang) == "" {
			continue
		}
		encoded, encodeErr := json.Marshal(notes)
		if encodeErr != nil {
			return nil, encodeErr
		}
		raw[releaseNotesLangPrefix+lang] = encoded
	}
	return json.Marshal(raw)
}

// parseLocalizedReleaseNotes collects optional ReleaseNotes.{lang} fields from a version manifest.
func parseLocalizedReleaseNotes(data []byte) map[string]string {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil
	}

	notesByLang := make(map[string]string)
	for key, value := range raw {
		lang, ok := strings.CutPrefix(key, releaseNotesLangPrefix)
		if !ok || lang == "" {
			continue
		}
		var notes string
		if err := json.Unmarshal(value, &notes); err != nil {
			continue
		}
		notesByLang[lang] = notes
	}
	if len(notesByLang) == 0 {
		return nil
	}
	return notesByLang
}

// ReleaseNotesForLang returns localized notes when present, otherwise the English ReleaseNotes.
func ReleaseNotesForLang(notes string, localized map[string]string, lang string) string {
	if lang != "" && lang != "en_US" {
		if value := strings.TrimSpace(localized[lang]); value != "" {
			return localized[lang]
		}
	}
	return notes
}

// ReleaseNotesForLang returns cached notes for the current UI language.
func (info UpdateInfo) ReleaseNotesForLang(lang string) string {
	return ReleaseNotesForLang(info.ReleaseNotes, info.LocalizedReleaseNotes, lang)
}

type UpdateChannelVersion struct {
	Channel       string
	LatestVersion string
	Error         string
}

type UpdateInfoCallback func(info UpdateInfo)
type versionManifestFetcher func(ctx context.Context, releaseChannel setting.ReleaseChannel) (VersionManifest, error)

type ApplyUpdateStage string

const (
	ApplyUpdateStagePreparing  ApplyUpdateStage = "preparing"
	ApplyUpdateStageExtracting ApplyUpdateStage = "extracting"
	ApplyUpdateStageReplacing  ApplyUpdateStage = "replacing"
	ApplyUpdateStageRestarting ApplyUpdateStage = "restarting"
)

type ApplyUpdateProgressCallback func(stage ApplyUpdateStage)

type applyUpdater interface {
	ApplyUpdate(ctx context.Context, pid int, oldPath, newPath string, progress ApplyUpdateProgressCallback) error
}

var applyUpdaterInstance applyUpdater

// CleanupStaleBackup removes a backup left by a previous Windows update.
func CleanupStaleBackup(ctx context.Context) {
	if !util.IsWindows() {
		return
	}
	executablePath, err := os.Executable()
	if err != nil {
		util.GetLogger().Warn(ctx, fmt.Sprintf("failed to resolve executable while cleaning update backup: %s", diagnostic.ErrorKind(err)))
		return
	}
	if err := removeBackupFile(executablePath + ".old"); err != nil {
		util.GetLogger().Warn(ctx, fmt.Sprintf("failed to clean update backup: %s", diagnostic.ErrorKind(err)))
	}
}

func removeBackupFile(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// getCurrentUpdateInfo returns a copy of the current global update state.
func getCurrentUpdateInfo() UpdateInfo {
	updateInfoMu.RLock()
	defer updateInfoMu.RUnlock()
	return currentUpdateInfo
}

// setCurrentUpdateInfo replaces the global update state.
func setCurrentUpdateInfo(info UpdateInfo) {
	updateInfoMu.Lock()
	defer updateInfoMu.Unlock()
	currentUpdateInfo = info
}

// updateCurrentUpdateInfo applies a state transition under updateInfoMu and returns the updated snapshot.
func updateCurrentUpdateInfo(fn func(*UpdateInfo)) UpdateInfo {
	updateInfoMu.Lock()
	defer updateInfoMu.Unlock()
	fn(&currentUpdateInfo)
	return currentUpdateInfo
}

// sameDownloadTarget reports whether current still represents the same release target as snapshot.
func sameDownloadTarget(current, snapshot UpdateInfo) bool {
	return current.ReleaseChannel == snapshot.ReleaseChannel &&
		current.LatestVersion == snapshot.LatestVersion &&
		current.DownloadUrl == snapshot.DownloadUrl &&
		current.Checksum == snapshot.Checksum
}

// updateDownloadState mutates currentUpdateInfo only when it still matches the download task's target.
func updateDownloadState(snapshot UpdateInfo, fn func(*UpdateInfo)) (UpdateInfo, bool) {
	updateInfoMu.Lock()
	defer updateInfoMu.Unlock()
	if !sameDownloadTarget(currentUpdateInfo, snapshot) {
		return currentUpdateInfo, false
	}
	fn(&currentUpdateInfo)
	return currentUpdateInfo, true
}

// isTransientManifestError identifies temporary network or upstream failures that should retry quietly in the background.
func isTransientManifestError(err error) bool {
	if err == nil || errors.Is(err, network.ErrOffline) {
		return false
	}
	var statusErr *util.HTTPStatusError
	if errors.As(err, &statusErr) {
		return statusErr.StatusCode == http.StatusTooManyRequests || statusErr.StatusCode >= 500
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return !errors.Is(urlErr, context.Canceled) && !errors.Is(urlErr, network.ErrOffline)
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	return errors.Is(err, context.DeadlineExceeded) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

// recoverManifestFetchFailure clears a global manifest-fetch error when a later preview lookup succeeds for the same channel.
func recoverManifestFetchFailure(recovered UpdateInfo) bool {
	updateInfoMu.Lock()
	defer updateInfoMu.Unlock()
	if !currentUpdateInfo.ManifestFetchFailed || currentUpdateInfo.ReleaseChannel != recovered.ReleaseChannel {
		return false
	}
	currentUpdateInfo = recovered
	return true
}

// nextAutoUpdateCheckDelay computes the next background update check delay with backoff for manifest fetch failures.
func nextAutoUpdateCheckDelay(info UpdateInfo, offline bool, consecutiveManifestFailures int) (time.Duration, int) {
	if offline || !info.ManifestFetchFailed {
		return autoUpdateCheckInterval, 0
	}
	if consecutiveManifestFailures < len(autoUpdateManifestRetryDelay) {
		return autoUpdateManifestRetryDelay[consecutiveManifestFailures], consecutiveManifestFailures + 1
	}
	return autoUpdateCheckInterval, consecutiveManifestFailures
}

// StartAutoUpdateChecker starts a background task that periodically checks for updates
func StartAutoUpdateChecker(ctx context.Context) {
	if ManagedUpdateCommand() != "" {
		util.GetLogger().Info(ctx, "Wox updates are managed by Homebrew")
		return
	}
	util.Go(ctx, "auto-update-checker", func() {
		newCtx := util.NewTraceContext()
		consecutiveManifestFailures := 0
		for {
			CheckForUpdatesWithCallback(newCtx, nil)
			var delay time.Duration
			delay, consecutiveManifestFailures = nextAutoUpdateCheckDelay(GetUpdateInfo(), network.IsOffline(), consecutiveManifestFailures)
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
	})
}

func CheckForUpdates(ctx context.Context) {
	CheckForUpdatesWithCallback(ctx, nil)
}

func CheckForUpdatesWithCallback(ctx context.Context, callback UpdateInfoCallback) {
	if ManagedUpdateCommand() != "" {
		if callback != nil {
			callback(GetUpdateInfo())
		}
		return
	}
	if network.IsOffline() {
		if callback != nil {
			releaseChannel := setting.ReleaseChannelStable
			if woxSetting := setting.GetSettingManager().GetWoxSetting(ctx); woxSetting != nil {
				releaseChannel = setting.NormalizeReleaseChannel(string(woxSetting.ReleaseChannel.Get()))
			}
			callback(UpdateInfo{
				CurrentVersion: CURRENT_VERSION,
				ReleaseChannel: string(releaseChannel),
				Status:         UpdateStatusError,
				UpdateError:    network.ErrOffline,
			})
		}
		return
	}
	util.GetLogger().Info(ctx, "start checking for updates")

	woxSetting := setting.GetSettingManager().GetWoxSetting(ctx)
	releaseChannel := setting.ReleaseChannelStable
	if woxSetting != nil {
		releaseChannel = woxSetting.ReleaseChannel.Get()
	}
	resetCurrentUpdateInfoForReleaseChannel(releaseChannel)

	if woxSetting != nil && !woxSetting.EnableAutoUpdate.Get() {
		util.GetLogger().Info(ctx, "auto update is disabled, skipping")
		info := UpdateInfo{
			CurrentVersion: CURRENT_VERSION,
			ReleaseChannel: string(setting.NormalizeReleaseChannel(string(releaseChannel))),
			Status:         UpdateStatusNone,
			HasUpdate:      false,
		}
		setCurrentUpdateInfo(info)
		if callback != nil {
			callback(info)
		}
		return
	}

	info := getCurrentUpdateInfo()
	if info.Status == UpdateStatusDownloading {
		util.GetLogger().Info(ctx, "update is downloading, skipping")
		if callback != nil {
			callback(info)
		}
		return
	}

	if info.Status == UpdateStatusReady && info.DownloadedPath != "" {
		util.GetLogger().Info(ctx, "update is ready to install, skipping")
		if callback != nil {
			callback(info)
		}
		return
	}

	parsed := parseLatestVersion(ctx, releaseChannel, getLatestVersion)
	normalizedChannel := string(setting.NormalizeReleaseChannel(string(releaseChannel)))
	info = updateCurrentUpdateInfo(func(current *UpdateInfo) {
		// Do not overwrite if a concurrent channel switch or download transition happened while fetching the manifest.
		if current.ReleaseChannel != "" && current.ReleaseChannel != normalizedChannel {
			return
		}
		if current.Status == UpdateStatusDownloading || (current.Status == UpdateStatusReady && current.DownloadedPath != "") {
			return
		}
		*current = parsed
	})
	if callback != nil {
		callback(info)
	}
	if !info.HasUpdate || info.Status == UpdateStatusDownloading || (info.Status == UpdateStatusReady && info.DownloadedPath != "") {
		util.GetLogger().Info(ctx, "no update available, skipping")
		return
	}

	downloadUpdate(ctx, info, callback)
}

func resetCurrentUpdateInfoForReleaseChannel(releaseChannel setting.ReleaseChannel) {
	normalizedChannel := setting.NormalizeReleaseChannel(string(releaseChannel))
	updateCurrentUpdateInfo(func(current *UpdateInfo) {
		if current.ReleaseChannel == "" {
			current.ReleaseChannel = string(normalizedChannel)
			return
		}
		if current.ReleaseChannel == string(normalizedChannel) {
			return
		}

		*current = UpdateInfo{
			ReleaseChannel: string(normalizedChannel),
			Status:         UpdateStatusNone,
		}
	})
}

// ResetUpdateInfoForReleaseChannel clears cached update state after a user switches release channels.
func ResetUpdateInfoForReleaseChannel(releaseChannel setting.ReleaseChannel) {
	resetCurrentUpdateInfoForReleaseChannel(releaseChannel)
}

func parseLatestVersion(ctx context.Context, releaseChannel setting.ReleaseChannel, fetchManifest versionManifestFetcher) UpdateInfo {
	util.GetLogger().Info(ctx, "start parsing lastest version")
	latestVersion, err := fetchManifest(ctx, releaseChannel)
	if err != nil {
		util.GetLogger().Error(ctx, "failed to parse latest update version: "+diagnostic.ErrorKind(err))
		return UpdateInfo{
			ReleaseChannel:      string(setting.NormalizeReleaseChannel(string(releaseChannel))),
			Status:              UpdateStatusError,
			UpdateError:         err,
			ManifestFetchFailed: isTransientManifestError(err),
		}
	}

	return buildUpdateInfoFromManifest(ctx, CURRENT_VERSION, releaseChannel, latestVersion)
}

func buildUpdateInfoFromManifest(ctx context.Context, currentVersion string, releaseChannel setting.ReleaseChannel, latestVersion VersionManifest) UpdateInfo {
	normalizedChannel := setting.NormalizeReleaseChannel(string(releaseChannel))

	// compare with current version
	existingVersion, existingErr := semver.NewVersion(currentVersion)
	if existingErr != nil {
		util.GetLogger().Error(ctx, fmt.Sprintf("failed to parse current version: %s", diagnostic.ErrorKind(existingErr)))
		return UpdateInfo{
			ReleaseChannel: string(normalizedChannel),
			Status:         UpdateStatusError,
			UpdateError:    fmt.Errorf("failed to parse current version: %s", existingErr.Error()),
		}
	}
	newVersion, newErr := semver.NewVersion(latestVersion.Version)
	if newErr != nil {
		util.GetLogger().Error(ctx, fmt.Sprintf("failed to parse latest version: %s", diagnostic.ErrorKind(newErr)))
		return UpdateInfo{
			ReleaseChannel: string(normalizedChannel),
			Status:         UpdateStatusError,
			UpdateError:    fmt.Errorf("failed to parse latest version: %s", newErr.Error()),
		}
	}

	info := UpdateInfo{
		CurrentVersion:        existingVersion.String(),
		LatestVersion:         newVersion.String(),
		ReleaseChannel:        string(normalizedChannel),
		ReleaseNotes:          latestVersion.ReleaseNotes,
		LocalizedReleaseNotes: latestVersion.ReleaseNotesByLang,
	}

	if normalizedChannel == setting.ReleaseChannelStable && newVersion.Prerelease() != "" {
		util.GetLogger().Warn(ctx, fmt.Sprintf("stable update channel ignored prerelease manifest version: %s", newVersion.String()))
		info.LatestVersion = existingVersion.String()
		info.ReleaseNotes = ""
		info.LocalizedReleaseNotes = nil
		info.Status = UpdateStatusNone
		info.HasUpdate = false
		return info
	}

	if newVersion.LessThan(existingVersion) || newVersion.Equal(existingVersion) {
		util.GetLogger().Info(ctx, fmt.Sprintf("no new version available, current: %s, latest: %s", existingVersion.String(), newVersion.String()))
		info.Status = UpdateStatusNone
		info.HasUpdate = false
		return info
	}

	util.GetLogger().Info(ctx, fmt.Sprintf("new version available, current: %s, latest: %s", existingVersion.String(), newVersion.String()))

	var downloadUrl string
	var checksum string
	if util.IsMacOS() {
		if util.IsArm64() {
			downloadUrl = latestVersion.MacArm64DownloadUrl
			checksum = latestVersion.MacArm64Checksum
		} else {
			downloadUrl = latestVersion.MacAmd64DownloadUrl
			checksum = latestVersion.MacAmd64Checksum
		}
	}
	if util.IsWindows() {
		downloadUrl = latestVersion.WindowsDownloadUrl
		checksum = latestVersion.WindowsChecksum
	}
	if util.IsLinux() {
		if util.IsArm64() {
			downloadUrl = latestVersion.LinuxArm64DownloadUrl
			checksum = latestVersion.LinuxArm64Checksum
		} else {
			downloadUrl = latestVersion.LinuxDownloadUrl
			checksum = latestVersion.LinuxChecksum
		}
	}
	if downloadUrl == "" {
		util.GetLogger().Error(ctx, "no download url found")
		return UpdateInfo{
			Status:      UpdateStatusError,
			UpdateError: errors.New("no download url found"),
		}
	}

	info.DownloadUrl = downloadUrl
	info.Checksum = checksum
	info.Status = UpdateStatusAvailable
	info.HasUpdate = true
	return info
}

func manifestURLForReleaseChannel(releaseChannel setting.ReleaseChannel) string {
	if url := automationManifestURL(); url != "" {
		return url
	}
	switch setting.NormalizeReleaseChannel(string(releaseChannel)) {
	case setting.ReleaseChannelBeta:
		return betaVersionManifestUrl
	default:
		return stableVersionManifestUrl
	}
}

// getUpdateChannelVersions reads both channel manifests while keeping stable protected from prerelease manifests.
// Only the preview copy is refreshed so opening the plugin cannot start or overwrite a download.
func getUpdateChannelVersions(ctx context.Context, preview *UpdateInfo, fetchManifest versionManifestFetcher) []UpdateChannelVersion {
	channels := []setting.ReleaseChannel{setting.ReleaseChannelStable, setting.ReleaseChannelBeta}
	versions := make([]UpdateChannelVersion, 0, len(channels))
	for _, releaseChannel := range channels {
		normalizedChannel := setting.NormalizeReleaseChannel(string(releaseChannel))
		channelVersion := UpdateChannelVersion{Channel: string(normalizedChannel)}
		manifest, err := fetchManifest(ctx, normalizedChannel)
		if err != nil {
			channelVersion.Error = err.Error()
			versions = append(versions, channelVersion)
			continue
		}

		latestVersion, parseErr := semver.NewVersion(manifest.Version)
		if parseErr != nil {
			channelVersion.Error = fmt.Sprintf("failed to parse latest version: %s", parseErr.Error())
			versions = append(versions, channelVersion)
			continue
		}

		if normalizedChannel == setting.ReleaseChannelStable && latestVersion.Prerelease() != "" {
			channelVersion.Error = fmt.Sprintf("stable update channel ignored prerelease manifest version: %s", latestVersion.String())
			versions = append(versions, channelVersion)
			continue
		}

		if preview != nil && preview.ManifestFetchFailed && preview.ReleaseChannel == channelVersion.Channel {
			*preview = buildUpdateInfoFromManifest(ctx, CURRENT_VERSION, normalizedChannel, manifest)
		}
		channelVersion.LatestVersion = latestVersion.String()
		versions = append(versions, channelVersion)
	}
	return versions
}

// GetUpdatePreview reuses the channel lookup for the visible release channel only.
func GetUpdatePreview(ctx context.Context, channel setting.ReleaseChannel) (UpdateInfo, []UpdateChannelVersion) {
	info := GetUpdateInfo()
	if info.ReleaseChannel != string(channel) {
		return info, GetUpdateChannelVersions(ctx)
	}
	if ManagedUpdateCommand() != "" || network.IsOffline() {
		return info, nil
	}
	wasManifestFetchFailed := info.ManifestFetchFailed
	versions := getUpdateChannelVersions(ctx, &info, getLatestVersion)
	if wasManifestFetchFailed && !info.ManifestFetchFailed {
		recoverManifestFetchFailure(info)
	}
	return info, versions
}

// GetUpdateChannelVersions returns the latest manifest version for each update channel.
func GetUpdateChannelVersions(ctx context.Context) []UpdateChannelVersion {
	if ManagedUpdateCommand() != "" || network.IsOffline() {
		return nil
	}
	return getUpdateChannelVersions(ctx, nil, getLatestVersion)
}

func getLatestVersion(ctx context.Context, releaseChannel setting.ReleaseChannel) (VersionManifest, error) {
	manifestCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	body, err := util.HttpGet(manifestCtx, manifestURLForReleaseChannel(releaseChannel))
	if err != nil {
		return VersionManifest{}, fmt.Errorf("failed to download version manifest file: %w", err)
	}

	var manifest VersionManifest
	if unmarshalErr := json.Unmarshal(body, &manifest); unmarshalErr != nil {
		return VersionManifest{}, fmt.Errorf("failed to unmarshal version manifest: %w", unmarshalErr)
	}

	return manifest, nil
}

func GetUpdateInfo() UpdateInfo {
	if ManagedUpdateCommand() != "" {
		return UpdateInfo{CurrentVersion: CURRENT_VERSION, Status: UpdateStatusNone}
	}
	return getCurrentUpdateInfo()
}

// ManagedUpdateCommand returns the package-manager command when Wox cannot
// apply its own updates.
func ManagedUpdateCommand() string {
	if util.IsHomebrewAppImage() {
		return "brew upgrade --cask wox"
	}
	return ""
}

func downloadUpdate(ctx context.Context, snapshot UpdateInfo, callback UpdateInfoCallback) {
	if snapshot.DownloadUrl == "" {
		util.GetLogger().Error(ctx, "no download URL provided")
		return
	}

	if snapshot.Checksum == "" {
		util.GetLogger().Error(ctx, "no checksum provided")
		return
	}

	// Check if the same version has already been downloaded
	fileName := fmt.Sprintf("wox-%s", snapshot.LatestVersion)
	if util.IsWindows() {
		fileName += ".exe"
	} else if util.IsMacOS() {
		fileName += ".dmg"
	}
	downloadPath := filepath.Join(util.GetLocation().GetUpdatesDirectory(), fileName)

	// If file already exists, verify checksum
	if _, err := os.Stat(downloadPath); err == nil {
		util.GetLogger().Info(ctx, "found existing downloaded update, verifying checksum")
		fileChecksum, checksumErr := calculateFileChecksum(downloadPath)
		if checksumErr == nil && fileChecksum == snapshot.Checksum {
			// Checksum matches, mark as ready to install
			info, applied := updateDownloadState(snapshot, func(current *UpdateInfo) {
				current.Status = UpdateStatusReady
				current.DownloadedPath = downloadPath
			})
			if !applied {
				util.GetLogger().Info(ctx, "update target changed before marking existing update ready, skipping")
				return
			}
			util.GetLogger().Info(ctx, "existing update verified and ready to install")
			if callback != nil {
				callback(info)
			}
			return
		} else {
			// Checksum doesn't match or verification failed, delete file and download again
			util.GetLogger().Info(ctx, "existing update invalid or corrupted, will download again")
			os.Remove(downloadPath)
		}
	}

	info, applied := updateDownloadState(snapshot, func(current *UpdateInfo) {
		current.Status = UpdateStatusDownloading
	})
	if !applied {
		util.GetLogger().Info(ctx, "update target changed before starting download, skipping")
		return
	}
	if callback != nil {
		callback(info)
	}

	util.Go(ctx, "download-update", func() {
		util.GetLogger().Info(ctx, fmt.Sprintf("downloading update to %s", diagnostic.PathKind(downloadPath)))
		err := util.HttpDownload(ctx, snapshot.DownloadUrl, downloadPath)
		if err != nil {
			updated, applied := updateDownloadState(snapshot, func(current *UpdateInfo) {
				current.Status = UpdateStatusError
				current.UpdateError = fmt.Errorf("failed to download update: %w", err)
			})
			if !applied {
				util.GetLogger().Info(ctx, "update target changed during failed download, ignoring stale error")
				return
			}
			util.GetLogger().Error(ctx, fmt.Sprintf("failed to download update: %s", diagnostic.ErrorKind(err)))
			if callback != nil {
				callback(updated)
			}
			return
		}

		util.GetLogger().Info(ctx, "verifying checksum")
		fileChecksum, checksumErr := calculateFileChecksum(downloadPath)
		if checksumErr != nil {
			updated, applied := updateDownloadState(snapshot, func(current *UpdateInfo) {
				current.Status = UpdateStatusError
				current.UpdateError = fmt.Errorf("failed to calculate checksum: %w", checksumErr)
			})
			if !applied {
				util.GetLogger().Info(ctx, "update target changed during checksum failure, ignoring stale error")
				return
			}
			if callback != nil {
				callback(updated)
			}
			return
		}
		if fileChecksum != snapshot.Checksum {
			// Remove the invalid file
			os.Remove(downloadPath)
			updated, applied := updateDownloadState(snapshot, func(current *UpdateInfo) {
				current.Status = UpdateStatusError
				current.UpdateError = fmt.Errorf("checksum verification failed: expected %s, got %s", snapshot.Checksum, fileChecksum)
			})
			if !applied {
				util.GetLogger().Info(ctx, "update target changed during checksum mismatch, ignoring stale error")
				return
			}
			if callback != nil {
				callback(updated)
			}
			return
		}
		util.GetLogger().Info(ctx, "checksum verification passed")

		updated, applied := updateDownloadState(snapshot, func(current *UpdateInfo) {
			current.Status = UpdateStatusReady
			current.DownloadedPath = downloadPath
		})
		if !applied {
			util.GetLogger().Info(ctx, "update target changed after download completed, ignoring stale ready state")
			return
		}
		if callback != nil {
			callback(updated)
		}

		util.GetLogger().Info(ctx, "update downloaded and ready to install")
	})
}

// ApplyUpdate applies the downloaded update
// This should be called when the user confirms they want to update
func ApplyUpdate(ctx context.Context, progress ApplyUpdateProgressCallback) error {
	if command := ManagedUpdateCommand(); command != "" {
		return fmt.Errorf("run %s to update Wox", command)
	}
	util.GetLogger().Info(ctx, "start applying update")

	info := getCurrentUpdateInfo()
	if info.Status != UpdateStatusReady || info.DownloadedPath == "" {
		return errors.New("no update ready to apply")
	}
	newPath := info.DownloadedPath

	reportApplyProgress(progress, ApplyUpdateStagePreparing)

	// Get the current executable path (AppImage-aware on Linux)
	oldPath, err := getExecutablePath()
	if err != nil {
		return fmt.Errorf("failed to get current executable path: %w", err)
	}

	util.GetLogger().Info(ctx, fmt.Sprintf("applying update from %s to %s", diagnostic.PathKind(oldPath), diagnostic.PathKind(newPath)))
	apllyErr := applyUpdaterInstance.ApplyUpdate(ctx, os.Getpid(), oldPath, newPath, progress)
	if apllyErr != nil {
		util.GetLogger().Error(ctx, fmt.Sprintf("failed to apply update: %s", diagnostic.ErrorKind(apllyErr)))
		return apllyErr
	}

	return nil
}

func reportApplyProgress(callback ApplyUpdateProgressCallback, stage ApplyUpdateStage) {
	if callback == nil {
		return
	}
	callback(stage)
}

// calculateFileChecksum calculates the MD5 checksum of a file
func calculateFileChecksum(filePath string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", fmt.Errorf("failed to open file for checksum calculation: %w", err)
	}
	defer file.Close()

	hash := md5.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", fmt.Errorf("failed to calculate checksum: %w", err)
	}

	return hex.EncodeToString(hash.Sum(nil)), nil
}
