package plugin

import (
	"context"
	"time"

	"wox/common"
	"wox/common/icons"
	"wox/util"
)

const doctorToolbarMessageID = "wox-doctor-warning"

// RefreshDoctorToolbar probes off the UI thread. Only the latest request may
// publish so a stale check cannot restore an issue after it was ignored or fixed.
func (m *Manager) RefreshDoctorToolbar(ctx context.Context) {
	ui := m.GetUI()
	if ui == nil {
		return
	}

	revision := m.doctorToolbarCheckRevision.Add(1)
	ctx = util.WithSessionContext(context.WithoutCancel(ctx), "")
	util.Go(ctx, "refresh Doctor toolbar", func() {
		m.doctorToolbarCheckMu.Lock()
		defer m.doctorToolbarCheckMu.Unlock()
		if revision != m.doctorToolbarCheckRevision.Load() {
			return
		}

		checkCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		checks := RunDoctorChecks(checkCtx)
		if checkCtx.Err() != nil || revision != m.doctorToolbarCheckRevision.Load() {
			return
		}

		doctorTrigger := "doctor"
		if doctor := m.GetPluginInstanceById(common.DoctorPluginID); doctor != nil {
			if keyword := doctor.PrimaryTriggerKeyword(); keyword != "" {
				doctorTrigger = keyword
			}
		}
		if message, ok := doctorToolbarMessage(checks, doctorTrigger); ok {
			ui.ShowSystemToolbarMsg(ctx, message)
		} else {
			ui.ClearSystemToolbarMsg(ctx, doctorToolbarMessageID)
		}
	})
}

// doctorToolbarMessage uses the first actionable failure in Doctor's check order.
func doctorToolbarMessage(checks []DoctorCheckResult, trigger string) (common.SystemToolbarMsg, bool) {
	for _, check := range checks {
		if check.Passed || check.Ignored {
			continue
		}
		title := check.Description
		if title == "" {
			title = check.Name
		}
		return common.SystemToolbarMsg{
			Id: doctorToolbarMessageID, Title: title, Icon: icons.Get(icons.StatusWarning),
			Priority: common.SystemToolbarPriorityFallback, EmptyQueryFallback: true,
			Actions: []common.SystemToolbarAction{{
				Id: "open-doctor", Name: "i18n:plugin_doctor_handle", Icon: icons.Get(icons.PluginDoctor),
				QueryText: trigger + " ",
			}},
		}, true
	}
	return common.SystemToolbarMsg{}, false
}
