package extension

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"wox/cloudsync"
	"wox/plugin"
	"wox/util/shell"
)

type oauthParams struct {
	Provider, State, URL string
	Name                 string
	Token                json.RawMessage
}

// oauthCall scopes secrets to a single installed extension and provider, outside synced settings.
func (s *commandSession) oauthCall(ctx context.Context, method string, raw json.RawMessage) (any, error) {
	var args oauthParams
	if err := json.Unmarshal(raw, &args); err != nil || args.Provider == "" || len(args.Provider) > 256 {
		return nil, fmt.Errorf("invalid OAuth provider")
	}
	switch method {
	case "oauthConnect":
		return s.connectOAuth(ctx, args)
	case "oauthPrepare":
		return s.prepareOAuth(args)
	case "oauthAuthorize":
		return s.authorizeOAuth(ctx, args, shell.Open)
	case "oauthGet", "oauthSet", "oauthRemove":
		return oauthToken(ctx, s.owner.credentials, s.owner.descriptor.Metadata.Id, method, args)
	default:
		return nil, fmt.Errorf("unknown OAuth operation")
	}
}

// oauthToken distinguishes an absent login from a locked or inaccessible credential store.
func oauthToken(ctx context.Context, store cloudsync.KeyringStore, pluginID, method string, args oauthParams) (any, error) {
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(pluginID+"\x00"+args.Provider)))
	switch method {
	case "oauthGet":
		data, err := store.Get(ctx, key)
		if errors.Is(err, cloudsync.ErrKeyNotFound) {
			return nil, nil
		}
		if err != nil || !json.Valid([]byte(data)) {
			return nil, fmt.Errorf("OAuth credential unavailable")
		}
		return json.RawMessage(data), nil
	case "oauthSet":
		var value struct{ AccessToken string }
		if len(args.Token) > 64<<10 || json.Unmarshal(args.Token, &value) != nil || value.AccessToken == "" {
			return nil, fmt.Errorf("invalid OAuth token set")
		}
		return nil, store.Set(ctx, key, string(args.Token))
	case "oauthRemove":
		return nil, store.Delete(ctx, key)
	}
	return nil, fmt.Errorf("invalid credential operation")
}

type oauthFlow struct {
	listener                  net.Listener
	provider, state, redirect string
	timeout                   *time.Timer
	waiting                   bool
}

// prepareOAuth reserves the exact redirect port before the authorization URL is constructed.
func (s *commandSession) prepareOAuth(args oauthParams) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.login != nil || s.oauth != nil || len(args.State) < 32 || len(args.State) > 256 || s.query.ContextData["raycast.launchType"] == "background" {
		return "", fmt.Errorf("OAuth request is unavailable")
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	flow := &oauthFlow{listener: listener, state: args.State, provider: args.Provider, redirect: "http://" + listener.Addr().String() + "/callback"}
	s.oauth = flow
	flow.timeout = time.AfterFunc(3*time.Minute, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.oauth == flow {
			s.cancelOAuthLocked()
		}
	})
	return flow.redirect, nil
}

// cancelOAuthLocked also wakes a command whose ordinary timeout was paused for consent.
func (s *commandSession) cancelOAuthLocked() {
	if flow := s.oauth; flow != nil {
		s.oauth = nil
		flow.timeout.Stop()
		_ = flow.listener.Close()
		s.signalConfirmationLocked()
	}
}

// authorizeOAuth rejects callback substitution before opening the system browser.
func (s *commandSession) authorizeOAuth(ctx context.Context, args oauthParams, open func(string) error) (any, error) {
	u, err := url.Parse(args.URL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return nil, fmt.Errorf("invalid authorization endpoint")
	}
	host := strings.TrimRight(strings.ToLower(u.Hostname()), ".")
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || host == "raycast.com" || strings.HasSuffix(host, ".raycast.com") {
		return nil, fmt.Errorf("invalid authorization endpoint")
	}
	for _, key := range []string{"client_id", "state", "redirect_uri", "response_type", "code_challenge_method", "code_challenge"} {
		if len(q[key]) != 1 || q.Get(key) == "" {
			return nil, fmt.Errorf("invalid authorization parameters")
		}
	}
	s.mu.Lock()
	flow := s.oauth
	if flow == nil || flow.waiting || flow.provider != args.Provider || flow.state != args.State ||
		q.Get("state") != flow.state || q.Get("redirect_uri") != flow.redirect ||
		q.Get("code_challenge_method") != "S256" || q.Get("response_type") != "code" || len(q.Get("code_challenge")) != 43 {
		s.mu.Unlock()
		return nil, fmt.Errorf("invalid or expired authorization request")
	}
	flow.waiting = true
	s.signalConfirmationLocked()
	refresh := len(s.published) != 0
	s.mu.Unlock()
	// Refresh only after both PKCE requests have passed revision checks.
	if refresh {
		s.owner.api.RefreshQuery(ctx, plugin.RefreshQueryParam{})
	}
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.oauth == flow {
			s.cancelOAuthLocked()
		}
	}()
	if err := open(u.String()); err != nil {
		return nil, fmt.Errorf("could not open authorization page")
	}
	return flow.receive(ctx)
}

// receive accepts one state-bound response. Invalid requests cannot consume the pending login.
func (flow *oauthFlow) receive(ctx context.Context) (any, error) {
	result := make(chan string, 1)
	server := &http.Server{ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, MaxHeaderBytes: 16384}
	server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		q, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil || r.Method != http.MethodGet || r.Host != flow.listener.Addr().String() || r.URL.EscapedPath() != "/callback" ||
			len(q["state"]) != 1 || q.Get("state") != flow.state || len(q["code"])+len(q["error"]) != 1 ||
			(q.Get("code") == "" && q.Get("error") == "") {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		code := q.Get("code")
		w.WriteHeader(http.StatusNoContent)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		select {
		case result <- code:
		default:
		}
	})
	done := make(chan struct{})
	go func() { _ = server.Serve(flow.listener); close(done) }()
	defer server.Close()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-done:
		return nil, fmt.Errorf("authorization expired or canceled")
	case code := <-result:
		if code == "" {
			return nil, fmt.Errorf("authorization was denied")
		}
		return map[string]string{"authorizationCode": code}, nil
	}
}
