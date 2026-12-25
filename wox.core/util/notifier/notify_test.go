package notifier

import (
	"image"
	"reflect"
	"testing"
	"time"

	"wox/common"
	"wox/common/icons"
)

// Only Core may substitute status symbols. Even a missing plugin icon falls back to Wox.
func TestToastDisplayIcon(t *testing.T) {
	pluginIcon := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for _, status := range []common.ToastStatus{common.ToastStatusInfo, common.ToastStatusSuccess, common.ToastStatusWarning, common.ToastStatusError} {
		toast := Toast{PluginID: "sample", Icon: pluginIcon, Status: status}
		toast.ensureIcon()
		if toast.Icon != pluginIcon || toast.VectorIcon != nil {
			t.Fatalf("status %v replaced the plugin icon", status)
		}
	}
	for _, tc := range []struct {
		toast Toast
		name  string
	}{
		{Toast{}, icons.BrandWox},
		{Toast{PluginID: "sample", Status: common.ToastStatusError}, icons.BrandWox},
		{Toast{Status: common.ToastStatusSuccess}, icons.StatusSuccess},
		{Toast{Status: common.ToastStatusWarning}, icons.StatusWarning},
		{Toast{Status: common.ToastStatusError}, icons.StatusError},
	} {
		want, err := icons.Get(tc.name).ToImageWithOptions(t.Context(), common.WoxImageRenderOptions{PixelWidth: 40, PixelHeight: 40})
		tc.toast.ensureIcon()
		actual := tc.toast.Icon
		if tc.toast.VectorIcon != nil {
			pixels := tc.toast.VectorIcon.ForTheme(false).RasterAt(40, 40)
			if pixels == nil {
				t.Fatal("missing vector pixels")
			}
			rgba := image.NewRGBA(image.Rect(0, 0, pixels.Width, pixels.Height))
			for y := range pixels.Height {
				for x := range pixels.Width {
					rgba.SetRGBA(x, y, pixels.RGBAAt(x, y))
				}
			}
			actual = rgba
		}
		if err != nil || !reflect.DeepEqual(actual, want) {
			t.Fatalf("plugin %q status %v: expected %s, decode error %v", tc.toast.PluginID, tc.toast.Status, tc.name, err)
		}
	}
}

// TestFinishToast ensures stale notifications and repeated clicks cannot execute callbacks.
func TestFinishToast(t *testing.T) {
	finished := make(chan bool, 2)
	old := &Toast{OnDone: func(clicked bool) { finished <- clicked }}
	current := &Toast{OnDone: func(clicked bool) { finished <- clicked }}
	activeToast = current
	finishToast(old, true)
	finishToast(current, true)
	finishToast(current, true)
	select {
	case clicked := <-finished:
		if !clicked {
			t.Fatal("click was reported as dismissal")
		}
	case <-time.After(time.Second):
		t.Fatal("callback did not run")
	}
	select {
	case <-finished:
		t.Fatal("stale or repeated click executed")
	case <-time.After(20 * time.Millisecond):
	}
}

func TestReplacingToastReleasesOldAction(t *testing.T) {
	finished := make(chan bool, 2)
	old := &Toast{OnDone: func(clicked bool) { finished <- clicked }}
	newer := &Toast{}
	activeToast = old
	finishToast(old, false)
	activeToast = newer
	finishToast(old, true)
	select {
	case clicked := <-finished:
		if clicked {
			t.Fatal("replacement invoked the old action")
		}
	case <-time.After(time.Second):
		t.Fatal("replacement did not release the old action")
	}
	if activeToast != newer {
		t.Fatal("stale completion cleared the replacement")
	}
	activeToast = nil
}
