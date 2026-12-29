package woxview

import (
	"fmt"
	"math"
	"strings"
	"testing"

	component "wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

func TestLineChartValidationAndPoints(t *testing.T) {
	for _, props := range []string{`{}`, `{"values":null}`, `{"values":[1e101]}`, `{"values":[` + strings.Repeat("0,", 4096) + `0]}`} {
		if _, err := Parse([]byte(`{"version":1,"root":{"type":"line-chart","props":` + props + `}}`)); err == nil {
			t.Fatalf("accepted invalid chart: %s", props[:min(len(props), 80)])
		}
	}
	if err := (&LineChartProps{Values: []float64{math.Inf(1)}}).prepare(); err == nil {
		t.Fatal("accepted infinity")
	}
	for _, tc := range []struct {
		values []float64
		want   []ui.Point
	}{
		{[]float64{2, 4, 3}, []ui.Point{{X: 10, Y: 120}, {X: 60, Y: 20}, {X: 110, Y: 70}}},
		{[]float64{7, 7}, []ui.Point{{X: 10, Y: 70}, {X: 110, Y: 70}}},
		{[]float64{7}, []ui.Point{{X: 60, Y: 70}}},
	} {
		got := lineChartPoints(tc.values, ui.Rect{X: 10, Y: 20, Width: 100, Height: 100})
		for i := range tc.want {
			if got[i] != tc.want[i] {
				t.Fatalf("values %v: got %v, want %v", tc.values, got, tc.want)
			}
		}
	}
	if _, err := Parse([]byte(`{"version":1,"root":{"type":"line-chart","props":{"values":[]}}}`)); err != nil {
		t.Fatal(err)
	}
}

// TestLineChartPaint checks the line and its logical geometry at multiple display scales.
func TestLineChartPaint(t *testing.T) {
	v := NewView()
	v.SetTree(mustParse(t, `{"version":1,"root":{"type":"column","children":[{"type":"line-chart","props":{"values":[1,1],"label":"Price","style":{"width":100,"height":100,"color":"#ff0000"}}}]}}`))
	var events []recordedEvent
	host := layoutHost(v, &events)
	defer host.Dispose()
	for _, scale := range []float32{1, 1.5, 2} {
		if pixel := statePixel(t, host, scale, 50, 50); pixel.R < 200 || pixel.A < 200 {
			t.Fatalf("scale %v: missing line: %+v", scale, pixel)
		}
		if pixel := statePixel(t, host, scale, 50, 30); pixel.A != 0 {
			t.Fatalf("scale %v: unexpected paint: %+v", scale, pixel)
		}
	}
}

// TestLineChartHover paints a local crosshair and clears it on pointer leave.
func TestLineChartHover(t *testing.T) {
	v := NewView()
	v.SetTree(mustParse(t, `{"version":1,"root":{"type":"line-chart","props":{"values":[1,1,1],"pointLabels":["09:30","10:00","10:30"],"style":{"width":100,"height":100,"color":"#ff0000"}}}}`))
	theme := component.ControlTheme{TextSecondary: ui.Color{G: 255, A: 255}, Text: ui.Color{R: 255, G: 255, B: 255, A: 255}, Surface: ui.Color{B: 255, A: 255}}
	host := widget.NewHost(func(f ui.FrameInfo) widget.Widget {
		return v.Build(BuildProps{Width: f.Size.Width, Height: f.Size.Height, Theme: theme})
	})
	host.AttachServices(fakeServices{})
	defer host.Dispose()
	if pixel := statePixel(t, host, 1, 100, 75); pixel.A != 0 {
		t.Fatalf("unexpected crosshair before hover: %+v", pixel)
	}
	host.Pointer(ui.PointerEvent{Kind: ui.PointerMove, Position: ui.Point{X: 100, Y: 75}})
	for _, scale := range []float32{1, 1.5, 2} {
		if pixel := statePixel(t, host, scale, 100, 75); pixel.G < 200 {
			t.Fatalf("scale %v: crosshair missing on hover: %+v", scale, pixel)
		}
	}
	host.Pointer(ui.PointerEvent{Kind: ui.PointerLeave})
	if pixel := statePixel(t, host, 1, 100, 75); pixel.A != 0 {
		t.Fatalf("crosshair remained after leave: %+v", pixel)
	}
}

// TestLineChartHoverCallbackAndSuppressTooltip verifies local hover readouts can move to an external header without painting an in-plot tooltip box.
func TestLineChartHoverCallbackAndSuppressTooltip(t *testing.T) {
	v := NewView()
	v.SetTree(mustParse(t, `{"version":1,"root":{"type":"line-chart","props":{"values":[10,20,30],"pointLabels":["2026-11-21","2026-11-22","2026-11-23"],"chart":{"valueDecimals":0,"valuePrefix":"DAU "},"style":{"width":200,"height":100,"color":"#ff0000"}}}}`))
	theme := component.ControlTheme{TextSecondary: ui.Color{G: 255, A: 255}, Text: ui.Color{R: 255, G: 255, B: 255, A: 255}, Surface: ui.Color{B: 255, A: 255}}
	var hovers []*ChartHover
	host := widget.NewHost(func(f ui.FrameInfo) widget.Widget {
		return v.Build(BuildProps{
			Width: f.Size.Width, Height: f.Size.Height, Theme: theme,
			SuppressChartTooltip: true,
			OnChartHover: func(h *ChartHover) {
				if h == nil {
					hovers = append(hovers, nil)
					return
				}
				copy := *h
				hovers = append(hovers, &copy)
			},
		})
	})
	host.AttachServices(fakeServices{})
	defer host.Dispose()

	if pixel := statePixel(t, host, 1, 100, 75); pixel.A != 0 {
		t.Fatalf("unexpected crosshair before hover: %+v", pixel)
	}
	host.Pointer(ui.PointerEvent{Kind: ui.PointerMove, Position: ui.Point{X: 100, Y: 75}})
	if len(hovers) != 1 || hovers[0] == nil {
		t.Fatalf("expected hover callback on move, got %+v", hovers)
	}
	got := hovers[0]
	if got.Index != 1 || got.Value != 20 || got.PointLabel != "2026-11-22" || got.Label != "DAU 20" {
		t.Fatalf("unexpected hover payload: %+v", got)
	}
	// Crosshair should still paint at the hovered point, while the blue Surface tooltip box must stay hidden.
	if pixel := statePixel(t, host, 1, 100, 75); pixel.G < 200 {
		t.Fatalf("expected crosshair at hovered X, got %+v", pixel)
	}
	if pixel := statePixel(t, host, 1, 120, 10); pixel.B > 0 {
		t.Fatalf("expected suppressed tooltip box, found surface pixel %+v", pixel)
	}

	host.Pointer(ui.PointerEvent{Kind: ui.PointerLeave})
	if len(hovers) != 2 || hovers[1] != nil {
		t.Fatalf("expected nil hover callback on leave, got %+v", hovers)
	}
	if pixel := statePixel(t, host, 1, 100, 75); pixel.A != 0 {
		t.Fatalf("crosshair remained after leave: %+v", pixel)
	}
}

func TestLineChartPointLabelValidation(t *testing.T) {
	if _, err := Parse([]byte(`{"version":1,"root":{"type":"line-chart","props":{"values":[1,2],"pointLabels":["one"]}}}`)); err == nil {
		t.Fatal("accepted mismatched point labels")
	}
	if _, err := Parse([]byte(`{"version":1,"root":{"type":"line-chart","props":{"values":[1,2],"pointLabels":["one","two"]}}}`)); err != nil {
		t.Fatal(err)
	}
}

// TestLineChartOptionsValidation keeps the public wire contract within paint limits.
func TestLineChartOptionsValidation(t *testing.T) {
	for _, option := range []string{
		`{"yAxis":"center"}`, `{"tooltipPosition":"bottom"}`, `{"gridLines":1}`, `{"xTicks":13}`,
		`{"lineWidth":0}`, `{"plotPadding":129}`, `{"yAxisWidth":513}`, `{"valueDecimals":7}`, `{"fillColor":"invalid"}`,
		`{"valueSuffix":"` + strings.Repeat("a", 33) + `"}`,
	} {
		if _, err := Parse([]byte(`{"version":1,"root":{"type":"line-chart","props":{"values":[1,2],"chart":` + option + `}}}`)); err == nil {
			t.Fatalf("accepted invalid chart options %s", option)
		}
	}
	if _, err := Parse([]byte(`{"version":1,"root":{"type":"line-chart","props":{"values":[1,2],"chart":{"showGrid":true,"showXAxis":true,"yAxis":"right","lineWidth":3,"fill":true,"hover":false,"tooltipPosition":"floating","valueDecimals":0}}}}`)); err != nil {
		t.Fatal(err)
	}
}

// TestLineChartOptionsPaint exercises fill, grid and selection with a left axis.
func TestLineChartOptionsPaint(t *testing.T) {
	v := NewView()
	v.SetTree(mustParse(t, `{"version":1,"root":{"type":"line-chart","props":{"values":[1,2,1],"pointLabels":["a","b","c"],"chart":{"yAxis":"left","showGrid":true,"gridLines":3,"gridColor":"#0000ff","fill":true,"fillColor":"#ff000080","tooltip":false},"style":{"height":120,"color":"#ff0000"}}}}`))
	theme := component.ControlTheme{TextSecondary: ui.Color{G: 255, A: 255}}
	host := widget.NewHost(func(f ui.FrameInfo) widget.Widget {
		return v.Build(BuildProps{Width: f.Size.Width, Height: f.Size.Height, Theme: theme})
	})
	host.AttachServices(fakeServices{})
	defer host.Dispose()
	if pixel := statePixel(t, host, 1, 100, 9); pixel.B < 200 {
		t.Fatalf("grid missing: %+v", pixel)
	}
	if pixel := statePixel(t, host, 1, 140, 65); pixel.R == 0 {
		t.Fatalf("fill missing: %+v", pixel)
	}
	host.Pointer(ui.PointerEvent{Kind: ui.PointerMove, Position: ui.Point{X: 140, Y: 70}})
	for _, scale := range []float32{1, 1.5, 2} {
		if pixel := statePixel(t, host, scale, 140, 70); pixel.G < 200 {
			t.Fatalf("scale %v: wrong selected point: %+v", scale, pixel)
		}
	}
	host.Pointer(ui.PointerEvent{Kind: ui.PointerLeave})
	if pixel := statePixel(t, host, 1, 140, 70); pixel.G != 0 {
		t.Fatalf("crosshair remained: %+v", pixel)
	}
}

// TestLineChartDisabledHover checks that interaction switches suppress the corresponding paint.
func TestLineChartDisabledHover(t *testing.T) {
	for _, options := range []string{`{"hover":false}`, `{"crosshair":false,"hoverPoint":false,"tooltip":false}`} {
		v := NewView()
		v.SetTree(mustParse(t, `{"version":1,"root":{"type":"line-chart","props":{"values":[1,1,1],"chart":`+options+`,"style":{"height":100,"color":"#ff0000"}}}}`))
		theme := component.ControlTheme{TextSecondary: ui.Color{G: 255, A: 255}}
		host := widget.NewHost(func(f ui.FrameInfo) widget.Widget {
			return v.Build(BuildProps{Width: f.Size.Width, Height: f.Size.Height, Theme: theme})
		})
		host.AttachServices(fakeServices{})
		statePixel(t, host, 1, 100, 75)
		host.Pointer(ui.PointerEvent{Kind: ui.PointerMove, Position: ui.Point{X: 100, Y: 75}})
		if pixel := statePixel(t, host, 1, 100, 75); pixel.A != 0 {
			t.Fatalf("options %s: unexpected hover paint %+v", options, pixel)
		}
		host.Dispose()
	}
}

// TestLineChartFloatingTooltip keeps the tooltip in bounds at either edge.
func TestLineChartFloatingTooltip(t *testing.T) {
	v := NewView()
	v.SetTree(mustParse(t, `{"version":1,"root":{"type":"line-chart","props":{"values":[1,1,1],"pointLabels":["first","middle","last"],"chart":{"tooltipPosition":"floating","crosshair":false},"style":{"height":120,"color":"#ff0000"}}}}`))
	theme := component.ControlTheme{Surface: ui.Color{B: 255, A: 255}, Text: ui.Color{R: 255, G: 255, B: 255, A: 255}}
	host := widget.NewHost(func(f ui.FrameInfo) widget.Widget {
		return v.Build(BuildProps{Width: f.Size.Width, Height: f.Size.Height, Theme: theme})
	})
	host.AttachServices(fakeServices{})
	defer host.Dispose()
	statePixel(t, host, 1, 1, 1)
	for _, tc := range []struct{ pointer, sample float32 }{{2, 14}, {198, 185}} {
		host.Pointer(ui.PointerEvent{Kind: ui.PointerMove, Position: ui.Point{X: tc.pointer, Y: 60}})
		if pixel := statePixel(t, host, 1, tc.sample, 15); pixel.B < 200 {
			t.Fatalf("tooltip at %v missing or outside bounds: %+v", tc.pointer, pixel)
		}
	}
	host.Pointer(ui.PointerEvent{Kind: ui.PointerLeave})
	if pixel := statePixel(t, host, 1, 185, 15); pixel.A != 0 {
		t.Fatalf("tooltip remained: %+v", pixel)
	}
}

// TestLineChartFillFade checks that the optional fill fades toward the baseline.
func TestLineChartFillFade(t *testing.T) {
	v := NewView()
	v.SetTree(mustParse(t, `{"version":1,"root":{"type":"line-chart","props":{"values":[1,1],"chart":{"fill":true,"fillColor":"#ff000080"},"style":{"height":120,"color":"#ff0000"}}}}`))
	var events []recordedEvent
	host := layoutHost(v, &events)
	defer host.Dispose()
	for _, scale := range []float32{1, 1.5, 2} {
		top := statePixel(t, host, scale, 100, 70)
		bottom := statePixel(t, host, scale, 100, 100)
		if top.A <= bottom.A || bottom.A == 0 {
			t.Fatalf("scale %v: fill did not fade: top=%+v bottom=%+v", scale, top, bottom)
		}
	}
}

func TestLineChartPlotAndValue(t *testing.T) {
	zero := 0
	if got := chartValue(123.62, LineChartOptions{ValueDecimals: &zero, ValuePrefix: "$", ValueSuffix: " USD"}); got != "$124 USD" {
		t.Fatal(got)
	}
	axisWidth := float32(120)
	plot := chartPlot(ui.Rect{Width: 400, Height: 120}, LineChartOptions{YAxis: ChartAxisRight, YAxisWidth: &axisWidth}, component.ControlTheme{})
	if plot.Width != 276 {
		t.Fatalf("custom axis width not reserved: %+v", plot)
	}
	for _, bounds := range []ui.Rect{{Width: 20, Height: 10}, {Width: 0, Height: 0}} {
		plot := chartPlot(bounds, LineChartOptions{YAxis: ChartAxisRight, ShowXAxis: true}, component.ControlTheme{})
		if plot.Width < 0 || plot.Height < 0 || plot.X+plot.Width > bounds.Width || plot.Y+plot.Height > bounds.Height {
			t.Fatalf("invalid small plot: %+v", plot)
		}
	}
}

func TestLineChartDecimatesDenseSeriesAndPreservesExtrema(t *testing.T) {
	values := make([]string, 400)
	for i := range values {
		values[i] = "10"
	}
	values[200] = "100"
	v := NewView()
	v.SetTree(mustParse(t, `{"version":1,"root":{"type":"line-chart","props":{"values":[`+strings.Join(values, ",")+`],"chart":{"fill":true,"hover":false,"lineWidth":1,"plotPadding":1,"showPoints":false},"style":{"width":170,"height":50,"color":"#ff0000"}}}}`))
	theme := component.ControlTheme{}
	host := widget.NewHost(func(f ui.FrameInfo) widget.Widget {
		return v.Build(BuildProps{Width: f.Size.Width, Height: f.Size.Height, Theme: theme})
	})
	host.AttachServices(fakeServices{})
	defer host.Dispose()

	dl := &ui.DisplayList{}
	frame := ui.FrameInfo{Size: ui.Size{Width: 170, Height: 50}, PixelSize: ui.PixelSize{Width: 170, Height: 50}, Scale: 1}
	host.Frame(dl, frame)
	if dl.CommandCount() >= 300 {
		t.Fatalf("command count = %d, want dense 400-point chart decimated below 300 commands", dl.CommandCount())
	}

	r, err := ui.NewSoftwareRenderer(170, 50)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Render(dl); err != nil {
		t.Fatal(err)
	}
	// Spike at index 200 (middle X, top of plot) must survive decimation.
	hasSpike := false
	for x := 82; x <= 88; x++ {
		for y := 0; y <= 6; y++ {
			if p := r.RGBA().RGBAAt(x, y); p.R > 200 && p.A > 150 {
				hasSpike = true
				break
			}
		}
	}
	if !hasSpike {
		t.Fatal("decimated line chart lost peak spike at midpoint")
	}
}

func TestLineChartFillUniformAcrossFractionalColumns(t *testing.T) {
	values := make([]string, 80)
	values[0] = "0"
	for i := 1; i < len(values); i++ {
		values[i] = fmt.Sprintf("%d", 70+(i%5)*7)
	}
	v := NewView()
	v.SetTree(mustParse(t, `{"version":1,"root":{"type":"line-chart","props":{"values":[`+strings.Join(values, ",")+`],"chart":{"fill":true,"fillColor":"#00cc6680","hover":false,"lineWidth":1,"plotPadding":1,"showPoints":false},"style":{"width":170,"height":50,"color":"#00cc66"}}}}`))
	theme := component.ControlTheme{}
	host := widget.NewHost(func(f ui.FrameInfo) widget.Widget {
		return v.Build(BuildProps{Width: f.Size.Width, Height: f.Size.Height, Theme: theme})
	})
	host.AttachServices(fakeServices{})
	defer host.Dispose()

	dl := &ui.DisplayList{}
	frame := ui.FrameInfo{Size: ui.Size{Width: 170, Height: 50}, PixelSize: ui.PixelSize{Width: 170, Height: 50}, Scale: 1}
	host.Frame(dl, frame)

	r, err := ui.NewSoftwareRenderer(170, 50)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Render(dl); err != nil {
		t.Fatal(err)
	}
	ref := r.RGBA().RGBAAt(20, 32)
	if ref.G == 0 || ref.A == 0 {
		t.Fatalf("expected non-empty area fill at (20,32), got %+v", ref)
	}
	for x := 20; x <= 160; x++ {
		if got := r.RGBA().RGBAAt(x, 32); got != ref {
			t.Fatalf("area fill seam at x=%d: got %+v want %+v", x, got, ref)
		}
	}
}

type chartRoles map[string]int

func (log chartRoles) Color(role string, c ui.Color) ui.Color { log[role]++; return c }
func (log chartRoles) Image(_ string, i *ui.Image) *ui.Image  { return i }

func TestChartRoleExcludesAxisLabels(t *testing.T) {
	v := NewView()
	v.SetTree(mustParse(t, `{"version":1,"root":{"type":"line-chart","props":{"values":[10,20,15],"pointLabels":["A","B","C"],"chart":{"showXAxis":true,"yAxis":"right","fill":true},"style":{"width":180,"height":100,"color":"#ff0000"}}}}`))
	roles := chartRoles{}
	host := widget.NewHost(func(f ui.FrameInfo) widget.Widget {
		return widget.PaintScope{Filter: roles, Child: v.Build(BuildProps{Width: f.Size.Width, Height: f.Size.Height, Theme: component.ControlTheme{TextSecondary: ui.Color{G: 255, A: 255}}})}
	})
	host.AttachServices(fakeServices{})
	defer host.Dispose()
	statePixel(t, host, 1, 50, 30)
	if roles["Chart"] == 0 || roles["Text"] == 0 {
		t.Fatal(roles)
	}
}
