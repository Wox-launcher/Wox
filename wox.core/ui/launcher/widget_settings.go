package launcher

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"wox/common"
	widgetmodel "wox/common/widget"
	"wox/plugin"
	"wox/setting/definition"
	component "wox/ui/launcher/component"
	view "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	"wox/ui/widget"
)

func (w *widgetState) managerVisible(tab string) bool {
	return w.managing && tab == "general"
}

func (w *widgetState) openManager() {
	w.managing = true
	w.message = ""
}

// homepageWidgetSettingRow builds the widget enable switch and manager entry nested under Start Page.
func (a *App) homepageWidgetSettingRow(snapshot settingsSnapshot, width float32) widget.Widget {
	service := a.widgetService()
	if service == nil {
		return nil
	}
	t := snapshot.palette
	tr := func(key string) string { return a.language.translate("i18n:" + key) }
	invalidate := a.settingsWindow.invalidateSettingsWindow
	l := service.Layout()
	edit := func(fn func(*widgetmodel.Layout) error) {
		if err := service.Edit(fn); err != nil {
			a.widgets.message = tr("ui_widget_save_failed")
		} else {
			a.widgets.message = ""
		}
		invalidate()
	}
	manage := component.WoxButton(component.ButtonProps{
		ID: "widget-settings-manage", Label: tr("ui_widget_manage"), Theme: t,
		FontSize: component.ButtonFontSize, Height: t.Scaled(component.SettingsControlHeight),
		OnTap: func() {
			a.widgets.openManager()
			invalidate()
		},
	})
	enable := component.WoxSwitch(component.SwitchProps{
		ID: "widget-enable", Label: tr("ui_widget_enable"), Value: l.Enabled, Theme: t,
		OnChange: func(v bool) {
			edit(func(l *widgetmodel.Layout) error { l.Enabled = v; return nil })
		},
	})
	controls := widget.Flex{Axis: widget.Horizontal, CrossAxisAlignment: widget.CrossAxisCenter, Gap: t.Scaled(12), Children: []widget.Widget{manage, enable}}
	return component.WoxSettingField(component.SettingFieldProps{
		Label: tr("ui_widget_enable"), Description: tr("ui_widget_enable_tips"), Width: width,
		Child: controls, Theme: t,
	})
}

// widgetManagerData caches immutable deliveries so animation frames do not reread the catalog or parse charts.
type widgetManagerData struct {
	layout  widgetmodel.Layout
	catalog []plugin.WidgetCandidate
	cards   []widgetCard
}

// syncWidgetPreview owns the Settings subscription independently of launcher visibility.
func (a *App) syncWidgetPreview(visible bool) {
	if a.widgets.previewing == visible {
		return
	}
	service := a.widgetService()
	if service == nil {
		return
	}
	a.widgets.previewing = visible
	a.widgets.managerData = nil
	if !visible {
		service.ObservePreview(nil)
		return
	}
	service.ObservePreview(func() {
		_ = a.runOnUI("update widget editor preview", func() {
			if a.widgets.previewing {
				a.widgets.managerData = nil
				a.settingsWindow.invalidateSettingsWindow()
			}
		})
	})
}

func (a *App) widgetManagerData() *widgetManagerData {
	if cached := a.widgets.managerData; cached != nil {
		return cached
	}
	service := a.widgetService()
	data := &widgetManagerData{layout: service.Layout(), catalog: service.Catalog(a.lifecycleCtx)}
	for _, instance := range data.layout.Instances {
		card := widgetCard{Instance: instance, failed: true, declaration: widgetmodel.Declaration{Name: common.I18nString(instance.WidgetId)}}
		for _, candidate := range data.catalog {
			if candidate.PluginId == instance.PluginId && candidate.Id == instance.WidgetId {
				card.declaration = candidate.Declaration
				card.failed = service.Failed(instance.Id)
				card.prepareCharts()
				break
			}
		}
		data.cards = append(data.cards, card)
	}
	a.widgets.managerData = data
	return data
}

// widgetManagerPage resolves plugin assets for the Settings display and binds each edit to a stable instance ID.
func (a *App) widgetManagerPage(snapshot settingsSnapshot, width, height, imageScale float32) widget.Widget {
	service := a.widgetService()
	if service == nil {
		return widget.Container{}
	}
	data := a.widgetManagerData()
	l, catalog := data.layout, data.catalog
	t := snapshot.palette
	tr := func(key string) string { return a.language.translate("i18n:" + key) }
	invalidate := a.settingsWindow.invalidateSettingsWindow
	edit := func(update func(*widgetmodel.Layout)) bool {
		err := service.Edit(func(layout *widgetmodel.Layout) error { update(layout); return nil })
		a.widgets.managerData = nil
		a.widgets.message = ""
		if err != nil {
			a.widgets.message = tr("ui_widget_save_failed")
		}
		invalidate()
		return err == nil
	}
	profile := a.appearance.palette.v3
	previewTheme := glassPreviewTheme()
	if profile != nil {
		previewTheme = a.appearance.palette.componentTheme()
	}
	previewTheme.Controls.DensityScale = t.DensityScale
	var filter woxui.PaintFilter
	if previewTheme.DemoEffects != nil {
		filter = previewTheme.DemoEffects.DemoFilter("Homepage")
	}
	catalogCard := a.widgetCardProps(widgetCard{}, previewTheme, a.settingsWindow.settingsNativeWindow(), imageScale, nil, true)
	entry := func(d plugin.WidgetCandidate) view.WidgetManagerEntry {
		card := catalogCard
		card.Declaration = d.Declaration
		card.Instance.PluginId, card.Instance.WidgetId = d.PluginId, d.Id
		applyV3Card(profile, &card)
		source := appIconImageSource
		if !d.PluginIcon.IsEmpty() {
			source = fromCoreImage(d.PluginIcon)
		}
		return view.WidgetManagerEntry{Name: string(d.Name), Provider: d.PluginName, NameEn: d.NameEn, ProviderEn: d.PluginNameEn,
			Description: strings.TrimSpace(string(d.Description)),
			Card:        card, PreviewFilter: filter,
			Icon: a.imageForSurface(source, physicalImageSize(int(t.Scaled(32)), imageScale), t.Background)}
	}
	props := view.WidgetManagerProps{WindowInactive: a.settingsWindow.host != nil && !a.settingsWindow.host.WindowFocused(), Width: width, Height: height, Theme: t, Title: tr("ui_widget_title"), Back: tr("ui_back"),
		Window: a.settingsWindow.settingsNativeWindow(), SearchLabel: tr("ui_widget_search"), NoMatches: tr("ui_no_matches"), UsePinYin: snapshot.general.Data.UsePinYin,
		SearchIcon: a.imageForTint(settingControlIconSource("search"), &t.TextSecondary, physicalImageSize(18, imageScale)),
		Layout:     tr("ui_widget_layout"), Library: tr("ui_widget_library"), SettingsLabel: tr("ui_widget_settings"), Empty: tr("ui_widget_empty_layout"), Add: tr("ui_widget_add"),
		DesktopMode:      a.widgets.managingDesktop,
		HomepageTabLabel: tr("ui_desktop_widget_tab_homepage"),
		DesktopTabLabel:  tr("ui_desktop_widget_tab_desktop"),
		OnSelectMode: func(desktop bool) {
			a.widgets.managingDesktop = desktop
			a.widgets.message = ""
			invalidate()
		},
		Row: l, OnResize: func(divider, delta int) {
			edit(func(latest *widgetmodel.Layout) {
				if latest.SameCardWidths(l) {
					latest.MoveDivider(divider, delta)
				}
			})
		},
		WidthLabel: tr("ui_widget_width"), DropRemove: tr("ui_widget_drop_remove"), NewRow: tr("ui_widget_new_row"), Left: tr("ui_widget_left"), Right: tr("ui_widget_right"), Remove: tr("ui_widget_remove"), Message: a.widgets.message,
		LibraryLabels: view.WidgetLibraryLabels{
			FilterAll:     tr("ui_widget_filter_all"),
			FilterMetrics: tr("ui_widget_filter_metrics"),
			FilterList:    tr("ui_widget_filter_list"),
			FilterMedia:   tr("ui_widget_filter_media"),
			FilterStatus:  tr("ui_widget_filter_status"),
			Added:         tr("ui_widget_added"),
			AddedCount:    tr("ui_widget_added_count"),
		},
		OnBack: func() { a.widgets.managing = false; a.widgets.message = ""; invalidate() }}
	if a.widgets.managingDesktop {
		return a.desktopWidgetManagerPage(service, data.catalog, props, width, imageScale, t, tr, invalidate)
	}
	pinnedCounts := make(map[string]int, len(l.Instances))
	for _, inst := range l.Instances {
		pinnedCounts[inst.PluginId+"\x00"+inst.WidgetId]++
	}
	count := len(l.Instances)
	if count >= widgetmodel.MaxCards {
		props.LayoutSummary = fmt.Sprintf(tr("ui_widget_layout_full"), count)
		props.LibraryHint = tr("ui_widget_library_full_hint")
	} else {
		props.LayoutSummary = fmt.Sprintf(tr("ui_widget_layout_count"), count, widgetmodel.MaxCards)
	}
	for _, d := range catalog {
		item := entry(d)
		item.ID = "widget-settings-add-" + d.PluginId + "-" + d.Id
		item.AddedCount = pinnedCounts[d.PluginId+"\x00"+d.Id]
		add := func(target string, after, newRow bool) {
			id := newID()
			edit(func(l *widgetmodel.Layout) {
				values := map[string]string{}
				for _, f := range d.SettingDefinitions {
					values[f.Value.GetKey()] = f.Value.GetDefaultValue()
				}
				if !l.SameCardWidths(data.layout) {
					return
				}
				card := widgetmodel.Instance{
					Id: id, PluginId: d.PluginId, WidgetId: d.Id, Settings: values,
					Background: d.RefreshIntervalSeconds > 0,
				}
				var added bool
				if newRow {
					added = l.InsertNewRow(card)
				} else {
					added = l.Insert(card, target, after)
				}
				if added {
					a.widgets.editing = id
				}
			})
		}
		item.Place = func(target string, after bool) { add(target, after, false) }
		item.NewRow = func() { add("", false, true) }
		item.Activate = func() { item.Place("", false) }
		props.Available = append(props.Available, item)
	}
	index := l.Index(a.widgets.editing)
	if index < 0 && len(l.Instances) > 0 {
		index = 0
	}
	props.Selected = index
	props.PreviewTheme = previewTheme
	var current plugin.WidgetCandidate
	for i, c := range l.Instances {
		d := plugin.WidgetCandidate{}
		if n := slices.IndexFunc(catalog, func(d plugin.WidgetCandidate) bool { return d.PluginId == c.PluginId && d.Id == c.WidgetId }); n >= 0 {
			d = catalog[n]
		}
		if i == index {
			current = d
		}
		item := entry(d)
		if item.Name == "" {
			item.Name = c.WidgetId
		}
		item.ID = "widget-select-" + c.Id
		item.InstanceID = c.Id
		item.Card = a.widgetCardProps(data.cards[i], previewTheme, a.settingsWindow.settingsNativeWindow(), imageScale, profile, true)
		item.Place = func(target string, after bool) {
			edit(func(l *widgetmodel.Layout) {
				if l.SameCardWidths(data.layout) && l.Place(c.Id, target, after) {
					a.widgets.editing = c.Id
				}
			})
		}
		item.NewRow = func() {
			edit(func(l *widgetmodel.Layout) {
				if l.SameCardWidths(data.layout) && l.MoveToNewRow(c.Id) {
					a.widgets.editing = c.Id
				}
			})
		}
		item.Remove = func() { edit(func(l *widgetmodel.Layout) { l.Remove(l.Index(c.Id)) }) }
		item.Activate = func() { a.widgets.editing = c.Id; invalidate() }
		props.Pinned = append(props.Pinned, item)
	}
	if index >= 0 {
		active := l.Instances[index]
		modify := func(update func(*widgetmodel.Layout, int)) bool {
			return edit(func(l *widgetmodel.Layout) {
				if n := l.Index(active.Id); n >= 0 {
					update(l, n)
				}
			})
		}
		props.OnMove = func(delta int) {
			modify(func(l *widgetmodel.Layout, n int) { l.Move(n, n+delta) })
		}
		props.OnRemove = func() {
			modify(func(l *widgetmodel.Layout, n int) { l.Remove(n) })
		}
		width := view.SettingsPageContentWidth(width)
		var rows []widget.Widget
		if current.RefreshIntervalSeconds > 0 {
			rows = append(rows, view.SettingRow(view.SettingRowProps{
				ID: "widget-background-" + active.Id, Kind: "bool", Title: tr("ui_widget_background"), Description: fmt.Sprintf(tr("ui_widget_frequency"), current.RefreshIntervalSeconds),
				Width: width, Theme: t, Value: strconv.FormatBool(active.Background),
				OnTap: func() {
					modify(func(l *widgetmodel.Layout, n int) { l.Instances[n].Background = !l.Instances[n].Background })
				},
			}))
		}
		if current.Template.SupportsPagination() {
			rows = append(rows, a.widgetAutoPageSettingRow(active, width, props.Window, t, tr, func(mode widgetmodel.AutoPage) bool {
				return modify(func(l *widgetmodel.Layout, n int) { l.Instances[n].AutoPage = mode })
			}))
		}
		for _, def := range current.SettingDefinitions {
			key := def.Value.GetKey()
			value, ok := active.Settings[key]
			if !ok {
				value = def.Value.GetDefaultValue()
			}
			save := func(v string) bool {
				return modify(func(l *widgetmodel.Layout, n int) {
					if l.Instances[n].Settings == nil {
						l.Instances[n].Settings = map[string]string{}
					}
					l.Instances[n].Settings[key] = v
				})
			}
			row := view.SettingRowProps{ID: "widget-config-" + active.Id + "-" + key, Value: value, Width: width, Window: props.Window, Theme: t}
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
		props.Fields = rows
	}
	return view.WidgetManagerPage(props)
}

// widgetAutoPageSettingRow builds the single host-owned auto-page dropdown for paginated widget templates.
func (a *App) widgetAutoPageSettingRow(active widgetmodel.Instance, width float32, window *woxui.Window, theme component.ControlTheme, tr func(string) string, save func(widgetmodel.AutoPage) bool) widget.Widget {
	mode := active.AutoPage
	if !mode.Valid() {
		mode = widgetmodel.AutoPageOff
	}
	field := &definition.PluginSettingValueSelect{
		Key:          "auto-page",
		Label:        tr("ui_widget_auto_page"),
		Tooltip:      tr("ui_widget_auto_page_tips"),
		DefaultValue: string(widgetmodel.AutoPageOff),
		Options: []definition.PluginSettingValueSelectOption{
			{Value: string(widgetmodel.AutoPageOff), Label: tr("ui_widget_auto_page_off")},
			{Value: string(widgetmodel.AutoPageOnOpen), Label: tr("ui_widget_auto_page_on_open")},
			{Value: string(widgetmodel.AutoPage5s), Label: tr("ui_widget_auto_page_5s")},
			{Value: string(widgetmodel.AutoPage10s), Label: tr("ui_widget_auto_page_10s")},
			{Value: string(widgetmodel.AutoPage15s), Label: tr("ui_widget_auto_page_15s")},
			{Value: string(widgetmodel.AutoPage30s), Label: tr("ui_widget_auto_page_30s")},
		},
	}
	row := view.SettingRowProps{
		ID: "widget-auto-page-" + active.Id, Title: field.Label, Description: field.Tooltip,
		Value: string(mode), Width: width, Window: window, Theme: theme,
	}
	a.configureWidgetSelect(&row, field, func(v string) bool {
		return save(widgetmodel.AutoPage(v))
	})
	return view.SettingRow(row)
}

// configureWidgetSelect routes the standard settings picker to this instance's storage.
func (a *App) configureWidgetSelect(row *view.SettingRowProps, field *definition.PluginSettingValueSelect, save func(string) bool) {
	item := settingItem{key: row.ID, title: field.Label, value: row.Value, filterable: field.Filterable}
	var options []formOption
	var labels []string
	selected := []string{row.Value}
	if field.IsMulti {
		selected = strings.Split(row.Value, ",")
	}
	for _, option := range field.Options {
		item.choices = append(item.choices, settingChoice{value: option.Value, label: option.Label})
		options = append(options, formOption{Value: option.Value, IsSelectAll: option.IsSelectAll})
		if slices.Contains(selected, option.Value) {
			labels = append(labels, option.Label)
		}
	}
	if len(labels) > 0 {
		row.Value = strings.Join(labels, ", ")
	}
	row.Disabled = len(options) == 0
	row.OnTap = func() {
		anchor, _ := a.settingsWindow.host.BoundsForKey(view.SettingChoiceAnchorKey(item.key))
		picker := &settingChoicePickerState{item: item, anchor: anchor, multi: field.IsMulti}
		picker.onChoose = func(choice settingChoice) {
			value := choice.value
			if field.IsMulti {
				value = togglePluginMultiChoice(options, picker.item.value, value)
			}
			if value != picker.item.value && save(value) {
				picker.item.value = value
			}
		}
		a.generalSettings.EndEdit()
		a.generalSettings.SetChoicePicker(picker)
		a.updateSettingsTextInput(false)
		a.settingsWindow.invalidateSettingsWindow()
	}
}
