//go:build wox_ui_smoke

package data

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"wox/test/automationdriver"
	"wox/test/smoke"
	woxwidget "wox/ui/widget"
)

// Test001SettingDataLogLevel verifies that the Data page log level controls real query logging.
func Test001SettingDataLogLevel(t *testing.T) {
	smoke.Case(t, func(ctx context.Context, client *automationdriver.Client) {
		logPath := filepath.Join(os.Getenv(automationdriver.SharedDataDirectoryEnvironment), "log", "wox.log")
		smoke.ShowLauncher(t, ctx, client)
		openDataSettings(t, ctx, client)
		setLogLevel(t, ctx, client, "DEBUG")
		if err := client.Hide(ctx); err != nil {
			t.Fatalf("close Data settings after selecting DEBUG: %v", err)
		}

		smoke.ShowLauncher(t, ctx, client)
		debugLogs := logsForQuery(t, ctx, client, logPath, "smoke-debug-query")
		if !strings.Contains(debugLogs, "[DBG]") || !strings.Contains(debugLogs, "[INF]") {
			t.Fatal("DEBUG logging must record both DEBUG and INFO entries during the query")
		}

		if err := client.OpenSettings(ctx, "/data"); err != nil {
			t.Fatalf("reopen Data settings: %v", err)
		}
		waitForDataSettings(t, ctx, client)
		setLogLevel(t, ctx, client, "INFO")
		if err := client.Hide(ctx); err != nil {
			t.Fatalf("close Data settings after selecting INFO: %v", err)
		}

		smoke.ShowLauncher(t, ctx, client)
		infoLogs := logsForQuery(t, ctx, client, logPath, "smoke-info-query")
		if !strings.Contains(infoLogs, "[INF]") || strings.Contains(infoLogs, "[DBG]") {
			t.Fatal("INFO logging must record INFO entries and filter DEBUG entries during the query")
		}
	})
}

func openDataSettings(t *testing.T, ctx context.Context, client *automationdriver.Client) {
	t.Helper()
	if err := client.OpenSettings(ctx, "/data"); err != nil {
		t.Fatalf("open Data settings: %v", err)
	}
	waitForDataSettings(t, ctx, client)
}

// waitForDataSettings waits until the native Data page and its log-level control are actionable.
func waitForDataSettings(t *testing.T, ctx context.Context, client *automationdriver.Client) {
	t.Helper()
	if _, err := client.WaitFor(ctx, func(snapshot woxwidget.AutomationSnapshot) bool {
		_, windowFound := automationdriver.Find(snapshot, "settings.window")
		_, pageFound := automationdriver.Find(snapshot, "settings.page.data")
		_, logLevelFound := automationdriver.Find(snapshot, "data-log-level")
		return windowFound && pageFound && logLevelFound
	}); err != nil {
		t.Fatalf("wait for Data settings: %v", err)
	}
}

// setLogLevel selects a log level through the visible dropdown and waits for persistence.
func setLogLevel(t *testing.T, ctx context.Context, client *automationdriver.Client, expected string) {
	t.Helper()
	smoke.SelectSettingChoiceByLabel(t, ctx, client, "data-log-level", expected)
}

// logsForQuery waits for the final result flush by ID because query text is private.
func logsForQuery(t *testing.T, ctx context.Context, client *automationdriver.Client, path, query string) string {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat Wox log %q: %v", path, err)
	}
	offset := info.Size()
	smoke.SetLauncherQueryAndWaitComplete(t, ctx, client, query)
	state, err := client.QueryState(ctx)
	if err != nil || state.QueryText != query || state.QueryID == "" {
		t.Fatalf("read completed query ID: state=%+v err=%v", state, err)
	}
	marker := "id=" + state.QueryID + ", result flushed (reason: done"
	data := smoke.WaitForFile(t, ctx, path, func(data []byte) bool {
		return int64(len(data)) >= offset && strings.Contains(string(data[offset:]), marker)
	})
	return string(data[offset:])
}
