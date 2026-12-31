package launcher

import (
	"context"
	"maps"
	"reflect"
	"strings"
	"wox/common"
	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	"wox/util"
)

type queryHintResolver interface {
	ResolveQueryHint(context.Context, string) *common.QueryHint
}

// queryHintEditor tracks semantic ranges and query-box undo for one continuous text editor.
type queryHintEditor struct {
	paintHint     *common.QueryHint
	highlightText string
	highlights    []common.QueryHighlightSpan
	active        int
	prefix        string
	candidate     *common.QueryHint
	template      *common.QueryHint
	suppressed    string
	allSelected   bool
	undo          []queryHintSnapshot
	redo          []queryHintSnapshot
}

// queryHintSnapshot is one query-box undo entry: document, hint, caret, routing, and result selection.
type queryHintSnapshot struct {
	paintHint       *common.QueryHint
	template        *common.QueryHint
	hint            *common.QueryHint
	text            string
	active          int
	prefix          string
	queryType       string
	scope           queryScope
	selection       selection
	refinements     map[string]string
	contextData     map[string]string
	caret           woxui.TextSelection
	resultSelection *queryResultSelection
}

// queryResultSelection identifies an undo target without query-specific plugin result IDs.
type queryResultSelection struct {
	title    string
	subTitle string
	index    int
}

// captureQuerySnapshot records the query box document and routing state for undo.
func (a *queryController) captureQuerySnapshot() queryHintSnapshot {
	s := &a.queryHintEditorState
	queryType := a.query.QueryType
	if queryType == "" {
		queryType = "input"
	}
	caret := woxui.TextSelection{}
	if a.editor != nil {
		state := a.editor.State()
		if state.Text == a.query.QueryText {
			caret = state.Selection
		} else {
			end := len([]rune(a.query.QueryText))
			caret = woxui.TextSelection{Anchor: end, Focus: end}
		}
	}
	var resultSelection *queryResultSelection
	if pending := a.resultList.pendingSelection; pending != nil && pending.queryID == a.query.QueryID && pending.querySnapshot != nil {
		// Rapid undo/redo must retain the intended target, not a partial or stale result list.
		copy := *pending.querySnapshot
		resultSelection = &copy
	} else if a.resultList.resultsQueryID == a.query.QueryID && a.resultList.selected >= 0 && a.resultList.selected < len(a.resultList.results) && !a.resultList.results[a.resultList.selected].IsGroup {
		result := a.resultList.results[a.resultList.selected]
		resultSelection = &queryResultSelection{title: result.Title, subTitle: result.SubTitle, index: a.resultList.selected}
	}
	return queryHintSnapshot{
		paintHint:       s.paintHint,
		template:        s.template.Clone(),
		hint:            a.query.QueryHint.Clone(),
		text:            a.query.QueryText,
		active:          s.active,
		prefix:          s.prefix,
		queryType:       queryType,
		scope:           cloneQueryScope(a.query.QueryScope),
		selection:       cloneSelection(a.query.QuerySelection),
		refinements:     cloneStringMap(a.query.QueryRefinements),
		contextData:     cloneStringMap(a.query.ContextData),
		caret:           caret,
		resultSelection: resultSelection,
	}
}

// querySnapshotSameContent includes routing data because identical text can target different plugin state.
func querySnapshotSameContent(left, right queryHintSnapshot) bool {
	return left.paintHint == right.paintHint && left.text == right.text && left.active == right.active && left.prefix == right.prefix &&
		left.queryType == right.queryType && reflect.DeepEqual(left.hint, right.hint) &&
		reflect.DeepEqual(left.scope, right.scope) && reflect.DeepEqual(left.selection, right.selection) &&
		maps.Equal(left.refinements, right.refinements) && maps.Equal(left.contextData, right.contextData)
}

// cloneQueryScope copies plugin scope so undo snapshots cannot alias live query state.
func cloneQueryScope(scope queryScope) queryScope {
	if len(scope.Plugins) == 0 {
		return queryScope{}
	}
	plugins := make([]queryScopePlugin, len(scope.Plugins))
	copy(plugins, scope.Plugins)
	return queryScope{Plugins: plugins}
}

func cloneSelection(value selection) selection {
	return selection{Type: value.Type, Text: value.Text, FilePaths: append([]string(nil), value.FilePaths...)}
}

// rememberQueryHint snapshots content before an element edit or a structural transition.
func (a *queryController) rememberQueryHint() {
	a.appendQueryUndo(a.captureQuerySnapshot())
}

// appendQueryUndo records one query-box snapshot and drops the oldest entry past the cap.
func (a *queryController) appendQueryUndo(snapshot queryHintSnapshot) {
	s := &a.queryHintEditorState
	if len(s.undo) > 0 && querySnapshotSameContent(s.undo[len(s.undo)-1], snapshot) {
		s.undo[len(s.undo)-1].resultSelection = snapshot.resultSelection
		s.redo = nil
		return
	}
	s.undo = append(s.undo, snapshot)
	if len(s.undo) > 100 {
		s.undo = s.undo[len(s.undo)-100:]
	}
	s.redo = nil
}

// applyQuerySnapshot restores one query-box undo or redo entry, including plugin scope.
func (a *queryController) applyQuerySnapshot(snapshot queryHintSnapshot) {
	s := &a.queryHintEditorState
	s.paintHint = snapshot.paintHint
	s.highlightText, s.highlights = "", nil
	s.template = snapshot.template.Clone()
	a.query.QueryHint = snapshot.hint.Clone()
	a.query.QueryText = snapshot.text
	a.query.QueryType = snapshot.queryType
	if a.query.QueryType == "" {
		a.query.QueryType = "input"
	}
	a.query.QueryScope = cloneQueryScope(snapshot.scope)
	a.query.QuerySelection = cloneSelection(snapshot.selection)
	a.query.QueryRefinements = cloneStringMap(snapshot.refinements)
	a.query.ContextData = cloneStringMap(snapshot.contextData)
	s.active, s.prefix, s.allSelected, s.candidate = snapshot.active, snapshot.prefix, false, nil
	if a.editor != nil {
		a.editor.SetText(snapshot.text, false)
		a.editor.SetSelection(snapshot.caret.Anchor, snapshot.caret.Focus)
	}
	s.suppressed = snapshot.text
	a.queryHintChangedWithSelection(snapshot.resultSelection)
}

// installQueryHint installs semantic content without splitting the native text editor.
func (a *queryController) installQueryHint(hint *common.QueryHint) {
	a.queryHintEditorState.paintHint = nil
	a.queryHintEditorState.highlightText, a.queryHintEditorState.highlights = "", nil
	a.queryHintEditorState.template = nil
	a.query.QueryHint = hint.Clone()
	a.query.QueryText = hint.PlainText()
	a.queryHintEditorState.active = 0
	a.queryHintEditorState.prefix = ""
	a.queryHintEditorState.candidate = nil
	if len(hint.Elements) > 0 && hint.Elements[0].Kind == common.QueryElementText {
		a.queryHintEditorState.prefix = hint.Elements[0].Text
	}
	for i, e := range hint.Elements {
		if e.Kind != common.QueryElementText {
			a.queryHintEditorState.active = i
			break
		}
	}
	a.editor.SetText(hint.PlainText(), false)
	// Installing a hint must leave a visible caret, not preselect the block.
	_, end := queryElementRange(hint, a.queryHintEditorState.active)
	a.editor.SetCaret(end)
}

// installQueryHintTemplate defers unused whitespace separators until navigation needs them.
func (a *queryController) installQueryHintTemplate(template *common.QueryHint) {
	hint := template.Clone()
	lastValue := 0
	for i, element := range hint.Elements {
		if element.Kind != common.QueryElementText && element.Content() != "" {
			lastValue = i
		}
	}
	for i := lastValue + 1; i < len(hint.Elements); i++ {
		element := &hint.Elements[i]
		if element.Kind == common.QueryElementText && strings.Trim(element.Text, " ") == "" {
			element.Text = ""
		}
	}
	a.installQueryHint(hint)
	a.queryHintEditorState.template = template.Clone()
}

// updateQueryHintText maps continuous edits back to semantic values, or offers a command template.
func (a *queryController) updateQueryHintText(text string) string {
	s := &a.queryHintEditorState
	if s.paintHint != nil {
		// An explicit ChangeQuery decoration belongs to its original query context.
		prefix, _, hasPrefix := strings.Cut(a.query.QueryText, " ")
		if text == "" || hasPrefix && !strings.HasPrefix(text, prefix+" ") {
			s.paintHint = nil
		}
	}
	if hint := a.query.QueryHint; hint != nil {
		a.rememberQueryHint()
		// A trigger's editable command suggestion must not swallow a more specific
		// command template when the user types its context separator.
		if strings.HasSuffix(text, " ") && text != hint.PlainText() {
			if resolver, ok := a.services.(queryHintResolver); ok {
				if next := resolver.ResolveQueryHint(a.lifecycleCtx, text); next != nil && len(next.Elements) > 0 && next.Elements[0].Kind == common.QueryElementText && len(next.Elements[0].Text) > len(s.prefix) {
					selection := a.editor.State().Selection
					// Keep authored whitespace rather than normalizing the user's text.
					next.Elements[0].Text = text
					a.installQueryHintTemplate(next)
					a.editor.SetSelection(selection.Anchor, selection.Focus)
					return a.query.QueryText
				}
			}
		}
		// A local edit retains its argument identity. Edits across semantic boundaries
		// keep the user's text but discard metadata that can no longer be trusted.
		old, updated := []rune(hint.PlainText()), []rune(text)
		start := 0
		for start < len(old) && start < len(updated) && old[start] == updated[start] {
			start++
		}
		end, newEnd := len(old), len(updated)
		for end > start && newEnd > start && old[end-1] == updated[newEnd-1] {
			end--
			newEnd--
		}
		if string(old) == text {
			return text
		}
		owner := -1
		for n := 0; n < len(hint.Elements); n++ {
			i := (s.active + n) % len(hint.Elements)
			left, right := queryElementRange(hint, i)
			if hint.Elements[i].Kind == common.QueryElementArgument && start >= left && end <= right {
				owner = i
				break
			}
		}
		if owner >= 0 {
			next := hint.Clone()
			left, right := queryElementRange(hint, owner)
			next.Elements[owner].Value = string(updated[left : right+len(updated)-len(old)])
			a.query.QueryHint = next
			s.active = owner
		} else {
			a.query.QueryHint = nil
			// Word deletion can cross argument separators and return exactly to the
			// context prefix. Resolve its empty template again instead of suppressing it.
			if text != s.prefix {
				s.suppressed = text
			}
		}
		s.allSelected = false
		if a.query.QueryHint != nil || text != s.prefix {
			return text
		}
	}
	s.candidate = nil
	if len(s.undo)+len(s.redo) > 0 && text != a.query.QueryText {
		a.rememberQueryHint()
	}
	if a.query.QueryType != "input" || text == s.suppressed {
		return text
	}
	s.suppressed = ""
	resolver, ok := a.services.(queryHintResolver)
	if !ok {
		return text
	}
	hint := resolver.ResolveQueryHint(a.lifecycleCtx, text)
	if hint == nil {
		return text
	}
	if !strings.HasSuffix(text, " ") {
		s.candidate = hint
		return text
	}
	a.rememberQueryHint()
	a.installQueryHintTemplate(hint)
	return a.query.QueryText
}

// queryHintChanged shares normal query invalidation without treating full text as a slot edit.
func (a *queryController) queryHintChanged() {
	a.queryHintChangedWithSelection(nil)
}

// queryHintChangedWithSelection binds an undo target before services can return query results.
func (a *App) queryHintChangedWithSelection(resultSelection *queryResultSelection) {
	a.beginQueryGenerationLocked()
	if resultSelection != nil {
		copy := *resultSelection
		a.resultList.pendingSelection = &pendingResultSelection{queryID: a.querySession.query.QueryID, querySnapshot: &copy}
		a.resultList.resultScrollDetached = false
	}
	a.querySession.beginQueryTransitionLocked(queryTransition{})
	a.querySession.completionHint = nil
	a.querySession.canRecallHistory = false
	if a.window != nil {
		_ = a.window.InvalidateInteractive()
	}
	a.previews.reconcileSelectedPreview()
	if a.services != nil {
		if err := a.sendCurrentQuery(); err != nil {
			util.GetLogger().Error(a.lifecycleCtx, err.Error())
		}
	}
}

// focusQueryElement changes only local editing state; navigation never starts a query.
func (a *queryController) focusQueryElement(index int) bool {
	hint := a.query.QueryHint
	if hint == nil || a.editor.State().Composition != "" {
		return false
	}
	direction := 1
	if index < a.queryHintEditorState.active {
		direction = -1
	}
	// Tab traverses semantic values, never command text, and stops at either end.
	next := index
	for next >= 0 && next < len(hint.Elements) && hint.Elements[next].Kind == common.QueryElementText {
		next += direction
	}
	if next < 0 || next >= len(hint.Elements) {
		return false
	}
	if template := a.queryHintEditorState.template; direction > 0 && template != nil {
		updated := hint.Clone()
		for i := 1; i < next; i++ {
			if updated.Elements[i].Kind != common.QueryElementText || updated.Elements[i].Text != "" {
				continue
			}
			for _, original := range template.Elements {
				if original.Id == updated.Elements[i].Id {
					updated.Elements[i].Text = original.Text
					break
				}
			}
		}
		if updated.PlainText() != hint.PlainText() {
			a.rememberQueryHint()
			hint = updated
			a.query.QueryHint = hint
			a.query.QueryText = hint.PlainText()
			a.editor.SetText(a.query.QueryText, false)
			a.queryHintChanged()
		}
	}
	a.queryHintEditorState.active = next
	a.queryHintEditorState.allSelected = false
	start, end := queryElementRange(hint, next)
	a.editor.SetSelection(start, end)
	if a.window() != nil {
		_ = a.window().Invalidate()
	}
	return true
}

// queryHintResolveActive mirrors Tab's live slot: keep the last target until the
// caret leaves it, including the shared caret point after a command prefix.
func queryHintResolveActive(hint *common.QueryHint, active int, selection woxui.TextSelection) int {
	if hint == nil || len(hint.Elements) == 0 {
		return active
	}
	if active < 0 || active >= len(hint.Elements) {
		active = queryHintFirstValueIndex(hint)
	}
	left, right := queryElementRange(hint, active)
	if selection.Start() < left || selection.End() > right {
		for i := range hint.Elements {
			start, end := queryElementRange(hint, i)
			if selection.Start() >= start && selection.End() <= end {
				return i
			}
		}
	}
	return active
}

func queryHintFirstValueIndex(hint *common.QueryHint) int {
	if hint == nil {
		return 0
	}
	for i, element := range hint.Elements {
		if element.Kind != common.QueryElementText {
			return i
		}
	}
	return 0
}

// queryHintForwardTabTarget is the next semantic value forward Tab would focus.
func queryHintForwardTabTarget(hint *common.QueryHint, active int) (int, bool) {
	if hint == nil || active < 0 || active >= len(hint.Elements) {
		return -1, false
	}
	element := hint.Elements[active]
	if element.Required && strings.TrimSpace(element.Value) == "" {
		return -1, false
	}
	next := active + 1
	for next < len(hint.Elements) && hint.Elements[next].Kind == common.QueryElementText {
		next++
	}
	if next >= len(hint.Elements) {
		return -1, false
	}
	return next, true
}

// queryHintSuggestion is shared by painting and acceptance so Tab only inserts
// a suffix that the focused editor can advertise at the current argument end.
func queryHintSuggestion(hint *common.QueryHint, active int, state woxui.TextEditingState, focused bool) (int, string) {
	if !focused || hint == nil || state.Composition != "" || !state.Selection.Collapsed() || state.Text != hint.PlainText() {
		return -1, ""
	}
	active = queryHintResolveActive(hint, active, state.Selection)
	if active < 0 || active >= len(hint.Elements) {
		return -1, ""
	}
	element := hint.Elements[active]
	_, end := queryElementRange(hint, active)
	if element.Kind != common.QueryElementArgument || state.Selection.Focus != end {
		return -1, ""
	}
	// A sole command needs no disambiguating keystroke. Ordinary empty arguments
	// and command lists still show guidance until the user starts typing.
	if element.Value == "" && (!hint.CommandSuggestions || len(element.Suggestions) != 1) {
		return -1, ""
	}
	value := []rune(element.Value)
	suffix := ""
	for _, suggestion := range element.Suggestions {
		if strings.EqualFold(suggestion, element.Value) {
			return -1, ""
		}
		runes := []rune(suggestion)
		if suffix == "" && len(runes) > len(value) && strings.EqualFold(string(runes[:len(value)]), element.Value) {
			suffix = string(runes[len(value):])
		}
	}
	return active, suffix
}

// rejectQueryTab signals an unavailable action without changing the editor or IME anchor.
func (a *queryController) rejectQueryTab() {
	if a.editor.State().Composition != "" {
		return
	}
	a.queryTabFeedback++
	if a.window() != nil {
		_ = a.window().Invalidate()
	}
}

// onQueryHintKey handles document operations before ordinary completion and text shortcuts.
func (a *queryController) onQueryHintKey(event woxui.KeyEvent) bool {
	s := &a.queryHintEditorState
	if event.Modifiers.HasPrimary() && (event.Key == woxui.Key("z") || event.Key == woxui.Key("y")) && len(s.undo)+len(s.redo) > 0 {
		from, to := &s.undo, &s.redo
		if event.Key == woxui.Key("y") || event.Modifiers&woxui.KeyModifierShift != 0 {
			from, to = to, from
		}
		if len(*from) == 0 {
			return true
		}
		*to = append(*to, a.captureQuerySnapshot())
		snapshot := (*from)[len(*from)-1]
		*from = (*from)[:len(*from)-1]
		a.applyQuerySnapshot(snapshot)
		return true
	}
	hint := a.query.QueryHint
	if hint == nil {
		if s.candidate != nil && event.Key == woxui.KeyTab && event.Modifiers == 0 {
			a.rememberQueryHint()
			a.installQueryHintTemplate(s.candidate)
			a.queryHintChanged()
			return true
		}
		return false
	}
	if event.Modifiers.HasPrimary() && (event.Key == woxui.Key("c") || event.Key == woxui.Key("x") || event.Key == woxui.Key("v")) {
		a.selectTouchedQueryBlocks()
	}
	if event.Key == woxui.KeyTab && (event.Modifiers == 0 || event.Modifiers == woxui.KeyModifierShift) {
		if event.Composing || a.editor.State().Composition != "" {
			return false
		}
		s.active = queryHintResolveActive(hint, s.active, a.editor.State().Selection)
		if event.Modifiers == 0 {
			focused := a.host() != nil && a.host().HasFocus(launcherview.LauncherQueryInputKey)
			if index, suffix := queryHintSuggestion(hint, s.active, a.editor.State(), focused); suffix != "" {
				a.rememberQueryHint()
				next := hint.Clone()
				next.Elements[index].Value += suffix
				if hint.CommandSuggestions {
					// Accept the command and its context separator in one undo step,
					// allowing the ordinary resolver to install the command's parameters.
					if !strings.HasSuffix(next.Elements[index].Value, " ") {
						next.Elements[index].Value += " "
					}
					a.editor.SetText(next.PlainText(), false)
					_, end := queryElementRange(next, index)
					a.editor.SetCaret(end)
					a.query.QueryText = a.updateQueryHintText(a.editor.State().Text)
					a.queryHintChanged()
					return true
				}
				a.query.QueryHint = next
				a.query.QueryText = next.PlainText()
				a.editor.SetText(a.query.QueryText, false)
				_, end := queryElementRange(next, index)
				a.editor.SetCaret(end)
				a.queryHintChanged()
				return true
			}
			next, ok := queryHintForwardTabTarget(hint, s.active)
			if !ok || !a.focusQueryElement(next) {
				a.rejectQueryTab()
			}
			return true
		}
		a.focusQueryElement(s.active - 1)
		return true
	}
	state := a.editor.State()
	if event.Key == woxui.KeyArrowLeft || event.Key == woxui.KeyArrowRight || event.Key == woxui.KeyHome || event.Key == woxui.KeyEnd {
		s.allSelected = false
	}
	if event.Key == woxui.Key("a") && event.Modifiers.HasPrimary() {
		a.selectEntireQuery()
		if a.window() != nil {
			_ = a.window().Invalidate()
		}
		return true
	}
	if s.allSelected && (event.Key == woxui.KeyBackspace || event.Key == woxui.KeyDelete) {
		a.replaceWholeQueryHint("")
		return true
	}
	// Blocks retain atomic deletion; arguments use the ordinary editor's word and
	// character deletion, including selections crossing the command prefix.
	if event.Key == woxui.KeyBackspace || event.Key == woxui.KeyDelete {
		for i, element := range hint.Elements {
			if element.Kind != common.QueryElementBlock {
				continue
			}
			start, end := queryElementRange(hint, i)
			touches := state.Selection.Start() < end && state.Selection.End() > start
			if state.Selection.Collapsed() {
				touches = event.Key == woxui.KeyBackspace && state.Selection.Focus > start && state.Selection.Focus <= end ||
					event.Key == woxui.KeyDelete && state.Selection.Focus >= start && state.Selection.Focus < end
			}
			if touches && state.Selection.Start() >= start && state.Selection.End() <= end {
				a.rememberQueryHint()
				next := hint.Clone()
				next.Elements = append(next.Elements[:i], next.Elements[i+1:]...)
				a.query.QueryHint = next
				a.query.QueryText = next.PlainText()
				a.editor.SetText(a.query.QueryText, false)
				a.editor.SetCaret(start)
				s.active = max(0, min(i, len(next.Elements)-1))
				if len(next.Elements) == 0 {
					a.query.QueryHint = nil
				}
				a.queryHintChanged()
				return true
			}
		}
		a.selectTouchedQueryBlocks()
	}
	return false
}

// replaceWholeQueryHint intentionally leaves pasted text unparsed.
func (a *queryController) replaceWholeQueryHint(text string) {
	a.rememberQueryHint()
	a.query.QueryHint = nil
	a.queryHintEditorState.allSelected = false
	a.queryHintEditorState.candidate = nil
	a.queryHintEditorState.suppressed = text
	a.query.QueryText = text
	a.editor.SetText(text, false)
	a.applyQueryTextChangeLocked(text)
	a.queryHintChanged()
}

func queryPrimaryModifier() woxui.KeyModifiers {
	if woxui.KeyModifierMeta.HasPrimary() {
		return woxui.KeyModifierMeta
	}
	return woxui.KeyModifierControl
}

// selectEntireQuery selects the same continuous document used for painting and native editing.
func (a *queryController) selectEntireQuery() {
	a.queryHintEditorState.allSelected = a.query.QueryHint != nil
	a.editor.SelectAll()
}

// queryElementRange derives rune offsets from the public hint; offsets never
// become part of the plugin protocol or include placeholder text.
func queryElementRange(hint *common.QueryHint, index int) (start, end int) {
	for i, element := range hint.Elements {
		end = start + len([]rune(element.Content()))
		if i == index {
			return start, end
		}
		start = end
	}
	return start, start
}

// selectTouchedQueryBlocks expands edits touching atomic content without affecting
// freely editable argument ranges. The same rule applies to keyboard, IME and clipboard.
func (a *queryController) selectTouchedQueryBlocks() {
	if a == nil {
		return
	}
	hint := a.query.QueryHint
	if hint == nil {
		return
	}
	state := a.editor.State()
	start, end := state.Selection.Start(), state.Selection.End()
	for i, element := range hint.Elements {
		if element.Kind != common.QueryElementBlock {
			continue
		}
		left, right := queryElementRange(hint, i)
		if start < right && end > left {
			start, end = min(start, left), max(end, right)
		}
	}
	if start != state.Selection.Start() || end != state.Selection.End() {
		a.editor.SetSelection(start, end)
	}
}
