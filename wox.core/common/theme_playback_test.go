package common

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestThemePlaybackContract(t *testing.T) {
	const src = `{"App":{"WoxView":{"Background":{"View":{"version":1,"root":{"type":"view"}},"Playback":{"Start":"sky","Segments":[{"From":"sky","To":"water","StartMs":0,"EndMs":800,"Weight":1},{"From":"water","To":"sky","StartMs":800,"EndMs":1800,"Weight":2,"MinDurationMs":500,"MaxDurationMs":1500}]}}}}}`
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
		{`"Start":"sky"`, `"Start":"missing"`}, {`"To":"water"`, `"To":"land"`},
		{`"StartMs":0`, `"StartMs":710`}, {`"Weight":2`, `"Weight":0`},
		{`"EndMs":1800`, `"EndMs":600001`}, {`"MinDurationMs":500`, `"MinDurationMs":1700`},
		{`"View":{"version":1,"root":{"type":"view"}},`, `"Triggers":{"OnShow":{}},`},
	} {
		if check(strings.Replace(src, pair[0], pair[1], 1)) == nil {
			t.Fatal("accepted", pair)
		}
	}
}
