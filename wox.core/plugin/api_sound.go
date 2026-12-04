package plugin

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"wox/util/sound"
)

const maxPluginSoundBytes = 10 << 20 // 10 MiB

// PlaySoundOption identifies a packaged audio file relative to the plugin directory.
type PlaySoundOption struct {
	Path string `json:"Path"`
}

// PlaySoundResult reports whether audio playback started.
type PlaySoundResult struct {
	Success bool   `json:"Success"`
	ErrMsg  string `json:"ErrMsg,omitempty"`
}

var allowedSoundExtensions = map[string]bool{
	".wav":  true,
	".mp3":  true,
	".aiff": true,
	".m4a":  true,
	".ogg":  true,
	".flac": true,
}

func resolvePluginSoundPath(pluginDirectory, rawPath string) (string, error) {
	trimmed := strings.TrimSpace(rawPath)
	trimmed = strings.TrimPrefix(trimmed, "relative:")
	trimmed = strings.TrimSpace(trimmed)
	if trimmed == "" {
		return "", fmt.Errorf("sound path is required")
	}
	if filepath.IsAbs(trimmed) || strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "\\") {
		return "", fmt.Errorf("sound path must be relative to the plugin directory")
	}
	if strings.TrimSpace(pluginDirectory) == "" {
		return "", fmt.Errorf("plugin directory is unavailable")
	}

	ext := strings.ToLower(filepath.Ext(trimmed))
	if !allowedSoundExtensions[ext] {
		return "", fmt.Errorf("unsupported sound file extension %q", ext)
	}

	absDir, err := filepath.Abs(pluginDirectory)
	if err != nil {
		return "", err
	}
	realDir, err := filepath.EvalSymlinks(absDir)
	if err != nil {
		return "", err
	}

	candidate := filepath.Clean(filepath.Join(absDir, trimmed))
	rel, err := filepath.Rel(absDir, candidate)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("sound path escapes plugin directory")
	}

	realTarget, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", err
	}
	realRel, err := filepath.Rel(realDir, realTarget)
	if err != nil || realRel == "." || realRel == ".." || strings.HasPrefix(realRel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("sound path symlink escapes plugin directory")
	}

	info, err := os.Stat(realTarget)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("sound path is not a regular file")
	}
	if info.Size() > maxPluginSoundBytes {
		return "", fmt.Errorf("sound file exceeds %d bytes", maxPluginSoundBytes)
	}
	return realTarget, nil
}

// PlaySound plays a short audio file packaged inside this plugin's directory.
func (a *APIImpl) PlaySound(ctx context.Context, option PlaySoundOption) PlaySoundResult {
	if a.pluginInstance == nil {
		return PlaySoundResult{ErrMsg: "plugin instance is not initialized"}
	}
	if !a.pluginInstance.HasCapability(PluginCapabilitySound) {
		return PlaySoundResult{ErrMsg: "permission denied: sound capability not declared"}
	}
	target, err := resolvePluginSoundPath(a.pluginInstance.PluginDirectory, option.Path)
	if err != nil {
		return PlaySoundResult{ErrMsg: err.Error()}
	}
	if err := sound.PlayFile(ctx, target); err != nil {
		return PlaySoundResult{ErrMsg: err.Error()}
	}
	return PlaySoundResult{Success: true}
}
