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

func processPermissionTitle(item plugin.ProcessReviewItem, tr func(string) string) string {
	permission := tr("ui_plugin_process_allow_" + string(item.Permission))
	if item.Permission == plugin.PermissionScheduled && item.IntervalSeconds > 0 {
		if formatted := plugin.FormatScheduleInterval(item.IntervalSeconds, tr); formatted != "" {
			permission += " · " + formatted
		}
	}
	return permission
}

// reviewRow keeps upgrade choices compact and puts permission-specific reasons beside their checkbox.
func reviewRow(item plugin.ProcessReviewItem, field string, revision uint64, tr func(string) string) reviewNode {
	label := item.Name
	lines := []reviewNode{{Type: "text", Props: map[string]any{"text": item.Name, "style": map[string]any{"fontSize": "$fontMd", "fontWeight": "semibold"}}}}
	if item.Kind == plugin.ProcessReviewPermission {
		permission := processPermissionTitle(item, tr)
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

// install reports whether this dialog presents installation permissions (optionally combined with process permissions).
func (d *processReviewDialog) install() bool {
	return len(d.items) > 0 && d.items[0].Kind == plugin.ProcessReviewInstall
}

// migration reports whether this is the one-time upgrade prompt rather than a single permission request.
func (d *processReviewDialog) migration() bool {
	return len(d.items) > 0 && d.items[0].Kind == plugin.ProcessReviewMigration
}

func (d *processReviewDialog) title() string {
	if d.install() {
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
		if d.install() {
			key = "ui_plugin_install_permissions_intro"
		}
		return reviewNode{Type: "text", Props: map[string]any{"text": d.tr(key), "style": map[string]any{"fontSize": "$fontMd", "color": "$textSecondary"}}}
	}
	return reviewNode{Type: "column", Props: map[string]any{"style": map[string]any{"gap": "$space2", "alignItems": "stretch"}}, Children: []reviewNode{
		{Type: "text", Props: map[string]any{"text": d.tr("ui_plugin_process_on_demand_intro"), "style": map[string]any{"fontSize": "$fontMd"}}},
		{Type: "text", Props: map[string]any{"text": d.tr("ui_plugin_process_background_guidance"), "style": map[string]any{"fontSize": "$fontMd", "color": "$textSecondary"}}},
	}}
}

func (d *processReviewDialog) installHeader() reviewNode {
	item := d.items[0]
	introKey := "ui_plugin_install_permissions_intro"
	if len(d.items) > 1 {
		introKey = "ui_plugin_install_permissions_combined_intro"
	}
	return reviewNode{
		Type:  "row",
		Props: map[string]any{"style": map[string]any{"alignItems": "center", "gap": "$space3"}},
		Children: []reviewNode{
			reviewIcon(item.Icon),
			{Type: "column", Props: map[string]any{"style": map[string]any{"flex": 1, "gap": "$space1", "alignItems": "stretch"}}, Children: []reviewNode{
				{Type: "text", Props: map[string]any{"text": item.Name, "style": map[string]any{"fontSize": "$fontMd", "fontWeight": "semibold"}}},
				{Type: "text", Props: map[string]any{"text": d.tr(introKey), "style": map[string]any{"fontSize": "$fontMd", "color": "$textSecondary"}}},
			}},
		},
	}
}

func installPermissionGroupNode(group plugin.PermissionReviewGroup) reviewNode {
	switch group.Kind {
	case plugin.PermissionGroupCapabilities, plugin.PermissionGroupFilesystem, plugin.PermissionGroupURLSchemes:
		tags := make([]reviewNode, len(group.Entries))
		for i, entry := range group.Entries {
			tags[i] = reviewNode{Type: "tag", Props: map[string]any{"text": entry, "style": map[string]any{"color": "$text"}}}
		}
		children := []reviewNode{
			{Type: "text", Props: map[string]any{"text": group.Title, "style": map[string]any{"fontSize": "$fontMd", "fontWeight": "semibold"}}},
			{Type: "row", Props: map[string]any{"wrap": true, "style": map[string]any{"gap": "$space2"}}, Children: tags},
		}
		if group.Note != "" {
			children = append(children, reviewNode{Type: "text", Props: map[string]any{"text": group.Note, "style": map[string]any{"fontSize": "$fontSm", "color": "$textSecondary"}}})
		}
		return reviewNode{Type: "column", Props: map[string]any{"style": map[string]any{"gap": "$space2", "alignItems": "stretch"}}, Children: children}
	case plugin.PermissionGroupNetwork:
		children := []reviewNode{
			{Type: "text", Props: map[string]any{"text": group.Title, "style": map[string]any{"fontSize": "$fontMd", "fontWeight": "semibold"}}},
		}
		if len(group.Entries) > 0 {
			hostNodes := make([]reviewNode, len(group.Entries))
			for i, host := range group.Entries {
				hostNodes[i] = reviewNode{Type: "text", Props: map[string]any{"text": host, "style": map[string]any{"fontSize": "$fontSm", "fontFamily": "monospace", "color": "$text"}}}
			}
			children = append(children, reviewNode{Type: "column", Props: map[string]any{"style": map[string]any{
				"backgroundColor": "$hover",
				"borderWidth":     1,
				"borderColor":     "$border",
				"borderRadius":    "$radiusSm",
				"padding":         map[string]any{"vertical": "$space2", "horizontal": "$space3"},
				"gap":             "$space1",
				"alignItems":      "stretch",
			}}, Children: hostNodes})
		}
		if group.Note != "" {
			children = append(children, reviewNode{Type: "text", Props: map[string]any{"text": group.Note, "style": map[string]any{"fontSize": "$fontSm", "color": "$textSecondary"}}})
		}
		return reviewNode{Type: "column", Props: map[string]any{"style": map[string]any{"gap": "$space2", "alignItems": "stretch"}}, Children: children}
	case plugin.PermissionGroupRuntime:
		children := []reviewNode{
			{Type: "text", Props: map[string]any{"text": group.Title, "style": map[string]any{"fontSize": "$fontMd", "fontWeight": "semibold", "color": "$warning"}}},
		}
		if group.Note != "" {
			children = append(children, reviewNode{Type: "column", Props: map[string]any{"style": map[string]any{
				"borderWidth":  1,
				"borderColor":  "$warning",
				"borderRadius": "$radiusSm",
				"padding":      map[string]any{"vertical": "$space2", "horizontal": "$space3"},
				"alignItems":   "stretch",
			}}, Children: []reviewNode{
				{Type: "text", Props: map[string]any{"text": group.Note, "style": map[string]any{"fontSize": "$fontSm", "color": "$warning"}}},
			}})
		}
		return reviewNode{Type: "column", Props: map[string]any{"style": map[string]any{"gap": "$space2", "alignItems": "stretch"}}, Children: children}
	default:
		children := []reviewNode{
			{Type: "text", Props: map[string]any{"text": group.Title, "style": map[string]any{"fontSize": "$fontMd", "fontWeight": "semibold"}}},
		}
		for _, entry := range group.Entries {
			children = append(children, reviewNode{Type: "text", Props: map[string]any{"text": entry, "style": map[string]any{"fontSize": "$fontSm", "color": "$text"}}})
		}
		if group.Note != "" {
			children = append(children, reviewNode{Type: "text", Props: map[string]any{"text": group.Note, "style": map[string]any{"fontSize": "$fontSm", "color": "$textSecondary"}}})
		}
		return reviewNode{Type: "column", Props: map[string]any{"style": map[string]any{"gap": "$space2", "alignItems": "stretch"}}, Children: children}
	}
}

func (d *processReviewDialog) installOptionalRow(item plugin.ProcessReviewItem, field string) reviewNode {
	permission := processPermissionTitle(item, d.tr)
	lines := []reviewNode{
		{Type: "text", Props: map[string]any{"text": permission, "style": map[string]any{"fontSize": "$fontMd", "fontWeight": "semibold"}}},
	}
	if item.Reason != "" {
		lines = append(lines, reviewNode{Type: "text", Props: map[string]any{"text": item.Reason, "style": map[string]any{"fontSize": "$fontSm", "color": "$textSecondary"}}})
	}
	return reviewNode{Type: "row", Key: field, Props: map[string]any{"style": map[string]any{
		"alignItems":   "center",
		"gap":          "$space3",
		"padding":      map[string]any{"vertical": "$space2", "horizontal": "$space3"},
		"borderWidth":  1,
		"borderColor":  "$border",
		"borderRadius": "$radiusSm",
	}}, Children: []reviewNode{
		{Type: "column", Props: map[string]any{"style": map[string]any{"flex": 1, "gap": "$space1", "alignItems": "stretch"}}, Children: lines},
		{Type: "checkbox", Props: map[string]any{"name": field, "label": permission, "value": item.Allowed, "revision": d.revision}},
	}}
}

func (d *processReviewDialog) installDocument() string {
	tr := d.tr
	item := d.items[0]
	bodyChildren := []reviewNode{
		{Type: "text", Props: map[string]any{"text": tr("ui_plugin_install_required_section"), "style": map[string]any{"fontSize": "$fontSm", "fontWeight": "semibold", "color": "$textSecondary"}}},
	}
	if len(item.Groups) > 0 {
		for _, group := range item.Groups {
			bodyChildren = append(bodyChildren, installPermissionGroupNode(group))
		}
	} else if item.Reason != "" {
		bodyChildren = append(bodyChildren, reviewNode{Type: "text", Props: map[string]any{"text": item.Reason, "style": map[string]any{"fontSize": "$fontSm", "color": "$textSecondary"}}})
	}
	if len(d.items) > 1 {
		bodyChildren = append(bodyChildren,
			reviewNode{Type: "divider"},
			reviewNode{Type: "column", Props: map[string]any{"style": map[string]any{"gap": "$space1", "alignItems": "stretch"}}, Children: []reviewNode{
				{Type: "text", Props: map[string]any{"text": tr("ui_plugin_install_optional_section"), "style": map[string]any{"fontSize": "$fontSm", "fontWeight": "semibold", "color": "$textSecondary"}}},
				{Type: "text", Props: map[string]any{"text": tr("ui_plugin_install_optional_hint"), "style": map[string]any{"fontSize": "$fontSm", "color": "$textSecondary"}}},
			}},
		)
		for n := 1; n < len(d.items); n++ {
			bodyChildren = append(bodyChildren, d.installOptionalRow(d.items[n], strconv.Itoa(n)))
		}
	}
	list := reviewNode{Type: "scroll", Props: map[string]any{"style": map[string]any{
		"flex": 1, "alignItems": "stretch", "borderWidth": 1, "borderColor": "$border", "borderRadius": "$radiusMd",
	}}, Children: []reviewNode{
		{Type: "column", Props: map[string]any{"style": map[string]any{"padding": "$space3", "gap": "$space3", "alignItems": "stretch"}}, Children: bodyChildren},
	}}
	footer := reviewNode{Type: "row", Props: map[string]any{"style": map[string]any{
		"justifyContent": "end", "alignItems": "end", "gap": "$space2",
	}}, Children: []reviewNode{
		{Type: "button", Props: map[string]any{"label": tr("ui_cancel"), "style": map[string]any{"fontSize": "$fontMd"}, "onPress": map[string]string{"$handler": "cancel"}}},
		{Type: "submit", Props: map[string]any{"label": tr("ui_plugin_install_permissions_approve"), "style": map[string]any{"fontSize": "$fontMd"}, "variant": "primary"}},
	}}
	form := reviewNode{Type: "form", Props: map[string]any{
		"onSubmit": map[string]string{"$handler": "apply"},
		"style":    map[string]any{"flex": 1, "padding": "$space4", "gap": "$space3", "alignItems": "stretch"},
	}, Children: []reviewNode{d.installHeader(), list, footer}}
	root := reviewNode{Type: "column", Props: map[string]any{"style": map[string]any{"alignItems": "stretch"}}, Children: []reviewNode{
		{Type: "window-titlebar", Props: map[string]any{"title": d.title()}}, form,
	}}
	raw, _ := json.Marshal(map[string]any{"version": 1, "root": root})
	return string(raw)
}

// Keep the title and actions fixed while the list scrolls. Named fields submit
// their current values together, including those scrolled out of sight.
func (d *processReviewDialog) document() string {
	if d.install() {
		return d.installDocument()
	}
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

// Decode install dialog submission: approving the form accepts required install permissions (index 0)
// and records each optional process permission checkbox (indices 1..total-1).
func reviewInstallChoices(args []json.RawMessage, total int) ([]bool, error) {
	var fields map[string]*bool
	if len(args) != 1 || json.Unmarshal(args[0], &fields) != nil || len(fields) != total-1 {
		return nil, errors.New("invalid plugin permission form")
	}
	choices := make([]bool, total)
	choices[0] = true
	for n := 1; n < total; n++ {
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
	if d.install() {
		width, minWidth, minHeight = 540, 380, 300
		height = 240
		for _, group := range d.items[0].Groups {
			switch group.Kind {
			case plugin.PermissionGroupNetwork:
				height += float64(48 + 20*min(len(group.Entries), 6))
				if group.Note != "" {
					height += 24
				}
			case plugin.PermissionGroupRuntime:
				height += 120
			default:
				rows := max(1, (len(group.Entries)+2)/3)
				height += float64(34 + 30*min(rows, 3))
			}
		}
		if len(d.items) > 1 {
			height += float64(64 + 78*min(len(d.items)-1, 3))
		}
		height = min(max(height, 300), 620)
	} else if d.migration() {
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
			if d.install() {
				outcome.choices, outcome.err = reviewInstallChoices(data.Args, len(d.items))
			} else {
				outcome.choices, outcome.err = reviewChoices(data.Args, len(d.items))
			}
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
