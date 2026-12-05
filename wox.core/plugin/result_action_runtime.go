package plugin

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"

	"wox/common"
	"wox/common/icons"
	"wox/network"
	"wox/setting"
	"wox/util"
)

type registeredResultAction struct {
	manifest bool
	RegisterResultActionOption
	owner    *Instance
	tailIcon common.WoxImage
}

func (a *APIImpl) RegisterResultAction(ctx context.Context, option RegisterResultActionOption) RegisterResultActionResult {
	return GetPluginManager().RegisterResultAction(ctx, a.pluginInstance, option)
}

func (a *APIImpl) UnregisterResultAction(ctx context.Context, option UnregisterResultActionOption) UnregisterResultActionResult {
	return GetPluginManager().UnregisterResultAction(ctx, a.pluginInstance, option)
}

// RegisterResultAction atomically replaces the owner's descriptor and callback together.
func (m *Manager) RegisterResultAction(ctx context.Context, owner *Instance, option RegisterResultActionOption) RegisterResultActionResult {
	return m.lifecycle.registerResultAction(ctx, owner, option, false)
}

func (l *pluginLifecycle) registerResultAction(ctx context.Context, owner *Instance, option RegisterResultActionOption, manifest bool) RegisterResultActionResult {
	if !manifest && owner != nil && slices.ContainsFunc(owner.Metadata.ResultActions, func(a ManifestResultAction) bool { return a.Id == option.Action.Id }) {
		return RegisterResultActionResult{ErrMsg: "action ID is declared in manifest"}
	}
	if err := ValidateResultActionDescriptor(option.Action); err != nil {
		return RegisterResultActionResult{ErrMsg: err.Error()}
	}
	if option.Action.Type == "" {
		option.Action.Type = QueryResultActionTypeExecute
	}
	if option.Action.Type == QueryResultActionTypeForm && option.OnSubmit == nil || option.Action.Type == QueryResultActionTypeExecute && option.Handler == nil {
		return RegisterResultActionResult{ErrMsg: "result action callback is required"}
	}
	if owner == nil {
		return RegisterResultActionResult{ErrMsg: "missing plugin instance"}
	}
	// Go plugins retain their input slices and form field pointers. Snapshot the same wire
	// representation used by hosted plugins before publishing it to query goroutines.
	raw, err := json.Marshal(option.Action)
	if err != nil {
		return RegisterResultActionResult{ErrMsg: err.Error()}
	}
	var descriptor ResultActionDescriptor
	if err = json.Unmarshal(raw, &descriptor); err != nil {
		return RegisterResultActionResult{ErrMsg: err.Error()}
	}
	// Both images belong to the consumer and are identical for every matched row.
	tailIcon := pluginIdentityIcon(owner)
	convertActionImage(&tailIcon, owner, nil, ctx)
	if descriptor.Icon.IsEmpty() {
		descriptor.Icon = icons.Get(icons.ActionExecute)
	}
	convertActionImage(&descriptor.Icon, owner, nil, ctx)
	option.Action = descriptor
	owner.pluginToolsMu.RLock()
	defer owner.pluginToolsMu.RUnlock()
	if owner.pluginToolsStopping {
		return RegisterResultActionResult{ErrMsg: "plugin is unloading"}
	}
	reg := &registeredResultAction{manifest: manifest, RegisterResultActionOption: option, owner: owner, tailIcon: tailIcon}
	l.resultActions.Compute(owner, func(old []*registeredResultAction, _ bool) ([]*registeredResultAction, bool) {
		next := slices.Clone(old)
		for i, r := range next {
			if r.Action.Id == reg.Action.Id {
				next[i] = reg
				return next, true
			}
		}
		return append(next, reg), true
	})
	return RegisterResultActionResult{Success: true}
}

// UnregisterResultAction invalidates callbacks already displayed in cached result panels.
func (m *Manager) UnregisterResultAction(ctx context.Context, owner *Instance, option UnregisterResultActionOption) UnregisterResultActionResult {
	if !resultActionID.MatchString(option.Id) {
		return UnregisterResultActionResult{ErrMsg: "invalid result action id"}
	}
	m.lifecycle.resultActions.Compute(owner, func(old []*registeredResultAction, _ bool) ([]*registeredResultAction, bool) {
		next := slices.DeleteFunc(slices.Clone(old), func(r *registeredResultAction) bool { return !r.manifest && r.Action.Id == option.Id })
		return next, len(next) > 0
	})
	return UnregisterResultActionResult{Success: true}
}

func (m *Manager) HasRegisteredResultActions(pluginID string) bool {
	owner := m.getPluginInstance(pluginID)
	return owner != nil && m.lifecycle.resultActions != nil && m.lifecycle.resultActions.Exist(owner)
}

func actionInjectionAllowed(owner *Instance) bool {
	return !(network.IsOffline() && owner.Host != nil) && (owner.Setting == nil || owner.Setting.AllowActionInjection == nil || owner.Setting.AllowActionInjection.Get())
}

// appendInjectedActions matches descriptors in memory. Only invocation crosses a host boundary.
func (m *Manager) appendInjectedActions(ctx context.Context, source *Instance, query Query, result QueryResult) []QueryResultAction {
	registry := m.lifecycle.resultActions
	if registry == nil || registry.Len() == 0 || query.Type == QueryTypeSelection || source == nil {
		return result.Actions
	}
	type rankedAction struct {
		action        QueryResultAction
		pluginName    string
		local, global setting.InjectedActionUsage
	}
	settings := setting.CurrentWoxSetting()
	var matched []rankedAction
	sourceInfo := ResultActionSource{source.Metadata.Id, result.Title}
	// Snapshot immutable registration slices before touching plugin lifecycle locks.
	for _, registrations := range registry.FilterList(func(owner *Instance, _ []*registeredResultAction) bool {
		return !strings.EqualFold(owner.Metadata.Id, sourceInfo.PluginId)
	}) {
		owner := registrations[0].owner
		if pluginInstanceDisabled(owner) || !actionInjectionAllowed(owner) {
			continue
		}
		for _, reg := range registrations {
			if !reg.manifest && !owner.pluginToolsCallable() {
				continue
			}
			d := reg.Action
			payload, ok := matchResultAction(result.Payloads, sourceInfo.PluginId, d.Matcher)
			if !ok {
				continue
			}
			name := owner.GetName(ctx)
			id := "__injected:" + owner.Metadata.Id + ":" + d.Id
			// Plugin-provided action IDs are arbitrary. Preserve the native action on collision.
			for slices.ContainsFunc(result.Actions, func(a QueryResultAction) bool { return a.Id == id }) {
				id += ":"
			}
			action := QueryResultAction{
				Id:                     id,
				Name:                   d.Name,
				Type:                   d.Type,
				Icon:                   d.Icon,
				TailIcon:               reg.tailIcon,
				IsInjectedAction:       true,
				PreventHideAfterAction: d.PreventHideAfterAction,
				Form:                   slices.Clone(d.Form),
				SearchAliases:          slices.Clone(d.SearchAliases),
			}
			if !slices.Contains(action.SearchAliases, name) {
				action.SearchAliases = append(action.SearchAliases, name)
			}
			m.translateSingleResultAction(ctx, owner, &action)
			subject := ResultActionContext{payload, sourceInfo}
			if d.Type == QueryResultActionTypeForm {
				action.OnSubmit = func(c context.Context, f FormActionContext) { m.invokeResultAction(c, reg, subject, f.Values) }
			} else {
				action.Action = func(c context.Context, _ ActionContext) { m.invokeResultAction(c, reg, subject, nil) }
			}
			matched = append(matched, rankedAction{
				action: action, pluginName: name,
				local:  settings.InjectedActionUsageFor(sourceInfo.PluginId, owner.Metadata.Id, d.Id),
				global: settings.InjectedActionUsageFor("", owner.Metadata.Id, d.Id),
			})
		}
	}
	slices.SortFunc(matched, func(a, b rankedAction) int {
		return cmp.Or(
			cmp.Compare(b.local.UseCount, a.local.UseCount),
			cmp.Compare(b.local.LastUsed, a.local.LastUsed),
			cmp.Compare(b.global.UseCount, a.global.UseCount),
			cmp.Compare(b.global.LastUsed, a.global.LastUsed),
			cmp.Compare(a.pluginName, b.pluginName),
			cmp.Compare(a.action.Name, b.action.Name),
			cmp.Compare(a.action.Id, b.action.Id),
		)
	})
	for _, a := range matched {
		result.Actions = append(result.Actions, a.action)
	}
	return result.Actions
}

// invokeResultAction checks the live registration under the unload gate. Old panel rows
// cannot call a replacement callback using a subject that matched the previous descriptor.
func (m *Manager) invokeResultAction(ctx context.Context, reg *registeredResultAction, subject ResultActionContext, values map[string]string) {
	owner := reg.owner
	if reg.manifest {
		if !actionInjectionAllowed(owner) {
			return
		}
		done, err := m.lifecycle.useProcess(ctx, owner)
		if err != nil {
			return
		}
		defer done()
	}
	owner.pluginToolsMu.Lock()
	ready, err := owner.initStatus()
	regs, _ := m.lifecycle.resultActions.Load(owner)
	if owner.pluginToolsStopping || !ready || err != nil || pluginInstanceDisabled(owner) || !actionInjectionAllowed(owner) || !slices.Contains(regs, reg) {
		owner.pluginToolsMu.Unlock()
		return
	}
	c := util.WithSessionContext(util.NewTraceContextWith(util.GetContextTraceId(ctx)), util.GetContextSessionId(ctx))
	c, done := owner.trackPluginCallLocked(c)
	owner.pluginToolsMu.Unlock()
	defer done()
	subject.Payload = subject.Payload.clone()
	var transient []string
	if subject.Payload.Path != "" {
		transient = append(transient, subject.Payload.Path)
	}
	if len(subject.Payload.Paths) > 0 {
		transient = append(transient, subject.Payload.Paths...)
	}
	if len(transient) > 0 {
		c = WithTransientReadPaths(c, transient)
	}
	setting.CurrentWoxSetting().RecordInjectedActionUsage(c, subject.Source.PluginId, owner.Metadata.Id, reg.Action.Id)
	if reg.Action.Type == QueryResultActionTypeForm {
		reg.OnSubmit(c, ResultFormActionContext{subject.Payload, subject.Source, values})
	} else {
		reg.Handler(c, subject)
	}
}
