package launcher

import (
	"maps"
	"wox/plugin"
)

// sendEdit snapshots committed values only, so composing text stays in the native editor.
func (f *formState) sendEdit(submit bool) {
	if f.live == nil || f.submitting || f.editor != nil && f.editor.State().Composition != "" {
		return
	}
	focus := ""
	if f.focused >= 0 && f.focused < len(f.definitions) {
		focus = f.definitions[f.focused].Value.Key
	}
	if !submit && focus == f.focus && maps.Equal(f.previous, f.values) {
		return
	}
	f.version++
	edit := plugin.QueryFormEdit{Version: f.version, ActionID: f.action.ID, Values: maps.Clone(f.values)}
	if submit {
		f.submitting = true
		f.live.Submit(edit)
		return
	}
	if f.focus != focus {
		edit.Focus, edit.Blur = focus, f.focus
	}
	f.focus, f.previous = focus, edit.Values
	f.live.Change(edit)
}

// applyRequestedFocus consumes one imperative request without stealing focus on subsequent renders.
func (f *formState) applyRequestedFocus() bool {
	if f.live.FocusRequest <= f.focusRequest {
		return false
	}
	f.focusRequest = f.live.FocusRequest
	for index, def := range f.definitions {
		if def.Value.Key == f.live.Focus && index != f.focused && formDefinitionFocusable(def) {
			setFormFieldsFocusLocked(&f.formFieldsState, index)
			return true
		}
	}
	return false
}

// reconcileForm keeps the same editor when a live form changes unrelated fields.
// Earlier acknowledgements cannot overwrite newer edits or close a newer submission.
func (a *formActionController) reconcileForm(queryID string, rows []queryResult, callbacks *plugin.QueryInteractions) {
	f := a.form
	if f == nil || f.live == nil {
		return
	}
	if callbacks == nil || callbacks.PageID != f.pageID || callbacks.Form == nil {
		a.closeFormAction()
		return
	}
	f.live = callbacks.Form
	if reply := f.live.Submission; f.submitting && reply != nil && reply.Version == f.version {
		f.submitting = false
		if reply.OK && len(f.live.Errors) == 0 {
			a.closeFormAction()
			return
		}
		if reply.Error != "" {
			f.errors = map[string]string{f.focus: reply.Error}
			return
		}
	} else if f.live.Version < f.version {
		return
	}
	for _, row := range rows {
		if row.ID != f.resultID {
			continue
		}
		for _, action := range row.Actions {
			if action.ID != f.action.ID {
				continue
			}
			f.action, f.queryID, f.errors = action, queryID, f.live.Errors
			values := maps.Clone(f.values)
			maps.Copy(values, f.live.Values)
			next := newFormFieldsState(action.Form, values, true)
			for i, field := range next.definitions {
				if field.Value.Key != f.focus {
					continue
				}
				setFormFieldsFocusLocked(&next, i)
				if next.editor != nil && f.editor != nil {
					state := f.editor.State()
					if state.Text == values[f.focus] || state.Composition != "" {
						next.editor = f.editor
						next.values[f.focus] = state.Text
					}
				}
				break
			}
			f.formFieldsState = next
			if f.applyRequestedFocus() {
				a.updateFormTextInput(f.editor != nil)
			}
			f.previous = maps.Clone(next.values)
			f.sendEdit(false)
			return
		}
	}
	a.closeFormAction()
}
