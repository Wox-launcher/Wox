package ui

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"wox/common"
	"wox/util"
)

type doctorVisibilityProbe struct {
	common.UI
	checks int
}

func (p *doctorVisibilityProbe) IsVisible(context.Context) bool {
	p.checks++
	return false
}

// A superseded homepage must never reach the permission check. A stable one
// checks visibility at expiry because hiding does not cancel a session query.
func TestDoctorToolbarWaitsForStableEmptyQuery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ui := &doctorVisibilityProbe{}
		m := &Manager{ui: ui, primaryView: &toolbarWarningTestView{id: "primary"}}
		ctx := util.WithSessionContext(t.Context(), "primary")
		first, cancel := context.WithCancel(ctx)
		m.refreshDoctorToolbarForEmptyQuery(first)
		time.Sleep(100 * time.Millisecond)
		cancel()
		m.refreshDoctorToolbarForEmptyQuery(util.WithSessionContext(ctx, "secondary"))
		time.Sleep(time.Second)
		synctest.Wait()
		if ui.checks != 0 {
			t.Fatal("a superseded or secondary query scheduled a probe")
		}
		m.refreshDoctorToolbarForEmptyQuery(ctx)
		time.Sleep(time.Second)
		synctest.Wait()
		if ui.checks != 1 {
			t.Fatalf("got %d visibility checks, want one", ui.checks)
		}
	})
}
