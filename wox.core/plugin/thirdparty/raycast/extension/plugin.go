package extension

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"

	"wox/cloudsync"
	"wox/common"
	"wox/common/icons"
	"wox/i18n"
	"wox/plugin"
	"wox/setting/definition"
	"wox/util"
	"wox/util/hotkey"
	"wox/util/permission"
)

// extensionPlugin exposes command discovery through ordinary Wox results and retains one command per window.
type extensionPlugin struct {
	mu          sync.Mutex
	queryMu     sync.Mutex
	storageMu   sync.Mutex
	supportPath string
	descriptor  Descriptor
	node        string
	bundle      string
	api         plugin.API
	credentials cloudsync.KeyringStore
	sessions    map[string]*commandSession
	closed      bool
}

func (p *extensionPlugin) Init(ctx context.Context, params plugin.InitParams) {
	p.api = params.API
	p.credentials = cloudsync.NewOSKeyringStore("Wox.Raycast.OAuth")
	p.api.OnDeepLink(ctx, p.stageDeepLink)
	p.api.OnUnload(ctx, func(context.Context) { p.closeAll() })
	p.api.OnSettingChanged(ctx, func(_ context.Context, key, _ string) {
		if !strings.HasPrefix(key, "preference:") && !strings.HasPrefix(key, "command:") {
			return
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		for key, s := range p.sessions {
			if s.command.Mode == ModeView {
				s.close()
				delete(p.sessions, key)
			}
		}
	})
	p.api.OnLeavePluginQuery(ctx, func(ctx context.Context) {
		p.mu.Lock()
		s := p.sessions[util.GetContextSessionId(ctx)]
		if s != nil {
			s.mu.Lock()
			matches := s.query.Id == util.GetContextQueryId(ctx)
			// Browser focus can hide the launcher while the extension is waiting for a code.
			if matches && s.oauth != nil && s.oauth.waiting {
				matches = false
			}
			// A paste hides Wox before its completion callback can update LocalStorage.
			if matches && s.dismissing {
				s.detached = true
				delete(p.sessions, util.GetContextSessionId(ctx))
				p.sessions[s.prefix] = s
				matches = false
			}
			s.mu.Unlock()
			// A delayed leave callback must not kill a new command opened in the same window.
			if matches {
				delete(p.sessions, util.GetContextSessionId(ctx))
				s.close()
			}
		}
		p.mu.Unlock()
	})
}

func (p *extensionPlugin) closeAll() {
	p.mu.Lock()
	p.closed = true
	sessions := p.sessions
	p.sessions = map[string]*commandSession{}
	p.mu.Unlock()
	for _, s := range sessions {
		s.close()
	}
	// Windows keeps the command's working directory locked until Node exits.
	// Uninstall/replacement may remove that directory immediately after this callback.
	for _, s := range sessions {
		select {
		case <-s.done:
		case <-time.After(2 * time.Second):
			util.GetLogger().Warn(s.logCtx, "Raycast command did not exit after termination")
		}
	}
}

// Query reuses the running React state when only search or refinement values changed.
func (p *extensionPlugin) Query(ctx context.Context, query plugin.Query) plugin.QueryResponse {
	p.queryMu.Lock()
	defer p.queryMu.Unlock()
	if ctx.Err() != nil {
		return plugin.QueryResponse{}
	}
	// A caller may reuse its maps for the next activation while this session is still alive.
	query.ContextData = maps.Clone(query.ContextData)
	query.Refinements = maps.Clone(query.Refinements)
	p.mu.Lock()
	previous := p.sessions[query.SessionId]
	p.mu.Unlock()
	if previous != nil {
		p.cancelConfirmation(previous)
	}
	// Resolve the implicit command only inside this plugin's query, leaving search untouched.
	if len(p.descriptor.Commands) == 1 && query.Command == "" && query.TriggerKeyword != "" && query.TriggerKeyword != "*" {
		query.Command = p.descriptor.Commands[0].Name
	}
	commandName := query.Command
	var command *Command
	for index := range p.descriptor.Commands {
		if p.descriptor.Commands[index].Name == commandName {
			command = &p.descriptor.Commands[index]
			break
		}
	}
	waitingForArguments := command != nil && ((command.needsSearchInput(query.Search) && query.ContextData["raycast.arguments"] == "") ||
		(len(command.Arguments) > 0 && !command.usesSearchArgument() && !command.hasOptionalSearchMode() && query.ContextData["raycast.arguments"] == ""))
	if command == nil || command.Mode == ModeNoView || waitingForArguments {
		p.mu.Lock()
		if s := p.sessions[query.SessionId]; s != nil {
			delete(p.sessions, query.SessionId)
			s.close()
		}
		p.mu.Unlock()
		if command != nil {
			if _, err := p.preferenceValues(ctx, *command); err != nil {
				return p.configurationResult(ctx, err)
			}
		}
		return p.commands(ctx, query)
	}
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return plugin.QueryResponse{}
	}
	s := p.sessions[query.SessionId]
	fresh := s == nil || s.command.Name != commandName
	if s != nil {
		s.mu.Lock()
		fresh = fresh || s.closed
		for _, key := range []string{"raycast.activation", "raycast.arguments", "raycast.context", "raycast.launchType", "raycast.fallback"} {
			if s.query.ContextData[key] != query.ContextData[key] {
				fresh = true
				break
			}
		}
		s.mu.Unlock()
	}
	var params map[string]any
	if fresh {
		p.mu.Unlock()
		var configErr error
		params, configErr = p.launchConfig(ctx, query, *command)
		if configErr != nil {
			if s != nil {
				s.close()
			}
			return p.configurationResult(ctx, configErr)
		}
		p.mu.Lock()
		if p.closed {
			p.mu.Unlock()
			return plugin.QueryResponse{}
		}
		if s != nil {
			s.close()
		}
		var err error
		s, err = p.startSession(ctx, query, *command)
		if err != nil {
			p.mu.Unlock()
			return p.failure(query, err)
		}
		p.sessions[query.SessionId] = s
	}
	s.mu.Lock()
	s.query, s.ctx = query, context.WithoutCancel(ctx)
	s.revision++
	revision := s.revision
	s.mu.Unlock()
	p.mu.Unlock()
	var err error
	if fresh {
		params["revision"] = revision
		_, err = s.call(ctx, "launch", params)
	} else {
		_, err = s.call(ctx, "query", map[string]any{"revision": revision, "search": query.Search, "refinements": query.Refinements})
	}
	if err == nil {
		err = s.waitForResults(ctx)
	}
	if err != nil {
		if ctx.Err() != nil {
			return plugin.QueryResponse{}
		}
		s.mu.Lock()
		s.errorText = err.Error()
		s.mu.Unlock()
		return p.failure(query, err)
	}
	s.mu.Lock()
	login := s.login
	response := s.response
	if s.loading && len(response.Results) == 0 {
		response.EmptyState = &plugin.QueryEmptyState{Title: i18n.GetI18nManager().TranslateWox(ctx, "plugin_raycast_loading")}
	}
	s.published, _ = json.Marshal(response)
	s.publishedControls = s.controls
	if s.controls.Page != 0 && s.controls.Search != query.Search {
		s.publishedControls.Search = query.Search
		s.scheduleLocked()
	}
	errorText := s.errorText
	s.mu.Unlock()
	if login != nil {
		return s.loginPage(ctx, query, login)
	}
	if errorText != "" {
		return p.failure(query, fmt.Errorf("%s", errorText))
	}
	return p.bind(s, response)
}

// A user-initiated restart creates a new view. Never replay the failed action.
func (p *extensionPlugin) failure(query plugin.Query, err error) plugin.QueryResponse {
	retry := plugin.QueryResultAction{Name: "i18n:plugin_raycast_retry", Id: "retry", PreventHideAfterAction: true, Icon: icons.Get(icons.ActionExecute)}
	retry.Action = func(ctx context.Context, _ plugin.ActionContext) {
		p.restart(ctx, query)
	}
	actions := []plugin.QueryResultAction{retry}
	if util.IsMacOS() && (isAccessDenied(err.Error()) || strings.Contains(strings.ToLower(err.Error()), "database does not exist")) {
		// A protected store may also be absent. Keep the actual error and offer privacy settings without assuming a denial.
		actions = append(actions, privacyAction())
	}
	return plugin.NewQueryResponse([]plugin.QueryResult{{Title: "i18n:plugin_raycast_failed", SubTitle: err.Error(), Actions: actions, Icon: p.descriptor.Metadata.GetIconOrDefault(p.descriptor.Metadata.Directory, icons.Get(icons.PluginInstaller))}})
}

// restart preserves the original arguments but never reuses the old command process.
func (p *extensionPlugin) restart(ctx context.Context, query plugin.Query) {
	data := maps.Clone(query.ContextData)
	if data == nil {
		data = common.ContextData{}
	}
	data["raycast.activation"] = util.GetContextTraceId(util.NewTraceContext())
	p.api.ChangeQuery(ctx, common.PlainQuery{QueryType: plugin.QueryTypeInput, QueryText: p.commandQuery(query, query.Command) + query.Search, QueryRefinements: query.Refinements, ContextData: data})
}

// commandQuery omits a sole command while retaining explicit command routing for multi-command plugins.
func (p *extensionPlugin) commandQuery(query plugin.Query, command string) string {
	keyword := query.TriggerKeyword
	if keyword == "" || keyword == "*" {
		keyword = p.descriptor.Manifest.Name
		if instance := plugin.GetPluginManager().GetPluginInstanceById(p.descriptor.Metadata.Id); instance != nil {
			keyword = instance.PrimaryTriggerKeyword()
		}
	}
	if len(p.descriptor.Commands) == 1 {
		return keyword + " "
	}
	return strings.TrimSpace(keyword+" "+command) + " "
}

// commands creates discovery or execution results using the plugin's query prefix.
func (p *extensionPlugin) commands(ctx context.Context, query plugin.Query) plugin.QueryResponse {
	var results []plugin.QueryResult
	for _, command := range p.descriptor.Commands {
		if query.Command != "" && query.Command != command.Name {
			continue
		}
		text := strings.ToLower(command.Title + " " + command.Name + " " + p.descriptor.Manifest.Title)
		match := true
		if query.Command == "" {
			for _, word := range strings.Fields(strings.ToLower(query.Search)) {
				if !strings.Contains(text, word) {
					match = false
				}
			}
		}
		if !match {
			continue
		}
		command := command
		action := plugin.QueryResultAction{Id: "launch", Name: "i18n:plugin_raycast_run", Icon: icons.Get(icons.ActionExecute), PreventHideAfterAction: true}
		launch := func(ctx context.Context, arguments map[string]string) {
			if command.Mode == ModeNoView {
				go p.runNoView(context.WithoutCancel(ctx), query, command, arguments)
				return
			}
			if arguments == nil {
				arguments = map[string]string{}
			}
			raw, _ := json.Marshal(arguments)
			p.api.ChangeQuery(ctx, common.PlainQuery{QueryType: plugin.QueryTypeInput,
				QueryText:   p.commandQuery(query, command.Name) + query.Search,
				ContextData: common.ContextData{"raycast.arguments": string(raw), "raycast.activation": util.GetContextTraceId(util.NewTraceContext())}})
		}
		if query.Command == "" || command.needsSearchInput(query.Search) {
			// Discovery always completes the command first, including headless commands.
			action.Action = func(ctx context.Context, _ plugin.ActionContext) {
				p.api.ChangeQuery(ctx, common.PlainQuery{QueryType: plugin.QueryTypeInput, QueryText: p.commandQuery(query, command.Name)})
			}
		} else if len(command.Arguments) > 0 && !command.usesSearchArgument() {
			action.Type = plugin.QueryResultActionTypeForm
			for _, argument := range command.Arguments {
				field, err := preferenceDefinition(argument, argument.Name)
				if err != nil {
					action.Form = nil
					break
				}
				action.Form = append(action.Form, field)
			}
			if len(action.Form) != len(command.Arguments) {
				continue
			}
			action.OnSubmit = func(ctx context.Context, ac plugin.FormActionContext) { launch(ctx, ac.Values) }
		} else {
			action.Action = func(ctx context.Context, _ plugin.ActionContext) { launch(ctx, nil) }
		}
		results = append(results, plugin.QueryResult{Id: "command:" + command.Name, IdentityKey: command.Name, Title: command.Title,
			SubTitle: p.descriptor.Manifest.Title + " · " + command.Description, Icon: assetIcon(p.descriptor.Metadata.Directory, command.Icon), Actions: []plugin.QueryResultAction{action}})
	}
	return plugin.NewQueryResponse(results)
}

// launchConfig resolves preferences before evaluating a bundle, matching Raycast's synchronous getter.
func (p *extensionPlugin) launchConfig(ctx context.Context, query plugin.Query, command Command) (map[string]any, error) {
	preferences, err := p.preferenceValues(ctx, command)
	if err != nil {
		return nil, err
	}
	arguments := map[string]string{}
	if raw := query.ContextData["raycast.arguments"]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &arguments); err != nil || arguments == nil {
			return nil, fmt.Errorf("invalid command arguments")
		}
	}
	// A view may execute an optional launch argument immediately. Typing into
	// its search box must go through the normal search event, even on cold start.
	if command.usesSearchArgument() && query.ContextData["raycast.arguments"] == "" {
		arg := command.Arguments[0]
		if command.Mode == ModeNoView || arg.Required == nil || *arg.Required {
			arguments[arg.Name] = query.Search
		}
	}
	for _, argument := range command.Arguments {
		if _, ok := arguments[argument.Name]; !ok && argument.Type == prefText {
			arguments[argument.Name] = ""
		}
	}
	cache := p.api.GetCacheFolder(ctx)
	if cache == "" {
		return nil, fmt.Errorf("extension cache is unavailable")
	}
	support := p.supportPath
	if support == "" {
		support = filepath.Join(cache, "support")
	}
	if err := os.MkdirAll(support, 0700); err != nil {
		return nil, err
	}
	var launchContext map[string]any
	_ = json.Unmarshal([]byte(query.ContextData["raycast.context"]), &launchContext)
	colors := p.api.GetThemeColors(ctx, plugin.GetThemeColorsOption{})
	return map[string]any{"entry": filepath.Join(p.descriptor.Metadata.Directory, command.Name+".js"), "command": command,
		"launchContext": launchContext, "launchType": query.ContextData["raycast.launchType"], "fallbackText": query.ContextData["raycast.fallback"],
		"extensionName": p.descriptor.Manifest.Name, "author": p.descriptor.Manifest.OwnerOrAuthor(), "preferences": preferences, "arguments": arguments,
		"assetsPath": filepath.Join(p.descriptor.Metadata.Directory, "assets"), "supportPath": support, "cachePath": cache, "dark": colors.Dark,
		"search": query.Search, "refinements": query.Refinements, "nativeFiltering": true, "defaultApplication": supportsDefaultApplication}, nil
}

// runNoView preserves launch metadata while tracking the process until it acknowledges completion.
func (p *extensionPlugin) runNoView(ctx context.Context, query plugin.Query, command Command, arguments map[string]string) {
	if arguments == nil {
		arguments = map[string]string{}
	}
	raw, _ := json.Marshal(arguments)
	if query.ContextData["raycast.activation"] == "" && !command.usesSearchArgument() {
		query.ContextData = common.ContextData{"raycast.arguments": string(raw)}
	}
	params, err := p.launchConfig(ctx, query, command)
	if err != nil {
		p.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: err.Error()})
		return
	}
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	s, err := p.startSession(ctx, query, command)
	if err != nil {
		p.mu.Unlock()
		p.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: err.Error()})
		return
	}
	// Track headless processes too so disabling or uninstalling the plugin terminates them.
	p.sessions[s.prefix] = s
	p.mu.Unlock()
	defer func() { s.close(); p.mu.Lock(); delete(p.sessions, s.prefix); p.mu.Unlock() }()
	if _, err := s.call(ctx, "launch", params); err != nil {
		p.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: err.Error()})
	}
}

// Native helpers may return a symbolic denial instead of a POSIX error.
func isAccessDenied(message string) bool {
	text := strings.ToLower(strings.TrimSpace(message))
	return strings.HasPrefix(text, "accessdenied") || strings.Contains(text, "permission denied") ||
		strings.Contains(text, "operation not permitted") || strings.Contains(text, "not authorized to send apple events")
}

func privacyAction() plugin.QueryResultAction {
	return plugin.QueryResultAction{Id: "open-privacy", Name: "i18n:plugin_file_status_open_privacy_settings", Icon: icons.Get(icons.ActionSettings),
		Action: func(ctx context.Context, _ plugin.ActionContext) { permission.OpenPrivacySecuritySettings(ctx) }}
}

// bind creates callbacks for this exact process; stale results cannot dispatch into a later command.
func (p *extensionPlugin) bind(s *commandSession, source plugin.QueryResponse) plugin.QueryResponse {
	// Deep-copy the wire snapshot before adding Go callbacks or normalizing icons.
	raw, _ := json.Marshal(source)
	var response plugin.QueryResponse
	_ = json.Unmarshal(raw, &response)
	defaultIcon := p.descriptor.Metadata.GetIconOrDefault(p.descriptor.Metadata.Directory, icons.Get(icons.SettingsPlugins))
	for i := range response.Results {
		row := &response.Results[i]
		row.Id = s.prefix + row.Id
		row.Icon = mappedIcon(row.Icon, defaultIcon)
		for j := range row.Tails {
			if row.Tails[j].Type == plugin.QueryResultTailTypeImage {
				row.Tails[j].Image = mappedIcon(row.Tails[j].Image, icons.Get(icons.StatusImagePlaceholder))
			}
		}
		for j := range row.Actions {
			action := &row.Actions[j]
			id := action.Id
			action.Icon = mappedIcon(action.Icon, icons.Get(icons.ActionExecute))
			for _, field := range action.Form {
				if selectField, ok := field.Value.(*definition.PluginSettingValueSelect); ok {
					for j := range selectField.Options {
						option := &selectField.Options[j]
						option.Icon = mappedIcon(option.Icon, common.WoxImage{})
					}
				}
			}
			if action.Tail == "i18n:plugin_raycast_unsupported_action" {
				action.Tail = i18n.GetI18nManager().TranslateWox(s.logCtx, "plugin_raycast_unsupported_action")
			}
			action.Action = func(ctx context.Context, _ plugin.ActionContext) { p.dispatch(ctx, s, row.Id, id, nil) }
			action.OnSubmit = func(ctx context.Context, ac plugin.FormActionContext) { p.dispatch(ctx, s, row.Id, id, ac.Values) }
		}
		if util.IsMacOS() && row.Id == s.prefix+"empty" && (isAccessDenied(row.Title) || isAccessDenied(row.SubTitle)) {
			row.Actions = append([]plugin.QueryResultAction{privacyAction()}, row.Actions...)
		}
	}
	for i := range response.Refinements {
		refinement := &response.Refinements[i]
		if strings.HasPrefix(refinement.Id, "raycast.dropdown") {
			refinement.Hotkey = dropdownHotkey(response.Results)
		}
		for j := range refinement.Options {
			option := &refinement.Options[j]
			option.Icon = mappedIcon(option.Icon, common.WoxImage{})
		}
	}
	response.Layout.Interactions = s.interactions()
	return response
}

// dropdownHotkey keeps imported result actions reachable alongside the filter.
func dropdownHotkey(results []plugin.QueryResult) string {
	used := make(map[hotkey.Combo]bool)
	for _, result := range results {
		for _, action := range result.Actions {
			if action.Hotkey != "" {
				if combo, err := hotkey.ParseCombo(action.Hotkey); err == nil {
					used[combo] = true
				}
			}
		}
	}
	for _, key := range "tgmresilbn" {
		shortcut := util.PrimaryHotkey("shift+" + string(key))
		if combo, err := hotkey.ParseCombo(shortcut); err == nil && !used[combo] {
			return shortcut
		}
	}
	return ""
}

func (p *extensionPlugin) dispatch(ctx context.Context, s *commandSession, resultID, id string, values map[string]string) {
	s.mu.Lock()
	if s.closed || s.actionResultID != "" {
		s.mu.Unlock()
		return
	}
	s.actionResultID = resultID
	s.mu.Unlock()
	defer p.finishAction(s)
	if _, err := s.call(context.WithoutCancel(ctx), "action", map[string]any{"id": id, "values": values}); err != nil {
		p.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: err.Error()})
	}
}

// finishAction allows a paste completion handler to finish before releasing its detached process.
func (p *extensionPlugin) finishAction(s *commandSession) {
	p.cancelConfirmation(s)
	s.mu.Lock()
	s.actionResultID = ""
	detached := s.detached
	s.dismissing = false
	s.mu.Unlock()
	if detached {
		s.close()
		p.mu.Lock()
		delete(p.sessions, s.prefix)
		p.mu.Unlock()
	}
}

// publish uses UpdateResult for stable rows and RefreshQuery when membership, order or controls change.
func (p *extensionPlugin) publish(s *commandSession) {
	s.displayMu.Lock()
	defer s.displayMu.Unlock()
	p.mu.Lock()
	s.mu.Lock()
	if s.closed || s.confirmation != nil || s.login != nil || p.sessions[s.query.SessionId] != s || len(s.published) == 0 || (s.loading && len(s.response.Results) == 0 && s.errorText == "") {
		s.mu.Unlock()
		p.mu.Unlock()
		return
	}
	next, _ := json.Marshal(s.response)
	c, prev, query := s.controls, s.publishedControls, s.query
	// An echoed selection already belongs to the visible row and needs no refresh.
	before := prev
	if c.Page == s.lastPage && c.Selected == s.lastSelection {
		before.Selected = c.Selected
	}
	changed := !reflect.DeepEqual(c, before)
	if bytes.Equal(next, s.published) && !changed && s.errorText == "" {
		s.mu.Unlock()
		p.mu.Unlock()
		return
	}
	var previous plugin.QueryResponse
	_ = json.Unmarshal(s.published, &previous)
	response, ctx, errorText := s.response, s.ctx, s.errorText
	s.published, s.publishedControls = next, c
	s.mu.Unlock()
	p.mu.Unlock()
	searchChanged := c.Search != query.Search && (c.Search != prev.Search || c.Page != prev.Page)
	refinementChanged := !maps.Equal(c.Refinements, prev.Refinements) && !maps.Equal(c.Refinements, query.Refinements)
	if errorText == "" && c.Page != 0 && (searchChanged || refinementChanged) {
		p.api.ChangeQuery(ctx, common.PlainQuery{QueryType: plugin.QueryTypeInput, QueryText: p.commandQuery(query, query.Command) + c.Search, QueryRefinements: c.Refinements, ContextData: query.ContextData})
		return
	}
	stable := !changed && errorText == "" && reflect.DeepEqual(previous.Layout, response.Layout) && reflect.DeepEqual(previous.Refinements, response.Refinements) && len(previous.Results) == len(response.Results)
	if stable {
		for i, row := range response.Results {
			old := previous.Results[i]
			if row.Id != old.Id || row.Group != old.Group || row.Score != old.Score || row.GroupScore != old.GroupScore {
				stable = false
				break
			}
		}
	}
	if stable {
		for _, row := range p.bind(s, response).Results {
			if !p.api.UpdateResult(ctx, plugin.UpdatableResult{Id: row.Id, Title: &row.Title, SubTitle: &row.SubTitle, Icon: &row.Icon, Preview: &row.Preview, Tails: &row.Tails, Actions: &row.Actions}) {
				stable = false
				break
			}
		}
	}
	if !stable {
		param := plugin.RefreshQueryParam{PreserveSelectedIndex: c.Page == prev.Page}
		if c.Selected != "" {
			param.SelectedResultId = s.prefix + c.Selected
		}
		p.api.RefreshQuery(ctx, param)
	}
}

// preferenceValues resolves the extension values before command-specific overrides.
func (p *extensionPlugin) preferenceValues(ctx context.Context, command Command) (map[string]any, error) {
	preferences := map[string]any{}
	read := func(items []Preference, prefix string) error {
		for _, pref := range items {
			value := p.api.GetSetting(ctx, prefix+pref.Name)
			// Wox settings already supply manifest defaults when the stored key is absent.
			typed, ok := pref.runtimeValue(value)
			if !ok {
				return &configurationError{key: prefix + pref.Name, title: pref.Title}
			}
			if typed != nil {
				preferences[pref.Name] = typed
			} else {
				delete(preferences, pref.Name)
			}
		}
		return nil
	}
	if err := read(p.descriptor.Manifest.Preferences, "preference:"); err != nil {
		return nil, err
	}
	if err := read(command.Preferences, "command:"+command.Name+":"); err != nil {
		return nil, err
	}
	return preferences, nil
}
