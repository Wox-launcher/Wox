package system

import (
	"strings"
	"testing"
)

// Quotes, regex bodies and lookalike substrings must keep the default foreground.
func TestFileSearchQueryHighlight(t *testing.T) {
	meta := (&FileSearchPlugin{}).GetMetadata()
	hint := meta.DefaultQueryHint.PrepareHighlights()
	for text, want := range map[string]string{
		`f !re:abc !regex:txt`:                          "!re: !regex:",
		`f in:"~/My Projects" size:>10kb ext:go`:        "in: size: ext:",
		`f "report in:progress" regex:^in:.* EXT:pdf`:   "regex: EXT:",
		`f parent:"/项目 in:草稿" file: dm:today | folder:`: "parent: file: dm: folder:",
		`f origin: abcin: sizeX: "unfinished in:`:       "",
		`f in:"unfinished size:>`:                       "in:",
	} {
		var got []string
		for _, span := range hint.HighlightSpans(text, 2) {
			got = append(got, text[span.Start:span.End])
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%q got %q want %q", text, got, want)
		}
	}
}
