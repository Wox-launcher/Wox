package appcontrol

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"wox/util"
)

// InstallPluginResult describes the plugin installed via POST /plugin/install.
type InstallPluginResult struct {
	PluginID        string   `json:"pluginId"`
	Name            string   `json:"name"`
	Version         string   `json:"version"`
	Runtime         string   `json:"runtime"`
	TriggerKeywords []string `json:"triggerKeywords"`
}

// Handlers contains the small set of cross-process controls exposed by the primary Wox instance.
type Handlers struct {
	Show             func(ctx context.Context) error
	DeepLink         func(ctx context.Context, deepLink string) error
	ControlToken     string
	InstallPlugin    func(ctx context.Context, filePath string) (InstallPluginResult, error)
	PreviewFileMedia http.Handler
}

type response struct {
	Success bool
	Message string
	Data    any
}

// NewHandler creates the loopback-only process-control API.
func NewHandler(handlers Handlers) http.Handler {
	mux := http.NewServeMux()
	if handlers.PreviewFileMedia != nil {
		mux.Handle("/preview/file/media", handlers.PreviewFileMedia)
	}
	mux.HandleFunc("/ping", func(writer http.ResponseWriter, request *http.Request) {
		writeSuccess(writer, "pong")
	})
	mux.HandleFunc("/show", func(writer http.ResponseWriter, request *http.Request) {
		if handlers.Show == nil {
			writeError(writer, "show handler is unavailable")
			return
		}
		if err := handlers.Show(traceContext(request)); err != nil {
			writeError(writer, err.Error())
			return
		}
		writeSuccess(writer, "")
	})
	mux.HandleFunc("/deeplink", func(writer http.ResponseWriter, request *http.Request) {
		if handlers.DeepLink == nil {
			writeError(writer, "deeplink handler is unavailable")
			return
		}
		var payload struct {
			DeepLink string `json:"deeplink"`
		}
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			writeError(writer, "invalid deeplink request")
			return
		}
		payload.DeepLink = strings.TrimSpace(payload.DeepLink)
		if payload.DeepLink == "" {
			writeError(writer, "deeplink is empty")
			return
		}
		if err := handlers.DeepLink(traceContext(request), payload.DeepLink); err != nil {
			writeError(writer, err.Error())
			return
		}
		writeSuccess(writer, "")
	})
	mux.HandleFunc("/plugin/install", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			writeStatusError(writer, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		expectedToken := strings.TrimSpace(handlers.ControlToken)
		if handlers.InstallPlugin == nil || expectedToken == "" {
			writeStatusError(writer, http.StatusServiceUnavailable, "plugin install handler is unavailable")
			return
		}
		authHeader := request.Header.Get("Authorization")
		if !strings.HasPrefix(authHeader, "Bearer ") {
			writeStatusError(writer, http.StatusUnauthorized, "unauthorized")
			return
		}
		providedToken := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
		if len(providedToken) != len(expectedToken) || subtle.ConstantTimeCompare([]byte(providedToken), []byte(expectedToken)) != 1 {
			writeStatusError(writer, http.StatusUnauthorized, "unauthorized")
			return
		}
		request.Body = http.MaxBytesReader(writer, request.Body, 64*1024)
		var payload struct {
			Path string `json:"path"`
		}
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			writeError(writer, "invalid install plugin request")
			return
		}
		payload.Path = strings.TrimSpace(payload.Path)
		if payload.Path == "" {
			writeError(writer, "plugin package path is empty")
			return
		}
		result, err := handlers.InstallPlugin(traceContext(request), payload.Path)
		if err != nil {
			writeError(writer, err.Error())
			return
		}
		writeSuccess(writer, result)
	})
	return mux
}

// ServeAndWait runs the primary-instance control server until shutdown or failure.
func ServeAndWait(ctx context.Context, port int, handlers Handlers) error {
	server := &http.Server{
		Addr:              fmt.Sprintf("127.0.0.1:%d", port),
		Handler:           NewHandler(handlers),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()
	err := server.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func traceContext(request *http.Request) context.Context {
	traceID := strings.TrimSpace(request.Header.Get("TraceId"))
	if traceID != "" {
		return util.NewTraceContextWith(traceID)
	}
	return util.NewTraceContext()
}

func writeSuccess(writer http.ResponseWriter, data any) {
	writeResponse(writer, response{Success: true, Data: data})
}

func writeError(writer http.ResponseWriter, message string) {
	writeResponse(writer, response{Success: false, Message: message, Data: ""})
}

func writeStatusError(writer http.ResponseWriter, statusCode int, message string) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(statusCode)
	if err := json.NewEncoder(writer).Encode(response{Success: false, Message: message, Data: ""}); err != nil {
		http.Error(writer, err.Error(), http.StatusInternalServerError)
	}
}

func writeResponse(writer http.ResponseWriter, value response) {
	writer.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(writer).Encode(value); err != nil {
		http.Error(writer, err.Error(), http.StatusInternalServerError)
	}
}
