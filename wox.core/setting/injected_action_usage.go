package setting

import (
	"context"
	"time"

	"wox/util"
)

// InjectedActionUsage is local ranking data. Keys contain plugin/action identifiers only.
type InjectedActionUsage struct {
	UseCount uint64
	LastUsed int64
}

// InjectedActionUsageFor reads the global counter when the source is empty.
func (settings *WoxSetting) InjectedActionUsageFor(source, target, action string) InjectedActionUsage {
	if settings == nil || settings.InjectedActionUsages == nil {
		return InjectedActionUsage{}
	}
	usage, _ := settings.InjectedActionUsages.Get().Load(source + "|" + target + "|" + action)
	return usage
}

// RecordInjectedActionUsage updates the source-specific and global counters on user invocation.
func (settings *WoxSetting) RecordInjectedActionUsage(ctx context.Context, source, target, action string) {
	if settings == nil || settings.InjectedActionUsages == nil {
		return
	}
	usages := settings.InjectedActionUsages.Get()
	now := time.Now().UnixMilli()
	for _, scope := range []string{source, ""} {
		usages.Compute(scope+"|"+target+"|"+action, func(u InjectedActionUsage, _ bool) (InjectedActionUsage, bool) {
			u.UseCount++
			u.LastUsed = max(u.LastUsed, now)
			return u, true
		})
	}
	if err := settings.InjectedActionUsages.Set(usages); err != nil {
		util.GetLogger().Warn(ctx, "failed to persist result action usage: "+err.Error())
	}
}
