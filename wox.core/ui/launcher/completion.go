package launcher

import (
	"context"
	"strings"
	"unicode/utf8"

	"wox/util"
	"wox/util/diagnostic"
)

type queryCompletionHint struct {
	InputPrefix            string `json:"InputPrefix"`
	CompletionText         string `json:"CompletionText"`
	Suffix                 string `json:"Suffix"`
	Source                 string `json:"Source"`
	Score                  int    `json:"Score"`
	DeletionReuseMinLength int    `json:"DeletionReuseMinLength"`
}

func (a *queryController) completionHintValidLocked(hint *queryCompletionHint) bool {
	if hint == nil || !a.completionEnabled() || a.query.QueryType != "input" || hint.InputPrefix != a.editor.State().Text || hint.Suffix == "" {
		return false
	}
	state := a.editor.State()
	return state.Composition == "" && state.Selection.Collapsed() && state.Selection.Focus == len([]rune(state.Text)) && strings.HasPrefix(hint.CompletionText, state.Text)
}

// updateCompletionHintLocked returns whether the painted hint changed. An edit
// may already have drawn a reused suffix, but acceptance needs fresh metadata.
func (a *queryController) updateCompletionHintLocked(hint *queryCompletionHint) bool {
	if !a.completionHintValidLocked(hint) {
		hint = nil
	}
	previous := a.completionHint
	a.completionHint = hint
	if previous == nil || hint == nil {
		return previous != hint
	}
	return previous.InputPrefix != hint.InputPrefix || previous.Suffix != hint.Suffix
}

// reuseCompletionHintLocked avoids blank frames while the next candidate is computed.
func (a *queryController) reuseCompletionHintLocked(text string) {
	if a.completionHint == nil {
		return
	}
	hint := a.completionHint
	appending := len(text) > len(hint.InputPrefix) && strings.HasPrefix(text, hint.InputPrefix)
	// Only backend-approved histories can survive deletion; plugin command prefixes
	// may become ambiguous and must wait for a fresh candidate.
	deleting := len(text) < len(hint.InputPrefix) && strings.HasPrefix(hint.InputPrefix, text) && hint.DeletionReuseMinLength > 0 && utf8.RuneCountInString(strings.TrimSpace(text)) >= hint.DeletionReuseMinLength
	if (!appending && !deleting) || !strings.HasPrefix(hint.CompletionText, text) {
		a.completionHint = nil
		return
	}
	suffix := strings.TrimPrefix(a.completionHint.CompletionText, text)
	if suffix == "" {
		a.completionHint = nil
		return
	}
	a.completionHint.InputPrefix = text
	a.completionHint.Suffix = suffix
}

func (a *queryController) acceptQueryCompletionHint() bool {
	if !a.completionHintValidLocked(a.completionHint) {
		return false
	}
	hint := *a.completionHint
	a.rememberQueryHint()
	a.editor.SetText(hint.CompletionText, false)
	a.applyQueryTextChangeLocked(hint.CompletionText)
	a.completionHint = nil
	a.reconcileSelectedPreview()
	if err := a.services.AcceptQueryCompletionHint(context.Background(), a.sessionID, hint.InputPrefix, hint.CompletionText, hint.Source); err != nil {
		util.GetLogger().Warn(context.Background(), "record accepted query completion hint failed: "+diagnostic.ErrorKind(err))
	}
	if err := a.sendCurrentQuery(); err != nil {
		util.GetLogger().Warn(context.Background(), "send accepted query completion failed: "+diagnostic.ErrorKind(err))
	}
	_ = a.window().InvalidateInteractive()
	return true
}

// autoCompleteQueryFromSelectedResult mirrors Flutter's Shift+Tab title completion.
func (a *queryController) autoCompleteQueryFromSelectedResult() {
	if a.resultList.selected < 0 || a.resultList.selected >= len(a.resultList.results) || a.resultList.results[a.resultList.selected].IsGroup {
		return
	}
	title := a.resultList.results[a.resultList.selected].Title
	if title == "" {
		return
	}
	a.rememberQueryHint()
	a.editor.SetText(title, false)
	a.applyQueryTextChangeLocked(title)
	a.reconcileSelectedPreview()
	_ = a.window().InvalidateInteractive()
	if err := a.sendCurrentQuery(); err != nil {
		util.GetLogger().Warn(context.Background(), "send selected result completion failed: "+diagnostic.ErrorKind(err))
	}
}
