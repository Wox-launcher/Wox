package ui

import (
	"context"
	"errors"
	"slices"
	"testing"

	"wox/common"
	"wox/ui/contract"
	"wox/util"
)

type screenshotOrderTestView struct {
	contract.View
	session string
	calls   []string
	hideErr error
}

func (v *screenshotOrderTestView) SessionID() string { return v.session }

func (v *screenshotOrderTestView) Hide(context.Context) error {
	v.calls = append(v.calls, "hide")
	return v.hideErr
}

func (v *screenshotOrderTestView) CaptureScreenshot(context.Context, common.CaptureScreenshotRequest) (common.CaptureScreenshotResult, error) {
	v.calls = append(v.calls, "capture")
	return common.CaptureScreenshotResult{}, nil
}

// The helper freezes the desktop as soon as capture begins, including any launcher still on screen.
func TestScreenshotLauncherHideOrder(t *testing.T) {
	hideErr := errors.New("native hide failed")
	for _, tc := range []struct {
		name string
		hide bool
		err  error
		want []string
	}{
		{"new", true, nil, []string{"hide", "capture"}},
		{"hide failed", true, hideErr, []string{"hide"}},
		{"caller controls visibility", false, nil, []string{"capture"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := &screenshotOrderTestView{session: t.Name(), hideErr: tc.err}
			manager := GetUIManager()
			manager.RegisterView(v)
			t.Cleanup(func() { manager.UnregisterView(v.session) })
			ctx := util.WithSessionContext(t.Context(), v.session)
			request := common.DefaultCaptureScreenshotRequest()
			request.HideLauncherBeforeCapture = tc.hide
			_, err := manager.ui.CaptureScreenshot(ctx, request)
			if !errors.Is(err, tc.err) || !slices.Equal(v.calls, tc.want) {
				t.Fatalf("calls = %v, err = %v; want %v, %v", v.calls, err, tc.want, tc.err)
			}
		})
	}
}
