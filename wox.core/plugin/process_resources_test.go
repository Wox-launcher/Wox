package plugin

import (
	"path/filepath"
	"testing"
	"time"

	"wox/database"
	"wox/setting"
	"wox/util"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// step feeds one sample into the warning evaluator and returns the alert key plus the stored sample.
func warningStep(prev *processSample, now time.Time, memory uint64, cpu float64) (*processSample, string) {
	sample := &processSample{sampled: now}
	sample.snapshot.PID = 1
	sample.snapshot.MemoryBytes = memory
	sample.snapshot.CPUPercent = cpu
	return sample, evaluateResourceWarning(prev, prev != nil, now, sample)
}

func TestProcessResourceWarningMemoryMustBeSustained(t *testing.T) {
	start := time.Now()
	high := uint64(ProcessHighMemoryBytes) + 1

	// A spike that drops again before the duration never warns and resets the timer.
	s, alert := warningStep(nil, start, high, 0)
	require.Empty(t, alert)
	s, alert = warningStep(s, start.Add(30*time.Second), high, 0)
	require.Empty(t, alert)
	require.Equal(t, ProcessWarningNone, s.snapshot.WarningKind)
	s, alert = warningStep(s, start.Add(40*time.Second), 10<<20, 0)
	require.Empty(t, alert)
	require.True(t, s.highMemorySince.IsZero())

	// Staying high for the full duration warns once, then clears after dropping.
	s, _ = warningStep(s, start.Add(50*time.Second), high, 0)
	s, alert = warningStep(s, start.Add(50*time.Second+ProcessHighMemoryDuration), high, 0)
	require.Equal(t, ProcessWarning, s.snapshot.State)
	require.Equal(t, ProcessWarningHighMemory, s.snapshot.WarningKind)
	require.Equal(t, "ui_plugin_process_warning_high_memory", alert)
	s, alert = warningStep(s, start.Add(52*time.Second+ProcessHighMemoryDuration), high, 0)
	require.Empty(t, alert)
	s, alert = warningStep(s, start.Add(60*time.Second+ProcessHighMemoryDuration), ProcessHighMemoryBytes, 0)
	require.Empty(t, alert)
	require.Equal(t, ProcessWarningNone, s.snapshot.WarningKind)
}

func TestProcessResourceWarningCPUThresholdAndDuration(t *testing.T) {
	start := time.Now()

	// 50-80% never warns, however long it lasts.
	var s *processSample
	var alert string
	for i := 0; i <= 3; i++ {
		s, alert = warningStep(s, start.Add(time.Duration(i)*30*time.Second), 0, 70)
		require.Empty(t, alert)
		require.Equal(t, ProcessWarningNone, s.snapshot.WarningKind)
	}

	// A short burst above 80% does not warn.
	s, _ = warningStep(nil, start, 0, 95)
	s, alert = warningStep(s, start.Add(20*time.Second), 0, 95)
	require.Empty(t, alert)
	s, _ = warningStep(s, start.Add(25*time.Second), 0, 5)

	// Sustained above 80% warns.
	s, _ = warningStep(nil, start, 0, 95)
	s, _ = warningStep(s, start.Add(30*time.Second), 0, 95)
	s, alert = warningStep(s, start.Add(ProcessHighCPUDuration), 0, 95)
	require.Equal(t, ProcessWarningHighCPU, s.snapshot.WarningKind)
	require.Equal(t, "ui_plugin_process_warning_high_cpu", alert)
}

func TestProcessResourceWarningEscalatesWithoutRepeatingOnDeescalation(t *testing.T) {
	start := time.Now()
	high := uint64(ProcessHighMemoryBytes) + 1

	// CPU enters warning first, then memory stays high long enough to escalate to CPU & memory.
	s, _ := warningStep(nil, start, 0, 95)
	s, _ = warningStep(s, start.Add(30*time.Second), 0, 95)
	s, alert := warningStep(s, start.Add(ProcessHighCPUDuration), 0, 95)
	require.Equal(t, ProcessWarningHighCPU, s.snapshot.WarningKind)
	require.Equal(t, "ui_plugin_process_warning_high_cpu", alert)

	memStart := start.Add(ProcessHighCPUDuration + 5*time.Second)
	s, alert = warningStep(s, memStart, high, 95)
	require.Empty(t, alert)
	s, alert = warningStep(s, memStart.Add(30*time.Second), high, 95)
	require.Empty(t, alert)
	s, alert = warningStep(s, memStart.Add(ProcessHighMemoryDuration), high, 95)
	require.Equal(t, ProcessWarningHighCPUMemory, s.snapshot.WarningKind)
	require.Equal(t, "ui_plugin_process_warning_high_cpu_memory", alert)

	// CPU falls back: the kind de-escalates silently without re-alerting.
	s, alert = warningStep(s, memStart.Add(ProcessHighMemoryDuration+5*time.Second), high, 5)
	require.Equal(t, ProcessWarningHighMemory, s.snapshot.WarningKind)
	require.Empty(t, alert)
}

func TestHostActivityAttributionSurvivesIdleExit(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "policy.db")), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&database.WoxSetting{}))
	lifecycle := &processLifecycle{
		policy: setting.NewLocalWoxSettingValue(setting.NewWoxSettingStore(db), "wasm-attr-test", ProcessPolicy{}),
		leases: util.NewHashMap[string, string](),
	}
	i := &Instance{
		Metadata: Metadata{Id: "wasm-attr-test"},
		process:  lifecycle,
	}
	i.RecordPeakMemory(4 << 20)
	i.RecordPeakMemory(12 << 20)
	i.RecordPeakMemory(6 << 20)
	i.RecordHostAlloc(64 << 20)
	i.RecordHostAlloc(16 << 20)
	i.RecordABITransfer(1024)
	i.RecordABITransfer(8192)
	i.RecordSQLiteWrite(200)
	i.RecordSQLiteWrite(50)

	status := i.ProcessStatus()
	require.NotNil(t, status)
	require.Equal(t, ProcessSleeping, status.State)
	require.EqualValues(t, 12<<20, status.PeakBytes)
	require.EqualValues(t, 80<<20, status.HostActivity.HostAllocBytes)
	require.EqualValues(t, 1024+8192, status.HostActivity.ABITransferBytes)
	require.EqualValues(t, 8192, status.HostActivity.ABIPeakPayload)
	require.EqualValues(t, 250, status.HostActivity.SQLiteRowsWritten)
	require.EqualValues(t, 2, status.HostActivity.SQLiteExecCalls)
}
