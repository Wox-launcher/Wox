//go:build windows && wox_fileicon_perf

// Package fileiconperf owns fixtures and reports for opt-in file icon probes.
// Tests using it must not run in parallel: Location and the Shell worker are global.
package fileiconperf

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"wox/util"
	"wox/util/fileicon"
)

type Mode string

type Phase string

const (
	Simulated Mode  = "simulated"
	Native    Mode  = "native"
	Cold      Phase = "cold"
	Warm      Phase = "warm"
)

// Config describes one result set; Callers each process the entire set.
type Config struct {
	Files, Types, Callers, Samples  int
	Mode                            Mode
	Common, CreateFiles, ColdWorker bool
	Delay                           time.Duration
}

// Simulator supports deterministic slow, failed and blocked native requests.
// Its configuration is immutable while requests are running.
type Simulator struct {
	Mode     Mode
	Delay    time.Duration
	Delays   map[string]time.Duration
	Failures map[string]bool
	Started  chan<- string
	Release  <-chan struct{}
	Calls    *util.HashMap[string, int]
}

// Install counts native entries, not cache lookups; even simulated calls still
// execute on the production COM worker and pass through production PNG caching.
func (s *Simulator) Install(t *testing.T) {
	s.Calls = util.NewHashMap[string, int]()
	restore := fileicon.InstallShellTypeProbe(func(native func(context.Context, string, int) (image.Image, error)) func(context.Context, string, int) (image.Image, error) {
		return func(ctx context.Context, ext string, size int) (image.Image, error) {
			s.Calls.Compute(ext, func(value int, _ bool) (int, bool) { return value + 1, true })
			if s.Started != nil {
				s.Started <- ext
			}
			// Like a native call, active simulated extraction is not interruptible.
			if s.Release != nil {
				<-s.Release
			}
			delay := s.Delay
			if specific, ok := s.Delays[ext]; ok {
				delay = specific
			}
			if delay > 0 {
				time.Sleep(delay)
			}
			if s.Failures[ext] {
				return nil, errors.New("simulated Shell failure")
			}
			if s.Mode == Native {
				return native(ctx, ext, size)
			}
			img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
			img.SetNRGBA(16, 16, color.NRGBA{R: 100, A: 255})
			return img, nil
		}
	})
	t.Cleanup(restore)
}

// Count reports native entries, including those that returned a simulated error.
func (s *Simulator) Count() int {
	total := 0
	s.Calls.Range(func(_ string, count int) bool { total += count; return true })
	return total
}

// Isolate redirects all artifacts into a disposable data directory. Register it
// before Install so worker shutdown precedes directory removal.
func Isolate(t *testing.T) string {
	util.GetLogger()
	// Location contains path values only. Restore its snapshot after environment
	// cleanup so later tests never inherit a deleted temporary cache directory.
	previous := *util.GetLocation()
	t.Cleanup(func() { *util.GetLocation() = previous })
	root := t.TempDir()
	t.Setenv(util.TestWoxDataDirEnv, root)
	t.Setenv(util.TestUserDataDirEnv, filepath.Join(root, "user"))
	if err := util.GetLocation().Init(); err != nil {
		t.Fatal(err)
	}
	return root
}

var commonExtensions = []string{
	".pdf", ".txt", ".docx", ".xlsx", ".pptx", ".zip", ".7z", ".rar", ".csv", ".json",
	".xml", ".html", ".css", ".js", ".ts", ".go", ".py", ".md", ".rtf", ".log",
	".doc", ".xls", ".ppt", ".odt", ".ods", ".odp", ".epub", ".mobi", ".mp3", ".wav",
	".flac", ".ogg", ".mp4", ".mkv", ".avi", ".mov", ".srt", ".vtt", ".sql", ".db",
	".yaml", ".toml", ".ini", ".conf", ".bat", ".ps1", ".sh", ".tar", ".gz", ".bak",
}

// Paths creates distinct file types without touching source documents. Common
// types exclude thumbnails and per-file icon containers to isolate type lookup.
func Paths(t *testing.T, root string, c Config) []string {
	if c.Files < 1 || c.Types < 1 || c.Types > c.Files || c.Callers < 1 || c.Samples < 1 || c.Delay < 0 {
		t.Fatalf("invalid probe configuration: %+v", c)
	}
	if c.Common && c.Types > len(commonExtensions) {
		t.Fatalf("common set supports at most %d types", len(commonExtensions))
	}
	paths := make([]string, c.Files)
	for i := range paths {
		ext := fmt.Sprintf(".wox-perf-%03d", i%c.Types)
		if c.Common {
			ext = commonExtensions[i%c.Types]
		}
		paths[i] = filepath.Join(root, fmt.Sprintf("file-%05d%s", i, ext))
		if c.CreateFiles {
			if err := os.WriteFile(paths[i], nil, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	return paths
}

// Configurations validates environment parameters before running the matrix.
func Configurations(t *testing.T) []Config {
	integer := func(key string, fallback int) int {
		if os.Getenv(key) == "" {
			return fallback
		}
		v, err := strconv.Atoi(os.Getenv(key))
		if err != nil || v < 1 {
			t.Fatalf("%s must be a positive integer", key)
		}
		return v
	}
	mode := Mode(os.Getenv("WOX_ICON_PERF_MODE"))
	if mode == "" {
		mode = Simulated
	}
	if mode != Simulated && mode != Native {
		t.Fatal("WOX_ICON_PERF_MODE must be simulated or native")
	}
	set := os.Getenv("WOX_ICON_PERF_SET")
	if set != "" && set != "synthetic" && set != "common" {
		t.Fatal("WOX_ICON_PERF_SET must be synthetic or common")
	}
	boolean := func(key string) bool {
		v := os.Getenv(key)
		if v != "" && v != "0" && v != "1" {
			t.Fatalf("%s must be 0 or 1", key)
		}
		return v == "1"
	}
	base := Config{Files: integer("WOX_ICON_PERF_FILES", 100), Callers: integer("WOX_ICON_PERF_CALLERS", 1), Samples: integer("WOX_ICON_PERF_SAMPLES", 3), Mode: mode, Common: set == "common", CreateFiles: boolean("WOX_ICON_PERF_CREATE_FILES"), ColdWorker: boolean("WOX_ICON_PERF_COLD_WORKER")}
	types := os.Getenv("WOX_ICON_PERF_TYPES")
	if types == "" {
		types = "1,10,30"
	}
	delays := os.Getenv("WOX_ICON_PERF_DELAYS")
	if delays == "" {
		delays = "0ms,20ms"
		if mode == Native {
			delays = "0ms"
		}
	}
	var configs []Config
	for _, rawType := range strings.Split(types, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(rawType))
		if err != nil || n < 1 || n > base.Files {
			t.Fatalf("invalid type count %q for %d files", rawType, base.Files)
		}
		for _, rawDelay := range strings.Split(delays, ",") {
			delay, err := time.ParseDuration(strings.TrimSpace(rawDelay))
			if err != nil || delay < 0 {
				t.Fatalf("invalid delay %q", rawDelay)
			}
			if mode == Native && delay != 0 {
				t.Fatal("native mode requires zero simulated delay")
			}
			c := base
			c.Types, c.Delay = n, delay
			configs = append(configs, c)
		}
	}
	return configs
}

// Row records phase deltas; worker warmup and fixture preparation are excluded.
// Success, Failed and Canceled count whole caller batches, rather than files.
type Row struct {
	Layer                            string
	Config                           Config
	Sample                           int
	Phase                            Phase
	Elapsed                          time.Duration
	Calls, Success, Failed, Canceled int
	CallsByExtension                 map[string]int
}

// Measure starts all callers together and measures the whole batch. Each run
// owns query-local state; fixture construction and validation remain outside it.
func Measure(ctx context.Context, callers int, run func(context.Context) error) (time.Duration, int, int, int) {
	start := make(chan struct{})
	results := make(chan error, callers)
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Go(func() { <-start; results <- run(ctx) })
	}
	begin := time.Now()
	close(start)
	wg.Wait()
	elapsed := time.Since(begin)
	close(results)
	success, failed, canceled := 0, 0, 0
	for err := range results {
		switch {
		case err == nil:
			success++
		case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
			canceled++
		default:
			failed++
		}
	}
	return elapsed, success, failed, canceled
}

// RunMatrix uses a new temporary cache and worker for each independent sample.
// Warmup runs before the timed phase and only populates a separate warmup type.
func RunMatrix(t *testing.T, layer string, prepare func(*testing.T, []string) func(context.Context) error) {
	RunMatrixWithHydration(t, layer, func(t *testing.T, paths []string) (func(context.Context) error, func(context.Context) error) {
		return prepare(t, paths), nil
	})
}

// RunMatrixWithHydration records deferred work separately from query return.
// Hydration completes before the next phase, so warm queries see populated caches.
func RunMatrixWithHydration(t *testing.T, layer string, prepare func(*testing.T, []string) (func(context.Context) error, func(context.Context) error)) {
	var rows []Row
	for _, c := range Configurations(t) {
		name := fmt.Sprintf("%s/files=%d/types=%d/callers=%d/delay=%s", c.Mode, c.Files, c.Types, c.Callers, c.Delay)
		for sample := 1; sample <= c.Samples; sample++ {
			t.Run(fmt.Sprintf("%s/sample=%d", name, sample), func(t *testing.T) {
				root := Isolate(t)
				paths := Paths(t, root, c)
				sim := &Simulator{Mode: c.Mode, Delay: c.Delay}
				sim.Install(t)
				if !c.ColdWorker {
					// Initialize COM through a distinct type outside the timed interval.
					if _, err := fileicon.GetFileTypeIcon(t.Context(), ".wox-worker-warmup"); err != nil {
						t.Fatal(err)
					}
				}
				run, hydrate := prepare(t, paths)
				for _, phase := range []Phase{Cold, Warm} {
					stages := []struct {
						layer string
						run   func(context.Context) error
					}{{layer, run}}
					if hydrate != nil {
						stages = append(stages, struct {
							layer string
							run   func(context.Context) error
						}{layer + "_hydration", hydrate})
					}
					for _, stage := range stages {
						before := map[string]int{}
						sim.Calls.Range(func(ext string, count int) bool { before[ext] = count; return true })
						elapsed, success, failed, canceled := Measure(t.Context(), c.Callers, stage.run)
						counts := map[string]int{}
						total := 0
						sim.Calls.Range(func(ext string, count int) bool {
							if delta := count - before[ext]; delta > 0 {
								counts[ext] = delta
								total += delta
							}
							return true
						})
						row := Row{Layer: stage.layer, Config: c, Sample: sample, Phase: phase, Elapsed: elapsed,
							Calls: total, Success: success, Failed: failed, Canceled: canceled, CallsByExtension: counts}
						rows = append(rows, row)
						t.Logf("%s %s: elapsed=%s shell_calls=%d batches_ok=%d failed=%d canceled=%d", stage.layer, phase, elapsed, row.Calls, success, failed, canceled)
						if failed+canceled != 0 {
							t.Errorf("probe did not complete successfully")
						}
						if hydrate != nil && stage.layer == layer && row.Calls != 0 {
							t.Errorf("lazy query performed %d native calls before hydration", row.Calls)
						}
						if phase == Warm && row.Calls != 0 {
							t.Errorf("warm cache repeated %d native calls", row.Calls)
						}
					}
				}
			})
		}
	}
	Report(t, rows)
}

// Report writes individual samples and summarizes each configuration separately.
func Report(t *testing.T, rows []Row) {
	groups := map[string][]time.Duration{}
	for _, row := range rows {
		key := fmt.Sprintf("%s/%s/types=%d/files=%d/callers=%d/delay=%s/%s", row.Layer, row.Config.Mode, row.Config.Types, row.Config.Files, row.Config.Callers, row.Config.Delay, row.Phase)
		groups[key] = append(groups[key], row.Elapsed)
	}
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		values := groups[key]
		sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
		median := values[len(values)/2]
		if len(values)%2 == 0 {
			median = values[len(values)/2-1] + (median-values[len(values)/2-1])/2
		}
		if len(values) >= 20 {
			t.Logf("%s: samples=%d median=%s p95=%s", key, len(values), median, values[(95*len(values)+99)/100-1])
		} else {
			t.Logf("%s: samples=%d median=%s (P95 requires >=20 samples)", key, len(values), median)
		}
	}
	directory := os.Getenv("WOX_ICON_PERF_CSV_DIR")
	if directory == "" {
		return
	}
	if err := os.MkdirAll(directory, 0755); err != nil {
		t.Fatal(err)
	}
	f, err := os.CreateTemp(directory, "fileicon-perf-*.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	header := []string{"layer", "mode", "set", "files", "types", "callers", "delay_ms", "cold_worker", "sample", "phase", "elapsed_ms", "shell_calls", "batches_ok", "batches_failed", "batches_canceled", "calls_by_extension"}
	if err := w.Write(header); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		set := "synthetic"
		if r.Config.Common {
			set = "common"
		}
		counts, err := json.Marshal(r.CallsByExtension)
		if err != nil {
			t.Fatal(err)
		}
		if err := w.Write([]string{r.Layer, string(r.Config.Mode), set, strconv.Itoa(r.Config.Files), strconv.Itoa(r.Config.Types), strconv.Itoa(r.Config.Callers), fmt.Sprintf("%.3f", float64(r.Config.Delay)/float64(time.Millisecond)), strconv.FormatBool(r.Config.ColdWorker), strconv.Itoa(r.Sample), string(r.Phase), fmt.Sprintf("%.3f", float64(r.Elapsed)/float64(time.Millisecond)), strconv.Itoa(r.Calls), strconv.Itoa(r.Success), strconv.Itoa(r.Failed), strconv.Itoa(r.Canceled), string(counts)}); err != nil {
			t.Fatal(err)
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	t.Logf("CSV: %s", f.Name())
}
