package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/middleware"
)

func TestRequestID(t *testing.T) {
	tests := []struct {
		name      string
		incoming  string
		wantExact string
	}{
		{name: "generates an ID"},
		{name: "preserves client ID", incoming: "client-request-id", wantExact: "client-request-id"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newMiddlewareTestRouter()
			r.Use(middleware.RequestID())
			var handlerID string
			r.GET("/", func(c *gin.Context) {
				handlerID = middleware.GetRequestID(c)
				c.Status(http.StatusNoContent)
			})

			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.incoming != "" {
				req.Header.Set(middleware.RequestIDHeader, tt.incoming)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			responseID := w.Header().Get(middleware.RequestIDHeader)
			if handlerID == "" || responseID != handlerID {
				t.Fatalf("handler ID = %q, response ID = %q", handlerID, responseID)
			}
			if tt.wantExact != "" {
				if handlerID != tt.wantExact {
					t.Fatalf("ID = %q, want %q", handlerID, tt.wantExact)
				}
				return
			}
			if _, err := uuid.Parse(handlerID); err != nil {
				t.Fatalf("generated ID = %q, want UUID: %v", handlerID, err)
			}
		})
	}
}
