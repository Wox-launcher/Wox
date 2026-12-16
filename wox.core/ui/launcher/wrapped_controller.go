package launcher

import (
	"context"
	"fmt"
	"time"
	"wox/common"
	woxui "wox/ui/runtime"
	wrappedui "wox/ui/wrapped"
	_ "wox/ui/wrapped/edition2026"
	"wox/util"
	"wox/util/diagnostic"
	"wox/wrapped"
)

func (a *App) bindWrapped() {
	a.wrapped = wrappedui.NewController(wrappedui.ControllerDeps{
		Windows: a.windows,
		FontFamily: func() string {
			return a.generalSettings.Data().AppFontFamily
		},
		Translate: func(key string) string {
			return a.language.translate(key)
		},
		ResolveImage: func(img common.WoxImage, size int) *woxui.Image {
			return a.imageForSurface(woxImage{
				ImageType: string(img.ImageType),
				ImageData: img.ImageData,
			}, size, woxui.Color{R: 0x16, G: 0x16, B: 0x1A, A: 255})
		},
		SaveNote: func(year int, note string) {
			if a.services == nil {
				return
			}
			util.Go(a.lifecycleCtx, "save wrapped note", func() {
				ctx, cancel := context.WithTimeout(a.lifecycleCtx, 5*time.Second)
				defer cancel()
				if err := a.services.SaveWrappedNote(ctx, a.sessionID, year, note); err != nil {
					util.GetLogger().Warn(a.lifecycleCtx, fmt.Sprintf("save wrapped note failed: %s", diagnostic.ErrorKind(err)))
				}
			})
		},
		ShowToast: func(msg string) {
			if msg != "" {
				util.GetLogger().Info(a.lifecycleCtx, "wrapped: "+msg)
			}
		},
	})
}

func (a *App) captureWrappedOrigin() wrapped.LaunchOrigin {
	if !a.visible || a.window == nil {
		return wrapped.LaunchOrigin{}
	}
	bounds, err := a.window.Bounds()
	if err != nil || bounds.Width <= 0 || bounds.Height <= 0 {
		return wrapped.LaunchOrigin{}
	}
	display := chatMaximizeBounds(bounds)
	return wrapped.LaunchOrigin{
		HasOrigin: true,
		LauncherBounds: wrapped.Rect{
			X:      bounds.X,
			Y:      bounds.Y,
			Width:  bounds.Width,
			Height: bounds.Height,
		},
		DisplayBounds: wrapped.Rect{
			X:      display.X,
			Y:      display.Y,
			Width:  display.Width,
			Height: display.Height,
		},
		QueryText:      a.querySession.query.QueryText,
		QueryBarHeight: 56,
		QueryBgHex:     colorToHex(a.appearance.palette.queryBackground),
		QueryTextHex:   colorToHex(a.appearance.palette.queryText),
	}
}

func colorToHex(c woxui.Color) string {
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}

func (a *App) openWrapped(_ context.Context, year int) error {
	if a.wrapped == nil || a.services == nil {
		return nil
	}

	var origin wrapped.LaunchOrigin
	_ = a.runOnUI("capture wrapped origin", func() {
		origin = a.captureWrappedOrigin()
	})

	util.Go(a.lifecycleCtx, "open wrapped", func() {
		fetchCtx, cancel := context.WithTimeout(a.lifecycleCtx, 10*time.Second)
		defer cancel()
		report, err := a.services.WrappedReport(fetchCtx, a.sessionID, year)
		if err != nil {
			util.GetLogger().Error(a.lifecycleCtx, fmt.Sprintf("build wrapped report failed: %s", diagnostic.ErrorKind(err)))
			return
		}
		if uiErr := a.runOnUI("present wrapped window", func() {
			if openErr := a.wrapped.Open(year, report, origin, func() {
				// Hide the real launcher on the exact frame the Wrapped window becomes visible
				// so the proxy query bar continues seamlessly into the Wrapped canvas.
				_ = a.hideWindow(true)
			}); openErr != nil {
				util.GetLogger().Error(a.lifecycleCtx, fmt.Sprintf("open wrapped window failed: %s", diagnostic.ErrorKind(openErr)))
			}
		}); uiErr != nil {
			util.GetLogger().Warn(a.lifecycleCtx, fmt.Sprintf("schedule wrapped window failed: %s", diagnostic.ErrorKind(uiErr)))
		}
	})
	return nil
}
