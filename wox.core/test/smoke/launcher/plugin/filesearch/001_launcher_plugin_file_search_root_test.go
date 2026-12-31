//go:build wox_ui_smoke

package filesearch

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"wox/test/automationdriver"
	"wox/test/smoke"
)

// Test001LauncherPluginFileSearchRoot verifies a directory added in File Search settings becomes searchable.
// Flow: create a unique file -> add its directory through plugin settings -> wait for the live index -> query Launcher.
// Evidence: the completed File Search result identifies the exact configured file path.
func Test001LauncherPluginFileSearchRoot(t *testing.T) {
	smoke.Case(t, func(ctx context.Context, client *automationdriver.Client) {
		root := newFileSearchRoot(t)
		filePath := filepath.Join(root, fmt.Sprintf("filesearch-root-%d.txt", time.Now().UnixNano()))
		writeFileSearchFixture(t, filePath)
		scope := filepath.Join(root, "Work Files")
		nested := filepath.Join(scope, "sub", filepath.Base(filePath))
		mkdirFileSearchDir(t, filepath.Dir(nested))
		writeFileSearchFixture(t, nested)

		rowIndex := addFileSearchRoot(t, ctx, client, root)
		t.Cleanup(func() { removeFileSearchRoot(t, client, root, rowIndex) })
		waitForFileSearchResultPath(t, ctx, client, filePath, true, fileSearchInitialIndexTimeout)

		waitForFileSearchResultPath(t, ctx, client, nested, true, fileSearchInitialIndexTimeout)
		smoke.ShowLauncher(t, ctx, client)
		queryFileSearchResult(t, ctx, client, filePath)

		// Simulate continuing a saved query with no trailing whitespace.
		prefix := `f in:"` + scope + `"`
		for _, query := range []string{prefix, prefix + filepath.Base(filePath) + " ext:txt"} {
			snapshot := queryFileSearchSnapshot(t, ctx, client, query)
			if _, ok := fileSearchResultByPath(snapshot, nested); !ok {
				t.Fatalf("missing nested file for %q", query)
			}
			if _, ok := fileSearchResultByPath(snapshot, filePath); ok {
				t.Fatalf("scope leaked for %q", query)
			}
			smoke.AssertNoDiagnostics(t, snapshot)
		}
		direct := queryFileSearchSnapshot(t, ctx, client, `f parent:"`+scope+`"`)
		if _, ok := fileSearchResultByPath(direct, nested); ok {
			t.Fatal("direct search returned a nested file")
		}
		smoke.AssertNoDiagnostics(t, direct)
	})
}
