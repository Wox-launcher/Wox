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
		if toast.displayIcon() != pluginIcon {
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
		want, err := icons.Get(tc.name).ToImage()
		if err != nil || want == nil || !reflect.DeepEqual(tc.toast.displayIcon(), want) {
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
