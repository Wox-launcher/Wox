// Package developerapi owns the explicitly enabled local HTTP API.
package developerapi

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"wox/privacy"
	"wox/setting"
	"wox/util"
)

type installer func(context.Context, string) (InstallPluginResult, error)
type themeInstaller func(context.Context, string, bool) (InstallThemeResult, error)

type Service struct {
	mu           sync.Mutex
	installGate  sync.Mutex
	server       *http.Server
	install      installer
	installTheme themeInstaller
	persistTheme ThemePersistFunc
	previewTheme ThemePreviewFunc
	previewGate  sync.Mutex
	token        string
	queries      *queryPool
}

var Default Service

// Start restores the opt-in only after plugins and the UI have initialized.
func (s *Service) Start(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.server == nil {
		// A previous process may have exited without closing its listener.
		removePortFile()
	}
	cfg := setting.GetSettingManager().GetWoxSetting(ctx)
	if privacy.IsEnabled() || !cfg.DeveloperAPIEnabled.Get() {
		return nil
	}
	return s.enable(ctx, cfg.DeveloperAPIPort.Get(), nil)
}

func (s *Service) Token() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.server == nil {
		return ""
	}
	return s.token
}

// Update binds a replacement first, keeping the working endpoint if validation or persistence fails.
func (s *Service) Update(ctx context.Context, key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg := setting.GetSettingManager().GetWoxSetting(ctx)
	switch key {
	case "DeveloperAPIEnabled":
		if value == "false" {
			if err := cfg.DeveloperAPIEnabled.Set(false); err != nil {
				return err
			}
			s.stop()
			return nil
		}
		if value != "true" || privacy.IsEnabled() {
			return errors.New("local API unavailable")
		}
		return s.enable(ctx, cfg.DeveloperAPIPort.Get(), func() error { return cfg.DeveloperAPIEnabled.Set(true) })
	case "DeveloperAPIPort":
		port, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || port < 1 || port > 65535 {
			return errors.New("invalid port")
		}
		save := func() error { return cfg.DeveloperAPIPort.Set(port) }
		if !cfg.DeveloperAPIEnabled.Get() {
			return save()
		}
		return s.enable(ctx, port, save)
	case "DeveloperAPIRotate":
		if s.server == nil {
			return errors.New("local API disabled")
		}
		token, err := loadToken(true)
		if err != nil {
			return err
		}
		s.token = token
		s.queries.close()
		s.queries = newQueryPool()
		return nil
	}
	return errors.New("invalid developer setting")
}

func (s *Service) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stop()
}

func (s *Service) stop() {
	if s.server == nil {
		return
	}
	removePortFile()
	s.closeServer()
}

// A live port change replaces the discovery file without an intervening removal.
func (s *Service) closeServer() {
	s.server.Close()
	s.server = nil
	s.token = ""
	s.queries.close()
	s.queries = nil
}

func portFilePath() string {
	return filepath.Join(util.GetLocation().GetWoxDataDirectory(), "wox.control.port")
}

// The token survives restarts, but the port is only advertised while the API is active.
func removePortFile() {
	if err := os.Remove(portFilePath()); err != nil && !os.IsNotExist(err) {
		util.GetLogger().Warn(context.Background(), fmt.Sprintf("remove developer API port file: %v", err))
	}
}

// The token is device-local and separate from the backed-up settings database.
func loadToken(rotate bool) (string, error) {
	path, err := util.ResolveDeveloperTokenPath()
	if err != nil {
		return "", err
	}
	if !rotate {
		data, err := os.ReadFile(path)
		if err == nil {
			token := strings.TrimSpace(string(data))
			if decoded, e := hex.DecodeString(token); e == nil && len(decoded) == 32 {
				return token, os.Chmod(path, 0600)
			}
		} else if !os.IsNotExist(err) {
			return "", err
		}
	}
	var secret [32]byte
	rand.Read(secret[:])
	token := hex.EncodeToString(secret[:])
	return token, writeControlFile(path, token)
}

// Publish complete values with owner-only permissions so scripts never read a partial port or token.
func writeControlFile(path, value string) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".control-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.WriteString(value)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), path)
}

// enable owns the listener and only publishes settings after a successful bind.
func (s *Service) enable(ctx context.Context, port int, save func() error) error {
	if privacy.IsEnabled() || port < 1 || port > 65535 {
		return errors.New("local API unavailable")
	}
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	if s.server != nil && s.server.Addr == addr {
		return nil
	}
	listener, err := net.Listen("tcp4", addr)
	if err != nil {
		return err
	}
	token, err := loadToken(false)
	if err == nil && save != nil {
		err = save()
	}
	if err != nil {
		listener.Close()
		return err
	}
	// Discovery is optional for clients that already know the port. Never leave a
	// previous port advertised if the replacement file cannot be published.
	if err := writeControlFile(portFilePath(), strconv.Itoa(port)); err != nil {
		removePortFile()
		util.GetLogger().Warn(ctx, fmt.Sprintf("publish developer API port: %v", err))
	}
	if s.server != nil {
		s.closeServer()
	}
	s.token = token
	s.queries = newQueryPool()
	server := &http.Server{Addr: addr, Handler: s, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, IdleTimeout: 20 * time.Second, WriteTimeout: 130 * time.Second, MaxHeaderBytes: 16384}
	s.server = server
	util.Go(ctx, "developer HTTP API", func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.mu.Lock()
			if s.server == server {
				s.stop()
			}
			s.mu.Unlock()
			util.GetLogger().Error(ctx, fmt.Sprintf("developer API: %v", err))
		}
	})
	return nil
}

func respond(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func fail(w http.ResponseWriter, status int, code string) {
	respond(w, status, map[string]any{"error": map[string]string{"code": code}})
}

func failDetail(w http.ResponseWriter, status int, code, message string) {
	if message == "" {
		fail(w, status, code)
		return
	}
	respond(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func decode(r *http.Request, target any) bool {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(target) == nil && decoder.Decode(new(any)) == io.EOF
}

// Some plugin callbacks cannot be interrupted. Return the HTTP timeout while
// keeping the operation's lock until it really finishes, so retries cannot overlap.
func awaitOperation[T any](ctx context.Context, run func() (T, error)) (T, error) {
	type outcome struct {
		value T
		err   error
	}
	done := make(chan outcome, 1)
	util.Go(ctx, "developer API operation", func() {
		value, err := run()
		done <- outcome{value, err}
	}, func() { done <- outcome{err: errors.New("operation failed")} })
	select {
	case result := <-done:
		return result.value, result.err
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
}

// ServeHTTP rejects browser-originated requests before reading the body.
func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	s.mu.Lock()
	server, token, pool, install, installTheme := s.server, s.token, s.queries, s.install, s.installTheme
	s.mu.Unlock()
	if server == nil || privacy.IsEnabled() || len(r.Header.Values("Origin")) != 0 || (r.Host != server.Addr && r.Host != "localhost:"+strings.TrimPrefix(server.Addr, "127.0.0.1:")) {
		fail(w, 403, "forbidden")
		return
	}
	if len(r.Header.Values("Authorization")) != 1 || token == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
		fail(w, 401, "unauthorized")
		return
	}
	if r.Method != http.MethodPost {
		fail(w, 405, "methodNotAllowed")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	switch r.URL.Path {
	case "/api/v1/queries":
		pool.query(w, r)
	case "/api/v1/plugins/install":
		var payload struct {
			Path string `json:"path"`
		}
		if !decode(r, &payload) || !filepath.IsAbs(payload.Path) {
			fail(w, 400, "invalidPackagePath")
			return
		}
		ctx := util.WithSessionContext(r.Context(), "api-install")
		if install == nil {
			install = installLocalPluginPackage
		}
		ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
		defer cancel()
		stop := context.AfterFunc(pool.ctx, cancel)
		defer stop()
		if !s.installGate.TryLock() {
			fail(w, 409, "busy")
			return
		}
		result, err := awaitOperation(ctx, func() (InstallPluginResult, error) {
			defer s.installGate.Unlock()
			if err := ctx.Err(); err != nil {
				return InstallPluginResult{}, err
			}
			return install(ctx, payload.Path)
		})
		if ctx.Err() != nil {
			fail(w, 504, "timeout")
			return
		}
		if errors.Is(err, util.ErrRequiresInteraction) {
			fail(w, 409, "requiresInteraction")
			return
		}
		if err != nil {
			fail(w, 422, "installFailed")
			return
		}
		respond(w, 200, result)
	case "/api/v1/themes/preview":
		s.serveThemePreview(w, r, pool)
	case "/api/v1/themes/install":
		var payload struct {
			Path  string `json:"path"`
			Apply *bool  `json:"apply,omitempty"`
		}
		if !decode(r, &payload) || !filepath.IsAbs(payload.Path) {
			fail(w, 400, "invalidThemePath")
			return
		}
		apply := true
		if payload.Apply != nil {
			apply = *payload.Apply
		}
		ctx := util.WithSessionContext(r.Context(), "api-install")
		if installTheme == nil {
			installTheme = s.defaultInstallTheme
		}
		ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
		defer cancel()
		stop := context.AfterFunc(pool.ctx, cancel)
		defer stop()
		if !s.installGate.TryLock() {
			fail(w, 409, "busy")
			return
		}
		result, err := awaitOperation(ctx, func() (InstallThemeResult, error) {
			defer s.installGate.Unlock()
			if err := ctx.Err(); err != nil {
				return InstallThemeResult{}, err
			}
			return installTheme(ctx, payload.Path, apply)
		})
		if ctx.Err() != nil {
			fail(w, 504, "timeout")
			return
		}
		if err != nil {
			failDetail(w, 422, "installFailed", err.Error())
			return
		}
		respond(w, 200, result)
	default:
		parts := strings.Split(r.URL.EscapedPath(), "/")
		if len(parts) != 10 || parts[1] != "api" || parts[2] != "v1" || parts[3] != "queries" || parts[5] != "results" || parts[7] != "actions" || parts[9] != "execute" {
			fail(w, 404, "notFound")
			return
		}
		pool.execute(w, r, parts[4], parts[6], parts[8])
	}
}
