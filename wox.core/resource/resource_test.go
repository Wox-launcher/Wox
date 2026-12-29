package resource

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"wox/internal/assetfs"
	"wox/util"
)

func TestOnlyDefaultLanguagesAreEmbedded(t *testing.T) {
	entries, err := LangFS.ReadDir("lang")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if !slices.Equal(names, []string{"en_US.json", "zh_CN.json"}) {
		t.Fatalf("embedded language files = %v", names)
	}
}

func TestInstallLinuxDesktopIconWritesEmbeddedPNG(t *testing.T) {
	if !util.IsLinux() {
		t.Skip("linux desktop icon")
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())

	InstallLinuxDesktopIcon()
	iconPath, err := util.LinuxDesktopIconPath()
	if err != nil {
		t.Fatalf("icon path: %v", err)
	}
	got, err := os.ReadFile(iconPath)
	if err != nil {
		t.Fatalf("read icon: %v", err)
	}
	if !bytes.Equal(got, appIcon()) {
		t.Fatalf("icon bytes = %d, embedded = %d", len(got), len(appIcon()))
	}

	info, err := os.Stat(iconPath)
	if err != nil {
		t.Fatalf("stat icon: %v", err)
	}
	InstallLinuxDesktopIcon()
	again, err := os.Stat(iconPath)
	if err != nil {
		t.Fatalf("stat icon after second install: %v", err)
	}
	if !again.ModTime().Equal(info.ModTime()) {
		t.Fatal("second install rewrote an unchanged icon")
	}
}

func TestWoxPluginCreatorSkillIsEmbedded(t *testing.T) {
	for _, filePath := range []string{
		"ai/skills/wox-plugin-creator/SKILL.md",
		"ai/skills/wox-theme-creator/SKILL.md",
		"ai/skills/wox-theme-creator/examples/continuity.json",
		"ai/skills/wox-theme-creator/examples/interaction.json",
		"ai/skills/wox-theme-creator/references/assets.md",
		"ai/skills/wox-theme-creator/references/design.md",
		"ai/skills/wox-theme-creator/references/interaction.md",
		"ai/skills/wox-theme-creator/references/schema-v2.md",
		"ai/skills/wox-theme-creator/references/schema-v3.md",
		"ai/skills/wox-theme-creator/references/verification.md",
		"ai/skills/wox-theme-creator/references/window.md",
		"ai/skills/wox-theme-creator/references/woxview.md",
		"ai/skills/wox-theme-creator/scripts/install_wox_theme.py",
		"ai/skills/wox-theme-creator/scripts/preview_wox_theme.py",
		"ai/skills/wox-plugin-creator/scripts/scaffold_wox_plugin.py",
		"ai/skills/wox-plugin-creator/scripts/install_wox_plugin.py",
		"ai/skills/wox-plugin-creator/scripts/search_iconify.py",
		"ai/skills/wox-plugin-creator/references/icons.md",
		"ai/skills/wox-plugin-creator/assets/wasm_plugin_template/src/lib.rs",
		"ai/skills/wox-plugin-creator/assets/iconify/action/copy.svg",
		"ai/skills/wox-plugin-creator/assets/iconify/action/copy-original.svg",
	} {
		if _, err := AIFS.ReadFile(filePath); err != nil {
			t.Errorf("embedded skill is missing %s: %v", filePath, err)
		}
	}
}

func TestPluginTemplatesAreNotEmbedded(t *testing.T) {
	assets := "ai/skills/wox-plugin-creator/assets/"
	for _, dir := range []string{"single_file_plugin_templates", "script_plugin_templates"} {
		if _, err := fs.Stat(AIFS, assets+dir); !os.IsNotExist(err) {
			t.Errorf("expected %s to be absent, got %v", dir, err)
		}
	}
}

// TestEmbeddedBytesMatchSources protects paths and every byte of scripts, language
// files, icons, and native helpers, whether built with or without the release overlay.
func TestEmbeddedBytesMatchSources(t *testing.T) {
	for _, assets := range []assetfs.FS{HostFS, LangFS, ThemeFS, OthersFS, AIFS, iconFS} {
		err := fs.WalkDir(assets, ".", func(name string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				return nil
			}
			source, err := os.ReadFile(name)
			if err != nil {
				return err
			}
			embedded, err := assets.ReadFile(name)
			if err != nil {
				return err
			}
			if !bytes.Equal(source, embedded) {
				t.Errorf("embedded bytes differ: %s", name)
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			if info.Size() != int64(len(source)) {
				t.Errorf("wrong original size: %s", name)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// BenchmarkReadEmbeddedResources measures the extra work of a complete resource
// read without launching Wox or modifying the user's extracted files.
func BenchmarkReadEmbeddedResources(b *testing.B) {
	type asset struct {
		source assetfs.FS
		name   string
	}
	var files []asset
	for _, source := range []assetfs.FS{HostFS, LangFS, ThemeFS, OthersFS, AIFS, iconFS} {
		err := fs.WalkDir(source, ".", func(name string, entry fs.DirEntry, err error) error {
			if err == nil && !entry.IsDir() {
				files = append(files, asset{source, name})
			}
			return err
		})
		if err != nil {
			b.Fatal(err)
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, file := range files {
			if _, err := file.source.ReadFile(file.name); err != nil {
				b.Fatal(err)
			}
		}
	}
}

// TestExtractedResourcesMatchSources verifies the unchanged destination layout
// and permission policy without touching the user's Wox data directory.
func TestExtractedResourcesMatchSources(t *testing.T) {
	for _, group := range []struct {
		source assetfs.FS
		root   string
	}{
		{HostFS, "hosts"}, {OthersFS, "others"}, {AIFS, "ai"},
	} {
		destination := t.TempDir()
		if err := extractFiles(group.source, destination, group.root, nil); err != nil {
			t.Fatal(err)
		}
		err := fs.WalkDir(group.source, group.root, func(name string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			relative, err := filepath.Rel(group.root, name)
			if err != nil {
				return err
			}
			output := filepath.Join(destination, relative)
			actual, err := os.ReadFile(output)
			if err != nil {
				return err
			}
			original, err := os.ReadFile(name)
			if err != nil {
				return err
			}
			if !bytes.Equal(actual, original) {
				t.Errorf("extracted bytes differ: %s", name)
			}
			if runtime.GOOS != "windows" {
				info, err := os.Stat(output)
				if err != nil {
					return err
				}
				executable := group.root == "others" && (relative == "recording/ffmpeg" || relative == "recording/gst-launch-1.0")
				if (info.Mode().Perm()&0111 != 0) != executable {
					t.Errorf("unexpected permissions: %s: %v", name, info.Mode())
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// TestExtractOtherFilesKeepsManagedEntries covers both on-disk cleanup and the
// exclusion of the same entry from fresh extraction.
func TestExtractOtherFilesKeepsManagedEntries(t *testing.T) {
	destination := t.TempDir()
	managed := filepath.Join(destination, "placeholder")
	if err := os.WriteFile(managed, []byte("managed by feature"), 0644); err != nil {
		t.Fatal(err)
	}
	unmanaged := filepath.Join(destination, "obsolete")
	if err := os.WriteFile(unmanaged, nil, 0644); err != nil {
		t.Fatal(err)
	}
	if err := extractOtherFiles(destination, func(name string) bool { return name == "placeholder" }); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(managed); err != nil || string(data) != "managed by feature" {
		t.Fatalf("managed resource was replaced or removed: %q, %v", data, err)
	}
	if _, err := os.Stat(unmanaged); !os.IsNotExist(err) {
		t.Fatalf("obsolete resource was not removed: %v", err)
	}
}
