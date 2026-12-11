package launcher

import (
	"context"
	"slices"
	"strconv"
	"time"

	widgetmodel "wox/common/widget"
	"wox/plugin"
	"wox/setting"
	"wox/ui/contract"
	"wox/ui/launcher/component"
	"wox/ui/launcher/view"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/ui/widgetview"
	"wox/ui/woxview"
	"wox/util"
	"wox/util/diagnostic"
)

type widgetCard struct {
	layoutCount     int
	leftID, rightID string
	failed          bool
	widgetmodel.Instance
	declaration    widgetmodel.Declaration
	pluginSettings *plugin.QueryResultAction
	charts         []*woxview.View
	pages          widgetview.Pages
}

// pageActions resolves the selected item's commands before the card's own commands.
func (c widgetCard) pageActions() []string {
	if c.Snapshot == nil {
		return nil
	}
	first, end := c.pages.Range()
	if end-first == 1 {
		return c.Snapshot.ItemActions(c.declaration.Template, first)
	}
	return nil
}

func (c widgetCard) primaryAction() string {
	if ids := c.pageActions(); len(ids) > 0 {
		return ids[0]
	}
	if c.Snapshot == nil {
		return ""
	}
	if ids := c.Snapshot.CardActionIds; ids != nil {
		if len(ids) > 0 {
			return ids[0]
		}
		if media := c.Snapshot.Media; media != nil {
			return media.PlayPauseActionId
		}
		return ""
	}
	if len(c.Snapshot.Actions) > 0 {
		return c.Snapshot.Actions[0].Id
	}
	return ""
}

// widgetShortcutAction maps numbered positions, including read-only items, and media transport keys.
func (a *App) widgetShortcutAction(event ui.KeyEvent) (string, string) {
	if !a.showsHomepageWidgetRow() {
		return "", ""
	}
	number, err := strconv.Atoi(string(event.Key))
	if err == nil && len(event.Key) == 1 {
		if number == 0 {
			number = 10
		}
		across := queryPrimaryModifier() | ui.KeyModifierAlt
		if queryPrimaryModifier() == ui.KeyModifierControl {
			across = ui.KeyModifierControl | ui.KeyModifierShift
		}
		if event.Modifiers != queryPrimaryModifier() && event.Modifiers != across {
			return "", ""
		}
		for _, card := range a.widgets.cards {
			if card.Snapshot == nil || event.Modifiers != across && a.widgets.focused != card.Id {
				continue
			}
			start, end := card.pages.Range()
			if number <= end-start {
				ids := card.Snapshot.ItemActions(card.declaration.Template, start+number-1)
				if len(ids) > 0 {
					return card.Id, ids[0]
				}
				return "", ""
			}
			number -= end - start
		}
	} else if card := a.focusedWidgetCard(); card != nil && card.Snapshot != nil && card.Snapshot.Media != nil {
		m := card.Snapshot.Media
		switch {
		case event.Key == ui.KeySpace && event.Modifiers == 0, hotkeyMatches(primaryHotkey("p"), event):
			return card.Id, m.PlayPauseActionId
		case event.Key == ui.KeyArrowLeft && event.Modifiers == ui.KeyModifierAlt:
			return card.Id, m.PreviousActionId
		case event.Key == ui.KeyArrowRight && event.Modifiers == ui.KeyModifierAlt:
			return card.Id, m.NextActionId
		}
	}
	return "", ""
}

// Look up the instance in the latest delivery, including after a reorder or removal.
func (a *App) focusedWidgetCard() *widgetCard {
	if a.widgets.focused != "" && a.showsHomepageWidgetRow() {
		for i := range a.widgets.cards {
			if a.widgets.cards[i].Id == a.widgets.focused {
				return &a.widgets.cards[i]
			}
		}
	}
	return nil
}

// An asynchronous delivery may replace a track or remove the card while its panel is open.
func (a *App) reconcileWidgetCardActionPanel() {
	if a.actions.actionPanel && a.actions.actionPanelPurpose == actionPanelPurposeWidget {
		if a.focusedWidgetCard() == nil {
			a.actions.hideActionPanel()
		} else {
			a.actions.normalizeActionSelectionLocked()
		}
	}
}

type widgetState struct {
	dragScope   widget.DragScope
	drag        widget.DragFeedback
	observing   bool
	focused     string
	hovered     string
	cards       []widgetCard
	managing    bool
	editing     string
	message     string
	previewing  bool
	managerData *widgetManagerData
}

func (a *App) widgetService() contract.Widgets {
	if s, ok := a.services.(contract.WidgetServices); ok {
		return s.Widgets()
	}
	return nil
}

func (a *App) showsHomepageWidgetRow() bool {
	q := a.querySession.query
	return a.isPrimary && a.visible && !a.show.HideQueryBox && q.QueryType != "selection" && q.QueryText == "" && len(q.QueryScope.Plugins) == 0 && setting.NormalizeStartPage(a.show.StartPage) == setting.StartPageHomepage
}

// syncHomepageWidgetRow reports transitions only; typing and hiding release the visible refresh policy.
func (a *App) syncHomepageWidgetRow() {
	visible := a.showsHomepageWidgetRow()
	if visible == a.widgets.observing {
		return
	}
	s := a.widgetService()
	if s == nil {
		return
	}
	a.widgets.observing = visible
	a.widgets.focused = ""
	a.widgets.hovered = ""
	if !visible {
		a.widgets.cards = nil
		a.reconcileWidgetCardActionPanel()
		s.Observe(false, nil)
		return
	}
	a.readWidgetCards(s)
	s.Observe(true, func() {
		_ = a.runOnUI("update widgets on the homepage", func() {
			if !a.widgets.observing || a.isDestroyed() {
				return
			}
			a.readWidgetCards(s)
			if a.window != nil {
				_ = a.applyWindowBounds()
				_ = a.window.Invalidate()
			}
		})
	})
}

// readWidgetCards resolves installed declarations and prepares charts once per delivered snapshot.
func (a *App) readWidgetCards(s contract.Widgets) {
	defer a.reconcileWidgetCardActionPanel()
	l := s.Layout()
	previous := a.widgets.cards
	a.widgets.cards = nil
	if !l.Enabled || len(l.Instances) == 0 {
		a.widgets.focused = ""
		a.widgets.hovered = ""
		return
	}
	catalog := s.Catalog(a.lifecycleCtx)
	totalWidth := 0
	for _, c := range l.Instances {
		i := slices.IndexFunc(catalog, func(d plugin.WidgetCandidate) bool { return d.PluginId == c.PluginId && d.Id == c.WidgetId })
		if i < 0 {
			continue
		}
		card := widgetCard{failed: s.Failed(c.Id), Instance: c, declaration: catalog[i].Declaration, pluginSettings: catalog[i].PluginSettingsAction, layoutCount: len(l.Instances)}
		card.prepareCharts()
		totalWidth += c.Width
		if last := len(a.widgets.cards) - 1; last >= 0 {
			card.leftID = a.widgets.cards[last].Id
			a.widgets.cards[last].rightID = card.Id
		}
		a.widgets.cards = append(a.widgets.cards, card)
	}
	// An unavailable plugin's card occupies no space in the visible row.
	for i := range a.widgets.cards {
		card := &a.widgets.cards[i]
		first := 0
		for _, old := range previous {
			if old.Id == card.Id && old.declaration.Template == card.declaration.Template {
				first, _ = old.pages.Range()
				break
			}
		}
		card.pages = widgetview.Paginate(card.declaration.Template, card.Snapshot, card.Width*widgetmodel.RowColumns/max(1, totalWidth), first)
	}
	if !slices.ContainsFunc(a.widgets.cards, func(c widgetCard) bool { return c.Id == a.widgets.focused }) {
		a.widgets.focused = ""
	}
	if !slices.ContainsFunc(a.widgets.cards, func(c widgetCard) bool { return c.Id == a.widgets.hovered }) {
		a.widgets.hovered = ""
	}
}

// prepareCharts parses provider data once per delivery for either presentation surface.
func (card *widgetCard) prepareCharts() {
	if card.declaration.Template == widgetmodel.Charts && card.Snapshot != nil {
		charts := card.Snapshot.ChartItems()
		for _, chart := range charts[:min(len(charts), widgetmodel.MaxPageItems)] {
			var chartView *woxview.View
			if chart.Series == nil {
				if tree, err := widgetview.ParseChart(&chart); err == nil {
					chartView = woxview.NewView()
					chartView.SetTree(tree)
				}
			}
			card.charts = append(card.charts, chartView)
		}
	}
}

// selectWidgetCardPage changes only the visible instance's viewport. Keyboard and
// pointer navigation use the same cached snapshot, including at the first and last page.
func (a *App) selectWidgetCardPage(id string, index int) {
	for i := range a.widgets.cards {
		card := &a.widgets.cards[i]
		if card.Id == id {
			old := card.pages.Index
			card.pages.Select(index)
			if card.pages.Index == old && a.widgets.focused == id {
				return
			}
			a.widgets.focused = id
			_ = a.window.Invalidate()
			return
		}
	}
}

// Consume the paging chord even at a boundary so it cannot move the query caret.
func (a *App) onWidgetCardPageKey(event ui.KeyEvent) bool {
	if event.Modifiers != queryPrimaryModifier()|ui.KeyModifierShift || (event.Key != ui.KeyArrowUp && event.Key != ui.KeyArrowDown) || !a.showsHomepageWidgetRow() || a.widgets.focused == "" {
		return false
	}
	for _, card := range a.widgets.cards {
		if card.Id == a.widgets.focused {
			delta := 1
			if event.Key == ui.KeyArrowUp {
				delta = -1
			}
			a.selectWidgetCardPage(card.Id, card.pages.Index+delta)
			return true
		}
	}
	return false
}

const widgetCardRowInset = 6

func (a *App) widgetRowHeight() float32 {
	if !a.showsHomepageWidgetRow() || len(a.widgets.cards) == 0 {
		return 0
	}
	var height float32
	for _, card := range a.widgets.cards {
		height = max(height, view.WidgetCardHeight(card.declaration))
	}
	return a.appearance.densityMetrics.normalized().scaled(height + 2*widgetCardRowInset)
}

// navigateWidgetCards inserts the card strip between the first and last selectable results.
func (a *App) navigateWidgetCards(key ui.Key) bool {
	cards := a.widgets.cards
	if len(cards) == 0 || (key != ui.KeyArrowUp && key != ui.KeyArrowDown && key != ui.KeyArrowLeft && key != ui.KeyArrowRight && key != ui.KeyEnter) || !a.showsHomepageWidgetRow() {
		return false
	}
	focused := slices.IndexFunc(cards, func(c widgetCard) bool { return c.Id == a.widgets.focused })
	first, last := -1, -1
	for i, r := range a.resultList.results {
		if !r.IsGroup {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if focused < 0 {
		if !(key == ui.KeyArrowUp && (first < 0 || a.resultList.selected == first) || key == ui.KeyArrowDown && (last < 0 || a.resultList.selected == last)) {
			return false
		}
		a.widgets.focused = cards[0].Id
	} else {
		switch key {
		case ui.KeyArrowLeft:
			a.widgets.focused = cards[(focused+len(cards)-1)%len(cards)].Id
		case ui.KeyArrowRight:
			a.widgets.focused = cards[(focused+1)%len(cards)].Id
		case ui.KeyArrowUp, ui.KeyArrowDown:
			if first >= 0 {
				target := first
				if key == ui.KeyArrowUp {
					target = last
				}
				a.widgets.focused = ""
				a.selectResult(target)
			}
		case ui.KeyEnter:
			c := cards[focused]
			if action := c.primaryAction(); action != "" {
				a.runWidgetAction(c.Id, action)
			} else {
				a.widgetService().Refresh(widgetmodel.Manual, c.Id)
			}
		default:
			return false
		}
	}
	if a.window != nil {
		_ = a.window.Invalidate()
	}
	return true
}

func (a *App) runWidgetAction(id, action string) {
	s := a.widgetService()
	util.Go(a.lifecycleCtx, "run widget action", func() {
		ctx, cancel := context.WithTimeout(a.lifecycleCtx, 15*time.Second)
		defer cancel()
		if err := s.RunAction(ctx, id, action); err != nil {
			util.GetLogger().Warn(ctx, "widget action failed: "+diagnostic.ErrorKind(err))
		}
	})
}

func (a *App) widgetRow(snapshot viewSnapshot, width, height, scale float32) widget.Widget {
	launcherTheme := snapshot.palette.componentTheme()
	launcherTheme.Controls.DensityScale = snapshot.densityMetrics.normalized().scale
	cards := a.widgets.cards
	gap := launcherTheme.Controls.Scaled(widgetCardRowInset)
	total := 0
	for _, c := range cards {
		total += c.Width
	}
	strip := view.WidgetCardStripProps{Width: width - 2*gap, Height: height - 2*gap, Gap: gap,
		Scope: &a.widgets.dragScope, Drag: a.widgets.drag, OnDrag: func(drag widget.DragFeedback) {
			a.widgets.drag = drag
			_ = a.window.Invalidate()
		}}
	for _, c := range cards {
		w := (width - gap*float32(len(cards)+1)) * float32(c.Width) / float32(max(1, total))
		props := a.widgetCardProps(c, launcherTheme, a.window, scale)
		props.Width, props.Height = w, height-gap*2
		props.Selected, props.Hovered = a.widgets.focused == c.Id, a.widgets.hovered == c.Id
		props.HoverBackground, props.SelectedSubtitle = launcherTheme.ResultHoverColor(), launcherTheme.SelectedSubtitle
		props.OnHover = func(inside bool) {
			if inside && a.widgets.hovered != c.Id {
				a.widgets.hovered = c.Id
				_ = a.window.Invalidate()
			} else if !inside && a.widgets.hovered == c.Id {
				a.widgets.hovered = ""
				_ = a.window.Invalidate()
			}
		}
		props.OnPage = func(index int) { a.selectWidgetCardPage(c.Id, index) }
		props.OnScrollPage = func(step int) {
			// Wheel paging belongs to the card under the pointer; the keyboard selection stays put.
			for i := range a.widgets.cards {
				card := &a.widgets.cards[i]
				if card.Id == c.Id {
					card.pages.Select(card.pages.Index + step)
					a.reconcileWidgetCardActionPanel()
					_ = a.window.Invalidate()
					return
				}
			}
		}
		props.OnAction = func(action string) {
			if a.forms.form != nil {
				return
			}
			a.widgets.focused = c.Id
			_ = a.window.Invalidate()
			a.runWidgetAction(c.Id, action)
		}
		props.OnSelect = func() {
			if a.forms.form != nil {
				return
			}
			changed := a.widgets.focused != c.Id
			a.widgets.focused = c.Id
			if !a.actions.hideActionPanel() && changed {
				_ = a.window.Invalidate()
			}
		}
		props.OnActivate = func() {
			if a.forms.form != nil {
				return
			}
			a.widgets.focused = c.Id
			// A rapid click back on a card can complete a double-click across a
			// keyboard-opened panel. Dismiss that panel before running card actions.
			if !a.actions.hideActionPanel() {
				a.navigateWidgetCards(ui.KeyEnter)
			}
		}
		props.OnMenu = func(ui.Point) {
			if a.forms.form != nil {
				return
			}
			a.widgets.focused = c.Id
			a.actions.openActionPanel(actionPanelPurposeWidget)
		}
		strip.Cards = append(strip.Cards, view.WidgetStripCard{ID: c.Id, Width: w, Child: view.WidgetCard(props), Place: func(source string, after bool) {
			err := a.widgetService().Edit(func(layout *widgetmodel.Layout) error {
				layout.Place(source, c.Id, after)
				return nil
			})
			if err != nil {
				a.reportWidgetActionError("reorder", "ui_widget_save_failed", err)
			}
		}})
	}
	var row widget.Widget
	if len(strip.Cards) == 1 {
		row = strip.Cards[0].Child
	} else {
		row = view.WidgetCardStrip(strip)
	}
	return widget.Container{Width: width, Height: height, Padding: widget.UniformInsets(gap), Child: row}
}

// widgetCardProps shares the actual snapshot, artwork, charts and page geometry between windows.
func (a *App) widgetCardProps(c widgetCard, theme component.Theme, window *ui.Window, scale float32) view.WidgetCardProps {
	iconSurface := themeColorOver(theme.WidgetBackground, themeColorOver(theme.AppContentBackground, theme.Background))
	props := view.WidgetCardProps{Instance: c.Instance, Declaration: c.declaration, Theme: theme.Controls, Background: theme.WidgetBackground, Border: theme.WidgetBorder, Failed: c.failed,
		NoData: a.language.translate("i18n:ui_no_data"), Unavailable: a.language.translate("i18n:ui_widget_unavailable"), Pages: c.pages, PageLabel: a.language.translate("i18n:ui_widget_page"),
		TintedImage: func(src string, size float32, tint ui.Color) *ui.Image {
			source, ok := parsePreviewImage(src)
			if !ok {
				return nil
			}
			return a.imageForTint(source, &tint, physicalImageSize(int(size+.5), scale))
		},
		Image: func(src string, size float32) *ui.Image {
			source, ok := parsePreviewImage(src)
			if !ok {
				return nil
			}
			pixels := physicalImageSize(int(size+.5), scale)
			if iconSurface.A == 0 {
				return a.imageForTint(source, nil, pixels)
			}
			return a.imageForSurface(source, pixels, iconSurface)
		},
	}
	if len(c.charts) > 0 {
		props.Chart = func(index int, width, height float32) widget.Widget {
			if c.charts[index] == nil {
				return widget.Container{Width: width, Height: height}
			}
			return c.charts[index].Build(woxview.BuildProps{Width: width, Height: height, Theme: theme.Controls, Window: window, IDPrefix: "widget-" + c.Id + "-chart-" + strconv.Itoa(index)})
		}
	}
	return props
}
