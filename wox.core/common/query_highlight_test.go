package common

import (
	"encoding/json"
	"strings"
	"testing"
)

// The first rule owns its captured range even when a later rule starts earlier.
func TestQueryHighlightRules(t *testing.T) {
	var hint QueryHint
	if err := json.Unmarshal([]byte(`{"Highlights":[{"Pattern":"(in:)","Group":1,"Kind":"keyword"},{"Pattern":"xin:|ext:","Kind":"keyword"},{"Pattern":"[","Kind":"keyword"},{"Pattern":"bad","Group":2,"Kind":"keyword"},{"Pattern":"other","Kind":"string"}]}`), &hint); err != nil {
		t.Fatal(err)
	}
	if hint.NormalizeForQuery("input", "g xin: ext:") == nil {
		t.Fatal("paint-only hints need no elements")
	}
	prepared := hint.PrepareHighlights()
	if len(prepared.Highlights) != 2 {
		t.Fatal(prepared.Highlights)
	}
	copy := prepared.Clone()
	copy.Highlights[0].Pattern = "changed"
	text := "g 中xin: ext: bad other"
	spans := prepared.HighlightSpans(text, 2)
	if len(spans) != 2 || text[spans[0].Start:spans[0].End] != "in:" || text[spans[1].Start:spans[1].End] != "ext:" || prepared.Highlights[0].Pattern != "(in:)" {
		t.Fatal(spans)
	}
	if got := prepared.HighlightSpans(strings.Repeat("in: ", 100), 0); len(got) != maxHighlightMatches {
		t.Fatal(len(got))
	}
	if got := prepared.HighlightSpans(strings.Repeat("in: ", 3000), 0); len(got) != 0 {
		t.Fatal("oversized input")
	}
}
