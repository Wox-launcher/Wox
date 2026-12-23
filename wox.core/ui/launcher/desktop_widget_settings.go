package launcher

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	widgetmodel "wox/common/widget"
	"wox/plugin"
	"wox/setting/definition"
	"wox/ui/contract"
	component "wox/ui/launcher/component"
	view "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	"wox/ui/widget"
)

func (a *App) desktopWidgetManagerPage(
	service contract.Widgets,
	catalog []plugin.WidgetCandidate,
	props view.WidgetManagerProps,
	width, imageScale float32,
	t component.ControlTheme,
	tr func(string) string,
	invalidate func(),
) widget.Widget {
	layout := service.DesktopLayout()
	editDesktop := func(update func(*widgetmodel.DesktopLayout)) bool {
		err := service.EditDesktop(func(l *widgetmodel.DesktopLayout) error { update(l); return nil })
		a.widgets.message = ""
		if err != nil {
			a.widgets.message = tr("ui_widget_save_failed")
		}
		invalidate()
		return err == nil
	}
	props.DesktopEnabled = layout.Enabled
	props.DesktopEnableLabel = tr("ui_desktop_widget_enable")
	props.DesktopEnableTips = tr("ui_desktop_widget_enable_tips")
	props.DesktopLayoutTitle = tr("ui_desktop_widget_layout")
	props.DesktopEmpty = tr("ui_desktop_widget_empty")
	props.DesktopMaxReached = len(layout.Instances) >= widgetmodel.MaxDesktopCards
	props.OnToggleDesktopEnabled = func(v bool) {
		editDesktop(func(l *widgetmodel.DesktopLayout) { l.Enabled = v })
	}

	count := len(layout.Instances)
	if count >= widgetmodel.MaxDesktopCards {
		props.LayoutSummary = fmt.Sprintf(tr("ui_widget_layout_full"), count)
		props.LibraryHint = tr("ui_widget_library_full_hint")
	} else {
		props.LayoutSummary = fmt.Sprintf(tr("ui_widget_layout_count"), count, widgetmodel.MaxDesktopCards)
	}

	pinnedCounts := make(map[string]int, len(layout.Instances))
	for _, inst := range layout.Instances {
		pinnedCounts[inst.PluginId+"\x00"+inst.WidgetId]++
	}

	catalogCard := a.widgetCardProps(widgetCard{}, component.Theme{Controls: t, Background: t.Background}, a.settingsWindow.settingsNativeWindow(), imageScale)
	for _, d := range catalog {
		card := catalogCard
		card.Declaration = d.Declaration
		source := appIconImageSource
		if !d.PluginIcon.IsEmpty() {
			source = fromCoreImage(d.PluginIcon)
		}
		item := view.WidgetManagerEntry{
			ID:   "desktop-widget-add-" + d.PluginId + "-" + d.Id,
			Name: string(d.Name), Provider: d.PluginName, NameEn: d.NameEn, ProviderEn: d.PluginNameEn,
			Description: strings.TrimSpace(string(d.Description)),
			AddedCount:  pinnedCounts[d.PluginId+"\x00"+d.Id],
			Card:        card,
			Icon:        a.imageForSurface(source, physicalImageSize(int(t.Scaled(32)), imageScale), t.Background),
		}
		cand := d
		add := func() {
			id := newID()
			editDesktop(func(l *widgetmodel.DesktopLayout) {
				if len(l.Instances) >= widgetmodel.MaxDesktopCards {
					return
				}
				values := map[string]string{}
				for _, f := range cand.SettingDefinitions {
					values[f.Value.GetKey()] = f.Value.GetDefaultValue()
				}
				w, _ := widgetmodel.DesktopSizeSmall.Dimensions()
				l.Instances = append(l.Instances, widgetmodel.DesktopInstance{
					Instance: widgetmodel.Instance{
						Id: id, PluginId: cand.PluginId, WidgetId: cand.Id,
						Width: widgetmodel.DesktopVirtualWidth(w), Settings: values,
					},
					SizePreset:  widgetmodel.DesktopSizeSmall,
					Layer:       widgetmodel.DesktopLayerDesktop,
					AutoRefresh: cand.RefreshIntervalSeconds > 0,
				})
				a.widgets.editingDesktop = id
			})
		}
		item.Activate = add
		item.Place = func(string, bool) { add() }
		item.NewRow = add
		props.Available = append(props.Available, item)
	}

	selectedIdx := layout.Index(a.widgets.editingDesktop)
	if selectedIdx < 0 && len(layout.Instances) > 0 {
		selectedIdx = 0
	}
	sizeLabel := func(p widgetmodel.DesktopSizePreset) string {
		switch p.Normalized() {
		case widgetmodel.DesktopSizeSmall:
			return tr("ui_desktop_widget_size_small")
		case widgetmodel.DesktopSizeLarge:
			return tr("ui_desktop_widget_size_large")
		case widgetmodel.DesktopSizeExtraLargeTall:
			return tr("ui_desktop_widget_size_xlarge_tall")
		default:
			return tr("ui_desktop_widget_size_medium")
		}
	}
	layerLabel := func(l widgetmodel.DesktopLayer) string {
		if l.Normalized() == widgetmodel.DesktopLayerTopmost {
			return tr("ui_desktop_widget_always_on_top")
		}
		return tr("ui_desktop_widget_layer_desktop")
	}

	var current plugin.WidgetCandidate
	for i, inst := range layout.Instances {
		var cand plugin.WidgetCandidate
		if n := slices.IndexFunc(catalog, func(d plugin.WidgetCandidate) bool { return d.PluginId == inst.PluginId && d.Id == inst.WidgetId }); n >= 0 {
			cand = catalog[n]
		}
		if i == selectedIdx {
			current = cand
		}
		source := appIconImageSource
		if !cand.PluginIcon.IsEmpty() {
			source = fromCoreImage(cand.PluginIcon)
		}
		name := string(cand.Name)
		if name == "" {
			name = inst.WidgetId
		}
		badges := []string{sizeLabel(inst.SizePreset), layerLabel(inst.Layer)}
		if inst.Locked {
			badges = append(badges, tr("ui_desktop_widget_locked"))
		}
		id := inst.Id
		props.DesktopItems = append(props.DesktopItems, view.WidgetManagerDesktopItem{
			ID:           id,
			Name:         name,
			Provider:     cand.PluginName,
			Badges:       badges,
			Icon:         a.imageForSurface(source, physicalImageSize(int(t.Scaled(32)), imageScale), t.Background),
			Selected:     i == selectedIdx,
			DuplicateTip: tr("ui_desktop_widget_duplicate"),
			RemoveTip:    tr("ui_desktop_widget_remove"),
			OnSelect:     func() { a.widgets.editingDesktop = id; invalidate() },
			OnDuplicate: func() {
				if a.desktopWidgets != nil {
					if err := a.desktopWidgets.Duplicate(id); err != nil {
						a.widgets.message = tr("ui_widget_save_failed")
					} else {
						a.widgets.message = ""
					}
					invalidate()
				}
			},
			OnRemove: func() {
				editDesktop(func(l *widgetmodel.DesktopLayout) { l.Remove(l.Index(id)) })
			},
		})
	}

	if selectedIdx >= 0 && selectedIdx < len(layout.Instances) {
		active := layout.Instances[selectedIdx]
		modify := func(update func(*widgetmodel.DesktopLayout, int)) bool {
			return editDesktop(func(l *widgetmodel.DesktopLayout) {
				if n := l.Index(active.Id); n >= 0 {
					update(l, n)
				}
			})
		}
		contentWidth := view.SettingsPageContentWidth(width)
		var rows []widget.Widget

		// Size preset selector.
		sizeField := &definition.PluginSettingValueSelect{
			Key: "desktop-size", Label: tr("ui_desktop_widget_size"),
			DefaultValue: string(widgetmodel.DesktopSizeSmall),
			Options: []definition.PluginSettingValueSelectOption{
				{Value: string(widgetmodel.DesktopSizeSmall), Label: tr("ui_desktop_widget_size_small")},
				{Value: string(widgetmodel.DesktopSizeMedium), Label: tr("ui_desktop_widget_size_medium")},
				{Value: string(widgetmodel.DesktopSizeLarge), Label: tr("ui_desktop_widget_size_large")},
				{Value: string(widgetmodel.DesktopSizeExtraLargeTall), Label: tr("ui_desktop_widget_size_xlarge_tall")},
			},
		}
		sizeRow := view.SettingRowProps{
			ID: "desktop-widget-size-" + active.Id, Title: sizeField.Label,
			Value: string(active.SizePreset.Normalized()), Width: contentWidth, Window: props.Window, Theme: t,
		}
		a.configureWidgetSelect(&sizeRow, sizeField, func(v string) bool {
			return modify(func(l *widgetmodel.DesktopLayout, n int) {
				l.Instances[n].SizePreset = widgetmodel.DesktopSizePreset(v)
			})
		})
		rows = append(rows, view.SettingRow(sizeRow))

		// Window layer selector.
		layerField := &definition.PluginSettingValueSelect{
			Key: "desktop-layer", Label: tr("ui_desktop_widget_layer"),
			DefaultValue: string(widgetmodel.DesktopLayerDesktop),
			Options: []definition.PluginSettingValueSelectOption{
				{Value: string(widgetmodel.DesktopLayerDesktop), Label: tr("ui_desktop_widget_layer_desktop")},
				{Value: string(widgetmodel.DesktopLayerTopmost), Label: tr("ui_desktop_widget_always_on_top")},
			},
		}
		layerRow := view.SettingRowProps{
			ID: "desktop-widget-layer-" + active.Id, Title: layerField.Label,
			Value: string(active.Layer.Normalized()), Width: contentWidth, Window: props.Window, Theme: t,
		}
		a.configureWidgetSelect(&layerRow, layerField, func(v string) bool {
			return modify(func(l *widgetmodel.DesktopLayout, n int) { l.Instances[n].Layer = widgetmodel.DesktopLayer(v) })
		})
		rows = append(rows, view.SettingRow(layerRow))

		// Lock position switch.
		rows = append(rows, view.SettingRow(view.SettingRowProps{
			ID: "desktop-widget-lock-" + active.Id, Kind: "bool",
			Title: tr("ui_desktop_widget_lock_position"), Value: strconv.FormatBool(active.Locked),
			Width: contentWidth, Theme: t,
			OnTap: func() {
				modify(func(l *widgetmodel.DesktopLayout, n int) { l.Instances[n].Locked = !l.Instances[n].Locked })
			},
		}))

		// Auto refresh switch (labeled explicitly for always-resident desktop widgets).
		if current.RefreshIntervalSeconds > 0 {
			rows = append(rows, view.SettingRow(view.SettingRowProps{
				ID: "desktop-widget-autorefresh-" + active.Id, Kind: "bool",
				Title:       tr("ui_desktop_widget_auto_refresh"),
				Description: fmt.Sprintf(tr("ui_widget_frequency"), current.RefreshIntervalSeconds),
				Value:       strconv.FormatBool(active.AutoRefresh), Width: contentWidth, Theme: t,
				OnTap: func() {
					modify(func(l *widgetmodel.DesktopLayout, n int) { l.Instances[n].AutoRefresh = !l.Instances[n].AutoRefresh })
				},
			}))
		}

		// Timed auto-page selector (omit on_open since desktop widgets stay visible continuously).
		if current.Template.SupportsPagination() {
			rows = append(rows, a.desktopAutoPageSettingRow(active.Instance, contentWidth, props.Window, t, tr, func(mode widgetmodel.AutoPage) bool {
				return modify(func(l *widgetmodel.DesktopLayout, n int) { l.Instances[n].AutoPage = mode })
			}))
		}

		// Plugin-declared instance settings.
		for _, def := range current.SettingDefinitions {
			key := def.Value.GetKey()
			value, ok := active.Settings[key]
			if !ok {
				value = def.Value.GetDefaultValue()
			}
			save := func(v string) bool {
				return modify(func(l *widgetmodel.DesktopLayout, n int) {
					if l.Instances[n].Settings == nil {
						l.Instances[n].Settings = map[string]string{}
					}
					l.Instances[n].Settings[key] = v
				})
			}
			row := view.SettingRowProps{ID: "desktop-widget-config-" + active.Id + "-" + key, Value: value, Width: contentWidth, Window: props.Window, Theme: t}
			switch f := def.Value.(type) {
			case *definition.PluginSettingValueTextBox:
				row.Title, row.Description, row.Kind = f.Label, f.Tooltip, "text"
				row.ControlWidth = component.SettingsChoiceControlWidth
				row.Editing.Text = value
				row.OnChanged = func(v string) {
					if v != value {
						save(v)
					}
				}
			case *definition.PluginSettingValueCheckBox:
				row.Title, row.Description, row.Kind = f.Label, f.Tooltip, "bool"
				row.OnTap = func() { save(strconv.FormatBool(value != "true")) }
			case *definition.PluginSettingValueSelect:
				row.Title, row.Description = f.Label, f.Tooltip
				a.configureWidgetSelect(&row, f, save)
			default:
				continue
			}
			rows = append(rows, view.SettingRow(row))
		}

		// Reset position button.
		rows = append(rows, component.WoxSettingField(component.SettingFieldProps{
			Label: tr("ui_desktop_widget_reset_position"), Width: contentWidth, Height: component.SettingsRowHeight, Gap: 28,
			Padding: widget.Insets{Left: 2, Right: 2, Bottom: 5}, Theme: t,
			Child: component.WoxButton(component.ButtonProps{
				ID: "desktop-widget-reset-pos-" + active.Id, Label: tr("ui_desktop_widget_reset_position"), Theme: t,
				OnTap: func() {
					if a.desktopWidgets != nil {
						if err := a.desktopWidgets.ResetPosition(active.Id); err != nil {
							a.widgets.message = tr("ui_widget_save_failed")
						} else {
							a.widgets.message = ""
						}
						invalidate()
						return
					}
					modify(func(l *widgetmodel.DesktopLayout, n int) { l.Instances[n].Position = nil })
				},
			}),
		}))

		props.Fields = rows
	}

	props.Message = a.widgets.message
	return view.WidgetManagerPage(props)
}

func (a *App) desktopAutoPageSettingRow(active widgetmodel.Instance, width float32, window *woxui.Window, theme component.ControlTheme, tr func(string) string, save func(widgetmodel.AutoPage) bool) widget.Widget {
	mode := active.AutoPage
	if !mode.Valid() || mode == widgetmodel.AutoPageOnOpen {
		mode = widgetmodel.AutoPageOff
	}
	field := &definition.PluginSettingValueSelect{
		Key: "desktop-auto-page", Label: tr("ui_widget_auto_page"),
		DefaultValue: string(widgetmodel.AutoPageOff),
		Options: []definition.PluginSettingValueSelectOption{
			{Value: string(widgetmodel.AutoPageOff), Label: tr("ui_widget_auto_page_off")},
			{Value: string(widgetmodel.AutoPage5s), Label: tr("ui_widget_auto_page_5s")},
			{Value: string(widgetmodel.AutoPage10s), Label: tr("ui_widget_auto_page_10s")},
			{Value: string(widgetmodel.AutoPage15s), Label: tr("ui_widget_auto_page_15s")},
			{Value: string(widgetmodel.AutoPage30s), Label: tr("ui_widget_auto_page_30s")},
		},
	}
	row := view.SettingRowProps{
		ID: "desktop-widget-auto-page-" + active.Id, Title: field.Label,
		Value: string(mode), Width: width, Window: window, Theme: theme,
	}
	a.configureWidgetSelect(&row, field, func(v string) bool {
		return save(widgetmodel.AutoPage(v))
	})
	return view.SettingRow(row)
}
