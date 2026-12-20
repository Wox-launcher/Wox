package woxview

import (
	"encoding/json"
	"testing"

	component "wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/util/markdowndoc"
)

func TestMarkdownCustomBlockValidation(t *testing.T) {
	// Missing key on markdown / markdown-editor child is rejected.
	for _, nodeType := range []string{"markdown", "markdown-editor"} {
		prop := `"content":"x"`
		if nodeType == "markdown-editor" {
			prop = `"value":"x"`
		}
		missingKey := `{"version":1,"root":{"type":"` + nodeType + `","props":{` + prop + `},"children":[{"type":"text","props":{"text":"hi"}}]}}`
		if _, err := Parse([]byte(missingKey)); err == nil {
			t.Fatalf("%s accepted child without key", nodeType)
		}
		dupKey := `{"version":1,"root":{"type":"` + nodeType + `","props":{` + prop + `},"children":[{"type":"text","key":"a","props":{"text":"1"}},{"type":"text","key":"a","props":{"text":"2"}}]}}`
		if _, err := Parse([]byte(dupKey)); err == nil {
			t.Fatalf("%s accepted duplicate child keys", nodeType)
		}
	}

	// Nesting markdown-editor inside markdown-editor is rejected.
	nestedEditor := `{"version":1,"root":{"type":"markdown-editor","key":"outer","props":{"value":"x"},"children":[{"type":"column","key":"slot","children":[{"type":"markdown-editor","key":"inner","props":{"value":"y"}}]}]}}`
	if _, err := Parse([]byte(nestedEditor)); err == nil {
		t.Fatal("accepted nested markdown-editor inside markdown-editor")
	}

	// Nesting read-only markdown inside markdown-editor custom slot is allowed.
	nestedReadOnly := `{"version":1,"root":{"type":"markdown-editor","key":"outer","props":{"value":"x"},"children":[{"type":"column","key":"slot","children":[{"type":"markdown","key":"inner","props":{"content":"**ok**"}}]}]}}`
	if _, err := Parse([]byte(nestedReadOnly)); err != nil {
		t.Fatalf("expected nested read-only markdown to be allowed: %v", err)
	}
}

func TestMarkdownNodeCustomBlockSlotAndFallback(t *testing.T) {
	raw := `{
		"version": 1,
		"root": {
			"type": "markdown",
			"key": "doc",
			"props": {
				"content": "Before\n\n` + "```wox-block:card-1\\nfallback one\\n```" + `\n\n` + "```wox-block:missing\\nfallback missing\\n```" + `"
			},
			"children": [
				{
					"type": "button",
					"key": "card-1",
					"props": { "label": "Toggle", "onPress": { "$handler": "toggle" } }
				}
			]
		}
	}`
	tree, err := Parse([]byte(raw))
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	v := NewView()
	v.SetTree(tree)
	clicked := 0
	host := widget.NewHost(func(ui.FrameInfo) widget.Widget {
		return v.Build(BuildProps{
			Width: 400, Height: 300,
			Theme: component.ControlTheme{Text: ui.Color{R: 20, G: 20, B: 20, A: 255}, Accent: ui.Color{R: 15, G: 118, B: 110, A: 255}},
			OnNodeEvent: func(e Event) {
				if e.Handler == "toggle" {
					clicked++
				}
			},
		})
	})
	defer host.Dispose()
	host.AttachServices(fakeServices{})
	renderLayout(host, 400, 300, 1)

	btnID := "woxview/k:doc/markdown/k:card-1/button"
	tap(host, automationBounds(t, host, btnID))
	if clicked != 1 {
		t.Fatalf("clicked = %d, want 1", clicked)
	}
}

func TestMarkdownEditorCustomBlockLiveUpdateFindCountAndSourceMode(t *testing.T) {
	buildTree := func(expanded bool) *Tree {
		children := []map[string]any{
			{"type": "button", "key": "toggle", "props": map[string]any{"label": "Tip", "onPress": map[string]any{"$handler": "toggle"}}},
		}
		if expanded {
			children = append(children, map[string]any{
				"type": "column", "key": "body",
				"props":    map[string]any{"style": map[string]any{"height": 80}},
				"children": []map[string]any{{"type": "markdown", "key": "md", "props": map[string]any{"content": "Body line"}}},
			})
		}
		root := map[string]any{
			"type": "markdown-editor", "key": "note",
			"props": map[string]any{
				"value":    "Intro\n\n```wox-block:callout-0\nDaily tip text\n```\n\n```wox-block:missing\nOrphan block\n```\n\nAfter",
				"revision": 1,
				"onChange": map[string]any{"$handler": "save"},
			},
			"children": []map[string]any{
				{
					"type": "column", "key": "callout-0",
					"props":    map[string]any{"style": map[string]any{"gap": 6}},
					"children": children,
				},
			},
		}
		data, err := ParseJSONMap(map[string]any{"version": 1, "root": root})
		if err != nil {
			t.Fatal(err)
		}
		return data
	}

	v := NewView()
	v.SetTree(buildTree(false))
	host := widget.NewHost(func(ui.FrameInfo) widget.Widget {
		return v.Build(BuildProps{
			Width: 460, Height: 400,
			Theme: component.ControlTheme{Text: ui.Color{R: 20, G: 20, B: 20, A: 255}, Focus: ui.Color{R: 59, G: 130, B: 246, A: 255}},
		})
	})
	defer host.Dispose()
	host.AttachServices(fakeServices{})
	renderLayout(host, 460, 400, 1)

	editor := v.editors["woxview/k:note/markdown-editor"]
	if editor == nil {
		t.Fatal("editor state missing")
	}

	// Character count includes fallbackText of custom blocks.
	if got := markdowndoc.DocumentCharacterCount(editor.Document); got <= len("IntroAfter") {
		t.Fatalf("DocumentCharacterCount = %d, expected fallbackText included", got)
	}

	// Find searches custom block fallbackText.
	editor.openInput(true)
	editor.findEditor.SetText("Daily tip", false)
	_, target := editor.currentFind()
	if target == nil || editor.Document.Blocks[target.Block].Type != markdowndoc.BlockCustom {
		t.Fatalf("find target = %+v, expected BlockCustom", target)
	}
	editor.closeInput()

	// Edit text without bumping revision, then toggle callout child expanded state.
	editor.Editor.SetText("Edited intro", false)
	editor.OnSegmentChanged(0, "Edited intro")
	anchorKey := widget.Key("woxview/k:note/markdown-editor.custom." + editor.Document.Blocks[target.Block].ID)
	collapsedH := editor.lastCustomHeights[anchorKey]

	v.SetTree(buildTree(true))
	renderLayout(host, 460, 400, 1)
	renderLayout(host, 460, 400, 1)

	if editor.Editor.Text() != "Edited intro" {
		t.Fatalf("unsaved edit lost on slot update: %q", editor.Editor.Text())
	}
	if expandedH := editor.lastCustomHeights[anchorKey]; expandedH <= collapsedH {
		t.Fatalf("expected custom block height to grow after expand: collapsed=%v expanded=%v", collapsedH, expandedH)
	}

	// Source-mode edit of fallbackText preserves BlockCustom.
	editor.ToggleMarkdownView()
	if !editor.MarkdownView {
		t.Fatal("expected source mode")
	}
	updatedSource := "Edited intro\n\n```wox-block:callout-0\nUpdated tip\n```\n\nAfter"
	editor.Editor.SetText(updatedSource, false)
	editor.ToggleMarkdownView()
	foundUpdated := false
	for _, b := range editor.Document.Blocks {
		if b.Type == markdowndoc.BlockCustom && b.Custom != nil && b.Custom.Key == "callout-0" && b.Custom.FallbackText == "Updated tip" {
			foundUpdated = true
		}
	}
	if !foundUpdated {
		t.Fatalf("source-mode fallbackText edit not preserved: %+v", editor.Document.Blocks)
	}

	// Missing slot can be focused, deleted, and restored via undo.
	missingIdx := -1
	for i, b := range editor.Document.Blocks {
		if b.Type == markdowndoc.BlockCustom && b.Custom != nil && b.Custom.Key == "missing" {
			missingIdx = i
		}
	}
	// Reload original document to test missing slot deletion.
	v.SetTree(buildTree(false))
	editor.reset()
	for i, b := range editor.Document.Blocks {
		if b.Type == markdowndoc.BlockCustom && b.Custom != nil && b.Custom.Key == "missing" {
			missingIdx = i
		}
	}
	if missingIdx < 0 {
		t.Fatal("missing custom block not found")
	}
	editor.FocusCustomBlock(missingIdx)
	editor.DeleteCustomBlock(missingIdx)
	for _, b := range editor.Document.Blocks {
		if b.Type == markdowndoc.BlockCustom && b.Custom != nil && b.Custom.Key == "missing" {
			t.Fatal("missing slot should have been deleted")
		}
	}
	if !editor.UndoDocument() || editor.Document.Blocks[missingIdx].Type != markdowndoc.BlockCustom {
		t.Fatalf("undo should restore missing slot: %+v", editor.Document.Blocks)
	}
}

func ParseJSONMap(m map[string]any) (*Tree, error) {
	data, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	return Parse(data)
}
