package launcher

import (
	"testing"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func TestMeasureFormLabelWidthUsesSurfaceMinimumWithoutWindow(t *testing.T) {
	app := bindTestApp(&App{})
	if got := app.measureFormLabelWidth(nil, nil, 60, 0); got != 60 {
		t.Fatalf("form label width = %.0f, want action form minimum 60", got)
	}
}

func TestAIModelsFromOptionsPreservesProviderAlias(t *testing.T) {
	models := aiModelsFromOptions([]formOption{
		{Value: `{"Name":"deepseek-v4-flash","Provider":"deepseek","ProviderAlias":"work"}`},
		{Value: `not-json`},
	})
	if len(models) != 1 {
		t.Fatalf("parsed model count = %d, want 1", len(models))
	}
	if models[0].Name != "deepseek-v4-flash" || models[0].Provider != "deepseek" || models[0].ProviderAlias != "work" {
		t.Fatalf("parsed model = %#v", models[0])
	}
}

// Signed plugin values and optional bounded columns have different stepping policies.
func TestSettingsNumberStep(t *testing.T) {
	integer := formValidatorValue{IsInteger: true}
	bounded := formValidatorValue{IsInteger: true, Optional: true, HasRange: true, Min: 5, Max: 15}
	for _, test := range []struct {
		rule    formValidatorValue
		value   string
		delta   int
		want    string
		enabled bool
	}{
		{bounded, "", 1, "5", true}, {bounded, "", -1, "", false}, {bounded, "5", -1, "", false}, {bounded, "15", 1, "", false},
		{bounded, " 14 ", 1, "15", true}, {integer, "0", -1, "-1", true}, {integer, "1.5", 1, "", false},
		{formValidatorValue{IsFloat: true}, "1.5", -1, "0.5", true}, {formValidatorValue{IsFloat: true}, "NaN", 1, "", false},
		{formValidatorValue{IsFloat: true}, "1.1", -1, "0.1", true}, {formValidatorValue{IsFloat: true}, "0.7", -1, "-0.3", true},
	} {
		got, ok := formNumberStep(test.value, test.rule, test.delta)
		if ok != test.enabled || (ok && got != test.want) {
			t.Errorf("step %q by %d = %q,%v", test.value, test.delta, got, ok)
		}
	}
}

// Only validated single-line settings get buttons, even when plain text looks numeric.
func TestSettingsFormNumberControls(t *testing.T) {
	app := bindTestApp(&App{})
	for _, tc := range []struct {
		prefix, kind       string
		lines              int
		validated, buttons bool
	}{
		{"plugin-settings", "textbox", 1, true, true},
		{"form-table-row", "textbox", 1, true, true},
		{"plugin-settings", "textbox", 1, false, false},
		{"plugin-settings", "password", 1, true, false},
		{"plugin-settings", "textbox", 3, true, false},
		{"action-form", "textbox", 1, true, false},
	} {

		definition := formDefinition{Type: tc.kind, Value: formDefinitionValue{Key: "count", Label: "Count", MaxLines: tc.lines}}
		if tc.validated {
			definition.Value.Validators = optionalIntegerValidators(true, 5, 15, "")
		}
		fields := formFieldsSnapshot{values: map[string]string{"count": "8"}}
		callbacks := formFieldCallbacks{idPrefix: tc.prefix, focus: func(int) {}, setText: func(_ int, text string) { fields.values["count"] = text }}
		if tc.prefix != "action-form" {
			callbacks.stepText = callbacks.setText
		}
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
			return app.buildFormTextbox(fields, callbacks, settingsPalette(), 0, definition, 480, 100)
		})
		host.AttachServices(formTableHostServices{})
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 480, Height: 120}, Scale: 1})
		plus, ok := host.BoundsForKey(woxwidget.Key(tc.prefix + "-field-0-step-+"))
		if ok != tc.buttons {
			t.Fatalf("%+v plus visibility = %v", tc, ok)
		}
		if ok {
			for _, kind := range []woxui.PointerEventKind{woxui.PointerDown, woxui.PointerUp} {
				host.Pointer(woxui.PointerEvent{Kind: kind, Button: woxui.PointerButtonPrimary, Position: woxui.Point{X: plus.X + plus.Width/2, Y: plus.Y + plus.Height/2}})
			}
			if fields.values["count"] != "9" {
				t.Fatalf("%s step returned %s", tc.prefix, fields.values["count"])
			}
		}
		host.Dispose()
	}
}
