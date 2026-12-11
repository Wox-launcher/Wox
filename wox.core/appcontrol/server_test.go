package appcontrol

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"wox/util"
)

func TestHandlerExposesOnlyProcessControlRoutes(t *testing.T) {
	t.Parallel()

	handler := NewHandler(Handlers{
		Show: func(context.Context) error { return nil },
		DeepLink: func(context.Context, string) error {
			return nil
		},
	})

	for _, testCase := range []struct {
		name string
		path string
		body string
	}{
		{name: "ping", path: "/ping"},
		{name: "show", path: "/show"},
		{name: "deeplink", path: "/deeplink", body: `{"deeplink":"wox://setting"}`},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, testCase.path, strings.NewReader(testCase.body))
			responseRecorder := httptest.NewRecorder()
			handler.ServeHTTP(responseRecorder, request)

			if responseRecorder.Code != http.StatusOK {
				t.Fatalf("expected status 200, got %d", responseRecorder.Code)
			}
			var payload response
			if err := json.Unmarshal(responseRecorder.Body.Bytes(), &payload); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if !payload.Success {
				t.Fatalf("expected success response, got %q", payload.Message)
			}
		})
	}

	request := httptest.NewRequest(http.MethodPost, "/setting/wox", nil)
	responseRecorder := httptest.NewRecorder()
	handler.ServeHTTP(responseRecorder, request)
	if responseRecorder.Code != http.StatusNotFound {
		t.Fatalf("business route must not be externally reachable, got status %d", responseRecorder.Code)
	}
}

func TestHandlerValidatesDeepLinkAndPreservesTraceID(t *testing.T) {
	t.Parallel()

	var receivedDeepLink string
	var receivedTraceID string
	handler := NewHandler(Handlers{
		DeepLink: func(ctx context.Context, deepLink string) error {
			receivedDeepLink = deepLink
			receivedTraceID = util.GetContextTraceId(ctx)
			return nil
		},
	})

	invalidRequest := httptest.NewRequest(http.MethodPost, "/deeplink", strings.NewReader(`{"deeplink":"  "}`))
	invalidResponse := httptest.NewRecorder()
	handler.ServeHTTP(invalidResponse, invalidRequest)
	var invalidPayload response
	if err := json.Unmarshal(invalidResponse.Body.Bytes(), &invalidPayload); err != nil {
		t.Fatalf("decode invalid response: %v", err)
	}
	if invalidPayload.Success || invalidPayload.Message != "deeplink is empty" {
		t.Fatalf("expected empty deeplink error, got %+v", invalidPayload)
	}

	request := httptest.NewRequest(http.MethodPost, "/deeplink", strings.NewReader(`{"deeplink":"  wox://setting  "}`))
	request.Header.Set("TraceId", "trace-from-secondary-instance")
	responseRecorder := httptest.NewRecorder()
	handler.ServeHTTP(responseRecorder, request)

	if receivedDeepLink != "wox://setting" {
		t.Fatalf("expected trimmed deeplink, got %q", receivedDeepLink)
	}
	if receivedTraceID != "trace-from-secondary-instance" {
		t.Fatalf("expected trace id to be preserved, got %q", receivedTraceID)
	}
}

func TestHandlerInstallPluginAuthAndValidation(t *testing.T) {
	t.Parallel()

	t.Run("fails closed when token or handler missing", func(t *testing.T) {
		handler := NewHandler(Handlers{})
		req := httptest.NewRequest(http.MethodPost, "/plugin/install", strings.NewReader(`{"path":"test.wox"}`))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503, got %d", rec.Code)
		}
	})

	var receivedPath string
	var receivedTraceID string
	var returnErr error
	handler := NewHandler(Handlers{
		ControlToken: "secret-token-123",
		InstallPlugin: func(ctx context.Context, filePath string) (InstallPluginResult, error) {
			receivedPath = filePath
			receivedTraceID = util.GetContextTraceId(ctx)
			if returnErr != nil {
				return InstallPluginResult{}, returnErr
			}
			return InstallPluginResult{
				PluginID:        "plugin-1",
				Name:            "Demo",
				Version:         "1.0.0",
				Runtime:         "WASM",
				TriggerKeywords: []string{"demo"},
			}, nil
		},
	})

	t.Run("rejects non-POST method", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/plugin/install", nil)
		req.Header.Set("Authorization", "Bearer secret-token-123")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("expected 405, got %d", rec.Code)
		}
	})

	t.Run("rejects missing or wrong bearer token", func(t *testing.T) {
		for _, auth := range []string{"", "Basic abc", "Bearer wrong"} {
			req := httptest.NewRequest(http.MethodPost, "/plugin/install", strings.NewReader(`{"path":"test.wox"}`))
			if auth != "" {
				req.Header.Set("Authorization", auth)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("auth=%q expected 401, got %d", auth, rec.Code)
			}
		}
	})

	t.Run("rejects invalid json and empty path", func(t *testing.T) {
		for _, body := range []string{`{invalid`, `{"path":"   "}`} {
			req := httptest.NewRequest(http.MethodPost, "/plugin/install", strings.NewReader(body))
			req.Header.Set("Authorization", "Bearer secret-token-123")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("body=%q expected 200 JSON error, got %d", body, rec.Code)
			}
			var payload response
			if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if payload.Success {
				t.Fatalf("body=%q expected Success=false", body)
			}
		}
	})

	t.Run("installs plugin with valid token and preserves trace id", func(t *testing.T) {
		returnErr = nil
		req := httptest.NewRequest(http.MethodPost, "/plugin/install", strings.NewReader(`{"path":"  D:/tmp/demo.wox  "}`))
		req.Header.Set("Authorization", "Bearer secret-token-123")
		req.Header.Set("TraceId", "trace-install-1")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if receivedPath != "D:/tmp/demo.wox" {
			t.Fatalf("expected trimmed path, got %q", receivedPath)
		}
		if receivedTraceID != "trace-install-1" {
			t.Fatalf("expected trace id preserved, got %q", receivedTraceID)
		}
		var payload struct {
			Success bool                `json:"Success"`
			Message string              `json:"Message"`
			Data    InstallPluginResult `json:"Data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if !payload.Success || payload.Data.PluginID != "plugin-1" || payload.Data.Runtime != "WASM" {
			t.Fatalf("unexpected response: %+v", payload)
		}
	})

	t.Run("propagates install handler error", func(t *testing.T) {
		returnErr = errors.New("boom")
		req := httptest.NewRequest(http.MethodPost, "/plugin/install", strings.NewReader(`{"path":"demo.wox"}`))
		req.Header.Set("Authorization", "Bearer secret-token-123")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		var payload response
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if payload.Success || payload.Message != "boom" {
			t.Fatalf("expected boom error, got %+v", payload)
		}
	})
}
