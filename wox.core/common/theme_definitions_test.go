package common

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// Drawings, timing and route arrays can be shared without storing a flattened
// tree. Platform color substitution must still happen at the use site.
func TestThemeLocalDefinitions(t *testing.T) {
	const doc = `,"Definitions":{
 "Beat":{"duration":500,"keyframes":[{"at":0},{"at":500,"rotate":30}]},
 "Leaf":{"type":"view","key":"leaf","props":{"style":{"backgroundColor":"$vars.Ink"},"timeline":{"$ref":"Beat"}}},
 "Scene":{"version":1,"root":{"$ref":"Leaf"}},
 "Paths":[{"From":"start","To":"start","StartMs":0,"EndMs":500,"Weight":1}]},
 "Motion":{"Clips":{"Glow":{"Region":"App","DurationMs":500,"View":{"$ref":"Scene"}}},"Rules":[{"On":"Show","Run":{"Play":"Glow"}}]},
 "Surfaces":{"App":{"WoxView":{"Background":{"View":{"$ref":"Scene"},"Playback":{"Group":"Sky","Start":"start","Target":"leaf","Segments":{"$ref":"Paths"}}}}}},
 "windows":{"Vars":{"Ink":"#123456"},"Surfaces":{"Toolbar":{"WoxView":{"Foreground":{"View":{"$ref":"Scene"}}}}}}`
	base := readV3(t, doc)
	if !strings.Contains(string(base.Surfaces["App"].WoxView.Background.View), "#252622") {
		t.Fatal("base ink missing")
	}
	data, err := json.Marshal(base)
	if err != nil || !strings.Contains(string(data), `"$ref":"Scene"`) {
		t.Fatalf("lost authored references: %v", err)
	}
	var restored Theme
	if err = json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	win, err := restored.ResolveForTarget("windows", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, view := range []json.RawMessage{win.Surfaces["App"].WoxView.Background.View, win.Surfaces["Toolbar"].WoxView.Foreground.View, win.V3.Motion.Clips["Glow"].View} {
		if !strings.Contains(string(view), "#123456") || strings.Contains(string(view), "$ref") {
			t.Fatalf("incorrectly resolved %s", view)
		}
	}
}

// Cycles, external references and expansion bombs fail before renderer allocation.
func TestThemeDefinitionBounds(t *testing.T) {
	for _, defs := range []string{
		`{"A":{"$ref":"A"}}`, `{"A":{"$ref":"B"},"B":[{"$ref":"A"}]}`,
		`{"A":{"$ref":"https://example.invalid"}}`, `{"A":{"$ref":"B","key":"extra"},"B":[]}`,
		`{"A":{"$ref":1}}`, `{"A":"string"}`, `{"bad.key":{}}`,
		`{"A":["` + strings.Repeat("a", 4096) + `"],"B":[` + strings.Repeat(`{"$ref":"A"},`, 1024) + `{}]}`,
	} {
		var theme Theme
		if err := json.Unmarshal([]byte(v3Fixture+`,"Definitions":`+defs+`}`), &theme); err == nil {
			t.Errorf("accepted %.50s", defs)
		}
	}
	var theme Theme
	if err := json.Unmarshal([]byte(v3Fixture+`,"Motion":{"$ref":"Missing"}}`), &theme); err == nil {
		t.Fatal("accepted a reference without definitions")
	}
	chain := map[string]any{"D0": []any{}}
	for i := 1; i <= 100; i++ {
		chain[fmt.Sprint("D", i)] = map[string]any{"$ref": fmt.Sprint("D", i-1)}
	}
	if err := expandThemeDefinitions(map[string]any{"Definitions": chain}); err == nil {
		t.Fatal("reference chain escaped depth budget")
	}
	nodes := `{"type":"view"}`
	doc := v3Fixture + `,"Definitions":{"D":[` + strings.Repeat(nodes+",", 2499) + nodes + `]},"Surfaces":{"App":{"WoxView":{"Background":{"View":{"version":1,"root":{"type":"stack","children":{"$ref":"D"}}}},"Foreground":{"View":{"version":1,"root":{"type":"stack","children":{"$ref":"D"}}}}}}}}`
	if err := json.Unmarshal([]byte(doc), &theme); err == nil || !strings.Contains(err.Error(), "5000") {
		t.Fatalf("expanded nodes escaped budget: %v", err)
	}
}

func TestThemeGroupContract(t *testing.T) {
	const p = `{"Group":"Coast","Start":"a","Segments":[{"From":"a","To":"a","StartMs":0,"EndMs":500,"Weight":1}]}`
	const src = `{"App":{"WoxView":{"Background":{"View":{"version":1,"root":{"type":"view","key":"sea"}},"Playback":` + p + `},"Foreground":{"View":{"version":1,"root":{"type":"view"}},"Playback":` + p + `}}}}`
	for _, tc := range []struct {
		before, after string
		valid         bool
	}{
		{`"Group"`, `"Target":"sea","Group"`, true},
		{`"Group"`, `"Target":"missing","Group"`, false},
		{`"Weight":1`, `"Weight":2`, false},
		{`"Coast"`, `"bad.group"`, false},
		{`"Playback":`, `"States":{"Idle":{"Paused":true}},"Playback":`, false},
	} {
		var surfaces ThemeSurfaces
		if err := json.Unmarshal([]byte(strings.Replace(src, tc.before, tc.after, 1)), &surfaces); err != nil {
			t.Fatal(err)
		}
		if err := surfaces.Validate(); (err == nil) != tc.valid {
			t.Errorf("%s: %v", tc.after, err)
		}
	}
}
