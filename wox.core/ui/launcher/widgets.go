package launcher

import (
	"context"
	"iter"
	"slices"
	"strconv"
	"time"
	"wox/common"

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
	row, rowCardCount int
	rowLeft, rowRight float32 // Fractions of the row after excluding unavailable cards.
	leftID, rightID   string
	failed            bool
	widgetmodel.Instance
	declaration    widgetmodel.Declaration
	pluginSettings *plugin.QueryResultAction
	charts         []*woxview.View
	pages          widgetview.Pages
}

// selectedItemActions returns the visible selected item's actions on the current page.
func (c widgetCard) selectedItemActions(itemID string) []string {
	if c.Snapshot == nil || itemID == "" {
		return nil
	}
	first, end := c.pages.Range()
	for i := first; i < end; i++ {
		if c.Snapshot.ItemID(c.declaration.Template, i) == itemID {
			return c.Snapshot.ItemActions(c.declaration.Template, i)
		}
	}
	return nil
}

// pageActions resolves a lone visible item's commands before the card's own commands.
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

func (c widgetCard) primaryAction(selectedItemID string) string {
	if ids := c.selectedItemActions(selectedItemID); len(ids) > 0 {
		return ids[0]
	}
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

type widgetPageKey struct {
	instanceID string
	template   widgetmodel.Template
}

type widgetState struct {
	layout          widgetmodel.Layout
	homeScroll      *widget.ScrollController
	homeReveal      widget.Key
	dragScope       widget.DragScope
	drag            widget.DragFeedback
	observing       bool
	focused         string
	focusedItem     string
	hovered         string
	cards           []widgetCard
	cachedCharts    map[*widgetmodel.Snapshot][]*woxview.View
	firstItems      map[widgetPageKey]int
	autoPageShown   map[string]bool
	autoPageAdvance map[string]bool
	autoPageModes   map[string]widgetmodel.AutoPage
	autoPageNext    map[string]time.Time
	autoPageTimer   *time.Timer
	autoPageGen     uint64
	managing        bool
	managingDesktop bool
	editing         string
	editingDesktop  string
	message         string
	previewing      bool
	managerData     *widgetManagerData
}

// Keep only the first visible item of each paged card when releasing snapshots and chart views.
func (w *widgetState) releaseCards() {
	for _, card := range w.cards {
		if card.pages.Index > 0 {
			if w.firstItems == nil {
				w.firstItems = make(map[widgetPageKey]int)
			}
			w.firstItems[widgetPageKey{card.Id, card.declaration.Template}], _ = card.pages.Range()
		}
	}
	w.cards = nil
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
	a.widgets.homeScroll = nil
	a.widgets.homeReveal = ""
	a.widgets.focused = ""
	a.widgets.focusedItem = ""
	a.widgets.hovered = ""
	if !visible {
		a.recordOnOpenAutoPageShown()
		a.stopWidgetAutoPageTimer()
		a.widgets.releaseCards()
		a.widgets.layout = widgetmodel.Layout{}
		a.reconcileWidgetCardActionPanel()
		s.Observe(false, nil)
		return
	}
	a.readWidgetCards(s)
	a.advanceOnOpenWidgetPages()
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
	a.widgets.layout = l
	a.widgets.releaseCards()
	defer clear(a.widgets.firstItems)
	if !l.Enabled || len(l.Instances) == 0 {
		a.widgets.cachedCharts = nil
		a.widgets.focused = ""
		a.widgets.focusedItem = ""
		a.widgets.hovered = ""
		a.stopWidgetAutoPageTimer()
		return
	}
	catalog := s.Catalog(a.lifecycleCtx)
	var nextCharts map[*widgetmodel.Snapshot][]*woxview.View
	for index, c := range l.Instances {
		i := slices.IndexFunc(catalog, func(d plugin.WidgetCandidate) bool { return d.PluginId == c.PluginId && d.Id == c.WidgetId })
		if i < 0 {
			continue
		}
		row, start, end := l.RowAt(index)
		card := widgetCard{failed: s.Failed(c.Id), Instance: c, declaration: catalog[i].Declaration, pluginSettings: catalog[i].PluginSettingsAction,
			row: row, rowCardCount: end - start}
		if card.declaration.Template == widgetmodel.Charts && card.Snapshot != nil {
			// Published snapshots are immutable; reuse parsed chart trees while the launcher stays visible.
			if cached, ok := a.widgets.cachedCharts[card.Snapshot]; ok {
				card.charts = cached
			} else {
				card.prepareCharts()
			}
			if nextCharts == nil {
				nextCharts = make(map[*widgetmodel.Snapshot][]*woxview.View)
			}
			nextCharts[card.Snapshot] = card.charts
		}
		if last := len(a.widgets.cards) - 1; last >= 0 {
			card.leftID = a.widgets.cards[last].Id
			a.widgets.cards[last].rightID = card.Id
		}
		a.widgets.cards = append(a.widgets.cards, card)
	}
	a.widgets.cachedCharts = nextCharts
	// Unavailable plugins only release space to other cards in their own row.
	for row := range a.widgets.rows() {
		totalWidth := 0
		for _, card := range row {
			totalWidth += card.Width
		}
		columns := 0
		for i := range row {
			card := &row[i]
			card.rowLeft = float32(columns) / float32(max(1, totalWidth))
			columns += card.Width
			card.rowRight = float32(columns) / float32(max(1, totalWidth))
			first := a.widgets.firstItems[widgetPageKey{card.Id, card.declaration.Template}]
			card.pages = widgetview.Paginate(card.declaration.Template, card.Snapshot, card.Width*widgetmodel.RowColumns/max(1, totalWidth), first)
		}
	}
	if focusedIdx := slices.IndexFunc(a.widgets.cards, func(c widgetCard) bool { return c.Id == a.widgets.focused }); focusedIdx < 0 {
		a.widgets.focused = ""
		a.widgets.focusedItem = ""
	} else if a.widgets.focusedItem != "" && len(a.widgets.cards[focusedIdx].selectedItemActions(a.widgets.focusedItem)) == 0 {
		a.widgets.focusedItem = ""
	}
	if !slices.ContainsFunc(a.widgets.cards, func(c widgetCard) bool { return c.Id == a.widgets.hovered }) {
		a.widgets.hovered = ""
	}
	a.reconcileWidgetAutoPageSchedule()
}

func (a *App) setFocusedWidget(id string) bool {
	return a.setFocusedWidgetItem(id, "")
}

// setFocusedWidgetItem tracks either whole-card selection (itemID == "") or one item inside a card.
func (a *App) setFocusedWidgetItem(id, itemID string) bool {
	if id == "" {
		itemID = ""
	}
	if a.widgets.focused == id && a.widgets.focusedItem == itemID {
		return false
	}
	previous := a.widgets.focused
	a.widgets.focused = id
	a.widgets.focusedItem = itemID
	if previous != id {
		a.resetWidgetAutoPage(previous)
		a.resetWidgetAutoPage(id)
		a.syncWidgetAutoPageTimer()
	}
	return true
}

func (a *App) setHoveredWidget(id string) {
	if a.widgets.hovered == id {
		return
	}
	previous := a.widgets.hovered
	a.widgets.hovered = id
	a.resetWidgetAutoPage(previous)
	a.resetWidgetAutoPage(id)
	a.syncWidgetAutoPageTimer()
	invalidated := false
	if a.host != nil {
		for _, cardID := range []string{previous, id} {
			if cardID != "" && a.host.InvalidateKey(widget.Key("widget-card-"+cardID)) {
				invalidated = true
			}
		}
	}
	if !invalidated && a.window != nil {
		_ = a.window.Invalidate()
	}
}

// widgetCardAutoPagePaused stops a card from turning pages while the user is interacting with it or an overlay.
func (a *App) widgetCardAutoPagePaused(id string) bool {
	return a.widgets.hovered == id ||
		a.widgets.focused == id ||
		a.widgets.drag.SourceKey != "" ||
		a.actions.actionPanel ||
		a.forms.form != nil
}

// recordOnOpenAutoPageShown remembers multi-page on-open cards displayed during the current launcher show.
func (a *App) recordOnOpenAutoPageShown() {
	for _, card := range a.widgets.cards {
		if card.AutoPage == widgetmodel.AutoPageOnOpen && card.pages.Count() > 1 {
			if a.widgets.autoPageShown == nil {
				a.widgets.autoPageShown = make(map[string]bool)
			}
			a.widgets.autoPageShown[card.Id] = true
		}
	}
}

// prepareOnOpenAutoPageForNextShow promotes cards seen during this launcher session so only a real hide/reopen advances them.
func (a *App) prepareOnOpenAutoPageForNextShow() {
	if len(a.widgets.autoPageShown) == 0 {
		return
	}
	if a.widgets.autoPageAdvance == nil {
		a.widgets.autoPageAdvance = make(map[string]bool, len(a.widgets.autoPageShown))
	}
	for id := range a.widgets.autoPageShown {
		a.widgets.autoPageAdvance[id] = true
	}
	clear(a.widgets.autoPageShown)
}

func (a *App) advanceOnOpenWidgetPages() {
	if len(a.widgets.autoPageAdvance) == 0 {
		return
	}
	for i := range a.widgets.cards {
		card := &a.widgets.cards[i]
		if !a.widgets.autoPageAdvance[card.Id] {
			continue
		}
		delete(a.widgets.autoPageAdvance, card.Id)
		if card.AutoPage == widgetmodel.AutoPageOnOpen && card.pages.Count() > 1 {
			card.pages.Select((card.pages.Index + 1) % card.pages.Count())
		}
	}
}

func (a *App) stopWidgetAutoPageTimer() {
	if a.widgets.autoPageTimer != nil {
		a.widgets.autoPageTimer.Stop()
		a.widgets.autoPageTimer = nil
	}
	a.widgets.autoPageGen++
	clear(a.widgets.autoPageNext)
	clear(a.widgets.autoPageModes)
}

func (a *App) resetWidgetAutoPage(id string) {
	if id == "" || !a.widgets.observing {
		return
	}
	for _, card := range a.widgets.cards {
		if card.Id != id {
			continue
		}
		if interval := card.AutoPage.Interval(); interval > 0 && card.pages.Count() > 1 {
			if a.widgets.autoPageNext == nil {
				a.widgets.autoPageNext = make(map[string]time.Time)
			}
			a.widgets.autoPageNext[id] = time.Now().Add(interval)
		}
		return
	}
}

func (a *App) resetAllWidgetAutoPages() {
	if !a.widgets.observing {
		return
	}
	now := time.Now()
	for _, card := range a.widgets.cards {
		if interval := card.AutoPage.Interval(); interval > 0 && card.pages.Count() > 1 {
			if a.widgets.autoPageNext == nil {
				a.widgets.autoPageNext = make(map[string]time.Time)
			}
			a.widgets.autoPageNext[card.Id] = now.Add(interval)
		}
	}
	a.syncWidgetAutoPageTimer()
}

func (a *App) onWidgetAutoPagePauseChanged(paused bool) {
	if !a.widgets.observing {
		return
	}
	if paused {
		a.syncWidgetAutoPageTimer()
		return
	}
	a.resetAllWidgetAutoPages()
}

// reconcileWidgetAutoPageSchedule keeps existing deadlines across snapshot refreshes so data updates do not starve paging.
func (a *App) reconcileWidgetAutoPageSchedule() {
	if !a.widgets.observing || len(a.widgets.cards) == 0 {
		a.stopWidgetAutoPageTimer()
		return
	}
	now := time.Now()
	active := make(map[string]bool, len(a.widgets.cards))
	for _, card := range a.widgets.cards {
		if card.AutoPage != widgetmodel.AutoPageOnOpen {
			delete(a.widgets.autoPageShown, card.Id)
			delete(a.widgets.autoPageAdvance, card.Id)
		}
		interval := card.AutoPage.Interval()
		if interval <= 0 || card.pages.Count() <= 1 {
			continue
		}
		active[card.Id] = true
		if a.widgets.autoPageNext == nil {
			a.widgets.autoPageNext = make(map[string]time.Time)
		}
		if a.widgets.autoPageModes == nil {
			a.widgets.autoPageModes = make(map[string]widgetmodel.AutoPage)
		}
		if a.widgets.autoPageModes[card.Id] != card.AutoPage || a.widgets.autoPageNext[card.Id].IsZero() {
			a.widgets.autoPageNext[card.Id] = now.Add(interval)
		}
		a.widgets.autoPageModes[card.Id] = card.AutoPage
	}
	for id := range a.widgets.autoPageNext {
		if !active[id] {
			delete(a.widgets.autoPageNext, id)
		}
	}
	for id := range a.widgets.autoPageModes {
		if !active[id] {
			delete(a.widgets.autoPageModes, id)
		}
	}
	a.syncWidgetAutoPageTimer()
}

// syncWidgetAutoPageTimer arms one single-shot timer for the earliest unpaused card, leaving zero timers active when idle or hidden.
func (a *App) syncWidgetAutoPageTimer() {
	if a.widgets.autoPageTimer != nil {
		a.widgets.autoPageTimer.Stop()
		a.widgets.autoPageTimer = nil
	}
	a.widgets.autoPageGen++
	if !a.widgets.observing || a.isDestroyed() {
		return
	}
	var earliest time.Time
	for _, card := range a.widgets.cards {
		if card.AutoPage.Interval() <= 0 || card.pages.Count() <= 1 || a.widgetCardAutoPagePaused(card.Id) {
			continue
		}
		due := a.widgets.autoPageNext[card.Id]
		if due.IsZero() {
			continue
		}
		if earliest.IsZero() || due.Before(earliest) {
			earliest = due
		}
	}
	if earliest.IsZero() {
		return
	}
	delay := max(time.Duration(0), time.Until(earliest))
	gen := a.widgets.autoPageGen
	a.widgets.autoPageTimer = time.AfterFunc(delay, func() {
		_ = a.runOnUI("auto-page homepage widgets", func() {
			a.fireWidgetAutoPage(gen)
		})
	})
}

func (a *App) fireWidgetAutoPage(gen uint64) {
	if gen != a.widgets.autoPageGen || !a.widgets.observing || a.isDestroyed() {
		return
	}
	now := time.Now()
	changed := false
	for i := range a.widgets.cards {
		card := &a.widgets.cards[i]
		interval := card.AutoPage.Interval()
		if interval <= 0 || card.pages.Count() <= 1 {
			continue
		}
		if a.widgetCardAutoPagePaused(card.Id) {
			a.widgets.autoPageNext[card.Id] = now.Add(interval)
			continue
		}
		due := a.widgets.autoPageNext[card.Id]
		if due.IsZero() {
			a.widgets.autoPageNext[card.Id] = now.Add(interval)
			continue
		}
		if !now.Before(due) {
			card.pages.Select((card.pages.Index + 1) % card.pages.Count())
			a.widgets.autoPageNext[card.Id] = now.Add(interval)
			changed = true
		}
	}
	a.syncWidgetAutoPageTimer()
	if changed && a.window != nil {
		_ = a.window.Invalidate()
	}
}

// prepareCharts parses provider data once per delivery for either presentation surface.
func (card *widgetCard) prepareCharts() {
	if card.declaration.Template == widgetmodel.Charts && card.Snapshot != nil {
		charts := card.Snapshot.ChartItems()
		for _, chart := range charts {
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
			if card.pages.Index == old && a.widgets.focused == id && a.widgets.focusedItem == "" {
				return
			}
			a.setFocusedWidget(id)
			a.resetWidgetAutoPage(id)
			a.syncWidgetAutoPageTimer()
			a.reconcileWidgetCardActionPanel()
			if a.window != nil {
				// The panel lists page-dependent commands, so its height can change with the page.
				if a.actions.actionPanel && a.actions.actionPanelPurpose == actionPanelPurposeWidget {
					_ = a.applyWindowBounds()
				}
				_ = a.window.Invalidate()
			}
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

const widgetCardGap = 6

// The list supplies the gap above its first row. A standalone wall keeps the
// theme's bottom gutter between its last card and the toolbar.
func homepageWidgetPadding(palette uiPalette, show showAppParams, layout queryLayout, resultCount int) widget.Insets {
	padding := launcherListPadding(palette, show)
	if resultCount > 0 && !show.HideResults && layout.GridLayout == nil && launcherPreviewRatio(layout, false) > 0 {
		padding.Bottom = 0
	}
	return padding
}

// Group the available cards by their saved row even when a provider is missing.
func (w *widgetState) rows() iter.Seq[[]widgetCard] {
	return func(yield func([]widgetCard) bool) {
		for cards := w.cards; len(cards) > 0; {
			end := 1
			for end < len(cards) && cards[end].row == cards[0].row {
				end++
			}
			if !yield(cards[:end]) {
				return
			}
			cards = cards[end:]
		}
	}
}

// grid uses saved slots for hit testing, including unavailable instances when checking row capacity.
func (w *widgetState) grid(scale float32) view.WidgetCardGridProps {
	gap := widgetCardGap * scale
	grid := view.WidgetCardGridProps{Layout: w.layout, Drag: w.drag, Gap: gap, RowGap: gap, Cards: make(map[string]view.WidgetGridCard, len(w.cards))}
	for _, card := range w.cards {
		grid.Cards[card.Id] = view.WidgetGridCard{Height: view.WidgetCardHeight(card.declaration) * scale}
	}
	return grid
}

// The window and its widget area use the same height while rows exchange cards.
func (a *App) widgetRowHeight() float32 {
	if !a.showsHomepageWidgetRow() || len(a.widgets.cards) == 0 {
		return 0
	}
	scale := a.appearance.densityMetrics.normalized().scale
	padding := homepageWidgetPadding(a.appearance.palette, a.show, a.previews.selectedPreviewLayout(), len(a.resultList.results))
	if a.widgets.drag.SourceKey != "" {
		grid := a.widgets.grid(scale)
		return padding.Top + grid.Height() + padding.Bottom
	}
	var height float32
	for row := range a.widgets.rows() {
		if height > 0 {
			height += widgetCardGap * scale
		}
		var rowHeight float32
		for _, card := range row {
			rowHeight = max(rowHeight, view.WidgetCardHeight(card.declaration))
		}
		height += rowHeight * scale
	}
	return padding.Top + height + padding.Bottom
}

// Match the horizontal center of the focused card to the card covering it in the next row.
func (w *widgetState) verticalNeighbor(card widgetCard, delta int) string {
	center := (card.rowLeft + card.rowRight) / 2
	for row := card.row + delta; row >= 0 && row < widgetmodel.MaxRows; row += delta {
		for _, c := range w.cards {
			if c.row == row && c.rowRight > center {
				return c.Id
			}
		}
	}
	return ""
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
		targetFocus := cards[0].Id
		if key == ui.KeyArrowUp {
			for row := range a.widgets.rows() {
				targetFocus = row[0].Id
			}
		}
		a.setFocusedWidget(targetFocus)
	} else {
		switch key {
		case ui.KeyArrowLeft:
			a.setFocusedWidget(cards[(focused+len(cards)-1)%len(cards)].Id)
		case ui.KeyArrowRight:
			a.setFocusedWidget(cards[(focused+1)%len(cards)].Id)
		case ui.KeyArrowUp, ui.KeyArrowDown:
			delta := 1
			if key == ui.KeyArrowUp {
				delta = -1
			}
			if id := a.widgets.verticalNeighbor(cards[focused], delta); id != "" {
				a.setFocusedWidget(id)
			} else if first >= 0 {
				target := first
				if key == ui.KeyArrowUp {
					target = last
				}
				a.setFocusedWidget("")
				a.selectResult(target)
			}
		case ui.KeyEnter:
			c := cards[focused]
			if action := c.primaryAction(a.widgets.focusedItem); action != "" {
				a.runWidgetAction(c.Id, action)
			} else {
				a.widgetService().Refresh(widgetmodel.Manual, c.Id)
			}
		default:
			return false
		}
	}
	if a.widgets.focused != "" {
		a.widgets.homeReveal = widget.Key("widget-card-" + a.widgets.focused)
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

// Keep the saved hit targets stable while the preview slides between rows.
func (a *App) widgetRow(snapshot viewSnapshot, width, height, scale float32) (child widget.Widget) {
	if snapshot.palette.effects != nil {
		defer func() { child = snapshot.palette.scope("Homepage", child) }()
	}
	launcherTheme := snapshot.palette.componentTheme()
	launcherTheme.Controls.DensityScale = snapshot.densityMetrics.normalized().scale
	grid := a.widgets.grid(launcherTheme.Controls.DensityScale)
	padding := homepageWidgetPadding(snapshot.palette, snapshot.show, snapshot.layout, len(snapshot.results))
	grid.Width = max(0, width-padding.Left-padding.Right)
	if len(a.widgets.cards) > 1 {
		grid.Scope = &a.widgets.dragScope
	}
	grid.OnDrag = func(drag widget.DragFeedback) {
		previous := a.widgets.drag
		if a.window != nil && (previous.TargetKey != drag.TargetKey || previous.SourceKey != drag.SourceKey || previous.DropPosition != drag.DropPosition) {
			oldHeight := a.widgetRowHeight()
			a.widgets.drag = drag
			if oldHeight != a.widgetRowHeight() {
				_ = a.applyWindowBounds()
			}
		} else {
			a.widgets.drag = drag
		}
		if (previous.SourceKey != "") != (drag.SourceKey != "") {
			a.onWidgetAutoPagePauseChanged(drag.SourceKey != "")
		}
		_ = a.window.Invalidate()
	}
	saved := grid.Layout
	grid.Place = func(source, target string, after bool) {
		err := a.widgetService().Edit(func(layout *widgetmodel.Layout) error {
			if layout.SameCardWidths(saved) {
				layout.Place(source, target, after)
			}
			return nil
		})
		if err != nil {
			a.reportWidgetActionError("reorder", "ui_widget_save_failed", err)
		}
	}
	for _, c := range a.widgets.cards {
		props := a.widgetCardProps(c, launcherTheme, a.window, scale, snapshot.palette.v3, false)
		if props.Selected {
			props.SelectedItemID = a.widgets.focusedItem
		}
		props.HoverBackground, props.SelectedSubtitle = launcherTheme.ResultHoverColor(), launcherTheme.SelectedSubtitle
		props.OnHover = func(inside bool) {
			if inside && a.widgets.hovered != c.Id {
				a.setHoveredWidget(c.Id)
				if a.window != nil {
					_ = a.window.Invalidate()
				}
			} else if !inside && a.widgets.hovered == c.Id {
				a.setHoveredWidget("")
				if a.window != nil {
					_ = a.window.Invalidate()
				}
			}
		}
		props.OnPage = func(index int) { a.selectWidgetCardPage(c.Id, index) }
		props.OnScrollPage = func(step int) {
			// Wheel paging belongs to the card under the pointer; the keyboard selection stays put.
			for i := range a.widgets.cards {
				card := &a.widgets.cards[i]
				if card.Id == c.Id {
					card.pages.Select(card.pages.Index + step)
					if a.widgets.focused == c.Id && a.widgets.focusedItem != "" && len(card.selectedItemActions(a.widgets.focusedItem)) == 0 {
						a.widgets.focusedItem = ""
					}
					a.resetWidgetAutoPage(c.Id)
					a.syncWidgetAutoPageTimer()
					a.reconcileWidgetCardActionPanel()
					if a.window != nil {
						if a.actions.actionPanel && a.actions.actionPanelPurpose == actionPanelPurposeWidget {
							_ = a.applyWindowBounds()
						}
						_ = a.window.Invalidate()
					}
					return
				}
			}
		}
		props.OnAction = func(action string) {
			if a.forms.form != nil {
				return
			}
			a.setFocusedWidget(c.Id)
			if a.window != nil {
				_ = a.window.Invalidate()
			}
			a.runWidgetAction(c.Id, action)
		}
		props.OnSelect = func() {
			if a.forms.form != nil {
				return
			}
			changed := a.setFocusedWidget(c.Id)
			if !a.actions.hideActionPanel() && changed && a.window != nil {
				_ = a.window.Invalidate()
			}
		}
		props.OnActivate = func() {
			if a.forms.form != nil {
				return
			}
			a.setFocusedWidget(c.Id)
			// A rapid click back on a card can complete a double-click across a
			// keyboard-opened panel. Dismiss that panel before running card actions.
			if !a.actions.hideActionPanel() {
				a.navigateWidgetCards(ui.KeyEnter)
			}
		}
		props.OnSelectItem = func(itemID string) {
			if a.forms.form != nil {
				return
			}
			changed := a.setFocusedWidgetItem(c.Id, itemID)
			if !a.actions.hideActionPanel() && changed && a.window != nil {
				_ = a.window.Invalidate()
			}
		}
		props.OnActivateItem = func(itemID, action string) {
			if a.forms.form != nil {
				return
			}
			a.setFocusedWidgetItem(c.Id, itemID)
			if !a.actions.hideActionPanel() {
				if a.window != nil {
					_ = a.window.Invalidate()
				}
				a.runWidgetAction(c.Id, action)
			}
		}
		props.OnMenu = func(ui.Point) {
			if a.forms.form != nil {
				return
			}
			a.setFocusedWidget(c.Id)
			a.actions.openActionPanel(actionPanelPurposeWidget)
		}
		props.OnItemMenu = func(itemID string, _ ui.Point) {
			if a.forms.form != nil {
				return
			}
			a.setFocusedWidgetItem(c.Id, itemID)
			a.actions.openActionPanel(actionPanelPurposeWidget)
		}
		card := grid.Cards[c.Id]
		card.Build = func(width, height float32, columns int) widget.Widget {
			p := props
			p.Width, p.Height = width, height
			first, _ := c.pages.Range()
			p.Pages = widgetview.Paginate(c.declaration.Template, c.Snapshot, columns, first)
			return view.WidgetCard(p)
		}
		grid.Cards[c.Id] = card
	}
	return widget.Container{Width: width, Height: height, Padding: padding, Child: view.WidgetCardGrid(grid)}
}

// widgetCardProps shares the actual snapshot, artwork, charts and page geometry between windows.
func (a *App) widgetCardProps(c widgetCard, theme component.Theme, window *ui.Window, scale float32, profile *common.ThemeV3, preview bool) view.WidgetCardProps {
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
	props.Preview = preview
	if !preview && c.Id != "" {
		props.Selected, props.Hovered = a.widgets.focused == c.Id, a.widgets.hovered == c.Id
	}
	applyV3Card(profile, &props)
	if len(c.charts) > 0 {
		appearance, controls := props.ChartAppearance, props.Theme
		props.Chart = func(index int, width, height float32, onHover func(*woxview.ChartHover)) widget.Widget {
			if c.charts[index] == nil {
				return widget.Container{Width: width, Height: height}
			}
			return c.charts[index].Build(woxview.BuildProps{
				DisplayScale: scale,
				Width:        width, Height: height, Theme: controls, Window: window, ChartAppearance: appearance,
				IDPrefix:     "widget-" + c.Id + "-chart-" + strconv.Itoa(index),
				OnChartHover: onHover, SuppressChartTooltip: true,
			})
		}
	}
	return props
}
