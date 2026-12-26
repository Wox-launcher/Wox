package supervisor

import (
	"os"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
)

func envToMap(env []string) map[string]string {
	result := make(map[string]string, len(env))
	for _, entry := range env {
		key, val, ok := strings.Cut(entry, "=")
		if ok {
			result[key] = val
		}
	}
	return result
}

func TestSupervisorLaunchEnvInjectsDefaultsAndReplacesStaleMarkers(t *testing.T) {
	base := []string{
		"PATH=/usr/bin",
		controlAddressEnv + "=old-address",
		supervisorInjectedEnvKey + "=OLD",
	}
	got := envToMap(supervisorLaunchEnv(base, "new-address"))

	if got[controlAddressEnv] != "new-address" {
		t.Fatalf("%s = %q, want %q", controlAddressEnv, got[controlAddressEnv], "new-address")
	}
	if got["GOMAXPROCS"] != "1" {
		t.Fatalf("GOMAXPROCS = %q, want 1", got["GOMAXPROCS"])
	}
	if got["GOGC"] != "10" {
		t.Fatalf("GOGC = %q, want 10", got["GOGC"])
	}
	wantGoDebug := "memprofilerate=0,madvdontneed=1"
	if runtime.GOOS == "windows" {
		wantGoDebug = "memprofilerate=0"
	}
	if got["GODEBUG"] != wantGoDebug {
		t.Fatalf("GODEBUG = %q, want %q", got["GODEBUG"], wantGoDebug)
	}
	if got[supervisorInjectedEnvKey] != "GOMAXPROCS,GOGC,GODEBUG" {
		t.Fatalf("%s = %q, want GOMAXPROCS,GOGC,GODEBUG", supervisorInjectedEnvKey, got[supervisorInjectedEnvKey])
	}
	if got["PATH"] != "/usr/bin" {
		t.Fatalf("PATH = %q, want /usr/bin", got["PATH"])
	}
}

func TestSupervisorLaunchEnvPreservesUserValues(t *testing.T) {
	base := []string{
		"GOMAXPROCS=4",
		"GOGC=100",
		"GODEBUG=gctrace=1",
	}
	got := envToMap(supervisorLaunchEnv(base, "addr"))

	if got["GOMAXPROCS"] != "4" {
		t.Fatalf("GOMAXPROCS = %q, want 4", got["GOMAXPROCS"])
	}
	if got["GOGC"] != "100" {
		t.Fatalf("GOGC = %q, want 100", got["GOGC"])
	}
	if got["GODEBUG"] != "gctrace=1" {
		t.Fatalf("GODEBUG = %q, want gctrace=1", got["GODEBUG"])
	}
	if _, ok := got[supervisorInjectedEnvKey]; ok {
		t.Fatalf("unexpected %s when all keys were user-set: %q", supervisorInjectedEnvKey, got[supervisorInjectedEnvKey])
	}
}

func TestConfigureSupervisorRuntimeStripsOnlyInjectedKeys(t *testing.T) {
	prevProcs := runtime.GOMAXPROCS(0)
	prevGC := debug.SetGCPercent(100)
	prevMemProfile := runtime.MemProfileRate
	t.Cleanup(func() {
		runtime.GOMAXPROCS(prevProcs)
		debug.SetGCPercent(prevGC)
		runtime.MemProfileRate = prevMemProfile
	})

	t.Setenv("GOMAXPROCS", "1")
	t.Setenv("GOGC", "10")
	t.Setenv("GODEBUG", "gctrace=1")
	t.Setenv(supervisorInjectedEnvKey, "GOMAXPROCS,GOGC")

	configureSupervisorRuntime()

	if val, ok := os.LookupEnv("GOMAXPROCS"); ok {
		t.Fatalf("GOMAXPROCS should be unset, got %q", val)
	}
	if val, ok := os.LookupEnv("GOGC"); ok {
		t.Fatalf("GOGC should be unset, got %q", val)
	}
	if val, ok := os.LookupEnv(supervisorInjectedEnvKey); ok {
		t.Fatalf("%s should be unset, got %q", supervisorInjectedEnvKey, val)
	}
	if val := os.Getenv("GODEBUG"); val != "gctrace=1" {
		t.Fatalf("user-set GODEBUG = %q, want gctrace=1", val)
	}
	if runtime.GOMAXPROCS(0) != 1 {
		t.Fatalf("GOMAXPROCS(0) = %d, want 1", runtime.GOMAXPROCS(0))
	}
	if runtime.MemProfileRate != 0 {
		t.Fatalf("MemProfileRate = %d, want 0", runtime.MemProfileRate)
	}
}
