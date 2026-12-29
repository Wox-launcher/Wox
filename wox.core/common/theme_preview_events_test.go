package common

import "testing"

// Bad histories must fail before a native canvas or private scene is allocated.
func TestPreviewEvents(t *testing.T) {
	zero, six := 0, 6
	o := ThemePreviewOptions{State: PreviewWidgets, Width: 440, Scale: 1}
	for _, events := range [][]ThemePreviewEvent{
		{{Action: PreviewShow, At: 1}}, {{Action: PreviewSelect, Index: &zero}},
		{{Action: PreviewQuery, Text: "x"}, {Action: PreviewSelect, Index: &six}},
		{{Action: PreviewQuery, Text: "x"}, {Action: PreviewSelect}},
		{{Action: PreviewQuery, At: 4}, {Action: PreviewClear, At: 2}},
		{{Action: "Execute"}}, {{Action: PreviewClear, Text: "x"}}, make([]ThemePreviewEvent, 33),
	} {
		o.Events = events
		if o.Validate() == nil {
			t.Fatalf("accepted %+v", events)
		}
	}
	o.Events = []ThemePreviewEvent{{Action: PreviewCompose, Text: "a"}, {At: 90, Action: PreviewSelect, Index: &zero}, {At: 120, Action: PreviewClear}}
	if err := o.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestPreviewEventsHomeSelection(t *testing.T) {
	i := 1
	for _, state := range []PreviewState{PreviewIdle, PreviewWidgets, PreviewHomeResults, PreviewHomeMixed} {
		o := ThemePreviewOptions{Width: 800, Scale: 1, State: state, Events: []ThemePreviewEvent{
			{Action: PreviewShow}, {Action: PreviewSelect, Index: &i}, {Action: PreviewQuery, Text: "demo"},
			{Action: PreviewClear}, {Action: PreviewSelect, Index: &i},
		}}
		if (o.Validate() == nil) != (state == PreviewHomeResults || state == PreviewHomeMixed) {
			t.Fatalf("incorrect selection availability on %s", state)
		}
	}
}
