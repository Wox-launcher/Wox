package plugin

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"wox/util"
)

const maxAudioArtworkBytes = 2 << 20
const maxAudioArtworkPixels = 4 << 20

// Resolve the artwork once with the plugin's authority. The media panel only sees immutable image bytes.
func (a *APIImpl) loadAudioArtwork(ctx context.Context, meta AudioMetadata) ([]byte, error) {
	var data []byte
	var err error
	switch {
	case meta.ArtworkPath != "":
		data, err = a.readAudioArtwork(ctx, meta.ArtworkPath)
	case meta.ArtworkURL != "":
		res := a.HttpFetch(ctx, HttpFetchOption{URL: meta.ArtworkURL, ResponseBinary: true, MaxResponseBytes: maxAudioArtworkBytes})
		if !res.Success || res.StatusCode/100 != 2 {
			return nil, fmt.Errorf("artwork request failed (%d): %s", res.StatusCode, res.ErrMsg)
		}
		data, err = base64.StdEncoding.DecodeString(res.BodyBase64)
	default:
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("invalid artwork: %w", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxAudioArtworkPixels/cfg.Height {
		return nil, fmt.Errorf("artwork exceeds %d pixels", maxAudioArtworkPixels)
	}
	return data, nil
}

// Open the artwork relative to an approved directory handle so a later symlink swap cannot redirect the read.
func (a *APIImpl) readAudioArtwork(ctx context.Context, name string) ([]byte, error) {
	inst := a.pluginInstance
	var roots []string
	if inst.PluginDirectory != "" {
		roots = append(roots, inst.PluginDirectory)
	}
	if dir, err := util.GetLocation().GetPluginDataDirectory(inst.Metadata.Id); err == nil {
		roots = append(roots, dir)
	}
	if !filepath.IsAbs(name) {
		if inst.PluginDirectory == "" {
			return nil, fmt.Errorf("plugin directory unavailable")
		}
		name = filepath.Join(inst.PluginDirectory, name)
	}
	if inst.HasCapability(PluginCapabilityFilesystemRead) {
		roots = append(roots, authorizedDirs(inst)...)
	}
	roots = append(roots, transientReadPaths(ctx)...)
	target, err := filepath.EvalSymlinks(name)
	if err != nil {
		return nil, err
	}
	if !inst.IsSandboxed() || inst.IsSystemPlugin {
		roots = []string{filepath.Dir(target)}
	}
	for _, candidate := range roots {
		base, err := filepath.EvalSymlinks(candidate)
		if err != nil || !isPathWithinAnyRoot([]string{base}, target) {
			continue
		}
		if base == target {
			base = filepath.Dir(base)
		}
		root, err := os.OpenRoot(base)
		if err != nil {
			return nil, err
		}
		defer root.Close()
		rel, err := filepath.Rel(base, target)
		if err != nil {
			return nil, err
		}
		info, err := root.Lstat(rel)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() || info.Size() > maxAudioArtworkBytes {
			return nil, fmt.Errorf("invalid artwork file or size")
		}
		file, err := root.Open(rel)
		if err != nil {
			return nil, err
		}
		defer file.Close()
		opened, err := file.Stat()
		if err != nil {
			return nil, err
		}
		if !os.SameFile(info, opened) {
			return nil, fmt.Errorf("artwork file changed while opening")
		}
		data, err := io.ReadAll(io.LimitReader(file, maxAudioArtworkBytes+1))
		if len(data) > maxAudioArtworkBytes {
			return nil, fmt.Errorf("artwork exceeds %d bytes", maxAudioArtworkBytes)
		}
		return data, err
	}
	return nil, fmt.Errorf("permission denied: artwork outside authorized directories")
}
