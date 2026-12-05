package plugin

import (
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"wox/common"
	"wox/database"
	"wox/setting"
	"wox/util"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// embeddedTestHost mimics an in-process runtime such as WASM that reports its own footprint.
type embeddedTestHost struct {
	lifecycleTestHost
	memory atomic.Uint64
	cpu    atomic.Int64
}

func (h *embeddedTestHost) InProcessMemoryBytes() uint64 { return h.memory.Load() }
func (h *embeddedTestHost) InProcessCPUTime() time.Duration {
	return time.Duration(h.cpu.Load())
}

func TestProcessPoolWithoutStandbyAndInProcessResources(t *testing.T) {
	logger = util.GetLogger()
	ctx := util.NewTraceContext()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "policy.db")), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&database.WoxSetting{}))
	m := newManager()

	created := 0
	pool := NewProcessPoolWithoutStandby(func() Host { created++; return &embeddedTestHost{} })
	defer pool.Stop(ctx)
	// Creating the pool builds one template host for status reads; Start must not warm another.
	baseline := created
	require.NoError(t, pool.Start(ctx))
	require.Equal(t, baseline, created)
	require.Empty(t, pool.StandbyPIDs())
	m.lifecycle.maintainStandby(ctx, pool, true, time.Now())
	require.Equal(t, baseline, created)

	i := &Instance{Metadata: Metadata{Id: "embedded", Name: common.I18nString("embedded"), TriggerKeywords: []string{"e"}}, Host: &dedicatedHost{ProcessPool: pool, id: "embedded"}, process: newProcessLifecycle("embedded")}
	i.process.policy = setting.NewLocalWoxSettingValue(setting.NewWoxSettingStore(db), "embedded", ProcessPolicy{})
	i.API = NewAPI(i)
	m.lifecycle.appendPluginInstance(i)

	require.Equal(t, ProcessSleeping, i.ProcessStatus().State)
	require.False(t, (ProcessSnapshot{}).IsRunning())
	require.False(t, i.ProcessStatus().IsRunning())
	done, err := m.lifecycle.useProcess(ctx, i)
	require.NoError(t, err)
	done()
	require.Equal(t, baseline+1, created)

	embedded := i.Host.(*dedicatedHost).current().(*embeddedTestHost)
	embedded.memory.Store(8 << 20)
	// Even before the 5s watchdog sample tick runs, ProcessStatus reports live in-process memory and IsRunning.
	immediateStatus := i.ProcessStatus()
	require.True(t, immediateStatus.IsRunning())
	require.EqualValues(t, 8<<20, immediateStatus.MemoryBytes)

	now := time.Now()
	i.sampleResources(ctx, now)
	status := i.ProcessStatus()
	require.Equal(t, ProcessRunning, status.State)
	require.EqualValues(t, 8<<20, status.MemoryBytes)
	require.Zero(t, status.PID)

	// 600 ms of CPU in one second is 60%, and the peak survives a later drop.
	embedded.cpu.Store(int64(600 * time.Millisecond))
	embedded.memory.Store(4 << 20)
	i.sampleResources(ctx, now.Add(time.Second))
	status = i.ProcessStatus()
	require.InDelta(t, 60, status.CPUPercent, 1)
	require.EqualValues(t, 8<<20, status.PeakBytes)

	// Idle exit releases the instance and the plugin reads as sleeping again with no stale numbers.
	m.lifecycle.maintainProcess(ctx, i, false, now.Add(pluginIdleTimeout+time.Minute))
	require.False(t, i.Host.IsStarted(ctx))
	status = i.ProcessStatus()
	require.Equal(t, ProcessSleeping, status.State)
	require.Zero(t, status.MemoryBytes)
	m.lifecycle.deactivatePlugin(ctx, i)
}
