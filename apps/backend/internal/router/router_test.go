package router_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/config"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/errs"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/handler"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/router"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/server"
	"github.com/rs/zerolog"
)

func TestNewRouterReturnsErrorEnvelopeForUnknownRoutes(t *testing.T) {
	r := newTestRouter(t)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/not-found", nil))

	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body = %s", w.Code, w.Body.String())
	}
	var response errs.HTTPError
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("response is not the error envelope: %v", err)
	}
	if response.Code != "NOT_FOUND" || response.Message != "Route not found" || response.Status != http.StatusNotFound {
		t.Fatalf("response = %+v", response)
	}
}

func TestNewRouterTrustedProxies(t *testing.T) {
	tests := []struct {
		name       string
		remoteAddr string
		forwarded  string
		wantIP     string
	}{
		{name: "ignores spoofed forwarding from direct client", remoteAddr: "203.0.113.10:1234", forwarded: "198.51.100.20", wantIP: "203.0.113.10"},
		{name: "accepts forwarding from loopback proxy", remoteAddr: "127.0.0.1:1234", forwarded: "198.51.100.20", wantIP: "198.51.100.20"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newTestRouter(t)
			var clientIP string
			r.GET("/ip", func(c *gin.Context) {
				clientIP = c.ClientIP()
				c.Status(http.StatusNoContent)
			})

			req := httptest.NewRequest(http.MethodGet, "/ip", nil)
			req.RemoteAddr = tt.remoteAddr
			req.Header.Set("X-Forwarded-For", tt.forwarded)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			if clientIP != tt.wantIP {
				t.Fatalf("ClientIP = %q, want %q", clientIP, tt.wantIP)
			}
		})
	}
}

func TestNewRouterMethodAndTrailingSlashBehavior(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
		wantCode   string
		wantAllow  bool
	}{
		{name: "wrong method", method: http.MethodPost, path: "/status", wantStatus: http.StatusMethodNotAllowed, wantCode: "METHOD_NOT_ALLOWED", wantAllow: true},
		{name: "trailing slash is not redirected", method: http.MethodGet, path: "/status/", wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newTestRouter(t)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(tt.method, tt.path, nil))

			if w.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", w.Code, tt.wantStatus, w.Body.String())
			}
			var response errs.HTTPError
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
				t.Fatalf("response is not the error envelope: %v", err)
			}
			if response.Code != tt.wantCode {
				t.Fatalf("error code = %q, want %q", response.Code, tt.wantCode)
			}
			if tt.wantAllow && w.Header().Get("Allow") == "" {
				t.Fatal("405 response is missing Allow header")
			}
			if w.Header().Get("X-Request-ID") == "" {
				t.Fatal("response bypassed request-ID middleware")
			}
		})
	}
}

func newTestRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	logger := zerolog.New(io.Discard)
	s := &server.Server{
		Config: &config.Config{
			Primary: config.Primary{Env: "local"},
			Server:  config.ServerConfig{CORSAllowedOrigins: []string{"https://app.example.com"}},
		},
		Logger: &logger,
	}
	return router.NewRouter(s, handler.NewHandlers(s, nil), nil)
}
