//go:build windows && wox_fileicon_perf

package system

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
	"wox/common"
	"wox/internal/fileiconperf"
	"wox/util"
	"wox/util/fileicon"
	"wox/util/filesearch"

	"github.com/disintegration/imaging"
)

// TestFileSearchIconPerformance measures only the real query-side icon loop,
// excluding index lookup, result actions, manager conversion and UI rendering.
func TestFileSearchIconPerformance(t *testing.T) {
	fileiconperf.RunMatrixWithHydration(t, "query_icons", func(t *testing.T, paths []string) (func(context.Context) error, func(context.Context) error) {
		items := make([]filesearch.SearchResult, len(paths))
		for i, path := range paths {
			items[i] = filesearch.SearchResult{Path: path, Name: filepath.Base(path)}
		}
		resolved := util.NewHashMap[string, struct{}]()
		candidates := util.NewHashMap[common.WoxImage, struct{}]()
		t.Cleanup(func() {
			resolved.Range(func(path string, _ struct{}) bool {
				if _, err := imaging.Open(path); err != nil {
					t.Errorf("invalid cached PNG %s: %v", path, err)
				}
				return true
			})
		})
		run := func(ctx context.Context) error {
			// Each concurrent caller models a separate query and owns its cache.
			cache := map[string]common.WoxImage{}
			diagnostics := &fileSearchQueryDiagnostics{}
			for _, item := range items {
				icon := resolveFileSearchResultIcon(ctx, item, cache, diagnostics)
				if icon.IsEmpty() {
					return fmt.Errorf("empty icon for %s", item.Path)
				}
				candidates.Store(icon, struct{}{})
			}
			return nil
		}
		hydrate := func(ctx context.Context) error {
			// Shared source identities model the UI's cache-key reuse. Each caller
			// requests all unique types, not just the first screen of visible rows.
			for _, candidate := range candidates.Keys() {
				payload, err := common.ParseWoxLazyLoadImagePayload(candidate)
				if err != nil || payload.Source == nil {
					return fmt.Errorf("expected lazy source: %+v (%v)", candidate, err)
				}
				source := *payload.Source
				icon, err := common.ConvertPluginIcon(ctx, source, PluginID, "", common.IconConversion{Size: common.ResultListIconSize})
				if err != nil {
					return err
				}
				if icon.ImageType != common.WoxImageTypeAbsolutePath {
					return fmt.Errorf("hydration did not produce artwork: %+v", icon)
				}
				resolved.Store(icon.ImageData, struct{}{})
			}
			return nil
		}
		return run, hydrate
	})
}

// TestFileSearchIconProbeDeduplicates verifies that each query's local cache
// reuses lazy sources without performing any extraction during queries.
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
					payload, err := common.ParseWoxLazyLoadImagePayload(icon)
					if err != nil || payload.Source == nil || *payload.Source != common.NewWoxImageFileTypeIcon(filepath.Ext(path)) {
						t.Fatalf("unexpected lazy icon: %+v (%v)", payload, err)
					}
					if len(cache) > types {
						t.Fatal("type markers were not shared")
					}
				}
				if sim.Count() != 0 {
					t.Fatalf("pass %d: lazy query performed %d Shell calls", pass, sim.Count())
				}
			}
		})
	}
}

// TestFileSearchIconProbeAllLazy confirms query construction never
// reaches the Shell for documents, thumbnails or icon containers.
func TestFileSearchIconProbeAllLazy(t *testing.T) {
	fileiconperf.Isolate(t)
	started, release := make(chan string, 1), make(chan struct{})
	sim := &fileiconperf.Simulator{Started: started, Release: release}
	sim.Install(t)
	exited := make(chan struct{})
	t.Cleanup(func() { close(release); <-exited })
	done := make(chan error, 1)
	go func() {
		defer close(exited)
		cache := map[string]common.WoxImage{}
		for _, ext := range []string{".exe", ".dll", ".ico", ".pdf", ".txt", ".png", ".svg", ""} {
			icon := resolveFileSearchResultIcon(t.Context(), filesearch.SearchResult{Path: "fixture" + ext}, cache, &fileSearchQueryDiagnostics{})
			payload, err := common.ParseWoxLazyLoadImagePayload(icon)
			expected := common.NewWoxImageFileIcon("fixture" + ext)
			if ext == ".pdf" || ext == ".txt" || ext == "" {
				expected = common.NewWoxImageFileTypeIcon(ext)
			}
			if ext == ".png" || ext == ".svg" {
				expected = common.NewWoxImageAbsolutePath("fixture" + ext)
			}
			if err != nil || payload.Source == nil || *payload.Source != expected {
				done <- fmt.Errorf("lost lazy source for %s: %+v (%v)", ext, payload, err)
				return
			}
		}
		done <- nil
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-started:
		t.Error("lazy query reached blocked Shell extraction")
	case <-time.After(10 * time.Second):
		t.Fatal("lazy query did not return")
	}
}

// TestFileSearchIconProbeDuringHydration prevents a slow visible icon from
// blocking the next query when both use the same plugin image cache generation.
func TestFileSearchIconProbeDuringHydration(t *testing.T) {
	fileiconperf.Isolate(t)
	started, release := make(chan string, 1), make(chan struct{})
	sim := &fileiconperf.Simulator{Started: started, Release: release}
	sim.Install(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	hydrated := make(chan error, 1)
	queryDone := make(chan error, 1)
	var hydrationStarted, queryStarted bool
	defer func() {
		close(release)
		if hydrationStarted {
			if err := <-hydrated; err != nil {
				t.Error(err)
			}
		}
		if queryStarted {
			<-queryDone
		}
	}()
	source := common.NewWoxImageFileTypeIcon(".pdf")
	marker := common.NewWoxImageLazyLoadCandidate(source, common.ResultListIconSize)
	// Pin hydration to the same scope used by real lazy tokens.
	polished, err := common.ConvertPluginIcon(ctx, marker, PluginID, "", common.IconConversion{AllowLazy: true})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := common.ParseWoxLazyLoadImagePayload(polished)
	if err != nil {
		t.Fatal(err)
	}
	hydrationStarted = true
	go func() {
		icon, err := common.ConvertPluginIcon(ctx, source, PluginID, "", common.IconConversion{Size: common.ResultListIconSize, CacheScope: payload.CacheScope})
		if err == nil && icon.ImageType != common.WoxImageTypeAbsolutePath {
			err = fmt.Errorf("unresolved source: %+v", icon)
		}
		hydrated <- err
	}()
	select {
	case <-started:
	case <-time.After(10 * time.Second):
		t.Fatal("hydration never entered Shell")
	}
	queryStarted = true
	go func() {
		_, err := common.ConvertPluginIcon(ctx, marker, PluginID, "", common.IconConversion{AllowLazy: true})
		queryDone <- err
	}()
	select {
	case err := <-queryDone:
		queryStarted = false
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Error("new lazy query blocked behind Shell hydration")
	}
}

// TestFileSearchIconProbeProcessedCacheFirst proves that final artifacts remain
// usable without either their native PNG or the intermediate crop on disk.
func TestFileSearchIconProbeProcessedCacheFirst(t *testing.T) {
	fileiconperf.Isolate(t)
	sim := &fileiconperf.Simulator{}
	sim.Install(t)
	source := common.NewWoxImageFileTypeIcon(".wox-processed-first")
	config := common.IconConversion{Size: common.ResultListIconSize}
	first, err := common.ConvertPluginIcon(t.Context(), source, PluginID, "", config)
	if err != nil {
		t.Fatal(err)
	}
	native := fileicon.FileTypeIconCachePath(source.ImageData, config.Size)
	if err := os.Remove(native); err != nil {
		t.Fatal(err)
	}
	crops, err := filepath.Glob(filepath.Join(filepath.Dir(first.ImageData), "crop_padding_*.png"))
	if err != nil {
		t.Fatal(err)
	}
	for _, crop := range crops {
		if err := os.Remove(crop); err != nil {
			t.Fatal(err)
		}
	}
	common.ClearConvertIconPathExistenceCache()
	second, err := common.ConvertPluginIcon(t.Context(), source, PluginID, "", config)
	if err != nil || second != first {
		t.Fatalf("final artifact was not reused: %+v (%v)", second, err)
	}
	if sim.Count() != 1 {
		t.Fatalf("processed hit repeated native extraction: %d", sim.Count())
	}
	if _, err := os.Stat(native); !os.IsNotExist(err) {
		t.Fatalf("source PNG was recreated: %v", err)
	}
	if _, err := imaging.Open(second.ImageData); err != nil {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := common.ConvertPluginIcon(canceled, source, PluginID, "", config); err != context.Canceled {
		t.Fatalf("processed cache ignored cancellation: %v", err)
	}
	if err := os.Remove(second.ImageData); err != nil {
		t.Fatal(err)
	}
	common.ClearConvertIconPathExistenceCache()
	third, err := common.ConvertPluginIcon(t.Context(), source, PluginID, "", config)
	if err != nil {
		t.Fatal(err)
	}
	if sim.Count() != 2 {
		t.Fatalf("missing final artifact did not trigger regeneration: %d", sim.Count())
	}
	if _, err := imaging.Open(third.ImageData); err != nil {
		t.Fatal(err)
	}
	config.Size = common.ResultGridIconSize
	grid, err := common.ConvertPluginIcon(t.Context(), source, PluginID, "", config)
	if err != nil || grid == third {
		t.Fatalf("different sizes shared a final artifact: %+v (%v)", grid, err)
	}
	if sim.Count() != 3 {
		t.Fatalf("grid reused the list source size: %d", sim.Count())
	}
	config.CacheScope = filepath.Dir(third.ImageData)
	if err := common.ClearPluginImageCache(PluginID); err != nil {
		t.Fatal(err)
	}
	if _, err := common.ConvertPluginIcon(t.Context(), source, PluginID, "", config); err == nil {
		t.Fatal("stale scope accepted")
	}
	if sim.Count() != 3 {
		t.Fatal("stale request reached native extraction")
	}
	config.CacheScope = ""
	fresh, err := common.ConvertPluginIcon(t.Context(), source, PluginID, "", config)
	if err != nil || fresh.ImageData == grid.ImageData {
		t.Fatalf("cache clear did not retire final artifact: %+v (%v)", fresh, err)
	}
}

// TestFileSearchIconProbeProcessedFallbackRetry ensures a processed generic
// fallback never shortcuts the native type cache's independent retry policy.
func TestFileSearchIconProbeProcessedFallbackRetry(t *testing.T) {
	fileiconperf.Isolate(t)
	ext := ".wox-processed-failure"
	sim := &fileiconperf.Simulator{Failures: map[string]bool{ext: true}}
	sim.Install(t)
	source := common.NewWoxImageFileTypeIcon(ext)
	config := common.IconConversion{Size: common.ResultListIconSize}
	first, err := common.ConvertPluginIcon(t.Context(), source, PluginID, "", config)
	if err != nil {
		t.Fatal(err)
	}
	second, err := common.ConvertPluginIcon(t.Context(), source, PluginID, "", config)
	if err != nil || first != second || sim.Count() != 1 {
		t.Fatalf("negative cache was not reused: %+v (%v), calls=%d", second, err, sim.Count())
	}
	if err := os.Remove(fileicon.FileTypeIconCachePath(".__unknown", config.Size)); err != nil {
		t.Fatal(err)
	}
	// Change the fake response only between completed requests.
	sim.Failures[ext] = false
	recovered, err := common.ConvertPluginIcon(t.Context(), source, PluginID, "", config)
	if err != nil || recovered == first || sim.Count() != 2 {
		t.Fatalf("processed fallback masked recovery: %+v (%v), calls=%d", recovered, err, sim.Count())
	}
}
