package notifier

import (
	"context"
	"image"
	"wox/common"
	"wox/common/icons"
	"wox/i18n"
	"wox/setting"
	woxui "wox/ui/runtime"
	"wox/util"
	"wox/util/overlay"
	"wox/util/overlay/textoverlay"
)

const (
	defaultNotificationName = "wox_notifier"
	defaultToastMaxWidth    = 560
	defaultToastMaxHeight   = 200
)

// Toast carries the content and completion callback for one transient notification.
type Toast struct {
	PluginID       string
	Status         common.ToastStatus
	Icon           image.Image
	VectorIcon     *overlay.SVGImage
	Title          string
	Message        string
	Persistent     bool
	DisplaySeconds int
	ActionLabel    string
	OnDone         func(clicked bool)
	IsValid        func() bool
}

// activeToast is only accessed on the UI thread.
var activeToast *Toast

// SetIcon resolves only local artwork, deferring SVG pixels until the toast has a display.
func (toast *Toast) SetIcon(ctx context.Context, source common.WoxImage) error {
	local, err := source.LocalSource(ctx)
	if err != nil {
		return err
	}
	toast.Icon, toast.VectorIcon = nil, nil
	if local.IsSVG() {
		toast.VectorIcon, err = overlay.NewSVGImage(local)
	} else {
		toast.Icon, err = local.ToImageWithOptions(ctx, common.WoxImageRenderOptions{LocalOnly: true})
	}
	return err
}

// Plugin identity and explicit artwork take precedence over system status cues.
func (toast *Toast) ensureIcon() {
	if toast.Icon != nil || toast.VectorIcon != nil {
		return
	}
	name := icons.BrandWox
	if toast.PluginID == "" {
		switch toast.Status {
		case common.ToastStatusSuccess:
			name = icons.StatusSuccess
		case common.ToastStatusWarning:
			name = icons.StatusWarning
		case common.ToastStatusError:
			name = icons.StatusError
		}
	}
	_ = toast.SetIcon(context.Background(), icons.Get(name))
}

// ShowToastAsync displays a toast without blocking the caller on the UI thread.
func ShowToastAsync(ctx context.Context, toast Toast) {
	util.Go(ctx, "show toast", func() {
		if !ShowToast(toast) {
			util.GetLogger().Warn(ctx, "failed to show toast")
		}
	})
}

// ShowToast replaces the current notification on the UI thread.
func ShowToast(toast Toast) bool {
	if toast.Message == "" {
		return false
	}
	toast.ensureIcon()
	shown := false
	if err := woxui.Call(func() {
		if toast.IsValid != nil && !toast.IsValid() {
			return
		}
		if activeToast != nil {
			finishToast(activeToast, false)
		}
		activeToast = &toast
		autoCloseSeconds := toast.DisplaySeconds
		if autoCloseSeconds <= 0 {
			autoCloseSeconds = 5
		}
		if toast.Persistent {
			autoCloseSeconds = 0
		}
		density := setting.PeekUiDensity()
		shown = textoverlay.ShowWithResult(textoverlay.Options{
			Window: overlay.WindowOptions{
				ID: defaultNotificationName, Anchor: overlay.AnchorBottomCenter, OffsetY: -80, Movable: true,
				MaxWidth:  float64(setting.ScaleUiDensity(defaultToastMaxWidth, density)),
				MaxHeight: float64(setting.ScaleUiDensity(defaultToastMaxHeight, density)),
				OnClose:   func() { finishToast(&toast, false) },
			},
			AutoCloseSeconds: autoCloseSeconds, Message: toast.Message, Icon: toast.Icon,
			Toast: &textoverlay.ToastOptions{
				Title: toast.Title, ActionLabel: toast.ActionLabel, VectorIcon: toast.VectorIcon,
				CloseLabel: i18n.GetI18nManager().TranslateWox(context.Background(), "i18n:ui_close"),
				OnAction: func() {
					if activeToast == &toast {
						overlay.Close(defaultNotificationName)
						finishToast(&toast, true)
					}
				},
			},
		})
		if !shown {
			finishToast(&toast, false)
		}
	}); err != nil {
		return false
	}
	return shown
}

// finishToast invalidates the session before dispatching plugin work asynchronously.
func finishToast(toast *Toast, clicked bool) {
	if activeToast != toast {
		return
	}
	activeToast = nil
	if toast.OnDone != nil {
		util.Go(util.NewTraceContext(), "finish toast", func() { toast.OnDone(clicked) })
	}
}

// CancelPlugin invalidates a plugin's active toast during unload.
func CancelPlugin(pluginID string) {
	_ = woxui.Call(func() {
		if activeToast != nil && activeToast.PluginID == pluginID {
			toast := activeToast
			overlay.Close(defaultNotificationName)
			finishToast(toast, false)
		}
	})
}
