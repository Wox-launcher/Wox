package setting

import (
	"fmt"
	"testing"
	"wox/util"
)

func TestPruneActionedResultsCapsHashesAndLegacySlices(t *testing.T) {
	m := util.NewHashMap[ResultHash, []ActionedResult]()

	// Populate more hashes than maxActionedResultHashes with monotonic timestamps.
	total := maxActionedResultHashes + 25
	for i := 0; i < total; i++ {
		hash := ResultHash(fmt.Sprintf("hash-%04d", i))
		if i == total-1 {
			// Give the newest hash a legacy oversized slice (> maxActionedResultsPerHash).
			oversized := make([]ActionedResult, maxActionedResultsPerHash+20)
			for j := range oversized {
				oversized[j] = ActionedResult{Timestamp: int64(i*1000 + j), Query: fmt.Sprintf("q-%d", j)}
			}
			m.Store(hash, oversized)
			continue
		}
		m.Store(hash, []ActionedResult{{Timestamp: int64(i * 1000), Query: "q"}})
	}

	pruneActionedResults(m)

	if got := m.Len(); got != maxActionedResultHashes {
		t.Fatalf("Len() = %d, want %d", got, maxActionedResultHashes)
	}
	for i := 0; i < 25; i++ {
		if m.Exist(ResultHash(fmt.Sprintf("hash-%04d", i))) {
			t.Fatalf("expected oldest hash-%04d to be evicted", i)
		}
	}
	newest, ok := m.Load(ResultHash(fmt.Sprintf("hash-%04d", total-1)))
	if !ok {
		t.Fatal("expected newest hash to remain")
	}
	if len(newest) != maxActionedResultsPerHash {
		t.Fatalf("len(newest) = %d, want %d", len(newest), maxActionedResultsPerHash)
	}
	if newest[0].Query != "q-20" || newest[len(newest)-1].Query != fmt.Sprintf("q-%d", maxActionedResultsPerHash+19) {
		t.Fatalf("unexpected trimmed slice bounds: first=%q last=%q", newest[0].Query, newest[len(newest)-1].Query)
	}
}

func TestPruneActionedResultsNoopWithinLimit(t *testing.T) {
	m := util.NewHashMap[ResultHash, []ActionedResult]()
	for i := 0; i < 10; i++ {
		m.Store(ResultHash(fmt.Sprintf("h-%d", i)), []ActionedResult{{Timestamp: int64(i + 1), Query: "q"}})
	}
	pruneActionedResults(m)
	if got := m.Len(); got != 10 {
		t.Fatalf("Len() = %d, want 10", got)
	}
}
