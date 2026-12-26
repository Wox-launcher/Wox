package doctor

import (
	"context"
	"fmt"
	"testing"

	"wox/common"
	"wox/common/icons"
	"wox/common/widget"
	"wox/i18n"
	"wox/plugin"
	"wox/util/processmemory"

	"github.com/stretchr/testify/require"
)

type stubDoctorProcessBackend struct {
	summary      doctorProcessSummary
	offline      bool
	collectCalls int
	opened       []common.SettingWindowContext
	controls     []stubControlCall
	onDemandIDs  []string
}

type stubControlCall struct {
	pluginID string
	restart  bool
}

func (s *stubDoctorProcessBackend) Collect(context.Context) doctorProcessSummary {
	s.collectCalls++
	return s.summary
}

func (s *stubDoctorProcessBackend) IsOffline() bool {
	return s.offline
}

func (s *stubDoctorProcessBackend) OpenSettingWindow(_ context.Context, windowContext common.SettingWindowContext) bool {
	s.opened = append(s.opened, windowContext)
	return true
}

func (s *stubDoctorProcessBackend) ControlProcess(_ context.Context, pluginID string, restart bool) error {
	s.controls = append(s.controls, stubControlCall{pluginID: pluginID, restart: restart})
	return nil
}

func (s *stubDoctorProcessBackend) SetProcessOnDemand(_ context.Context, pluginID string) error {
	s.onDemandIDs = append(s.onDemandIDs, pluginID)
	return nil
}

func withEnglishLocale(t *testing.T) {
	t.Helper()
	mgr := i18n.GetI18nManager()
	previous := mgr.GetCurrentLangCode()
	require.NoError(t, mgr.UpdateLang(t.Context(), i18n.LangCodeEnUs))
	t.Cleanup(func() {
		require.NoError(t, mgr.UpdateLang(context.Background(), previous))
	})
}

func TestDoctorWidgetsDeclarationsValidate(t *testing.T) {
	md := (&DoctorPlugin{}).GetMetadata()
	require.NoError(t, md.ValidateWidgets())
	require.Len(t, md.Widgets, 2)

	listDecl := md.Widgets[0]
	require.Equal(t, string(doctorWidgetPluginProcesses), listDecl.Id)
	require.Equal(t, widget.List, listDecl.Template)
	require.True(t, listDecl.HasListHeader())
	require.Equal(t, doctorProcessWidgetRefreshSeconds, listDecl.RefreshIntervalSeconds)
	require.Len(t, listDecl.SettingDefinitions, 2)

	summaryDecl := md.Widgets[1]
	require.Equal(t, string(doctorWidgetPluginProcessSummary), summaryDecl.Id)
	require.Equal(t, widget.Stats, summaryDecl.Template)
	require.Equal(t, doctorProcessWidgetRefreshSeconds, summaryDecl.RefreshIntervalSeconds)
	require.Len(t, summaryDecl.PreviewMetrics, 2)
}

func TestDoctorProcessWidgetsShareCollectionAndFormatSnapshots(t *testing.T) {
	withEnglishLocale(t)
	ctx := t.Context()

	backend := &stubDoctorProcessBackend{
		summary: doctorProcessSummary{
			runningCount: 2,
			standbyCount: 1,
			totalBytes:   337 * (1 << 20) / 10,
			items: []doctorPluginProcessItem{
				{
					pluginID:  "git-projects",
					name:      "Workspace Demo",
					nameEn:    "Workspace Demo",
					icon:      icons.Get(icons.PluginFolder),
					sandboxed: true,
					snapshot: plugin.ProcessSnapshot{
						State:       plugin.ProcessBackground,
						MemoryBytes: 18 * (1 << 20) / 10,
						PeakBytes:   4 << 20,
						CPUPercent:  0.5,
						Policy:      plugin.ProcessPolicy{Background: true},
						HostActivity: plugin.HostActivityStats{
							HostAllocBytes:    2 << 20,
							SQLiteRowsWritten: 42,
						},
					},
				},
				{
					pluginID: "relaydemo",
					name:     "Relaydemo",
					nameEn:   "Relaydemo",
					icon:     icons.Get(icons.ActionCPUProfile),
					snapshot: plugin.ProcessSnapshot{
						State:       plugin.ProcessWarning,
						WarningKind: plugin.ProcessWarningHighCPU,
						PID:         1234,
						MemoryBytes: 319 * (1 << 20) / 10,
						PeakBytes:   40 << 20,
						CPUPercent:  91.2,
						Children:    []processmemory.DescendantProcess{{ProcessID: 1235, Name: "helper"}},
						Reason:      "LAN discovery",
						Policy:      plugin.ProcessPolicy{Background: true},
					},
				},
				{
					pluginID: "starting-plugin",
					name:     "Starting Plugin",
					nameEn:   "Starting Plugin",
					icon:     icons.Get(icons.ActionCPUProfile),
					snapshot: plugin.ProcessSnapshot{State: plugin.ProcessStarting},
				},
				{
					pluginID: "sleeper",
					name:     "Sleeper",
					nameEn:   "Sleeper",
					icon:     icons.Get(icons.ActionCPUProfile),
					snapshot: plugin.ProcessSnapshot{State: plugin.ProcessSleeping},
				},
			},
		},
	}

	doctor := &DoctorPlugin{processBackend: backend}
	res, err := doctor.GetWidgetSnapshots(ctx, widget.GetWidgetSnapshotsOption{
		Reason: widget.Open,
		Instances: []widget.Request{
			{InstanceId: "proc-list", WidgetId: string(doctorWidgetPluginProcesses)},
			{InstanceId: "proc-summary", WidgetId: string(doctorWidgetPluginProcessSummary)},
		},
	})
	require.NoError(t, err)
	require.Equal(t, 1, backend.collectCalls)
	require.Len(t, res.Snapshots, 2)

	listSnap := res.Snapshots[0]
	require.NoError(t, listSnap.Validate(widget.List))
	require.Equal(t, []string{string(doctorProcessActionOpenProcesses)}, listSnap.CardActionIds)
	require.Len(t, listSnap.TitleAccessory, 1)
	require.Equal(t, "Running 2 · Standby 1 · Total 33.7 MB", listSnap.TitleAccessory[0].Text)
	require.Equal(t, listSnap.TitleAccessory[0].Text, listSnap.TitleAccessory[0].Tooltip)

	// Default filter hides sleeping and transient starting plugins and sorts by memory descending.
	require.Len(t, listSnap.Items, 2)
	require.Equal(t, "relaydemo", listSnap.Items[0].Id)
	require.Equal(t, "High CPU", listSnap.Items[0].Subtitle)
	require.Equal(t, widget.Color{Value: "$error"}, listSnap.Items[0].SubtitleColor)
	require.Len(t, listSnap.Items[0].Accessories, 2)
	require.Equal(t, "31.9 MB", listSnap.Items[0].Accessories[0].Text)
	require.Equal(t, "91.2%", listSnap.Items[0].Accessories[1].Text)
	require.Equal(t, widget.Negative, listSnap.Items[0].Accessories[1].Tone)
	require.Contains(t, listSnap.Items[0].Accessories[0].Tooltip, "CPU 91.2%")
	require.Contains(t, listSnap.Items[0].Accessories[0].Tooltip, "1 helpers")
	require.Contains(t, listSnap.Items[0].Accessories[0].Tooltip, "LAN discovery")
	require.Equal(t, []string{
		"open-plugin-setting/relaydemo",
		"stop/relaydemo",
		"restart/relaydemo",
		"on-demand/relaydemo",
	}, listSnap.Items[0].ActionIds)

	require.Equal(t, "git-projects", listSnap.Items[1].Id)
	require.Equal(t, "i18n:ui_plugin_sandboxed_tooltip", listSnap.Items[1].IconTooltip)
	require.Equal(t, widget.Color{Value: "$success"}, listSnap.Items[1].SubtitleColor)
	require.Contains(t, listSnap.Items[1].Accessories[0].Tooltip, "42")

	summarySnap := res.Snapshots[1]
	require.NoError(t, summarySnap.Validate(widget.Stats))
	require.Equal(t, []string{string(doctorProcessActionOpenProcesses)}, summarySnap.CardActionIds)
	require.Len(t, summarySnap.Stats, 3)
	require.Equal(t, "2", summarySnap.Stats[0].Value)
	require.Equal(t, "33.7", summarySnap.Stats[1].Value)
	require.Equal(t, " MB", summarySnap.Stats[1].Unit)
	require.Equal(t, "1", summarySnap.Stats[2].Value)
}

func TestDoctorPluginProcessesFilterSortLimitAndEmptyStates(t *testing.T) {
	withEnglishLocale(t)
	ctx := t.Context()

	items := []doctorPluginProcessItem{
		{
			pluginID: "beta",
			name:     "Beta",
			snapshot: plugin.ProcessSnapshot{State: plugin.ProcessRunning, PID: 10, MemoryBytes: 10 << 20, CPUPercent: 25.0},
		},
		{
			pluginID: "alpha",
			name:     "Alpha",
			snapshot: plugin.ProcessSnapshot{State: plugin.ProcessRunning, PID: 11, MemoryBytes: 50 << 20, CPUPercent: 5.0},
		},
		{
			pluginID: "gamma",
			name:     "Gamma",
			disabled: true,
			snapshot: plugin.ProcessSnapshot{State: plugin.ProcessSleeping},
		},
	}

	backend := &stubDoctorProcessBackend{
		offline: true,
		summary: doctorProcessSummary{runningCount: 2, totalBytes: 60 << 20, items: items},
	}
	doctor := &DoctorPlugin{processBackend: backend}

	// Sort by CPU descending; offline suppresses restart for unsandboxed plugins while keeping it for sandboxed WASM.
	sandboxed := doctorPluginProcessItem{
		pluginID:  "wasm-alpha",
		name:      "WasmAlpha",
		sandboxed: true,
		snapshot:  plugin.ProcessSnapshot{State: plugin.ProcessRunning, MemoryBytes: 20 << 20, CPUPercent: 10.0},
	}
	itemsWithWasm := append(append([]doctorPluginProcessItem(nil), items...), sandboxed)
	backend.summary.items = itemsWithWasm
	res, err := doctor.GetWidgetSnapshots(ctx, widget.GetWidgetSnapshotsOption{
		Instances: []widget.Request{{
			InstanceId: "cpu-list",
			WidgetId:   string(doctorWidgetPluginProcesses),
			Settings:   map[string]string{doctorSettingKeyProcessSort: string(doctorProcessSortCPU)},
		}},
	})
	require.NoError(t, err)
	snap := res.Snapshots[0]
	require.NoError(t, snap.Validate(widget.List))
	require.Len(t, snap.Items, 3)
	require.Equal(t, []string{"beta", "wasm-alpha", "alpha"}, []string{snap.Items[0].Id, snap.Items[1].Id, snap.Items[2].Id})
	require.Equal(t, []string{"open-plugin-setting/beta", "stop/beta"}, snap.Items[0].ActionIds)
	require.Equal(t, []string{"open-plugin-setting/wasm-alpha", "stop/wasm-alpha", "restart/wasm-alpha"}, snap.Items[1].ActionIds)

	// Restore original items for the filter=all assertion below.
	backend.summary.items = items

	// Filter=all and sort=name includes sleeping/disabled plugins with open-settings only.
	res, err = doctor.GetWidgetSnapshots(ctx, widget.GetWidgetSnapshotsOption{
		Instances: []widget.Request{{
			InstanceId: "all-list",
			WidgetId:   string(doctorWidgetPluginProcesses),
			Settings: map[string]string{
				doctorSettingKeyProcessFilter: string(doctorProcessFilterAll),
				doctorSettingKeyProcessSort:   string(doctorProcessSortName),
			},
		}},
	})
	require.NoError(t, err)
	snap = res.Snapshots[0]
	require.NoError(t, snap.Validate(widget.List))
	require.Equal(t, []string{"alpha", "beta", "gamma"}, []string{snap.Items[0].Id, snap.Items[1].Id, snap.Items[2].Id})
	require.Equal(t, "Disabled", snap.Items[2].Subtitle)
	require.Equal(t, []string{"open-plugin-setting/gamma"}, snap.Items[2].ActionIds)

	// Default running filter keeps crash-suspended alerts visible while omitting transient starting rows.
	require.False(t, doctorProcessFilterRunning.includes(plugin.ProcessSnapshot{State: plugin.ProcessStarting}))
	require.True(t, doctorProcessFilterRunning.includes(plugin.ProcessSnapshot{State: plugin.ProcessSuspended}))
	require.True(t, doctorProcessFilterAll.includes(plugin.ProcessSnapshot{State: plugin.ProcessStarting}))

	// Empty running list preserves header summary and card open action.
	backend.summary = doctorProcessSummary{standbyCount: 2, totalBytes: 2 << 30}
	res, err = doctor.GetWidgetSnapshots(ctx, widget.GetWidgetSnapshotsOption{
		Instances: []widget.Request{
			{InstanceId: "empty-list", WidgetId: string(doctorWidgetPluginProcesses)},
			{InstanceId: "gb-summary", WidgetId: string(doctorWidgetPluginProcessSummary)},
		},
	})
	require.NoError(t, err)
	emptySnap := res.Snapshots[0]
	require.NoError(t, emptySnap.Validate(widget.List))
	require.Empty(t, emptySnap.Items)
	require.Equal(t, "No plugin processes are currently running", emptySnap.Title)
	require.Equal(t, []string{string(doctorProcessActionOpenProcesses)}, emptySnap.CardActionIds)
	require.Len(t, emptySnap.TitleAccessory, 1)

	gbSummary := res.Snapshots[1]
	require.NoError(t, gbSummary.Validate(widget.Stats))
	require.Equal(t, "2.00", gbSummary.Stats[1].Value)
	require.Equal(t, " GB", gbSummary.Stats[1].Unit)

	// Cap list at widget.MaxPageItems.
	many := make([]doctorPluginProcessItem, 0, widget.MaxPageItems+4)
	for i := range widget.MaxPageItems + 4 {
		many = append(many, doctorPluginProcessItem{
			pluginID: fmt.Sprintf("plugin-%02d", i),
			name:     fmt.Sprintf("Plugin %02d", i),
			snapshot: plugin.ProcessSnapshot{State: plugin.ProcessRunning, PID: 100 + i, MemoryBytes: uint64(i+1) << 20},
		})
	}
	backend.summary = doctorProcessSummary{runningCount: len(many), items: many}
	res, err = doctor.GetWidgetSnapshots(ctx, widget.GetWidgetSnapshotsOption{
		Instances: []widget.Request{{InstanceId: "capped", WidgetId: string(doctorWidgetPluginProcesses)}},
	})
	require.NoError(t, err)
	require.NoError(t, res.Snapshots[0].Validate(widget.List))
	require.Len(t, res.Snapshots[0].Items, widget.MaxPageItems)
}

func TestDoctorPluginProcessesAdaptsToRequestWidth(t *testing.T) {
	withEnglishLocale(t)
	ctx := t.Context()

	makeItems := func(count int) []doctorPluginProcessItem {
		items := make([]doctorPluginProcessItem, 0, count)
		for i := range count {
			items = append(items, doctorPluginProcessItem{
				pluginID: fmt.Sprintf("plugin-%d", i),
				name:     fmt.Sprintf("Plugin %d", i),
				snapshot: plugin.ProcessSnapshot{
					State:       plugin.ProcessBackground,
					PID:         100 + i,
					MemoryBytes: uint64(40-i) << 20,
					CPUPercent:  1.5,
				},
			})
		}
		return items
	}

	fullSummary := "Running 2 · Standby 1 · Total 80.0 MB"
	backend := &stubDoctorProcessBackend{
		summary: doctorProcessSummary{runningCount: 2, standbyCount: 1, totalBytes: 80 << 20, items: makeItems(2)},
	}
	doctor := &DoctorPlugin{processBackend: backend}

	res, err := doctor.GetWidgetSnapshots(ctx, widget.GetWidgetSnapshotsOption{
		Reason: widget.Resize,
		Instances: []widget.Request{
			{InstanceId: "narrow", WidgetId: string(doctorWidgetPluginProcesses), Width: 4},
			{InstanceId: "medium", WidgetId: string(doctorWidgetPluginProcesses), Width: 6},
			{InstanceId: "wide", WidgetId: string(doctorWidgetPluginProcesses), Width: 12},
		},
	})
	require.NoError(t, err)
	require.Len(t, res.Snapshots, 3)

	// Narrow (4 cols): header shows Running only; rows omit status subtitle and CPU, retaining both in tooltip.
	narrow := res.Snapshots[0]
	require.NoError(t, narrow.Validate(widget.List))
	require.Equal(t, "Running 2", narrow.TitleAccessory[0].Text)
	require.Equal(t, fullSummary, narrow.TitleAccessory[0].Tooltip)
	require.Empty(t, narrow.Items[0].Subtitle)
	require.Len(t, narrow.Items[0].Accessories, 1)
	require.Equal(t, "40.0 MB", narrow.Items[0].Accessories[0].Text)
	require.Contains(t, narrow.Items[0].Accessories[0].Tooltip, "Background")
	require.Contains(t, narrow.Items[0].Accessories[0].Tooltip, "CPU 1.5%")

	// Medium (6 cols, 2 items in 1 column): header drops Standby; rows keep subtitle and hide CPU.
	medium := res.Snapshots[1]
	require.NoError(t, medium.Validate(widget.List))
	require.Equal(t, "Running 2 · Total 80.0 MB", medium.TitleAccessory[0].Text)
	require.Equal(t, fullSummary, medium.TitleAccessory[0].Tooltip)
	require.Equal(t, "Background", medium.Items[0].Subtitle)
	require.Len(t, medium.Items[0].Accessories, 1)
	require.Equal(t, "40.0 MB", medium.Items[0].Accessories[0].Text)

	// Wide (12 cols, 2 items in 1 column): header and rows show full details.
	wide := res.Snapshots[2]
	require.NoError(t, wide.Validate(widget.List))
	require.Equal(t, fullSummary, wide.TitleAccessory[0].Text)
	require.Equal(t, "Background", wide.Items[0].Subtitle)
	require.Len(t, wide.Items[0].Accessories, 2)
	require.Equal(t, "1.5%", wide.Items[0].Accessories[1].Text)

	// Multi-column ListRows: 6 cols with 5 items splits into 2 columns (3 cols/column), so rows use compact mode while header keeps medium mode.
	backend.summary = doctorProcessSummary{runningCount: 5, standbyCount: 1, totalBytes: 120 << 20, items: makeItems(5)}
	res, err = doctor.GetWidgetSnapshots(ctx, widget.GetWidgetSnapshotsOption{
		Reason: widget.Resize,
		Instances: []widget.Request{
			{InstanceId: "medium-multi", WidgetId: string(doctorWidgetPluginProcesses), Width: 6},
			{InstanceId: "wide-multi", WidgetId: string(doctorWidgetPluginProcesses), Width: 12},
		},
	})
	require.NoError(t, err)
	require.Equal(t, "Running 5 · Total 120.0 MB", res.Snapshots[0].TitleAccessory[0].Text)
	require.Empty(t, res.Snapshots[0].Items[0].Subtitle)
	require.Len(t, res.Snapshots[0].Items[0].Accessories, 1)

	// 12 cols with 5 items splits into 2 columns (6 cols/column): full header, medium rows (subtitle kept, CPU hidden).
	require.Equal(t, "Running 5 · Standby 1 · Total 120.0 MB", res.Snapshots[1].TitleAccessory[0].Text)
	require.Equal(t, "Background", res.Snapshots[1].Items[0].Subtitle)
	require.Len(t, res.Snapshots[1].Items[0].Accessories, 1)
}

func TestDoctorProcessWidgetActions(t *testing.T) {
	ctx := t.Context()
	backend := &stubDoctorProcessBackend{
		summary: doctorProcessSummary{
			runningCount: 1,
			items: []doctorPluginProcessItem{
				{
					pluginID: "bg-plugin",
					name:     "Background Plugin",
					snapshot: plugin.ProcessSnapshot{
						State:  plugin.ProcessBackground,
						PID:    42,
						Policy: plugin.ProcessPolicy{Background: true},
					},
				},
				{
					pluginID: "sleep-plugin",
					name:     "Sleeping Plugin",
					snapshot: plugin.ProcessSnapshot{State: plugin.ProcessSleeping},
				},
				{
					pluginID: "disabled-plugin",
					name:     "Disabled Plugin",
					disabled: true,
					snapshot: plugin.ProcessSnapshot{State: plugin.ProcessSleeping},
				},
			},
		},
	}
	doctor := &DoctorPlugin{processBackend: backend}
	listReq := widget.Request{InstanceId: "list", WidgetId: string(doctorWidgetPluginProcesses)}
	summaryReq := widget.Request{InstanceId: "summary", WidgetId: string(doctorWidgetPluginProcessSummary)}

	// Card action opens Plugin Processes from both widgets.
	for _, req := range []widget.Request{listReq, summaryReq} {
		out, err := doctor.RunWidgetAction(ctx, widget.RunWidgetActionOption{Request: req, ActionId: string(doctorProcessActionOpenProcesses)})
		require.NoError(t, err)
		require.True(t, out.Success)
	}
	require.Equal(t, []common.SettingWindowContext{{Path: "/plugins/processes"}, {Path: "/plugins/processes"}}, backend.opened)

	// Row click action opens the target plugin's settings page.
	out, err := doctor.RunWidgetAction(ctx, widget.RunWidgetActionOption{Request: listReq, ActionId: "open-plugin-setting/bg-plugin"})
	require.NoError(t, err)
	require.True(t, out.Success)
	require.Equal(t, common.SettingWindowContext{Path: "/plugin/setting", Param: "bg-plugin"}, backend.opened[2])

	// Stop, restart, and switch to on-demand succeed when still applicable.
	out, err = doctor.RunWidgetAction(ctx, widget.RunWidgetActionOption{Request: listReq, ActionId: "stop/bg-plugin"})
	require.NoError(t, err)
	require.True(t, out.Success)
	out, err = doctor.RunWidgetAction(ctx, widget.RunWidgetActionOption{Request: listReq, ActionId: "restart/bg-plugin"})
	require.NoError(t, err)
	require.True(t, out.Success)
	out, err = doctor.RunWidgetAction(ctx, widget.RunWidgetActionOption{Request: listReq, ActionId: "on-demand/bg-plugin"})
	require.NoError(t, err)
	require.True(t, out.Success)
	require.Equal(t, []stubControlCall{{pluginID: "bg-plugin", restart: false}, {pluginID: "bg-plugin", restart: true}}, backend.controls)
	require.Equal(t, []string{"bg-plugin"}, backend.onDemandIDs)

	// Stale, inapplicable, or offline actions return Success=false without mutating state.
	for _, tc := range []struct {
		name    string
		req     widget.Request
		action  string
		offline bool
	}{
		{"stop sleeping", listReq, "stop/sleep-plugin", false},
		{"on-demand without grant", listReq, "on-demand/sleep-plugin", false},
		{"restart disabled", listReq, "restart/disabled-plugin", false},
		{"restart offline", listReq, "restart/bg-plugin", true},
		{"missing plugin", listReq, "open-plugin-setting/removed", false},
		{"item action on summary widget", summaryReq, "stop/bg-plugin", false},
		{"unknown action", listReq, "unknown/bg-plugin", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			backend.offline = tc.offline
			out, err := doctor.RunWidgetAction(ctx, widget.RunWidgetActionOption{Request: tc.req, ActionId: tc.action})
			require.NoError(t, err)
			require.False(t, out.Success)
		})
	}
}
