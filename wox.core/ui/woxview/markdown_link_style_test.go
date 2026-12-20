package woxview

import (
	"encoding/json"
	"testing"

	component "wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/util/markdowndoc"
)

func TestMarkdownNodeLinkStylesValidation(t *testing.T) {
	// Valid declarative linkStyles with $token, adaptive {light, dark}, Size token, and interactive: false.
	valid := `{
		"version": 1,
		"root": {
			"type": "markdown",
			"props": {
				"content": "See [A](wiki:a) and [B](mark:b) and [H](https://example.com).",
				"customLinkSchemes": ["wiki", "mark"],
				"linkStyles": [
					{ "scheme": "wiki", "style": { "color": "$accent", "underline": false } },
					{ "scheme": "mark", "interactive": false, "style": { "backgroundColor": { "light": "#facc1555", "dark": "#eab30840" }, "borderColor": "$border", "borderWidth": 1, "borderRadius": "$radiusSm", "fontWeight": "semibold", "fontFamily": "monospace", "italic": true, "underline": false } },
					{ "scheme": "https", "style": { "color": "$link" } }
				],
				"onLinkPress": { "$handler": "open" }
			}
		}
	}`
	if _, err := Parse([]byte(valid)); err != nil {
		t.Fatalf("expected valid markdown linkStyles tree, got error: %v", err)
	}

	// Non-interactive custom scheme still works when onLinkPress is omitted.
	noHandler := `{
		"version": 1,
		"root": {
			"type": "markdown",
			"props": {
				"content": "Highlight [B](mark:b)",
				"customLinkSchemes": ["mark"],
				"linkStyles": [
					{ "scheme": "mark", "interactive": false, "style": { "backgroundColor": "#facc1555", "underline": false } }
				]
			}
		}
	}`
	if _, err := Parse([]byte(noHandler)); err != nil {
		t.Fatalf("expected non-interactive linkStyles without onLinkPress to succeed: %v", err)
	}

	invalidCases := []struct {
		name string
		tree string
	}{
		{
			name: "undeclared scheme even when non-interactive",
			tree: `{"version":1,"root":{"type":"markdown","props":{"content":"x","linkStyles":[{"scheme":"wiki","interactive":false}]}}}`,
		},
		{
			name: "duplicate linkStyles scheme case-insensitive",
			tree: `{"version":1,"root":{"type":"markdown","props":{"content":"x","customLinkSchemes":["wiki"],"linkStyles":[{"scheme":"wiki"},{"scheme":"WIKI"}]}}}`,
		},
		{
			name: "dangerous scheme rejected",
			tree: `{"version":1,"root":{"type":"markdown","props":{"content":"x","customLinkSchemes":["javascript"],"linkStyles":[{"scheme":"javascript"}]}}}`,
		},
		{
			name: "invalid color token",
			tree: `{"version":1,"root":{"type":"markdown","props":{"content":"x","customLinkSchemes":["wiki"],"linkStyles":[{"scheme":"wiki","style":{"color":"$nonexistent"}}]}}}`,
		},
		{
			name: "invalid borderRadius",
			tree: `{"version":1,"root":{"type":"markdown","props":{"content":"x","customLinkSchemes":["wiki"],"linkStyles":[{"scheme":"wiki","style":{"borderRadius":-2}}]}}}`,
		},
		{
			name: "editor undeclared scheme in linkStyles",
			tree: `{"version":1,"root":{"type":"markdown-editor","props":{"value":"x","linkStyles":[{"scheme":"issue"}]}}}`,
		},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Parse([]byte(tc.tree)); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestMarkdownEditorLinkStylesInteractionAndRoundTrip(t *testing.T) {
	raw := `{
		"version": 1,
		"root": {
			"type": "markdown-editor",
			"key": "doc",
			"props": {
				"value": "[A](wiki:a) [H](mark:h)",
				"customLinkSchemes": ["wiki", "mark"],
				"linkStyles": [
					{ "scheme": "wiki", "style": { "color": "$accent", "underline": false } },
					{ "scheme": "mark", "interactive": false, "style": { "backgroundColor": "#facc1555", "underline": false } }
				],
				"onLinkPress": { "$handler": "link" }
			}
		}
	}`
	tree, err := Parse([]byte(raw))
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	v := NewView()
	v.SetTree(tree)
	var pressed []string
	host := widget.NewHost(func(ui.FrameInfo) widget.Widget {
		return v.Build(BuildProps{
			Width: 400, Height: 240,
			Theme: component.ControlTheme{
				Text:   ui.Color{R: 20, G: 20, B: 20, A: 255},
				Accent: ui.Color{R: 15, G: 118, B: 110, A: 255},
			},
			OnNodeEvent: func(e Event) {
				if e.Handler == "link" {
					var args []string
					if json.Unmarshal(e.Args, &args) == nil && len(args) > 0 {
						pressed = append(pressed, args[0])
					}
				}
			},
		})
	})
	defer host.Dispose()
	host.AttachServices(fakeServices{})
	renderLayout(host, 400, 240, 1)

	editor := v.editors["woxview/k:doc/markdown-editor"]
	if editor == nil {
		t.Fatal("editor state missing")
	}
	// Offset 0 is "A" (wiki:a, interactive); offset 2 is "H" (mark:h, non-interactive).
	if got := editor.EditorCursorAt(0); got != ui.PointerCursorHand {
		t.Fatalf("wiki cursor = %v, want hand", got)
	}
	if got := editor.EditorCursorAt(2); got != ui.PointerCursorText {
		t.Fatalf("mark cursor = %v, want text", got)
	}
	if !editor.tap(0) {
		t.Fatal("expected wiki link tap to be handled")
	}
	if editor.tap(2) {
		t.Fatal("expected non-interactive mark tap to be ignored")
	}
	if len(pressed) != 1 || pressed[0] != "wiki:a" {
		t.Fatalf("pressed links = %v, want [wiki:a]", pressed)
	}

	// Source-mode round-trip preserves both links intact.
	editor.ToggleMarkdownView()
	src := editor.Editor.Text()
	if src != "[A](wiki:a) [H](mark:h)" {
		t.Fatalf("source markdown = %q", src)
	}
	editor.ToggleMarkdownView()
	if editor.Editor.Text() != "A H" {
		t.Fatalf("restored preview text = %q, want %q", editor.Editor.Text(), "A H")
	}
	if got := editor.EditorCursorAt(0); got != ui.PointerCursorHand {
		t.Fatalf("wiki cursor after round-trip = %v, want hand", got)
	}
	if got := editor.EditorCursorAt(2); got != ui.PointerCursorText {
		t.Fatalf("mark cursor after round-trip = %v, want text", got)
	}

	// Find matches text inside styled links.
	editor.openInput(true)
	editor.findEditor.SetText("A", false)
	query, target := editor.currentFind()
	if query != "A" || target == nil || target.Offset != 0 {
		t.Fatalf("find inside styled link = query:%q target:%+v", query, target)
	}

	// Copy returns display text; serialized Markdown preserves both link targets.
	editor.Editor.SetSelection(0, 3)
	if got := editor.Editor.SelectedText(); got != "A H" {
		t.Fatalf("selected display text = %q, want %q", got, "A H")
	}
	if got := markdowndoc.ToMarkdown(editor.Document); got != "[A](wiki:a) [H](mark:h)" {
		t.Fatalf("serialized markdown = %q", got)
	}
}

func TestMarkdownNodeLinkStylesClickAndNonInteractive(t *testing.T) {
	raw := `{
		"version": 1,
		"root": {
			"type": "markdown",
			"key": "docs",
			"props": {
				"content": "[Open](wiki:a) [Static](mark:h)",
				"customLinkSchemes": ["wiki", "mark"],
				"linkStyles": [
					{ "scheme": "wiki", "style": { "color": "$accent", "underline": false } },
					{ "scheme": "mark", "interactive": false, "style": { "backgroundColor": "#facc1555", "underline": false } }
				],
				"onLinkPress": { "$handler": "open" }
			}
		}
	}`
	tree, err := Parse([]byte(raw))
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	v := NewView()
	v.SetTree(tree)
	var pressed []string
	host := widget.NewHost(func(ui.FrameInfo) widget.Widget {
		return v.Build(BuildProps{
			Width: 320, Height: 120,
			Theme: component.ControlTheme{
				Text:   ui.Color{R: 20, G: 20, B: 20, A: 255},
				Accent: ui.Color{R: 15, G: 118, B: 110, A: 255},
			},
			OnNodeEvent: func(e Event) {
				if e.Handler == "open" {
					var args []string
					if json.Unmarshal(e.Args, &args) == nil && len(args) > 0 {
						pressed = append(pressed, args[0])
					}
				}
			},
		})
	})
	defer host.Dispose()
	host.AttachServices(fakeServices{})
	renderLayout(host, 320, 120, 1)

	// Only the interactive wiki link should have an accessibility link node.
	var linkIDs []string
	for _, node := range host.Snapshot().Tree.Nodes {
		if node.Role == ui.AccessibilityRoleLink {
			linkIDs = append(linkIDs, node.AutomationID)
		}
	}
	if len(linkIDs) != 1 || linkIDs[0] != "woxview/k:docs/markdown-link-1" {
		t.Fatalf("link accessibility nodes = %v, want single wiki link", linkIDs)
	}
	tap(host, automationBounds(t, host, linkIDs[0]))
	if len(pressed) != 1 || pressed[0] != "wiki:a" {
		t.Fatalf("pressed links = %v, want [wiki:a]", pressed)
	}
}
