package doctor

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"wox/common/icons"
	"wox/i18n"
	"wox/plugin"
	"wox/ui"
	"wox/ui/idle"
	"wox/util"
	"wox/util/clipboard"
)

// A run can outlive its initiating query. Retain only the last measurement
// and target the latest Doctor row without refreshing an unrelated query.
type doctorIdleState struct {
	mu              sync.Mutex
	resultID        string
	running, failed bool
	last            *idle.Report
}

func (r *DoctorPlugin) queryIdle(ctx context.Context, query plugin.Query) plugin.QueryResponse {
	return plugin.NewQueryResponse([]plugin.QueryResult{r.idleResult(ctx, "doctor-idle-"+query.Id)})
}

// The first action always starts a new measurement. Copy refers to the
// immutable report shown in this particular preview.
func (r *DoctorPlugin) idleResult(ctx context.Context, resultID string) plugin.QueryResult {
	r.idle.mu.Lock()
	if resultID != "" {
		r.idle.resultID = resultID
	}
	id, running, failed, last := r.idle.resultID, r.idle.running, r.idle.failed, r.idle.last
	r.idle.mu.Unlock()
	tr := func(key string) string { return i18n.GetI18nManager().TranslateWox(ctx, "plugin_doctor_idle_"+key) }
	row := plugin.QueryResult{
		Id: id, IdentityKey: "doctor-idle", Title: "i18n:plugin_doctor_idle", Icon: doctorIcon, SubTitle: tr("start"),
		Actions: []plugin.QueryResultAction{{Name: "i18n:plugin_doctor_idle_start", Icon: icons.Get(icons.ActionCPUProfile), IsDefault: true, PreventHideAfterAction: true, Action: r.startIdle}},
	}
	body := tr("guide")
	if last != nil {
		body = idleMarkdown(ctx, *last)
		row.SubTitle = fmt.Sprintf("CPU %.1f%% · %.1f MiB · %s", last.CPUPercent, float64(last.EndBytes)/(1<<20), last.Started.Format("15:04:05"))
		markdown := body
		row.Actions = append(row.Actions, plugin.QueryResultAction{Name: "i18n:plugin_doctor_copy_markdown", Icon: icons.Get(icons.ActionCopy), PreventHideAfterAction: true, Action: func(ctx context.Context, _ plugin.ActionContext) {
			r.finishDoctorExport(ctx, clipboard.WriteText(markdown), "i18n:plugin_doctor_copied")
		}})
	}
	if running {
		row.SubTitle = tr("running")
		body = tr("guide")
		row.Actions = row.Actions[:1]
	} else if failed {
		row.SubTitle = tr("failed")
		body = row.SubTitle + "\n\n" + body
	}
	row.Preview = plugin.WoxPreview{PreviewType: plugin.WoxPreviewTypeMarkdown, PreviewData: body}
	return row
}

// Only the start and completion update the UI. Changing the query is an
// intentional part of choosing a workload, so it must not cancel the worker.
func (r *DoctorPlugin) startIdle(ctx context.Context, _ plugin.ActionContext) {
	r.idle.mu.Lock()
	if r.idle.running {
		r.idle.mu.Unlock()
		return
	}
	r.idle.running = true
	r.idle.mu.Unlock()
	r.publishIdle()
	ctx = context.WithoutCancel(ctx)
	util.Go(ctx, "measure idle launcher", func() {
		report, err := ui.GetUIManager().MeasureIdle(ctx)
		r.idle.mu.Lock()
		r.idle.running = false
		r.idle.failed = err != nil
		if err == nil {
			r.idle.last = &report
		}
		r.idle.mu.Unlock()
		r.publishIdle()
	})
}

// Resolve by the query-specific ID, even after reopening Doctor.
func (r *DoctorPlugin) publishIdle() {
	ctx := util.NewTraceContext()
	row := r.idleResult(ctx, "")
	r.api.UpdateResult(ctx, plugin.UpdatableResult{Id: row.Id, SubTitle: &row.SubTitle, Preview: &row.Preview, Actions: &row.Actions})
}

// Keep the preview and clipboard export identical and free of query data.
func idleMarkdown(ctx context.Context, report idle.Report) string {
	tr := func(key string) string { return i18n.GetI18nManager().TranslateWox(ctx, "plugin_doctor_idle_"+key) }
	var body strings.Builder
	mode := tr("hidden")
	if report.Visible {
		mode = tr("visible")
	}
	fmt.Fprintf(&body, "**%s · %.2f s · %s**\n\n", mode, report.Seconds, report.Started.Format("15:04:05"))
	fmt.Fprintf(&body, tr("cpu")+"\n\n", report.CPUPercent, float64(report.AllocatedBytes)/(1<<20)/report.Seconds, report.Collections)
	fmt.Fprintf(&body, tr("memory")+"\n", float64(report.StartBytes)/(1<<20), float64(report.EndBytes)/(1<<20), float64(report.PeakBytes)/(1<<20))
	surface := func(label string, s idle.Surface) {
		fmt.Fprintf(&body, "\n### %s\n\n", label)
		fmt.Fprintf(&body, tr("frames")+"\n\n", s.Requests, s.Frames, s.Layouts, s.Submissions)
		if s.HostFrames > 0 {
			fmt.Fprintf(&body, tr("host")+"\n\n", s.MeanHostPercent)
		}
		if s.Submissions > 0 {
			fmt.Fprintf(&body, tr("area")+"\n\n", s.MeanRasterPercent, s.MaxRasterPercent, s.FullRedraws)
		}
		for _, source := range s.Sources {
			fmt.Fprintf(&body, "- **%d** × %s", source.Count, tr(string(source.Kind)))
			if source.SingleRequestFrames > 0 {
				fmt.Fprintf(&body, " · "+tr("single"), source.SingleRequestFrames, source.MeanRasterPercent)
			}
			if source.Site != "" {
				fmt.Fprintf(&body, " · %s", source.Site)
			}
			body.WriteByte('\n')
		}
		if s.WithoutRequest > 0 {
			fmt.Fprintf(&body, "\n"+tr("unmatched")+"\n", s.WithoutRequest)
		}
	}
	surface(tr("main"), report.Main)
	if report.Accessory != nil {
		surface(tr("accessory"), *report.Accessory)
	}
	return strings.TrimSpace(body.String())
}
