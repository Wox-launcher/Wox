package woxview

import (
	"slices"
	"strings"
	"time"

	ui "wox/ui/runtime"
)

// pendingTextChange belongs to the document rather than the visible field, so
// virtualization cannot silently lose an edit waiting for its trailing edge.
type pendingTextChange struct {
	value    string
	handler  HandlerID
	revision uint64
	delay    int
	emit     func(args ...any)
	stop     func()
}

// scheduleTextChange only posts from the timer goroutine. All retained state and
// producer callbacks stay on the UI thread, including cancellation races.
func scheduleTextChange(delay time.Duration, callback func()) func() {
	timer := time.AfterFunc(delay, func() { _ = ui.Post(callback) })
	return func() { timer.Stop() }
}

// textChanged updates only delivery timing; the editor and form store have
// already received the edit synchronously before this method is called.
func (v *View) textChanged(c textFieldConfig, text string) {
	v.cancelChange(c.id)
	if c.onChange == nil {
		return
	}
	if c.props.ChangeDebounce == 0 {
		c.onChange(text)
		return
	}
	pending := &pendingTextChange{value: text, handler: c.props.OnChange.ID, revision: c.props.Revision, delay: c.props.ChangeDebounce, emit: c.onChange}
	v.changes[c.id] = pending
	pending.stop = v.scheduleChange(time.Duration(pending.delay)*time.Millisecond, func() {
		// Stop may race an already-posted timer callback. Identity, not timer
		// cancellation alone, decides whether this edit is still deliverable.
		if v.changes[c.id] == pending {
			v.flushChange(c.id)
		}
	})
}

// cancelChange invalidates the identity before stopping a possibly posted timer.
func (v *View) cancelChange(id string) {
	if pending := v.changes[id]; pending != nil {
		delete(v.changes, id)
		if pending.stop != nil {
			pending.stop()
		}
	}
}

// flushChange emits once, before blur or submit can produce a later event.
func (v *View) flushChange(id string) {
	if pending := v.changes[id]; pending != nil {
		v.cancelChange(id)
		pending.emit(pending.value)
	}
}

// flushFormChanges delivers pending edits in tree order before the form snapshot.
func (v *View) flushFormChanges(node *Node, id string) {
	v.flushChange(id)
	for i, child := range node.Children {
		v.flushFormChanges(child, nodeID(id, child, i))
	}
}

// FlushPendingEditorChanges delivers pending debounced markdown-editor edits in deterministic order
// before focus leaves the window or a discrete action can act on or replace the editor.
func (v *View) FlushPendingEditorChanges() {
	if len(v.editors) == 0 {
		return
	}
	var pending []*markdownEditorState
	for _, editor := range v.editors {
		if editor.pendingChangeToken != nil {
			pending = append(pending, editor)
		}
	}
	if len(pending) == 0 {
		return
	}
	slices.SortFunc(pending, func(a, b *markdownEditorState) int {
		if c := strings.Compare(a.config.key, b.config.key); c != 0 {
			return c
		}
		return strings.Compare(a.config.id, b.config.id)
	})
	for _, editor := range pending {
		editor.flushPendingChange()
	}
}

// reconcileChanges revokes delayed work on removal, reset, handler replacement,
// delay changes, disabling, or an authoritative value change, even offscreen.
func (v *View) reconcileChanges() {
	hasPendingEditors := false
	for _, editor := range v.editors {
		if editor.pendingChangeToken != nil {
			hasPendingEditors = true
			break
		}
	}
	if len(v.changes) == 0 && !hasPendingEditors {
		return
	}
	live := map[string]bool{}
	liveEditors := map[string]bool{}
	var walk func(*Node, string, bool)
	walk = func(node *Node, id string, disabled bool) {
		if form, ok := node.Props.(*FormProps); ok {
			disabled = disabled || form.Disabled
		}
		if pending := v.changes[id]; pending != nil {
			if field, ok := node.Props.(*TextFieldProps); ok {
				live[id] = !disabled && !field.Disabled && field.OnChange != nil && field.OnChange.ID == pending.handler && field.Revision == pending.revision && field.ChangeDebounce == pending.delay && v.fieldValues[id] == pending.value
			}
		}
		if editor := v.editors[id]; editor != nil && editor.pendingChangeToken != nil {
			if props, ok := node.Props.(*MarkdownEditorProps); ok {
				oldHandler, newHandler := HandlerID(""), HandlerID("")
				if editor.config.props.OnChange != nil {
					oldHandler = editor.config.props.OnChange.ID
				}
				if props.OnChange != nil {
					newHandler = props.OnChange.ID
				}
				liveEditors[id] = !props.ReadOnly && newHandler != "" && newHandler == oldHandler && props.Revision == editor.config.props.Revision && props.ChangeDebounce == editor.config.props.ChangeDebounce
			}
		}
		for i, child := range node.Children {
			walk(child, nodeID(id, child, i), disabled)
		}
	}
	if v.tree != nil && v.tree.Root != nil {
		walk(v.tree.Root, nodeID(v.prefix, v.tree.Root, 0), false)
	}
	for id := range v.changes {
		if !live[id] {
			v.cancelChange(id)
		}
	}
	for id, editor := range v.editors {
		if editor.pendingChangeToken != nil && !liveEditors[id] {
			editor.cancelPendingChange()
		}
	}
}

func (v *View) cancelChanges() {
	for id := range v.changes {
		v.cancelChange(id)
	}
}

// CancelPending releases document-owned deferred work on replacement or unmount.
func (v *View) CancelPending() {
	v.cancelChanges()
	for _, editor := range v.editors {
		editor.cancelPendingChange()
	}
	v.commands = nil
	v.clearPresence()
}
