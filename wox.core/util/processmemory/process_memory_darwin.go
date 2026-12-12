//go:build darwin

package processmemory

/*
#include <errno.h>
#include <libproc.h>
#include <mach/mach_time.h>
#include <stdint.h>
#include <sys/resource.h>

static int woxDarwinReadProcessFootprint(int pid, uint64_t *footprint) {
	// Activity Monitor's Memory column is closer to the task footprint than RSS.
	// proc_pid_rusage exposes ri_phys_footprint without shelling out to ps.
	struct rusage_info_v2 info;
	int ret = proc_pid_rusage(pid, RUSAGE_INFO_V2, (rusage_info_t *)&info);
	if (ret != 0) {
		return errno == 0 ? ret : errno;
	}

	*footprint = info.ri_phys_footprint;
	return 0;
}
static int woxProcessCPU(int pid, uint64_t *cpu) {
    struct rusage_info_v2 info;
    int ret = proc_pid_rusage(pid, RUSAGE_INFO_V2, (rusage_info_t *)&info);
    if (ret != 0) return errno == 0 ? ret : errno;
    mach_timebase_info_data_t base;
    if (mach_timebase_info(&base) != KERN_SUCCESS || !base.denom) return EINVAL;
    __uint128_t ticks = (__uint128_t)info.ri_user_time + info.ri_system_time;
    __uint128_t nanos = ticks * base.numer / base.denom;
    if (nanos > INT64_MAX) return EOVERFLOW;
    *cpu = (uint64_t)nanos;
    return 0;
}
*/
import "C"
import (
	"fmt"
	"golang.org/x/sys/unix"
	"time"
)

func getProcessMemoryBytes(pid int) (uint64, error) {
	var footprint C.uint64_t
	if errCode := C.woxDarwinReadProcessFootprint(C.int(pid), &footprint); errCode != 0 {
		return 0, fmt.Errorf("failed to read process footprint for pid %d: errno %d", pid, int(errCode))
	}

	// Activity Monitor's Memory column uses the task physical footprint rather
	// than RSS, so keep diagnostics on the same platform-native metric.
	return uint64(footprint), nil
}

func getPrivateWorkingSetBreakdown(pid int) (PrivateWorkingSetBreakdown, error) {
	return PrivateWorkingSetBreakdown{}, nil
}

// listDescendantProcesses takes a single kernel snapshot, including interpreter helpers.
func listDescendantProcesses(pid int) ([]DescendantProcess, error) {
	entries, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil, err
	}
	processes := make([]DescendantProcess, 0, len(entries))
	for _, e := range entries {
		processes = append(processes, DescendantProcess{int(e.Proc.P_pid), int(e.Eproc.Ppid), unix.ByteSliceToString(e.Proc.P_comm[:])})
	}
	return processDescendants(pid, processes), nil
}

// ProcessCPUTime returns cumulative CPU charged to the process.
func ProcessCPUTime(pid int) (time.Duration, error) {
	if pid <= 0 {
		return 0, fmt.Errorf("invalid pid: %d", pid)
	}
	var nanos C.uint64_t
	if code := C.woxProcessCPU(C.int(pid), &nanos); code != 0 {
		return 0, fmt.Errorf("read CPU time: errno %d", code)
	}
	return time.Duration(nanos), nil
}

// ProcessGroupMembers includes orphaned helpers still in the process group.
func ProcessGroupMembers(group int) ([]DescendantProcess, error) {
	if group <= 0 {
		return nil, fmt.Errorf("invalid process group: %d", group)
	}
	entries, err := unix.SysctlKinfoProcSlice("kern.proc.pgrp", group)
	if err != nil {
		return nil, err
	}
	var members []DescendantProcess
	for _, e := range entries {
		members = append(members, DescendantProcess{int(e.Proc.P_pid), int(e.Eproc.Ppid), unix.ByteSliceToString(e.Proc.P_comm[:])})
	}
	return members, nil
}
