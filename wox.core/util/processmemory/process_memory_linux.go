//go:build linux

package processmemory

import (
	"encoding/binary"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

func getProcessMemoryBytes(pid int) (uint64, error) {
	resident, shared, err := readProcStatmPages(pid)
	if err != nil {
		return 0, err
	}
	// GNOME System Monitor's Memory column is resident minus shared pages from
	// /proc/<pid>/statm, not RSS. Shared library and file mappings stay in RAM
	// after the process exits, so counting them makes Wox look several times
	// larger than the platform monitor.
	if shared > resident {
		shared = resident
	}
	return (resident - shared) * uint64(os.Getpagesize()), nil
}

// readProcStatmPages returns the resident and shared page counts from /proc/<pid>/statm.
func readProcStatmPages(pid int) (resident, shared uint64, err error) {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/statm", pid))
	if err != nil {
		return 0, 0, fmt.Errorf("read statm for pid %d: %w", pid, err)
	}
	fields := strings.Fields(string(data))
	if len(fields) < 3 {
		return 0, 0, fmt.Errorf("invalid statm for pid %d: %q", pid, strings.TrimSpace(string(data)))
	}
	resident, err = strconv.ParseUint(fields[1], 10, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("invalid resident pages for pid %d: %w", pid, err)
	}
	shared, err = strconv.ParseUint(fields[2], 10, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("invalid shared pages for pid %d: %w", pid, err)
	}
	return resident, shared, nil
}

func getPrivateWorkingSetBreakdown(pid int) (PrivateWorkingSetBreakdown, error) {
	return PrivateWorkingSetBreakdown{}, nil
}

// listDescendantProcesses reads parent IDs from procfs. Names may contain spaces and parentheses.
func listDescendantProcesses(pid int) ([]DescendantProcess, error) {
	processes, err := listLinuxProcesses(0)
	if err != nil {
		return nil, err
	}
	return processDescendants(pid, processes), nil
}
func ProcessGroupMembers(group int) ([]DescendantProcess, error) {
	if group <= 0 {
		return nil, fmt.Errorf("invalid process group: %d", group)
	}
	return listLinuxProcesses(group)
}

func listLinuxProcesses(group int) ([]DescendantProcess, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	var processes []DescendantProcess
	for _, entry := range entries {
		id, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		data, err := os.ReadFile("/proc/" + entry.Name() + "/stat")
		if err != nil {
			continue
		}
		line := string(data)
		start, end := strings.IndexByte(line, '('), strings.LastIndexByte(line, ')')
		if start < 0 || end <= start {
			continue
		}
		fields := strings.Fields(line[end+1:])
		if len(fields) < 3 {
			continue
		}
		if group != 0 && fields[2] != strconv.Itoa(group) {
			continue
		}
		parent, err := strconv.Atoi(fields[1])
		if err == nil {
			processes = append(processes, DescendantProcess{id, parent, line[start+1 : end]})
		}
	}
	return processes, nil
}

// The kernel publishes USER_HZ as AT_CLKTCK in the native-word auxiliary vector.
var clockTicks = sync.OnceValues(func() (uint64, error) {
	data, err := os.ReadFile("/proc/self/auxv")
	if err != nil {
		return 0, err
	}
	word := strconv.IntSize / 8
	read := func(b []byte) uint64 {
		if word == 4 {
			return uint64(binary.NativeEndian.Uint32(b))
		}
		return binary.NativeEndian.Uint64(b)
	}
	for len(data) >= 2*word {
		if read(data) == 17 && read(data[word:]) > 0 {
			return read(data[word:]), nil
		}
		data = data[2*word:]
	}
	return 0, fmt.Errorf("AT_CLKTCK unavailable")
})

// ProcessCPUTime reads utime and stime from fields 14 and 15 of procfs stat.
func ProcessCPUTime(pid int) (time.Duration, error) {
	if pid <= 0 {
		return 0, fmt.Errorf("invalid pid: %d", pid)
	}
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0, err
	}
	line := string(data)
	end := strings.LastIndexByte(line, ')')
	if end < 0 {
		return 0, fmt.Errorf("invalid stat for %d", pid)
	}
	fields := strings.Fields(line[end+1:])
	if len(fields) < 13 {
		return 0, fmt.Errorf("invalid stat for %d", pid)
	}
	user, err := strconv.ParseUint(fields[11], 10, 64)
	if err != nil {
		return 0, err
	}
	system, err := strconv.ParseUint(fields[12], 10, 64)
	if err != nil {
		return 0, err
	}
	hz, err := clockTicks()
	if err != nil {
		return 0, err
	}
	return time.Duration((user+system)/hz)*time.Second + time.Duration((user+system)%hz)*time.Second/time.Duration(hz), nil
}
