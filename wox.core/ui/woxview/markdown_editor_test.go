package woxview

import (
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/util/markdowndoc"

	"github.com/stretchr/testify/require"
)

// Exercise a Markdown-based README editor and a structured note through the same keyed control.
func TestMarkdownEditorRetainsEditsUntilExplicitReplacement(t *testing.T) {
	v := NewView()
	tree := func(props map[string]any) *Tree {
		props["onChange"] = map[string]string{"$handler": "save"}
		data, err := json.Marshal(map[string]any{"version": 1, "root": map[string]any{"type": "markdown-editor", "key": "draft", "props": props}})
		require.NoError(t, err)
		return mustParse(t, string(data))
	}
	v.SetTree(tree(map[string]any{"value": "# README", "sourceMode": true}))
	var events []Event
	host := widget.NewHost(func(info ui.FrameInfo) widget.Widget {
		return v.Build(BuildProps{Width: info.Size.Width, Height: info.Size.Height, OnNodeEvent: func(e Event) { events = append(events, e) }})
	})
	host.AttachServices(fakeServices{})
	defer host.Dispose()
	renderLayout(host, 520, 320, 1)
	require.Len(t, v.editors, 1)
	var editor *markdownEditorState
	for _, state := range v.editors {
		editor = state
	}
	editor.Editor.SetText("# Updated", false)
	editor.OnMarkdownChanged("# Updated")
	require.NotEmpty(t, events)
	var args []json.RawMessage
	require.NoError(t, json.Unmarshal(events[len(events)-1].Args, &args))
	require.Len(t, args, 2)
	require.JSONEq(t, `"# Updated"`, string(args[0]))
	v.SetTree(tree(map[string]any{"value": "stale", "sourceMode": true}))
	renderLayout(host, 520, 320, 1)
	require.Equal(t, "# Updated", editor.Editor.Text())
	require.Contains(t, v.EditorSnapshots()[0].Markdown, "Updated")
	doc := markdowndoc.Document{Version: 1, Blocks: []markdowndoc.Block{{ID: "legacy", Type: markdowndoc.BlockTask, Text: "Ship", Checked: true}}}
	v.SetTree(tree(map[string]any{"revision": 1, "document": doc}))
	renderLayout(host, 520, 320, 1)
	require.Equal(t, "legacy", editor.Document.Blocks[0].ID)
	require.True(t, editor.Document.Blocks[0].Checked)
	require.Empty(t, v.EditorSnapshots())
}

// Zoom is local presentation state for both rich and source editors.
func TestMarkdownEditorZoom(t *testing.T) {
	for _, source := range []bool{true, false} {
		view := NewView()
		props := map[string]any{"value": "# Release 🚀", "zoom": 1.25, "sourceMode": source, "onZoomChange": map[string]string{"$handler": "zoom"}}
		update := func() {
			raw, err := json.Marshal(map[string]any{"version": 1, "root": map[string]any{"type": "markdown-editor", "key": "readme", "props": props}})
			require.NoError(t, err)
			view.SetTree(mustParse(t, string(raw)))
		}
		update()
		var events []Event
		host := widget.NewHost(func(f ui.FrameInfo) widget.Widget {
			return view.Build(BuildProps{Width: f.Size.Width, Height: f.Size.Height, OnNodeEvent: func(e Event) { events = append(events, e) }})
		})
		host.AttachServices(fakeServices{})
		renderLayout(host, 520, 320, 1)
		for _, editor := range view.editors {
			require.Equal(t, float32(1.25), editor.Zoom)
			editor.Editor.SetSelection(1, 3)
			doc := editor.markdown()
			editor.setZoom(2.5, true)
			require.JSONEq(t, "[2]", string(events[0].Args))
			require.Equal(t, "zoom", string(events[0].Handler))
			require.Equal(t, 3, editor.Editor.State().Selection.Focus)
			require.Equal(t, doc, editor.markdown())
			props["zoom"] = .85
			update()
			renderLayout(host, 520, 320, 1)
			require.Equal(t, float32(.85), editor.Zoom)
			require.Len(t, events, 1)
		}
		host.Dispose()
	}
}

func TestMarkdownEditorDebounceAndDeterministicSnapshots(t *testing.T) {
	v := NewView()
	clock := &testChangeClock{}
	v.scheduleChange = clock.schedule
	raw, err := json.Marshal(map[string]any{
		"version": 1,
		"root": map[string]any{
			"type": "column",
			"children": []any{
				map[string]any{"type": "markdown-editor", "key": "zeta", "props": map[string]any{"value": "z0", "sourceMode": true, "changeDebounce": 250, "onChange": map[string]string{"$handler": "save"}}},
				map[string]any{"type": "markdown-editor", "key": "alpha", "props": map[string]any{"value": "a0", "sourceMode": true, "changeDebounce": 250, "onChange": map[string]string{"$handler": "save"}}},
			},
		},
	})
	require.NoError(t, err)
	v.SetTree(mustParse(t, string(raw)))
	var events []Event
	host := widget.NewHost(func(f ui.FrameInfo) widget.Widget {
		return v.Build(BuildProps{Width: f.Size.Width, Height: f.Size.Height, OnNodeEvent: func(e Event) { events = append(events, e) }})
	})
	host.AttachServices(fakeServices{})
	defer host.Dispose()
	renderLayout(host, 520, 320, 1)

	var alpha, zeta *markdownEditorState
	for _, editor := range v.editors {
		if editor.config.key == "alpha" {
			alpha = editor
		} else if editor.config.key == "zeta" {
			zeta = editor
		}
	}
	require.NotNil(t, alpha)
	require.NotNil(t, zeta)

	alpha.Editor.SetText("a1", false)
	alpha.OnMarkdownChanged("a1")
	alpha.Editor.SetText("a2", false)
	alpha.OnMarkdownChanged("a2")
	zeta.Editor.SetText("z1", false)
	zeta.OnMarkdownChanged("z1")
	require.Empty(t, events)

	snaps := v.EditorSnapshots()
	require.Len(t, snaps, 2)
	require.Equal(t, "alpha", snaps[0].Key)
	require.Equal(t, "a2", snaps[0].Markdown)
	require.Equal(t, "zeta", snaps[1].Key)
	require.Equal(t, "z1", snaps[1].Markdown)

	clock.advance(200 * time.Millisecond)
	require.Empty(t, events)
	clock.advance(50 * time.Millisecond)
	require.Len(t, events, 2)

	// Revision reset cancels pending debounced delivery.
	alpha.Editor.SetText("a3", false)
	alpha.OnMarkdownChanged("a3")
	resetRaw, err := json.Marshal(map[string]any{
		"version": 1,
		"root": map[string]any{
			"type": "column",
			"children": []any{
				map[string]any{"type": "markdown-editor", "key": "zeta", "props": map[string]any{"value": "z0", "sourceMode": true, "changeDebounce": 250, "onChange": map[string]string{"$handler": "save"}}},
				map[string]any{"type": "markdown-editor", "key": "alpha", "props": map[string]any{"value": "fresh", "revision": 1, "sourceMode": true, "changeDebounce": 250, "onChange": map[string]string{"$handler": "save"}}},
			},
		},
	})
	require.NoError(t, err)
	v.SetTree(mustParse(t, string(resetRaw)))
	renderLayout(host, 520, 320, 1)
	clock.advance(300 * time.Millisecond)
	require.Len(t, events, 2)
}

func TestMarkdownEditorReadOnlyAndOneShotReveal(t *testing.T) {
	v := NewView()
	raw, err := json.Marshal(map[string]any{
		"version": 1,
		"root": map[string]any{
			"type": "markdown-editor",
			"key":  "doc",
			"props": map[string]any{
				"value":    "Hello **world**",
				"readOnly": true,
				"zoom":     1.0,
				"onChange": map[string]string{"$handler": "save"},
			},
		},
	})
	require.NoError(t, err)
	v.SetTree(mustParse(t, string(raw)))
	var events []Event
	host := widget.NewHost(func(f ui.FrameInfo) widget.Widget {
		return v.Build(BuildProps{Width: f.Size.Width, Height: f.Size.Height, OnNodeEvent: func(e Event) { events = append(events, e) }})
	})
	host.AttachServices(fakeServices{})
	defer host.Dispose()
	renderLayout(host, 520, 320, 1)

	var editor *markdownEditorState
	for _, s := range v.editors {
		editor = s
	}
	require.NotNil(t, editor)
	require.True(t, editor.ReadOnly)

	primary := ui.KeyModifierControl
	if runtime.GOOS == "darwin" {
		primary = ui.KeyModifierMeta
	}

	// Mutating shortcuts and link bar are blocked in read-only mode.
	editor.Editor.SetSelection(0, 5)
	editor.Selection = editor.Editor.State().Selection
	require.False(t, editor.key(ui.KeyEvent{Key: "b", Modifiers: primary, Down: true}))
	require.False(t, editor.key(ui.KeyEvent{Key: "k", Modifiers: primary, Down: true}))
	require.False(t, editor.linkOpen)
	require.False(t, editor.insertFiles([]string{"/tmp/file.txt"}))
	require.Empty(t, events)

	// Find, source toggle, and select-all still work and reset one-shot reveal flags after a frame.
	require.True(t, editor.key(ui.KeyEvent{Key: "f", Modifiers: primary, Down: true}))
	require.True(t, editor.findOpen)
	require.True(t, editor.findReveal)
	renderLayout(host, 520, 320, 1)
	require.False(t, editor.findReveal)

	require.True(t, editor.key(ui.KeyEvent{Key: "e", Modifiers: primary, Down: true}))
	require.True(t, editor.MarkdownView)
	require.True(t, editor.RevealEditorCaret)
	renderLayout(host, 520, 320, 1)
	require.False(t, editor.RevealEditorCaret)
}

func TestMarkdownEditorAsyncPreviewImageCache(t *testing.T) {
	dataDir := t.TempDir()
	attachmentsDir := filepath.Join(dataDir, "attachments")
	require.NoError(t, os.MkdirAll(attachmentsDir, 0o700))

	imgPath := filepath.Join(attachmentsDir, "large.png")
	srcImg := image.NewRGBA(image.Rect(0, 0, 2400, 1200))
	for y := 0; y < 1200; y++ {
		for x := 0; x < 2400; x++ {
			srcImg.SetRGBA(x, y, color.RGBA{R: 120, G: 180, B: 220, A: 255})
		}
	}
	f, err := os.Create(imgPath)
	require.NoError(t, err)
	require.NoError(t, png.Encode(f, srcImg))
	require.NoError(t, f.Close())

	v := NewView()
	posted := make(chan func(), 8)
	v.postUI = func(fn func()) { posted <- fn }
	doc := markdowndoc.Document{
		Version: 1,
		Blocks: []markdowndoc.Block{
			{ID: "img1", Type: markdowndoc.BlockImage, Image: &markdowndoc.Image{ID: "large.png"}},
			{ID: "p1", Type: markdowndoc.BlockParagraph, Text: "tail"},
		},
	}
	raw, err := json.Marshal(map[string]any{
		"version": 1,
		"root": map[string]any{
			"type": "markdown-editor",
			"key":  "notes",
			"props": map[string]any{
				"document":            doc,
				"attachmentDirectory": "attachments",
			},
		},
	})
	require.NoError(t, err)
	v.SetTree(mustParse(t, string(raw)))
	host := widget.NewHost(func(info ui.FrameInfo) widget.Widget {
		return v.Build(BuildProps{DataFolder: dataDir, Width: info.Size.Width, Height: info.Size.Height})
	})
	host.AttachServices(fakeServices{})
	defer host.Dispose()
	renderLayout(host, 520, 320, 1)

	var editor *markdownEditorState
	for _, s := range v.editors {
		editor = s
	}
	require.NotNil(t, editor)

	imgRef := markdowndoc.Image{ID: "large.png"}
	// Initial lookup triggers async decode without blocking the UI thread.
	require.Nil(t, editor.image(imgRef))
	select {
	case fn := <-posted:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for async editor image decode")
	}

	preview := editor.image(imgRef)
	require.NotNil(t, preview)
	require.LessOrEqual(t, preview.Width, editor.editorImageMaxDim())
	require.LessOrEqual(t, preview.Height, editor.editorImageMaxDim())
	require.Less(t, preview.Width, 2400)

	// Releasing keeps the decoded preview warm in LRU within budget.
	editor.releaseImage(imgRef)
	require.Equal(t, preview, editor.image(imgRef))

	// Missing attachment failure is cached while pinned, and retried after releaseImage.
	missingRef := markdowndoc.Image{ID: "transient.png"}
	require.Nil(t, editor.image(missingRef))
	select {
	case fn := <-posted:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for missing image decode completion")
	}
	require.Nil(t, editor.image(missingRef))
	select {
	case <-posted:
		t.Fatal("failed pinned image should not retry every frame")
	default:
	}

	require.NoError(t, os.WriteFile(filepath.Join(attachmentsDir, "transient.png"), func() []byte {
		b, readErr := os.ReadFile(imgPath)
		require.NoError(t, readErr)
		return b
	}(), 0o600))
	editor.releaseImage(missingRef)
	require.Nil(t, editor.image(missingRef))
	select {
	case fn := <-posted:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for retried image decode")
	}
	require.NotNil(t, editor.image(missingRef))
}

func TestMarkdownEditorDebounceFlushAndPreFrameRevoke(t *testing.T) {
	v := NewView()
	clock := &testChangeClock{}
	v.scheduleChange = clock.schedule
	buildTree := func(props map[string]any) *Tree {
		raw, err := json.Marshal(map[string]any{
			"version": 1,
			"root": map[string]any{
				"type": "column",
				"children": []any{
					map[string]any{"type": "markdown-editor", "key": "doc", "props": props},
					map[string]any{"type": "text-field", "key": "other", "props": map[string]any{"value": ""}},
					map[string]any{"type": "button", "key": "switch", "props": map[string]any{"label": "Switch", "onPress": map[string]string{"$handler": "switchNote"}}},
				},
			},
		})
		require.NoError(t, err)
		return mustParse(t, string(raw))
	}
	v.SetTree(buildTree(map[string]any{
		"value":          "initial",
		"sourceMode":     true,
		"autofocus":      true,
		"changeDebounce": 200,
		"onChange":       map[string]string{"$handler": "save"},
	}))
	var events []Event
	host := widget.NewHost(func(f ui.FrameInfo) widget.Widget {
		return v.Build(BuildProps{Width: f.Size.Width, Height: f.Size.Height, OnNodeEvent: func(e Event) { events = append(events, e) }})
	})
	host.AttachServices(fakeServices{})
	defer host.Dispose()
	renderLayout(host, 520, 320, 1)

	var editor *markdownEditorState
	for _, s := range v.editors {
		editor = s
	}
	require.NotNil(t, editor)

	// 1. Focus loss flushes pending debounced edit once immediately.
	editor.Editor.SetText("from blur", false)
	editor.OnMarkdownChanged("from blur")
	require.Empty(t, events)
	host.FocusAutomationID("woxview/column0/k:other/text-field/field")
	require.Len(t, events, 1)
	require.Equal(t, HandlerID("save"), events[0].Handler)
	clock.advance(time.Second)
	require.Len(t, events, 1)

	// 2. Discrete user action flushes pending debounced edit before dispatching the action.
	host.FocusAutomationID("woxview/column0/k:doc/markdown-editor/source")
	editor.Editor.SetText("before action", false)
	editor.OnMarkdownChanged("before action")
	require.Len(t, events, 1)
	host.FocusAutomationID("woxview/column0/k:switch/button")
	require.True(t, host.Key(ui.KeyEvent{Key: ui.KeyEnter, Down: true}))
	// Blur from focusing the button or emitAction guarantees save precedes switchNote.
	require.GreaterOrEqual(t, len(events), 3)
	require.Equal(t, HandlerID("switchNote"), events[len(events)-1].Handler)
	countBeforeClock := len(events)
	clock.advance(time.Second)
	require.Len(t, events, countBeforeClock)

	// 2b. Explicitly verify emitAction without moving focus via direct root shortcut press.
	host.FocusAutomationID("woxview/column0/k:doc/markdown-editor/source")
	shortcutRaw, err := json.Marshal(map[string]any{
		"version": 1,
		"root": map[string]any{
			"type": "column",
			"props": map[string]any{
				"shortcuts": []any{map[string]any{"key": "mod+n", "onPress": map[string]string{"$handler": "newNote"}}},
			},
			"children": []any{
				map[string]any{"type": "markdown-editor", "key": "doc", "props": map[string]any{"value": "before action", "sourceMode": true, "changeDebounce": 200, "onChange": map[string]string{"$handler": "save"}}},
			},
		},
	})
	require.NoError(t, err)
	v.SetTree(mustParse(t, string(shortcutRaw)))
	renderLayout(host, 520, 320, 1)
	editor = v.editors["woxview/column0/k:doc/markdown-editor"]
	require.NotNil(t, editor)
	prevEvents := len(events)
	editor.Editor.SetText("via shortcut", false)
	editor.OnMarkdownChanged("via shortcut")
	require.Len(t, events, prevEvents)
	primary := ui.KeyModifierControl
	if runtime.GOOS == "darwin" {
		primary = ui.KeyModifierMeta
	}
	require.True(t, host.Key(ui.KeyEvent{Key: "n", Modifiers: primary, Down: true}))
	require.Len(t, events, prevEvents+2)
	require.Equal(t, HandlerID("save"), events[prevEvents].Handler)
	require.Contains(t, string(events[prevEvents].Args), `"via shortcut"`)
	require.Equal(t, HandlerID("newNote"), events[prevEvents+1].Handler)
	clock.advance(time.Second)
	require.Len(t, events, prevEvents+2)

	// 3. FlushPendingEditorChanges flushes multiple editors in deterministic key order.
	multiRaw, err := json.Marshal(map[string]any{
		"version": 1,
		"root": map[string]any{
			"type": "column",
			"children": []any{
				map[string]any{"type": "markdown-editor", "key": "zeta", "props": map[string]any{"value": "z0", "sourceMode": true, "changeDebounce": 200, "onChange": map[string]string{"$handler": "save"}}},
				map[string]any{"type": "markdown-editor", "key": "alpha", "props": map[string]any{"value": "a0", "sourceMode": true, "changeDebounce": 200, "onChange": map[string]string{"$handler": "save"}}},
			},
		},
	})
	require.NoError(t, err)
	v.SetTree(mustParse(t, string(multiRaw)))
	renderLayout(host, 520, 320, 1)
	var alpha, zeta *markdownEditorState
	for _, s := range v.editors {
		if s.config.key == "alpha" {
			alpha = s
		} else if s.config.key == "zeta" {
			zeta = s
		}
	}
	require.NotNil(t, alpha)
	require.NotNil(t, zeta)
	zeta.Editor.SetText("z1", false)
	zeta.OnMarkdownChanged("z1")
	alpha.Editor.SetText("a1", false)
	alpha.OnMarkdownChanged("a1")
	prevEvents = len(events)
	v.FlushPendingEditorChanges()
	require.Len(t, events, prevEvents+2)
	require.Equal(t, "alpha", events[prevEvents].Key)
	require.Equal(t, "zeta", events[prevEvents+1].Key)

	// 4. Pre-frame SetTree revokes pending timers on revision change, readOnly, or removal even before renderLayout.
	cases := []struct {
		name string
		next func() *Tree
	}{
		{"revision", func() *Tree {
			return mustParse(t, `{"version":1,"root":{"type":"markdown-editor","key":"solo","props":{"value":"v1","revision":1,"sourceMode":true,"changeDebounce":200,"onChange":{"$handler":"save"}}}}`)
		}},
		{"readOnly", func() *Tree {
			return mustParse(t, `{"version":1,"root":{"type":"markdown-editor","key":"solo","props":{"value":"v0","readOnly":true,"sourceMode":true,"changeDebounce":200,"onChange":{"$handler":"save"}}}}`)
		}},
		{"removed", func() *Tree {
			return mustParse(t, `{"version":1,"root":{"type":"text","props":{"text":"gone"}}}`)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tv := NewView()
			tClock := &testChangeClock{}
			tv.scheduleChange = tClock.schedule
			tv.SetTree(mustParse(t, `{"version":1,"root":{"type":"markdown-editor","key":"solo","props":{"value":"v0","sourceMode":true,"changeDebounce":200,"onChange":{"$handler":"save"}}}}`))
			var tEvents []Event
			tHost := widget.NewHost(func(f ui.FrameInfo) widget.Widget {
				return tv.Build(BuildProps{Width: f.Size.Width, Height: f.Size.Height, OnNodeEvent: func(e Event) { tEvents = append(tEvents, e) }})
			})
			tHost.AttachServices(fakeServices{})
			defer tHost.Dispose()
			renderLayout(tHost, 520, 320, 1)
			solo := tv.editors["woxview/k:solo/markdown-editor"]
			require.NotNil(t, solo)
			solo.Editor.SetText("stale", false)
			solo.OnMarkdownChanged("stale")
			require.Len(t, tClock.timers, 1)
			tv.SetTree(tc.next())
			// Firing an already-posted callback before renderLayout must not emit.
			tClock.timers[0].call()
			tClock.advance(time.Second)
			require.Empty(t, tEvents)
		})
	}
}

func TestMarkdownEditorAttachmentAddAndMissingCallbacks(t *testing.T) {
	dataDir := t.TempDir()
	srcImgPath := filepath.Join(t.TempDir(), "sample.png")
	srcImg := image.NewNRGBA(image.Rect(0, 0, 12, 8))
	f, err := os.Create(srcImgPath)
	require.NoError(t, err)
	require.NoError(t, png.Encode(f, srcImg))
	require.NoError(t, f.Close())

	v := NewView()
	posted := make(chan func(), 16)
	v.postUI = func(fn func()) { posted <- fn }
	var events []Event
	doc := markdowndoc.Document{
		Version: 1,
		Blocks: []markdowndoc.Block{
			{ID: "img-missing", Type: markdowndoc.BlockImage, Image: &markdowndoc.Image{ID: "missing.png"}},
		},
	}
	raw, err := json.Marshal(map[string]any{
		"version": 1,
		"root": map[string]any{
			"type": "markdown-editor",
			"key":  "notes",
			"props": map[string]any{
				"document":            doc,
				"attachmentDirectory": "attachments",
				"onAttachmentAdd":     map[string]any{"$handler": "attachAdd"},
				"onAttachmentMissing": map[string]any{"$handler": "attachMissing"},
			},
		},
	})
	require.NoError(t, err)
	v.SetTree(mustParse(t, string(raw)))

	host := widget.NewHost(func(info ui.FrameInfo) widget.Widget {
		return v.Build(BuildProps{
			DataFolder: dataDir,
			Width:      info.Size.Width,
			Height:     info.Size.Height,
			OnNodeEvent: func(e Event) {
				events = append(events, e)
			},
		})
	})
	host.AttachServices(fakeServices{})
	defer host.Dispose()
	renderLayout(host, 520, 320, 1)

	var editor *markdownEditorState
	for _, s := range v.editors {
		editor = s
	}
	require.NotNil(t, editor)

	// 1. Missing local image fires onAttachmentMissing once (and does not spam on repeated lookup).
	missingRef := markdowndoc.Image{ID: "missing.png"}
	require.Nil(t, editor.image(missingRef))
	select {
	case fn := <-posted:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for missing image callback")
	}
	require.Nil(t, editor.image(missingRef))
	require.Len(t, events, 1)
	require.Equal(t, HandlerID("attachMissing"), events[0].Handler)
	var missingPayload []MarkdownEditorAttachmentMissingEvent
	require.NoError(t, json.Unmarshal(events[0].Args, &missingPayload))
	require.Len(t, missingPayload, 1)
	require.Equal(t, "missing.png", missingPayload[0].ID)
	require.Equal(t, "attachments/missing.png", missingPayload[0].Path)

	// 2. Materializing the missing file + rebuilding clears failed cache so image decodes without resetting revision.
	attachDir := filepath.Join(dataDir, "attachments")
	require.NoError(t, os.MkdirAll(attachDir, 0o755))
	rawBytes, err := os.ReadFile(srcImgPath)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(attachDir, "missing.png"), rawBytes, 0o600))
	renderLayout(host, 520, 320, 1)
	require.Nil(t, editor.image(missingRef))
	select {
	case fn := <-posted:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for recovered image decode")
	}
	require.NotNil(t, editor.image(missingRef))

	// 3. Inserting a local image file fires onAttachmentAdd with id, path, fileName, width, height.
	events = nil
	require.True(t, editor.insertFiles([]string{srcImgPath}))
	require.Len(t, events, 1)
	require.Equal(t, HandlerID("attachAdd"), events[0].Handler)
	var addPayload []MarkdownEditorAttachmentEvent
	require.NoError(t, json.Unmarshal(events[0].Args, &addPayload))
	require.Len(t, addPayload, 1)
	require.NotEmpty(t, addPayload[0].ID)
	require.Equal(t, "attachments/"+addPayload[0].ID, addPayload[0].Path)
	require.Equal(t, "sample.png", addPayload[0].FileName)
	require.Equal(t, 12, addPayload[0].Width)
	require.Equal(t, 8, addPayload[0].Height)
}

func TestMarkdownEditorFileAttachmentImportSizeLimitAndPress(t *testing.T) {
	dataDir := t.TempDir()
	srcDir := t.TempDir()
	pdfPath := filepath.Join(srcDir, "design.pdf")
	require.NoError(t, os.WriteFile(pdfPath, []byte("%PDF-1.7 test"), 0o600))

	hugePath := filepath.Join(srcDir, "huge.bin")
	f, err := os.Create(hugePath)
	require.NoError(t, err)
	require.NoError(t, f.Truncate(markdowndoc.MaxImportedFileBytes+1))
	require.NoError(t, f.Close())

	v := NewView()
	var events []Event
	raw, err := json.Marshal(map[string]any{
		"version": 1,
		"root": map[string]any{
			"type": "markdown-editor",
			"key":  "notes",
			"props": map[string]any{
				"value":               "hello",
				"attachmentDirectory": "attachments",
				"onAttachmentAdd":     map[string]any{"$handler": "attachAdd"},
				"onAttachmentPress":   map[string]any{"$handler": "attachPress"},
			},
		},
	})
	require.NoError(t, err)
	v.SetTree(mustParse(t, string(raw)))

	host := widget.NewHost(func(info ui.FrameInfo) widget.Widget {
		return v.Build(BuildProps{
			DataFolder: dataDir,
			Width:      info.Size.Width,
			Height:     info.Size.Height,
			OnNodeEvent: func(e Event) {
				events = append(events, e)
			},
		})
	})
	host.AttachServices(fakeServices{})
	defer host.Dispose()
	renderLayout(host, 520, 320, 1)

	var editor *markdownEditorState
	for _, s := range v.editors {
		editor = s
	}
	require.NotNil(t, editor)

	// 1. Inserting a <= 10 MiB non-image file creates a BlockFile and emits onAttachmentAdd.
	require.True(t, editor.insertFiles([]string{pdfPath}))
	require.Len(t, events, 1)
	require.Equal(t, HandlerID("attachAdd"), events[0].Handler)
	var addPayload []MarkdownEditorAttachmentEvent
	require.NoError(t, json.Unmarshal(events[0].Args, &addPayload))
	require.Len(t, addPayload, 1)
	require.Equal(t, "file", addPayload[0].Kind)
	require.Equal(t, int64(13), addPayload[0].Size)
	require.Equal(t, "design.pdf", addPayload[0].FileName)
	require.Equal(t, "attachments/"+addPayload[0].ID, addPayload[0].Path)

	// 2. Render with the BlockFile card and trigger Open + Reveal actions.
	renderLayout(host, 520, 320, 1)
	events = nil
	fileBlock := -1
	for i, b := range editor.Document.Blocks {
		if b.Type == markdowndoc.BlockFile {
			fileBlock = i
			break
		}
	}
	require.GreaterOrEqual(t, fileBlock, 0)
	editor.emitAttachmentPress(fileBlock, "open")
	editor.emitAttachmentPress(fileBlock, "reveal")
	require.Len(t, events, 2)
	var press1, press2 []MarkdownEditorAttachmentPressEvent
	require.NoError(t, json.Unmarshal(events[0].Args, &press1))
	require.NoError(t, json.Unmarshal(events[1].Args, &press2))
	require.Equal(t, "open", press1[0].Action)
	require.Equal(t, "reveal", press2[0].Action)
	require.Equal(t, addPayload[0].ID, press1[0].ID)

	// 3. Inserting a > 10 MiB file falls back to a link paragraph without emitting onAttachmentAdd.
	events = nil
	require.True(t, editor.insertFiles([]string{hugePath}))
	require.Empty(t, events)
}

func TestMarkdownEditorEnsureAttachmentMaterializesBeforeMissingEvent(t *testing.T) {
	dataDir := t.TempDir()
	srcImgPath := filepath.Join(t.TempDir(), "cloud.png")
	srcImg := image.NewNRGBA(image.Rect(0, 0, 10, 6))
	f, err := os.Create(srcImgPath)
	require.NoError(t, err)
	require.NoError(t, png.Encode(f, srcImg))
	require.NoError(t, f.Close())
	rawBytes, err := os.ReadFile(srcImgPath)
	require.NoError(t, err)

	v := NewView()
	posted := make(chan func(), 16)
	v.postUI = func(fn func()) { posted <- fn }
	raw, err := json.Marshal(map[string]any{
		"version": 1,
		"root": map[string]any{
			"type": "markdown-editor",
			"key":  "notes",
			"props": map[string]any{
				"document":            markdowndoc.ParseMarkdown("hi"),
				"attachmentDirectory": "attachments",
				"onAttachmentMissing": map[string]any{"$handler": "attachMissing"},
			},
		},
	})
	require.NoError(t, err)
	v.SetTree(mustParse(t, string(raw)))

	var events []Event
	host := widget.NewHost(func(info ui.FrameInfo) widget.Widget {
		return v.Build(BuildProps{
			DataFolder: dataDir,
			EnsureAttachment: func(_ context.Context, path string) (string, bool, error) {
				if filepath.Base(path) == "cloud-only.png" {
					require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
					require.NoError(t, os.WriteFile(path, rawBytes, 0o600))
					return path, true, nil
				}
				return "", false, nil
			},
			Width:  info.Size.Width,
			Height: info.Size.Height,
			OnNodeEvent: func(e Event) {
				events = append(events, e)
			},
		})
	})
	host.AttachServices(fakeServices{})
	defer host.Dispose()
	renderLayout(host, 520, 320, 1)

	var editor *markdownEditorState
	for _, s := range v.editors {
		editor = s
	}
	require.NotNil(t, editor)

	// 1. Cloud-only attachment is materialized by EnsureAttachment and does NOT fire onAttachmentMissing.
	cloudRef := markdowndoc.Image{ID: "cloud-only.png"}
	require.Nil(t, editor.image(cloudRef))
	for range 2 {
		select {
		case fn := <-posted:
			fn()
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for ensured attachment decode")
		}
	}
	require.NotNil(t, editor.image(cloudRef))
	require.Empty(t, events)

	// 2. Non-cloud missing attachment still falls back to onAttachmentMissing.
	missingRef := markdowndoc.Image{ID: "truly-missing.png"}
	require.Nil(t, editor.image(missingRef))
	for range 2 {
		select {
		case fn := <-posted:
			fn()
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for missing attachment callback")
		}
	}
	require.Nil(t, editor.image(missingRef))
	require.Len(t, events, 1)
	require.Equal(t, HandlerID("attachMissing"), events[0].Handler)
}

func TestMarkdownEditorImageDownloadingStateDuringEnsureAttachment(t *testing.T) {
	dataDir := t.TempDir()
	srcImgPath := filepath.Join(t.TempDir(), "cloud.png")
	srcImg := image.NewNRGBA(image.Rect(0, 0, 10, 6))
	f, err := os.Create(srcImgPath)
	require.NoError(t, err)
	require.NoError(t, png.Encode(f, srcImg))
	require.NoError(t, f.Close())
	rawBytes, err := os.ReadFile(srcImgPath)
	require.NoError(t, err)

	v := NewView()
	posted := make(chan func(), 16)
	v.postUI = func(fn func()) { posted <- fn }
	raw, err := json.Marshal(map[string]any{
		"version": 1,
		"root": map[string]any{
			"type": "markdown-editor",
			"key":  "notes",
			"props": map[string]any{
				"document":            markdowndoc.ParseMarkdown("hi"),
				"attachmentDirectory": "attachments",
			},
		},
	})
	require.NoError(t, err)
	v.SetTree(mustParse(t, string(raw)))

	entered := make(chan struct{})
	release := make(chan struct{})
	host := widget.NewHost(func(info ui.FrameInfo) widget.Widget {
		return v.Build(BuildProps{
			DataFolder: dataDir,
			EnsureAttachment: func(_ context.Context, path string) (string, bool, error) {
				close(entered)
				<-release
				require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
				require.NoError(t, os.WriteFile(path, rawBytes, 0o600))
				return path, true, nil
			},
			Width:  info.Size.Width,
			Height: info.Size.Height,
		})
	})
	host.AttachServices(fakeServices{})
	defer host.Dispose()
	renderLayout(host, 520, 320, 1)

	var editor *markdownEditorState
	for _, s := range v.editors {
		editor = s
	}
	require.NotNil(t, editor)

	cloudRef := markdowndoc.Image{ID: "inflight.png"}
	require.Nil(t, editor.image(cloudRef))
	<-entered
	select {
	case fn := <-posted:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for downloading=true UI post")
	}
	require.True(t, editor.imageDownloading(cloudRef))

	close(release)
	select {
	case fn := <-posted:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for ensured attachment decode")
	}
	require.False(t, editor.imageDownloading(cloudRef))
	require.NotNil(t, editor.image(cloudRef))
}

func TestMarkdownEditorParseAcceptsFloatImageDimensions(t *testing.T) {
	treeJSON := `{"version":1,"root":{"type":"markdown-editor","key":"notes","props":{"document":{"version":1,"blocks":[{"id":"1","type":"paragraph","text":"Wox Note"},{"id":"2","type":"image","image":{"id":"cba1003b-5431-4d11-b40b-3f0d17780a0e.png","fileName":"clipboard.png","width":2222.0,"height":1823.0,"scale":100.0}}]}}}}`
	tree, err := Parse([]byte(treeJSON))
	require.NoError(t, err)
	props, ok := tree.Root.Props.(*MarkdownEditorProps)
	require.True(t, ok)
	require.NotNil(t, props.Document)
	require.Len(t, props.Document.Blocks, 2)
	img := props.Document.Blocks[1].Image
	require.NotNil(t, img)
	require.Equal(t, 2222, img.Width)
	require.Equal(t, 1823, img.Height)
	require.Equal(t, 100, img.Scale)
}
