package extension

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"wox/cloudsync"
	"wox/plugin"
	"wox/setting/definition"
)

type testCredentials map[string]string

func (m testCredentials) Get(_ context.Context, key string) (string, error) {
	if s, ok := m[key]; ok {
		return s, nil
	}
	return "", cloudsync.ErrKeyNotFound
}
func (m testCredentials) Set(_ context.Context, k, v string) error { m[k] = v; return nil }
func (m testCredentials) Delete(_ context.Context, k string) error { delete(m, k); return nil }

// TestOAuthTokenScope exercises the same store contract without touching a user's login keychain.
func TestOAuthTokenScope(t *testing.T) {
	store := testCredentials{}
	call := func(app, provider, method string) any {
		value, err := oauthToken(context.Background(), store, app, "oauth"+method, oauthParams{Provider: provider, Token: json.RawMessage(`{"accessToken":"synthetic"}`)})
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	call("one", "first", "Set")
	if call("one", "first", "Get") == nil || call("two", "first", "Get") != nil || call("one", "second", "Get") != nil {
		t.Fatal("invalid token scope")
	}
	call("one", "first", "Remove")
	if call("one", "first", "Get") != nil {
		t.Fatal("token was retained")
	}
}

// TestOAuthLoopback exercises HTTP state validation, denial, timeout and cancellation entirely on localhost.
func TestOAuthLoopback(t *testing.T) {
	for _, mode := range []string{"code", "denied", "cancel", "timeout"} {
		t.Run(mode, func(t *testing.T) {
			s := &commandSession{}
			state := strings.Repeat("a", 43)
			redirect, err := s.prepareOAuth(oauthParams{Provider: "example", State: state})
			if err != nil {
				t.Fatal(err)
			}
			flow := s.oauth
			stop := func() { s.mu.Lock(); defer s.mu.Unlock(); s.cancelOAuthLocked() }
			defer stop()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			done := make(chan error, 1)
			go func() { _, err := flow.receive(ctx); done <- err }()
			request := func(query string, want int) {
				client := &http.Client{Timeout: time.Second}
				response, err := client.Get(redirect + "?" + query)
				if err != nil {
					t.Fatal(err)
				}
				defer response.Body.Close()
				if response.StatusCode != want {
					t.Fatal(response.StatusCode)
				}
			}
			request("state=bad&code=wrong", 400)
			request("state="+state, 400)
			request("state="+state+"&code=a&error=denied", 400)
			request("state="+state+"&code=a&state="+state, 400)
			request("state="+state+"&code=a&code=b", 400)
			switch mode {
			case "cancel":
				stop()
			case "timeout":
				flow.timeout.Reset(time.Millisecond * 5)
			case "code":
				request("state="+state+"&code=synthetic", 204)
			case "denied":
				request("state="+state+"&error=access_denied", 204)
			}
			if err := <-done; (err == nil) != (mode == "code") {
				t.Fatal("unexpected authorization outcome", err)
			}
		})
	}
}

// TestManualTokenPrompt exercises React.use with a real runtime and no credentials.
func TestManualTokenPrompt(t *testing.T) {
	p, api := testPlugin(t, `const R=require('react'),{OAuth,List}=require('@raycast/api');
	const client=new OAuth.PKCEClient({providerName:'Fixture',redirectMethod:OAuth.RedirectMethod.Web});
	let pending;
	async function connect() {
	  const token = await client.getTokens();
	  if (token) return token.accessToken === 'synthetic' ? 'Connected' : 'Invalid';
	  await client.authorize({endpoint:'https://example.invalid/authorize',clientId:'fixture'});
	}
	exports.default=()=>{const title=R.use(pending??=connect());return R.createElement(List,null,R.createElement(List.Item,{title}))};`)
	p.credentials = testCredentials{}
	ctx, cancel := context.WithTimeout(queryContext("login", "first"), 3*time.Second)
	defer cancel()
	q := plugin.Query{Id: "first", SessionId: "login", TriggerKeyword: "example"}
	res := p.Query(ctx, q)
	if len(res.Results) != 1 || res.Results[0].SubTitle != "Example" || len(res.Results[0].Actions) != 1 {
		t.Fatal("expected a native login prompt")
	}
	action := res.Results[0].Actions[0]
	if action.Id != "token" || action.OnSubmit == nil || len(action.Form) != 1 || action.Form[0].Type != definition.PluginSettingDefinitionTypePassword {
		t.Fatal("expected masked token input")
	}
	session := p.sessions["login"]
	action.OnSubmit(ctx, plugin.FormActionContext{Values: map[string]string{"token": "synthetic"}})
	select {
	case next := <-api.changed:
		q.ContextData = next.ContextData
	case <-ctx.Done():
		t.Fatal("no restart after saving token")
	}
	res = p.Query(ctx, q)
	if len(res.Results) != 1 || res.Results[0].Title != "Connected" {
		t.Fatal("restarted command did not read the manual credential")
	}
	api.leave(ctx)
	select {
	case <-session.done:
	case <-ctx.Done():
		t.Fatal("leaving the login prompt retained the suspended process")
	}
}

// TestTokenExchangeSurvivesFocusRefresh keeps the command owner stable across a search revision.
func TestTokenExchangeSurvivesFocusRefresh(t *testing.T) {
	s := commandSession{revision: 3}
	for _, method := range []string{"oauthGet", "oauthSet"} {
		msg := runtimeMessage{Method: method, Revision: 2}
		if !s.acceptsAPILocked(msg) {
			t.Fatal("lost credentials while restoring the launcher")
		}
		s.detached = true
		if s.acceptsAPILocked(msg) {
			t.Fatal("accepted detached credential access")
		}
		s.detached = false
	}
	for _, method := range []string{"oauthConnect", "oauthAuthorize", "oauthRemove", "open", "paste"} {
		if s.acceptsAPILocked(runtimeMessage{Method: method, Revision: 2}) {
			t.Fatalf("stale %s accepted", method)
		}
	}
}

// A login requested inside an action must not queue its form behind that same action.
func TestManualTokenFromAction(t *testing.T) {
	p, api := testPlugin(t, `const R=require('react'),{OAuth,List,ActionPanel,Action}=require('@raycast/api');
	const client=new OAuth.PKCEClient({providerName:'Fixture',redirectMethod:OAuth.RedirectMethod.App});
	exports.default=()=>R.createElement(List,null,R.createElement(List.Item,{title:'Login',
	 actions:R.createElement(ActionPanel,null,R.createElement(Action,{title:'Continue',onAction:()=>client.authorize({})}))}));`)
	ctx, cancel := context.WithTimeout(queryContext("action-login", "first"), 3*time.Second)
	defer cancel()
	q := plugin.Query{Id: "first", SessionId: "action-login", TriggerKeyword: "example"}
	row := p.Query(ctx, q).Results[0]
	done := make(chan struct{})
	go func() { row.Actions[0].Action(ctx, plugin.ActionContext{}); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("action blocked while showing manual login")
	}
	res := p.Query(ctx, q)
	if len(res.Results) != 1 || len(res.Results[0].Actions) != 1 || res.Results[0].Actions[0].Id != "token" {
		t.Fatal("login prompt is not accessible")
	}
	api.leave(ctx)
}

// Exercise the real local listener with a synthetic browser and no provider credentials.
func TestAuthorizeLoopbackRequest(t *testing.T) {
	s := &commandSession{}
	args := oauthParams{Provider: "example", State: strings.Repeat("a", 43)}
	redirect, err := s.prepareOAuth(args)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { s.mu.Lock(); s.cancelOAuthLocked(); s.mu.Unlock() }()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	query := url.Values{"state": {args.State}, "redirect_uri": {redirect}, "client_id": {"example"}, "code_challenge": {strings.Repeat("b", 43)}, "code_challenge_method": {"S256"}, "response_type": {"code"}}
	endpoint := "https://example.invalid/login?" + query.Encode()
	fail := func(string) error { t.Fatal("opened invalid request"); return nil }
	for _, raw := range []string{endpoint + "&state=duplicate", endpoint + "&redirect_uri=other", strings.Replace(endpoint, "https:", "http:", 1), strings.Replace(endpoint, "S256", "plain", 1)} {
		args.URL = raw
		if _, err := s.authorizeOAuth(ctx, args, fail); err == nil {
			t.Fatal("invalid request accepted")
		}
	}
	args.URL = endpoint
	delivered := make(chan error, 1)
	reply, err := s.authorizeOAuth(ctx, args, func(address string) error {
		if address != endpoint {
			t.Fatal("unexpected endpoint")
		}
		go func() {
			client := http.Client{Timeout: time.Second}
			res, err := client.Get(redirect + "?state=" + args.State + "&code=synthetic")
			if err == nil {
				res.Body.Close()
			}
			delivered <- err
		}()
		return nil
	})
	if err != nil || reply.(map[string]string)["authorizationCode"] != "synthetic" {
		t.Fatal("no authorization code", err)
	}
	if err := <-delivered; err != nil {
		t.Fatal(err)
	}
	if _, err := s.authorizeOAuth(ctx, args, fail); err == nil {
		t.Fatal("reused authorization request")
	}
}
