package middleware_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/config"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/errs"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/middleware"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/server"
	"github.com/newrelic/go-agent/v3/integrations/nrgin"
	"github.com/newrelic/go-agent/v3/newrelic"
	"github.com/rs/zerolog"
)

func TestGlobalErrorHandler(t *testing.T) {
	tests := []struct {
		name        string
		err         error
		wantStatus  int
		wantCode    string
		wantMessage string
	}{
		{
			name: "application error", err: errs.NewBadRequestError("bad input", false, nil, nil, nil),
			wantStatus: http.StatusBadRequest, wantCode: "BAD_REQUEST", wantMessage: "bad input",
		},
		{
			name: "unknown error", err: errors.New("secret database details"),
			wantStatus: http.StatusInternalServerError, wantCode: "INTERNAL_SERVER_ERROR", wantMessage: http.StatusText(http.StatusInternalServerError),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			global := middleware.NewGlobalMiddlewares(newMiddlewareTestServer())
			r := newMiddlewareTestRouter()
			r.Use(global.ErrorHandler())
			r.GET("/error", func(c *gin.Context) {
				_ = c.Error(tt.err)
				c.Abort()
			})

			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/error", nil))

			if w.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", w.Code, tt.wantStatus, w.Body.String())
			}
			var response errs.HTTPError
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
				t.Fatalf("response is not the error envelope: %v", err)
			}
			if response.Code != tt.wantCode || response.Message != tt.wantMessage || response.Status != tt.wantStatus {
				t.Fatalf("response = %+v, want code %q, message %q, status %d", response, tt.wantCode, tt.wantMessage, tt.wantStatus)
			}
			if strings.Contains(w.Body.String(), "secret database details") {
				t.Fatal("response leaked the internal error")
			}
		})
	}
}

func TestGlobalErrorHandlerDoesNotWriteAfterCommittedResponse(t *testing.T) {
	global := middleware.NewGlobalMiddlewares(newMiddlewareTestServer())
	r := newMiddlewareTestRouter()
	r.Use(global.ErrorHandler())
	r.GET("/committed", func(c *gin.Context) {
		c.String(http.StatusOK, "already written")
		_ = c.Error(errors.New("late error"))
	})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/committed", nil))

	if w.Code != http.StatusOK || w.Body.String() != "already written" {
		t.Fatalf("status = %d, body = %q; want original 200 response", w.Code, w.Body.String())
	}
}

func TestRecovery(t *testing.T) {
	global := middleware.NewGlobalMiddlewares(newMiddlewareTestServer())
	r := newMiddlewareTestRouter()
	r.Use(global.Recover())
	r.GET("/panic", func(_ *gin.Context) {
		panic("sensitive panic details")
	})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/panic", nil))

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", w.Code)
	}
	var response errs.HTTPError
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("response is not the error envelope: %v", err)
	}
	if response.Message != http.StatusText(http.StatusInternalServerError) || strings.Contains(w.Body.String(), "sensitive panic details") {
		t.Fatalf("response leaked panic details: %s", w.Body.String())
	}
}

func TestCORS(t *testing.T) {
	global := middleware.NewGlobalMiddlewares(newMiddlewareTestServer())
	r := newMiddlewareTestRouter()
	r.Use(global.CORS())
	r.GET("/resource", func(c *gin.Context) { c.Status(http.StatusOK) })

	req := httptest.NewRequest(http.MethodOptions, "/resource", nil)
	req.Header.Set("Origin", "https://app.example.com")
	req.Header.Set("Access-Control-Request-Method", http.MethodGet)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want 204", w.Code)
	}
	if origin := w.Header().Get("Access-Control-Allow-Origin"); origin != "https://app.example.com" {
		t.Fatalf("Allow-Origin = %q, want configured origin", origin)
	}
}

func TestContextEnhancerPropagatesNewRelicTransaction(t *testing.T) {
	app, err := newrelic.NewApplication(
		newrelic.ConfigAppName("gin-test"),
		newrelic.ConfigLicense(strings.Repeat("0", 40)),
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Shutdown(0) })

	r := newMiddlewareTestRouter()
	enhancer := middleware.NewContextEnhancer(newMiddlewareTestServer())
	r.Use(nrgin.Middleware(app), enhancer.EnhanceContext())
	r.GET("/trace", func(c *gin.Context) {
		if nrgin.Transaction(c) == nil {
			t.Error("transaction missing from Gin context")
		}
		if newrelic.FromContext(c.Request.Context()) == nil {
			t.Error("transaction missing from request context")
		}
		c.Status(http.StatusNoContent)
	})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/trace", nil))
	if w.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", w.Code)
	}
}

func newMiddlewareTestServer() *server.Server {
	logger := zerolog.New(io.Discard)
	return &server.Server{
		Config: &config.Config{Server: config.ServerConfig{
			CORSAllowedOrigins: []string{"https://app.example.com"},
		}},
		Logger: &logger,
	}
}

func newMiddlewareTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	return gin.New()
}
