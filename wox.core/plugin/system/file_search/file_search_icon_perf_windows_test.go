//go:build windows && wox_fileicon_perf

package system

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"wox/common"
	"wox/internal/fileiconperf"
	"wox/util"
	"wox/util/filesearch"

	"github.com/disintegration/imaging"
)

// TestFileSearchIconPerformance measures the query-side icon loop independently
// of index search, result actions, manager conversion and UI rendering.
func TestFileSearchIconPerformance(t *testing.T) {
	fileiconperf.RunMatrix(t, "query_icons", func(t *testing.T, paths []string) func(context.Context) error {
		items := make([]filesearch.SearchResult, len(paths))
		for i, path := range paths {
			items[i] = filesearch.SearchResult{Path: path, Name: filepath.Base(path)}
		}
		resolved := util.NewHashMap[string, struct{}]()
		t.Cleanup(func() {
			resolved.Range(func(path string, _ struct{}) bool {
				if _, err := imaging.Open(path); err != nil {
					t.Errorf("invalid cached PNG %s: %v", path, err)
				}
				return true
			})
		})
		return func(ctx context.Context) error {
			cache := map[string]common.WoxImage{}
			diagnostics := &fileSearchQueryDiagnostics{}
			for _, item := range items {
				icon := resolveFileSearchResultIcon(ctx, item, cache, diagnostics)
				if icon.ImageType != common.WoxImageTypeAbsolutePath {
					return fmt.Errorf("type lookup did not produce artwork for %s: %+v", item.Path, icon)
				}
				resolved.Store(icon.ImageData, struct{}{})
			}
			return nil
		}
	})
}

// TestFileSearchIconProbeDeduplicates verifies cold extraction occurs once per
// type and later queries reuse disk artifacts without query-local state.
func TestFileSearchIconProbeDeduplicates(t *testing.T) {
	for _, types := range []int{1, 10, 30} {
		t.Run(fmt.Sprintf("types=%d", types), func(t *testing.T) {
			root := fileiconperf.Isolate(t)
			sim := &fileiconperf.Simulator{}
			sim.Install(t)
			paths := fileiconperf.Paths(t, root, fileiconperf.Config{Files: 100, Types: types, Callers: 1, Samples: 1})
			for pass := 0; pass < 2; pass++ {
				cache := map[string]common.WoxImage{}
				for _, path := range paths {
					icon := resolveFileSearchResultIcon(t.Context(), filesearch.SearchResult{Path: path}, cache, &fileSearchQueryDiagnostics{})
					if icon.ImageType != common.WoxImageTypeAbsolutePath {
						t.Fatalf("unexpected icon: %+v", icon)
					}
				}
				if len(cache) != types || sim.Count() != types {
					t.Fatalf("pass %d: cache=%d calls=%d, want %d types", pass, len(cache), sim.Count(), types)
				}
			}
		})
	}
}
