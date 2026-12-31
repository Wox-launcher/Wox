package view

import (
	"fmt"
	"regexp"
	"strings"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

const formTableListRowHeight = float32(48)

const (
	formTableDefaultMaxHeight          = float32(300)
	formTableOperationWidth            = float32(96)
	formTableColumnSpacing             = float32(10)
	formTableCellInset                 = float32(12)
	formTableHorizontalMargin          = float32(5)
	formTableFlexibleColumnWidth       = float32(100)
	formTableRowFieldGap               = float32(10)
	formTableMarkdownDescriptionGap    = float32(4)
	formTableMarkdownDescriptionLine   = float32(15)
	formTableMarkdownDescriptionRunGap = float32(3)
	formTableHelpASCIIAdvance          = float32(7)
	formTableHelpWideAdvance           = float32(12)
)

var formTableMarkdownLinkPattern = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)

// FormTableColumn describes one visible inline table column.
type FormTableColumn struct {
	Key     string
	Label   string
	Tooltip string
	Width   float32
	// HeaderHint is opt-in. Editor tooltips can include long instructions and Markdown.
	HeaderHint string
	// Centered aligns the heading with short values or controls in this column.
	Centered bool
	// Secondary de-emphasizes supporting text while preserving disabled row styling.
	Secondary bool
}

// ContentWidth returns the usable width for a fixed-width column without a tooltip.
func (column FormTableColumn) ContentWidth() float32 {
	return max(float32(0), column.Width+formTableColumnSpacing-2*formTableCellInset)
}

// FormTableCellIcon describes one image and its hover text in an icon collection.
type FormTableCellIcon struct {
	Source  *woxui.Image
	Tooltip string
}

// FormTableCell contains one prepared inline table value.
type FormTableCell struct {
	Icons        []FormTableCellIcon
	IconOverflow int
	SearchText   string
	HotkeyLabels []string
	HoldPrefix   string
	Text         string
	// Tag labels this value without marking the row as disabled.
	Tag     string
	Tooltip string
	Icon    *woxui.Image
	// ResolveIcon defers icon lookup until LazyList materializes a visible row.
	ResolveIcon    func() *woxui.Image
	IconSize       float32
	IndicatorColor *woxui.Color
	Child          woxwidget.Widget
}

// FormTableRowAction describes a table-specific icon action around the standard edit/clone/delete cluster.
type FormTableRowAction struct {
	// Button supplies a complete compact control for actions with their own confirmation or progress state.
	Button  woxwidget.Widget
	ID      string
	Label   string
	Icon    *woxui.Image
	OnTap   func()
	OnHover func(bool, woxui.Rect)
}

// FormTableRow keeps display ordering tied to the source row used by the editor.
type FormTableRow struct {
	// MinHeight lets wrapped cells expand both the scrolling and pinned columns.
	MinHeight        float32
	Index            int
	ReadOnly         bool
	HideDeleteAction bool
	Cells            []FormTableCell
	// LeadingActions appear first in the operation column, before edit/clone/delete.
	LeadingActions []FormTableRowAction
	// TrailingActions appear after the standard mutating actions.
	TrailingActions []FormTableRowAction
	// Status is a quiet non-interactive label such as Disabled. The matching
	// checkbox stays in the row editor so the grid never looks toggleable.
	Status string
}

// FormTableFieldProps contains the full inline table presentation and actions.
type FormTableFieldProps struct {
	StateKey        string
	SearchColumnKey string
	UsePinYin       bool
	NoMatchesLabel  string
	ID              string
	Title           string
	Description     string
	Width           float32
	Height          float32
	LabelWidth      float32
	MaxHeight       int
	ExpandRows      bool // Size to all rows and leave vertical scrolling to the enclosing page.
	InlineTitle     bool
	ReadOnly        bool
	Invalid         bool
	Disabled        bool
	Columns         []FormTableColumn
	Rows            []FormTableRow
	SecondaryLabel  string
	HideEditAction  bool
	HideCloneAction bool
	HideAddAction   bool
	AddLabel        string
	AddButtonWidth  float32 // Optional alignment with adjacent actions. Zero keeps the intrinsic width.
	EditLabel       string
	CloneLabel      string
	DeleteLabel     string
	// ConfirmDeleteLabel describes the destructive second activation for assistive technology.
	ConfirmDeleteLabel string
	OperationLabel     string
	EmptyLabel         string
	// EmptyGridLabel keeps the column headings above a centered empty row when configured.
	EmptyGridLabel     string
	InfoIcon           *woxui.Image
	DemoIcon           *woxui.Image
	DemoKind           string
	SecondaryIcon      *woxui.Image
	AddIcon            *woxui.Image
	EditIcon           *woxui.Image
	CloneIcon          *woxui.Image
	DeleteIcon         *woxui.Image
	DisabledEditIcon   *woxui.Image
	DisabledCloneIcon  *woxui.Image
	DisabledDeleteIcon *woxui.Image
	EmptyIcon          *woxui.Image
	// HeaderWeight styles the field title above the table. Column titles stay
	// regular. Zero keeps regular body weight for plugin tables; Wox-owned
	// Settings tables pass FontWeightSemibold.
	HeaderWeight        woxui.FontWeight
	Theme               woxcomponent.ControlTheme
	OnSecondary         func()
	OnAdd               func()
	OnOpenRow           func(int)
	OnCloneRow          func(int)
	OnDeleteRow         func(int)
	OnTooltip           func(bool, string, woxui.Rect)
	OnDemoHover         func(string, bool, woxui.Rect)
	EnableSearch        bool
	SearchOpen          bool
	SearchQuery         string
	SearchFocused       bool
	SearchLabel         string
	SearchPlaceholder   string
	SearchIcon          *woxui.Image
	Window              *woxui.Window
	OnToggleSearch      func()
	OnSearchChanged     func(string)
	OnSearchSetValue    func(string) error
	OnSearchClear       func()
	OnSearchFocusChange func(bool)
	OnSearchKey         func(woxui.KeyEvent) bool
}

// FormTableFieldHeight returns the content height used by form scrolling and rendering.
func FormTableFieldHeight(inlineTitle bool, description string, rowCount, maximumHeight int) float32 {
	gridHeight := formTableGridHeight(rowCount, maximumHeight, woxcomponent.ControlTheme{})
	if inlineTitle {
		headerHeight := woxcomponent.SettingsControlHeight
		if description != "" {
			headerHeight = 20 + woxcomponent.SettingsDescriptionGap + 2*16
		}
		return headerHeight + woxcomponent.SettingsContentGap + gridHeight + woxcomponent.SettingsBlockGap
	}
	descriptionHeight := float32(0)
	if description != "" {
		descriptionHeight = 4 + 48
	}
	return 6 + 36 + 6 + gridHeight + descriptionHeight + 10
}

func formTableGridHeight(rowCount, maximumHeight int, theme woxcomponent.ControlTheme) float32 {
	if rowCount <= 0 {
		return 0
	}
	style := newTableSurfaceStyle(theme)
	bodyHeight := float32(rowCount) * style.rowHeight
	maximum := float32(maximumHeight)
	if maximum <= 0 {
		maximum = formTableDefaultMaxHeight
	}
	maximum = max(float32(120), maximum)
	// Reserve only complete rows at rest; pixel scrolling remains continuous.
	maximum = style.headerHeight + float32(int((maximum-style.headerHeight)/style.rowHeight))*style.rowHeight
	return min(maximum, style.headerHeight+bodyHeight)
}

// formTableRowExtents keeps the fixed-height fast path for ordinary grids.
func formTableRowExtents(props FormTableFieldProps, base float32) (float32, func(int) float32) {
	height := float32(len(props.Rows)) * base
	for _, row := range props.Rows {
		height += max(float32(0), row.MinHeight-base)
	}
	if height == float32(len(props.Rows))*base {
		return height, nil
	}
	return height, func(i int) float32 { return max(base, props.Rows[i].MinHeight) }
}

func formTableSurfaceHeight(props FormTableFieldProps) float32 {
	style := newTableSurfaceStyle(props.Theme)
	if len(props.Rows) > 0 {
		if props.ExpandRows {
			height, _ := formTableRowExtents(props, style.rowHeight)
			return style.headerHeight + height
		}
		return formTableGridHeight(len(props.Rows), props.MaxHeight, props.Theme)
	}
	if formTableShowsEmptyGrid(props) {
		return style.headerHeight + style.rowHeight
	}
	if formTableShowsEmptyCopy(props) {
		return woxcomponent.SettingsControlHeight
	}
	return 0
}

// formTableField builds the title, action, grid, and optional empty copy.
func formTableField(props FormTableFieldProps) woxwidget.Widget {
	gridHeight := formTableSurfaceHeight(props)
	if props.InlineTitle {
		children := make([]woxwidget.Widget, 0, 3)
		if props.Title != "" || props.Description != "" || props.SecondaryLabel != "" || !props.ReadOnly || formTableSearchVisible(props) {
			children = append(children, formTableInlineHeader(props, props.Width))
		}
		if formTableSearchVisible(props) && props.SearchOpen {
			children = append(children, formTableSearchField(props, props.Width))
		}
		children = appendFormTableSurface(children, props, props.Width, gridHeight)
		// Fixed-height grids in dialogs include the top inset in their measured height.
		padding := woxwidget.Insets{Top: 6}
		if props.Height <= 0 {
			padding = woxwidget.Insets{Bottom: props.Theme.Scaled(woxcomponent.SettingsBlockGap)}
		}
		return woxwidget.Container{Width: props.Width, Height: props.Height, Padding: padding, Child: woxwidget.Flex{
			Axis: woxwidget.Vertical, Gap: props.Theme.Scaled(woxcomponent.SettingsContentGap), Children: children,
		}}
	}

	labelWidth := props.LabelWidth
	if labelWidth <= 0 {
		labelWidth = 132
	}
	const labelGap = float32(12)
	fieldWidth := max(float32(0), props.Width-labelWidth-labelGap)
	tableChildren := []woxwidget.Widget{}
	if formTableSearchVisible(props) && props.SearchOpen {
		tableChildren = append(tableChildren, formTableSearchField(props, fieldWidth))
	}
	tableChildren = appendFormTableSurface(tableChildren, props, fieldWidth, gridHeight)
	if props.Description != "" {
		tableChildren = append(tableChildren, woxwidget.TextBlock{
			Value: props.Description, Width: min(fieldWidth, float32(620)), MaxLines: 3, MinLineHeight: props.Theme.Scaled(16),
			Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: props.Theme.TextSecondary,
		})
	}
	labelHeight := float32(0)
	if props.Height > 0 {
		labelHeight = max(float32(0), props.Height-16)
	}
	label := formFieldLabel(props.Title, labelWidth, labelHeight, 6, props.Theme, props.HeaderWeight)
	table := woxwidget.Flex{Axis: woxwidget.Vertical, Gap: props.Theme.Scaled(woxcomponent.SettingsDescriptionGap), Children: tableChildren}
	fieldChildren := []woxwidget.Widget{table}
	if !props.ReadOnly || formTableSearchVisible(props) {
		actions := woxwidget.Container{Width: fieldWidth, Height: 36, Child: woxwidget.Align{
			Width: fieldWidth, Height: 36, Horizontal: 1, Vertical: 0.5, Child: formTableToolbarActions(props),
		}}
		fieldChildren = append([]woxwidget.Widget{actions}, fieldChildren...)
	}
	field := woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 6, Children: fieldChildren}
	padding := woxwidget.Insets{Top: 6}
	if props.Height <= 0 {
		padding.Bottom = props.Theme.Scaled(woxcomponent.SettingsContentGap)
	}
	return woxwidget.Container{Width: props.Width, Height: props.Height, Padding: padding, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: labelGap, Children: []woxwidget.Widget{label, field}}}
}

func formTableInlineHeader(props FormTableFieldProps, width float32) woxwidget.Widget {
	hasActions := props.SecondaryLabel != "" || !props.ReadOnly || formTableSearchVisible(props)
	var title woxwidget.Widget = woxwidget.Text{Value: props.Title, Style: woxui.TextStyle{Size: props.Theme.Scaled(13), Weight: props.HeaderWeight}, Color: props.Theme.Text}
	if props.DemoKind != "" && props.DemoIcon != nil {
		title = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 6, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			title,
			woxwidget.Semantics{
				Key: woxwidget.Key("settings-demo-trigger-" + props.DemoKind), AutomationID: "settings-demo-" + props.DemoKind, Role: woxui.AccessibilityRoleButton, Label: props.Title,
				Actions: []woxui.AccessibilityAction{woxui.AccessibilityActionActivate},
				Child: woxwidget.Gesture{
					ID: "settings-demo-hover-" + props.DemoKind,
					OnHoverAt: func(inside bool, bounds woxui.Rect) {
						if props.OnDemoHover != nil {
							props.OnDemoHover(props.DemoKind, inside, bounds)
						}
					},
					Child: woxwidget.Image{Source: props.DemoIcon, Width: 18, Height: 18},
				},
			},
		}}
	}
	leftChildren := make([]woxwidget.Widget, 0, 2)
	if props.Title != "" || (props.DemoKind != "" && props.DemoIcon != nil) {
		leftChildren = append(leftChildren, woxwidget.Constrained{MinHeight: props.Theme.Scaled(20), Child: title})
	}
	if props.Description != "" {
		maxLines := 0
		if props.Height > 0 {
			maxLines = 2
		}
		leftChildren = append(leftChildren, woxwidget.TextBlock{
			Value: props.Description, MaxLines: maxLines, MinLineHeight: props.Theme.Scaled(16),
			Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: props.Theme.TextSecondary,
		})
	}
	children := []woxwidget.Widget{woxwidget.Expanded{Child: woxwidget.Container{Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: props.Theme.Scaled(woxcomponent.SettingsDescriptionGap), Children: leftChildren}}}}
	gap := float32(0)
	if hasActions {
		gap = 16
		// The actions row sizes to its own content. A fixed reserve was tuned for the
		// English labels, so every longer translation clipped the button's leading icon
		// and gap. Expanded already pins the group to the trailing edge, and WoxButton
		// owns the standard control height.
		children = append(children, formTableHeaderActions(props))
	}
	alignment := woxwidget.CrossAxisStart
	if props.Description == "" {
		alignment = woxwidget.CrossAxisCenter
	}
	return woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: gap, CrossAxisAlignment: alignment, Children: children}
}

// formTableHeaderActions keeps specialized secondary actions aligned with the
// table's standard Add control.
func formTableHeaderActions(props FormTableFieldProps) woxwidget.Widget {
	actions := make([]woxwidget.Widget, 0, 3)
	if formTableSearchVisible(props) {
		actions = append(actions, formTableSearchButton(props))
	}
	if props.SecondaryLabel != "" {
		actions = append(actions, woxcomponent.WoxButton(woxcomponent.ButtonProps{
			ID: props.ID + "-secondary", Label: props.SecondaryLabel, Icon: props.SecondaryIcon, IconSize: 15, IconGap: 5,
			FontSize: woxcomponent.ButtonFontSize, Height: props.Theme.Scaled(woxcomponent.SettingsControlHeight),
			Variant:  woxcomponent.ButtonSecondary,
			Disabled: props.Invalid || props.Disabled, OnTap: props.OnSecondary, Theme: props.Theme,
		}))
	}
	if !props.ReadOnly && !props.HideAddAction {
		actions = append(actions, formTableAddButton(props))
	}
	return woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 8, Children: actions}
}

func formTableToolbarActions(props FormTableFieldProps) woxwidget.Widget {
	actions := make([]woxwidget.Widget, 0, 2)
	if formTableSearchVisible(props) {
		actions = append(actions, formTableSearchButton(props))
	}
	if !props.ReadOnly && !props.HideAddAction {
		actions = append(actions, formTableAddButton(props))
	}
	return woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 8, Children: actions}
}

func formTableSearchButton(props FormTableFieldProps) woxwidget.Widget {
	hoverBackground := props.Theme.Text
	hoverBackground.A = uint8(float32(hoverBackground.A) * 0.1)
	label := props.SearchLabel
	return woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
		ID: props.ID + "-search", Label: label,
		Icon:  woxwidget.Image{Source: props.SearchIcon, Width: 16, Height: 16},
		Width: props.Theme.Scaled(woxcomponent.SettingsControlHeight), Height: props.Theme.Scaled(woxcomponent.SettingsControlHeight), Radius: 4,
		HoverBackground: hoverBackground, Selected: props.SearchOpen, SelectedBackground: hoverBackground,
		FocusRingColor: props.Theme.Focus, Disabled: props.Invalid || props.Disabled, OnTap: props.OnToggleSearch,
	})
}

func formTableSearchField(props FormTableFieldProps, width float32) woxwidget.Widget {
	placeholder := props.SearchPlaceholder
	if placeholder == "" {
		placeholder = props.SearchLabel
	}
	return woxcomponent.WoxSearchField(woxcomponent.SearchFieldProps{
		ID: props.ID + "-search-field", Label: placeholder, Width: width, Value: props.SearchQuery,
		Focused: props.SearchFocused, Autofocus: props.SearchOpen && props.SearchFocused,
		SearchIcon: props.SearchIcon, Window: props.Window, Theme: props.Theme,
		OnClear: props.OnSearchClear, OnKey: props.OnSearchKey,
		OnFocusChange: props.OnSearchFocusChange, OnChanged: props.OnSearchChanged, OnSetValue: props.OnSearchSetValue,
	})
}

func formTableAddButton(props FormTableFieldProps) woxwidget.Widget {
	return woxcomponent.WoxButton(woxcomponent.ButtonProps{
		ID: props.ID + "-add", Width: props.AddButtonWidth, Label: props.AddLabel, Icon: props.AddIcon, IconSize: 15, IconGap: 5,
		FontSize: woxcomponent.ButtonFontSize, Height: props.Theme.Scaled(woxcomponent.SettingsControlHeight),
		Variant:  woxcomponent.ButtonSecondary,
		Disabled: props.Invalid || props.Disabled, OnTap: props.OnAdd, Theme: props.Theme,
	})
}

type formTableGridProps struct {
	field  FormTableFieldProps
	width  float32
	height float32
}

type formTableGridState struct {
	horizontalHeader *woxwidget.ScrollController
	horizontalBody   *woxwidget.ScrollController
	verticalBody     *woxwidget.ScrollController
}

func newFormTableGridState() *formTableGridState {
	return &formTableGridState{
		horizontalHeader: woxwidget.NewScrollController(0),
		horizontalBody:   woxwidget.NewScrollController(0),
		verticalBody:     woxwidget.NewScrollController(0),
	}
}

// InitState creates the synchronized header, body, and vertical scroll positions.
func (s *formTableGridState) InitState(_ woxwidget.StateContext, _ any) {
	*s = *newFormTableGridState()
}

// DidUpdateWidget preserves table scroll positions while its rows and geometry update.
func (s *formTableGridState) DidUpdateWidget(_ woxwidget.StateContext, _, _ any) {}

// Build renders the table using retained scroll controllers.
func (s *formTableGridState) Build(_ woxwidget.StateContext, widget any) woxwidget.Widget {
	props := widget.(formTableGridProps)
	return buildFormTableGrid(props.field, props.width, props.height, s)
}

// Dispose releases no external resources; child scroll views detach themselves.
func (s *formTableGridState) Dispose() {}

func appendFormTableSurface(children []woxwidget.Widget, props FormTableFieldProps, width, height float32) []woxwidget.Widget {
	if surface := formTableSurface(props, width, height); surface != nil {
		return append(children, surface)
	}
	return children
}

// formTableSurface keeps populated lists in the shared grid. A bare empty list
// keeps only the field title, help, and Add control; search and invalid states
// still get a compact line.
func formTableSurface(props FormTableFieldProps, width, height float32) woxwidget.Widget {
	if len(props.Rows) == 0 && !formTableShowsEmptyGrid(props) {
		return formTableEmptyState(props, width, height)
	}
	return formTableGrid(props, width, height)
}

func formTableGrid(props FormTableFieldProps, width, height float32) woxwidget.Widget {
	return woxwidget.Stateful{
		Key: woxwidget.Key(props.ID + "-grid"), Type: (*formTableGridState)(nil),
		Widget: formTableGridProps{field: props, width: width, height: height},
		CreateState: func() woxwidget.State {
			return newFormTableGridState()
		},
	}
}

func buildFormTableGrid(props FormTableFieldProps, width, height float32, state *formTableGridState) woxwidget.Widget {
	if len(props.Rows) == 0 && !formTableShowsEmptyGrid(props) {
		return formTableEmptyState(props, width, height)
	}
	showsOperations := formTableShowsOperations(props)
	widths := formTableColumnWidthsForOperation(props.Columns, width, formTableOperationColumnWidth(props))
	operationWidth := min(width, widths[len(widths)-1])
	leftViewportWidth := max(float32(0), width-operationWidth)
	leftContentWidth := float32(0)
	for index := range props.Columns {
		leftContentWidth += widths[index]
	}
	// Extra viewport space goes to the flexible (zero-width) column when one
	// exists, otherwise the last data column. That keeps trailing switch or
	// action columns from absorbing leftover space.
	if leftover := leftViewportWidth - leftContentWidth; leftover > 0 {
		formTableExpandFlexibleColumn(props.Columns, widths, leftover)
		leftContentWidth = leftViewportWidth
	}
	headerCells := make([]woxwidget.Widget, 0, len(props.Columns))
	for index, column := range props.Columns {
		headerCells = append(headerCells, formTableHeaderCell(props, column, widths[index], index))
	}
	leftContentWidth = max(leftViewportWidth, leftContentWidth)
	leftHeader := woxwidget.Flex{Axis: woxwidget.Horizontal, Children: headerCells}
	var operationHeader woxwidget.Widget
	if showsOperations {
		operationHeader = formTableHeaderCell(props, FormTableColumn{Label: props.OperationLabel}, operationWidth, len(props.Columns))
	}
	style := newTableSurfaceStyle(props.Theme)
	bodyHeight := max(float32(0), height-style.headerHeight)
	headerChildren := []woxwidget.Widget{
		woxwidget.ScrollView{
			Key: woxwidget.Key(props.ID + "-columns-header"), ID: props.ID + "-columns-header", Width: leftViewportWidth, Height: style.headerHeight,
			ContentWidth: leftContentWidth, Horizontal: true, Controller: state.horizontalHeader, OnOffsetChanged: func(offset float32) {
				state.horizontalBody.JumpTo(offset)
			}, Child: leftHeader,
		},
	}
	if operationHeader != nil {
		headerChildren = append(headerChildren, operationHeader)
	}
	header := woxwidget.Flex{Axis: woxwidget.Horizontal, Children: headerChildren}
	if formTableShowsEmptyGrid(props) {
		body := woxwidget.Align{Width: width, Height: bodyHeight, Horizontal: 0.5, Vertical: 0.5, Child: woxwidget.Text{
			Value: props.EmptyGridLabel, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: props.Theme.TextSecondary,
		}}
		return formTableGridChrome(props, width, height, woxwidget.Flex{Axis: woxwidget.Vertical, Children: []woxwidget.Widget{header, body}})
	}
	contentHeight, extentAt := formTableRowExtents(props, style.rowHeight)
	columnWidths := widths[:len(props.Columns)]
	// Expanded tables sit inside an enclosing page scroll, so leave Viewport 0
	// to inherit that outer vertical viewport rather than a local scroll height.
	lazyViewport := bodyHeight
	if props.ExpandRows {
		lazyViewport = 0
	}
	dataRowsID := props.ID + "-data-rows"
	leftContent := woxwidget.LazyList{
		AutomationID: dataRowsID,
		Key:          woxwidget.Key(dataRowsID),
		Width:        leftContentWidth,
		Viewport:     lazyViewport,
		ItemCount:    len(props.Rows),
		ItemExtent:   style.rowHeight,
		ItemExtentAt: extentAt,
		ItemKey: func(index int) woxwidget.Key {
			return woxwidget.Key(fmt.Sprintf("%s-data-row-%d-%d", props.ID, index, props.Rows[index].Index))
		},
		ItemBuilder: func(index int) woxwidget.Widget {
			return formTableDataRowCells(props, props.Rows[index], columnWidths, leftContentWidth, index == len(props.Rows)-1)
		},
	}
	var operationContent woxwidget.Widget
	if showsOperations {
		operationContent = woxwidget.LazyList{
			Key:          woxwidget.Key(props.ID + "-operation-rows"),
			Width:        operationWidth,
			Viewport:     lazyViewport,
			ItemCount:    len(props.Rows),
			ItemExtent:   style.rowHeight,
			ItemExtentAt: extentAt,
			ItemKey: func(index int) woxwidget.Key {
				return woxwidget.Key(fmt.Sprintf("%s-op-row-%d-%d", props.ID, index, props.Rows[index].Index))
			},
			ItemBuilder: func(index int) woxwidget.Widget {
				return formTableOperationCell(props, props.Rows[index], operationWidth, index == len(props.Rows)-1)
			},
		}
	}
	bodyChildren := []woxwidget.Widget{
		woxwidget.ScrollView{
			Key: woxwidget.Key(props.ID + "-columns-body"), ID: props.ID + "-columns-body", Width: leftViewportWidth, Height: contentHeight,
			ContentWidth: leftContentWidth, Horizontal: true, Controller: state.horizontalBody, OnOffsetChanged: func(offset float32) {
				state.horizontalHeader.JumpTo(offset)
			}, Child: leftContent,
		},
	}
	if operationContent != nil {
		bodyChildren = append(bodyChildren, operationContent)
	}
	var body woxwidget.Widget = woxwidget.Flex{Axis: woxwidget.Horizontal, Children: bodyChildren}
	if !props.ExpandRows {
		body = woxcomponent.WoxScrollView(woxcomponent.ScrollViewProps{
			Key: woxwidget.Key(props.ID + "-rows"), Width: width, Height: bodyHeight,
			ContentHeight: contentHeight, Controller: state.verticalBody, Content: body, Theme: props.Theme, ThumbColor: props.Theme.Text,
		})
	}
	return formTableGridChrome(props, width, height, woxwidget.Flex{Axis: woxwidget.Vertical, Children: []woxwidget.Widget{header, body}})
}

// formTableColumnWidths preserves Flutter's declared widths and leaves overflow
// to the horizontally scrolling content area instead of shrinking every column.
func formTableColumnWidths(columns []FormTableColumn, tableWidth float32) []float32 {
	return formTableColumnWidthsWithOperation(columns, tableWidth, true)
}

// formTableColumnWidthsWithOperation lets read-only tables use the full surface without an empty action column.
func formTableColumnWidthsWithOperation(columns []FormTableColumn, tableWidth float32, includeOperation bool) []float32 {
	operationWidth := float32(0)
	if includeOperation {
		operationWidth = formTableOperationWidth
	}
	return formTableColumnWidthsForOperation(columns, tableWidth, operationWidth)
}

// formTableColumnWidthsForOperation keeps leftover space on data columns after the pinned action width.
func formTableColumnWidthsForOperation(columns []FormTableColumn, tableWidth, operationWidth float32) []float32 {
	widths := make([]float32, len(columns)+1)
	widths[len(widths)-1] = operationWidth
	zeroWidthColumns := 0
	totalDeclaredWidth := float32(0)
	for _, column := range columns {
		totalDeclaredWidth += column.Width + formTableColumnSpacing
		if column.Width == 0 {
			zeroWidthColumns++
		}
	}
	flexibleWidth := formTableFlexibleColumnWidth
	if zeroWidthColumns == 1 {
		availableWidth := tableWidth - totalDeclaredWidth - operationWidth
		if availableWidth > 0 {
			flexibleWidth = availableWidth
		}
	}

	for index, column := range columns {
		columnWidth := column.Width
		if columnWidth == 0 {
			columnWidth = flexibleWidth
		}
		widths[index] = columnWidth + formTableColumnSpacing
	}
	return widths
}

// formTableExpandFlexibleColumn gives leftover viewport space to the first
// undeclared-width column, or the last data column when every width is fixed.
func formTableExpandFlexibleColumn(columns []FormTableColumn, widths []float32, leftover float32) {
	if leftover <= 0 || len(columns) == 0 {
		return
	}
	expandIndex := len(columns) - 1
	for index, column := range columns {
		if column.Width == 0 {
			expandIndex = index
			break
		}
	}
	widths[expandIndex] += leftover
}

func formTableHeaderCell(props FormTableFieldProps, column FormTableColumn, width float32, index int) woxwidget.Widget {
	style := newTableSurfaceStyle(props.Theme)
	contentWidth := max(float32(0), width-2*formTableCellInset)
	label := woxwidget.TextBlock{
		Value: column.Label, Width: contentWidth, Centered: column.Centered || index == len(props.Columns), MinLineHeight: props.Theme.Scaled(18), MaxLines: 1, AlignmentY: 0.5,
		Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.TableHeaderFontSize), Weight: woxui.FontWeightRegular}, Color: style.headerText,
	}

	heading := woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: props.Theme.Scaled(5), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{label}}
	var content woxwidget.Widget = heading
	if column.HeaderHint != "" {
		id := fmt.Sprintf("%s-header-%d", props.ID, index)
		size := props.Theme.Scaled(14)
		if props.InfoIcon != nil && contentWidth > size+heading.Gap {
			label.Width -= size + heading.Gap
			label.ShrinkWrap = true
			heading.Children = []woxwidget.Widget{label, woxwidget.Image{Source: props.InfoIcon, Width: size, Height: size}}
		}
		content = woxcomponent.WoxTooltip(woxcomponent.TooltipProps{
			Key: woxwidget.Key(id), Message: column.HeaderHint, Theme: props.Theme, PreferAbove: true,
			Child: woxwidget.Semantics{AutomationID: id, Role: woxui.AccessibilityRoleText, Label: column.Label, Description: column.HeaderHint, Child: heading},
		})
	}
	return tableSurfaceCell(width, style.headerHeight, style, true, woxwidget.Insets{Left: formTableCellInset, Right: formTableCellInset}, woxwidget.Align{
		Width: contentWidth, Height: style.headerHeight, Vertical: 0.5, Child: content,
	})
}

func formTableShowsEmptyGrid(props FormTableFieldProps) bool {
	return len(props.Rows) == 0 && props.EmptyGridLabel != "" && !formTableShowsEmptyCopy(props)
}

func formTableShowsEmptyCopy(props FormTableFieldProps) bool {
	return props.Invalid || strings.TrimSpace(props.EmptyLabel) != ""
}

// formTableEmptyState is a compact line for search misses and invalid data.
// An unused list does not repeat the field help with a "nothing here" sentence.
func formTableEmptyState(props FormTableFieldProps, width, height float32) woxwidget.Widget {
	if !formTableShowsEmptyCopy(props) {
		return nil
	}
	label := props.EmptyLabel
	color := props.Theme.TextSecondary
	if props.Invalid {
		label = "Invalid table data"
		color = props.Theme.Error
	}
	return woxwidget.Align{Width: width, Height: height, Vertical: 0.5, Child: woxwidget.TextBlock{
		Value: label, Width: width, MaxLines: 1, MinLineHeight: props.Theme.Scaled(18),
		Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.TableEmptyFontSize)}, Color: color,
	}}
}

// formTableDataRowCells builds the horizontally scrolling portion of one row.
func formTableDataRowCells(props FormTableFieldProps, row FormTableRow, widths []float32, width float32, lastRow bool) woxwidget.Widget {
	cells := make([]woxwidget.Widget, 0, len(widths))
	for index := range props.Columns {
		cell := FormTableCell{}
		if index < len(row.Cells) {
			cell = row.Cells[index]
		}
		cells = append(cells, formTableDataCellAt(props, row, row.Index, index, cell, widths[index], lastRow))
	}
	return woxwidget.Container{Width: width, Height: max(row.MinHeight, props.Theme.Scaled(tableSurfaceRowHeight)), Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Children: cells}}
}

// formTableShowsOperations keeps the pinned action column when rows can be edited
// or when a specialized leading/trailing action still needs a home.
func formTableShowsOperations(props FormTableFieldProps) bool {
	if !props.ReadOnly {
		return true
	}
	for _, row := range props.Rows {
		if len(row.LeadingActions) > 0 || len(row.TrailingActions) > 0 {
			return true
		}
	}
	return false
}

// formTableOperationActionCount is the visible icon count used to size the pinned column.
func formTableOperationActionCount(props FormTableFieldProps, row FormTableRow) int {
	count := len(row.LeadingActions) + len(row.TrailingActions)
	if props.ReadOnly {
		return count
	}
	if !props.HideEditAction {
		count++
	}
	if !props.HideCloneAction {
		count++
	}
	if !row.HideDeleteAction {
		count++
	}
	return count
}

// formTableMaxOperationActionCount sizes the column from the busiest row, including empty editable tables.
func formTableMaxOperationActionCount(props FormTableFieldProps) int {
	maxCount := 0
	for _, row := range props.Rows {
		if count := formTableOperationActionCount(props, row); count > maxCount {
			maxCount = count
		}
	}
	if maxCount == 0 && !props.ReadOnly {
		maxCount = formTableOperationActionCount(props, FormTableRow{})
	}
	return maxCount
}

// formTableOperationColumnWidth sizes the pinned actions to the visible icon cluster.
// Read-only tables still keep the standard width so the Operation header remains readable.
func formTableOperationColumnWidth(props FormTableFieldProps) float32 {
	if !formTableShowsOperations(props) {
		return 0
	}
	count := formTableMaxOperationActionCount(props)
	if count <= 0 {
		return 0
	}
	inner := float32(count)*woxcomponent.SettingsCompactControlHeight + float32(max(count-1, 0))*4 + 8
	headerWidth := formTableOperationWidth
	if props.Window != nil && props.OperationLabel != "" {
		style := woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.TableHeaderFontSize), Weight: woxui.FontWeightRegular}
		if metrics, err := props.Window.MeasureText(props.OperationLabel, style); err == nil {
			headerWidth = max(headerWidth, metrics.Size.Width+24)
		}
	}
	return max(headerWidth, inner+formTableHorizontalMargin*2)
}

// formTableOperationCell builds the pinned action portion of one row.
func formTableOperationCell(props FormTableFieldProps, row FormTableRow, width float32, lastRow bool) woxwidget.Widget {
	style := newTableSurfaceStyle(props.Theme)
	style.rowHeight = max(style.rowHeight, row.MinHeight)
	actions := make([]woxwidget.Widget, 0, 3+len(row.LeadingActions)+len(row.TrailingActions))
	disabled := row.ReadOnly || props.Disabled
	for index, action := range row.LeadingActions {
		actions = append(actions, formTableRowActionButton(props, row, action, index, "leading"))
	}
	if !props.ReadOnly {
		if !props.HideEditAction {
			actions = append(actions, formTableIconButton(props, fmt.Sprintf("%s-row-%d-edit", props.ID, row.Index), props.EditLabel, formTableActionIcon(props.EditIcon, props.DisabledEditIcon, disabled), woxcomponent.EditGlyph(16, props.Theme.TextSecondary), disabled, func() {
				if props.OnOpenRow != nil {
					props.OnOpenRow(row.Index)
				}
			}))
		}
		if !props.HideCloneAction {
			actions = append(actions, formTableIconButton(props, fmt.Sprintf("%s-row-%d-clone", props.ID, row.Index), props.CloneLabel, formTableActionIcon(props.CloneIcon, props.DisabledCloneIcon, disabled), woxcomponent.CopyGlyph(16, props.Theme.TextSecondary), disabled, func() {
				if props.OnCloneRow != nil {
					props.OnCloneRow(row.Index)
				}
			}))
		}
		if !row.HideDeleteAction {
			actions = append(actions,
				formTableDeleteButton(props, fmt.Sprintf("%s-row-%d-delete", props.ID, row.Index), props.DeleteLabel, props.ConfirmDeleteLabel, formTableActionIcon(props.DeleteIcon, props.DisabledDeleteIcon, disabled), disabled, func() {
					if props.OnDeleteRow != nil {
						props.OnDeleteRow(row.Index)
					}
				}),
			)
		}
	}
	for index, action := range row.TrailingActions {
		actions = append(actions, formTableRowActionButton(props, row, action, index, "trailing"))
	}
	operation := woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 4, Children: actions}
	return tableSurfaceCell(width, style.rowHeight, style, !lastRow, woxwidget.Insets{Left: 4, Right: 4}, woxwidget.Align{Width: max(float32(0), width-8), Height: style.rowHeight, Horizontal: 0.5, Vertical: 0.5, Child: operation})
}

// formTableActionIcon uses the faded glyph on locked rows so disabled actions
// stay visible but quieter than the editable ones.
func formTableActionIcon(icon, disabledIcon *woxui.Image, disabled bool) *woxui.Image {
	if disabled && disabledIcon != nil {
		return disabledIcon
	}
	return icon
}

// formTableDeleteButton delegates the shared confirmation interaction to the component.
func formTableDeleteButton(props FormTableFieldProps, id, label, confirmLabel string, icon *woxui.Image, disabled bool, onDelete func()) woxwidget.Widget {
	if disabled {
		return formTableIconButton(props, id, label, icon, nil, true, onDelete)
	}
	if confirmLabel == "" {
		confirmLabel = label
	}
	return woxcomponent.WoxConfirmIconButton(woxcomponent.ConfirmIconButtonProps{ID: id, Label: label, ConfirmLabel: confirmLabel, Icon: icon, IdleIcon: woxcomponent.DeleteGlyph(16, props.Theme.TextSecondary), Theme: props.Theme, OnDelete: onDelete})
}

// formTableRowActionButton renders one specialized leading or trailing table action.
func formTableRowActionButton(props FormTableFieldProps, row FormTableRow, action FormTableRowAction, index int, kind string) woxwidget.Widget {
	if action.Button != nil {
		return action.Button
	}
	actionID := action.ID
	if actionID == "" {
		actionID = fmt.Sprintf("%s-%d", kind, index)
	}
	var idle woxwidget.Widget
	if action.Icon == nil {
		idle = woxcomponent.PlayArrowGlyph(16, props.Theme.TextSecondary)
	}
	return formTableIconButtonHover(props, fmt.Sprintf("%s-row-%d-%s", props.ID, row.Index, actionID), action.Label, action.Icon, idle, props.Disabled, action.OnTap, action.OnHover)
}

func formTableIconButton(props FormTableFieldProps, id, label string, icon *woxui.Image, idleIcon woxwidget.Widget, disabled bool, onTap func()) woxwidget.Widget {
	return formTableIconButtonHover(props, id, label, icon, idleIcon, disabled, onTap, nil)
}

// formTableIconButtonHover is the compact table action button with an optional tooltip hover.
func formTableIconButtonHover(props FormTableFieldProps, id, label string, icon *woxui.Image, idleIcon woxwidget.Widget, disabled bool, onTap func(), onHover func(bool, woxui.Rect)) woxwidget.Widget {
	if disabled {
		onTap = nil
		onHover = nil
	}
	if icon != nil || idleIcon != nil {
		hoverBackground := props.Theme.Text
		hoverBackground.A = uint8(float32(hoverBackground.A) * 0.1)
		if disabled {
			hoverBackground = woxui.Color{}
		}
		buttonIcon := idleIcon
		idle := woxwidget.Widget(nil)
		if icon != nil {
			buttonIcon = woxwidget.Image{Source: icon, Width: 16, Height: 16}
			idle = idleIcon
		}
		return woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
			ID: id, Label: label, Icon: buttonIcon, IdleIcon: idle, Width: woxcomponent.SettingsCompactControlHeight, Height: woxcomponent.SettingsCompactControlHeight, Radius: 4,
			HoverBackground: hoverBackground, FocusRingColor: props.Theme.Focus, Disabled: disabled, OnTap: onTap, OnHoverAt: onHover,
		})
	}
	theme := props.Theme
	theme.Text = props.Theme.TextSecondary
	return woxcomponent.WoxButton(woxcomponent.ButtonProps{
		ID: id, Label: label, Disabled: disabled,
		Variant: woxcomponent.ButtonText, FontSize: 10, OnTap: onTap, Theme: theme,
	})
}

func formTableDataCell(props FormTableFieldProps, cell FormTableCell, width float32) woxwidget.Widget {
	return formTableDataCellAt(props, FormTableRow{}, 0, 0, cell, width, false)
}

// formTableRowStatusIndex pins the Disabled label to the first identity cell.
func formTableRowStatusIndex(row FormTableRow) int {
	for index, cell := range row.Cells {
		if strings.TrimSpace(cell.Text) != "" {
			return index
		}
	}
	for index, cell := range row.Cells {
		if cell.Icon != nil || cell.ResolveIcon != nil || len(cell.Icons) > 0 {
			return index
		}
	}
	return 0
}

func formTableRowTextColor(props FormTableFieldProps, row FormTableRow) woxui.Color {
	if row.Status == "" {
		return props.Theme.Text
	}
	return formTableAlpha(props.Theme.Text, woxcomponent.DisabledContentAlpha)
}

func formTableStatusLabel(status string, theme woxcomponent.ControlTheme) woxwidget.Widget {
	return woxcomponent.WoxCompactTag(status, theme.TextSecondary, theme)
}

// formTableDataCellAt gives row-specific tooltip triggers stable table coordinates.
func formTableDataCellAt(props FormTableFieldProps, row FormTableRow, rowIndex, columnIndex int, cell FormTableCell, width float32, lastRow bool) woxwidget.Widget {
	style := newTableSurfaceStyle(props.Theme)
	style.rowHeight = max(style.rowHeight, row.MinHeight)
	contentWidth := max(float32(0), width-2*formTableCellInset)
	if cell.Tooltip != "" && props.InfoIcon != nil {
		contentWidth = max(float32(0), contentWidth-20)
	}
	textColor := formTableRowTextColor(props, row)
	column := FormTableColumn{}
	if columnIndex < len(props.Columns) {
		column = props.Columns[columnIndex]
	}
	if column.Secondary && row.Status == "" {
		textColor = props.Theme.TextSecondary
	}
	tag := cell.Tag
	if row.Status != "" && columnIndex == formTableRowStatusIndex(row) {
		tag = row.Status
	}
	showTag := tag != ""
	text := woxwidget.TextBlock{
		Centered: column.Centered, Value: cell.Text, Width: contentWidth, MinLineHeight: props.Theme.Scaled(18), MaxLines: 1, ShrinkWrap: cell.Tooltip != "" || showTag, AlignmentY: 0.5,
		Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.TableBodyFontSize)}, Color: textColor,
	}
	var content woxwidget.Widget = text
	cellIcon := cell.Icon
	if cellIcon == nil && cell.ResolveIcon != nil {
		cellIcon = cell.ResolveIcon()
	}
	if cell.Child != nil {
		content = cell.Child
	} else if len(cell.HotkeyLabels) > 0 {
		// Narrow columns must not clip the last key. Keep the spoken label and raw search value.
		theme := props.Theme
		theme.Text = textColor
		keys, keyWidth := woxcomponent.WoxSettingsHotkey(cell.HotkeyLabels, theme, props.Window)
		if cell.HoldPrefix == "" && !showTag && keyWidth <= contentWidth {
			content = keys
		} else {
			text.Value = strings.TrimSpace(cell.HoldPrefix + " " + woxcomponent.HotkeyDisplayText(cell.HotkeyLabels))
			content = text
		}
	} else if len(cell.Icons) > 0 {
		content = formTableCellIcons(props, rowIndex, columnIndex, cell)
	} else if cell.IndicatorColor != nil {
		content = woxwidget.Container{Width: 16, Height: 16, Radius: 8, Color: *cell.IndicatorColor}
	} else if cellIcon != nil {
		iconSize := cell.IconSize
		if iconSize <= 0 {
			iconSize = 16
		}
		children := []woxwidget.Widget{woxwidget.Image{Source: cellIcon, Width: iconSize, Height: iconSize}}
		if cell.Text != "" {
			children = append(children, woxwidget.TextBlock{Value: cell.Text, Width: max(float32(0), contentWidth-iconSize-8), MinLineHeight: props.Theme.Scaled(18), MaxLines: 1, ShrinkWrap: cell.Tooltip != "" || showTag, AlignmentY: 0.5, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.TableBodyFontSize)}, Color: textColor})
		}
		content = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 8, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: children}
	}
	if (column.Secondary || cell.Tag != "") && cell.Text != "" && cell.Tooltip == "" && cell.Child == nil {
		content = woxcomponent.WoxTooltip(woxcomponent.TooltipProps{
			Key: woxwidget.Key(fmt.Sprintf("%s-row-%d-cell-%d-full", props.ID, rowIndex, columnIndex)), Message: cell.Text, OnlyWhenTruncated: true, Theme: props.Theme, Child: content,
		})
	}
	if showTag {
		// Flexible keeps the tag immediately after the name. Expanded would
		// consume leftover cell width and pin the tag to the trailing edge.
		content = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 6, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			woxwidget.Flexible{Child: content},
			formTableStatusLabel(tag, props.Theme),
		}}
	}
	if cell.Tooltip != "" && props.InfoIcon != nil {
		content = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 5, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			content,
			woxwidget.Gesture{ID: fmt.Sprintf("%s-row-%d-cell-%d-tooltip", props.ID, rowIndex, columnIndex), OnHoverAt: func(inside bool, bounds woxui.Rect) {
				if props.OnTooltip != nil {
					props.OnTooltip(inside, cell.Tooltip, bounds)
				}
			}, Child: woxwidget.Image{Source: props.InfoIcon, Width: 14, Height: 14}},
		}}
	}
	// Settings tables compact long paths in the painted label. SearchText keeps
	// the full value so automation can assert the stored path, including the
	// empty-cell case when JSON used Path instead of path.
	value := cell.SearchText
	if strings.TrimSpace(value) == "" {
		value = cell.Text
	}
	if cell.Tag != "" {
		value += " " + cell.Tag
	}
	content = woxwidget.Semantics{
		AutomationID: fmt.Sprintf("%s-row-%d-cell-%d", props.ID, rowIndex, columnIndex),
		Role:         woxui.AccessibilityRoleText,
		Label:        cell.Text,
		Value:        value,
		Child:        content,
	}
	horizontal := float32(0)
	if column.Centered {
		horizontal = 0.5
	}
	// Clip the cell, then center inside it. A full-height Clip as Align's
	// child has the same size as the slot, so Vertical: 0.5 cannot move text.
	return tableSurfaceCell(width, style.rowHeight, style, !lastRow, woxwidget.Insets{Left: formTableCellInset, Right: formTableCellInset}, woxwidget.Clip{
		Width: contentWidth, Height: style.rowHeight, Child: woxwidget.Align{Width: contentWidth, Height: style.rowHeight, Horizontal: horizontal, Vertical: 0.5, Child: content},
	})
}

func formTableAlpha(color woxui.Color, alpha uint8) woxui.Color {
	color.A = alpha
	return color
}

// FormTableOverlayProps contains the prepared body rendered by the shared table editor.
type FormTableOverlayProps struct {
	Width       float32
	Height      float32
	PanelWidth  float32
	PanelHeight float32
	Title       string
	Subtitle    string
	RowEditor   bool
	Body        woxwidget.Widget
	Theme       woxcomponent.ControlTheme
}

// FormTableOverlay builds the modal table editor shell.
func FormTableOverlay(props FormTableOverlayProps) woxwidget.Widget {
	panelWidth := props.PanelWidth
	if panelWidth <= 0 {
		panelWidth = min(float32(760), props.Width-28)
	}
	panelWidth = max(float32(0), min(panelWidth, props.Width-28))
	panelHeight := props.PanelHeight
	if panelHeight <= 0 {
		panelHeight = min(float32(640), props.Height-28)
	}
	panelHeight = max(float32(0), min(panelHeight, props.Height-28))
	padding := woxwidget.UniformInsets(16)
	radius := float32(12)
	borderColor := woxui.Color{}
	borderWidth := float32(0)
	child := props.Body
	if props.RowEditor {
		padding = woxwidget.UniformInsets(24)
		radius = 20
		borderColor = formTableAlpha(props.Theme.TextSecondary, 104)
		borderWidth = 1
	} else {
		innerWidth := max(float32(0), panelWidth-32)
		header := woxwidget.Container{Width: innerWidth, Height: 52, Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 5, Children: []woxwidget.Widget{
			woxwidget.Text{Value: props.Title, Style: woxui.TextStyle{Size: props.Theme.Scaled(18), Weight: woxui.FontWeightSemibold}, Color: props.Theme.Text},
			woxwidget.Text{Value: props.Subtitle, Style: woxui.TextStyle{Size: props.Theme.Scaled(11)}, Color: props.Theme.TextSecondary},
		}}}
		child = woxwidget.Flex{Axis: woxwidget.Vertical, Children: []woxwidget.Widget{header, props.Body}}
	}
	return woxcomponent.WoxDialog(woxcomponent.DialogProps{
		ID: "form-table-dialog", Label: props.Title, Width: panelWidth, Height: panelHeight,
		OverlayWidth: props.Width, OverlayHeight: props.Height, BackdropID: "form-table-modal-shade", BackdropAlpha: 205,
		Padding: padding, Radius: radius, BorderColor: borderColor, BorderWidth: borderWidth, Theme: props.Theme, Child: child,
	})
}

// FormTableDeleteDialogProps contains the Flutter-aligned row deletion confirmation.
type FormTableDeleteDialogProps struct {
	Width       float32
	Height      float32
	Message     string
	CancelLabel string
	DeleteLabel string
	Theme       woxcomponent.ControlTheme
	OnCancel    func()
	OnDelete    func()
}

// FormTableDeleteDialog builds the compact confirmation shown before deleting one row.
func FormTableDeleteDialog(props FormTableDeleteDialogProps) woxwidget.Widget {
	panelWidth := min(float32(270), max(float32(0), props.Width-56))
	panelHeight := min(float32(116), max(float32(0), props.Height-56))
	innerWidth := max(float32(0), panelWidth-48)
	actions := settingsDialogActions(innerWidth, props.Theme,
		settingsDialogAction{ID: "form-table-delete-cancel", Label: props.CancelLabel, OnTap: props.OnCancel},
		settingsDialogAction{ID: "form-table-delete-confirm", Label: props.DeleteLabel, OnTap: props.OnDelete},
	)
	border := formTableAlpha(props.Theme.TextSecondary, 104)
	return woxcomponent.WoxDialog(woxcomponent.DialogProps{
		ID: "form-table-delete-dialog", Label: props.Message, Width: panelWidth, Height: panelHeight,
		OverlayWidth: props.Width, OverlayHeight: props.Height, BackdropID: "form-table-delete-backdrop", BackdropAlpha: 210,
		Radius: 20, Padding: woxwidget.Insets{Left: 24, Top: 20, Right: 24, Bottom: 22}, BorderColor: border, BorderWidth: 1,
		InitialFocus: "form-table-delete-cancel", OnEscape: props.OnCancel, Theme: props.Theme,
		Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 10, Children: []woxwidget.Widget{
			woxwidget.TextBlock{Value: props.Message, Width: innerWidth, MinLineHeight: props.Theme.Scaled(20), MaxLines: 1, Style: woxui.TextStyle{Size: props.Theme.Scaled(13)}, Color: props.Theme.Text},
			actions,
		}},
	})
}

// FormTableListProps contains the prepared rows and actions rendered by a table editor.
type FormTableListProps struct {
	Width       float32
	Height      float32
	Rows        []string
	Selected    int
	Status      string
	StatusError bool
	AddLabel    string
	DeleteLabel string
	CloseLabel  string
	CanAdd      bool
	CanEdit     bool
	CanDelete   bool
	Theme       woxcomponent.ControlTheme
	OnSelect    func(int)
	OnAdd       func()
	OnEdit      func()
	OnDelete    func()
	OnClose     func()
}

// FormTableList builds the row list and editor actions.
func FormTableList(props FormTableListProps) woxwidget.Widget {
	footerHeight := float32(54)
	statusHeight := float32(28)
	viewportHeight := max(float32(48), props.Height-footerHeight-statusHeight)
	rows := make([]woxwidget.Widget, 0, len(props.Rows))
	for index, value := range props.Rows {
		background := props.Theme.InputBackground
		foreground := props.Theme.Text
		if index == props.Selected {
			background = props.Theme.SelectionBackground
			foreground = props.Theme.SelectionText
		}
		rows = append(rows, woxwidget.Gesture{
			ID: fmt.Sprintf("form-table-row-%d", index),
			OnTap: func() {
				if props.OnSelect != nil {
					props.OnSelect(index)
				}
			},
			Child: woxwidget.Container{Width: props.Width, Height: formTableListRowHeight, Radius: 7, Color: background, Padding: woxwidget.Insets{Left: 12, Right: 10}, Child: woxwidget.Align{
				Width: max(float32(0), props.Width-22), Height: formTableListRowHeight, Vertical: 0.5, Child: woxwidget.Text{
					Value: value, Style: woxui.TextStyle{Size: props.Theme.Scaled(11), Weight: woxui.FontWeightSemibold}, Color: foreground,
				},
			}},
		})
	}
	var list woxwidget.Widget
	if len(rows) == 0 {
		list = woxwidget.Container{Width: props.Width, Height: viewportHeight, Radius: 8, Color: props.Theme.InputBackground, Padding: woxwidget.Insets{Left: 16, Top: 18}, Child: woxwidget.Text{
			Value: "No rows yet. Choose Add row to create one.", Style: woxui.TextStyle{Size: props.Theme.Scaled(12)}, Color: props.Theme.TextSecondary,
		}}
	} else {
		var keepVisible *woxwidget.ScrollRange
		if props.Selected >= 0 && props.Selected < len(rows) {
			start := float32(props.Selected) * formTableListRowHeight
			keepVisible = &woxwidget.ScrollRange{Start: start, End: start + formTableListRowHeight}
		}
		list = woxcomponent.WoxScrollView(woxcomponent.ScrollViewProps{
			Key: "form-table-list-scroll", Width: props.Width, Height: viewportHeight,
			KeepVisible: keepVisible,
			Content:     woxwidget.Flex{Axis: woxwidget.Vertical, Children: rows}, Theme: props.Theme, ThumbColor: props.Theme.Text,
		})
	}
	status := props.Status
	if status == "" {
		status = "↑↓ select · Enter edit · Delete remove · Ctrl+N add · Esc close"
	}
	statusColor := props.Theme.TextSecondary
	if props.StatusError {
		statusColor = props.Theme.Error
	}
	leftButtons := []woxwidget.Widget{
		formTableButton("form-table-add", props.AddLabel, props.CanAdd, false, props.OnAdd, props.Theme),
		formTableButton("form-table-edit", "Edit", props.CanEdit, false, props.OnEdit, props.Theme),
		formTableButton("form-table-delete", props.DeleteLabel, props.CanDelete, false, props.OnDelete, props.Theme),
	}
	return woxwidget.Flex{Axis: woxwidget.Vertical, Children: []woxwidget.Widget{
		list,
		woxwidget.Container{Width: props.Width, Height: statusHeight, Padding: woxwidget.Insets{Top: 8}, Child: woxwidget.Text{Value: status, Style: woxui.TextStyle{Size: props.Theme.Scaled(10)}, Color: statusColor}},
		woxwidget.Container{Width: props.Width, Height: footerHeight, Padding: woxwidget.Insets{Top: 8}, Child: woxwidget.Stack{Width: props.Width, Height: 38, Children: []woxwidget.StackChild{
			{Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 8, Children: leftButtons}},
			{AnchorRight: true, Right: 0, Child: formTableButton("form-table-close", props.CloseLabel, true, true, props.OnClose, props.Theme)},
		}}},
	}}
}

// FormTableRowFieldProps contains one Flutter-parity field in a table row editor.
type FormTableRowFieldProps struct {
	ID                  string
	Kind                string
	Label               string
	Description         string
	DescriptionMarkdown bool
	Error               string
	Value               string
	Detail              string
	HotkeyLabels        []string
	Placeholder         string
	RecordingStatus     string
	Width               float32
	Height              float32
	LabelWidth          float32
	State               woxui.TextEditingState
	Controller          *woxwidget.TextEditingController
	Focused             bool
	Recording           bool
	RecordingError      bool
	Hold                bool
	HoldPrefix          string
	Checked             bool
	Protected           bool
	MaxLines            int
	Image               *woxui.Image
	PlaceholderImage    *woxui.Image
	SelectIcon          *woxui.Image
	ImageEmoji          string
	EmojiLabel          string
	UploadLabel         string
	URLLabel            string
	OnURL               func()
	ClearLabel          string
	OnClear             func()
	OnClearHover        func(bool, woxui.Rect)
	BrowseLabel         string
	BrowseWidth         float32
	SelectLabel         string
	SelectWidth         float32
	EmojiIcon           *woxui.Image
	UploadIcon          *woxui.Image
	ActionIcon          *woxui.Image
	ActionLabel         string
	TrailingIcon        *woxui.Image
	TrailingLabel       string
	TrailingActionLabel string
	RichRuns            []woxcomponent.TextFieldRichRun
	AtomicTokens        []woxcomponent.TextFieldTokenRange
	Window              *woxui.Window
	Theme               woxcomponent.ControlTheme
	OnTap               func()
	OnFocusChange       func(bool)
	OnChoiceTap         func(woxui.Rect)
	OnTrailingTap       func(woxui.Rect)
	OnActionTap         func()
	OnActionHover       func(bool, woxui.Rect)
	OnFocus             func()
	OnChanged           func(string)
	OnSelectionChanged  func(woxui.TextSelection)
	OnDismissRun        func(start, end int) bool
	OnEditRun           func(start, end int) bool
	OnKey               func(woxui.KeyEvent) bool
	OnBrowse            func()
	OnEmoji             func()
	OnUpload            func()
	OnOpenLink          func(string)
}

// FormTableRowFieldHeight returns the compact split-row height used by Flutter's table editor.
func FormTableRowFieldHeight(kind, description string, maxLines int) float32 {
	return FormTableRowFieldHeightWithError(kind, description, "", maxLines)
}

// FormTableRowFieldHeightWithError includes inline validation text under a field.
func FormTableRowFieldHeightWithError(kind, description, errorMessage string, maxLines int) float32 {
	return FormTableRowFieldHeightFor(kind, description, errorMessage, maxLines, false, 0)
}

// FormTableRowFieldHeightFor sizes one row field, including wrapped markdown help text.
func FormTableRowFieldHeightFor(kind, description, errorMessage string, maxLines int, markdown bool, controlWidth float32) float32 {
	descriptionHeight := formTableRowDescriptionHeight(description, markdown, controlWidth)
	errorHeight := float32(0)
	if errorMessage != "" {
		if description != "" {
			errorHeight = 22
		} else {
			errorHeight = 20
		}
	}
	switch kind {
	case "label":
		return 34
	case "woxImage":
		return 88 + descriptionHeight + errorHeight
	case "checkbox":
		return 32 + descriptionHeight + errorHeight
	case "app":
		return 46 + descriptionHeight + errorHeight
	case "textbox", "password", "dirPath", "filePath":
		controlHeight := woxcomponent.SettingsControlHeight
		if maxLines > 1 {
			controlHeight = 14 + float32(min(maxLines, 8))*20
		}
		return controlHeight + 4 + descriptionHeight + errorHeight
	default:
		return woxcomponent.SettingsControlHeight + 4 + descriptionHeight + errorHeight
	}
}

// formTableRowDescriptionHeight sizes help text for both explicit newlines and wrapped long lines.
func formTableRowDescriptionHeight(description string, markdown bool, controlWidth float32) float32 {
	if description == "" {
		return 0
	}
	if !markdown {
		return float32(formTableEstimateWrappedLines(description, controlWidth))*18 + 4
	}
	plain := formTableMarkdownPlainText(description)
	paragraphs := strings.Split(plain, "\n\n")
	height := float32(0)
	for index, paragraph := range paragraphs {
		if index > 0 {
			height += formTableMarkdownDescriptionGap
		}
		lines := formTableEstimateWrappedLines(strings.TrimSpace(paragraph), controlWidth)
		height += float32(lines)*formTableMarkdownDescriptionLine + float32(max(0, lines-1))*formTableMarkdownDescriptionRunGap
	}
	// Keep the same trailing slack plain TextBlock descriptions reserve under the control gap.
	return height + 4
}

// formTableMarkdownPlainText keeps link labels so wrap estimates match the rendered tip.
func formTableMarkdownPlainText(value string) string {
	return formTableMarkdownLinkPattern.ReplaceAllString(value, "$1")
}

// formTableEstimateWrappedLines approximates help-text wrapping without a native measurer.
// ASCII stays on the previous 7-unit advance so English markdown heights do not jump;
// wider CJK glyphs use the 12 help-text size so long Chinese tips get enough lines.
func formTableEstimateWrappedLines(value string, width float32) int {
	if value == "" {
		return 1
	}
	if width <= 0 {
		return strings.Count(value, "\n") + 1
	}
	lines := 0
	for _, paragraph := range strings.Split(value, "\n") {
		if strings.TrimSpace(paragraph) == "" {
			lines++
			continue
		}
		current := float32(0)
		lines++
		for _, word := range strings.Fields(paragraph) {
			need := formTableEstimateTextWidth(word)
			if current == 0 {
				current = need
			} else if current+formTableHelpASCIIAdvance+need <= width {
				current += formTableHelpASCIIAdvance + need
				continue
			} else {
				lines++
				current = need
			}
			for current > width {
				lines++
				current -= width
			}
		}
	}
	return max(1, lines)
}

// formTableEstimateTextWidth sums the same advance units used to wrap help text.
func formTableEstimateTextWidth(value string) float32 {
	width := float32(0)
	for _, r := range value {
		width += formTableHelpRuneAdvance(r)
	}
	return width
}

// formTableHelpRuneAdvance keeps Latin text on the old 7-unit grid and gives CJK
// the 12-unit help font size so wrapped Chinese descriptions are not under-counted.
func formTableHelpRuneAdvance(r rune) float32 {
	if r <= 0x7F {
		return formTableHelpASCIIAdvance
	}
	return formTableHelpWideAdvance
}

// FormTableRowDescription keeps help text consistent under editable and read-only values.
func FormTableRowDescription(text string, width float32, theme woxcomponent.ControlTheme) woxwidget.TextBlock {
	return woxwidget.TextBlock{
		Value: text, Width: width, MinLineHeight: theme.Scaled(18),
		Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: formTableAlpha(theme.Text, 154),
	}
}

const (
	FormTableLabelIconSize = 18
	FormTableLabelIconGap  = 6
)

// SettingsFormField uses the regular settings columns while retaining the editor's interactive controls.
func SettingsFormField(props FormTableRowFieldProps) woxwidget.Widget {
	columns := woxcomponent.SettingsFieldColumnsWidth(props.Width)
	width := woxcomponent.SettingsChoiceControlWidth
	if props.Kind != "select" {
		width = min(float32(440), columns*0.6)
	}
	control := formTableRowControl(props, width, woxcomponent.SettingsControlHeight)
	field := woxcomponent.SettingFieldProps{
		Label: props.Label, Description: props.Description, Width: props.Width, LabelWidth: columns - width, Theme: props.Theme, Child: control,
	}
	if props.Kind == "textbox" && props.Description != "" {
		field.Description = ""
		field.ControlHelp = woxwidget.Keyed{Key: woxwidget.Key(props.ID + "-help"), Child: woxwidget.TextBlock{
			Value: props.Description, Width: width, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsHelpFontSize)}, MinLineHeight: props.Theme.Scaled(16), Color: props.Theme.TextSecondary,
		}}
	}
	return woxcomponent.WoxSettingField(field)
}

// FormTableRowField renders labels, controls, and help text with the same split layout as Flutter.
func FormTableRowField(props FormTableRowFieldProps) woxwidget.Widget {
	labelWidth := min(max(float32(60), props.LabelWidth), max(float32(60), props.Width-120))
	controlWidth := max(float32(0), props.Width-labelWidth-10)
	controlHeight := formTableRowControlHeight(props)
	control := formTableRowControl(props, controlWidth, controlHeight)
	rightChildren := []woxwidget.Widget{control}
	if props.Description != "" {
		plain := FormTableRowDescription(props.Description, controlWidth, props.Theme)
		var description woxwidget.Widget = plain
		if props.DescriptionMarkdown {
			helpTheme := props.Theme
			helpTheme.BodyText = plain.Color
			description = woxcomponent.WoxMarkdown(woxcomponent.MarkdownProps{
				ID: props.ID + "-description", Document: woxcomponent.ParseMarkdown(props.Description), Width: controlWidth,
				FontSize: 12, BlockGap: formTableMarkdownDescriptionGap, ExcludeLinkFocus: true, Theme: helpTheme, Window: props.Window, OnOpenLink: props.OnOpenLink,
			})
			description = woxwidget.Container{Width: controlWidth, Child: description}
		}
		rightChildren = append(rightChildren, description)
	}
	if props.Error != "" {
		errorText := woxwidget.TextBlock{
			Value: props.Error, Width: controlWidth, MaxLines: 1, MinLineHeight: props.Theme.Scaled(16),
			Style: woxui.TextStyle{Size: props.Theme.Scaled(12)}, Color: props.Theme.Error,
		}
		if props.ID != "" {
			rightChildren = append(rightChildren, woxwidget.Semantics{
				AutomationID: props.ID + "-error", Role: woxui.AccessibilityRoleText, Label: props.Error, Value: props.Error,
				LiveRegion: woxui.AccessibilityLiveRegionPolite, Child: errorText,
			})
		} else {
			rightChildren = append(rightChildren, errorText)
		}
	}
	labelTop := float32(8)
	if props.Kind == "checkbox" {
		labelTop = 1
	} else if props.Kind == "woxImage" {
		labelTop = 31
	}
	labelText := woxwidget.TextBlock{
		Value: props.Label, Width: labelWidth, MinLineHeight: props.Theme.Scaled(22), MaxLines: 1, Style: woxui.TextStyle{Size: props.Theme.Scaled(14), Weight: woxui.FontWeightSemibold}, Color: formTableAlpha(props.Theme.Text, 235),
	}
	var labelContent woxwidget.Widget = labelText
	if props.Kind == "checkbox" && props.ActionIcon != nil {
		labelText.Width -= FormTableLabelIconSize + FormTableLabelIconGap
		labelText.ShrinkWrap = true
		labelText.HardEllipsis = true
		id := props.ID + "-action"
		action := woxwidget.Semantics{
			AutomationID: id, Role: woxui.AccessibilityRoleButton, Label: props.ActionLabel,
			Child: woxwidget.Gesture{ID: id, OnHoverAt: props.OnActionHover, OnTap: props.OnActionTap,
				Child: woxwidget.Image{Source: props.ActionIcon, Width: FormTableLabelIconSize, Height: FormTableLabelIconSize}},
		}
		labelContent = woxwidget.Flex{Axis: woxwidget.Horizontal, CrossAxisAlignment: woxwidget.CrossAxisCenter, Gap: FormTableLabelIconGap, Children: []woxwidget.Widget{labelText, action}}
	}
	label := woxwidget.Container{Width: labelWidth, Height: props.Height, Padding: woxwidget.Insets{Top: labelTop}, Child: labelContent}
	height := props.Height
	if props.Description != "" || props.Error != "" {
		height = 0
	}
	return woxwidget.Container{Width: props.Width, Height: height, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 10, Children: []woxwidget.Widget{
		label,
		woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 4, Children: rightChildren},
	}}}
}

func formTableRowControlHeight(props FormTableRowFieldProps) float32 {
	switch props.Kind {
	case "woxImage":
		return 80
	case "checkbox":
		return 20
	case "app":
		return 42
	case "textbox", "password", "dirPath", "filePath":
		if props.MaxLines > 1 {
			return 14 + float32(min(props.MaxLines, 8))*20
		}
		return woxcomponent.SettingsControlHeight
	case "label":
		return 24
	default:
		return woxcomponent.SettingsControlHeight
	}
}

func formTableRowControl(props FormTableRowFieldProps, width, height float32) woxwidget.Widget {
	switch props.Kind {
	case "textbox", "password", "dirPath", "filePath":
		return formTableRowTextControl(props, width, height)
	case "checkbox":
		return formTableRowCheckboxControl(props)
	case "woxImage":
		return formTableRowImageControl(props, width, height)
	case "app":
		return formTableRowAppControl(props, width, height)
	case "select", "selectAIModel":
		return formTableRowSelectControl(props, width, height)
	case "hotkey":
		recorder, recorderWidth := woxcomponent.WoxHotkeyRecorder(woxcomponent.HotkeyRecorderProps{
			ID: props.ID, Labels: props.HotkeyLabels, Placeholder: props.Placeholder, Focused: props.Focused, Error: props.RecordingError, Hold: props.Hold, HoldPrefix: props.HoldPrefix,
			Window: props.Window, Theme: props.Theme, OnFocusChange: props.OnFocusChange, OnKey: props.OnKey,
		})
		// Table recorders expose the same accessible activation as standalone hotkey fields.
		recorder = woxwidget.Semantics{
			Key: woxwidget.Key(props.ID), AutomationID: props.ID, Role: woxui.AccessibilityRoleButton,
			Label: props.Label, Value: props.Value, Description: props.RecordingStatus,
			Actions: []woxui.AccessibilityAction{woxui.AccessibilityActionActivate},
			OnAction: func(action woxui.AccessibilityAction, _ string) error {
				if action == woxui.AccessibilityActionActivate && props.OnTap != nil {
					props.OnTap()
				}
				return nil
			},
			Child: woxwidget.Gesture{ID: props.ID, OnTap: props.OnTap, Child: recorder},
		}
		if !props.Recording || props.RecordingStatus == "" || width-recorderWidth <= 8 {
			return recorder
		}
		// The status expands only inside the control column, leaving room for the row label.
		return woxwidget.Container{Width: width, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 8, Children: []woxwidget.Widget{
			recorder,
			woxwidget.Expanded{Child: woxwidget.Align{Height: height, Vertical: 0.5, Child: hotkeyStatusText(props.Theme, props.RecordingStatus, props.RecordingError)}},
		}}}
	case "label":
		return woxwidget.TextBlock{Value: props.Value, Width: width, Height: height, MaxLines: 1, Style: woxui.TextStyle{Size: props.Theme.Scaled(12)}, Color: props.Theme.TextSecondary}
	default:
		return formTableRowValueControl(props, width, height)
	}
}

// formTableRowTextControl keeps directory browsing and query-test actions beside the same outlined text control.
func formTableRowTextControl(props FormTableRowFieldProps, width, height float32) woxwidget.Widget {
	inputWidth := width
	sideActions := make([]woxwidget.Widget, 0, 2)
	hoverBackground := formTableRowIconHoverBackground(props.Theme)
	if props.OnBrowse != nil {
		reserved := float32(90)
		if props.BrowseWidth > 0 {
			reserved = props.BrowseWidth + 8
		}
		inputWidth = max(float32(100), inputWidth-reserved)
		sideActions = append(sideActions, woxcomponent.WoxButton(woxcomponent.ButtonProps{ID: props.ID + "-browse", Label: props.BrowseLabel, Width: props.BrowseWidth, Radius: 4, Variant: woxcomponent.ButtonSecondary, OnTap: props.OnBrowse, Theme: props.Theme}))
	}
	if props.ActionIcon != nil && props.OnActionTap != nil {
		actionSize := woxcomponent.SettingsControlHeight
		inputWidth = max(float32(100), inputWidth-actionSize-8)
		sideActions = append(sideActions, woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
			ID: props.ID + "-action", Label: props.ActionLabel,
			Icon:  woxwidget.Image{Source: props.ActionIcon, Width: 18, Height: 18},
			Width: actionSize, Height: actionSize, Radius: 4,
			HoverBackground: hoverBackground, FocusRingColor: props.Theme.Focus,
			OnTap: props.OnActionTap, OnHoverAt: props.OnActionHover,
		}))
	}
	padding := woxwidget.Insets{Left: 10, Top: 6, Right: 9, Bottom: 6}
	if props.TrailingLabel != "" {
		padding.Right = 38
	}
	input := woxcomponent.WoxTextField(woxcomponent.TextFieldProps{
		ID: props.ID, Label: props.Label, Hint: props.Placeholder, Width: inputWidth, Height: height, Radius: 4,
		Padding: padding, Transparent: true,
		BorderColor: formTableRowOutline(props.Theme, props.Focused), BorderWidth: 1,
		Style: woxui.TextStyle{Size: 13}, Value: props.State.Text, Controller: props.Controller, Protected: props.Protected,
		RichRuns: props.RichRuns, AtomicTokens: props.AtomicTokens, OnDismissRun: props.OnDismissRun, OnEditRun: props.OnEditRun,
		MaxLines: max(1, props.MaxLines), Window: props.Window, Theme: props.Theme, OnChanged: props.OnChanged, OnKey: props.OnKey,
		OnSelectionChanged: props.OnSelectionChanged,
		OnFocusChange: func(focused bool) {
			if props.OnFocusChange != nil {
				props.OnFocusChange(focused)
			}
			if focused && props.OnFocus != nil {
				props.OnFocus()
			}
		},
	})
	if props.TrailingLabel != "" {
		label := props.TrailingActionLabel
		if label == "" {
			label = props.TrailingLabel
		}
		var trailingIcon woxwidget.Widget = woxwidget.Text{Value: props.TrailingLabel, Style: woxui.TextStyle{Size: props.Theme.Scaled(13), Weight: woxui.FontWeightSemibold}, Color: props.Theme.TextSecondary}
		if props.TrailingIcon != nil {
			trailingIcon = woxwidget.Image{Source: props.TrailingIcon, Width: 18, Height: 18}
		}
		trailing := woxwidget.Align{Width: 34, Height: height, Horizontal: 0.5, Vertical: 0.5, Child: woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
			ID: props.ID + "-trailing", Label: label,
			Icon:  trailingIcon,
			Width: woxcomponent.SettingsCompactControlHeight, Height: woxcomponent.SettingsCompactControlHeight, Radius: 4,
			HoverBackground: hoverBackground, FocusRingColor: props.Theme.Focus,
			OnTap: func() {
				if props.OnTrailingTap != nil {
					props.OnTrailingTap(woxui.Rect{})
				}
			},
		})}
		input = woxwidget.Stack{Width: inputWidth, Height: height, Children: []woxwidget.StackChild{
			{Child: input},
			{Left: max(float32(0), inputWidth-34), Child: trailing},
		}}
	}
	if len(sideActions) == 0 {
		return input
	}
	return woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 8, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: append([]woxwidget.Widget{input}, sideActions...)}
}

// formTableRowIconHoverBackground uses the same quiet Text wash as other Settings icon buttons.
func formTableRowIconHoverBackground(theme woxcomponent.ControlTheme) woxui.Color {
	hover := theme.Text
	hover.A = uint8(float32(hover.A) * 0.1)
	return hover
}

func formTableRowCheckboxControl(props FormTableRowFieldProps) woxwidget.Widget {
	return woxcomponent.WoxCheckbox(woxcomponent.CheckboxProps{
		ID: props.ID, Label: props.Label, Value: props.Checked, Focused: props.Focused, Theme: props.Theme,
		OnChange: func(bool) {
			if props.OnTap != nil {
				props.OnTap()
			}
		},
		OnKey: props.OnKey,
		OnFocusChange: func(focused bool) {
			if props.OnFocusChange != nil {
				props.OnFocusChange(focused)
			}
			if focused && props.OnFocus != nil {
				props.OnFocus()
			}
		},
	})
}

// formTableRowImageControl wraps image-source actions beside the preview.
// The icon is a display surface only: it is not tappable and does not open the emoji picker.
func formTableRowImageControl(props FormTableRowFieldProps, width, height float32) woxwidget.Widget {
	var preview woxwidget.Widget
	if props.Image != nil {
		preview = woxwidget.Align{Width: 80, Height: height, Horizontal: 0.5, Vertical: 0.5, Child: woxwidget.Image{Source: props.Image, Width: 64, Height: 64}}
	} else if props.ImageEmoji != "" {
		preview = woxwidget.Align{Width: 80, Height: height, Horizontal: 0.5, Vertical: 0.5, Child: woxwidget.Text{
			Value: props.ImageEmoji, Style: woxui.TextStyle{Size: props.Theme.Scaled(58)}, Color: props.Theme.Text,
		}}
	} else if props.PlaceholderImage != nil {
		preview = woxwidget.Align{Width: 80, Height: height, Horizontal: 0.5, Vertical: 0.5, Child: woxwidget.Image{Source: props.PlaceholderImage, Width: 28, Height: 28}}
	} else {
		preview = woxwidget.Container{Width: 80, Height: height}
	}
	borderColor := formTableRowOutline(props.Theme, props.Focused)
	if props.Error != "" {
		borderColor = props.Theme.Error
	}
	previewBox := woxwidget.Container{
		Width: 80, Height: height, Radius: 8, BorderColor: borderColor, BorderWidth: 1, Child: preview,
	}
	var previewArea woxwidget.Widget = previewBox
	if props.OnClear != nil {
		clearBg := props.Theme.Surface
		if clearBg.A < 220 {
			clearBg.A = 220
		}
		previewArea = woxwidget.Stack{
			Width: 80, Height: height,
			Children: []woxwidget.StackChild{
				{Child: previewBox},
				{
					Top: 4, Right: 4, AnchorRight: true,
					Child: woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
						ID:              props.ID + "-clear",
						Label:           props.ClearLabel,
						Icon:            woxcomponent.CloseGlyph(12, props.Theme.Text),
						IdleIcon:        woxcomponent.CloseGlyph(12, props.Theme.TextSecondary),
						Width:           20,
						Height:          20,
						Radius:          10,
						Background:      clearBg,
						HoverBackground: woxcomponent.ControlHoverColor(clearBg, props.Theme.Text),
						FocusRingColor:  props.Theme.Focus,
						OnTap:           props.OnClear,
						OnHoverAt:       props.OnClearHover,
					}),
				},
			},
		}
	}
	buttons := []woxwidget.Widget{
		woxcomponent.WoxButton(woxcomponent.ButtonProps{ID: props.ID + "-emoji", Label: props.EmojiLabel, Icon: props.EmojiIcon, OnTap: props.OnEmoji, Theme: props.Theme}),
		woxcomponent.WoxButton(woxcomponent.ButtonProps{ID: props.ID + "-upload", Label: props.UploadLabel, Icon: props.UploadIcon, OnTap: props.OnUpload, Theme: props.Theme}),
	}
	if props.OnURL != nil {
		buttons = append(buttons, woxcomponent.WoxButton(woxcomponent.ButtonProps{ID: props.ID + "-url", Label: props.URLLabel, OnTap: props.OnURL, Theme: props.Theme}))
	}
	return woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 16, Children: []woxwidget.Widget{
		previewArea,
		woxwidget.Align{Width: max(float32(0), width-96), Height: height, Vertical: .5, Child: woxwidget.Wrap{Gap: 8, RunGap: 8, Children: buttons}},
	}}
}

func formTableRowAppControl(props FormTableRowFieldProps, width, height float32) woxwidget.Widget {
	buttonWidth := max(float32(98), props.SelectWidth)
	previewWidth := max(float32(0), width-buttonWidth-10)
	previewChildren := make([]woxwidget.Widget, 0, 2)
	textWidth := previewWidth - 24
	if props.Image != nil {
		previewChildren = append(previewChildren, woxwidget.Image{Source: props.Image, Width: 24, Height: 24, Fit: woxwidget.ImageFitContain})
		textWidth -= 34
	}
	textColor := props.Theme.Text
	if props.Detail == "" {
		textColor = props.Theme.TextSecondary
	}
	previewChildren = append(previewChildren, woxwidget.Align{Height: height, Vertical: 0.5, Child: woxwidget.TextBlock{
		Value: props.Value, Width: max(float32(0), textWidth), MinLineHeight: props.Theme.Scaled(18), MaxLines: 1, Style: woxui.TextStyle{Size: props.Theme.Scaled(13)}, Color: textColor,
	}})
	preview := woxwidget.Container{
		Width: previewWidth, Height: height, Radius: 4, BorderColor: formTableAlpha(props.Theme.TextSecondary, 115), BorderWidth: 1,
		Padding: woxwidget.Insets{Left: 12, Right: 12}, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 10, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: previewChildren},
	}
	selectButton := woxcomponent.WoxButton(woxcomponent.ButtonProps{
		ID: props.ID, Label: props.SelectLabel, Radius: 4, FontSize: 13,
		Variant: woxcomponent.ButtonPrimary, OnTap: props.OnTap, Theme: props.Theme,
		OnFocusChange: func(focused bool) {
			if focused && props.OnFocus != nil {
				props.OnFocus()
			}
		},
	})
	return woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 10, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{preview, selectButton}}
}

// formTableRowSelectControl keeps the selected value and dropdown indicator in separate aligned slots, matching Flutter's expanded dropdown button.
func formTableRowSelectControl(props FormTableRowFieldProps, width, height float32) woxwidget.Widget {
	foreground := props.Theme.Text
	if props.OnChoiceTap == nil {
		foreground = formTableAlpha(foreground, 128)
	}
	return woxcomponent.WoxDropdown(woxcomponent.DropdownProps{
		ID: props.ID, Label: props.Label, Value: props.Value, Width: width, Height: height, Outline: formTableRowOutline(props.Theme, props.Focused),
		Foreground: foreground, Secondary: props.Theme.TextSecondary, Theme: props.Theme, Focused: props.Focused, OnKey: props.OnKey,
		Leading: props.SelectIcon,
		OnFocusChange: func(focused bool) {
			if focused && props.OnFocus != nil {
				props.OnFocus()
			}
		},
		OnTap: props.OnTap, OnTapBounds: props.OnChoiceTap,
	})
}

// formTableRowFocusableControl gives non-text row controls the same controlled focus contract as text fields.
func formTableRowFocusableControl(props FormTableRowFieldProps, child woxwidget.Widget) woxwidget.Widget {
	return woxwidget.Focusable{
		Key: woxwidget.Key(props.ID), Autofocus: props.Focused, OnKey: props.OnKey,
		OnFocusChange: func(focused bool) {
			if focused && props.OnFocus != nil {
				props.OnFocus()
			}
		},
		Child: child,
	}
}

func formTableRowValueControl(props FormTableRowFieldProps, width, height float32) woxwidget.Widget {
	return woxwidget.Gesture{ID: props.ID, OnTap: props.OnTap, Child: woxwidget.Container{
		Width: width, Height: height, Radius: 4, BorderColor: formTableRowOutline(props.Theme, props.Focused), BorderWidth: 1, Padding: woxwidget.Insets{Left: 10, Top: 8, Right: 9},
		Child: woxwidget.TextBlock{Value: props.Value, MinLineHeight: props.Theme.Scaled(18), MaxLines: 1, Style: woxui.TextStyle{Size: props.Theme.Scaled(12)}, Color: props.Theme.Text},
	}}
}

func formTableRowOutline(theme woxcomponent.ControlTheme, focused bool) woxui.Color {
	if focused {
		return formTableAlpha(theme.Text, 220)
	}
	return formTableAlpha(theme.Text, 190)
}

// FormTableRowEditorProps contains a prepared table row form.
type FormTableRowEditorProps struct {
	Width          float32
	Height         float32
	Title          string
	Header         woxwidget.Widget
	HeaderHeight   float32
	Rows           []woxwidget.Widget
	KeepVisibleKey woxwidget.Key
	Status         string
	CancelLabel    string
	SaveLabel      string
	Theme          woxcomponent.ControlTheme
	OnCancel       func()
	OnSave         func()
}

// FormTableRowEditorFooterHeight reserves the shared action row without duplicating the dialog's bottom padding.
const FormTableRowEditorFooterHeight = SettingsDialogActionsHeight

// FormTableRowGroupHeaderHeight is the disclosure row for a table row-editor group.
const FormTableRowGroupHeaderHeight = woxcomponent.SettingsControlHeight

// FormTableRowGroupHeaderProps describes one collapsible section title in a row editor.
type FormTableRowGroupHeaderProps struct {
	ID        string
	Width     float32
	Title     string
	Tooltip   string
	Collapsed bool
	Theme     woxcomponent.ControlTheme
	OnTap     func()
}

// FormTableRowGroupHeader renders a full-width disclosure label above grouped fields.
func FormTableRowGroupHeader(props FormTableRowGroupHeaderProps) woxwidget.Widget {
	chevronColor := formTableAlpha(props.Theme.Text, 200)
	var chevron woxwidget.Widget
	if props.Collapsed {
		chevron = woxcomponent.KeyboardArrowRightGlyph(16, chevronColor)
	} else {
		chevron = woxcomponent.KeyboardArrowDownGlyph(16, chevronColor)
	}
	title := props.Title
	if title == "" {
		title = props.Tooltip
	}
	return woxwidget.Semantics{
		AutomationID: props.ID, Role: woxui.AccessibilityRoleButton, Label: title, Description: props.Tooltip,
		Actions: []woxui.AccessibilityAction{woxui.AccessibilityActionActivate}, Expanded: !props.Collapsed,
		OnAction: func(action woxui.AccessibilityAction, _ string) error {
			if action == woxui.AccessibilityActionActivate && props.OnTap != nil {
				props.OnTap()
			}
			return nil
		},
		// Host supplies Enter/Space activation through the semantics above.
		Child: woxwidget.Focusable{Key: woxwidget.Key(props.ID), FocusRingColor: props.Theme.Focus, FocusRingRadius: 4, Child: woxwidget.Gesture{
			OnTap: props.OnTap,
			Child: woxwidget.Container{Width: props.Width, Height: FormTableRowGroupHeaderHeight, Child: woxwidget.Flex{
				Axis: woxwidget.Horizontal, Gap: 8, CrossAxisAlignment: woxwidget.CrossAxisCenter,
				Children: []woxwidget.Widget{
					woxwidget.Align{Width: 16, Height: FormTableRowGroupHeaderHeight, Vertical: 0.5, Child: chevron},
					woxwidget.Text{Value: title, Style: woxui.TextStyle{Size: props.Theme.Scaled(13), Weight: woxui.FontWeightSemibold}, Color: props.Theme.Text},
				},
			}},
		}},
	}
}

const QueryAliasPreviewHeight = 72

// Keep both examples aligned and the dialog stable while the user types.
func QueryAliasPreview(width float32, theme woxcomponent.ControlTheme, inputLabel, input, expandedLabel, expanded string) woxwidget.Widget {
	line := func(id, label, value string) woxwidget.Widget {
		content := woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: theme.Scaled(8), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			woxwidget.TextBlock{Value: label, Width: min(theme.Scaled(124), width*.36), MaxLines: 1, HardEllipsis: true, Color: theme.TextSecondary, Style: woxui.TextStyle{Size: theme.Scaled(12)}},
			woxwidget.Expanded{Child: woxwidget.TextBlock{Value: value, MaxLines: 1, HardEllipsis: true, Color: theme.Text, Style: woxui.TextStyle{Size: theme.Scaled(13)}}},
		}}
		return woxwidget.Semantics{AutomationID: id, Role: woxui.AccessibilityRoleText, Label: label, Value: value, Child: content}
	}
	content := woxwidget.Flex{Axis: woxwidget.Vertical, Gap: theme.Scaled(6), Children: []woxwidget.Widget{
		line("query-alias-example-input", inputLabel, input), line("query-alias-example-expanded", expandedLabel, expanded),
	}}
	padding := theme.Scaled(12)
	return woxwidget.Container{Width: width, Height: theme.Scaled(QueryAliasPreviewHeight), Radius: 6, Color: theme.InputBackground,
		Padding: woxwidget.Insets{Left: padding, Right: padding}, Child: woxwidget.Align{Vertical: .5, Child: content}}
}

// FormTableRowEditor builds the add, edit, or clone row form.
func FormTableRowEditor(props FormTableRowEditorProps) woxwidget.Widget {
	titleHeight := float32(0)
	if props.Header != nil {
		titleHeight = props.HeaderHeight
	} else if props.Title != "" {
		titleHeight = 32
	}
	statusHeight := float32(0)
	if props.Status != "" {
		statusHeight = 28
	}
	bodyHeight := max(float32(48), props.Height-titleHeight-FormTableRowEditorFooterHeight-statusHeight)
	body := woxcomponent.WoxScrollView(woxcomponent.ScrollViewProps{
		Key: "form-table-row-scroll", Width: props.Width, Height: bodyHeight,
		KeepVisibleKey: props.KeepVisibleKey,
		// Flutter's table update dialog pads each field with bottom: 10.
		Content: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: formTableRowFieldGap, Children: props.Rows}, Theme: props.Theme, ThumbColor: props.Theme.Text,
	})
	children := make([]woxwidget.Widget, 0, 4)
	if props.Header != nil {
		children = append(children, props.Header)
	} else if titleHeight > 0 {
		children = append(children, woxwidget.Container{Width: props.Width, Height: titleHeight, Child: woxwidget.Text{
			Value: props.Title, Style: woxui.TextStyle{Size: props.Theme.Scaled(14), Weight: woxui.FontWeightSemibold}, Color: props.Theme.Text,
		}})
	}
	children = append(children, body)
	if statusHeight > 0 {
		children = append(children, woxwidget.Container{Width: props.Width, Height: statusHeight, Padding: woxwidget.Insets{Top: 7}, Child: woxwidget.Text{
			Value: props.Status, Style: woxui.TextStyle{Size: props.Theme.Scaled(10)}, Color: props.Theme.Error,
		}})
	}
	children = append(children, settingsDialogActions(props.Width, props.Theme,
		settingsDialogAction{ID: "form-table-row-cancel", Label: props.CancelLabel, OnTap: props.OnCancel},
		settingsDialogAction{ID: "form-table-row-save", Label: props.SaveLabel, OnTap: props.OnSave},
	))
	return woxwidget.Flex{Axis: woxwidget.Vertical, Children: children}
}

const (
	formTablePatternPreviewCountHeight = float32(18)
	formTablePatternPreviewListHeight  = float32(220)
	formTablePatternPreviewRowHeight   = float32(40)
	// FormTablePatternPreviewHeight is the extra row-editor content reserved for the live match list.
	FormTablePatternPreviewHeight = formTablePatternPreviewCountHeight + 4 + formTablePatternPreviewListHeight
)

// FormTablePatternPreviewApp is one indexed app that the current pattern would hide.
type FormTablePatternPreviewApp struct {
	Key     string
	Name    string
	Path    string
	Icon    *woxui.Image
	Checked bool
}

// FormTablePatternPreviewProps describes the live ignore-rule match list.
type FormTablePatternPreviewProps struct {
	Width      float32
	LabelWidth float32
	Height     float32
	Title      string
	CountLabel string
	EmptyLabel string
	Apps       []FormTablePatternPreviewApp
	Theme      woxcomponent.ControlTheme
	OnToggle   func(string, bool)
}

// FormTablePatternPreview lists indexed apps matching the current pattern.
func FormTablePatternPreview(props FormTablePatternPreviewProps) woxwidget.Widget {
	height := props.Height
	if height <= 0 {
		height = FormTablePatternPreviewHeight
	}
	labelWidth := min(max(float32(60), props.LabelWidth), max(float32(60), props.Width-120))
	controlWidth := max(float32(0), props.Width-labelWidth-10)
	listHeight := max(float32(0), height-formTablePatternPreviewCountHeight-4)
	label := woxwidget.Container{Width: labelWidth, Height: height, Padding: woxwidget.Insets{Top: 8}, Child: woxwidget.TextBlock{
		Value: props.Title, Width: labelWidth, MinLineHeight: props.Theme.Scaled(22), MaxLines: 1,
		Style: woxui.TextStyle{Size: props.Theme.Scaled(14), Weight: woxui.FontWeightSemibold}, Color: formTableAlpha(props.Theme.Text, 235),
	}}
	border := props.Theme.TextSecondary
	border.A = 170
	var list woxwidget.Widget
	if len(props.Apps) == 0 {
		list = woxwidget.Container{
			Width: controlWidth, Height: listHeight, Radius: 4,
			BorderColor: border, BorderWidth: 1,
			Child: woxwidget.Align{Width: controlWidth, Height: listHeight, Horizontal: 0.5, Vertical: 0.5, Child: woxwidget.Text{
				Value: props.EmptyLabel, Style: woxui.TextStyle{Size: props.Theme.Scaled(12)}, Color: props.Theme.TextSecondary,
			}},
		}
	} else {
		rows := make([]woxwidget.Widget, 0, len(props.Apps))
		for _, app := range props.Apps {
			rows = append(rows, formTablePatternPreviewRow(props, app, controlWidth))
		}
		list = woxwidget.Container{
			Width: controlWidth, Height: listHeight, Radius: 4,
			BorderColor: border, BorderWidth: 1,
			Child: woxcomponent.WoxScrollView(woxcomponent.ScrollViewProps{
				Key: woxwidget.Key("form-table-pattern-preview"), Width: controlWidth, Height: listHeight,
				ContentHeight: float32(len(rows)) * formTablePatternPreviewRowHeight,
				Content:       woxwidget.Flex{Axis: woxwidget.Vertical, Children: rows},
				Theme:         props.Theme, ThumbColor: props.Theme.Text,
			}),
		}
	}
	return woxwidget.Container{Width: props.Width, Height: height, Child: woxwidget.Flex{
		Axis: woxwidget.Horizontal, Gap: 10, Children: []woxwidget.Widget{
			label,
			woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 4, Children: []woxwidget.Widget{
				woxwidget.TextBlock{
					Value: props.CountLabel, Width: controlWidth, Height: formTablePatternPreviewCountHeight, MaxLines: 1,
					Style: woxui.TextStyle{Size: props.Theme.Scaled(11)}, Color: props.Theme.TextSecondary,
				},
				list,
			}},
		},
	}}
}

func formTablePatternPreviewRow(props FormTablePatternPreviewProps, app FormTablePatternPreviewApp, width float32) woxwidget.Widget {
	key := app.Key
	checked := app.Checked
	checkbox := woxwidget.Align{
		Width: woxcomponent.SettingsControlHeight, Height: formTablePatternPreviewRowHeight,
		Horizontal: 0.5, Vertical: 0.5,
		Child: woxcomponent.WoxCheckbox(woxcomponent.CheckboxProps{
			ID: "form-table-pattern-preview-" + key, Label: app.Name, Value: checked, Theme: props.Theme,
			OnChange: func(value bool) {
				if props.OnToggle != nil {
					props.OnToggle(key, value)
				}
			},
		}),
	}
	var icon woxwidget.Widget = woxwidget.Container{Width: 20, Height: 20}
	if app.Icon != nil {
		icon = woxwidget.Image{Source: app.Icon, Width: 20, Height: 20}
	}
	details := []woxwidget.Widget{woxwidget.Text{Value: app.Name, Style: woxui.TextStyle{Size: props.Theme.Scaled(13)}, Color: props.Theme.Text}}
	if strings.TrimSpace(app.Path) != "" {
		details = append(details, woxwidget.Text{Value: app.Path, Style: woxui.TextStyle{Size: props.Theme.Scaled(11)}, Color: props.Theme.TextSecondary})
	}
	return woxwidget.Container{Width: width, Height: formTablePatternPreviewRowHeight, Padding: woxwidget.Insets{Left: 8, Right: 8}, Child: woxwidget.Flex{
		Axis: woxwidget.Horizontal, Gap: 8, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			checkbox, icon, woxwidget.Expanded{Child: woxwidget.Flex{Axis: woxwidget.Vertical, Children: details}},
		},
	}}
}

// QueryHotkeyEditorHeaderProps contains the preset-first header used by Flutter's dedicated query hotkey dialog.
type QueryHotkeyEditorHeaderProps struct {
	Width         float32
	Title         string
	Selected      string
	Description   string
	NormalLabel   string
	WebPanelLabel string
	SilentLabel   string
	CustomLabel   string
	DemoIcon      *woxui.Image
	DemoLabel     string
	Theme         woxcomponent.ControlTheme
	OnSelect      func(string)
	OnDemoHover   func(string, bool, woxui.Rect)
	OnOpenLink    func(string)
}

// QueryHotkeyEditorHeader builds the dedicated title, preset selector, and active preset description.
func QueryHotkeyEditorHeader(props QueryHotkeyEditorHeaderProps) woxwidget.Widget {
	type preset struct{ id, label string }
	presets := []preset{{"normal", props.NormalLabel}, {"web-panel", props.WebPanelLabel}, {"silent", props.SilentLabel}, {"custom", props.CustomLabel}}
	buttonWidth := max(float32(0), (props.Width-24)/4)
	buttons := make([]woxwidget.Widget, 0, len(presets))
	for _, item := range presets {
		item := item
		selected := item.id == props.Selected
		variant, weight := woxcomponent.ButtonSecondary, woxui.FontWeightRegular
		if selected {
			variant, weight = woxcomponent.ButtonPrimary, woxui.FontWeightSemibold
		}
		buttons = append(buttons, woxcomponent.WoxButton(woxcomponent.ButtonProps{
			ID: "query-hotkey-preset-" + item.id, Label: item.label, Width: buttonWidth, Radius: 8, FontSize: 12,
			Variant: variant, FontWeight: weight, Selected: selected, OnTap: func() { props.OnSelect(item.id) }, Theme: props.Theme,
		}))
	}
	var demo woxwidget.Widget
	if props.Selected != "custom" && props.DemoIcon != nil {
		demo = woxwidget.Semantics{
			AutomationID: "query-hotkey-preset-demo", Role: woxui.AccessibilityRoleButton, Label: props.DemoLabel,
			Child: woxwidget.Gesture{ID: "query-hotkey-preset-demo", OnHoverAt: func(inside bool, bounds woxui.Rect) {
				if props.OnDemoHover != nil {
					props.OnDemoHover(props.Selected, inside, bounds)
				}
			}, Child: woxwidget.Container{Padding: woxwidget.Insets{Left: 6}, Child: woxwidget.Image{Source: props.DemoIcon, Width: 18, Height: 18}}},
		}
	}
	return woxwidget.Container{Width: props.Width, Height: 122, Child: woxwidget.Flex{Axis: woxwidget.Vertical, Children: []woxwidget.Widget{
		woxwidget.Container{Width: props.Width, Height: 44, Child: woxwidget.Text{Value: props.Title, Style: woxui.TextStyle{Size: props.Theme.Scaled(18), Weight: woxui.FontWeightSemibold}, Color: formTableAlpha(props.Theme.Text, 240)}},
		woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 8, Children: buttons},
		woxwidget.Container{Width: props.Width, Height: 40, Padding: woxwidget.Insets{Top: 9}, Child: woxcomponent.WoxMarkdown(woxcomponent.MarkdownProps{
			ID: "query-hotkey-preset-description", Document: woxcomponent.ParseMarkdown(props.Description), Width: props.Width, Theme: props.Theme,
			ExcludeLinkFocus: true, OnOpenLink: props.OnOpenLink, InlineTrailing: demo,
		})},
	}}}
}

// QueryVariableChoice is one Flutter-compatible query placeholder row.
type QueryVariableChoice struct {
	Label       string
	Description string
	Icon        *woxui.Image
}

type QueryVariablePickerProps struct {
	Window        *woxui.Window
	Width, Height float32
	Anchor        woxui.Rect
	Choices       []QueryVariableChoice
	Selected      int
	Theme         woxcomponent.ControlTheme
	OnChoose      func(int)
	OnHover       func(int)
	OnCancel      func()
}

const (
	queryVariablePickerMenuMaxWidth    = float32(360)
	queryVariablePickerMenuMaxHeight   = float32(320)
	queryVariablePickerLabelHeight     = float32(18)
	queryVariablePickerDescriptionLine = float32(16)
	queryVariablePickerRowPadding      = float32(8)
	queryVariablePickerTextGap         = float32(2)
	queryVariablePickerIconWidth       = float32(20)
	queryVariablePickerIconGap         = float32(12)
	queryVariablePickerRowInset        = float32(36) // 12 row gutter + 14 left + 10 right padding
)

// queryVariablePickerTextWidth is the label/description column inside one picker row.
func queryVariablePickerTextWidth(menuWidth float32) float32 {
	return max(float32(1), menuWidth-queryVariablePickerRowInset-queryVariablePickerIconWidth-queryVariablePickerIconGap)
}

// queryVariablePickerRowHeight sizes one choice so wrapped descriptions stay fully visible.
func queryVariablePickerRowHeight(lines int) float32 {
	return queryVariablePickerRowPadding*2 + queryVariablePickerLabelHeight + queryVariablePickerTextGap + float32(lines)*queryVariablePickerDescriptionLine
}

// QueryVariablePicker renders the compact two-line picker used by Flutter's query field.
func QueryVariablePicker(props QueryVariablePickerProps) woxwidget.Widget {
	menuWidth := min(queryVariablePickerMenuMaxWidth, max(float32(1), props.Width-24))
	textWidth := queryVariablePickerTextWidth(menuWidth)
	contentHeight := float32(0)
	descriptionLines := make([]int, len(props.Choices))
	for i, choice := range props.Choices {
		descriptionLines[i] = max(1, formTableEstimateWrappedLines(choice.Description, textWidth))
		style := woxui.TextStyle{Size: props.Theme.Scaled(12)}
		if props.Window != nil {
			if _, err := props.Window.MeasureText("Mg", style); err == nil {
				// Use the renderer's font metrics so a single line does not reserve a blank second line.
				layout := woxwidget.LayoutTextBlock(props.Window, choice.Description, style, textWidth, 0, queryVariablePickerDescriptionLine)
				descriptionLines[i] = max(1, len(layout.Lines))
			}
		}
		contentHeight += queryVariablePickerRowHeight(descriptionLines[i])
	}
	menuHeight := min(queryVariablePickerMenuMaxHeight, contentHeight+12)
	left := min(max(float32(12), props.Anchor.X), max(float32(12), props.Width-menuWidth-12))
	top := props.Anchor.Y + props.Anchor.Height
	if top+menuHeight > props.Height-12 {
		top = props.Anchor.Y - menuHeight
	}
	top = min(max(float32(12), top), max(float32(12), props.Height-menuHeight-12))
	rows := make([]woxwidget.Widget, 0, len(props.Choices))
	for index, choice := range props.Choices {
		index, choice := index, choice
		background := woxui.Color{}
		if index == props.Selected {
			background = formTableAlpha(props.Theme.SelectionBackground, 46)
		}
		activate := func() {
			if props.OnChoose != nil {
				props.OnChoose(index)
			}
		}
		lines := descriptionLines[index]
		descriptionHeight := float32(lines) * queryVariablePickerDescriptionLine
		rowHeight := queryVariablePickerRowHeight(lines)
		content := woxwidget.Container{Width: menuWidth - 12, Height: rowHeight, Radius: 4, Color: background, Padding: woxwidget.Insets{Left: 14, Top: queryVariablePickerRowPadding, Right: 10, Bottom: queryVariablePickerRowPadding}, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: queryVariablePickerIconGap, CrossAxisAlignment: woxwidget.CrossAxisStart, Children: []woxwidget.Widget{
			woxwidget.Align{Width: queryVariablePickerIconWidth, Height: queryVariablePickerLabelHeight, Vertical: .5, Child: woxwidget.Image{Source: choice.Icon, Width: 18, Height: 18}},
			woxwidget.Flex{Axis: woxwidget.Vertical, Gap: queryVariablePickerTextGap, Children: []woxwidget.Widget{
				woxwidget.TextBlock{Value: choice.Label, Width: textWidth, Height: queryVariablePickerLabelHeight, MaxLines: 1, LineHeight: queryVariablePickerLabelHeight, Style: woxui.TextStyle{Size: props.Theme.Scaled(13), Weight: woxui.FontWeightSemibold}, Color: props.Theme.Text},
				woxwidget.TextBlock{Value: choice.Description, Width: textWidth, Height: descriptionHeight, MaxLines: lines, LineHeight: queryVariablePickerDescriptionLine, Style: woxui.TextStyle{Size: props.Theme.Scaled(12)}, Color: props.Theme.TextSecondary},
			}},
		}}}
		row := woxwidget.Gesture{ID: fmt.Sprintf("query-variable-%d", index), OnTap: activate, OnHover: func(inside bool) {
			if inside && props.OnHover != nil {
				props.OnHover(index)
			}
		}, Child: content}
		rows = append(rows, woxwidget.Semantics{AutomationID: fmt.Sprintf("query-variable-%d", index), Role: woxui.AccessibilityRoleMenuItem, Label: choice.Label, Description: choice.Description, Actions: []woxui.AccessibilityAction{woxui.AccessibilityActionActivate}, OnAction: func(action woxui.AccessibilityAction, _ string) error {
			if action != woxui.AccessibilityActionActivate {
				return fmt.Errorf("unsupported variable action %q", action)
			}
			activate()
			return nil
		}, Child: row})
	}
	menu := woxwidget.Semantics{AutomationID: "query-variable-picker", Role: woxui.AccessibilityRoleMenu, Child: woxwidget.Container{
		Width: menuWidth, Height: menuHeight, Radius: 4, Floating: true, Color: props.Theme.Surface, BorderColor: formTableAlpha(props.Theme.TextSecondary, 140), BorderWidth: 1,
		Padding: woxwidget.UniformInsets(6), Child: woxwidget.Flex{Axis: woxwidget.Vertical, Children: rows},
	}}
	return woxwidget.Stack{Width: props.Width, Height: props.Height, Children: []woxwidget.StackChild{
		{Child: woxwidget.Gesture{ID: "query-variable-backdrop", OnTap: props.OnCancel, Child: woxwidget.Container{Width: props.Width, Height: props.Height}}},
		{Left: left, Top: top, Child: menu},
	}}
}

func formTableButton(id, label string, enabled, primary bool, onTap func(), theme woxcomponent.ControlTheme) woxwidget.Widget {
	variant := woxcomponent.ButtonSecondary
	if primary {
		variant = woxcomponent.ButtonPrimary
	}
	return woxcomponent.WoxButton(woxcomponent.ButtonProps{ID: id, Label: label, Disabled: !enabled, Variant: variant, OnTap: onTap, Theme: theme})
}
