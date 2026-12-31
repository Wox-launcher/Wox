package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"
	"github.com/tidwall/sjson"
)

type storeThemeManifest struct {
	Id           string
	Name         string
	Version      string
	Website      string
	DownloadUrl  string
	DateUpdated  string
	DynamicTheme *bool
	I18n         map[string]map[string]string
}

func runTheme() {
	if err := checkThemeNewVersion(); err != nil {
		fmt.Println("Check theme new version err: " + err.Error())
		os.Exit(1)
	}
}

func checkThemeNewVersion() error {
	fileStr, err := os.ReadFile("../store-theme.json")
	if err != nil {
		return err
	}

	var themes []storeThemeManifest
	if err := json.Unmarshal(fileStr, &themes); err != nil {
		return fmt.Errorf("unmarshal theme store json err: %s", err.Error())
	}

	client := &http.Client{Timeout: time.Minute}
	hasUpdate := false
	for index, theme := range themes {
		newVersion, isDynamic, versionErr := themeRemoteMetadata(client, theme)
		if versionErr != nil {
			fmt.Printf("[%s] Get theme metadata err: %s\n", themeLogName(theme), versionErr.Error())
			continue
		}

		existVersion, existVersionErr := semver.NewVersion(theme.Version)
		if existVersionErr != nil {
			fmt.Printf("[%s] Parse exist version err: %s\n", themeLogName(theme), existVersionErr.Error())
			continue
		}
		currentVersion, currentVersionErr := semver.NewVersion(newVersion)
		if currentVersionErr != nil {
			fmt.Printf("[%s] Parse new version err: %s\n", themeLogName(theme), currentVersionErr.Error())
			continue
		}
		sameVersion := currentVersion.Equal(existVersion)
		sameBadge := theme.DynamicTheme != nil && *theme.DynamicTheme == isDynamic
		if currentVersion.LessThan(existVersion) || (sameVersion && sameBadge) {
			fmt.Printf("[%s] Exist version: %s, New version: %s\n", themeLogName(theme), existVersion, currentVersion)
			continue
		}

		fileStr, err = sjson.SetBytes(fileStr, fmt.Sprintf("%d.DynamicTheme", index), isDynamic)
		if err != nil {
			return fmt.Errorf("set DynamicTheme: %w", err)
		}
		hasUpdate = true
		// Backfilling a badge must preserve the theme's release date.
		if sameVersion {
			continue
		}

		updatedAt := time.Now().Format("2006-01-02 15:04:05")
		updatedBytes, setErr := sjson.SetBytes(fileStr, fmt.Sprintf("%d.Version", index), currentVersion.String())
		if setErr != nil {
			return fmt.Errorf("set Version err: %w", setErr)
		}
		updatedBytes, setErr = sjson.SetBytes(updatedBytes, fmt.Sprintf("%d.DateUpdated", index), updatedAt)
		if setErr != nil {
			return fmt.Errorf("set DateUpdated err: %w", setErr)
		}
		fileStr = updatedBytes
		themes[index].Version = currentVersion.String()
		themes[index].DateUpdated = updatedAt
		fmt.Printf("[%s] Exist version: %s, New version: %s, update found\n", themeLogName(theme), existVersion, currentVersion)
	}

	if hasUpdate {
		formatted, err := formatStoreJSON(fileStr)
		if err != nil {
			return err
		}
		return os.WriteFile("../store-theme.json", formatted, 0644)
	}
	return nil
}

// Read a single JSON snapshot for both fields. Packages use the release tag
// for versioning and only need downloading on first inspection or an update.
func themeRemoteMetadata(client *http.Client, theme storeThemeManifest) (string, bool, error) {
	ext := themeDownloadExtension(theme.DownloadUrl)
	var version string
	switch ext {
	case ".wox-theme":
		if theme.Website == "" {
			return "", false, fmt.Errorf("package theme website is empty")
		}
		latest, err := getLatestReleaseVersion(theme.Website)
		if err != nil {
			return "", false, err
		}
		version = strings.TrimPrefix(latest, "v")
		if theme.DynamicTheme != nil && theme.Version == version {
			return version, *theme.DynamicTheme, nil
		}
	case ".json":
	default:
		return "", false, fmt.Errorf("unsupported theme download URL")
	}

	response, err := client.Get(theme.DownloadUrl)
	if err != nil {
		return "", false, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", false, fmt.Errorf("theme download returned %s", response.Status)
	}
	data, err := readThemeData(response.Body)
	if err != nil {
		return "", false, err
	}
	if ext == ".wox-theme" {
		archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return "", false, err
		}
		document, err := archive.Open("theme.json")
		if err != nil {
			return "", false, err
		}
		defer document.Close()
		data, err = readThemeData(document)
		if err != nil {
			return "", false, err
		}
	}
	var document struct {
		Version string
		themeArtwork
	}
	if err := json.Unmarshal(data, &document); err != nil {
		return "", false, err
	}
	if ext == ".json" {
		version = document.Version
	}
	return version, document.isDynamic(), nil
}

// Match the application limit for both the archive and its uncompressed document.
func readThemeData(r io.Reader) ([]byte, error) {
	const maxBytes = 32 << 20
	data, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if len(data) > maxBytes {
		return nil, fmt.Errorf("theme exceeds 32 MiB")
	}
	return data, err
}

// Detect dynamic themes without decoding the artwork in each WoxView layer.
type themeArtwork struct {
	Surfaces                              map[string]struct{ WoxView *struct{} }
	Windows, MacOS, Linux, BackgroundBlur *themeArtwork
	Variants                              map[string]*themeArtwork
}

// The store describes the whole document, including styles for other platforms.
func (art *themeArtwork) isDynamic() bool {
	if art == nil {
		return false
	}
	for _, surface := range art.Surfaces {
		if surface.WoxView != nil {
			return true
		}
	}
	for _, variant := range art.Variants {
		if variant.isDynamic() {
			return true
		}
	}
	return art.Windows.isDynamic() || art.MacOS.isDynamic() || art.Linux.isDynamic() || art.BackgroundBlur.isDynamic()
}

// themeLogName prints the English catalog name when Name is an i18n key.
func themeLogName(theme storeThemeManifest) string {
	name := strings.TrimSpace(theme.Name)
	if strings.HasPrefix(name, "i18n:") {
		key := strings.TrimPrefix(name, "i18n:")
		if translated := strings.TrimSpace(theme.I18n["en_US"][key]); translated != "" && !strings.HasPrefix(translated, "i18n:") {
			return translated
		}
		if id := strings.TrimSpace(theme.Id); id != "" {
			return id
		}
	}
	if name != "" {
		return name
	}
	return strings.TrimSpace(theme.Id)
}

func themeDownloadExtension(downloadURL string) string {
	trimmed := strings.TrimSpace(downloadURL)
	if trimmed == "" {
		return ""
	}
	name := trimmed
	if parsed, err := url.Parse(trimmed); err == nil && parsed.Path != "" {
		name = path.Base(parsed.Path)
	}
	ext := strings.ToLower(path.Ext(name))
	if ext == "." {
		return ""
	}
	return ext
}
