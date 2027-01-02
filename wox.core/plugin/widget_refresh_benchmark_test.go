package plugin

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wox/common/widget"
	"wox/database"
	"wox/setting"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// BenchmarkWidgetRefresh includes provider payload preparation, validation,
// immutable layout publication and a real local SQLite write.
func BenchmarkWidgetRefresh(b *testing.B) {
	for _, tc := range []struct {
		name               string
		surface            widgetSurface
		cards, rows, batch int
		change             bool
	}{
		{"HomeRepeat", widgetSurfaceHomepage, 12, 24, 1, false},
		{"HomeChanged", widgetSurfaceHomepage, 12, 24, 1, true},
		{"HomeBatch", widgetSurfaceHomepage, 12, 24, 4, true},
		{"DesktopRepeat", widgetSurfaceDesktop, 5, 12, 1, false},
		{"DesktopChanged", widgetSurfaceDesktop, 5, 12, 1, true},
		{"Small", widgetSurfaceHomepage, 1, 1, 1, true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			db, err := gorm.Open(sqlite.Open(filepath.Join(b.TempDir(), "widgets.db")), &gorm.Config{})
			require.NoError(b, err)
			sqlDB, err := db.DB()
			require.NoError(b, err)
			b.Cleanup(func() { _ = sqlDB.Close() })
			require.NoError(b, db.AutoMigrate(&database.WoxSetting{}))
			settings := setting.NewWoxSetting(setting.NewWoxSettingStore(db))
			m := newManager()
			h := m.Widgets
			h.store = func() widgetLayoutStore { return settings.HomepageWidgetLayout }
			h.desktopStore = func() desktopWidgetLayoutStore { return settings.DesktopWidgetLayout }
			inst := &Instance{IsSystemPlugin: true, Metadata: Metadata{Id: "sample-metrics"}}
			m.lifecycle.appendPluginInstance(inst)
			home := widget.Layout{Enabled: true}
			desktop := widget.DesktopLayout{Enabled: true}
			var jobs []widgetJob
			var snapshots []widget.Snapshot
			for n := range tc.cards {
				id := fmt.Sprintf("card-%d", n)
				s := &widget.Snapshot{InstanceId: id}
				for r := range tc.rows {
					s.Items = append(s.Items, widget.Item{Id: fmt.Sprint(r), Title: "Sample", Subtitle: strings.Repeat("x", 180)})
				}
				c := widget.Instance{Id: id, PluginId: inst.Metadata.Id, WidgetId: "rows", Snapshot: s, UpdatedAt: time.Now()}
				home.Instances = append(home.Instances, c)
				desktop.Instances = append(desktop.Instances, widget.DesktopInstance{Instance: c, AutoRefresh: true})
				if n < tc.batch {
					jobs = append(jobs, widgetJob{instance: c, declaration: widget.Declaration{Template: widget.List, RefreshIntervalSeconds: 10}})
					snapshots = append(snapshots, *s)
				}
			}
			var value any = home
			if tc.surface == widgetSurfaceDesktop {
				require.NoError(b, settings.DesktopWidgetLayout.SetLocal(desktop))
				value = desktop
			} else {
				require.NoError(b, settings.HomepageWidgetLayout.SetLocal(home))
			}
			raw, err := setting.SerializeValue(value)
			require.NoError(b, err)
			ctx := context.Background()
			b.ReportAllocs()
			for b.Loop() {
				if tc.change {
					for i := range snapshots {
						snapshots[i].UpdatedAtMs++
					}
				}
				h.finishRefresh(ctx, ctx, inst, tc.surface, jobs, snapshots, nil)
			}
			b.ReportMetric(float64(len(raw)), "layout-B")
			// Check persisted values through a fresh store, outside the timed loop.
			reloaded := setting.NewWoxSetting(setting.NewWoxSettingStore(db))
			for i, job := range jobs {
				var actual widget.Instance
				if tc.surface == widgetSurfaceDesktop {
					actual = reloaded.DesktopWidgetLayout.Get().Instances[i].Instance
				} else {
					actual = reloaded.HomepageWidgetLayout.Get().Instances[i]
				}
				require.True(b, actual.UpdatedAt.After(job.instance.UpdatedAt))
				require.Equal(b, snapshots[i].UpdatedAtMs, actual.Snapshot.UpdatedAtMs)
			}
		})
	}
}
