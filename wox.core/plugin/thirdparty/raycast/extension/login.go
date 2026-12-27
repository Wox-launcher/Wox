package extension

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"wox/common/icons"
	"wox/i18n"
	"wox/plugin"
	"wox/setting/definition"
)

// The prompt belongs to the originating command, even across a query refresh.
type loginPrompt struct {
	provider, name string
	submitting     bool
}

// connectOAuth suspends the view until it is closed or restarted with a token.
func (s *commandSession) connectOAuth(ctx context.Context, args oauthParams) (any, error) {
	s.mu.Lock()
	if s.closed || s.login != nil || s.oauth != nil || s.command.Mode != ModeView || s.query.ContextData["raycast.launchType"] == "background" {
		s.mu.Unlock()
		return nil, fmt.Errorf("OAuth login unavailable")
	}
	s.login = &loginPrompt{provider: args.Provider, name: args.Name}
	close(s.loginReady)
	refresh := len(s.published) > 0
	select {
	case s.changed <- struct{}{}:
	default:
	}
	s.mu.Unlock()
	if refresh {
		s.owner.api.RefreshQuery(ctx, plugin.RefreshQueryParam{})
	}
	<-s.done
	return nil, fmt.Errorf("OAuth view closed")
}

// loginPage never returns a manually supplied token as an authorization code.
func (s *commandSession) loginPage(ctx context.Context, q plugin.Query, prompt *loginPrompt) plugin.QueryResponse {
	translate := i18n.GetI18nManager().TranslateWox
	title := fmt.Sprintf(translate(ctx, "plugin_raycast_connect"), prompt.name)
	required := true
	field, _ := preferenceDefinition(Preference{Name: "token", Title: translate(ctx, "plugin_raycast_token"), Type: prefPassword, Required: &required, Description: translate(ctx, "plugin_raycast_token_help")}, "token")
	action := plugin.QueryResultAction{Id: "token", Type: plugin.QueryResultActionTypeForm, Name: translate(ctx, "plugin_raycast_token_action"), Icon: icons.Get(icons.ActionLock), PreventHideAfterAction: true, Form: definition.PluginSettingDefinitions{field}}
	action.OnSubmit = func(ctx context.Context, ac plugin.FormActionContext) {
		value := strings.TrimSpace(ac.Values["token"])
		s.mu.Lock()
		if value == "" || s.closed || s.login != prompt || prompt.submitting || s.query.Id != q.Id {
			s.mu.Unlock()
			return
		}
		prompt.submitting = true
		s.mu.Unlock()
		token, _ := json.Marshal(map[string]any{"accessToken": value, "createdAt": time.Now().UnixMilli()})
		_, err := oauthToken(ctx, s.owner.credentials, s.owner.descriptor.Metadata.Id, "oauthSet", oauthParams{Provider: prompt.provider, Token: token})
		s.mu.Lock()
		prompt.submitting = false
		active := !s.closed && s.login == prompt && s.query.Id == q.Id
		s.mu.Unlock()
		if !active {
			return
		}
		if err != nil {
			s.owner.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: translate(ctx, "plugin_raycast_token_error")})
			return
		}
		s.owner.restart(ctx, q)
	}
	return plugin.NewQueryResponse([]plugin.QueryResult{{Id: s.prefix + "connect", Title: title, SubTitle: s.owner.descriptor.Manifest.Title, Icon: icons.Get(icons.ActionLock), Actions: []plugin.QueryResultAction{action}}})
}
