package preview

import (
	"fmt"
	"math"
	"strconv"

	"wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	"wox/ui/widget"
)

// FileMediaProps contains only the currently visible page or video frame.
// Native decoders and mutable playback state never enter the widget tree.
type FileMediaProps struct {
	VolumeIcon                                       *woxui.Image
	VolumeLabel, MuteLabel                           string
	Volume                                           float64
	OnMute                                           func()
	OnVolume                                         func(float64)
	ID                                               string
	Width, Height                                    float32
	Theme                                            component.Theme
	Frame, PreviousIcon, NextIcon, ToggleIcon        *woxui.Image
	PreviousLabel, NextLabel, ToggleLabel, SeekLabel string
	Page, Pages                                      int
	Playing, Busy                                    bool
	Position, Duration                               float64
	OnPage                                           func(int)
	OnToggle                                         func()
	OnSeek                                           func(float64)
}

// FileMedia presents PDF pages with the existing image pan/zoom surface and
// plays video in the same composited layer as the rest of the launcher.
func FileMedia(p FileMediaProps) widget.Widget {
	theme := p.Theme.Controls
	scale := theme.Scaled
	size := scale(32)
	height := max(float32(0), p.Height-size-scale(8))
	button := func(id, label string, icon *woxui.Image, disabled bool, tap func()) widget.Widget {
		return component.WoxIconButton(component.IconButtonProps{
			ID: "file-preview-" + id, Label: label, Width: size, Height: size, Radius: scale(8),
			Icon:            widget.Image{Source: icon, Width: scale(20), Height: scale(20), Fit: widget.ImageFitContain},
			HoverBackground: theme.Hover, FocusRingColor: theme.Focus, Disabled: disabled, OnTap: tap,
		})
	}
	text := func(value string) widget.Widget {
		return widget.Text{Value: value, Style: woxui.TextStyle{Size: scale(component.ToolbarFontSize)}, Color: p.Theme.PreviewText}
	}
	var stage widget.Widget
	controls := widget.Flex{Axis: widget.Horizontal, Gap: scale(8), CrossAxisAlignment: widget.CrossAxisCenter, MainAxisAlignment: widget.MainAxisCenter}
	if p.Pages > 0 {
		stage = PreviewImage(PreviewImageProps{ID: fmt.Sprintf("pdf-%s-%d", p.ID, p.Page), Image: p.Frame, Width: p.Width, Height: height, LoadingColor: p.Theme.PreviewText})
		controls.Children = []widget.Widget{
			button("previous", p.PreviousLabel, p.PreviousIcon, p.Busy || p.Page <= 1, func() { p.OnPage(p.Page - 1) }),
			text(fmt.Sprintf("%d / %d", p.Page, p.Pages)),
			button("next", p.NextLabel, p.NextIcon, p.Busy || p.Page >= p.Pages, func() { p.OnPage(p.Page + 1) }),
		}
	} else {
		if p.Frame != nil {
			stage = widget.Gesture{ID: "file-preview-video", OnTap: p.OnToggle, Child: widget.Image{Width: p.Width, Height: height, Source: p.Frame, Fit: widget.ImageFitContain}}
		} else {
			diameter := min(p.Width, height, scale(200))
			stage = widget.Align{Width: p.Width, Height: height, Horizontal: 0.5, Vertical: 0.5, Child: mediaRecordBoundary(diameter, MediaPreviewProps{Playing: p.Playing})}
		}
		controls.Children = []widget.Widget{button("toggle", p.ToggleLabel, p.ToggleIcon, p.Busy, p.OnToggle)}
		if p.Width > scale(248) {
			controls.Children = append(controls.Children, text(formatMediaDuration(int64(p.Position))))
		}
		controls.Children = append(controls.Children, widget.Expanded{Child: fileSlider(p, "position", p.SeekLabel, p.Position, p.Duration, p.OnSeek)})
		if p.Width > scale(248) {
			controls.Children = append(controls.Children, text(formatMediaDuration(int64(p.Duration))))
		}
		if p.OnMute != nil {
			controls.Children = append(controls.Children, button("mute", p.MuteLabel, p.VolumeIcon, false, p.OnMute))
			if p.Width > scale(380) {
				controls.Children = append(controls.Children, widget.Container{Width: scale(72), Height: size, Child: fileSlider(p, "volume", p.VolumeLabel, p.Volume*100, 100, func(percent float64) { p.OnVolume(percent / 100) })})
			}
		}
	}
	return widget.Container{Width: p.Width, Height: p.Height, Child: widget.Flex{Axis: widget.Vertical, Gap: scale(8), Children: []widget.Widget{
		stage, widget.Align{Width: p.Width, Height: size, Horizontal: 0.5, Vertical: 0.5, Child: controls},
	}}}
}

type fileSliderProps struct {
	key, label     string
	value, maximum float64
	theme          component.ControlTheme
	change         func(float64)
}

// Keep each thumb's local drag state scoped to one file and one control.
func fileSlider(p FileMediaProps, kind, label string, value, maximum float64, change func(float64)) widget.Widget {
	props := fileSliderProps{key: "file-preview-" + kind, label: label, value: value, maximum: maximum, theme: p.Theme.Controls, change: change}
	return widget.Stateful{Key: widget.Key(props.key + p.ID), Type: (*fileSliderState)(nil), Widget: props, CreateState: func() widget.State { return &fileSliderState{} }}
}

type fileSliderState struct {
	active, hovered, focused bool
	value                    float32
}

func (*fileSliderState) InitState(widget.StateContext, any)            {}
func (*fileSliderState) DidUpdateWidget(widget.StateContext, any, any) {}
func (*fileSliderState) Dispose()                                      {}

// Preview the thumb locally during a drag. Only the release sends a native
// seek, which avoids restarting the decoder on every pointer event.
func (s *fileSliderState) Build(ctx widget.StateContext, value any) widget.Widget {
	p := value.(fileSliderProps)
	theme := p.theme
	key := widget.Key(p.key)
	return widget.LayoutBuilder{Build: func(available woxui.Size) widget.Widget {
		track := component.SliderTrackProps{
			Width: available.Width, Height: theme.Scaled(32), Scale: theme.Scaled(1), Theme: theme,
			Max: float32(p.maximum), Value: float32(p.value), Hovered: s.hovered, Active: s.active, Focused: s.focused,
		}
		if s.active {
			track.Value = s.value
		}
		update := func(point woxui.Point) {
			ctx.SetState(func() { s.active = true; s.value = track.ValueAt(point.X) })
		}
		return widget.Semantics{Key: key, AutomationID: p.key, Role: woxui.AccessibilityRoleSlider, Label: p.label, Value: strconv.FormatFloat(float64(track.Value), 'f', 1, 32),
			Actions: []woxui.AccessibilityAction{woxui.AccessibilityActionIncrement, woxui.AccessibilityActionDecrement, woxui.AccessibilityActionSetValue},
			OnAction: func(action woxui.AccessibilityAction, raw string) error {
				switch action {
				case woxui.AccessibilityActionIncrement:
					p.change(p.value + 5)
				case woxui.AccessibilityActionDecrement:
					p.change(p.value - 5)
				case woxui.AccessibilityActionSetValue:
					pos, err := strconv.ParseFloat(raw, 64)
					if err != nil || math.IsNaN(pos) || math.IsInf(pos, 0) {
						return fmt.Errorf("invalid slider value")
					}
					p.change(pos)
				default:
					return fmt.Errorf("unsupported playback action")
				}
				return nil
			},
			Child: widget.Focusable{Key: key, FocusRingColor: theme.Focus,
				OnFocusChange: func(v bool) { ctx.SetState(func() { s.focused = v }) },
				OnKey: func(e woxui.KeyEvent) bool {
					if !e.Down {
						return false
					}
					switch e.Key {
					case woxui.KeyArrowLeft:
						p.change(p.value - 5)
					case woxui.KeyArrowRight:
						p.change(p.value + 5)
					case woxui.KeyHome:
						p.change(0)
					case woxui.KeyEnd:
						p.change(p.maximum)
					default:
						return false
					}
					return true
				},
				Child: widget.Gesture{ID: p.key, Cursor: woxui.PointerCursorHand,
					OnHover:    func(v bool) { ctx.SetState(func() { s.hovered = v }) },
					OnTapAt:    func(point woxui.Point) { p.change(float64(track.ValueAt(point.X))) },
					OnPanStart: update, OnPanUpdate: update,
					OnPanEnd: func() { ctx.SetState(func() { s.active = false }); p.change(float64(s.value)) },
					Child:    component.WoxSliderTrack(track),
				},
			},
		}
	}}
}
