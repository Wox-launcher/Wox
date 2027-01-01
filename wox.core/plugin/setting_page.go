package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"
	"wox/setting/definition"
	"wox/util"

	"github.com/google/uuid"
)

// A registration lives for one plugin initialization. Each open owns a new document.
type RegisterSettingPageOption struct {
	Key    string
	OnOpen func(context.Context, OpenSettingPageOption) OpenSettingPageResult
}

type RegisterSettingPageResult struct {
	Success bool
	ErrMsg  string
}

type UnregisterSettingPageOption struct{ Key string }

type UnregisterSettingPageResult struct {
	Success bool
	ErrMsg  string
}

type OpenSettingPageOption struct{ Key, DocumentID string }

// OnEvent receives ready after the first tree is installed. Dispose detaches UI subscriptions.
type OpenSettingPageResult struct {
	Data      string
	ErrMsg    string
	OnEvent   func(context.Context, SettingPageEvent) error
	OnDispose func(context.Context)
}

type UpdateSettingPageOption struct {
	DocumentID string
	Sequence   uint64
	Data       string
}

type UpdateSettingPageResult struct {
	Success bool
	ErrMsg  string
}

type SettingPageEventType string

const (
	SettingPageReady SettingPageEventType = "ready"
	SettingPageInput SettingPageEventType = "input"
)

type SettingPageEvent struct {
	DocumentID string
	Sequence   uint64
	Type       SettingPageEventType
	Handler    string
	Args       json.RawMessage
	Key        string
}

// SettingPageFrame is acknowledged only after the settings renderer accepts its tree.
type SettingPageFrame struct {
	DocumentID string
	Sequence   uint64
	Data       string
	Failed     bool
}

// The registry belongs to one interpreter generation, independent of the settings process.
type settingPageRegistry struct {
	factories *util.HashMap[string, *RegisterSettingPageOption]
	documents *util.HashMap[string, *settingPageDocument]
}

// publishMu serializes tree installation. Event dispatch must never hold it across a plugin call.
type settingPageDocument struct {
	owner     string
	factory   *RegisterSettingPageOption
	ctx       context.Context
	cancel    context.CancelFunc
	publish   func(SettingPageFrame) bool
	publishMu sync.Mutex
	sequence  uint64
	events    chan SettingPageEvent
}

// RegisterSettingPage only accepts keys declared by this plugin.
func (a *APIImpl) RegisterSettingPage(_ context.Context, option RegisterSettingPageOption) RegisterSettingPageResult {
	i := a.pluginInstance
	for _, item := range i.Metadata.SettingDefinitions {
		if item.Type != definition.PluginSettingDefinitionTypeWoxView || item.Value.GetKey() != option.Key {
			continue
		}
		if option.OnOpen == nil {
			return RegisterSettingPageResult{ErrMsg: "missing page factory"}
		}
		i.callbacksMu.Lock()
		defer i.callbacksMu.Unlock()
		if i.settingPages == nil {
			i.settingPages = &settingPageRegistry{util.NewHashMap[string, *RegisterSettingPageOption](), util.NewHashMap[string, *settingPageDocument]()}
		}
		if _, loaded := i.settingPages.factories.LoadOrStore(option.Key, &option); loaded {
			return RegisterSettingPageResult{ErrMsg: "setting page already registered"}
		}
		return RegisterSettingPageResult{Success: true}
	}
	return RegisterSettingPageResult{ErrMsg: "undeclared setting page"}
}

// UnregisterSettingPage revokes only documents created by the removed factory.
func (a *APIImpl) UnregisterSettingPage(_ context.Context, option UnregisterSettingPageOption) UnregisterSettingPageResult {
	r := a.pluginInstance.Callbacks().settingPages
	if r != nil {
		if factory, ok := r.factories.LoadAndDelete(option.Key); ok {
			r.close(factory)
			return UnregisterSettingPageResult{Success: true}
		}
	}
	return UnregisterSettingPageResult{ErrMsg: "unknown setting page"}
}

// close also runs on guest replacement, before a new module can reuse callback IDs.
func (r *settingPageRegistry) close(factory *RegisterSettingPageOption) {
	if r == nil {
		return
	}
	if factory == nil {
		r.factories.Clear()
	}
	for _, id := range r.documents.Keys() {
		if d, ok := r.documents.Load(id); ok && (factory == nil || d.factory == factory) {
			d.cancel()
		}
	}
}

// UpdateSettingPage acknowledges the version accepted by the active settings window.
func (a *APIImpl) UpdateSettingPage(_ context.Context, option UpdateSettingPageOption) UpdateSettingPageResult {
	if r := a.pluginInstance.Callbacks().settingPages; r != nil {
		if d, ok := r.documents.Load(option.DocumentID); ok && d.install(option) {
			return UpdateSettingPageResult{Success: true}
		}
	}
	return UpdateSettingPageResult{ErrMsg: "setting page update rejected"}
}

// install commits the sequence only once the renderer accepts the complete tree.
func (d *settingPageDocument) install(o UpdateSettingPageOption) bool {
	d.publishMu.Lock()
	defer d.publishMu.Unlock()
	if d.ctx.Err() != nil || o.Sequence <= d.sequence || o.Data == "" {
		return false
	}
	if !d.publish(SettingPageFrame{DocumentID: o.DocumentID, Sequence: o.Sequence, Data: o.Data}) {
		d.cancel()
		return false
	}
	d.sequence = o.Sequence
	return true
}

// WatchSettingPage returns promptly so leaving during plugin startup cancels the open as well.
func (m *Manager) WatchSettingPage(ctx context.Context, session, pluginID, key string, publish func(SettingPageFrame) bool) func() {
	ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	util.Go(ctx, "watch plugin setting page", func() {
		defer cancel()
		defer func() {
			if ctx.Err() == nil {
				publish(SettingPageFrame{Failed: true})
			}
		}()
		i := m.GetPluginInstanceById(pluginID)
		if i == nil || pluginInstanceDisabled(i) {
			return
		}
		release, err := m.lifecycle.useSelectedSurfaceProcess(ctx, i)
		if err != nil {
			return
		}
		defer release()
		if ctx.Err() != nil {
			return
		}
		r := i.Callbacks().settingPages
		if r == nil {
			return
		}
		factory, ok := r.factories.Load(key)
		if !ok {
			return
		}
		id := uuid.NewString()
		life, end := context.WithCancel(ctx)
		defer end()
		d := &settingPageDocument{owner: session, ctx: life, cancel: end, factory: factory, publish: publish, events: make(chan SettingPageEvent, 64)}
		r.documents.Store(id, d)
		defer r.documents.Delete(id)
		if current, _ := r.factories.Load(key); current != factory {
			return
		}
		page := factory.OnOpen(life, OpenSettingPageOption{Key: key, DocumentID: id})
		if page.OnDispose != nil {
			defer func() {
				cleanup, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
				defer stop()
				page.OnDispose(cleanup)
			}()
		}
		if page.ErrMsg != "" || !d.install(UpdateSettingPageOption{DocumentID: id, Sequence: 1, Data: page.Data}) {
			return
		}
		if page.OnEvent == nil {
			<-life.Done()
			return
		}
		if err := page.OnEvent(life, SettingPageEvent{DocumentID: id, Sequence: 1, Type: SettingPageReady}); err != nil {
			return
		}
		for {
			select {
			case <-life.Done():
				return
			case event := <-d.events:
				// A previous event may have installed another tree while this input waited.
				d.publishMu.Lock()
				current := event.Sequence == d.sequence && life.Err() == nil
				d.publishMu.Unlock()
				if current && page.OnEvent(life, event) != nil {
					return
				}
			}
		}
	})
	return cancel
}

// DispatchSettingPageEvent queues input behind ready without waiting on plugin code.
func (m *Manager) DispatchSettingPageEvent(session, pluginID string, event SettingPageEvent) error {
	i := m.GetPluginInstanceById(pluginID)
	if i == nil || event.Type != SettingPageInput || event.Handler == "" {
		return errors.New("invalid setting page input")
	}
	r := i.Callbacks().settingPages
	if r == nil {
		return errors.New("setting page unavailable")
	}
	d, ok := r.documents.Load(event.DocumentID)
	if !ok || d.owner != session {
		return errors.New("setting page expired")
	}
	d.publishMu.Lock()
	defer d.publishMu.Unlock()
	if event.Sequence != d.sequence || d.ctx.Err() != nil {
		return errors.New("stale setting page event")
	}
	select {
	case d.events <- event:
		return nil
	default:
		return errors.New("setting page input queue full")
	}
}

// RemoteSettingPage shares the document protocol across IPC and embedded runtimes.
// Only the input method is eligible for interactive permissions and task leases.
func RemoteSettingPage(key string, call func(context.Context, string, any) (json.RawMessage, error)) RegisterSettingPageOption {
	return RegisterSettingPageOption{Key: key, OnOpen: func(ctx context.Context, option OpenSettingPageOption) OpenSettingPageResult {
		raw, err := call(ctx, "openSettingPage", option)
		page := OpenSettingPageResult{OnDispose: func(ctx context.Context) { _, _ = call(ctx, "releaseSettingPage", option) }}
		var result struct{ Data string }
		if err != nil || json.Unmarshal(raw, &result) != nil || result.Data == "" {
			page.ErrMsg = "failed to open setting page"
			return page
		}
		page.Data = result.Data
		page.OnEvent = func(ctx context.Context, event SettingPageEvent) error {
			if event.Type == SettingPageReady {
				_, err := call(ctx, "settingPageReady", event)
				return err
			}
			_, err := call(ctx, "settingPageEvent", event)
			return err
		}
		return page
	}}
}
