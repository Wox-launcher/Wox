package settingsrpc

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"reflect"
	"testing"
	"time"

	"wox/common"
	"wox/i18n"
	"wox/internal/rpc"
	"wox/ui/contract"
)

type testCore struct {
	Services
	themes  []contract.ThemeCatalogItem
	saved   chan [3]string
	stopped chan struct{}
}

func (s *testCore) GeneralSettings(context.Context, string) (contract.GeneralSettings, error) {
	return contract.GeneralSettings{MainHotkey: "Alt+Space"}, nil
}

func (s *testCore) TryRecoverMainHotkey(_ context.Context, session string, request contract.MainHotkeyRecovery) (contract.MainHotkeyStatus, error) {
	if session == "primary" && request.Expected == "Alt+Space" && request.Hotkey == "Ctrl+Space" {
		return contract.MainHotkeyAwaitingPress, nil
	}
	return contract.MainHotkeyUnavailable, nil
}

func (s *testCore) UpdateGeneralSetting(_ context.Context, session, key, value string) error {
	s.saved <- [3]string{session, key, value}
	return nil
}

func (s *testCore) UpdatePluginSettings(context.Context, string, string, map[string]string) error {
	return &contract.PluginSettingUpdateError{Key: "hotkey", Err: errors.New("taken")}
}

func (s *testCore) ChangeLanguage(_ context.Context, _ string, _ i18n.LangCode, progress func(i18n.PackProgress)) error {
	progress(i18n.PackProgress{Received: 42})
	return nil
}

func (s *testCore) CreateDataBackup(context.Context, string) error {
	return contract.ErrBackupInProgress
}

func (s *testCore) WatchDataBackup(_ context.Context, _ string, changed func(bool, error)) func() {
	changed(false, errors.New("disk full"))
	return func() { s.stopped <- struct{}{} }
}

func (s *testCore) InstalledThemePreview(_ context.Context, _, id string) common.Theme {
	return common.Theme{ThemeId: id, IsSystem: true, IsInstalled: true, AssetFiles: map[string][]byte{"icon.png": {1, 2, 3}}}
}

// testSession exercises the real codecs and reader loops without opening a native window.
func testSession(t *testing.T) (*testCore, *Client) {
	t.Helper()
	left, right := net.Pipe()
	server, child := rpc.New(left), rpc.New(right)
	t.Cleanup(server.Close)
	t.Cleanup(child.Close)
	core := &testCore{saved: make(chan [3]string, 1), stopped: make(chan struct{}, 2)}
	ServeCore(server, core)
	client := NewClient(child)
	go server.Serve()
	go child.Serve()
	return core, client
}

// Exercise the generated client, including state omitted from public JSON documents.
func TestSettingsRoundTrip(t *testing.T) {
	core, client := testSession(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if v, err := client.GeneralSettings(ctx, "primary"); err != nil || v.MainHotkey != "Alt+Space" {
		t.Fatalf("read: %q %v", v.MainHotkey, err)
	}
	request := contract.MainHotkeyRecovery{Expected: "Alt+Space", Hotkey: "Ctrl+Space"}
	if recovered, err := client.TryRecoverMainHotkey(ctx, "primary", request); err != nil || recovered != contract.MainHotkeyAwaitingPress {
		t.Fatalf("hotkey recovery lost the stored or staged shortcut: %v %v", recovered, err)
	}
	if err := client.UpdateGeneralSetting(ctx, "primary", "LogLevel", "INFO"); err != nil {
		t.Fatal(err)
	}
	if got := <-core.saved; got != [3]string{"primary", "LogLevel", "INFO"} {
		t.Fatal(got)
	}
	var field *contract.PluginSettingUpdateError
	if err := client.UpdatePluginSettings(ctx, "primary", "plugin", nil); !errors.As(err, &field) || field.Key != "hotkey" || field.Error() != "taken" {
		t.Fatalf("field error: %v", err)
	}
	if err := client.CreateDataBackup(ctx, "primary"); !errors.Is(err, contract.ErrBackupInProgress) {
		t.Fatal(err)
	}
	theme := client.InstalledThemePreview(ctx, "primary", "demo")
	if !theme.IsInstalled || !theme.IsSystem || theme.ThemeId != "demo" || len(theme.AssetFiles["icon.png"]) != 3 {
		t.Fatal("lost private theme fields")
	}
	progress := make(chan int64, 1)
	if err := client.ChangeLanguage(ctx, "primary", i18n.LangCodeEnUs, func(p i18n.PackProgress) { progress <- p.Received }); err != nil {
		t.Fatal(err)
	}
	select {
	case n := <-progress:
		if n != 42 {
			t.Fatal(n)
		}
	default:
		t.Fatal("reply overtook progress")
	}
}

// An abrupt disconnect must release the same subscription as an explicit cancellation.
func TestBackupWatchLifetime(t *testing.T) {
	core, client := testSession(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for _, disconnect := range []bool{false, true} {
		events := make(chan error, 1)
		stop := client.WatchDataBackup(ctx, "primary", func(_ bool, err error) { events <- err })
		select {
		case err := <-events:
			if err == nil || err.Error() != "disk full" {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		if disconnect {
			client.peer.Close()
		} else {
			stop()
		}
		select {
		case <-core.stopped:
		case <-ctx.Done():
			t.Fatal("subscription leaked")
		}
	}
}

func (s *testCore) Themes(context.Context, string, contract.ThemeCatalog) ([]contract.ThemeCatalogItem, error) {
	return s.themes, nil
}

// A file-backed summary must survive the settings process boundary alongside full themes.
func TestInstalledThemeCatalogRoundTrip(t *testing.T) {
	core, client := testSession(t)
	core.themes = []contract.ThemeCatalogItem{{Theme: common.Theme{ThemeId: "builtin", IsSystem: true}}}
	for _, raw := range []string{
		`{"SchemaVersion":2,"ThemeId":"art","ThemeName":"Art","BaseBackgroundColor":"#111111","BaseTextColor":"#ffffff","BaseAccentColor":"#ffffff","Surfaces":{"App":{"Background":{"Source":"frame.png","Mode":"stretch"}}}}`,
		`{"SchemaVersion":3,"ThemeId":"drawing","ThemeName":"Drawing","Base":{"BackgroundColor":"#222222","TextColor":"#eeeeee","AccentColor":"#112233"},"Surfaces":{"App":{"WoxView":{"Background":{"View":{"version":1,"root":{"type":"view"}}}}}}}`,
	} {
		var theme common.Theme
		if err := json.Unmarshal([]byte(raw), &theme); err != nil {
			t.Fatal(err)
		}
		theme.IsInstalled = true
		core.themes = append(core.themes, contract.ThemeCatalogItem{Theme: theme.CatalogSummary(), IsUpgradable: true})
	}
	rows, err := client.Themes(t.Context(), "primary", contract.ThemeCatalogInstalled)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || !rows[0].Theme.IsSystem || rows[0].Theme.IsCatalogSummary() {
		t.Fatal("lost mixed catalog")
	}
	for i, row := range rows[1:] {
		want := core.themes[i+1]
		if !reflect.DeepEqual(row, want) {
			t.Errorf("catalog row for %s changed during RPC", want.Theme.ThemeId)
		}
	}
}
