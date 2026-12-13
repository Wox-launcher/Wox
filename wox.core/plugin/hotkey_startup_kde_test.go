package plugin

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
	"wox/setting/definition"
)

// Both the host load and the asynchronous Init must complete before the first bind.
func TestStartupHotkeysWaitForLastOwnerAndInit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := &Manager{}
		runtime := PLUGIN_RUNTIME_PYTHON
		first := Metadata{Id: "first", Runtime: string(runtime), SettingDefinitions: []definition.PluginSettingDefinitionItem{
			{Value: &definition.PluginSettingValueHotkey{Scope: definition.HotkeyScopeGlobal}},
		}}
		last := Metadata{Id: "last", Runtime: string(runtime), SettingDefinitions: []definition.PluginSettingDefinitionItem{
			{Value: &definition.PluginSettingValueTable{Columns: []definition.PluginSettingValueTableColumn{
				{Type: definition.PluginSettingValueTableColumnTypeHotkey, Scope: definition.HotkeyScopeGlobal},
			}}},
		}}
		unrelated := Metadata{Id: "other", Runtime: string(runtime)}
		id, loaded := m.lifecycle.trackStartupHotkeys(runtime, []Metadata{first, last, unrelated})
		if id != last.Id || loaded == nil {
			t.Fatalf("last hotkey owner = %q", id)
		}
		done := make(chan error, 1)
		go func() { done <- m.WaitForStartupHotkeys(t.Context()) }()
		synctest.Wait()
		if len(done) != 0 {
			t.Fatal("finished before host load")
		}
		instance := &Instance{Metadata: last, Host: &fakeHost{}}
		instance.beginInitCycle()
		other := &Instance{Metadata: unrelated, Host: &fakeHost{}}
		other.beginInitCycle()
		m.lifecycle.instances = []*Instance{instance, other}
		loaded()
		loaded()
		synctest.Wait()
		if len(done) != 0 {
			t.Fatal("finished before hotkey owner Init")
		}
		instance.finishInit(false, errors.New("init failed"))
		if err := <-done; err == nil {
			t.Fatal("failed Init allowed cleanup of saved shortcuts")
		}
	})
}

// A stalled host cannot keep the launcher's own hotkey waiting indefinitely.
func TestStartupHotkeysRespectDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := &Manager{}
		m.lifecycle.startupHotkeyLoads = []<-chan struct{}{make(chan struct{})}
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if err := m.WaitForStartupHotkeys(ctx); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("wait error = %v", err)
		}
	})
}

// Host startup and metadata discovery can fail before any instance is published.
func TestStartupHotkeysRejectIncompleteDiscovery(t *testing.T) {
	m := &Manager{}
	m.lifecycle.startupHotkeysIncomplete.Store(true)
	if err := m.WaitForStartupHotkeys(t.Context()); err == nil {
		t.Fatal("incomplete plugin discovery allowed shortcut removal")
	}
}
