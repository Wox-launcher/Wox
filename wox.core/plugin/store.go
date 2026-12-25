package plugin

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strings"
	"sync"
	"time"
	"wox/cloudsync"
	"wox/common"
	"wox/common/widget"
	"wox/database"
	"wox/i18n"
	"wox/network"
	"wox/setting"
	"wox/util"
	"wox/util/diagnostic"
	"wox/util/trash"

	"github.com/Masterminds/semver/v3"
	"github.com/samber/lo"
)

const pluginDownloadTimeout = 2 * time.Minute
const storeCatalogCacheTTL = 5 * time.Minute

// OfficialPluginStoreID is the built-in plugin catalog. Settings lists it above other stores.
const OfficialPluginStoreID = "wox"

type storeManifest struct {
	Name string
	Url  string
}

// StorePluginWidget is a lightweight widget summary published in store-plugin.json
// so catalogs can filter widget-capable plugins and preview widgets before install.
type StorePluginWidget struct {
	Id          string
	Name        string          // supported i18n
	Description string          `json:",omitempty"` // supported i18n
	Template    widget.Template `json:",omitempty"`
	SupportedOS []string        `json:",omitempty"`
}

type StorePluginManifest struct {
	Id             string
	Name           string // supported i18n
	Author         string
	Version        string
	MinWoxVersion  string
	Runtime        Runtime
	Description    string // supported i18n
	IconUrl        string
	IconEmoji      string
	Website        string
	DownloadUrl    string
	ScreenshotUrls []string
	SupportedOS    []string
	DateCreated    string
	DateUpdated    string
	StarCount      *int
	DownloadCount  *int
	// Show the default keywords before installation. Installed plugins use their configured keywords.
	TriggerKeywords []string `json:",omitempty"`
	// Permissions mirrors plugin.json so users can review them before installing.
	Permissions *MetadataPermissions `json:",omitempty"`
	// Widgets mirrors plugin.json widget summaries so catalogs can filter and preview them before installing.
	Widgets []StorePluginWidget `json:",omitempty"`
	// Store is the catalog that published this manifest. It is assigned while
	// catalogs are merged and is not part of the downloaded JSON.
	Store string `json:"-"`

	// I18n holds inline translations for the store manifest.
	// Map structure: langCode -> key -> translatedValue
	// Example: {"en_US": {"plugin_name": "Hello"}, "zh_CN": {"plugin_name": "你好"}}
	I18n map[string]map[string]string
}

func (m StorePluginManifest) translate(ctx context.Context, text string) string {
	if !strings.HasPrefix(text, "i18n:") {
		return text
	}

	return i18n.GetI18nManager().TranslateI18nMap(ctx, text, m.I18n)
}

func (m StorePluginManifest) translateWithLang(text string, langCode i18n.LangCode) string {
	if !strings.HasPrefix(text, "i18n:") {
		return text
	}

	key := strings.TrimPrefix(text, "i18n:")
	if langMap, ok := m.I18n[string(langCode)]; ok {
		if translated, ok := langMap[key]; ok {
			return translated
		}
	}

	return text
}

func (m StorePluginManifest) GetName(ctx context.Context) string {
	return m.translate(ctx, m.Name)
}

func (m StorePluginManifest) GetNameEn(_ context.Context) string {
	return m.translateEn(m.Name)
}

func (m StorePluginManifest) GetDescription(ctx context.Context) string {
	return m.translate(ctx, m.Description)
}

func (m StorePluginManifest) GetDescriptionEn(_ context.Context) string {
	return m.translateEn(m.Description)
}

func (m StorePluginManifest) translateEn(text string) string {
	if !strings.HasPrefix(text, "i18n:") {
		return text
	}

	translated := m.translateWithLang(text, i18n.LangCodeEnUs)
	if translated != text {
		return translated
	}

	return i18n.GetI18nManager().TranslateWoxEnUs(context.Background(), text)
}

func (m StorePluginManifest) GetNameEnUs() string {
	return m.translateWithLang(m.Name, i18n.LangCodeEnUs)
}

func (m StorePluginManifest) GetDescriptionEnUs() string {
	return m.translateWithLang(m.Description, i18n.LangCodeEnUs)
}

// WidgetDeclarations returns this platform's published widgets with localized names and descriptions.
func (m StorePluginManifest) WidgetDeclarations(ctx context.Context) []widget.Declaration {
	if len(m.Widgets) == 0 {
		return nil
	}
	widgets := make([]widget.Declaration, 0, len(m.Widgets))
	for _, w := range m.Widgets {
		if len(w.SupportedOS) > 0 && !IsAnySupportedInCurrentOS(w.SupportedOS) {
			continue
		}
		widgets = append(widgets, widget.Declaration{
			Id:          w.Id,
			Name:        common.I18nString(m.translate(ctx, w.Name)),
			Description: common.I18nString(m.translate(ctx, w.Description)),
			Template:    w.Template,
			SupportedOS: w.SupportedOS,
		})
	}
	return widgets
}

func IsVersionUpgradable(installedVersion string, availableVersion string) bool {
	installed, installedErr := semver.NewVersion(installedVersion)
	available, availableErr := semver.NewVersion(availableVersion)
	if installedErr != nil || availableErr != nil || installed == nil || available == nil {
		return false
	}

	return available.GreaterThan(installed)
}

// ensureStorePluginRuntimeReady checks the interpreter before download/load.
// Script plugins do not start a persistent host, so they reuse the Python/Node
// version floor instead of the always-ready script host status.
func ensureStorePluginRuntimeReady(ctx context.Context, manifest StorePluginManifest) error {
	if manifest.Runtime == PLUGIN_RUNTIME_SCRIPT {
		return EnsureScriptInterpreterReady(ctx, manifest.DownloadUrl)
	}
	return GetPluginManager().EnsureHostStarted(ctx, manifest.Runtime)
}

var storeInstance *Store
var storeOnce sync.Once

var (
	// ErrAutoUpgradeUnsupportedRuntime indicates the plugin or update is not a sandboxed WASM plugin.
	ErrAutoUpgradeUnsupportedRuntime = errors.New("auto upgrade only supports sandboxed WASM plugins")
	// ErrAutoUpgradeRequiresPermissionReview indicates the update requests new permissions and needs manual confirmation.
	ErrAutoUpgradeRequiresPermissionReview = errors.New("auto upgrade skipped: plugin requires permission review")
	// ErrAutoUpgradeSkipped indicates the plugin is not eligible for auto-upgrade (missing, disabled, dev, system, or up to date).
	ErrAutoUpgradeSkipped = errors.New("auto upgrade skipped")
)

type Store struct {
	manifestMu            sync.RWMutex
	pluginManifests       []StorePluginManifest
	lastManifestSignature string // to avoid notifying UI reload if no changes
	manifestListenersMu   sync.Mutex
	manifestListeners     []func(ctx context.Context)

	catalogCacheMu      sync.Mutex
	allCatalogManifests []StorePluginManifest
	allCatalogFetchedAt time.Time

	// installMu serializes install and uninstall operations so that concurrent
	// invocations (e.g. the user quickly installs two plugins in a row) cannot
	// interleave their file-system and plugin-manager mutations, which previously
	// caused loading-indicator flicker and potential data corruption.
	installMu sync.Mutex
}

func GetStoreManager() *Store {
	storeOnce.Do(func() {
		storeInstance = &Store{}
	})
	return storeInstance
}

func (s *Store) getStoreManifests(ctx context.Context) []storeManifest {
	if url := automationStoreManifestURL(); url != "" {
		return []storeManifest{{Name: "Wox Smoke Plugin Store", Url: url}}
	}
	return []storeManifest{
		{
			Name: "Wox Official Plugin Store",
			Url:  "https://raw.githubusercontent.com/Wox-launcher/Wox/master/store-plugin.json",
		},
	}
}

// get plugin manifests from plugin stores, and update in the background every 10 minutes
func (s *Store) Start(ctx context.Context) {
	s.setPluginManifests(ctx, s.GetStorePluginManifests(ctx))

	util.Go(ctx, "load store plugins immediately", func() {
		pluginManifests := s.GetStorePluginManifests(util.NewTraceContext())
		if len(pluginManifests) > 0 {
			s.setPluginManifests(util.NewTraceContext(), pluginManifests)
		}
	})

	util.Go(ctx, "load store plugins", func() {
		for range time.NewTicker(time.Minute * 10).C {
			traceCtx := util.NewTraceContext()
			pluginManifests := s.GetStorePluginManifests(traceCtx)
			if len(pluginManifests) > 0 {
				s.setPluginManifests(traceCtx, pluginManifests)
			}
		}
	})
}

// OnManifestsUpdated registers a callback invoked whenever store manifests change.
func (s *Store) OnManifestsUpdated(callback func(ctx context.Context)) {
	if callback == nil {
		return
	}
	s.manifestListenersMu.Lock()
	s.manifestListeners = append(s.manifestListeners, callback)
	s.manifestListenersMu.Unlock()
}

func (s *Store) setPluginManifests(ctx context.Context, manifests []StorePluginManifest) {
	signature := s.buildManifestSignature(manifests)
	s.manifestMu.Lock()
	s.pluginManifests = manifests
	if signature == s.lastManifestSignature {
		s.manifestMu.Unlock()
		return
	}
	s.lastManifestSignature = signature
	s.manifestMu.Unlock()

	reloadSettingPlugins(ctx)
	if len(manifests) == 0 {
		return
	}
	s.manifestListenersMu.Lock()
	listeners := append([]func(ctx context.Context){}, s.manifestListeners...)
	s.manifestListenersMu.Unlock()
	for _, listener := range listeners {
		listener(ctx)
	}
}

func (s *Store) buildManifestSignature(manifests []StorePluginManifest) string {
	items := make([]string, 0, len(manifests))
	for _, m := range manifests {
		items = append(items, fmt.Sprintf("%s@%s:%s:%s:%s:%s:%s:%s:%q", m.Id, m.Version, storeStatSignature(m.StarCount), storeStatSignature(m.DownloadCount), m.DateUpdated, storeWidgetsSignature(m.Widgets), m.IconUrl, m.IconEmoji, m.TriggerKeywords))
	}
	sort.Strings(items)
	return strings.Join(items, ";")
}

// storeWidgetsSignature ensures Settings reloads when a store entry adds, removes, or updates widgets.
func storeWidgetsSignature(widgets []StorePluginWidget) string {
	if len(widgets) == 0 {
		return ""
	}
	parts := make([]string, 0, len(widgets))
	for _, w := range widgets {
		parts = append(parts, fmt.Sprintf("%s|%s|%s|%s|%s", w.Id, w.Name, w.Description, w.Template, strings.Join(w.SupportedOS, ",")))
	}
	return strings.Join(parts, ",")
}

// storeStatSignature distinguishes missing statistics from a known zero.
func storeStatSignature(value *int) string {
	if value == nil {
		return "unknown"
	}
	return fmt.Sprint(*value)
}

func (s *Store) GetStorePluginManifests(ctx context.Context) []StorePluginManifest {
	if network.IsOffline() {
		return nil
	}
	var storePluginManifests []StorePluginManifest

	for _, store := range s.getStoreManifests(ctx) {
		pluginManifest, manifestErr := s.GetStorePluginManifest(ctx, store)
		if manifestErr != nil {
			logger.Error(ctx, fmt.Sprintf("failed to fetch plugin manifest: %s", diagnostic.ErrorKind(manifestErr)))
			continue
		}

		for _, manifest := range pluginManifest {
			existingManifest, found := lo.Find(s.cachedManifests(), func(m StorePluginManifest) bool {
				return manifest.Id == m.Id
			})
			if found {
				existingVersion, existingErr := semver.NewVersion(existingManifest.Version)
				currentVersion, currentErr := semver.NewVersion(manifest.Version)
				if existingErr == nil && currentErr == nil {
					if existingVersion.GreaterThan(currentVersion) {
						manifest = existingManifest
					}
				}
			}

			if !IsAnySupportedInCurrentOS(manifest.SupportedOS) {
				continue
			}
			if manifest.Store == "" {
				manifest.Store = OfficialPluginStoreID
			}

			storePluginManifests = append(storePluginManifests, manifest)
		}
	}

	// A catalog row for another operating system must not reach the settings list.
	storePluginManifests = selectCurrentOSManifests(storePluginManifests)

	logger.Info(ctx, fmt.Sprintf("found %d plugins from stores", len(storePluginManifests)))
	return storePluginManifests
}

// selectCurrentOSManifests keeps plugins this machine can run.
func selectCurrentOSManifests(manifests []StorePluginManifest) []StorePluginManifest {
	filtered := make([]StorePluginManifest, 0, len(manifests))
	for _, manifest := range manifests {
		if IsAnySupportedInCurrentOS(manifest.SupportedOS) {
			filtered = append(filtered, manifest)
		}
	}
	return filtered
}

func (s *Store) GetStorePluginManifest(ctx context.Context, store storeManifest) ([]StorePluginManifest, error) {
	logger.Info(ctx, "fetching plugin manifest")

	response, getErr := util.HttpGet(ctx, store.Url)
	if getErr != nil {
		return nil, getErr
	}

	var storePluginManifests []StorePluginManifest
	unmarshalErr := json.Unmarshal(response, &storePluginManifests)
	if unmarshalErr != nil {
		return nil, unmarshalErr
	}

	for i := range storePluginManifests {
		if IsSupportedRuntime(string(storePluginManifests[i].Runtime)) {
			storePluginManifests[i].Runtime = ConvertToRuntime(string(storePluginManifests[i].Runtime))
		}
	}

	return storePluginManifests, nil
}

// cachedManifests returns a published immutable slice so callers never hold a lock during I/O.
func (s *Store) cachedManifests() []StorePluginManifest {
	s.manifestMu.RLock()
	defer s.manifestMu.RUnlock()
	return s.pluginManifests
}

func (s *Store) GetStorePluginManifestById(ctx context.Context, id string) (StorePluginManifest, error) {
	manifest, found := lo.Find(s.cachedManifests(), func(manifest StorePluginManifest) bool {
		return manifest.Id == id
	})
	if found {
		return manifest, nil
	}

	return StorePluginManifest{}, fmt.Errorf("plugin %s not found", id)
}

// QueueInstalledPluginsForSync seeds current store-installed plugins into the oplog.
func (s *Store) QueueInstalledPluginsForSync(ctx context.Context) {
	for _, instance := range GetPluginManager().GetPluginInstances() {
		if instance.IsSystemPlugin || s.isCloudSyncDisabled(ctx, instance.Metadata.Id) {
			continue
		}
		manifest, ok := s.findSyncableStoreManifest(ctx, instance.Metadata.Id)
		if !ok {
			logger.Warn(ctx, "skipped unavailable installed plugin manifest")
			continue
		}
		s.logInstalledPluginUpsert(ctx, manifest)
	}
}

// ResolveStorePluginManifest resolves a plugin manifest strictly from the configured official store catalogs.
func (s *Store) ResolveStorePluginManifest(ctx context.Context, pluginID string) (StorePluginManifest, bool, error) {
	if manifest, err := s.GetStorePluginManifestById(ctx, pluginID); err == nil {
		return manifest, true, nil
	}
	if network.IsOffline() {
		return StorePluginManifest{}, false, fmt.Errorf("plugin catalog offline")
	}
	s.catalogCacheMu.Lock()
	if s.allCatalogManifests != nil && time.Since(s.allCatalogFetchedAt) < storeCatalogCacheTTL {
		cached := s.allCatalogManifests
		s.catalogCacheMu.Unlock()
		if manifest, ok := lo.Find(cached, func(item StorePluginManifest) bool { return item.Id == pluginID }); ok {
			return manifest, true, nil
		}
		return StorePluginManifest{}, false, nil
	}
	s.catalogCacheMu.Unlock()

	var all []StorePluginManifest
	for _, store := range s.getStoreManifests(ctx) {
		manifests, err := s.GetStorePluginManifest(ctx, store)
		if err != nil {
			return StorePluginManifest{}, false, err
		}
		for _, manifest := range manifests {
			if manifest.Store == "" {
				manifest.Store = OfficialPluginStoreID
			}
			all = append(all, manifest)
		}
	}
	s.catalogCacheMu.Lock()
	s.allCatalogManifests = all
	s.allCatalogFetchedAt = time.Now()
	s.catalogCacheMu.Unlock()

	if manifest, ok := lo.Find(all, func(item StorePluginManifest) bool { return item.Id == pluginID }); ok {
		return manifest, true, nil
	}
	return StorePluginManifest{}, false, nil
}

// findSyncableStoreManifest resolves the downloadable store manifest required
// to reproduce a plugin install on another device.
func (s *Store) findSyncableStoreManifest(ctx context.Context, pluginID string) (StorePluginManifest, bool) {
	if manifest, err := s.GetStorePluginManifestById(ctx, pluginID); err == nil {
		return manifest, true
	}

	manifests := s.GetStorePluginManifests(ctx)
	if len(manifests) > 0 {
		s.setPluginManifests(ctx, manifests)
	}
	manifest, found := lo.Find(manifests, func(item StorePluginManifest) bool {
		return item.Id == pluginID
	})
	return manifest, found
}

// logInstalledPluginUpsert records successful user-triggered plugin installs
// without failing the already-completed install if oplog writing fails.
func (s *Store) logInstalledPluginUpsert(ctx context.Context, manifest StorePluginManifest) {
	if s.isCloudSyncDisabled(ctx, manifest.Id) {
		return
	}
	manifestJSON, err := json.Marshal(manifest)
	if err != nil {
		logger.Warn(ctx, fmt.Sprintf("failed to encode installed plugin sync record: %s", diagnostic.ErrorKind(err)))
		return
	}
	value := cloudsync.InstalledPluginValue{
		ID:       manifest.Id,
		Version:  manifest.Version,
		Source:   cloudsync.InstallSyncSourceStore,
		Manifest: manifestJSON,
	}
	if err := cloudsync.LogInstalledPluginUpsert(ctx, value); err != nil {
		logger.Warn(ctx, fmt.Sprintf("failed to log installed plugin sync record: %s", diagnostic.ErrorKind(err)))
	}
}

// logInstalledPluginDelete records successful user-triggered plugin uninstalls
// without failing the already-completed uninstall if oplog writing fails.
func (s *Store) logInstalledPluginDelete(ctx context.Context, pluginID string) {
	if s.isCloudSyncDisabled(ctx, pluginID) {
		return
	}
	if err := cloudsync.LogInstalledPluginDelete(ctx, pluginID); err != nil {
		logger.Warn(ctx, fmt.Sprintf("failed to log plugin removal: %s", diagnostic.ErrorKind(err)))
	}
}

// isCloudSyncDisabled keeps plugin install-list sync aligned with plugin
// setting sync exclusions.
func (s *Store) isCloudSyncDisabled(ctx context.Context, pluginID string) bool {
	if setting.GetSettingManager() == nil {
		return false
	}
	woxSetting := setting.GetSettingManager().GetWoxSetting(ctx)
	if woxSetting == nil {
		return false
	}
	return lo.Contains(woxSetting.CloudSyncDisabledPlugins.Get(), pluginID)
}

// reloadSettingPlugins tolerates early restore flows before plugin manager UI
// has been attached.
func reloadSettingPlugins(ctx context.Context) {
	sharedUI := GetPluginManager().GetUI()
	if sharedUI == nil {
		return
	}
	sharedUI.ReloadSettingPlugins(ctx)
}

func (s *Store) Search(ctx context.Context, keyword string) []StorePluginManifest {
	return lo.Filter(s.cachedManifests(), func(manifest StorePluginManifest, _ int) bool {
		if !IsAnySupportedInCurrentOS(manifest.SupportedOS) {
			return false
		}

		if keyword == "" {
			return true
		}

		return IsStringMatch(ctx, manifest.GetName(ctx), keyword) ||
			IsStringMatch(ctx, manifest.GetDescription(ctx), keyword) ||
			IsStringMatch(ctx, manifest.GetNameEnUs(), keyword) ||
			IsStringMatch(ctx, manifest.GetDescriptionEnUs(), keyword) ||
			strings.EqualFold(manifest.Id, keyword)
	})
}

// InstallProgressCallback is called during plugin installation to report progress
// message: progress message (e.g., "Downloading: 50%", "Extracting files...", "Loading plugin...")
type InstallProgressCallback func(message string)

// UninstallProgressCallback is called during plugin uninstall to report progress
// message: progress message (e.g., "Removing plugin...", "Cleaning settings...", "Unloading plugin...")
type UninstallProgressCallback func(message string)

func (s *Store) Install(ctx context.Context, manifest StorePluginManifest) error {
	return s.InstallWithProgress(ctx, manifest, nil)
}

// InstallLocal installs a plugin without writing cloud-sync install oplogs.
func (s *Store) InstallLocal(ctx context.Context, manifest StorePluginManifest) error {
	return s.installWithProgress(ctx, manifest, nil, false)
}

func (s *Store) InstallWithProgress(ctx context.Context, manifest StorePluginManifest, progressCallback InstallProgressCallback) error {
	return s.installWithProgress(ctx, manifest, progressCallback, true)
}

func checkNewerVersionInstalled(ctx context.Context, manifest StorePluginManifest) (*Instance, error) {
	installedPlugin, exist := lo.Find(GetPluginManager().GetPluginInstances(), func(item *Instance) bool {
		return item.Metadata.Id == manifest.Id
	})
	if exist {
		logger.Info(ctx, "found installed plugin")
		installedVersion, installedErr := semver.NewVersion(installedPlugin.Metadata.Version)
		currentVersion, currentErr := semver.NewVersion(manifest.Version)
		if installedErr == nil && currentErr == nil {
			if installedVersion.GreaterThan(currentVersion) {
				logger.Info(ctx, "skipped already installed version")
				return nil, fmt.Errorf("skip %s(%s) from %s store, because it's already installed(%s)", manifest.GetName(ctx), manifest.Version, manifest.GetName(ctx), installedPlugin.Metadata.Version)
			}
		}
	}
	return installedPlugin, nil
}

// installWithProgress keeps local restore and user-triggered installs on the
// same file/runtime path while controlling whether the result is synced.
func (s *Store) installWithProgress(ctx context.Context, manifest StorePluginManifest, progressCallback InstallProgressCallback, syncInstall bool) error {
	if err := ensureThirdPartyPluginsEnabled(ctx); err != nil {
		return err
	}
	// Serialize all install/uninstall operations. Without this lock, a user
	// installing two plugins in quick succession causes the operations to race:
	// both may try to unload/reload the same runtime host, write to overlapping
	// directories, or toggle loading state concurrently — producing the
	// "loading number alternate abnormally" symptom reported in issue #4401.

	if !IsSupportedRuntime(string(manifest.Runtime)) {
		return fmt.Errorf("plugin runtime %s is not available", manifest.Runtime)
	}

	logger.Info(ctx, "installing plugin")

	// Store installs should reject incompatible manifests before runtime startup
	// or download work. The previous flow kept MinWoxVersion as display metadata
	// only, which allowed users to install plugins that this Wox build cannot run.
	if err := ensureWoxVersionSupported(manifest.GetName(ctx), manifest.MinWoxVersion); err != nil {
		logger.Error(ctx, fmt.Sprintf("plugin install failed: %s", diagnostic.ErrorKind(err)))
		return err
	}
	if err := ValidateStorePluginManifest(manifest); err != nil {
		logger.Error(ctx, fmt.Sprintf("plugin install failed: %s", diagnostic.ErrorKind(err)))
		return err
	}
	kind, classifyErr := ClassifyPluginArtifact(manifest.Runtime, manifest.DownloadUrl)
	if classifyErr != nil {
		logger.Error(ctx, fmt.Sprintf("plugin install classification failed: %s", diagnostic.ErrorKind(classifyErr)))
		return classifyErr
	}

	if !syncInstall {
		if err := s.lockReviewedInstall(ctx, manifest, common.WoxImage{}, false); err != nil {
			return err
		}
		defer s.installMu.Unlock()
		if err := ensureStorePluginRuntimeReady(ctx, manifest); err != nil {
			logger.Error(ctx, fmt.Sprintf("plugin runtime preparation failed: %s", diagnostic.ErrorKind(err)))
			return fmt.Errorf("failed to prepare %s runtime for plugin %s(%s): %w", manifest.Runtime, manifest.GetName(ctx), manifest.Version, err)
		}
		installedPlugin, err := checkNewerVersionInstalled(ctx, manifest)
		if err != nil {
			return err
		}
		if err := s.installStagedArtifact(ctx, installedPlugin, manifest, kind, "", progressCallback, false); err != nil {
			return err
		}
		reloadSettingPlugins(ctx)
		return nil
	}

	if _, err := checkNewerVersionInstalled(ctx, manifest); err != nil {
		return err
	}
	prepared, err := s.stagePluginArtifact(ctx, manifest, kind, "", progressCallback)
	if err != nil {
		return err
	}
	defer prepared.cleanup()

	var stagedIcon common.WoxImage
	if strings.TrimSpace(manifest.IconUrl) == "" && kind == PluginArtifactPackage {
		if candidate := prepared.metadata.GetIconOrDefault(prepared.stagedPath, common.WoxImage{}); candidate.ImageData != "" {
			stagedIcon = candidate
		}
	}
	if err := func() error {
		processChoices, processReviewed, err := s.lockReviewedInstallWithMetadata(ctx, manifest, &prepared.metadata, stagedIcon, true)
		if err != nil {
			return err
		}
		defer s.installMu.Unlock()
		if err := ensureStorePluginRuntimeReady(ctx, manifest); err != nil {
			logger.Error(ctx, fmt.Sprintf("plugin runtime preparation failed: %s", diagnostic.ErrorKind(err)))
			return fmt.Errorf("failed to prepare %s runtime for plugin %s(%s): %w", manifest.Runtime, manifest.GetName(ctx), manifest.Version, err)
		}
		installedPlugin, err := checkNewerVersionInstalled(ctx, manifest)
		if err != nil {
			return err
		}
		if err := s.promotePreparedArtifact(ctx, installedPlugin, manifest, kind, prepared, progressCallback, true); err != nil {
			return err
		}
		if processReviewed {
			applyInstallProcessChoices(ctx, manifest.Id, processChoices)
		}
		reloadSettingPlugins(ctx)
		s.logInstalledPluginUpsert(ctx, manifest)
		if !processReviewed {
			util.Go(ctx, "review installed plugin permissions", func() { GetPluginManager().reviewInstalledProcess(context.WithoutCancel(ctx), manifest.Id) })
		}
		return nil
	}(); err != nil {
		return err
	}
	// Run outside installMu so SyncInstalledPlugin can acquire pullMu without lock-order inversion.
	syncInstalledPluginAfterInstall(ctx, manifest.Id)
	return nil
}

// AutoUpgrade silently upgrades an enabled sandboxed WASM plugin when the update
// requests no new permissions. It never prompts interactively, skips process
// permission review popups, and avoids writing duplicate cloud-sync oplogs.
func (s *Store) AutoUpgrade(ctx context.Context, manifest StorePluginManifest) error {
	if err := ensureThirdPartyPluginsEnabled(ctx); err != nil {
		return err
	}
	if network.IsOffline() {
		return network.ErrOffline
	}
	if ConvertToRuntime(string(manifest.Runtime)) != PLUGIN_RUNTIME_WASM {
		return ErrAutoUpgradeUnsupportedRuntime
	}
	if err := ensureWoxVersionSupported(manifest.GetName(ctx), manifest.MinWoxVersion); err != nil {
		return err
	}
	if err := ValidateStorePluginManifest(manifest); err != nil {
		return err
	}
	kind, classifyErr := ClassifyPluginArtifact(manifest.Runtime, manifest.DownloadUrl)
	if classifyErr != nil {
		return classifyErr
	}

	s.installMu.Lock()
	defer s.installMu.Unlock()

	installedPlugin := GetPluginManager().GetPluginInstanceById(manifest.Id)
	if installedPlugin == nil || installedPlugin.IsSystemPlugin || pluginInstanceDisabled(installedPlugin) {
		return ErrAutoUpgradeSkipped
	}
	if !installedPlugin.IsSandboxed() {
		return ErrAutoUpgradeUnsupportedRuntime
	}
	if !IsVersionUpgradable(installedPlugin.Metadata.Version, manifest.Version) {
		return ErrAutoUpgradeSkipped
	}
	if requiresAutoUpgradePermissionReview(installedPlugin, manifest) {
		return ErrAutoUpgradeRequiresPermissionReview
	}

	if err := ensureStorePluginRuntimeReady(ctx, manifest); err != nil {
		return fmt.Errorf("failed to prepare %s runtime for plugin %s(%s): %w", manifest.Runtime, manifest.GetName(ctx), manifest.Version, err)
	}
	if err := s.installStagedArtifact(ctx, installedPlugin, manifest, kind, "", nil, true); err != nil {
		return err
	}

	reloadSettingPlugins(ctx)
	return nil
}

// downloadPluginFile bounds store downloads so a stalled network request cannot block plugin operations indefinitely.
func downloadPluginFile(ctx context.Context, downloadURL string, dest string, timeout time.Duration, progressCallback func(downloaded int64, total int64)) error {
	downloadCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	err := util.HttpDownloadWithProgress(downloadCtx, downloadURL, dest, progressCallback)
	if err != nil {
		if removeErr := os.Remove(dest); removeErr != nil && !os.IsNotExist(removeErr) {
			logger.Warn(ctx, fmt.Sprintf("failed to remove incomplete plugin download %s: %s", diagnostic.PathKind(dest), diagnostic.ErrorKind(removeErr)))
		}
	}
	if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
		return fmt.Errorf("plugin download timed out after %s: %w", timeout, err)
	}
	return err
}

func (s *Store) ParsePluginManifestFromLocal(ctx context.Context, filePath string) (Metadata, error) {
	reader, err := zip.OpenReader(filePath)
	if err != nil {
		return Metadata{}, fmt.Errorf("failed to open wox plugin file: %s", err.Error())
	}
	defer reader.Close()

	var pluginMetadata Metadata
	for _, file := range reader.File {
		if file.Name != "plugin.json" {
			continue
		}

		rc, err := file.Open()
		if err != nil {
			return Metadata{}, fmt.Errorf("failed to read plugin.json: %s", err.Error())
		}
		defer rc.Close()

		bytes, err := io.ReadAll(rc)
		if err != nil {
			return Metadata{}, fmt.Errorf("failed to read plugin.json content: %s", err.Error())
		}

		err = json.Unmarshal(bytes, &pluginMetadata)
		if err != nil {
			return Metadata{}, fmt.Errorf("failed to parse plugin.json: %s", err.Error())
		}

		break
	}

	if pluginMetadata.Id == "" {
		return Metadata{}, fmt.Errorf("plugin.json not found or invalid")
	}
	if pluginMetadata.MinWoxVersion == "" {
		// Local packages created before MinWoxVersion was enforced should keep the
		// historical compatibility floor instead of failing with an empty version.
		pluginMetadata.MinWoxVersion = defaultMinWoxVersion
	}

	return pluginMetadata, nil
}

func (s *Store) InstallFromLocal(ctx context.Context, filePath string) error {
	return s.InstallFromLocalWithProgress(ctx, filePath, nil)
}

func (s *Store) InstallFromLocalWithProgress(ctx context.Context, filePath string, progressCallback InstallProgressCallback) error {
	if err := ensureThirdPartyPluginsNotDisabled(ctx); err != nil {
		return err
	}
	// Serialize local installs with remote installs and uninstalls for the same
	// reasons as InstallWithProgress (issue #4401).
	pluginMetadata, err := s.ParsePluginManifestFromLocal(ctx, filePath)
	if err != nil {
		return err
	}
	if err := ensureThirdPartyPluginRuntimeAllowed(ctx, ConvertToRuntime(pluginMetadata.Runtime)); err != nil {
		return err
	}

	// Check before unpacking so invalid or incompatible release packages cannot
	// replace an existing plugin or leave a partial install behind.
	if err := ensureWoxVersionSupported(pluginMetadata.GetName(ctx), pluginMetadata.MinWoxVersion); err != nil {
		logger.Error(ctx, fmt.Sprintf("local plugin installation failed: %s", diagnostic.ErrorKind(err)))
		return err
	}

	effective := pluginMetadata.effectivePermissions()
	manifest := StorePluginManifest{Id: pluginMetadata.Id, Name: pluginMetadata.GetName(ctx), Version: pluginMetadata.Version, Runtime: ConvertToRuntime(pluginMetadata.Runtime), Permissions: &effective}
	icon := ResolvePackageIcon(filePath, pluginMetadata.Icon, common.WoxImage{})
	prepared, err := s.stagePluginArtifact(ctx, manifest, PluginArtifactPackage, filePath, progressCallback)
	if err != nil {
		return err
	}
	defer prepared.cleanup()
	if resolvedName := prepared.metadata.GetName(ctx); resolvedName != "" {
		manifest.Name = resolvedName
	}

	if err := func() error {
		processChoices, processReviewed, err := s.lockReviewedInstallWithMetadata(ctx, manifest, &prepared.metadata, icon, true)
		if err != nil {
			return err
		}
		defer s.installMu.Unlock()
		if err := GetPluginManager().EnsureHostStarted(ctx, ConvertToRuntime(pluginMetadata.Runtime)); err != nil {
			logger.Error(ctx, fmt.Sprintf("local plugin runtime preparation failed: %s", diagnostic.ErrorKind(err)))
			return fmt.Errorf("failed to prepare %s runtime for local plugin %s(%s): %w", pluginMetadata.Runtime, pluginMetadata.GetName(ctx), pluginMetadata.Version, err)
		}

		old := GetPluginManager().GetPluginInstanceById(pluginMetadata.Id)
		if err := s.promotePreparedArtifact(ctx, old, manifest, PluginArtifactPackage, prepared, progressCallback, true); err != nil {
			return err
		}
		if processReviewed {
			applyInstallProcessChoices(ctx, manifest.Id, processChoices)
		}
		reloadSettingPlugins(ctx)
		if !processReviewed {
			util.Go(ctx, "review local plugin permissions", func() { GetPluginManager().reviewInstalledProcess(context.WithoutCancel(ctx), manifest.Id) })
		}
		return nil
	}(); err != nil {
		return err
	}
	// Run outside installMu so parked/cloud settings apply immediately without lock-order inversion.
	syncInstalledPluginAfterInstall(ctx, pluginMetadata.Id)
	return nil
}

// syncInstalledPluginAfterInstall replays parked local retries and falls back to the cloud plugin snapshot
// so manually installed plugins have their synced settings immediately available.
func syncInstalledPluginAfterInstall(ctx context.Context, pluginID string) {
	svc := cloudsync.GetService()
	if svc == nil || svc.Manager == nil || strings.TrimSpace(pluginID) == "" {
		return
	}
	syncCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	applied, err := svc.Manager.SyncInstalledPlugin(syncCtx, pluginID)
	if err != nil {
		logger.Warn(ctx, fmt.Sprintf("post-install plugin sync failed for %s: %s", pluginID, diagnostic.ErrorKind(err)))
		return
	}
	if applied > 0 {
		reloadSettingPlugins(ctx)
	}
}

func (s *Store) Uninstall(ctx context.Context, plugin *Instance, skipCleanSetting bool) error {
	return s.UninstallWithProgress(ctx, plugin, skipCleanSetting, nil)
}

// UninstallLocal removes a plugin without writing cloud-sync install oplogs.
func (s *Store) UninstallLocal(ctx context.Context, plugin *Instance, skipCleanSetting bool) error {
	return s.uninstallWithProgress(ctx, plugin, skipCleanSetting, nil, false)
}

func (s *Store) UninstallWithProgress(ctx context.Context, plugin *Instance, skipCleanSetting bool, progressCallback UninstallProgressCallback) error {
	return s.uninstallWithProgress(ctx, plugin, skipCleanSetting, progressCallback, true)
}

// uninstallWithProgress shares the same uninstall path for UI actions and
// cloud restores while controlling whether the removal is synced.
func (s *Store) uninstallWithProgress(ctx context.Context, plugin *Instance, skipCleanSetting bool, progressCallback UninstallProgressCallback, syncInstall bool) error {
	// Acquire the same lock used by InstallWithProgress so that an uninstall
	// triggered directly from the UI cannot race with an in-progress install.
	s.installMu.Lock()
	defer s.installMu.Unlock()
	if err := s.uninstallLocked(ctx, plugin, skipCleanSetting, false, progressCallback); err != nil {
		return err
	}
	if syncInstall && plugin.process != nil && plugin.process.policyDB != nil {
		if err := plugin.process.clearProcessPermissions(true); err != nil {
			return err
		}
	}
	if syncInstall && !plugin.IsSystemPlugin {
		s.logInstalledPluginDelete(ctx, plugin.Metadata.Id)
	}
	return nil
}

// uninstallLocked performs the actual uninstall work. It must only be called
// while the caller already holds installMu, so it never tries to acquire the
// lock itself. This lets InstallWithProgress call it internally without
// deadlocking (InstallWithProgress already holds installMu).
func (s *Store) uninstallLocked(ctx context.Context, plugin *Instance, skipCleanSetting bool, preserveCache bool, progressCallback UninstallProgressCallback) error {
	// Compatibility plugins must not use the generic uninstall. Its failure path
	// reloads the directory with ParseMetadata.
	if plugin != nil {
		for _, remover := range pluginRemovers {
			handled, err := remover.Uninstall(ctx, plugin, skipCleanSetting, preserveCache, progressCallback)
			if !handled {
				continue
			}
			if err != nil {
				logger.Error(ctx, fmt.Sprintf("plugin uninstall failed: %s", diagnostic.ErrorKind(err)))
				return err
			}
			reloadSettingPlugins(ctx)
			return nil
		}
		if !IsSupportedRuntime(plugin.Metadata.Runtime) {
			return fmt.Errorf("plugin runtime %s is not available", plugin.Metadata.Runtime)
		}
	}

	logger.Info(ctx, "uninstalling plugin")
	pluginAlreadyUnloaded := false
	reportProgress := func(key string, args ...any) {
		if progressCallback == nil {
			return
		}
		message := i18n.GetI18nManager().TranslateWox(ctx, "i18n:"+key)
		if len(args) > 0 {
			message = fmt.Sprintf(message, args...)
		}
		progressCallback(message)
	}

	reportProgress("plugin_uninstall_progress_preparing")

	if strings.EqualFold(plugin.Metadata.Runtime, string(PLUGIN_RUNTIME_SCRIPT)) {
		reportProgress("plugin_uninstall_progress_removing")
		// script plugin: delete the actual script file under user scripts directory
		scriptPath := path.Join(util.GetLocation().GetUserScriptPluginsDirectory(), plugin.Metadata.Entry)
		if util.IsFileExists(scriptPath) {
			if removeErr := trash.MoveToTrash(scriptPath); removeErr != nil {
				logger.Error(ctx, fmt.Sprintf("failed to remove script file %s: %s", diagnostic.PathKind(scriptPath), diagnostic.ErrorKind(removeErr)))
				return removeErr
			}
		}
	} else if IsSingleFilePlugin(plugin.Metadata) {
		reportProgress("plugin_uninstall_progress_unloading")
		if removeErr := s.uninstallSingleFilePlugin(ctx, plugin); removeErr != nil {
			return removeErr
		}
		pluginAlreadyUnloaded = true
	} else {
		reportProgress("plugin_uninstall_progress_unloading")
		// Bug fix: native plugins can keep DLL/.node handles open until their unload callbacks run.
		// Release the runtime first so Windows can move the plugin directory to trash successfully.
		GetPluginManager().UnloadPlugin(ctx, plugin)
		pluginAlreadyUnloaded = true

		reportProgress("plugin_uninstall_progress_removing")
		removeErr := trash.MoveToTrash(plugin.PluginDirectory)
		if removeErr != nil {
			runtime := ConvertToRuntime(plugin.Metadata.Runtime)
			// Bug fix: the shared runtime process may keep native files mapped even after the plugin
			// unload callback runs. Retry deletion while the host is stopped, then always start it back.
			reportProgress("plugin_uninstall_progress_stopping_host")
			plugin.Host.Stop(ctx)
			reportProgress("plugin_uninstall_progress_retrying_removal")
			removeErr = moveToTrashWithRetry(ctx, plugin.PluginDirectory)
			if plugin.process == nil {
				restartErr := GetPluginManager().RestartHostForRuntime(ctx, runtime, []string{plugin.Metadata.Id}, progressCallback)
				if restartErr != nil {
					logger.Error(ctx, fmt.Sprintf("host restart during plugin uninstall failed: %s", diagnostic.ErrorKind(restartErr)))
				}
			}
		}
		if removeErr != nil {
			logger.Error(ctx, fmt.Sprintf("failed to remove plugin directory %s: %s", diagnostic.PathKind(plugin.PluginDirectory), diagnostic.ErrorKind(removeErr)))
			// If deletion still fails, reload the plugin so the current session does not stay half-uninstalled.
			reportProgress("plugin_uninstall_progress_restoring_plugin", plugin.Metadata.GetName(ctx))
			if restoreErr := GetPluginManager().LoadPlugin(ctx, plugin.PluginDirectory); restoreErr != nil {
				logger.Error(ctx, fmt.Sprintf("plugin uninstall rollback failed: %s", diagnostic.ErrorKind(restoreErr)))
			}
			reloadSettingPlugins(ctx)
			return removeErr
		}
	}

	if !skipCleanSetting {
		reportProgress("plugin_uninstall_progress_cleaning_settings")
		if db := database.GetDB(); db != nil {
			if err := setting.NewPluginSettingStore(db, plugin.Metadata.Id).DeleteAll(); err != nil {
				logger.Error(ctx, fmt.Sprintf("plugin settings removal failed: %s", diagnostic.ErrorKind(err)))
			}
		}
	}

	// Replacing plugin files during an upgrade or reinstall must retain the ID-based cache.
	if !preserveCache {
		reportProgress("plugin_uninstall_progress_cleaning_cache")
		if cacheErr := util.GetLocation().RemovePluginCacheDirectory(plugin.Metadata.Id); cacheErr != nil {
			logger.Error(ctx, fmt.Sprintf("plugin cache removal failed: %s", diagnostic.ErrorKind(cacheErr)))
		}
	}

	if !pluginAlreadyUnloaded {
		reportProgress("plugin_uninstall_progress_unloading")
		GetPluginManager().UnloadPlugin(ctx, plugin)
	}
	if !preserveCache && plugin.process != nil {
		if plugin.process.runtimeTriggers != nil {
			if err := plugin.process.runtimeTriggers.DeleteLocal(); err != nil {
				return err
			}
		}
	}
	if !preserveCache && GetPluginManager().lifecycle.alarms != nil {
		GetPluginManager().lifecycle.alarms.DeleteAllForPlugin(plugin.Metadata.Id)
	}
	reloadSettingPlugins(ctx)

	reportProgress("plugin_uninstall_progress_complete")

	return nil
}

// moveToTrashWithRetry gives native runtime shutdown and Windows Shell time to release file handles.
func moveToTrashWithRetry(ctx context.Context, pluginDirectory string) error {
	const maxAttempts = 4
	retryDelays := [...]time.Duration{
		100 * time.Millisecond,
		300 * time.Millisecond,
		1 * time.Second,
	}

	var removeErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		removeErr = trash.MoveToTrash(pluginDirectory)
		if removeErr == nil || attempt == maxAttempts {
			return removeErr
		}

		delay := retryDelays[attempt-1]
		logger.Warn(ctx, fmt.Sprintf("failed to move plugin directory %s to trash on attempt %d/%d: %s; retrying in %s", diagnostic.PathKind(pluginDirectory), attempt, maxAttempts, diagnostic.ErrorKind(removeErr), delay))
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			return fmt.Errorf("trash retry canceled: %w", ctx.Err())
		case <-timer.C:
		}
	}

	return removeErr
}
