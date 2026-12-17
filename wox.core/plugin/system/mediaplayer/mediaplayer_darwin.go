package mediaplayer

// Using Perl script approach to bypass MediaRemote restrictions

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"wox/plugin"
	"wox/util"
)

const (
	woxMRLibraryName = "libwoxmr.dylib"
	// Inline Perl bootstrap avoids shipping separate .pm/.pl files outside the app bundle.
	woxMRPerlBootstrap = `use strict;
use warnings;
use DynaLoader;
my ($library, $entry) = @ARGV;
my $handle = DynaLoader::dl_load_file($library, 0x01) or die "load $library: " . DynaLoader::dl_error();
my $address = DynaLoader::dl_find_symbol($handle, $entry) or die "symbol $entry: " . DynaLoader::dl_error();
DynaLoader::dl_install_xsub("main::woxmr_entry", $address);
main::woxmr_entry();`
)

var mediaRetriever = &DarwinRetriever{}

type DarwinRetriever struct {
	api plugin.API
}

func (d *DarwinRetriever) UpdateAPI(api plugin.API) {
	d.api = api
}

func (d *DarwinRetriever) GetPlatform() string {
	return util.PlatformMacOS
}

func (d *DarwinRetriever) IsMediaPlaying(ctx context.Context) bool {
	mediaInfo, err := d.GetCurrentMedia(ctx)
	return err == nil && mediaInfo != nil && mediaInfo.State == PlaybackStatePlaying
}

func (d *DarwinRetriever) GetCurrentMedia(ctx context.Context) (*MediaInfo, error) {
	output, err := d.runWoxMR(ctx, "wox_mr_cli_get")
	if err != nil {
		return nil, fmt.Errorf("failed to execute MediaRemote adapter: %w", err)
	}

	// Parse JSON response
	var rawInfo map[string]interface{}
	if err := json.Unmarshal(output, &rawInfo); err != nil {
		return nil, fmt.Errorf("failed to parse MediaRemote response: %w", err)
	}
	if len(rawInfo) == 0 {
		return nil, nil
	}

	isPlaying := false
	if v, ok := rawInfo["playing"]; ok {
		switch vv := v.(type) {
		case bool:
			isPlaying = vv
		case float64:
			isPlaying = vv > 0.5
		case string:
			lower := strings.ToLower(vv)
			isPlaying = lower == "true" || lower == "1" || lower == "yes" || lower == "playing"
		}
	}

	return d.parseMediaRemoteInfo(rawInfo, isPlaying)
}

func (d *DarwinRetriever) parseMediaRemoteInfo(rawInfo map[string]interface{}, isPlaying bool) (*MediaInfo, error) {
	mediaInfo := &MediaInfo{}

	// Extract basic media information from MediaRemote response
	// Our Objective-C code returns simplified JSON keys
	if title, ok := rawInfo["title"]; ok {
		if titleStr, ok := title.(string); ok {
			mediaInfo.Title = titleStr
		}
	}

	if artist, ok := rawInfo["artist"]; ok {
		if artistStr, ok := artist.(string); ok {
			mediaInfo.Artist = artistStr
		}
	}

	if album, ok := rawInfo["album"]; ok {
		if albumStr, ok := album.(string); ok {
			mediaInfo.Album = albumStr
		}
	}

	if duration, ok := rawInfo["duration"]; ok {
		if durationFloat, ok := duration.(float64); ok {
			mediaInfo.Duration = int64(durationFloat)
		}
	}

	if position, ok := rawInfo["position"]; ok {
		if positionFloat, ok := position.(float64); ok {
			mediaInfo.Position = int64(positionFloat)
		}
	}

	// Set playback state
	if isPlaying {
		mediaInfo.State = PlaybackStatePlaying
	} else {
		mediaInfo.State = PlaybackStatePaused
	}

	// Get app information from JSON response
	if appName, ok := rawInfo["appName"]; ok {
		if appNameStr, ok := appName.(string); ok {
			mediaInfo.AppName = appNameStr
		}
	}

	if bundleID, ok := rawInfo["bundleIdentifier"]; ok {
		if bundleIDStr, ok := bundleID.(string); ok {
			mediaInfo.AppBundleID = bundleIDStr
		}
	}

	// Artwork base64 string
	if artwork, ok := rawInfo["artwork"]; ok {
		if artStr, ok := artwork.(string); ok {
			mediaInfo.Artwork = []byte(artStr)
		}
	}

	// Set defaults if not found
	if mediaInfo.AppName == "" {
		mediaInfo.AppName = "Unknown Media App"
	}
	if mediaInfo.AppBundleID == "" {
		mediaInfo.AppBundleID = "unknown.media.app"
	}

	return mediaInfo, nil
}

func (d *DarwinRetriever) getLibraryPath() (string, error) {
	exePath, _ := os.Executable()
	wd, _ := os.Getwd()
	return resolveWoxMRLibraryPath(exePath, wd)
}

func (d *DarwinRetriever) runWoxMR(ctx context.Context, entrySymbol string) ([]byte, error) {
	libraryPath, err := d.getLibraryPath()
	if err != nil {
		return nil, err
	}

	// Execute via /usr/bin/perl so the process carries com.apple.perl for MediaRemote access.
	cmd := exec.CommandContext(ctx, "/usr/bin/perl", "-e", woxMRPerlBootstrap, libraryPath, entrySymbol)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg != "" {
			return nil, fmt.Errorf("%w: %s", err, errMsg)
		}
		return nil, err
	}
	return stdout.Bytes(), nil
}

// resolveWoxMRLibraryPath locates libwoxmr.dylib inside a packaged Wox.app bundle
// or in local development/test build directories.
func resolveWoxMRLibraryPath(exePath, wd string) (string, error) {
	candidates := make([]string, 0, 12)
	addExeCandidates := func(p string) {
		if p == "" {
			return
		}
		exeDir := filepath.Dir(p)
		candidates = append(candidates,
			filepath.Clean(filepath.Join(exeDir, "..", "Frameworks", woxMRLibraryName)),
			filepath.Join(exeDir, ".build", "woxmr", woxMRLibraryName),
			filepath.Clean(filepath.Join(exeDir, "..", ".build", "woxmr", woxMRLibraryName)),
		)
	}

	if exePath != "" {
		if resolved, err := filepath.EvalSymlinks(exePath); err == nil && resolved != exePath {
			addExeCandidates(resolved)
		}
		addExeCandidates(exePath)
	}

	if wd != "" {
		dir := filepath.Clean(wd)
		for i := 0; i < 6; i++ {
			candidates = append(candidates,
				filepath.Join(dir, ".build", "woxmr", woxMRLibraryName),
				filepath.Join(dir, "wox.core", ".build", "woxmr", woxMRLibraryName),
			)
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}

	seen := make(map[string]struct{}, len(candidates))
	for _, candidate := range candidates {
		if _, ok := seen[candidate]; ok {
			continue
		}
		seen[candidate] = struct{}{}
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
	}

	return "", fmt.Errorf("%s not found in app Frameworks or .build/woxmr", woxMRLibraryName)
}

func woxMREntrySymbolForCommand(command string) (string, error) {
	switch command {
	case mediaControlPlay:
		return "wox_mr_cli_play", nil
	case mediaControlPause:
		return "wox_mr_cli_pause", nil
	case mediaControlToggle:
		return "wox_mr_cli_toggle", nil
	case mediaControlNext:
		return "wox_mr_cli_next", nil
	case mediaControlPrevious:
		return "wox_mr_cli_previous", nil
	default:
		return "", fmt.Errorf("unknown media control command: %s", command)
	}
}

// ControlMedia delegates playback commands to the Perl adapter that owns MediaRemote access.
func (d *DarwinRetriever) ControlMedia(ctx context.Context, command string) error {
	entrySymbol, err := woxMREntrySymbolForCommand(command)
	if err != nil {
		return err
	}
	if _, err := d.runWoxMR(ctx, entrySymbol); err != nil {
		return fmt.Errorf("failed to run media command %s via adapter: %w", command, err)
	}
	return nil
}

func (d *DarwinRetriever) TogglePlayPause(ctx context.Context) error {
	return d.ControlMedia(ctx, mediaControlToggle)
}
