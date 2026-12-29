package ui

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"wox/common"
	"wox/updater"
	"wox/util"
)

// The real store owns process-wide caches and paths. Exercise installation
// in a child process with an empty, disposable data directory.
func TestThemeInstallReleasedSchemas(t *testing.T) {
	if os.Getenv("WOX_THEME_RELEASE_TEST") != "1" {
		root := t.TempDir()
		t.Setenv(util.TestWoxDataDirEnv, root)
		t.Setenv(util.TestUserDataDirEnv, filepath.Join(root, "user"))
		t.Setenv(util.TestDisableTelemetryEnv, "true")
		t.Setenv("WOX_THEME_RELEASE_TEST", "1")
		cmd := exec.Command(os.Args[0], "-test.run=^TestThemeInstallReleasedSchemas$", "-test.v")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return
	}
	util.ProdEnv = "true"
	if err := util.GetLocation().Init(); err != nil {
		t.Fatal(err)
	}
	dir := util.GetLocation().GetThemeDirectory()
	if os.Getenv(util.TestUserDataDirEnv) == "" || dir != filepath.Join(os.Getenv(util.TestUserDataDirEnv), "themes") {
		t.Fatal("test location not isolated")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	manager := GetUIManager()
	store := &Store{}
	verify := func(t *testing.T, doc []byte, version int) {
		t.Helper()
		var header struct{ ThemeId string }
		if err := json.Unmarshal(doc, &header); err != nil {
			t.Fatal(err)
		}
		original, err := common.ThemeDocumentForStoreInstall(doc, common.StoreThemeManifest{Id: header.ThemeId}, updater.CURRENT_VERSION)
		if err != nil {
			t.Fatal(err)
		}
		if err = store.InstallLocal(context.Background(), original); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, header.ThemeId+".json")
		loaded, err := manager.upsertUserThemeFromFile(context.Background(), path)
		if err != nil {
			t.Fatal(err)
		}
		if loaded.SchemaVersion != version || loaded.V3 != nil || loaded.ThemeId != original.ThemeId || loaded.LightThemeId != original.LightThemeId || loaded.DarkThemeId != original.DarkThemeId || loaded.IsAutoAppearance != original.IsAutoAppearance {
			t.Fatal("legacy identity or schema changed")
		}
		for _, target := range [][2]string{{"macos", ""}, {"windows", "win10"}, {"windows", "win11"}, {"linux", "hyprland"}} {
			before, err := original.ResolveForTarget(target[0], target[1], "backgroundBlur")
			if err != nil {
				t.Fatal(err)
			}
			after, err := loaded.ResolveForTarget(target[0], target[1], "backgroundBlur")
			if err != nil {
				t.Fatal(err)
			}
			if after.SchemaVersion != version || after.V3 != nil || before.AppBackgroundColor != after.AppBackgroundColor || before.ResultItemTitleColor != after.ResultItemTitleColor || before.ResultItemPaddingLeft != after.ResultItemPaddingLeft || !reflect.DeepEqual(before.ResolvedColors(), after.ResolvedColors()) {
				t.Fatalf("rendering changed on %v", target)
			}
		}
	}
	for _, set := range []struct {
		folder         string
		version, count int
	}{{"theme_v1", 1, 4}, {"theme_v2_5_4", 2, 5}} {
		fixtures, err := filepath.Glob(filepath.Join("../common/testdata", set.folder, "*.json"))
		if err != nil || len(fixtures) != set.count {
			t.Fatalf("%s fixtures: %v, %v", set.folder, fixtures, err)
		}
		for _, fixture := range fixtures {
			t.Run(set.folder+"/"+filepath.Base(fixture), func(t *testing.T) {
				data, err := os.ReadFile(fixture)
				if err != nil {
					t.Fatal(err)
				}
				verify(t, data, set.version)
			})
		}
	}
	for _, prefix := range []string{"", `"SchemaVersion":0,`} {
		verify(t, []byte("{"+prefix+`"ThemeId":"legacy","ThemeName":"Legacy","ResultItemTitleColor":"#112233","ResultItemBorderLeft":3}`), 1)
	}
	// Exercise compact v3 persistence with a drawing that would exceed the
	// document budget after JSON indentation.
	view := `{"type":"view","props":{"style":{"width":6,"height":3,"backgroundColor":"#123456"}}}`
	group := `{"type":"stack","children":[` + strings.Repeat(view+",", 98) + view + `]}`
	for range 22 {
		group = `{"type":"stack","children":[` + group + `]}`
	}
	drawing := `{"SchemaVersion":3,"ThemeId":"dense","ThemeName":"Dense","Base":{"BackgroundColor":"#222222","TextColor":"#eeeeee","AccentColor":"#112233"},"Surfaces":{"App":{"WoxView":{"Background":{"View":{"version":1,"root":{"type":"stack","children":[` + strings.Repeat(group+",", 37) + group + `]}}}}}}}`
	th, err := common.ParseThemeDocument([]byte(drawing), updater.CURRENT_VERSION)
	if err != nil {
		t.Fatal(err)
	}
	indented, err := json.MarshalIndent(th, "", "  ")
	if err != nil || len(indented) <= common.ThemeViewMaxBytes {
		t.Fatalf("expected oversized formatted fixture: %d %v", len(indented), err)
	}
	if err = store.InstallLocal(context.Background(), th); err != nil {
		t.Fatal(err)
	}
	loaded, err := manager.upsertUserThemeFromFile(context.Background(), filepath.Join(dir, "dense.json"))
	if err != nil || loaded.V3 == nil || !loaded.HasWoxView() {
		t.Fatalf("compact drawing lost on reload: %v", err)
	}
}

// A development build can load themes above the current version floor.
// Embedded defaults must also start in a release build before a version bump.
func TestBuiltinThemeReleaseFloor(t *testing.T) {
	saved := util.ProdEnv
	t.Cleanup(func() { util.ProdEnv = saved })
	util.ProdEnv = "true"
	for _, name := range []string{"dark", "light", "glass", "jade", "auto"} {
		data, err := os.ReadFile("../resource/themes/" + name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		th, err := common.ParseThemeDocument(data, updater.CURRENT_VERSION)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if name != "auto" && (th.V3 == nil || th.ResultItemTailPaddingHorizontal == nil || *th.ResultItemTailPaddingHorizontal != 6) {
			t.Fatalf("lost v3 tail on %s", name)
		}
	}
}
