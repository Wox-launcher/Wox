package sys

import (
	"context"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"wox/common"
	"wox/i18n"
	"wox/plugin"
	"wox/util"
	"wox/util/fuzzymatch"
)

func TestCommandExistsCachesAvailability(t *testing.T) {
	directory := t.TempDir()
	t.Setenv("PATH", directory)
	command := "wox-command-exists-test"
	if runtime.GOOS == "windows" {
		command += ".exe"
	}
	path := filepath.Join(directory, command)
	if err := os.WriteFile(path, nil, 0755); err != nil {
		t.Fatal(err)
	}
	if !commandExists(command) {
		t.Fatal("test command was not found")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if !commandExists(command) {
		t.Fatal("cached command availability was lost")
	}
}

func TestReleasePreparedSearchTextClearsCommandIndex(t *testing.T) {
	plugin := &SysPlugin{
		commandSearchIndexes: map[i18n.LangCode][][]*fuzzymatch.PreparedText{
			"en_US": {{fuzzymatch.PrepareText("lock")}},
		},
	}
	plugin.ReleasePreparedSearchText()
	if plugin.commandSearchIndexes != nil {
		t.Fatalf("released command index has %d languages, want none", len(plugin.commandSearchIndexes))
	}
}

func TestDevCommandsIncludeToolbarProgressPreview(t *testing.T) {
	for _, command := range (&SysPlugin{}).buildDevCommands() {
		if command.ID == "test_toolbar_progress" {
			if command.Action == nil || !command.PreventHideAfterAction {
				t.Fatal("toolbar progress preview must stay visible and executable")
			}
			return
		}
	}

	t.Fatal("toolbar progress preview command is missing")
}

func TestDevCommandsIncludeOpenOnboarding(t *testing.T) {
	sys := &SysPlugin{}
	for _, command := range sys.buildDevCommands() {
		if command.ID != "open_onboarding" {
			continue
		}
		action := sys.buildCommandAction(command, nil)
		if action.Action == nil {
			t.Fatal("open onboarding must be executable")
		}
		// The guide has its own window and stays open when the launcher hides.
		if action.PreventHideAfterAction {
			t.Fatal("open onboarding must allow the launcher to hide")
		}
		return
	}

	t.Fatal("open onboarding command is missing")
}

func TestCommandsIncludeConfetti(t *testing.T) {
	for _, command := range (&SysPlugin{}).buildCommands() {
		if command.ID == "confetti" {
			if command.Action == nil {
				t.Fatal("confetti command must be executable")
			}
			return
		}
	}

	t.Fatal("confetti command is missing")
}

func TestLimitSysQueryResultsKeepsHighestScoresStable(t *testing.T) {
	results := []plugin.QueryResult{{Title: "first", Score: 100}, {Title: "second", Score: 100}}
	for score := int64(31); score >= 0; score-- {
		results = append(results, plugin.QueryResult{Title: fmt.Sprintf("score-%d", score), Score: score})
	}

	limited := limitSysQueryResults(results)
	if len(limited) != sysQueryResultLimit {
		t.Fatalf("result count = %d, want %d", len(limited), sysQueryResultLimit)
	}
	if limited[0].Title != "first" || limited[1].Title != "second" || limited[len(limited)-1].Score != 4 {
		t.Fatalf("limited results did not preserve the highest scores and stable ties: %#v", limited)
	}
}

func TestSetVolumeCommandAcceptsInlinePercentage(t *testing.T) {
	percent, valid := parseVolumePercent("set volume 30")
	if !valid || percent != 30 {
		t.Fatalf("parsed volume = %d, %t, want 30, true", percent, valid)
	}

	plugin := &SysPlugin{}
	matched, _ := plugin.commandMatches(SysCommand{ID: "set-volume"}, "set volume 30", nil, nil, false)
	fixedPresetMatched, _ := plugin.commandMatches(SysCommand{ID: "set-volume-25"}, "set volume 25", nil, nil, false)
	bareNumberMatched, _ := plugin.commandMatches(SysCommand{ID: "set-volume"}, "30", nil, nil, false)
	if !matched || fixedPresetMatched || bareNumberMatched {
		t.Fatalf("matches = %t, preset matches = %t, bare number matches = %t, want true, false, false", matched, fixedPresetMatched, bareNumberMatched)
	}

	command := SysCommand{ID: "set-volume", Title: "Set Volume"}
	incompleteAction := plugin.buildCommandAction(command, nil)
	completeAction := plugin.buildCommandAction(command, map[string]string{sysCommandVolumeContextKey: "30"})
	if !incompleteAction.PreventHideAfterAction || incompleteAction.Action == nil || completeAction.PreventHideAfterAction {
		t.Fatal("incomplete volume commands must continue query input; complete commands must execute normally")
	}
}

func TestStructuredVolumeUsesArgumentAndValidatesRange(t *testing.T) {
	for _, value := range []string{"", "-1", "101", "1.5", "abc", "0", "50", "100", "50%"} {
		structure := &common.QueryHint{Elements: []common.QueryElement{{Id: "volume", Kind: common.QueryElementArgument, Value: value}}}
		query := plugin.Query{Search: "set volume 75", QueryHint: structure}
		got := buildSetVolumeContextData(query)
		_, valid := parseVolumePercent(value)
		if valid != (got[sysCommandVolumeContextKey] != "") {
			t.Fatalf("value %q context = %v", value, got)
		}
	}
}

func TestStructuredVolumeOnlyExecutesValidAction(t *testing.T) {
	executed := false
	p := &SysPlugin{commands: []SysCommand{{ID: "set-volume", Title: "Volume", BuildContextData: buildSetVolumeContextData, Action: func(context.Context, plugin.ActionContext) { executed = true }}}}
	for _, value := range []string{"", "101", "50"} {
		q := plugin.Query{QueryHint: &common.QueryHint{Elements: []common.QueryElement{{Id: "volume", Kind: "argument", Value: value}}}}
		response := p.Query(context.Background(), q)
		if executed {
			t.Fatal("query executed a volume action")
		}
		if len(response.Results) != 1 {
			t.Fatal("expected volume result only")
		}
		if value != "50" && len(response.Results[0].Actions) != 0 {
			t.Fatal("invalid value exposes an action")
		}
		if value == "50" {
			response.Results[0].Actions[0].Action(context.Background(), plugin.ActionContext{})
			if !executed {
				t.Fatal("valid action missing")
			}
		}
	}
}

// TestHibernateCommandMirrorsSleepConfirmation keeps hibernate discoverable
// next to sleep, gated by OS availability and confirmed with its own text
// instead of falling back to the shutdown confirmation.
func TestHibernateCommandMirrorsSleepConfirmation(t *testing.T) {
	plugin := &SysPlugin{}
	var command *SysCommand
	for _, candidate := range plugin.buildCommands() {
		if candidate.ID == "hibernate" {
			c := candidate
			command = &c
			break
		}
	}
	if command == nil {
		t.Fatal("hibernate command is missing")
	}
	if !command.PreventHideAfterAction || command.IsAvailable == nil || command.Action == nil || command.Icon.IsEmpty() {
		t.Fatalf("hibernate command must stay visible for confirmation, have an availability check, icon, and action: %+v", command)
	}
	if !slices.Contains(command.Aliases, "hibernate") {
		t.Fatal("hibernate search alias is missing")
	}
	if command.Title != "i18n:plugin_sys_hibernate" {
		t.Fatalf("hibernate title key = %q, want i18n:plugin_sys_hibernate", command.Title)
	}
	if !slices.Contains(command.SupportedOS, util.PlatformWindows) || !slices.Contains(command.SupportedOS, util.PlatformLinux) || slices.Contains(command.SupportedOS, util.PlatformMacOS) {
		t.Fatalf("hibernate SupportedOS = %v, want Windows and Linux only", command.SupportedOS)
	}
	if title, subtitle := plugin.getSystemPowerConfirmationText("hibernate"); title != "i18n:plugin_sys_hibernate_confirm_title" || subtitle != "i18n:plugin_sys_hibernate_confirm_subtitle" {
		t.Fatalf("hibernate confirmation text = %q, %q, want hibernate keys", title, subtitle)
	}
}

type powerCommandTestAPI struct {
	approve bool
	prompt  plugin.ConfirmOption
	plugin.API
	row plugin.QueryResult
}

// Confirm consumes exactly one decision for the current invocation.
func (a *powerCommandTestAPI) Confirm(_ context.Context, option plugin.ConfirmOption) plugin.ConfirmResult {
	a.prompt = option
	confirmed := a.approve
	a.approve = false
	return plugin.ConfirmResult{Confirmed: confirmed}
}

// TestPowerCommandConfirmationIsLocalToResult simulates a homepage restore after
// the first press and a shortcut saved by versions that persisted confirmation.
func TestPowerCommandConfirmationIsLocalToResult(t *testing.T) {
	api := &powerCommandTestAPI{}
	p := &SysPlugin{api: api}
	runs := 0
	command := SysCommand{
		ID: "hibernate", Title: "i18n:plugin_sys_hibernate", PreventHideAfterAction: true,
		Action: p.powerCommandAction("hibernate", func() (*exec.Cmd, error) {
			runs++
			return nil, nil
		}),
	}
	p.commands = []SysCommand{command}
	ctx := t.Context()
	press := func() {
		action := api.row.Actions[0]
		action.Action(ctx, plugin.ActionContext{ResultActionId: action.Id, ContextData: action.ContextData})
	}
	api.row = p.buildCommandResult(ctx, plugin.Query{}, command, 0)
	press()
	if runs != 0 || api.prompt.Title != "i18n:plugin_sys_hibernate_confirm_title" {
		t.Fatalf("first press: runs=%d, title=%q", runs, api.prompt.Title)
	}
	snapshot := maps.Clone(api.row.Restore.Data)
	if !maps.Equal(snapshot, common.ContextData{"commandId": "hibernate"}) {
		t.Fatalf("confirmation leaked into restore data: %v", snapshot)
	}
	api.approve = true
	press()
	if runs != 1 {
		t.Fatalf("second press ran the command %d times", runs)
	}
	for _, data := range []common.ContextData{snapshot, {"commandId": "hibernate", "confirmed": "true"}} {
		restored, err := p.RestoreQueryResult(ctx, plugin.RestoreQueryResultRequest{Data: data})
		if err != nil {
			t.Fatal(err)
		}
		api.row = *restored
		api.prompt = plugin.ConfirmOption{}
		press()
		if runs != 1 || api.prompt.Title != "i18n:plugin_sys_hibernate_confirm_title" {
			t.Fatalf("restored %v skipped confirmation: runs=%d, title=%q", data, runs, api.prompt.Title)
		}
	}
}

// TestRestartWoxCommandIsDiscoverable keeps app restart distinct from computer reboot.
func TestRestartWoxCommandIsDiscoverable(t *testing.T) {
	plugin := &SysPlugin{}
	for _, command := range plugin.getMetadataCommands() {
		if command.Command == "restart_wox" {
			for _, alias := range command.Aliases {
				if alias == "restart wox" {
					return
				}
			}
			t.Fatal("restart Wox search alias is missing")
		}
	}
	t.Fatal("restart Wox command is missing")
}

func TestDevCommandsIncludeToolbarActionsPreview(t *testing.T) {
	for _, command := range (&SysPlugin{}).buildDevCommands() {
		if command.ID == "test_toolbar_actions" {
			if command.Action == nil || !command.PreventHideAfterAction {
				t.Fatal("toolbar actions preview must stay visible and executable")
			}
			return
		}
	}
	t.Fatal("toolbar actions preview command is missing")
}

type stubSettingWindowUI struct {
	common.UI
	opened       []common.SettingWindowContext
	wrappedYears []int
}

func (s *stubSettingWindowUI) OpenSettingWindow(_ context.Context, windowContext common.SettingWindowContext) {
	s.opened = append(s.opened, windowContext)
}

func (s *stubSettingWindowUI) OpenWrappedWindow(_ context.Context, year int) {
	s.wrappedYears = append(s.wrappedYears, year)
}

func TestOpenWidgetSettingsCommandOpensWidgetsPage(t *testing.T) {
	p := &SysPlugin{}
	var command *SysCommand
	for _, candidate := range p.buildCommands() {
		if candidate.ID == "open_widget_settings" {
			c := candidate
			command = &c
			break
		}
	}
	if command == nil {
		t.Fatal("open_widget_settings command is missing")
	}
	if !command.PreventHideAfterAction || command.Action == nil || command.Icon.IsEmpty() {
		t.Fatalf("open_widget_settings command must stay visible, have an icon, and be executable: %+v", command)
	}

	foundMetadata := false
	for _, metadata := range p.getMetadataCommands() {
		if metadata.Command == "open_widget_settings" {
			foundMetadata = true
			hasWidgetsAlias := false
			for _, alias := range metadata.Aliases {
				if alias == "widgets" {
					hasWidgetsAlias = true
					break
				}
			}
			if !hasWidgetsAlias {
				t.Fatal("open_widget_settings metadata is missing widgets alias")
			}
			break
		}
	}
	if !foundMetadata {
		t.Fatal("open_widget_settings metadata command is missing")
	}

	manager := plugin.GetPluginManager()
	previousUI := manager.GetUI()
	stubUI := &stubSettingWindowUI{}
	manager.AttachUI(stubUI)
	t.Cleanup(func() {
		manager.AttachUI(previousUI)
	})

	command.Action(context.Background(), plugin.ActionContext{})
	if len(stubUI.opened) != 1 || stubUI.opened[0] != (common.SettingWindowContext{Path: "/general/widgets"}) {
		t.Fatalf("opened setting windows = %+v, want [/general/widgets]", stubUI.opened)
	}
}

func TestWrapped2026CommandAvailabilityWindow(t *testing.T) {
	prevNow := wrappedNow
	t.Cleanup(func() {
		wrappedNow = prevNow
	})

	p := &SysPlugin{}
	var command *SysCommand
	for _, candidate := range p.buildCommands() {
		if candidate.ID == "wrapped_2026" {
			c := candidate
			command = &c
			break
		}
	}
	if command == nil {
		t.Fatal("wrapped_2026 command is missing")
	}
	if !command.PreventHideAfterAction || command.IsAvailable == nil || command.Action == nil || command.Icon.IsEmpty() {
		t.Fatalf("wrapped_2026 command must stay visible during handoff, have an availability check, icon, and action: %+v", command)
	}

	cases := []struct {
		name string
		at   time.Time
		want bool
	}{
		{"before window", time.Date(2026, 12, 14, 23, 59, 0, 0, time.Local), false},
		{"start of window", time.Date(2026, 12, 15, 0, 0, 0, 0, time.Local), true},
		{"end of window", time.Date(2027, 1, 15, 23, 59, 0, 0, time.Local), true},
		{"after window", time.Date(2027, 1, 16, 0, 0, 0, 0, time.Local), false},
	}
	for _, tc := range cases {
		wrappedNow = func() time.Time { return tc.at }
		if got := command.IsAvailable(); got != tc.want {
			t.Fatalf("%s (%s): IsAvailable = %v, want %v", tc.name, tc.at.Format(time.RFC3339), got, tc.want)
		}
	}

	manager := plugin.GetPluginManager()
	previousUI := manager.GetUI()
	stubUI := &stubSettingWindowUI{}
	manager.AttachUI(stubUI)
	t.Cleanup(func() {
		manager.AttachUI(previousUI)
	})

	command.Action(context.Background(), plugin.ActionContext{})
	if len(stubUI.wrappedYears) != 1 || stubUI.wrappedYears[0] != 2026 {
		t.Fatalf("opened wrapped years = %+v, want [2026]", stubUI.wrappedYears)
	}
}
