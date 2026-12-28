package app

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/url"
	"os"
	"strings"
)

// Opaque links can carry Shell metadata that is invisible to WScript.Shell.
// Compare the entire file and the resolved target, even for long arguments.
func opaqueShortcutLaunchKey(path, targetKey string) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()

	// Bound indexing work for oversized files. A partial hash is never a key.
	const maxBytes = 1 << 20
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(file, maxBytes+1))
	if err != nil || n == 0 || n > maxBytes {
		return ""
	}
	return "opaque:" + hex.EncodeToString(hash.Sum(nil)) + ":" + targetKey
}

type urlShortcut struct {
	hasURL    bool
	iconFile  string
	launchKey string
}

// Windows opens the original file. Keep ambiguous shortcuts searchable but
// only merge files with a single URL in a single InternetShortcut section.
func readURLShortcut(path string) (urlShortcut, error) {
	file, err := os.Open(path)
	if err != nil {
		return urlShortcut{}, err
	}
	defer file.Close()

	var shortcut urlShortcut
	var target string
	var sections, urls int
	inShortcut := false
	scanner := bufio.NewScanner(file)
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), "\uFEFF"))
		if strings.HasPrefix(line, "[") {
			inShortcut = strings.EqualFold(line, "[InternetShortcut]")
			if inShortcut {
				sections++
			}
			continue
		}
		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		value = strings.TrimSpace(value)
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "url":
			urls++
			shortcut.hasURL = shortcut.hasURL || value != ""
			if inShortcut {
				target = value
			}
		case "iconfile":
			if inShortcut {
				shortcut.iconFile = value
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return urlShortcut{}, err
	}
	if sections == 1 && urls == 1 && target != "" {
		if parsed, err := url.Parse(target); err == nil && parsed.IsAbs() {
			// net/url normalizes the scheme. Preserve case in paths, queries and fragments.
			parsed.Host = strings.ToLower(parsed.Host)
			shortcut.launchKey = "url:" + parsed.String()
		}
	}
	return shortcut, nil
}
