package icons

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"wox/common"
	woxsvg "wox/util/svg"
)

// Measure the visible strokes at idle and hover sizes, including fractional and Retina scales.
func TestTrackIconsOpticallyCentered(t *testing.T) {
	for _, name := range []string{ActionSkipPrevious, ActionSkipNext} {
		source := strings.ReplaceAll(Get(name).ImageData, "var(--wox-theme-icon-color)", "#ffffff")
		for _, size := range []int{14, 16, 21, 24, 28, 32} {
			img, err := woxsvg.Render(source, size, size)
			if err != nil {
				t.Fatal(err)
			}
			center := float64(size-1) / 2
			var ink, dx, dy float64
			for y := range size {
				for x := range size {
					alpha := float64(img.RGBAAt(x, y).A)
					ink += alpha
					dx += (float64(x) - center) * alpha
					dy += (float64(y) - center) * alpha
				}
			}
			if ink == 0 || math.Abs(dx/ink) > 0.5 || math.Abs(dy/ink) > 0.5 {
				t.Errorf("%s at %d px: ink center offset (%.2f, %.2f), want within half a pixel", name, size, dx/ink, dy/ink)
			}
		}
	}
}

// TestPluginIconsAreVectorOnly keeps built-in identities scalable without embedded raster images.
func TestPluginIconsAreVectorOnly(t *testing.T) {
	for name, icon := range defaultPluginIcons {
		if icon.ImageType != common.WoxImageTypeSvg || strings.Contains(icon.ImageData, "base64,") || strings.Contains(icon.ImageData, "<image") {
			t.Fatalf("plugin icon %s must contain SVG geometry only", name)
		}
		for _, size := range []int{18, 48} {
			img, err := woxsvg.Render(icon.ImageData, size, size)
			if err != nil {
				t.Fatalf("render %s at %d: %v", name, size, err)
			}
			visible := false
			for y := 0; y < size; y++ {
				for x := 0; x < size; x++ {
					visible = visible || img.RGBAAt(x, y).A > 0
				}
			}
			if !visible {
				t.Fatalf("plugin icon %s is blank at %d", name, size)
			}
		}
	}
}

// Check the rendered silhouette so different view boxes can still share one optical size.
func TestBuiltInPluginIconsFillRoundedTiles(t *testing.T) {
	for name, icon := range defaultPluginIcons {
		// These catalog illustrations have no corresponding built-in plugin.
		if name == PluginNotes || name == PluginWebview {
			continue
		}
		if strings.Contains(icon.ImageData, "var(--wox-theme-icon-color)") {
			t.Errorf("%s must keep its colors in both appearances", name)
		}
		for _, size := range []int{16, 18, 24, 32, 48} {
			img, err := woxsvg.Render(icon.ImageData, size, size)
			if err != nil {
				t.Fatalf("render %s at %d: %v", name, size, err)
			}
			mid, end := size/2, size-1
			for _, p := range [][2]int{{0, mid}, {end, mid}, {mid, 0}, {mid, end}} {
				if img.RGBAAt(p[0], p[1]).A < 128 {
					t.Errorf("%s at %d px has transparent padding at %v", name, size, p)
				}
			}
			for _, p := range [][2]int{{0, 0}, {end, 0}, {0, end}, {end, end}} {
				if img.RGBAAt(p[0], p[1]).A != 0 {
					t.Errorf("%s at %d px has a filled corner at %v", name, size, p)
				}
			}
		}
	}
}

func TestStaticActivityIconsRenderAsSVG(t *testing.T) {
	for name, icon := range map[string]common.WoxImage{
		"media playing": Get(StatusPlaying),
		"running":       Get(StatusRunning),
		"loading":       Get(StatusLoading),
	} {
		if icon.ImageType != common.WoxImageTypeSvg {
			t.Fatalf("%s icon type = %q, want svg", name, icon.ImageType)
		}
		if _, err := woxsvg.Render(icon.ImageData, 48, 48); err != nil {
			t.Fatalf("render %s icon: %v", name, err)
		}
	}
}

func TestCommunityBrandIconsRenderFromSvgl(t *testing.T) {
	for _, name := range []string{BrandReddit, BrandDiscord} {
		icon := Get(name)
		if strings.Contains(icon.ImageData, "var(--wox-theme-icon-color)") {
			t.Fatalf("community brand icon %s must keep authored colors from svgl", name)
		}
		img, err := woxsvg.Render(icon.ImageData, 22, 22)
		if err != nil {
			t.Fatalf("render %s: %v", name, err)
		}
		colored := false
		for y := 0; y < 22; y++ {
			for x := 0; x < 22; x++ {
				pixel := img.RGBAAt(x, y)
				colored = colored || pixel.A > 0 && (pixel.R != pixel.G || pixel.G != pixel.B)
			}
		}
		if !colored {
			t.Fatalf("community brand icon %s rendered blank or monochrome", name)
		}
	}
}

func TestLMStudioBrandIconRendersInColor(t *testing.T) {
	icon := Get(BrandLMStudio)
	if strings.Contains(icon.ImageData, "var(--wox-theme-icon-color)") {
		t.Fatal("LM Studio icon must retain its official colors")
	}
	img, err := woxsvg.Render(icon.ImageData, 32, 32)
	if err != nil {
		t.Fatal(err)
	}
	background := img.RGBAAt(16, 16)
	bar := img.RGBAAt(16, 6)
	if background.A == 0 || background.B <= background.R || bar.R < 240 || bar.G < 240 || bar.B < 240 {
		t.Fatalf("LM Studio icon colors: background=%v, bar=%v", background, bar)
	}
}

func TestChatPickerIconsRenderInColor(t *testing.T) {
	for _, name := range []string{ChatSelectFile, ChatSelectFolder} {
		icon := Get(name)
		if strings.Contains(icon.ImageData, "var(--wox-theme-icon-color)") {
			t.Fatalf("chat catalog icon %s must retain its authored colors", name)
		}
		img, err := woxsvg.Render(icon.ImageData, 18, 18)
		if err != nil {
			t.Fatalf("render %s: %v", name, err)
		}
		colored := false
		for y := 0; y < 18; y++ {
			for x := 0; x < 18; x++ {
				pixel := img.RGBAAt(x, y)
				colored = colored || pixel.A > 0 && (pixel.R != pixel.G || pixel.G != pixel.B)
			}
		}
		if !colored {
			t.Fatalf("chat catalog icon %s rendered blank or monochrome", name)
		}
	}
}

func TestUIIconsAreCategorizedSVGs(t *testing.T) {
	categories := map[string]bool{}
	for name, icon := range defaultUIIcons {
		category, _, ok := strings.Cut(name, ".")
		if !ok || icon.ImageType != common.WoxImageTypeSvg || !strings.HasPrefix(icon.ImageData, "<svg") {
			t.Fatalf("UI icon %q is not a categorized SVG", name)
		}
		categories[category] = true
	}
	for _, category := range []string{"settings", "control", "screenshot", "usage", "runtime", "plugin"} {
		if !categories[category] {
			t.Fatalf("UI icon category %q is empty", category)
		}
	}
}

func TestWindowChromeIconsMatchWindowsCaptionGeometry(t *testing.T) {
	maximize := Get(ControlWindowMaximize).ImageData
	restore := Get(ControlWindowRestore).ImageData
	if strings.Contains(maximize, "rx=") || strings.Contains(restore, "rx=") {
		t.Fatal("Windows caption icons should stay sharp-cornered")
	}
	if !strings.Contains(restore, "<path") || !strings.Contains(restore, "<rect") {
		t.Fatal("restore icon should be a front square plus the back top and right edges")
	}
	for name, source := range map[string]string{"maximize": maximize, "restore": restore} {
		if _, err := woxsvg.Render(source, 24, 24); err != nil {
			t.Fatalf("render %s caption icon: %v", name, err)
		}
	}
}

func TestSettingsNavigationReusesCatalogIcons(t *testing.T) {
	for name, shared := range map[string]string{
		SettingsGeneral:         ActionSettings,
		SettingsHotkey:          ActionHotkey,
		SettingsPluginsStore:    MenuPluginStore,
		SettingsThemesStore:     MenuPluginStore,
		SettingsThemesInstalled: SettingsThemes,
		SettingsThemesEdit:      ControlTune,
	} {
		if Get(name) != Get(shared) {
			t.Errorf("%s should reuse %s", name, shared)
		}
	}
}

func TestSettingsNavigationOutlinesUseThemeColor(t *testing.T) {
	for _, name := range []string{SettingsUi, SettingsAi, SettingsDataBackup, SettingsPluginsInstalled, SettingsThemesInstalled} {
		t.Run(name, func(t *testing.T) {
			checkThemeIconStroke(t, Get(name).ImageData)
		})
	}
}

// These three actions can appear together in the same panel.
func TestHotkeyAndAliasActionsHaveDistinctIcons(t *testing.T) {
	hotkey, query, result := Get(ActionHotkey), Get(ActionQueryAlias), Get(ActionResultAlias)
	if hotkey == query || hotkey == result || query == result {
		t.Fatal("hotkey, query alias and result alias must have distinct icons")
	}
}

func TestStatusWarningKeepsFixedAmber(t *testing.T) {
	icon := Get(StatusWarning)
	if strings.Contains(icon.ImageData, "var(--wox-theme-icon-color)") || !strings.Contains(icon.ImageData, `stroke="#F59E0B"`) {
		t.Fatal("status warning must keep a fixed amber stroke")
	}
	if !strings.Contains(icon.ImageData, `<circle cx="12" cy="12" r="9"/>`) || !strings.Contains(icon.ImageData, `M12 8v5M12 16h.01`) {
		t.Fatal("status warning should keep the circle-exclamation geometry")
	}
	img, err := woxsvg.Render(icon.ImageData, 24, 24)
	if err != nil {
		t.Fatalf("render status warning: %v", err)
	}
	colored := false
	for y := 0; y < 24; y++ {
		for x := 0; x < 24; x++ {
			pixel := img.RGBAAt(x, y)
			colored = colored || pixel.A > 0 && pixel.R > pixel.B && pixel.G > pixel.B
		}
	}
	if !colored {
		t.Fatal("status warning rendered without an amber mark")
	}
}

func TestDefaultThemeCoversNames(t *testing.T) {
	theme := DefaultTheme()
	for _, name := range Names() {
		icon, ok := theme.Icon(name)
		if !ok || icon.IsEmpty() {
			t.Fatalf("default theme missing %q", name)
		}
	}

	source, err := os.ReadFile("names.go")
	if err != nil {
		t.Fatal(err)
	}
	registered := map[string]bool{}
	for _, name := range Names() {
		registered[name] = true
	}
	constants := map[string]bool{}
	for _, match := range regexp.MustCompile(`=\s+"([^"]+)"`).FindAllSubmatch(source, -1) {
		name := string(match[1])
		constants[name] = true
		if !registered[name] {
			t.Errorf("catalog name %q is not in the default theme", name)
		}
	}
	for _, name := range Names() {
		if !constants[name] {
			t.Errorf("default theme name %q has no catalog constant", name)
		}
	}
}

func TestGetFallsBackToDefaultTheme(t *testing.T) {
	original := CurrentTheme()
	t.Cleanup(func() { SetTheme(original) })

	override := common.NewWoxImageSvg(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><circle cx="12" cy="12" r="10"/></svg>`)
	SetTheme(NewMapTheme("partial", map[string]common.WoxImage{
		ActionCopy: override,
	}))

	if got := Get(ActionCopy); got != override {
		t.Fatal("Get should return the current theme override")
	}
	fallback, ok := DefaultTheme().Icon(ActionOpen)
	if !ok {
		t.Fatal("default theme should contain action.open")
	}
	if got := Get(ActionOpen); got != fallback {
		t.Fatal("Get should fall back to the default theme for missing names")
	}
}

func TestSetThemeReplacesLookup(t *testing.T) {
	original := CurrentTheme()
	t.Cleanup(func() { SetTheme(original) })

	override := common.NewWoxImageSvg(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect width="24" height="24"/></svg>`)
	SetTheme(NewMapTheme("override", map[string]common.WoxImage{
		ActionCopy: override,
	}))
	if got := Get(ActionCopy); got != override {
		t.Fatal("SetTheme should change Get results")
	}

	SetTheme(nil)
	fallback, ok := DefaultTheme().Icon(ActionCopy)
	if !ok {
		t.Fatal("default theme should contain action.copy")
	}
	if got := Get(ActionCopy); got != fallback {
		t.Fatal("SetTheme(nil) should restore the default pack")
	}
	if CurrentTheme().Name() != DefaultTheme().Name() {
		t.Fatalf("CurrentTheme after nil = %q, want default", CurrentTheme().Name())
	}
}

func TestGetUnknownNameIsEmpty(t *testing.T) {
	if !Get("does.not.exist").IsEmpty() {
		t.Fatal("unknown catalog names should return an empty image")
	}
}

func TestActionIconsUseSemanticSVGColors(t *testing.T) {
	for name, icon := range defaultActionIcons {
		if icon.ImageType != common.WoxImageTypeSvg || !strings.HasPrefix(icon.ImageData, "<svg") {
			t.Fatalf("action icon %q is not an SVG", name)
		}
		if name == ActionExit {
			if !strings.Contains(icon.ImageData, `stroke="#EF4444"`) || strings.Contains(icon.ImageData, "var(--wox-theme-icon-color)") {
				t.Fatal("exit must retain its fixed red stroke across appearances")
			}
		} else {
			for _, attr := range []string{`viewBox="0 0 24 24"`, `fill="none"`, `stroke="var(--wox-theme-icon-color)"`, `stroke-width="1.8"`, `stroke-linecap="round"`, `stroke-linejoin="round"`} {
				if !strings.Contains(icon.ImageData, attr) {
					t.Errorf("action icon %q is missing %s", name, attr)
				}
			}
		}
		if err := renderCatalogSVG(icon.ImageData, 24, 24); err != nil {
			t.Fatalf("render %s: %v", name, err)
		}
	}
}

// pluginCreatorActionAssets maps the SVGs bundled with the wox-plugin-creator
// skill to the catalog verbs they mirror. Third-party plugins cannot call
// icons.Get, so the skill ships copies; this keeps them from drifting.
var pluginCreatorActionAssets = map[string]string{
	"execute.svg":                ActionExecute,
	"execute-background.svg":     ActionExecuteBackground,
	"copy.svg":                   ActionCopy,
	"copy-path.svg":              ActionCopyPath,
	"copy-name.svg":              ActionCopyName,
	"copy-original.svg":          ActionCopyOriginal,
	"copy-text.svg":              ActionCopyText,
	"copy-image.svg":             ActionCopyImage,
	"copy-expression.svg":        ActionCopyExpression,
	"copy-rgb.svg":               ActionCopyRGB,
	"copy-hsl.svg":               ActionCopyHSL,
	"copy-complement.svg":        ActionCopyComplement,
	"copy-analogous.svg":         ActionCopyAnalogous,
	"open.svg":                   ActionOpen,
	"jump.svg":                   ActionJump,
	"open-containing-folder.svg": ActionOpenContainingFolder,
	"browse.svg":                 ActionBrowse,
	"context-menu.svg":           ActionContextMenu,
	"popup.svg":                  ActionPopup,
	"preview.svg":                ActionPreview,
	"update.svg":                 ActionUpdate,
	"hotkey.svg":                 ActionHotkey,
	"star.svg":                   ActionStar,
	"unstar.svg":                 ActionUnstar,
	"add-to-homepage.svg":        ActionAddToHomepage,
	"remove-from-homepage.svg":   ActionRemoveFromHomepage,
	"delete.svg":                 ActionDelete,
	"edit.svg":                   ActionEdit,
	"save.svg":                   ActionSave,
	"paste.svg":                  ActionPaste,
	"add.svg":                    ActionAdd,
	"terminal.svg":               ActionTerminal,
	"code.svg":                   ActionCode,
	"mark-unread.svg":            ActionMarkUnread,
	"move-left.svg":              ActionMoveLeft,
	"move-right.svg":             ActionMoveRight,
	"switch.svg":                 ActionSwitch,
	"remove.svg":                 ActionRemove,
	"search.svg":                 ActionSearch,
	"settings.svg":               ActionSettings,
}

func TestPluginCreatorSkillActionAssetsMatchCatalog(t *testing.T) {
	dir := filepath.Join("..", "..", "..", ".agents", "skills", "wox-plugin-creator", "assets", "iconify", "action")
	if _, err := os.Stat(dir); err != nil {
		t.Skipf("skill assets not present: %v", err)
	}
	for file, name := range pluginCreatorActionAssets {
		data, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Errorf("read %s: %v", file, err)
			continue
		}
		if got, want := strings.TrimSpace(string(data)), Get(name).ImageData; got != want {
			t.Errorf("%s differs from catalog %q; copy the catalog SVG into the skill asset", file, name)
		}
	}
}

func renderCatalogSVG(data string, width, height int) error {
	_, err := woxsvg.Render(strings.ReplaceAll(data, "var(--wox-theme-icon-color)", "#000000"), width, height)
	return err
}

// The front-sheet marks must survive at small densities and fractional display scales.
func TestCopyActionMarks(t *testing.T) {
	for _, size := range []int{18, 20, 25, 40} {
		// The T has the widest top stroke, while the back arrow has the widest middle stroke.
		markWidth := func(name string, y int) int {
			svg := strings.ReplaceAll(Get(name).ImageData, "var(--wox-theme-icon-color)", "#ffffff")
			img, err := woxsvg.Render(svg, size, size)
			if err != nil {
				t.Fatal(err)
			}
			width := 0
			for x := size * 11 / 24; x < size*18/24; x++ {
				if img.RGBAAt(x, y).A > 127 {
					width++
				}
			}
			return width
		}
		top, middle := size/2, size*29/48
		blank, path, name := markWidth(ActionCopy, top), markWidth(ActionCopyPath, top), markWidth(ActionCopyName, top)
		if blank != 0 || path == 0 || name <= path {
			t.Errorf("copy marks at %d px: blank=%d, slash=%d, T=%d", size, blank, path, name)
		}
		if markWidth(ActionCopyOriginal, middle) <= markWidth(ActionCopyName, middle) {
			t.Errorf("missing back arrow in copy original at %d px", size)
		}
	}
}

func TestAboutMenuMonochromeIconsRender(t *testing.T) {
	for _, name := range []string{ActionFeedback, MenuGuide, MenuChangelog, ActionSettings, MenuPluginStore} {
		checkThemeIconStroke(t, Get(name).ImageData)
	}
	for _, name := range []string{BrandRedditMonochrome, BrandDiscordMonochrome, BrandGithubMonochrome, ControlRefresh} {
		for _, color := range []string{"#000000", "#ffffff"} {
			svg := strings.ReplaceAll(Get(name).ImageData, "var(--wox-theme-icon-color)", color)
			img, err := woxsvg.Render(svg, 22, 22)
			if err != nil {
				t.Fatalf("render %s: %v", name, err)
			}
			visible := false
			for y := 0; y < 22; y++ {
				for x := 0; x < 22; x++ {
					pixel := img.RGBAAt(x, y)
					visible = visible || pixel.A > 0
					if pixel.A > 0 && (pixel.R != pixel.G || pixel.G != pixel.B) {
						t.Fatalf("%s has colored pixels", name)
					}
				}
			}
			if !visible {
				t.Fatalf("%s rendered blank", name)
			}
		}
	}
}

// A rectangular body reads as a lock at menu size. Check the silhouette below the handles.
func TestMenuPluginStoreBagWidensAtBase(t *testing.T) {
	source := strings.ReplaceAll(Get(MenuPluginStore).ImageData, "var(--wox-theme-icon-color)", "#ffffff")
	for _, size := range []int{20, 25, 40} {
		img, err := woxsvg.Render(source, size, size)
		if err != nil {
			t.Fatal(err)
		}
		widthAt := func(y int) int {
			left, right := size, -1
			for x := range size {
				if img.RGBAAt(x, y).A > 127 {
					left, right = min(left, x), max(right, x)
				}
			}
			return right - left + 1
		}
		top, base := widthAt(size/2), widthAt(3*size/4)
		if top <= 0 || base <= top {
			t.Errorf("bag at %d px: upper body width %d, base width %d", size, top, base)
		}
	}
}

// TestNotesToolbarGlyphCenters catches uneven SVG whitespace even when image boxes match.
func TestNotesToolbarGlyphCenters(t *testing.T) {
	for _, name := range []string{ControlSearch, ControlPin, ControlToolbarToggle, ControlToolbarHidden, ControlAdd, ControlMenu} {
		source := strings.ReplaceAll(Get(name).ImageData, "var(--wox-theme-icon-color)", "#ffffff")
		img, err := woxsvg.Render(source, 96, 96)
		if err != nil {
			t.Fatal(err)
		}
		top, bottom := 96, -1
		for y := 0; y < 96; y++ {
			for x := 0; x < 96; x++ {
				if img.RGBAAt(x, y).A > 127 {
					top = min(top, y)
					bottom = max(bottom, y)
				}
			}
		}
		if bottom < 0 || top+bottom < 93 || top+bottom > 97 {
			t.Fatalf("%s visual vertical bounds=%d..%d, want centered at 47.5", name, top, bottom)
		}
	}
}

// TestTextFormatGlyphLetterGap preserves separation at the toolbar's actual raster sizes.
func TestTextFormatGlyphLetterGap(t *testing.T) {
	for _, size := range []int{16, 24, 32} {
		source := strings.ReplaceAll(Get(ControlTextFormat).ImageData, "var(--wox-theme-icon-color)", "#ffffff")
		img, err := woxsvg.Render(source, size, size)
		if err != nil {
			t.Fatal(err)
		}
		x := size * 13 / 24
		for y := 0; y < size; y++ {
			if img.RGBAAt(x, y).A > 16 {
				t.Fatalf("letters touch at size=%d x=%d y=%d", size, x, y)
			}
		}
	}
}

func TestControlIconsUseThemeColor(t *testing.T) {
	for _, name := range []string{ControlFullscreen, ControlClock, ControlHistory, ControlLightbulb, ControlLicense} {
		t.Run(name, func(t *testing.T) {
			checkThemeIconStroke(t, Get(name).ImageData)
		})
	}
}

// Check rendered pixels so fixed paints on individual paths cannot mask the theme stroke.
func checkThemeIconStroke(t *testing.T, source string) {
	t.Helper()
	if !strings.Contains(source, `stroke="var(--wox-theme-icon-color)"`) {
		t.Fatal("glyph does not opt into the theme icon color")
	}
	for _, tc := range []struct {
		color string
		white bool
	}{{"#000000", false}, {"#ffffff", true}} {
		img, err := woxsvg.Render(strings.ReplaceAll(source, "var(--wox-theme-icon-color)", tc.color), 24, 24)
		if err != nil {
			t.Fatal(err)
		}
		visible := false
		for y := 0; y < 24; y++ {
			for x := 0; x < 24; x++ {
				pixel := img.RGBAAt(x, y)
				if pixel.A < 200 {
					continue
				}
				visible = true
				if (!tc.white && (pixel.R != 0 || pixel.G != 0 || pixel.B != 0)) || (tc.white && (pixel.R != pixel.A || pixel.G != pixel.A || pixel.B != pixel.A)) {
					t.Fatalf("color %s rendered unexpected pixel %+v", tc.color, pixel)
				}
			}
		}
		if !visible {
			t.Fatalf("color %s rendered no visible glyph", tc.color)
		}
	}
}

func TestFilledStarIconUsesThemeColor(t *testing.T) {
	icon := Get(ControlStarFilled)
	if !strings.Contains(icon.ImageData, `fill="var(--wox-theme-icon-color)"`) {
		t.Fatal("filled star must use the Wox theme icon color")
	}
	image, err := woxsvg.Render(strings.ReplaceAll(icon.ImageData, "var(--wox-theme-icon-color)", "#ffffff"), 24, 24)
	if err != nil {
		t.Fatal(err)
	}
	if image.RGBAAt(12, 12).A == 0 {
		t.Fatal("star center must be filled")
	}
}

// TestPluginSystemIconRendersAtListSize keeps the System row icon visible and optically centered at its 16px list size.
func TestPluginSystemIconRendersAtListSize(t *testing.T) {
	icon := Get(PluginSystem)
	if icon.ImageType != common.WoxImageTypeSvg {
		t.Fatalf("system plugin icon type = %q, want svg", icon.ImageType)
	}
	img, err := woxsvg.Render(icon.ImageData, 16, 16)
	if err != nil {
		t.Fatal(err)
	}
	center := float64(16-1) / 2
	var ink, dx, dy float64
	for y := range 16 {
		for x := range 16 {
			alpha := float64(img.RGBAAt(x, y).A)
			ink += alpha
			dx += (float64(x) - center) * alpha
			dy += (float64(y) - center) * alpha
		}
	}
	if ink == 0 {
		t.Fatal("system plugin icon is blank at 16px")
	}
	if img.RGBAAt(8, 8).A == 0 {
		t.Fatal("system plugin icon core must be visible at the canvas center")
	}
	if math.Abs(dx/ink) > 0.5 || math.Abs(dy/ink) > 0.5 {
		t.Fatalf("system plugin icon ink center offset (%.2f, %.2f), want within half a pixel", dx/ink, dy/ink)
	}
}

// The two tiers remain distinct at normal, fractional and Retina scales.
func TestThemeDynamicIcon(t *testing.T) {
	for _, size := range []int{16, 20, 24, 32} {
		img, err := woxsvg.Render(Get(ThemeDynamic).ImageData, size, size)
		if err != nil {
			t.Fatal(err)
		}
		bands, filled := 0, false
		for y := range size {
			pixel := img.RGBAAt(size/2, y)
			if pixel.A == 255 && (pixel.R != 0x48 || pixel.G != 0xB5 || pixel.B != 0xA3) {
				t.Fatalf("%d px: unexpected color %v", size, pixel)
			}
			if pixel.A >= 128 && !filled {
				bands++
			}
			filled = pixel.A >= 128
		}
		if bands != 2 {
			t.Errorf("%d px: got %d layers", size, bands)
		}
	}
}

// The catalog glyph has fixed colors, even in a selected row or a light theme.
func TestThemeImageIconRetainsCatalogBlues(t *testing.T) {
	icon := Get(ThemeImage)
	for _, size := range []int{16, 24, 32} {
		img, err := woxsvg.Render(icon.ImageData, size, size)
		if err != nil {
			t.Fatal(err)
		}
		var sky, mountains int
		for y := range size {
			for x := range size {
				pixel := img.RGBAAt(x, y)
				if pixel.A != 255 {
					continue
				}
				if pixel.R == 0x4F && pixel.G == 0x7C && pixel.B == 0xFF {
					sky++
				}
				if pixel.R == 0x7B && pixel.G == 0xA0 && pixel.B == 0xFF {
					mountains++
				}
			}
		}
		if sky == 0 || mountains == 0 {
			t.Errorf("%d px image icon: %d dark and %d light pixels", size, sky, mountains)
		}
	}
}
