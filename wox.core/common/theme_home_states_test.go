package common

import (
	"encoding/json"
	"strings"
	"testing"
)

// A state can reference only an unambiguous key in its own persistent scene.
func TestThemeHomeStateValidation(t *testing.T) {
	const src = `{"App":{"WoxView":{"Background":{"View":{"version":1,"root":{"type":"stack","children":[{"type":"view","key":"dot"},{"type":"view","key":"line"}]}},"States":{"HomeResults":{"HiddenTargets":["dot"],"TransitionMs":120},"HomeMixed":{"Opacity":0.25}}}}}}`
	for _, pair := range [][2]string{{"line", "dot"}, {`["dot"]`, `["other"]`}, {"0.25", "1.1"}, {"120", "2001"}, {"HomeMixed", "HomeMix"}} {
		var defs ThemeSurfaces
		if err := json.Unmarshal([]byte(strings.Replace(src, pair[0], pair[1], 1)), &defs); err == nil && defs.Validate() == nil {
			t.Errorf("accepted %v", pair)
		}
	}
}
