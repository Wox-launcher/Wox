package common

import (
	"encoding/json"
	"strings"
	"testing"
)

// Validate bindings in the portable reader too, before a UI is mounted.
func TestThemeNodeAnimationContract(t *testing.T) {
	const src = `{"App":{"WoxView":{"OuterDecoration":{"Insets":{"Top":24},"View":{"version":1,"root":{"type":"stack","children":[{"type":"view","key":"pulse"},{"type":"stack","children":[{"type":"view","key":"star"}]}]}},"Triggers":{"Animations":[{"On":"ActionsOpened","Target":"pulse","Timeline":{"duration":400,"keyframes":[{"at":0,"scaleX":0.5},{"at":400,"scaleX":1}]}}],"OnInterval":[{"MinIntervalMs":1200,"MaxIntervalMs":2400,"RandomPosition":{"Width":10,"Height":10,"Edge":"Top"},"View":{"version":1,"root":{"type":"view","props":{"timeline":{"duration":100,"keyframes":[{"at":0},{"at":100,"opacity":0}]}}}}}]}}}}}`
	check := func(data string) error {
		var s ThemeSurfaces
		if err := json.Unmarshal([]byte(data), &s); err != nil {
			return err
		}
		return s.Validate()
	}
	if err := check(src); err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{
		{"ActionsOpened", "Tap"}, {"star", "pulse"}, {`"Target":"pulse"`, `"Target":"missing"`},
		{`"duration":400`, `"loop":true,"duration":400`}, {`"at":400`, `"at":300`},
		{`"scaleX":1`, `"scaleX":-1`}, {`"scaleX":1`, `"progress":1`},
		{`"Edge":"Top"`, `"Edge":"Right"`}, {`"Edge":"Top"`, `"Edge":"Unknown"`},
		{`"OuterDecoration":{"Insets":{"Top":24},`, `"Background":{`},
	} {
		if err := check(strings.Replace(src, pair[0], pair[1], 1)); err == nil {
			t.Fatal("accepted", pair)
		}
	}
}
