package woxview

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"

	"github.com/stretchr/testify/require"
)

func TestDetectActiveTrigger(t *testing.T) {
	triggers := []MarkdownEditorTrigger{
		{ID: "wikilink", Prefix: "[["},
		{ID: "tag", Prefix: "#"},
	}

	got := detectActiveTrigger("See [[架构", 0, len([]rune("See [[架构")), triggers)
	require.True(t, got.active)
	require.Equal(t, "wikilink", got.triggerID)
	require.Equal(t, "架构", got.query)
	require.Equal(t, 4, got.startRune)

	closed := detectActiveTrigger("See [[架构]] ", 0, len([]rune("See [[架构]] ")), triggers)
	require.False(t, closed.active)

	newline := detectActiveTrigger("See [[\n架构", 0, len([]rune("See [[\n架构")), triggers)
	require.False(t, newline.active)
}

func TestMarkdownEditorTriggerCompletionRichAndSourceModes(t *testing.T) {
	buildTree := func(source bool, completions []MarkdownEditorCompletion) *Tree {
		raw, err := json.Marshal(map[string]any{
			"version": 1,
			"root": map[string]any{
				"type": "markdown-editor",
				"key":  "doc",
				"props": map[string]any{
					"value":              "Hello ",
					"sourceMode":         source,
					"triggers":           []MarkdownEditorTrigger{{ID: "wikilink", Prefix: "[["}},
					"completions":        completions,
					"onChange":           map[string]string{"$handler": "save"},
					"onTriggerChange":    map[string]string{"$handler": "trigger"},
					"onCompletionSelect": map[string]string{"$handler": "selected"},
				},
			},
		})
		require.NoError(t, err)
		tree, err := Parse(raw)
		require.NoError(t, err)
		return tree
	}

	newHost := func(v *View, events *[]Event) *widget.Host {
		host := widget.NewHost(func(info ui.FrameInfo) widget.Widget {
			return v.Build(BuildProps{
				Width:       info.Size.Width,
				Height:      info.Size.Height,
				OnNodeEvent: func(e Event) { *events = append(*events, e) },
			})
		})
		host.AttachServices(fakeServices{})
		return host
	}

	t.Run("RichModeLinkInsertionAndUndo", func(t *testing.T) {
		var events []Event
		v := NewView()
		v.SetTree(buildTree(false, nil))
		host := newHost(v, &events)
		defer host.Dispose()
		renderLayout(host, 520, 320, 1)

		editor := v.editors["woxview/k:doc/markdown-editor"]
		require.NotNil(t, editor)
		editor.Editor.SetText("Hello [[阿尔法", false)
		editor.Editor.SetSelection(len([]rune("Hello [[阿尔法")), len([]rune("Hello [[阿尔法")))
		editor.OnSegmentChanged(0, "Hello [[阿尔法")

		var triggerPayload MarkdownEditorTriggerEvent
		foundTrigger := false
		for _, ev := range events {
			if ev.Handler == "trigger" {
				var args []MarkdownEditorTriggerEvent
				require.NoError(t, json.Unmarshal(ev.Args, &args))
				triggerPayload = args[0]
				foundTrigger = true
			}
		}
		require.True(t, foundTrigger)
		require.True(t, triggerPayload.Active)
		require.Equal(t, "wikilink", triggerPayload.TriggerID)
		require.Equal(t, "阿尔法", triggerPayload.Query)

		// Push completions back without changing revision; selection & trigger remain live.
		v.SetTree(buildTree(false, []MarkdownEditorCompletion{
			{
				ID:       "p1",
				Label:    "阿尔法设计",
				Subtitle: "Projects",
				InsertLink: &MarkdownEditorCompletionLink{
					Text: "阿尔法设计",
					URL:  "notebook-wiki:Projects/%E9%98%BF%E5%B0%94%E6%B3%95%E8%AE%BE%E8%AE%A1",
				},
			},
			{
				ID:    "p2",
				Label: "Beta",
			},
		}))
		renderLayout(host, 520, 320, 1)
		require.True(t, editor.completionVisible())

		// Down + Up + Enter commits first candidate.
		require.True(t, editor.key(ui.KeyEvent{Down: true, Key: ui.KeyArrowDown}))
		require.Equal(t, 1, editor.completionIndex)
		require.True(t, editor.key(ui.KeyEvent{Down: true, Key: ui.KeyArrowUp}))
		require.Equal(t, 0, editor.completionIndex)
		require.True(t, editor.key(ui.KeyEvent{Down: true, Key: ui.KeyEnter}))

		md := editor.markdown()
		require.Contains(t, md, "[阿尔法设计](notebook-wiki:Projects/%E9%98%BF%E5%B0%94%E6%B3%95%E8%AE%BE%E8%AE%A1)")
		require.False(t, editor.completionVisible())

		// Undo restores the document prior to completion insertion.
		require.True(t, editor.UndoDocument())
		require.NotContains(t, editor.markdown(), "notebook-wiki:")
	})

	t.Run("SourceModeInsertTextAndDedupClosingBrackets", func(t *testing.T) {
		var events []Event
		v := NewView()
		v.SetTree(buildTree(true, []MarkdownEditorCompletion{
			{
				ID:         "p1",
				Label:      "Daily Note",
				InsertText: "[[Daily Note]]",
			},
		}))
		host := newHost(v, &events)
		defer host.Dispose()
		renderLayout(host, 520, 320, 1)

		editor := v.editors["woxview/k:doc/markdown-editor"]
		require.NotNil(t, editor)
		editor.Editor.SetText("See [[Dai]] end", false)
		editor.Editor.SetSelection(len([]rune("See [[Dai")), len([]rune("See [[Dai")))
		editor.OnMarkdownChanged("See [[Dai]] end")
		editor.syncTrigger()
		require.True(t, editor.completionVisible())

		// Tab commits and deduplicates trailing "]]".
		require.True(t, editor.key(ui.KeyEvent{Down: true, Key: ui.KeyTab}))
		require.Equal(t, "See [[Daily Note]] end", editor.Editor.Text())
	})

	t.Run("EscapeDismissesUntilReentered", func(t *testing.T) {
		var events []Event
		v := NewView()
		v.SetTree(buildTree(true, []MarkdownEditorCompletion{
			{ID: "p1", Label: "Note A", InsertText: "[[Note A]]"},
		}))
		host := newHost(v, &events)
		defer host.Dispose()
		renderLayout(host, 520, 320, 1)

		editor := v.editors["woxview/k:doc/markdown-editor"]
		editor.Editor.SetText("[[No", false)
		editor.Editor.SetSelection(4, 4)
		editor.syncTrigger()
		require.True(t, editor.completionVisible())

		require.True(t, editor.key(ui.KeyEvent{Down: true, Key: ui.KeyEscape}))
		require.False(t, editor.completionVisible())
		// Subsequent typing on the same dismissed trigger stays dismissed.
		editor.Editor.SetText("[[Not", false)
		editor.Editor.SetSelection(5, 5)
		editor.syncTrigger()
		require.False(t, editor.completionVisible())
	})

	t.Run("SchemaRejectsInvalidTriggersAndCompletions", func(t *testing.T) {
		badTrigger := `{"version":1,"root":{"type":"markdown-editor","props":{"triggers":[{"id":"a","prefix":"[[ "}]}}}`
		_, err := Parse([]byte(badTrigger))
		require.Error(t, err)
		require.True(t, strings.Contains(err.Error(), "whitespace"))
	})
}

func TestCompletionPopoverPaletteOpaqueAndContrast(t *testing.T) {
	t.Run("TranslucentDarkGlassTheme", func(t *testing.T) {
		theme := component.ControlTheme{
			Dark:                true,
			Surface:             ui.Color{R: 20, G: 22, B: 26, A: 110},
			Accent:              ui.Color{R: 255, G: 255, B: 255, A: 255},
			Text:                ui.Color{R: 245, G: 245, B: 245, A: 255},
			SelectionBackground: ui.Color{R: 255, G: 255, B: 255, A: 28},
		}
		p := completionPopoverPalette(theme)
		require.Equal(t, uint8(255), p.cardBg.A)
		require.Equal(t, uint8(255), p.border.A)
		require.Equal(t, uint8(255), p.selectedBg.A)
		require.Equal(t, uint8(255), p.hoverBg.A)
		require.Equal(t, uint8(255), p.textPrimary.A)
		require.Equal(t, uint8(255), p.selectedText.A)
		require.Less(t, colorLuminance(p.selectedBg), 0.40)
		require.GreaterOrEqual(t, colorContrast(p.selectedText, p.selectedBg), 4.5)
	})

	t.Run("LightTheme", func(t *testing.T) {
		theme := component.ControlTheme{
			Dark:    false,
			Surface: ui.Color{R: 250, G: 250, B: 252, A: 180},
			Text:    ui.Color{R: 20, G: 22, B: 28, A: 255},
		}
		p := completionPopoverPalette(theme)
		require.Equal(t, uint8(255), p.cardBg.A)
		require.Equal(t, uint8(255), p.selectedBg.A)
		require.GreaterOrEqual(t, colorContrast(p.selectedText, p.selectedBg), 4.5)
	})

	t.Run("PopoverWidgetIsOpaqueNonFloatingWithShadowAndRenders", func(t *testing.T) {
		completions := make([]MarkdownEditorCompletion, 0, 10)
		for i := 0; i < 10; i++ {
			label := fmt.Sprintf("Note %d", i)
			sub := "Folder"
			if i == 0 {
				label = "FCP"
				sub = "摄影"
			} else if i == 1 {
				label = "这是一个非常非常长的笔记标题用于测试单行截断和对齐效果"
				sub = "这是一个很长的子目录路径/Archive/2026"
			}
			completions = append(completions, MarkdownEditorCompletion{
				ID:       fmt.Sprintf("id-%d", i),
				Label:    label,
				Subtitle: sub,
			})
		}

		raw, err := json.Marshal(map[string]any{
			"version": 1,
			"root": map[string]any{
				"type": "markdown-editor",
				"key":  "doc",
				"props": map[string]any{
					"value":       "[[",
					"sourceMode":  true,
					"triggers":    []MarkdownEditorTrigger{{ID: "wikilink", Prefix: "[["}},
					"completions": completions,
				},
			},
		})
		require.NoError(t, err)
		tree, err := Parse(raw)
		require.NoError(t, err)

		v := NewView()
		v.SetTree(tree)
		theme := component.ControlTheme{
			Dark:                true,
			Surface:             ui.Color{R: 20, G: 22, B: 26, A: 110},
			Accent:              ui.Color{R: 255, G: 255, B: 255, A: 255},
			Text:                ui.Color{R: 245, G: 245, B: 245, A: 255},
			SelectionBackground: ui.Color{R: 255, G: 255, B: 255, A: 28},
		}
		host := widget.NewHost(func(info ui.FrameInfo) widget.Widget {
			return v.Build(BuildProps{
				Width:  info.Size.Width,
				Height: info.Size.Height,
				Theme:  theme,
			})
		})
		host.AttachServices(fakeServices{})
		defer host.Dispose()

		renderLayout(host, 520, 320, 1)
		editor := v.editors["woxview/k:doc/markdown-editor"]
		require.NotNil(t, editor)
		editor.Editor.SetText("[[", false)
		editor.Editor.SetSelection(2, 2)
		editor.syncTrigger()
		require.True(t, editor.completionVisible())

		child, ok := editor.completionPopover(520, 300)
		require.True(t, ok)
		shadow, ok := child.Child.(widget.BoxShadow)
		require.True(t, ok)
		card, ok := shadow.Child.(widget.Container)
		require.True(t, ok)
		require.False(t, card.Floating)
		require.Equal(t, uint8(255), card.Color.A)

		renderLayout(host, 520, 320, 1)
	})
}

func TestMarkdownEditorCustomPluginLinks(t *testing.T) {
	customURL := "notebook-wiki:%E8%91%B1%E7%83%A7%E5%A4%A7%E6%8E%92"
	require.Equal(t, "", component.MarkdownCustomLink(customURL))
	require.Equal(t, customURL, component.MarkdownCustomLink(customURL, "notebook-wiki"))
	require.Equal(t, "", component.MarkdownCustomLink("other-scheme:abc", "notebook-wiki"))
	require.Equal(t, "", component.MarkdownOpenableLink(customURL))

	for _, bad := range []string{
		"javascript:alert(1)",
		"vbscript:msgbox(1)",
		"data:text/html,hi",
		"file:///etc/passwd",
		"not-a-url",
		"http://",
	} {
		require.Equal(t, "", component.MarkdownCustomLink(bad, "notebook-wiki"), "expected %q to be rejected", bad)
	}

	for _, badSchemes := range [][]string{
		{"javascript"},
		{"file"},
		{"http"},
		{"Bad_Scheme"},
		{"notebook-wiki", "notebook-wiki"},
	} {
		raw, err := json.Marshal(map[string]any{
			"version": 1,
			"root": map[string]any{
				"type": "markdown-editor",
				"props": map[string]any{
					"customLinkSchemes": badSchemes,
				},
			},
		})
		require.NoError(t, err)
		_, err = Parse(raw)
		require.Error(t, err, "expected customLinkSchemes %v to be rejected", badSchemes)
	}

	buildEditor := func(value string, schemes []string, withLinkHandler bool) (*View, *widget.Host, *[]Event, *[]string) {
		props := map[string]any{
			"value": value,
		}
		if len(schemes) > 0 {
			props["customLinkSchemes"] = schemes
		}
		if withLinkHandler {
			props["onLinkPress"] = map[string]string{"$handler": "link"}
		}
		raw, err := json.Marshal(map[string]any{
			"version": 1,
			"root": map[string]any{
				"type":  "markdown-editor",
				"key":   "doc",
				"props": props,
			},
		})
		require.NoError(t, err)
		tree, err := Parse(raw)
		require.NoError(t, err)

		var events []Event
		var opened []string
		v := NewView()
		v.SetTree(tree)
		host := widget.NewHost(func(info ui.FrameInfo) widget.Widget {
			return v.Build(BuildProps{
				Width:       info.Size.Width,
				Height:      info.Size.Height,
				OnNodeEvent: func(e Event) { events = append(events, e) },
				OnOpenLink:  func(u string) { opened = append(opened, u) },
			})
		})
		host.AttachServices(fakeServices{})
		renderLayout(host, 520, 320, 1)
		return v, host, &events, &opened
	}

	t.Run("AllowlistedSchemeWithOnLinkPress", func(t *testing.T) {
		v, host, events, opened := buildEditor("[葱烧大排](notebook-wiki:%E8%91%B1%E7%83%A7%E5%A4%A7%E6%8E%92)", []string{"notebook-wiki"}, true)
		defer host.Dispose()

		editor := v.editors["woxview/k:doc/markdown-editor"]
		require.NotNil(t, editor)

		foundStyledRun := false
		for _, run := range editor.RichRuns {
			if run.Underline && run.Color == component.DocumentListMarkerColor {
				foundStyledRun = true
				break
			}
		}
		require.True(t, foundStyledRun, "expected custom plugin link run to be underlined and colored blue")

		offset := editor.BlockRanges[0].TextStart + 1
		require.Equal(t, ui.PointerCursorHand, editor.EditorCursorAt(offset))
		require.True(t, editor.tap(offset))
		require.Empty(t, *opened)

		var clickedURL string
		for _, ev := range *events {
			if ev.Handler == "link" {
				var args []string
				require.NoError(t, json.Unmarshal(ev.Args, &args))
				if len(args) > 0 {
					clickedURL = args[0]
				}
			}
		}
		require.Equal(t, customURL, clickedURL)
	})

	t.Run("UndeclaredSchemeIsIgnoredEvenWithOnLinkPress", func(t *testing.T) {
		v, host, events, opened := buildEditor("[可疑链接](other-scheme:foo)", []string{"notebook-wiki"}, true)
		defer host.Dispose()

		editor := v.editors["woxview/k:doc/markdown-editor"]
		require.NotNil(t, editor)

		for _, run := range editor.RichRuns {
			require.False(t, run.Underline && run.Color == component.DocumentListMarkerColor, "undeclared scheme should not be styled as clickable link")
		}

		offset := editor.BlockRanges[0].TextStart + 1
		require.Equal(t, ui.PointerCursorText, editor.EditorCursorAt(offset))
		require.False(t, editor.tap(offset))
		require.Empty(t, *events)
		require.Empty(t, *opened)
	})

	t.Run("WithoutOnLinkPress", func(t *testing.T) {
		v, host, _, opened := buildEditor("[葱烧大排](notebook-wiki:%E8%91%B1%E7%83%A7%E5%A4%A7%E6%8E%92)", []string{"notebook-wiki"}, false)
		defer host.Dispose()

		editor := v.editors["woxview/k:doc/markdown-editor"]
		require.NotNil(t, editor)

		offset := editor.BlockRanges[0].TextStart + 1
		require.Equal(t, ui.PointerCursorText, editor.EditorCursorAt(offset))
		require.False(t, editor.tap(offset))
		require.Empty(t, *opened)
	})
}
