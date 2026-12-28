package view

import (
	"strings"

	"wox/common"
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

const (
	OnboardingHeaderHeight    = float32(64)
	OnboardingFooterHeight    = float32(72)
	OnboardingPluginIconSize  = 72
	OnboardingInstallIconSize = 16
)

// OnboardingStepID also identifies the page to automation and navigation controls.
type OnboardingStepID string

const (
	StepWelcome      OnboardingStepID = "welcome"
	StepPermissions  OnboardingStepID = "permissions"
	StepMigrate      OnboardingStepID = "migrate"
	StepMainHotkey   OnboardingStepID = "mainHotkey"
	StepQueryConcept OnboardingStepID = "queryConcept"
	StepQueryHotkeys OnboardingStepID = "queryHotkeys"
	StepTheme        OnboardingStepID = "themeInstall"
	StepGlance       OnboardingStepID = "glance"
	StepPlugins      OnboardingStepID = "wpmInstall"
	StepFinish       OnboardingStepID = "finish"
)

// OnboardingStep describes one first-run page and its demo accent.
type OnboardingStep struct {
	ID     OnboardingStepID
	Title  string
	Accent woxui.Color
}

// OnboardingPermission describes one passive permission check and action.
type OnboardingPermission struct {
	ID          string
	Title       string
	Description string
	Ready       bool
}

// OnboardingPlugin describes one recommended Store plugin and its install state.
type OnboardingPlugin struct {
	Keyword     string
	ID          string
	Name        string
	Description string
	Icon        *woxui.Image
	Installed   bool
	Installing  bool
	Disabled    bool
}

// OnboardingMigrationSource is one installed third-party launcher.
type OnboardingMigrationSource struct {
	ID       string
	Name     string
	Version  string
	Location string
	Icon     *woxui.Image
}

// OnboardingMigrationCategory is one group of settings or plugins from the selected launcher.
type OnboardingMigrationCategory struct {
	ID    string
	Title string
	Items []OnboardingMigrationItem
}

// OnboardingMigrationItem is one setting or plugin the user can include.
type OnboardingMigrationItem struct {
	ID          string
	Title       string
	Detail      string
	Status      string
	Error       string
	Icon        *woxui.Image
	Selected    bool
	Selectable  bool
	Required    bool
	DetailLines int
	ShowIcon    bool
	Active      bool
	Succeeded   bool
	OptionLabel string
	OptionOn    bool
}

// OnboardingTheme describes one installed system theme and its resolved preview palettes.
type OnboardingTheme struct {
	ID                string
	Name              string
	Selected          bool
	IsAuto            bool
	PreviewTheme      woxcomponent.Theme
	LightPreviewTheme woxcomponent.Theme
	DarkPreviewTheme  woxcomponent.Theme
}

// OnboardingProps contains the prepared first-run state and actions.
type OnboardingProps struct {
	ReducedMotion           bool
	motion                  *onboardingMotion
	Width                   float32
	Height                  float32
	AppIcon                 *woxui.Image
	WelcomeAppIcon          *woxui.Image
	CalculatorIcon          *woxui.Image
	WebSearchIcon           *woxui.Image
	Wallpaper               *woxui.Image
	WallpaperBlurred        *woxui.Image
	Steps                   []OnboardingStep
	ActiveStep              int
	Labels                  map[string]string
	Language                string
	GlanceEnabled           bool
	GlanceLabel             string
	GlanceValue             string
	GlanceIcon              *woxui.Image
	MainHotkeyLabels        []string
	SelectHotkeyLabels      []string
	HotkeyStatus            string
	HotkeyError             bool
	HotkeyRecording         bool
	MainHotkeyTried         bool
	FirstSearchDone         bool
	QueryHotkeys            []OnboardingQueryHotkey
	ClipboardTextIcon       *woxui.Image
	Plugins                 []OnboardingPlugin
	PluginInstallIcon       *woxui.Image
	PluginsLoading          bool
	PluginsError            string
	Themes                  []OnboardingTheme
	ThemesLoading           bool
	ThemesApplying          bool
	ThemesError             string
	MigrationChoosing       bool
	MigrationSources        []OnboardingMigrationSource
	MigrationCategories     []OnboardingMigrationCategory
	MigrationLoading        bool
	MigrationImporting      bool
	MigrationDone           bool
	MigrationActiveID       string
	MigrationError          string
	MigrationUnlock         bool
	MigrationExportPath     string
	MigrationPassphrase     *woxwidget.TextEditingController
	OnPickMigrationFile     func()
	OnUnlockMigration       func()
	OnToggleMigrationOption func(string, bool)
	ThemePreviewTitle       string
	ThemePreviewTexts       []string
	ThemePreviewSubs        []string
	ThemePreviewOpen        string
	ThemePreviewMore        string
	Permissions             []OnboardingPermission
	PermissionLoading       bool
	ChoiceKind              string
	ChoiceValue             string
	ChoiceAnchor            woxui.Rect
	Choices                 []SettingsChoice
	Window                  *woxui.Window
	Theme                   woxcomponent.ControlTheme
	// PreviewTheme belongs only to illustrative launcher content.
	PreviewTheme                woxcomponent.Theme
	NextDisabled                bool
	NextLabel                   string
	SkipLabel                   string
	SkipOnboardingDisabled      bool
	ConfirmSkip                 bool
	OnCancelSkip, OnConfirmSkip func()
	OnDrag                      func()
	OnStep                      func(int)
	OnBack                      func()
	OnNext                      func()
	OnFinish                    func()
	OnSkipOnboarding            func()
	OnRecordHotkey              func()
	OnPreviewQueryHotkey        func(int)
	OnRecordQueryHotkey         func(int)
	OnToggleQueryHotkey         func(int, bool)
	OnToggleGlance              func(bool)
	OnInstallPlugin             func(string)
	OnSelectTheme               func(string)
	OnChooseMigration           func(string)
	OnToggleMigrationItem       func(string, bool)
	OnSkip                      func()
	OnOpenChoice                func(string)
	OnSelectChoice              func(string)
	OnPermission                func(string)
	OnTryQuery                  func(string)
}

// OnboardingView builds the first-run setup surface.
func OnboardingView(props OnboardingProps) woxwidget.Widget {
	if len(props.Steps) == 0 {
		return woxwidget.Container{Width: props.Width, Height: props.Height, Color: props.Theme.Background}
	}
	active := min(max(0, props.ActiveStep), len(props.Steps)-1)
	step := props.Steps[active]
	bodyHeight := max(float32(0), props.Height-props.Theme.Scaled(OnboardingHeaderHeight)-props.Theme.Scaled(OnboardingFooterHeight))
	header := onboardingHeader(props)
	// Measure the page at its natural height so wrapped copy and large controls
	// scroll together, without ever painting over the fixed navigation.
	page := woxcomponent.WoxScrollView(woxcomponent.ScrollViewProps{
		Key: woxwidget.Key("onboarding-page-" + string(step.ID)), Width: props.Width, Height: bodyHeight, Theme: props.Theme,
		Content: onboardingPageEntrance(props, step, bodyHeight),
	})
	footer := onboardingFooter(props, active)
	layers := []woxwidget.StackChild{{Child: woxwidget.Container{
		Width: props.Width, Height: props.Height, Color: props.Theme.Background,
		Child: woxwidget.Flex{Axis: woxwidget.Vertical, Children: []woxwidget.Widget{header, page, footer}},
	}}}
	if props.ChoiceKind != "" {
		title := props.Labels["language"]
		if props.ChoiceKind == "glance" {
			title = props.Labels["glance.primary"]
		}
		kind := props.ChoiceKind
		layers = append(layers, woxwidget.StackChild{Child: SettingsChoiceView(SettingsChoiceProps{
			ID: "onboarding-choice-picker", Width: props.Width, Height: props.Height, Anchor: props.ChoiceAnchor,
			Theme: props.Theme, Window: props.Window, Title: title, CurrentValue: props.ChoiceValue, Choices: props.Choices,
			OnChoose: func(index int) {
				if props.OnSelectChoice != nil && index >= 0 && index < len(props.Choices) {
					props.OnSelectChoice(props.Choices[index].Value)
				}
			},
			OnCancel: func() {
				if props.OnOpenChoice != nil {
					props.OnOpenChoice(kind)
				}
			},
		})})
	}
	if props.ConfirmSkip {
		layers = append(layers, woxwidget.StackChild{Child: woxcomponent.WoxConfirmationDialog(woxcomponent.ConfirmationDialogProps{
			ID: "onboarding-confirm-skip", Title: props.Labels["skip.title"], Message: props.Labels["skip.message"],
			CancelLabel: props.Labels["cancel"], ConfirmLabel: props.Labels["skipOnboarding"], Theme: props.Theme,
			OnCancel: props.OnCancelSkip, OnConfirm: props.OnConfirmSkip,
		})})
	}
	return woxwidget.Semantics{
		Key: "onboarding-window", AutomationID: "onboarding.window", Role: woxui.AccessibilityRoleWindow, Label: props.Labels["title"],
		Child: woxwidget.Stack{Width: props.Width, Height: props.Height, Children: layers},
	}
}

// Onboarding actions use the standard control tier, including the language picker and form fields.
func onboardingButton(props woxcomponent.ButtonProps) woxwidget.Widget {
	props.Height = props.Theme.Scaled(woxcomponent.SettingsControlHeight)
	props.FontSize = woxcomponent.ButtonFontSize
	return woxcomponent.WoxButton(props)
}

// Keep a legible mark while the shared app icon is loading.
func onboardingLogo(props OnboardingProps, size float32) woxwidget.Widget {
	if props.AppIcon != nil {
		return woxwidget.Image{Source: props.AppIcon, Width: size, Height: size}
	}
	return woxwidget.Container{
		Width: size, Height: size, Radius: size / 4, Color: props.Theme.Accent,
		Child: woxwidget.Align{Horizontal: 0.5, Vertical: 0.5, Child: woxwidget.Text{
			Value: "W", Style: woxui.TextStyle{Size: size / 2, Weight: woxui.FontWeightSemibold}, Color: props.Theme.AccentText,
		}},
	}
}

func onboardingHeader(props OnboardingProps) woxwidget.Widget {
	scale := props.Theme.Scaled
	height := scale(OnboardingHeaderHeight)
	openLanguage := func() {
		if props.OnOpenChoice != nil {
			props.OnOpenChoice("language")
		}
	}
	language := woxcomponent.WoxDropdown(woxcomponent.DropdownProps{
		ID: "onboarding-language", Label: props.Labels["language"], Value: props.Language, Width: scale(156), Height: scale(woxcomponent.SettingsControlHeight),
		Outline: props.Theme.Border, Foreground: props.Theme.Text,
		Secondary: props.Theme.TextSecondary, Theme: props.Theme, OnTap: openLanguage,
	})
	active := min(max(0, props.ActiveStep), max(0, len(props.Steps)-1))
	var trailing woxwidget.Widget = language
	if props.OnSkipOnboarding != nil && len(props.Steps) > 0 && active < len(props.Steps)-1 && props.Labels["skipOnboarding"] != "" {
		trailing = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 12, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			onboardingButton(woxcomponent.ButtonProps{
				ID: "onboarding-skip-setup", Label: props.Labels["skipOnboarding"],
				Padding: woxwidget.Insets{Left: 10, Right: 10}, Variant: woxcomponent.ButtonText,
				Disabled: props.SkipOnboardingDisabled, Theme: props.Theme, OnTap: props.OnSkipOnboarding,
			}),
			language,
		}}
	}
	var brand woxwidget.Widget = woxwidget.Container{}
	if len(props.Steps) > 0 && props.Steps[active].ID != StepWelcome && props.Steps[active].ID != StepFinish {
		brand = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 8, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			onboardingLogo(props, scale(24)),
			woxwidget.Text{Value: "Wox", Style: woxui.TextStyle{Size: scale(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightSemibold}, Color: props.Theme.Text},
		}}
	}
	content := woxwidget.Container{
		Width: props.Width, Height: height, Padding: woxwidget.Insets{Left: 28, Right: 28},
		Child: woxwidget.Align{Vertical: 0.5, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, MainAxisAlignment: woxwidget.MainAxisSpaceBetween, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{brand, trailing}}},
	}
	if drag := onboardingDragArea(props.Width, height, "onboarding-header-drag", props.OnDrag); drag != nil {
		return woxwidget.Stack{Width: props.Width, Height: height, Children: []woxwidget.StackChild{{Child: drag}, {Child: content}}}
	}
	return content
}

// Let the title and description wrap before placing the interactive section.
func onboardingPage(props OnboardingProps, step OnboardingStep, height float32) woxwidget.Widget {
	scale := props.Theme.Scaled
	innerWidth := min(float32(880), max(float32(0), props.Width-64))
	compact := height < scale(592)
	top, gap := float32(64), float32(56)
	if compact {
		top, gap = 12, 24
	} else if step.ID == StepQueryHotkeys {
		top, gap = scale(100), scale(56)
	} else if step.ID == StepMainHotkey {
		top, gap = scale(89), scale(42)
	}
	lead := woxwidget.Container{Width: props.Width, Height: top}
	if step.ID == StepWelcome || step.ID == StepFinish {
		if step.ID == StepWelcome && !compact {
			top = 96
		}
		logoSize := scale(64)
		lead.Height = top + logoSize + 16
		lead.Padding = woxwidget.Insets{Top: top, Bottom: 16}
		lead.Child = woxwidget.Align{Horizontal: 0.5, Child: props.motion.pop(onboardingLogo(props, logoSize), 0)}
		gap = 16
	}
	title := woxwidget.TextBlock{
		Value: step.Title, Width: innerWidth, LineHeight: scale(32), Centered: true,
		Style: woxui.TextStyle{Size: scale(woxcomponent.SettingsPageTitleFontSize), Weight: woxui.FontWeightSemibold}, Color: props.Theme.Text,
	}
	body := woxwidget.TextBlock{
		Value: props.Labels[string(step.ID)+".body"], Width: innerWidth, LineHeight: scale(20), Centered: true,
		Style: woxui.TextStyle{Size: scale(woxcomponent.SettingsPageDescriptionFontSize)}, Color: props.Theme.TextSecondary,
	}
	// Reserve a single-line heading for sizing previews. Longer text expands the scrollable page.
	visualHeight := height - lead.Height - title.LineHeight - 8 - body.LineHeight - gap - 16
	visual := onboardingFeatureVisual(props, step, innerWidth, visualHeight)
	return woxwidget.Container{
		Width: props.Width, Padding: woxwidget.Insets{Bottom: 16},
		Child: woxwidget.Flex{Axis: woxwidget.Vertical, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			lead, props.motion.reveal(title, 0, 12), woxwidget.Container{Height: 8}, props.motion.reveal(body, 60, 8),
			woxwidget.Container{Height: gap}, props.motion.reveal(visual, 110, 0),
		}},
	}
}

// onboardingDragArea exposes the header chrome as a native window drag target.
func onboardingDragArea(width, height float32, id string, onDrag func()) woxwidget.Widget {
	if onDrag == nil || width <= 0 || height <= 0 {
		return nil
	}
	return woxwidget.Gesture{ID: id, OnDragStart: onDrag, Child: woxwidget.Container{Width: width, Height: height}}
}

func onboardingFeatureVisual(props OnboardingProps, step OnboardingStep, width, height float32) woxwidget.Widget {
	contentWidth := min(float32(640), width)
	switch step.ID {
	case StepPermissions:
		return onboardingPermissions(props, contentWidth, 172, step.Accent)
	case StepMainHotkey, "selectionHotkey":
		return onboardingMainHotkeyVisual(props, contentWidth, step.Accent)
	case StepQueryConcept:
		return onboardingQueryConceptVisual(props, min(float32(660), width))
	case StepGlance:
		return onboardingGlanceVisual(props, contentWidth)
	case StepQueryHotkeys:
		return onboardingQueryHotkeysVisual(props, min(float32(860), width), step.Accent)
	case StepPlugins:
		return onboardingPluginsVisual(props, width)
	case StepTheme:
		return onboardingThemesVisual(props, min(float32(816), width), height, step.Accent)
	case StepMigrate:
		return onboardingMigrationVisual(props, contentWidth, height)
	case StepFinish:
		return onboardingFinishVisual(props, contentWidth, step.Accent)
	default:
		return onboardingWelcomeVisual(props, contentWidth)
	}
}

type onboardingHotkeyButtonProps struct {
	prominent bool
	id        string
	labels    []string
	recording bool
	errState  bool
	window    *woxui.Window
	theme     woxcomponent.ControlTheme
	onTap     func()
}

type onboardingHotkeyButtonState struct {
	hovered bool
}

func (s *onboardingHotkeyButtonState) InitState(_ woxwidget.StateContext, _ any) {}

func (s *onboardingHotkeyButtonState) DidUpdateWidget(_ woxwidget.StateContext, _, _ any) {}

func (s *onboardingHotkeyButtonState) Dispose() {}

// Build keeps hover local so changing a keycap does not rebuild the entire guide.
func (s *onboardingHotkeyButtonState) Build(ctx woxwidget.StateContext, widget any) woxwidget.Widget {
	p := widget.(onboardingHotkeyButtonProps)
	keyBackground := settingsColorAlpha(p.theme.Text, 13)
	keyBorder := settingsColorAlpha(p.theme.Text, 42)
	keyBorderWidth := float32(1)
	if p.prominent {
		// An opaque key face keeps the lower lip from showing through the cap.
		keyBackground = woxui.Color{R: 39, G: 39, B: 43, A: 255}
		keyBorder = settingsColorAlpha(p.theme.Text, 49)
	}
	if s.hovered && !p.recording && !p.errState {
		if p.prominent {
			keyBackground = woxui.Color{R: 49, G: 49, B: 54, A: 255}
		} else if p.theme.Hover.A != 0 {
			keyBackground = p.theme.Hover
		} else {
			keyBackground = settingsColorAlpha(p.theme.Text, 18)
		}
		if p.theme.Text.A != 0 {
			keyBorder = settingsColorAlpha(p.theme.Text, 120)
		} else {
			keyBorder = settingsColorAlpha(p.theme.Border, 230)
		}
	}
	if p.recording {
		// The accent is also the confirmed status, so listening uses the text color.
		keyBorder = onboardingHotkeyRecordingBorder(p.theme)
		keyBorderWidth = 2
	}
	if p.errState {
		keyBorder = p.theme.Error
		keyBorderWidth = 2
	}
	var chord woxwidget.Widget
	if p.prominent {
		chord = onboardingMainChord(p, keyBackground, keyBorder, keyBorderWidth)
	} else {
		chord, _ = woxcomponent.WoxHotkey(woxcomponent.HotkeyProps{
			Labels: p.labels, PlatformSymbols: true, Compact: true, Window: p.window, DensityScale: p.theme.DensityScale,
			Foreground: p.theme.Text, Background: keyBackground, Border: keyBorder,
		})
	}
	return woxwidget.Gesture{
		ID: p.id, Cursor: woxui.PointerCursorHand, OnTap: p.onTap,
		OnHover: func(inside bool) {
			if inside != s.hovered {
				ctx.SetState(func() { s.hovered = inside })
			}
		},
		Child: chord,
	}
}

// Keep each separator with its key when a long shortcut wraps. The recorder
// and accessibility label retain the original names, including sided modifiers.
func onboardingMainChord(p onboardingHotkeyButtonProps, fill, border woxui.Color, borderWidth float32) woxwidget.Widget {
	scale := p.theme.Scaled
	height, depth, radius, gap := scale(55), scale(3), scale(10), scale(14)
	keys := make([]woxwidget.Widget, 0, len(p.labels))
	for i, name := range p.labels {
		label := woxcomponent.KeycapText([]string{name})
		style := woxui.TextStyle{Size: scale(17), Weight: woxui.FontWeightSemibold}
		if label != name {
			style = woxui.TextStyle{Size: scale(25)}
		}
		width := max(scale(68), onboardingHotkeyKeycapWidth(p.window, p.theme, label, style)+scale(12))
		if name == "Space" {
			width = max(width, scale(119))
		}
		key := woxwidget.Stack{Width: width, Height: height + depth, Children: []woxwidget.StackChild{
			{Top: depth, Child: woxwidget.Container{Width: width, Height: height, Radius: radius, Color: settingsColorAlpha(p.theme.Text, 50)}},
			{Child: woxwidget.Container{Width: width, Height: height, Radius: radius, Color: fill, BorderColor: border, BorderWidth: borderWidth, Child: woxwidget.Align{
				Width: width, Height: height, Horizontal: .5, Vertical: .5, Child: woxwidget.Text{Value: label, Style: style, Color: p.theme.Text},
			}}},
		}}
		if i == 0 {
			keys = append(keys, key)
			continue
		}
		keys = append(keys, woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: gap, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			woxwidget.Text{Value: "+", Style: woxui.TextStyle{Size: scale(18)}, Color: p.theme.TextSecondary}, key,
		}})
	}
	return woxwidget.Wrap{Gap: gap, RunGap: scale(8), Children: keys}
}

// onboardingHotkeyKeycapWidth measures a keycap label when a window is attached and scales with UI density.
func onboardingHotkeyKeycapWidth(window *woxui.Window, theme woxcomponent.ControlTheme, label string, style woxui.TextStyle) float32 {
	minWidth := theme.Scaled(52)
	padX := theme.Scaled(14)
	textWidth := float32(len([]rune(label))) * theme.Scaled(8)
	if window != nil {
		if metrics, err := window.MeasureText(label, style); err == nil && metrics.Size.Width > 0 {
			textWidth = metrics.Size.Width
		}
	}
	return max(minWidth, textWidth+padX*2)
}

func onboardingMainHotkeyVisual(props OnboardingProps, width float32, accent woxui.Color) woxwidget.Widget {
	labels := props.MainHotkeyLabels
	if len(labels) == 0 {
		labels = woxcomponent.FormatHotkeyLabels("Alt+Space")
	}
	if accent.A == 0 {
		accent = props.Theme.Focus
	}
	scale := props.Theme.Scaled
	statusColor := props.Theme.TextSecondary
	statusIcon := woxcomponent.KeyboardGlyph(scale(16), statusColor)
	if props.HotkeyError {
		statusColor = props.Theme.Error
		statusIcon = woxcomponent.ErrorGlyph(scale(16), statusColor)
	} else if props.MainHotkeyTried && !props.HotkeyRecording {
		statusColor = accent
		statusIcon = woxcomponent.CheckCircleGlyph(scale(16), statusColor)
	}
	keyControl := woxwidget.Semantics{
		Key: "onboarding-main-hotkey", AutomationID: "onboarding.main_hotkey", Role: woxui.AccessibilityRoleButton,
		Label: strings.Join(labels, " + "), Description: props.Labels["hotkey.change"], Actions: []woxui.AccessibilityAction{woxui.AccessibilityActionActivate},
		OnAction: func(action woxui.AccessibilityAction, _ string) error {
			if action == woxui.AccessibilityActionActivate && props.OnRecordHotkey != nil {
				props.OnRecordHotkey()
			}
			return nil
		},
		Child: woxwidget.Focusable{
			Key: "onboarding-main-hotkey", FocusRingColor: props.Theme.Focus, FocusRingRadius: scale(10),
			OnKey: func(event woxui.KeyEvent) bool {
				// Modified keys and active recording belong to the recorder, not button activation.
				if event.Down && !event.Composing && event.Modifiers == 0 && !props.HotkeyRecording && (event.Key == woxui.KeyEnter || event.Key == woxui.KeySpace) && props.OnRecordHotkey != nil {
					props.OnRecordHotkey()
					return true
				}
				return false
			},
			Child: woxwidget.Stateful{
				Key: "onboarding-main-hotkey-button", Type: (*onboardingHotkeyButtonState)(nil),
				Widget: onboardingHotkeyButtonProps{
					id: "onboarding-main-hotkey", prominent: true, labels: labels, recording: props.HotkeyRecording,
					errState: props.HotkeyError, window: props.Window, theme: props.Theme, onTap: props.OnRecordHotkey,
				},
				CreateState: func() woxwidget.State { return &onboardingHotkeyButtonState{} },
			},
		},
	}
	var hotkeyControl woxwidget.Widget = keyControl
	if !props.HotkeyRecording && props.Labels["hotkey.change"] != "" {
		hotkeyControl = woxcomponent.WoxTooltip(woxcomponent.TooltipProps{
			Key: "onboarding-main-hotkey-tooltip", Message: props.Labels["hotkey.change"],
			PreferAbove: true, CenterX: true, Theme: props.Theme, Child: keyControl,
		})
	}
	status := woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: scale(6), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
		statusIcon,
		woxwidget.TextBlock{Value: props.HotkeyStatus, Width: max(0, width-scale(22)), ShrinkWrap: true, LineHeight: scale(18), AlignmentY: .5, Style: woxui.TextStyle{Size: scale(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightSemibold}, Color: statusColor},
	}}
	children := []woxwidget.Widget{
		hotkeyControl,
		woxwidget.Container{Padding: woxwidget.Insets{Top: scale(18), Bottom: scale(8)}, Child: status},
		onboardingLauncherStage(props, width, StepMainHotkey),
	}
	if !props.HotkeyError && !props.HotkeyRecording && !props.FirstSearchDone && props.Labels["hotkey.exercise"] != "" {
		children = append(children, props.motion.reveal(onboardingHotkeyExercise(props), 560, 0))
	}
	return woxwidget.Flex{Axis: woxwidget.Vertical, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: children}
}

// Keep the example and keycap inline so translated instructions can wrap naturally.
func onboardingHotkeyExercise(props OnboardingProps) woxwidget.Widget {
	theme := props.Theme
	var runs []woxcomponent.RichTextRun
	for _, part := range strings.Split(props.Labels["hotkey.exercise"], "{") {
		token, tail, found := strings.Cut(part, "}")
		if !found {
			token, tail = "", part
		}
		switch token {
		case "query":
			runs = append(runs, woxcomponent.RichTextRun{Text: onboardingCalculation, Color: theme.Text, Style: woxui.TextStyle{Weight: woxui.FontWeightSemibold}})
		case "esc":
			runs = append(runs, woxcomponent.RichTextRun{Text: "\u2002Esc\u2002", Color: theme.Text, Style: woxui.TextStyle{Size: woxcomponent.SettingsHelpFontSize}, Decorate: func(child woxwidget.Widget) woxwidget.Widget {
				return woxwidget.Container{Radius: theme.Scaled(5), Color: theme.InputBackground, BorderColor: theme.Border, BorderWidth: 1, Child: child}
			}})
		}
		if tail != "" {
			runs = append(runs, woxcomponent.RichTextRun{Text: tail, Color: theme.TextSecondary})
		}
	}
	return woxcomponent.WoxRichText(woxcomponent.RichTextProps{Runs: runs, Theme: theme, Window: props.Window, Centered: true, LineHeight: 21, TextAlignmentY: .5, Style: woxui.TextStyle{Size: woxcomponent.SettingsLabelFontSize}})
}

// onboardingQueryPreview gives the illustrative QueryBox its own elevated glass surface.
func onboardingQueryPreview(props OnboardingProps, width float32, queryText string) woxwidget.Widget {
	const chromeInset = float32(32)
	const chromeHeight = float32(104)
	surface := settingsColorAlpha(props.PreviewTheme.ActionBackground, 246)
	chrome := woxwidget.Painter{Width: width + chromeInset*2, Height: chromeHeight, Paint: func(displayList *woxui.DisplayList, bounds woxui.Rect) {
		for spread := float32(32); spread >= 8; spread -= 4 {
			displayList.FillRoundedRect(woxui.Rect{
				X: bounds.X + chromeInset - spread, Y: bounds.Y + 12 - spread/2 + 4,
				Width: width + spread*2, Height: 64 + spread,
			}, 10+spread/2, woxui.Color{A: 3})
		}
		displayList.FillRoundedRect(woxui.Rect{X: bounds.X + chromeInset - 2, Y: bounds.Y + 18, Width: width + 4, Height: 64}, 12, woxui.Color{A: 12})
		surfaceBounds := woxui.Rect{X: bounds.X + chromeInset, Y: bounds.Y + 12, Width: width, Height: 64}
		displayList.FillRoundedRect(surfaceBounds, 10, surface)
		displayList.StrokeRoundedRect(surfaceBounds, 10, 1, settingsColorAlpha(props.PreviewTheme.PreviewSplit, 32))
	}}
	caret := props.PreviewTheme.Cursor
	if props.motion != nil {
		letters := []rune(queryText)
		queryText = string(letters[:int(props.motion.progress(300, 300)*float32(len(letters)))])
	}
	queryChildren := []woxwidget.Widget{
		woxwidget.Text{Value: queryText, Style: woxui.TextStyle{Size: props.Theme.Scaled(14)}, Color: props.PreviewTheme.QueryText},
		woxwidget.Container{Width: 2, Height: 24, Color: caret},
	}
	trailing := woxwidget.Widget(woxcomponent.SearchGlyph(20, props.PreviewTheme.ResultSubtitle))
	if glance := onboardingConfiguredGlanceAccessory(props, props.PreviewTheme.ResultSubtitle); glance != nil {
		trailing = glance
	}
	queryChildren = append(queryChildren, woxwidget.Expanded{Child: woxwidget.Align{Height: 24, Horizontal: 1, Vertical: 0.5, Child: trailing}})
	content := woxwidget.Container{
		Width: width, Height: 64,
		Padding: woxwidget.Insets{Left: 18, Top: 20, Right: 18, Bottom: 20},
		Child:   woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 2, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: queryChildren},
	}
	return woxwidget.Stack{Width: width + chromeInset*2, Height: chromeHeight, Children: []woxwidget.StackChild{
		{Child: chrome},
		{Left: chromeInset, Top: 12, Child: content},
	}}
}

// onboardingConfiguredGlanceAccessory mirrors the currently selected Glance item in later QueryBox examples.
func onboardingConfiguredGlanceAccessory(props OnboardingProps, color woxui.Color) woxwidget.Widget {
	if !props.GlanceEnabled || strings.TrimSpace(props.GlanceValue) == "" {
		return nil
	}
	return onboardingGlanceQueryAccessory(props.GlanceValue, props.GlanceIcon, color)
}

func onboardingFeatureCard(props OnboardingProps, width, height float32, child woxwidget.Widget) woxwidget.Widget {
	return woxwidget.Container{
		Width: width, Height: height, Radius: 14, Padding: woxwidget.UniformInsets(24),
		Color: settingsColorAlpha(props.Theme.Text, 12), BorderColor: settingsColorAlpha(props.Theme.Border, 110), BorderWidth: 1,
		Child: child,
	}
}

const onboardingCalculation = "1+1"

// Only the welcome animation has a resting caret. The exercise uses the real launcher for input.
func onboardingLauncherDemoProps(props OnboardingProps, width float32, step OnboardingStepID) woxcomponent.LauncherDemoProps {
	scale := props.Theme.Scaled
	theme := props.PreviewTheme
	theme.Controls.DensityScale = props.Theme.DensityScale
	query := onboardingCalculation
	result := woxcomponent.LauncherDemoResult{Title: "2", Icon: props.CalculatorIcon, Selected: true}
	action := props.Labels["hotkey.copy"]
	if step == StepWelcome {
		query = "chr"
		result = woxcomponent.LauncherDemoResult{
			Title: props.Labels["welcome.app"], Subtitle: props.Labels["welcome.appType"], Icon: props.WelcomeAppIcon, Selected: true,
		}
		action = props.ThemePreviewOpen
	}
	typed := int(props.motion.progress(240, 300) * float32(len(query)))
	parts := []woxcomponent.LauncherDemoQueryPart{{Text: query[:typed], Color: theme.QueryText}}
	if step == StepWelcome || typed < len(query) {
		parts = append(parts, woxcomponent.LauncherDemoQueryPart{Caret: true, Color: theme.Cursor})
	}
	return woxcomponent.LauncherDemoProps{
		Width: min(width, scale(520)), Height: scale(192), Window: props.Window,
		Theme: theme, Opacity: 1, ShowQuery: true, ShowToolbar: true, TransparentToolbar: true,
		QueryHeight: scale(52), RowHeight: scale(56), ToolbarHeight: scale(40),
		QueryFontSize: scale(woxcomponent.QueryFontSize), ResultTitleFontSize: scale(woxcomponent.ResultTitleFontSize),
		ResultSubtitleFontSize: scale(woxcomponent.ResultSubtitleFontSize),
		QueryParts:             parts,
		FadeResults:            true, ResultsOpacity: props.motion.progress(540, 200),
		Results:       []woxcomponent.LauncherDemoResult{result},
		PrimaryAction: action, ActionMore: props.ThemePreviewMore,
	}
}

// Keep the launcher anchored while the query is typed and the result opens.
func onboardingLauncherStage(props OnboardingProps, width float32, step OnboardingStepID) woxwidget.Widget {
	scale := props.Theme.Scaled
	stageHeight, top := scale(238), scale(38)
	if step == StepWelcome {
		stageHeight, top = scale(248), scale(40)
	} else if props.Height > 0 && props.Height < scale(700) {
		// Keep the exercise above the footer at large interface sizes.
		stageHeight, top = scale(200), scale(16)
	}
	preview := woxcomponent.WoxLauncherDemo(onboardingLauncherDemoProps(props, width, step))
	return woxwidget.Stack{Width: width, Height: stageHeight, Children: []woxwidget.StackChild{
		{Child: woxcomponent.FadingGrid(woxcomponent.FadingGridProps{Width: width, Height: stageHeight, CenterY: stageHeight / 2, RadiusY: scale(120), Color: props.Theme.Border})},
		{Top: top, Child: woxwidget.Align{Width: width, Horizontal: 0.5, Child: props.motion.reveal(preview, 160, 12)}},
	}}
}

// Place the setup hint below the app search example.
func onboardingWelcomeVisual(props OnboardingProps, width float32) woxwidget.Widget {
	scale := props.Theme.Scaled
	stage := onboardingLauncherStage(props, width, StepWelcome)
	return woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 8, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
		stage,
		props.motion.reveal(woxwidget.TextBlock{Value: props.Labels["welcome.hint"], Width: width, Centered: true, LineHeight: scale(18), Style: woxui.TextStyle{Size: scale(woxcomponent.SettingsHelpFontSize)}, Color: props.Theme.TextSecondary}, 560, 0),
	}}
}

// onboardingQueryTokenPill renders a color-coded query segment badge.
func onboardingQueryTokenPill(theme woxcomponent.ControlTheme, text string, color woxui.Color, fontSize, height, padX, width float32) woxwidget.Widget {
	scaledHeight := theme.Scaled(height)
	return woxwidget.Container{
		Width: width, Height: scaledHeight, Radius: theme.Scaled(6),
		Color: settingsColorAlpha(color, 30), BorderColor: settingsColorAlpha(color, 96), BorderWidth: 1,
		Padding: woxwidget.Insets{Left: theme.Scaled(padX), Right: theme.Scaled(padX)},
		Child: woxwidget.TextBlock{
			Value: text, Style: woxui.TextStyle{Size: theme.Scaled(fontSize), Weight: woxui.FontWeightSemibold},
			Color: color, Height: scaledHeight, LineHeight: scaledHeight, MaxLines: 1, ShrinkWrap: width == 0, Centered: true, AlignmentY: 0.5,
		},
	}
}

const (
	onboardingStoreKeyword = "store"
	onboardingStoreCommand = "install"
	onboardingStoreSearch  = "awake"
	onboardingStoreInstall = onboardingStoreKeyword + " " + onboardingStoreCommand
	OnboardingAwakeQuery   = onboardingStoreInstall + " " + onboardingStoreSearch
)

// onboardingQueryConceptVisual explains Wox's query grammar with a breakdown bar and three progressive examples.
func onboardingQueryConceptVisual(props OnboardingProps, width float32) woxwidget.Widget {
	triggerColor := woxui.Color{R: 20, G: 184, B: 166, A: 255}
	commandColor := woxui.Color{R: 245, G: 158, B: 11, A: 255}
	searchColor := woxui.Color{R: 96, G: 165, B: 250, A: 255}

	type anatomyPart struct {
		token    string
		label    string
		color    woxui.Color
		optional bool
	}
	parts := []anatomyPart{
		{token: onboardingStoreKeyword, label: props.Labels["queryConcept.trigger"], color: triggerColor, optional: true},
		{token: onboardingStoreCommand, label: props.Labels["queryConcept.command"], color: commandColor, optional: true},
		{token: onboardingStoreSearch, label: props.Labels["queryConcept.search"], color: searchColor, optional: false},
	}

	const (
		padX     = float32(20)
		sepWidth = float32(24)
	)
	colWidth := (width - padX*2 - sepWidth*2) / 3
	barHeight := props.Theme.Scaled(60)
	barChildren := make([]woxwidget.Widget, 0, len(parts)*2-1)
	labelChildren := make([]woxwidget.Widget, 0, len(parts)*2-1)
	for index, part := range parts {
		if index > 0 {
			barChildren = append(barChildren, woxwidget.Align{
				Width: sepWidth, Height: barHeight, Horizontal: 0.5, Vertical: 0.5,
				Child: woxwidget.Text{Value: "+", Style: woxui.TextStyle{Size: props.Theme.Scaled(16)}, Color: props.Theme.TextSecondary},
			})
			labelChildren = append(labelChildren, woxwidget.Container{Width: sepWidth, Height: 1})
		}
		barChildren = append(barChildren, woxwidget.Align{
			Width: colWidth, Height: barHeight, Horizontal: 0.5, Vertical: 0.5,
			Child: props.motion.pop(onboardingQueryTokenPill(props.Theme, part.token, part.color, 15, 34, 14, 0), 150+index*100),
		})
		colItems := []woxwidget.Widget{
			woxwidget.Container{Width: 1, Height: 12, Color: settingsColorAlpha(part.color, 110)},
			woxwidget.TextBlock{
				Value: part.label, Width: colWidth, MaxLines: 1, Centered: true,
				Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightSemibold},
				Color: part.color,
			},
		}
		if part.optional {
			colItems = append(colItems, woxwidget.TextBlock{
				Value: props.Labels["queryConcept.optional"], Width: colWidth, MaxLines: 1, Centered: true,
				Style: woxui.TextStyle{Size: props.Theme.Scaled(11)}, Color: props.Theme.TextSecondary,
			})
		}
		labelChildren = append(labelChildren, woxwidget.Container{
			Width: colWidth,
			Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 4, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: colItems},
		})
	}
	anatomy := woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 0, Children: []woxwidget.Widget{
		woxwidget.Container{
			Width: width, Height: barHeight, Radius: 12,
			Color: props.Theme.InputBackground, BorderColor: settingsColorAlpha(props.Theme.Border, 96), BorderWidth: 1,
			Padding: woxwidget.Insets{Left: padX, Right: padX},
			Child:   woxwidget.Flex{Axis: woxwidget.Horizontal, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: barChildren},
		},
		woxwidget.Container{
			Width:   width,
			Padding: woxwidget.Insets{Left: padX, Right: padX},
			Child:   woxwidget.Flex{Axis: woxwidget.Horizontal, CrossAxisAlignment: woxwidget.CrossAxisStart, Children: labelChildren},
		},
	}}

	type queryExample struct {
		id     string
		tokens [3]string
		title  string
		desc   string
	}
	examples := []queryExample{
		{
			id:     "global",
			tokens: [3]string{"", "", "1+1"},
			title:  props.Labels["queryConcept.example.global.title"],
			desc:   props.Labels["queryConcept.example.global.desc"],
		},
		{
			id:     "trigger",
			tokens: [3]string{"emoji", "", "rocket"},
			title:  props.Labels["queryConcept.example.trigger.title"],
			desc:   props.Labels["queryConcept.example.trigger.desc"],
		},
		{
			id:     "command",
			tokens: [3]string{parts[0].token, parts[1].token, parts[2].token},
			title:  props.Labels["queryConcept.example.command.title"],
			desc:   props.Labels["queryConcept.example.command.desc"],
		},
	}

	rowHeight := max(float32(68), props.Theme.Scaled(68))
	tokenColWidth := min(props.Theme.Scaled(204), width*0.36)
	pillGap := props.Theme.Scaled(6)
	pillWidth := (tokenColWidth - 2*pillGap) / 3
	rows := make([]woxwidget.Widget, 0, len(examples))
	for index, example := range examples {
		var terms []string
		pills := make([]woxwidget.Widget, 0, len(example.tokens))
		// Reserve absent optional segments so each token lines up with its role across rows.
		for column, token := range example.tokens {
			if token == "" {
				pills = append(pills, woxwidget.Container{Width: pillWidth})
				continue
			}
			terms = append(terms, token)
			pills = append(pills, onboardingQueryTokenPill(props.Theme, token, parts[column].color, 12, 26, 0, pillWidth))
		}
		bottomBorder := float32(1)
		if index == len(examples)-1 {
			bottomBorder = 0
		}
		rows = append(rows, woxwidget.Container{
			Width: width, Height: rowHeight, Padding: woxwidget.Insets{Left: 18, Right: 18},
			BottomBorderColor: settingsColorAlpha(props.Theme.Border, 48), BottomBorderWidth: bottomBorder,
			Child: woxwidget.Align{Vertical: 0.5, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 16, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
				woxwidget.Container{
					Width: tokenColWidth,
					Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: pillGap, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: pills},
				},
				woxwidget.Expanded{Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 4, Children: []woxwidget.Widget{
					woxwidget.Text{Value: example.title, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightSemibold}, Color: props.Theme.Text},
					woxwidget.TextBlock{Value: example.desc, MaxLines: 2, LineHeight: props.Theme.Scaled(16), Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: props.Theme.TextSecondary},
				}}},
				onboardingButton(woxcomponent.ButtonProps{
					ID: "onboarding-try-" + example.id, Label: props.Labels["queryConcept.try"],
					Variant: woxcomponent.ButtonSecondary, Theme: props.Theme, Disabled: props.OnTryQuery == nil,
					OnTap: func() { props.OnTryQuery(strings.Join(terms, " ")) },
				}),
			}}},
		})
	}
	props.motion.stagger(rows, 320)
	examplesCard := woxwidget.Container{
		Width: width, Height: float32(len(examples)) * rowHeight, Radius: 10,
		Color: settingsColorAlpha(props.Theme.Text, 10), BorderColor: settingsColorAlpha(props.Theme.Border, 48), BorderWidth: 1,
		Child: woxwidget.Flex{Axis: woxwidget.Vertical, Children: rows},
	}

	return woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 24, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
		anatomy,
		examplesCard,
	}}
}

// onboardingPluginsVisual presents curated store plugins with their real metadata and install state.
func onboardingPluginsVisual(props OnboardingProps, width float32) woxwidget.Widget {
	if props.PluginsLoading && len(props.Plugins) == 0 {
		return woxwidget.Align{Width: width, Height: 220, Horizontal: 0.5, Vertical: 0.5, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 10, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			woxcomponent.HourglassGlyph(20, props.Theme.TextSecondary),
			woxwidget.Text{Value: props.Labels["plugins.loading"], Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsLabelFontSize)}, Color: props.Theme.TextSecondary},
		}}}
	}
	if len(props.Plugins) == 0 {
		return woxwidget.Align{Width: width, Height: 220, Horizontal: 0.5, Vertical: 0.5, Child: woxwidget.TextBlock{
			Value: props.PluginsError, Width: width, MaxLines: 3, Centered: true, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsLabelFontSize)}, Color: props.Theme.Error,
		}}
	}
	scale := props.Theme.Scaled
	gap := scale(16)
	columns := len(props.Plugins)
	// Keep partial catalogs centered and use two balanced rows for four Windows recommendations on narrow screens.
	if width < float32(columns)*scale(176)+float32(columns-1)*gap {
		columns = 2
		if width < 2*scale(176)+gap {
			columns = 1
		}
	}
	gridWidth := min(width, float32(columns)*scale(268)+float32(columns-1)*gap)
	cardWidth := (gridWidth - float32(columns-1)*gap) / float32(columns)
	descriptionWidth := max(1, min(scale(176), cardWidth-2*scale(16)))
	descriptionStyle := woxui.TextStyle{Size: scale(woxcomponent.SettingsLabelFontSize)}
	lineHeight := scale(20)
	descriptionHeight := 2 * lineHeight
	// Reserve the longest translation's height on every card so actions stay on the same baseline.
	if props.Window != nil {
		for _, plugin := range props.Plugins {
			layout := woxwidget.LayoutTextBlock(props.Window, plugin.Description, descriptionStyle, descriptionWidth, 0, lineHeight)
			descriptionHeight = max(descriptionHeight, layout.Size.Height)
		}
	}

	// Leave room for the store hint above the fixed footer on short displays.
	spacing := scale(16)
	if props.Height > 0 && props.Height < scale(728) {
		spacing = scale(8)
	}
	cards := make([]woxwidget.Widget, 0, len(props.Plugins))
	for _, plugin := range props.Plugins {
		description := woxwidget.TextBlock{
			Value: plugin.Description, Width: descriptionWidth, Style: descriptionStyle, Color: props.Theme.TextSecondary,
			LineHeight: lineHeight, Centered: true, AlignmentY: 0.5,
		}
		cards = append(cards, onboardingPluginCard(props, plugin, spacing, woxwidget.Align{
			Height: descriptionHeight, Horizontal: 0.5, Vertical: 0.5, Child: description,
		}))
	}
	props.motion.stagger(cards, 140)
	children := []woxwidget.Widget{
		woxwidget.Grid{Width: gridWidth, Columns: columns, ColumnGap: gap, RowGap: gap, Children: cards},
		woxwidget.TextBlock{
			Value: props.Labels["plugins.more"], Width: width, Centered: true, LineHeight: scale(18),
			Style: woxui.TextStyle{Size: scale(woxcomponent.SettingsHelpFontSize)}, Color: props.Theme.TextSecondary,
		},
	}
	if props.PluginsError != "" {
		children = append(children, woxwidget.TextBlock{Value: props.PluginsError, Width: width, MaxLines: 2, Centered: true, Style: woxui.TextStyle{Size: scale(woxcomponent.SettingsHelpFontSize)}, Color: props.Theme.Error})
	}
	return woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 2 * spacing, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: children}
}

// onboardingPluginCard keeps the keyword and action slots stable as icons load and installation completes.
func onboardingPluginCard(props OnboardingProps, plugin OnboardingPlugin, spacing float32, description woxwidget.Widget) woxwidget.Widget {
	theme := props.Theme
	scale := theme.Scaled
	size := scale(OnboardingPluginIconSize)
	var icon woxwidget.Widget = woxcomponent.ExtensionGlyph(scale(48), theme.TextSecondary)
	if plugin.Icon != nil {
		icon = woxwidget.Image{Source: plugin.Icon, Width: size, Height: size}
	}
	keyword := woxwidget.Container{Height: scale(28)}
	if plugin.Keyword != "" {
		keyword.Radius = scale(6)
		keyword.Padding = woxwidget.Insets{Left: scale(12), Right: scale(12)}
		keyword.Color, keyword.BorderColor, keyword.BorderWidth = theme.Surface, theme.Border, 1
		keyword.Child = woxwidget.TextBlock{
			Value: plugin.Keyword, Style: woxui.TextStyle{Size: scale(woxcomponent.SettingsLabelFontSize), Family: woxui.FontFamilyMonospace},
			LineHeight: keyword.Height, AlignmentY: 0.5, ShrinkWrap: true, MaxLines: 1, HardEllipsis: true, Color: theme.Text,
		}
	}
	return woxwidget.Container{
		Padding: woxwidget.Insets{Top: spacing + scale(12), Bottom: spacing + scale(8), Left: scale(16), Right: scale(16)},
		Radius:  scale(14), Color: theme.InputBackground, BorderColor: theme.Border, BorderWidth: 1,
		Child: woxwidget.Flex{Axis: woxwidget.Vertical, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			woxwidget.Align{Height: size, Horizontal: 0.5, Vertical: 0.5, Child: icon},
			woxwidget.Container{Height: spacing},
			woxwidget.TextBlock{Value: plugin.Name, Centered: true, MaxLines: 1, LineHeight: scale(24), AlignmentY: 0.5,
				Style: woxui.TextStyle{Size: scale(16), Weight: woxui.FontWeightSemibold}, Color: theme.Text},
			woxwidget.Container{Height: scale(8)}, description,
			woxwidget.Container{Height: spacing}, keyword,
			woxwidget.Container{Height: spacing + scale(8)}, onboardingPluginAction(props, plugin),
		}},
	}
}

// onboardingPluginAction shares a single control height across install, progress, and success states.
func onboardingPluginAction(props OnboardingProps, plugin OnboardingPlugin) woxwidget.Widget {
	theme := props.Theme
	scale := theme.Scaled
	if plugin.Installed {
		return woxwidget.Align{Height: scale(woxcomponent.SettingsControlHeight), Horizontal: 0.5, Vertical: 0.5,
			Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: scale(8), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
				woxcomponent.CheckCircleGlyph(scale(18), theme.Success),
				woxwidget.Text{Value: props.Labels["plugins.installed"], Style: woxui.TextStyle{Size: scale(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightMedium}, Color: theme.Success},
			}},
		}
	}
	label, icon := props.Labels["plugins.install"], props.PluginInstallIcon
	opacity := float32(1)
	if plugin.Disabled {
		opacity = float32(woxcomponent.DisabledContentAlpha) / 255
	}
	if plugin.Installing {
		label, icon = props.Labels["plugins.installing"], nil
	}
	return onboardingButton(woxcomponent.ButtonProps{
		ID: "onboarding-plugin-install-" + plugin.ID, Label: label, Icon: icon, IconOpacity: &opacity, IconSize: scale(OnboardingInstallIconSize), IconGap: scale(8),
		Width: scale(144), Radius: scale(6), FontWeight: woxui.FontWeightSemibold, Variant: woxcomponent.ButtonOutlinedSurface,
		Paint: &woxcomponent.ControlPaint{BorderColor: &theme.Border}, Theme: theme, Disabled: plugin.Disabled || plugin.Installing,
		OnTap: func() {
			if props.OnInstallPlugin != nil {
				props.OnInstallPlugin(plugin.ID)
			}
		},
	})
}

// onboardingThemesVisual keeps Glance available while the theme catalog loads or fails.
func onboardingThemesVisual(props OnboardingProps, width, height float32, accent woxui.Color) woxwidget.Widget {
	const gap = 16
	// Spend spare height on the preview only after reserving the Glance control and divider.
	pickerHeight := height - props.Theme.Scaled(64) - 2*gap - 1
	children := []woxwidget.Widget{
		onboardingThemePicker(props, width, pickerHeight, accent),
		woxwidget.Container{Width: width, Height: 1, Color: settingsColorAlpha(props.Theme.Border, 48)},
		props.motion.reveal(onboardingGlance(props, width, props.GlanceEnabled), 250, 0),
	}
	if len(props.Themes) > 0 && props.ThemesError != "" {
		children = append(children, woxwidget.TextBlock{Value: props.ThemesError, Width: width, MaxLines: 2, Centered: true, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: props.Theme.Error})
	}
	return woxwidget.Flex{Axis: woxwidget.Vertical, Gap: gap, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: children}
}

// onboardingThemePicker reserves the four bundled rows so loading never shifts the controls below.
func onboardingThemePicker(props OnboardingProps, width, height float32, accent woxui.Color) woxwidget.Widget {
	const columnGap, rowGap = 32, 12
	// Keep enough room for all three results in the catalog preview.
	rowHeight := max(float32(68), props.Theme.Scaled(64))
	if height < 4*rowHeight+3*rowGap {
		rowHeight = 64
	}
	previewHeight := 4*rowHeight + 3*rowGap
	if props.ThemesLoading && len(props.Themes) == 0 {
		return woxwidget.Align{Width: width, Height: previewHeight, Horizontal: 0.5, Vertical: 0.5, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 10, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			woxcomponent.HourglassGlyph(20, props.Theme.TextSecondary),
			woxwidget.Text{Value: props.Labels["theme.loading"], Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsLabelFontSize)}, Color: props.Theme.TextSecondary},
		}}}
	}
	if len(props.Themes) == 0 {
		return woxwidget.Align{Width: width, Height: previewHeight, Horizontal: 0.5, Vertical: 0.5, Child: woxwidget.TextBlock{
			Value: props.ThemesError, Width: width, MaxLines: 3, Centered: true, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsLabelFontSize)}, Color: props.Theme.Error,
		}}
	}
	activeTheme := props.Themes[0]
	for _, theme := range props.Themes {
		if theme.Selected {
			activeTheme = theme
			break
		}
	}
	listWidth := min(props.Theme.Scaled(224), width/3)
	items := make([]woxwidget.Widget, 0, len(props.Themes))
	for _, theme := range props.Themes {
		items = append(items, onboardingThemeListItem(props, theme, listWidth, rowHeight, accent))
	}
	props.motion.stagger(items, 130)
	list := woxwidget.Align{
		Width: listWidth, Height: previewHeight, Vertical: 0.5,
		Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: rowGap, Children: items},
	}
	results := make([]woxcomponent.LauncherDemoResult, len(props.ThemePreviewTexts))
	for i, title := range props.ThemePreviewTexts {
		results[i] = woxcomponent.LauncherDemoResult{Title: title, Glyph: "📁", Selected: i == 1}
		if i < len(props.ThemePreviewSubs) {
			results[i].Subtitle = props.ThemePreviewSubs[i]
		}
	}
	previewProps := ThemeSettingsProps{
		Theme: props.Theme, Wallpaper: props.Wallpaper, WallpaperBlurred: props.WallpaperBlurred,
		PreviewTitle: props.ThemePreviewTitle, PreviewResults: results,
		PreviewOpenLabel: props.ThemePreviewOpen,
		PreviewMoreLabel: props.ThemePreviewMore, Window: props.Window,
		PreviewAccessory: func(color woxui.Color) woxwidget.Widget { return onboardingConfiguredGlanceAccessory(props, color) },
	}
	catalogItem := ThemeCatalogItem{
		ID: activeTheme.ID, Name: activeTheme.Name, IsAuto: activeTheme.IsAuto, IsSystem: true,
		PreviewTheme: activeTheme.PreviewTheme, LightPreviewTheme: activeTheme.LightPreviewTheme, DarkPreviewTheme: activeTheme.DarkPreviewTheme,
	}
	stage := themePreviewStage(previewProps, catalogItem, width-listWidth-columnGap, previewHeight)
	return woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: columnGap, Children: []woxwidget.Widget{list, props.motion.reveal(stage, 260, 14)}}
}

// Keep selected and completed items consistent with the finish summary.
func onboardingCheck(theme woxcomponent.ControlTheme, accent woxui.Color) woxwidget.Widget {
	if accent.A == 0 {
		accent = theme.Focus
	}
	return woxcomponent.CheckCircleGlyph(theme.Scaled(16), accent)
}

// onboardingThemeListItem renders one theme choice with the shared Settings swatch.
func onboardingThemeListItem(props OnboardingProps, theme OnboardingTheme, width, height float32, accent woxui.Color) woxwidget.Widget {
	var swatch woxwidget.Widget = themeSwatch(theme.PreviewTheme, common.ThemeSwatchSize)
	if theme.IsAuto {
		swatch = themeAutoSwatch(theme.LightPreviewTheme, theme.DarkPreviewTheme, common.ThemeSwatchSize)
	}
	background := props.Theme.InputBackground
	border := settingsColorAlpha(props.Theme.Border, 72)
	rowChildren := []woxwidget.Widget{
		swatch,
		woxwidget.Expanded{Child: woxwidget.Text{Value: theme.Name, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightSemibold}, Color: props.Theme.Text}},
	}
	if theme.Selected {
		background = settingsColorAlpha(props.Theme.Text, 14)
		border = woxui.Color{R: 255, G: 255, B: 255, A: 255}
		rowChildren = append(rowChildren, onboardingCheck(props.Theme, accent))
	}
	selectTheme := func() {
		if props.OnSelectTheme != nil {
			props.OnSelectTheme(theme.ID)
		}
	}
	if props.ThemesApplying {
		selectTheme = nil
	}
	radius := float32(10)
	return woxcomponent.WoxListItem(woxcomponent.ListItemProps{
		ID: "onboarding-theme-" + theme.ID, Label: theme.Name, Width: width, Height: height, Radius: &radius,
		Padding: woxwidget.Insets{Left: 16, Right: 16}, Background: &background,
		BorderColor: border, BorderWidth: 1, Selected: theme.Selected,
		Disabled: props.ThemesApplying, Theme: props.Theme, OnTap: selectTheme,
		Child: woxwidget.Align{Vertical: 0.5, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 12, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: rowChildren}},
	})
}

func onboardingFinishVisual(props OnboardingProps, width float32, accent woxui.Color) woxwidget.Widget {
	queryWidth := min(float32(480), max(float32(0), width-80))
	query := onboardingQueryPreview(props, queryWidth, props.Labels["finish.query"])
	queryStage := woxwidget.Stack{Width: width, Height: 132, Children: []woxwidget.StackChild{
		{Child: woxcomponent.FadingGrid(woxcomponent.FadingGridProps{Width: width, Height: 132, CenterY: 66, RadiusY: 64, Color: props.Theme.Border})},
		{Top: 20, Child: woxwidget.Align{Width: width, Height: 104, Horizontal: 0.5, Child: props.motion.reveal(query, 200, 12)}},
	}}
	type summaryRow struct{ label, value string }
	summaries := []summaryRow{{props.Labels["finish.hotkey"], strings.Join(props.MainHotkeyLabels, " + ")}}
	for _, item := range props.QueryHotkeys {
		if item.Enabled {
			summaries = append(summaries, summaryRow{item.Name, strings.Join(item.Keys, " + ")})
		}
	}
	if props.GlanceEnabled {
		summaries = append(summaries, summaryRow{props.Labels["finish.glance"], props.GlanceLabel})
	}
	rows := make([]woxwidget.Widget, 0, len(summaries)*2-1)
	for index, summary := range summaries {
		if index > 0 {
			rows = append(rows, woxwidget.Container{Width: queryWidth, Height: 1, Color: settingsColorAlpha(props.Theme.Border, 48)})
		}
		rows = append(rows, woxwidget.Container{Width: queryWidth, Height: 44, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 12, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			props.motion.pop(onboardingCheck(props.Theme, accent), 340+index*80),
			woxwidget.Text{Value: summary.label, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsLabelFontSize)}, Color: props.Theme.Text},
			woxwidget.Expanded{Child: woxwidget.Align{Height: 44, Horizontal: 1, Vertical: 0.5, Child: woxwidget.Text{Value: summary.value, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: props.Theme.TextSecondary}}},
		}}})
	}
	pluginIcons := make([]woxwidget.Widget, 0, len(props.Plugins))
	for _, plugin := range props.Plugins {
		if !plugin.Installed {
			continue
		}
		var icon woxwidget.Widget = woxcomponent.ExtensionGlyph(20, props.Theme.TextSecondary)
		if plugin.Icon != nil {
			icon = woxwidget.Image{Source: plugin.Icon, Width: 24, Height: 24}
		}
		pluginIcons = append(pluginIcons, woxwidget.Align{Width: 24, Height: 24, Horizontal: 0.5, Vertical: 0.5, Child: icon})
	}
	if len(pluginIcons) > 0 {
		if len(rows) > 0 {
			rows = append(rows, woxwidget.Container{Width: queryWidth, Height: 1, Color: settingsColorAlpha(props.Theme.Border, 48)})
		}
		rows = append(rows, woxwidget.Container{Width: queryWidth, Height: 44, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 12, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			props.motion.pop(onboardingCheck(props.Theme, accent), 340+len(summaries)*80),
			woxwidget.Text{Value: props.Labels["finish.plugins"], Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsLabelFontSize)}, Color: props.Theme.Text},
			woxwidget.Expanded{Child: woxwidget.Align{Height: 44, Horizontal: 1, Vertical: 0.5, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 8, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: pluginIcons}}},
		}}})
	}
	return woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 12, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
		queryStage,
		woxwidget.Flex{Axis: woxwidget.Vertical, Children: rows},
		woxwidget.TextBlock{Value: props.Labels["finish.hint"], Width: queryWidth, LineHeight: props.Theme.Scaled(20), Centered: true, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: props.Theme.TextSecondary},
	}}
}

func onboardingPermissions(props OnboardingProps, width, height float32, accent woxui.Color) woxwidget.Widget {
	rows := make([]woxwidget.Widget, 0, len(props.Permissions))
	count := max(float32(1), float32(len(props.Permissions)))
	rowHeight := max(height/count, props.Theme.Scaled(86))
	cardHeight := rowHeight * count
	for index, permission := range props.Permissions {
		status := props.Labels["permission.authorize"]
		var action woxwidget.Widget
		if permission.Ready {
			action = props.motion.pop(onboardingCheck(props.Theme, accent), 250+min(index, 4)*75)
		} else {
			if props.PermissionLoading {
				status = props.Labels["permission.checking"]
			}
			action = onboardingButton(woxcomponent.ButtonProps{
				ID: "onboarding-permission-" + permission.ID, Label: status,
				Variant: woxcomponent.ButtonSecondary, Disabled: props.PermissionLoading, Theme: props.Theme,
				OnTap: func() {
					if props.OnPermission != nil {
						props.OnPermission(permission.ID)
					}
				},
			})
		}
		iconColor := props.Theme.Text
		if iconColor.A == 0 {
			iconColor = woxui.Color{R: 255, G: 255, B: 255, A: 220}
		}
		bottomBorder := float32(1)
		if index == len(props.Permissions)-1 {
			bottomBorder = 0
		}
		rows = append(rows, woxwidget.Container{
			Width: width, Height: rowHeight, Padding: woxwidget.Insets{Left: 16, Top: 14, Right: 16, Bottom: 14},
			BottomBorderColor: settingsColorAlpha(props.Theme.Border, 48), BottomBorderWidth: bottomBorder,
			Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 14, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
				woxwidget.Container{
					Width: 40, Height: 40, Radius: 8, Color: settingsColorAlpha(props.Theme.Text, 14),
					Child: woxwidget.Align{Width: 40, Height: 40, Horizontal: 0.5, Vertical: 0.5, Child: props.motion.pop(permissionIcon(permission.ID, 20, iconColor), 140+min(index, 4)*75)},
				},
				woxwidget.Expanded{Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 4, Children: []woxwidget.Widget{
					woxwidget.Text{Value: permission.Title, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightSemibold}, Color: props.Theme.Text},
					woxwidget.TextBlock{Value: permission.Description, MaxLines: 2, LineHeight: props.Theme.Scaled(16), Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: props.Theme.TextSecondary},
				}}},
				woxwidget.Align{Width: props.Theme.Scaled(120), Horizontal: 1, Vertical: 0.5, Child: action},
			}},
		})
	}
	return woxwidget.Container{
		Width: width, Height: cardHeight, Radius: 10, Color: settingsColorAlpha(props.Theme.Text, 10),
		BorderColor: settingsColorAlpha(props.Theme.Border, 48), BorderWidth: 1,
		Child: woxwidget.Flex{Axis: woxwidget.Vertical, Children: rows},
	}
}

// onboardingGlance keeps the switch at the trailing edge as the optional picker appears or disappears.
func onboardingGlance(props OnboardingProps, width float32, showPicker bool) woxwidget.Widget {
	children := []woxwidget.Widget{
		woxwidget.Container{Width: 40, Height: 40, Radius: 8, Color: settingsColorAlpha(props.Theme.Text, 14), Child: woxwidget.Align{Width: 40, Height: 40, Horizontal: 0.5, Vertical: 0.5, Child: woxcomponent.ClockGlyph(20, props.Theme.TextSecondary)}},
		woxwidget.Expanded{Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 4, Children: []woxwidget.Widget{
			woxwidget.Text{Value: props.Labels["glance.enable"], Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightSemibold}, Color: props.Theme.Text},
			woxwidget.TextBlock{Value: props.Labels["glance.enable.body"], MaxLines: 2, LineHeight: props.Theme.Scaled(16), Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: props.Theme.TextSecondary},
		}}},
	}
	if showPicker {
		children = append(children, woxcomponent.WoxDropdown(woxcomponent.DropdownProps{
			ID: "onboarding-glance-choice", Label: props.Labels["glance.primary"], Value: props.GlanceLabel, Leading: props.GlanceIcon,
			Width: props.Theme.Scaled(220), Height: props.Theme.Scaled(woxcomponent.SettingsControlHeight), Outline: settingsColorAlpha(props.Theme.TextSecondary, 96),
			Foreground: props.Theme.Text, Secondary: props.Theme.TextSecondary, Theme: props.Theme, OnTap: func() {
				if props.OnOpenChoice != nil {
					props.OnOpenChoice("glance")
				}
			},
		}))
	}
	children = append(children, woxcomponent.WoxSwitch(woxcomponent.SwitchProps{
		ID: "onboarding-glance-enable", Label: props.Labels["glance.enable"], Value: props.GlanceEnabled, Theme: props.Theme, OnChange: props.OnToggleGlance,
	}))
	return woxwidget.Align{Width: width, Height: props.Theme.Scaled(64), Vertical: 0.5, Child: woxwidget.Flex{
		Axis: woxwidget.Horizontal, Gap: 16, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: children,
	}}
}

func onboardingGlanceVisual(props OnboardingProps, width float32) woxwidget.Widget {
	queryWidth := min(float32(560), width)
	queryChildren := []woxwidget.Widget{
		woxwidget.Expanded{Child: woxwidget.Align{Height: 64, Vertical: 0.5, Child: woxwidget.Text{
			Value: props.Labels["glance.query"], Style: woxui.TextStyle{Size: props.Theme.Scaled(18), Weight: woxui.FontWeightSemibold}, Color: props.PreviewTheme.QueryText,
		}}},
	}
	if glance := onboardingConfiguredGlanceAccessory(props, props.PreviewTheme.ResultSubtitle); glance != nil {
		queryChildren = append(queryChildren, props.motion.pop(glance, 340))
	}
	const chromeInset = float32(28)
	const chromeHeight = float32(96)
	chrome := woxwidget.Painter{Width: queryWidth + chromeInset*2, Height: chromeHeight, Paint: func(displayList *woxui.DisplayList, bounds woxui.Rect) {
		for spread := float32(28); spread >= 8; spread -= 4 {
			displayList.FillRoundedRect(woxui.Rect{X: bounds.X + chromeInset - spread, Y: bounds.Y + 12 - spread/2 + 4, Width: queryWidth + spread*2, Height: 64 + spread}, 10+spread/2, woxui.Color{A: 3})
		}
		displayList.FillRoundedRect(woxui.Rect{X: bounds.X + chromeInset - 2, Y: bounds.Y + 18, Width: queryWidth + 4, Height: 64}, 12, woxui.Color{A: 12})
		surface := woxui.Rect{X: bounds.X + chromeInset, Y: bounds.Y + 12, Width: queryWidth, Height: 64}
		displayList.FillRoundedRect(surface, 10, settingsColorAlpha(props.PreviewTheme.ActionBackground, 246))
		displayList.StrokeRoundedRect(surface, 10, 1, settingsColorAlpha(props.PreviewTheme.PreviewSplit, 32))
	}}
	queryContent := woxwidget.Container{
		Width: queryWidth, Height: 64,
		Padding: woxwidget.Insets{Left: 20, Top: 14, Right: 16, Bottom: 14},
		Child:   woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 12, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: queryChildren},
	}
	queryBox := woxwidget.Stack{Width: queryWidth + chromeInset*2, Height: chromeHeight, Children: []woxwidget.StackChild{
		{Child: chrome},
		{Left: chromeInset, Top: 12, Child: queryContent},
	}}
	queryStage := woxwidget.Stack{Width: width, Height: 156, Children: []woxwidget.StackChild{
		{Top: -176, Child: woxcomponent.FadingGrid(woxcomponent.FadingGridProps{Width: width, Height: 332, CenterY: 220, RadiusY: 88, Color: props.PreviewTheme.PreviewSplit})},
		{Child: woxwidget.Align{Width: width, Height: chromeHeight, Horizontal: 0.5, Child: queryBox}},
	}}
	return woxwidget.Flex{Axis: woxwidget.Vertical, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
		props.motion.reveal(queryStage, 160, 12),
		woxwidget.Container{Width: queryWidth, Height: 1, Color: settingsColorAlpha(props.PreviewTheme.PreviewSplit, 48)},
		woxwidget.Container{Width: queryWidth, Height: 20},
		props.motion.reveal(onboardingGlance(props, queryWidth, true), 270, 0),
	}}
}

// migrationSourceVersion shows a detected launcher version such as v2.8.2.0.
func migrationSourceVersion(version string) string {
	version = strings.TrimSpace(version)
	if version == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(version), "v") {
		return "v" + version[1:]
	}
	return "v" + version
}

func migrationSourceTitle(name, version string, props OnboardingProps) []woxwidget.Widget {
	lines := []woxwidget.Widget{
		woxwidget.Text{Value: name, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightSemibold}, Color: props.Theme.Text},
	}
	if version != "" {
		lines = append(lines, woxwidget.TextBlock{Value: version, MaxLines: 1, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: props.Theme.TextSecondary})
	}
	return lines
}

// onboardingMigrationVisual lists installed launchers, or the grouped settings of the one in use.
func onboardingMigrationVisual(props OnboardingProps, width, height float32) woxwidget.Widget {
	if props.MigrationChoosing && len(props.MigrationSources) > 1 {
		return onboardingMigrationChooser(props, width)
	}
	return onboardingMigrationCatalog(props, width, height)
}

func onboardingMigrationChooser(props OnboardingProps, width float32) woxwidget.Widget {
	rows := make([]woxwidget.Widget, 0, len(props.MigrationSources))
	for index, source := range props.MigrationSources {
		source := source
		bottomBorder := float32(1)
		if index == len(props.MigrationSources)-1 {
			bottomBorder = 0
		}
		var icon woxwidget.Widget = woxcomponent.ExtensionGlyph(24, props.Theme.TextSecondary)
		if source.Icon != nil {
			icon = woxwidget.Image{Source: source.Icon, Width: 28, Height: 28}
		}
		version := migrationSourceVersion(source.Version)
		choose := func() {
			if props.OnChooseMigration != nil {
				props.OnChooseMigration(source.ID)
			}
		}
		id := "onboarding-migrate-source-" + source.ID
		rows = append(rows, woxwidget.Semantics{
			Key: woxwidget.Key(id), AutomationID: id, Role: woxui.AccessibilityRoleButton, Label: source.Name,
			Actions: []woxui.AccessibilityAction{woxui.AccessibilityActionActivate},
			OnAction: func(action woxui.AccessibilityAction, _ string) error {
				if action == woxui.AccessibilityActionActivate {
					choose()
				}
				return nil
			},
			Child: woxwidget.Gesture{ID: id, OnTap: choose, Child: woxwidget.Container{
				Width: width, Height: 72, Padding: woxwidget.Insets{Left: 16, Top: 12, Right: 16, Bottom: 12},
				BottomBorderColor: settingsColorAlpha(props.Theme.Border, 48), BottomBorderWidth: bottomBorder,
				Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 12, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
					woxwidget.Container{Width: 40, Height: 40, Radius: 8, Color: settingsColorAlpha(props.Theme.Text, 14), Child: woxwidget.Align{Width: 40, Height: 40, Horizontal: 0.5, Vertical: 0.5, Child: icon}},
					woxwidget.Expanded{Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 4, Children: migrationSourceTitle(source.Name, version, props)}},
					onboardingButton(woxcomponent.ButtonProps{
						ID: "onboarding-migrate-import-" + source.ID, Label: props.Labels["migrate.import"],
						Variant: woxcomponent.ButtonSecondary, Theme: props.Theme, OnTap: choose,
					}),
				}},
			}},
		})
	}
	props.motion.stagger(rows, 150)
	return woxwidget.Container{
		Width: width, Radius: 10, Color: settingsColorAlpha(props.Theme.Text, 10), BorderColor: settingsColorAlpha(props.Theme.Border, 48), BorderWidth: 1,
		Child: woxwidget.Flex{Axis: woxwidget.Vertical, Children: rows},
	}
}

func onboardingMigrationCatalog(props OnboardingProps, width, height float32) woxwidget.Widget {
	if props.MigrationUnlock {
		return onboardingMigrationUnlock(props, width)
	}
	if props.MigrationLoading && len(props.MigrationCategories) == 0 {
		return woxwidget.Align{Width: width, Height: 180, Horizontal: 0.5, Vertical: 0.5, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 10, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			woxcomponent.HourglassGlyph(20, props.Theme.TextSecondary),
			woxwidget.Text{Value: props.Labels["migrate.loading"], Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsLabelFontSize)}, Color: props.Theme.TextSecondary},
		}}}
	}
	header := onboardingMigrationSourceHeader(props, selectedMigrationSource(props), width)
	rows := onboardingMigrationRows(props, width)
	props.motion.stagger(rows, 190)
	children := []woxwidget.Widget{header}
	if len(rows) == 0 {
		children = append(children, woxwidget.Align{Width: width, Height: 72, Horizontal: 0.5, Vertical: 0.5, Child: woxwidget.Text{
			Value: props.Labels["migrate.empty"], Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsLabelFontSize)}, Color: props.Theme.TextSecondary,
		}})
	} else {
		contentHeight := onboardingMigrationContentHeight(props.MigrationCategories)
		viewport := contentHeight
		available := max(float32(160), height-72)
		if props.MigrationError != "" {
			available = max(float32(160), available-40)
		}
		if viewport > available {
			viewport = available
		}
		list := woxwidget.Widget(woxwidget.Flex{Axis: woxwidget.Vertical, Children: rows})
		if contentHeight > viewport {
			var keepVisible woxwidget.Key
			if props.MigrationActiveID != "" {
				keepVisible = onboardingMigrationRowKey(props.MigrationActiveID)
			}
			list = woxcomponent.WoxScrollView(woxcomponent.ScrollViewProps{
				Key: "onboarding-migrate-items", Width: width, Height: viewport, ContentWidth: width, ContentHeight: contentHeight,
				Content: list, Theme: props.Theme, ThumbColor: props.Theme.TextSecondary, KeepVisibleKey: keepVisible,
			})
		}
		children = append(children, woxwidget.Container{
			Width: width, Height: viewport, Radius: 10, Color: settingsColorAlpha(props.Theme.Text, 10),
			BorderColor: settingsColorAlpha(props.Theme.Border, 48), BorderWidth: 1, Child: list,
		})
	}
	if props.MigrationError != "" {
		children = append(children, woxwidget.TextBlock{Value: props.MigrationError, Width: width, MaxLines: 2, Centered: true, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: props.Theme.Error})
	}
	return woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 12, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: children}
}

func onboardingMigrationContentHeight(categories []OnboardingMigrationCategory) float32 {
	var height float32
	for _, category := range categories {
		height += 36
		for _, item := range category.Items {
			height += onboardingMigrationItemHeight(item)
		}
	}
	return height
}

func onboardingMigrationItemHeight(item OnboardingMigrationItem) float32 {
	height := float32(64)
	if item.DetailLines > 1 {
		height += float32(24 * (item.DetailLines - 1))
	}
	if item.OptionLabel != "" {
		height = 96
	}
	if item.Error != "" {
		height += 40
	}
	return height
}

func onboardingMigrationDetailLines(item OnboardingMigrationItem) int {
	if item.DetailLines > 1 {
		return item.DetailLines
	}
	return 1
}

func onboardingMigrationUnlock(props OnboardingProps, width float32) woxwidget.Widget {
	header := onboardingMigrationSourceHeader(props, selectedMigrationSource(props), width)
	path := props.MigrationExportPath
	if path == "" {
		path = props.Labels["migrate.file"]
	}
	continueLabel := props.Labels["migrate.continue"]
	var fieldBackground woxui.Color
	var fieldText woxui.Color
	if props.MigrationLoading {
		continueLabel = props.Labels["migrate.unlocking"]
		fieldBackground = settingsColorAlpha(props.Theme.TextSecondary, 72)
		fieldText = settingsColorAlpha(props.Theme.TextSecondary, 180)
	}
	children := []woxwidget.Widget{
		header,
		woxwidget.TextBlock{Value: props.Labels["migrate.help"], Width: width, MaxLines: 6, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsLabelFontSize)}, Color: props.Theme.TextSecondary},
		onboardingButton(woxcomponent.ButtonProps{
			ID: "onboarding-migrate-file", Label: path, Width: width, Variant: woxcomponent.ButtonSecondary, Theme: props.Theme,
			Disabled: props.MigrationLoading, OnTap: props.OnPickMigrationFile,
		}),
		woxcomponent.WoxTextField(woxcomponent.TextFieldProps{
			ID: "onboarding-migrate-passphrase", Width: width, Height: props.Theme.Scaled(woxcomponent.SettingsControlHeight), Protected: true, Autofocus: !props.MigrationLoading,
			Disabled: props.MigrationLoading, Background: fieldBackground, TextColor: fieldText,
			Controller: props.MigrationPassphrase, Hint: props.Labels["migrate.passphrase"], Window: props.Window, Theme: props.Theme,
		}),
		onboardingButton(woxcomponent.ButtonProps{
			ID: "onboarding-migrate-unlock", Label: continueLabel, Width: width, Variant: woxcomponent.ButtonPrimary, Theme: props.Theme,
			Disabled: props.MigrationLoading, OnTap: props.OnUnlockMigration,
		}),
	}
	if props.MigrationError != "" {
		children = append(children, woxwidget.TextBlock{Value: props.MigrationError, Width: width, MaxLines: 3, Centered: true, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: props.Theme.Error})
	}
	return woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 12, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: children}
}

func onboardingMigrationRowKey(id string) woxwidget.Key {
	return woxwidget.Key("onboarding-migrate-row-" + id)
}

func selectedMigrationSource(props OnboardingProps) OnboardingMigrationSource {
	if len(props.MigrationSources) == 1 {
		return props.MigrationSources[0]
	}
	for _, source := range props.MigrationSources {
		if source.ID != "" {
			return source
		}
	}
	return OnboardingMigrationSource{}
}

func onboardingMigrationSourceHeader(props OnboardingProps, source OnboardingMigrationSource, width float32) woxwidget.Widget {
	if source.Name == "" {
		return woxwidget.Container{Width: width}
	}
	var icon woxwidget.Widget = woxcomponent.ExtensionGlyph(24, props.Theme.TextSecondary)
	if source.Icon != nil {
		icon = woxwidget.Image{Source: source.Icon, Width: 28, Height: 28}
	}
	return woxwidget.Container{
		Width: width, Height: 56, Padding: woxwidget.Insets{Left: 16, Right: 16},
		Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 12, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			woxwidget.Container{Width: 40, Height: 40, Radius: 8, Color: settingsColorAlpha(props.Theme.Text, 14), Child: woxwidget.Align{Width: 40, Height: 40, Horizontal: 0.5, Vertical: 0.5, Child: icon}},
			woxwidget.Expanded{Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 2, Children: migrationSourceTitle(source.Name, migrationSourceVersion(source.Version), props)}},
		}},
	}
}

func onboardingMigrationRows(props OnboardingProps, width float32) []woxwidget.Widget {
	rows := make([]woxwidget.Widget, 0)
	for categoryIndex, category := range props.MigrationCategories {
		category := category
		rows = append(rows, woxwidget.Container{
			Width: width, Height: 36, Padding: woxwidget.Insets{Left: 16, Right: 16},
			Child: woxwidget.Align{Width: width - 32, Height: 36, Vertical: 0.5, Child: woxwidget.Text{
				Value: category.Title, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsHelpFontSize), Weight: woxui.FontWeightSemibold}, Color: props.Theme.TextSecondary,
			}},
		})
		for index, item := range category.Items {
			item := item
			bottomBorder := float32(0)
			if index < len(category.Items)-1 || categoryIndex < len(props.MigrationCategories)-1 {
				bottomBorder = 1
			}
			rows = append(rows, woxwidget.Keyed{Key: onboardingMigrationRowKey(item.ID), Child: onboardingMigrationItemRow(props, item, width, bottomBorder)})
		}
	}
	return rows
}

func onboardingMigrationItemRow(props OnboardingProps, item OnboardingMigrationItem, width, bottomBorder float32) woxwidget.Widget {
	var leading woxwidget.Widget
	switch {
	case item.Succeeded:
		leading = woxcomponent.CheckCircleGlyph(18, onboardingMigrationSuccessColor(props.Theme))
	case item.Error != "":
		leading = woxcomponent.ErrorGlyph(18, props.Theme.Error)
	case item.Active:
		leading = woxcomponent.HourglassGlyph(18, props.Theme.TextSecondary)
	case (item.Selectable || item.Required) && item.Status == "":
		itemID := item.ID
		leading = woxcomponent.WoxCheckbox(woxcomponent.CheckboxProps{
			ID: "onboarding-migrate-item-" + item.ID, Label: item.Title, Value: item.Selected,
			Disabled: item.Required || props.MigrationImporting || props.MigrationDone, Theme: props.Theme,
			OnChange: func(selected bool) {
				if props.OnToggleMigrationItem != nil {
					props.OnToggleMigrationItem(itemID, selected)
				}
			},
		})
	default:
		leading = woxwidget.Text{Value: item.Status, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: props.Theme.TextSecondary}
	}
	children := []woxwidget.Widget{leading}
	if item.ShowIcon {
		var icon woxwidget.Widget = woxcomponent.ExtensionGlyph(24, props.Theme.TextSecondary)
		if item.Icon != nil {
			icon = woxwidget.Image{Source: item.Icon, Width: 28, Height: 28}
		}
		children = append(children, woxwidget.Container{Width: 40, Height: 40, Radius: 8, Color: settingsColorAlpha(props.Theme.Text, 14), Child: woxwidget.Align{Width: 40, Height: 40, Horizontal: 0.5, Vertical: 0.5, Child: icon}})
	}
	lines := []woxwidget.Widget{
		woxwidget.Text{Value: item.Title, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightSemibold}, Color: props.Theme.Text},
		woxwidget.TextBlock{Value: item.Detail, MaxLines: onboardingMigrationDetailLines(item), Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: props.Theme.TextSecondary},
	}
	if item.OptionLabel != "" {
		itemID := item.ID
		lines = append(lines, woxcomponent.WoxCheckbox(woxcomponent.CheckboxProps{
			ID: "onboarding-migrate-option-" + item.ID, Label: item.OptionLabel, Value: item.OptionOn,
			Disabled: props.MigrationImporting || props.MigrationDone, Theme: props.Theme,
			OnChange: func(selected bool) {
				if props.OnToggleMigrationOption != nil {
					props.OnToggleMigrationOption(itemID, selected)
				}
			},
		}))
	}
	if item.Error != "" {
		lines = append(lines, woxwidget.TextBlock{Value: item.Error, MaxLines: 2, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: props.Theme.Error})
	}
	children = append(children, woxwidget.Expanded{Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 4, Children: lines}})
	return woxwidget.Container{
		Width: width, Height: onboardingMigrationItemHeight(item), Padding: woxwidget.Insets{Left: 16, Top: 12, Right: 16, Bottom: 12},
		BottomBorderColor: settingsColorAlpha(props.Theme.Border, 48), BottomBorderWidth: bottomBorder,
		Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 12, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: children},
	}
}

// onboardingHotkeyRecordingBorder marks a key that is waiting for input.
// A missing text color falls back to white, which stays visible on the dark page.
func onboardingHotkeyRecordingBorder(theme woxcomponent.ControlTheme) woxui.Color {
	if theme.Text.A != 0 {
		return theme.Text
	}
	return woxui.Color{R: 255, G: 255, B: 255, A: 255}
}

func onboardingMigrationSuccessColor(theme woxcomponent.ControlTheme) woxui.Color {
	if theme.Success.A != 0 {
		return theme.Success
	}
	return woxui.Color{R: 45, G: 212, B: 191, A: 255}
}

func onboardingFooter(props OnboardingProps, active int) woxwidget.Widget {
	last := active == len(props.Steps)-1
	nextLabel := props.Labels["next"]
	if props.NextLabel != "" && !last {
		nextLabel = props.NextLabel
	}
	nextAction := props.OnNext
	nextID := "onboarding-next"
	if last {
		nextLabel = props.Labels["finish"]
		nextAction = props.OnFinish
		nextID = "onboarding-finish"
	}
	scale := props.Theme.Scaled
	controlHeight := scale(woxcomponent.SettingsControlHeight)
	stepWidth := scale(24)
	narrow := props.Width < scale(800)
	dots := make([]woxwidget.Widget, 0, len(props.Steps))
	for index, step := range props.Steps {
		disabled := props.NextDisabled && index > active
		color := settingsColorAlpha(props.Theme.TextSecondary, 112)
		width := scale(6)
		if index == active {
			color, width = props.Theme.Text, scale(16)
		} else if disabled {
			color = settingsColorAlpha(props.Theme.Disabled, 64)
		}
		id := "onboarding-step-" + string(step.ID)
		// Arrow keys already move between steps. Keep Tab on the page actions.
		dot := woxcomponent.WoxListItem(woxcomponent.ListItemProps{
			ID: id, Label: step.Title, Selected: index == active, Disabled: disabled, SkipFocus: true,
			Width: stepWidth, Height: controlHeight, Theme: props.Theme, Background: &woxui.Color{},
			Child: woxwidget.Align{Horizontal: 0.5, Vertical: 0.5, Child: woxwidget.Container{Width: width, Height: scale(6), Radius: scale(3), Color: color}},
			OnTap: func() {
				if props.OnStep != nil {
					props.OnStep(index)
				}
			},
		})
		target := woxcomponent.WoxTooltip(woxcomponent.TooltipProps{
			Key: woxwidget.Key(id + "-tooltip"), Message: step.Title, Theme: props.Theme, PreferAbove: true, CenterX: true, Child: dot,
		})
		if narrow {
			target = woxwidget.Expanded{Child: target}
		}
		dots = append(dots, target)
	}
	nextButton := onboardingButton(woxcomponent.ButtonProps{
		ID: nextID, Label: nextLabel, FontWeight: woxui.FontWeightSemibold, Variant: woxcomponent.ButtonPrimary, Disabled: props.NextDisabled, Theme: props.Theme, Padding: woxwidget.Insets{Left: 28, Right: 28}, OnTap: nextAction,
	})
	var nextCluster woxwidget.Widget = nextButton
	if props.SkipLabel != "" && props.OnSkip != nil {
		nextCluster = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 8, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			onboardingButton(woxcomponent.ButtonProps{
				ID: "onboarding-skip", Label: props.SkipLabel, Variant: woxcomponent.ButtonText, Theme: props.Theme, OnTap: props.OnSkip,
			}),
			nextButton,
		}}
	}
	var back woxwidget.Widget
	if active > 0 {
		back = onboardingButton(woxcomponent.ButtonProps{
			ID: "onboarding-back", Label: props.Labels["back"], Padding: woxwidget.Insets{Left: 8, Right: 8},
			Variant: woxcomponent.ButtonText, Theme: props.Theme, OnTap: props.OnBack,
		})
	}
	progress := woxwidget.Align{Height: controlHeight, Horizontal: 0.5, Vertical: 0.5, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Children: dots}}
	var row woxwidget.Widget
	if narrow {
		// Long translated actions, especially Skip + Import, take priority on small screens.
		progress.Child = woxwidget.Constrained{MaxWidth: stepWidth * float32(len(dots)), Child: progress.Child}
		row = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 8, Children: []woxwidget.Widget{back, woxwidget.Expanded{Child: progress}, nextCluster}}
	} else {
		// Keep the steps centered in the window as the action labels change.
		var children []woxwidget.StackChild
		if back != nil {
			children = append(children, woxwidget.StackChild{Child: back})
		}
		children = append(children, woxwidget.StackChild{Child: progress}, woxwidget.StackChild{AnchorRight: true, Child: nextCluster})
		row = woxwidget.Stack{Width: props.Width - 56, Height: controlHeight, Children: children}
	}
	return woxwidget.Container{
		Width: props.Width, Height: scale(OnboardingFooterHeight),
		Padding: woxwidget.Insets{Left: 28, Right: 28},
		Child:   woxwidget.Align{Vertical: 0.5, Child: row},
	}
}

// permissionIcon returns the monochrome SVG for one onboarding permission row.
func permissionIcon(id string, size float32, color woxui.Color) woxwidget.Widget {
	if id == "accessibility" {
		return woxcomponent.AccessibilityGlyph(size, color)
	}
	return woxcomponent.DiskAccessGlyph(size, color)
}

func permissionGlyph(id string) string {
	if id == "accessibility" {
		return "A"
	}
	return "F"
}
