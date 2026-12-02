//go:build wox_automation && (darwin || linux)

package automation

import (
	"os"
	"runtime"

	"golang.org/x/sys/unix"
)

func processSoakCounters() (int64, int, error) {
	var usage unix.Rusage
	if err := unix.Getrusage(unix.RUSAGE_SELF, &usage); err != nil {
		return 0, 0, err
	}
	path := "/proc/self/fd"
	if runtime.GOOS == "darwin" {
		path = "/dev/fd"
	}
	dir, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer dir.Close()
	// Only the descriptor names matter. On macOS a concurrent close can make
	// ReadDir's per-entry metadata lookup on /dev/fd fail with EBADF.
	files, err := dir.Readdirnames(-1)
	if err != nil {
		return 0, 0, err
	}
	return usage.Utime.Nano() + usage.Stime.Nano(), len(files) - 1, nil
}
