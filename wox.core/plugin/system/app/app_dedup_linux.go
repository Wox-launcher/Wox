//go:build linux

package app

import (
	"cmp"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"wox/util"
)

type linuxDesktopLaunchKey struct {
	Argv     []string `json:"argv"`
	Dir      string   `json:"dir,omitempty"`
	Terminal bool     `json:"terminal,omitempty"`
}

// populateAppLaunchKey derives launch identity and desktop-session visibility from the
// .desktop file during indexing and cache load, never while typing.
func populateAppLaunchKey(ctx context.Context, info *appInfo) {
	_ = ctx
	info.launchKey = ""
	info.shortcutTarget = ""
	info.desktopHidden = false
	if info.Type != "" && info.Type != AppTypeDesktop {
		return
	}
	if !strings.HasSuffix(strings.ToLower(strings.TrimSpace(info.Path)), ".desktop") {
		return
	}

	values, err := readLinuxDesktopEntryValues(info.Path)
	if err != nil {
		return
	}
	info.desktopHidden = !linuxDesktopVisibleInSession(values["OnlyShowIn"], values["NotShowIn"], os.Getenv("XDG_CURRENT_DESKTOP"))
	info.launchKey = buildLinuxDesktopLaunchKey(values["Exec"], values["Path"], parseLinuxDesktopBool(values["Terminal"]))
}

// deduplicateAppLaunches applies Linux desktop-session visibility and XDG/Exec deduplication.
func deduplicateAppLaunches(apps []appInfo) []appInfo {
	return deduplicateLinuxApps(apps, linuxAppSearchRoots())
}

// deduplicateLinuxApps filters entries hidden for the active desktop session, then merges
// duplicate launchers sharing an XDG Desktop File ID or identical normalized launch command.
// Sorting fixes representative selection and alias order regardless of parallel indexing order.
func deduplicateLinuxApps(apps []appInfo, roots []string) []appInfo {
	ordered := make([]appInfo, 0, len(apps))
	for _, info := range apps {
		if info.desktopHidden {
			continue
		}
		ordered = append(ordered, info)
	}

	slices.SortFunc(ordered, func(a, b appInfo) int {
		aPriority, _ := linuxDesktopRootMatch(a.Path, roots)
		bPriority, _ := linuxDesktopRootMatch(b.Path, roots)
		if order := cmp.Compare(aPriority, bPriority); order != 0 {
			return order
		}
		if order := strings.Compare(appPathMatchKey(a.Path), appPathMatchKey(b.Path)); order != 0 {
			return order
		}
		if order := strings.Compare(a.Name, b.Name); order != 0 {
			return order
		}
		return strings.Compare(a.Path, b.Path)
	})

	type pathKey struct{ appType, path string }
	byPath := make(map[pathKey]int)
	byDesktopID := make(map[string]int)
	byLaunch := make(map[string]int)
	result := make([]appInfo, 0, len(ordered))

	for _, info := range ordered {
		path := pathKey{string(info.Type), appPathMatchKey(info.Path)}
		_, desktopID := linuxDesktopRootMatch(info.Path, roots)

		index, found := byPath[path]
		if !found && desktopID != "" {
			index, found = byDesktopID[desktopID]
		}
		if !found && info.launchKey != "" {
			index, found = byLaunch[info.launchKey]
		}

		if !found {
			index = len(result)
			info.SearchableNames = slices.Clone(info.SearchableNames)
			result = append(result, info)
		} else {
			result[index].SearchableNames = append(result[index].SearchableNames, info.GetSearchCandidates(info.Name)...)
		}

		if path.path != "" {
			if _, exists := byPath[path]; !exists {
				byPath[path] = index
			}
		}
		if desktopID != "" {
			if _, exists := byDesktopID[desktopID]; !exists {
				byDesktopID[desktopID] = index
			}
		}
		if info.launchKey != "" {
			if _, exists := byLaunch[info.launchKey]; !exists {
				byLaunch[info.launchKey] = index
			}
		}
	}

	for i := range result {
		result[i].SearchableNames = util.UniqueStrings(result[i].SearchableNames)
		slices.Sort(result[i].SearchableNames)
	}
	return result
}

// linuxDesktopRootMatch returns the XDG root priority index and freedesktop Desktop File ID
// (relative path with '/' replaced by '-') for a .desktop file under roots.
func linuxDesktopRootMatch(path string, roots []string) (int, string) {
	cleanPath := filepath.Clean(strings.TrimSpace(path))
	if cleanPath == "" || cleanPath == "." {
		return len(roots), ""
	}
	for i, root := range roots {
		cleanRoot := filepath.Clean(strings.TrimSpace(root))
		if cleanRoot == "" || cleanRoot == "." {
			continue
		}
		rel, err := filepath.Rel(cleanRoot, cleanPath)
		if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		desktopID := ""
		if strings.HasSuffix(strings.ToLower(rel), ".desktop") {
			desktopID = strings.ReplaceAll(rel, string(filepath.Separator), "-")
		}
		return i, desktopID
	}
	return len(roots), ""
}

// linuxDesktopVisibleInSession evaluates freedesktop OnlyShowIn/NotShowIn against XDG_CURRENT_DESKTOP.
// Entries are matched left-to-right so more specific desktop names override fallback names (e.g. ubuntu:GNOME).
func linuxDesktopVisibleInSession(onlyShowIn, notShowIn, currentDesktop string) bool {
	only := splitLinuxDesktopList(onlyShowIn, ";")
	not := splitLinuxDesktopList(notShowIn, ";")
	if len(only) == 0 && len(not) == 0 {
		return true
	}
	for _, desktop := range splitLinuxDesktopList(currentDesktop, ":") {
		if containsLinuxDesktopFold(only, desktop) {
			return true
		}
		if containsLinuxDesktopFold(not, desktop) {
			return false
		}
	}
	return len(only) == 0
}

func splitLinuxDesktopList(raw, sep string) []string {
	parts := strings.Split(strings.TrimSpace(raw), sep)
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			result = append(result, part)
		}
	}
	return result
}

func containsLinuxDesktopFold(list []string, target string) bool {
	for _, item := range list {
		if strings.EqualFold(item, target) {
			return true
		}
	}
	return false
}

// buildLinuxDesktopLaunchKey normalizes Exec, working directory, and Terminal into a canonical key.
// Entries with entry-specific expansions (%c/%k/%i) or malformed quoting return an empty (opaque) key.
func buildLinuxDesktopLaunchKey(execLine, workingDir string, terminal bool) string {
	tokens, ok := splitLinuxDesktopExec(execLine)
	if !ok || len(tokens) == 0 {
		return ""
	}

	argv := make([]string, 0, len(tokens))
	for _, token := range tokens {
		normalized, drop, opaque := normalizeLinuxExecToken(token)
		if opaque {
			return ""
		}
		if drop {
			continue
		}
		argv = append(argv, normalized)
	}
	if len(argv) == 0 {
		return ""
	}

	argv[0] = normalizeLinuxExecutable(argv[0])
	if filepath.Base(argv[0]) == "env" {
		for i := 1; i < len(argv); i++ {
			if strings.HasPrefix(argv[i], "-") {
				break
			}
			if linuxDesktopEnvAssignment(argv[i]) {
				continue
			}
			argv[i] = normalizeLinuxExecutable(argv[i])
			break
		}
	}

	dir := strings.TrimSpace(workingDir)
	if dir != "" {
		dir = filepath.Clean(dir)
	}

	encoded, err := json.Marshal(linuxDesktopLaunchKey{
		Argv:     argv,
		Dir:      dir,
		Terminal: terminal,
	})
	if err != nil {
		return ""
	}
	return string(encoded)
}

// splitLinuxDesktopExec tokenizes a desktop entry Exec value using freedesktop quoting rules.
func splitLinuxDesktopExec(line string) ([]string, bool) {
	var tokens []string
	var current strings.Builder
	inToken := false
	inDouble := false
	inSingle := false

	for i := 0; i < len(line); i++ {
		ch := line[i]
		switch {
		case inDouble:
			if ch == '\\' && i+1 < len(line) {
				next := line[i+1]
				if next == '"' || next == '`' || next == '$' || next == '\\' {
					current.WriteByte(next)
					i++
					continue
				}
			}
			if ch == '"' {
				inDouble = false
				continue
			}
			current.WriteByte(ch)
		case inSingle:
			if ch == '\'' {
				inSingle = false
				continue
			}
			current.WriteByte(ch)
		default:
			if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' {
				if inToken {
					tokens = append(tokens, current.String())
					current.Reset()
					inToken = false
				}
				continue
			}
			if ch == '"' {
				inDouble = true
				inToken = true
				continue
			}
			if ch == '\'' {
				inSingle = true
				inToken = true
				continue
			}
			if ch == '\\' && i+1 < len(line) {
				i++
				current.WriteByte(line[i])
				inToken = true
				continue
			}
			current.WriteByte(ch)
			inToken = true
		}
	}

	if inDouble || inSingle {
		return nil, false
	}
	if inToken {
		tokens = append(tokens, current.String())
	}
	return tokens, true
}

// normalizeLinuxExecToken strips standalone file/URL field codes (%f/%F/%u/%U etc.) that expand
// to nothing during a bare app launch, unescapes %%, and marks entry-specific %c/%k/%i as opaque.
func normalizeLinuxExecToken(token string) (string, bool, bool) {
	switch token {
	case "%f", "%F", "%u", "%U", "%d", "%D", "%n", "%N", "%v", "%m":
		return "", true, false
	}

	var b strings.Builder
	b.Grow(len(token))
	for i := 0; i < len(token); i++ {
		if token[i] == '%' && i+1 < len(token) {
			next := token[i+1]
			if next == '%' {
				b.WriteByte('%')
				i++
				continue
			}
			if next == 'c' || next == 'k' || next == 'i' {
				return "", false, true
			}
			b.WriteByte('%')
			b.WriteByte(next)
			i++
			continue
		}
		b.WriteByte(token[i])
	}
	return b.String(), false, false
}

// normalizeLinuxExecutable resolves bare commands via PATH and canonicalizes only the parent
// directory symlink (so /bin/foo matches /usr/bin/foo on usrmerge distros), without resolving
// the executable's own symlink (preserving argv[0]-sensitive tools like kinfocenter -> systemsettings).
func normalizeLinuxExecutable(cmd string) string {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return ""
	}
	resolved := cmd
	if !strings.ContainsRune(cmd, filepath.Separator) {
		if lookedUp, err := exec.LookPath(cmd); err == nil {
			resolved = lookedUp
		}
	}
	resolved = filepath.Clean(resolved)
	if !filepath.IsAbs(resolved) {
		return resolved
	}
	if realDir, err := filepath.EvalSymlinks(filepath.Dir(resolved)); err == nil {
		return filepath.Join(realDir, filepath.Base(resolved))
	}
	return resolved
}
