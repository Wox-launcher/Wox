package launcher

import (
	"testing"
	"wox/plugin"
)

// TestLiveActionForm preserves the editor through reordering and ignores stale server echoes.
func TestLiveActionForm(t *testing.T) {
	var changes, submits []plugin.QueryFormEdit
	callbacks := &plugin.QueryInteractions{PageID: "page", Form: &plugin.QueryFormInteractions{
		Change: func(e plugin.QueryFormEdit) { changes = append(changes, e) },
		Submit: func(e plugin.QueryFormEdit) { submits = append(submits, e) },
	}}
	field := formDefinition{Type: "textbox", Value: formDefinitionValue{Key: "name", DefaultValue: "initial"}}
	extra := formDefinition{Type: "checkbox", Value: formDefinitionValue{Key: "extra", DefaultValue: "false"}}
	state := &formState{formFieldsState: newFormFieldsState([]formDefinition{field}, nil, true), pageID: "page", resultID: "row", action: resultAction{ID: "save"}, live: callbacks.Form}
	forms := formActionController{form: state}
	state.sendEdit(false)
	if len(changes) != 1 || changes[0].Focus != "name" {
		t.Fatal("focus was not delivered")
	}
	setFormFieldsTextLocked(&state.formFieldsState, 0, "edited")
	state.sendEdit(false)
	editor := state.editor
	rows := []queryResult{{ID: "row", Actions: []resultAction{{ID: "save", Form: []formDefinition{extra, field}}}}}
	callbacks.Form.Version = 1
	callbacks.Form.Values = map[string]string{"name": "stale"}
	forms.reconcileForm("new", rows, callbacks)
	if state.values["name"] != "edited" {
		t.Fatal("stale echo overwrote edit")
	}
	callbacks.Form.Version = state.version
	callbacks.Form.Values = map[string]string{"name": "edited"}
	forms.reconcileForm("new", rows, callbacks)
	if state.focused != 1 || state.editor != editor || state.values["extra"] != "false" {
		t.Fatal("dynamic insertion lost state")
	}
	state.sendEdit(true)
	state.sendEdit(true)
	if len(submits) != 1 {
		t.Fatal("duplicate submit")
	}
	callbacks.Form.Errors = map[string]string{"name": "invalid"}
	callbacks.Form.Submission = &plugin.QueryFormSubmission{Version: submits[0].Version, OK: true}
	forms.reconcileForm("after", rows, callbacks)
	if forms.form == nil || state.submitting || state.errors["name"] != "invalid" || state.focused != 1 {
		t.Fatal("validation lost the active form")
	}
}

// TestPageScrollCallbacks checks logical extents for both a short page and a scrolled one.
func TestPageScrollCallbacks(t *testing.T) {
	var offsets []float32
	count := 0
	c := resultController{layout: queryLayout{Interactions: &plugin.QueryInteractions{
		NearEnd: func() { count++ }, OnScroll: func(offset float32) { offsets = append(offsets, offset) },
	}}}
	c.observeResultScroll(scrollController{viewport: 200, content: 100})
	c.observeResultScroll(scrollController{viewport: 200, content: 800, offset: 100})
	c.observeResultScroll(scrollController{viewport: 200, content: 800, offset: 595})
	if count != 2 || len(offsets) != 2 || offsets[1] != 595 {
		t.Fatalf("pagination %v offsets %v", count, offsets)
	}
}
