package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Indexability is intentionally broader than the set of safe duplicate keys.
func TestReadURLShortcut(t *testing.T) {
	const section = "[InternetShortcut]\n"
	for _, tc := range []struct {
		name, content, key, icon string
	}{
		{"steam", "\uFEFF[internetshortcut]\r\nUrl = STEAM://RunGameID/111\r\nIconFile = game.ico\r\n", "url:steam://rungameid/111", "game.ico"},
		{"case", section + "URL=https://EXAMPLE.COM/Case?Id=A#Top", "url:https://example.com/Case?Id=A#Top", ""},
		{"unrelated icon", section + "URL=https://example.org/\n[Other]\nIconFile=ignored.ico", "url:https://example.org/", ""},
		{"missing section", "URL=https://example.org/", "", ""},
		{"other section", "[Other]\nURL=https://example.org/\n" + section, "", ""},
		{"two sections", section + "URL=https://example.org/\n" + section, "", ""},
		{"two keys", section + "URL=https://example.org/\nUrl = https://example.com/", "", ""},
		{"empty first key", section + "URL=\nURL=https://example.org/", "", ""},
		{"relative", section + "URL=example.org/path", "", ""},
		{"malformed", section + "URL=steam://rungameid/AB%zz", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "test.url")
			if err := os.WriteFile(path, []byte(tc.content), 0o644); err != nil {
				t.Fatal(err)
			}
			got, err := readURLShortcut(path)
			if err != nil || !got.hasURL || got.launchKey != tc.key || got.iconFile != tc.icon {
				t.Fatalf("readURLShortcut = %+v, %v", got, err)
			}
		})
	}
}

// File equality alone cannot establish equality of relative links in different folders.
func TestOpaqueShortcutLaunchKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "copy.lnk")
	if opaqueShortcutLaunchKey(path, "a") != "" {
		t.Fatal("missing file acquired a key")
	}
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	prefix := strings.Repeat("a", 1200)
	write(prefix + " Work")
	key := opaqueShortcutLaunchKey(path, "a")
	if key == "" || key != opaqueShortcutLaunchKey(path, "a") || key == opaqueShortcutLaunchKey(path, "b") {
		t.Fatal("opaque keys must match only for the same file contents and target")
	}
	write(prefix + " Home")
	if key == opaqueShortcutLaunchKey(path, "a") {
		t.Fatal("long argument suffix was ignored")
	}
	write(strings.Repeat("a", (1<<20)+1))
	if opaqueShortcutLaunchKey(path, "a") != "" {
		t.Fatal("partial content acquired a key")
	}
}
