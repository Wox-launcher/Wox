package launcher

import (
	"bytes"
	"os"
	"strconv"
)

// MemAvailable includes reclaimable page cache on all Linux desktops.
func artworkMemoryPressure() bool {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return false
	}
	var total, available uint64
	for line := range bytes.SplitSeq(data, []byte("\n")) {
		key, value, _ := bytes.Cut(line, []byte(":"))
		if string(key) != "MemTotal" && string(key) != "MemAvailable" {
			continue
		}
		kib, err := strconv.ParseUint(string(bytes.TrimSpace(bytes.TrimSuffix(value, []byte("kB")))), 10, 64)
		if err != nil {
			return false
		}
		if string(key) == "MemTotal" {
			total = kib
		} else {
			available = kib
			return available < total/10
		}
	}
	return false
}
