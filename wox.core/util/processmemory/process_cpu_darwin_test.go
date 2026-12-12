package processmemory

import (
	"golang.org/x/sys/unix"
	"os"
	"testing"
	"time"
)

// Compare two independent kernel counters to catch treating Apple Silicon ticks as nanoseconds.
func TestProcessCPUTimeDarwinTimebase(t *testing.T) {
	usage := func() time.Duration {
		var r unix.Rusage
		if err := unix.Getrusage(unix.RUSAGE_SELF, &r); err != nil {
			t.Fatal(err)
		}
		return time.Duration(r.Utime.Nano() + r.Stime.Nano())
	}
	before, err := ProcessCPUTime(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	start := usage()
	for usage()-start < 40*time.Millisecond {
	}
	elapsed := usage() - start
	after, err := ProcessCPUTime(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if diff := (after - before) - elapsed; diff.Abs() > elapsed/4 {
		t.Fatalf("process CPU advanced %s, getrusage advanced %s", after-before, elapsed)
	}
}
