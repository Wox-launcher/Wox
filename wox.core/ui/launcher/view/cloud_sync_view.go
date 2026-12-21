package view

import (
	"fmt"
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// CloudSettingsPageProps contains cloud settings data and controller callbacks.
type CloudSettingsPageProps struct {
	Width              float32
	Height             float32
	Title              string
	Description        string
	Intro              CloudIntroProps
	Account            CloudAccountProps
	Offers             CloudOffersProps
	Sync               CloudSyncProps
	Storage            CloudStorageProps
	Backups            CloudPluginBackupsProps
	Devices            CloudDevicesProps
	Options            CloudSyncOptionsProps
	ConfigNotes        CloudConfigNotesProps
	Message            string
	MessageColor       woxui.Color
	MessageIcon        *woxui.Image
	LoadingPlaceholder string
	ActionMenu         *CloudActionMenuProps
	Theme              woxcomponent.ControlTheme
	OnCloseMenu        func()
}

// CloudIntroProps contains the signed-out centered hero and server-driven offers.
type CloudIntroProps struct {
	SectionLabel    string
	Headline        string
	Description     string
	HeroIcon        *woxui.Image
	HeroFallback    string
	PrimaryCTALabel string
	// TrialBanner is hidden when empty.
	TrialBanner string
	Guide       CloudSyncGuideProps
	Offers      []CloudOfferCardProps
}

// CloudSyncGuideProps explains the free cloud-drive option first and clarifies when Cloud Sync is needed.
type CloudSyncGuideProps struct {
	DriveTitle       string
	DriveBadge       string
	DriveDescription string
	DriveActionLabel string
	WhenTitle        string
	WhenItems        []string
	OnOpenBackup     func()
}

// CloudOffersProps contains the signed-in purchase section shown when the account needs or wants a pass.
type CloudOffersProps struct {
	Visible      bool
	SectionLabel string
	Offers       []CloudOfferCardProps
}

// CloudOfferCardProps contains one server-provided purchasable offer.
type CloudOfferCardProps struct {
	ID             string
	Title          string
	Badge          string
	Price          string
	PeriodLabel    string
	Subtitle       string
	PaymentMethods []string
	Features       []string
	CTALabel       string
	Recommended    bool
	CheckIcon      *woxui.Image
	// ShowCTA is false while signed out, when the card is informational.
	ShowCTA    bool
	CTAEnabled bool
	OnTap      func()
}

// CloudAccountProps contains account presentation and actions.
type CloudAccountProps struct {
	ActionWidth            float32
	SectionLabel           string
	LoggedIn               bool
	LabelWidth             float32
	LoginLabel             string
	RegisterLabel          string
	EmailLabel             string
	Email                  string
	PlanLabel              string
	PlanTips               string
	PlanStatus             string
	PlanStatusColor        woxui.Color
	BillingLabel           string
	BillingTips            string
	SupportLabel           string
	SupportIcon            *woxui.Image
	ActionsEnabled         bool
	RedeemLabel            string
	TrialLabel             string // empty hides the trial action
	RenewLabel             string // empty hides the early-renewal toggle
	OnLogin                func()
	OnRegister             func()
	OnOpenAccountMenu      func()
	OnOpenSubscriptionMenu func()
	OnRedeem               func()
	OnTrial                func()
	OnRenew                func()
	OnSupport              func()
}

// CloudSyncProps contains sync status presentation and its primary action.
type CloudSyncProps struct {
	ActionWidth   float32
	SectionLabel  string
	StatusIcon    *woxui.Image
	ButtonIcon    *woxui.Image
	Label         string
	Detail        string
	Color         woxui.Color
	ButtonLabel   string
	ButtonEnabled bool
	OnSync        func()
}

// CloudStorageProps contains cloud blob storage usage, segmented bar, and details dialog data.
type CloudStorageProps struct {
	ActionWidth        float32
	Visible            bool
	Eligible           bool
	SectionLabel       string
	Tips               string
	ManageLabel        string
	ManageIcon         *woxui.Image
	ManageEnabled      bool
	CloseLabel         string
	Loaded             bool
	Loading            bool
	LoadingLabel       string
	Error              string
	RetryLabel         string
	SummaryText        string
	ObjectsText        string
	StatusMessage      string
	StatusColor        woxui.Color
	GraceBanner        string
	IneligiblePrompt   string
	EmptyLabel         string
	DedupNote          string
	SoftDeletedNote    string
	Segments           []CloudStorageSegmentProps
	PluginsTitle       string
	Plugins            []CloudStoragePluginItemProps
	ConfirmTitle       string
	ConfirmMessage     string
	ConfirmButtonLabel string
	CancelButtonLabel  string
	PendingCleanupID   string
	OnManage           func()
	OnRefresh          func()
	OnConfirmCleanup   func()
	OnCancelCleanup    func()
}

// CloudStorageDetailsDialogProps renders the per-plugin cloud storage breakdown and cleanup actions in a modal dialog.
type CloudStorageDetailsDialogProps struct {
	Width   float32
	Height  float32
	Storage CloudStorageProps
	OnClose func()
	Theme   woxcomponent.ControlTheme
}

// CloudStorageSegmentProps represents one colored segment in the segmented storage bar.
type CloudStorageSegmentProps struct {
	Label    string
	Fraction float32
	Color    woxui.Color
}

// CloudStoragePluginItemProps represents one plugin's cloud storage row.
type CloudStoragePluginItemProps struct {
	PluginID     string
	Name         string
	Detail       string
	Icon         *woxui.Image
	CleanupLabel string
	Enabled      bool
	OnCleanup    func()
}

// CloudPluginBackupsProps contains the daily plugin configuration backup summary and dialog state.
type CloudPluginBackupsProps struct {
	ActionWidth             float32
	Visible                 bool
	SectionLabel            string
	Tips                    string
	ViewLabel               string
	ViewIcon                *woxui.Image
	ViewEnabled             bool
	CloseLabel              string
	Loaded                  bool
	Loading                 bool
	LoadingLabel            string
	Error                   string
	RetryLabel              string
	EmptyLabel              string
	StatusMessage           string
	StatusColor             woxui.Color
	UninstalledSectionLabel string
	UninstalledSectionTips  string
	Items                   []CloudPluginBackupItemProps
	ConfirmTitle            string
	ConfirmMessage          string
	ConfirmButtonLabel      string
	CancelButtonLabel       string
	OnOpen                  func()
	OnRefresh               func()
	OnConfirm               func()
	OnCancel                func()
}

// CloudPluginBackupItemProps represents one plugin's daily cloud backup row.
type CloudPluginBackupItemProps struct {
	PluginID       string
	Name           string
	Detail         string
	DetailTooltip  string
	Icon           *woxui.Image
	Installed      bool
	RestoreLabel   string
	RestoreEnabled bool
	RestoreTooltip string
	DeleteLabel    string
	DeleteEnabled  bool
	OnRestore      func()
	OnDelete       func()
}

// CloudPluginBackupsDialogProps renders the daily plugin configuration backup list inside a modal dialog.
type CloudPluginBackupsDialogProps struct {
	Width   float32
	Height  float32
	Backups CloudPluginBackupsProps
	OnClose func()
	Theme   woxcomponent.ControlTheme
}

// CloudSyncOptionsProps contains the settings that control what Cloud Sync shares.
type CloudSyncOptionsProps struct {
	SectionLabel string
	Groups       []CloudSyncOptionGroupProps
	Plugins      CloudPluginExclusionsProps
}

// CloudSyncOptionGroupProps visually groups related sync toggles under Sync Options.
type CloudSyncOptionGroupProps struct {
	ID          string
	Title       string
	Description string
	Items       []CloudSyncOptionToggleProps
}

// CloudSyncOptionToggleProps represents one independent boolean toggle inside a sync option group.
type CloudSyncOptionToggleProps struct {
	ID          string
	Title       string
	Description string
	Enabled     bool
	OnToggle    func(bool)
}

// CloudDevicesProps contains device rows.
type CloudDevicesProps struct {
	ActionWidth     float32
	LastActiveLabel string
	SectionLabel    string
	Tips            string
	EmptyLabel      string
	Items           []CloudDeviceProps
}

// CloudDeviceProps contains one device row and optional revoke action.
type CloudDeviceProps struct {
	Icon          *woxui.Image
	CurrentLabel  string
	ID            string
	Name          string
	Detail        string
	LastSeen      string
	RevokeLabel   string
	ShowRevoke    bool
	RevokeEnabled bool
	OnRevoke      func()
}

// CloudPluginExclusionsProps contains plugin exclusion rows and scrolling state.
type CloudPluginExclusionsProps struct {
	SectionLabel   string
	Tips           string
	ColumnLabel    string
	Items          []CloudPluginExclusionProps
	AddLabel       string
	OperationLabel string
	AddIcon        *woxui.Image
	DeleteIcon     *woxui.Image
	OnAdd          func()
}

// CloudPluginExclusionProps contains one plugin exclusion toggle row.
type CloudPluginExclusionProps struct {
	ID       string
	Name     string
	PluginID string
	Icon     *woxui.Image
	OnDelete func()
}

// CloudConfigNotesProps contains translated configuration caveats.
type CloudConfigNotesProps struct {
	SectionLabel string
	CountLabel   string
	Tips         string
	ViewLabel    string
	CloseLabel   string
	ItemLabel    string
	ModeLabel    string
	InfoIcon     *woxui.Image
	Items        []CloudConfigNoteProps
	OnTooltip    func(bool, string, woxui.Rect)
	OnOpen       func()
	OnClose      func()
}

// CloudConfigNotesDialogProps renders the configuration caveats table inside a modal dialog.
type CloudConfigNotesDialogProps struct {
	Width  float32
	Height float32
	Notes  CloudConfigNotesProps
	Theme  woxcomponent.ControlTheme
}

// CloudConfigNoteProps contains one documented special sync behavior.
type CloudConfigNoteProps struct {
	Item    string
	Mode    string
	Tooltip string
}

// CloudActionMenuProps contains a positioned account or subscription action menu.
type CloudActionMenuProps struct {
	Top   float32
	Modal bool
	Items []CloudActionMenuItemProps
}

// CloudActionMenuItemProps contains one cloud menu action.
type CloudActionMenuItemProps struct {
	ID    string
	Label string
	OnTap func()
}

// CloudPluginExclusionDialogProps contains the temporary row editor used to add one excluded plugin.
type CloudPluginExclusionDialogProps struct {
	Width        float32
	Height       float32
	PanelWidth   float32
	PanelHeight  float32
	FieldLabel   string
	Description  string
	Selected     string
	SelectedName string
	SelectedIcon *woxui.Image
	Choices      []SettingsChoice
	ChoiceAnchor woxui.Rect
	ChoiceOpen   bool
	CancelLabel  string
	SaveLabel    string
	Window       *woxui.Window
	Theme        woxcomponent.ControlTheme
	OnChoiceTap  func(woxui.Rect)
	OnChoose     func(int)
	OnCancel     func()
	OnSave       func()
}

// CloudPluginExclusionDialogHeight fits the field and shared actions inside the dialog padding.
const CloudPluginExclusionDialogHeight = float32(164)

// cloudHelpRowBottom keeps wrapped help copy from sitting on the next title or list row.
const cloudHelpRowBottom = float32(16)

// CloudSettingsPage builds the complete scrollable cloud settings route.
func CloudSettingsPage(props CloudSettingsPageProps) woxwidget.Widget {
	contentWidth := SettingsPageContentWidth(props.Width)
	children := make([]woxwidget.Widget, 0, 12)
	appendChild := func(widget woxwidget.Widget) { children = append(children, widget) }

	messageBanner := func() woxwidget.Widget {
		return woxwidget.Container{
			Width:   contentWidth,
			Padding: woxwidget.Insets{Top: props.Theme.Scaled(8), Bottom: props.Theme.Scaled(8)},
			Child: woxcomponent.WoxHintBox(woxcomponent.HintBoxProps{
				Text:     props.Message,
				Width:    contentWidth,
				MaxLines: 3,
				Icon:     props.MessageIcon,
				Accent:   props.MessageColor,
				Theme:    props.Theme,
			}),
		}
	}
	if props.LoadingPlaceholder != "" {
		appendChild(woxwidget.Align{
			Width:      contentWidth,
			Height:     max(float32(220), props.Height-props.Theme.Scaled(120)),
			Horizontal: 0.5,
			Vertical:   0.5,
			Child:      woxwidget.Text{Value: props.LoadingPlaceholder, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsLabelFontSize)}, Color: props.Theme.TextSecondary},
		})
	} else if !props.Account.LoggedIn {
		appendChild(cloudIntro(props.Intro, props.Account, contentWidth, props.Theme))
		if props.Message != "" {
			appendChild(messageBanner())
		}
	} else {
		appendChild(woxcomponent.WoxPageHeader(woxcomponent.PageHeaderProps{
			Title: props.Title, Description: props.Description, Width: contentWidth, Theme: props.Theme,
		}))
		appendChild(woxcomponent.WoxSectionHeader(woxcomponent.SectionHeaderProps{Label: props.Account.SectionLabel, Width: contentWidth, Theme: props.Theme}))
		appendChild(cloudAccountCard(props.Account, contentWidth, 0, props.Theme))
		if props.Message != "" {
			appendChild(messageBanner())
		}
		if props.Offers.Visible && len(props.Offers.Offers) > 0 {
			appendChild(woxcomponent.WoxSectionHeader(woxcomponent.SectionHeaderProps{Label: props.Offers.SectionLabel, Width: contentWidth, Theme: props.Theme}))
			appendChild(woxwidget.Container{Width: contentWidth, Padding: woxwidget.Insets{Top: props.Theme.Scaled(8), Bottom: props.Theme.Scaled(16)}, Child: cloudOfferCards(props.Offers.Offers, contentWidth, props.Theme)})
		}
	}

	if props.LoadingPlaceholder == "" && props.Account.LoggedIn {
		appendChild(woxcomponent.WoxSectionHeader(woxcomponent.SectionHeaderProps{Label: props.Sync.SectionLabel, Width: contentWidth, Theme: props.Theme}))
		appendChild(cloudSyncCard(props.Sync, contentWidth, props.Theme))
		if props.Storage.Visible || props.Backups.Visible {
			sectionLabel := props.Storage.SectionLabel
			if sectionLabel == "" {
				sectionLabel = props.Backups.SectionLabel
			}
			appendChild(woxcomponent.WoxSectionHeader(woxcomponent.SectionHeaderProps{
				Label: sectionLabel, Width: contentWidth, Theme: props.Theme,
			}))
			if props.Storage.Visible {
				appendChild(cloudStorageCard(props.Storage, contentWidth, props.Theme))
			}
			if props.Backups.Visible {
				appendChild(cloudPluginBackupsRow(props.Backups, contentWidth, props.Theme))
			}
		}
		appendChild(cloudDeviceHeader(props.Devices, contentWidth, props.Theme))
		appendChild(cloudDeviceCard(props.Devices, contentWidth, props.Theme))
		appendChild(cloudSyncOptions(props.Options, props.ConfigNotes, contentWidth, props.Theme))
	}

	page := SettingsPage(SettingsPageProps{Theme: props.Theme,
		ID: "cloud-page-scroll", Width: props.Width, Height: props.Height, Children: children,
		Gap: 4,
	})
	if props.ActionMenu == nil {
		return page
	}
	menuLeft := max(float32(20), props.Width-236)
	menuTop := props.ActionMenu.Top
	menuWidth := float32(196)
	if props.ActionMenu.Modal {
		menuWidth = 320
		menuLeft = max(float32(20), (props.Width-menuWidth)/2)
		menuTop = max(float32(20), (props.Height-min(float32(420), float32(len(props.ActionMenu.Items))*40+12))/2)
	}
	return woxwidget.Stack{Width: props.Width, Height: props.Height, Children: []woxwidget.StackChild{
		{Child: page},
		{Child: woxwidget.Gesture{ID: "cloud-action-menu-shade", OnTap: props.OnCloseMenu, Child: woxwidget.Container{Width: props.Width, Height: props.Height}}},
		{Left: menuLeft, Top: menuTop, Child: cloudActionMenu(*props.ActionMenu, menuWidth, props.Theme)},
	}}
}

// cloudIntro presents the centered signed-out hero, optional sync guidance, and server-driven offer cards.
func cloudIntro(props CloudIntroProps, account CloudAccountProps, width float32, theme woxcomponent.ControlTheme) woxwidget.Widget {
	children := []woxwidget.Widget{
		cloudIntroHero(props, account, width, theme),
	}
	if props.Guide.DriveTitle != "" || len(props.Guide.WhenItems) > 0 {
		children = append(children, cloudIntroGuide(props.Guide, width, theme))
	}
	if len(props.Offers) > 0 {
		children = append(children, cloudOfferCards(props.Offers, width, theme))
	}
	return woxwidget.Container{Width: width, Child: woxwidget.Flex{
		Axis: woxwidget.Vertical, Gap: theme.Scaled(16), Children: children,
	}}
}

// cloudIntroGuide renders the quiet cloud-drive recommendation and when-to-use bullets above offer cards.
func cloudIntroGuide(guide CloudSyncGuideProps, width float32, theme woxcomponent.ControlTheme) woxwidget.Widget {
	style := newTableSurfaceStyle(theme)
	padX, padY := theme.Scaled(16), theme.Scaled(14)
	innerWidth := max(float32(0), width-2*padX-2*tableSurfaceBorderWidth)

	sections := make([]woxwidget.Widget, 0, 3)
	hasDriveSection := guide.DriveTitle != "" || guide.DriveDescription != ""
	if hasDriveSection {
		titleChildren := []woxwidget.Widget{
			woxwidget.Text{Value: guide.DriveTitle, Style: woxui.TextStyle{Size: theme.Scaled(14), Weight: woxui.FontWeightSemibold}, Color: theme.Text},
		}
		if guide.DriveBadge != "" {
			titleChildren = append(titleChildren, woxcomponent.WoxTag(guide.DriveBadge, theme.Success, theme))
		}
		textChildren := []woxwidget.Widget{
			woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: theme.Scaled(8), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: titleChildren},
		}
		if guide.DriveDescription != "" {
			textChildren = append(textChildren, woxwidget.TextBlock{
				Value: guide.DriveDescription, LineHeight: theme.Scaled(18),
				Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.TextSecondary,
			})
		}
		leftText := woxwidget.Flex{Axis: woxwidget.Vertical, Gap: theme.Scaled(4), Children: textChildren}
		var topSection woxwidget.Widget = leftText
		if guide.DriveActionLabel != "" {
			action := woxcomponent.WoxButton(woxcomponent.ButtonProps{
				ID: "cloud-intro-open-backup", Label: guide.DriveActionLabel, Variant: woxcomponent.ButtonSecondary, OnTap: guide.OnOpenBackup, Theme: theme,
			})
			if innerWidth >= theme.Scaled(480) {
				topSection = woxwidget.Flex{
					Axis: woxwidget.Horizontal, Gap: theme.Scaled(16), CrossAxisAlignment: woxwidget.CrossAxisCenter,
					Children: []woxwidget.Widget{woxwidget.Expanded{Child: leftText}, action},
				}
			} else {
				topSection = woxwidget.Flex{
					Axis: woxwidget.Vertical, Gap: theme.Scaled(12), CrossAxisAlignment: woxwidget.CrossAxisStart,
					Children: []woxwidget.Widget{leftText, action},
				}
			}
		}
		sections = append(sections, topSection)
	}

	whenChildren := make([]woxwidget.Widget, 0, 2)
	if guide.WhenTitle != "" {
		whenChildren = append(whenChildren, woxwidget.TextBlock{
			Value: guide.WhenTitle, LineHeight: theme.Scaled(18),
			Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightSemibold}, Color: theme.Text,
		})
	}
	bullets := make([]woxwidget.Widget, 0, len(guide.WhenItems))
	for _, item := range guide.WhenItems {
		if item == "" {
			continue
		}
		bullets = append(bullets, woxwidget.Flex{
			Axis: woxwidget.Horizontal, Gap: theme.Scaled(8), CrossAxisAlignment: woxwidget.CrossAxisStart,
			Children: []woxwidget.Widget{
				woxwidget.TextBlock{
					Value: "•", ShrinkWrap: true, LineHeight: theme.Scaled(18),
					Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.TextSecondary,
				},
				woxwidget.Expanded{Child: woxwidget.TextBlock{
					Value: item, LineHeight: theme.Scaled(18),
					Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.TextSecondary,
				}},
			},
		})
	}
	if len(bullets) > 0 {
		whenChildren = append(whenChildren, woxwidget.Flex{Axis: woxwidget.Vertical, Gap: theme.Scaled(4), Children: bullets})
	}
	if len(whenChildren) > 0 {
		if hasDriveSection {
			sections = append(sections, woxwidget.Container{Width: innerWidth, Height: tableSurfaceBorderWidth, Color: style.rowDivider})
		}
		sections = append(sections, woxwidget.Flex{Axis: woxwidget.Vertical, Gap: theme.Scaled(8), Children: whenChildren})
	}

	return woxwidget.Container{
		Width: width, Radius: woxcomponent.SettingsTableRadius, Color: style.bodyBackground, BorderColor: style.border, BorderWidth: tableSurfaceBorderWidth,
		Padding: woxwidget.Insets{Left: padX, Right: padX, Top: padY, Bottom: padY},
		Child:   woxwidget.Flex{Axis: woxwidget.Vertical, Gap: theme.Scaled(10), Children: sections},
	}
}

// cloudIntroHero renders a centered product hero with an icon/title row, primary trial CTA, and login action.
func cloudIntroHero(props CloudIntroProps, account CloudAccountProps, width float32, theme woxcomponent.ControlTheme) woxwidget.Widget {
	style := newTableSurfaceStyle(theme)
	primaryLabel := props.PrimaryCTALabel
	if primaryLabel == "" {
		primaryLabel = account.RegisterLabel
	}
	badgeSize := theme.Scaled(44)
	badge := woxwidget.Container{
		Width: badgeSize, Height: badgeSize, Radius: theme.Scaled(12),
		Color: style.headerBackground, BorderColor: style.border, BorderWidth: tableSurfaceBorderWidth,
		Child: cloudIntroIcon(props.HeroIcon, props.HeroFallback, 44, 24, theme),
	}
	headerRow := woxwidget.Flex{
		Axis: woxwidget.Horizontal, Gap: theme.Scaled(12), MainAxisAlignment: woxwidget.MainAxisCenter, CrossAxisAlignment: woxwidget.CrossAxisCenter,
		Children: []woxwidget.Widget{
			badge,
			woxwidget.Text{Value: props.Headline, Style: woxui.TextStyle{Size: theme.Scaled(24), Weight: woxui.FontWeightSemibold}, Color: theme.Text},
		},
	}
	actions := woxwidget.Container{
		Padding: woxwidget.Insets{Top: theme.Scaled(2)},
		Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: theme.Scaled(8), MainAxisAlignment: woxwidget.MainAxisCenter, Children: []woxwidget.Widget{
			woxcomponent.WoxButton(woxcomponent.ButtonProps{ID: "cloud-register", Label: primaryLabel, Disabled: !account.ActionsEnabled, Variant: woxcomponent.ButtonPrimary, OnTap: account.OnRegister, Theme: theme}),
			woxcomponent.WoxButton(woxcomponent.ButtonProps{ID: "cloud-login", Label: account.LoginLabel, Disabled: !account.ActionsEnabled, Variant: woxcomponent.ButtonSecondary, OnTap: account.OnLogin, Theme: theme}),
		}},
	}
	textMaxWidth := min(width, theme.Scaled(680))
	children := []woxwidget.Widget{
		headerRow,
		woxwidget.TextBlock{Value: props.Description, Width: textMaxWidth, Centered: true, LineHeight: theme.Scaled(20), Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsLabelFontSize)}, Color: theme.TextSecondary},
		actions,
	}
	if props.TrialBanner != "" {
		children = append(children, woxwidget.TextBlock{Value: props.TrialBanner, Width: textMaxWidth, Centered: true, LineHeight: theme.Scaled(18), Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.TextSecondary})
	}
	return woxwidget.Container{Width: width, Child: woxwidget.Flex{
		Axis: woxwidget.Vertical, Gap: theme.Scaled(8), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: children,
	}}
}

// cloudIntroIcon keeps informational glyphs quiet rather than framing them like controls.
func cloudIntroIcon(icon *woxui.Image, fallback string, size, iconSize float32, theme woxcomponent.ControlTheme) woxwidget.Widget {
	size, iconSize = theme.Scaled(size), theme.Scaled(iconSize)
	var mark woxwidget.Widget = woxwidget.Text{Value: fallback, Style: woxui.TextStyle{Size: iconSize}, Color: theme.TextSecondary}
	if icon != nil {
		mark = woxwidget.Image{Source: icon, Width: iconSize, Height: iconSize}
	}
	return woxwidget.Align{Width: size, Height: size, Horizontal: 0.5, Vertical: 0.5, Child: mark}
}

// cloudOfferCards lays out server-provided offers as equal-width cards: two columns when wide, one when narrow.
func cloudOfferCards(offers []CloudOfferCardProps, width float32, theme woxcomponent.ControlTheme) woxwidget.Widget {
	columns := 1
	if len(offers) > 1 && width >= theme.Scaled(620) {
		columns = 2
	}
	gap := theme.Scaled(16)
	cardWidth := (width - gap*float32(columns-1)) / float32(columns)
	children := make([]woxwidget.Widget, 0, len(offers))
	for _, offer := range offers {
		children = append(children, cloudOfferCard(offer, cardWidth, theme))
	}
	return woxwidget.Grid{Width: width, Columns: columns, ColumnGap: gap, RowGap: gap, CrossAxisAlignment: woxwidget.CrossAxisStretch, Children: children}
}

// cloudOfferCard renders one offer. Copy, price, badge, payment methods and features all come from the server,
// so changing the commercial policy needs no client release.
func cloudOfferCard(card CloudOfferCardProps, width float32, theme woxcomponent.ControlTheme) woxwidget.Widget {
	style := newTableSurfaceStyle(theme)
	border := style.border
	if card.Recommended {
		border = cloudAlpha(theme.Text, 190)
	}
	padX, padY := theme.Scaled(16), theme.Scaled(14)
	innerWidth := max(float32(0), width-2*padX-2*tableSurfaceBorderWidth)

	titleRow := []woxwidget.Widget{woxwidget.Expanded{Child: woxwidget.TextBlock{Value: card.Title, MaxLines: 1, Style: woxui.TextStyle{Size: theme.Scaled(15), Weight: woxui.FontWeightSemibold}, Color: theme.Text}}}
	if card.Badge != "" {
		badgeColor := theme.TextSecondary
		if card.Recommended {
			badgeColor = theme.Success
		}
		titleRow = append(titleRow, woxcomponent.WoxTag(card.Badge, badgeColor, theme))
	}
	priceRow := []woxwidget.Widget{woxwidget.Text{Value: card.Price, Style: woxui.TextStyle{Size: theme.Scaled(24), Weight: woxui.FontWeightSemibold}, Color: theme.Text}}
	if card.PeriodLabel != "" {
		priceRow = append(priceRow, woxwidget.Text{Value: card.PeriodLabel, Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsLabelFontSize)}, Color: theme.TextSecondary})
	}
	children := []woxwidget.Widget{
		woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: theme.Scaled(8), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: titleRow},
		woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: theme.Scaled(6), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: priceRow},
	}
	if card.Subtitle != "" {
		children = append(children, woxwidget.TextBlock{Value: card.Subtitle, LineHeight: theme.Scaled(18), Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.TextSecondary})
	}
	if len(card.PaymentMethods) > 0 {
		tags := make([]woxwidget.Widget, 0, len(card.PaymentMethods))
		for _, method := range card.PaymentMethods {
			tags = append(tags, woxcomponent.WoxTag(method, theme.TextSecondary, theme))
		}
		children = append(children, woxwidget.Wrap{Gap: theme.Scaled(6), RunGap: theme.Scaled(6), Children: tags})
	}
	if len(card.Features) > 0 {
		rows := make([]woxwidget.Widget, 0, len(card.Features))
		for _, feature := range card.Features {
			rows = append(rows, woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: theme.Scaled(8), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
				cloudIntroIcon(card.CheckIcon, "✓", 16, 12, theme),
				woxwidget.Expanded{Child: woxwidget.TextBlock{Value: feature, LineHeight: theme.Scaled(18), Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.Text}},
			}})
		}
		children = append(children,
			woxwidget.Container{Width: innerWidth, Height: tableSurfaceBorderWidth, Color: style.rowDivider},
			woxwidget.Flex{Axis: woxwidget.Vertical, Gap: theme.Scaled(6), Children: rows},
		)
	}
	if card.ShowCTA {
		variant := woxcomponent.ButtonSecondary
		if card.Recommended {
			variant = woxcomponent.ButtonPrimary
		}
		children = append(children, woxcomponent.WoxButton(woxcomponent.ButtonProps{
			ID: "cloud-offer-" + card.ID, Label: card.CTALabel, Width: innerWidth, Disabled: !card.CTAEnabled, Variant: variant, OnTap: card.OnTap, Theme: theme,
		}))
	}
	return woxwidget.Container{
		Width: width, Radius: woxcomponent.SettingsTableRadius, Color: style.bodyBackground, BorderColor: border, BorderWidth: tableSurfaceBorderWidth,
		Padding: woxwidget.Insets{Left: padX, Right: padX, Top: padY, Bottom: padY},
		Child:   woxwidget.Flex{Axis: woxwidget.Vertical, Gap: theme.Scaled(10), Children: children},
	}
}

func cloudAlpha(color woxui.Color, alpha uint8) woxui.Color {
	color.A = alpha
	return color
}

// cloudAccountCard presents signed-in account and subscription controls with wrapping help text.
func cloudAccountCard(props CloudAccountProps, width, height float32, theme woxcomponent.ControlTheme) woxwidget.Widget {
	const labelGap = float32(32)
	availableWidth := max(float32(0), width)
	labelWidth := min(props.LabelWidth, max(float32(220), availableWidth-labelGap-220))
	if labelWidth <= 0 {
		labelWidth = max(float32(220), width-390)
	}
	valueWidth := max(float32(220), availableWidth-labelWidth-labelGap)
	return woxwidget.Container{Width: width, Child: woxwidget.Flex{Axis: woxwidget.Vertical, Children: []woxwidget.Widget{
		woxwidget.Container{Width: availableWidth, Height: 34, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: labelGap, Children: []woxwidget.Widget{
			woxwidget.Container{Width: labelWidth, Height: 34, Padding: woxwidget.Insets{Top: 2}, Child: woxwidget.Text{Value: props.EmailLabel, Style: woxui.TextStyle{Size: theme.Scaled(13), Weight: woxui.FontWeightSemibold}, Color: theme.Text}},
			cloudValueAction("cloud-account-action", props.Email, valueWidth, props.OnOpenAccountMenu, theme),
		}}},
		cloudPlanRow(props, availableWidth, theme),
		cloudHelpField(woxcomponent.SettingFieldProps{
			Label: props.BillingLabel, Description: props.BillingTips, Width: availableWidth, LabelWidth: labelWidth, Gap: labelGap,
			Child: woxwidget.Align{Width: valueWidth, Height: 34, Horizontal: 1, Vertical: 0.5, Child: woxcomponent.WoxButton(woxcomponent.ButtonProps{
				ID: "cloud-support", Label: props.SupportLabel, Icon: props.SupportIcon, IconSize: 16, Width: props.ActionWidth,
				Disabled: !props.ActionsEnabled, Variant: woxcomponent.ButtonSecondary, OnTap: props.OnSupport, Theme: theme,
			})}, Theme: theme,
		}),
	}}}
}

// cloudPlanRow shows the entitlement summary on the left and its actions on the right, stacking them when narrow.
// The actions vary with the entitlement (trial, renew, redeem), so the row cannot use the fixed label/value grid.
func cloudPlanRow(props CloudAccountProps, width float32, theme woxcomponent.ControlTheme) woxwidget.Widget {
	titleChildren := []woxwidget.Widget{
		woxwidget.Text{Value: props.PlanLabel, Style: woxui.TextStyle{Size: theme.Scaled(13), Weight: woxui.FontWeightSemibold}, Color: theme.Text},
	}
	if props.PlanStatus != "" {
		titleChildren = append(titleChildren, woxcomponent.WoxTag(props.PlanStatus, props.PlanStatusColor, theme))
	}
	summaryChildren := []woxwidget.Widget{
		woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: theme.Scaled(8), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: titleChildren},
	}
	if props.PlanTips != "" {
		summaryChildren = append(summaryChildren, woxwidget.TextBlock{Value: props.PlanTips, LineHeight: theme.Scaled(18), Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.TextSecondary})
	}
	summary := woxwidget.Flex{Axis: woxwidget.Vertical, Gap: theme.Scaled(4), Children: summaryChildren}
	linkTheme := theme
	linkTheme.Text = theme.TextSecondary
	textAction := func(id, label string, onTap func()) woxwidget.Widget {
		return woxcomponent.WoxButton(woxcomponent.ButtonProps{
			ID:       id,
			Label:    label,
			Height:   theme.Scaled(28),
			Radius:   4,
			Padding:  woxwidget.Insets{Left: theme.Scaled(8), Right: theme.Scaled(8)},
			FontSize: woxcomponent.SettingsSecondaryFontSize,
			Disabled: !props.ActionsEnabled,
			Variant:  woxcomponent.ButtonText,
			OnTap:    onTap,
			Theme:    linkTheme,
		})
	}
	hoverBackground := theme.TextSecondary
	hoverBackground.A = uint8(float32(hoverBackground.A) * 0.1)
	actions := make([]woxwidget.Widget, 0, 5)
	if props.TrialLabel != "" {
		actions = append(actions, woxcomponent.WoxButton(woxcomponent.ButtonProps{
			ID:       "cloud-start-trial",
			Label:    props.TrialLabel,
			Disabled: !props.ActionsEnabled,
			Variant:  woxcomponent.ButtonPrimary,
			OnTap:    props.OnTrial,
			Theme:    theme,
		}))
	}
	if props.RenewLabel != "" {
		actions = append(actions, textAction("cloud-renew", props.RenewLabel, props.OnRenew))
	}
	if props.RenewLabel != "" && props.RedeemLabel != "" {
		actions = append(actions, woxwidget.Container{Width: 1, Height: theme.Scaled(12), Color: cloudAlpha(theme.ChromeText, 38)})
	}
	if props.RedeemLabel != "" {
		actions = append(actions, textAction("cloud-redeem", props.RedeemLabel, props.OnRedeem))
	}
	actions = append(actions, woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
		ID: "cloud-plan-action", Label: props.PlanStatus, Icon: woxcomponent.WoxDropdownIndicator(28, 28, cloudAlpha(theme.Text, 194)), Width: 28, Height: 28, Radius: 6,
		HoverBackground: hoverBackground, FocusRingColor: theme.Focus, OnTap: props.OnOpenSubscriptionMenu,
	}))
	actionRow := woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: theme.Scaled(4), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: actions}
	if width < theme.Scaled(620) {
		return woxwidget.Container{Width: width, Padding: woxwidget.Insets{Bottom: cloudHelpRowBottom}, Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: theme.Scaled(10), Children: []woxwidget.Widget{summary, actionRow}}}
	}
	return woxwidget.Container{Width: width, Padding: woxwidget.Insets{Bottom: cloudHelpRowBottom}, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: theme.Scaled(16), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
		woxwidget.Expanded{Child: summary}, actionRow,
	}}}
}

// cloudValueAction right-aligns an account value and the shared dropdown indicator on one center line.
func cloudValueAction(id, value string, width float32, onTap func(), theme woxcomponent.ControlTheme) woxwidget.Widget {
	hoverBackground := theme.TextSecondary
	hoverBackground.A = uint8(float32(hoverBackground.A) * 0.1)
	return woxwidget.Align{Width: width, Height: 34, Horizontal: 1, Vertical: 0.5, Child: woxwidget.Flex{
		Axis: woxwidget.Horizontal, Gap: 6, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			woxwidget.Text{Value: value, Style: woxui.TextStyle{Size: theme.Scaled(13), Weight: woxui.FontWeightSemibold}, Color: theme.Text},
			woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
				ID: id, Label: value, Icon: woxcomponent.WoxDropdownIndicator(28, 28, cloudAlpha(theme.Text, 194)), Width: 28, Height: 28, Radius: 6,
				HoverBackground: hoverBackground, FocusRingColor: theme.Focus, OnTap: onTap,
			}),
		},
	}}
}

// cloudSyncCard separates state from detail and lets errors wrap without clipping.
func cloudSyncCard(props CloudSyncProps, width float32, theme woxcomponent.ControlTheme) woxwidget.Widget {
	return woxwidget.Container{Width: width, Padding: woxwidget.Insets{Top: theme.Scaled(8), Bottom: theme.Scaled(20)}, Child: woxwidget.Flex{
		Axis: woxwidget.Horizontal, Gap: theme.Scaled(12), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			woxwidget.Image{Source: props.StatusIcon, Width: theme.Scaled(24), Height: theme.Scaled(24)},
			woxwidget.Expanded{Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: theme.Scaled(4), Children: []woxwidget.Widget{
				woxwidget.TextBlock{Value: props.Label, Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightSemibold}, Color: theme.Text},
				woxwidget.TextBlock{Value: props.Detail, Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize)}, LineHeight: theme.Scaled(18), Color: props.Color},
			}}},
			woxcomponent.WoxButton(woxcomponent.ButtonProps{ID: "cloud-sync", Label: props.ButtonLabel, Icon: props.ButtonIcon, IconSize: 16, Width: props.ActionWidth, Disabled: !props.ButtonEnabled, Variant: woxcomponent.ButtonSecondary, OnTap: props.OnSync, Theme: theme}),
		},
	}}
}

func cloudStorageCard(props CloudStorageProps, width float32, theme woxcomponent.ControlTheme) woxwidget.Widget {
	if !props.Eligible {
		return woxwidget.Container{
			Width:   width,
			Padding: woxwidget.Insets{Top: theme.Scaled(8), Bottom: theme.Scaled(20)},
			Child: woxwidget.TextBlock{
				Value:      props.IneligiblePrompt,
				LineHeight: theme.Scaled(18),
				Style:      woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize)},
				Color:      theme.TextSecondary,
			},
		}
	}

	titleText := props.SectionLabel
	if props.Loaded && props.SummaryText != "" {
		titleText = props.SummaryText
	} else if !props.Loaded && props.Error == "" && props.LoadingLabel != "" {
		titleText = props.LoadingLabel
	}
	titleChildren := []woxwidget.Widget{
		woxwidget.TextBlock{
			Value: titleText,
			Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightSemibold},
			Color: theme.Text,
		},
	}
	if props.Tips != "" {
		titleChildren = append(titleChildren, woxwidget.TextBlock{
			Value:      props.Tips,
			LineHeight: theme.Scaled(18),
			Style:      woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize)},
			Color:      theme.TextSecondary,
		})
	}
	manage := woxcomponent.WoxButton(woxcomponent.ButtonProps{
		ID: "cloud-storage-manage", Label: props.ManageLabel, Icon: props.ManageIcon, IconSize: 16, Width: props.ActionWidth,
		Disabled: !props.ManageEnabled, Variant: woxcomponent.ButtonSecondary, OnTap: props.OnManage, Theme: theme,
	})

	children := make([]woxwidget.Widget, 0, 8)
	children = append(children, woxwidget.Flex{
		Axis:               woxwidget.Horizontal,
		Gap:                theme.Scaled(16),
		CrossAxisAlignment: woxwidget.CrossAxisCenter,
		Children: []woxwidget.Widget{
			woxwidget.Expanded{Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: theme.Scaled(4), Children: titleChildren}},
			manage,
		},
	})

	if props.GraceBanner != "" {
		children = append(children, woxwidget.Container{
			Padding: woxwidget.Insets{Left: theme.Scaled(12), Right: theme.Scaled(12), Top: theme.Scaled(8), Bottom: theme.Scaled(8)},
			Color:   cloudAlpha(theme.Warning, 32),
			Radius:  theme.Scaled(6),
			Child: woxwidget.TextBlock{
				Value:      props.GraceBanner,
				LineHeight: theme.Scaled(18),
				Style:      woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize), Weight: woxui.FontWeightSemibold},
				Color:      theme.Warning,
			},
		})
	}

	if props.Error != "" {
		children = append(children, woxwidget.Flex{
			Axis:               woxwidget.Horizontal,
			Gap:                theme.Scaled(12),
			CrossAxisAlignment: woxwidget.CrossAxisCenter,
			Children: []woxwidget.Widget{
				woxwidget.Expanded{Child: woxwidget.TextBlock{Value: props.Error, LineHeight: theme.Scaled(18), Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.Error}},
				woxcomponent.WoxButton(woxcomponent.ButtonProps{
					ID: "cloud-storage-retry", Label: props.RetryLabel, Width: props.ActionWidth, Variant: woxcomponent.ButtonSecondary, OnTap: props.OnRefresh, Theme: theme,
				}),
			},
		})
	}

	if props.Loaded {
		// Segmented progress bar
		barHeight := theme.Scaled(8)
		segWidgets := make([]woxwidget.Widget, 0, len(props.Segments)+1)
		var usedFrac float32
		for _, seg := range props.Segments {
			if seg.Fraction <= 0 {
				continue
			}
			f := seg.Fraction
			if usedFrac+f > 1 {
				f = 1 - usedFrac
			}
			if f <= 0 {
				continue
			}
			usedFrac += f
			segWidgets = append(segWidgets, woxwidget.Container{
				Width:  width * f,
				Height: barHeight,
				Color:  seg.Color,
			})
		}
		if usedFrac < 1 {
			segWidgets = append(segWidgets, woxwidget.Expanded{
				Child: woxwidget.Container{Height: barHeight, Color: cloudAlpha(theme.ChromeText, 24)},
			})
		}
		children = append(children, woxwidget.Container{
			Width:  width,
			Height: barHeight,
			Radius: theme.Scaled(4),
			Child:  woxwidget.Flex{Axis: woxwidget.Horizontal, Children: segWidgets},
		})

		// Footer row: Segment legend on the left, object count on the right.
		if len(props.Segments) > 0 || props.ObjectsText != "" {
			var legendWidget woxwidget.Widget = woxwidget.Container{}
			if len(props.Segments) > 0 {
				legendItems := make([]woxwidget.Widget, 0, len(props.Segments))
				for _, seg := range props.Segments {
					legendItems = append(legendItems, woxwidget.Flex{
						Axis:               woxwidget.Horizontal,
						Gap:                theme.Scaled(6),
						CrossAxisAlignment: woxwidget.CrossAxisCenter,
						Children: []woxwidget.Widget{
							woxwidget.Container{Width: theme.Scaled(8), Height: theme.Scaled(8), Radius: theme.Scaled(4), Color: seg.Color},
							woxwidget.Text{Value: seg.Label, Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.TextSecondary},
						},
					})
				}
				legendWidget = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: theme.Scaled(14), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: legendItems}
			}
			children = append(children, woxwidget.Flex{
				Axis:               woxwidget.Horizontal,
				Gap:                theme.Scaled(12),
				CrossAxisAlignment: woxwidget.CrossAxisCenter,
				Children: []woxwidget.Widget{
					woxwidget.Expanded{Child: legendWidget},
					woxwidget.Text{Value: props.ObjectsText, Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.TextSecondary},
				},
			})
		}

		if props.StatusMessage != "" {
			children = append(children, woxwidget.TextBlock{
				Value:      props.StatusMessage,
				LineHeight: theme.Scaled(18),
				Style:      woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize), Weight: woxui.FontWeightSemibold},
				Color:      props.StatusColor,
			})
		}
		if props.DedupNote != "" {
			children = append(children, woxwidget.TextBlock{Value: props.DedupNote, LineHeight: theme.Scaled(16), Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.TextSecondary})
		}
		if props.SoftDeletedNote != "" {
			children = append(children, woxwidget.TextBlock{Value: props.SoftDeletedNote, LineHeight: theme.Scaled(16), Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.TextSecondary})
		}
	}

	return woxwidget.Container{
		Width:   width,
		Padding: woxwidget.Insets{Top: theme.Scaled(8), Bottom: theme.Scaled(20)},
		Child:   woxwidget.Flex{Axis: woxwidget.Vertical, Gap: theme.Scaled(10), Children: children},
	}
}

// cloudDeviceHeader renders the device section title and help block below the divider.
func cloudDeviceHeader(props CloudDevicesProps, width float32, theme woxcomponent.ControlTheme) woxwidget.Widget {
	label, size := woxcomponent.SettingsChromeLabel(fmt.Sprintf("%s · %d", props.SectionLabel, len(props.Items)))
	headerChildren := []woxwidget.Widget{
		woxwidget.TextBlock{Value: label, Style: woxui.TextStyle{Size: theme.Scaled(size), Weight: woxui.FontWeightSemibold}, Color: theme.TextSecondary},
	}
	if props.Tips != "" {
		headerChildren = append(headerChildren, woxwidget.TextBlock{Value: props.Tips, LineHeight: theme.Scaled(18), Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.TextSecondary})
	}
	return woxwidget.Container{Width: width, Child: woxwidget.Flex{Axis: woxwidget.Vertical, Children: []woxwidget.Widget{
		woxwidget.Container{Width: width, Height: 1, Color: cloudAlpha(theme.ChromeText, 26)},
		woxwidget.Container{Width: width, Padding: woxwidget.Insets{Top: theme.Scaled(16), Bottom: theme.Scaled(12)}, Child: woxwidget.Flex{
			Axis: woxwidget.Vertical, Gap: theme.Scaled(12), Children: headerChildren,
		}},
	}}}
}

// cloudHelpField is a settings row whose help text wraps and keeps a gap before the next title.
func cloudHelpField(props woxcomponent.SettingFieldProps) woxwidget.Widget {
	props.Height = woxcomponent.SettingsRowHeight
	props.Padding = woxwidget.Insets{Bottom: cloudHelpRowBottom}
	return woxcomponent.WoxSettingField(props)
}

// cloudDeviceCard stacks activity beneath device details when the settings pane is narrow.
func cloudDeviceCard(props CloudDevicesProps, width float32, theme woxcomponent.ControlTheme) woxwidget.Widget {
	stacked := width < theme.Scaled(520)
	rows := make([]woxwidget.Widget, 0, len(props.Items))
	dateWidth := theme.Scaled(160)
	// Reserve one action column so free-plan revoke buttons cannot shift activity dates.
	actionWidth := float32(0)
	for _, item := range props.Items {
		if item.ShowRevoke {
			actionWidth = max(actionWidth, theme.Scaled(cloudFormButtonWidth(item.RevokeLabel, false)))
		}
	}
	for _, item := range props.Items {
		nameChildren := []woxwidget.Widget{woxwidget.Flexible{Child: woxwidget.TextBlock{Value: item.Name, MaxLines: 1, ShrinkWrap: true, Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightSemibold}, Color: theme.Text}}}
		if item.CurrentLabel != "" {
			nameChildren = append(nameChildren, woxcomponent.WoxTag(item.CurrentLabel, theme.TextSecondary, theme))
		}
		labels := []woxwidget.Widget{
			woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: theme.Scaled(8), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: nameChildren},
			woxwidget.Text{Value: item.Detail, Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.TextSecondary},
		}
		if stacked {
			labels = append(labels, woxwidget.TextBlock{Value: props.LastActiveLabel + " · " + item.LastSeen, Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.TextSecondary})
		}
		children := []woxwidget.Widget{
			woxwidget.Image{Source: item.Icon, Width: theme.Scaled(24), Height: theme.Scaled(24)},
			woxwidget.Expanded{Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: theme.Scaled(4), Children: labels}},
		}
		if !stacked {
			children = append(children, woxwidget.Align{Width: dateWidth, Height: theme.Scaled(40), Horizontal: 1, Vertical: 0.5, Child: woxwidget.Text{Value: item.LastSeen, Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.TextSecondary}})
		}
		if actionWidth > 0 {
			var action woxwidget.Widget = woxwidget.Container{Width: actionWidth}
			if item.ShowRevoke {
				action = woxcomponent.WoxButton(woxcomponent.ButtonProps{ID: item.ID, Label: item.RevokeLabel, Width: actionWidth, Disabled: !item.RevokeEnabled, Variant: woxcomponent.ButtonSecondary, OnTap: item.OnRevoke, Theme: theme})
			}
			children = append(children, action)
		}
		row := woxwidget.Container{Width: width, Padding: woxwidget.Insets{Top: theme.Scaled(8), Bottom: theme.Scaled(12)}, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: theme.Scaled(12), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: children}}
		rows = append(rows, row)
	}
	if len(props.Items) == 0 {
		rows = append(rows, woxwidget.Container{Width: width, Padding: woxwidget.UniformInsets(theme.Scaled(12)), Child: woxwidget.Text{Value: props.EmptyLabel, Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.TextSecondary}})
	}
	return woxwidget.Container{Width: width, Child: woxwidget.Flex{Axis: woxwidget.Vertical, Children: rows}}
}

// cloudSyncOptions groups the shortcut policy, plugin exclusion settings, and config sync notes trigger.
func cloudSyncOptions(props CloudSyncOptionsProps, configNotes CloudConfigNotesProps, width float32, theme woxcomponent.ControlTheme) woxwidget.Widget {
	children := make([]woxwidget.Widget, 0, 3+len(props.Groups))
	children = append(children, woxcomponent.WoxSectionHeader(woxcomponent.SectionHeaderProps{Label: props.SectionLabel, Width: width, Theme: theme}))
	for _, group := range props.Groups {
		children = append(children, cloudSyncOptionGroup(group, width, theme))
	}
	children = append(children, cloudPluginExclusionsCard(props.Plugins, width, 0, theme))
	if configNotes.SectionLabel != "" {
		children = append(children, cloudConfigNotesSummaryRow(configNotes, width, theme))
	}
	return woxwidget.Container{Width: width, Padding: woxwidget.Insets{Bottom: theme.Scaled(24)}, Child: woxwidget.Flex{
		Axis: woxwidget.Vertical, Gap: theme.Scaled(4), Children: children,
	}}
}

// cloudSyncOptionGroup renders a visual group header with a bordered list of independent toggles.
func cloudSyncOptionGroup(group CloudSyncOptionGroupProps, width float32, theme woxcomponent.ControlTheme) woxwidget.Widget {
	style := newTableSurfaceStyle(theme)
	innerWidth := max(float32(0), width-2*tableSurfaceBorderWidth)

	rows := make([]woxwidget.Widget, 0, len(group.Items)*2)
	for index, item := range group.Items {
		if index > 0 {
			rows = append(rows, woxwidget.Container{Width: innerWidth, Height: tableSurfaceBorderWidth, Color: style.rowDivider})
		}
		rows = append(rows, cloudSyncOptionRow(item, innerWidth, theme))
	}

	headerChildren := []woxwidget.Widget{
		woxwidget.Text{
			Value: group.Title,
			Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightSemibold},
			Color: theme.Text,
		},
	}
	if group.Description != "" {
		headerChildren = append(headerChildren, woxwidget.TextBlock{
			Value:      group.Description,
			Width:      width,
			LineHeight: theme.Scaled(18),
			Style:      woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize)},
			Color:      theme.TextSecondary,
		})
	}

	return woxwidget.Container{
		Width:   width,
		Padding: woxwidget.Insets{Top: theme.Scaled(8), Bottom: theme.Scaled(16)},
		Child: woxwidget.Flex{
			Axis: woxwidget.Vertical,
			Gap:  theme.Scaled(12),
			Children: []woxwidget.Widget{
				woxwidget.Flex{Axis: woxwidget.Vertical, Gap: theme.Scaled(4), Children: headerChildren},
				woxwidget.Container{
					Width:       width,
					Radius:      woxcomponent.SettingsTableRadius,
					Color:       style.bodyBackground,
					BorderColor: style.border,
					BorderWidth: tableSurfaceBorderWidth,
					Child:       woxwidget.Flex{Axis: woxwidget.Vertical, Children: rows},
				},
			},
		},
	}
}

func cloudSyncOptionRow(item CloudSyncOptionToggleProps, width float32, theme woxcomponent.ControlTheme) woxwidget.Widget {
	disabled := item.OnToggle == nil
	titleColor := theme.Text
	if disabled {
		titleColor = theme.TextSecondary
	}
	labelChildren := []woxwidget.Widget{
		woxwidget.Text{
			Value: item.Title,
			Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightSemibold},
			Color: titleColor,
		},
	}
	if item.Description != "" {
		labelChildren = append(labelChildren, woxwidget.TextBlock{
			Value:      item.Description,
			LineHeight: theme.Scaled(18),
			Style:      woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsHelpFontSize)},
			Color:      theme.TextSecondary,
		})
	}
	switchControl := woxcomponent.WoxSwitch(woxcomponent.SwitchProps{
		ID:       "setting-switch-" + item.ID,
		Label:    item.Title,
		Value:    item.Enabled,
		Disabled: disabled,
		Theme:    theme,
		OnChange: func(next bool) {
			if item.OnToggle != nil {
				item.OnToggle(next)
			}
		},
	})
	return woxwidget.Container{
		Width: width,
		Padding: woxwidget.Insets{
			Left:   theme.Scaled(16),
			Right:  theme.Scaled(16),
			Top:    theme.Scaled(12),
			Bottom: theme.Scaled(12),
		},
		Child: woxwidget.Flex{
			Axis:               woxwidget.Horizontal,
			Gap:                theme.Scaled(24),
			CrossAxisAlignment: woxwidget.CrossAxisCenter,
			Children: []woxwidget.Widget{
				woxwidget.Expanded{Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: theme.Scaled(4), Children: labelChildren}},
				switchControl,
			},
		},
	}
}

// cloudPluginExclusionsCard owns the bounded exclusion list and its scroll surface.
func cloudPluginExclusionsCard(props CloudPluginExclusionsProps, width, height float32, theme woxcomponent.ControlTheme) woxwidget.Widget {
	rows := make([]FormTableRow, 0, len(props.Items))
	for index, item := range props.Items {
		rows = append(rows, FormTableRow{Index: index, Cells: []FormTableCell{{Text: item.Name, Icon: item.Icon, IconSize: 18}}})
	}
	return FormTableField(FormTableFieldProps{
		ID: "cloud-plugin-exclusions", Title: props.SectionLabel, Description: props.Tips, Width: width, Height: height, MaxHeight: 260, ExpandRows: true, InlineTitle: true,
		Columns: []FormTableColumn{{Label: props.ColumnLabel}}, Rows: rows, HideEditAction: true, HideCloneAction: true,
		AddLabel: props.AddLabel, OperationLabel: props.OperationLabel,
		AddIcon: props.AddIcon, DeleteIcon: props.DeleteIcon,
		HeaderWeight: woxui.FontWeightSemibold, Theme: theme, OnAdd: props.OnAdd,
		OnDeleteRow: func(index int) {
			if index >= 0 && index < len(props.Items) {
				props.Items[index].OnDelete()
			}
		},
	})
}

// cloudConfigNotesSummaryRow keeps the main Cloud Sync page compact by opening the full caveats table in a modal.
func cloudConfigNotesSummaryRow(props CloudConfigNotesProps, width float32, theme woxcomponent.ControlTheme) woxwidget.Widget {
	label := props.ViewLabel
	if label == "" {
		label = "View"
	}
	style := newTableSurfaceStyle(theme)

	titleChildren := []woxwidget.Widget{
		woxwidget.Flexible{Child: woxwidget.TextBlock{
			Value:      props.SectionLabel,
			MaxLines:   1,
			ShrinkWrap: true,
			Style:      woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightSemibold},
			Color:      theme.Text,
		}},
	}
	if props.CountLabel != "" {
		titleChildren = append(titleChildren, woxwidget.Text{
			Value: "· " + props.CountLabel,
			Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize)},
			Color: theme.TextSecondary,
		})
	}

	summaryChildren := []woxwidget.Widget{
		woxwidget.Flex{
			Axis:               woxwidget.Horizontal,
			Gap:                theme.Scaled(6),
			CrossAxisAlignment: woxwidget.CrossAxisCenter,
			Children:           titleChildren,
		},
	}
	if props.Tips != "" {
		summaryChildren = append(summaryChildren, woxwidget.TextBlock{
			Value: props.Tips, LineHeight: theme.Scaled(18),
			Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.TextSecondary,
		})
	}

	rowChildren := make([]woxwidget.Widget, 0, 3)
	if props.InfoIcon != nil {
		badgeSize := theme.Scaled(28)
		iconSize := theme.Scaled(14)
		rowChildren = append(rowChildren, woxwidget.Container{
			Width:  badgeSize,
			Height: badgeSize,
			Radius: 6,
			Color:  theme.InputBackground,
			Child: woxwidget.Align{
				Width:      badgeSize,
				Height:     badgeSize,
				Horizontal: 0.5,
				Vertical:   0.5,
				Child:      woxwidget.Image{Source: props.InfoIcon, Width: iconSize, Height: iconSize, Fit: woxwidget.ImageFitContain},
			},
		})
	}
	rowChildren = append(rowChildren,
		woxwidget.Expanded{Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: theme.Scaled(4), Children: summaryChildren}},
		woxcomponent.WoxButton(woxcomponent.ButtonProps{
			ID: "cloud-config-notes-open", Label: label, Variant: woxcomponent.ButtonSecondary, OnTap: props.OnOpen, Theme: theme,
		}),
	)

	card := woxwidget.Container{
		Width:       width,
		Radius:      woxcomponent.SettingsTableRadius,
		Color:       style.bodyBackground,
		BorderColor: style.border,
		BorderWidth: tableSurfaceBorderWidth,
		Padding: woxwidget.Insets{
			Left:   theme.Scaled(16),
			Right:  theme.Scaled(16),
			Top:    theme.Scaled(14),
			Bottom: theme.Scaled(14),
		},
		Child: woxwidget.Flex{
			Axis:               woxwidget.Horizontal,
			Gap:                theme.Scaled(12),
			CrossAxisAlignment: woxwidget.CrossAxisCenter,
			Children:           rowChildren,
		},
	}
	return woxwidget.Container{
		Width:   width,
		Padding: woxwidget.Insets{Top: theme.Scaled(12)},
		Child:   card,
	}
}

// CloudConfigNotesDialog renders the configuration sync caveats table inside a modal overlay.
func CloudConfigNotesDialog(props CloudConfigNotesDialogProps) woxwidget.Widget {
	s := props.Theme.Scaled
	pad := s(24)
	bodyGap := s(16)
	actionsHeight := s(woxcomponent.SettingsControlHeight)
	panelWidth := max(s(320), min(s(680), props.Width-s(64)))
	maxPanelHeight := max(s(280), min(s(580), props.Height-s(64)))
	innerWidth := max(float32(0), panelWidth-pad*2)

	headerHeight := s(20)
	headerChildren := []woxwidget.Widget{
		woxwidget.TextBlock{Value: props.Notes.SectionLabel, Width: innerWidth, MaxLines: 1, MinLineHeight: s(20),
			Style: woxui.TextStyle{Size: s(16), Weight: woxui.FontWeightSemibold}, Color: props.Theme.Text},
	}
	if props.Notes.Tips != "" {
		estimatedTipsWidth := float32(0)
		for _, r := range props.Notes.Tips {
			if r > 127 {
				estimatedTipsWidth += s(12)
			} else {
				estimatedTipsWidth += s(6.5)
			}
		}
		tipsLines := float32(1)
		if innerWidth > 0 && estimatedTipsWidth > innerWidth {
			tipsLines = 2
		}
		headerHeight += s(6) + tipsLines*s(18)
		headerChildren = append(headerChildren, woxwidget.TextBlock{Value: props.Notes.Tips, Width: innerWidth, MaxLines: 2, LineHeight: s(18),
			Style: woxui.TextStyle{Size: s(12)}, Color: props.Theme.TextSecondary})
	}

	const tableTopPad = float32(6)
	maxTableGridHeight := max(float32(120), maxPanelHeight-pad*2-headerHeight-actionsHeight-bodyGap*2-tableTopPad)
	gridHeight := formTableGridHeight(len(props.Notes.Items), int(maxTableGridHeight))
	tableHeight := gridHeight + tableTopPad
	panelHeight := min(maxPanelHeight, pad*2+headerHeight+bodyGap+tableHeight+bodyGap+actionsHeight)

	rows := make([]FormTableRow, 0, len(props.Notes.Items))
	for index, note := range props.Notes.Items {
		rows = append(rows, FormTableRow{Index: index, Cells: []FormTableCell{{Text: note.Item}, {Text: note.Mode, Tooltip: note.Tooltip}}})
	}
	table := FormTableField(FormTableFieldProps{
		ID: "cloud-config-notes", Width: innerWidth, Height: tableHeight, MaxHeight: int(gridHeight), InlineTitle: true, ReadOnly: true,
		Columns: []FormTableColumn{{Label: props.Notes.ItemLabel}, {Label: props.Notes.ModeLabel, Width: 220}}, Rows: rows,
		InfoIcon: props.Notes.InfoIcon, HeaderWeight: woxui.FontWeightSemibold, Theme: props.Theme, OnTooltip: props.Notes.OnTooltip,
	})
	closeLabel := props.Notes.CloseLabel
	if closeLabel == "" {
		closeLabel = "Close"
	}
	actions := woxwidget.Align{
		Width: innerWidth, Height: actionsHeight, Horizontal: 1, Vertical: 0.5,
		Child: woxcomponent.WoxButton(woxcomponent.ButtonProps{
			ID: "cloud-config-notes-close", Label: closeLabel, Variant: woxcomponent.ButtonPrimary, OnTap: props.Notes.OnClose, Theme: props.Theme,
		}),
	}
	return woxcomponent.WoxDialog(woxcomponent.DialogProps{
		ID: "cloud-config-notes-dialog", Label: props.Notes.SectionLabel, Width: panelWidth, Height: panelHeight, InitialFocus: "cloud-config-notes-close",
		OverlayWidth: props.Width, OverlayHeight: props.Height, BackdropID: "cloud-config-notes-backdrop", BackdropColor: woxui.Color{R: 0, G: 0, B: 0, A: 112},
		Radius: 16, Padding: woxwidget.UniformInsets(pad), BorderColor: props.Theme.Border, BorderWidth: 1, Theme: props.Theme,
		OnEscape: props.Notes.OnClose, OnBackdrop: props.Notes.OnClose,
		Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: bodyGap, Children: []woxwidget.Widget{
			woxwidget.Flex{Axis: woxwidget.Vertical, Gap: s(6), Children: headerChildren},
			woxwidget.Expanded{Child: table},
			actions,
		}},
	})
}

// CloudStorageDetailsDialog renders the per-plugin cloud storage breakdown and cleanup actions inside a modal overlay.
func CloudStorageDetailsDialog(props CloudStorageDetailsDialogProps) woxwidget.Widget {
	theme := props.Theme
	storage := props.Storage
	s := theme.Scaled
	pad := s(20)
	bodyGap := s(16)
	actionsHeight := s(32)
	panelWidth := max(s(340), min(s(520), props.Width-s(64)))
	innerWidth := max(float32(1), panelWidth-pad*2)

	title := storage.PluginsTitle
	if title == "" {
		title = storage.SectionLabel
	}
	subtitle := storage.SummaryText
	if storage.ObjectsText != "" {
		if subtitle != "" {
			subtitle += " · " + storage.ObjectsText
		} else {
			subtitle = storage.ObjectsText
		}
	}
	headerChildren := []woxwidget.Widget{
		woxwidget.TextBlock{
			Value: title, Width: innerWidth, MaxLines: 1, LineHeight: s(24),
			Style: woxui.TextStyle{Size: s(18), Weight: woxui.FontWeightSemibold}, Color: theme.Text,
		},
	}
	headerHeight := s(24)
	if subtitle != "" {
		headerChildren = append(headerChildren, woxwidget.TextBlock{
			Value: subtitle, Width: innerWidth, MaxLines: 1, LineHeight: s(18),
			Style: woxui.TextStyle{Size: s(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.TextSecondary,
		})
		headerHeight += s(4) + s(18)
	}

	var listHeight float32
	if !storage.Loaded && storage.Error != "" {
		listHeight = s(48)
	} else if !storage.Loaded || len(storage.Plugins) == 0 {
		listHeight = s(42)
	} else {
		rowHeight := s(56)
		listHeight = float32(len(storage.Plugins))*rowHeight + float32(len(storage.Plugins)-1)
	}

	bodyHeight := listHeight
	if storage.Loaded && storage.Error != "" {
		bodyHeight += s(26)
	}
	chromeHeight := pad*2 + headerHeight + actionsHeight + bodyGap*2
	maxBodyHeight := max(s(64), min(s(340), props.Height-s(64)-chromeHeight))
	scrollable := bodyHeight > maxBodyHeight
	scrollProps := woxcomponent.ScrollViewProps{
		Key:                   "cloud-storage-details-scroll",
		Width:                 innerWidth,
		Height:                maxBodyHeight,
		ReserveScrollbarSpace: true,
		Theme:                 theme,
		ThumbColor:            theme.TextSecondary,
	}
	listWidth := innerWidth
	if scrollable {
		listWidth = scrollProps.ContentViewportWidth()
	}

	var listContent woxwidget.Widget
	if !storage.Loaded && storage.Error != "" {
		listContent = woxwidget.Container{
			Width:   listWidth,
			Padding: woxwidget.Insets{Top: s(8), Bottom: s(8)},
			Child: woxwidget.Flex{
				Axis: woxwidget.Horizontal, Gap: s(12), CrossAxisAlignment: woxwidget.CrossAxisCenter,
				Children: []woxwidget.Widget{
					woxwidget.Expanded{Child: woxwidget.TextBlock{Value: storage.Error, LineHeight: s(18), Style: woxui.TextStyle{Size: s(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.Error}},
					woxcomponent.WoxButton(woxcomponent.ButtonProps{
						ID: "cloud-storage-retry", Label: storage.RetryLabel, IntrinsicWidth: true, Height: s(32), Radius: s(6),
						Padding: woxwidget.Insets{Left: s(12), Right: s(12)}, Variant: woxcomponent.ButtonSecondary, OnTap: storage.OnRefresh, Theme: theme,
					}),
				},
			},
		}
	} else if !storage.Loaded {
		listContent = woxwidget.Container{
			Width:   listWidth,
			Padding: woxwidget.Insets{Top: s(12), Bottom: s(12)},
			Child: woxwidget.Text{
				Value: storage.LoadingLabel,
				Style: woxui.TextStyle{Size: s(woxcomponent.SettingsSecondaryFontSize)},
				Color: theme.TextSecondary,
			},
		}
	} else if len(storage.Plugins) == 0 {
		listContent = woxwidget.Container{
			Width:   listWidth,
			Padding: woxwidget.Insets{Top: s(12), Bottom: s(12)},
			Child: woxwidget.Text{
				Value: storage.EmptyLabel,
				Style: woxui.TextStyle{Size: s(woxcomponent.SettingsSecondaryFontSize)},
				Color: theme.TextSecondary,
			},
		}
	} else {
		rows := make([]woxwidget.Widget, 0, len(storage.Plugins)*2)
		for idx, item := range storage.Plugins {
			if idx > 0 {
				rows = append(rows, woxwidget.Container{Width: listWidth, Height: 1, Color: cloudAlpha(theme.ChromeText, 24)})
			}
			cleanIconColor := theme.TextSecondary
			if cleanIconColor.A == 0 {
				cleanIconColor = theme.Text
			}
			if !item.Enabled && theme.Disabled.A != 0 {
				cleanIconColor = theme.Disabled
			}
			cleanHoverColor := theme.Error
			if cleanHoverColor.A == 0 {
				cleanHoverColor = theme.Text
			}
			cleanHoverBg := theme.Hover
			if cleanHoverBg.A == 0 {
				cleanHoverBg = cloudAlpha(theme.Text, 20)
			}
			rows = append(rows, woxwidget.Container{
				Width:   listWidth,
				Padding: woxwidget.Insets{Top: s(10), Bottom: s(10)},
				Child: woxwidget.Flex{
					Axis: woxwidget.Horizontal, Gap: s(12), CrossAxisAlignment: woxwidget.CrossAxisCenter,
					Children: []woxwidget.Widget{
						woxwidget.Image{Source: item.Icon, Width: s(24), Height: s(24)},
						woxwidget.Expanded{Child: woxwidget.Flex{
							Axis: woxwidget.Vertical, Gap: s(2),
							Children: []woxwidget.Widget{
								woxwidget.TextBlock{Value: item.Name, MaxLines: 1, ShrinkWrap: true, Style: woxui.TextStyle{Size: s(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightSemibold}, Color: theme.Text},
								woxwidget.Text{Value: item.Detail, Style: woxui.TextStyle{Size: s(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.TextSecondary},
							},
						}},
						woxcomponent.WoxTooltip(woxcomponent.TooltipProps{
							Key:     woxwidget.Key("cloud-storage-clean-" + item.PluginID + "/hint"),
							Message: item.CleanupLabel,
							Theme:   theme,
							Child: woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
								ID:              "cloud-storage-clean-" + item.PluginID,
								Label:           item.CleanupLabel,
								Icon:            woxcomponent.DeleteGlyph(s(16), cleanIconColor),
								HoverIcon:       woxcomponent.DeleteGlyph(s(16), cleanHoverColor),
								Width:           s(28),
								Height:          s(28),
								Radius:          s(6),
								HoverBackground: cleanHoverBg,
								FocusRingColor:  theme.Focus,
								Disabled:        !item.Enabled,
								OnTap:           item.OnCleanup,
							}),
						}),
					},
				},
			})
		}
		listContent = woxwidget.Flex{Axis: woxwidget.Vertical, Children: rows}
	}

	bodyWidget := listContent
	if storage.Loaded && storage.Error != "" {
		errBanner := woxwidget.TextBlock{
			Value: storage.Error, Width: listWidth, LineHeight: s(18),
			Style: woxui.TextStyle{Size: s(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.Error,
		}
		bodyWidget = woxwidget.Flex{Axis: woxwidget.Vertical, Gap: s(8), Children: []woxwidget.Widget{errBanner, listContent}}
	}

	visibleBodyHeight := bodyHeight
	if scrollable {
		visibleBodyHeight = maxBodyHeight
		scrollProps.Content = bodyWidget
		bodyWidget = woxcomponent.WoxScrollView(scrollProps)
	}
	panelHeight := chromeHeight + visibleBodyHeight

	closeLabel := storage.CloseLabel
	if closeLabel == "" {
		closeLabel = "Close"
	}
	actions := woxwidget.Align{
		Width: innerWidth, Height: actionsHeight, Horizontal: 1, Vertical: 0.5,
		Child: woxcomponent.WoxButton(woxcomponent.ButtonProps{
			ID: "cloud-storage-details-close", Label: closeLabel, IntrinsicWidth: true, Height: s(32), Radius: s(6),
			Padding: woxwidget.Insets{Left: s(14), Right: s(14)}, Variant: woxcomponent.ButtonSecondary, OnTap: props.OnClose, Theme: theme,
		}),
	}

	baseDialog := woxcomponent.WoxDialog(woxcomponent.DialogProps{
		ID: "cloud-storage-details-dialog", Label: title, Width: panelWidth, Height: panelHeight, InitialFocus: "cloud-storage-details-close",
		OverlayWidth: props.Width, OverlayHeight: props.Height, BackdropID: "cloud-storage-details-backdrop", BackdropColor: woxui.Color{A: 112},
		Solid: true, Radius: s(14), Padding: woxwidget.UniformInsets(pad), BorderColor: theme.Border, BorderWidth: 1, Theme: theme,
		OnEscape: props.OnClose, OnBackdrop: props.OnClose,
		Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: bodyGap, Children: []woxwidget.Widget{
			woxwidget.Flex{Axis: woxwidget.Vertical, Gap: s(4), Children: headerChildren},
			bodyWidget,
			actions,
		}},
	})
	if storage.PendingCleanupID == "" {
		return baseDialog
	}
	return woxwidget.Stack{
		Width:  props.Width,
		Height: props.Height,
		Children: []woxwidget.StackChild{
			{Child: baseDialog},
			{Child: woxcomponent.WoxConfirmationDialog(woxcomponent.ConfirmationDialogProps{
				ID:           "cloud-storage-confirm-dialog",
				Title:        storage.ConfirmTitle,
				Message:      storage.ConfirmMessage,
				CancelLabel:  storage.CancelButtonLabel,
				ConfirmLabel: storage.ConfirmButtonLabel,
				Destructive:  true,
				OnCancel:     storage.OnCancelCleanup,
				OnConfirm:    storage.OnConfirmCleanup,
				Theme:        theme,
			})},
		},
	}
}

func cloudPluginBackupsRow(props CloudPluginBackupsProps, width float32, theme woxcomponent.ControlTheme) woxwidget.Widget {
	itemChildren := []woxwidget.Widget{
		woxwidget.TextBlock{
			Value: props.SectionLabel,
			Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightSemibold},
			Color: theme.Text,
		},
	}
	if props.Tips != "" {
		itemChildren = append(itemChildren, woxwidget.TextBlock{
			Value:      props.Tips,
			LineHeight: theme.Scaled(18),
			Style:      woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize)},
			Color:      theme.TextSecondary,
		})
	}
	return woxwidget.Container{
		Width:   width,
		Padding: woxwidget.Insets{Top: theme.Scaled(4), Bottom: theme.Scaled(20)},
		Child: woxwidget.Flex{
			Axis:               woxwidget.Horizontal,
			Gap:                theme.Scaled(16),
			CrossAxisAlignment: woxwidget.CrossAxisCenter,
			Children: []woxwidget.Widget{
				woxwidget.Expanded{Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: theme.Scaled(4), Children: itemChildren}},
				woxcomponent.WoxButton(woxcomponent.ButtonProps{
					ID:       "cloud-backups-open",
					Label:    props.ViewLabel,
					Icon:     props.ViewIcon,
					IconSize: 16,
					Width:    props.ActionWidth,
					Disabled: !props.ViewEnabled,
					Variant:  woxcomponent.ButtonSecondary,
					OnTap:    props.OnOpen,
					Theme:    theme,
				}),
			},
		},
	}
}

// CloudPluginBackupsDialog renders the per-plugin daily cloud backup list with restore and delete actions.
func CloudPluginBackupsDialog(props CloudPluginBackupsDialogProps) woxwidget.Widget {
	theme := props.Theme
	backups := props.Backups
	s := theme.Scaled
	pad := s(20)
	bodyGap := s(16)
	actionsHeight := s(32)
	panelWidth := max(s(360), min(s(560), props.Width-s(64)))
	innerWidth := max(float32(1), panelWidth-pad*2)

	headerChildren := []woxwidget.Widget{
		woxwidget.TextBlock{
			Value: backups.SectionLabel, Width: innerWidth, MaxLines: 1, LineHeight: s(24),
			Style: woxui.TextStyle{Size: s(18), Weight: woxui.FontWeightSemibold}, Color: theme.Text,
		},
	}
	headerHeight := s(24)
	if backups.Tips != "" {
		headerChildren = append(headerChildren, woxwidget.TextBlock{
			Value: backups.Tips, Width: innerWidth, MaxLines: 2, LineHeight: s(18),
			Style: woxui.TextStyle{Size: s(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.TextSecondary,
		})
		headerHeight += s(4) + s(18)
	}

	installedItems := make([]CloudPluginBackupItemProps, 0, len(backups.Items))
	uninstalledItems := make([]CloudPluginBackupItemProps, 0)
	for _, item := range backups.Items {
		if item.Installed {
			installedItems = append(installedItems, item)
		} else {
			uninstalledItems = append(uninstalledItems, item)
		}
	}

	var listHeight float32
	if !backups.Loaded && backups.Error != "" {
		listHeight = s(48)
	} else if (backups.Loading && !backups.Loaded) || len(backups.Items) == 0 {
		listHeight = s(42)
	} else {
		rowHeight := s(56)
		listHeight = float32(len(backups.Items)) * rowHeight
		if len(installedItems) > 1 {
			listHeight += float32(len(installedItems) - 1)
		}
		if len(uninstalledItems) > 1 {
			listHeight += float32(len(uninstalledItems) - 1)
		}
		if len(uninstalledItems) > 0 {
			listHeight += s(24)
			if len(installedItems) > 0 {
				listHeight += s(16)
			}
			if backups.UninstalledSectionTips != "" {
				listHeight += s(40)
			}
		}
	}

	statusHeight := float32(0)
	if backups.StatusMessage != "" {
		statusHeight = s(26)
	}
	chromeHeight := pad*2 + headerHeight + actionsHeight + bodyGap*2
	maxListHeight := max(s(64), min(s(360), props.Height-s(64)-chromeHeight)-statusHeight)
	scrollable := listHeight > maxListHeight
	scrollProps := woxcomponent.ScrollViewProps{
		Key:                   "cloud-backups-scroll",
		Width:                 innerWidth,
		Height:                maxListHeight,
		ReserveScrollbarSpace: true,
		Theme:                 theme,
		ThumbColor:            theme.TextSecondary,
	}
	listWidth := innerWidth
	if scrollable {
		listWidth = scrollProps.ContentViewportWidth()
	}

	var listContent woxwidget.Widget
	if !backups.Loaded && backups.Error != "" {
		listContent = woxwidget.Container{
			Width:   listWidth,
			Padding: woxwidget.Insets{Top: s(8), Bottom: s(8)},
			Child: woxwidget.Flex{
				Axis: woxwidget.Horizontal, Gap: s(12), CrossAxisAlignment: woxwidget.CrossAxisCenter,
				Children: []woxwidget.Widget{
					woxwidget.Expanded{Child: woxwidget.TextBlock{Value: backups.Error, LineHeight: s(18), Style: woxui.TextStyle{Size: s(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.Error}},
					woxcomponent.WoxButton(woxcomponent.ButtonProps{
						ID: "cloud-backups-retry", Label: backups.RetryLabel, IntrinsicWidth: true, Height: s(32), Radius: s(6),
						Padding: woxwidget.Insets{Left: s(12), Right: s(12)}, Variant: woxcomponent.ButtonSecondary, OnTap: backups.OnRefresh, Theme: theme,
					}),
				},
			},
		}
	} else if backups.Loading && !backups.Loaded {
		listContent = woxwidget.Container{
			Width:   listWidth,
			Padding: woxwidget.Insets{Top: s(12), Bottom: s(12)},
			Child: woxwidget.Text{
				Value: backups.LoadingLabel,
				Style: woxui.TextStyle{Size: s(woxcomponent.SettingsSecondaryFontSize)},
				Color: theme.TextSecondary,
			},
		}
	} else if len(backups.Items) == 0 {
		listContent = woxwidget.Container{
			Width:   listWidth,
			Padding: woxwidget.Insets{Top: s(12), Bottom: s(12)},
			Child: woxwidget.Text{
				Value: backups.EmptyLabel,
				Style: woxui.TextStyle{Size: s(woxcomponent.SettingsSecondaryFontSize)},
				Color: theme.TextSecondary,
			},
		}
	} else {
		buildRow := func(item CloudPluginBackupItemProps) woxwidget.Widget {
			delIconColor := theme.TextSecondary
			if delIconColor.A == 0 {
				delIconColor = theme.Text
			}
			if !item.DeleteEnabled && theme.Disabled.A != 0 {
				delIconColor = theme.Disabled
			}
			delHoverColor := theme.Error
			if delHoverColor.A == 0 {
				delHoverColor = theme.Text
			}
			delHoverBg := theme.Hover
			if delHoverBg.A == 0 {
				delHoverBg = cloudAlpha(theme.Text, 20)
			}

			restoreBtn := woxcomponent.WoxButton(woxcomponent.ButtonProps{
				ID:             "cloud-backup-restore-" + item.PluginID,
				Label:          item.RestoreLabel,
				IntrinsicWidth: true,
				Height:         s(28),
				Radius:         s(6),
				Padding:        woxwidget.Insets{Left: s(12), Right: s(12)},
				Disabled:       !item.RestoreEnabled,
				Variant:        woxcomponent.ButtonSecondary,
				OnTap:          item.OnRestore,
				Theme:          theme,
			})
			var restoreWidget woxwidget.Widget = restoreBtn
			if item.RestoreTooltip != "" {
				restoreWidget = woxcomponent.WoxTooltip(woxcomponent.TooltipProps{
					Key:     woxwidget.Key("cloud-backup-restore-" + item.PluginID + "/hint"),
					Message: item.RestoreTooltip,
					Theme:   theme,
					Child:   restoreBtn,
				})
			}

			deleteBtn := woxcomponent.WoxTooltip(woxcomponent.TooltipProps{
				Key:     woxwidget.Key("cloud-backup-delete-" + item.PluginID + "/hint"),
				Message: item.DeleteLabel,
				Theme:   theme,
				Child: woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
					ID:              "cloud-backup-delete-" + item.PluginID,
					Label:           item.DeleteLabel,
					Icon:            woxcomponent.DeleteGlyph(s(16), delIconColor),
					HoverIcon:       woxcomponent.DeleteGlyph(s(16), delHoverColor),
					Width:           s(28),
					Height:          s(28),
					Radius:          s(6),
					HoverBackground: delHoverBg,
					FocusRingColor:  theme.Focus,
					Disabled:        !item.DeleteEnabled,
					OnTap:           item.OnDelete,
				}),
			})

			var detailWidget woxwidget.Widget = woxwidget.Text{Value: item.Detail, Style: woxui.TextStyle{Size: s(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.TextSecondary}
			if item.DetailTooltip != "" {
				detailWidget = woxcomponent.WoxTooltip(woxcomponent.TooltipProps{
					Key:     woxwidget.Key("cloud-backup-detail-" + item.PluginID + "/hint"),
					Message: item.DetailTooltip,
					Theme:   theme,
					Child:   detailWidget,
				})
			}

			return woxwidget.Container{
				Width:   listWidth,
				Padding: woxwidget.Insets{Top: s(10), Bottom: s(10)},
				Child: woxwidget.Flex{
					Axis: woxwidget.Horizontal, Gap: s(10), CrossAxisAlignment: woxwidget.CrossAxisCenter,
					Children: []woxwidget.Widget{
						woxwidget.Image{Source: item.Icon, Width: s(24), Height: s(24)},
						woxwidget.Expanded{Child: woxwidget.Flex{
							Axis: woxwidget.Vertical, Gap: s(2),
							Children: []woxwidget.Widget{
								woxwidget.TextBlock{Value: item.Name, MaxLines: 1, ShrinkWrap: true, Style: woxui.TextStyle{Size: s(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightSemibold}, Color: theme.Text},
								detailWidget,
							},
						}},
						restoreWidget,
						deleteBtn,
					},
				},
			}
		}

		rows := make([]woxwidget.Widget, 0, len(backups.Items)*2+4)
		for idx, item := range installedItems {
			if idx > 0 {
				rows = append(rows, woxwidget.Container{Width: listWidth, Height: 1, Color: cloudAlpha(theme.ChromeText, 24)})
			}
			rows = append(rows, buildRow(item))
		}
		if len(uninstalledItems) > 0 {
			sectionTop := float32(0)
			if len(installedItems) > 0 {
				rows = append(rows, woxwidget.Container{Width: listWidth, Height: 1, Color: cloudAlpha(theme.ChromeText, 24)})
				sectionTop = s(14)
			}
			sectionLabel := backups.UninstalledSectionLabel
			if sectionLabel == "" {
				sectionLabel = "Not installed"
			}
			chromeLabel, chromeSize := woxcomponent.SettingsChromeLabel(sectionLabel)
			sectionHeaderChildren := []woxwidget.Widget{
				woxwidget.Text{
					Value: chromeLabel,
					Style: woxui.TextStyle{Size: s(chromeSize), Weight: woxui.FontWeightSemibold},
					Color: theme.TextSecondary,
				},
			}
			if backups.UninstalledSectionTips != "" {
				sectionHeaderChildren = append(sectionHeaderChildren, woxwidget.TextBlock{
					Value:      backups.UninstalledSectionTips,
					Width:      listWidth,
					LineHeight: s(18),
					Style:      woxui.TextStyle{Size: s(woxcomponent.SettingsSecondaryFontSize)},
					Color:      theme.TextSecondary,
				})
			}
			rows = append(rows, woxwidget.Semantics{
				Role:        woxui.AccessibilityRoleHeading,
				Label:       chromeLabel,
				Description: backups.UninstalledSectionTips,
				Child: woxwidget.Container{
					Width:   listWidth,
					Padding: woxwidget.Insets{Top: sectionTop, Bottom: s(6)},
					Child:   woxwidget.Flex{Axis: woxwidget.Vertical, Gap: s(4), Children: sectionHeaderChildren},
				},
			})
			for idx, item := range uninstalledItems {
				if idx > 0 {
					rows = append(rows, woxwidget.Container{Width: listWidth, Height: 1, Color: cloudAlpha(theme.ChromeText, 24)})
				}
				rows = append(rows, buildRow(item))
			}
		}
		listContent = woxwidget.Flex{Axis: woxwidget.Vertical, Children: rows}
	}

	listWidget := listContent
	visibleListHeight := listHeight
	if scrollable {
		visibleListHeight = maxListHeight
		scrollProps.Content = listContent
		listWidget = woxcomponent.WoxScrollView(scrollProps)
	}

	bodyWidget := listWidget
	if backups.StatusMessage != "" {
		statusColor := backups.StatusColor
		if statusColor.A == 0 {
			statusColor = theme.TextSecondary
		}
		statusBanner := woxwidget.TextBlock{
			Value: backups.StatusMessage, Width: innerWidth, LineHeight: s(18),
			Style: woxui.TextStyle{Size: s(woxcomponent.SettingsSecondaryFontSize)}, Color: statusColor,
		}
		bodyWidget = woxwidget.Flex{Axis: woxwidget.Vertical, Gap: s(8), Children: []woxwidget.Widget{statusBanner, listWidget}}
	}

	visibleBodyHeight := statusHeight + visibleListHeight
	panelHeight := chromeHeight + visibleBodyHeight

	actions := woxwidget.Align{
		Width: innerWidth, Height: actionsHeight, Horizontal: 1, Vertical: 0.5,
		Child: woxcomponent.WoxButton(woxcomponent.ButtonProps{
			ID: "cloud-backups-close", Label: backups.CloseLabel, IntrinsicWidth: true, Height: s(32), Radius: s(6),
			Padding: woxwidget.Insets{Left: s(14), Right: s(14)}, Variant: woxcomponent.ButtonSecondary, OnTap: props.OnClose, Theme: theme,
		}),
	}

	baseDialog := woxcomponent.WoxDialog(woxcomponent.DialogProps{
		ID: "cloud-backups-dialog", Label: backups.SectionLabel, Width: panelWidth, Height: panelHeight, InitialFocus: "cloud-backups-close",
		OverlayWidth: props.Width, OverlayHeight: props.Height, BackdropID: "cloud-backups-backdrop", BackdropColor: woxui.Color{A: 112},
		Solid: true, Radius: s(14), Padding: woxwidget.UniformInsets(pad), BorderColor: theme.Border, BorderWidth: 1, Theme: theme,
		OnEscape: props.OnClose, OnBackdrop: props.OnClose,
		Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: bodyGap, Children: []woxwidget.Widget{
			woxwidget.Flex{Axis: woxwidget.Vertical, Gap: s(4), Children: headerChildren},
			bodyWidget,
			actions,
		}},
	})
	if backups.ConfirmTitle == "" {
		return baseDialog
	}
	return woxwidget.Stack{
		Width:  props.Width,
		Height: props.Height,
		Children: []woxwidget.StackChild{
			{Child: baseDialog},
			{Child: woxcomponent.WoxConfirmationDialog(woxcomponent.ConfirmationDialogProps{
				ID:           "cloud-backups-confirm-dialog",
				Title:        backups.ConfirmTitle,
				Message:      backups.ConfirmMessage,
				CancelLabel:  backups.CancelButtonLabel,
				ConfirmLabel: backups.ConfirmButtonLabel,
				Destructive:  true,
				OnCancel:     backups.OnCancel,
				OnConfirm:    backups.OnConfirm,
				Theme:        theme,
			})},
		},
	}
}

// cloudActionMenu renders the active account or subscription menu.
func cloudActionMenu(props CloudActionMenuProps, width float32, theme woxcomponent.ControlTheme) woxwidget.Widget {
	contentHeight := float32(len(props.Items)) * 40
	height := min(float32(420), contentHeight+12)
	return woxwidget.Container{Width: width, Height: height, Radius: 8, Floating: true, Color: theme.Surface, BorderColor: theme.Border, BorderWidth: 1, Padding: woxwidget.UniformInsets(6), Child: woxwidget.LayoutBuilder{Build: func(size woxui.Size) woxwidget.Widget {
		rows := make([]woxwidget.Widget, 0, len(props.Items))
		for _, item := range props.Items {
			radius := float32(5)
			background := theme.Surface
			hoverBackground := cloudAlpha(theme.TextSecondary, 25)
			rows = append(rows, woxcomponent.WoxListItem(woxcomponent.ListItemProps{
				ID: item.ID, Label: item.Label, Width: size.Width, Height: 40, Radius: &radius,
				Background: &background, HoverBackground: &hoverBackground, OnTap: item.OnTap, Theme: theme,
				Padding: woxwidget.Insets{Left: 12, Right: 12},
				Child:   woxwidget.Align{Height: 40, Vertical: 0.5, Child: woxwidget.Text{Value: item.Label, Style: woxui.TextStyle{Size: theme.Scaled(12)}, Color: theme.Text}},
			}))
		}
		return woxcomponent.WoxScrollView(woxcomponent.ScrollViewProps{
			Key: "cloud-action-menu-scroll", Width: size.Width, Height: size.Height,
			Content: woxwidget.Flex{Axis: woxwidget.Vertical, Children: rows}, Theme: theme, ThumbColor: theme.Text,
		})
	}}}
}

// CloudPluginExclusionDialog mirrors Flutter's generic table-row update dialog for one select column.
func CloudPluginExclusionDialog(props CloudPluginExclusionDialogProps) woxwidget.Widget {
	panelWidth := props.PanelWidth
	if panelWidth <= 0 {
		panelWidth = 648
	}
	panelHeight := props.PanelHeight
	if panelHeight <= 0 {
		panelHeight = CloudPluginExclusionDialogHeight
	}
	contentWidth := max(float32(0), panelWidth-48)
	field := FormTableRowField(FormTableRowFieldProps{
		ID: "cloud-plugin-exclusion-field", Kind: "select", Label: props.FieldLabel, Description: props.Description,
		DescriptionMarkdown: true, Value: props.SelectedName, Width: contentWidth, Height: 60, LabelWidth: 60, Focused: true,
		SelectIcon: props.SelectedIcon, Theme: props.Theme, Window: props.Window,
		OnTap: func() {
			if props.OnChoiceTap != nil {
				props.OnChoiceTap(props.ChoiceAnchor)
			}
		},
		OnChoiceTap: props.OnChoiceTap,
	})
	actions := settingsDialogActions(contentWidth, props.Theme,
		settingsDialogAction{ID: "cloud-plugin-exclusion-cancel", Label: props.CancelLabel, OnTap: props.OnCancel},
		settingsDialogAction{ID: "cloud-plugin-exclusion-save", Label: props.SaveLabel, Disabled: props.Selected == "", OnTap: props.OnSave},
	)
	dialog := woxcomponent.WoxDialog(woxcomponent.DialogProps{
		ID: "cloud-plugin-exclusion-dialog", Label: props.FieldLabel, Width: panelWidth, Height: panelHeight,
		OverlayWidth: props.Width, OverlayHeight: props.Height, BackdropID: "cloud-plugin-exclusion-backdrop", BackdropAlpha: 205,
		Padding: woxwidget.Insets{Left: 24, Top: 24, Right: 24, Bottom: 24}, Radius: 20,
		BorderColor: cloudAlpha(props.Theme.TextSecondary, 104), BorderWidth: 1, InitialFocus: woxwidget.Key("cloud-plugin-exclusion-field"), OnEscape: props.OnCancel, Theme: props.Theme,
		Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 12, Children: []woxwidget.Widget{field, actions}},
	})
	if !props.ChoiceOpen {
		return dialog
	}
	return woxwidget.Stack{Width: props.Width, Height: props.Height, Children: []woxwidget.StackChild{
		{Child: dialog},
		{Child: SettingsChoiceView(SettingsChoiceProps{
			ID: "cloud-plugin-exclusion-choice", Width: props.Width, Height: props.Height, Anchor: props.ChoiceAnchor,
			Theme: props.Theme, Window: props.Window, CurrentValue: props.Selected, Choices: props.Choices,
			OnChoose: props.OnChoose, OnCancel: props.OnCancel,
		})},
	}}
}

// CloudFormOverlayProps contains cloud account form data and actions.
type CloudFormOverlayProps struct {
	Width         float32
	Height        float32
	PanelWidth    float32
	Title         string
	Description   string
	Fields        []CloudFormFieldProps
	LinkPrefix    string
	LinkSeparator string
	Links         []CloudFormLinkProps
	FieldLink     *CloudFormLinkProps
	Feedback      string
	FeedbackColor woxui.Color
	CancelLabel   string
	SubmitLabel   string
	SubmitEnabled bool
	Saving        bool
	Theme         woxcomponent.ControlTheme
	OnCancel      func()
	OnSubmit      func()
}

// CloudFormFieldProps contains one credential field's render state and controller callback.
type CloudFormFieldProps struct {
	ID            string
	Kind          string
	Label         string
	Checked       bool
	State         woxui.TextEditingState
	Focused       bool
	Autofocus     bool
	Protected     bool
	Window        *woxui.Window
	Controller    *woxwidget.TextEditingController
	FocusNode     *woxwidget.FocusNode
	OnChanged     func(string)
	OnFocusChange func(bool)
	OnTap         func()
}

// CloudFormLinkProps contains one secondary account or legal action.
type CloudFormLinkProps struct {
	ID    string
	Label string
	Width float32
	OnTap func()
}

// CloudFormOverlay builds the cloud credential modal and its field rows.
func CloudFormOverlay(props CloudFormOverlayProps) woxwidget.Widget {
	innerWidth := max(0, props.PanelWidth-48)
	rows := make([]woxwidget.Widget, 0, len(props.Fields))
	rowsHeight := float32(0)
	hasCheckbox := cloudFormHasCheckbox(props.Fields)
	var inlineLinks []CloudFormLinkProps
	if hasCheckbox && len(props.Links) > 0 {
		inlineLinks = props.Links
	}
	checkboxBlocks := make([]woxwidget.TextBlock, 0, 1)
	for index, field := range props.Fields {
		if len(rows) > 0 {
			rowsHeight += 12
		}
		if field.Kind == "checkbox" {
			rows = append(rows, cloudFormCheckbox(field, inlineLinks, props.LinkSeparator, innerWidth, props.Saving, props.Theme))
			checkboxBlocks = append(checkboxBlocks, woxwidget.TextBlock{
				Value:      cloudFormCheckboxCombinedText(field.Label, inlineLinks, props.LinkSeparator),
				LineHeight: props.Theme.Scaled(18),
				Style:      woxui.TextStyle{Size: props.Theme.Scaled(12)},
			})
			continue
		}
		var trailingLink *CloudFormLinkProps
		if index == len(props.Fields)-1 {
			trailingLink = props.FieldLink
		}
		rows = append(rows, cloudFormTextField(field, trailingLink, innerWidth, props.Saving, props.Theme))
		rowsHeight += cloudFormTextFieldHeight(props.Theme)
	}

	linkHeight := float32(0)
	var links woxwidget.Widget = woxwidget.Painter{Width: innerWidth}
	if len(props.Links) > 0 && !hasCheckbox {
		linkHeight = 32
		linkChildren := make([]woxwidget.Widget, 0, len(props.Links)+1)
		if props.LinkPrefix != "" {
			linkChildren = append(linkChildren, woxwidget.Text{Value: props.LinkPrefix, Style: woxui.TextStyle{Size: props.Theme.Scaled(11)}, Color: props.Theme.TextSecondary})
		}
		for _, link := range props.Links {
			linkChildren = append(linkChildren, woxcomponent.WoxButton(woxcomponent.ButtonProps{
				ID: link.ID, Label: link.Label, Width: link.Width, Radius: 4, Padding: woxwidget.Insets{Left: 4, Right: 4}, FontSize: 12,
				Disabled: props.Saving, Variant: woxcomponent.ButtonText, OnTap: link.OnTap, Theme: props.Theme,
			}))
		}
		links = woxwidget.Container{Width: innerWidth, Height: linkHeight, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 8, Children: linkChildren}}
	}

	content := make([]woxwidget.Widget, 0, 10)
	contentHeight := float32(0)
	appendContent := func(widget woxwidget.Widget, height, gap float32) {
		if len(content) > 0 && gap > 0 {
			content = append(content, woxwidget.Painter{Width: innerWidth, Height: gap})
			contentHeight += gap
		}
		content = append(content, widget)
		contentHeight += height
	}
	title := woxwidget.TextBlock{Value: props.Title, MaxLines: 1, MinLineHeight: props.Theme.Scaled(20),
		Style: woxui.TextStyle{Size: props.Theme.Scaled(16), Weight: woxui.FontWeightSemibold}, Color: props.Theme.Text}
	description := woxwidget.TextBlock{Value: props.Description, LineHeight: props.Theme.Scaled(18),
		Style: woxui.TextStyle{Size: props.Theme.Scaled(11)}, Color: props.Theme.TextSecondary}
	feedback := description
	feedback.Value, feedback.Color = props.Feedback, props.FeedbackColor
	appendContent(title, 0, 0)
	if props.Description != "" {
		appendContent(description, 0, 12)
	}
	appendContent(woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 12, Children: rows}, rowsHeight, 24)
	if linkHeight > 0 {
		appendContent(links, linkHeight, 10)
	}
	if props.Feedback != "" {
		appendContent(feedback, 0, 10)
	}

	actions := settingsDialogActions(innerWidth, props.Theme,
		settingsDialogAction{ID: "cloud-form-cancel", Label: props.CancelLabel, Disabled: props.Saving, OnTap: props.OnCancel},
		settingsDialogAction{ID: "cloud-form-submit", Label: props.SubmitLabel, Disabled: !props.SubmitEnabled, OnTap: props.OnSubmit},
	)
	return woxwidget.TextLayoutBuilder{Build: func(_ woxui.Size, measure woxwidget.TextMeasurer) woxwidget.Widget {
		bodyHeight := contentHeight + woxwidget.MeasureStateless(measure, title, innerWidth).Height
		checkboxTextWidth := max(float32(0), innerWidth-26)
		for _, block := range checkboxBlocks {
			bodyHeight += max(float32(24), woxwidget.MeasureStateless(measure, block, checkboxTextWidth).Height)
		}
		if props.Description != "" {
			bodyHeight += woxwidget.MeasureStateless(measure, description, innerWidth).Height
		}
		if props.Feedback != "" {
			bodyHeight += woxwidget.MeasureStateless(measure, feedback, innerWidth).Height
		}
		return settingsScrollableDialog(woxcomponent.DialogProps{
			ID: "cloud-form-dialog", Label: props.Title, Width: props.PanelWidth, InitialFocus: "cloud-form-field-0",
			OverlayWidth: props.Width, OverlayHeight: props.Height, BackdropID: "cloud-form-backdrop", BackdropColor: woxui.Color{R: 0, G: 0, B: 0, A: 112},
			Radius: 20, Padding: woxwidget.UniformInsets(24), BorderColor: props.Theme.Border, BorderWidth: 1, Theme: props.Theme,
		}, woxwidget.Flex{Axis: woxwidget.Vertical, Children: content}, actions, bodyHeight, 0, props.Height)
	}}
}

func cloudFormLabelRowHeight(theme woxcomponent.ControlTheme) float32 {
	return max(float32(20), theme.Scaled(20))
}

func cloudFormTextFieldHeight(theme woxcomponent.ControlTheme) float32 {
	return cloudFormLabelRowHeight(theme) + 6 + 34
}

// cloudFormTextField renders Flutter's label-above-input account field.
func cloudFormTextField(field CloudFormFieldProps, trailingLink *CloudFormLinkProps, width float32, disabled bool, theme woxcomponent.ControlTheme) woxwidget.Widget {
	focused := field.Focused
	if field.FocusNode != nil {
		focused = field.FocusNode.HasFocus()
	}
	border := theme.TextSecondary
	if focused {
		border = theme.Text
	}
	input := woxcomponent.WoxTextField(woxcomponent.TextFieldProps{
		ID: field.ID, Label: field.Label, Width: width, Height: 34, Radius: 4, Padding: woxwidget.Insets{Left: 8, Top: 7, Right: 8, Bottom: 6}, Transparent: true,
		BorderColor: border, BorderWidth: 1, Style: woxui.TextStyle{Size: theme.Scaled(13)}, Value: field.State.Text, Focused: focused, Autofocus: field.Autofocus, Protected: field.Protected,
		MaxLines: 1, Window: field.Window, Theme: theme, Controller: field.Controller, FocusNode: field.FocusNode, OnChanged: field.OnChanged, OnFocusChange: field.OnFocusChange,
	})
	labelHeight := cloudFormLabelRowHeight(theme)
	labelText := woxwidget.Text{Value: field.Label, Style: woxui.TextStyle{Size: theme.Scaled(12), Weight: woxui.FontWeightSemibold}, Color: theme.Text}
	var label woxwidget.Widget = woxwidget.Align{Height: labelHeight, Vertical: 0.5, Child: labelText}
	if trailingLink != nil {
		label = woxwidget.Container{
			Height: labelHeight,
			Child: woxwidget.Flex{Axis: woxwidget.Horizontal, MainAxisAlignment: woxwidget.MainAxisSpaceBetween, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
				labelText,
				woxcomponent.WoxButton(woxcomponent.ButtonProps{
					ID: trailingLink.ID, Label: trailingLink.Label, Height: labelHeight, Radius: 4, Padding: woxwidget.Insets{Left: 2, Right: 2}, FontSize: 11,
					Disabled: disabled, Variant: woxcomponent.ButtonText, OnTap: trailingLink.OnTap, Theme: theme,
				}),
			}},
		}
	}
	return woxwidget.Container{Width: width, Height: cloudFormTextFieldHeight(theme), Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 6, Children: []woxwidget.Widget{
		label,
		input,
	}}}
}

// cloudFormCheckbox renders the legal-consent field with inline blue links beside the checkbox.
func cloudFormCheckbox(field CloudFormFieldProps, inlineLinks []CloudFormLinkProps, linkSeparator string, width float32, disabled bool, theme woxcomponent.ControlTheme) woxwidget.Widget {
	var mark woxwidget.Widget = woxwidget.Container{Width: 16, Height: 16}
	if field.Checked {
		mark = woxwidget.Align{Width: 16, Height: 16, Horizontal: 0.5, Vertical: 0.5, Child: woxwidget.Text{
			Value: "✓", Style: woxui.TextStyle{Size: theme.Scaled(12), Weight: woxui.FontWeightSemibold}, Color: theme.Text,
		}}
	}
	outline := theme.TextSecondary
	if field.Focused {
		outline = theme.Text
	}
	toggle := field.OnTap
	if disabled {
		toggle = nil
	}
	checkbox := woxwidget.Gesture{
		ID: field.ID, Cursor: woxui.PointerCursorHand, OnTap: toggle,
		Child: woxwidget.Container{Width: 18, Height: 18, Radius: 3, BorderColor: outline, BorderWidth: 1, Padding: woxwidget.UniformInsets(1), Child: mark},
	}
	linkColor := theme.Info
	if linkColor.A == 0 {
		linkColor = woxcomponent.DocumentListMarkerColor
	}
	if disabled {
		linkColor = cloudAlpha(linkColor, 140)
	}
	decorateToggle := func(child woxwidget.Widget) woxwidget.Widget {
		if toggle == nil {
			return child
		}
		return woxwidget.Gesture{Cursor: woxui.PointerCursorHand, OnTap: toggle, Child: child}
	}
	runs := []woxcomponent.RichTextRun{{
		Text:     field.Label,
		Color:    theme.Text,
		Decorate: decorateToggle,
	}}
	for index, link := range inlineLinks {
		if index > 0 && linkSeparator != "" {
			runs = append(runs, woxcomponent.RichTextRun{
				Text:     linkSeparator,
				Color:    theme.Text,
				Decorate: decorateToggle,
			})
		}
		onPress := link.OnTap
		if disabled {
			onPress = nil
		}
		runs = append(runs, woxcomponent.RichTextRun{
			ID:      link.ID,
			Text:    link.Label,
			Color:   linkColor,
			OnPress: onPress,
		})
	}
	label := woxcomponent.WoxRichText(woxcomponent.RichTextProps{
		ID:             field.ID + "-links",
		Runs:           runs,
		Style:          woxui.TextStyle{Size: 12},
		Color:          theme.Text,
		LineHeight:     18,
		TextAlignmentY: 0.5,
		Window:         field.Window,
		Theme:          theme,
	})
	return woxwidget.Container{
		Width: width,
		Child: woxwidget.Flex{
			Axis:               woxwidget.Horizontal,
			Gap:                8,
			CrossAxisAlignment: woxwidget.CrossAxisStart,
			Children: []woxwidget.Widget{
				woxwidget.Align{Width: 18, Height: max(float32(18), theme.Scaled(18)), Horizontal: 0.5, Vertical: 0.5, Child: checkbox},
				woxwidget.Expanded{Child: label},
			},
		},
	}
}

func cloudFormCheckboxCombinedText(label string, inlineLinks []CloudFormLinkProps, linkSeparator string) string {
	result := label
	for index, link := range inlineLinks {
		if index > 0 {
			result += linkSeparator
		}
		result += link.Label
	}
	return result
}

func cloudFormHasCheckbox(fields []CloudFormFieldProps) bool {
	for _, field := range fields {
		if field.Kind == "checkbox" {
			return true
		}
	}
	return false
}

func cloudFormButtonWidth(label string, hasLeadingIcon bool) float32 {
	base := float32(len([]rune(label)))*8 + 40
	if hasLeadingIcon {
		base += 24
	}
	return max(float32(66), base)
}
