package supervisor

import (
	"os"
	"runtime"
	"runtime/debug"
	"strings"
)

const supervisorInjectedEnvKey = "WOX_SUPERVISOR_INJECTED_ENV"

// supervisorLaunchEnv builds the environment for a detached supervisor process.
// It applies low-memory Go runtime defaults only when the user has not set them,
// and records injected keys so RunSupervisor strips them before spawning Wox.
func supervisorLaunchEnv(base []string, address string) []string {
	env := make([]string, 0, len(base)+5)
	present := make(map[string]struct{}, 3)
	for _, entry := range base {
		key, _, ok := strings.Cut(entry, "=")
		if !ok {
			env = append(env, entry)
			continue
		}
		if envKeyEqual(key, controlAddressEnv) || envKeyEqual(key, supervisorInjectedEnvKey) {
			continue
		}
		switch {
		case envKeyEqual(key, "GOMAXPROCS"):
			present["GOMAXPROCS"] = struct{}{}
		case envKeyEqual(key, "GOGC"):
			present["GOGC"] = struct{}{}
		case envKeyEqual(key, "GODEBUG"):
			present["GODEBUG"] = struct{}{}
		}
		env = append(env, entry)
	}

	env = append(env, controlAddressEnv+"="+address)

	goDebugValue := "memprofilerate=0,madvdontneed=1"
	if runtime.GOOS == "windows" {
		goDebugValue = "memprofilerate=0"
	}
	defaults := []struct {
		key   string
		value string
	}{
		{"GOMAXPROCS", "1"},
		{"GOGC", "10"},
		{"GODEBUG", goDebugValue},
	}

	var injected []string
	for _, item := range defaults {
		if _, ok := present[item.key]; ok {
			continue
		}
		env = append(env, item.key+"="+item.value)
		injected = append(injected, item.key)
	}
	if len(injected) > 0 {
		env = append(env, supervisorInjectedEnvKey+"="+strings.Join(injected, ","))
	}
	return env
}

// configureSupervisorRuntime removes supervisor-only env overrides before any
// child process inherits os.Environ(), then applies in-process fallbacks for
// direct --supervisor invocations.
func configureSupervisorRuntime() {
	injected := make(map[string]struct{})
	if raw := os.Getenv(supervisorInjectedEnvKey); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			key := strings.TrimSpace(part)
			if key == "" {
				continue
			}
			injected[key] = struct{}{}
			_ = os.Unsetenv(key)
		}
	}
	_ = os.Unsetenv(supervisorInjectedEnvKey)

	if _, wasInjected := injected["GOMAXPROCS"]; wasInjected || os.Getenv("GOMAXPROCS") == "" {
		runtime.GOMAXPROCS(1)
	}
	if _, wasInjected := injected["GOGC"]; wasInjected || os.Getenv("GOGC") == "" {
		debug.SetGCPercent(10)
	}
	if _, wasInjected := injected["GODEBUG"]; wasInjected || !strings.Contains(os.Getenv("GODEBUG"), "memprofilerate") {
		runtime.MemProfileRate = 0
	}
}

// releaseSupervisorMemory returns temporary startup, task, or crash-packaging
// heap pages to the OS while the supervisor idles waiting on its child.
func releaseSupervisorMemory() {
	runtime.GC()
	debug.FreeOSMemory()
}

func envKeyEqual(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}
