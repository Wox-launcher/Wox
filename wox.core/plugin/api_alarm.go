package plugin

import (
	"context"
	"fmt"
	"strings"
	"time"
)

const (
	maxAlarmsPerPlugin        = 64
	maxAlarmNameLength        = 128
	maxAlarmDataBytes         = 4096
	minPersistedAlarmPeriodMs = 30_000
	minEphemeralAlarmPeriodMs = 1_000
	minOneShotAlarmDelayMs    = 100
	missedAlarmThresholdMs    = 5_000
)

// PluginAlarm describes a scheduled or fired plugin alarm.
type PluginAlarm struct {
	Name        string `json:"Name"`
	ScheduledAt int64  `json:"ScheduledAt"`
	PeriodMs    int64  `json:"PeriodMs"`
	Data        string `json:"Data,omitempty"`
	Missed      bool   `json:"Missed,omitempty"`
}

// CreateAlarmOption configures a one-shot or repeating Core-managed plugin wake-up.
type CreateAlarmOption struct {
	Name       string `json:"Name"`
	WhenUnixMs int64  `json:"WhenUnixMs,omitempty"`
	DelayMs    int64  `json:"DelayMs,omitempty"`
	PeriodMs   int64  `json:"PeriodMs,omitempty"`
	Data       string `json:"Data,omitempty"`
	// PersistAcrossSessions defaults to true: nil/true persists in SQLite across restarts and wakes
	// idle on-demand plugins when due (min period 30s); false keeps an in-memory timer active only
	// while the plugin is running (min period 1s).
	PersistAcrossSessions *bool `json:"PersistAcrossSessions,omitempty"`
}

// CreateAlarmResult reports whether the alarm was scheduled.
type CreateAlarmResult struct {
	Success bool        `json:"Success"`
	Alarm   PluginAlarm `json:"Alarm"`
	ErrMsg  string      `json:"ErrMsg,omitempty"`
}

// ClearAlarmOption identifies an alarm to cancel by name.
type ClearAlarmOption struct {
	Name string `json:"Name"`
}

// ClearAlarmResult reports whether an alarm was removed.
type ClearAlarmResult struct {
	Success bool   `json:"Success"`
	Cleared bool   `json:"Cleared"`
	ErrMsg  string `json:"ErrMsg,omitempty"`
}

// ClearAllAlarmsOption clears every alarm owned by the calling plugin.
type ClearAllAlarmsOption struct{}

// ClearAllAlarmsResult reports how many alarms were removed.
type ClearAllAlarmsResult struct {
	Success bool   `json:"Success"`
	Cleared int    `json:"Cleared"`
	ErrMsg  string `json:"ErrMsg,omitempty"`
}

// GetAlarmOption identifies an alarm to inspect by name.
type GetAlarmOption struct {
	Name string `json:"Name"`
}

// GetAlarmResult returns a scheduled alarm when present.
type GetAlarmResult struct {
	Success bool         `json:"Success"`
	Found   bool         `json:"Found"`
	Alarm   *PluginAlarm `json:"Alarm,omitempty"`
	ErrMsg  string       `json:"ErrMsg,omitempty"`
}

// ListAlarmsOption lists all scheduled alarms owned by the calling plugin.
type ListAlarmsOption struct{}

// ListAlarmsResult returns all scheduled alarms owned by the calling plugin.
type ListAlarmsResult struct {
	Success bool          `json:"Success"`
	Alarms  []PluginAlarm `json:"Alarms"`
	ErrMsg  string        `json:"ErrMsg,omitempty"`
}

func validateAlarmName(name string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || len(trimmed) > maxAlarmNameLength {
		return "", fmt.Errorf("alarm name must be 1..%d characters", maxAlarmNameLength)
	}
	return trimmed, nil
}

func normalizeCreateAlarm(option CreateAlarmOption, now time.Time) (scheduledAt int64, periodMs int64, persist bool, name string, err error) {
	name, err = validateAlarmName(option.Name)
	if err != nil {
		return 0, 0, false, "", err
	}
	if len(option.Data) > maxAlarmDataBytes {
		return 0, 0, false, "", fmt.Errorf("alarm data exceeds %d bytes", maxAlarmDataBytes)
	}
	if option.WhenUnixMs > 0 && option.DelayMs > 0 {
		return 0, 0, false, "", fmt.Errorf("specify either WhenUnixMs or DelayMs, not both")
	}
	if option.DelayMs < 0 || option.PeriodMs < 0 {
		return 0, 0, false, "", fmt.Errorf("DelayMs and PeriodMs must be non-negative")
	}

	persist = option.PersistAcrossSessions == nil || *option.PersistAcrossSessions
	nowMs := now.UnixMilli()

	if option.PeriodMs > 0 {
		minPeriod := int64(minPersistedAlarmPeriodMs)
		if !persist {
			minPeriod = minEphemeralAlarmPeriodMs
		}
		if option.PeriodMs < minPeriod {
			return 0, 0, false, "", fmt.Errorf("PeriodMs must be at least %d ms", minPeriod)
		}
	}

	switch {
	case option.WhenUnixMs > 0:
		scheduledAt = option.WhenUnixMs
	case option.DelayMs > 0:
		delay := max(option.DelayMs, int64(minOneShotAlarmDelayMs))
		scheduledAt = nowMs + delay
	case option.PeriodMs > 0:
		scheduledAt = nowMs + option.PeriodMs
	default:
		return 0, 0, false, "", fmt.Errorf("alarm requires WhenUnixMs, DelayMs, or PeriodMs")
	}

	return scheduledAt, option.PeriodMs, persist, name, nil
}

func (a *APIImpl) alarmScheduler() (*pluginAlarmScheduler, string, error) {
	if a.pluginInstance == nil {
		return nil, "", fmt.Errorf("plugin instance is not initialized")
	}
	if !a.pluginInstance.HasCapability(PluginCapabilityAlarm) {
		return nil, "", fmt.Errorf("permission denied: alarm capability not declared")
	}
	return GetPluginManager().lifecycle.alarms, a.pluginInstance.Metadata.Id, nil
}

// CreateAlarm schedules (or replaces by name) a one-shot or repeating Core-managed wake-up for the plugin.
func (a *APIImpl) CreateAlarm(_ context.Context, option CreateAlarmOption) CreateAlarmResult {
	scheduler, pluginID, err := a.alarmScheduler()
	if err != nil {
		return CreateAlarmResult{ErrMsg: err.Error()}
	}
	alarm, createErr := scheduler.Create(pluginID, option)
	if createErr != nil {
		return CreateAlarmResult{ErrMsg: createErr.Error()}
	}
	return CreateAlarmResult{Success: true, Alarm: alarm}
}

// ClearAlarm cancels a scheduled alarm by name.
func (a *APIImpl) ClearAlarm(_ context.Context, option ClearAlarmOption) ClearAlarmResult {
	scheduler, pluginID, err := a.alarmScheduler()
	if err != nil {
		return ClearAlarmResult{ErrMsg: err.Error()}
	}
	cleared, clearErr := scheduler.Clear(pluginID, option.Name)
	if clearErr != nil {
		return ClearAlarmResult{ErrMsg: clearErr.Error()}
	}
	return ClearAlarmResult{Success: true, Cleared: cleared}
}

// ClearAllAlarms cancels all alarms owned by this plugin.
func (a *APIImpl) ClearAllAlarms(_ context.Context, _ ClearAllAlarmsOption) ClearAllAlarmsResult {
	scheduler, pluginID, err := a.alarmScheduler()
	if err != nil {
		return ClearAllAlarmsResult{ErrMsg: err.Error()}
	}
	cleared, clearErr := scheduler.ClearAll(pluginID)
	if clearErr != nil {
		return ClearAllAlarmsResult{ErrMsg: clearErr.Error()}
	}
	return ClearAllAlarmsResult{Success: true, Cleared: cleared}
}

// GetAlarm returns a scheduled alarm by name.
func (a *APIImpl) GetAlarm(_ context.Context, option GetAlarmOption) GetAlarmResult {
	scheduler, pluginID, err := a.alarmScheduler()
	if err != nil {
		return GetAlarmResult{ErrMsg: err.Error()}
	}
	alarm, found, getErr := scheduler.Get(pluginID, option.Name)
	if getErr != nil {
		return GetAlarmResult{ErrMsg: getErr.Error()}
	}
	if !found {
		return GetAlarmResult{Success: true, Found: false}
	}
	return GetAlarmResult{Success: true, Found: true, Alarm: &alarm}
}

// ListAlarms returns all scheduled alarms owned by this plugin.
func (a *APIImpl) ListAlarms(_ context.Context, _ ListAlarmsOption) ListAlarmsResult {
	scheduler, pluginID, err := a.alarmScheduler()
	if err != nil {
		return ListAlarmsResult{Alarms: []PluginAlarm{}, ErrMsg: err.Error()}
	}
	return ListAlarmsResult{Success: true, Alarms: scheduler.List(pluginID)}
}
