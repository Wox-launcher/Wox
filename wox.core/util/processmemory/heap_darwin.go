//go:build darwin

package processmemory

/*
#include <malloc/malloc.h>
#include <stdlib.h>
*/
import "C"

import "unsafe"

// ReleaseIdleNativeHeap asks macOS libmalloc zones to purge unused free regions
// when Wox becomes idle so freed native pages can be reclaimed by the kernel.
func ReleaseIdleNativeHeap() error {
	C.malloc_zone_pressure_relief(nil, 0)
	return nil
}

func allocNativeTestBlock(size int) unsafe.Pointer {
	return C.malloc(C.size_t(size))
}

func freeNativeTestBlock(ptr unsafe.Pointer) {
	if ptr != nil {
		C.free(ptr)
	}
}
