package launcher

import (
	"context"
	"fmt"
	"wox/common/icons"
	"wox/plugin"
	"wox/setting/definition"
	"wox/ui/launcher/component"
	"wox/ui/launcher/view"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/ui/woxview"
	"wox/util"
)

// Each modal owns one document and input queue. Background tasks belong to the plugin.
type pluginSettingPage struct {
	pluginID, key, title, document string
	index                          int
	size                           definition.WoxViewSettingSize
	sequence                       uint64
	cancel                         context.CancelFunc
	failed                         bool
	view                           *woxview.View
	events                         chan plugin.SettingPageEvent
}

// settingPageEntry shares the spacing and disabled state of ordinary settings.
func (c *pluginSettingsController) settingPageEntry(v formDefinitionValue, index int, width, labelWidth float32, t component.ControlTheme, disabled bool) widget.Widget {
	label := v.ActionLabel
	if label == "" {
		label = c.language.translate("i18n:plugin_file_open")
	}
	return view.FormButtonField(view.FormButtonFieldProps{
		ID: fmt.Sprintf("plugin-page-entry-%d", index), Label: v.Label, Description: v.Tooltip,
		ButtonID: fmt.Sprintf("plugin-settings-field-%d", index), ButtonLabel: label,
		Width: width, LabelWidth: labelWidth, Theme: t, Disabled: disabled,
		OnTap: func() { c.openSettingPage(index) }, OnOpenLink: c.openPluginSettingLink,
	})
}

// openSettingPage overlays the original form without changing its scroll target or submitting drafts.
func (c *pluginSettingsController) openSettingPage(index int) {
	form := c.Form()
	if form == nil || index < 0 || index >= len(form.definitions) || form.definitions[index].Type != "woxview" || c.PluginsStore() {
		return
	}
	v := form.definitions[index].Value
	if form.definitions[index].readOnly {
		return
	}
	c.closeSettingPage()
	c.stopHotkeyRecordingForDifferentField(&form.formFieldsState, index)
	ctx, cancel := context.WithCancel(c.lifecycleCtx)
	p := &pluginSettingPage{pluginID: form.pluginID, index: index, key: v.Key, title: v.Label, size: v.Size, cancel: cancel, events: make(chan plugin.SettingPageEvent, 64)}
	c.page = p
	c.settings.invalidateSettingsWindow()
	service, session := c.services, c.sessionID
	util.Go(ctx, "plugin setting page", func() {
		// Watch can race with closing the window. Always release a late subscription.
		stop := service.WatchPluginSettingPage(ctx, session, p.pluginID, p.key, func(frame plugin.SettingPageFrame) bool {
			if ctx.Err() != nil {
				return false
			}
			var tree *woxview.Tree
			if !frame.Failed {
				tree, _ = woxview.Parse([]byte(frame.Data))
			}
			accepted := false
			err := c.runOnUI("install setting page", func() {
				if c.page != p || ctx.Err() != nil {
					return
				}
				if tree == nil {
					p.failed = true
					cancel()
				} else {
					if p.document != "" && (p.document != frame.DocumentID || frame.Sequence <= p.sequence) {
						return
					}
					if p.view == nil {
						p.view = woxview.NewView()
					}
					p.view.SetTree(tree)
					p.document, p.sequence = frame.DocumentID, frame.Sequence
					accepted = true
				}
				c.settings.invalidateSettingsWindow()
			})
			return err == nil && accepted
		})
		defer stop()
		for {
			select {
			case <-ctx.Done():
				return
			case event := <-p.events:
				if ctx.Err() != nil {
					return
				}
				if err := service.DispatchPluginSettingPageEvent(ctx, session, p.pluginID, event); err != nil && ctx.Err() == nil {
					util.GetLogger().Warn(ctx, "setting page input rejected")
				}
			}
		}
	})
}

func (c *pluginSettingsController) closeSettingPage() {
	if c.page != nil {
		c.page.cancel()
		c.page = nil
	}
}

func (c *pluginSettingsController) dismissSettingDialog() {
	c.closeSettingPage()
	c.settings.invalidateSettingsWindow()
}

// buildSettingDialog keeps the header fixed. ScrollView measures its actual children
// in the same layout pass, so editor state and progress updates can resize the body.
func (c *pluginSettingsController) buildSettingDialog(t component.ControlTheme, width, height, scale float32) widget.Widget {
	p := c.page
	tr := c.language.translate
	preferred := float32(640)
	switch p.size {
	case definition.WoxViewSettingSmall:
		preferred = 440
	case definition.WoxViewSettingLarge:
		preferred = 880
	}
	// Window bounds are logical units. Only the WoxView renderer needs the display scale.
	panel := max(float32(1), min(preferred, width-40))
	padding, gap, headerHeight := t.Scaled(20), t.Scaled(12), t.Scaled(32)
	inner := max(float32(1), panel-2*padding)
	bodyLimit := max(float32(1), height*0.85-2*padding-gap-headerHeight)
	header := widget.Flex{Axis: widget.Horizontal, CrossAxisAlignment: widget.CrossAxisCenter, Gap: gap, Children: []widget.Widget{
		widget.Expanded{Child: widget.TextBlock{Value: p.title, MaxLines: 1, HardEllipsis: true, Color: t.Text, Style: ui.TextStyle{Size: t.Scaled(18), Weight: ui.FontWeightSemibold}}},
		component.WoxIconButton(component.IconButtonProps{
			ID: "plugin-page-close", Label: tr("i18n:ui_close"), Icon: component.IconGlyph(icons.ControlClose, t.Scaled(16), t.TextSecondary),
			Width: headerHeight, Height: headerHeight, Radius: t.Scaled(6), HoverBackground: t.Hover, FocusRingColor: t.Focus, OnTap: c.dismissSettingDialog,
		}),
	}}
	var body widget.Widget
	switch {
	case p.failed:
		body = widget.Flex{Axis: widget.Vertical, Gap: t.Scaled(component.SettingsContentGap), Children: []widget.Widget{
			widget.TextBlock{Value: tr("i18n:ui_plugin_setting_dialog_failed"), Width: inner, Color: t.TextSecondary},
			component.WoxButton(component.ButtonProps{ID: "plugin-page-retry", Label: tr("i18n:ui_preview_retry"), Theme: t, OnTap: func() { c.openSettingPage(p.index) }}),
		}}
	case p.view == nil:
		body = widget.TextBlock{Value: tr("i18n:ui_query_loading"), Width: inner, Color: t.TextSecondary}
	default:
		seq := p.sequence
		body = p.view.Build(woxview.BuildProps{Width: inner, DisplayScale: scale, Theme: t, Window: c.settings.settingsNativeWindow(), IDPrefix: "setting/" + p.document, Translate: tr,
			OnNodeEvent: func(e woxview.Event) {
				if c.page != p || seq != p.sequence || !p.view.HasHandler(e.Handler) {
					return
				}
				select {
				case p.events <- plugin.SettingPageEvent{DocumentID: p.document, Sequence: seq, Type: plugin.SettingPageInput, Handler: string(e.Handler), Args: e.Args, Key: e.Key}:
				default:
					util.GetLogger().Warn(c.lifecycleCtx, "setting page input queue full")
				}
			},
		})
	}
	return component.WoxDialog(component.DialogProps{
		ID: "plugin-page-" + p.key, Label: p.title, Width: panel, OverlayWidth: width, OverlayHeight: height,
		BackdropColor: ui.Color{A: 112}, Theme: t, Padding: widget.UniformInsets(padding),
		// Let focused controls cancel pending input first. onSettingsKey handles unconsumed Escape.
		Child: widget.Flex{Axis: widget.Vertical, Gap: gap, Children: []widget.Widget{
			widget.Container{Height: headerHeight, Width: inner, Child: header},
			widget.ScrollView{Key: "plugin-page-scroll", ID: "plugin-page-scroll", Width: inner, MaxHeight: bodyLimit, Child: body},
		}},
	})
}
