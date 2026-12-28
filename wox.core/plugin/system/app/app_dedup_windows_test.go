package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"github.com/go-ole/go-ole"
	"golang.org/x/sys/windows"
)

// TestAppsFolderExecutableDeduplication covers each resolvable namespace and source priority.
func TestAppsFolderExecutableDeduplication(t *testing.T) {
	t.Setenv("SystemRoot", `D:\Windows`)
	for _, test := range []struct {
		appID  string
		target string
	}{
		{`{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\cleanmgr.exe`, `D:\Windows\System32\cleanmgr.exe`},
		{`{d65231b0-b2f1-4857-a4ce-a8e7c6ea7d27}\odbcad32.EXE`, `D:\Windows\SysWOW64\odbcad32.EXE`},
		{`{F38BF404-1D43-42F2-9305-67DE0B28FC23}\regedit.exe`, `D:\Windows\regedit.exe`},
	} {
		t.Run(test.appID, func(t *testing.T) {
			executable := appInfo{Name: "Executable", Path: test.target, Type: AppTypeDesktop}
			folder := appInfo{Name: "Shell entry", Path: extraAppPath(test.appID), Type: AppTypeAppsFolder}
			populateAppLaunchKey(context.Background(), &executable)
			populateAppLaunchKey(context.Background(), &folder)
			if folder.launchKey == "" || folder.launchKey != executable.launchKey || folder.Path != extraAppPath(test.appID) {
				t.Fatalf("expected shared executable identity without changing Shell activation: %+v", folder)
			}
			// An opaque/custom shortcut may have a different launch key or none at all.
			// Its original launch semantics must survive replacing the default entries.
			shortcut := appInfo{Name: "Shortcut", Path: `Z:\Custom\Tool.lnk`, Type: AppTypeDesktop, shortcutTarget: appPathMatchKey(test.target)}
			variant := appInfo{Name: "Custom arguments", Path: `Z:\Custom\Variant.lnk`, Type: AppTypeDesktop, shortcutTarget: shortcut.shortcutTarget, launchKey: "custom arguments"}
			for _, test := range []struct {
				name    string
				apps    []appInfo
				want    []string
				aliases []string
			}{
				{"all sources", []appInfo{folder, executable, variant, shortcut}, []string{shortcut.Path, variant.Path}, []string{folder.Name, executable.Name}},
				{"without shortcut", []appInfo{executable, folder}, []string{folder.Path}, []string{executable.Name}},
				{"without executable", []appInfo{folder, shortcut}, []string{shortcut.Path}, []string{folder.Name}},
				{"Shell only", []appInfo{folder}, []string{folder.Path}, nil},
			} {
				t.Run(test.name, func(t *testing.T) {
					got := deduplicateWindowsApps(test.apps, nil)
					paths := make([]string, len(got))
					for i := range got {
						paths[i] = got[i].Path
					}
					if !slices.Equal(paths, test.want) {
						t.Fatalf("got %v, want %v", paths, test.want)
					}
					for _, alias := range test.aliases {
						if !slices.Contains(got[0].SearchableNames, alias) {
							t.Fatalf("lost merged alias %q: %+v", alias, got[0])
						}
					}
					slices.Reverse(test.apps)
					if reversed := deduplicateWindowsApps(test.apps, nil); !reflect.DeepEqual(got, reversed) {
						t.Fatal("discovery order changed AppsFolder deduplication")
					}
				})
			}
		})
	}
}

// TestAppsFolderDeduplicationPreservesOpaqueEntries rejects names/icons as executable identities.
func TestAppsFolderDeduplicationPreservesOpaqueEntries(t *testing.T) {
	target := filepath.Join(getWindowsSystemRoot(), "System32", "cleanmgr.exe")
	apps := []appInfo{{Name: "Disk Cleanup", Path: target, Type: AppTypeDesktop}}
	for _, appID := range []string{
		`Microsoft.Windows.DiskCleanup`,
		`Example.Package_123!App`,
		`https://example.com/cleanmgr.exe`,
		`{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\tools.msc`,
		`{UNKNOWN}\cleanmgr.exe`,
	} {
		info := appInfo{Name: "Disk Cleanup", Path: extraAppPath(appID), Type: AppTypeAppsFolder, IconSourcePath: target, launchKey: "stale", shortcutTarget: "stale"}
		populateAppLaunchKey(context.Background(), &info)
		if info.launchKey != "" || info.shortcutTarget != "" {
			t.Fatalf("opaque entry acquired an executable identity: %+v", info)
		}
		apps = append(apps, info)
	}
	if got := deduplicateWindowsApps(apps, nil); len(got) != len(apps) {
		t.Fatalf("opaque entries were merged: %+v", got)
	}
}

// TestAppsFolderDeduplicationRebuild restores launch keys from cache and promotes visible fallbacks.
func TestAppsFolderDeduplicationRebuild(t *testing.T) {
	ctx := context.Background()
	target := filepath.Join(getWindowsSystemRoot(), "System32", "cleanmgr.exe")
	folder := appInfo{Name: "Shell entry", Path: extraAppPath(`{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\cleanmgr.exe`), Type: AppTypeAppsFolder}
	executable := appInfo{Name: "Executable", Path: target, Type: AppTypeDesktop}
	encoded, err := json.Marshal(appCacheFile{Version: appCacheVersion, Apps: []appInfo{folder, executable}})
	if err != nil {
		t.Fatal(err)
	}
	cached, err := parseAppCacheContent(encoded)
	if err != nil {
		t.Fatal(err)
	}
	for i := range cached {
		populateAppLaunchKey(ctx, &cached[i])
	}
	shortcut := appInfo{Name: "Shortcut", Path: `Z:\Custom\Cleanup.lnk`, Type: AppTypeDesktop, shortcutTarget: appPathMatchKey(target)}
	a := &ApplicationPlugin{api: emptyAPIImpl{}, retriever: appRetriever, apps: append(cached, shortcut)}
	for _, test := range []struct {
		ignored []ignoredApp
		want    string
	}{
		{nil, shortcut.Path},
		{[]ignoredApp{{Path: shortcut.Path}}, folder.Path},
		{[]ignoredApp{{Path: shortcut.Path}, {Path: folder.Path}}, executable.Path},
	} {
		a.ignoredApps = test.ignored
		a.rebuildQueryEntries(ctx)
		entries, _ := a.getQueryEntriesSnapshot()
		if len(entries) != 1 || entries[0].info.Path != test.want || len(a.apps) != 3 {
			t.Fatalf("expected fallback %q and all original sources, got %+v", test.want, entries)
		}
	}
	if cached[0].launchKey == "" || cached[0].launchKey != cached[1].launchKey {
		t.Fatal("cached AppsFolder launch identity was not rebuilt")
	}
}

func TestShortcutReplacesBareExeWithoutMergingLaunchVariants(t *testing.T) {
	target := `c:\apps\pixpin.exe`
	apps := []appInfo{
		{Name: "Bare exe", Path: target, Type: AppTypeDesktop, launchKey: "default"},
		{Name: "PixPin", Path: `C:\Start\PixPin.lnk`, Type: AppTypeDesktop, launchKey: "explicit working directory", shortcutTarget: target},
		{Name: "Profile", Path: `C:\Other\Profile.lnk`, Type: AppTypeDesktop, launchKey: "custom arguments", shortcutTarget: target},
		{Name: "Special", Path: `C:\Other\Special.lnk`, Type: AppTypeDesktop, shortcutTarget: target},
	}
	result := deduplicateWindowsApps(apps, []string{`c:\start`})
	if len(result) != 3 || result[0].Name != "PixPin" || !slices.Contains(result[0].SearchableNames, "Bare exe") {
		t.Fatalf("expected all shortcuts but no bare exe: %+v", result)
	}
	// A shortcut rejected by the launch fast path can still replace a bare exe because
	// execution keeps using the original .lnk, rather than discarding its special data.
	result = deduplicateWindowsApps([]appInfo{apps[0], apps[3]}, nil)
	if len(result) != 1 || result[0].Name != "Special" {
		t.Fatalf("opaque shortcut should replace its bare exe: %+v", result)
	}
	a := &ApplicationPlugin{api: emptyAPIImpl{}, retriever: appRetriever, apps: []appInfo{apps[0], apps[1]}}
	a.ignoredApps = []ignoredApp{{Path: apps[1].Path}}
	a.rebuildQueryEntries(context.Background())
	entries, _ := a.getQueryEntriesSnapshot()
	if len(entries) != 1 || entries[0].info.Path != target {
		t.Fatal("hidden shortcut must not suppress the remaining executable")
	}
}

func TestDeduplicateWindowsAppsPreservesVariantsAndAliases(t *testing.T) {
	roots := []string{`c:\user\start`, `c:\common\start`, `c:\user\desktop`, `c:\public\desktop`}
	apps := []appInfo{
		{Name: "Executable", Path: `C:\Apps\Editor.exe`, Type: AppTypeDesktop, launchKey: "plain"},
		{Name: "Other", Path: `C:\Other\Editor.lnk`, Type: AppTypeDesktop, launchKey: "plain"},
		{Name: "Desktop", Path: `C:\User\Desktop\Editor.lnk`, Type: AppTypeDesktop, launchKey: "plain"},
		{Name: "Common", Path: `C:\Common\Start\Editor.lnk`, Type: AppTypeDesktop, launchKey: "plain"},
		{Name: "User", Path: `C:\User\Start\Editor.lnk`, SearchableNames: []string{"ExistingAlias"}, Type: AppTypeDesktop, launchKey: "plain"},
		{Name: "Profile", Path: `C:\User\Start\Profile.lnk`, Type: AppTypeDesktop, launchKey: "profile"},
		{Name: "Admin", Path: `C:\User\Start\Admin.lnk`, Type: AppTypeDesktop, launchKey: "admin"},
		{Name: "Opaque", Path: `C:\Other\Special.lnk`, Type: AppTypeDesktop},
		{Name: "Opaque alias", Path: `c:\other\SPECIAL.lnk`, Type: AppTypeDesktop},
		{Name: "Different opaque", Path: `C:\Other\Special2.lnk`, Type: AppTypeDesktop},
	}
	result := deduplicateWindowsApps(apps, roots)
	if len(result) != 5 {
		t.Fatalf("expected 5 launch groups, got %+v", result)
	}
	var representative appInfo
	for _, info := range result {
		if info.launchKey == "plain" {
			representative = info
		}
	}
	if representative.Name != "User" || representative.Path != apps[4].Path {
		t.Fatalf("wrong representative: %+v", representative)
	}
	for _, alias := range []string{"Executable", "Other", "Desktop", "Common", "ExistingAlias", "Editor", "Editor.exe"} {
		if !slices.Contains(representative.GetSearchCandidates(representative.Name), alias) {
			t.Fatalf("lost searchable alias %q", alias)
		}
	}
	if !reflect.DeepEqual(apps[4].SearchableNames, []string{"ExistingAlias"}) {
		t.Fatal("merging aliases mutated the original index")
	}
	remaining := slices.Clone(apps[:5])
	for _, want := range []string{"User", "Common", "Desktop", "Other", "Executable"} {
		groups := deduplicateWindowsApps(remaining, roots)
		if len(groups) != 1 || groups[0].Name != want {
			t.Fatalf("priority promotion: wanted %s, got %+v", want, groups)
		}
		remaining = slices.DeleteFunc(remaining, func(info appInfo) bool { return info.Name == want })
	}
	slices.Reverse(apps)
	if reordered := deduplicateWindowsApps(apps, roots); !reflect.DeepEqual(result, reordered) {
		t.Fatal("parallel discovery order changed the representatives or aliases")
	}
	// A similarly prefixed directory is not inside the user's Start Menu.
	if windowsAppEntryPriority(`C:\User\StartOther\Editor.lnk`, roots) != 3 {
		t.Fatal("directory prefix matched without a path boundary")
	}
}

func TestDeduplicationRebuildKeepsSourcesAndRemovesStaleAliases(t *testing.T) {
	ctx := context.Background()
	a := &ApplicationPlugin{api: emptyAPIImpl{}, retriever: appRetriever}
	a.apps = []appInfo{
		{Name: "Shortcut", Path: `C:\AppDedupTest\Editor.lnk`, Type: AppTypeDesktop, launchKey: "plain"},
		{Name: "Executable", Path: `C:\AppDedupTest\Editor.exe`, Type: AppTypeDesktop, launchKey: "plain"},
	}
	a.rebuildQueryEntries(ctx)
	entries, generation := a.getQueryEntriesSnapshot()
	if len(entries) != 1 || entries[0].info.Name != "Shortcut" || len(a.apps) != 2 {
		t.Fatalf("expected a merged snapshot and both original sources: %+v", entries)
	}
	// Filtering one path must leave the other launchable and exclude the hidden name from its aliases.
	a.ignoredApps = []ignoredApp{{Path: a.apps[0].Path}}
	a.rebuildQueryEntries(ctx)
	entries, _ = a.getQueryEntriesSnapshot()
	if len(entries) != 1 || entries[0].info.Name != "Executable" || slices.Contains(entries[0].info.SearchableNames, "Shortcut") {
		t.Fatalf("ignored source was merged back into results: %+v", entries)
	}
	a.ignoredApps = nil
	if !a.removeIndexedAppByPath(ctx, a.apps[0].Path) {
		t.Fatal("failed to remove representative")
	}
	a.rebuildQueryEntries(ctx)
	entries, nextGeneration := a.getQueryEntriesSnapshot()
	if len(entries) != 1 || entries[0].info.Name != "Executable" || slices.Contains(entries[0].info.SearchableNames, "Shortcut") || nextGeneration <= generation {
		t.Fatalf("deleted representative/alias survived rebuild: %+v", entries)
	}
	// Recreating an entry with different arguments adds a result instead of folding it into the old group.
	a.apps = append(a.apps, appInfo{Name: "Profile", Path: `C:\AppDedupTest\Editor.lnk`, Type: AppTypeDesktop, launchKey: "profile"})
	a.rebuildQueryEntries(ctx)
	entries, _ = a.getQueryEntriesSnapshot()
	if len(entries) != 2 {
		t.Fatalf("modified launch should have split into its own group: %+v", entries)
	}
	before := a.apps[0]
	after := before
	after.launchKey = "new launch"
	if before.equals(after) {
		t.Fatal("launch changes must invalidate the query snapshot")
	}
	// Runtime launch identities are reconstructed, not persisted as stale decisions in the app cache.
	encoded, err := json.Marshal(appCacheFile{Version: appCacheVersion, Apps: a.apps})
	if err != nil {
		t.Fatal(err)
	}
	cached, err := parseAppCacheContent(encoded)
	if err != nil || len(cached) != 2 || cached[0].launchKey != "" || cached[1].launchKey != "" {
		t.Fatalf("cache did not preserve source entries independently: %+v, %v", cached, err)
	}
}

// TestURLShortcutDeduplication merges identical .url targets across the Desktop and Start Menu.
func TestURLShortcutDeduplication(t *testing.T) {
	dir := t.TempDir()
	writeURL := func(rel, target string) string {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("[InternetShortcut]\nURL="+target+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	startMenu := writeURL("Start/Game.url", "steam://rungameid/960090")
	desktop := writeURL("Desktop/Game.url", "STEAM://RunGameID/960090")
	other := writeURL("Desktop/Other.url", "steam://rungameid/427520")

	apps := make([]appInfo, 0, 3)
	for _, path := range []string{desktop, startMenu, other} {
		info := appInfo{Name: "Game", Path: path, Type: AppTypeDesktop}
		populateAppLaunchKey(context.Background(), &info)
		if info.launchKey == "" {
			t.Fatalf("url shortcut acquired no launch identity: %+v", info)
		}
		apps = append(apps, info)
	}
	roots := []string{appPathMatchKey(filepath.Join(dir, "Start")), "", appPathMatchKey(filepath.Join(dir, "Desktop")), ""}
	got := deduplicateWindowsApps(apps, roots)
	if len(got) != 2 {
		t.Fatalf("expected one merged Game and one Other, got %+v", got)
	}
	for _, info := range got {
		if info.Path == desktop {
			t.Fatalf("desktop copy should merge into the Start Menu representative: %+v", got)
		}
	}
}

// TestPopulatedShortcutVariantsStaySeparate drives real shortcuts through
// populateAppLaunchKey: a trailing-space argument and arguments differing only
// past WScript.Shell's 1,023-character read limit must not collapse.
func TestPopulatedShortcutVariantsStaySeparate(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(getWindowsSystemRoot(), "explorer.exe")
	populate := func(name, arguments string) appInfo {
		path := filepath.Join(dir, name)
		writeDedupShortcut(t, path, target, arguments, "")
		info := appInfo{Name: name, Path: path, Type: AppTypeDesktop}
		populateAppLaunchKey(context.Background(), &info)
		if !strings.HasPrefix(info.launchKey, "{") {
			t.Fatalf("expected a strict Shell key for %s", name)
		}
		return info
	}

	plain := populate("plain.lnk", `--profile="Work"`)
	trailing := populate("trailing.lnk", `--profile="Work" `)
	if plain.launchKey == trailing.launchKey {
		t.Fatalf("trailing-space argument difference lost its strict key: %q vs %q", plain.launchKey, trailing.launchKey)
	}

	longPrefix := strings.Repeat("a", 1200)
	longWork := populate("long-work.lnk", longPrefix+" --profile=Work")
	longHome := populate("long-home.lnk", longPrefix+" --profile=Home")
	if longWork.launchKey == longHome.launchKey {
		t.Fatalf("long-argument variants lost their strict keys: %q vs %q", longWork.launchKey, longHome.launchKey)
	}
	got := deduplicateWindowsApps([]appInfo{plain, trailing, longWork, longHome}, nil)
	if len(got) != 4 {
		t.Fatalf("launch variants collapsed through populateAppLaunchKey: %+v", got)
	}
}

// Console links require Shell activation. Their full contents distinguish metadata
// and arguments past WScript.Shell's read limit without parsing the link header.
func TestOpaqueShortcutByteIdenticalDeduplication(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(getWindowsSystemRoot(), "System32", "cmd.exe")
	prefix := strings.Repeat("a", 1200)
	start := filepath.Join(dir, "Start", "Editor.lnk")
	desktop := filepath.Join(dir, "Desktop", "Copy.lnk")
	for _, path := range []string{start, desktop} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeDedupShortcut(t, start, target, prefix+" Work", "Editor")
	data, err := os.ReadFile(start)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(desktop, data, 0o644); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "Other.lnk")
	variant := filepath.Join(dir, "Variant.lnk")
	writeDedupShortcut(t, other, target, prefix+" Work", "Other description")
	writeDedupShortcut(t, variant, target, prefix+" Home", "Editor")

	var apps []appInfo
	for _, path := range []string{desktop, start, other, variant} {
		info := appInfo{Name: filepath.Base(path), Path: path, Type: AppTypeDesktop}
		populateAppLaunchKey(context.Background(), &info)
		if !strings.HasPrefix(info.launchKey, "opaque:") {
			t.Fatalf("expected content identity for %s", info.Name)
		}
		apps = append(apps, info)
	}
	roots := []string{appPathMatchKey(filepath.Dir(start)), "", appPathMatchKey(filepath.Dir(desktop)), ""}
	got := deduplicateWindowsApps(apps, roots)
	if len(got) != 3 || got[0].Path != start || !slices.Contains(got[0].SearchableNames, "Copy.lnk") {
		t.Fatalf("only exact copies should merge into the Start Menu entry: %+v", got)
	}
}

// Ambiguous files must remain separate even when an unrelated section or a
// duplicate URL field makes one of the raw lines identical.
func TestAmbiguousURLShortcutsStaySeparate(t *testing.T) {
	dir := t.TempDir()
	for _, template := range []string{
		"[Other]\nURL=steam://rungameid/222\n[InternetShortcut]\nURL=steam://rungameid/ID",
		"[InternetShortcut]\nURL=steam://rungameid/222\nURL=steam://rungameid/ID",
		"[InternetShortcut]\nURL=steam://rungameid/ID\nURL=steam://rungameid/222",
	} {
		var apps []appInfo
		for _, id := range []string{"111", "333"} {
			path := filepath.Join(dir, id+".url")
			content := strings.Replace(template, "ID", id, 1)
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			info := appInfo{Name: id, Path: path, Type: AppTypeDesktop, launchKey: "stale"}
			populateAppLaunchKey(context.Background(), &info)
			if info.launchKey != "" {
				t.Fatalf("ambiguous URL acquired key %q", info.launchKey)
			}
			apps = append(apps, info)
		}
		if got := deduplicateWindowsApps(apps, nil); len(got) != 2 {
			t.Fatalf("ambiguous shortcuts collapsed: %+v", got)
		}
	}
}

// writeDedupShortcut creates a real shortcut without launching its target.
// IShellLink avoids the extra metadata added by WScript.Shell.Save.
func writeDedupShortcut(t *testing.T, link, target, arguments, description string) {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		if oleErr, ok := err.(*ole.OleError); !ok || oleErr.Code() != oleSFalse {
			t.Fatal(err)
		}
	}
	defer ole.CoUninitialize()
	shellLink, err := ole.CreateInstance(ole.NewGUID("{00021401-0000-0000-C000-000000000046}"), ole.NewGUID("{000214F9-0000-0000-C000-000000000046}"))
	if err != nil {
		t.Fatal(err)
	}
	defer shellLink.Release()
	for _, field := range []struct {
		slot  int
		value string
	}{{20, target}, {11, arguments}, {9, ""}, {7, description}} {
		value, err := windows.UTF16PtrFromString(field.value)
		if err != nil || !dedupShortcutCOMCall(shellLink, field.slot, uintptr(unsafe.Pointer(value))) {
			t.Fatalf("set Shell link field %d: %v", field.slot, err)
		}
	}
	if !dedupShortcutCOMCall(shellLink, 15, uintptr(1)) {
		t.Fatal("set show command")
	}
	var persist *ole.IUnknown
	if err := shellLink.PutQueryInterface(ole.NewGUID("{0000010b-0000-0000-C000-000000000046}"), &persist); err != nil {
		t.Fatal(err)
	}
	defer persist.Release()
	if !dedupShortcutCOMCall(persist, 6, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(link))), 1) {
		t.Fatal("save Shell link")
	}
}

// dedupShortcutCOMCall calls a raw COM vtable slot and reports S_OK.
//
//go:uintptrescapes
func dedupShortcutCOMCall(object *ole.IUnknown, slot int, args ...uintptr) bool {
	vtable := (*[32]uintptr)(unsafe.Pointer(object.RawVTable))
	hr, _, _ := syscall.SyscallN(vtable[slot], append([]uintptr{uintptr(unsafe.Pointer(object))}, args...)...)
	return hr == 0
}
