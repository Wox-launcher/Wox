package common

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// Unknown top-level fields stay inert even if their names collide with a
// development-only theme. Surface objects have always been strict in v2.
func TestThemeV2ReleaseBoundary(t *testing.T) {
	const extra = `"ResultItemIconGrayscale":1,"ResultItemActiveIconColor":"custom","ResultItemTailBorderRadius":-1,"ResultItemTailPaddingHorizontal":"invalid","ResultItemTailPaddingVertical":-2,"ResultItemTailBackgroundColor":false,"ResultItemActiveTailBackgroundColor":"invalid","Motion":{"Rules":false},"Effects":{"Default":{"Saturation":0}},"Components":{"ResultItem":{"TailBorderRadius":9}}`
	base := strings.TrimSuffix(minimalV2Theme, "}") + ","
	var expected, got Theme
	if err := json.Unmarshal([]byte(minimalV2Theme), &expected); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(base+extra+`,"linux":{"variants":{"hyprland":{"backgroundBlur":{`+extra+`}}}}}`), &got); err != nil {
		t.Fatal(err)
	}
	resolved, err := got.ResolveForTarget("linux", "hyprland", "backgroundBlur")
	if err != nil {
		t.Fatal(err)
	}
	for _, th := range []Theme{got, resolved} {
		if th.SchemaVersion != 2 || th.V3 != nil || th.HasWoxView() || th.ResultItemTailBorderRadius != nil || th.ResultItemTailPaddingHorizontal != nil || th.ResultItemTailPaddingVertical != nil || th.ResultItemActiveIconColor != "" || !reflect.DeepEqual(th.ResolvedColors(), expected.ResolvedColors()) {
			t.Fatal("v3 styles changed v2 rendering")
		}
	}
	for _, suffix := range []string{
		`"Surfaces":{"App":{"WoxView":{}}}`,
		`"windows":{"Surfaces":{"App":{"WoxView":null}}}`,
		`"linux":{"variants":{"hyprland":{"backgroundBlur":{"Surfaces":{"Toolbar":{"WoxView":{}}}}}}}`,
	} {
		if err := json.Unmarshal([]byte(base+suffix+"}"), &got); err == nil || !strings.Contains(err.Error(), "WoxView") {
			t.Errorf("unexpected surface validation: %s %v", suffix, err)
		}
	}
}
