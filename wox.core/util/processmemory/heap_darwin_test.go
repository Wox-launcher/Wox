//go:build darwin

package processmemory

import (
	"testing"
	"unsafe"
)

// TestReleaseIdleNativeHeapPreservesLiveBlocks exercises the macOS malloc zones with
// interleaved live/free blocks so zone pressure relief cannot corrupt live contents.
func TestReleaseIdleNativeHeapPreservesLiveBlocks(t *testing.T) {
	blocks := make([]unsafe.Pointer, 128)
	defer func() {
		for _, block := range blocks {
			freeNativeTestBlock(block)
		}
	}()

	for index := range blocks {
		block := allocNativeTestBlock(8192)
		if block == nil {
			t.Fatal("malloc failed")
		}
		blocks[index] = block
		data := unsafe.Slice((*byte)(block), 8192)
		for offset := range data {
			data[offset] = byte(index)
		}
	}

	for index := 0; index < len(blocks); index += 2 {
		freeNativeTestBlock(blocks[index])
		blocks[index] = nil
	}

	if err := ReleaseIdleNativeHeap(); err != nil {
		t.Fatal(err)
	}

	for index, block := range blocks {
		if block == nil {
			continue
		}
		data := unsafe.Slice((*byte)(block), 8192)
		for offset := range data {
			if data[offset] != byte(index) {
				t.Fatalf("live block %d changed at offset %d", index, offset)
			}
		}
	}
}
