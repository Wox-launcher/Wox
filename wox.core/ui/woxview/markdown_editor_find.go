package woxview

import (
	"strings"

	"wox/common/icons"
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// findMatches follows the visible document order without touching the editing selection.
func (c *markdownEditorState) findMatches() []component.MarkdownFindTarget {
	if !c.findOpen || c.findEditor == nil || c.findEditor.Text() == "" {
		return nil
	}
	var matches []component.MarkdownFindTarget
	add := func(text string, block, row, column int) {
		for _, match := range component.FindTextMatches(text, c.findEditor.Text()) {
			matches = append(matches, component.MarkdownFindTarget{Block: block, Row: row, Column: column, Offset: match.Start()})
		}
	}
	if c.MarkdownView {
		add(c.Editor.Text(), -1, -1, -1)
		return matches
	}
	for _, segment := range component.MarkdownDocumentSegments(c.Document) {
		if segment.Table {
			table := c.Document.Blocks[segment.Start].Table
			if table != nil {
				for row, cells := range table.Rows {
					for col, cell := range cells {
						add(cell.Text, segment.Start, row, col)
					}
				}
			}
		} else if segment.Custom {
			if custom := c.Document.Blocks[segment.Start].Custom; custom != nil && custom.FallbackText != "" {
				add(custom.FallbackText, segment.Start, -1, -1)
			}
		} else if !segment.Structural() {
			text, _, _ := component.ProjectMarkdownSegment(c.Document, segment, c.EditorStyle(), c.ControlTheme())
			add(text, segment.Start, -1, -1)
		}
	}
	return matches
}

// currentFind derives a valid target after edits or switching between rich and source modes.
func (c *markdownEditorState) currentFind() (string, *component.MarkdownFindTarget) {
	if !c.findOpen || c.findEditor == nil {
		return "", nil
	}
	matches := c.findMatches()
	if len(matches) == 0 {
		return c.findEditor.Text(), nil
	}
	return c.findEditor.Text(), &matches[min(c.findIndex, len(matches)-1)]
}

// openInput keeps the editor's selection available while the secondary field has focus.
func (s *markdownEditorState) openInput(find bool) {
	if !find && (s.ReadOnly || (s.FocusedTableBlock < 0 && s.Selection.Collapsed())) {
		return
	}
	s.findOpen, s.linkOpen = find, !find
	if find {
		s.findReveal = true
		s.findFocus.RequestFocus()
		s.findEditor.SelectAll()
	} else {
		s.linkEditor.SetText("https://", true)
		s.linkFocus.RequestFocus()
	}
	s.OnInvalidate()
}

func (s *markdownEditorState) closeInput() {
	s.findOpen, s.linkOpen, s.findReveal = false, false, false
	s.EditorFocus.RequestFocus()
	s.OnInvalidate()
}

func (s *markdownEditorState) inputBar(width, height float32) widget.Widget {
	t := s.config.host.Theme
	ctl, focus, label := s.findEditor, s.findFocus, "i18n:ui_markdown_editor_find"
	applyIcon, applyLabel := icons.ControlChevronDown, "i18n:ui_markdown_editor_find_next"
	if s.linkOpen {
		ctl, focus, label = s.linkEditor, s.linkFocus, "i18n:ui_markdown_editor_link"
		applyIcon, applyLabel = icons.ControlCheck, "i18n:ui_markdown_editor_apply"
	}
	commit := func(delta int) {
		if s.findOpen {
			s.findReveal = true
			if n := len(s.findMatches()); n > 0 {
				s.findIndex = (min(s.findIndex, n-1) + delta + n) % n
			}
			s.OnInvalidate()
		} else if !s.ReadOnly {
			if link := strings.TrimSpace(ctl.Text()); link != "" {
				s.RememberDocumentUndo(s.Document, false)
				if s.FocusedTableBlock >= 0 {
					s.Document = component.ToggleMarkdownTableInline(s.Document, s.FocusedTableBlock, s.FocusedTableRow, s.FocusedTableCol, "link", link)
				} else {
					s.Document = component.ToggleMarkdownInline(s.Document, s.BlockRanges, s.Selection, "link", link)
				}
				s.Reproject(false)
				s.closeInput()
			}
		}
	}
	button := func(name, icon, label string, f func()) widget.Widget {
		return component.WoxIconButton(component.IconButtonProps{ID: s.config.id + "/" + name, Label: s.config.translate(label), Icon: component.IconGlyph(icon, t.Scaled(14), t.Text), Width: t.Scaled(28), Height: height, OnTap: f})
	}
	field := component.WoxTextField(component.TextFieldProps{ID: s.config.id + "/input", Label: s.config.translate(label), Controller: ctl, Value: ctl.Text(), FocusNode: focus, Autofocus: true, Width: max(float32(1), width-t.Scaled(84)), Height: height, Theme: t, Window: s.config.host.Window, OnChanged: func(string) { s.findIndex = 0; s.findReveal = s.findOpen; s.OnInvalidate() }, OnKey: func(e ui.KeyEvent) bool {
		if !e.Down || e.Composing {
			return false
		}
		switch e.Key {
		case ui.KeyEscape:
			s.closeInput()
			return true
		case ui.KeyEnter:
			if e.Modifiers&ui.KeyModifierShift != 0 {
				commit(-1)
			} else {
				commit(1)
			}
			return true
		}
		return false
	}})
	children := []widget.Widget{field}
	if s.findOpen {
		children = append(children, button("previous", icons.ControlChevronUp, "i18n:ui_markdown_editor_find_previous", func() { commit(-1) }))
	}
	children = append(children, button("apply", applyIcon, applyLabel, func() { commit(1) }), button("close", icons.ControlClose, "i18n:ui_markdown_editor_find_close", s.closeInput))
	return widget.Flex{Axis: widget.Horizontal, Children: children}
}
