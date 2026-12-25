package util

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// ExpandHomeDir expands a leading "~" path segment using the current user's home directory.
func ExpandHomeDir(targetPath string) (string, error) {
	if len(targetPath) == 0 || targetPath[0] != '~' {
		return targetPath, nil
	}
	if len(targetPath) > 1 && targetPath[1] != '/' && targetPath[1] != '\\' {
		return "", errors.New("cannot expand user-specific home dir")
	}
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	// Both slash styles are accepted above, including a Windows path on Unix.
	if len(targetPath) == 1 {
		return homeDir, nil
	}
	return filepath.Join(homeDir, targetPath[2:]), nil
}

var locationInstance *Location
var locationOnce sync.Once

type Location struct {
	// wox data directory is the directory that contains all wox data, including logs, hosts, etc.
	woxDataDirectory string

	// user data directory is the directory that contains all user data, including plugins, settings, etc.
	// user may change the user data directory to another location, E.g. icloud, google drive, etc.
	userDataDirectory string

	userDataDirectoryShortcutPath string // A file named .wox.location that contains the user data directory path

	// portableUserData is true when this launch reads user data from a wox-user directory beside the executable.
	portableUserData bool

	// Cached derived directories avoid repeated filepath.Join allocations on query/icon hot paths.
	logDirectory             string
	cacheDirectory           string
	pluginCacheRootDirectory string
	imageCacheDirectory      string
	pluginDirectory          string
	themeDirectory           string
	pluginSettingDirectory   string
}

// portableUserDataDirectoryName is the directory that opts a copy of Wox into portable user data.
// It has to already exist beside the executable. Creating it automatically would make every launch portable.
const portableUserDataDirectoryName = "wox-user"

const developerTokenFileName = "wox.control.token"

// currentExecutablePath is replaced by tests that need a fake binary location.
var currentExecutablePath = os.Executable

func GetLocation() *Location {
	locationOnce.Do(func() {
		locationInstance = &Location{}
	})
	return locationInstance
}

// ResolveWoxDataDirectory returns the Wox data directory without creating files or directories.
func ResolveWoxDataDirectory() (string, error) {
	if override := GetTestWoxDataDirectoryOverride(); override != "" {
		return filepath.Clean(override), nil
	}
	dirname, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to get user home dir: %w", err)
	}
	return filepath.Join(dirname, ".wox"), nil
}

// ResolveDeveloperTokenPath returns the developer API token file path without initializing Location or creating directories.
func ResolveDeveloperTokenPath() (string, error) {
	woxDataDirectory, err := ResolveWoxDataDirectory()
	if err != nil {
		return "", err
	}
	return filepath.Join(woxDataDirectory, developerTokenFileName), nil
}

func (l *Location) Init() error {
	woxDataDirectory, err := ResolveWoxDataDirectory()
	if err != nil {
		return err
	}

	// check if wox data directory exists, if not, create it
	l.woxDataDirectory = woxDataDirectory
	if directoryErr := l.EnsureDirectoryExist(l.woxDataDirectory); directoryErr != nil {
		return directoryErr
	}

	l.userDataDirectoryShortcutPath = filepath.Join(l.woxDataDirectory, ".userdata.location")
	l.portableUserData = false
	userDataDirectoryOverride := GetTestUserDataDirectoryOverride()
	if userDataDirectoryOverride != "" {
		l.userDataDirectory = filepath.Clean(userDataDirectoryOverride)
	} else if portableDir, ok := portableUserDataDirectory(); ok {
		// Leave .userdata.location untouched. Writing the portable path there would retarget
		// a normal install that shares this machine data directory.
		l.userDataDirectory = portableDir
		l.portableUserData = true
	} else {
		if _, statErr := os.Stat(l.userDataDirectoryShortcutPath); os.IsNotExist(statErr) {
			// shortcut file does not exist, create and write default data directory path to it
			file, createErr := os.Create(l.userDataDirectoryShortcutPath)
			if createErr != nil {
				return fmt.Errorf("failed to create shortcut file: %w", createErr)
			}
			defer file.Close()

			// write data directory path to file
			_, writeErr := file.WriteString(filepath.Join(l.woxDataDirectory, "wox-user"))
			if writeErr != nil {
				return fmt.Errorf("failed to write user data directory path to shortcut file: %w", writeErr)
			}
		}

		// read data directory path from file
		readFile, readFileErr := os.ReadFile(l.userDataDirectoryShortcutPath)
		if readFileErr != nil {
			return fmt.Errorf("failed to read shortcut file: %w", readFileErr)
		}
		rawUserDataDir := strings.NewReplacer("\r", "", "\n", "").Replace(string(readFile))
		userDataDirectory, _ := ExpandHomeDir(rawUserDataDir)
		if userDataDirectory != "" {
			userDataDirectory = filepath.Clean(userDataDirectory)
		}
		l.userDataDirectory = userDataDirectory
	}
	l.refreshDerivedPaths()

	if directoryErr := l.EnsureDirectoryExist(l.userDataDirectory); directoryErr != nil {
		return directoryErr
	}
	if directoryErr := l.EnsureDirectoryExist(l.GetLogDirectory()); directoryErr != nil {
		return directoryErr
	}
	if directoryErr := l.EnsureDirectoryExist(l.GetLogHostsDirectory()); directoryErr != nil {
		return directoryErr
	}
	if directoryErr := l.EnsureDirectoryExist(l.GetPluginDirectory()); directoryErr != nil {
		return directoryErr
	}
	if directoryErr := l.EnsureDirectoryExist(l.GetThemeDirectory()); directoryErr != nil {
		return directoryErr
	}
	if directoryErr := l.EnsureDirectoryExist(l.GetHostDirectory()); directoryErr != nil {
		return directoryErr
	}
	if directoryErr := l.EnsureDirectoryExist(l.GetUpdatesDirectory()); directoryErr != nil {
		return directoryErr
	}
	if directoryErr := l.EnsureDirectoryExist(l.GetPluginSettingDirectory()); directoryErr != nil {
		return directoryErr
	}
	if directoryErr := l.EnsureDirectoryExist(l.GetUIDirectory()); directoryErr != nil {
		return directoryErr
	}
	if directoryErr := l.EnsureDirectoryExist(l.GetOthersDirectory()); directoryErr != nil {
		return directoryErr
	}
	if directoryErr := l.EnsureDirectoryExist(l.GetRuntimeDirectory()); directoryErr != nil {
		return directoryErr
	}
	if directoryErr := l.EnsureDirectoryExist(l.GetModelsDirectory()); directoryErr != nil {
		return directoryErr
	}
	if directoryErr := l.EnsureDirectoryExist(l.GetAISkillsDirectory()); directoryErr != nil {
		return directoryErr
	}
	if directoryErr := l.EnsureDirectoryExist(l.GetAISkillsCacheDirectory()); directoryErr != nil {
		return directoryErr
	}
	if directoryErr := l.EnsureDirectoryExist(l.GetUserScriptPluginsDirectory()); directoryErr != nil {
		return directoryErr
	}
	if directoryErr := l.EnsureDirectoryExist(l.GetUserSingleFilePluginsDirectory()); directoryErr != nil {
		return directoryErr
	}
	if directoryErr := l.EnsureDirectoryExist(l.GetCacheDirectory()); directoryErr != nil {
		return directoryErr
	}
	if directoryErr := l.EnsureDirectoryExist(l.GetPluginCacheRootDirectory()); directoryErr != nil {
		return directoryErr
	}
	if directoryErr := l.EnsureDirectoryExist(l.GetImageCacheDirectory()); directoryErr != nil {
		return directoryErr
	}
	if directoryErr := l.EnsureDirectoryExist(l.GetBackupDirectory()); directoryErr != nil {
		return directoryErr
	}
	if directoryErr := l.EnsureDirectoryExist(l.GetFileSearchDirectory()); directoryErr != nil {
		return directoryErr
	}
	if directoryErr := l.EnsureDirectoryExist(l.GetScreenshotDirectory()); directoryErr != nil {
		return directoryErr
	}

	return nil
}

func (l *Location) EnsureDirectoryExist(directory string) error {
	if _, statErr := os.Stat(directory); os.IsNotExist(statErr) {
		mkdirErr := os.MkdirAll(directory, os.ModePerm)
		if mkdirErr != nil {
			return fmt.Errorf("failed to create directory [%s]: %w", directory, mkdirErr)
		}
	}

	return nil
}

func (l *Location) refreshDerivedPaths() {
	if l.woxDataDirectory != "" {
		l.logDirectory = filepath.Join(l.woxDataDirectory, "log")
		l.cacheDirectory = filepath.Join(l.woxDataDirectory, "cache")
		l.pluginCacheRootDirectory = filepath.Join(l.cacheDirectory, "plugins")
		l.imageCacheDirectory = filepath.Join(l.cacheDirectory, "images")
	} else {
		l.logDirectory = ""
		l.cacheDirectory = ""
		l.pluginCacheRootDirectory = ""
		l.imageCacheDirectory = ""
	}
	if l.userDataDirectory != "" {
		l.pluginDirectory = filepath.Join(l.userDataDirectory, "plugins")
		l.themeDirectory = filepath.Join(l.userDataDirectory, "themes")
		l.pluginSettingDirectory = filepath.Join(l.userDataDirectory, "settings")
	} else {
		l.pluginDirectory = ""
		l.themeDirectory = ""
		l.pluginSettingDirectory = ""
	}
}

func (l *Location) GetLogDirectory() string {
	if l.logDirectory != "" {
		return l.logDirectory
	}
	return filepath.Join(l.woxDataDirectory, "log")
}

func (l *Location) GetWoxDataDirectory() string {
	return l.woxDataDirectory
}

// GetLogPluginDirectory is the legacy per-plugin log root. Plugins now log into the shared
// Wox log, so this path is only referenced by the migration that removes old files.
func (l *Location) GetLogPluginDirectory() string {
	return filepath.Join(l.GetLogDirectory(), "plugins")
}

func (l *Location) GetLogHostsDirectory() string {
	return filepath.Join(l.GetLogDirectory(), "hosts")
}

func (l *Location) GetPluginDirectory() string {
	if l.pluginDirectory != "" {
		return l.pluginDirectory
	}
	return filepath.Join(l.userDataDirectory, "plugins")
}

func (l *Location) GetUserScriptPluginsDirectory() string {
	return filepath.Join(l.GetPluginDirectory(), "scripts")
}

// GetUserSingleFilePluginsDirectory returns the shared directory for single-file SDK plugins.
func (l *Location) GetUserSingleFilePluginsDirectory() string {
	return filepath.Join(l.GetPluginDirectory(), "single-file")
}

func (l *Location) GetThemeDirectory() string {
	if l.themeDirectory != "" {
		return l.themeDirectory
	}
	return filepath.Join(l.userDataDirectory, "themes")
}

func (l *Location) GetPluginSettingDirectory() string {
	if l.pluginSettingDirectory != "" {
		return l.pluginSettingDirectory
	}
	return filepath.Join(l.userDataDirectory, "settings")
}

func (l *Location) GetUserDataDirectory() string {
	return l.userDataDirectory
}

// IsPortableUserData reports whether this launch is using the wox-user directory beside the executable.
func (l *Location) IsPortableUserData() bool {
	return l.portableUserData
}

func (l *Location) GetWoxSettingPath() string {
	return filepath.Join(l.GetPluginSettingDirectory(), "wox.json")
}

func (l *Location) GetWoxAppDataPath() string {
	return filepath.Join(l.GetPluginSettingDirectory(), "wox.data.json")
}

func (l *Location) GetHostDirectory() string {
	return filepath.Join(l.woxDataDirectory, "hosts")
}

func (l *Location) GetUpdatesDirectory() string {
	return filepath.Join(l.woxDataDirectory, "updates")
}

func (l *Location) GetUIDirectory() string {
	return filepath.Join(l.woxDataDirectory, "ui")
}

func (l *Location) GetOthersDirectory() string {
	return filepath.Join(l.woxDataDirectory, "others")
}

// GetRuntimeDirectory returns the directory for versioned native runtimes.
func (l *Location) GetRuntimeDirectory() string {
	return filepath.Join(l.woxDataDirectory, "runtime")
}

// GetModelsDirectory returns the directory for downloadable models.
func (l *Location) GetModelsDirectory() string {
	return filepath.Join(l.woxDataDirectory, "models")
}

// GetONNXRuntimeDirectory returns the platform-specific ONNX Runtime location.
func (l *Location) GetONNXRuntimeDirectory(version string) string {
	return filepath.Join(l.GetRuntimeDirectory(), "onnxruntime", version, runtime.GOOS+"-"+runtime.GOARCH)
}

// GetSherpaONNXRuntimeDirectory returns the platform-specific sherpa-onnx location.
func (l *Location) GetSherpaONNXRuntimeDirectory(version string) string {
	return filepath.Join(l.GetRuntimeDirectory(), "sherpa-onnx", version, runtime.GOOS+"-"+runtime.GOARCH)
}

// GetDictationModelsDirectory returns the directory for dictation models.
func (l *Location) GetDictationModelsDirectory() string {
	return filepath.Join(l.GetModelsDirectory(), "dictation")
}

// GetOCRModelsDirectory returns the directory for OCR models.
func (l *Location) GetOCRModelsDirectory() string {
	return filepath.Join(l.GetModelsDirectory(), "ocr")
}

// GetLegacyDictationDirectory returns the pre-runtime-layout directory for migration only.
func (l *Location) GetLegacyDictationDirectory() string {
	return filepath.Join(l.woxDataDirectory, "dictation")
}

func (l *Location) GetAISkillsDirectory() string {
	return filepath.Join(l.woxDataDirectory, "ai", "skills")
}

func (l *Location) GetAISkillsCacheDirectory() string {
	return filepath.Join(l.woxDataDirectory, "ai", "skills-cache")
}

func (l *Location) GetCacheDirectory() string {
	if l.cacheDirectory != "" {
		return l.cacheDirectory
	}
	return filepath.Join(l.woxDataDirectory, "cache")
}

// GetPluginCacheRootDirectory is the shared parent for plugin-owned cache folders.
func (l *Location) GetPluginCacheRootDirectory() string {
	if l.pluginCacheRootDirectory != "" {
		return l.pluginCacheRootDirectory
	}
	return filepath.Join(l.GetCacheDirectory(), "plugins")
}

// GetPluginCacheDirectory returns ~/.wox/cache/plugins/<plugin-id> for a loaded plugin.
func (l *Location) GetPluginCacheDirectory(pluginID string) (string, error) {
	safeID, err := sanitizePluginDirectoryID(pluginID)
	if err != nil {
		return "", err
	}
	return filepath.Join(l.GetPluginCacheRootDirectory(), safeID), nil
}

// EnsurePluginCacheDirectory creates the plugin cache folder if needed and returns it.
func (l *Location) EnsurePluginCacheDirectory(pluginID string) (string, error) {
	directory, err := l.GetPluginCacheDirectory(pluginID)
	if err != nil {
		return "", err
	}
	if err := l.EnsureDirectoryExist(directory); err != nil {
		return "", err
	}
	return directory, nil
}

// RemovePluginCacheDirectory deletes a plugin's cache folder. Missing folders are not an error.
func (l *Location) RemovePluginCacheDirectory(pluginID string) error {
	directory, err := l.GetPluginCacheDirectory(pluginID)
	if err != nil {
		return err
	}
	if _, statErr := os.Stat(directory); os.IsNotExist(statErr) {
		return nil
	}
	if removeErr := os.RemoveAll(directory); removeErr != nil {
		return fmt.Errorf("failed to remove plugin cache directory [%s]: %w", directory, removeErr)
	}
	return nil
}

func sanitizePluginDirectoryID(pluginID string) (string, error) {
	id := strings.TrimSpace(pluginID)
	if id == "" {
		return "", fmt.Errorf("plugin id is empty")
	}
	// Both data and cache paths must stay inside their per-plugin roots.
	if id == "." || !filepath.IsLocal(id) || strings.ContainsAny(id, `/\:`) || strings.Contains(id, "..") || filepath.Base(id) != id {
		return "", fmt.Errorf("plugin id is not a safe folder name: %s", pluginID)
	}
	return id, nil
}

// GetPluginDataDirectory resolves durable files relative to the active, possibly portable, user data directory.
func (l *Location) GetPluginDataDirectory(pluginID string) (string, error) {
	id, err := sanitizePluginDirectoryID(pluginID)
	if err != nil {
		return "", err
	}
	if l.userDataDirectory == "" {
		return "", errors.New("user data directory is unavailable")
	}
	return filepath.Join(l.userDataDirectory, "plugin-data", id), nil
}

func (l *Location) GetImageCacheDirectory() string {
	if l.imageCacheDirectory != "" {
		return l.imageCacheDirectory
	}
	return filepath.Join(l.GetCacheDirectory(), "images")
}

func (l *Location) GetBackupDirectory() string {
	return filepath.Join(l.woxDataDirectory, "backup")
}

func (l *Location) GetFileSearchDirectory() string {
	return filepath.Join(l.woxDataDirectory, "filesearch")
}

// GetScreenshotDirectory stores captured images with the user's other data, alongside notes and chats.
func (l *Location) GetScreenshotDirectory() string {
	return filepath.Join(l.userDataDirectory, "screenshots")
}

// GetLegacyScreenshotDirectory returns the pre-user-data screenshot directory for migration only.
func (l *Location) GetLegacyScreenshotDirectory() string {
	return filepath.Join(l.woxDataDirectory, "screenshots")
}

func (l *Location) UpdateUserDataDirectory(newDirectory string) {
	if newDirectory != "" {
		newDirectory = filepath.Clean(newDirectory)
	}
	l.userDataDirectory = newDirectory
	l.refreshDerivedPaths()
}

// portableUserDataDirectory returns the wox-user directory beside the executable when that directory exists.
// Hosts, caches, models, and the file index stay in the machine data directory; they are not shared across computers.
func portableUserDataDirectory() (string, bool) {
	executable, err := currentExecutablePath()
	if err != nil || strings.TrimSpace(executable) == "" {
		return "", false
	}
	if resolved, evalErr := filepath.EvalSymlinks(executable); evalErr == nil {
		executable = resolved
	}
	return portableUserDataDirectoryIn(filepath.Dir(executable))
}

// portableUserDataDirectoryIn reports an existing wox-user directory in executableDir.
func portableUserDataDirectoryIn(executableDir string) (string, bool) {
	if strings.TrimSpace(executableDir) == "" {
		return "", false
	}
	candidate := filepath.Join(executableDir, portableUserDataDirectoryName)
	info, err := os.Stat(candidate)
	if err != nil || !info.IsDir() {
		return "", false
	}
	return candidate, true
}

// Get the path to the shortcut file that stores the user data directory path
func (l *Location) GetUserDataDirectoryShortcutPath() string {
	return l.userDataDirectoryShortcutPath
}
