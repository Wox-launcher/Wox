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

// An explicit chart page or a single visible list item can supply the Enter target.
func (c widgetCard) primaryAction() string {
	if c.Snapshot == nil || len(c.Snapshot.Actions) == 0 {
		return ""
	}
	first, end := c.pages.Range()
	if c.declaration.Template == widgetmodel.Charts && first < len(c.Snapshot.ChartPages) {
		if action := c.Snapshot.ChartPages[first].ActionId; action != "" {
			return action
		}
	}
	if c.declaration.Template == widgetmodel.List && c.pages.Count() > 1 && end-first == 1 {
		if action := c.Snapshot.Items[first].ActionId; action != "" {
			return action
		}
	}
	return c.Snapshot.Actions[0].Id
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
			if tree, err := widgetview.ParseChart(&chart); err == nil {
				chartView = woxview.NewView()
				chartView.SetTree(tree)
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
	slots := make([]widget.Widget, 0, len(cards))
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
			a.widgets.focused = c.Id
			// A rapid click back on a card can complete a double-click across a
			// keyboard-opened panel. Dismiss that panel before running card actions.
			if !a.actions.hideActionPanel() {
				a.navigateWidgetCards(ui.KeyEnter)
			}
		}
		props.OnMenu = func(ui.Point) {
			a.widgets.focused = c.Id
			a.actions.openActionPanel(actionPanelPurposeWidget)
		}
		slots = append(slots, view.WidgetCard(props))
	}
	return widget.Container{Width: width, Height: height, Padding: widget.Insets{Left: gap, Right: gap, Top: gap, Bottom: gap}, Child: widget.Flex{Axis: widget.Horizontal, Gap: gap, Children: slots}}
}

// widgetCardProps shares the actual snapshot, artwork, charts and page geometry between windows.
func (a *App) widgetCardProps(c widgetCard, theme component.Theme, window *ui.Window, scale float32) view.WidgetCardProps {
	iconSurface := themeColorOver(theme.WidgetBackground, themeColorOver(theme.AppContentBackground, theme.Background))
	props := view.WidgetCardProps{Instance: c.Instance, Declaration: c.declaration, Theme: theme.Controls, Background: theme.WidgetBackground, Border: theme.WidgetBorder, Failed: c.failed,
		Unavailable: a.language.translate("i18n:ui_widget_unavailable"), Pages: c.pages, PageLabel: a.language.translate("i18n:ui_widget_page"),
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
