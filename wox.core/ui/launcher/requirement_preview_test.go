package launcher

import (
	"encoding/json"
	"runtime"
	"strings"
	"testing"

	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func TestSubmitRequirementFormAttachesErrorsToFields(t *testing.T) {
	app := bindTestApp(&App{
		requirements: requirementController{
			requirementForm: &requirementFormState{
				formFieldsState: newFormFieldsState([]formDefinition{{
					Type: "textbox", Value: formDefinitionValue{Key: "api_key", Validators: []formValidator{{Type: "not_empty"}}},
				}, {
					Type: "textbox", Value: formDefinitionValue{Key: "client_id", Validators: []formValidator{{Type: "not_empty"}}},
				}}, map[string]string{"api_key": "", "client_id": "ok"}, false),
				key: "req",
			},
		},
	})
	setFormFieldsFocusLocked(&app.requirements.requirementForm.formFieldsState, 1)
	app.requirements.submitRequirementForm()
	if app.requirements.requirementForm.error != "" {
		t.Fatalf("footer error = %q, want field-scoped validation", app.requirements.requirementForm.error)
	}
	if got := app.requirements.requirementForm.fieldErrors["api_key"]; got == "" {
		t.Fatal("empty api_key should show an error under that field")
	}
	if _, exists := app.requirements.requirementForm.fieldErrors["client_id"]; exists {
		t.Fatalf("filled client_id should not have a field error, got %#v", app.requirements.requirementForm.fieldErrors)
	}
	if app.requirements.requirementForm.focused != 0 {
		t.Fatalf("focused field = %d, want the first invalid field", app.requirements.requirementForm.focused)
	}
	syncFormFieldsEditorLocked(&app.requirements.requirementForm.formFieldsState)
	if got := app.requirements.requirementForm.values["api_key"]; got != "" {
		t.Fatalf("validation copied client_id into api_key: %q", got)
	}
	app.requirements.requirementForm.editor.SetText("new-key", false)
	syncFormFieldsEditorLocked(&app.requirements.requirementForm.formFieldsState)
	if app.requirements.requirementForm.values["api_key"] != "new-key" || app.requirements.requirementForm.values["client_id"] != "ok" {
		t.Fatalf("editing after validation changed the wrong field: %#v", app.requirements.requirementForm.values)
	}
}

func TestRequirementFormPrimaryEnterSavesWithoutFieldFocus(t *testing.T) {
	app := bindTestApp(&App{})
	event := woxui.KeyEvent{Key: woxui.KeyEnter, Modifiers: woxui.KeyModifierControl, Down: true}
	if runtime.GOOS == "darwin" {
		event.Modifiers = woxui.KeyModifierMeta
	}
	if app.requirements.onRequirementFormKey(event) {
		t.Fatal("ctrl/cmd+enter must not save when no requirement form is visible")
	}
	app.requirements.requirementForm = &requirementFormState{saving: true}
	if !app.requirements.onRequirementFormKey(event) {
		t.Fatal("ctrl/cmd+enter should save while the requirement preview is visible, even if the query box has focus")
	}
}

func TestRequirementFormTabMovesOneHostFocusPerPress(t *testing.T) {
	fields := newFormFieldsState([]formDefinition{
		{Type: "textbox", Value: formDefinitionValue{Key: "url"}},
		{Type: "textbox", Value: formDefinitionValue{Key: "token"}},
	}, nil, true)
	app := bindTestApp(&App{requirements: requirementController{requirementForm: &requirementFormState{formFieldsState: fields}}})
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return woxwidget.Flex{Axis: woxwidget.Vertical, Children: []woxwidget.Widget{
			woxwidget.Focusable{Key: "requirement-form-field-0", OnKey: app.requirements.onRequirementFormKey, Child: woxwidget.Container{Width: 100, Height: 30}},
			woxwidget.Focusable{Key: "requirement-form-field-1", OnKey: app.requirements.onRequirementFormKey, OnFocusChange: func(focused bool) {
				if focused {
					app.requirements.focusRequirementFormField(1)
				}
			}, Child: woxwidget.Container{Width: 100, Height: 30}},
		}}
	})
	host.AttachServices(formTableHostServices{})
	app.host = host
	displayList := woxui.DisplayList{}
	host.Frame(&displayList, woxui.FrameInfo{Size: woxui.Size{Width: 100, Height: 80}, PixelSize: woxui.PixelSize{Width: 100, Height: 80}, Scale: 1})
	host.RequestFocus("requirement-form-field-0")

	if !host.Key(woxui.KeyEvent{Key: woxui.KeyTab, Down: true}) || app.requirements.requirementForm.focused != 1 {
		t.Fatal("Tab from the first requirement field did not focus the second field")
	}
	host.Key(woxui.KeyEvent{Key: woxui.KeyTab})
	if app.requirements.requirementForm.focused != 1 {
		t.Fatal("Tab key release moved requirement focus back to the first field")
	}
}

func TestRequirementPreviewRendersSettingTooltipAsMarkdown(t *testing.T) {
	app, result := requirementTestPreview(t, "Create an app at [Spotify Dashboard](https://developer.spotify.com/dashboard).")
	view := app.buildRequirementPreview(result, result.Preview, defaultPalette(), 420, 360)
	link, ok := findSemantics(view, "requirement-form-field-0-description-link-1")
	if !ok || link.Role != woxui.AccessibilityRoleLink || link.Label != "Spotify Dashboard" {
		t.Fatal("requirement setting tooltip was not rendered as Markdown")
	}
}

// requirementTestPreview prepares a real query requirement without opening a native window.
func requirementTestPreview(t *testing.T, help string) (*App, queryResult) {
	t.Helper()
	app := bindTestApp(&App{})
	app.language.translations = map[string]string{
		"plugin_query_requirement_settings_save": "Save and Continue", "ui_saving": "Saving...",
	}
	payload, err := json.Marshal(queryRequirementPreviewData{
		PluginID: "example", Title: "Configure Example", Message: "Enter a key.",
		SettingDefinitions: []formDefinition{{Type: "password", Value: formDefinitionValue{Key: "api", Label: "API Key", Tooltip: help}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	result := queryResult{QueryID: "query", ID: "result", Preview: queryPreview{PreviewType: "query_requirement_settings", PreviewData: string(payload)}}
	if err := app.requirements.activateRequirementPreview(result, result.Preview); err != nil {
		t.Fatal(err)
	}
	return app, result
}

func TestRequirementPreviewSaveAction(t *testing.T) {
	app, result := requirementTestPreview(t, "")
	button := func() woxwidget.Semantics {
		view := app.buildRequirementPreview(result, result.Preview, defaultPalette(), 440, 260)
		save, ok := findSemantics(view, "requirement-form-save")
		if !ok {
			t.Fatal("missing save button")
		}
		return save
	}
	save := button()
	wantShortcut := strings.Join(formatHotkeyLabels(primaryHotkey("enter")), "+")
	if save.Label != "Save and Continue" || save.Description != wantShortcut || save.Disabled {
		t.Fatalf("save label = %q, shortcut = %q, disabled = %v", save.Label, save.Description, save.Disabled)
	}
	app.requirements.requirementForm.saving = true
	if saving := button(); saving.Label != "Saving..." || !saving.Disabled || len(saving.Actions) != 0 {
		t.Fatalf("saving button = %#v", saving)
	}
}

func TestRequirementPreviewHeightFitsContentAndCapsLongHelp(t *testing.T) {
	palette := defaultPalette()
	height := func(help string, limit int) int {
		app, result := requirementTestPreview(t, help)
		return app.requirementPreviewHeight(result, palette, 760, limit)
	}
	short := height("", 540)
	long := height(strings.Repeat("1. A step\n", 6), 540)
	if short < 150 || short >= 260 || long <= short || long >= 540 {
		t.Fatalf("one field = %d, six steps = %d", short, long)
	}
	if tall := height(strings.Repeat("1. A step\n", 60), 540); tall != 540 {
		t.Fatalf("long form height = %d, want launcher limit", tall)
	}
}

// The full-width arrangement must keep empty labels, path pickers and choice controls usable.
func TestRequirementPreviewMultipleControls(t *testing.T) {
	app, result := requirementTestPreview(t, "")
	form := app.requirements.requirementForm
	form.formFieldsState = newFormFieldsState([]formDefinition{
		{Type: "textbox", Value: formDefinitionValue{Key: "user"}},
		{Type: "dirPath", Value: formDefinitionValue{Key: "folder", Label: "Destination"}},
		{Type: "select", Value: formDefinitionValue{Key: "mode", Label: "Mode"}},
		{Type: "checkbox", Value: formDefinitionValue{Key: "enabled", Label: "Enabled"}},
	}, nil, false)
	const width = 440
	palette := defaultPalette()
	height := app.requirementPreviewHeight(result, palette, width, 540)
	host := woxwidget.NewHost(func(frame woxui.FrameInfo) woxwidget.Widget {
		return app.buildRequirementPreview(result, result.Preview, palette, width, frame.Size.Height)
	})
	host.AttachServices(&chatEditorHostServices{})
	defer host.Dispose()
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: width, Height: float32(height)}, PixelSize: woxui.PixelSize{Width: width, Height: height}, Scale: 1})
	bounds := func(key woxwidget.Key) woxui.Rect {
		t.Helper()
		rect, ok := host.BoundsForKey(key)
		if !ok {
			t.Fatalf("missing %s", key)
		}
		return rect
	}
	text, path := bounds("requirement-form-field-0"), bounds("requirement-form-field-1")
	browse, choice := bounds("requirement-form-field-1-browse"), bounds("requirement-form-field-2")
	toggle, save := bounds("requirement-form-field-3"), bounds("requirement-form-save")
	if text.Width != width-40 || choice.Width != text.Width || path.X != text.X || browse.X+browse.Width != text.X+text.Width || path.Height != browse.Height {
		t.Fatalf("text = %+v, path = %+v, browse = %+v, select = %+v", text, path, browse, choice)
	}
	if text.Y >= path.Y || path.Y >= choice.Y || choice.Y >= toggle.Y || toggle.Y+toggle.Height > save.Y {
		t.Fatalf("unexpected control positions: %+v", []woxui.Rect{text, path, choice, toggle, save})
	}
}

// Keep the last instruction reachable without moving the action or losing the input's focus target.
func TestRequirementPreviewScrollAndDensity(t *testing.T) {
	for _, density := range []string{"compact", "normal", "comfortable", "large"} {
		t.Run(density, func(t *testing.T) {
			app, result := requirementTestPreview(t, strings.Repeat("1. A setup step\n", 18)+"\n[Last step](https://example.com)")
			metrics := launcherDensityMetricsFor(density)
			app.appearance.densityMetrics = metrics
			frame := woxui.FrameInfo{Size: woxui.Size{Width: 420, Height: 300}, PixelSize: woxui.PixelSize{Width: 630, Height: 450}, Scale: 1.5}
			host := woxwidget.NewHost(func(frame woxui.FrameInfo) woxwidget.Widget {
				return app.buildRequirementPreview(result, result.Preview, defaultPalette(), frame.Size.Width, frame.Size.Height)
			})
			host.AttachServices(&chatEditorHostServices{})
			defer host.Dispose()
			draw := func() { host.Frame(&woxui.DisplayList{}, frame) }
			bounds := func(key woxwidget.Key) woxui.Rect {
				t.Helper()
				rect, ok := host.BoundsForKey(key)
				if !ok {
					t.Fatalf("missing %q", key)
				}
				return rect
			}
			draw()
			input := bounds("requirement-form-field-0")
			save := bounds("requirement-form-save")
			if input.X != metrics.scaled(20) || input.Width != frame.Size.Width-2*input.X || input.Height != metrics.scaled(32) || input.Height != save.Height {
				t.Fatalf("input = %+v, save = %+v", input, save)
			}
			host.Pointer(woxui.PointerEvent{Kind: woxui.PointerScroll, Position: woxui.Point{X: 120, Y: 200}, Scroll: woxui.Point{Y: -1000}})
			draw()
			last := bounds("requirement-form-field-0-description-link-1")
			if last.Y < 0 || last.Y+last.Height > save.Y || bounds("requirement-form-save") != save {
				t.Fatalf("last step = %+v, save = %+v", last, save)
			}
			app.requirements.requirementForm.fieldErrors = map[string]string{"api": "Please provide an API key"}
			setFormFieldsFocusLocked(&app.requirements.requirementForm.formFieldsState, 0)
			draw()
			draw()
			if field := bounds("requirement-form-field-0"); field.Y < 0 || field.Y+field.Height > save.Y {
				t.Fatalf("focused input = %+v, save = %+v", field, save)
			}
		})
	}
}
