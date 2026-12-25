package settingsrpc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"
	"wox/common/widget"
	"wox/internal/rpc"
	"wox/plugin"
	"wox/ui/contract"
)

// Settings subscribes to preview updates only. Desktop and launcher observers remain in Core.
type remoteWidgets struct {
	peer    *rpc.Peer
	mu      sync.Mutex
	preview func()
}
type edit[T any] struct{ Before, After T }
type refresh struct {
	Reason widget.Reason
	ID     string
}
type action struct{ ID, Action string }

// Recheck the snapshot inside Core's edit transaction to avoid overwriting concurrent changes.
func commit[T any](change edit[T], apply func(func(*T) error) error) error {
	before, err := json.Marshal(change.Before)
	if err != nil {
		return err
	}
	return apply(func(current *T) error {
		data, err := json.Marshal(current)
		if err != nil {
			return err
		}
		if !bytes.Equal(data, before) {
			return errors.New("widget layout changed during edit")
		}
		*current = change.After
		return nil
	})
}

// serveWidgets keeps persistence, provider calls and validation on the launcher side.
func serveWidgets(p *rpc.Peer, w contract.Widgets) {
	rpc.Bind(p, "widgets.layout", func(context.Context, bool) (any, error) { return w.Layout(), nil })
	rpc.Bind(p, "widgets.desktop", func(context.Context, bool) (any, error) { return w.DesktopLayout(), nil })
	rpc.Bind(p, "widgets.catalog", func(ctx context.Context, _ bool) (any, error) {
		items := w.Catalog(ctx)
		for i := range items {
			items[i].PluginSettingsAction = nil
		}
		return items, nil
	})
	rpc.Bind(p, "widgets.failed", func(_ context.Context, id string) (any, error) { return w.Failed(id), nil })
	rpc.Bind(p, "widgets.error", func(_ context.Context, id string) (any, error) { return w.LastError(id), nil })
	rpc.Bind(p, "widgets.edit", func(_ context.Context, v edit[widget.Layout]) (any, error) { return nil, commit(v, w.Edit) })
	rpc.Bind(p, "widgets.editDesktop", func(_ context.Context, v edit[widget.DesktopLayout]) (any, error) {
		return nil, commit(v, w.EditDesktop)
	})
	rpc.Bind(p, "widgets.refresh", func(_ context.Context, v refresh) (any, error) { w.Refresh(v.Reason, v.ID); return nil, nil })
	rpc.Bind(p, "widgets.action", func(ctx context.Context, v action) (any, error) { return nil, w.RunAction(ctx, v.ID, v.Action) })
	rpc.Bind(p, "widgets.observe", func(_ context.Context, enabled bool) (any, error) {
		if enabled {
			w.ObservePreview(func() { _ = p.Notify(context.Background(), "widgets.changed", true) })
		} else {
			w.ObservePreview(nil)
		}
		return nil, nil
	})
}

func (c *Client) Widgets() contract.Widgets { return c.widgets }

// newRemoteWidgets delivers invalidations outside the lock, as callbacks can read the layout.
func newRemoteWidgets(p *rpc.Peer) *remoteWidgets {
	w := &remoteWidgets{peer: p}
	rpc.Bind(p, "widgets.changed", func(context.Context, bool) (any, error) {
		w.mu.Lock()
		fn := w.preview
		w.mu.Unlock()
		if fn != nil {
			fn()
		}
		return nil, nil
	})
	return w
}

func (w *remoteWidgets) call(name string, in, out any) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return w.peer.Call(ctx, "widgets."+name, in, out)
}
func (w *remoteWidgets) Layout() (v widget.Layout) { _ = w.call("layout", true, &v); return }
func (w *remoteWidgets) DesktopLayout() (v widget.DesktopLayout) {
	_ = w.call("desktop", true, &v)
	return
}
func (w *remoteWidgets) Catalog(ctx context.Context) (v []plugin.WidgetCandidate) {
	_ = w.peer.Call(ctx, "widgets.catalog", true, &v)
	return
}
func (w *remoteWidgets) Failed(id string) (v bool)      { _ = w.call("failed", id, &v); return }
func (w *remoteWidgets) LastError(id string) (v string) { _ = w.call("error", id, &v); return }
func (w *remoteWidgets) Refresh(r widget.Reason, id string) {
	_ = w.call("refresh", refresh{r, id}, nil)
}
func (w *remoteWidgets) RunAction(ctx context.Context, id, key string) error {
	return w.peer.Call(ctx, "widgets.action", action{id, key}, nil)
}
func (w *remoteWidgets) Observe(bool, func())  {}
func (w *remoteWidgets) ObserveDesktop(func()) {}
func (w *remoteWidgets) ObservePreview(fn func()) {
	w.mu.Lock()
	w.preview = fn
	w.mu.Unlock()
	_ = w.call("observe", fn != nil, nil)
}

// Run UI closures on local copies, without holding a Core lock across the IPC boundary.
func editLayout[T any](w *remoteWidgets, read, write string, fn func(*T) error) error {
	var change edit[T]
	var raw json.RawMessage
	if err := w.call(read, true, &raw); err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &change.Before); err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &change.After); err != nil {
		return err
	}
	if err := fn(&change.After); err != nil {
		return err
	}
	return w.call(write, change, nil)
}
func (w *remoteWidgets) Edit(fn func(*widget.Layout) error) error {
	return editLayout(w, "layout", "edit", fn)
}
func (w *remoteWidgets) EditDesktop(fn func(*widget.DesktopLayout) error) error {
	return editLayout(w, "desktop", "editDesktop", fn)
}
