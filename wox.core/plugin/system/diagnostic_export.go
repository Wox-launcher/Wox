package system

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"wox/plugin"
)

const RetainedDiagnosticExports = 5

// DiagnosticRuntimeStatus pairs a registered host runtime with its current status snapshot.
type DiagnosticRuntimeStatus struct {
	Runtime plugin.Runtime
	Status  plugin.RuntimeHostStatus
}

// DiagnosticHostHealth projects runtime host status codes safe for public diagnostic exports.
type DiagnosticHostHealth struct {
	Runtime      plugin.Runtime                 `json:"runtime"`
	Status       plugin.RuntimeHostStatusCode   `json:"status"`
	StartFailure plugin.RuntimeHostStartFailure `json:"startFailure,omitempty"`
}

// SnapshotDiagnosticHosts keeps the relevant plugin hosts in a stable display order.
func SnapshotDiagnosticHosts(ctx context.Context) []DiagnosticRuntimeStatus {
	hosts := make([]DiagnosticRuntimeStatus, 0, 3)
	for _, runtime := range []plugin.Runtime{plugin.PLUGIN_RUNTIME_NODEJS, plugin.PLUGIN_RUNTIME_PYTHON, plugin.PLUGIN_RUNTIME_SCRIPT} {
		status, registered := plugin.RuntimeStatusForRegisteredHost(ctx, runtime)
		if !registered {
			status.StatusCode = plugin.RuntimeHostStatusStopped
		}
		hosts = append(hosts, DiagnosticRuntimeStatus{Runtime: runtime, Status: status})
	}
	// The WASM host is optional in builds and tests, so only list it when registered.
	if status, registered := plugin.RuntimeStatusForRegisteredHost(ctx, plugin.PLUGIN_RUNTIME_WASM); registered {
		hosts = append(hosts, DiagnosticRuntimeStatus{Runtime: plugin.PLUGIN_RUNTIME_WASM, Status: status})
	}
	return hosts
}

// BuildDiagnosticHostHealth filters host snapshots down to runtime status codes safe for public sharing.
func BuildDiagnosticHostHealth(hosts []DiagnosticRuntimeStatus) []DiagnosticHostHealth {
	result := make([]DiagnosticHostHealth, 0, len(hosts))
	for _, host := range hosts {
		switch host.Runtime {
		case plugin.PLUGIN_RUNTIME_NODEJS, plugin.PLUGIN_RUNTIME_PYTHON, plugin.PLUGIN_RUNTIME_SCRIPT, plugin.PLUGIN_RUNTIME_WASM:
			switch host.Status.StatusCode {
			case plugin.RuntimeHostStatusRunning, plugin.RuntimeHostStatusStopped, plugin.RuntimeHostStatusExecutableMissing,
				plugin.RuntimeHostStatusUnsupportedVersion, plugin.RuntimeHostStatusStartFailed:
				health := DiagnosticHostHealth{Runtime: host.Runtime, Status: host.Status.StatusCode}
				if health.Status == plugin.RuntimeHostStatusStartFailed {
					switch host.Status.StartFailure {
					case plugin.RuntimeHostStartPrepare, plugin.RuntimeHostStartSpawn, plugin.RuntimeHostStartEarlyExit, plugin.RuntimeHostStartConnect:
						health.StartFailure = host.Status.StartFailure
					}
				}
				result = append(result, health)
			}
		}
	}
	return result
}

// PruneOldDiagnosticExports keeps generated shareable reports bounded locally.
func PruneOldDiagnosticExports(dir, prefix, suffix string, keep int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type item struct {
		path    string
		modTime time.Time
	}
	var items []item
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, suffix) {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr == nil {
			items = append(items, item{path: filepath.Join(dir, name), modTime: info.ModTime()})
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].modTime.After(items[j].modTime) })
	if len(items) <= keep {
		return
	}
	for _, old := range items[keep:] {
		_ = os.Remove(old.path)
	}
}
