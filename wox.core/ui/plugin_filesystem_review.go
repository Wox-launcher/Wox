package ui

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"wox/i18n"
	"wox/plugin"
	"wox/ui/pluginwindow"

	"github.com/google/uuid"
)

// filesystemPermissionReviewDialog presents a Core-owned WoxView confirmation prompt for runtime filesystem path grants.
type filesystemPermissionReviewDialog struct {
	request   plugin.FilesystemPermissionReviewRequest
	tr        func(string) string
	revision  uint64
	bulkValue bool
	window    plugin.WindowDriver
	finished  chan reviewOutcome
}

func (d *filesystemPermissionReviewDialog) title() string {
	return d.tr("ui_plugin_filesystem_permission_title")
}

func (d *filesystemPermissionReviewDialog) header() reviewNode {
	infoChildren := []reviewNode{
		{Type: "text", Props: map[string]any{"text": d.request.Name, "style": map[string]any{"fontSize": "$fontMd", "fontWeight": "semibold"}}},
		{Type: "text", Props: map[string]any{"text": d.tr("ui_plugin_filesystem_permission_intro"), "style": map[string]any{"fontSize": "$fontMd", "color": "$textSecondary"}}},
	}
	if reason := strings.TrimSpace(d.request.Reason); reason != "" {
		infoChildren = append(infoChildren, reviewNode{
			Type:  "text",
			Props: map[string]any{"text": reason, "style": map[string]any{"fontSize": "$fontSm", "color": "$textSecondary"}},
		})
	}
	return reviewNode{
		Type:  "row",
		Props: map[string]any{"style": map[string]any{"alignItems": "center", "gap": "$space3"}},
		Children: []reviewNode{
			reviewIcon(d.request.Icon),
			{Type: "column", Props: map[string]any{"style": map[string]any{"flex": 1, "gap": "$space1", "alignItems": "stretch"}}, Children: infoChildren},
		},
	}
}

func (d *filesystemPermissionReviewDialog) document() string {
	tr := d.tr
	rows := make([]reviewNode, len(d.request.Paths))
	for n, path := range d.request.Paths {
		field := strconv.Itoa(n)
		checked := true
		if d.revision > 0 {
			checked = d.bulkValue
		}
		rows[n] = reviewNode{
			Type: "row",
			Key:  field,
			Props: map[string]any{"style": map[string]any{
				"alignItems": "center",
				"gap":        "$space3",
				"padding":    map[string]any{"vertical": "$space2", "horizontal": "$space3"},
			}},
			Children: []reviewNode{
				{Type: "column", Props: map[string]any{"style": map[string]any{"flex": 1, "alignItems": "stretch"}}, Children: []reviewNode{
					{Type: "text", Props: map[string]any{"text": path, "style": map[string]any{"fontSize": "$fontMd", "fontWeight": "semibold"}}},
				}},
				{Type: "checkbox", Props: map[string]any{"name": field, "label": path, "value": checked, "revision": d.revision}},
			},
		}
	}
	list := reviewNode{Type: "scroll", Props: map[string]any{"style": map[string]any{
		"flex": 1, "alignItems": "stretch", "borderWidth": 1, "borderColor": "$border", "borderRadius": "$radiusMd",
	}}, Children: rows}
	footer := reviewNode{Type: "row", Props: map[string]any{"style": map[string]any{
		"justifyContent": "end", "alignItems": "end", "gap": "$space2",
	}}, Children: []reviewNode{
		{Type: "button", Props: map[string]any{"label": tr("ui_cancel"), "style": map[string]any{"fontSize": "$fontMd"}, "onPress": map[string]string{"$handler": "cancel"}}},
		{Type: "submit", Props: map[string]any{"label": tr("ui_plugin_filesystem_permission_allow"), "style": map[string]any{"fontSize": "$fontMd"}, "variant": "primary"}},
	}}
	if len(d.request.Paths) > 1 {
		bulk := reviewNode{Type: "row", Props: map[string]any{"wrap": true, "style": map[string]any{"flex": 1, "gap": "$space1"}}, Children: []reviewNode{
			{Type: "button", Props: map[string]any{"label": tr("ui_select_all"), "variant": "text", "style": map[string]any{"fontSize": "$fontMd"}, "onPress": map[string]string{"$handler": "selectAll"}}},
			{Type: "button", Props: map[string]any{"label": tr("ui_deselect_all"), "variant": "text", "style": map[string]any{"fontSize": "$fontMd"}, "onPress": map[string]string{"$handler": "deselectAll"}}},
		}}
		footer.Children = append([]reviewNode{bulk}, footer.Children...)
	}
	form := reviewNode{Type: "form", Props: map[string]any{
		"onSubmit": map[string]string{"$handler": "apply"},
		"style":    map[string]any{"flex": 1, "padding": "$space4", "gap": "$space3", "alignItems": "stretch"},
	}, Children: []reviewNode{d.header(), list, footer}}
	root := reviewNode{Type: "column", Props: map[string]any{"style": map[string]any{"alignItems": "stretch"}}, Children: []reviewNode{
		{Type: "window-titlebar", Props: map[string]any{"title": d.title()}}, form,
	}}
	raw, _ := json.Marshal(map[string]any{"version": 1, "root": root})
	return string(raw)
}

func (d *filesystemPermissionReviewDialog) options() plugin.CreateWindowOption {
	width := float64(560)
	height := float64(250 + 48*min(len(d.request.Paths), 6))
	if strings.TrimSpace(d.request.Reason) != "" {
		height += 28
	}
	minWidth, minHeight := float64(380), float64(260)
	movable, resizable, focusable, topmost := true, true, true, true
	centerOffset := float64(0)
	return plugin.CreateWindowOption{
		Window: plugin.WindowOptions{
			Title: d.title(), Width: &width, Height: &height, MinWidth: &minWidth, MinHeight: &minHeight,
			Movable: &movable, Resizable: &resizable, Focusable: &focusable, Topmost: &topmost,
			Presentation: plugin.WindowPresentationOverlay,
			Anchor:       plugin.WindowAnchorCenter, OffsetY: &centerOffset,
		},
		Content: plugin.WindowContent{Type: plugin.WindowContentWoxView, Data: d.document()},
	}
}

func (d *filesystemPermissionReviewDialog) handleEvent(e plugin.WindowEvent) {
	var outcome reviewOutcome
	switch e.Type {
	case plugin.WindowEventClosed:
	case plugin.WindowEventWoxView:
		var data struct {
			Handler string
			Args    []json.RawMessage
		}
		if json.Unmarshal(e.Data, &data) != nil {
			return
		}
		switch data.Handler {
		case "selectAll", "deselectAll":
			d.revision++
			d.bulkValue = data.Handler == "selectAll"
			outcome.err = d.window.UpdateContent(plugin.WindowContentUpdateOption{DocumentID: e.DocumentID, Sequence: d.revision, Data: d.document()})
			if outcome.err == nil {
				return
			}
		case "apply":
			outcome.choices, outcome.err = reviewChoices(data.Args, len(d.request.Paths))
		case "cancel":
		default:
			return
		}
	default:
		return
	}
	select {
	case d.finished <- outcome:
	default:
	}
}

func showFilesystemPermissionReview(ctx context.Context, req plugin.FilesystemPermissionReviewRequest) ([]bool, error) {
	if len(req.Paths) == 0 {
		return nil, nil
	}
	d := &filesystemPermissionReviewDialog{
		request:  req,
		tr:       func(key string) string { return i18n.GetI18nManager().TranslateWox(ctx, key) },
		finished: make(chan reviewOutcome, 1),
	}
	window, err := pluginwindow.CreateWithWorkArea(uuid.NewString(), d.options(), d.handleEvent, pluginWindowWorkArea, d.tr)
	if err != nil {
		return nil, err
	}
	d.window = window
	defer window.Close()
	if err := window.Show(plugin.WindowShowOption{Activate: true}); err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case outcome := <-d.finished:
		return outcome.choices, outcome.err
	}
}
