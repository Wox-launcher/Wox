package developerapi

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"wox/common"
	"wox/updater"
	"wox/util"
)

// InstallThemeResult describes the theme installed via POST /api/v1/themes/install.
type InstallThemeResult struct {
	ThemeID       string `json:"themeId"`
	Name          string `json:"name"`
	Version       string `json:"version"`
	SchemaVersion int    `json:"schemaVersion"`
	Applied       bool   `json:"applied"`
}

// ThemePersistFunc installs a validated theme and optionally applies it immediately.
type ThemePersistFunc func(ctx context.Context, theme common.Theme, apply bool) error

// SetThemeInstaller registers the host callback used by POST /api/v1/themes/install.
// Registered from main so developerapi does not depend on wox/ui.
func (s *Service) SetThemeInstaller(fn ThemePersistFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.persistTheme = fn
}

// loadLocalTheme validates a local .wox-theme archive, .json theme file, or theme directory.
func loadLocalTheme(rawPath, currentVersion string) (common.Theme, error) {
	if !filepath.IsAbs(rawPath) {
		return common.Theme{}, fmt.Errorf("theme path must be absolute: %s", rawPath)
	}
	filePath := filepath.Clean(rawPath)
	info, err := os.Stat(filePath)
	if err != nil {
		return common.Theme{}, err
	}

	var theme common.Theme
	switch {
	case !info.IsDir() && util.IsThemePackagePath(filePath):
		theme, err = common.ReadThemePackage(filePath, currentVersion)
	case !info.IsDir() && strings.EqualFold(filepath.Ext(filePath), ".json"):
		if !info.Mode().IsRegular() {
			return common.Theme{}, fmt.Errorf("theme file must be a regular file: %s", filePath)
		}
		theme, err = readLocalThemeJSON(filePath, filepath.Dir(filePath), currentVersion)
	case info.IsDir():
		manifestPath := filepath.Join(filePath, "theme.json")
		manifestInfo, statErr := os.Stat(manifestPath)
		if statErr != nil {
			return common.Theme{}, fmt.Errorf("theme directory requires theme.json: %w", statErr)
		}
		if !manifestInfo.Mode().IsRegular() {
			return common.Theme{}, fmt.Errorf("theme.json must be a regular file: %s", manifestPath)
		}
		theme, err = readLocalThemeJSON(manifestPath, filePath, currentVersion)
	default:
		return common.Theme{}, fmt.Errorf("unsupported theme path (expected .json, .wox-theme, or directory with theme.json): %s", filePath)
	}
	if err != nil {
		return common.Theme{}, err
	}
	if strings.TrimSpace(theme.ThemeId) == "" {
		return common.Theme{}, fmt.Errorf("theme is missing ThemeId")
	}
	if strings.TrimSpace(theme.ThemeName) == "" {
		return common.Theme{}, fmt.Errorf("theme is missing ThemeName")
	}
	return theme, nil
}

// readLocalThemeJSON parses a theme JSON file within the document budget and loads sibling assets.
func readLocalThemeJSON(manifestPath, assetDir, currentVersion string) (common.Theme, error) {
	file, err := os.Open(manifestPath)
	if err != nil {
		return common.Theme{}, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, common.ThemeViewMaxBytes+1))
	if err != nil {
		return common.Theme{}, err
	}
	if len(data) > common.ThemeViewMaxBytes {
		return common.Theme{}, fmt.Errorf("theme document exceeds 4 MiB")
	}
	theme, err := common.ParseThemeDocument(data, currentVersion)
	if err != nil {
		return common.Theme{}, err
	}
	if err := theme.LoadThemeAssets(assetDir); err != nil {
		return common.Theme{}, err
	}
	if err := theme.ValidateAssets(); err != nil {
		return common.Theme{}, err
	}
	return theme, nil
}

func (s *Service) defaultInstallTheme(ctx context.Context, rawPath string, apply bool) (InstallThemeResult, error) {
	theme, err := loadLocalTheme(rawPath, updater.CURRENT_VERSION)
	if err != nil {
		return InstallThemeResult{}, err
	}
	s.mu.Lock()
	persist := s.persistTheme
	s.mu.Unlock()
	if persist == nil {
		return InstallThemeResult{}, fmt.Errorf("theme installer is unavailable")
	}
	if err := persist(ctx, theme, apply); err != nil {
		return InstallThemeResult{}, err
	}
	return InstallThemeResult{
		ThemeID:       theme.ThemeId,
		Name:          theme.GetName(ctx),
		Version:       theme.Version,
		SchemaVersion: theme.SchemaVersion,
		Applied:       apply,
	}, nil
}

type ThemePreviewFunc func(context.Context, common.Theme, common.ThemePreviewOptions) (common.ThemePreviewResult, error)

func (s *Service) SetThemePreviewer(fn ThemePreviewFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.previewTheme = fn
}

// Preview is a read-only operation. Keep the renderer serialized until it
// finishes even if a client disconnects while native pixels are being encoded.
func (s *Service) serveThemePreview(w http.ResponseWriter, r *http.Request, pool *queryPool) {
	var request struct {
		Path        string `json:"path"`
		Diagnostics bool   `json:"diagnostics"`
		common.ThemePreviewOptions
	}
	request.State, request.Width, request.Scale = common.PreviewSearching, 800, 1
	if !decode(r, &request) || !filepath.IsAbs(request.Path) {
		fail(w, 400, "invalidThemePreview")
		return
	}
	if err := request.Validate(); err != nil {
		failDetail(w, 400, "invalidThemePreview", err.Error())
		return
	}
	s.mu.Lock()
	render := s.previewTheme
	s.mu.Unlock()
	if render == nil {
		fail(w, 503, "previewUnavailable")
		return
	}
	if !s.previewGate.TryLock() {
		fail(w, 409, "busy")
		return
	}
	ctx, cancel := context.WithTimeout(util.WithSessionContext(r.Context(), "api-preview"), 30*time.Second)
	defer cancel()
	stop := context.AfterFunc(pool.ctx, cancel)
	defer stop()
	result, err := awaitOperation(ctx, func() (common.ThemePreviewResult, error) {
		defer s.previewGate.Unlock()
		t, err := loadLocalTheme(request.Path, updater.CURRENT_VERSION)
		if err != nil {
			return common.ThemePreviewResult{}, err
		}
		return render(ctx, t, request.ThemePreviewOptions)
	})
	if ctx.Err() != nil {
		fail(w, 504, "timeout")
		return
	}
	if err != nil {
		failDetail(w, 422, "previewFailed", err.Error())
		return
	}
	if request.Diagnostics {
		respond(w, 200, result)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(result.PNG)
}
