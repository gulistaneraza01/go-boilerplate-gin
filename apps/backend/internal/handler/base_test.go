package handler_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/errs"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/handler"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/middleware"
)

type testRequest struct {
	Name string `json:"name" validate:"required"`
}

func (r testRequest) Validate() error {
	return validator.New().Struct(r)
}

type emptyRequest struct{}

func (emptyRequest) Validate() error { return nil }

func TestHandle(t *testing.T) {
	t.Run("returns typed JSON with path and body values", func(t *testing.T) {
		r := newHandlerTestRouter()
		r.POST("/users/:id", handler.Handle(handler.NewHandler(nil), func(c *gin.Context, req *testRequest) (map[string]string, error) {
			return map[string]string{"id": c.Param("id"), "name": req.Name}, nil
		}, http.StatusCreated, &testRequest{}))

		req := httptest.NewRequest(http.MethodPost, "/users/42", strings.NewReader(`{"name":"gin"}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201; body = %s", w.Code, w.Body.String())
		}
		var response map[string]string
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		if response["id"] != "42" || response["name"] != "gin" {
			t.Fatalf("response = %v", response)
		}
	})

	t.Run("renders validation errors", func(t *testing.T) {
		r := newHandlerTestRouter()
		r.POST("/users", handler.Handle(handler.NewHandler(nil), func(_ *gin.Context, _ *testRequest) (map[string]string, error) {
			return nil, errors.New("handler must not run")
		}, http.StatusCreated, &testRequest{}))

		req := httptest.NewRequest(http.MethodPost, "/users", strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400; body = %s", w.Code, w.Body.String())
		}
		var response errs.HTTPError
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		if len(response.Errors) != 1 || response.Errors[0].Field != "name" {
			t.Fatalf("field errors = %#v", response.Errors)
		}
	})

	t.Run("renders application errors", func(t *testing.T) {
		r := newHandlerTestRouter()
		r.POST("/users", handler.Handle(handler.NewHandler(nil), func(_ *gin.Context, _ *testRequest) (map[string]string, error) {
			return nil, errs.NewBadRequestError("bad input", false, nil, nil, nil)
		}, http.StatusCreated, &testRequest{}))

		req := httptest.NewRequest(http.MethodPost, "/users", strings.NewReader(`{"name":"gin"}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"message":"bad input"`) {
			t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
		}
	})
}

func TestHandleNoContent(t *testing.T) {
	r := newHandlerTestRouter()
	r.GET("/empty", handler.HandleNoContent(handler.NewHandler(nil), func(_ *gin.Context, _ *emptyRequest) error {
		return nil
	}, http.StatusNoContent, &emptyRequest{}))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/empty", nil))

	if w.Code != http.StatusNoContent || w.Body.Len() != 0 {
		t.Fatalf("status = %d, body = %q; want empty 204", w.Code, w.Body.String())
	}
}

func TestHandleFile(t *testing.T) {
	r := newHandlerTestRouter()
	r.GET("/report", handler.HandleFile(handler.NewHandler(nil), func(_ *gin.Context, _ *emptyRequest) ([]byte, error) {
		return []byte("file-body"), nil
	}, http.StatusOK, &emptyRequest{}, "report.txt", "text/plain"))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/report", nil))

	if w.Code != http.StatusOK || w.Body.String() != "file-body" {
		t.Fatalf("status = %d, body = %q", w.Code, w.Body.String())
	}
	if disposition := w.Header().Get("Content-Disposition"); disposition != "attachment; filename=report.txt" {
		t.Fatalf("Content-Disposition = %q", disposition)
	}
	if contentType := w.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "text/plain") {
		t.Fatalf("Content-Type = %q", contentType)
	}
}

func newHandlerTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	global := middleware.NewGlobalMiddlewares(nil)
	r.Use(global.ErrorHandler())
	return r
}
