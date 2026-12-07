package ui

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"wox/common"
	"wox/common/icons"
	"wox/i18n"
	"wox/plugin"
	"wox/ui/pluginwindow"
	"wox/ui/woxview"

	"github.com/google/uuid"
)

type reviewNode struct {
	Type     string         `json:"type"`
	Key      string         `json:"key,omitempty"`
	Props    map[string]any `json:"props,omitempty"`
	Children []reviewNode   `json:"children,omitempty"`
}

// reviewIcon preserves local plugin artwork and gives missing images the catalog's plugin glyph.
func reviewIcon(icon common.WoxImage) reviewNode {
	style := map[string]any{"width": 28, "height": 28}
	props := map[string]any{"style": style}
	defaultIcon := icons.Get(icons.SettingsPlugins)
	isDefaultIcon := icon.ImageType == defaultIcon.ImageType && icon.ImageData == defaultIcon.ImageData
	if !isDefaultIcon {
		switch icon.ImageType {
		case common.WoxImageTypeAbsolutePath, common.WoxImageTypeBase64, common.WoxImageTypeSvg:
			if icon.ImageData != "" {
				props["source"] = map[string]string{"imageType": icon.ImageType, "imageData": icon.ImageData}
				return reviewNode{Type: "image", Props: props}
			}
		case common.WoxImageTypeEmoji:
			style["fontSize"], style["textAlign"] = 22, "center"
			return reviewNode{Type: "text", Props: map[string]any{"text": icon.ImageData, "style": style}}
		}
	}
	// icons.SettingsPlugins is authored with white strokes (#fff), so tint it to match the active theme.
	props["icon"] = icons.SettingsPlugins
	props["iconColorMode"] = string(woxview.IconColorTint)
	return reviewNode{Type: "image", Props: props}
}

// reviewRow keeps upgrade choices compact and puts permission-specific reasons beside their checkbox.
func reviewRow(item plugin.ProcessReviewItem, field string, revision uint64, tr func(string) string) reviewNode {
	label := item.Name
	lines := []reviewNode{{Type: "text", Props: map[string]any{"text": item.Name, "style": map[string]any{"fontSize": "$fontMd", "fontWeight": "semibold"}}}}
	if item.Kind == plugin.ProcessReviewPermission {
		permission := tr("ui_plugin_process_allow_" + string(item.Permission))
		if item.Permission == plugin.PermissionScheduled && item.IntervalSeconds > 0 {
			if formatted := plugin.FormatScheduleInterval(item.IntervalSeconds, tr); formatted != "" {
				permission += " · " + formatted
			}
		}
		label += " · " + permission
		lines = append(lines, reviewNode{Type: "text", Props: map[string]any{"text": permission, "style": map[string]any{"fontSize": "$fontMd"}}})
	}
	if item.Reason != "" {
		lines = append(lines, reviewNode{Type: "text", Props: map[string]any{"text": item.Reason, "style": map[string]any{"color": "$textSecondary", "fontSize": "$fontSm"}}})
	}
	return reviewNode{Type: "row", Key: field, Props: map[string]any{"style": map[string]any{
		"alignItems": "center", "gap": "$space3", "padding": map[string]any{"vertical": "$space2", "horizontal": "$space3"},
	}}, Children: []reviewNode{
		reviewIcon(item.Icon),
		{Type: "column", Props: map[string]any{"style": map[string]any{"flex": 1, "gap": "$space1", "alignItems": "stretch"}}, Children: lines},
		{Type: "checkbox", Props: map[string]any{"name": field, "label": label, "value": item.Allowed, "revision": revision}},
	}}
}

// processReviewDialog keeps the user's choices local until Save. A field revision
// lets a bulk action reset even a checkbox whose last published value is unchanged.
type processReviewDialog struct {
	items     []plugin.ProcessReviewItem
	tr        func(string) string
	revision  uint64
	bulkValue bool
	window    plugin.WindowDriver
	finished  chan reviewOutcome
}

type reviewOutcome struct {
	choices []bool
	err     error
}

// migration reports whether this is the one-time upgrade prompt rather than a single permission request.
func (d *processReviewDialog) migration() bool {
	return len(d.items) > 0 && d.items[0].Kind == plugin.ProcessReviewMigration
}

func (d *processReviewDialog) title() string {
	if len(d.items) > 0 && d.items[0].Kind == plugin.ProcessReviewInstall {
		return d.tr("ui_plugin_install_permissions_title")
	}
	if d.migration() {
		return d.tr("ui_plugin_process_migration_title")
	}
	return d.tr("ui_plugin_process_permissions")
}

func (d *processReviewDialog) introduction() reviewNode {
	if !d.migration() {
		key := "ui_plugin_process_permission_intro"
		if len(d.items) > 0 && d.items[0].Kind == plugin.ProcessReviewInstall {
			key = "ui_plugin_install_permissions_intro"
		}
		return reviewNode{Type: "text", Props: map[string]any{"text": d.tr(key), "style": map[string]any{"fontSize": "$fontMd", "color": "$textSecondary"}}}
	}
	return reviewNode{Type: "column", Props: map[string]any{"style": map[string]any{"gap": "$space2", "alignItems": "stretch"}}, Children: []reviewNode{
		{Type: "text", Props: map[string]any{"text": d.tr("ui_plugin_process_on_demand_intro"), "style": map[string]any{"fontSize": "$fontMd"}}},
		{Type: "text", Props: map[string]any{"text": d.tr("ui_plugin_process_background_guidance"), "style": map[string]any{"fontSize": "$fontMd", "color": "$textSecondary"}}},
	}}
}

// Keep the title and actions fixed while the list scrolls. Named fields submit
// their current values together, including those scrolled out of sight.
func (d *processReviewDialog) document() string {
	tr := d.tr
	rows := make([]reviewNode, len(d.items))
	for n, item := range d.items {
		if d.revision > 0 {
			item.Allowed = d.bulkValue
		}
		rows[n] = reviewRow(item, strconv.Itoa(n), d.revision, tr)
	}
	list := reviewNode{Type: "scroll", Props: map[string]any{"style": map[string]any{
		"flex": 1, "alignItems": "stretch", "borderWidth": 1, "borderColor": "$border", "borderRadius": "$radiusMd",
	}}, Children: rows}
	footer := reviewNode{Type: "row", Props: map[string]any{"style": map[string]any{
		"justifyContent": "end", "alignItems": "end", "gap": "$space2",
	}}, Children: []reviewNode{
		{Type: "button", Props: map[string]any{"label": tr("ui_cancel"), "style": map[string]any{"fontSize": "$fontMd"}, "onPress": map[string]string{"$handler": "cancel"}}},
		{Type: "submit", Props: map[string]any{"label": tr("ui_save"), "style": map[string]any{"fontSize": "$fontMd"}, "variant": "primary"}},
	}}
	if d.migration() && len(d.items) > 1 {
		// Let bulk actions wrap within the space left by Cancel and Save on narrow windows.
		bulk := reviewNode{Type: "row", Props: map[string]any{"wrap": true, "style": map[string]any{"flex": 1, "gap": "$space1"}}, Children: []reviewNode{
			{Type: "button", Props: map[string]any{"label": tr("ui_select_all"), "variant": "text", "style": map[string]any{"fontSize": "$fontMd"}, "onPress": map[string]string{"$handler": "selectAll"}}},
			{Type: "button", Props: map[string]any{"label": tr("ui_deselect_all"), "variant": "text", "style": map[string]any{"fontSize": "$fontMd"}, "onPress": map[string]string{"$handler": "deselectAll"}}},
		}}
		footer.Children = append([]reviewNode{bulk}, footer.Children...)
	}
	form := reviewNode{Type: "form", Props: map[string]any{
		"onSubmit": map[string]string{"$handler": "apply"},
		"style":    map[string]any{"flex": 1, "padding": "$space4", "gap": "$space3", "alignItems": "stretch"},
	}, Children: []reviewNode{d.introduction(), list, footer}}
	root := reviewNode{Type: "column", Props: map[string]any{"style": map[string]any{"alignItems": "stretch"}}, Children: []reviewNode{
		{Type: "window-titlebar", Props: map[string]any{"title": d.title()}}, form,
	}}
	raw, _ := json.Marshal(map[string]any{"version": 1, "root": root})
	return string(raw)
}

// Decode named fields in presentation order. An incomplete submission must not revoke a grant.
func reviewChoices(args []json.RawMessage, count int) ([]bool, error) {
	var fields map[string]*bool
	if len(args) != 1 || json.Unmarshal(args[0], &fields) != nil || len(fields) != count {
		return nil, errors.New("invalid plugin permission form")
	}
	choices := make([]bool, count)
	for n := range choices {
		value := fields[strconv.Itoa(n)]
		if value == nil {
			return nil, errors.New("missing plugin permission choice")
		}
		choices[n] = *value
	}
	return choices, nil
}

// Size the dialog for the number of choices while keeping long lists in a bounded viewport.
func (d *processReviewDialog) options() plugin.CreateWindowOption {
	width, height := float64(520), float64(228+44*min(len(d.items), 7))
	minWidth, minHeight := float64(360), float64(260)
	if d.migration() {
		height += 80
		minHeight += 100
	} else {
		// Permission reasons can span several lines, so give each request more room than a bare checkbox row.
		height, minHeight = float64(250+76*min(len(d.items), 5)), 280
	}
	movable, resizable, focusable, topmost := true, true, true, true
	centerOffset := float64(0)
	// Use a focusable topmost overlay so the prompt always opens above the floating Launcher window.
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

// Apply a bulk choice on the UI thread so a Save click immediately after it
// observes the new form values, even before the next frame is painted.
func (d *processReviewDialog) handleEvent(e plugin.WindowEvent) {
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
			outcome.choices, outcome.err = reviewChoices(data.Args, len(d.items))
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

// Present on the native thread and return only the final decision to the lifecycle worker.
func showProcessReview(ctx context.Context, items []plugin.ProcessReviewItem) ([]bool, error) {
	if len(items) == 0 {
		return nil, nil
	}
	d := &processReviewDialog{items: items, tr: func(key string) string { return i18n.GetI18nManager().TranslateWox(ctx, key) }, finished: make(chan reviewOutcome, 1)}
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
