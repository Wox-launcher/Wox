package settingsrpc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sync/atomic"
	"time"
	"wox/common"
	"wox/i18n"
	"wox/internal/rpc"
	"wox/plugin"
	"wox/ui/contract"
	"wox/util"
)

// Client is used only by a settings-only App. No launcher sessions are created in the child.
type Client struct {
	SessionID string
	contract.QueryServices
	contract.WrappedServices
	contract.LifecycleServices
	peer      *rpc.Peer
	next      atomic.Uint64
	callbacks *util.HashMap[uint64, reflect.Value]
	widgets   *remoteWidgets
}

var _ contract.Services = (*Client)(nil)
var _ Services = (*Client)(nil)

// Keep field errors and backup state machine-readable across the process boundary.
type serviceReply[T any] struct {
	Values           []T
	Field, Message   string
	BackupInProgress bool
}

// LanguageBundle avoids sending the bundled dictionaries to a copy of the same executable.
func (c *Client) LanguageBundle(ctx context.Context, session string, code i18n.LangCode) (map[string]string, error) {
	if i18n.IsBundled(code) {
		return i18n.GetI18nManager().GetLangMap(ctx, code)
	}
	var result map[string]string
	err := c.call(ctx, "LanguageBundle", []any{session, code}, []any{&result})
	return result, err
}

type callback struct {
	ID   uint64
	Args []json.RawMessage
}

// NewClient installs reverse calls before the peer starts reading.
func NewClient(p *rpc.Peer) *Client {
	c := &Client{peer: p, callbacks: util.NewHashMap[uint64, reflect.Value]()}
	rpc.Bind(p, "progress", func(ctx context.Context, event callback) (any, error) {
		fn, ok := c.callbacks.Load(event.ID)
		if !ok {
			return nil, nil
		}
		args, err := decodeArgs(fn.Type(), event.Args)
		if err == nil {
			if results := fn.Call(args); len(results) == 1 {
				return results[0].Bool(), nil
			}
		}
		return nil, err
	})
	c.widgets = newRemoteWidgets(p)
	return c
}

func (c *Client) report(method string, err error) {
	util.GetLogger().Warn(context.Background(), fmt.Sprintf("settings RPC %s failed: %v", method, err))
}

// A subscription keeps its reverse callback until explicitly stopped or the connection closes.
func (c *Client) WatchDataBackup(ctx context.Context, session string, onChange func(bool, error)) func() {
	id := c.next.Add(1)
	c.callbacks.Store(id, reflect.ValueOf(onChange))
	if err := c.peer.Call(ctx, "WatchDataBackup", []any{session, id}, nil); err != nil {
		c.callbacks.Delete(id)
		c.report("WatchDataBackup", err)
	}
	return func() { c.callbacks.Delete(id); _ = c.peer.Notify(context.Background(), "unwatch", id) }
}

// WatchPluginSettingPage keeps the callback alive and acknowledges each installed document.
func (c *Client) WatchPluginSettingPage(ctx context.Context, session, pluginID, key string, publish func(plugin.SettingPageFrame) bool) func() {
	id := c.next.Add(1)
	c.callbacks.Store(id, reflect.ValueOf(publish))
	// Wait for registration before sending unwatch, even when navigation has already cancelled the visit.
	registration, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := c.peer.Call(registration, "WatchPluginSettingPage", []any{session, pluginID, key, id}, nil); err != nil {
		c.callbacks.Delete(id)
		c.report("WatchPluginSettingPage", err)
		publish(plugin.SettingPageFrame{Failed: true})
	}
	return func() { c.callbacks.Delete(id); _ = c.peer.Notify(context.Background(), "unwatch", id) }
}

// call replaces progress functions with scoped IDs. No function values enter the transport.
func (c *Client) call(ctx context.Context, method string, args, outs []any) error {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
	}
	for i, arg := range args {
		v := reflect.ValueOf(arg)
		if v.Kind() == reflect.Func {
			var id uint64
			if !v.IsNil() {
				id = c.next.Add(1)
				c.callbacks.Store(id, v)
				defer c.callbacks.Delete(id)
			}
			args[i] = id
		} else {
			args[i] = wireValue(arg)
		}
	}
	var reply serviceReply[json.RawMessage]
	if err := c.peer.Call(ctx, method, args, &reply); err != nil {
		return err
	}
	if reply.BackupInProgress {
		return contract.ErrBackupInProgress
	}
	if reply.Field != "" {
		return &contract.PluginSettingUpdateError{Key: reply.Field, Err: errors.New(reply.Message)}
	}
	values := reply.Values
	if len(values) != len(outs) {
		return fmt.Errorf("%s: invalid reply count", method)
	}
	for i, out := range outs {
		if err := decodeValue(values[i], out); err != nil {
			return fmt.Errorf("%s: %w", method, err)
		}
	}
	return nil
}

// ServeCore exposes only methods in Services, never arbitrary methods of the concrete Core.
func ServeCore(p *rpc.Peer, core Services) {
	watches := util.NewHashMap[uint64, func()]()
	rpc.Bind(p, "unwatch", func(_ context.Context, id uint64) (any, error) {
		if stop, ok := watches.LoadAndDelete(id); ok {
			stop()
		}
		return nil, nil
	})
	go func() {
		<-p.Done()
		for _, id := range watches.Keys() {
			if stop, ok := watches.LoadAndDelete(id); ok {
				stop()
			}
		}
	}()
	api := reflect.TypeFor[Services]()
	for i := 0; i < api.NumMethod(); i++ {
		method := api.Method(i)
		fn := reflect.ValueOf(core).MethodByName(method.Name)
		rpc.Bind(p, method.Name, func(ctx context.Context, raw []json.RawMessage) (any, error) {
			t := method.Type
			args := make([]reflect.Value, t.NumIn())
			var watchID uint64
			for j := range args {
				typ := t.In(j)
				if typ == reflect.TypeFor[context.Context]() {
					args[j] = reflect.ValueOf(ctx)
					continue
				}
				if len(raw) == 0 {
					return nil, errors.New("missing argument")
				}
				value := raw[0]
				raw = raw[1:]
				if typ.Kind() == reflect.Func {
					var id uint64
					if err := json.Unmarshal(value, &id); err != nil {
						return nil, err
					}
					watchID = id
					args[j] = reverseCallback(p, typ, id)
					continue
				}
				v := reflect.New(typ)
				if err := decodeValue(value, v.Interface()); err != nil {
					return nil, err
				}
				args[j] = v.Elem()
			}
			if len(raw) > 0 {
				return nil, errors.New("extra arguments")
			}
			var out []any
			for _, v := range fn.Call(args) {
				if v.Type() == reflect.TypeFor[error]() {
					if !v.IsNil() {
						err := v.Interface().(error)
						var field *contract.PluginSettingUpdateError
						if errors.As(err, &field) {
							return serviceReply[any]{Field: field.Key, Message: field.Error()}, nil
						}
						if errors.Is(err, contract.ErrBackupInProgress) {
							return serviceReply[any]{BackupInProgress: true}, nil
						}
						return nil, err
					}
				} else if v.Kind() == reflect.Func {
					watches.Store(watchID, v.Interface().(func()))
					select {
					case <-p.Done():
						if stop, ok := watches.LoadAndDelete(watchID); ok {
							stop()
						}
					default:
					}
				} else {
					out = append(out, wireValue(v.Interface()))
				}
			}
			return serviceReply[any]{Values: out}, nil
		})
	}
	if provider, ok := core.(contract.WidgetServices); ok {
		serveWidgets(p, provider.Widgets())
	}
}

// Wait for callback delivery so the last update cannot be overtaken by the final reply.
func reverseCallback(p *rpc.Peer, t reflect.Type, id uint64) reflect.Value {
	if id == 0 {
		return reflect.Zero(t)
	}
	return reflect.MakeFunc(t, func(args []reflect.Value) []reflect.Value {
		var result []reflect.Value
		if t.NumOut() == 1 {
			result = []reflect.Value{reflect.ValueOf(false)}
		}
		event := callback{ID: id}
		for _, v := range args {
			arg := v.Interface()
			if e, ok := arg.(error); ok {
				arg = e.Error()
			}
			data, err := json.Marshal(arg)
			if err != nil {
				return result
			}
			event.Args = append(event.Args, data)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if len(result) == 1 {
			var accepted bool
			if p.Call(ctx, "progress", event, &accepted) == nil {
				result[0] = reflect.ValueOf(accepted)
			}
			return result
		}
		_ = p.Call(ctx, "progress", event, nil)
		return nil
	})
}

// decodeArgs restores the error parameter of backup status updates.
func decodeArgs(t reflect.Type, raw []json.RawMessage) ([]reflect.Value, error) {
	if t.NumIn() != len(raw) {
		return nil, errors.New("invalid callback arity")
	}
	args := make([]reflect.Value, len(raw))
	for i, data := range raw {
		v := reflect.New(t.In(i))
		if t.In(i) == reflect.TypeFor[error]() {
			var message string
			if err := json.Unmarshal(data, &message); err != nil {
				return nil, err
			}
			if message != "" {
				v.Elem().Set(reflect.ValueOf(errors.New(message)))
			}
		} else if err := json.Unmarshal(data, v.Interface()); err != nil {
			return nil, err
		}
		args[i] = v.Elem()
	}
	return args, nil
}

// The public theme document intentionally omits package files and installation state.
type themeDocument struct {
	Document          *common.Theme                `json:",omitempty"`
	Summary           *common.ThemeCatalogSnapshot `json:",omitempty"`
	Assets            map[string][]byte
	Installed, System bool
}
type catalogRow struct {
	Theme      themeDocument
	Manifest   common.StoreThemeManifest
	Upgradable bool
}

// Summaries omit the authored styles required by the public theme codec.
func document(t common.Theme) themeDocument {
	if summary := t.CatalogSnapshot(); summary != nil {
		return themeDocument{Summary: summary}
	}
	return themeDocument{Document: &t, Assets: t.AssetFiles, Installed: t.IsInstalled, System: t.IsSystem}
}

// Restore the summary marker so selecting a row triggers a full preview load.
func (t themeDocument) theme() common.Theme {
	if t.Summary != nil {
		return t.Summary.Theme()
	}
	var v common.Theme
	if t.Document != nil {
		v = *t.Document
	}
	v.AssetFiles, v.IsInstalled, v.IsSystem = t.Assets, t.Installed, t.System
	return v
}

// wireValue keeps the public theme JSON schema independent of the private transport.
func wireValue(value any) any {
	switch v := value.(type) {
	case common.Theme:
		return document(v)
	case []contract.ThemeCatalogItem:
		rows := make([]catalogRow, len(v))
		for i, item := range v {
			rows[i] = catalogRow{document(item.Theme), item.Manifest, item.IsUpgradable}
		}
		return rows
	}
	return value
}

// decodeValue reverses wireValue for both service inputs and outputs.
func decodeValue(raw json.RawMessage, out any) error {
	switch v := out.(type) {
	case *common.Theme:
		var doc themeDocument
		if err := json.Unmarshal(raw, &doc); err != nil {
			return err
		}
		*v = doc.theme()
	case *[]contract.ThemeCatalogItem:
		var rows []catalogRow
		if err := json.Unmarshal(raw, &rows); err != nil {
			return err
		}
		for _, row := range rows {
			*v = append(*v, contract.ThemeCatalogItem{Theme: row.Theme.theme(), Manifest: row.Manifest, IsUpgradable: row.Upgradable})
		}
	default:
		return json.Unmarshal(raw, out)
	}
	return nil
}
