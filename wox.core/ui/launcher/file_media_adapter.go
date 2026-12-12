package launcher

import (
	"path/filepath"

	"wox/common/icons"
	previewview "wox/ui/launcher/view/preview"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
	"wox/util/shell"
)

// Resolve images at the display scale, while the view lays out logical units.
func (a *App) buildFileMedia(file filePreviewContent, palette uiPalette, width, height, imageScale float32) woxwidget.Widget {
	theme := palette.componentTheme()
	theme.Controls.DensityScale = a.appearance.densityMetrics.normalized().scale
	c := &a.filePreview
	s := c.media
	if s == nil || s.path != file.Path || s.loading && s.frame == nil {
		return previewview.PreviewLoading(width, height, theme.PreviewText)
	}
	tr := a.language.translate
	if s.failed {
		return a.unavailableFilePreview(s.path, tr("i18n:ui_file_preview_unavailable"), palette, width, height)
	}
	icon := func(name string) *woxui.Image {
		return a.imageForTint(fromCoreImage(icons.Get(name)), &theme.PreviewText, physicalImageSize(20, imageScale*theme.Controls.Scaled(1)))
	}
	props := previewview.FileMediaProps{
		ID: s.path, Width: width, Height: height, Frame: s.frame, Theme: theme,
		Page: s.page, Pages: s.pages, Playing: s.desired.playing, Busy: s.loading, Position: s.position, Duration: s.duration,
	}
	if s.kind == filePDF {
		props.PreviousIcon, props.NextIcon = icon(icons.ControlArrowLeft), icon(icons.ControlArrowRight)
		props.PreviousLabel = tr("i18n:ui_file_preview_previous_page")
		props.NextLabel = tr("i18n:ui_file_preview_next_page")
		props.OnPage = func(page int) { c.loadPage(s, page) }
	} else {
		props.ToggleIcon, props.ToggleLabel = icon(icons.ControlPlayArrow), tr("i18n:plugin_mediaplayer_play")
		if s.desired.playing {
			props.ToggleIcon, props.ToggleLabel = icon(icons.ControlPause), tr("i18n:plugin_mediaplayer_pause")
		}
		props.SeekLabel = tr("i18n:ui_file_preview_position")
		props.OnSeek = func(value float64) { c.seekPlayback(s, value) }
		props.Volume = s.desired.volume
		props.VolumeLabel = tr("i18n:plugin_sys_set_volume")
		props.MuteLabel = tr("i18n:plugin_sys_toggle_mute")
		if c.mediaMuted {
			props.VolumeIcon = icon(icons.ActionMute)
		} else {
			props.VolumeIcon = icon(icons.ActionVolume)
		}
		props.OnMute = func() {
			if c.mediaMuted {
				c.setMediaVolume(s, c.mediaVolume)
			} else {
				c.setMediaVolume(s, 0)
			}
		}
		props.OnVolume = func(value float64) { c.setMediaVolume(s, value) }
		props.OnToggle = func() { c.togglePlayback(s) }
	}
	return previewview.FileMedia(props)
}

// Offer an explicit handoff only for the selected local file. Missing system
// decoders and Office handlers never trigger a network or browser fallback.
func (a *App) unavailableFilePreview(path, message string, palette uiPalette, width, height float32) woxwidget.Widget {
	theme := palette.componentTheme()
	theme.Controls.DensityScale = a.appearance.densityMetrics.normalized().scale
	return previewview.LargeFilePreviewView(previewview.LargeFilePreviewProps{
		Width: width, Height: height, Theme: theme, Message: message, Action: a.language.translate("i18n:plugin_file_open"),
		OnLoad: func() {
			if !a.filePreview.isSelected(path) || !filepath.IsAbs(path) {
				return
			}
			ctx := a.lifecycleCtx
			util.Go(ctx, "open selected file", func() {
				if err := shell.Open(path); err != nil {
					util.GetLogger().Warn(ctx, "default file opener failed")
				}
			})
		},
	})
}
