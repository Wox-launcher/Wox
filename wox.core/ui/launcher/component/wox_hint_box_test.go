package component

import (
	"testing"

	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func TestWoxHintBoxUsesIntrinsicTextHeight(t *testing.T) {
	accent := woxui.Color{R: 64, G: 196, B: 255, A: 255}
	dark := ControlTheme{Background: woxui.Color{R: 20, G: 20, B: 20, A: 255}}
	single := WoxHintBox(HintBoxProps{Text: "Single", Width: 400, MaxLines: 1, Accent: accent, Theme: dark}).(woxwidget.Container)
	multi := WoxHintBox(HintBoxProps{Text: "Multiple lines", Width: 400, MaxLines: 2, Accent: accent, Theme: dark}).(woxwidget.Container)

	if single.Height != 0 || single.Padding != woxwidget.UniformInsets(12) || single.Child.(woxwidget.Flex).CrossAxisAlignment != woxwidget.CrossAxisStart {
		t.Fatalf("single-line hint geometry = height %v padding %v alignment %v", single.Height, single.Padding, single.Child.(woxwidget.Flex).CrossAxisAlignment)
	}
	text := multi.Child.(woxwidget.Flex).Children[1].(woxwidget.Expanded).Child.(woxwidget.TextBlock)
	if multi.Height != 0 || text.Height != 0 || text.MaxLines != 2 {
		t.Fatalf("multiline hint geometry = container height %v text height %v max lines %v", multi.Height, text.Height, text.MaxLines)
	}
	if _, ok := single.Child.(woxwidget.Flex).Children[1].(woxwidget.Expanded); !ok {
		t.Fatal("hint text should take the remaining row width")
	}
	if single.Color.A != 36 || single.BorderColor.A != 89 || multi.Color.A != 36 || multi.BorderColor.A != 89 {
		t.Fatalf("dark hint colors = single %v/%v multi %v/%v", single.Color.A, single.BorderColor.A, multi.Color.A, multi.BorderColor.A)
	}
}

func TestWoxHintBoxWithTitleWrapsAndAlignsIcon(t *testing.T) {
	theme := ControlTheme{
		Background:      woxui.Color{R: 20, G: 20, B: 20, A: 255},
		InputBackground: woxui.Color{R: 255, G: 255, B: 255, A: 10},
		Border:          woxui.Color{R: 255, G: 255, B: 255, A: 40},
		Text:            woxui.Color{R: 245, G: 245, B: 247, A: 255},
		TextSecondary:   woxui.Color{R: 168, G: 168, B: 179, A: 255},
		DensityScale:    1.2,
	}
	icon := &woxui.Image{Width: 16, Height: 16}
	box := WoxHintBox(HintBoxProps{
		Title: "Not sandboxed",
		Text:  "Runs outside the Wox sandbox.",
		Width: 340,
		Icon:  icon,
		Theme: theme,
	}).(woxwidget.Container)

	if box.Color != theme.InputBackground || box.BorderColor != theme.Border {
		t.Fatalf("neutral hint surface = bg %#v border %#v, want InputBackground/Border", box.Color, box.BorderColor)
	}
	row := box.Child.(woxwidget.Flex)
	alignedIcon, ok := row.Children[0].(woxwidget.Align)
	if !ok || alignedIcon.Width != 16 || alignedIcon.Height != theme.Scaled(20) {
		t.Fatalf("titled hint icon alignment = %#v, want 16x%v Align", row.Children[0], theme.Scaled(20))
	}
	if alignedIcon.Child.(woxwidget.Image).Source != icon {
		t.Fatal("titled hint icon source mismatch")
	}
	content := row.Children[1].(woxwidget.Expanded).Child.(woxwidget.Flex)
	if content.Axis != woxwidget.Vertical || content.Gap != 4 || len(content.Children) != 2 {
		t.Fatalf("titled hint content = %#v, want vertical flex with title and body", content)
	}
	title := content.Children[0].(woxwidget.TextBlock)
	body := content.Children[1].(woxwidget.TextBlock)
	if title.Value != "Not sandboxed" || title.Style.Weight != woxui.FontWeightSemibold || title.Style.Size != theme.Scaled(SettingsLabelFontSize) || title.MinLineHeight != theme.Scaled(20) {
		t.Fatalf("title block = %#v", title)
	}
	if body.Value != "Runs outside the Wox sandbox." || body.MaxLines != 0 || body.Style.Size != theme.Scaled(SettingsHelpFontSize) || body.MinLineHeight != theme.Scaled(18) {
		t.Fatalf("body block = %#v, want unlimited wrap at scaled help size", body)
	}
}
