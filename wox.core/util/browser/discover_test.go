package browser

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"wox/common"
)

func TestIsBrowserExtensionURL(t *testing.T) {
	cases := map[string]bool{
		"ext+container:name=work&url=https://example.com": true,
		"EXT+CONTAINER:name=personal":                     true,
		"web+custom:query=wox":                            true,
		"  web+reader:https://example.com  ":              true,
		"ext+container:":                                  false,
		"web+:":                                           false,
		"https://example.com":                             false,
		"http://example.com":                              false,
		"obsidian://open?vault=notes":                     false,
		"vscode://file/tmp/a.go":                          false,
		"mailto:user@example.com":                         false,
		"":                                                false,
		"1ext+bad:value":                                  false,
		"ext +bad:value":                                  false,
	}
	for raw, want := range cases {
		if got := isBrowserExtensionURL(raw); got != want {
			t.Errorf("isBrowserExtensionURL(%q) = %v, want %v", raw, got, want)
		}
	}
}

func TestInferPrivateFamily(t *testing.T) {
	cases := []struct {
		hints []string
		want  string
	}{
		{[]string{"Firefox Nightly", `C:\Program Files\Firefox Nightly\firefox.exe`}, BrowserIDFirefox},
		{[]string{"org.mozilla.nightly", "Firefox Nightly"}, BrowserIDFirefox},
		{[]string{"Firefox Developer Edition"}, BrowserIDFirefox},
		{[]string{"Zen Browser", "app.zen-browser.zen"}, BrowserIDFirefox},
		{[]string{"zen.exe"}, BrowserIDFirefox},
		{[]string{"Floorp"}, BrowserIDFirefox},
		{[]string{"LibreWolf"}, BrowserIDFirefox},
		{[]string{"Microsoft Edge Beta", `C:\Program Files\Microsoft\Edge Beta\Application\msedge.exe`}, BrowserIDEdge},
		{[]string{"Google Chrome Canary"}, BrowserIDChrome},
		{[]string{"Vivaldi"}, BrowserIDChrome},
		{[]string{"Arc", "company.thebrowser.Browser"}, BrowserIDChrome},
		{[]string{"Citizen Browser"}, ""},
		{[]string{"Search App"}, ""},
		{[]string{"Safari", "com.apple.Safari"}, ""},
		{[]string{"Orion"}, ""},
		{[]string{"org.gnome.Epiphany"}, ""},
	}
	for _, tc := range cases {
		if got := inferPrivateFamily(tc.hints...); got != tc.want {
			t.Errorf("inferPrivateFamily(%v) = %q, want %q", tc.hints, got, tc.want)
		}
	}
}

func TestExtractWindowsCommandExecutable(t *testing.T) {
	getenv := func(name string) string {
		switch name {
		case "ProgramFiles":
			return `C:\Program Files`
		case "LOCALAPPDATA":
			return `C:\Users\Alice\AppData\Local`
		default:
			return ""
		}
	}
	cases := map[string]string{
		`"C:\Program Files\Firefox Nightly\firefox.exe" -osint -url "%1"`:    `C:\Program Files\Firefox Nightly\firefox.exe`,
		`"%ProgramFiles%\Mozilla Firefox\firefox.exe"`:                       `C:\Program Files\Mozilla Firefox\firefox.exe`,
		`C:\Program Files\Vivaldi\Application\vivaldi.exe --single-arg "%1"`: `C:\Program Files\Vivaldi\Application\vivaldi.exe`,
		`%LOCALAPPDATA%\Programs\Opera\opera.exe`:                            `C:\Users\Alice\AppData\Local\Programs\Opera\opera.exe`,
		`  `: ``,
	}
	for cmd, want := range cases {
		if got := extractWindowsCommandExecutable(cmd, getenv); got != want {
			t.Errorf("extractWindowsCommandExecutable(%q) = %q, want %q", cmd, got, want)
		}
	}
}

func TestBuildWindowsDiscoveredBrowsers(t *testing.T) {
	existing := map[string]bool{
		`c:\program files\mozilla firefox\firefox.exe`:    true,
		`c:\program files\firefox nightly\firefox.exe`:    true,
		`c:\program files\vivaldi\vivaldi.exe`:            true,
		`c:\program files\google\chrome\chrome.exe`:       true,
		`c:\program files\internet explorer\iexplore.exe`: true,
	}
	fileExists := func(p string) bool { return existing[normalizeExeDedupKey(p)] }
	entries := []windowsRegistryBrowser{
		{SubkeyName: "IEXPLORE.EXE", DisplayName: "Internet Explorer", Command: `"C:\Program Files\Internet Explorer\iexplore.exe"`},
		{SubkeyName: "Firefox-NIGHTLY", DisplayName: "Firefox Nightly", Command: `"C:\Program Files\Firefox Nightly\firefox.exe" -osint -url "%1"`},
		{SubkeyName: "Firefox-STABLE", DisplayName: "Firefox", Command: `"C:\Program Files\Mozilla Firefox\firefox.exe" -osint -url "%1"`},
		// Duplicate HKLM entry pointing at the same executable.
		{SubkeyName: "Firefox-DUP", DisplayName: "Firefox", Command: `"C:\Program Files\Mozilla Firefox\firefox.exe"`},
		{SubkeyName: "Vivaldi", DisplayName: "Vivaldi", Command: `"C:\Program Files\Vivaldi\vivaldi.exe"`},
		{SubkeyName: "Missing", DisplayName: "Missing Browser", Command: `"C:\Missing\browser.exe"`},
	}
	fallbacks := func(id string) []string {
		if id == BrowserIDChrome {
			return []string{`C:\Program Files\Google\Chrome\chrome.exe`}
		}
		return nil
	}

	got := buildWindowsDiscoveredBrowsers(entries, fileExists, os.Getenv, fallbacks)
	if len(got) != 4 {
		t.Fatalf("got %d browsers: %+v", len(got), got)
	}
	// Canonical browsers come first in SupportedBrowsers order: chrome, firefox.
	if got[0].ID != BrowserIDChrome || got[1].ID != BrowserIDFirefox {
		t.Fatalf("unexpected canonical order: %+v", got)
	}
	if got[1].Icon.ImageType != common.WoxImageTypeSvg {
		t.Fatalf("canonical firefox should keep SVG icon, got %q", got[1].Icon.ImageType)
	}
	// Non-canonical discovered browsers follow, sorted by label.
	if got[2].ID != "win:firefox-nightly" || got[2].Label != "Firefox Nightly" || got[2].PrivateFamily != BrowserIDFirefox {
		t.Fatalf("unexpected nightly entry: %+v", got[2])
	}
	if got[2].Icon.ImageType != common.WoxImageTypeFileIcon {
		t.Fatalf("discovered nightly should use fileicon, got %q", got[2].Icon.ImageType)
	}
	if got[3].ID != "win:vivaldi" || got[3].Label != "Vivaldi" || got[3].PrivateFamily != BrowserIDChrome {
		t.Fatalf("unexpected vivaldi entry: %+v", got[3])
	}
}

func TestBuildMacDiscoveredBrowsers(t *testing.T) {
	dirs := map[string]bool{
		"/Applications/Firefox.app":                     true,
		"/Applications/Firefox Nightly.app":             true,
		"/Users/alice/Applications/Firefox Nightly.app": true,
		"/Applications/Zen.app":                         true,
		"/Users/alice/.Trash/Google Chrome.app":         true,
		"/System/Applications/Safari.app":               true,
		"/tmp/DerivedData/MyBrowser.app":                true,
		"/Applications/iTerm.app":                       true,
	}
	// filepath.Clean uses the test host's separators even for macOS fixtures.
	dirExists := func(p string) bool { return dirs[filepath.ToSlash(p)] }
	entries := []macDiscoveredApp{
		{Path: "/Users/alice/Applications/Firefox Nightly.app", BundleID: "org.mozilla.nightly", Name: "Firefox Nightly"},
		{Path: "/Applications/Firefox Nightly.app", BundleID: "org.mozilla.nightly", Name: "Firefox Nightly"},
		{Path: "/Applications/Firefox.app", BundleID: "org.mozilla.firefox", Name: "Firefox"},
		{Path: "/Applications/Zen.app", BundleID: "app.zen-browser.zen", Name: "Zen"},
		{Path: "/Applications/iTerm.app", BundleID: "com.googlecode.iterm2", Name: "iTerm2", HTTPSRank: "Alternate"},
		{Path: "/Users/alice/.Trash/Google Chrome.app", BundleID: "com.google.Chrome", Name: "Google Chrome"},
		{Path: "/tmp/DerivedData/MyBrowser.app", BundleID: "com.example.mybrowser", Name: "MyBrowser"},
	}
	fallbacks := func(id string) []string {
		if id == BrowserIDSafari {
			return []string{"/System/Applications/Safari.app"}
		}
		return nil
	}

	got := buildMacDiscoveredBrowsers(entries, dirExists, fallbacks)
	if len(got) != 4 {
		t.Fatalf("got %d browsers: %+v", len(got), got)
	}
	if got[0].ID != BrowserIDFirefox || got[1].ID != BrowserIDSafari {
		t.Fatalf("unexpected canonical order: %+v", got)
	}
	if got[2].ID != "mac:org.mozilla.nightly" || filepath.ToSlash(got[2].Executable) != "/Applications/Firefox Nightly.app" || got[2].PrivateFamily != BrowserIDFirefox {
		t.Fatalf("expected /Applications precedence for Firefox Nightly, got %+v", got[2])
	}
	if got[3].ID != "mac:app.zen-browser.zen" || got[3].PrivateFamily != BrowserIDFirefox {
		t.Fatalf("unexpected Zen entry: %+v", got[3])
	}
}

func TestParseLinuxDesktopEntryAndExec(t *testing.T) {
	raw := []byte(`[Desktop Entry]
Type=Application
Name=Zen Browser
Icon=app.zen_browser.zen
Exec=/usr/bin/flatpak run --branch=stable --arch=x86_64 app.zen_browser.zen @@u %u @@
Categories=Network;WebBrowser;
MimeType=text/html;x-scheme-handler/http;x-scheme-handler/https;
`)
	entry := parseLinuxDesktopEntryData("app.zen_browser.zen.desktop", "/tmp/zen.desktop", raw)
	if !isLinuxWebBrowserDesktopEntry(entry) {
		t.Fatalf("expected valid browser entry: %+v", entry)
	}
	exe, args, ok := parseLinuxDesktopExec(entry.Exec)
	if !ok || exe != "/usr/bin/flatpak" {
		t.Fatalf("parseLinuxDesktopExec = (%q, %v, %v)", exe, args, ok)
	}
	wantArgs := []string{"run", "--branch=stable", "--arch=x86_64", "app.zen_browser.zen"}
	if !stringSlicesEqual(args, wantArgs) {
		t.Fatalf("args = %#v, want %#v", args, wantArgs)
	}
}

func TestBuildLinuxDiscoveredBrowsers(t *testing.T) {
	userDir := t.TempDir()
	sysDir := t.TempDir()

	writeFile := func(dir, name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	writeFile(userDir, "firefox-nightly.desktop", `[Desktop Entry]
Type=Application
Name=Firefox Nightly
Icon=firefox-nightly
Exec=firefox-nightly %u
Categories=Network;WebBrowser;
MimeType=text/html;x-scheme-handler/http;x-scheme-handler/https;
`)
	writeFile(sysDir, "firefox-nightly.desktop", `[Desktop Entry]
Type=Application
Name=Firefox Nightly System Override
Exec=/usr/bin/should-not-win %u
Categories=Network;WebBrowser;
MimeType=text/html;x-scheme-handler/https;
`)
	writeFile(sysDir, "firefox.desktop", `[Desktop Entry]
Type=Application
Name=Firefox
Exec=firefox %u
Categories=Network;WebBrowser;
MimeType=text/html;x-scheme-handler/http;x-scheme-handler/https;
`)
	writeFile(sysDir, "hidden.desktop", `[Desktop Entry]
Type=Application
Name=Hidden Browser
NoDisplay=true
Exec=firefox %u
Categories=WebBrowser;
MimeType=x-scheme-handler/https;
`)
	writeFile(sysDir, "not-a-browser.desktop", `[Desktop Entry]
Type=Application
Name=Some Mailer
Exec=mailer %u
Categories=Network;Email;
MimeType=x-scheme-handler/mailto;
`)

	lookPath := func(name string) (string, error) {
		switch name {
		case "firefox-nightly":
			return "/opt/firefox-nightly/firefox", nil
		case "firefox":
			return "/usr/bin/firefox", nil
		default:
			return "", errors.New("not found")
		}
	}

	got := buildLinuxDiscoveredBrowsers([]string{userDir, sysDir}, lookPath, nil, getLinuxBrowserCandidateCommands)
	if len(got) != 2 {
		t.Fatalf("got %d browsers: %+v", len(got), got)
	}
	if got[0].ID != BrowserIDFirefox || got[0].Executable != "/usr/bin/firefox" {
		t.Fatalf("unexpected canonical firefox: %+v", got[0])
	}
	if got[1].ID != "linux:firefox-nightly.desktop" || got[1].Label != "Firefox Nightly" || got[1].Executable != "/opt/firefox-nightly/firefox" || got[1].PrivateFamily != BrowserIDFirefox {
		t.Fatalf("unexpected nightly entry: %+v", got[1])
	}
}

func TestOpenURLWithDepsDispatchMatrix(t *testing.T) {
	nightly := browserLaunchTarget{
		ID:            "win:firefox-nightly",
		Executable:    `C:\Program Files\Firefox Nightly\firefox.exe`,
		PrivateFamily: BrowserIDFirefox,
	}
	var launchedTarget browserLaunchTarget
	var launchedURL string
	var launchedPrivate bool
	var systemURL string
	reset := func() {
		launchedTarget = browserLaunchTarget{}
		launchedURL = ""
		launchedPrivate = false
		systemURL = ""
	}
	launch := func(target browserLaunchTarget, rawURL string, private bool) error {
		launchedTarget = target
		launchedURL = rawURL
		launchedPrivate = private
		return nil
	}
	openSystem := func(rawURL string) error {
		systemURL = rawURL
		return nil
	}
	resolveTarget := func(id string) (browserLaunchTarget, bool) {
		if id == nightly.ID {
			return nightly, true
		}
		return browserLaunchTarget{}, false
	}
	resolveDefault := func() (browserLaunchTarget, bool) {
		return nightly, true
	}

	// System Default + normal HTTPS goes through OS open.
	reset()
	_ = openURLWithDeps("https://example.com", "system", false, resolveTarget, resolveDefault, launch, openSystem)
	if systemURL != "https://example.com" || launchedURL != "" {
		t.Fatalf("normal https should use system open, got system=%q launch=%q", systemURL, launchedURL)
	}

	// System Default + OS custom scheme (obsidian://) goes through OS open.
	reset()
	_ = openURLWithDeps("obsidian://open?vault=notes", "", false, resolveTarget, resolveDefault, launch, openSystem)
	if systemURL != "obsidian://open?vault=notes" || launchedURL != "" {
		t.Fatalf("obsidian:// should use system open, got system=%q launch=%q", systemURL, launchedURL)
	}

	// System Default + ext+container: routes directly to default browser executable.
	reset()
	extURL := "ext+container:name=work&url=https://example.com"
	_ = openURLWithDeps(extURL, "system", false, resolveTarget, resolveDefault, launch, openSystem)
	if launchedTarget.ID != nightly.ID || launchedURL != extURL || launchedPrivate || systemURL != "" {
		t.Fatalf("ext+container should launch default browser directly, got target=%+v url=%q private=%v system=%q", launchedTarget, launchedURL, launchedPrivate, systemURL)
	}

	// System Default + private mode resolves non-canonical default browser (Firefox Nightly).
	reset()
	_ = openURLWithDeps("https://example.com", "", true, resolveTarget, resolveDefault, launch, openSystem)
	if launchedTarget.ID != nightly.ID || !launchedPrivate || systemURL != "" {
		t.Fatalf("private system default should launch nightly, got target=%+v private=%v system=%q", launchedTarget, launchedPrivate, systemURL)
	}

	// Explicit discovered browser ID launches directly.
	reset()
	_ = openURLWithDeps(extURL, nightly.ID, false, resolveTarget, resolveDefault, launch, openSystem)
	if launchedTarget.ID != nightly.ID || launchedURL != extURL || systemURL != "" {
		t.Fatalf("explicit discovered browser should launch directly, got target=%+v url=%q system=%q", launchedTarget, launchedURL, systemURL)
	}

	// Missing synced browser ID with ext+ URL falls back to local default browser, not shell.Open.
	reset()
	_ = openURLWithDeps(extURL, "linux:missing.desktop", false, resolveTarget, resolveDefault, launch, openSystem)
	if launchedTarget.ID != nightly.ID || launchedURL != extURL || systemURL != "" {
		t.Fatalf("missing synced browser with ext+ should fall back to default browser, got target=%+v url=%q system=%q", launchedTarget, launchedURL, systemURL)
	}

	// Missing synced browser ID with ordinary HTTPS falls back to shell.Open.
	reset()
	_ = openURLWithDeps("https://example.com", "linux:missing.desktop", false, resolveTarget, resolveDefault, launch, openSystem)
	if systemURL != "https://example.com" || launchedURL != "" {
		t.Fatalf("missing synced browser with https should fall back to system open, got system=%q launch=%q", systemURL, launchedURL)
	}
}
