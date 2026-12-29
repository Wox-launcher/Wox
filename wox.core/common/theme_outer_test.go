package common

import (
	"encoding/json"
	"strings"
	"testing"
)

// Only an App surface can reserve space outside the launcher. Exterior
// layers share the document's particle limit with the interior.
func TestOuterDecorationContract(t *testing.T) {
	const prefix = `,"Surfaces":{"App":{"WoxView":{`
	const outer = `"OuterDecoration":{"Draggable":true,"Insets":{"Top":256,"Left":"$vars.Pad","Right":12,"Bottom":4},"View":` + sampleDecoration + `}`
	theme := readV3(t, prefix+outer+`}}}`)
	got := theme.Surfaces["App"].WoxView.OuterDecoration
	if got == nil || !got.Draggable || got.Insets != (ThemeInsets{Top: 256, Right: 12, Bottom: 4}) {
		t.Fatal(got)
	}
	data, err := json.Marshal(theme)
	if err != nil || !strings.Contains(string(data), "$vars.Pad") {
		t.Fatal("lost authored exterior", err)
	}
	for _, body := range []string{
		prefix + strings.Replace(outer, `"Draggable":true`, `"Draggable":1`, 1),
		strings.Replace(prefix, "App", "Preview", 1) + outer,
		prefix + strings.Replace(outer, "256", "257", 1),
		prefix + strings.Replace(outer, "12", "-1", 1),
		prefix + `"OuterDecoration":{"Insets":{},"View":` + sampleDecoration + `}`,
		prefix + `"OuterDecoration":{"Insets":{"Left":2}}`,
		prefix + outer + `,"Background":{"View":` + strings.Replace(sampleDecoration, "128", "129", 1) + `}`,
	} {
		var invalid Theme
		if err := json.Unmarshal([]byte(v3Fixture+body+`}}}}`), &invalid); err == nil {
			t.Fatal("accepted invalid outer layer", body)
		}
	}
}
